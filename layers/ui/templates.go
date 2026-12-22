// The profiles the layers page starts from: the three layers from the feature
// request, an approximation of the stock keyboard mapping, and a blank one.
// (The stock Select+L1/L2/R1/R2 send Ctrl+Shift+Alt with F1..F4 - read from the
// SDL library's sendSpecial - and Select+A sends a plain Esc.)
//
// SPDX-License-Identifier: GPL-3.0-or-later
package main

const controllerText = `mlayers 1
profile "Controller layers"
  mouse_speed 500
  mouse_accel 1
  wheel_rate 8
  modifiers MENU
  layer "Base"
    base
    bind A pad A
    bind B pad B
    bind X pad X
    bind Y pad Y
    bind UP pad UP
    bind DOWN pad DOWN
    bind LEFT pad LEFT
    bind RIGHT pad RIGHT
    bind L1 pad LB
    bind R1 pad RB
    bind L2 pad LT
    bind R2 pad RT
    bind START pad START
    bind SELECT pad BACK
    bind MENU pad GUIDE
    bind MENU+X layer toggle "Camera"
    bind MENU+UP layer toggle "Move"
    bind MENU+R1 layer toggle "Mouse"
    bind MENU+L1 layer reset
  layer "Camera"
    group face
    bind X stick R up
    bind B stick R down
    bind A stick R right
    bind Y stick R left
  layer "Move"
    group dpad
    bind UP stick L up
    bind DOWN stick L down
    bind LEFT stick L left
    bind RIGHT stick L right
  layer "Mouse"
    group dpad
    bind UP mouse move up
    bind DOWN mouse move down
    bind LEFT mouse move left
    bind RIGHT mouse move right
    bind L2 mouse click left
    bind R2 mouse click right
    bind R1 mouse wheel up
    bind L1 mouse wheel down
`

const classicText = `mlayers 1
profile "Classic keyboard"
  modifiers SELECT
  layer "Base"
    base
    bind UP key UP
    bind DOWN key DOWN
    bind LEFT key LEFT
    bind RIGHT key RIGHT
    bind A key SPACE
    bind B key BKSP
    bind X key X
    bind Y key Y
    bind L1 key E
    bind R1 key T
    bind L2 key Q
    bind R2 key P
    bind SELECT key M
    bind START key ENTER
    bind MENU key ENTER
    bind SELECT+L1 key C-S-A-F1
    bind SELECT+L2 key C-S-A-F2
    bind SELECT+R1 key C-S-A-F3
    bind SELECT+R2 key C-S-A-F4
    bind SELECT+A key ESC
`

// Template names, in the order the "new profile" menu lists them.
var templateNames = []string{"Controller with layers", "Classic keyboard", "Blank"}

// NewProfileFromTemplate returns a fresh profile (index into templateNames).
func NewProfileFromTemplate(i int) *Profile {
	var text string
	switch i {
	case 0:
		text = controllerText
	case 1:
		text = classicText
	default:
		p := newProfile("New profile")
		p.Layers = []*Layer{{Name: "Base"}}
		return p
	}
	cfg, err := Parse(text)
	if err != nil { // the templates are tested; this cannot happen
		panic(err)
	}
	return cfg.Profiles[0]
}

// DefaultConfig is what a fresh install starts with.
func DefaultConfig() *Config {
	c := &Config{Enabled: true}
	c.Profiles = []*Profile{NewProfileFromTemplate(0), NewProfileFromTemplate(1)}
	c.Active = c.Profiles[0].Name
	return c
}
