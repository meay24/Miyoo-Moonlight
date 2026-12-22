package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// press sends button presses (down, then up) to the app.
func press(a *App, names ...string) {
	for _, n := range names {
		i := BtnIndex(strings.ToUpper(n))
		if i < 0 {
			panic("unknown button " + n)
		}
		a.Handle(Event{Btn: i, Code: evdevCodes[i], Down: true})
		a.Handle(Event{Btn: i, Code: evdevCodes[i], Down: false})
	}
}

func newTestApp(t *testing.T) *App {
	t.Helper()
	dir := t.TempDir()
	a := NewApp(DefaultConfig(), filepath.Join(dir, "cfg", "layers.cfg"))
	a.Now = func() time.Time { return time.Unix(1000, 0) }
	a.Push(NewHome(a))
	return a
}

// editorFor opens the editor on profile 0 of a fresh app.
func editorFor(t *testing.T) (*App, *EditorScreen) {
	a := newTestApp(t)
	e := NewEditor(a.Cfg.Profiles[0])
	a.Push(e)
	return a, e
}

func top(a *App) Screen { return a.stack[len(a.stack)-1] }

func render(a *App) *Canvas {
	c := NewCanvas()
	a.Draw(c)
	return c
}

func TestHomeToEditorToBinding(t *testing.T) {
	a := newTestApp(t)
	// Home: Use layers -> first profile -> its menu -> Edit layers
	press(a, "down", "a", "a")
	e, ok := top(a).(*EditorScreen)
	if !ok {
		t.Fatalf("expected the editor, got %T", top(a))
	}
	if e.P != a.Cfg.Profiles[0] || e.Sel != bA {
		t.Fatalf("editor on %q, selected %s", e.P.Name, Buttons[e.Sel])
	}
	// move to X (up-left of A is Y...): select X directly, then A -> Gamepad -> choose "Y"
	e.Sel = bX
	press(a, "a")      // picker, cursor on "Gamepad button"
	press(a, "a")      // gamepad list, cursor on the current button (X)
	press(a, "down")   // Y
	press(a, "a")
	if got := e.P.Layers[0].Get("X"); got.Kind != KPad || got.Pad != "Y" {
		t.Fatalf("X is bound to %+v", got)
	}
	if !a.Dirty {
		t.Error("editing should mark the config unsaved")
	}
	if _, ok := top(a).(*EditorScreen); !ok {
		t.Errorf("should be back in the editor, on %T", top(a))
	}
}

func TestStickWithStrengthOnOverlay(t *testing.T) {
	a, e := editorFor(t)
	e.Layer = 1 // Camera: L2 is transparent here, so the picker starts on "Transparent"
	e.Sel = bL2
	press(a, "a", "down", "down", "down", "a") // Disabled, Gamepad, Analog stick
	press(a, "left", "left")                    // strength 90 (the cursor starts on the Strength row)
	press(a, "down", "down", "a")               // Left stick: up, then down
	got := e.P.Layers[1].Get("L2")
	if got.Kind != KStick || got.Stick != "L" || got.Dir != "DOWN" || got.Pct != 90 {
		t.Fatalf("got %+v", got)
	}
	if err := a.Cfg.Check(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(a.Cfg.Serialize(), "bind L2 stick L down 90") {
		t.Error("not serialized:\n" + a.Cfg.Serialize())
	}
}

func TestKeyBindingWithModifiers(t *testing.T) {
	a, e := editorFor(t)
	e.Sel = bY
	// picker -> Keyboard key (3 down from Gamepad) -> toggle Ctrl and Shift -> pick key
	press(a, "a", "down", "down", "down", "a")
	press(a, "down", "right")      // Ctrl on
	press(a, "down", "right")      // Shift on
	press(a, "up", "up", "a")      // choose key
	press(a, "down", "down", "a")  // category "Function keys"... (see below)
	// the categories are Letters, Numbers, Function keys: index 2 is two downs from the top
	press(a, "a") // first key: F1
	if m, ok := top(a).(*Menu); !ok || m.Sel != 6 {
		t.Fatalf("the cursor should be on 'Use this key', screen %T", top(a))
	}
	press(a, "a")
	got := e.P.Layers[0].Get("Y")
	if got.Kind != KKey || got.Key != "F1" || got.Mods != ModCtrl|ModShift {
		t.Fatalf("got %+v", got)
	}
	if !strings.Contains(a.Cfg.Serialize(), "bind Y key C-S-F1") {
		t.Error("serialized wrongly:\n" + a.Cfg.Serialize())
	}
}

func TestChordViewEditsChords(t *testing.T) {
	a, e := editorFor(t)
	press(a, "y") // MENU+ view
	if e.mod() != "MENU" {
		t.Fatal("view should be MENU")
	}
	e.Sel = bB
	press(a, "a", "down", "down", "a") // picker (starts on "Nothing") -> Analog stick
	press(a, "down", "a")              // Left stick up
	ch := e.P.Layers[0].GetChord("MENU", "B")
	if ch.Kind != KStick {
		t.Fatalf("chord not stored: %+v", ch)
	}
	if e.P.Layers[0].Get("B").Pad != "B" {
		t.Error("the plain binding of B must not change")
	}
	// the reserved chord is not editable
	e.Sel = bSELECT
	press(a, "a")
	if _, ok := top(a).(*EditorScreen); !ok {
		t.Error("MENU+SELECT must not open the picker")
	}
	// Select clears a chord
	e.Sel = bB
	press(a, "select")
	if e.P.Layers[0].GetChord("MENU", "B").Kind != KUnset {
		t.Error("select should clear the chord")
	}
}

func TestSwitchLayerWithNewLayer(t *testing.T) {
	a, e := editorFor(t)
	n := len(e.P.Layers)
	e.Sel = bL2
	press(a, "a", "down", "down", "down", "down", "a") // picker -> Switch layer
	press(a, "a")                                      // op: Toggle
	// target list: Camera, Move, Mouse, + New layer...
	press(a, "down", "down", "down", "a")
	for _, k := range []string{"a", "a", "a"} { // typing on the keyboard: cursor starts on "q"
		press(a, k)
	}
	press(a, "start")
	if len(e.P.Layers) != n+1 {
		t.Fatalf("expected a new layer, have %d", len(e.P.Layers))
	}
	got := e.P.Layers[0].Get("L2")
	if got.Kind != KLayer || got.Op != "TOGGLE" || got.Layer != e.P.Layers[n].Name {
		t.Fatalf("got %+v, layer %q", got, e.P.Layers[n].Name)
	}
	if err := a.Cfg.Check(); err != nil {
		t.Fatal(err)
	}
}

func TestTransparentDisabledAndClear(t *testing.T) {
	a, e := editorFor(t)
	e.Layer = 1
	e.Sel = bL1
	press(a, "a", "down", "a") // top menu: Transparent, Disabled, ...; cursor starts on Transparent? choose Disabled
	if got := e.P.Layers[1].Get("L1"); got.Kind != KNone {
		// the cursor starts on the first row with a value mark (Transparent): one down is Disabled
		t.Fatalf("got %+v", got)
	}
	press(a, "select")
	if e.P.Layers[1].Get("L1").Kind != KUnset {
		t.Error("select should make it transparent again")
	}
	// the base layer offers 'Nothing', not 'Disabled'
	e.Layer = 0
	press(a, "a")
	m := top(a).(*Menu)
	m.refresh()
	if strings.Contains(m.items[0].Label, "Disabled") || m.items[0].Label != "Nothing (not bound)" {
		t.Errorf("base layer first row: %q", m.items[0].Label)
	}
}

func TestLayerMenuRenameGroupDelete(t *testing.T) {
	a, e := editorFor(t)
	e.Layer = 1
	press(a, "x") // layer menu
	press(a, "a") // rename
	// clear the existing name (6 letters) with B, type "Cam"
	for i := 0; i < 8; i++ {
		press(a, "b")
	}
	press(a, "start") // empty name: ignored
	if e.P.Layers[1].Name != "Camera" {
		t.Fatalf("empty name must be ignored, got %q", e.P.Layers[1].Name)
	}
	press(a, "x", "a")
	for i := 0; i < 6; i++ {
		press(a, "b")
	}
	press(a, "down", "down", "a", "a", "start") // "Wew" hmm: row 1 col 0 = Q... just type a few letters
	if e.P.Layers[1].Name == "Camera" {
		t.Fatal("rename did not apply")
	}
	name := e.P.Layers[1].Name
	if got := e.P.Layers[0].GetChord("MENU", "X"); got.Layer != name {
		t.Errorf("reference should follow the rename: %+v", got)
	}
	// delete with confirmation
	press(a, "x", "down", "down", "down", "a")
	if _, ok := top(a).(*Menu); !ok {
		t.Fatal("expected the confirm dialog")
	}
	press(a, "up", "a") // "Delete"
	for _, l := range e.P.Layers {
		if l.Name == name {
			t.Error("layer should be gone")
		}
	}
	if e.P.Layers[0].chord("MENU", "X") >= 0 {
		t.Error("the chord that switched to it should be gone")
	}
	if err := a.Cfg.Check(); err != nil {
		t.Error(err)
	}
}

func TestProfilesFromHome(t *testing.T) {
	a := newTestApp(t)
	cfg := a.Cfg
	// profile 2 menu: Use this profile
	press(a, "down", "down", "a", "down", "a")
	if cfg.Active != "Classic keyboard" {
		t.Fatalf("active %q", cfg.Active)
	}
	// duplicate
	press(a, "a", "down", "down", "down", "down", "a")
	if len(cfg.Profiles) != 3 || cfg.Profiles[2].Name != "Classic keyboard copy" {
		t.Fatalf("profiles: %d", len(cfg.Profiles))
	}
	if err := cfg.Check(); err != nil {
		t.Fatal(err)
	}
	// delete the copy (confirm)
	press(a, "down", "a", "down", "down", "down", "down", "down", "a", "up", "a")
	if len(cfg.Profiles) != 2 {
		t.Fatalf("after delete: %d profiles", len(cfg.Profiles))
	}
	// the single remaining profile cannot be deleted
	cfg.DeleteProfile(0)
	a.stack = a.stack[:1]
	press(a, "down", "a", "down", "down", "down", "down", "down", "a")
	if len(cfg.Profiles) != 1 {
		t.Error("the last profile must stay")
	}
}

func TestNewProfileFromTemplate(t *testing.T) {
	a := newTestApp(t)
	cfg := a.Cfg
	// home: Use layers(1) -> +New profile is 4 downs away (idx 5)
	press(a, "down", "down", "down", "a")
	press(a, "a") // first template: Controller with layers
	for _, k := range []string{"a", "a"} {
		press(a, k)
	}
	press(a, "start")
	if len(cfg.Profiles) != 3 {
		t.Fatalf("profiles: %d", len(cfg.Profiles))
	}
	if len(cfg.Profiles[2].Layers) != 4 {
		t.Errorf("template layers: %d", len(cfg.Profiles[2].Layers))
	}
	if cfg.FindProfile(cfg.Profiles[2].Name) != 2 || cfg.Profiles[2].Name == cfg.Profiles[0].Name {
		t.Errorf("profile names must be unique: %q", cfg.Profiles[2].Name)
	}
}

func TestProfileSettings(t *testing.T) {
	a := newTestApp(t)
	p := a.Cfg.Profiles[0]
	a.Push(profileSettings(p))
	press(a, "right", "right") // speed +100
	if p.MouseSpeed != 600 {
		t.Errorf("speed %d", p.MouseSpeed)
	}
	for i := 0; i < 100; i++ {
		press(a, "left")
	}
	if p.MouseSpeed != 20 {
		t.Errorf("speed should stop at 20, got %d", p.MouseSpeed)
	}
	for i := 0; i < 100; i++ {
		press(a, "right")
	}
	if p.MouseSpeed != 3000 {
		t.Errorf("speed should stop at 3000, got %d", p.MouseSpeed)
	}
	press(a, "down", "a") // acceleration off
	if p.MouseAccel != 0 {
		t.Error("acceleration should be off")
	}
	press(a, "down", "left", "left")
	if p.WheelRate != 6 {
		t.Errorf("wheel %d", p.WheelRate)
	}
	// modifier menu: removing MENU asks first; it is the only one, so it is refused
	press(a, "down", "a")
	press(a, "a")
	if !p.HasMod("MENU") {
		t.Error("the last modifier must stay")
	}
	// add SELECT, then remove MENU with chords -> confirm
	m := top(a).(*Menu)
	m.Sel = BtnIndex("SELECT")
	press(a, "a")
	if !p.HasMod("SELECT") {
		t.Fatal("SELECT should be a modifier now")
	}
	m.Sel = BtnIndex("MENU")
	press(a, "a")
	if _, ok := top(a).(*Menu); !ok || !p.HasMod("MENU") {
		t.Fatal("expected a confirmation before dropping chords")
	}
	press(a, "up", "a")
	if p.HasMod("MENU") || p.Layers[0].chord("MENU", "X") >= 0 {
		t.Error("MENU and its chords should be gone")
	}
	if err := a.Cfg.Check(); err != nil {
		t.Error(err)
	}
}

func TestSaveAndReload(t *testing.T) {
	a := newTestApp(t)
	if err := a.Save(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(a.Path)
	if err != nil {
		t.Fatal(err)
	}
	c2, err := Parse(string(data))
	if err != nil {
		t.Fatal(err)
	}
	if c2.Serialize() != a.Cfg.Serialize() {
		t.Error("file does not match the config")
	}
	if _, err := os.Stat(a.Path + ".bak"); err == nil {
		t.Error("there was no earlier file, so no backup is needed")
	}

	// a new session: the file it started with is kept as .bak, once
	b := NewApp(c2, a.Path)
	b.Cfg.Profiles[0].MouseSpeed = 777
	b.Touch()
	if err := b.Save(); err != nil {
		t.Fatal(err)
	}
	if b.Dirty {
		t.Error("saving clears the flag")
	}
	bak, err := os.ReadFile(a.Path + ".bak")
	if err != nil || string(bak) != string(data) {
		t.Error("the file the session started with should be kept as .bak")
	}
	if _, err := os.Stat(a.Path + ".tmp"); err == nil {
		t.Error("temporary file left behind")
	}
	b.Cfg.Profiles[0].MouseSpeed = 888
	b.Save()
	if bak2, _ := os.ReadFile(a.Path + ".bak"); string(bak2) != string(data) {
		t.Error("the backup must keep the original, not the previous save")
	}
	// a config the shim would reject is never written
	b.Cfg.Profiles[0].Layers = nil
	before, _ := os.ReadFile(a.Path)
	if err := b.Save(); err == nil {
		t.Error("expected a validation error")
	}
	after, _ := os.ReadFile(a.Path)
	if string(before) != string(after) {
		t.Error("a failed save must leave the file alone")
	}
}

func TestLoadConfig(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "layers.cfg")
	cfg, fresh, err := loadConfig(p)
	if err != nil || !fresh || cfg == nil {
		t.Fatalf("missing file: %v %v", fresh, err)
	}
	os.WriteFile(p, []byte("mlayers 1\nbanana\n"), 0o644)
	cfg, fresh, err = loadConfig(p)
	if err == nil || !strings.Contains(err.Error(), "line 2") || !fresh || len(cfg.Profiles) != 2 {
		t.Fatalf("broken file: %v %v", fresh, err)
	}
	a := buildApp(p)
	if m, ok := top(a).(*Menu); !ok || !m.Popup || !strings.Contains(m.Message, "line 2") {
		t.Errorf("the error should be shown: %T", top(a))
	}
	render(a)
	good := DefaultConfig().Serialize()
	os.WriteFile(p, []byte(good), 0o644)
	cfg, fresh, err = loadConfig(p)
	if err != nil || fresh || cfg.Serialize() != good {
		t.Fatal("a good file loads as it is")
	}
}

func TestQuitFlow(t *testing.T) {
	a := newTestApp(t)
	press(a, "b")
	if !a.Quit {
		t.Error("clean exit should quit at once")
	}
	a = newTestApp(t)
	a.Touch()
	press(a, "b")
	if a.Quit {
		t.Fatal("unsaved changes must ask first")
	}
	press(a, "b") // keep editing
	if a.Quit || len(a.stack) != 1 {
		t.Fatal("B closes the question")
	}
	press(a, "b", "down", "a") // exit without saving
	if !a.Quit {
		t.Error("exit without saving")
	}
	a = newTestApp(t)
	a.Touch()
	press(a, "b", "a") // save and exit
	if !a.Quit || a.Dirty {
		t.Error("save and exit")
	}
	if _, err := os.Stat(a.Path); err != nil {
		t.Error("file not written")
	}
}

func TestEditorNavigationReachesEverything(t *testing.T) {
	seen := map[int]bool{bA: true}
	queue := []int{bA}
	for len(queue) > 0 {
		b := queue[0]
		queue = queue[1:]
		for _, d := range []int{bUP, bDOWN, bLEFT, bRIGHT} {
			if n := neighbour(b, d); n >= 0 && !seen[n] {
				seen[n] = true
				queue = append(queue, n)
			}
		}
	}
	if len(seen) != len(Buttons) {
		t.Errorf("only %d of %d buttons reachable with the D-pad", len(seen), len(Buttons))
	}
	// and moving back returns where you came from for the simple cases
	if neighbour(neighbour(bA, bLEFT), bRIGHT) != bA {
		t.Error("left then right from A")
	}
	if neighbour(neighbour(bUP, bDOWN), bUP) != bUP {
		t.Error("down then up from UP")
	}
	// tiles never overlap
	for i := range Buttons {
		for j := i + 1; j < len(Buttons); j++ {
			a, b := tileRect(i), tileRect(j)
			if a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H {
				t.Errorf("tiles %s and %s overlap", Buttons[i], Buttons[j])
			}
		}
	}
}

func TestTextInput(t *testing.T) {
	a := newTestApp(t)
	var got string
	ti := NewTextInput("x", "", 5, groupChars, func(_ *App, s string) { got = s })
	a.Push(ti)
	press(a, "a") // starts on Q; the first letter is upper case
	press(a, "a") // then lower case
	if ti.Value != "Qq" {
		t.Errorf("value %q", ti.Value)
	}
	press(a, "y") // space is not allowed in a group name
	if ti.Value != "Qq" {
		t.Errorf("space must be refused, got %q", ti.Value)
	}
	press(a, "down", "down", "down", "right", "a") // the Space key on the bottom row
	if ti.Value != "Qq" {
		t.Errorf("the Space key must be refused too, got %q", ti.Value)
	}
	press(a, "left", "up", "a", "a", "a", "a") // back on a letter key: typing stops at the maximum
	if len(ti.Value) != 5 {
		t.Errorf("max length: %q", ti.Value)
	}
	for i := 0; i < 6; i++ {
		press(a, "b")
	}
	if ti.Value != "" {
		t.Errorf("backspace: %q", ti.Value)
	}
	press(a, "start")
	if got != "" || len(a.stack) != 1 {
		t.Errorf("done: %q %d", got, len(a.stack))
	}
	// select cancels without calling back
	got = "unchanged"
	a.Push(NewTextInput("x", "abc", 5, nil, func(_ *App, s string) { got = s }))
	press(a, "select")
	if got != "unchanged" || len(a.stack) != 1 {
		t.Error("cancel must not call back")
	}
	// a name may contain spaces, and Shift works
	a.Push(NewTextInput("x", "", 23, nameChars, func(_ *App, s string) { got = s }))
	press(a, "a", "y", "x", "a", "start") // "Q", space, shift, then Q again (now upper)
	if got != "Q Q" {
		t.Errorf("got %q", got)
	}
}

func TestTesterLeavesOnSelectStart(t *testing.T) {
	a := newTestApp(t)
	a.Push(&Tester{})
	a.Handle(Event{Btn: bA, Code: 57, Down: true})
	a.Handle(Event{Btn: -1, Code: 116, Down: true}) // power: reported, not fatal
	a.Handle(Event{Btn: bSELECT, Code: 97, Down: true})
	if _, ok := top(a).(*Tester); !ok {
		t.Fatal("still testing")
	}
	a.Handle(Event{Btn: bSTART, Code: 28, Down: true})
	if _, ok := top(a).(*Tester); ok {
		t.Error("Select+Start should leave the tester")
	}
}

func TestEventFiltering(t *testing.T) {
	a := newTestApp(t)
	a.Touch()
	// repeats only count for the arrows; unmapped keys and releases are ignored
	a.Handle(Event{Btn: bB, Down: true, Repeat: true})
	if a.Quit || len(a.stack) != 1 {
		t.Error("a repeated B must not act")
	}
	a.Handle(Event{Btn: bDOWN, Down: true, Repeat: true})
	a.Handle(Event{Btn: -1, Code: 115, Down: true})
	a.Handle(Event{Btn: bB, Down: false})
	if len(a.stack) != 1 {
		t.Error("ignored events changed the stack")
	}
}

// Every screen must draw without panicking, with real content, in every state.
func TestRenderSmoke(t *testing.T) {
	a, e := editorFor(t)
	shots := map[string]*Canvas{}
	shot := func(name string) {
		c := render(a)
		shots[name] = c
		blank := true
		for _, p := range c.Pix[ScreenW*40:] {
			if p != colBG {
				blank = false
				break
			}
		}
		if blank {
			t.Errorf("%s drew nothing", name)
		}
	}
	for l := range e.P.Layers {
		for v := 0; v <= len(e.P.Mods); v++ {
			e.Layer, e.View = l, v
			for b := range Buttons {
				e.Sel = b
				shot("editor")
			}
		}
	}
	e.Layer, e.View = 0, 0
	for _, k := range [][]string{{"x"}, {"b", "a"}, {"b", "a", "a"}, {"b"}, {"a", "a"}, {"b", "b"}, {"a", "down", "a"}, {"b", "b"},
		{"a", "down", "down", "a"}, {"b", "b"}, {"a", "down", "down", "down", "a"}, {"a"}, {"a"}, {"b", "b", "b"},
		{"a", "down", "down", "down", "down", "a"}, {"a"}, {"b", "b", "b"}} {
		press(a, k...)
		shot("flow")
	}
	// every full-screen menu, long lists scrolled to the end
	a.Push(keyListMenu("Letters", func(string) {}))
	for i := 0; i < 30; i++ {
		press(a, "down")
		shot("letters")
	}
	press(a, "r1", "l1", "r1")
	shot("paged")
	a.Push(NewTextInput("t", "hello", 23, nil, func(*App, string) {}))
	for i := 0; i < 12; i++ {
		press(a, "right", "down")
		shot("keyboard")
	}
	a.Push(&Tester{})
	shot("tester")
	// the home screen with a toast, then another profile's editor
	a2 := newTestApp(t)
	a2.Toast("hello", false)
	render(a2)
	press(a2, "down", "down", "a", "a") // classic keyboard editor
	render(a2)
}

func TestLongNamesStayInsideTheirBoxes(t *testing.T) {
	a, e := editorFor(t)
	long := "0123456789012345678901"
	e.P.RenameLayer(1, long)
	e.P.Layers[0].Set("A", Action{Kind: KLayer, Op: "TOGGLE", Layer: long})
	e.P.Layers[0].Set("B", Action{Kind: KKey, Key: "ESC", Mods: ModCtrl | ModShift | ModAlt | ModWin})
	c := render(a)
	// nothing may be drawn outside the device frame's tiles into the margin column
	for y := 70; y < 320; y++ {
		for x := 0; x < 3; x++ {
			if c.Pix[y*ScreenW+x] != colBG {
				t.Fatalf("pixel outside the frame at %d,%d", x, y)
			}
		}
	}
	for _, s := range []string{"Tgl:" + long, "Ctrl+Shift+Alt+Win+Esc"} {
		for _, tile := range []int{bA, bB} {
			r := tileRect(tile)
			if fontRegular.Fit(s, r.W-14) == s {
				t.Errorf("%q should have been shortened", s)
			}
		}
	}
}

func TestKeyTileLabelsStayDistinct(t *testing.T) {
	want := map[string]Action{
		"F1":        {Kind: KKey, Key: "F1"},
		"Ctrl+F1":   {Kind: KKey, Key: "F1", Mods: ModCtrl},
		"CS+F1":     {Kind: KKey, Key: "F1", Mods: ModCtrl | ModShift},
		"CSA+F1":    {Kind: KKey, Key: "F1", Mods: ModCtrl | ModShift | ModAlt},
		"CSAW+Esc":  {Kind: KKey, Key: "ESC", Mods: ModCtrl | ModShift | ModAlt | ModWin},
		"Shift+Tab": {Kind: KKey, Key: "TAB", Mods: ModShift},
	}
	for label, act := range want {
		if got := act.Label(); got != label {
			t.Errorf("Label() = %q, want %q", got, label)
		}
		r := tileRect(bA)
		if fontRegular.Fit(label, r.W-14) != label {
			t.Errorf("%q does not fit on a tile", label)
		}
	}
	// the info panel spells the combination out
	if d := (Action{Kind: KKey, Key: "F1", Mods: ModCtrl | ModShift | ModAlt}).Describe(); !strings.Contains(d, "Ctrl + Shift + Alt") {
		t.Errorf("Describe() = %q, want the full modifier names", d)
	}
}
