// layers.cfg: the data model, a parser that accepts and rejects exactly what
// the C parser in the shim does (tests/corpus is run by both), and a
// serializer for the layers page to save with.
//
// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"fmt"
	"strconv"
	"strings"
)

// Limits shared with the shim (ml_engine.h).
const (
	MaxProfiles = 6
	MaxLayers   = 10
	MaxChords   = 20
	NameMax     = 23 // longest profile / layer / group name
	tokLen      = 40
	tokMax      = 12
)

// Buttons of the Miyoo Mini Plus, in the order the shim numbers them.
var Buttons = [...]string{"UP", "DOWN", "LEFT", "RIGHT", "A", "B", "X", "Y", "L1", "R1", "L2", "R2", "SELECT", "START", "MENU"}

// Linux evdev codes of those buttons.
var evdevCodes = [...]int{103, 108, 105, 106, 57, 29, 42, 56, 18, 20, 15, 14, 97, 28, 1}

// PadButtons are the gamepad buttons an action can press on the host.
var PadButtons = [...]string{"A", "B", "X", "Y", "LB", "RB", "BACK", "START", "GUIDE", "LS", "RS", "UP", "DOWN", "LEFT", "RIGHT", "LT", "RT"}

func BtnIndex(name string) int {
	for i, b := range Buttons {
		if b == name {
			return i
		}
	}
	return -1
}

func BtnFromEvdev(code int) int {
	for i, c := range evdevCodes {
		if c == code {
			return i
		}
	}
	return -1
}

func padIndex(name string) int {
	for i, b := range PadButtons {
		if b == name {
			return i
		}
	}
	return -1
}

// Kind is what an action does.
type Kind int

const (
	KUnset  Kind = iota // transparent: falls through to the layer below
	KNone               // the button is disabled on this layer
	KPad                // press a gamepad button
	KStick              // push an analog stick
	KMMove              // move the mouse cursor
	KMBtn               // click a mouse button
	KMWheel             // scroll
	KKey                // keyboard key (with optional Ctrl/Shift/Alt/Win)
	KLayer              // switch layers
)

// Action is one binding.
type Action struct {
	Kind  Kind
	Pad   string // KPad: A B X Y LB RB BACK START GUIDE LS RS UP DOWN LEFT RIGHT LT RT
	Stick string // KStick: L or R
	Dir   string // KStick, KMMove, KMWheel: UP DOWN LEFT RIGHT
	Pct   int    // KStick, KMMove: 1..100
	MBtn  string // KMBtn: LEFT RIGHT MIDDLE X1 X2
	Key   string // KKey: key name
	Mods  int    // KKey: ModShift|ModCtrl|ModAlt|ModWin
	Op    string // KLayer: TOGGLE HOLD ON OFF ONLY RESET
	Layer string // KLayer: target layer name
	Line  int    // source line (parse errors only)
}

type Chord struct {
	Mod, Btn string
	Act      Action
}

type Layer struct {
	Name, Group string
	Plain       [len(Buttons)]Action
	Chords      []Chord
}

type Profile struct {
	Name       string
	MouseSpeed int
	MouseAccel int
	WheelRate  int
	Mods       []string // modifier buttons, in Buttons order
	Layers     []*Layer // Layers[0] is the base layer
}

type Config struct {
	Enabled  bool
	Active   string
	Profiles []*Profile
}

// ---------------------------------------------------------------- parsing --

type token struct {
	s      string
	quoted bool
}

func upc(c byte) byte {
	if c >= 'a' && c <= 'z' {
		return c - 32
	}
	return c
}

func asciiEq(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		if upc(a[i]) != upc(b[i]) {
			return false
		}
	}
	return true
}

func trunc(s string) string {
	if len(s) > NameMax {
		return s[:NameMax]
	}
	return s
}

// tokenize mirrors the C tokenizer: 0 ok, -1 too many words, -2 word too long,
// -3 missing closing quote.
func tokenize(s string) ([]token, int) {
	var out []token
	i := 0
	for i < len(s) {
		c := s[i]
		if c == ' ' || c == '\t' || c == '\r' {
			i++
			continue
		}
		if c == '#' {
			break
		}
		if len(out) >= tokMax {
			return nil, -1
		}
		var b []byte
		if c == '"' {
			i++
			for i < len(s) && s[i] != '"' {
				if s[i] == '\\' && i+1 < len(s) {
					i++
				}
				if len(b)+1 >= tokLen {
					return nil, -2
				}
				b = append(b, s[i])
				i++
			}
			if i >= len(s) {
				return nil, -3
			}
			i++
			out = append(out, token{string(b), true})
		} else {
			for i < len(s) && s[i] != ' ' && s[i] != '\t' && s[i] != '\r' && s[i] != '#' {
				if len(b)+1 >= tokLen {
					return nil, -2
				}
				b = append(b, upc(s[i]))
				i++
			}
			out = append(out, token{string(b), false})
		}
	}
	return out, 0
}

func fail(line int, m1, m2 string) error {
	if m2 != "" {
		return fmt.Errorf("line %d: %s '%s'", line, m1, m2)
	}
	return fmt.Errorf("line %d: %s", line, m1)
}

func parseInt(s string) (int, bool) {
	neg := false
	if strings.HasPrefix(s, "-") {
		neg = true
		s = s[1:]
	}
	if s == "" {
		return 0, false
	}
	v := 0
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
		v = v*10 + int(s[i]-'0')
		if v > 1000000 {
			return 0, false
		}
	}
	if neg {
		v = -v
	}
	return v, true
}

func isDir(s string) bool { return s == "UP" || s == "DOWN" || s == "LEFT" || s == "RIGHT" }

// parseAction reads the action starting at t[i]; msg != "" is an error and
// bad (maybe empty) the offending word.
func parseAction(t []token, i int) (a Action, msg, bad string) {
	a.Pct = 100
	n := len(t) - i
	if n <= 0 {
		return a, "missing action", ""
	}
	w := t[i].s
	switch w {
	case "NONE":
		a.Kind = KNone
		if n != 1 {
			return a, "unexpected text after 'none'", ""
		}
		return a, "", ""
	case "PAD":
		if n != 2 {
			return a, "usage: pad <button>", ""
		}
		if padIndex(t[i+1].s) < 0 {
			return a, "unknown pad button", t[i+1].s
		}
		a.Kind, a.Pad = KPad, t[i+1].s
		return a, "", ""
	case "STICK":
		if n < 3 || n > 4 {
			return a, "usage: stick L|R up|down|left|right [percent]", ""
		}
		if t[i+1].s != "L" && t[i+1].s != "R" {
			return a, "stick must be L or R", t[i+1].s
		}
		if !isDir(t[i+2].s) {
			return a, "unknown direction", t[i+2].s
		}
		if n == 4 {
			v, ok := parseInt(t[i+3].s)
			if !ok || v < 1 || v > 100 {
				return a, "percent must be 1..100", t[i+3].s
			}
			a.Pct = v
		}
		a.Kind, a.Stick, a.Dir = KStick, t[i+1].s, t[i+2].s
		return a, "", ""
	case "MOUSE":
		if n < 2 {
			return a, "usage: mouse move|click|wheel ...", ""
		}
		switch t[i+1].s {
		case "MOVE":
			if n < 3 || n > 4 {
				return a, "usage: mouse move up|down|left|right [percent]", ""
			}
			if !isDir(t[i+2].s) {
				return a, "unknown direction", t[i+2].s
			}
			if n == 4 {
				v, ok := parseInt(t[i+3].s)
				if !ok || v < 1 || v > 100 {
					return a, "percent must be 1..100", t[i+3].s
				}
				a.Pct = v
			}
			a.Kind, a.Dir = KMMove, t[i+2].s
			return a, "", ""
		case "CLICK":
			if n != 3 {
				return a, "usage: mouse click left|right|middle|x1|x2", ""
			}
			switch t[i+2].s {
			case "LEFT", "RIGHT", "MIDDLE", "X1", "X2":
			default:
				return a, "unknown mouse button", t[i+2].s
			}
			a.Kind, a.MBtn = KMBtn, t[i+2].s
			return a, "", ""
		case "WHEEL":
			if n != 3 {
				return a, "usage: mouse wheel up|down", ""
			}
			if t[i+2].s != "UP" && t[i+2].s != "DOWN" {
				return a, "wheel must be up or down", t[i+2].s
			}
			a.Kind, a.Dir = KMWheel, t[i+2].s
			return a, "", ""
		}
		return a, "unknown mouse action", t[i+1].s
	case "KEY":
		if n != 2 {
			return a, "usage: key [C-][S-][A-][W-]<key>", ""
		}
		k := t[i+1].s
		for len(k) > 2 && k[1] == '-' {
			switch k[0] {
			case 'C':
				a.Mods |= ModCtrl
			case 'S':
				a.Mods |= ModShift
			case 'A':
				a.Mods |= ModAlt
			case 'W':
				a.Mods |= ModWin
			default:
				goto lookup
			}
			k = k[2:]
		}
	lookup:
		if lookupKey(k) == nil {
			return a, "unknown key", k
		}
		a.Kind, a.Key = KKey, k
		return a, "", ""
	case "LAYER":
		if n < 2 {
			return a, "usage: layer toggle|hold|on|off|only \"name\" | layer reset", ""
		}
		op := t[i+1].s
		a.Kind = KLayer
		if op == "RESET" {
			a.Op = op
			if n != 2 {
				return a, "unexpected text after 'reset'", ""
			}
			return a, "", ""
		}
		switch op {
		case "TOGGLE", "HOLD", "ON", "OFF", "ONLY":
			a.Op = op
		default:
			return a, "unknown layer operation", op
		}
		if n != 3 || !t[i+2].quoted {
			return a, "layer name must be given in \"quotes\"", ""
		}
		a.Layer = trunc(t[i+2].s)
		return a, "", ""
	}
	return a, "unknown action", w
}

func newProfile(name string) *Profile {
	return &Profile{Name: name, MouseSpeed: 500, MouseAccel: 1, WheelRate: 8, Mods: []string{"MENU"}}
}

// Parse reads a layers.cfg. Errors read "line N: message 'detail'".
func Parse(text string) (*Config, error) {
	cfg := &Config{Enabled: true}
	var prof *Profile
	var lay *Layer
	seenHeader := false
	line := 0
	pos := 0
	for pos < len(text) {
		start := pos
		for pos < len(text) && text[pos] != '\n' {
			pos++
		}
		end := pos
		if pos < len(text) {
			pos++
		}
		line++

		t, r := tokenize(text[start:end])
		switch r {
		case -1:
			return nil, fail(line, "too many words on one line", "")
		case -2:
			return nil, fail(line, "word too long", "")
		case -3:
			return nil, fail(line, "missing closing quote", "")
		}
		if len(t) == 0 {
			continue
		}
		kw := t[0].s

		if !seenHeader {
			if kw != "MLAYERS" {
				return nil, fail(line, "file must start with 'mlayers 1'", "")
			}
			v, ok := 0, false
			if len(t) == 2 {
				v, ok = parseInt(t[1].s)
			}
			if !ok {
				return nil, fail(line, "usage: mlayers <version>", "")
			}
			if v != 1 {
				return nil, fail(line, "unsupported config version", t[1].s)
			}
			seenHeader = true
			continue
		}

		switch kw {
		case "ENABLED":
			v, ok := 0, false
			if len(t) == 2 {
				v, ok = parseInt(t[1].s)
			}
			if !ok || (v != 0 && v != 1) {
				return nil, fail(line, "usage: enabled 0|1", "")
			}
			cfg.Enabled = v == 1
		case "ACTIVE":
			if len(t) != 2 {
				return nil, fail(line, "usage: active \"profile name\"", "")
			}
			cfg.Active = trunc(t[1].s)
		case "PROFILE":
			if len(t) != 2 || !t[1].quoted || t[1].s == "" {
				return nil, fail(line, "usage: profile \"name\"", "")
			}
			if len(cfg.Profiles) >= MaxProfiles {
				return nil, fail(line, "too many profiles", "")
			}
			prof = newProfile(trunc(t[1].s))
			cfg.Profiles = append(cfg.Profiles, prof)
			lay = nil
		case "MOUSE_SPEED", "MOUSE_ACCEL", "WHEEL_RATE":
			if prof == nil {
				return nil, fail(line, "setting outside a profile", kw)
			}
			v, ok := 0, false
			if len(t) == 2 {
				v, ok = parseInt(t[1].s)
			}
			if !ok {
				return nil, fail(line, "expected one number after", kw)
			}
			lo, hi := 1, 30
			switch kw {
			case "MOUSE_SPEED":
				lo, hi = 20, 3000
			case "MOUSE_ACCEL":
				lo, hi = 0, 1
			}
			if v < lo || v > hi {
				return nil, fail(line, "value out of range for", kw)
			}
			switch kw {
			case "MOUSE_SPEED":
				prof.MouseSpeed = v
			case "MOUSE_ACCEL":
				prof.MouseAccel = v
			default:
				prof.WheelRate = v
			}
		case "MODIFIERS":
			if prof == nil {
				return nil, fail(line, "setting outside a profile", kw)
			}
			if len(t) < 2 {
				return nil, fail(line, "usage: modifiers <button> ...", "")
			}
			var mask [len(Buttons)]bool
			for _, tk := range t[1:] {
				b := BtnIndex(tk.s)
				if b < 0 {
					return nil, fail(line, "unknown button", tk.s)
				}
				mask[b] = true
			}
			prof.Mods = nil
			for i, on := range mask {
				if on {
					prof.Mods = append(prof.Mods, Buttons[i])
				}
			}
		case "LAYER":
			if prof == nil {
				return nil, fail(line, "layer outside a profile", "")
			}
			if len(t) != 2 || !t[1].quoted || t[1].s == "" {
				return nil, fail(line, "usage: layer \"name\"", "")
			}
			if len(prof.Layers) >= MaxLayers {
				return nil, fail(line, "too many layers in profile", "")
			}
			lay = &Layer{Name: trunc(t[1].s)}
			prof.Layers = append(prof.Layers, lay)
		case "BASE":
			if lay == nil || lay != prof.Layers[0] {
				return nil, fail(line, "'base' belongs only to the first layer", "")
			}
		case "GROUP":
			if lay == nil {
				return nil, fail(line, "group outside a layer", "")
			}
			if len(t) != 2 {
				return nil, fail(line, "usage: group <name>", "")
			}
			if lay == prof.Layers[0] {
				return nil, fail(line, "the base layer cannot be in a group", "")
			}
			lay.Group = trunc(t[1].s)
		case "BIND":
			if lay == nil {
				return nil, fail(line, "bind outside a layer", "")
			}
			if len(t) < 3 {
				return nil, fail(line, "usage: bind <button> <action>", "")
			}
			spec := t[1].s
			mod := -1
			if plus := strings.LastIndexByte(spec, '+'); plus >= 0 {
				m := spec[:plus]
				if len(m) >= tokLen {
					m = m[:tokLen-1]
				}
				mod = BtnIndex(m)
				if mod < 0 {
					return nil, fail(line, "unknown button", m)
				}
				spec = spec[plus+1:]
			}
			btn := BtnIndex(spec)
			if btn < 0 {
				return nil, fail(line, "unknown button", spec)
			}
			act, msg, bad := parseAction(t, 2)
			if msg != "" {
				return nil, fail(line, msg, bad)
			}
			act.Line = line
			if mod >= 0 {
				if !prof.HasMod(Buttons[mod]) {
					return nil, fail(line, "chord modifier is not listed in 'modifiers':", Buttons[mod])
				}
				if mod == btn {
					return nil, fail(line, "a button cannot be chorded with itself", "")
				}
				if (Buttons[mod] == "MENU" && Buttons[btn] == "SELECT") || (Buttons[mod] == "SELECT" && Buttons[btn] == "MENU") {
					return nil, fail(line, "MENU+SELECT is reserved for quitting", "")
				}
				if lay.chord(Buttons[mod], Buttons[btn]) >= 0 {
					return nil, fail(line, "duplicate chord", t[1].s)
				}
				if len(lay.Chords) >= MaxChords {
					return nil, fail(line, "too many chords in layer", "")
				}
				lay.Chords = append(lay.Chords, Chord{Buttons[mod], Buttons[btn], act})
			} else {
				if lay.Plain[btn].Kind != KUnset {
					return nil, fail(line, "duplicate binding for", t[1].s)
				}
				lay.Plain[btn] = act
			}
		default:
			return nil, fail(line, "unknown statement", kw)
		}
	}
	if !seenHeader {
		return nil, fail(1, "file must start with 'mlayers 1'", "")
	}
	for _, p := range cfg.Profiles {
		if len(p.Layers) < 1 {
			return nil, fail(1, "profile has no layers:", p.Name)
		}
		var err error
		p.ForEachAction(func(a *Action) {
			if err != nil || a.Kind != KLayer || a.Op == "RESET" {
				return
			}
			i := p.FindLayer(a.Layer)
			if i < 0 {
				err = fail(a.Line, "unknown layer", a.Layer)
			} else if i == 0 {
				err = fail(a.Line, "the base layer is always on; use 'layer reset'", "")
			}
		})
		if err != nil {
			return nil, err
		}
	}
	return cfg, nil
}

// ------------------------------------------------------------- the model --

func (l *Layer) chord(mod, btn string) int {
	for i, c := range l.Chords {
		if c.Mod == mod && c.Btn == btn {
			return i
		}
	}
	return -1
}

// Plain returns the plain binding of a button (KUnset when there is none).
func (l *Layer) Get(btn string) Action { return l.Plain[BtnIndex(btn)] }

// GetChord returns the mod+btn binding.
func (l *Layer) GetChord(mod, btn string) Action {
	if i := l.chord(mod, btn); i >= 0 {
		return l.Chords[i].Act
	}
	return Action{}
}

// Set binds a button; KUnset removes the binding.
func (l *Layer) Set(btn string, a Action) { l.Plain[BtnIndex(btn)] = a }

// SetChord binds mod+btn; KUnset removes it. It fails when the layer is full.
func (l *Layer) SetChord(mod, btn string, a Action) error {
	i := l.chord(mod, btn)
	switch {
	case a.Kind == KUnset && i >= 0:
		l.Chords = append(l.Chords[:i], l.Chords[i+1:]...)
	case a.Kind == KUnset:
	case i >= 0:
		l.Chords[i].Act = a
	case len(l.Chords) >= MaxChords:
		return fmt.Errorf("a layer can hold at most %d chords", MaxChords)
	default:
		l.Chords = append(l.Chords, Chord{mod, btn, a})
	}
	return nil
}

func (p *Profile) HasMod(btn string) bool {
	for _, m := range p.Mods {
		if m == btn {
			return true
		}
	}
	return false
}

// SetMod makes btn a modifier (or not); turning one off deletes the chords
// that used it, and the number deleted is returned.
func (p *Profile) SetMod(btn string, on bool) int {
	removed := 0
	if on == p.HasMod(btn) {
		return 0
	}
	var mods []string
	for _, b := range Buttons {
		if (b == btn && on) || (b != btn && p.HasMod(b)) {
			mods = append(mods, b)
		}
	}
	p.Mods = mods
	if !on {
		for _, l := range p.Layers {
			kept := l.Chords[:0]
			for _, c := range l.Chords {
				if c.Mod == btn {
					removed++
				} else {
					kept = append(kept, c)
				}
			}
			l.Chords = kept
		}
	}
	return removed
}

// ForEachAction visits every binding, plain ones first, then chords.
func (p *Profile) ForEachAction(fn func(*Action)) {
	for _, l := range p.Layers {
		for i := range l.Plain {
			fn(&l.Plain[i])
		}
		for i := range l.Chords {
			fn(&l.Chords[i].Act)
		}
	}
}

// FindLayer is case-insensitive, like the shim; -1 when there is none.
func (p *Profile) FindLayer(name string) int {
	for i, l := range p.Layers {
		if asciiEq(l.Name, name) {
			return i
		}
	}
	return -1
}

// UniqueLayerName returns base, or base 2, base 3... when taken.
func (p *Profile) UniqueLayerName(base string) string {
	base = trunc(base)
	if p.FindLayer(base) < 0 {
		return base
	}
	for n := 2; ; n++ {
		s := strconv.Itoa(n)
		name := trunc(base[:minInt(len(base), NameMax-len(s)-1)]) + " " + s
		if p.FindLayer(name) < 0 {
			return name
		}
	}
}

func (p *Profile) AddLayer(name string) (*Layer, error) {
	if len(p.Layers) >= MaxLayers {
		return nil, fmt.Errorf("a profile can hold at most %d layers", MaxLayers)
	}
	l := &Layer{Name: p.UniqueLayerName(name)}
	p.Layers = append(p.Layers, l)
	return l, nil
}

// RenameLayer renames layer i and every binding that points at it.
func (p *Profile) RenameLayer(i int, name string) {
	old := p.Layers[i].Name
	name = trunc(name)
	p.ForEachAction(func(a *Action) {
		if a.Kind == KLayer && a.Op != "RESET" && asciiEq(a.Layer, old) {
			a.Layer = name
		}
	})
	p.Layers[i].Name = name
}

// DeleteLayer removes layer i (never the base) and every binding that pointed
// at it, returning how many bindings that was.
func (p *Profile) DeleteLayer(i int) int {
	if i <= 0 || i >= len(p.Layers) {
		return 0
	}
	name := p.Layers[i].Name
	n := 0
	p.Layers = append(p.Layers[:i], p.Layers[i+1:]...)
	p.ForEachAction(func(a *Action) {
		if a.Kind == KLayer && a.Op != "RESET" && asciiEq(a.Layer, name) {
			*a = Action{}
			n++
		}
	})
	for _, l := range p.Layers { // chords whose action was cleared go away
		kept := l.Chords[:0]
		for _, c := range l.Chords {
			if c.Act.Kind != KUnset {
				kept = append(kept, c)
			}
		}
		l.Chords = kept
	}
	return n
}

// LayersSwitchedBy lists the bindings that switch layer i on, as text such as
// "MENU+X (toggle)".
func (p *Profile) LayersSwitchedBy(i int) []string {
	var out []string
	name := p.Layers[i].Name
	for _, l := range p.Layers {
		for bi, a := range l.Plain {
			if a.Kind == KLayer && a.Op != "RESET" && asciiEq(a.Layer, name) {
				out = append(out, Buttons[bi]+" ("+strings.ToLower(a.Op)+")")
			}
		}
		for _, c := range l.Chords {
			if c.Act.Kind == KLayer && c.Act.Op != "RESET" && asciiEq(c.Act.Layer, name) {
				out = append(out, c.Mod+"+"+c.Btn+" ("+strings.ToLower(c.Act.Op)+")")
			}
		}
	}
	return out
}

// Groups lists the exclusive groups in use.
func (p *Profile) Groups() []string {
	var out []string
	seen := map[string]bool{}
	for _, l := range p.Layers {
		if l.Group != "" && !seen[l.Group] {
			seen[l.Group] = true
			out = append(out, l.Group)
		}
	}
	return out
}

func (a Action) clone() Action { return a }

func (l *Layer) Clone() *Layer {
	c := *l
	c.Chords = append([]Chord(nil), l.Chords...)
	return &c
}

func (p *Profile) Clone() *Profile {
	c := *p
	c.Mods = append([]string(nil), p.Mods...)
	c.Layers = nil
	for _, l := range p.Layers {
		c.Layers = append(c.Layers, l.Clone())
	}
	return &c
}

func (c *Config) Clone() *Config {
	n := *c
	n.Profiles = nil
	for _, p := range c.Profiles {
		n.Profiles = append(n.Profiles, p.Clone())
	}
	return &n
}

// ActiveProfile is the profile the shim will use (the first when none matches).
func (c *Config) ActiveProfile() *Profile {
	for _, p := range c.Profiles {
		if c.Active != "" && asciiEq(p.Name, c.Active) {
			return p
		}
	}
	if len(c.Profiles) > 0 {
		return c.Profiles[0]
	}
	return nil
}

func (c *Config) FindProfile(name string) int {
	for i, p := range c.Profiles {
		if asciiEq(p.Name, name) {
			return i
		}
	}
	return -1
}

func (c *Config) UniqueProfileName(base string) string {
	base = trunc(base)
	if c.FindProfile(base) < 0 {
		return base
	}
	for n := 2; ; n++ {
		s := strconv.Itoa(n)
		name := trunc(base[:minInt(len(base), NameMax-len(s)-1)]) + " " + s
		if c.FindProfile(name) < 0 {
			return name
		}
	}
}

// RenameProfile keeps "active" pointing at the renamed profile.
func (c *Config) RenameProfile(i int, name string) {
	if asciiEq(c.Profiles[i].Name, c.Active) {
		c.Active = trunc(name)
	}
	c.Profiles[i].Name = trunc(name)
}

// DeleteProfile removes profile i; active moves to the first one if needed.
func (c *Config) DeleteProfile(i int) {
	wasActive := asciiEq(c.Profiles[i].Name, c.Active)
	c.Profiles = append(c.Profiles[:i], c.Profiles[i+1:]...)
	if wasActive {
		c.Active = ""
		if len(c.Profiles) > 0 {
			c.Active = c.Profiles[0].Name
		}
	}
}

// ---------------------------------------------------------- serializing --

func quote(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
}

// Text is the action in layers.cfg syntax.
func (a Action) Text() string {
	low := strings.ToLower
	pct := func() string {
		if a.Pct == 100 || a.Pct == 0 {
			return ""
		}
		return " " + strconv.Itoa(a.Pct)
	}
	switch a.Kind {
	case KNone:
		return "none"
	case KPad:
		return "pad " + a.Pad
	case KStick:
		return "stick " + a.Stick + " " + low(a.Dir) + pct()
	case KMMove:
		return "mouse move " + low(a.Dir) + pct()
	case KMBtn:
		return "mouse click " + low(a.MBtn)
	case KMWheel:
		return "mouse wheel " + low(a.Dir)
	case KKey:
		m := ""
		if a.Mods&ModCtrl != 0 {
			m += "C-"
		}
		if a.Mods&ModShift != 0 {
			m += "S-"
		}
		if a.Mods&ModAlt != 0 {
			m += "A-"
		}
		if a.Mods&ModWin != 0 {
			m += "W-"
		}
		return "key " + m + a.Key
	case KLayer:
		if a.Op == "RESET" {
			return "layer reset"
		}
		return "layer " + low(a.Op) + " " + quote(a.Layer)
	}
	return ""
}

// Serialize writes the whole config in the canonical layout.
func (c *Config) Serialize() string {
	var b strings.Builder
	b.WriteString("# Moonlight layers - written by Moonlight Controls.\n")
	b.WriteString("# You can edit this by hand; comments are not kept when the app saves.\n")
	b.WriteString("mlayers 1\n")
	if c.Enabled {
		b.WriteString("enabled 1\n")
	} else {
		b.WriteString("enabled 0\n")
	}
	if c.Active != "" {
		b.WriteString("active " + quote(c.Active) + "\n")
	}
	for _, p := range c.Profiles {
		b.WriteString("\nprofile " + quote(p.Name) + "\n")
		b.WriteString("  mouse_speed " + strconv.Itoa(p.MouseSpeed) + "\n")
		b.WriteString("  mouse_accel " + strconv.Itoa(p.MouseAccel) + "\n")
		b.WriteString("  wheel_rate " + strconv.Itoa(p.WheelRate) + "\n")
		b.WriteString("  modifiers " + strings.Join(p.Mods, " ") + "\n")
		for i, l := range p.Layers {
			b.WriteString("  layer " + quote(l.Name) + "\n")
			if i == 0 {
				b.WriteString("    base\n")
			} else if l.Group != "" {
				b.WriteString("    group " + l.Group + "\n")
			}
			for bi, a := range l.Plain {
				if a.Kind != KUnset {
					b.WriteString("    bind " + Buttons[bi] + " " + a.Text() + "\n")
				}
			}
			for _, ch := range l.Chords {
				b.WriteString("    bind " + ch.Mod + "+" + ch.Btn + " " + ch.Act.Text() + "\n")
			}
		}
	}
	return b.String()
}

// Check serializes and parses again, the way the shim will read the file.
func (c *Config) Check() error {
	_, err := Parse(c.Serialize())
	return err
}
