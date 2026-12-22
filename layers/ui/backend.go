// Backends: the Miyoo's framebuffer + buttons, and a headless one that writes
// PNG screenshots (for tests and for checking screens on a computer).
//
// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

// Backend shows frames and delivers button events.
type Backend interface {
	Present(c *Canvas)
	Events() <-chan Event
	Close()
}

// ---------------------------------------------------------- the Miyoo itself --

const (
	fbioGetVScreenInfo = 0x4600
	fbioPanDisplay     = 0x4606
	fbioWaitForVsync   = 0x40044620
)

type fbVarScreenInfo struct {
	Xres, Yres               uint32
	XresVirtual, YresVirtual uint32
	Xoffset, Yoffset         uint32
	BitsPerPixel, Grayscale  uint32
	Rest                     [32]uint32 // bitfields, timings, reserved
}

func ioctl(f *os.File, req uintptr, arg unsafe.Pointer) error {
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), req, uintptr(arg))
	if e != 0 {
		return e
	}
	return nil
}

// FBBackend draws to /dev/fb0 (BGRA, 640x480, several pages flipped by
// panning) and reads /dev/input/event0.
type FBBackend struct {
	f      *os.File
	mem    []byte
	vinfo  fbVarScreenInfo
	origY  uint32
	page   int
	pages  int
	rotate bool
	shadow [][]uint32
	events chan Event
	noSync bool
}

// OpenFB opens the framebuffer and the buttons. rotate180 turns the picture
// for panels that are mounted upside down (the Mini Plus's is, per MiniDeck).
func OpenFB(rotate180 bool) (*FBBackend, error) {
	b := &FBBackend{rotate: rotate180, events: make(chan Event, 32)}
	f, err := os.OpenFile("/dev/fb0", os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	if err := ioctl(f, fbioGetVScreenInfo, unsafe.Pointer(&b.vinfo)); err != nil {
		f.Close()
		return nil, fmt.Errorf("FBIOGET_VSCREENINFO: %w", err)
	}
	if b.vinfo.Xres != ScreenW || b.vinfo.Yres != ScreenH || b.vinfo.BitsPerPixel != 32 {
		f.Close()
		return nil, fmt.Errorf("unsupported framebuffer %dx%d@%d (expected %dx%d@32)",
			b.vinfo.Xres, b.vinfo.Yres, b.vinfo.BitsPerPixel, ScreenW, ScreenH)
	}
	b.pages = int(b.vinfo.YresVirtual / ScreenH)
	if b.pages < 1 {
		b.pages = 1
	}
	mem, err := syscall.Mmap(int(f.Fd()), 0, ScreenW*ScreenH*4*b.pages, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("mmap: %w", err)
	}
	b.f, b.mem, b.origY = f, mem, b.vinfo.Yoffset
	b.page = int(b.vinfo.Yoffset / ScreenH)
	for i := 0; i < len(mem); i += 4 { // black on every page
		mem[i], mem[i+1], mem[i+2], mem[i+3] = 0, 0, 0, 0xff
	}
	b.shadow = make([][]uint32, b.pages)
	go b.readButtons()
	return b, nil
}

func (b *FBBackend) Events() <-chan Event { return b.events }

func (b *FBBackend) Present(c *Canvas) {
	next := (b.page + 1) % b.pages
	n := ScreenW * ScreenH
	dst := unsafe.Slice((*uint32)(unsafe.Pointer(&b.mem[next*n*4])), n)
	sh := b.shadow[next]
	if sh == nil {
		sh = make([]uint32, n)
		b.shadow[next] = sh
		for i := range sh {
			sh[i] = 0xFF000000 ^ 0x00FFFFFF // never equal to a real pixel on the first frame
		}
	}
	// Only rows that differ from what this page already shows are written:
	// framebuffer memory is uncached, so every skipped row is time saved.
	for y := 0; y < ScreenH; y++ {
		row := c.Pix[y*ScreenW : (y+1)*ScreenW]
		if rowEqual(row, sh[y*ScreenW:(y+1)*ScreenW]) {
			continue
		}
		copy(sh[y*ScreenW:], row)
		if b.rotate {
			d := dst[(ScreenH-1-y)*ScreenW : (ScreenH-y)*ScreenW]
			for x := range d {
				d[x] = row[ScreenW-1-x]
			}
		} else {
			copy(dst[y*ScreenW:(y+1)*ScreenW], row)
		}
	}
	if b.pages > 1 {
		b.vinfo.Yoffset = uint32(next * ScreenH)
		ioctl(b.f, fbioPanDisplay, unsafe.Pointer(&b.vinfo))
	}
	b.page = next
	if !b.noSync {
		var zero uint32
		if err := ioctl(b.f, fbioWaitForVsync, unsafe.Pointer(&zero)); err != nil {
			b.noSync = true
		}
	}
}

func rowEqual(a, b []uint32) bool {
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (b *FBBackend) Close() {
	if b.f == nil {
		return
	}
	for i := range b.mem {
		b.mem[i] = 0
	}
	b.vinfo.Yoffset = b.origY
	ioctl(b.f, fbioPanDisplay, unsafe.Pointer(&b.vinfo))
	syscall.Munmap(b.mem)
	b.f.Close()
	b.f = nil
}

// readButtons turns /dev/input/event0 records into Events. A record is a
// timestamp (two longs: 8 bytes on the Miyoo's 32-bit ARM), then type, code
// and value.
func (b *FBBackend) readButtons() {
	path := os.Getenv("MLAYERS_EVDEV")
	if path == "" {
		path = "/dev/input/event0"
	}
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	tv := int(unsafe.Sizeof(syscall.Timeval{}))
	buf := make([]byte, tv+8)
	for {
		if _, err := f.Read(buf); err != nil {
			close(b.events)
			return
		}
		typ := binary.LittleEndian.Uint16(buf[tv:])
		code := int(binary.LittleEndian.Uint16(buf[tv+2:]))
		val := int32(binary.LittleEndian.Uint32(buf[tv+4:]))
		if typ != 1 {
			continue
		}
		b.events <- Event{Btn: BtnFromEvdev(code), Code: code, Down: val != 0, Repeat: val == 2}
	}
}

// --------------------------------------------------------------- headless --

// PNGBackend writes every presented frame as dir/frame-NNN.png.
type PNGBackend struct {
	Dir    string
	n      int
	events chan Event
}

func NewPNGBackend(dir string) (*PNGBackend, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &PNGBackend{Dir: dir, events: make(chan Event)}, nil
}

func (p *PNGBackend) Events() <-chan Event { return p.events }
func (p *PNGBackend) Close()               {}
func (p *PNGBackend) Present(c *Canvas) {
	p.n++
	c.SavePNG(fmt.Sprintf("%s/frame-%03d.png", p.Dir, p.n))
}

// ParseKeys turns "a,down,start" into press events (for -keys).
func ParseKeys(s string) ([]Event, error) {
	var out []Event
	for _, k := range strings.Split(s, ",") {
		k = strings.ToUpper(strings.TrimSpace(k))
		if k == "" {
			continue
		}
		i := BtnIndex(k)
		if i < 0 {
			return nil, fmt.Errorf("unknown button %q", k)
		}
		out = append(out, Event{Btn: i, Code: evdevCodes[i], Down: true})
		out = append(out, Event{Btn: i, Code: evdevCodes[i], Down: false})
	}
	return out, nil
}
