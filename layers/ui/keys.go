// The keyboard keys a binding can send (the table itself is generated from
// tests/keys.golden, which the C shim's table is also tested against).
//
// SPDX-License-Identifier: GPL-3.0-or-later
package main

type keyInfo struct {
	Name  string // upper-case token used in layers.cfg
	VK    int    // Windows virtual-key code
	Label string // what the layers page shows
	Cat   string // picker category
}

// Modifier flags of a key combo (the same bits as the C engine).
const (
	ModShift = 1
	ModCtrl  = 2
	ModAlt   = 4
	ModWin   = 8
)

func lookupKey(name string) *keyInfo {
	for i := range keyTable {
		if keyTable[i].Name == name {
			return &keyTable[i]
		}
	}
	return nil
}

// keyCategories lists the picker categories in table order.
func keyCategories() []string {
	var out []string
	seen := map[string]bool{}
	for _, k := range keyTable {
		if !seen[k.Cat] {
			seen[k.Cat] = true
			out = append(out, k.Cat)
		}
	}
	return out
}

func keysIn(cat string) []*keyInfo {
	var out []*keyInfo
	for i := range keyTable {
		if keyTable[i].Cat == cat {
			out = append(out, &keyTable[i])
		}
	}
	return out
}
