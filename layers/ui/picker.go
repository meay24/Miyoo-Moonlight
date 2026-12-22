// The binding picker: "what should this button do?" as a few small menus
// (gamepad, stick, mouse, keyboard, layer), the way Steam's configurator
// walks you through an action.
//
// SPDX-License-Identifier: GPL-3.0-or-later
package main

import "strings"

var dirNames = []string{"UP", "DOWN", "LEFT", "RIGHT"}

func openBindingPicker(a *App, p *Profile, layerIdx int, title string, cur Action, done func(Action)) {
	base := a.Depth()
	finish := func(act Action) { a.PopTo(base); done(act) }
	overlay := layerIdx > 0

	m := &Menu{Title: title}
	if cur.Kind != KUnset {
		m.Sub = "now: " + cur.Label()
	}
	m.Build = func() []MenuItem {
		var items []MenuItem
		if overlay {
			items = append(items,
				MenuItem{Label: "Transparent (use the lower layer's binding)", Value: mark(cur.Kind == KUnset),
					Do: func(a *App) { finish(Action{}) }},
				MenuItem{Label: "Disabled (block the lower layer)", Value: mark(cur.Kind == KNone), LabelCol: colNone,
					Do: func(a *App) { finish(Action{Kind: KNone}) }})
		} else {
			items = append(items, MenuItem{Label: "Nothing (not bound)", Value: mark(cur.Kind == KUnset),
				Do: func(a *App) { finish(Action{}) }})
		}
		items = append(items, MenuItem{Heading: true, Label: "Send to the PC"})
		kind := func(k ...Kind) string {
			for _, x := range k {
				if cur.Kind == x {
					return cur.Label()
				}
			}
			return ""
		}
		items = append(items,
			MenuItem{Label: "Gamepad button", Value: kind(KPad), ValueCol: colPad, Do: func(a *App) { a.Push(padMenu(cur, finish)) }},
			MenuItem{Label: "Analog stick", Value: kind(KStick), ValueCol: colStick, Do: func(a *App) { a.Push(stickMenu(cur, finish)) }},
			MenuItem{Label: "Mouse", Value: kind(KMMove, KMBtn, KMWheel), ValueCol: colMouse, Do: func(a *App) { a.Push(mouseMenu(cur, finish)) }},
			MenuItem{Label: "Keyboard key", Value: kind(KKey), ValueCol: colKey, Do: func(a *App) { a.Push(keyMenu(cur, finish)) }},
			MenuItem{Label: "Switch layer", Value: kind(KLayer), ValueCol: colLayer, Do: func(a *App) { a.Push(layerOpMenu(p, cur, finish)) }})
		return items
	}
	m.Foot = []Hint{{"A", "Choose"}, {"B", "Cancel"}}
	// start on the row of the current kind
	m.refresh()
	for i, it := range m.items {
		if it.Value != "" {
			m.Sel = i
			break
		}
	}
	a.Push(m)
}

func selectFirst(m *Menu, f func(MenuItem) bool) {
	m.refresh()
	for i, it := range m.items {
		if !it.Heading && f(it) {
			m.Sel = i
			return
		}
	}
}

func padMenu(cur Action, finish func(Action)) Screen {
	order := []string{"A", "B", "X", "Y", "LB", "RB", "LT", "RT", "BACK", "START", "GUIDE", "LS", "RS", "UP", "DOWN", "LEFT", "RIGHT"}
	m := &Menu{Title: "Gamepad button"}
	m.Build = func() []MenuItem {
		var items []MenuItem
		for _, n := range order {
			n := n
			items = append(items, MenuItem{Label: padLong[n], Value: mark(cur.Kind == KPad && cur.Pad == n),
				Do: func(a *App) { finish(Action{Kind: KPad, Pad: n, Pct: 100}) }})
		}
		return items
	}
	selectFirst(m, func(it MenuItem) bool { return it.Value == "*" })
	return m
}

// strengthItem is the adjustable "Strength" row of the stick and mouse menus.
func strengthItem(pct *int) MenuItem {
	return MenuItem{Label: "Strength", Value: itoa(*pct) + "%", ValueCol: colText,
		Adjust: func(a *App, d int) {
			*pct += 5 * d
			if *pct < 5 {
				*pct = 5
			}
			if *pct > 100 {
				*pct = 100
			}
		}}
}

func stickMenu(cur Action, finish func(Action)) Screen {
	pct := 100
	if cur.Kind == KStick && cur.Pct > 0 {
		pct = cur.Pct
	}
	m := &Menu{Title: "Analog stick", Sub: "Left/Right changes the strength"}
	m.Foot = []Hint{{"A", "Choose"}, {"B", "Back"}, {"Left/Right", "Strength"}}
	m.Build = func() []MenuItem {
		items := []MenuItem{strengthItem(&pct)}
		for _, s := range []string{"L", "R"} {
			name := map[string]string{"L": "Left stick (movement)", "R": "Right stick (camera)"}[s]
			items = append(items, MenuItem{Heading: true, Label: name})
			for _, d := range dirNames {
				s, d := s, d
				items = append(items, MenuItem{Label: "Push " + strings.ToLower(d),
					Value: mark(cur.Kind == KStick && cur.Stick == s && cur.Dir == d),
					Do:    func(a *App) { finish(Action{Kind: KStick, Stick: s, Dir: d, Pct: pct}) }})
			}
		}
		return items
	}
	selectFirst(m, func(it MenuItem) bool { return it.Value == "*" })
	return m
}

func mouseMenu(cur Action, finish func(Action)) Screen {
	pct := 100
	if cur.Kind == KMMove && cur.Pct > 0 {
		pct = cur.Pct
	}
	m := &Menu{Title: "Mouse", Sub: "Left/Right changes the cursor speed"}
	m.Foot = []Hint{{"A", "Choose"}, {"B", "Back"}, {"Left/Right", "Speed"}}
	m.Build = func() []MenuItem {
		items := []MenuItem{strengthItem(&pct)}
		items[0].Label = "Cursor speed"
		items = append(items, MenuItem{Heading: true, Label: "Move the cursor"})
		for _, d := range dirNames {
			d := d
			items = append(items, MenuItem{Label: "Move " + strings.ToLower(d), Value: mark(cur.Kind == KMMove && cur.Dir == d),
				Do: func(a *App) { finish(Action{Kind: KMMove, Dir: d, Pct: pct}) }})
		}
		items = append(items, MenuItem{Heading: true, Label: "Buttons"})
		for _, b := range [][2]string{{"LEFT", "Left click"}, {"RIGHT", "Right click"}, {"MIDDLE", "Middle click"},
			{"X1", "Side button: back (M4)"}, {"X2", "Side button: forward (M5)"}} {
			b := b
			items = append(items, MenuItem{Label: b[1], Value: mark(cur.Kind == KMBtn && cur.MBtn == b[0]),
				Do: func(a *App) { finish(Action{Kind: KMBtn, MBtn: b[0], Pct: 100}) }})
		}
		items = append(items, MenuItem{Heading: true, Label: "Scroll wheel"})
		for _, d := range []string{"UP", "DOWN"} {
			d := d
			items = append(items, MenuItem{Label: "Scroll " + strings.ToLower(d), Value: mark(cur.Kind == KMWheel && cur.Dir == d),
				Do: func(a *App) { finish(Action{Kind: KMWheel, Dir: d, Pct: 100}) }})
		}
		return items
	}
	selectFirst(m, func(it MenuItem) bool { return it.Value == "*" })
	return m
}

func keyMenu(cur Action, finish func(Action)) Screen {
	key, mods := "", 0
	if cur.Kind == KKey {
		key, mods = cur.Key, cur.Mods
	}
	m := &Menu{Title: "Keyboard key"}
	m.Foot = []Hint{{"A", "Choose"}, {"B", "Back"}, {"Left/Right", "Toggle"}}
	toggle := func(bit int) MenuItem {
		name := map[int]string{ModCtrl: "Ctrl", ModShift: "Shift", ModAlt: "Alt", ModWin: "Windows key"}[bit]
		flip := func(a *App, d int) { mods ^= bit }
		v := "off"
		if mods&bit != 0 {
			v = "ON"
		}
		return MenuItem{Label: "Hold " + name, Value: v, ValueCol: colText, Do: func(a *App) { flip(a, 0) }, Adjust: flip}
	}
	m.Build = func() []MenuItem {
		label := "(choose a key)"
		if key != "" {
			label = keyLabel(key)
		}
		m.Sub = ""
		if key != "" {
			m.Sub = Action{Kind: KKey, Key: key, Mods: mods}.Describe()
		}
		return []MenuItem{
			{Label: "Key", Value: label, ValueCol: colKey, Do: func(a *App) {
				a.Push(keyCategoryMenu(func(k string) { key = k; m.Sel = 6 })) // on to "Use this key"
			}},
			toggle(ModCtrl), toggle(ModShift), toggle(ModAlt), toggle(ModWin),
			{Heading: true, Label: "Done"},
			{Label: "Use this key", Disabled: key == "", Do: func(a *App) { finish(Action{Kind: KKey, Key: key, Mods: mods, Pct: 100}) }},
		}
	}
	return m
}

func keyCategoryMenu(pick func(string)) Screen {
	m := &Menu{Title: "Choose a key"}
	m.Build = func() []MenuItem {
		var items []MenuItem
		for _, c := range keyCategories() {
			c := c
			items = append(items, MenuItem{Label: c, Value: itoa(len(keysIn(c))), Do: func(a *App) { a.Push(keyListMenu(c, pick)) }})
		}
		return items
	}
	return m
}

func keyListMenu(cat string, pick func(string)) Screen {
	m := &Menu{Title: cat}
	m.Build = func() []MenuItem {
		var items []MenuItem
		for _, k := range keysIn(cat) {
			k := k
			items = append(items, MenuItem{Label: k.Label, Do: func(a *App) {
				pick(k.Name)
				a.Pop() // this list
				a.Pop() // the categories
			}})
		}
		return items
	}
	return m
}

func layerOpMenu(p *Profile, cur Action, finish func(Action)) Screen {
	type op struct{ code, label string }
	ops := []op{
		{"TOGGLE", "Toggle: press to switch on, press again to switch off"},
		{"HOLD", "Hold: on only while the button is held"},
		{"ON", "Switch on"},
		{"OFF", "Switch off"},
		{"ONLY", "Only this one: switch every other layer off"},
		{"RESET", "Back to the base layer (switch all off)"},
	}
	m := &Menu{Title: "Switch layer", Sub: "what should this button do to a layer?"}
	m.Build = func() []MenuItem {
		var items []MenuItem
		for _, o := range ops {
			o := o
			items = append(items, MenuItem{Label: o.label, Value: mark(cur.Kind == KLayer && cur.Op == o.code), Do: func(a *App) {
				if o.code == "RESET" {
					finish(Action{Kind: KLayer, Op: "RESET", Pct: 100})
					return
				}
				a.Push(layerTargetMenu(p, o.code, cur, finish))
			}})
		}
		return items
	}
	selectFirst(m, func(it MenuItem) bool { return it.Value == "*" })
	return m
}

func layerTargetMenu(p *Profile, op string, cur Action, finish func(Action)) Screen {
	m := &Menu{Title: "Which layer?"}
	m.Build = func() []MenuItem {
		var items []MenuItem
		for _, l := range p.Layers[1:] {
			name := l.Name
			items = append(items, MenuItem{Label: name, Value: mark(cur.Kind == KLayer && asciiEq(cur.Layer, name)),
				Do: func(a *App) { finish(Action{Kind: KLayer, Op: op, Layer: name, Pct: 100}) }})
		}
		items = append(items, MenuItem{Label: "+ New layer...", LabelCol: colAccent, Do: func(a *App) {
			if len(p.Layers) >= MaxLayers {
				a.Toast("A profile can hold at most "+itoa(MaxLayers)+" layers.", true)
				return
			}
			a.Push(NewTextInput("Name the new layer", "", NameMax, nameChars, func(a *App, s string) {
				s = strings.TrimSpace(s)
				if s == "" {
					return
				}
				l, err := p.AddLayer(s)
				if err != nil {
					a.Toast(err.Error(), true)
					return
				}
				a.Touch()
				finish(Action{Kind: KLayer, Op: op, Layer: l.Name, Pct: 100})
			}))
		}})
		return items
	}
	selectFirst(m, func(it MenuItem) bool { return it.Value == "*" })
	return m
}
