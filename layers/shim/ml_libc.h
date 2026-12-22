/*
 * ml_libc.h - the few libc/compiler facts the shim relies on.
 *
 * The shim is built freestanding for the Miyoo (no ARM sysroot is needed to
 * compile it) so everything it takes from libc is declared here by hand.
 * Anything declared here exists in every libc, and the dynamic linker
 * resolves it against the libc that moonlight itself already loaded.
 *
 * SPDX-License-Identifier: GPL-3.0-or-later
 */
#ifndef ML_LIBC_H
#define ML_LIBC_H

#include <stddef.h>
#include <stdint.h>

void *memcpy(void *dst, const void *src, size_t n);
void *memset(void *dst, int c, size_t n);
int   memcmp(const void *a, const void *b, size_t n);

#endif
