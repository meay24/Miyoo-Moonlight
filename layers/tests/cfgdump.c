/* cfgdump: parse a layers.cfg with the shim's own parser and print it back in
 * the menus' canonical layout (without the two comment lines).  The Go tests
 * round-trip generated configs through this to prove both sides agree.
 * Exit status 1 and "error: ..." on stderr when the file is rejected.
 * SPDX-License-Identifier: GPL-3.0-or-later */
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include "../shim/ml_engine.h"
#include "../shim/ml_keys.h"

static const char *dirs[] = { "up", "down", "left", "right" };
static const char *mbtns[] = { "?", "left", "middle", "right", "x1", "x2" };
static const char *ops[] = { "toggle", "hold", "on", "off", "only", "reset" };

static void q(const char *s)
{
    putchar('"');
    for (; *s; s++) { if (*s == '"' || *s == '\\') putchar('\\'); putchar(*s); }
    putchar('"');
}

static void action(const ml_action *a)
{
    switch (a->kind) {
    case ML_ACT_NONE: printf("none"); break;
    case ML_ACT_PAD: printf("pad %s", ml_padbtn_name(a->a)); break;
    case ML_ACT_STICK:
        printf("stick %c %s", a->a == ST_LEFT ? 'L' : 'R', dirs[a->b]);
        if (a->pct != 100) printf(" %d", a->pct);
        break;
    case ML_ACT_MMOVE:
        printf("mouse move %s", dirs[a->b]);
        if (a->pct != 100) printf(" %d", a->pct);
        break;
    case ML_ACT_MBTN: printf("mouse click %s", mbtns[a->a]); break;
    case ML_ACT_MWHEEL: printf("mouse wheel %s", dirs[a->b]); break;
    case ML_ACT_KEY:
        printf("key ");
        if (a->kmods & ML_MOD_CTRL) printf("C-");
        if (a->kmods & ML_MOD_SHIFT) printf("S-");
        if (a->kmods & ML_MOD_ALT) printf("A-");
        if (a->kmods & ML_MOD_META) printf("W-");
        printf("%s", ml_key_name(a->vk));
        break;
    case ML_ACT_LAYER:
        printf("layer %s", ops[a->a]);
        if (a->a != ML_LOP_RESET) { putchar(' '); q(a->lname); }
        break;
    }
}

int main(int argc, char **argv)
{
    static char text[200000];
    static ml_config cfg;
    char err[200];
    FILE *f;
    size_t len;
    int pi, li, i;

    if (argc != 2) { fprintf(stderr, "usage: cfgdump file\n"); return 2; }
    f = fopen(argv[1], "rb");
    if (!f) { fprintf(stderr, "error: cannot open %s\n", argv[1]); return 2; }
    len = fread(text, 1, sizeof text - 1, f);
    fclose(f);
    text[len] = 0;
    if (ml_config_parse(text, len, &cfg, err, sizeof err)) { fprintf(stderr, "error: %s\n", err); return 1; }

    printf("mlayers 1\nenabled %d\n", cfg.enabled);
    if (cfg.active[0]) { printf("active "); q(cfg.active); putchar('\n'); }
    for (pi = 0; pi < cfg.nprofiles; pi++) {
        const ml_profile *p = &cfg.profiles[pi];
        int first = 1;
        printf("\nprofile "); q(p->name); putchar('\n');
        printf("  mouse_speed %d\n  mouse_accel %d\n  wheel_rate %d\n  modifiers", p->mouse_speed, p->mouse_accel, p->wheel_rate);
        for (i = 0; i < ML_NBTN; i++) if ((p->modmask >> i) & 1u) printf(" %s", ml_btn_name(i));
        putchar('\n');
        for (li = 0; li < p->nlayers; li++) {
            const ml_layer *l = &p->layers[li];
            printf("  layer "); q(l->name); putchar('\n');
            if (li == 0) printf("    base\n");
            else if (l->group[0]) printf("    group %s\n", l->group);
            for (i = 0; i < ML_NBTN; i++)
                if (l->plain[i].kind != ML_ACT_UNSET) { printf("    bind %s ", ml_btn_name(i)); action(&l->plain[i]); putchar('\n'); }
            for (i = 0; i < l->nchords; i++) {
                printf("    bind %s+%s ", ml_btn_name(l->chords[i].mod), ml_btn_name(l->chords[i].btn));
                action(&l->chords[i].act);
                putchar('\n');
            }
        }
        (void)first;
    }
    return 0;
}
