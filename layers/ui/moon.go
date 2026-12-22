// The Moonlight side of the app: where its files are, moonlight.conf on disk,
// and whether this device is paired. The screens read and write through this.
//
// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// shippedConf is used only if moonlight.conf has gone missing: the settings the
// app ships with (640x480, 60 fps, 5 Mbps, automatic codec, LAN streaming).
const shippedConf = `## Video streaming configuration
width = 640
height = 480
fps = 60

## Bitrate depends by default on resolution and fps
## Set to -1 to enable default
bitrate = 5000

## Select video codec (auto/h264/h265)
codec = auto

## Default started application on host
app = Desktop

## Enable QOS settings to optimize for internet or local network
## yes - optimize for WAN streaming
## no - optimize for LAN streaming
## auto (default) - decide automatically based on target IP address
remote = no
`

// Moon is the Moonlight app folder (App/moonlight on the SD card).
type Moon struct {
	Dir     string // the app folder
	Runner  Runner // talks to the PC
	Conf    *MoonConf
	CmdFile string // where "stream" is written when the user wants to start
	LoadErr error  // moonlight.conf could not be read (the defaults are shown instead)
}

func NewMoon(dir string, r Runner) *Moon {
	m := &Moon{Dir: dir, Runner: r, CmdFile: "/tmp/mlui_cmd"}
	m.Load()
	return m
}

func (m *Moon) ConfPath() string     { return filepath.Join(m.Dir, "config", "moonlight.conf") }
func (m *Moon) pairdonePath() string { return filepath.Join(m.Dir, "config", "pairdone") }

// Load reads moonlight.conf. A missing file starts from the shipped settings.
func (m *Moon) Load() {
	data, err := os.ReadFile(m.ConfPath())
	switch {
	case errors.Is(err, os.ErrNotExist):
		m.Conf = ParseMoonConf(shippedConf)
	case err != nil:
		m.Conf = ParseMoonConf(shippedConf)
		m.LoadErr = err
	default:
		m.Conf = ParseMoonConf(string(data))
	}
}

// Save writes moonlight.conf atomically. The first save keeps the old file as
// moonlight.conf.bak, once.
func (m *Moon) Save() error {
	p := m.ConfPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	if _, err := os.Stat(p + ".bak"); err != nil {
		if old, err := os.ReadFile(p); err == nil {
			_ = os.WriteFile(p+".bak", old, 0o644)
		}
	}
	return writeFileAtomic(p, []byte(m.Conf.String()))
}

func writeFileAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

func (m *Moon) Address() string { return m.Conf.Str("address", "") }
func (m *Moon) AppName() string { return m.Conf.Str("app", "Desktop") }

// Paired is what the old scripts called "pairdone": a file that says pairing
// worked. The certificates themselves are in the app's .cache folder.
func (m *Moon) Paired() bool { return fileExists(m.pairdonePath()) }

func (m *Moon) SetPaired(on bool) error {
	if !on {
		err := os.Remove(m.pairdonePath())
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if err := os.MkdirAll(filepath.Dir(m.pairdonePath()), 0o755); err != nil {
		return err
	}
	return os.WriteFile(m.pairdonePath(), nil, 0o644)
}

// SetAddress changes the PC. A pairing belongs to one PC, so the old one is
// forgotten (the next pairing starts clean anyway).
func (m *Moon) SetAddress(addr string) error {
	addr = strings.TrimSpace(addr)
	if addr == m.Address() {
		return nil
	}
	if addr == "" {
		m.Conf.Remove("address")
	} else {
		m.Conf.Set("address", addr)
	}
	if err := m.SetPaired(false); err != nil {
		return err
	}
	return m.Save()
}

// ForgetPairing is what unpairing does on this side.
func (m *Moon) ForgetPairing() error {
	_ = os.RemoveAll(filepath.Join(m.Dir, ".cache"))
	_ = os.Remove("/tmp/launch")
	return m.SetPaired(false)
}

// RequestStream asks the launcher to start streaming once the UI has closed.
func (m *Moon) RequestStream() error {
	return os.WriteFile(m.CmdFile, []byte("stream\n"), 0o644)
}

// hostChars: what an address can be made of (IPv4, or a host name).
func hostChars(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '_'
}

// validAddress is a loose check: something Moonlight could try to connect to.
func validAddress(s string) bool {
	if s == "" || len(s) > 60 || strings.HasPrefix(s, "-") || strings.HasPrefix(s, ".") {
		return false
	}
	for _, r := range s {
		if !hostChars(r) {
			return false
		}
	}
	return true
}
