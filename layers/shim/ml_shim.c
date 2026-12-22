/*
 * ml_shim.c - libmlayers.so, an LD_PRELOAD shim for the Moonlight app on the
 * Miyoo Mini Plus.
 *
 * The stock app turns the physical buttons into SDL *keyboard* events (the SDL
 * fork has a stub joystick driver) and moonlight forwards those to the host as
 * key presses.  This shim sits in front of SDL_WaitEvent (the call moonlight's
 * main loop blocks in), and while a layers.cfg is active it
 *
 *   - reads the buttons itself from /dev/input/event0 (exact buttons, so MENU
 *     and START are distinguishable),
 *   - throws away the keyboard events SDL generated from the same buttons,
 *   - feeds the physical buttons through the layer engine, and
 *   - sends the result straight to the host with moonlight-common's LiSend*
 *     functions (gamepad, mouse, keyboard).
 *
 * Without a config (or with "enabled 0", or if anything it needs is missing) it
 * does nothing at all: every call is passed straight to the real SDL, which is
 * exactly the stock behaviour.  It never needs root, uinput or a rebuilt app.
 *
 * It is built freestanding (no libc headers, no libgcc) so it cross-compiles
 * from any machine; the handful of libc functions it uses are declared by hand
 * and resolved by the dynamic linker inside the moonlight process.
 *
 * SPDX-License-Identifier: GPL-3.0-or-later
 */
#include "ml_engine.h"
#include "ml_libc.h"

/* ---- libc, declared by hand ---------------------------------------------- */
extern int   open(const char *path, int flags, ...);
extern long  read(int fd, void *buf, size_t n);
extern long  write(int fd, const void *buf, size_t n);
extern int   close(int fd);
extern int   usleep(unsigned usec);
extern char *getenv(const char *name);
extern void *dlsym(void *handle, const char *name);

#define RTLD_DEFAULT ((void *)0)
#define RTLD_NEXT    ((void *)-1)

#define O_RDONLY   0
#define O_WRONLY   1
#define O_CREAT    0100
#define O_TRUNC    01000
#define O_APPEND   02000
#define O_NONBLOCK 04000
#define O_CLOEXEC  02000000

#define DEFAULT_CONFIG "/mnt/SDCARD/App/moonlight/config/layers.cfg"
#define DEFAULT_EVDEV  "/dev/input/event0"
#define DEFAULT_LOG    "/tmp/mlayers.log"

/* SDL / moonlight-common constants */
#define SDL_QUIT_EVT     0x100u
#define SDL_KEYDOWN_EVT  0x300u
#define SDL_TEXTINPUT_EVT 0x303u
#define SDL_EVENT_BYTES  128            /* SDL_Event is 56 bytes; leave room */
#define BUTTON_ACTION_PRESS   7
#define BUTTON_ACTION_RELEASE 8
#define KEY_ACTION_DOWN 3
#define KEY_ACTION_UP   4
#define LI_CTYPE_XBOX   1
#define LI_CCAP_ANALOG_TRIGGERS 1
#define PAD_SUPPORTED   0xF7FFu         /* everything but the Share button */
#define CFG_MAX         (96 * 1024)

/* a struct input_event is two longs of timestamp, then type, code, value */
#define EV_SZ   (2 * sizeof(long) + 8)
#define EV_TYPE (2 * sizeof(long))

typedef int      (*sdl_wait_fn)(void *);
typedef int      (*sdl_waitto_fn)(void *, int);
typedef int      (*sdl_push_fn)(void *);
typedef uint32_t (*sdl_ticks_fn)(void);
typedef int (*li_multi_fn)(uint8_t, uint16_t, int, unsigned char, unsigned char,
                           short, short, short, short);
typedef int (*li_arrival_fn)(uint8_t, uint16_t, uint8_t, uint32_t, uint16_t);
typedef int (*li_key_fn)(short, char, char);
typedef int (*li_move_fn)(short, short);
typedef int (*li_mbtn_fn)(char, int);
typedef int (*li_scroll_fn)(signed char);

enum { S_NEW = 0, S_ACTIVE, S_PASS };

static struct {
    int state;
    int evfd;
    int pad_on;                 /* the profile uses the gamepad            */
    int debug;
    int log_left;               /* bytes of log we may still write         */
    const char *log_path;

    sdl_wait_fn   real_wait;
    sdl_waitto_fn real_waitto;
    sdl_push_fn   push;
    sdl_ticks_fn  ticks;
    li_multi_fn   multi;
    li_arrival_fn arrival;
    li_key_fn     key;
    li_move_fn    move;
    li_mbtn_fn    mbtn;
    li_scroll_fn  scroll;

    ml_engine eng;
    ml_sink   sink;
    int       fast_fail;        /* consecutive instant failures of the wait */
} G;

static ml_config g_cfg;
static char      g_text[CFG_MAX];

/* ---- logging ---------------------------------------------------------------- */
static void put_str(char *buf, size_t *n, size_t cap, const char *s)
{
    while (*s && *n + 1 < cap) buf[(*n)++] = *s++;
}

static void put_int(char *buf, size_t *n, size_t cap, long v)
{
    char tmp[24];
    int t = 0;
    unsigned long u = v < 0 ? 0ul - (unsigned long)v : (unsigned long)v;
    if (v < 0) put_str(buf, n, cap, "-");
    do { tmp[t++] = (char)('0' + (int)(u % 10)); u /= 10; } while (u && t < 23);
    while (t && *n + 1 < cap) buf[(*n)++] = tmp[--t];
}

/* log "a", "b" and optionally a number; the file is created fresh on start-up
 * and capped so a debug session cannot fill /tmp */
static void logmsg(const char *a, const char *b, long num, int with_num)
{
    char line[320];
    size_t n = 0;
    int fd;
    if (!G.log_path || G.log_left <= 0) return;
    put_str(line, &n, sizeof line, "mlayers: ");
    put_str(line, &n, sizeof line, a);
    if (b) put_str(line, &n, sizeof line, b);
    if (with_num) put_int(line, &n, sizeof line, num);
    line[n++] = '\n';
    fd = open(G.log_path, O_WRONLY | O_CREAT | O_APPEND | O_CLOEXEC, 0644);
    if (fd < 0) return;
    if (write(fd, line, n) > 0) G.log_left -= (int)n;
    close(fd);
}
#define LOG(a)         logmsg(a, 0, 0, 0)
#define LOG2(a, b)     logmsg(a, b, 0, 0)
#define LOGN(a, n)     logmsg(a, 0, (long)(n), 1)

/* ---- sink: engine output -> moonlight-common --------------------------------- */
static void k_pad(void *u, const ml_pad_state *s)
{
    (void)u;
    if (!G.pad_on) return;
    G.multi(0, 1, (int)s->buttons, s->lt, s->rt, s->lx, s->ly, s->rx, s->ry);
}

static void k_key(void *u, int vk, int down, int mods)
{
    (void)u;
    G.key((short)(0x8000 | vk), (char)(down ? KEY_ACTION_DOWN : KEY_ACTION_UP), (char)mods);
}

static void k_move(void *u, int dx, int dy)
{
    (void)u;
    if (dx > 32767) dx = 32767;
    if (dx < -32767) dx = -32767;
    if (dy > 32767) dy = 32767;
    if (dy < -32767) dy = -32767;
    G.move((short)dx, (short)dy);
}

static void k_btn(void *u, int b, int down)
{
    (void)u;
    G.mbtn((char)(down ? BUTTON_ACTION_PRESS : BUTTON_ACTION_RELEASE), b);
}

static void k_wheel(void *u, int clicks)
{
    (void)u;
    G.scroll((signed char)clicks);
}

static void k_quit(void *u)
{
    uint64_t ev[SDL_EVENT_BYTES / 8];            /* zeroed, 8-byte aligned */
    uint32_t type = SDL_QUIT_EVT;
    (void)u;
    memset(ev, 0, sizeof ev);
    memcpy(ev, &type, sizeof type);
    G.push(ev);
}

static void k_log(void *u, const char *m) { (void)u; LOG(m); }

/* ---- start-up ----------------------------------------------------------------- */
static int read_file(const char *path, char *buf, size_t cap, size_t *len)
{
    long n;
    size_t used = 0;
    int fd = open(path, O_RDONLY | O_CLOEXEC);
    if (fd < 0) return -1;
    for (;;) {
        n = read(fd, buf + used, cap - used);
        if (n <= 0) break;
        used += (size_t)n;
        if (used >= cap) { close(fd); return -2; }          /* too big */
    }
    close(fd);
    *len = used;
    return 0;
}

static int uses_gamepad(const ml_profile *p)
{
    int l, i;
    for (l = 0; l < p->nlayers; l++) {
        const ml_layer *y = &p->layers[l];
        for (i = 0; i < ML_NBTN; i++)
            if (y->plain[i].kind == ML_ACT_PAD || y->plain[i].kind == ML_ACT_STICK) return 1;
        for (i = 0; i < y->nchords; i++)
            if (y->chords[i].act.kind == ML_ACT_PAD || y->chords[i].act.kind == ML_ACT_STICK) return 1;
    }
    return 0;
}

static void *sym(void *h, const char *name) { return dlsym(h, name); }

static void shim_init(void)
{
    const char *cfgpath, *evpath, *env;
    size_t len = 0;
    int r;
    char err[160];
    const ml_profile *prof;

    G.state = S_PASS;                      /* until proven otherwise */
    G.evfd = -1;
    G.log_path = getenv("MLAYERS_LOG");
    if (!G.log_path || !G.log_path[0]) G.log_path = DEFAULT_LOG;
    G.log_left = 64 * 1024;
    {   /* start a fresh log */
        int fd = open(G.log_path, O_WRONLY | O_CREAT | O_TRUNC | O_CLOEXEC, 0644);
        if (fd >= 0) close(fd);
    }
    env = getenv("MLAYERS_DEBUG");
    G.debug = env && env[0] && env[0] != '0';

    G.real_wait   = (sdl_wait_fn)sym(RTLD_NEXT, "SDL_WaitEvent");
    G.real_waitto = (sdl_waitto_fn)sym(RTLD_NEXT, "SDL_WaitEventTimeout");
    if (!G.real_wait) { LOG("SDL_WaitEvent not found - nothing to do"); return; }

    cfgpath = getenv("MLAYERS_CONFIG");
    if (!cfgpath || !cfgpath[0]) cfgpath = DEFAULT_CONFIG;
    r = read_file(cfgpath, g_text, sizeof g_text, &len);
    if (r == -1) { LOG2("no config, stock behaviour: ", cfgpath); return; }
    if (r == -2) { LOG2("config too large, stock behaviour: ", cfgpath); return; }
    if (ml_config_parse(g_text, len, &g_cfg, err, sizeof err) != 0) {
        LOG2("config error, stock behaviour: ", err);
        return;
    }
    if (!g_cfg.enabled) { LOG("disabled in config, stock behaviour"); return; }
    prof = ml_config_active(&g_cfg);
    if (!prof) { LOG("no active profile, stock behaviour"); return; }

    G.push    = (sdl_push_fn)sym(RTLD_DEFAULT, "SDL_PushEvent");
    G.ticks   = (sdl_ticks_fn)sym(RTLD_DEFAULT, "SDL_GetTicks");
    G.multi   = (li_multi_fn)sym(RTLD_DEFAULT, "LiSendMultiControllerEvent");
    G.arrival = (li_arrival_fn)sym(RTLD_DEFAULT, "LiSendControllerArrivalEvent");
    G.key     = (li_key_fn)sym(RTLD_DEFAULT, "LiSendKeyboardEvent");
    G.move    = (li_move_fn)sym(RTLD_DEFAULT, "LiSendMouseMoveEvent");
    G.mbtn    = (li_mbtn_fn)sym(RTLD_DEFAULT, "LiSendMouseButtonEvent");
    G.scroll  = (li_scroll_fn)sym(RTLD_DEFAULT, "LiSendScrollEvent");
    if (!G.real_waitto || !G.push || !G.ticks || !G.multi || !G.arrival ||
        !G.key || !G.move || !G.mbtn || !G.scroll) {
        LOG("a required SDL / moonlight-common function is missing, stock behaviour");
        return;
    }

    evpath = getenv("MLAYERS_EVDEV");
    if (!evpath || !evpath[0]) evpath = DEFAULT_EVDEV;
    G.evfd = open(evpath, O_RDONLY | O_NONBLOCK | O_CLOEXEC);
    if (G.evfd < 0) { LOG2("cannot open the button device, stock behaviour: ", evpath); return; }

    memset(&G.sink, 0, sizeof G.sink);
    G.sink.pad = k_pad;   G.sink.key = k_key;       G.sink.mouse_move = k_move;
    G.sink.mouse_button = k_btn; G.sink.mouse_wheel = k_wheel;
    G.sink.quit = k_quit; G.sink.log = k_log;
    ml_engine_init(&G.eng, prof, &G.sink);

    G.pad_on = uses_gamepad(prof);
    if (G.pad_on) {
        G.arrival(0, 1, LI_CTYPE_XBOX, PAD_SUPPORTED, LI_CCAP_ANALOG_TRIGGERS);
        ml_pad_flush(&G.eng, 1);                    /* neutral pad */
    }
    G.state = S_ACTIVE;
    LOG2("active, profile: ", prof->name);
    LOG2("config: ", cfgpath);
    LOG(G.pad_on ? "gamepad: yes" : "gamepad: no (keyboard/mouse only)");
}

/* ---- the interposed call --------------------------------------------------------- */
static void pump_buttons(uint32_t now)
{
    unsigned char buf[EV_SZ * 32];
    for (;;) {
        long n = read(G.evfd, buf, sizeof buf);
        size_t off;
        if (n <= 0) return;
        for (off = 0; off + EV_SZ <= (size_t)n; off += EV_SZ) {
            uint16_t type, code;
            int32_t value;
            int b;
            memcpy(&type, buf + off + EV_TYPE, 2);
            memcpy(&code, buf + off + EV_TYPE + 2, 2);
            memcpy(&value, buf + off + EV_TYPE + 4, 4);
            if (type != 1 || value == 2) continue;          /* EV_KEY, not auto-repeat */
            b = ml_btn_from_evdev(code);
            if (b < 0) continue;
            if (G.debug) { logmsg(value ? "down " : "up   ", ml_btn_name(b), 0, 0); }
            ml_engine_button(&G.eng, b, value != 0, now);
        }
        if ((size_t)n < sizeof buf) return;
    }
}

__attribute__((visibility("default")))
int SDL_WaitEvent(void *event)
{
    if (G.state == S_NEW) shim_init();
    if (G.state != S_ACTIVE) return G.real_wait ? G.real_wait(event) : 0;

    for (;;) {
        uint32_t t0 = G.ticks(), t1;
        int got;
        pump_buttons(t0);
        ml_engine_tick(&G.eng, t0);

        got = G.real_waitto(event, 4);
        t1 = G.ticks();
        if (got) {
            uint32_t type;
            G.fast_fail = 0;
            memcpy(&type, event, 4);
            if (type >= SDL_KEYDOWN_EVT && type <= SDL_TEXTINPUT_EVT) continue;   /* swallow */
            return 1;
        }
        /* The wait returns 0 both on a timeout (takes the 4 ms) and on an error
         * (instant).  A long run of instant failures means the real call would
         * have returned 0 for good, so do the same instead of spinning. */
        if ((uint32_t)(t1 - t0) < 2u) {
            if (++G.fast_fail >= 100) {
                LOG("SDL_WaitEventTimeout keeps failing - handing back to the app");
                return 0;
            }
            usleep(2000);
        } else {
            G.fast_fail = 0;
        }
    }
}
