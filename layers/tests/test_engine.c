/* Engine tests: the three layering examples from the feature request, plus the
 * edge cases a layer system gets wrong (stuck buttons, chords, groups...).
 * SPDX-License-Identifier: GPL-3.0-or-later */
#include "harness.h"

static const char *CONTROLLER =
"mlayers 1\n"
"active \"Controller\"\n"
"profile \"Controller\"\n"
"  mouse_speed 500\n"
"  mouse_accel 0\n"
"  wheel_rate 8\n"
"  modifiers MENU\n"
"  layer \"Base\"\n"
"    base\n"
"    bind A pad A\n"
"    bind B pad B\n"
"    bind X pad X\n"
"    bind Y pad Y\n"
"    bind UP pad UP\n"
"    bind DOWN pad DOWN\n"
"    bind LEFT pad LEFT\n"
"    bind RIGHT pad RIGHT\n"
"    bind L1 pad LB\n"
"    bind R1 pad RB\n"
"    bind L2 pad LT\n"
"    bind R2 pad RT\n"
"    bind START pad START\n"
"    bind SELECT pad BACK\n"
"    bind MENU pad GUIDE\n"
"    bind MENU+X layer toggle \"Camera\"\n"
"    bind MENU+UP layer toggle \"Move\"\n"
"    bind MENU+R1 layer toggle \"Mouse\"\n"
"  layer \"Camera\"\n"
"    group face\n"
"    bind X stick R up\n"
"    bind B stick R down\n"
"    bind A stick R right\n"
"    bind Y stick R left\n"
"  layer \"Move\"\n"
"    group dpad\n"
"    bind UP stick L up\n"
"    bind DOWN stick L down\n"
"    bind LEFT stick L left\n"
"    bind RIGHT stick L right\n"
"  layer \"Mouse\"\n"
"    group dpad\n"
"    bind UP mouse move up\n"
"    bind DOWN mouse move down\n"
"    bind LEFT mouse move left\n"
"    bind RIGHT mouse move right\n"
"    bind L2 mouse click left\n"
"    bind R2 mouse click right\n"
"    bind R1 mouse wheel up\n"
"    bind L1 mouse wheel down\n";

static ml_engine E;
static uint32_t T;

static void setup(const char *text)
{
    ml_sink s = rec_sink();
    CHECK(load_cfg(text) == 0, "config must parse");
    ml_engine_init(&E, ml_config_active(&g_cfg), &s);
    rec_take();
    T = 1000;
    ml_engine_tick(&E, T);
}
static void P(int b) { ml_engine_button(&E, b, 1, T); }
static void R(int b) { ml_engine_button(&E, b, 0, T); }
static void W(int ms)
{
    int end = (int)T + ms;
    while ((int)T < end) { T += 4; ml_engine_tick(&E, T); }
}

#define PAD0 "pad[0000 lt0 rt0 L0,0 R0,0]"

static void test_base_layer(void)
{
    puts("base layer passes buttons as a controller");
    setup(CONTROLLER);
    P(MB_A);  CHECK_STR("A down", rec_take(), "pad[1000 lt0 rt0 L0,0 R0,0]");
    P(MB_X);  CHECK_STR("A+X", rec_take(), "pad[5000 lt0 rt0 L0,0 R0,0]");
    R(MB_A);  CHECK_STR("A up", rec_take(), "pad[4000 lt0 rt0 L0,0 R0,0]");
    R(MB_X);  CHECK_STR("X up", rec_take(), PAD0);
    P(MB_L2); CHECK_STR("LT", rec_take(), "pad[0000 lt255 rt0 L0,0 R0,0]");
    P(MB_R2); CHECK_STR("RT", rec_take(), "pad[0000 lt255 rt255 L0,0 R0,0]");
    R(MB_L2); R(MB_R2); rec_take();
    P(MB_START);  CHECK_STR("start", rec_take(), "pad[0010 lt0 rt0 L0,0 R0,0]");
    R(MB_START);  rec_take();
    P(MB_SELECT); CHECK_STR("select=back", rec_take(), "pad[0020 lt0 rt0 L0,0 R0,0]");
    R(MB_SELECT); rec_take();
}

static void test_camera_layer(void)
{
    puts("MENU+X: face buttons become the camera stick");
    setup(CONTROLLER);
    P(MB_MENU); CHECK_STR("menu pending", rec_take(), "");
    P(MB_X);    CHECK_STR("chord swallowed", rec_take(), "");
    R(MB_X);    CHECK_STR("chord release silent", rec_take(), "");
    R(MB_MENU); W(200);
    CHECK_STR("no guide tap after a chord", rec_take(), "");
    CHECK(ml_engine_layer_active(&E, 1), "camera on");

    P(MB_X); CHECK_STR("X = camera up", rec_take(), "pad[0000 lt0 rt0 L0,0 R0,32767]");
    R(MB_X); CHECK_STR("X up", rec_take(), PAD0);
    P(MB_B); CHECK_STR("B = camera down", rec_take(), "pad[0000 lt0 rt0 L0,0 R0,-32767]");
    R(MB_B); rec_take();
    P(MB_A); CHECK_STR("A = camera right", rec_take(), "pad[0000 lt0 rt0 L0,0 R32767,0]");
    R(MB_A); rec_take();
    P(MB_Y); CHECK_STR("Y = camera left", rec_take(), "pad[0000 lt0 rt0 L0,0 R-32767,0]");
    P(MB_X); CHECK_STR("Y+X = up-left stays in the circle", rec_take(), "pad[0000 lt0 rt0 L0,0 R-23169,23169]");
    R(MB_Y); R(MB_X); rec_take();

    /* buttons not mentioned by the layer fall through to the base layer */
    P(MB_START); CHECK_STR("start falls through", rec_take(), "pad[0010 lt0 rt0 L0,0 R0,0]");
    R(MB_START); rec_take();

    /* toggle back */
    P(MB_MENU); P(MB_X); R(MB_X); R(MB_MENU); W(200);
    CHECK_STR("toggle off silent", rec_take(), "");
    CHECK(!ml_engine_layer_active(&E, 1), "camera off");
    P(MB_X); CHECK_STR("X is X again", rec_take(), "pad[4000 lt0 rt0 L0,0 R0,0]");
    R(MB_X); rec_take();
}

static void test_dpad_layer(void)
{
    puts("MENU+UP: the D-pad drives the movement stick");
    setup(CONTROLLER);
    P(MB_UP); CHECK_STR("normal dpad", rec_take(), "pad[0001 lt0 rt0 L0,0 R0,0]");
    R(MB_UP); rec_take();
    P(MB_MENU); P(MB_UP); R(MB_UP); R(MB_MENU); W(200); rec_take();
    P(MB_UP);    CHECK_STR("dpad up = stick up", rec_take(), "pad[0000 lt0 rt0 L0,32767 R0,0]");
    P(MB_RIGHT); CHECK_STR("diagonal", rec_take(), "pad[0000 lt0 rt0 L23169,23169 R0,0]");
    R(MB_UP);    CHECK_STR("release one", rec_take(), "pad[0000 lt0 rt0 L32767,0 R0,0]");
    R(MB_RIGHT); rec_take();
    P(MB_LEFT); P(MB_RIGHT);
    CHECK_STR("opposite directions cancel", rec_take(),
              "pad[0000 lt0 rt0 L-32767,0 R0,0];pad[0000 lt0 rt0 L0,0 R0,0]");
    R(MB_LEFT); R(MB_RIGHT); rec_take();
}

static void test_mouse_mode(void)
{
    puts("MENU+R1: mouse mode");
    setup(CONTROLLER);
    P(MB_MENU); P(MB_R1); R(MB_R1); R(MB_MENU); W(200);
    CHECK_STR("entering mouse mode is silent", rec_take(), "");

    P(MB_RIGHT); W(100); R(MB_RIGHT);
    {
        /* 500 px/s for ~100 ms is about 50 px, emitted as small steps */
        const char *log = rec_take();
        int total = 0, dx;
        const char *p = log;
        while ((p = strstr(p, "move[")) != NULL) { if (sscanf(p, "move[%d,0]", &dx) == 1) total += dx; p += 5; }
        CHECK(total >= 47 && total <= 53, "moved %d px, expected about 50 (%s)", total, log);
        CHECK(strstr(log, "pad[") == NULL, "no pad output in mouse mode");
    }
    W(40); CHECK_STR("stops when released", rec_take(), "");

    P(MB_UP); W(100); R(MB_UP);
    {
        const char *log = rec_take();
        int total = 0, dy;
        const char *p = log;
        while ((p = strstr(p, "move[0,")) != NULL) { if (sscanf(p, "move[0,%d]", &dy) == 1) total += dy; p += 5; }
        CHECK(total <= -47 && total >= -53, "up moved %d px (%s)", total, log);
    }

    P(MB_L2); CHECK_STR("LT = left click", rec_take(), "mbtn[1 dn]");
    R(MB_L2); CHECK_STR("release", rec_take(), "mbtn[1 up]");
    P(MB_R2); CHECK_STR("RT = right click", rec_take(), "mbtn[3 dn]");
    R(MB_R2); CHECK_STR("release", rec_take(), "mbtn[3 up]");

    P(MB_R1); CHECK_STR("RB = scroll up", rec_take(), "wheel[1]");
    W(290);   CHECK_STR("no repeat before the delay", rec_take(), "");
    W(20);    CHECK_STR("first repeat", rec_take(), "wheel[1]");
    W(130);   CHECK_STR("repeats at wheel_rate", rec_take(), "wheel[1]");
    R(MB_R1); W(300); CHECK_STR("stops", rec_take(), "");
    P(MB_L1); CHECK_STR("LB = scroll down", rec_take(), "wheel[-1]");
    R(MB_L1); rec_take();

    /* A and the other base buttons still reach the controller */
    P(MB_A); CHECK_STR("A falls through to the pad", rec_take(), "pad[1000 lt0 rt0 L0,0 R0,0]");
    R(MB_A); rec_take();

    /* leave mouse mode with the same chord (it lives in the base layer) */
    P(MB_MENU); P(MB_R1); R(MB_R1); R(MB_MENU); W(200); rec_take();
    P(MB_UP); CHECK_STR("dpad is a dpad again", rec_take(), "pad[0001 lt0 rt0 L0,0 R0,0]");
    R(MB_UP); rec_take();
}

static void test_groups(void)
{
    puts("exclusive groups: mouse mode replaces the movement stick");
    setup(CONTROLLER);
    P(MB_MENU); P(MB_UP); R(MB_UP); R(MB_MENU); W(100);
    CHECK(ml_engine_layer_active(&E, 2), "move on");
    P(MB_MENU); P(MB_R1); R(MB_R1); R(MB_MENU); W(100);
    CHECK(ml_engine_layer_active(&E, 3), "mouse on");
    CHECK(!ml_engine_layer_active(&E, 2), "move switched off by the shared group");
    /* camera is in another group and can be on at the same time */
    P(MB_MENU); P(MB_X); R(MB_X); R(MB_MENU); W(100);
    CHECK(ml_engine_layer_active(&E, 1) && ml_engine_layer_active(&E, 3), "camera + mouse together");
    rec_take();
    P(MB_A); CHECK_STR("A is camera right", rec_take(), "pad[0000 lt0 rt0 L0,0 R32767,0]");
    R(MB_A); rec_take();
    P(MB_RIGHT); W(50); R(MB_RIGHT);
    CHECK(strstr(rec_take(), "move[") != NULL, "dpad moves the cursor");
}

static void test_no_stuck_buttons(void)
{
    puts("switching layers while a button is held never leaves it stuck");
    setup(CONTROLLER);
    P(MB_A); rec_take();                      /* A held as pad A */
    P(MB_MENU); P(MB_X); R(MB_X); R(MB_MENU); /* camera on while A is down */
    W(200); rec_take();
    R(MB_A);
    CHECK_STR("A released as pad A", rec_take(), PAD0);
    P(MB_A);  CHECK_STR("next A press is camera", rec_take(), "pad[0000 lt0 rt0 L0,0 R32767,0]");
    P(MB_MENU); P(MB_X); R(MB_X); R(MB_MENU); W(200);     /* camera off while A held */
    R(MB_A);
    CHECK_STR("camera A released correctly", rec_take(), PAD0);
}

static void test_menu_tap(void)
{
    puts("MENU on its own is a tap of its base binding");
    setup(CONTROLLER);
    P(MB_MENU); R(MB_MENU);
    CHECK_STR("nothing yet", rec_take(), "pad[0400 lt0 rt0 L0,0 R0,0]");
    W(60); CHECK_STR("still held", rec_take(), "");
    W(40); CHECK_STR("guide released after the tap", rec_take(), PAD0);
    /* holding another button with MENU that has no chord: plain press, no guide tap */
    P(MB_MENU); P(MB_START); R(MB_START); R(MB_MENU); W(200);
    CHECK_STR("start passes, guide suppressed", rec_take(),
              "pad[0010 lt0 rt0 L0,0 R0,0];" PAD0);
}

static void test_quit(void)
{
    puts("MENU+SELECT quits and releases everything");
    setup(CONTROLLER);
    P(MB_A); rec_take();
    P(MB_MENU); P(MB_SELECT);
    CHECK_STR("quit", rec_take(), PAD0 ";quit");
    R(MB_MENU); R(MB_SELECT); W(200);
    CHECK_STR("silent afterwards", rec_take(), "");
    /* order reversed */
    P(MB_SELECT); rec_take(); P(MB_MENU);
    CHECK(strstr(rec_take(), "quit") != NULL, "SELECT then MENU also quits");
    R(MB_MENU); R(MB_SELECT);
}

static const char *KEYS =
"mlayers 1\n"
"profile \"Keys\"\n"
"  modifiers MENU SELECT\n"
"  layer \"Base\"\n"
"    base\n"
"    bind A key SPACE\n"
"    bind B key C-S-ESC\n"
"    bind X key W-D\n"
"    bind SELECT key M\n"
"    bind MENU+Y key ESC\n"
"    bind SELECT+X key C-S-A-Q\n"
"    bind MENU+L1 layer hold \"Shift\"\n"
"  layer \"Shift\"\n"
"    bind A key F5\n"
"    bind UP none\n"
"  layer \"Other\"\n"
"    bind UP key UP\n";

static void test_keys(void)
{
    puts("keyboard bindings, combos, tap and hold");
    setup(KEYS);
    P(MB_A); CHECK_STR("space down", rec_take(), "key[SPACE dn m0]");
    R(MB_A); CHECK_STR("space up", rec_take(), "key[SPACE up m0]");
    P(MB_B);
    CHECK_STR("ctrl+shift+esc down", rec_take(), "key[LCTRL dn m2];key[LSHIFT dn m3];key[ESC dn m3]");
    R(MB_B);
    CHECK_STR("released in reverse", rec_take(), "key[ESC up m3];key[LSHIFT up m2];key[LCTRL up m0]");
    P(MB_X); CHECK_STR("win+d", rec_take(), "key[LWIN dn m8];key[D dn m8]");
    R(MB_X); rec_take();

    /* SELECT is a modifier here: tapping it sends M, SELECT+X sends Ctrl+Shift+Alt+Q */
    P(MB_SELECT); CHECK_STR("select waits", rec_take(), "");
    R(MB_SELECT); CHECK_STR("tap sends M", rec_take(), "key[M dn m0]");
    W(100); CHECK_STR("and releases it", rec_take(), "key[M up m0]");
    P(MB_SELECT); P(MB_X);
    CHECK_STR("select+x chord", rec_take(), "key[LCTRL dn m2];key[LSHIFT dn m3];key[LALT dn m7];key[Q dn m7]");
    R(MB_X); R(MB_SELECT); rec_take(); W(100);
    CHECK_STR("select tap suppressed after chord", rec_take(), "");

    P(MB_MENU); P(MB_Y); CHECK_STR("menu+y = esc", rec_take(), "key[ESC dn m0]");
    R(MB_Y); R(MB_MENU); rec_take(); W(100);

    /* hold layer: active only while the trigger is down */
    P(MB_MENU); P(MB_L1); R(MB_MENU);
    CHECK(ml_engine_layer_active(&E, 1), "hold layer active while L1 is down");
    P(MB_A); CHECK_STR("A is F5 in the hold layer", rec_take(), "key[F5 dn m0]");
    R(MB_A); rec_take();
    R(MB_L1);
    CHECK(!ml_engine_layer_active(&E, 1), "hold layer off after release");
    P(MB_A); CHECK_STR("A is space again", rec_take(), "key[SPACE dn m0]");
    R(MB_A); rec_take();
}

static void test_none_and_transparent(void)
{
    puts("'none' blocks fall-through, unlisted buttons fall through");
    setup(
"mlayers 1\n"
"profile \"P\"\n"
"  layer \"Base\"\n"
"    bind UP pad UP\n"
"    bind A pad A\n"
"    bind MENU+START layer toggle \"L\"\n"
"  layer \"L\"\n"
"    bind UP none\n");
    P(MB_MENU); P(MB_START); R(MB_START); R(MB_MENU); W(100); rec_take();
    P(MB_UP); CHECK_STR("blocked", rec_take(), ""); R(MB_UP);
    CHECK_STR("still silent", rec_take(), "");
    P(MB_A);  CHECK_STR("A falls through", rec_take(), "pad[1000 lt0 rt0 L0,0 R0,0]");
    R(MB_A);  rec_take();
    P(MB_B);  CHECK_STR("unbound button does nothing", rec_take(), ""); R(MB_B);
}

static void test_layer_ops(void)
{
    puts("layer on/off/only/reset");
    setup(
"mlayers 1\n"
"profile \"P\"\n"
"  layer \"Base\"\n"
"    bind A layer on \"One\"\n"
"    bind B layer on \"Two\"\n"
"    bind X layer only \"Two\"\n"
"    bind Y layer off \"One\"\n"
"    bind START layer reset\n"
"  layer \"One\"\n"
"    bind UP key A\n"
"  layer \"Two\"\n"
"    bind UP key B\n");
    P(MB_A); R(MB_A); P(MB_B); R(MB_B);
    P(MB_UP); CHECK_STR("most recent layer wins", rec_take(), "key[B dn m0]"); R(MB_UP); rec_take();
    P(MB_Y); R(MB_Y);
    CHECK(!ml_engine_layer_active(&E, 1) && ml_engine_layer_active(&E, 2), "one off, two on");
    P(MB_A); R(MB_A); P(MB_X); R(MB_X);
    CHECK(!ml_engine_layer_active(&E, 1) && ml_engine_layer_active(&E, 2), "only two");
    P(MB_START); R(MB_START);
    CHECK(!ml_engine_layer_active(&E, 1) && !ml_engine_layer_active(&E, 2), "reset");
}

static void test_release_all(void)
{
    puts("release_all clears every output");
    setup(CONTROLLER);
    P(MB_A); P(MB_L2); P(MB_MENU); P(MB_UP); R(MB_UP); R(MB_MENU); P(MB_A);
    rec_take();
    ml_engine_release_all(&E);
    {
        const char *l = rec_take();
        CHECK(strstr(l, "pad[0000 lt0 rt0 L0,0 R0,0]") != NULL, "neutral pad sent: %s", l);
    }
}

static void test_overlay_chords(void)
{
    static const char *CFG =
    "mlayers 1\nprofile \"P\"\n"
    "  layer \"Base\"\n    base\n"
    "    bind MENU pad GUIDE\n"
    "    bind MENU+X layer toggle \"Ov\"\n"
    "    bind MENU+Y pad Y\n"
    "  layer \"Ov\"\n"
    "    bind MENU+B pad B\n"
    "    bind MENU+Y pad X\n";
    puts("chords defined on an overlay layer");
    setup(CFG);
    P(MB_MENU); P(MB_B); CHECK_STR("overlay chord is inactive while its layer is off", rec_take(), "");
    R(MB_B); P(MB_Y); CHECK_STR("base chord", rec_take(), "pad[8000 lt0 rt0 L0,0 R0,0]");
    R(MB_Y); R(MB_MENU); rec_take();

    P(MB_MENU); P(MB_X); R(MB_X); R(MB_MENU); rec_take();
    CHECK(ml_engine_layer_active(&E, 1), "overlay on");
    P(MB_MENU); P(MB_B); CHECK_STR("overlay-only chord works", rec_take(), "pad[2000 lt0 rt0 L0,0 R0,0]");
    R(MB_B); rec_take();
    P(MB_Y); CHECK_STR("overlay chord overrides the base chord", rec_take(), "pad[4000 lt0 rt0 L0,0 R0,0]");
    R(MB_Y); R(MB_MENU); rec_take(); W(100); rec_take();
}

static void test_mouse_speed(void)
{
    static const char *CFG =
    "mlayers 1\nprofile \"P\"\n  mouse_speed 1000\n  mouse_accel 0\n"
    "  layer \"Base\"\n    base\n"
    "    bind UP mouse move up\n    bind RIGHT mouse move right\n    bind LEFT mouse move left 50\n";
    static const char *ACCEL =
    "mlayers 1\nprofile \"P\"\n  mouse_speed 1000\n  mouse_accel 1\n"
    "  layer \"Base\"\n    base\n    bind RIGHT mouse move right\n";
    int total, dx, dy, tx, ty;
    const char *p, *log;

    puts("mouse speed: diagonals, percent, acceleration ramp");
    setup(CFG);
    P(MB_UP); P(MB_RIGHT); W(100); R(MB_UP); R(MB_RIGHT);
    log = rec_take(); tx = ty = 0; p = log;
    while ((p = strstr(p, "move[")) != NULL) { if (sscanf(p, "move[%d,%d]", &dx, &dy) == 2) { tx += dx; ty += dy; } p += 5; }
    CHECK(tx >= 66 && tx <= 75 && ty <= -66 && ty >= -75, "diagonal moved %d,%d, expected about 71,-71 (%s)", tx, ty, log);

    P(MB_LEFT); W(100); R(MB_LEFT);
    log = rec_take(); total = 0; p = log;
    while ((p = strstr(p, "move[")) != NULL) { if (sscanf(p, "move[%d,%d]", &dx, &dy) == 2) total += dx; p += 5; }
    CHECK(total <= -47 && total >= -53, "50%% binding moved %d px, expected about -50", total);

    setup(ACCEL);
    P(MB_RIGHT); W(100);
    log = rec_take(); total = 0; p = log;
    while ((p = strstr(p, "move[")) != NULL) { if (sscanf(p, "move[%d,%d]", &dx, &dy) == 2) total += dx; p += 5; }
    CHECK(total >= 29 && total <= 36, "first 100 ms with acceleration moved %d px, expected about 32", total);
    W(500); rec_take();
    W(100);
    log = rec_take(); total = 0; p = log;
    while ((p = strstr(p, "move[")) != NULL) { if (sscanf(p, "move[%d,%d]", &dx, &dy) == 2) total += dx; p += 5; }
    CHECK(total >= 95 && total <= 105, "full speed moved %d px per 100 ms, expected about 100", total);
    R(MB_RIGHT); rec_take();
}

static void test_shared_key(void)
{
    static const char *CFG =
    "mlayers 1\nprofile \"P\"\n  layer \"Base\"\n    base\n"
    "    bind A key SPACE\n    bind B key SPACE\n";
    puts("two buttons bound to the same key");
    setup(CFG);
    P(MB_A); CHECK_STR("first press sends the key", rec_take(), "key[SPACE dn m0]");
    P(MB_B); CHECK_STR("second press adds nothing", rec_take(), "");
    R(MB_A); CHECK_STR("still held by the other button", rec_take(), "");
    R(MB_B); CHECK_STR("released when the last one lets go", rec_take(), "key[SPACE up m0]");
}

int main(void)
{
    test_base_layer();
    test_camera_layer();
    test_dpad_layer();
    test_mouse_mode();
    test_groups();
    test_no_stuck_buttons();
    test_menu_tap();
    test_quit();
    test_keys();
    test_none_and_transparent();
    test_layer_ops();
    test_release_all();
    test_overlay_chords();
    test_mouse_speed();
    test_shared_key();
    return finish("test_engine");
}
