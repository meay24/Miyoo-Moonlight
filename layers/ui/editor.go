// The layer editor: a Miyoo diagram with what every button does on the chosen
// layer, layer tabs on top and, with Y, the "MENU + button" view for chords.
//
// SPDX-License-Identifier: GPL-3.0-or-later
package main

import "strings"

// Where each button sits in the diagram (column, row).
var tileCell = [len(Buttons)][2]int{
	bUP: {1, 1}, bDOWN: {1, 3}, bLEFT: {0, 2}, bRIGHT: {2, 2},
	bA: {6, 2}, bB: {5, 3}, bX: {5, 1}, bY: {4, 2},
	bL1: {1, 0}, bR1: {5, 0}, bL2: {0, 0}, bR2: {6, 0},
	bSELECT: {1, 4}, bSTART: {5, 4}, bMENU: {3, 4},
}

const (
	tileW, tileH  = 80, 44
	tileDX, tileDY = 88, 50
	tileX0, tileY0 = 12, 76
)

func tileRect(btn int) Rect {
	c := tileCell[btn]
	return Rect{tileX0 + c[0]*tileDX, tileY0 + c[1]*tileDY, tileW, tileH}
}

// neighbour is the button reached by pressing a direction from sel (-1: none).
func neighbour(sel, dir int) int {
	from := tileRect(sel)
	best, bestScore := -1, 1<<30
	for i := range Buttons {
		if i == sel {
			continue
		}
		r := tileRect(i)
		dx, dy := r.X-from.X, r.Y-from.Y
		var along, across int
		switch dir {
		case bUP:
			along, across = -dy, dx
		case bDOWN:
			along, across = dy, dx
		case bLEFT:
			along, across = -dx, dy
		default:
			along, across = dx, dy
		}
		if along <= 0 {
			continue
		}
		if across < 0 {
			across = -across
		}
		score := along + 3*across
		if score < bestScore {
			best, bestScore = i, score
		}
	}
	return best
}

type EditorScreen struct {
	P     *Profile
	Layer int
	View  int // 0 plain; n: the chords of P.Mods[n-1]
	Sel   int
}

func NewEditor(p *Profile) *EditorScreen { return &EditorScreen{P: p, Sel: bA} }

func (e *EditorScreen) layer() *Layer { return e.P.Layers[e.Layer] }

func (e *EditorScreen) mod() string {
	if e.View == 0 || e.View > len(e.P.Mods) {
		return ""
	}
	return e.P.Mods[e.View-1]
}

func (e *EditorScreen) Hints() []Hint {
	return []Hint{{"A", "Bind"}, {"B", "Back"}, {"X", "Layer"}, {"Y", "View"}, {"L1/R1", "Layers"}, {"Select", "Clear"}, {"Start", "Save"}}
}

// cell describes what the button shows in the current view.
type cell struct {
	act      Action
	editable bool
	reserved bool   // MENU+SELECT: quit
	tag      string // small corner tag
}

func (e *EditorScreen) cellOf(l *Layer, btn int) cell {
	m := e.mod()
	name := Buttons[btn]
	if m == "" {
		c := cell{act: l.Plain[btn], editable: true}
		if e.P.HasMod(name) {
			c.tag = "MOD"
		}
		return c
	}
	if name == m {
		return cell{act: l.Plain[btn], editable: true, tag: "TAP"}
	}
	if (m == "MENU" && name == "SELECT") || (m == "SELECT" && name == "MENU") {
		return cell{reserved: true}
	}
	return cell{act: l.GetChord(m, name), editable: true}
}

// inherited is what shows through a transparent cell: the base layer's.
func (e *EditorScreen) inherited(btn int) (Action, bool) {
	if e.Layer == 0 {
		return Action{}, false
	}
	c := e.cellOf(e.P.Layers[0], btn)
	if c.reserved || c.act.Kind == KUnset {
		return Action{}, false
	}
	return c.act, true
}

func (e *EditorScreen) Key(a *App, e2 Event) {
	switch e2.Btn {
	case bUP, bDOWN, bLEFT, bRIGHT:
		if n := neighbour(e.Sel, e2.Btn); n >= 0 {
			e.Sel = n
		}
	case bL1:
		e.Layer = (e.Layer + len(e.P.Layers) - 1) % len(e.P.Layers)
	case bR1:
		e.Layer = (e.Layer + 1) % len(e.P.Layers)
	case bY:
		e.View = (e.View + 1) % (len(e.P.Mods) + 1)
	case bA:
		e.edit(a)
	case bSELECT:
		e.clear(a)
	case bX:
		a.Push(layerMenu(e))
	case bSTART:
		a.SaveToast()
	case bB:
		a.Pop()
	}
}

func (e *EditorScreen) title() string {
	m := e.mod()
	if m == "" {
		return Buttons[e.Sel]
	}
	return m + " + " + Buttons[e.Sel]
}

// apply stores act for the selected cell.
func (e *EditorScreen) apply(a *App, act Action) {
	l := e.layer()
	m := e.mod()
	name := Buttons[e.Sel]
	if m == "" || name == m {
		l.Set(name, act)
	} else if err := l.SetChord(m, name, act); err != nil {
		a.Toast(err.Error(), true)
		return
	}
	a.Touch()
}

func (e *EditorScreen) edit(a *App) {
	c := e.cellOf(e.layer(), e.Sel)
	if c.reserved {
		a.Toast("MENU + SELECT always quits the stream.", true)
		return
	}
	title := e.title() + "  on  " + e.layer().Name
	if c.tag == "TAP" {
		title = Buttons[e.Sel] + " (tap)  on  " + e.layer().Name
	}
	openBindingPicker(a, e.P, e.Layer, title, c.act, func(act Action) { e.apply(a, act) })
}

func (e *EditorScreen) clear(a *App) {
	c := e.cellOf(e.layer(), e.Sel)
	if c.reserved || c.act.Kind == KUnset {
		return
	}
	e.apply(a, Action{})
	a.Toast("Binding cleared", false)
}

func (e *EditorScreen) Draw(a *App, c *Canvas) {
	drawHeader(c, "Moonlight Controls", e.P.Name)
	e.drawTabs(c)
	// the device
	c.RFrame(Rect{4, 68, 632, 256}, 14, 2, colLine, colPanel)
	e.drawView(c)
	for i := range Buttons {
		e.drawTile(c, i)
	}
	e.drawInfo(c)
	drawFooter(c, e.Hints())
}

func (e *EditorScreen) drawTabs(c *Canvas) {
	n := len(e.P.Layers)
	left, right := 36, ScreenW-36
	w := (right - left) / n
	if w > 140 {
		w = 140
	}
	c.Text(fontBold, 6, 46, "L1", colDim)
	c.TextR(fontBold, ScreenW-6, 46, "R1", colDim)
	x := left
	for i, l := range e.P.Layers {
		r := Rect{x, 40, w - 4, 26}
		if i == e.Layer {
			c.RFill(r, 8, colAccent)
			c.TextC(fontBold, r.CX(), r.Y+5, fontBold.Fit(l.Name, r.W-10), colBG)
		} else {
			c.RFill(r, 8, colPanel2)
			c.TextC(fontRegular, r.CX(), r.Y+5, fontRegular.Fit(l.Name, r.W-10), colText)
		}
		if l.Group != "" {
			c.Disc(r.X+r.W-6, r.Y+6, 2, colLayer)
		}
		x += w
	}
}

func (e *EditorScreen) drawView(c *Canvas) {
	r := Rect{276, 118, 80, 104}
	c.RFrame(r, 8, 1, colLine, colPanel2)
	c.TextC(fontSmall, r.CX(), r.Y+8, "VIEW", colDim)
	label := "Plain"
	col := colText
	if m := e.mod(); m != "" {
		label = m + "+"
		col = colWarn
	}
	c.TextC(fontBold, r.CX(), r.Y+26, fontBold.Fit(label, r.W-8), col)
	c.TextC(fontSmall, r.CX(), r.Y+54, "press Y", colDim)
	c.TextC(fontSmall, r.CX(), r.Y+66, "to change", colDim)
	if len(e.P.Mods) == 0 {
		c.TextC(fontSmall, r.CX(), r.Y+84, "no modifier", colBad)
	}
}

func (e *EditorScreen) drawTile(c *Canvas, i int) {
	r := tileRect(i)
	l := e.layer()
	cl := e.cellOf(l, i)
	sel := i == e.Sel
	bg, border := colPanel2, colLine
	if sel {
		bg, border = colSel, colAccent
	}
	c.RFrame(r, 7, 2, border, bg)
	act := cl.act
	dim := false
	label := ""
	switch {
	case cl.reserved:
		label, act = "Quit", Action{}
		c.Text(fontSmall, r.X+8, r.Y+5, Buttons[i], colDim)
		c.Text(fontRegular, r.X+8, r.Y+21, "Quit", colWarn)
		return
	case act.Kind == KUnset:
		if in, ok := e.inherited(i); ok {
			act, dim = in, true
			label = act.Label()
		} else {
			label = "-"
		}
	default:
		label = act.Label()
	}
	col := kindColor(act.Kind)
	if dim {
		col = Mix(col, colPanel2, 110)
	}
	if !dim && act.Kind != KUnset {
		c.Fill(Rect{r.X + 3, r.Y + 8, 3, r.H - 16}, col)
	}
	c.Text(fontSmall, r.X+10, r.Y+5, Buttons[i], colDim)
	if cl.tag != "" {
		c.TextR(fontSmall, r.X+r.W-6, r.Y+5, cl.tag, colWarn)
	}
	prefix := ""
	if dim {
		prefix = "v "
	}
	c.Text(fontRegular, r.X+10, r.Y+21, fontRegular.Fit(prefix+label, r.W-14), col)
}

func (e *EditorScreen) drawInfo(c *Canvas) {
	l := e.layer()
	cl := e.cellOf(l, e.Sel)
	left := Rect{4, 330, 392, 112}
	right := Rect{402, 330, 234, 112}
	panel(c, left, "")
	panel(c, right, "")

	head := e.title()
	if cl.tag == "TAP" {
		head = Buttons[e.Sel] + " (tap)"
	}
	hw := c.Text(fontBold, left.X+12, left.Y+8, head, colAccent)
	c.Text(fontRegular, left.X+12+hw+10, left.Y+8, "on layer "+l.Name, colDim)

	var desc, note string
	switch {
	case cl.reserved:
		desc = "MENU + SELECT is reserved: it always quits the stream."
	case cl.act.Kind != KUnset:
		desc = cl.act.Describe()
	default:
		if in, ok := e.inherited(e.Sel); ok {
			desc = "Transparent: uses the base layer's binding. " + in.Describe()
		} else if e.Layer == 0 {
			desc = "Not bound: does nothing."
		} else {
			desc = "Transparent: the base layer does not bind it either."
		}
	}
	if cl.tag == "TAP" {
		note = "What a quick tap of " + Buttons[e.Sel] + " does (when nothing was chorded)."
	} else if cl.editable && e.mod() == "" && e.P.HasMod(Buttons[e.Sel]) {
		note = Buttons[e.Sel] + " is a modifier: this is what a quick tap does."
	}
	y := left.Y + 32
	for i, ln := range fontRegular.Wrap(desc, left.W-24) {
		if i >= 3 {
			break
		}
		c.Text(fontRegular, left.X+12, y, ln, colText)
		y += 18
	}
	if note != "" {
		c.Text(fontRegular, left.X+12, left.Y+left.H-24, fontRegular.Fit(note, left.W-24), colDim)
	}

	// layer facts
	c.Text(fontBold, right.X+12, right.Y+8, fontBold.Fit(l.Name, right.W-24), colLayer)
	var lines []string
	if e.Layer == 0 {
		lines = append(lines, "Base layer: always on.")
	} else {
		if l.Group != "" {
			lines = append(lines, "Exclusive group: "+l.Group)
		} else {
			lines = append(lines, "No exclusive group.")
		}
		if sw := e.P.LayersSwitchedBy(e.Layer); len(sw) > 0 {
			lines = append(lines, "Switched by "+strings.Join(sw, ", "))
		} else {
			lines = append(lines, "Nothing switches this layer on yet.")
		}
	}
	y = right.Y + 32
	for _, ln := range lines {
		for i, w := range fontRegular.Wrap(ln, right.W-24) {
			if i >= 2 || y > right.Y+right.H-20 {
				break
			}
			c.Text(fontRegular, right.X+12, y, w, colText)
			y += 18
		}
	}
}

// ------------------------------------------------------------- layer menu --

func layerMenu(e *EditorScreen) Screen {
	m := &Menu{Title: "Layer: " + e.layer().Name, Popup: true, Width: 420}
	m.Foot = []Hint{{"A", "Choose"}, {"B", "Close"}}
	m.Build = func() []MenuItem {
		l := e.layer()
		isBase := e.Layer == 0
		group := l.Group
		if group == "" {
			group = "none"
		}
		return []MenuItem{
			{Label: "Rename layer", Do: func(a *App) {
				a.Pop()
				a.Push(NewTextInput("Rename layer", l.Name, NameMax, nameChars, func(a *App, s string) {
					s = strings.TrimSpace(s)
					if s == "" || s == l.Name {
						return
					}
					if i := e.P.FindLayer(s); i >= 0 && i != e.Layer {
						a.Toast("There is already a layer called "+e.P.Layers[i].Name, true)
						return
					}
					e.P.RenameLayer(e.Layer, s)
					a.Touch()
				}))
			}},
			{Label: "Exclusive group", Value: group, Disabled: isBase, Do: func(a *App) { a.Pop(); a.Push(groupMenu(e)) }},
			{Label: "New layer", Do: func(a *App) {
				a.Pop()
				if len(e.P.Layers) >= MaxLayers {
					a.Toast("A profile can hold at most "+itoa(MaxLayers)+" layers.", true)
					return
				}
				a.Push(NewTextInput("Name the new layer", "", NameMax, nameChars, func(a *App, s string) {
					s = strings.TrimSpace(s)
					if s == "" {
						return
					}
					if _, err := e.P.AddLayer(s); err != nil {
						a.Toast(err.Error(), true)
						return
					}
					e.Layer = len(e.P.Layers) - 1
					a.Touch()
				}))
			}},
			{Label: "Delete layer", Disabled: isBase, LabelCol: colBad, Do: func(a *App) {
				a.Pop()
				n := len(e.P.LayersSwitchedBy(e.Layer))
				msg := "Delete layer \"" + l.Name + "\" and its bindings?"
				if n > 0 {
					msg += " " + itoa(n) + " binding(s) that switch to it will be cleared."
				}
				confirm(a, "Delete layer", msg, "Delete", func(a *App) {
					e.P.DeleteLayer(e.Layer)
					if e.Layer >= len(e.P.Layers) {
						e.Layer = len(e.P.Layers) - 1
					}
					a.Touch()
				})
			}},
			{Label: "Profile settings", Do: func(a *App) { a.Pop(); a.Push(profileSettings(e.P)) }},
		}
	}
	return m
}

func groupMenu(e *EditorScreen) Screen {
	m := &Menu{Title: "Exclusive group", Popup: true, Width: 440,
		Message: "Layers in the same group switch each other off, like radio buttons."}
	m.Foot = []Hint{{"A", "Choose"}, {"B", "Back"}}
	m.Build = func() []MenuItem {
		l := e.layer()
		items := []MenuItem{{Label: "None (independent)", Value: mark(l.Group == ""), Do: func(a *App) {
			l.Group = ""
			a.Touch()
			a.Pop()
		}}}
		for _, g := range e.P.Groups() {
			g := g
			items = append(items, MenuItem{Label: g, Value: mark(l.Group == g), Do: func(a *App) {
				l.Group = g
				a.Touch()
				a.Pop()
			}})
		}
		items = append(items, MenuItem{Label: "New group...", Do: func(a *App) {
			a.Pop()
			a.Push(NewTextInput("Name the group", "", NameMax, groupChars, func(a *App, s string) {
				s = strings.ToUpper(strings.TrimSpace(s))
				if s == "" {
					return
				}
				l.Group = s
				a.Touch()
			}))
		}})
		return items
	}
	return m
}

func mark(on bool) string {
	if on {
		return "*"
	}
	return ""
}
