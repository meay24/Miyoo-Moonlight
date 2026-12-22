/* A stand-in for the moonlight binary: the same kind of event loop, printing
 * every event that reaches the application.
 * SPDX-License-Identifier: GPL-3.0-or-later */
#include <stdint.h>
#include <stdio.h>
#include <unistd.h>

int SDL_WaitEvent(void *event);

int main(void)
{
    uint64_t ev[8];
    alarm(30);                                   /* never hang a test run */
    printf("ready\n");
    fflush(stdout);
    while (SDL_WaitEvent(ev)) {
        uint32_t type = *(uint32_t *)(void *)ev;
        printf("event %x\n", type);
        fflush(stdout);
        if (type == 0x100) { printf("quit\n"); fflush(stdout); return 0; }
    }
    printf("wait returned 0\n");
    return 0;
}
