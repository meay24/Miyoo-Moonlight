/* Tiny test harness shared by the C tests. SPDX-License-Identifier: GPL-3.0-or-later */
#ifndef HARNESS_H
#define HARNESS_H
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include "../shim/ml_engine.h"
#include "../shim/ml_keys.h"

#define H_UNUSED __attribute__((unused))

static int t_checks, t_fails;

#define CHECK(cond, ...) do { t_checks++; if (!(cond)) { t_fails++; \
    printf("  FAIL %s:%d: ", __FILE__, __LINE__); printf(__VA_ARGS__); printf("\n"); } } while (0)

static H_UNUSED void check_str(const char *what, const char *got, const char *want, int line)
{
    t_checks++;
    if (strcmp(got, want) != 0) {
        t_fails++;
        printf("  FAIL line %d: %s\n    want: [%s]\n    got : [%s]\n", line, what, want, got);
    }
}
#define CHECK_STR(what, got, want) check_str(what, got, want, __LINE__)

/* ---- recording sink ----------------------------------------------------- */
static char rec_buf[16384];

static H_UNUSED void rec_add(const char *fmt, ...) __attribute__((format(printf, 1, 2)));
#include <stdarg.h>
static H_UNUSED void rec_add(const char *fmt, ...)
{
    size_t n = strlen(rec_buf);
    va_list ap;
    va_start(ap, fmt);
    if (n) rec_buf[n++] = ';';
    vsnprintf(rec_buf + n, sizeof rec_buf - n, fmt, ap);
    va_end(ap);
}

static H_UNUSED const char *rec_take(void)
{
    static char out[16384];
    strcpy(out, rec_buf);
    rec_buf[0] = 0;
    return out;
}

static H_UNUSED void s_pad(void *u, const ml_pad_state *s)
{
    (void)u;
    rec_add("pad[%04x lt%d rt%d L%d,%d R%d,%d]", s->buttons, s->lt, s->rt, s->lx, s->ly, s->rx, s->ry);
}
static H_UNUSED void s_key(void *u, int vk, int down, int mods)
{
    (void)u;
    rec_add("key[%s %s m%d]", ml_key_name((uint16_t)vk), down ? "dn" : "up", mods);
}
static H_UNUSED void s_move(void *u, int dx, int dy) { (void)u; rec_add("move[%d,%d]", dx, dy); }
static H_UNUSED void s_btn(void *u, int b, int d) { (void)u; rec_add("mbtn[%d %s]", b, d ? "dn" : "up"); }
static H_UNUSED void s_wheel(void *u, int c) { (void)u; rec_add("wheel[%d]", c); }
static H_UNUSED void s_quit(void *u) { (void)u; rec_add("quit"); }

static H_UNUSED ml_sink rec_sink(void)
{
    ml_sink s;
    memset(&s, 0, sizeof s);
    s.pad = s_pad; s.key = s_key; s.mouse_move = s_move; s.mouse_button = s_btn;
    s.mouse_wheel = s_wheel; s.quit = s_quit;
    return s;
}

static H_UNUSED ml_config g_cfg;

static H_UNUSED int load_cfg(const char *text)
{
    char err[160];
    int r = ml_config_parse(text, strlen(text), &g_cfg, err, sizeof err);
    if (r) printf("  config error: %s\n", err);
    return r;
}

static H_UNUSED int finish(const char *name)
{
    printf("%-28s %d checks, %d failed\n", name, t_checks, t_fails);
    return t_fails ? 1 : 0;
}
#endif
