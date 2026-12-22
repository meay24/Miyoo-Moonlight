// Home (profiles), profile settings and the button tester.
//
// SPDX-License-Identifier: GPL-3.0-or-later
package main

import "strings"

// ------------------------------------------------------------------- home --

// NewHome is the button-layers page. On its own it is the whole program (leaving
// it quits); inside the Moonlight app it sits on top of the main menu, and
// leaving it goes back there.
func NewHome(a *App) Screen {
	base := a.Depth()
	leave := func(a *App) { a.Quit = true }
	back := "Exit"
	title, sub := "Moonlight Controls", "button layers"
	if a.M != nil {
		leave = func(a *App) { a.PopTo(base) }
		back = "Back"
		title, sub = "Button layers", "how the buttons act while streaming"
	}
	m := &Menu{Title: title, Sub: sub}
	m.Foot = []Hint{{"A", "Select"}, {"Start", "Save"}, {"B", back}}
	m.OnBack = func(a *App) { quitFlow(a, leave) }
	m.OnKey = func(a *App, e Event) bool {
		if e.Btn == bSTART {
			a.SaveToast()
			return true
		}
		return false
	}
	m.Build = func() []MenuItem {
		cfg := a.Cfg
		onoff := "OFF (stock buttons)"
		col := colBad
		if cfg.Enabled {
			onoff, col = "ON", colGood
		}
		flip := func(a *App, d int) { cfg.Enabled = !cfg.Enabled; a.Touch() }
		items := []MenuItem{
			{Heading: true, Label: "Layer system"},
			{Label: "Use layers in Moonlight", Value: onoff, ValueCol: col, Do: func(a *App) { flip(a, 0) }, Adjust: flip},
			{Heading: true, Label: "Profiles"},
		}
		active := cfg.ActiveProfile()
		for i, p := range cfg.Profiles {
			i, p := i, p
			v, vc := itoa(len(p.Layers))+" layers", colDim
			if len(p.Layers) == 1 {
				v = "1 layer"
			}
			if p == active {
				v, vc = "IN USE   "+v, colGood
			}
			items = append(items, MenuItem{Label: p.Name, Value: v, ValueCol: vc, Do: func(a *App) { a.Push(profileMenu(a, i)) }})
		}
		items = append(items,
			MenuItem{Label: "+ New profile", LabelCol: colAccent, Do: func(a *App) { a.Push(newProfileMenu(a)) }},
			MenuItem{Heading: true, Label: "Tools"},
			MenuItem{Label: "Test the buttons", Value: "see what each button sends", Do: func(a *App) { a.Push(&Tester{}) }},
			MenuItem{Label: "Save", Value: dirtyText(a.Dirty), Do: func(a *App) { a.SaveToast() }},
			MenuItem{Label: back, Do: func(a *App) { quitFlow(a, leave) }})
		return items
	}
	return m
}

func dirtyText(d bool) string {
	if d {
		return "unsaved changes"
	}
	return "saved"
}

// quitFlow leaves the page (leave does it), asking first if there are unsaved changes.
func quitFlow(a *App, leave func(a *App)) {
	if !a.Dirty {
		leave(a)
		return
	}
	m := &Menu{Title: "Unsaved changes", Message: "Save your changes before leaving?", Popup: true, Width: 420}
	m.Foot = []Hint{{"A", "Choose"}, {"B", "Keep editing"}}
	m.Build = func() []MenuItem {
		return []MenuItem{
			{Label: "Save and leave", Do: func(a *App) {
				if a.SaveToast() {
					leave(a)
				} else {
					a.Pop()
				}
			}},
			{Label: "Leave without saving", LabelCol: colBad, Do: func(a *App) { a.Discard(); leave(a) }},
			{Label: "Keep editing", Do: func(a *App) { a.Pop() }},
		}
	}
	a.Push(m)
}

func profileMenu(app *App, i int) Screen {
	m := &Menu{Popup: true, Width: 420}
	m.Foot = []Hint{{"A", "Choose"}, {"B", "Close"}}
	m.Build = func() []MenuItem {
		cfg := app.Cfg
		if i >= len(cfg.Profiles) {
			return nil
		}
		p := cfg.Profiles[i]
		m.Title = "Profile: " + p.Name
		isActive := cfg.ActiveProfile() == p
		return []MenuItem{
			{Label: "Edit layers and buttons", Do: func(a *App) { a.Pop(); a.Push(NewEditor(p)) }},
			{Label: "Use this profile in Moonlight", Value: mark(isActive), Disabled: isActive, Do: func(a *App) {
				cfg.Active = p.Name
				a.Touch()
				a.Pop()
			}},
			{Label: "Settings (mouse speed, modifier buttons)", Do: func(a *App) { a.Pop(); a.Push(profileSettings(p)) }},
			{Label: "Rename", Do: func(a *App) {
				a.Pop()
				a.Push(NewTextInput("Rename profile", p.Name, NameMax, nameChars, func(a *App, s string) {
					s = strings.TrimSpace(s)
					if s == "" || s == p.Name {
						return
					}
					if j := cfg.FindProfile(s); j >= 0 && j != i {
						a.Toast("There is already a profile called "+cfg.Profiles[j].Name, true)
						return
					}
					cfg.RenameProfile(i, s)
					a.Touch()
				}))
			}},
			{Label: "Duplicate", Do: func(a *App) {
				a.Pop()
				if len(cfg.Profiles) >= MaxProfiles {
					a.Toast("At most "+itoa(MaxProfiles)+" profiles.", true)
					return
				}
				c := p.Clone()
				c.Name = cfg.UniqueProfileName(p.Name + " copy")
				cfg.Profiles = append(cfg.Profiles, c)
				a.Touch()
			}},
			{Label: "Delete", LabelCol: colBad, Disabled: len(cfg.Profiles) <= 1, Do: func(a *App) {
				a.Pop()
				confirm(a, "Delete profile", "Delete \""+p.Name+"\" and all its layers?", "Delete", func(a *App) {
					cfg.DeleteProfile(i)
					a.Touch()
				})
			}},
		}
	}
	return m
}

func newProfileMenu(app *App) Screen {
	m := &Menu{Title: "New profile: start from", Popup: true, Width: 440}
	m.Foot = []Hint{{"A", "Choose"}, {"B", "Cancel"}}
	notes := []string{"the 3 layers: camera, movement, mouse", "approximately the stock buttons", "an empty base layer"}
	m.Build = func() []MenuItem {
		var items []MenuItem
		for i, n := range templateNames {
			i, n := i, n
			items = append(items, MenuItem{Label: n, Value: notes[i], Do: func(a *App) {
				a.Pop()
				cfg := a.Cfg
				if len(cfg.Profiles) >= MaxProfiles {
					a.Toast("At most "+itoa(MaxProfiles)+" profiles.", true)
					return
				}
				a.Push(NewTextInput("Name the profile", "", NameMax, nameChars, func(a *App, s string) {
					s = strings.TrimSpace(s)
					if s == "" {
						return
					}
					p := NewProfileFromTemplate(i)
					p.Name = cfg.UniqueProfileName(s)
					cfg.Profiles = append(cfg.Profiles, p)
					a.Touch()
				}))
			}})
		}
		return items
	}
	return m
}

// ------------------------------------------------------- profile settings --

func profileSettings(p *Profile) Screen {
	m := &Menu{Title: "Profile settings", Sub: p.Name}
	m.Foot = []Hint{{"A", "Select"}, {"B", "Back"}, {"Left/Right", "Change"}}
	m.Build = func() []MenuItem {
		acc := "off"
		if p.MouseAccel == 1 {
			acc = "on"
		}
		step := func(v *int, lo, hi, st int) func(a *App, d int) {
			return func(a *App, d int) {
				*v += d * st
				if *v < lo {
					*v = lo
				}
				if *v > hi {
					*v = hi
				}
				a.Touch()
			}
		}
		return []MenuItem{
			{Heading: true, Label: "Mouse mode"},
			{Label: "Cursor speed", Value: itoa(p.MouseSpeed) + " px/s", ValueCol: colText, Adjust: step(&p.MouseSpeed, 20, 3000, 50)},
			{Label: "Cursor acceleration", Value: acc, ValueCol: colText, Do: func(a *App) { p.MouseAccel ^= 1; a.Touch() },
				Adjust: func(a *App, d int) { p.MouseAccel ^= 1; a.Touch() }},
			{Label: "Scroll speed", Value: itoa(p.WheelRate) + " clicks/s", ValueCol: colText, Adjust: step(&p.WheelRate, 1, 30, 1)},
			{Heading: true, Label: "Modifier buttons"},
			{Label: "Buttons you hold for chords", Value: strings.Join(p.Mods, " "), ValueCol: colWarn, Do: func(a *App) { a.Push(modifierMenu(p)) }},
		}
	}
	return m
}

func modifierMenu(p *Profile) Screen {
	m := &Menu{Title: "Modifier buttons", Sub: "hold one, press another: a chord"}
	m.Foot = []Hint{{"A", "Toggle"}, {"B", "Back"}}
	m.Build = func() []MenuItem {
		var items []MenuItem
		for _, b := range Buttons {
			b := b
			v := ""
			if p.HasMod(b) {
				v = "MODIFIER"
			}
			items = append(items, MenuItem{Label: b, Value: v, ValueCol: colWarn, Do: func(a *App) {
				if p.HasMod(b) {
					if len(p.Mods) == 1 {
						a.Toast("Keep at least one modifier button.", true)
						return
					}
					n := 0
					for _, l := range p.Layers {
						for _, c := range l.Chords {
							if c.Mod == b {
								n++
							}
						}
					}
					off := func(a *App) { p.SetMod(b, false); a.Touch() }
					if n > 0 {
						confirm(a, "Remove modifier", itoa(n)+" chord(s) using "+b+" will be deleted.", "Remove", off)
						return
					}
					off(a)
					return
				}
				p.SetMod(b, true)
				a.Touch()
			}})
		}
		return items
	}
	return m
}

// ----------------------------------------------------------------- tester --

// Tester shows which button is held and what the device reports for it, so the
// codes can be checked on a real Miyoo. Press SELECT and START together to leave.
type Tester struct {
	down     [len(Buttons)]bool
	lastCode int
	lastName string
	lastDown bool
	haveLast bool
	exit     bool
}

func (t *Tester) IsRaw() bool { return true }
func (t *Tester) Hints() []Hint {
	return []Hint{{"Select+Start", "Leave"}}
}

func (t *Tester) Key(a *App, e Event) {
	if e.Btn >= 0 {
		t.down[e.Btn] = e.Down
	}
	if e.Repeat {
		return
	}
	t.haveLast, t.lastCode, t.lastDown = true, e.Code, e.Down
	t.lastName = "not a Miyoo button"
	if e.Btn >= 0 {
		t.lastName = Buttons[e.Btn]
	}
	if t.down[bSELECT] && t.down[bSTART] {
		a.Pop()
	}
}

func (t *Tester) Draw(a *App, c *Canvas) {
	drawHeader(c, "Test the buttons", "")
	c.RFrame(Rect{4, 44, 632, 280}, 14, 2, colLine, colPanel)
	for i := range Buttons {
		r := tileRect(i)
		r.Y += 6
		bg, border, fg := colPanel2, colLine, colText
		if t.down[i] {
			bg, border, fg = colAccent, colText, colBG
		}
		c.RFrame(r, 7, 2, border, bg)
		c.TextC(fontBold, r.CX(), r.CY()-8, Buttons[i], fg)
	}
	c.TextC(fontRegular, 316, 140, "Press any button.", colDim)
	panel(c, Rect{4, 330, 632, 106}, "What the device reports")
	if t.haveLast {
		verb := "released"
		if t.lastDown {
			verb = "pressed"
		}
		c.Text(fontBold, 20, 362, t.lastName+" "+verb, colText)
		c.Text(fontRegular, 20, 388, "Linux key code "+itoa(t.lastCode), colDim)
		if t.lastName == "not a Miyoo button" {
			c.Text(fontRegular, 20, 408, "This is not one of the 15 buttons the layers use.", colDim)
		}
	} else {
		c.Text(fontRegular, 20, 366, "Nothing yet. If a button never shows up here, the code table", colDim)
		c.Text(fontRegular, 20, 384, "in the shim does not match your device: please report it.", colDim)
	}
	drawFooter(c, t.Hints())
}
