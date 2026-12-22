// moonlight.conf: "key = value" lines and "#" comments, edited in place so the
// comments and the order of the file survive. The Moonlight launcher scripts
// read the address from the FIRST line (head -n 1), so Set keeps it there.
//
// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"fmt"
	"strconv"
	"strings"
)

type MoonConf struct {
	lines []string
}

func ParseMoonConf(text string) *MoonConf {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.TrimSuffix(text, "\n")
	if text == "" {
		return &MoonConf{}
	}
	return &MoonConf{lines: strings.Split(text, "\n")}
}

func (c *MoonConf) String() string {
	if len(c.lines) == 0 {
		return ""
	}
	return strings.Join(c.lines, "\n") + "\n"
}

// split returns the key and value of an active (not commented) line.
func splitConfLine(line string) (key, val string, ok bool) {
	t := strings.TrimSpace(line)
	if t == "" || strings.HasPrefix(t, "#") {
		return "", "", false
	}
	i := strings.IndexByte(t, '=')
	if i < 0 {
		return "", "", false
	}
	return strings.TrimSpace(t[:i]), strings.TrimSpace(t[i+1:]), true
}

// Get returns the value of the first active line for key.
func (c *MoonConf) Get(key string) (string, bool) {
	for _, l := range c.lines {
		if k, v, ok := splitConfLine(l); ok && k == key {
			return v, true
		}
	}
	return "", false
}

// templateLine finds the last commented example of key, such as
// "#quitappafter = false", or -1.
func (c *MoonConf) templateLine(key string) int {
	found := -1
	for i, l := range c.lines {
		t := strings.TrimSpace(l)
		if !strings.HasPrefix(t, "#") {
			continue
		}
		t = strings.TrimSpace(strings.TrimLeft(t, "#"))
		if j := strings.IndexByte(t, '='); j > 0 && strings.TrimSpace(t[:j]) == key {
			found = i
		}
	}
	return found
}

// Set gives key the value. An existing active line is rewritten in place (extra
// duplicates are dropped); otherwise the line goes under the commented example
// of the key if there is one, or at the end. "address" is always the first line.
func (c *MoonConf) Set(key, value string) {
	line := key + " = " + value
	if key == "address" {
		c.Remove("address")
		c.lines = append([]string{line}, c.lines...)
		return
	}
	first := -1
	var out []string
	for _, l := range c.lines {
		if k, _, ok := splitConfLine(l); ok && k == key {
			if first < 0 {
				first = len(out)
				out = append(out, line)
			}
			continue
		}
		out = append(out, l)
	}
	c.lines = out
	if first >= 0 {
		return
	}
	if t := c.templateLine(key); t >= 0 {
		c.lines = append(c.lines[:t+1], append([]string{line}, c.lines[t+1:]...)...)
		return
	}
	c.lines = append(c.lines, line)
}

// Remove deletes the active lines for key, so Moonlight uses its own default.
func (c *MoonConf) Remove(key string) {
	var out []string
	for _, l := range c.lines {
		if k, _, ok := splitConfLine(l); ok && k == key {
			continue
		}
		out = append(out, l)
	}
	c.lines = out
}

func (c *MoonConf) Int(key string, def int) int {
	v, ok := c.Get(key)
	if !ok {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

func (c *MoonConf) Str(key, def string) string {
	if v, ok := c.Get(key); ok && v != "" {
		return v
	}
	return def
}

// Bool reads true/false (also yes/no, on/off, 1/0).
func (c *MoonConf) Bool(key string, def bool) bool {
	switch strings.ToLower(c.Str(key, "")) {
	case "true", "yes", "on", "1":
		return true
	case "false", "no", "off", "0":
		return false
	}
	return def
}

func (c *MoonConf) SetInt(key string, n int) { c.Set(key, strconv.Itoa(n)) }

func (c *MoonConf) SetBool(key string, b bool) { c.Set(key, fmt.Sprint(b)) }

// What Moonlight Embedded does when the file says nothing.
const (
	defWidth   = 1280
	defHeight  = 720
	defFPS     = 60
	defBitrate = -1 // "depends on resolution and fps"
)
