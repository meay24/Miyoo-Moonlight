/* SPDX-License-Identifier: GPL-3.0-or-later */
#ifndef ML_KEYS_H
#define ML_KEYS_H

#include <stdint.h>

/* Keyboard keys a binding may send. vk is the Windows virtual-key code, which
 * is what moonlight puts on the wire (0x8000 | vk). */
typedef struct {
    const char *name;   /* upper-case token used in layers.cfg */
    uint16_t    vk;
} ml_key;

extern const ml_key ml_keys[];
extern const int    ml_nkeys;

/* -1 when unknown. Name must be upper-case. */
int         ml_key_lookup(const char *name);
const char *ml_key_name(uint16_t vk);

/* Modifier flags as used by LiSendKeyboardEvent */
#define ML_MOD_SHIFT 0x01
#define ML_MOD_CTRL  0x02
#define ML_MOD_ALT   0x04
#define ML_MOD_META  0x08

#endif
