// Talking to the PC through the app's own `moonlight` program: the same
// pair / unpair / list commands the old terminal scripts ran, with the same
// environment, and the same files (config/pairdone, .cache) they kept.
//
// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// PairState is what a pairing attempt looks like right now.
type PairState struct {
	PIN  string // to be typed on the PC; empty until Moonlight has made one
	Done bool
	OK   bool
	Err  string // why it failed, when Done && !OK
}

// PairJob is a pairing attempt in progress.
type PairJob interface {
	Poll() PairState
	Cancel()
}

// Runner is everything the screens need from the Moonlight program.
type Runner interface {
	// List asks the PC for its applications.
	List(addr string) ([]string, error)
	// Unpair forgets the pairing, on the PC if it can be reached.
	Unpair(addr string) error
	// StartPair begins pairing: forget any old pairing, then wait for the PIN to be typed on the PC.
	StartPair(addr string) (PairJob, error)
}

var (
	pinRe     = regexp.MustCompile(`PIN on the target PC: *([0-9A-Za-z]+)`)
	appLineRe = regexp.MustCompile(`^[0-9]+\. (.*)$`)
)

// ParseAppList reads `moonlight list` output: "1. Desktop", "2. Steam Big Picture", ...
func ParseAppList(out string) []string {
	var apps []string
	for _, l := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		if m := appLineRe.FindStringSubmatch(l); m != nil {
			if name := strings.TrimSpace(m[1]); name != "" {
				apps = append(apps, name)
			}
		}
	}
	return apps
}

// lastLine is the last non-empty line, for error messages.
func lastLine(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r", ""), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if t := strings.TrimSpace(lines[i]); t != "" {
			return t
		}
	}
	return ""
}

// ParsePair reads what `moonlight pair` has printed so far. exited says the
// program has ended.
func ParsePair(out string, exited bool) PairState {
	out = strings.ReplaceAll(out, "\r", "")
	st := PairState{}
	if m := pinRe.FindStringSubmatch(out); m != nil {
		st.PIN = m[1]
	}
	if strings.Contains(out, "Succesfully paired") || strings.Contains(out, "Successfully paired") {
		st.Done, st.OK = true, true
		return st
	}
	for _, l := range strings.Split(out, "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(l), "Failed to pair to server:"); ok {
			st.Done = true
			st.Err = strings.TrimSpace(rest)
			if st.Err == "" {
				st.Err = "Pairing failed"
			}
			return st
		}
	}
	if exited {
		st.Done = true
		st.Err = "Moonlight stopped without pairing"
		if l := lastLine(out); l != "" && !strings.Contains(l, "PIN on the target PC") {
			st.Err = l
		}
	}
	return st
}

// listError explains a `moonlight list` that gave nothing: the "Gamestream
// error: ..." line if there is one (it says more than "Can't get app list"),
// else the last thing it printed.
func listError(stderr string, runErr error) string {
	for _, x := range strings.Split(strings.ReplaceAll(stderr, "\r", ""), "\n") {
		if strings.HasPrefix(strings.TrimSpace(x), "Gamestream error:") {
			return strings.TrimSpace(x)
		}
	}
	if l := lastLine(stderr); l != "" {
		return l
	}
	if runErr != nil {
		return runErr.Error()
	}
	return "The PC returned no applications"
}

// ------------------------------------------------------------ real runner --

// ExecRunner runs <Dir>/bin/moonlight the way the old scripts did.
type ExecRunner struct {
	Dir         string
	ListTimeout time.Duration
	PairTimeout time.Duration
}

func NewExecRunner(dir string) *ExecRunner {
	return &ExecRunner{Dir: dir, ListTimeout: 25 * time.Second, PairTimeout: 3 * time.Minute}
}

// Env is the environment get_app.sh and pair.sh gave Moonlight.
func (r *ExecRunner) Env(base []string) []string {
	var env []string
	for _, e := range base {
		switch {
		case strings.HasPrefix(e, "HOME="), strings.HasPrefix(e, "LD_LIBRARY_PATH="),
			strings.HasPrefix(e, "LD_PRELOAD="), strings.HasPrefix(e, "PATH="):
		default:
			env = append(env, e)
		}
	}
	bin := filepath.Join(r.Dir, "bin")
	path := os.Getenv("PATH")
	if path == "" {
		path = "/bin:/usr/bin:/sbin:/usr/sbin"
	}
	env = append(env,
		"HOME="+r.Dir,
		"PATH="+path+":"+bin,
		"LD_LIBRARY_PATH="+filepath.Join(r.Dir, "lib")+":/lib:/config/lib:/mnt/SDCARD/miyoo/lib:/mnt/SDCARD/.tmp_update/lib:/mnt/SDCARD/.tmp_update/lib/parasyte:/sbin:/usr/sbin:/bin:/usr/bin")
	if uuid := filepath.Join(r.Dir, "lib", "libuuid.so"); fileExists(uuid) {
		env = append(env, "LD_PRELOAD="+uuid)
	}
	return env
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func (r *ExecRunner) command(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, filepath.Join(r.Dir, "bin", "moonlight"), args...)
	cmd.Dir = filepath.Join(r.Dir, "bin")
	cmd.Env = r.Env(os.Environ())
	return cmd
}

func (r *ExecRunner) List(addr string) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), r.ListTimeout)
	defer cancel()
	cmd := r.command(ctx, "list", addr)
	var so, se bytes.Buffer
	cmd.Stdout, cmd.Stderr = &so, &se
	err := cmd.Run()
	apps := ParseAppList(so.String())
	if len(apps) > 0 {
		return apps, nil
	}
	if ctx.Err() != nil {
		return nil, errors.New("The PC did not answer in time")
	}
	return nil, errors.New(listError(se.String(), err))
}

func (r *ExecRunner) Unpair(addr string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := r.command(ctx, "unpair", addr)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	if ctx.Err() != nil {
		return errors.New("The PC did not answer in time")
	}
	if strings.Contains(out.String(), "Failed to unpair") {
		return errors.New(strings.TrimSpace(strings.TrimPrefix(lastLine(out.String()), "Failed to unpair to server:")))
	}
	return err
}

type execPair struct {
	mu     sync.Mutex
	out    bytes.Buffer
	exited bool
	cmd    *exec.Cmd
	cancel context.CancelFunc
	failed string // the program could not be started, or ran out of time
}

func (p *execPair) Write(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.out.Write(b)
}

func (p *execPair) Poll() PairState {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.failed != "" {
		return PairState{Done: true, Err: p.failed}
	}
	return ParsePair(p.out.String(), p.exited)
}

func (p *execPair) Cancel() {
	p.mu.Lock()
	p.failed = "Cancelled"
	p.mu.Unlock()
	p.cancel()
}

func (r *ExecRunner) StartPair(addr string) (PairJob, error) {
	bin := filepath.Join(r.Dir, "bin", "moonlight")
	if !fileExists(bin) {
		return nil, fmt.Errorf("%s is missing", bin)
	}
	ctx, cancel := context.WithTimeout(context.Background(), r.PairTimeout)
	p := &execPair{cancel: cancel}
	// the old pairing (and its certificate cache) goes first, as pair.sh did
	_ = os.RemoveAll(filepath.Join(r.Dir, ".cache"))
	go func() {
		defer cancel()
		// unpair quietly; "not paired" is an answer too
		uctx, ucancel := context.WithTimeout(ctx, 10*time.Second)
		_ = r.command(uctx, "unpair", addr).Run()
		ucancel()
		if ctx.Err() != nil {
			p.mu.Lock()
			if p.failed == "" {
				p.failed = "Timed out"
			}
			p.exited = true
			p.mu.Unlock()
			return
		}
		cmd := r.command(ctx, "pair", addr)
		cmd.Stdout, cmd.Stderr = p, p
		err := cmd.Run()
		p.mu.Lock()
		p.exited = true
		if ctx.Err() == context.DeadlineExceeded && p.failed == "" {
			p.failed = "Timed out waiting for the PIN"
		} else if err != nil && p.out.Len() == 0 && p.failed == "" {
			p.failed = err.Error()
		}
		p.mu.Unlock()
	}()
	return p, nil
}
