// A stand-in for the Moonlight program, for the tests and for taking
// screenshots of the pairing and app-list screens without a PC (-fake).
//
// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"sync"
)

type FakeRunner struct {
	Apps      []string
	ListErr   error
	UnpairErr error
	Pair      *FakePair // handed out by StartPair
	PairErr   error     // StartPair itself fails
	mu        sync.Mutex
	Calls     []string
}

func (f *FakeRunner) note(s string) {
	f.mu.Lock()
	f.Calls = append(f.Calls, s)
	f.mu.Unlock()
}

func (f *FakeRunner) List(addr string) ([]string, error) {
	f.note("list " + addr)
	if f.ListErr != nil {
		return nil, f.ListErr
	}
	return f.Apps, nil
}

func (f *FakeRunner) Unpair(addr string) error {
	f.note("unpair " + addr)
	return f.UnpairErr
}

func (f *FakeRunner) StartPair(addr string) (PairJob, error) {
	f.note("pair " + addr)
	if f.PairErr != nil {
		return nil, f.PairErr
	}
	if f.Pair == nil {
		f.Pair = &FakePair{}
	}
	return f.Pair, nil
}

// FakePair is a pairing whose progress the test sets by hand.
type FakePair struct {
	mu        sync.Mutex
	St        PairState
	Cancelled bool
}

func (p *FakePair) Set(st PairState) {
	p.mu.Lock()
	p.St = st
	p.mu.Unlock()
}

func (p *FakePair) Poll() PairState {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.St
}

func (p *FakePair) Cancel() {
	p.mu.Lock()
	p.Cancelled = true
	p.St = PairState{Done: true, Err: "Cancelled"}
	p.mu.Unlock()
}

// DemoRunner is what `-fake` uses: a PC with three applications.
func DemoRunner() *FakeRunner {
	return &FakeRunner{
		Apps: []string{"Desktop", "Steam Big Picture", "Cyberpunk 2077"},
		Pair: &FakePair{St: PairState{PIN: "4821"}},
	}
}
