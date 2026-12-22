// moonlight-ui: the on-screen menus of the Moonlight app for the Miyoo Mini Plus
// (pairing, choosing what to stream, video settings, button layers).
//
//	moonlight-ui -dir /mnt/SDCARD/App/moonlight
//	                                   the whole app, on the Miyoo's screen. If you
//	                                   choose "Start streaming" it writes "stream"
//	                                   to -cmdfile and exits; launch.sh does the rest
//	moonlight-ui -config layers.cfg    only the button-layers editor (no -dir)
//	moonlight-ui -dir D -png OUT -keys a,down,b [-fake]
//	                                   headless: press the buttons, write a
//	                                   screenshot after each one into OUT
//	moonlight-ui -print-defaults       print the starting layers.cfg and exit
//
// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

const defaultConfigPath = "/mnt/SDCARD/App/moonlight/config/layers.cfg"

// loadConfig reads path. A missing file gives the defaults; a broken one gives
// the defaults too, and the error so the user can be told.
func loadConfig(path string) (cfg *Config, fresh bool, loadErr error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return DefaultConfig(), true, nil
	}
	if err != nil {
		return DefaultConfig(), true, err
	}
	cfg, err = Parse(string(data))
	if err != nil {
		return DefaultConfig(), true, err
	}
	return cfg, false, nil
}

// buildApp is the layers editor on its own.
func buildApp(path string) *App {
	cfg, fresh, err := loadConfig(path)
	a := NewApp(cfg, path)
	a.Dirty = fresh
	a.Push(NewHome(a))
	switch {
	case err != nil:
		notice(a, "Could not read layers.cfg", err.Error()+"  The defaults are shown instead; saving keeps the old file as layers.cfg.bak.")
	case fresh:
		a.Toast("No layers.cfg yet: showing the defaults. Press Start to save.", false)
	}
	return a
}

// buildMoonApp is the whole Moonlight app. layersPath is the layers.cfg the
// button-layers page edits; page is "main" or "layers" (open that page first).
func buildMoonApp(mo *Moon, layersPath, page string) *App {
	cfg, _, err := loadConfig(layersPath)
	a := NewApp(cfg, layersPath)
	a.M = mo
	a.CfgErr = err
	if page == "layers" {
		openLayers(a) // leaving it leaves the app
	} else {
		a.Push(NewMain(a))
	}
	if mo.LoadErr != nil {
		notice(a, "Could not read moonlight.conf", mo.LoadErr.Error()+"  The standard settings are shown instead.")
	}
	return a
}

// settle gives background work (a pairing, the app list) a moment to report,
// so a headless run shows its result.
func settle(a *App) {
	if len(a.stack) == 0 {
		return
	}
	if _, ok := a.stack[len(a.stack)-1].(Ticker); !ok {
		return
	}
	for i := 0; i < 60; i++ {
		a.Tick()
		time.Sleep(5 * time.Millisecond)
	}
}

func main() {
	dir := flag.String("dir", "", "the Moonlight app folder (App/moonlight); without it only the button-layers editor runs")
	cfgPath := flag.String("config", "", "path of layers.cfg (default: <dir>/config/layers.cfg, or the Miyoo's own without -dir)")
	cmdFile := flag.String("cmdfile", "/tmp/mlui_cmd", "where to write \"stream\" when the user starts streaming")
	page := flag.String("screen", "main", "with -dir: the page to open first, main or layers")
	fake := flag.Bool("fake", false, "talk to a pretend PC with three apps instead of Moonlight (screenshots, testing)")
	pngDir := flag.String("png", "", "write screenshots here instead of using the screen (testing)")
	keys := flag.String("keys", "", "with -png: buttons to press, e.g. a,down,start")
	rotate := flag.Int("rotate", 180, "screen rotation: 180 for the Mini Plus panel (mounted upside down), 0 if the picture is upside down")
	printDefaults := flag.Bool("print-defaults", false, "print the default layers.cfg to standard output and exit")
	flag.Parse()

	if *printDefaults {
		fmt.Print(DefaultConfig().Serialize())
		return
	}

	var app *App
	if *dir == "" {
		path := *cfgPath
		if path == "" {
			path = defaultConfigPath
		}
		app = buildApp(path)
	} else {
		var r Runner = NewExecRunner(*dir)
		if *fake {
			r = DemoRunner()
		}
		mo := NewMoon(*dir, r)
		mo.CmdFile = *cmdFile
		path := *cfgPath
		if path == "" {
			path = filepath.Join(*dir, "config", "layers.cfg")
		}
		app = buildMoonApp(mo, path, *page)
	}
	canvas := NewCanvas()

	if *pngDir != "" {
		be, err := NewPNGBackend(*pngDir)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		app.Draw(canvas)
		be.Present(canvas)
		evs, err := ParseKeys(*keys)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		for _, e := range evs {
			app.Handle(e)
			if e.Down {
				if !app.Quit {
					settle(app)
				}
				app.Draw(canvas)
				be.Present(canvas)
			}
			if app.Quit {
				break
			}
		}
		return
	}

	be, err := OpenFB(*rotate == 180)
	if err != nil {
		fmt.Fprintln(os.Stderr, "moonlight-ui: cannot open the screen:", err)
		os.Exit(1)
	}
	defer be.Close()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT)

	app.Draw(canvas)
	be.Present(canvas)
	for !app.Quit {
		select {
		case e, ok := <-be.Events():
			if !ok {
				return
			}
			app.Handle(e)
			for drained := false; !drained && !app.Quit; { // handle what else is queued before redrawing
				select {
				case e, ok := <-be.Events():
					if !ok {
						return
					}
					app.Handle(e)
				default:
					drained = true
				}
			}
		case <-sig:
			return
		case <-time.After(250 * time.Millisecond):
		}
		app.Tick()
		if app.NeedsRedraw() {
			app.Draw(canvas)
			be.Present(canvas)
		}
	}
}
