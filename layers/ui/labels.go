// Words for bindings: the short label on a tile and the full sentence in the
// info panel, plus the colour of each kind of action.
//
// SPDX-License-Identifier: GPL-3.0-or-later
package main

import "strings"

func title(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + strings.ToLower(s[1:])
}

var padShort = map[string]string{
	"A": "Pad A", "B": "Pad B", "X": "Pad X", "Y": "Pad Y", "LB": "Pad LB", "RB": "Pad RB",
	"BACK": "Pad Back", "START": "Pad Start", "GUIDE": "Guide", "LS": "Pad LS", "RS": "Pad RS",
	"UP": "D-Up", "DOWN": "D-Down", "LEFT": "D-Left", "RIGHT": "D-Right",
	"LT": "Pad LT", "RT": "Pad RT",
}

// padLong is how the picker names the gamepad buttons.
var padLong = map[string]string{
	"A": "A", "B": "B", "X": "X", "Y": "Y",
	"LB": "LB (left bumper)", "RB": "RB (right bumper)",
	"LT": "LT (left trigger)", "RT": "RT (right trigger)",
	"BACK": "Back (Select)", "START": "Start", "GUIDE": "Guide (Xbox button)",
	"LS": "Left stick click", "RS": "Right stick click",
	"UP": "D-pad up", "DOWN": "D-pad down", "LEFT": "D-pad left", "RIGHT": "D-pad right",
}

func keyLabel(name string) string {
	if k := lookupKey(name); k != nil {
		return k.Label
	}
	return name
}

func modsText(m int, sep string) string {
	var p []string
	if m&ModCtrl != 0 {
		p = append(p, "Ctrl")
	}
	if m&ModShift != 0 {
		p = append(p, "Shift")
	}
	if m&ModAlt != 0 {
		p = append(p, "Alt")
	}
	if m&ModWin != 0 {
		p = append(p, "Win")
	}
	return strings.Join(p, sep)
}

// compactMods is the modifier prefix on a tile: "Ctrl+" for one modifier, and
// initials ("CSA+") for several, so that Ctrl+Shift+Alt+F1 and +F2 still differ
// where there is no room for the whole name. The info panel spells them out.
func compactMods(m int) string {
	n := 0
	for _, bit := range []int{ModCtrl, ModShift, ModAlt, ModWin} {
		if m&bit != 0 {
			n++
		}
	}
	switch {
	case n == 0:
		return ""
	case n == 1:
		return modsText(m, "+") + "+"
	}
	var b []byte
	for _, x := range []struct {
		bit int
		c   byte
	}{{ModCtrl, 'C'}, {ModShift, 'S'}, {ModAlt, 'A'}, {ModWin, 'W'}} {
		if m&x.bit != 0 {
			b = append(b, x.c)
		}
	}
	return string(b) + "+"
}

func pctText(a Action) string {
	if a.Pct == 100 || a.Pct == 0 {
		return ""
	}
	return " " + itoa(a.Pct) + "%"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}

// Label is the short text on a tile.
func (a Action) Label() string {
	switch a.Kind {
	case KNone:
		return "Disabled"
	case KPad:
		return padShort[a.Pad]
	case KStick:
		return a.Stick + "S " + title(a.Dir) + pctText(a)
	case KMMove:
		return "Mouse " + title(a.Dir) + pctText(a)
	case KMBtn:
		switch a.MBtn {
		case "LEFT":
			return "L-Click"
		case "RIGHT":
			return "R-Click"
		case "MIDDLE":
			return "M-Click"
		case "X1":
			return "Click M4"
		}
		return "Click M5"
	case KMWheel:
		return "Wheel " + title(a.Dir)
	case KKey:
		return compactMods(a.Mods) + keyLabel(a.Key)
	case KLayer:
		switch a.Op {
		case "TOGGLE":
			return "Tgl:" + a.Layer
		case "HOLD":
			return "Hold:" + a.Layer
		case "ON":
			return "On:" + a.Layer
		case "OFF":
			return "Off:" + a.Layer
		case "ONLY":
			return "Only:" + a.Layer
		}
		return "Reset"
	}
	return "-"
}

// Describe is the full sentence.
func (a Action) Describe() string {
	stick := func() string {
		if a.Stick == "L" {
			return "left"
		}
		return "right"
	}
	switch a.Kind {
	case KNone:
		return "Disabled: does nothing on this layer, even if a lower layer binds this button."
	case KPad:
		switch a.Pad {
		case "LT", "RT":
			return "Presses the " + strings.ToLower(padLong[a.Pad]) + " all the way down."
		}
		return "Presses gamepad button " + padLong[a.Pad] + "."
	case KStick:
		s := "Pushes the " + stick() + " analog stick " + strings.ToLower(a.Dir)
		if a.Pct != 100 {
			s += " " + itoa(a.Pct) + "% of the way"
		}
		return s + "."
	case KMMove:
		s := "Moves the mouse cursor " + strings.ToLower(a.Dir)
		if a.Pct != 100 {
			s += " at " + itoa(a.Pct) + "% speed"
		}
		return s + " while held."
	case KMBtn:
		return "Holds the " + map[string]string{"LEFT": "left", "RIGHT": "right", "MIDDLE": "middle",
			"X1": "back (M4)", "X2": "forward (M5)"}[a.MBtn] + " mouse button while pressed."
	case KMWheel:
		return "Scrolls the mouse wheel " + strings.ToLower(a.Dir) + " (keeps scrolling while held)."
	case KKey:
		if m := modsText(a.Mods, " + "); m != "" {
			return "Types " + m + " + " + keyLabel(a.Key) + " on the PC keyboard."
		}
		return "Types the " + keyLabel(a.Key) + " key on the PC keyboard."
	case KLayer:
		n := "\"" + a.Layer + "\""
		switch a.Op {
		case "TOGGLE":
			return "Switches layer " + n + " on, or off again if it is on."
		case "HOLD":
			return "Layer " + n + " is on only while this is held."
		case "ON":
			return "Switches layer " + n + " on."
		case "OFF":
			return "Switches layer " + n + " off."
		case "ONLY":
			return "Switches layer " + n + " on and every other layer off."
		}
		return "Switches every layer off: back to the base layer."
	}
	return "Not bound: does nothing."
}

func kindColor(k Kind) Color {
	switch k {
	case KPad:
		return colPad
	case KStick:
		return colStick
	case KMMove, KMBtn, KMWheel:
		return colMouse
	case KKey:
		return colKey
	case KLayer:
		return colLayer
	case KNone:
		return colNone
	}
	return colDim
}

// kindName is the category word shown next to a binding.
func kindName(k Kind) string {
	switch k {
	case KPad:
		return "Gamepad"
	case KStick:
		return "Analog stick"
	case KMMove, KMBtn, KMWheel:
		return "Mouse"
	case KKey:
		return "Keyboard"
	case KLayer:
		return "Layer"
	case KNone:
		return "Disabled"
	}
	return "Unbound"
}
