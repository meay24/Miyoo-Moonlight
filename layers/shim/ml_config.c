/*
 * ml_config.c - layers.cfg parser and the name tables.
 *
 * Format (one statement per line, '#' starts a comment, names in "quotes"):
 *
 *   mlayers 1
 *   enabled 1
 *   active "Controller"
 *
 *   profile "Controller"
 *     mouse_speed 500
 *     mouse_accel 1
 *     wheel_rate 8
 *     modifiers MENU
 *     layer "Base"
 *       base
 *       bind A pad A
 *       bind MENU+X layer toggle "Camera"
 *     layer "Camera"
 *       group face
 *       bind X stick R up
 *
 * SPDX-License-Identifier: GPL-3.0-or-later
 */
#include "ml_engine.h"
#include "ml_keys.h"
#include "ml_libc.h"

#define TOK_LEN 40
#define TOK_MAX 12

typedef struct {
    char t[TOK_MAX][TOK_LEN];
    uint8_t quoted[TOK_MAX];
    int  n;
} toks;

/* ------------------------------------------------------------------ names */
static const char *const btn_names[ML_NBTN] = {
    "UP", "DOWN", "LEFT", "RIGHT", "A", "B", "X", "Y",
    "L1", "R1", "L2", "R2", "SELECT", "START", "MENU"
};
static const int btn_codes[ML_NBTN] = {
    103, 108, 105, 106, 57, 29, 42, 56, 18, 20, 15, 14, 97, 28, 1
};
static const char *const pad_names[PB_COUNT] = {
    "A", "B", "X", "Y", "LB", "RB", "BACK", "START", "GUIDE",
    "LS", "RS", "UP", "DOWN", "LEFT", "RIGHT", "LT", "RT"
};

static size_t cstrlen(const char *s) { size_t n = 0; while (s[n]) n++; return n; }

static int streq(const char *a, const char *b)
{
    while (*a && *a == *b) { a++; b++; }
    return *a == *b;
}

static char upc(char c) { return (c >= 'a' && c <= 'z') ? (char)(c - 32) : c; }

static int ci_eq(const char *a, const char *b)
{
    while (*a && upc(*a) == upc(*b)) { a++; b++; }
    return *a == *b;
}

static void cstrcpy(char *dst, size_t cap, const char *src)
{
    size_t i = 0;
    while (src[i] && i + 1 < cap) { dst[i] = src[i]; i++; }
    dst[i] = 0;
}

const char *ml_btn_name(int b) { return (b >= 0 && b < ML_NBTN) ? btn_names[b] : "?"; }

int ml_btn_lookup(const char *n)
{
    int i;
    for (i = 0; i < ML_NBTN; i++) if (streq(btn_names[i], n)) return i;
    return -1;
}

const char *ml_padbtn_name(int p) { return (p >= 0 && p < PB_COUNT) ? pad_names[p] : "?"; }

int ml_padbtn_lookup(const char *n)
{
    int i;
    for (i = 0; i < PB_COUNT; i++) if (streq(pad_names[i], n)) return i;
    return -1;
}

int ml_btn_evdev_code(int b) { return (b >= 0 && b < ML_NBTN) ? btn_codes[b] : 0; }

int ml_btn_from_evdev(int code)
{
    int i;
    for (i = 0; i < ML_NBTN; i++) if (btn_codes[i] == code) return i;
    return -1;
}

/* -------------------------------------------------------------- tokenizer */
static int tokenize(const char *s, size_t len, toks *tk)
{
    size_t i = 0;
    tk->n = 0;
    while (i < len) {
        char c = s[i];
        if (c == ' ' || c == '\t' || c == '\r') { i++; continue; }
        if (c == '#') break;
        if (tk->n >= TOK_MAX) return -1;
        if (c == '"') {
            size_t k = 0;
            i++;
            while (i < len && s[i] != '"') {
                if (s[i] == '\\' && i + 1 < len) i++;
                if (k + 1 >= TOK_LEN) return -2;
                tk->t[tk->n][k++] = s[i++];
            }
            if (i >= len) return -3;           /* unterminated quote */
            i++;
            tk->t[tk->n][k] = 0;
            tk->quoted[tk->n++] = 1;
        } else {
            size_t k = 0;
            while (i < len && s[i] != ' ' && s[i] != '\t' && s[i] != '\r' && s[i] != '#') {
                if (k + 1 >= TOK_LEN) return -2;
                tk->t[tk->n][k++] = upc(s[i++]);
            }
            tk->t[tk->n][k] = 0;
            tk->quoted[tk->n++] = 0;
        }
    }
    return 0;
}

/* ---------------------------------------------------------------- errors */
typedef struct { char *buf; size_t cap; } errbuf;

static void put_str(char *dst, size_t cap, size_t *pos, const char *s)
{
    while (*s && *pos + 1 < cap) dst[(*pos)++] = *s++;
    dst[*pos] = 0;
}

static void put_int(char *dst, size_t cap, size_t *pos, int v)
{
    char tmp[12]; int n = 0;
    if (v < 0) { put_str(dst, cap, pos, "-"); v = -v; }
    if (v == 0) tmp[n++] = '0';
    while (v > 0 && n < 11) { tmp[n++] = (char)('0' + v % 10); v /= 10; }
    while (n > 0) { char c[2]; c[0] = tmp[--n]; c[1] = 0; put_str(dst, cap, pos, c); }
}

static int fail(char *err, size_t cap, int line, const char *m1, const char *m2)
{
    size_t pos = 0;
    if (err && cap) {
        err[0] = 0;
        put_str(err, cap, &pos, "line ");
        put_int(err, cap, &pos, line);
        put_str(err, cap, &pos, ": ");
        put_str(err, cap, &pos, m1);
        if (m2) { put_str(err, cap, &pos, " '"); put_str(err, cap, &pos, m2); put_str(err, cap, &pos, "'"); }
    }
    return -1;
}

static int parse_int(const char *s, int *out)
{
    int v = 0, neg = 0;
    if (*s == '-') { neg = 1; s++; }
    if (!*s) return -1;
    while (*s) {
        if (*s < '0' || *s > '9') return -1;
        v = v * 10 + (*s - '0');
        if (v > 1000000) return -1;
        s++;
    }
    *out = neg ? -v : v;
    return 0;
}

static int dir_lookup(const char *s)
{
    if (streq(s, "UP")) return DIR_UP;
    if (streq(s, "DOWN")) return DIR_DOWN;
    if (streq(s, "LEFT")) return DIR_LEFT;
    if (streq(s, "RIGHT")) return DIR_RIGHT;
    return -1;
}

/* ---------------------------------------------------------------- actions */
/* tk[i..] holds the action; returns NULL on success or an error message. */
static const char *parse_action(const toks *tk, int i, ml_action *a, const char **bad)
{
    const char *w = tk->t[i];
    int n = tk->n - i;
    memset(a, 0, sizeof *a);
    a->layer = -1;
    a->pct = 100;
    *bad = 0;

    if (n <= 0) return "missing action";

    if (streq(w, "NONE")) { a->kind = ML_ACT_NONE; return n == 1 ? 0 : "unexpected text after 'none'"; }

    if (streq(w, "PAD")) {
        int p;
        if (n != 2) return "usage: pad <button>";
        p = ml_padbtn_lookup(tk->t[i + 1]);
        if (p < 0) { *bad = tk->t[i + 1]; return "unknown pad button"; }
        a->kind = ML_ACT_PAD; a->a = (uint8_t)p;
        return 0;
    }

    if (streq(w, "STICK")) {
        int d, pct = 100;
        if (n < 3 || n > 4) return "usage: stick L|R up|down|left|right [percent]";
        if (streq(tk->t[i + 1], "L")) a->a = ST_LEFT;
        else if (streq(tk->t[i + 1], "R")) a->a = ST_RIGHT;
        else { *bad = tk->t[i + 1]; return "stick must be L or R"; }
        d = dir_lookup(tk->t[i + 2]);
        if (d < 0) { *bad = tk->t[i + 2]; return "unknown direction"; }
        if (n == 4 && (parse_int(tk->t[i + 3], &pct) || pct < 1 || pct > 100)) {
            *bad = tk->t[i + 3]; return "percent must be 1..100";
        }
        a->kind = ML_ACT_STICK; a->b = (uint8_t)d; a->pct = (uint8_t)pct;
        return 0;
    }

    if (streq(w, "MOUSE")) {
        if (n < 2) return "usage: mouse move|click|wheel ...";
        if (streq(tk->t[i + 1], "MOVE")) {
            int d, pct = 100;
            if (n < 3 || n > 4) return "usage: mouse move up|down|left|right [percent]";
            d = dir_lookup(tk->t[i + 2]);
            if (d < 0) { *bad = tk->t[i + 2]; return "unknown direction"; }
            if (n == 4 && (parse_int(tk->t[i + 3], &pct) || pct < 1 || pct > 100)) {
                *bad = tk->t[i + 3]; return "percent must be 1..100";
            }
            a->kind = ML_ACT_MMOVE; a->b = (uint8_t)d; a->pct = (uint8_t)pct;
            return 0;
        }
        if (streq(tk->t[i + 1], "CLICK")) {
            const char *b;
            if (n != 3) return "usage: mouse click left|right|middle|x1|x2";
            b = tk->t[i + 2];
            if (streq(b, "LEFT")) a->a = MBTN_LEFT;
            else if (streq(b, "RIGHT")) a->a = MBTN_RIGHT;
            else if (streq(b, "MIDDLE")) a->a = MBTN_MIDDLE;
            else if (streq(b, "X1")) a->a = MBTN_X1;
            else if (streq(b, "X2")) a->a = MBTN_X2;
            else { *bad = b; return "unknown mouse button"; }
            a->kind = ML_ACT_MBTN;
            return 0;
        }
        if (streq(tk->t[i + 1], "WHEEL")) {
            if (n != 3) return "usage: mouse wheel up|down";
            if (streq(tk->t[i + 2], "UP")) a->b = DIR_UP;
            else if (streq(tk->t[i + 2], "DOWN")) a->b = DIR_DOWN;
            else { *bad = tk->t[i + 2]; return "wheel must be up or down"; }
            a->kind = ML_ACT_MWHEEL;
            return 0;
        }
        *bad = tk->t[i + 1];
        return "unknown mouse action";
    }

    if (streq(w, "KEY")) {
        const char *k;
        int vk;
        if (n != 2) return "usage: key [C-][S-][A-][W-]<key>";
        k = tk->t[i + 1];
        while (cstrlen(k) > 2 && k[1] == '-') {
            if (k[0] == 'C') a->kmods |= ML_MOD_CTRL;
            else if (k[0] == 'S') a->kmods |= ML_MOD_SHIFT;
            else if (k[0] == 'A') a->kmods |= ML_MOD_ALT;
            else if (k[0] == 'W') a->kmods |= ML_MOD_META;
            else break;
            k += 2;
        }
        vk = ml_key_lookup(k);
        if (vk < 0) { *bad = k; return "unknown key"; }
        a->kind = ML_ACT_KEY; a->vk = (uint16_t)vk;
        return 0;
    }

    if (streq(w, "LAYER")) {
        const char *op;
        if (n < 2) return "usage: layer toggle|hold|on|off|only \"name\" | layer reset";
        op = tk->t[i + 1];
        a->kind = ML_ACT_LAYER;
        if (streq(op, "RESET")) { a->a = ML_LOP_RESET; return n == 2 ? 0 : "unexpected text after 'reset'"; }
        if (streq(op, "TOGGLE")) a->a = ML_LOP_TOGGLE;
        else if (streq(op, "HOLD")) a->a = ML_LOP_HOLD;
        else if (streq(op, "ON")) a->a = ML_LOP_ON;
        else if (streq(op, "OFF")) a->a = ML_LOP_OFF;
        else if (streq(op, "ONLY")) a->a = ML_LOP_ONLY;
        else { *bad = op; return "unknown layer operation"; }
        if (n != 3 || !tk->quoted[i + 2]) return "layer name must be given in \"quotes\"";
        cstrcpy(a->lname, sizeof a->lname, tk->t[i + 2]);
        return 0;
    }

    *bad = w;
    return "unknown action";
}

/* ------------------------------------------------------------------ parse */
static void profile_defaults(ml_profile *p)
{
    memset(p, 0, sizeof *p);
    p->mouse_speed = 500;
    p->mouse_accel = 1;
    p->wheel_rate  = 8;
    p->modmask     = 1u << MB_MENU;
}

int ml_config_parse(const char *text, size_t len, ml_config *cfg, char *err, size_t errlen)
{
    size_t pos = 0;
    int line = 0, seen_header = 0;
    ml_profile *prof = 0;
    ml_layer *lay = 0;
    toks tk;

    memset(cfg, 0, sizeof *cfg);
    cfg->enabled = 1;

    while (pos < len) {
        size_t start = pos, end;
        int r;
        const char *kw;

        while (pos < len && text[pos] != '\n') pos++;
        end = pos;
        if (pos < len) pos++;
        line++;

        r = tokenize(text + start, end - start, &tk);
        if (r == -1) return fail(err, errlen, line, "too many words on one line", 0);
        if (r == -2) return fail(err, errlen, line, "word too long", 0);
        if (r == -3) return fail(err, errlen, line, "missing closing quote", 0);
        if (tk.n == 0) continue;
        kw = tk.t[0];

        if (!seen_header) {
            int v;
            if (!streq(kw, "MLAYERS")) return fail(err, errlen, line, "file must start with 'mlayers 1'", 0);
            if (tk.n != 2 || parse_int(tk.t[1], &v)) return fail(err, errlen, line, "usage: mlayers <version>", 0);
            if (v != 1) return fail(err, errlen, line, "unsupported config version", tk.t[1]);
            seen_header = 1;
            continue;
        }

        if (streq(kw, "ENABLED")) {
            int v;
            if (tk.n != 2 || parse_int(tk.t[1], &v) || (v != 0 && v != 1))
                return fail(err, errlen, line, "usage: enabled 0|1", 0);
            cfg->enabled = v;
        } else if (streq(kw, "ACTIVE")) {
            if (tk.n != 2) return fail(err, errlen, line, "usage: active \"profile name\"", 0);
            cstrcpy(cfg->active, sizeof cfg->active, tk.t[1]);
        } else if (streq(kw, "PROFILE")) {
            if (tk.n != 2 || !tk.quoted[1] || !tk.t[1][0]) return fail(err, errlen, line, "usage: profile \"name\"", 0);
            if (cfg->nprofiles >= ML_MAXPROFILES) return fail(err, errlen, line, "too many profiles", 0);
            prof = &cfg->profiles[cfg->nprofiles++];
            profile_defaults(prof);
            cstrcpy(prof->name, sizeof prof->name, tk.t[1]);
            lay = 0;
        } else if (streq(kw, "MOUSE_SPEED") || streq(kw, "MOUSE_ACCEL") || streq(kw, "WHEEL_RATE")) {
            int v, lo = 0, hi = 0;
            if (!prof) return fail(err, errlen, line, "setting outside a profile", kw);
            if (tk.n != 2 || parse_int(tk.t[1], &v)) return fail(err, errlen, line, "expected one number after", kw);
            if (streq(kw, "MOUSE_SPEED")) { lo = 20; hi = 3000; }
            else if (streq(kw, "MOUSE_ACCEL")) { lo = 0; hi = 1; }
            else { lo = 1; hi = 30; }
            if (v < lo || v > hi) return fail(err, errlen, line, "value out of range for", kw);
            if (streq(kw, "MOUSE_SPEED")) prof->mouse_speed = v;
            else if (streq(kw, "MOUSE_ACCEL")) prof->mouse_accel = v;
            else prof->wheel_rate = v;
        } else if (streq(kw, "MODIFIERS")) {
            int i;
            if (!prof) return fail(err, errlen, line, "setting outside a profile", kw);
            if (tk.n < 2) return fail(err, errlen, line, "usage: modifiers <button> ...", 0);
            prof->modmask = 0;
            for (i = 1; i < tk.n; i++) {
                int b = ml_btn_lookup(tk.t[i]);
                if (b < 0) return fail(err, errlen, line, "unknown button", tk.t[i]);
                prof->modmask |= 1u << b;
            }
        } else if (streq(kw, "LAYER")) {
            if (!prof) return fail(err, errlen, line, "layer outside a profile", 0);
            if (tk.n != 2 || !tk.quoted[1] || !tk.t[1][0]) return fail(err, errlen, line, "usage: layer \"name\"", 0);
            if (prof->nlayers >= ML_MAXLAYERS) return fail(err, errlen, line, "too many layers in profile", 0);
            lay = &prof->layers[prof->nlayers++];
            memset(lay, 0, sizeof *lay);
            cstrcpy(lay->name, sizeof lay->name, tk.t[1]);
        } else if (streq(kw, "BASE")) {
            if (!lay || lay != &prof->layers[0]) return fail(err, errlen, line, "'base' belongs only to the first layer", 0);
        } else if (streq(kw, "GROUP")) {
            if (!lay) return fail(err, errlen, line, "group outside a layer", 0);
            if (tk.n != 2) return fail(err, errlen, line, "usage: group <name>", 0);
            if (lay == &prof->layers[0]) return fail(err, errlen, line, "the base layer cannot be in a group", 0);
            cstrcpy(lay->group, sizeof lay->group, tk.t[1]);
        } else if (streq(kw, "BIND")) {
            ml_action act;
            const char *msg, *bad;
            const char *spec;
            int mod = -1, btn, i, plus = -1;
            if (!lay) return fail(err, errlen, line, "bind outside a layer", 0);
            if (tk.n < 3) return fail(err, errlen, line, "usage: bind <button> <action>", 0);
            spec = tk.t[1];
            for (i = 0; spec[i]; i++) if (spec[i] == '+') plus = i;
            if (plus >= 0) {
                char m[TOK_LEN];
                size_t k = 0;
                for (i = 0; i < plus && k + 1 < sizeof m; i++) m[k++] = spec[i];
                m[k] = 0;
                mod = ml_btn_lookup(m);
                if (mod < 0) return fail(err, errlen, line, "unknown button", m);
                spec += plus + 1;
            }
            btn = ml_btn_lookup(spec);
            if (btn < 0) return fail(err, errlen, line, "unknown button", spec);
            msg = parse_action(&tk, 2, &act, &bad);
            if (msg) return fail(err, errlen, line, msg, bad);
            act.line = (uint16_t)line;
            if (mod >= 0) {
                int j;
                if (!((prof->modmask >> mod) & 1)) return fail(err, errlen, line, "chord modifier is not listed in 'modifiers':", ml_btn_name(mod));
                if (mod == btn) return fail(err, errlen, line, "a button cannot be chorded with itself", 0);
                if ((mod == MB_MENU && btn == MB_SELECT) || (mod == MB_SELECT && btn == MB_MENU))
                    return fail(err, errlen, line, "MENU+SELECT is reserved for quitting", 0);
                for (j = 0; j < lay->nchords; j++)
                    if (lay->chords[j].mod == mod && lay->chords[j].btn == btn)
                        return fail(err, errlen, line, "duplicate chord", tk.t[1]);
                if (lay->nchords >= ML_MAXCHORDS) return fail(err, errlen, line, "too many chords in layer", 0);
                lay->chords[lay->nchords].mod = (uint8_t)mod;
                lay->chords[lay->nchords].btn = (uint8_t)btn;
                lay->chords[lay->nchords].act = act;
                lay->nchords++;
            } else {
                if (lay->plain[btn].kind != ML_ACT_UNSET) return fail(err, errlen, line, "duplicate binding for", tk.t[1]);
                lay->plain[btn] = act;
            }
        } else {
            return fail(err, errlen, line, "unknown statement", kw);
        }
    }

    if (!seen_header) return fail(err, errlen, 1, "file must start with 'mlayers 1'", 0);

    /* every profile needs a base layer; resolve layer names */
    {
        int pi, li, j, k;
        for (pi = 0; pi < cfg->nprofiles; pi++) {
            ml_profile *p = &cfg->profiles[pi];
            if (p->nlayers < 1) return fail(err, errlen, 1, "profile has no layers:", p->name);
            for (li = 0; li < p->nlayers; li++) {
                ml_layer *l = &p->layers[li];
                for (j = 0; j < ML_NBTN + l->nchords; j++) {
                    ml_action *a = (j < ML_NBTN) ? &l->plain[j] : &l->chords[j - ML_NBTN].act;
                    if (a->kind != ML_ACT_LAYER || a->a == ML_LOP_RESET) continue;
                    a->layer = -1;
                    for (k = 0; k < p->nlayers; k++)
                        if (ci_eq(p->layers[k].name, a->lname)) { a->layer = (int8_t)k; break; }
                    if (a->layer < 0) return fail(err, errlen, a->line, "unknown layer", a->lname);
                    if (a->layer == 0 && a->a != ML_LOP_RESET)
                        return fail(err, errlen, a->line, "the base layer is always on; use 'layer reset'", 0);
                }
            }
        }
    }
    return 0;
}

const ml_profile *ml_config_active(const ml_config *cfg)
{
    int i;
    if (cfg->nprofiles <= 0) return 0;
    for (i = 0; i < cfg->nprofiles; i++)
        if (cfg->active[0] && ci_eq(cfg->profiles[i].name, cfg->active)) return &cfg->profiles[i];
    return &cfg->profiles[0];
}
