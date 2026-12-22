// The screens of the Moonlight app: main menu, the PC and pairing, the app
// list, video settings, and the two little screens that wait for the PC.
//
// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"fmt"
	"strings"
	"time"
)

const hostHint = "Check the address, that the PC is on, and that Apollo or Sunshine is running."

// ------------------------------------------------------------------ waiting --

type busyResult struct {
	v   any
	err error
}

// Busy runs work in the background and shows a spinner until it is done; then
// the screen closes itself and calls done. B gives up waiting.
type Busy struct {
	Title, Msg string
	res        chan busyResult
	done       func(a *App, v any, err error)
	cancelled  bool
	start      time.Time
}

func NewBusy(a *App, title, msg string, work func() (any, error), done func(*App, any, error)) *Busy {
	b := &Busy{Title: title, Msg: msg, res: make(chan busyResult, 1), done: done, start: a.Now()}
	go func() {
		v, err := work()
		b.res <- busyResult{v, err}
	}()
	return b
}

func (b *Busy) Hints() []Hint { return []Hint{{"B", "Cancel"}} }

func (b *Busy) Key(a *App, e Event) {
	if e.Btn == bB {
		b.cancelled = true
		a.Pop()
	}
}

func (b *Busy) Tick(a *App) {
	a.redraw = true // the spinner moves
	select {
	case r := <-b.res:
		if len(a.stack) > 0 && a.stack[len(a.stack)-1] == Screen(b) {
			a.Pop()
			b.done(a, r.v, r.err)
		}
	default:
	}
}

// spinner draws eight dots with one lit, going round.
func spinner(c *Canvas, cx, cy int, t time.Duration) {
	lit := int(t/(120*time.Millisecond)) % 8
	dx := []int{0, 20, 28, 20, 0, -20, -28, -20}
	dy := []int{-28, -20, 0, 20, 28, 20, 0, -20}
	for i := range dx {
		col := colLine
		switch (lit - i + 8) % 8 {
		case 0:
			col = colAccent
		case 1, 2:
			col = colSel
		}
		c.Disc(cx+dx[i], cy+dy[i], 5, col)
	}
}

func (b *Busy) Draw(a *App, c *Canvas) {
	drawHeader(c, b.Title, "")
	spinner(c, 320, 190, a.Now().Sub(b.start))
	c.TextC(fontRegular, 320, 250, b.Msg, colText)
	drawFooter(c, b.Hints())
}

// Splash is the last picture before Moonlight takes the screen.
type Splash struct{ Title, Msg, Note string }

func (s *Splash) Hints() []Hint       { return nil }
func (s *Splash) Key(a *App, e Event) {}
func (s *Splash) Draw(a *App, c *Canvas) {
	drawHeader(c, "Moonlight", "")
	c.TextC(fontBold, 320, 180, s.Title, colAccent)
	c.TextC(fontRegular, 320, 214, fontRegular.Fit(s.Msg, 600), colText)
	if s.Note != "" {
		c.TextC(fontRegular, 320, 270, s.Note, colDim)
	}
}

// ------------------------------------------------------------- main menu --

func videoSummary(c *MoonConf) string {
	br := "auto"
	if b := c.Int("bitrate", defBitrate); b > 0 {
		br = fmt.Sprintf("%.1f Mbps", float64(b)/1000)
	}
	return fmt.Sprintf("%dx%d  %d fps  %s", c.Int("width", defWidth), c.Int("height", defHeight), c.Int("fps", defFPS), br)
}

// NewMain is the page the app opens on.
func NewMain(a *App) *Menu {
	m := &Menu{Title: "Moonlight", Sub: "game streaming"}
	m.Foot = []Hint{{"A", "Select"}, {"B", "Exit"}}
	m.OnBack = func(a *App) { a.Quit = true }
	m.Build = func() []MenuItem {
		mo := a.M
		addr, paired := mo.Address(), mo.Paired()

		startVal, startCol := mo.AppName(), colGood
		if addr == "" {
			startVal, startCol = "enter the PC address first", colWarn
		} else if !paired {
			startVal, startCol = "pair with the PC first", colWarn
		}
		addrVal, addrCol := addr, colText
		if addr == "" {
			addrVal, addrCol = "not set", colWarn
		}
		pairLabel, pairVal, pairCol := "Pair with this PC", "not paired", colWarn
		if paired {
			pairLabel, pairVal, pairCol = "Pair again", "paired", colGood
		}
		layers, layersCol := "off", colDim
		switch {
		case a.CfgErr != nil:
			layers, layersCol = "layers.cfg has errors", colBad
		case a.Cfg.Enabled:
			layers, layersCol = "on: "+a.Cfg.ActiveProfile().Name, colGood
		}

		items := []MenuItem{
			{Heading: true, Label: "Stream"},
			{Label: "Start streaming", Value: startVal, ValueCol: startCol, Do: startStreaming},
			{Label: "Choose another app", Value: mo.AppName(), ValueCol: colText, Do: chooseApp},
			{Heading: true, Label: "Your PC"},
			{Label: "PC address", Value: addrVal, ValueCol: addrCol, Do: editAddress},
			{Label: pairLabel, Value: pairVal, ValueCol: pairCol, Do: startPairing},
		}
		if paired {
			items = append(items, MenuItem{Label: "Unpair", LabelCol: colBad, Do: unpairFlow})
		}
		items = append(items,
			MenuItem{Heading: true, Label: "Settings"},
			MenuItem{Label: "Video", Value: videoSummary(mo.Conf), ValueCol: colText, Do: func(a *App) { a.Push(NewVideoSettings(a)) }},
			MenuItem{Label: "Button layers", Value: layers, ValueCol: layersCol, Do: openLayers},
			MenuItem{Label: "Exit", Do: func(a *App) { a.Quit = true }})
		return items
	}
	// the cursor starts on the next thing to do
	m.refresh()
	want := "Start streaming"
	switch {
	case a.M.Address() == "":
		want = "PC address"
	case !a.M.Paired():
		want = "Pair with this PC"
	}
	for i, it := range m.items {
		if it.Label == want {
			m.Sel = i
		}
	}
	return m
}

func openLayers(a *App) {
	a.Push(NewHome(a))
	if a.CfgErr != nil {
		notice(a, "Could not read layers.cfg", a.CfgErr.Error()+"  The defaults are shown instead; saving keeps the old file as layers.cfg.bak.")
		a.CfgErr = nil
	}
}

func startStreaming(a *App) {
	mo := a.M
	switch {
	case mo.Address() == "":
		notice(a, "No PC yet", "Enter the address of your PC first (PC address).")
	case !mo.Paired():
		notice(a, "Not paired yet", "Pair with the PC first. You only have to do this once.")
	default:
		if err := mo.RequestStream(); err != nil {
			notice(a, "Could not start", err.Error())
			return
		}
		a.Stream = true
		a.Push(&Splash{Title: "Starting " + mo.AppName(), Msg: "on " + mo.Address(), Note: "To leave the stream, hold MENU and press SELECT."})
		a.Quit = true
	}
}

// saveConf writes moonlight.conf and says so on screen if it cannot.
func saveConf(a *App) bool {
	if err := a.M.Save(); err != nil {
		a.Toast("Could not save: "+err.Error(), true)
		return false
	}
	return true
}

// -------------------------------------------------------------- the PC --

func editAddress(a *App) {
	t := NewTextInput("PC address (IP or name)", a.M.Address(), 60, hostChars, func(a *App, s string) {
		s = strings.ToLower(strings.TrimSpace(s))
		if s == a.M.Address() {
			return
		}
		if s != "" && !validAddress(s) {
			a.Toast("That is not an address.", true)
			return
		}
		wasPaired := a.M.Paired()
		if err := a.M.SetAddress(s); err != nil {
			a.Toast("Could not save: "+err.Error(), true)
			return
		}
		switch {
		case s == "":
			a.Toast("Address removed.", false)
		case wasPaired:
			a.Toast("New PC: pair with it before streaming.", false)
		default:
			a.Toast("Saved.", false)
		}
	})
	t.Upper = false
	t.YRune = '.'
	t.row = 0 // an address is mostly digits
	t.Hint = "numbers and dots, e.g. 192.168.1.20 (Y types a dot)"
	a.Push(t)
}

func unpairFlow(a *App) {
	addr := a.M.Address()
	confirm(a, "Unpair", "Forget the pairing with "+addr+"? You will need a new PIN to stream again.", "Unpair", func(a *App) {
		a.Push(NewBusy(a, "Unpairing", "Telling "+addr+"...", func() (any, error) {
			return nil, a.M.Runner.Unpair(addr)
		}, func(a *App, _ any, err error) {
			// this side is forgotten even if the PC could not be reached
			if ferr := a.M.ForgetPairing(); ferr != nil {
				notice(a, "Could not unpair", ferr.Error())
				return
			}
			if err != nil {
				notice(a, "Unpaired on this device", "The PC could not be told: "+err.Error()+"  You can remove the device in the Apollo or Sunshine web page.")
				return
			}
			a.Toast("Unpaired.", false)
		}))
	})
}

// PairScreen shows the PIN to type on the PC and waits for the answer.
type PairScreen struct {
	addr  string
	job   PairJob
	pin   string
	start time.Time
}

func startPairing(a *App) {
	addr := a.M.Address()
	if addr == "" {
		notice(a, "No PC yet", "Enter the address of your PC first (PC address).")
		return
	}
	job, err := a.M.Runner.StartPair(addr)
	if err != nil {
		notice(a, "Could not start pairing", err.Error())
		return
	}
	a.Push(&PairScreen{addr: addr, job: job, start: a.Now()})
}

func (p *PairScreen) Hints() []Hint { return []Hint{{"B", "Cancel"}} }

func (p *PairScreen) Key(a *App, e Event) {
	if e.Btn == bB {
		p.job.Cancel()
		a.Pop()
		a.Toast("Pairing cancelled.", false)
	}
}

// pairAdvice turns what Moonlight said into what to do about it.
func pairAdvice(reason string) string {
	l := strings.ToLower(reason)
	switch {
	case strings.Contains(l, "incorrect pin"):
		return "The PIN was not accepted. Start again and type the new PIN exactly."
	case strings.Contains(l, "already pairing"):
		return "The PC is busy with another pairing. Wait a minute (or restart Apollo or Sunshine) and try again."
	case strings.Contains(l, "no response"), strings.Contains(l, "timed out"), strings.Contains(l, "connect"), strings.Contains(l, "could not"):
		return hostHint
	case strings.Contains(l, "cancel"):
		return ""
	}
	return "Try again. " + hostHint
}

func (p *PairScreen) Tick(a *App) {
	a.redraw = true // the clock moves
	st := p.job.Poll()
	if st.PIN != "" {
		p.pin = st.PIN
	}
	if !st.Done {
		return
	}
	if len(a.stack) == 0 || a.stack[len(a.stack)-1] != Screen(p) {
		return
	}
	a.Pop()
	if !st.OK {
		msg := st.Err
		if adv := pairAdvice(st.Err); adv != "" {
			msg += "  " + adv
		}
		notice(a, "Pairing failed", msg)
		return
	}
	if err := a.M.SetPaired(true); err != nil {
		notice(a, "Paired, but not saved", err.Error())
		return
	}
	a.Toast("Paired with "+p.addr+".", false)
}

func (p *PairScreen) Draw(a *App, c *Canvas) {
	drawHeader(c, "Pair with your PC", p.addr)
	elapsed := a.Now().Sub(p.start)
	if p.pin == "" {
		spinner(c, 320, 170, elapsed)
		c.TextC(fontRegular, 320, 230, "Contacting "+p.addr+"...", colText)
		c.TextC(fontRegular, 320, 256, hostHint, colDim)
		drawFooter(c, p.Hints())
		return
	}
	box := Rect{120, 50, 400, 120}
	c.RFrame(box, 12, 2, colAccent, colPanel)
	c.TextC(fontRegular, 320, 60, "Your PIN", colDim)
	const scale = 6
	c.TextScaled(fontBold, 320-fontBold.WidthScaled(p.pin, scale)/2, 68, p.pin, colText, scale)
	lines := []string{
		"1. On the PC, open the Apollo or Sunshine web page",
		"    (https://localhost:47990) and go to the PIN tab.",
		"2. Type the PIN above, give this device any name, and send.",
	}
	y := 184
	for _, l := range lines {
		c.Text(fontRegular, 40, y, l, colText)
		y += 24
	}
	secs := int(elapsed / time.Second)
	c.TextC(fontRegular, 320, 292, fmt.Sprintf("Waiting for the PC...  %d:%02d", secs/60, secs%60), colDim)
	spinner(c, 320, 360, elapsed)
	drawFooter(c, p.Hints())
}

// -------------------------------------------------------------- app list --

const listHint = "Check that the PC is on, Apollo or Sunshine is running, and that you are paired."

func chooseApp(a *App) {
	mo := a.M
	addr := mo.Address()
	switch {
	case addr == "":
		notice(a, "No PC yet", "Enter the address of your PC first (PC address).")
		return
	case !mo.Paired():
		notice(a, "Not paired yet", "Pair with the PC first. You only have to do this once.")
		return
	}
	a.Push(NewBusy(a, "Getting the app list", "Asking "+addr+"...", func() (any, error) {
		return mo.Runner.List(addr)
	}, func(a *App, v any, err error) {
		if err != nil {
			notice(a, "Could not get the app list", err.Error()+"  "+listHint)
			return
		}
		apps, _ := v.([]string)
		a.Push(appMenu(a, apps))
	}))
}

func appMenu(a *App, apps []string) *Menu {
	m := &Menu{Title: "Choose the app to stream", Sub: a.M.Address()}
	m.Foot = []Hint{{"A", "Choose"}, {"B", "Back"}}
	cur := a.M.AppName()
	m.Build = func() []MenuItem {
		var items []MenuItem
		for _, name := range apps {
			name := name
			it := MenuItem{Label: name, Do: func(a *App) {
				a.M.Conf.Set("app", name)
				if saveConf(a) {
					a.Pop()
					a.Toast("Will stream "+name+".", false)
				}
			}}
			if name == cur {
				it.Value, it.ValueCol = "IN USE", colGood
			}
			items = append(items, it)
		}
		return items
	}
	for i, n := range apps {
		if n == cur {
			m.Sel = i
		}
	}
	return m
}

// -------------------------------------------------------- video settings --

type resPreset struct{ W, H int }

// presets, smallest picture first. The Mini Plus screen is 640x480.
var resPresets = []resPreset{{320, 240}, {480, 360}, {640, 360}, {640, 480}, {854, 480}, {800, 600}, {1024, 768}, {1280, 720}}

func (r resPreset) pixels() int { return r.W * r.H }

// stepRes moves to the next bigger (d>0) or smaller (d<0) preset than w x h,
// which need not be a preset itself.
func stepRes(w, h, d int) (int, int) {
	cur := w * h
	if d > 0 {
		for _, p := range resPresets {
			if p.pixels() > cur {
				return p.W, p.H
			}
		}
	} else {
		for i := len(resPresets) - 1; i >= 0; i-- {
			if resPresets[i].pixels() < cur {
				return resPresets[i].W, resPresets[i].H
			}
		}
	}
	return w, h
}

// stepBitrate moves the bitrate (kbit/s) one notch; below the lowest it is "automatic" (-1).
func stepBitrate(cur, d int) int {
	if cur <= 0 {
		if d > 0 {
			return 5000
		}
		return -1
	}
	step := 2500
	switch {
	case d > 0 && cur < 10000, d < 0 && cur <= 10000:
		step = 500
	case d > 0 && cur < 20000, d < 0 && cur <= 20000:
		step = 1000
	}
	n := cur + d*step
	switch {
	case n < 500:
		return -1
	case n > 50000:
		return 50000
	}
	return n
}

func cycle(list []string, cur string, d int) string {
	for i, s := range list {
		if s == cur {
			return list[((i+d)%len(list)+len(list))%len(list)]
		}
	}
	return list[0]
}

var (
	codecs  = []string{"auto", "h264", "h265"}
	remotes = []string{"no", "yes", "auto"}
	remoteN = map[string]string{"no": "Local network", "yes": "Internet", "auto": "Automatic"}
)

func NewVideoSettings(a *App) *Menu {
	m := &Menu{Title: "Video", Sub: "applies the next time you stream"}
	m.Foot = []Hint{{"Left/Right", "Change"}, {"B", "Back"}}
	m.Build = func() []MenuItem {
		c := a.M.Conf
		w, h := c.Int("width", defWidth), c.Int("height", defHeight)
		fps := c.Int("fps", defFPS)
		br := c.Int("bitrate", defBitrate)
		brText := "automatic"
		if br > 0 {
			brText = fmt.Sprintf("%.1f Mbps", float64(br)/1000)
		}
		codec := c.Str("codec", "auto")
		remote := c.Str("remote", "auto")
		quit := c.Bool("quitappafter", false)

		resAdj := func(a *App, d int) {
			nw, nh := stepRes(w, h, d)
			c.SetInt("width", nw)
			c.SetInt("height", nh)
			saveConf(a)
		}
		fpsAdj := func(a *App, d int) {
			if d > 0 {
				c.SetInt("fps", 60)
			} else {
				c.SetInt("fps", 30)
			}
			saveConf(a)
		}
		brAdj := func(a *App, d int) { c.SetInt("bitrate", stepBitrate(br, d)); saveConf(a) }
		codecAdj := func(a *App, d int) { c.Set("codec", cycle(codecs, codec, d)); saveConf(a) }
		remoteAdj := func(a *App, d int) { c.Set("remote", cycle(remotes, remote, d)); saveConf(a) }
		quitAdj := func(a *App, d int) { c.SetBool("quitappafter", !quit); saveConf(a) }
		remoteName := remoteN[remote]
		if remoteName == "" {
			remoteName = remote
		}
		onoff := func(b bool) (string, Color) {
			if b {
				return "ON", colGood
			}
			return "off", colDim
		}
		qv, qc := onoff(quit)
		tog := func(f func(*App, int)) func(*App) { return func(a *App) { f(a, 1) } }

		return []MenuItem{
			{Heading: true, Label: "Picture"},
			{Label: "Resolution", Value: fmt.Sprintf("%dx%d", w, h), ValueCol: colText, Adjust: resAdj, Do: tog(resAdj)},
			{Label: "Frame rate", Value: fmt.Sprintf("%d fps", fps), ValueCol: colText, Adjust: fpsAdj, Do: tog(func(a *App, d int) {
				if fps == 60 {
					fpsAdj(a, -1)
				} else {
					fpsAdj(a, 1)
				}
			})},
			{Label: "Bitrate", Value: brText, ValueCol: colText, Adjust: brAdj, Do: tog(brAdj)},
			{Label: "Video codec", Value: codec, ValueCol: colText, Adjust: codecAdj, Do: tog(codecAdj)},
			{Heading: true, Label: "Connection"},
			{Label: "Network", Value: remoteName, ValueCol: colText, Adjust: remoteAdj, Do: tog(remoteAdj)},
			{Label: "Close the game on the PC when I quit", Value: qv, ValueCol: qc, Adjust: quitAdj, Do: tog(quitAdj)},
			{Heading: true, Label: "Reset"},
			{Label: "Back to the recommended settings", Value: "640x480  60 fps  5.0 Mbps", Do: func(a *App) {
				confirm(a, "Reset video settings", "Set 640x480, 60 fps, 5 Mbps, automatic codec and local network?", "Reset", func(a *App) {
					c.SetInt("width", 640)
					c.SetInt("height", 480)
					c.SetInt("fps", 60)
					c.SetInt("bitrate", 5000)
					c.Set("codec", "auto")
					c.Set("remote", "no")
					if saveConf(a) {
						a.Toast("Reset.", false)
					}
				})
			}},
		}
	}
	return m
}
