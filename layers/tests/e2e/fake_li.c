/* A stand-in for libmoonlight-common: logs every LiSend* call to FAKE_LI_LOG.
 * SPDX-License-Identifier: GPL-3.0-or-later */
#define _GNU_SOURCE
#include <fcntl.h>
#include <stdarg.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <unistd.h>

static void out(const char *fmt, ...) __attribute__((format(printf, 1, 2)));
static void out(const char *fmt, ...)
{
    char line[256];
    va_list ap;
    int n, fd;
    const char *path = getenv("FAKE_LI_LOG");
    if (!path) return;
    va_start(ap, fmt);
    n = vsnprintf(line, sizeof line - 1, fmt, ap);
    va_end(ap);
    line[n++] = '\n';
    fd = open(path, O_WRONLY | O_CREAT | O_APPEND, 0644);
    if (fd >= 0) { if (write(fd, line, (size_t)n) < 0) { } close(fd); }
}

int LiSendControllerArrivalEvent(uint8_t c, uint16_t mask, uint8_t type, uint32_t buttons, uint16_t caps)
{ out("arrival ctrl=%u mask=%u type=%u buttons=%x caps=%u", c, mask, type, buttons, caps); return 0; }

int LiSendMultiControllerEvent(uint8_t c, uint16_t mask, int flags, unsigned char lt, unsigned char rt,
                               short lx, short ly, short rx, short ry)
{ out("multi ctrl=%u mask=%u flags=%04x lt=%u rt=%u l=%d,%d r=%d,%d", c, mask, flags, lt, rt, lx, ly, rx, ry); return 0; }

int LiSendKeyboardEvent(short code, char action, char mods)
{ out("key code=%04x action=%d mods=%d", (unsigned)(uint16_t)code, action, mods); return 0; }

int LiSendMouseMoveEvent(short dx, short dy) { out("move %d %d", dx, dy); return 0; }
int LiSendMouseButtonEvent(char action, int button) { out("mbtn action=%d button=%d", action, button); return 0; }
int LiSendScrollEvent(signed char clicks) { out("scroll %d", clicks); return 0; }
