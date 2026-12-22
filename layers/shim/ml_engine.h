/*
 * ml_engine.h - the layer engine and the layers.cfg parser.
 *
 * Pure logic: no I/O, no libc beyond memset/memcpy/memcmp, integer maths only.
 * It is compiled natively for the unit tests and freestanding for the Miyoo.
 *
 * Model (Steam "action layers" style):
 *   - a profile has one base layer plus overlay layers;
 *   - an overlay can be switched on/off by any binding (usually a chord such as
 *     MENU+X), as a toggle, while a button is held, or exclusively;
 *   - a layer only lists the buttons it overrides - everything else falls
 *     through to the layer below;
 *   - a binding decided at press time is the one released at release time, so
 *     switching layers while holding a button never leaves anything stuck.
 *
 * SPDX-License-Identifier: GPL-3.0-or-later
 */
#ifndef ML_ENGINE_H
#define ML_ENGINE_H

#include <stddef.h>
#include <stdint.h>

/* ---- physical buttons of the Miyoo Mini Plus ---------------------------- */
enum {
    MB_UP, MB_DOWN, MB_LEFT, MB_RIGHT,
    MB_A, MB_B, MB_X, MB_Y,
    MB_L1, MB_R1, MB_L2, MB_R2,
    MB_SELECT, MB_START, MB_MENU,
    ML_NBTN
};

/* ---- gamepad buttons we can press on the host --------------------------- */
enum {
    PB_A, PB_B, PB_X, PB_Y, PB_LB, PB_RB, PB_BACK, PB_START, PB_GUIDE,
    PB_LS, PB_RS, PB_UP, PB_DOWN, PB_LEFT, PB_RIGHT,
    PB_LT, PB_RT,                         /* digital press of a trigger */
    PB_COUNT
};

enum { ST_LEFT = 0, ST_RIGHT = 1 };
enum { DIR_UP, DIR_DOWN, DIR_LEFT, DIR_RIGHT };
enum { MBTN_LEFT = 1, MBTN_MIDDLE = 2, MBTN_RIGHT = 3, MBTN_X1 = 4, MBTN_X2 = 5 };

enum {
    ML_ACT_UNSET = 0,   /* transparent: fall through to the layer below   */
    ML_ACT_NONE,        /* button disabled on this layer                  */
    ML_ACT_PAD,         /* a = PB_*                                       */
    ML_ACT_STICK,       /* a = ST_*, b = DIR_*, pct = 1..100              */
    ML_ACT_MMOVE,       /* b = DIR_*, pct = 1..100 (cursor speed)         */
    ML_ACT_MBTN,        /* a = MBTN_*                                     */
    ML_ACT_MWHEEL,      /* b = DIR_UP / DIR_DOWN                          */
    ML_ACT_KEY,         /* vk + kmods (ML_MOD_* combo held with the key)  */
    ML_ACT_LAYER        /* a = ML_LOP_*, lname / layer                    */
};

enum { ML_LOP_TOGGLE, ML_LOP_HOLD, ML_LOP_ON, ML_LOP_OFF, ML_LOP_ONLY, ML_LOP_RESET };

#define ML_NAME        24
#define ML_MAXLAYERS   10
#define ML_MAXCHORDS   20
#define ML_MAXPROFILES 6

typedef struct {
    uint8_t  kind;
    uint8_t  a, b, pct;
    uint8_t  kmods;
    uint16_t vk;
    int8_t   layer;                 /* resolved index for ML_ACT_LAYER */
    uint16_t line;                  /* source line, for error messages */
    char     lname[ML_NAME];        /* layer name as written          */
} ml_action;

typedef struct {
    uint8_t   mod;                  /* modifier button */
    uint8_t   btn;                  /* trigger button  */
    ml_action act;
} ml_chord;

typedef struct {
    char      name[ML_NAME];
    char      group[ML_NAME];       /* "" = no exclusive group */
    ml_action plain[ML_NBTN];
    int       nchords;
    ml_chord  chords[ML_MAXCHORDS];
} ml_layer;

typedef struct {
    char     name[ML_NAME];
    int      mouse_speed;           /* px/s at 100%            (default 500) */
    int      mouse_accel;           /* 1 = ramp up from slow   (default 1)   */
    int      wheel_rate;            /* clicks/s while held     (default 8)   */
    uint32_t modmask;               /* bit per MB_*            (default MENU)*/
    int      nlayers;
    ml_layer layers[ML_MAXLAYERS];  /* layers[0] is the base layer */
} ml_profile;

typedef struct {
    int        enabled;
    char       active[ML_NAME];
    int        nprofiles;
    ml_profile profiles[ML_MAXPROFILES];
} ml_config;

/* ---- names -------------------------------------------------------------- */
const char *ml_btn_name(int btn);
int         ml_btn_lookup(const char *upper_name);          /* -1 unknown */
const char *ml_padbtn_name(int pb);
int         ml_padbtn_lookup(const char *upper_name);

/* Linux evdev key code of a physical button (0 for unknown) and back. */
int         ml_btn_evdev_code(int btn);
int         ml_btn_from_evdev(int code);                    /* -1 unknown */

/* ---- config ------------------------------------------------------------- */
/* Returns 0 on success; otherwise -1 with "line N: message" in err. */
int  ml_config_parse(const char *text, size_t len, ml_config *cfg,
                     char *err, size_t errlen);
const ml_profile *ml_config_active(const ml_config *cfg);

/* ---- engine ------------------------------------------------------------- */
typedef struct {
    uint32_t buttons;               /* Limelight button flags            */
    uint8_t  lt, rt;
    int16_t  lx, ly, rx, ry;        /* stick Y: positive = up            */
} ml_pad_state;

typedef struct {
    void *user;
    void (*pad)(void *u, const ml_pad_state *s);
    void (*key)(void *u, int vk, int down, int modifiers);
    void (*mouse_move)(void *u, int dx, int dy);
    void (*mouse_button)(void *u, int button, int down);
    void (*mouse_wheel)(void *u, int clicks);
    void (*quit)(void *u);
    void (*log)(void *u, const char *msg);       /* optional */
} ml_sink;

#define ML_TAP_MS   80
#define ML_MAXTAPS  4

typedef struct {
    ml_action act;
    uint8_t   state;                /* ML_HELD_* */
    int8_t    hold_layer;
} ml_held;

typedef struct {
    ml_action act;
    uint32_t  due;
} ml_tap;

typedef struct {
    const ml_profile *prof;
    ml_sink           sink;

    uint8_t  down[ML_NBTN];
    uint8_t  mod_used[ML_NBTN];
    ml_held  held[ML_NBTN];

    uint32_t layer_seq[ML_MAXLAYERS];   /* 0 = inactive (base is implicit) */
    uint32_t seq;

    uint8_t  pad_ref[PB_COUNT];
    int      stick[2][2];               /* [stick][x=0,y=1] summed percent */
    ml_pad_state last_pad;

    uint8_t  key_ref[256];
    uint8_t  mouse_ref[6];
    int      mv_x, mv_y;                /* summed percent */
    uint32_t move_start;
    int32_t  acc_x, acc_y;              /* micro-pixels   */
    uint8_t  wheel_up, wheel_dn;
    uint32_t wheel_next;

    ml_tap   taps[ML_MAXTAPS];
    uint32_t last_tick;
    int      have_tick;
    int      quit_sent;
    uint32_t now;
} ml_engine;

void ml_engine_init(ml_engine *e, const ml_profile *p, const ml_sink *sink);
void ml_engine_button(ml_engine *e, int btn, int down, uint32_t now_ms);
void ml_engine_tick(ml_engine *e, uint32_t now_ms);
void ml_engine_release_all(ml_engine *e);
int  ml_engine_layer_active(const ml_engine *e, int layer);   /* base is always 1 */
void ml_pad_flush(ml_engine *e, int force);

#endif
