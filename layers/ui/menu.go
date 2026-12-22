// A list menu (full screen or popup), the yes/no dialog and the on-screen
// keyboard. Most of the screens are built from these.
//
// SPDX-License-Identifier: GPL-3.0-or-later
package main

import "strings"

type MenuItem struct {
	Label    string
	Value    string // right-aligned
	ValueCol Color
	LabelCol Color
	Heading  bool
	Disabled bool
	Do       func(a *App)         // A
	Adjust   func(a *App, d int) // Left (-1) / Right (+1)
}

type Menu struct {
	Title, Sub, Message string
	Build               func() []MenuItem // called on every key and draw, so values stay current
	Sel                 int
	Popup               bool
	Width               int
	OnBack              func(a *App)
	OnKey               func(a *App, e Event) bool // buttons the menu itself does not use
	Foot                []Hint
	top                 int
	items               []MenuItem
}

const (
	menuRowH = 30
	menuTop  = 40
)

func (m *Menu) IsModal() bool { return m.Popup }

func (m *Menu) refresh() {
	m.items = m.Build()
	if len(m.items) == 0 {
		m.Sel = 0
		return
	}
	if m.Sel >= len(m.items) {
		m.Sel = len(m.items) - 1
	}
	if m.Sel < 0 {
		m.Sel = 0
	}
	if !m.selectable(m.Sel) {
		if n := m.next(m.Sel, 1); n >= 0 {
			m.Sel = n
		} else if p := m.next(m.Sel, -1); p >= 0 {
			m.Sel = p
		}
	}
}

func (m *Menu) selectable(i int) bool {
	return i >= 0 && i < len(m.items) && !m.items[i].Heading
}

// next finds the nearest selectable row in direction d, wrapping; -1 if none.
func (m *Menu) next(from, d int) int {
	n := len(m.items)
	for k := 1; k <= n; k++ {
		i := ((from+d*k)%n + n) % n
		if m.selectable(i) {
			return i
		}
	}
	return -1
}

func (m *Menu) visibleRows() int {
	if m.Popup {
		return 9
	}
	return (446 - menuTop - 4) / menuRowH
}

func (m *Menu) scrollTo() {
	v := m.visibleRows()
	if m.Sel < m.top {
		m.top = m.Sel
	}
	if m.Sel >= m.top+v {
		m.top = m.Sel - v + 1
	}
	// keep a heading visible above the first row of its section
	if m.top > 0 && m.top == m.Sel && m.items[m.top-1].Heading {
		m.top--
	}
	if m.top < 0 {
		m.top = 0
	}
}

func (m *Menu) Hints() []Hint {
	if m.Foot != nil {
		return m.Foot
	}
	h := []Hint{{"A", "Select"}, {"B", "Back"}}
	return h
}

func (m *Menu) Key(a *App, e Event) {
	m.refresh()
	switch e.Btn {
	case bUP, bDOWN:
		d := 1
		if e.Btn == bUP {
			d = -1
		}
		if n := m.next(m.Sel, d); n >= 0 {
			m.Sel = n
		}
	case bL1, bR1:
		d := 1
		if e.Btn == bL1 {
			d = -1
		}
		for k := 0; k < m.visibleRows()-1; k++ {
			n := m.Sel + d
			if n < 0 || n >= len(m.items) {
				break
			}
			m.Sel = n
		}
		m.refresh()
	case bLEFT, bRIGHT:
		d := 1
		if e.Btn == bLEFT {
			d = -1
		}
		if m.selectable(m.Sel) && m.items[m.Sel].Adjust != nil && !m.items[m.Sel].Disabled {
			m.items[m.Sel].Adjust(a, d)
		}
	case bA:
		if m.selectable(m.Sel) && m.items[m.Sel].Do != nil && !m.items[m.Sel].Disabled {
			m.items[m.Sel].Do(a)
		}
	case bB:
		if m.OnKey != nil && m.OnKey(a, e) {
			break
		}
		if m.OnBack != nil {
			m.OnBack(a)
		} else {
			a.Pop()
		}
	default:
		if m.OnKey != nil {
			m.OnKey(a, e)
		}
	}
	if len(a.stack) > 0 && a.stack[len(a.stack)-1] == Screen(m) {
		m.refresh()
		m.scrollTo()
	}
}

func (m *Menu) drawRow(c *Canvas, x, y, w int, it MenuItem, sel bool) {
	if it.Heading {
		c.Text(fontBold, x+4, y+7, strings.ToUpper(it.Label), colAccent)
		c.Fill(Rect{x + 4 + fontBold.Width(strings.ToUpper(it.Label)) + 8, y + 15, w - fontBold.Width(strings.ToUpper(it.Label)) - 20, 1}, colLine)
		return
	}
	r := Rect{x, y + 1, w, menuRowH - 2}
	if sel {
		c.RFill(r, 6, colSel)
		c.Fill(Rect{r.X, r.Y + 4, 4, r.H - 8}, colAccent)
	}
	lc := colText
	if it.LabelCol != 0 {
		lc = it.LabelCol
	}
	if it.Disabled {
		lc = colDim
	}
	valW := 0
	if it.Value != "" {
		vc := colDim
		if it.ValueCol != 0 {
			vc = it.ValueCol
		}
		valW = fontRegular.Width(it.Value) + 8
		if it.Adjust != nil && sel {
			c.Triangle(r.X+r.W-12-fontRegular.Width(it.Value)-14, r.CY(), 6, 2, colAccent)
			c.Triangle(r.X+r.W-8, r.CY(), 6, 3, colAccent)
			c.TextR(fontRegular, r.X+r.W-22, r.Y+6, it.Value, vc)
			valW += 26
		} else {
			c.TextR(fontRegular, r.X+r.W-12, r.Y+6, it.Value, vc)
		}
	}
	c.Text(fontRegular, r.X+14, r.Y+6, fontRegular.Fit(it.Label, r.W-28-valW), lc)
}

func (m *Menu) Draw(a *App, c *Canvas) {
	m.refresh()
	m.scrollTo()
	if m.Popup {
		m.drawPopup(c)
		return
	}
	drawHeader(c, m.Title, m.Sub)
	y := menuTop
	end := m.top + m.visibleRows()
	if end > len(m.items) {
		end = len(m.items)
	}
	for i := m.top; i < end; i++ {
		m.drawRow(c, 10, y, ScreenW-20, m.items[i], i == m.Sel)
		y += menuRowH
	}
	if m.top > 0 {
		c.Triangle(ScreenW-8, menuTop+6, 8, 0, colDim)
	}
	if end < len(m.items) {
		c.Triangle(ScreenW-8, 438, 8, 1, colDim)
	}
	drawFooter(c, m.Hints())
}

func (m *Menu) drawPopup(c *Canvas) {
	w := m.Width
	if w == 0 {
		w = 400
	}
	var msg []string
	if m.Message != "" {
		msg = fontRegular.Wrap(m.Message, w-32)
	}
	rows := len(m.items)
	if rows > m.visibleRows() {
		rows = m.visibleRows()
	}
	h := 44 + len(msg)*18 + rows*menuRowH + 12
	if len(msg) > 0 {
		h += 6
	}
	r := Rect{(ScreenW - w) / 2, (446 - h) / 2, w, h}
	if r.Y < 4 {
		r.Y = 4
	}
	c.RFrame(r, 10, 2, colAccent, colPanel)
	c.Text(fontBold, r.X+16, r.Y+12, fontBold.Fit(m.Title, w-32), colAccent)
	y := r.Y + 38
	for _, l := range msg {
		c.Text(fontRegular, r.X+16, y, l, colText)
		y += 18
	}
	if len(msg) > 0 {
		y += 6
	}
	end := m.top + m.visibleRows()
	if end > len(m.items) {
		end = len(m.items)
	}
	for i := m.top; i < end; i++ {
		m.drawRow(c, r.X+8, y, w-16, m.items[i], i == m.Sel)
		y += menuRowH
	}
	drawFooter(c, m.Hints())
}

// ----------------------------------------------------------------- dialogs --

// confirm asks a yes/no question; yes runs after the dialog has closed.
func confirm(a *App, title, msg, yesLabel string, yes func(a *App)) {
	m := &Menu{Title: title, Message: msg, Popup: true, Width: 440}
	m.Build = func() []MenuItem {
		return []MenuItem{
			{Label: yesLabel, Do: func(a *App) { a.Pop(); yes(a) }},
			{Label: "Cancel", Do: func(a *App) { a.Pop() }},
		}
	}
	m.Sel = 1
	m.Foot = []Hint{{"A", "Choose"}, {"B", "Cancel"}}
	a.Push(m)
}

// notice shows a message with an OK button.
func notice(a *App, title, msg string) {
	m := &Menu{Title: title, Message: msg, Popup: true, Width: 440}
	m.Build = func() []MenuItem { return []MenuItem{{Label: "OK", Do: func(a *App) { a.Pop() }}} }
	m.Foot = []Hint{{"A", "OK"}}
	a.Push(m)
}

// -------------------------------------------------------- on-screen keyboard --

type TextInput struct {
	Title   string
	Value   string
	Max     int
	Allow   func(r rune) bool // which characters may be typed
	Upper   bool              // next letter is upper case
	Sticky  bool              // shift stays on
	OnDone  func(a *App, s string)
	Hint    string
	YRune   rune // what the Y button types; a space if zero (an address uses a dot)
	row, col int
}

var kbRows = []string{"1234567890", "QWERTYUIOP", "ASDFGHJKL-", "ZXCVBNM_.,"}

const (
	kbX0, kbY0 = 70, 150
	kbKW, kbKH = 50, 42
)

func NewTextInput(title, value string, max int, allow func(rune) bool, done func(*App, string)) *TextInput {
	if allow == nil {
		allow = func(r rune) bool { return r >= 32 && r < 127 && r != '"' && r != '\\' }
	}
	return &TextInput{Title: title, Value: value, Max: max, Allow: allow, OnDone: done, Upper: value == "", row: 1, col: 0}
}

func (t *TextInput) yRune() rune {
	if t.YRune != 0 {
		return t.YRune
	}
	return ' '
}

func (t *TextInput) Hints() []Hint {
	y := "Space"
	if t.yRune() == '.' {
		y = "Dot"
	}
	return []Hint{{"A", "Type"}, {"B", "Delete"}, {"X", "Shift"}, {"Y", y}, {"Start", "Done"}, {"Select", "Cancel"}}
}

// specials is the bottom row: Shift, Space, Delete, OK.
var kbSpecials = []string{"Shift", "Space", "Delete", "OK"}

func (t *TextInput) charAt(r, c int) rune {
	ch := rune(kbRows[r][c])
	if ch >= 'A' && ch <= 'Z' && !t.Upper {
		ch += 32
	}
	return ch
}

func (t *TextInput) typeRune(ch rune) {
	if !t.Allow(ch) || len(t.Value) >= t.Max {
		return
	}
	t.Value += string(ch)
	if t.Upper && !t.Sticky {
		t.Upper = false
	}
}

func (t *TextInput) backspace() {
	if len(t.Value) > 0 {
		t.Value = t.Value[:len(t.Value)-1]
	}
	if t.Value == "" && !t.Sticky {
		t.Upper = true
	}
}

func (t *TextInput) finish(a *App) {
	a.Pop()
	t.OnDone(a, t.Value)
}

func (t *TextInput) Key(a *App, e Event) {
	rows := len(kbRows) + 1
	switch e.Btn {
	case bUP:
		t.row = (t.row + rows - 1) % rows
	case bDOWN:
		t.row = (t.row + 1) % rows
	case bLEFT:
		if t.row == len(kbRows) {
			t.col = (t.col + 3) % 4
		} else {
			t.col = (t.col + 9) % 10
		}
	case bRIGHT:
		if t.row == len(kbRows) {
			t.col = (t.col + 1) % 4
		} else {
			t.col = (t.col + 1) % 10
		}
	case bA:
		if t.row < len(kbRows) {
			t.typeRune(t.charAt(t.row, t.col))
			break
		}
		switch t.col {
		case 0: // Shift key: caps lock
			t.Sticky = !t.Sticky
			t.Upper = t.Sticky
		case 1:
			t.typeRune(' ')
		case 2:
			t.backspace()
		case 3:
			t.finish(a)
		}
	case bB:
		t.backspace()
	case bX:
		t.Sticky = false
		t.Upper = !t.Upper
	case bY:
		t.typeRune(t.yRune())
	case bSTART:
		t.finish(a)
	case bSELECT:
		a.Pop()
	}
	if t.row == len(kbRows) && t.col > 3 {
		t.col = 3
	}
}

func (t *TextInput) Draw(a *App, c *Canvas) {
	drawHeader(c, t.Title, "")
	box := Rect{70, 56, 500, 44}
	c.RFrame(box, 8, 2, colLine, colPanel)
	txt := t.Value
	if fontBold.Width(txt)+20 > box.W {
		for fontBold.Width(txt)+20 > box.W {
			txt = txt[1:]
		}
	}
	w := c.Text(fontBold, box.X+12, box.Y+14, txt, colText)
	c.Fill(Rect{box.X + 12 + w + 1, box.Y + 10, 2, 24}, colAccent)
	c.TextR(fontRegular, box.X+box.W-10, box.Y+52, itoa(len(t.Value))+"/"+itoa(t.Max), colDim)
	if t.Hint != "" {
		c.Text(fontRegular, box.X, box.Y+52, t.Hint, colDim)
	}
	for r := range kbRows {
		for col := 0; col < 10; col++ {
			ch := t.charAt(r, col)
			k := Rect{kbX0 + col*kbKW, kbY0 + r*kbKH, kbKW - 4, kbKH - 4}
			ok := t.Allow(ch)
			bg, fg := colPanel2, colText
			if !ok {
				fg = colLine
			}
			if r == t.row && col == t.col {
				bg, fg = colAccent, colBG
			}
			c.RFill(k, 6, bg)
			c.TextC(fontBold, k.CX(), k.Y+12, string(ch), fg)
		}
	}
	widths := []int{3, 5, 3, 4} // out of 15 columns' worth, scaled
	x := kbX0
	total := 10 * kbKW
	for i, s := range kbSpecials {
		w := total * widths[i] / 15
		k := Rect{x, kbY0 + len(kbRows)*kbKH, w - 4, kbKH - 4}
		bg, fg := colPanel2, colText
		label := s
		if i == 0 && (t.Upper || t.Sticky) {
			label = "SHIFT"
			if t.Sticky {
				label = "SHIFT*"
			}
		}
		if i == 3 {
			bg, fg = colSel, colText
		}
		if len(kbRows) == t.row && i == t.col {
			bg, fg = colAccent, colBG
		}
		c.RFill(k, 6, bg)
		c.TextC(fontBold, k.CX(), k.Y+12, label, fg)
		x += w
	}
	drawFooter(c, t.Hints())
}

func (t *TextInput) IsRaw() bool { return false }

var _ Screen = (*TextInput)(nil)

// nameChars is what layer, profile and group names may contain.
func nameChars(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == ' ' || r == '-' || r == '_' || r == '.' || r == ','
}

// groupChars: group names are written unquoted, so no spaces.
func groupChars(r rune) bool { return nameChars(r) && r != ' ' && r != ',' }
