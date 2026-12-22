package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testConf = "address = 192.168.1.84\n\n## Video streaming configuration\nwidth = 640\nheight = 480\nfps = 60\n\nbitrate = 5000\ncodec = auto\napp = Desktop\n#quitappafter = false\nremote = no"

type moonEnv struct {
	a    *App
	mo   *Moon
	fr   *FakeRunner
	dir  string
	conf string // path of moonlight.conf
}

// newMoonApp builds the whole app on a temporary app folder.
func newMoonApp(t *testing.T, conf string, paired bool) *moonEnv {
	t.Helper()
	dir := t.TempDir()
	cdir := filepath.Join(dir, "config")
	if err := os.MkdirAll(cdir, 0o755); err != nil {
		t.Fatal(err)
	}
	e := &moonEnv{dir: dir, conf: filepath.Join(cdir, "moonlight.conf")}
	if conf != "" {
		if err := os.WriteFile(e.conf, []byte(conf), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(cdir, "layers.cfg"), []byte(DefaultConfig().Serialize()), 0o644); err != nil {
		t.Fatal(err)
	}
	if paired {
		if err := os.WriteFile(filepath.Join(cdir, "pairdone"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	e.fr = &FakeRunner{Apps: []string{"Desktop", "Steam Big Picture", "Cyberpunk 2077"}}
	e.mo = NewMoon(dir, e.fr)
	e.mo.CmdFile = filepath.Join(dir, "cmd")
	e.a = buildMoonApp(e.mo, filepath.Join(cdir, "layers.cfg"), "main")
	e.a.Now = func() time.Time { return time.Unix(1000, 0) }
	return e
}

func (e *moonEnv) confText(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(e.conf)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func (e *moonEnv) pairdone() bool { return fileExists(filepath.Join(e.dir, "config", "pairdone")) }

// pick moves the cursor of the menu on top to the row with this label.
func pick(t *testing.T, a *App, label string) {
	t.Helper()
	m, ok := top(a).(*Menu)
	if !ok {
		t.Fatalf("expected a menu, the screen is %T", top(a))
	}
	m.refresh()
	for i, it := range m.items {
		if it.Label == label && !it.Heading {
			m.Sel = i
			return
		}
	}
	t.Fatalf("no row %q in %q", label, m.Title)
}

func (e *moonEnv) open(t *testing.T, label string) {
	t.Helper()
	pick(t, e.a, label)
	press(e.a, "a")
}

// waitFor ticks the app until cond holds (background jobs finish on their own time).
func waitFor(t *testing.T, a *App, what string, cond func() bool) {
	t.Helper()
	for i := 0; i < 1000; i++ {
		a.Tick()
		if cond() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s (screen is %T)", what, top(a))
}

func menuTitle(a *App) string {
	if m, ok := top(a).(*Menu); ok {
		return m.Title
	}
	return ""
}

func menuMessage(a *App) string {
	if m, ok := top(a).(*Menu); ok {
		return m.Message
	}
	return ""
}

func TestMainMenuCursorStartsOnNextStep(t *testing.T) {
	cases := []struct {
		name   string
		conf   string
		paired bool
		want   string
	}{
		{"no address", "width = 640", false, "PC address"},
		{"not paired", testConf, false, "Pair with this PC"},
		{"ready", testConf, true, "Start streaming"},
	}
	for _, c := range cases {
		e := newMoonApp(t, c.conf, c.paired)
		m := top(e.a).(*Menu)
		m.refresh()
		if got := m.items[m.Sel].Label; got != c.want {
			t.Errorf("%s: cursor on %q, want %q", c.name, got, c.want)
		}
	}
}

func TestStartStreamingWritesTheCommand(t *testing.T) {
	e := newMoonApp(t, testConf, true)
	e.open(t, "Start streaming")
	if !e.a.Quit || !e.a.Stream {
		t.Fatalf("Quit=%v Stream=%v", e.a.Quit, e.a.Stream)
	}
	b, err := os.ReadFile(e.mo.CmdFile)
	if err != nil || strings.TrimSpace(string(b)) != "stream" {
		t.Fatalf("command file: %q, %v", b, err)
	}
	if _, ok := top(e.a).(*Splash); !ok {
		t.Errorf("the last picture should be the splash, got %T", top(e.a))
	}
	render(e.a) // draws without panicking
}

func TestExitWritesNoCommand(t *testing.T) {
	e := newMoonApp(t, testConf, true)
	press(e.a, "b")
	if !e.a.Quit || e.a.Stream {
		t.Fatalf("Quit=%v Stream=%v", e.a.Quit, e.a.Stream)
	}
	if fileExists(e.mo.CmdFile) {
		t.Error("leaving must not start a stream")
	}
}

func TestStartStreamingNeedsAddressAndPairing(t *testing.T) {
	e := newMoonApp(t, "width = 640", false)
	e.open(t, "Start streaming")
	if e.a.Quit || fileExists(e.mo.CmdFile) {
		t.Fatal("started without a PC")
	}
	if menuTitle(e.a) != "No PC yet" {
		t.Errorf("screen %q", menuTitle(e.a))
	}
	press(e.a, "a")

	e = newMoonApp(t, testConf, false)
	e.open(t, "Start streaming")
	if e.a.Quit || fileExists(e.mo.CmdFile) {
		t.Fatal("started without pairing")
	}
	if menuTitle(e.a) != "Not paired yet" {
		t.Errorf("screen %q", menuTitle(e.a))
	}
}

func typeAddress(t *testing.T, e *moonEnv, s string) {
	t.Helper()
	e.open(t, "PC address")
	ti, ok := top(e.a).(*TextInput)
	if !ok {
		t.Fatalf("expected the keyboard, got %T", top(e.a))
	}
	ti.Value = s
	press(e.a, "start")
}

func TestEditAddress(t *testing.T) {
	e := newMoonApp(t, testConf, true)
	typeAddress(t, e, "10.0.0.7")
	if got := e.mo.Address(); got != "10.0.0.7" {
		t.Fatalf("address %q", got)
	}
	text := e.confText(t)
	if !strings.HasPrefix(text, "address = 10.0.0.7\n") || strings.Count(text, "address =") != 1 {
		t.Errorf("address must be the one first line:\n%s", text)
	}
	if e.pairdone() {
		t.Error("a new PC is not paired yet")
	}
	if !strings.Contains(e.confText(t), "width = 640") {
		t.Error("the other settings must survive")
	}
	// the same address again changes nothing
	e.mo.SetPaired(true)
	typeAddress(t, e, "10.0.0.7")
	if !e.pairdone() {
		t.Error("typing the same address must not unpair")
	}
	// names are lower-cased; bad ones are refused
	typeAddress(t, e, "MyPC.local")
	if e.mo.Address() != "mypc.local" {
		t.Errorf("address %q", e.mo.Address())
	}
	typeAddress(t, e, "-bad")
	if e.mo.Address() != "mypc.local" {
		t.Errorf("a bad address was accepted: %q", e.mo.Address())
	}
	typeAddress(t, e, "")
	if e.mo.Address() != "" || strings.Contains(e.confText(t), "address =") {
		t.Errorf("address not removed:\n%s", e.confText(t))
	}
}

func TestYTypesADotInTheAddressKeyboard(t *testing.T) {
	e := newMoonApp(t, testConf, true)
	e.open(t, "PC address")
	ti := top(e.a).(*TextInput)
	ti.Value = "192"
	press(e.a, "y")
	if ti.Value != "192." {
		t.Errorf("value %q", ti.Value)
	}
	if ti.row != 0 {
		t.Errorf("the keyboard should start on the digit row, not row %d", ti.row)
	}
}

func TestPairingSucceeds(t *testing.T) {
	e := newMoonApp(t, testConf, false)
	fp := &FakePair{}
	e.fr.Pair = fp
	e.open(t, "Pair with this PC")
	ps, ok := top(e.a).(*PairScreen)
	if !ok {
		t.Fatalf("expected the pairing screen, got %T", top(e.a))
	}
	render(e.a) // "contacting"
	fp.Set(PairState{PIN: "1234"})
	e.a.Tick()
	if ps.pin != "1234" {
		t.Fatalf("pin %q", ps.pin)
	}
	render(e.a) // shows the PIN
	if e.pairdone() {
		t.Fatal("paired before the PC said so")
	}
	fp.Set(PairState{PIN: "1234", Done: true, OK: true})
	e.a.Tick()
	if _, still := top(e.a).(*PairScreen); still {
		t.Fatal("the pairing screen should close")
	}
	if !e.pairdone() || !e.mo.Paired() {
		t.Error("pairing is not recorded")
	}
	if len(e.fr.Calls) != 1 || e.fr.Calls[0] != "pair 192.168.1.84" {
		t.Errorf("calls %v", e.fr.Calls)
	}
	if e.a.toast == "" || e.a.toastBad {
		t.Errorf("toast %q bad=%v", e.a.toast, e.a.toastBad)
	}
	// and now it can start
	e.open(t, "Start streaming")
	if !e.a.Stream {
		t.Error("should stream after pairing")
	}
}

func TestPairingFailureExplainsItself(t *testing.T) {
	for reason, want := range map[string]string{
		"Incorrect PIN":                     "PIN was not accepted",
		"Another device is already pairing": "busy",
		"No response from server":           "Apollo or Sunshine is running",
		"something nobody has seen before":  "Try again",
	} {
		e := newMoonApp(t, testConf, false)
		fp := &FakePair{}
		e.fr.Pair = fp
		e.open(t, "Pair with this PC")
		fp.Set(PairState{PIN: "9", Done: true, Err: reason})
		e.a.Tick()
		if menuTitle(e.a) != "Pairing failed" {
			t.Fatalf("%s: screen %T %q", reason, top(e.a), menuTitle(e.a))
		}
		msg := menuMessage(e.a)
		if !strings.Contains(msg, reason) || !strings.Contains(msg, want) {
			t.Errorf("%s: message %q lacks %q", reason, msg, want)
		}
		if e.pairdone() {
			t.Errorf("%s: recorded as paired", reason)
		}
		press(e.a, "a")
		if _, ok := top(e.a).(*Menu); !ok || menuTitle(e.a) != "Moonlight" {
			t.Errorf("%s: OK should return to the main menu", reason)
		}
	}
}

func TestPairingCanBeCancelled(t *testing.T) {
	e := newMoonApp(t, testConf, false)
	fp := &FakePair{}
	e.fr.Pair = fp
	e.open(t, "Pair with this PC")
	press(e.a, "b")
	if !fp.Cancelled {
		t.Error("the program was not told to stop")
	}
	if menuTitle(e.a) != "Moonlight" {
		t.Errorf("back on %T", top(e.a))
	}
	e.a.Tick() // nothing left to tick
	if e.pairdone() {
		t.Error("cancelled but paired")
	}
}

func TestPairingNeedsAnAddressAndCanFailToStart(t *testing.T) {
	e := newMoonApp(t, "width = 640", false)
	e.open(t, "Pair with this PC")
	if menuTitle(e.a) != "No PC yet" || len(e.fr.Calls) != 0 {
		t.Errorf("screen %q, calls %v", menuTitle(e.a), e.fr.Calls)
	}

	e = newMoonApp(t, testConf, false)
	e.fr.PairErr = errors.New("bin/moonlight is missing")
	e.open(t, "Pair with this PC")
	if menuTitle(e.a) != "Could not start pairing" || !strings.Contains(menuMessage(e.a), "missing") {
		t.Errorf("screen %q: %q", menuTitle(e.a), menuMessage(e.a))
	}
}

func TestChooseApp(t *testing.T) {
	e := newMoonApp(t, testConf, true)
	e.open(t, "Choose another app")
	if _, ok := top(e.a).(*Busy); !ok {
		t.Fatalf("expected the spinner, got %T", top(e.a))
	}
	render(e.a)
	waitFor(t, e.a, "the app list", func() bool { return menuTitle(e.a) == "Choose the app to stream" })
	m := top(e.a).(*Menu)
	m.refresh()
	if len(m.items) != 3 || m.items[0].Value != "IN USE" || m.Sel != 0 {
		t.Fatalf("items %+v sel %d", m.items, m.Sel)
	}
	press(e.a, "down", "a")
	if menuTitle(e.a) != "Moonlight" {
		t.Fatalf("should be back on the main menu, got %q", menuTitle(e.a))
	}
	if e.mo.AppName() != "Steam Big Picture" || !strings.Contains(e.confText(t), "app = Steam Big Picture\n") {
		t.Errorf("app not saved:\n%s", e.confText(t))
	}
	if len(e.fr.Calls) != 1 || e.fr.Calls[0] != "list 192.168.1.84" {
		t.Errorf("calls %v", e.fr.Calls)
	}
	// the list opens with the cursor on the app in use
	e.open(t, "Choose another app")
	waitFor(t, e.a, "the app list", func() bool { return menuTitle(e.a) == "Choose the app to stream" })
	if top(e.a).(*Menu).Sel != 1 {
		t.Errorf("cursor on %d, want 1", top(e.a).(*Menu).Sel)
	}
}

func TestChooseAppFailures(t *testing.T) {
	e := newMoonApp(t, testConf, true)
	e.fr.ListErr = errors.New("Gamestream error: 401")
	e.open(t, "Choose another app")
	waitFor(t, e.a, "the error", func() bool { return menuTitle(e.a) == "Could not get the app list" })
	if msg := menuMessage(e.a); !strings.Contains(msg, "401") || !strings.Contains(msg, "paired") {
		t.Errorf("message %q", msg)
	}
	press(e.a, "a")
	if menuTitle(e.a) != "Moonlight" {
		t.Errorf("OK should go back, got %q", menuTitle(e.a))
	}

	e = newMoonApp(t, testConf, false)
	e.open(t, "Choose another app")
	if menuTitle(e.a) != "Not paired yet" || len(e.fr.Calls) != 0 {
		t.Errorf("screen %q calls %v", menuTitle(e.a), e.fr.Calls)
	}
}

func TestBusyCancel(t *testing.T) {
	e := newMoonApp(t, testConf, true)
	release := make(chan struct{})
	called := false
	e.a.Push(NewBusy(e.a, "Slow", "waiting", func() (any, error) { <-release; return nil, nil },
		func(a *App, v any, err error) { called = true }))
	press(e.a, "b")
	if menuTitle(e.a) != "Moonlight" {
		t.Fatalf("B should give up, screen %T", top(e.a))
	}
	close(release)
	time.Sleep(20 * time.Millisecond)
	e.a.Tick()
	if called {
		t.Error("the result of a cancelled job must be ignored")
	}
}

func TestUnpair(t *testing.T) {
	e := newMoonApp(t, testConf, true)
	cache := filepath.Join(e.dir, ".cache")
	os.MkdirAll(cache, 0o755)
	os.WriteFile(filepath.Join(cache, "client.pem"), []byte("x"), 0o644)
	e.open(t, "Unpair")
	if menuTitle(e.a) != "Unpair" {
		t.Fatalf("expected the question, got %q", menuTitle(e.a))
	}
	press(e.a, "b") // cancel keeps everything
	if !e.pairdone() {
		t.Fatal("unpaired without asking")
	}
	e.open(t, "Unpair")
	press(e.a, "up", "a") // "Unpair" is the first row; the cursor starts on Cancel
	waitFor(t, e.a, "unpairing", func() bool { _, busy := top(e.a).(*Busy); return !busy })
	if e.pairdone() || fileExists(cache) {
		t.Error("the pairing is still here")
	}
	if len(e.fr.Calls) != 1 || e.fr.Calls[0] != "unpair 192.168.1.84" {
		t.Errorf("calls %v", e.fr.Calls)
	}
	// the menu now offers pairing, and no Unpair
	m := top(e.a).(*Menu)
	m.refresh()
	for _, it := range m.items {
		if it.Label == "Unpair" || it.Label == "Pair again" {
			t.Errorf("row %q after unpairing", it.Label)
		}
	}
}

func TestUnpairWhenThePCIsOffStillForgets(t *testing.T) {
	e := newMoonApp(t, testConf, true)
	e.fr.UnpairErr = errors.New("The PC did not answer in time")
	e.open(t, "Unpair")
	press(e.a, "up", "a")
	waitFor(t, e.a, "the notice", func() bool { return menuTitle(e.a) == "Unpaired on this device" })
	if e.pairdone() {
		t.Error("should be forgotten on this side")
	}
	if !strings.Contains(menuMessage(e.a), "did not answer") {
		t.Errorf("message %q", menuMessage(e.a))
	}
}

func TestVideoSettingsWriteMoonlightConf(t *testing.T) {
	e := newMoonApp(t, testConf, true)
	e.open(t, "Video")
	if menuTitle(e.a) != "Video" {
		t.Fatalf("screen %q", menuTitle(e.a))
	}
	pick(t, e.a, "Resolution")
	press(e.a, "right") // 640x480 -> 854x480
	if e.mo.Conf.Int("width", 0) != 854 {
		t.Errorf("width %d", e.mo.Conf.Int("width", 0))
	}
	press(e.a, "left", "left", "left") // 640x480, 640x360, 480x360
	if e.mo.Conf.Int("width", 0) != 480 || e.mo.Conf.Int("height", 0) != 360 {
		t.Errorf("resolution %dx%d", e.mo.Conf.Int("width", 0), e.mo.Conf.Int("height", 0))
	}
	pick(t, e.a, "Frame rate")
	press(e.a, "left")
	if e.mo.Conf.Int("fps", 0) != 30 {
		t.Errorf("fps %d", e.mo.Conf.Int("fps", 0))
	}
	press(e.a, "a") // A flips it back
	if e.mo.Conf.Int("fps", 0) != 60 {
		t.Errorf("fps %d", e.mo.Conf.Int("fps", 0))
	}
	pick(t, e.a, "Bitrate")
	press(e.a, "right", "right")
	if e.mo.Conf.Int("bitrate", 0) != 6000 {
		t.Errorf("bitrate %d", e.mo.Conf.Int("bitrate", 0))
	}
	pick(t, e.a, "Video codec")
	press(e.a, "right")
	pick(t, e.a, "Network")
	press(e.a, "right", "right")
	pick(t, e.a, "Close the game on the PC when I quit")
	press(e.a, "right")

	// everything is already on disk, with the comments and the address line intact
	text := e.confText(t)
	for _, want := range []string{"address = 192.168.1.84\n", "## Video streaming configuration", "width = 480\n", "height = 360\n",
		"fps = 60\n", "bitrate = 6000\n", "codec = h264\n", "remote = auto\n", "quitappafter = true\n", "#quitappafter = false\n"} {
		if !strings.Contains(text, want) {
			t.Errorf("moonlight.conf lacks %q:\n%s", want, text)
		}
	}
	if !strings.HasPrefix(text, "address = ") {
		t.Error("address must stay the first line")
	}
	// the shipped file is kept once
	bak, err := os.ReadFile(e.conf + ".bak")
	if err != nil || string(bak) != testConf {
		t.Errorf("backup %q, %v", bak, err)
	}
	render(e.a)

	// reset
	pick(t, e.a, "Back to the recommended settings")
	press(e.a, "a")
	press(e.a, "up", "a")
	for k, want := range map[string]int{"width": 640, "height": 480, "fps": 60, "bitrate": 5000} {
		if got := e.mo.Conf.Int(k, 0); got != want {
			t.Errorf("after reset %s = %d, want %d", k, got, want)
		}
	}
	if e.mo.Conf.Str("codec", "") != "auto" || e.mo.Conf.Str("remote", "") != "no" {
		t.Errorf("after reset:\n%s", e.confText(t))
	}
	if videoSummary(e.mo.Conf) != "640x480  60 fps  5.0 Mbps" {
		t.Errorf("summary %q", videoSummary(e.mo.Conf))
	}
}

func TestVideoSettingsOnAnEmptyConf(t *testing.T) {
	// Moonlight's own defaults show when the file says nothing, and a change
	// starts from there
	e := newMoonApp(t, "address = 1.2.3.4", true)
	if got := videoSummary(e.mo.Conf); got != "1280x720  60 fps  auto" {
		t.Errorf("summary %q", got)
	}
	e.open(t, "Video")
	pick(t, e.a, "Resolution")
	press(e.a, "left")
	if e.mo.Conf.Int("width", 0) != 1024 || e.mo.Conf.Int("height", 0) != 768 {
		t.Errorf("%dx%d", e.mo.Conf.Int("width", 0), e.mo.Conf.Int("height", 0))
	}
	pick(t, e.a, "Bitrate")
	press(e.a, "right")
	if e.mo.Conf.Int("bitrate", 0) != 5000 {
		t.Errorf("bitrate %d", e.mo.Conf.Int("bitrate", 0))
	}
	press(e.a, "left", "left") // 4500, 4000 ...
	for i := 0; i < 20; i++ {
		press(e.a, "left")
	}
	if e.mo.Conf.Int("bitrate", 0) != -1 {
		t.Errorf("bitrate %d should be automatic", e.mo.Conf.Int("bitrate", 0))
	}
}

func TestStepRes(t *testing.T) {
	for _, c := range []struct{ w, h, d, ow, oh int }{
		{640, 480, 1, 854, 480},
		{640, 480, -1, 640, 360},
		{320, 240, -1, 320, 240},
		{1280, 720, 1, 1280, 720},
		{700, 500, 1, 854, 480}, // a hand-written size lands on the next preset
		{700, 500, -1, 640, 480},
		{1920, 1080, -1, 1280, 720},
	} {
		w, h := stepRes(c.w, c.h, c.d)
		if w != c.ow || h != c.oh {
			t.Errorf("stepRes(%d,%d,%d) = %dx%d, want %dx%d", c.w, c.h, c.d, w, h, c.ow, c.oh)
		}
	}
}

func TestStepBitrate(t *testing.T) {
	for _, c := range []struct{ cur, d, want int }{
		{-1, 1, 5000}, {-1, -1, -1}, {0, 1, 5000},
		{5000, 1, 5500}, {5000, -1, 4500},
		{500, -1, -1},
		{9500, 1, 10000}, {10000, 1, 11000}, {10000, -1, 9500}, {11000, -1, 10000},
		{20000, 1, 22500}, {20000, -1, 19000}, {22500, -1, 20000},
		{50000, 1, 50000}, {49000, 1, 50000},
	} {
		if got := stepBitrate(c.cur, c.d); got != c.want {
			t.Errorf("stepBitrate(%d,%d) = %d, want %d", c.cur, c.d, got, c.want)
		}
	}
	// walking up and down is reversible
	v := 500
	for i := 0; i < 100; i++ {
		n := stepBitrate(v, 1)
		if n <= v && v < 50000 {
			t.Fatalf("stuck at %d", v)
		}
		if v >= 500 && stepBitrate(n, -1) != v && n < 50000 {
			t.Fatalf("up then down from %d: %d -> %d", v, n, stepBitrate(n, -1))
		}
		v = n
	}
}

func TestLayersPageReturnsToTheMainMenu(t *testing.T) {
	e := newMoonApp(t, testConf, true)
	e.open(t, "Button layers")
	if menuTitle(e.a) != "Button layers" || e.a.Depth() != 2 {
		t.Fatalf("screen %q depth %d", menuTitle(e.a), e.a.Depth())
	}
	press(e.a, "b") // nothing changed: straight back
	if e.a.Quit || menuTitle(e.a) != "Moonlight" || e.a.Depth() != 1 {
		t.Fatalf("quit=%v screen %q depth %d", e.a.Quit, menuTitle(e.a), e.a.Depth())
	}

	// with unsaved changes it asks, and "Save and leave" writes layers.cfg
	e.open(t, "Button layers")
	e.a.Cfg.Enabled = false
	e.a.Touch()
	press(e.a, "b")
	if menuTitle(e.a) != "Unsaved changes" {
		t.Fatalf("screen %q", menuTitle(e.a))
	}
	press(e.a, "a")
	if e.a.Quit || menuTitle(e.a) != "Moonlight" || e.a.Depth() != 1 {
		t.Fatalf("quit=%v screen %q depth %d", e.a.Quit, menuTitle(e.a), e.a.Depth())
	}
	data, _ := os.ReadFile(filepath.Join(e.dir, "config", "layers.cfg"))
	if !strings.Contains(string(data), "enabled 0\n") {
		t.Errorf("layers.cfg was not saved:\n%s", data)
	}

	// "Leave without saving" goes back too and drops the change
	e.open(t, "Button layers")
	e.a.Cfg.Enabled = true
	e.a.Touch()
	press(e.a, "b", "down", "a")
	if e.a.Quit || menuTitle(e.a) != "Moonlight" {
		t.Fatalf("quit=%v screen %q", e.a.Quit, menuTitle(e.a))
	}
	if e.a.Cfg.Enabled || e.a.Dirty {
		t.Errorf("the discarded change is still there: enabled=%v dirty=%v", e.a.Cfg.Enabled, e.a.Dirty)
	}
}

func TestLayersPageFirstQuitsTheApp(t *testing.T) {
	e := newMoonApp(t, testConf, true)
	a := buildMoonApp(e.mo, filepath.Join(e.dir, "config", "layers.cfg"), "layers")
	if menuTitle(a) != "Button layers" {
		t.Fatalf("screen %q", menuTitle(a))
	}
	press(a, "b")
	if !a.Quit || a.Stream {
		t.Errorf("quit=%v stream=%v", a.Quit, a.Stream)
	}
}

func TestBrokenLayersFileIsReportedWhereItMatters(t *testing.T) {
	e := newMoonApp(t, testConf, true)
	os.WriteFile(filepath.Join(e.dir, "config", "layers.cfg"), []byte("this is not a layers file\n"), 0o644)
	a := buildMoonApp(e.mo, filepath.Join(e.dir, "config", "layers.cfg"), "main")
	m := top(a).(*Menu)
	m.refresh()
	var val string
	for _, it := range m.items {
		if it.Label == "Button layers" {
			val = it.Value
		}
	}
	if !strings.Contains(val, "errors") {
		t.Errorf("value %q", val)
	}
	// streaming is not blocked by it
	pick(t, a, "Button layers")
	press(a, "a")
	if menuTitle(a) != "Could not read layers.cfg" {
		t.Errorf("screen %q", menuTitle(a))
	}
	press(a, "a")
	if menuTitle(a) != "Button layers" {
		t.Errorf("screen %q", menuTitle(a))
	}
}

func TestMoonConfSaveKeepsTheFirstBackupOnly(t *testing.T) {
	e := newMoonApp(t, testConf, true)
	e.mo.Conf.Set("width", "800")
	if err := e.mo.Save(); err != nil {
		t.Fatal(err)
	}
	e.mo.Conf.Set("width", "1024")
	if err := e.mo.Save(); err != nil {
		t.Fatal(err)
	}
	bak, _ := os.ReadFile(e.conf + ".bak")
	if string(bak) != testConf {
		t.Errorf("the backup should be the original file, got:\n%s", bak)
	}
	if _, err := os.Stat(e.conf + ".tmp"); err == nil {
		t.Error("a temporary file was left behind")
	}
}

func TestMissingMoonlightConfStartsFromTheShippedSettings(t *testing.T) {
	e := newMoonApp(t, "", false)
	if videoSummary(e.mo.Conf) != "640x480  60 fps  5.0 Mbps" {
		t.Errorf("summary %q", videoSummary(e.mo.Conf))
	}
	typeAddress(t, e, "192.168.1.5")
	text := e.confText(t) // the file now exists
	if !strings.HasPrefix(text, "address = 192.168.1.5\n") || !strings.Contains(text, "app = Desktop") {
		t.Errorf("new file:\n%s", text)
	}
}

func TestEveryMoonScreenDraws(t *testing.T) {
	e := newMoonApp(t, testConf, false)
	render(e.a)
	e.open(t, "Video")
	render(e.a)
	press(e.a, "b")
	e.open(t, "Button layers")
	render(e.a)
	press(e.a, "b")
	e.open(t, "PC address")
	render(e.a)
	press(e.a, "select")
	for _, s := range []Screen{
		&Splash{Title: "t", Msg: "m", Note: "n"},
		&Busy{Title: "t", Msg: "m", start: time.Unix(0, 0)},
		&PairScreen{addr: "1.2.3.4", pin: "1234", start: time.Unix(0, 0)},
	} {
		e.a.Push(s)
		render(e.a)
		e.a.Pop()
	}
}
