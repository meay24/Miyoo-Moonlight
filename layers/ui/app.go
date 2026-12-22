// The application shell: a stack of screens, the Miyoo's buttons as events,
// saving, and the widgets every screen shares (header, footer, toast).
//
// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"os"
	"path/filepath"
	"time"
)

// Indexes into Buttons, for readability.
const (
	bUP = iota
	bDOWN
	bLEFT
	bRIGHT
	bA
	bB
	bX
	bY
	bL1
	bR1
	bL2
	bR2
	bSELECT
	bSTART
	bMENU
)

// Event is a button going down or up. Btn is an index into Buttons, or -1 for
// a key that is not one of the 15 (power, volume); Code is the evdev code.
type Event struct {
	Btn    int
	Code   int
	Down   bool
	Repeat bool
}

type Hint struct{ Key, Text string }

// Screen is one page of the app.
type Screen interface {
	Draw(a *App, c *Canvas)
	Key(a *App, e Event)
	Hints() []Hint
}

// Modal screens are drawn over the screen below them, which is dimmed.
type Modal interface{ IsModal() bool }

// Raw screens also receive button releases and repeats of every button.
type Raw interface{ IsRaw() bool }

// Ticker screens are called every time the main loop wakes (at least four times
// a second), so they can watch a background job and animate.
type Ticker interface{ Tick(a *App) }

// Palette (dark blue-grey with a light blue accent).
var (
	colBG     = RGB(0x1b, 0x28, 0x38)
	colPanel  = RGB(0x15, 0x1f, 0x2c)
	colPanel2 = RGB(0x22, 0x33, 0x47)
	colLine   = RGB(0x38, 0x52, 0x6b)
	colText   = RGB(0xc7, 0xd5, 0xe0)
	colDim    = RGB(0x7f, 0x8d, 0x9b)
	colAccent = RGB(0x66, 0xc0, 0xf4)
	colSel    = RGB(0x2b, 0x4c, 0x66)
	colGood   = RGB(0x7c, 0xc4, 0x4a)
	colWarn   = RGB(0xe8, 0xb8, 0x4a)
	colBad    = RGB(0xe0, 0x5f, 0x5f)

	colPad   = RGB(0x66, 0xc0, 0xf4)
	colStick = RGB(0x6e, 0xd0, 0x9a)
	colMouse = RGB(0xee, 0x96, 0x52)
	colKey   = RGB(0xe8, 0xd6, 0x5a)
	colLayer = RGB(0xbd, 0x93, 0xf2)
	colNone  = RGB(0xc2, 0x62, 0x62)
)

// App holds everything the screens share.
type App struct {
	Cfg      *Config
	Path     string
	Dirty    bool
	Quit     bool
	M        *Moon // the Moonlight app folder; nil when only the layers page runs
	Stream   bool  // leave the UI and start streaming
	CfgErr   error // layers.cfg could not be read at start-up (the defaults are shown)
	Now      func() time.Time
	stack    []Screen
	toast    string
	toastBad bool
	toastEnd time.Time
	backedUp bool
	redraw   bool
}

func NewApp(cfg *Config, path string) *App {
	return &App{Cfg: cfg, Path: path, Now: time.Now, redraw: true}
}

func (a *App) Push(s Screen) { a.stack = append(a.stack, s); a.redraw = true }

func (a *App) Pop() {
	if len(a.stack) > 0 {
		a.stack = a.stack[:len(a.stack)-1]
	}
	if len(a.stack) == 0 {
		a.Quit = true
	}
	a.redraw = true
}

// PopTo shrinks the stack back to n screens.
func (a *App) PopTo(n int) {
	if n < 0 {
		n = 0
	}
	if n < len(a.stack) {
		a.stack = a.stack[:n]
	}
	if len(a.stack) == 0 {
		a.Quit = true
	}
	a.redraw = true
}

// Tick lets the top screen watch its background work.
func (a *App) Tick() {
	if len(a.stack) == 0 {
		return
	}
	if t, ok := a.stack[len(a.stack)-1].(Ticker); ok {
		t.Tick(a)
	}
}

func (a *App) Depth() int { return len(a.stack) }

func (a *App) Touch() { a.Dirty = true; a.redraw = true }

func (a *App) Toast(msg string, bad bool) {
	a.toast, a.toastBad = msg, bad
	a.toastEnd = a.Now().Add(2500 * time.Millisecond)
	a.redraw = true
}

// NeedsRedraw reports (and clears) whether the screen changed.
func (a *App) NeedsRedraw() bool {
	if a.toast != "" && a.Now().After(a.toastEnd) {
		a.toast = ""
		a.redraw = true
	}
	r := a.redraw
	a.redraw = false
	return r
}

func isDpad(b int) bool { return b >= bUP && b <= bRIGHT }

// Handle feeds one button event to the top screen.
func (a *App) Handle(e Event) {
	if len(a.stack) == 0 {
		return
	}
	top := a.stack[len(a.stack)-1]
	raw := false
	if r, ok := top.(Raw); ok && r.IsRaw() {
		raw = true
	}
	if !raw {
		if !e.Down || e.Btn < 0 {
			return
		}
		if e.Repeat && !isDpad(e.Btn) { // holding a button repeats only the arrows
			return
		}
	}
	a.redraw = true
	top.Key(a, e)
}

func isModal(s Screen) bool {
	m, ok := s.(Modal)
	return ok && m.IsModal()
}

// Draw paints the whole frame.
func (a *App) Draw(c *Canvas) {
	if len(a.stack) == 0 {
		c.Clear(colBG)
		return
	}
	i := len(a.stack) - 1
	for i > 0 && isModal(a.stack[i]) {
		i--
	}
	a.stack[i].Draw(a, c)
	for j := i + 1; j < len(a.stack); j++ {
		c.Shade(120)
		a.stack[j].Draw(a, c)
	}
	if a.toast != "" {
		w := fontRegular.Width(a.toast) + 28
		r := Rect{(ScreenW - w) / 2, 408, w, 30}
		col := colGood
		if a.toastBad {
			col = colBad
		}
		c.RFrame(r, 8, 2, col, colPanel)
		c.TextC(fontRegular, r.CX(), r.Y+7, a.toast, colText)
	}
}

// Save checks the config the way the shim will read it, then writes it
// atomically. The first save of a session keeps the old file as layers.cfg.bak.
func (a *App) Save() error {
	if err := a.Cfg.Check(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(a.Path), 0o755); err != nil {
		return err
	}
	if !a.backedUp {
		if old, err := os.ReadFile(a.Path); err == nil {
			_ = os.WriteFile(a.Path+".bak", old, 0o644)
		}
		a.backedUp = true
	}
	tmp := a.Path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err = f.WriteString(a.Cfg.Serialize()); err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, a.Path); err != nil {
		return err
	}
	a.Dirty = false
	return nil
}

// Discard drops the unsaved changes by reading layers.cfg again.
func (a *App) Discard() {
	cfg, _, _ := loadConfig(a.Path)
	a.Cfg = cfg
	a.Dirty = false
	a.redraw = true
}

// SaveToast saves and reports the result on screen.
func (a *App) SaveToast() bool {
	if err := a.Save(); err != nil {
		a.Toast("Could not save: "+err.Error(), true)
		return false
	}
	a.Toast("Saved. Applies the next time you start Moonlight.", false)
	return true
}

// ---------------------------------------------------------------- widgets --

func drawHeader(c *Canvas, title, sub string) {
	c.Clear(colBG)
	c.Fill(Rect{0, 0, ScreenW, 34}, colPanel)
	c.Fill(Rect{0, 34, ScreenW, 2}, colLine)
	c.Text(fontBold, 12, 9, title, colAccent)
	if sub != "" {
		c.TextR(fontRegular, ScreenW-12, 9, fontRegular.Fit(sub, 360), colDim)
	}
}

func hintChip(c *Canvas, x, y int, key string, col Color) int {
	w := fontBold.Width(key) + 12
	c.RFill(Rect{x, y, w, 22}, 8, col)
	c.Text(fontBold, x+6, y+3, key, colBG)
	return w
}

func drawFooter(c *Canvas, hints []Hint) {
	c.Fill(Rect{0, 446, ScreenW, 34}, colPanel)
	c.Fill(Rect{0, 446, ScreenW, 2}, colLine)
	x := 12
	for _, h := range hints {
		need := fontBold.Width(h.Key) + 12 + 6 + fontRegular.Width(h.Text) + 14
		if x+need > ScreenW {
			break
		}
		x += hintChip(c, x, 453, h.Key, colText) + 6
		x += c.Text(fontRegular, x, 456, h.Text, colDim) + 14
	}
}

// panel draws a titled rounded box.
func panel(c *Canvas, r Rect, title string) {
	c.RFrame(r, 8, 2, colLine, colPanel)
	if title != "" {
		c.Text(fontBold, r.X+12, r.Y+8, title, colAccent)
	}
}
