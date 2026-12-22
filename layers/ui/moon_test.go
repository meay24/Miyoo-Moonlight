package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// ------------------------------------------------------------ moonlight.conf --

func TestMoonConfGetSetRemove(t *testing.T) {
	c := ParseMoonConf("address = 10.0.0.5\n\n# comment\nwidth = 640\nheight = 480\n#quitappafter = false\nfps = 60\n")
	if v, _ := c.Get("width"); v != "640" {
		t.Errorf("width = %q", v)
	}
	if _, ok := c.Get("quitappafter"); ok {
		t.Error("a commented line is not a setting")
	}
	c.Set("width", "800")
	c.Set("height", "600")
	c.Set("quitappafter", "true")
	c.Set("codec", "h264")
	want := "address = 10.0.0.5\n\n# comment\nwidth = 800\nheight = 600\n#quitappafter = false\nquitappafter = true\nfps = 60\ncodec = h264\n"
	if c.String() != want {
		t.Errorf("got:\n%s\nwant:\n%s", c.String(), want)
	}
	c.Remove("fps")
	c.Remove("nothing-here")
	if strings.Contains(c.String(), "fps") {
		t.Error("fps should be gone")
	}
	if !strings.Contains(c.String(), "# comment") {
		t.Error("comments must survive")
	}
}

func TestMoonConfAddressStaysFirst(t *testing.T) {
	// get_ip_address in util.sh reads "head -n 1"
	c := ParseMoonConf("## header\nwidth = 640\naddress = 1.1.1.1\naddress = 2.2.2.2\n")
	c.Set("address", "192.168.1.9")
	lines := strings.Split(c.String(), "\n")
	if lines[0] != "address = 192.168.1.9" {
		t.Fatalf("first line %q", lines[0])
	}
	if strings.Count(c.String(), "address =") != 1 {
		t.Errorf("address twice:\n%s", c.String())
	}
	e := ParseMoonConf("")
	e.Set("address", "h")
	e.Set("app", "Desktop")
	if e.String() != "address = h\napp = Desktop\n" {
		t.Errorf("empty file: %q", e.String())
	}
}

func TestMoonConfDuplicatesAndOddLines(t *testing.T) {
	c := ParseMoonConf("app = A\r\napp = B\r\n  fps   =   30  \nnot a setting\n")
	if v, _ := c.Get("fps"); v != "30" {
		t.Errorf("fps = %q", v)
	}
	c.Set("app", "Desktop")
	if strings.Count(c.String(), "app =") != 1 || !strings.Contains(c.String(), "not a setting") {
		t.Errorf("got:\n%s", c.String())
	}
	if c.Int("fps", 0) != 30 || c.Int("width", 1280) != 1280 || c.Int("app", 7) != 7 {
		t.Error("Int defaults")
	}
	c.Set("quitappafter", "yes")
	if !c.Bool("quitappafter", false) || c.Bool("missing", true) != true {
		t.Error("Bool")
	}
}

func TestMoonConfShippedFile(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(root, "..", "moonlight", "config", "moonlight.conf"))
	if err != nil {
		t.Skip("the shipped moonlight.conf is not here:", err)
	}
	c := ParseMoonConf(string(data))
	if strings.TrimSuffix(c.String(), "\n") != strings.TrimSuffix(string(data), "\n") {
		t.Error("parse then print should not change the file (a final newline aside)")
	}
	if c.Int("width", 0) != 640 || c.Int("fps", 0) != 60 {
		t.Errorf("width %d fps %d", c.Int("width", 0), c.Int("fps", 0))
	}
	n := len(strings.Split(c.String(), "\n"))
	c.Set("width", "800")
	c.Set("quitappafter", "true") // has a "#quitappafter = false" example: goes right under it
	if got := len(strings.Split(c.String(), "\n")); got != n+1 {
		t.Errorf("a changed setting and a new one should add one line, %d -> %d", n, got)
	}
	i := strings.Index(c.String(), "#quitappafter = false\nquitappafter = true")
	if i < 0 {
		t.Error("the new line should sit under its commented example")
	}
}

// ------------------------------------------------------------------ parsers --

func TestParseAppList(t *testing.T) {
	got := ParseAppList("1. Desktop\r\n2. Steam Big Picture\n3. Cyberpunk 2077\nnoise\n4.  \n10. Last one\n")
	want := []string{"Desktop", "Steam Big Picture", "Cyberpunk 2077", "Last one"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %q", got)
	}
	if len(ParseAppList("")) != 0 {
		t.Error("empty output, no apps")
	}
}

func TestParsePair(t *testing.T) {
	cases := []struct {
		name   string
		out    string
		exited bool
		want   PairState
	}{
		{"nothing yet", "", false, PairState{}},
		{"waiting for the PIN", "Please enter the following PIN on the target PC: 4821\n", false, PairState{PIN: "4821"}},
		{"paired", "Please enter the following PIN on the target PC: 4821\nSuccesfully paired\n", true, PairState{PIN: "4821", Done: true, OK: true}},
		{"paired, correctly spelled", "Successfully paired\n", true, PairState{Done: true, OK: true}},
		{"wrong pin", "Please enter the following PIN on the target PC: 4821\r\nFailed to pair to server: Incorrect PIN\r\n", true, PairState{PIN: "4821", Done: true, Err: "Incorrect PIN"}},
		{"failure before exit", "Failed to pair to server: No response from server\n", false, PairState{Done: true, Err: "No response from server"}},
		{"died quietly", "", true, PairState{Done: true, Err: "Moonlight stopped without pairing"}},
		{"died with a message", "Gamestream error: No route to host\n", true, PairState{Done: true, Err: "Gamestream error: No route to host"}},
		{"died after the PIN", "Please enter the following PIN on the target PC: 1111\n", true, PairState{PIN: "1111", Done: true, Err: "Moonlight stopped without pairing"}},
	}
	for _, c := range cases {
		if got := ParsePair(c.out, c.exited); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestListError(t *testing.T) {
	if got := listError("Gamestream error: No route to host\nCan't get app list\n", nil); got != "Gamestream error: No route to host" {
		t.Error(got)
	}
	if got := listError("Can't get app list\n", nil); got != "Can't get app list" {
		t.Error(got)
	}
	if got := listError("", os.ErrNotExist); got != os.ErrNotExist.Error() {
		t.Error(got)
	}
	if got := listError("", nil); got == "" {
		t.Error("always say something")
	}
}

// ------------------------------------------------------ the real runner, with a
// shell script standing in for `moonlight`

const fakeMoonlight = `#!/bin/sh
echo "$HOME|$PWD|$LD_LIBRARY_PATH" > "$HOME/env_$1"
case "$1" in
list)
  if [ -f "$HOME/fail_list" ]; then
    echo "Gamestream error: No route to host" >&2
    echo "Can't get app list" >&2
    exit 1
  fi
  echo "1. Desktop"
  echo "2. Steam Big Picture"
  ;;
unpair)
  echo "$2" > "$HOME/unpaired"
  echo "Succesfully unpaired"
  ;;
pair)
  echo "Please enter the following PIN on the target PC: 4321"
  i=0
  while [ ! -f "$HOME/pin_entered" ] && [ ! -f "$HOME/pin_wrong" ] && [ $i -lt 100 ]; do
    sleep 0.1
    i=$((i+1))
  done
  if [ -f "$HOME/pin_wrong" ]; then
    echo "Failed to pair to server: Incorrect PIN" >&2
    exit 1
  fi
  echo "Succesfully paired"
  ;;
esac
`

func fakeApp(t *testing.T) (*ExecRunner, string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bin", "moonlight"), []byte(fakeMoonlight), 0o755); err != nil {
		t.Fatal(err)
	}
	return NewExecRunner(dir), dir
}

func TestExecRunnerList(t *testing.T) {
	r, dir := fakeApp(t)
	apps, err := r.List("10.1.2.3")
	if err != nil || len(apps) != 2 || apps[0] != "Desktop" || apps[1] != "Steam Big Picture" {
		t.Fatalf("apps %q, err %v", apps, err)
	}
	// the environment the old scripts gave Moonlight: HOME is the app folder, run from bin/
	env, _ := os.ReadFile(filepath.Join(dir, "env_list"))
	f := strings.Split(strings.TrimSpace(string(env)), "|")
	if len(f) != 3 || f[0] != dir || f[1] != filepath.Join(dir, "bin") || !strings.HasPrefix(f[2], filepath.Join(dir, "lib")+":") {
		t.Errorf("environment %q", f)
	}
	os.WriteFile(filepath.Join(dir, "fail_list"), nil, 0o644)
	_, err = r.List("10.1.2.3")
	if err == nil || err.Error() != "Gamestream error: No route to host" {
		t.Errorf("err = %v", err)
	}
}

func TestExecRunnerEnvPreload(t *testing.T) {
	r := NewExecRunner("/app")
	env := r.Env([]string{"A=1", "HOME=/root", "LD_PRELOAD=/x.so", "PATH=/usr/bin"})
	has := func(prefix string) string {
		for _, e := range env {
			if strings.HasPrefix(e, prefix) {
				return e
			}
		}
		return ""
	}
	if has("A=1") == "" || has("HOME=/app") == "" || has("LD_PRELOAD=") != "" {
		t.Errorf("env %q", env)
	}
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "lib"), 0o755)
	os.WriteFile(filepath.Join(dir, "lib", "libuuid.so"), []byte("x"), 0o644)
	env = NewExecRunner(dir).Env(nil)
	found := false
	for _, e := range env {
		if e == "LD_PRELOAD="+filepath.Join(dir, "lib", "libuuid.so") {
			found = true
		}
	}
	if !found {
		t.Errorf("libuuid.so should be preloaded when it exists: %q", env)
	}
}

func pollUntil(t *testing.T, j PairJob, ok func(PairState) bool) PairState {
	t.Helper()
	end := time.Now().Add(8 * time.Second)
	for time.Now().Before(end) {
		if st := j.Poll(); ok(st) {
			return st
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("gave up waiting; state %+v", j.Poll())
	return PairState{}
}

func TestExecRunnerPair(t *testing.T) {
	r, dir := fakeApp(t)
	os.MkdirAll(filepath.Join(dir, ".cache", "moonlight"), 0o755)
	j, err := r.StartPair("10.1.2.3")
	if err != nil {
		t.Fatal(err)
	}
	// the PIN is shown while Moonlight is still waiting for it to be typed on the PC
	st := pollUntil(t, j, func(s PairState) bool { return s.PIN != "" })
	if st.PIN != "4321" || st.Done {
		t.Fatalf("state %+v", st)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "unpaired")); strings.TrimSpace(string(got)) != "10.1.2.3" {
		t.Errorf("the old pairing should have been dropped first, unpaired=%q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, ".cache")); err == nil {
		t.Error(".cache should have been cleared before pairing")
	}
	os.WriteFile(filepath.Join(dir, "pin_entered"), nil, 0o644)
	st = pollUntil(t, j, func(s PairState) bool { return s.Done })
	if !st.OK || st.PIN != "4321" {
		t.Errorf("state %+v", st)
	}
}

func TestExecRunnerPairWrongPin(t *testing.T) {
	r, dir := fakeApp(t)
	j, _ := r.StartPair("h")
	pollUntil(t, j, func(s PairState) bool { return s.PIN != "" })
	os.WriteFile(filepath.Join(dir, "pin_wrong"), nil, 0o644)
	st := pollUntil(t, j, func(s PairState) bool { return s.Done })
	if st.OK || st.Err != "Incorrect PIN" {
		t.Errorf("state %+v", st)
	}
}

func TestExecRunnerPairCancel(t *testing.T) {
	r, _ := fakeApp(t)
	j, _ := r.StartPair("h")
	pollUntil(t, j, func(s PairState) bool { return s.PIN != "" })
	j.Cancel()
	st := j.Poll()
	if !st.Done || st.OK || st.Err != "Cancelled" {
		t.Errorf("state %+v", st)
	}
}

func TestExecRunnerPairTimeout(t *testing.T) {
	r, _ := fakeApp(t)
	r.PairTimeout = 600 * time.Millisecond
	j, _ := r.StartPair("h")
	st := pollUntil(t, j, func(s PairState) bool { return s.Done })
	if st.OK || !strings.Contains(st.Err, "Timed out") {
		t.Errorf("state %+v", st)
	}
}

func TestExecRunnerMissingProgram(t *testing.T) {
	r := NewExecRunner(t.TempDir())
	if _, err := r.StartPair("h"); err == nil {
		t.Error("pairing without bin/moonlight should fail at once")
	}
	if _, err := r.List("h"); err == nil {
		t.Error("list without bin/moonlight should fail")
	}
}
