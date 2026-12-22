/* A stand-in for libSDL2 in the end-to-end test: only the four calls the shim
 * uses.  Events come from a FIFO ("ev <hex type>" lines) or from SDL_PushEvent.
 * SPDX-License-Identifier: GPL-3.0-or-later */
#define _GNU_SOURCE
#include <fcntl.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>
#include <unistd.h>

static uint8_t q[64][56];
static unsigned qh, qt;
static int feed_fd = -2;
static char fbuf[512];
static size_t flen;

uint32_t SDL_GetTicks(void)
{
    struct timespec ts;
    clock_gettime(CLOCK_MONOTONIC, &ts);
    return (uint32_t)(ts.tv_sec * 1000u + ts.tv_nsec / 1000000u);
}

int SDL_PushEvent(void *e)
{
    memcpy(q[qt++ % 64], e, 56);
    return 1;
}

static int feed_poll(void *ev)
{
    char *nl;
    if (feed_fd == -2) {
        const char *p = getenv("FAKE_SDL_IN");
        feed_fd = p ? open(p, O_RDONLY | O_NONBLOCK) : -1;
    }
    if (feed_fd < 0) return 0;
    for (;;) {
        nl = memchr(fbuf, '\n', flen);
        if (nl) {
            unsigned type = 0;
            *nl = 0;
            sscanf(fbuf, "ev %x", &type);
            memmove(fbuf, nl + 1, flen - (size_t)(nl + 1 - fbuf));
            flen -= (size_t)(nl + 1 - fbuf);
            memset(ev, 0, 56);
            memcpy(ev, &type, 4);
            return 1;
        }
        {
            long n = read(feed_fd, fbuf + flen, sizeof fbuf - flen - 1);
            if (n <= 0) return 0;
            flen += (size_t)n;
        }
    }
}

int SDL_WaitEventTimeout(void *ev, int timeout)
{
    uint32_t start = SDL_GetTicks();
    if (getenv("FAKE_SDL_ERRORS")) return 0;                /* instant failure */
    for (;;) {
        if (qh != qt) { memcpy(ev, q[qh++ % 64], 56); return 1; }
        if (feed_poll(ev)) return 1;
        if (timeout >= 0 && (int32_t)(SDL_GetTicks() - start) >= timeout) return 0;
        usleep(1000);
    }
}

int SDL_WaitEvent(void *ev)
{
    for (;;) {
        int r = SDL_WaitEventTimeout(ev, -1);
        if (r || getenv("FAKE_SDL_ERRORS")) return r;
    }
}
