/*
 * ml_engine.c - the layer engine. See ml_engine.h for the model.
 *
 * Integer maths only (no floats, no 64-bit division) so the freestanding ARM
 * build needs nothing from libgcc.
 *
 * SPDX-License-Identifier: GPL-3.0-or-later
 */
#include "ml_engine.h"
#include "ml_keys.h"
#include "ml_libc.h"

enum { H_IDLE = 0, H_PENDING, H_ACTIVE, H_SWALLOW };

/* Limelight.h button flags, indexed by PB_* (triggers are analogue) */
static const uint32_t pb_flag[PB_COUNT] = {
    0x1000, 0x2000, 0x4000, 0x8000, 0x0100, 0x0200, 0x0020, 0x0010, 0x0400,
    0x0040, 0x0080, 0x0001, 0x0002, 0x0004, 0x0008, 0, 0
};

#define VK_LSHIFT 0xA0
#define VK_LCTRL  0xA2
#define VK_LALT   0xA4
#define VK_LWIN   0x5B

static void elog(ml_engine *e, const char *m)
{
    if (e->sink.log) e->sink.log(e->sink.user, m);
}

/* ------------------------------------------------------------------ layers */
int ml_engine_layer_active(const ml_engine *e, int l)
{
    if (l == 0) return 1;
    if (l < 0 || l >= e->prof->nlayers) return 0;
    return e->layer_seq[l] != 0;
}

static void layer_set(ml_engine *e, int l, int on)
{
    int i;
    if (l <= 0 || l >= e->prof->nlayers) return;
    if (!on) { e->layer_seq[l] = 0; return; }
    if (e->layer_seq[l]) return;
    if (e->prof->layers[l].group[0]) {
        for (i = 1; i < e->prof->nlayers; i++)
            if (i != l && e->layer_seq[i] &&
                e->prof->layers[i].group[0] &&
                memcmp(e->prof->layers[i].group, e->prof->layers[l].group, ML_NAME) == 0)
                e->layer_seq[i] = 0;
    }
    e->layer_seq[l] = ++e->seq;
}

static void layers_reset(ml_engine *e)
{
    int i;
    for (i = 1; i < ML_MAXLAYERS; i++) e->layer_seq[i] = 0;
}

/* Active layers, most recently switched on first, base last. */
static int layer_order(const ml_engine *e, int *order)
{
    int n = 0, i, j;
    for (i = 1; i < e->prof->nlayers; i++)
        if (e->layer_seq[i]) {
            j = n++;
            while (j > 0 && e->layer_seq[order[j - 1]] < e->layer_seq[i]) { order[j] = order[j - 1]; j--; }
            order[j] = i;
        }
    order[n++] = 0;
    return n;
}

static const ml_action *find_chord(const ml_engine *e, int mod, int btn)
{
    int order[ML_MAXLAYERS], n = layer_order(e, order), i, j;
    for (i = 0; i < n; i++) {
        const ml_layer *l = &e->prof->layers[order[i]];
        for (j = 0; j < l->nchords; j++)
            if (l->chords[j].mod == mod && l->chords[j].btn == btn)
                return &l->chords[j].act;
    }
    return 0;
}

static const ml_action *find_plain(const ml_engine *e, int btn)
{
    int order[ML_MAXLAYERS], n = layer_order(e, order), i;
    for (i = 0; i < n; i++) {
        const ml_action *a = &e->prof->layers[order[i]].plain[btn];
        if (a->kind != ML_ACT_UNSET) return a;
    }
    return 0;
}

/* ------------------------------------------------------------------- keys */
static int mods_now(const ml_engine *e)
{
    int m = 0;
    if (e->key_ref[0xA0] || e->key_ref[0xA1]) m |= ML_MOD_SHIFT;
    if (e->key_ref[0xA2] || e->key_ref[0xA3]) m |= ML_MOD_CTRL;
    if (e->key_ref[0xA4] || e->key_ref[0xA5]) m |= ML_MOD_ALT;
    if (e->key_ref[0x5B] || e->key_ref[0x5C]) m |= ML_MOD_META;
    return m;
}

static void key_down(ml_engine *e, int vk)
{
    if (vk <= 0 || vk > 255) return;
    if (e->key_ref[vk] == 255) return;
    if (e->key_ref[vk]++ == 0) e->sink.key(e->sink.user, vk, 1, mods_now(e));
}

static void key_up(ml_engine *e, int vk)
{
    if (vk <= 0 || vk > 255 || !e->key_ref[vk]) return;
    if (--e->key_ref[vk] == 0) e->sink.key(e->sink.user, vk, 0, mods_now(e));
}

/* ------------------------------------------------------------------- pad */
static int isqrt32(uint32_t v)
{
    uint32_t res = 0, bit = 1u << 30;
    while (bit > v) bit >>= 2;
    while (bit) {
        if (v >= res + bit) { v -= res + bit; res = (res >> 1) + bit; }
        else res >>= 1;
        bit >>= 2;
    }
    return (int)res;
}

static void stick_value(int sx, int sy, int16_t *ox, int16_t *oy)
{
    int x, y;
    uint32_t m2;
    if (sx > 100) sx = 100;
    if (sx < -100) sx = -100;
    if (sy > 100) sy = 100;
    if (sy < -100) sy = -100;
    x = sx * 32767 / 100;
    y = sy * 32767 / 100;
    m2 = (uint32_t)(x * x) + (uint32_t)(y * y);
    if (m2 > 32767u * 32767u) {          /* keep diagonals inside the circle */
        int mag = isqrt32(m2);
        if ((uint32_t)mag * (uint32_t)mag < m2) mag++;      /* round up: stay inside */
        x = x * 32767 / mag;
        y = y * 32767 / mag;
    }
    *ox = (int16_t)x;
    *oy = (int16_t)y;
}

void ml_pad_flush(ml_engine *e, int force)
{
    ml_pad_state s;
    int i;
    memset(&s, 0, sizeof s);
    for (i = 0; i < PB_LT; i++)
        if (e->pad_ref[i]) s.buttons |= pb_flag[i];
    s.lt = e->pad_ref[PB_LT] ? 255 : 0;
    s.rt = e->pad_ref[PB_RT] ? 255 : 0;
    stick_value(e->stick[ST_LEFT][0], e->stick[ST_LEFT][1], &s.lx, &s.ly);
    stick_value(e->stick[ST_RIGHT][0], e->stick[ST_RIGHT][1], &s.rx, &s.ry);
    if (force || s.buttons != e->last_pad.buttons || s.lt != e->last_pad.lt ||
        s.rt != e->last_pad.rt || s.lx != e->last_pad.lx || s.ly != e->last_pad.ly ||
        s.rx != e->last_pad.rx || s.ry != e->last_pad.ry) {
        e->last_pad = s;
        e->sink.pad(e->sink.user, &s);
    }
}

/* ---------------------------------------------------------------- actions */
static void stick_add(ml_engine *e, const ml_action *a, int sign)
{
    int v = sign * (int)a->pct;
    switch (a->b) {
    case DIR_UP:    e->stick[a->a][1] += v; break;
    case DIR_DOWN:  e->stick[a->a][1] -= v; break;
    case DIR_LEFT:  e->stick[a->a][0] -= v; break;
    case DIR_RIGHT: e->stick[a->a][0] += v; break;
    }
}

static void move_add(ml_engine *e, const ml_action *a, int sign)
{
    int was = (e->mv_x != 0 || e->mv_y != 0);
    int v = sign * (int)a->pct;
    switch (a->b) {
    case DIR_UP:    e->mv_y -= v; break;
    case DIR_DOWN:  e->mv_y += v; break;
    case DIR_LEFT:  e->mv_x -= v; break;
    case DIR_RIGHT: e->mv_x += v; break;
    }
    if (!was && (e->mv_x != 0 || e->mv_y != 0)) {
        e->move_start = e->now;
        e->acc_x = e->acc_y = 0;
    }
}

static void layer_press(ml_engine *e, ml_held *h, const ml_action *a)
{
    switch (a->a) {
    case ML_LOP_TOGGLE: layer_set(e, a->layer, !ml_engine_layer_active(e, a->layer)); break;
    case ML_LOP_HOLD:   layer_set(e, a->layer, 1); h->hold_layer = a->layer; break;
    case ML_LOP_ON:     layer_set(e, a->layer, 1); break;
    case ML_LOP_OFF:    layer_set(e, a->layer, 0); break;
    case ML_LOP_ONLY:   layers_reset(e); layer_set(e, a->layer, 1); break;
    case ML_LOP_RESET:  layers_reset(e); break;
    }
}

static void exec_press(ml_engine *e, ml_held *h)
{
    const ml_action *a = &h->act;
    switch (a->kind) {
    case ML_ACT_PAD:
        if (a->a < PB_COUNT && e->pad_ref[a->a] < 255) e->pad_ref[a->a]++;
        break;
    case ML_ACT_STICK:
        stick_add(e, a, +1);
        break;
    case ML_ACT_MMOVE:
        move_add(e, a, +1);
        break;
    case ML_ACT_MBTN:
        if (a->a < 6 && e->mouse_ref[a->a]++ == 0) e->sink.mouse_button(e->sink.user, a->a, 1);
        break;
    case ML_ACT_MWHEEL:
        if (a->b == DIR_UP) e->wheel_up++; else e->wheel_dn++;
        e->sink.mouse_wheel(e->sink.user, a->b == DIR_UP ? 1 : -1);
        e->wheel_next = e->now + 300;
        break;
    case ML_ACT_KEY:
        if (a->kmods & ML_MOD_CTRL)  key_down(e, VK_LCTRL);
        if (a->kmods & ML_MOD_SHIFT) key_down(e, VK_LSHIFT);
        if (a->kmods & ML_MOD_ALT)   key_down(e, VK_LALT);
        if (a->kmods & ML_MOD_META)  key_down(e, VK_LWIN);
        key_down(e, a->vk);
        break;
    case ML_ACT_LAYER:
        layer_press(e, h, a);
        break;
    default:
        break;
    }
}

static void exec_release(ml_engine *e, ml_held *h)
{
    const ml_action *a = &h->act;
    switch (a->kind) {
    case ML_ACT_PAD:
        if (a->a < PB_COUNT && e->pad_ref[a->a]) e->pad_ref[a->a]--;
        break;
    case ML_ACT_STICK:
        stick_add(e, a, -1);
        break;
    case ML_ACT_MMOVE:
        move_add(e, a, -1);
        break;
    case ML_ACT_MBTN:
        if (a->a < 6 && e->mouse_ref[a->a] && --e->mouse_ref[a->a] == 0)
            e->sink.mouse_button(e->sink.user, a->a, 0);
        break;
    case ML_ACT_MWHEEL:
        if (a->b == DIR_UP) { if (e->wheel_up) e->wheel_up--; }
        else if (e->wheel_dn) e->wheel_dn--;
        break;
    case ML_ACT_KEY:
        key_up(e, a->vk);
        if (a->kmods & ML_MOD_META)  key_up(e, VK_LWIN);
        if (a->kmods & ML_MOD_ALT)   key_up(e, VK_LALT);
        if (a->kmods & ML_MOD_SHIFT) key_up(e, VK_LSHIFT);
        if (a->kmods & ML_MOD_CTRL)  key_up(e, VK_LCTRL);
        break;
    case ML_ACT_LAYER:
        if (a->a == ML_LOP_HOLD && h->hold_layer > 0) layer_set(e, h->hold_layer, 0);
        break;
    default:
        break;
    }
}

/* A quick press-and-release, used when a modifier button is tapped. */
static void tap(ml_engine *e, const ml_action *a)
{
    ml_held h;
    int i;
    if (a->kind == ML_ACT_NONE || a->kind == ML_ACT_UNSET) return;
    memset(&h, 0, sizeof h);
    h.act = *a;
    h.hold_layer = -1;
    if (a->kind == ML_ACT_LAYER) {
        if (a->a != ML_LOP_HOLD) exec_press(e, &h);
        return;
    }
    for (i = 0; i < ML_MAXTAPS; i++)
        if (e->taps[i].act.kind == ML_ACT_UNSET) {
            exec_press(e, &h);
            e->taps[i].act = *a;
            e->taps[i].due = e->now + ML_TAP_MS;
            return;
        }
    /* no free slot: press and release straight away */
    exec_press(e, &h);
    exec_release(e, &h);
}

/* ------------------------------------------------------------------ input */
static int is_mod(const ml_engine *e, int btn) { return (int)((e->prof->modmask >> btn) & 1u); }

/* the first modifier (other than btn) that is held and still pending */
static int cur_mod(const ml_engine *e, int btn)
{
    int i;
    for (i = 0; i < ML_NBTN; i++)
        if (i != btn && is_mod(e, i) && e->down[i] && e->held[i].state == H_PENDING) return i;
    return -1;
}

static void press(ml_engine *e, int btn)
{
    ml_held *h = &e->held[btn];
    const ml_action *a = 0;
    int m = cur_mod(e, btn);

    if (m >= 0) a = find_chord(e, m, btn);
    if (a) {
        e->mod_used[m] = 1;
    } else if (is_mod(e, btn)) {
        h->state = H_PENDING;
        e->mod_used[btn] = 0;
        return;
    } else {
        if (m >= 0) e->mod_used[m] = 1;
        a = find_plain(e, btn);
    }
    if (!a) { h->state = H_IDLE; return; }
    h->act = *a;
    h->state = H_ACTIVE;
    h->hold_layer = -1;
    exec_press(e, h);
}

static void release(ml_engine *e, int btn)
{
    ml_held *h = &e->held[btn];
    if (h->state == H_PENDING) {
        h->state = H_IDLE;
        if (!e->mod_used[btn]) {
            const ml_action *a = find_plain(e, btn);
            if (a) tap(e, a);
        }
        return;
    }
    if (h->state == H_ACTIVE) exec_release(e, h);
    h->state = H_IDLE;
}

void ml_engine_release_all(ml_engine *e)
{
    int i;
    for (i = 0; i < ML_NBTN; i++) {
        if (e->held[i].state == H_ACTIVE) exec_release(e, &e->held[i]);
        e->held[i].state = H_IDLE;
    }
    for (i = 0; i < ML_MAXTAPS; i++)
        if (e->taps[i].act.kind != ML_ACT_UNSET) {
            ml_held h;
            memset(&h, 0, sizeof h);
            h.act = e->taps[i].act;
            h.hold_layer = -1;
            exec_release(e, &h);
            e->taps[i].act.kind = ML_ACT_UNSET;
        }
    ml_pad_flush(e, 0);
}

void ml_engine_init(ml_engine *e, const ml_profile *p, const ml_sink *sink)
{
    memset(e, 0, sizeof *e);
    e->prof = p;
    e->sink = *sink;
    {
        int i;
        for (i = 0; i < ML_NBTN; i++) e->held[i].hold_layer = -1;
    }
}

void ml_engine_button(ml_engine *e, int btn, int down, uint32_t now)
{
    if (btn < 0 || btn >= ML_NBTN) return;
    down = down ? 1 : 0;
    if ((int)e->down[btn] == down) return;
    e->now = now;
    e->down[btn] = (uint8_t)down;

    if (down) {
        /* MENU+SELECT always quits - checked before any user binding */
        if ((btn == MB_MENU && e->down[MB_SELECT]) || (btn == MB_SELECT && e->down[MB_MENU])) {
            int other = (btn == MB_MENU) ? MB_SELECT : MB_MENU;
            ml_engine_release_all(e);
            e->held[btn].state = H_SWALLOW;
            e->held[other].state = H_SWALLOW;
            if (!e->quit_sent) {
                e->quit_sent = 1;
                elog(e, "quit chord MENU+SELECT");
                e->sink.quit(e->sink.user);
            }
            return;
        }
        press(e, btn);
    } else {
        release(e, btn);
        if (!e->down[MB_MENU] && !e->down[MB_SELECT]) e->quit_sent = 0;
    }
    ml_pad_flush(e, 0);
}

void ml_engine_tick(ml_engine *e, uint32_t now)
{
    int i, dt, px, py;
    e->now = now;

    for (i = 0; i < ML_MAXTAPS; i++) {
        if (e->taps[i].act.kind != ML_ACT_UNSET && (int32_t)(now - e->taps[i].due) >= 0) {
            ml_held h;
            memset(&h, 0, sizeof h);
            h.act = e->taps[i].act;
            h.hold_layer = -1;
            exec_release(e, &h);
            e->taps[i].act.kind = ML_ACT_UNSET;
        }
    }
    ml_pad_flush(e, 0);

    dt = e->have_tick ? (int)(now - e->last_tick) : 0;
    if (dt < 0) dt = 0;
    if (dt > 50) dt = 50;
    e->last_tick = now;
    e->have_tick = 1;

    px = e->mv_x; py = e->mv_y;
    if (px > 100) px = 100;
    if (px < -100) px = -100;
    if (py > 100) py = 100;
    if (py < -100) py = -100;
    if ((px || py) && dt > 0) {
        int ramp = 1000;
        int vx = px * e->prof->mouse_speed / 100;
        int vy = py * e->prof->mouse_speed / 100;
        int dx, dy;
        if (e->prof->mouse_accel) {
            int t = (int)(now - e->move_start);
            if (t > 500) t = 500;
            if (t < 0) t = 0;
            ramp = 250 + t * 750 / 500;
        }
        if (px && py) { vx = vx * 181 / 256; vy = vy * 181 / 256; }   /* 1/sqrt2 */
        e->acc_x += vx * dt * ramp;
        e->acc_y += vy * dt * ramp;
        dx = e->acc_x / 1000000;
        dy = e->acc_y / 1000000;
        e->acc_x -= dx * 1000000;
        e->acc_y -= dy * 1000000;
        if (dx || dy) e->sink.mouse_move(e->sink.user, dx, dy);
    } else if (!px && !py) {
        e->acc_x = e->acc_y = 0;
    }

    {
        int net = (e->wheel_up ? 1 : 0) - (e->wheel_dn ? 1 : 0);
        if (net && (int32_t)(now - e->wheel_next) >= 0) {
            int rate = e->prof->wheel_rate > 0 ? e->prof->wheel_rate : 8;
            e->sink.mouse_wheel(e->sink.user, net);
            e->wheel_next = now + (uint32_t)(1000 / rate);
        }
    }
}
