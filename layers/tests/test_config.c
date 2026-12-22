/* Config parser tests. SPDX-License-Identifier: GPL-3.0-or-later */
#include "harness.h"

static const char *HDR = "mlayers 1\n";

static int parse(const char *text, char *err, size_t n)
{
    ml_config *c = &g_cfg;
    return ml_config_parse(text, strlen(text), c, err, n);
}

static void expect_err(const char *name, const char *text, const char *want)
{
    char err[200];
    int r = parse(text, err, sizeof err);
    CHECK(r != 0, "%s: should have been rejected", name);
    if (r) CHECK(strstr(err, want) != NULL, "%s: error was [%s], wanted it to mention [%s]", name, err, want);
}

static void expect_ok(const char *name, const char *text)
{
    char err[200] = "";
    int r = parse(text, err, sizeof err);
    CHECK(r == 0, "%s: rejected: %s", name, err);
}

static char buf[4096];
static const char *with(const char *body)
{
    snprintf(buf, sizeof buf, "%s%s", HDR, body);
    return buf;
}

static void test_valid(void)
{
    puts("valid files");
    expect_ok("header only", HDR);
    expect_ok("comments and blank lines", "# hi\n\nmlayers 1   # trailing\n\n# bye\n");
    expect_ok("no trailing newline", with("profile \"P\"\n layer \"B\"\n  bind A pad A"));
    expect_ok("CRLF line endings", "mlayers 1\r\nprofile \"P\"\r\n layer \"B\"\r\n  bind A pad A\r\n");
    expect_ok("lower case keywords", with("profile \"P\"\n layer \"B\"\n  bind a PAD a\n"));
    expect_ok("every action", with(
        "profile \"P\"\n modifiers MENU SELECT\n layer \"B\"\n base\n"
        " bind A none\n bind B pad GUIDE\n bind X stick L up 50\n bind Y stick R down\n"
        " bind UP mouse move left 25\n bind DOWN mouse click x2\n bind LEFT mouse wheel up\n"
        " bind RIGHT key C-S-A-W-F12\n bind L1 layer toggle \"O\"\n bind L2 layer reset\n"
        " bind MENU+R1 layer hold \"O\"\n bind SELECT+R2 layer only \"O\"\n layer \"O\"\n group g\n"));
    CHECK(g_cfg.nprofiles == 1 && g_cfg.profiles[0].nlayers == 2, "profile/layer counts");
    {
        const ml_layer *b = &g_cfg.profiles[0].layers[0];
        CHECK(b->plain[MB_X].kind == ML_ACT_STICK && b->plain[MB_X].pct == 50 && b->plain[MB_X].b == DIR_UP, "stick 50");
        CHECK(b->plain[MB_Y].pct == 100, "default percent");
        CHECK(b->plain[MB_RIGHT].kmods == (ML_MOD_CTRL | ML_MOD_SHIFT | ML_MOD_ALT | ML_MOD_META), "all combo mods");
        CHECK(b->plain[MB_RIGHT].vk == 0x7B, "F12");
        CHECK(b->plain[MB_L1].layer == 1, "layer reference resolved");
        CHECK(b->nchords == 2, "two chords");
        CHECK(g_cfg.profiles[0].modmask == ((1u << MB_MENU) | (1u << MB_SELECT)), "modifiers");
        CHECK_STR("group", g_cfg.profiles[0].layers[1].group, "G");
    }
    expect_ok("layer names keep their case", with("profile \"P\"\n layer \"Base\"\n bind A layer on \"my Layer\"\n layer \"My layer\"\n"));
    CHECK_STR("name case", g_cfg.profiles[0].layers[1].name, "My layer");
    CHECK(g_cfg.profiles[0].layers[0].plain[MB_A].layer == 1, "case-insensitive layer reference");

    expect_ok("defaults", with("profile \"P\"\n layer \"B\"\n"));
    CHECK(g_cfg.profiles[0].mouse_speed == 500 && g_cfg.profiles[0].mouse_accel == 1 &&
          g_cfg.profiles[0].wheel_rate == 8 && g_cfg.profiles[0].modmask == (1u << MB_MENU), "profile defaults");
    CHECK(g_cfg.enabled == 1, "enabled by default");
    expect_ok("disabled", with("enabled 0\n"));
    CHECK(g_cfg.enabled == 0, "enabled 0");

    expect_ok("active profile selection", with(
        "active \"Second\"\nprofile \"First\"\n layer \"B\"\nprofile \"Second\"\n layer \"B\"\n"));
    CHECK_STR("picked", ml_config_active(&g_cfg)->name, "Second");
    expect_ok("unknown active falls back to the first", with(
        "active \"Nope\"\nprofile \"First\"\n layer \"B\"\n"));
    CHECK_STR("fallback", ml_config_active(&g_cfg)->name, "First");
    expect_ok("no profiles", HDR);
    CHECK(ml_config_active(&g_cfg) == NULL, "no active profile");
}

static void test_invalid(void)
{
    puts("rejected files give a line number and a reason");
    expect_err("empty file", "", "mlayers 1");
    expect_err("no header", "profile \"P\"\n", "line 1");
    expect_err("future version", "mlayers 2\n", "unsupported");
    expect_err("unknown statement", with("banana\n"), "unknown statement");
    expect_err("setting outside profile", with("mouse_speed 100\n"), "outside a profile");
    expect_err("layer outside profile", with("layer \"x\"\n"), "outside a profile");
    expect_err("bind outside layer", with("profile \"P\"\n bind A pad A\n"), "outside a layer");
    expect_err("unquoted name", with("profile P\n"), "usage");
    expect_err("open quote", with("profile \"P\n"), "closing quote");
    expect_err("bad button", with("profile \"P\"\n layer \"B\"\n bind Q pad A\n"), "unknown button");
    expect_err("bad pad button", with("profile \"P\"\n layer \"B\"\n bind A pad Z\n"), "unknown pad button");
    expect_err("bad stick", with("profile \"P\"\n layer \"B\"\n bind A stick M up\n"), "L or R");
    expect_err("bad percent", with("profile \"P\"\n layer \"B\"\n bind A stick L up 0\n"), "1..100");
    expect_err("bad percent2", with("profile \"P\"\n layer \"B\"\n bind A stick L up 101\n"), "1..100");
    expect_err("bad mouse percent", with("profile \"P\"\n layer \"B\"\n bind A mouse move up 101\n"), "1..100");
    expect_err("zero mouse percent", with("profile \"P\"\n layer \"B\"\n bind A mouse move up 0\n"), "1..100");
    expect_err("mouse move without direction", with("profile \"P\"\n layer \"B\"\n bind A mouse move\n"), "usage");
    expect_err("bad key", with("profile \"P\"\n layer \"B\"\n bind A key BANANA\n"), "unknown key");
    expect_err("bad mouse", with("profile \"P\"\n layer \"B\"\n bind A mouse jump\n"), "unknown mouse");
    expect_err("bad wheel", with("profile \"P\"\n layer \"B\"\n bind A mouse wheel left\n"), "up or down");
    expect_err("bad layer op", with("profile \"P\"\n layer \"B\"\n bind A layer flip \"B\"\n"), "unknown layer operation");
    expect_err("layer name unquoted", with("profile \"P\"\n layer \"B\"\n bind A layer toggle B\n"), "quotes");
    expect_err("unknown layer", with("profile \"P\"\n layer \"B\"\n bind A layer toggle \"Zed\"\n"), "unknown layer");
    expect_err("base is not switchable", with("profile \"P\"\n layer \"B\"\n bind A layer toggle \"B\"\n"), "base layer");
    expect_err("duplicate bind", with("profile \"P\"\n layer \"B\"\n bind A pad A\n bind A pad B\n"), "duplicate");
    expect_err("duplicate chord", with("profile \"P\"\n layer \"B\"\n bind MENU+A pad A\n bind MENU+A pad B\n"), "duplicate");
    expect_err("chord needs a modifier", with("profile \"P\"\n modifiers SELECT\n layer \"B\"\n bind MENU+A pad A\n"), "not listed");
    expect_err("self chord", with("profile \"P\"\n layer \"B\"\n bind MENU+MENU pad A\n"), "itself");
    expect_err("reserved chord", with("profile \"P\"\n modifiers MENU SELECT\n layer \"B\"\n bind MENU+SELECT pad A\n"), "reserved");
    expect_err("base keyword on second layer", with("profile \"P\"\n layer \"B\"\n layer \"C\"\n base\n"), "first layer");
    expect_err("group on base", with("profile \"P\"\n layer \"B\"\n group g\n"), "base layer");
    expect_err("speed range", with("profile \"P\"\n mouse_speed 5\n"), "out of range");
    expect_err("wheel range", with("profile \"P\"\n wheel_rate 99\n"), "out of range");
    expect_err("accel range", with("profile \"P\"\n mouse_accel 2\n"), "out of range");
    expect_err("not a number", with("profile \"P\"\n mouse_speed fast\n"), "expected one number");
    expect_err("profile without layers", with("profile \"P\"\n"), "no layers");
    expect_err("modifiers unknown", with("profile \"P\"\n modifiers MENU FOO\n"), "unknown button");
    expect_err("enabled value", with("enabled 7\n"), "usage");
    expect_err("too many words", with("profile \"P\"\n layer \"B\"\n bind A pad A b c d e f g h i j k l\n"), "too many words");

    {   /* the line number points at the offending line, even after blank lines */
        char err[200];
        parse(with("\n\nprofile \"P\"\n layer \"B\"\n\n bind A pad Z\n"), err, sizeof err);
        CHECK(strncmp(err, "line 7:", 7) == 0, "line number was [%s]", err);
    }
    {   /* too many layers / chords */
        char big[8192];
        int i; size_t n = 0;
        n += (size_t)snprintf(big + n, sizeof big - n, "mlayers 1\nprofile \"P\"\n");
        for (i = 0; i < ML_MAXLAYERS + 1; i++) n += (size_t)snprintf(big + n, sizeof big - n, " layer \"L%d\"\n", i);
        expect_err("too many layers", big, "too many layers");
    }
}

static void test_names(void)
{
    puts("name tables");
    {
        int i;
        for (i = 0; i < ML_NBTN; i++) {
            CHECK(ml_btn_lookup(ml_btn_name(i)) == i, "button %d round trip", i);
            CHECK(ml_btn_from_evdev(ml_btn_evdev_code(i)) == i, "evdev round trip %d", i);
        }
        for (i = 0; i < PB_COUNT; i++) CHECK(ml_padbtn_lookup(ml_padbtn_name(i)) == i, "pad %d", i);
        CHECK(ml_btn_from_evdev(116) == -1, "power key is not a button");
        CHECK(ml_btn_evdev_code(MB_MENU) == 1 && ml_btn_evdev_code(MB_A) == 57 && ml_btn_evdev_code(MB_SELECT) == 97,
              "evdev codes match the SDL driver's jump table");
    }
}

static void test_keys_golden(void)
{
    FILE *f = fopen("tests/keys.golden", "r");
    char name[40];
    unsigned vk;
    int n = 0;
    puts("key table matches tests/keys.golden");
    CHECK(f != NULL, "cannot open keys.golden (run from the project root)");
    if (!f) return;
    while (fscanf(f, "%39s %x", name, &vk) == 2) {
        CHECK(ml_key_lookup(name) == (int)vk, "key %s", name);
        CHECK_STR("name back", ml_key_name((uint16_t)vk), name);
        n++;
    }
    fclose(f);
    CHECK(n == ml_nkeys, "golden has %d keys, table has %d", n, ml_nkeys);
}

/* The shared corpus (tests/corpus/MANIFEST) is also run by the Go menus'
 * tests: both parsers must accept and reject the same files, for the same
 * reason. */
static void test_corpus(void)
{
    FILE *m = fopen("tests/corpus/MANIFEST", "r");
    char line[512];
    int n = 0;
    puts("shared corpus");
    CHECK(m != NULL, "cannot open tests/corpus/MANIFEST (run from the project root)");
    if (!m) return;
    while (fgets(line, sizeof line, m)) {
        char *kind = line, *path, *want;
        char full[600], *text, err[200] = "";
        size_t len;
        FILE *f;
        int r;
        line[strcspn(line, "\n")] = 0;
        path = strchr(line, '\t');
        if (!path) continue;
        *path++ = 0;
        want = strchr(path, '\t');
        if (want) *want++ = 0;
        snprintf(full, sizeof full, "tests/corpus/%s", path);
        f = fopen(full, "rb");
        CHECK(f != NULL, "cannot open %s", full);
        if (!f) continue;
        text = (char *)malloc(65536);
        len = fread(text, 1, 65535, f);
        text[len] = 0;
        fclose(f);
        r = ml_config_parse(text, len, &g_cfg, err, sizeof err);
        if (strcmp(kind, "valid") == 0) {
            CHECK(r == 0, "%s was rejected: %s", path, err);
        } else {
            CHECK(r != 0, "%s should have been rejected", path);
            if (r && want) CHECK(strstr(err, want) != NULL, "%s: error [%s] should mention [%s]", path, err, want);
        }
        free(text);
        n++;
    }
    fclose(m);
    CHECK(n >= 60, "only %d corpus files ran", n);
}

int main(void)
{
    test_valid();
    test_invalid();
    test_names();
    test_keys_golden();
    test_corpus();
    return finish("test_config");
}
