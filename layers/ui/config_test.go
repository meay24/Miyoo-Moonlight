package main

import (
	"bufio"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const root = ".." // the layers/ folder, relative to ui/

func readManifest(t *testing.T) [][3]string {
	f, err := os.Open(filepath.Join(root, "tests/corpus/MANIFEST"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out [][3]string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		p := strings.Split(sc.Text(), "\t")
		for len(p) < 3 {
			p = append(p, "")
		}
		out = append(out, [3]string{p[0], p[1], p[2]})
	}
	return out
}

// The same corpus the C parser is tested with: both must agree on every file.
func TestCorpus(t *testing.T) {
	m := readManifest(t)
	if len(m) < 60 {
		t.Fatalf("only %d corpus entries", len(m))
	}
	for _, e := range m {
		data, err := os.ReadFile(filepath.Join(root, "tests/corpus", e[1]))
		if err != nil {
			t.Fatal(err)
		}
		_, perr := Parse(string(data))
		if e[0] == "valid" {
			if perr != nil {
				t.Errorf("%s rejected: %v", e[1], perr)
			}
			continue
		}
		if perr == nil {
			t.Errorf("%s should have been rejected", e[1])
		} else if !strings.Contains(perr.Error(), e[2]) {
			t.Errorf("%s: error %q should mention %q", e[1], perr, e[2])
		}
	}
}

func TestKeysGolden(t *testing.T) {
	f, err := os.Open(filepath.Join(root, "tests/keys.golden"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	n := 0
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		p := strings.Fields(sc.Text())
		if len(p) != 2 {
			continue
		}
		vk, _ := strconv.ParseInt(p[1], 16, 32)
		k := lookupKey(p[0])
		if k == nil || k.VK != int(vk) {
			t.Errorf("key %s: %+v, want vk %x", p[0], k, vk)
		}
		n++
	}
	if n != len(keyTable) {
		t.Errorf("golden has %d keys, table has %d", n, len(keyTable))
	}
	for _, k := range keyTable {
		if k.Label == "" || k.Cat == "" {
			t.Errorf("key %s has no label or category", k.Name)
		}
	}
}

func TestTemplatesAndDefault(t *testing.T) {
	for i := range templateNames {
		p := NewProfileFromTemplate(i)
		c := &Config{Enabled: true, Active: p.Name, Profiles: []*Profile{p}}
		if err := c.Check(); err != nil {
			t.Errorf("template %d: %v", i, err)
		}
	}
	d := DefaultConfig()
	if err := d.Check(); err != nil {
		t.Fatal(err)
	}
	p := d.ActiveProfile()
	if p == nil || p.Name != "Controller layers" || len(p.Layers) != 4 {
		t.Fatalf("default profile: %+v", p)
	}
	// the three examples from the feature request
	if a := p.Layers[1].Get("X"); a.Kind != KStick || a.Stick != "R" || a.Dir != "UP" {
		t.Errorf("camera X: %+v", a)
	}
	if a := p.Layers[0].GetChord("MENU", "X"); a.Kind != KLayer || a.Op != "TOGGLE" || a.Layer != "Camera" {
		t.Errorf("MENU+X: %+v", a)
	}
	if a := p.Layers[3].Get("L2"); a.Kind != KMBtn || a.MBtn != "LEFT" {
		t.Errorf("mouse L2: %+v", a)
	}
}

func canonical(s string) string {
	// drop the two header comment lines the editor adds
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if strings.HasPrefix(l, "#") {
			continue
		}
		out = append(out, l)
	}
	return strings.Join(out, "\n")
}

// TestRoundTrip: parse -> serialize -> parse -> serialize is stable.
func TestRoundTrip(t *testing.T) {
	for _, e := range readManifest(t) {
		if e[0] != "valid" {
			continue
		}
		data, _ := os.ReadFile(filepath.Join(root, "tests/corpus", e[1]))
		c1, err := Parse(string(data))
		if err != nil {
			t.Fatal(err)
		}
		s1 := c1.Serialize()
		c2, err := Parse(s1)
		if err != nil {
			t.Fatalf("%s: serialized output rejected: %v\n%s", e[1], err, s1)
		}
		if s2 := c2.Serialize(); s1 != s2 {
			t.Errorf("%s: serialize is not stable:\n%s\n---\n%s", e[1], s1, s2)
		}
	}
}

// ---- cross-check against the C parser ----

func cdump(t *testing.T, text string) (string, error) {
	bin := filepath.Join(root, "build/cfgdump")
	if _, err := os.Stat(bin); err != nil {
		if os.Getenv("MLAYERS_REQUIRE_CFGDUMP") != "" { // set by `make ui-test`
			t.Fatal("build/cfgdump missing")
		}
		t.Skip("build/cfgdump missing (run `make` in the project root)")
	}
	p := filepath.Join(t.TempDir(), "x.cfg")
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(bin, p).CombinedOutput()
	return string(out), err
}

func TestAgainstCParser(t *testing.T) {
	cases := map[string]*Config{"default": DefaultConfig()}
	for _, e := range readManifest(t) {
		if e[0] != "valid" {
			continue
		}
		data, _ := os.ReadFile(filepath.Join(root, "tests/corpus", e[1]))
		c, _ := Parse(string(data))
		cases[e[1]] = c
	}
	for name, c := range cases {
		s := c.Serialize()
		out, err := cdump(t, s)
		if err != nil {
			t.Errorf("%s: C parser rejected the editor's output: %s", name, out)
			continue
		}
		if canonical(s) != out {
			t.Errorf("%s: C reads something else than Go wrote:\n--- Go\n%s\n--- C\n%s", name, canonical(s), out)
		}
	}
}

// randomConfig builds a valid config through the model API only.
func randomConfig(r *rand.Rand) *Config {
	names := []string{"Base", "Camera", "Mouse mode", `He said "hi"`, `back\slash`, "a#b", "Layer 2", "x", "ÄÖ ü", "  spaced  ", "0123456789012345678901"}
	groups := []string{"FACE", "DPAD", "G1", "X_Y", "-"}
	pick := func(s []string) string { return s[r.Intn(len(s))] }
	dirs := []string{"UP", "DOWN", "LEFT", "RIGHT"}
	c := &Config{Enabled: r.Intn(5) != 0}
	for pi, np := 0, 1+r.Intn(MaxProfiles); pi < np; pi++ {
		p := newProfile(c.UniqueProfileName(pick(names)))
		p.MouseSpeed = 20 + r.Intn(2981)
		p.MouseAccel = r.Intn(2)
		p.WheelRate = 1 + r.Intn(30)
		p.Mods = nil
		for _, b := range Buttons {
			if r.Intn(4) == 0 {
				p.Mods = append(p.Mods, b)
			}
		}
		if len(p.Mods) == 0 {
			p.Mods = []string{"MENU"}
		}
		p.Layers = []*Layer{{Name: p.UniqueLayerName(pick(names))}}
		for nl := r.Intn(MaxLayers); nl > 0; nl-- {
			l, _ := p.AddLayer(pick(names))
			if r.Intn(2) == 0 {
				l.Group = pick(groups)
			}
		}
		rnd := func() Action {
			a := Action{Pct: 100}
			switch r.Intn(10) {
			case 0:
				a.Kind = KNone
			case 1, 2:
				a.Kind, a.Pad = KPad, PadButtons[r.Intn(len(PadButtons))]
			case 3:
				a.Kind, a.Stick, a.Dir, a.Pct = KStick, []string{"L", "R"}[r.Intn(2)], pick(dirs), 1+r.Intn(100)
			case 4:
				a.Kind, a.Dir, a.Pct = KMMove, pick(dirs), 1+r.Intn(100)
			case 5:
				a.Kind, a.MBtn = KMBtn, pick([]string{"LEFT", "RIGHT", "MIDDLE", "X1", "X2"})
			case 6:
				a.Kind, a.Dir = KMWheel, pick([]string{"UP", "DOWN"})
			case 7, 8:
				a.Kind, a.Key, a.Mods = KKey, keyTable[r.Intn(len(keyTable))].Name, r.Intn(16)
			default:
				a.Kind = KLayer
				a.Op = pick([]string{"TOGGLE", "HOLD", "ON", "OFF", "ONLY", "RESET"})
				if len(p.Layers) < 2 {
					a.Op = "RESET"
				}
				if a.Op != "RESET" {
					a.Layer = p.Layers[1+r.Intn(len(p.Layers)-1)].Name
				}
			}
			return a
		}
		for _, l := range p.Layers {
			for _, b := range Buttons {
				if r.Intn(2) == 0 {
					l.Set(b, rnd())
				}
			}
			for n := r.Intn(8); n > 0; n-- {
				m, b := pick(p.Mods), Buttons[r.Intn(len(Buttons))]
				if m == b || (m == "MENU" && b == "SELECT") || (m == "SELECT" && b == "MENU") {
					continue
				}
				_ = l.SetChord(m, b, rnd())
			}
		}
		c.Profiles = append(c.Profiles, p)
	}
	c.Active = pick([]string{c.Profiles[0].Name, c.Profiles[len(c.Profiles)-1].Name, ""})
	return c
}

func TestRandomAgainstCParser(t *testing.T) {
	r := rand.New(rand.NewSource(20261215))
	for i := 0; i < 300; i++ {
		c := randomConfig(r)
		s := c.Serialize()
		if _, err := Parse(s); err != nil {
			t.Fatalf("#%d: Go rejects its own output: %v\n%s", i, err, s)
		}
		out, err := cdump(t, s)
		if err != nil {
			t.Fatalf("#%d: C parser rejected the editor's output: %s\n%s", i, out, s)
		}
		if canonical(s) != out {
			t.Fatalf("#%d: C reads something else than Go wrote:\n--- Go\n%s\n--- C\n%s", i, canonical(s), out)
		}
	}
}

func TestEditingOperations(t *testing.T) {
	c := DefaultConfig()
	p := c.Profiles[0]

	// renaming a layer follows every reference to it
	p.RenameLayer(1, "Right stick")
	if a := p.Layers[0].GetChord("MENU", "X"); a.Layer != "Right stick" {
		t.Errorf("reference not renamed: %+v", a)
	}
	if err := c.Check(); err != nil {
		t.Error(err)
	}

	// deleting a layer removes what pointed at it
	n := p.DeleteLayer(1)
	if n != 1 || len(p.Layers) != 3 || p.Layers[0].chord("MENU", "X") >= 0 {
		t.Errorf("delete: removed %d, layers %d", n, len(p.Layers))
	}
	if err := c.Check(); err != nil {
		t.Error(err)
	}
	if p.DeleteLayer(0) != 0 || len(p.Layers) != 3 {
		t.Error("the base layer must not be deletable")
	}

	// the modifier can be turned off, which drops its chords
	before := len(p.Layers[0].Chords)
	if removed := p.SetMod("MENU", false); removed != before || len(p.Mods) != 0 {
		t.Errorf("SetMod removed %d of %d, mods %v", removed, before, p.Mods)
	}
	p.SetMod("SELECT", true)
	p.SetMod("MENU", true)
	if strings.Join(p.Mods, " ") != "SELECT MENU" {
		t.Errorf("mods are kept in button order: %v", p.Mods)
	}

	// limits
	for len(p.Layers) < MaxLayers {
		if _, err := p.AddLayer("L"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := p.AddLayer("one too many"); err == nil {
		t.Error("expected a layer limit")
	}
	names := map[string]bool{}
	for _, l := range p.Layers {
		if names[strings.ToLower(l.Name)] {
			t.Errorf("duplicate layer name %q", l.Name)
		}
		names[strings.ToLower(l.Name)] = true
	}
	l := p.Layers[0]
	for _, b := range []string{"UP", "DOWN", "LEFT", "RIGHT", "A", "B", "X", "Y", "L1", "R1", "L2", "R2", "START"} {
		_ = l.SetChord("MENU", b, Action{Kind: KPad, Pad: "A"})
		_ = l.SetChord("SELECT", b, Action{Kind: KPad, Pad: "A"})
	}
	if len(l.Chords) > MaxChords {
		t.Errorf("%d chords", len(l.Chords))
	}
	if err := l.SetChord("MENU", "UP", Action{Kind: KUnset}); err != nil {
		t.Error(err)
	}

	// profiles: unique names, rename keeps "active", delete moves it
	c = DefaultConfig()
	if got := c.UniqueProfileName("Classic keyboard"); got != "Classic keyboard 2" {
		t.Errorf("unique name %q", got)
	}
	c.RenameProfile(0, "Mine")
	if c.Active != "Mine" {
		t.Errorf("active should follow the rename: %q", c.Active)
	}
	c.DeleteProfile(0)
	if c.Active != "Classic keyboard" || len(c.Profiles) != 1 {
		t.Errorf("after delete: active %q, %d profiles", c.Active, len(c.Profiles))
	}
	if sw := DefaultConfig().Profiles[0].LayersSwitchedBy(3); len(sw) != 1 || sw[0] != "MENU+R1 (toggle)" {
		t.Errorf("switched by: %v", sw)
	}
}

// The layers.cfg that ships in moonlight/config is the editor's default,
// byte for byte, so a fresh install and "no layers.cfg yet" behave the same.
func TestShippedDefaultMatchesEditor(t *testing.T) {
	want := DefaultConfig().Serialize()
	got, err := os.ReadFile(filepath.Join(root, "..", "moonlight", "config", "layers.cfg"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Fatalf("moonlight/config/layers.cfg differs from DefaultConfig().Serialize(); regenerate it with `moonlight-ui -print-defaults`")
	}
	if _, err := Parse(string(got)); err != nil {
		t.Fatal(err)
	}
}
