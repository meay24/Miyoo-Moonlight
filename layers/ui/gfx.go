// Software renderer: a 640x480 canvas of 0xFFRRGGBB pixels, rectangles, text
// and a few shapes. Nothing here touches a device, so the same code draws to
// the Miyoo's framebuffer and to PNG files for the tests.
//
// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
)

const (
	ScreenW = 640
	ScreenH = 480
)

// glyph is one character: its advance and up to 16 rows, bit 15 = leftmost pixel.
type glyph struct {
	adv  uint8
	rows [16]uint16
}

// Font is a fixed-height bitmap font covering ASCII 32..126.
type Font struct {
	g *[95]glyph
	H int // line height in pixels
}

var (
	fontRegular = &Font{&fontRegularData, 16}
	fontBold    = &Font{&fontBoldData, 16}
	fontSmall   = &Font{&fontSmallData, 8}
)

func (f *Font) glyphFor(r rune) *glyph {
	if r < 32 || r > 126 {
		r = '?'
	}
	return &f.g[r-32]
}

// Width is the pixel width of s.
func (f *Font) Width(s string) int {
	w := 0
	for _, r := range s {
		w += int(f.glyphFor(r).adv)
	}
	return w
}

// Fit shortens s with ".." so it is at most maxW pixels wide.
func (f *Font) Fit(s string, maxW int) string {
	if f.Width(s) <= maxW {
		return s
	}
	rs := []rune(s)
	for len(rs) > 0 && f.Width(string(rs))+f.Width("..") > maxW {
		rs = rs[:len(rs)-1]
	}
	return string(rs) + ".."
}

// Wrap breaks s into lines of at most maxW pixels, at spaces where it can.
func (f *Font) Wrap(s string, maxW int) []string {
	var lines []string
	cur := ""
	word := ""
	flush := func() {
		if cur == "" {
			cur = word
		} else if f.Width(cur+" "+word) <= maxW {
			cur += " " + word
		} else {
			lines = append(lines, cur)
			cur = word
		}
		word = ""
	}
	for _, r := range s + " " {
		if r == ' ' || r == '\n' {
			if word != "" {
				flush()
			}
			if r == '\n' {
				lines = append(lines, cur)
				cur = ""
			}
			continue
		}
		word += string(r)
		for f.Width(word) > maxW && len(word) > 1 { // a word longer than the line
			rs := []rune(word)
			n := len(rs) - 1
			for n > 1 && f.Width(string(rs[:n])) > maxW {
				n--
			}
			if cur != "" {
				lines = append(lines, cur)
				cur = ""
			}
			lines = append(lines, string(rs[:n]))
			word = string(rs[n:])
		}
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines
}

// Rect is x, y, width, height.
type Rect struct{ X, Y, W, H int }

func (r Rect) Inset(d int) Rect { return Rect{r.X + d, r.Y + d, r.W - 2*d, r.H - 2*d} }
func (r Rect) CX() int          { return r.X + r.W/2 }
func (r Rect) CY() int          { return r.Y + r.H/2 }

// Colors are 0xFFRRGGBB.
type Color = uint32

func RGB(r, g, b uint8) Color { return 0xFF000000 | Color(r)<<16 | Color(g)<<8 | Color(b) }

// Mix blends a over b; t is 0..256.
func Mix(a, b Color, t int) Color {
	mix := func(sh uint) Color {
		x, y := int(a>>sh&0xff), int(b>>sh&0xff)
		return Color((x*t + y*(256-t)) >> 8 & 0xff)
	}
	return 0xFF000000 | mix(16)<<16 | mix(8)<<8 | mix(0)
}

// Canvas is the drawing surface.
type Canvas struct {
	W, H int
	Pix  []uint32
}

func NewCanvas() *Canvas {
	return &Canvas{W: ScreenW, H: ScreenH, Pix: make([]uint32, ScreenW*ScreenH)}
}

func (c *Canvas) Clear(col Color) {
	for i := range c.Pix {
		c.Pix[i] = col
	}
}

func (c *Canvas) Set(x, y int, col Color) {
	if x >= 0 && y >= 0 && x < c.W && y < c.H {
		c.Pix[y*c.W+x] = col
	}
}

func (c *Canvas) Fill(r Rect, col Color) {
	x0, y0, x1, y1 := r.X, r.Y, r.X+r.W, r.Y+r.H
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > c.W {
		x1 = c.W
	}
	if y1 > c.H {
		y1 = c.H
	}
	for y := y0; y < y1; y++ {
		row := c.Pix[y*c.W : (y+1)*c.W]
		for x := x0; x < x1; x++ {
			row[x] = col
		}
	}
}

// Shade darkens everything by t/256 (used behind dialogs).
func (c *Canvas) Shade(t int) {
	for i, p := range c.Pix {
		c.Pix[i] = Mix(0xFF000000, p, 256-t)
	}
}

// cornerInset is how far a corner of radius r is cut in on row dy from the top.
func cornerInset(r, dy int) int {
	if dy >= r {
		return 0
	}
	// circle: x = r - sqrt(r^2 - (r-dy-0.5)^2), computed with integers
	d := r - dy
	for x := 0; x <= r; x++ { // the leftmost pixel that is inside the circle
		if (r-x)*(r-x)+d*d <= r*r+r {
			return x
		}
	}
	return r
}

// RFill fills a rounded rectangle.
func (c *Canvas) RFill(r Rect, rad int, col Color) {
	if rad*2 > r.H {
		rad = r.H / 2
	}
	if rad*2 > r.W {
		rad = r.W / 2
	}
	for dy := 0; dy < r.H; dy++ {
		in := 0
		if dy < rad {
			in = cornerInset(rad, dy)
		} else if dy >= r.H-rad {
			in = cornerInset(rad, r.H-1-dy)
		}
		c.Fill(Rect{r.X + in, r.Y + dy, r.W - 2*in, 1}, col)
	}
}

// RFrame draws a rounded rectangle border of the given thickness.
func (c *Canvas) RFrame(r Rect, rad, thick int, border, inside Color) {
	c.RFill(r, rad, border)
	c.RFill(r.Inset(thick), maxInt(rad-thick, 0), inside)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// Text draws s with its top-left at (x, y) and returns the width drawn.
func (c *Canvas) Text(f *Font, x, y int, s string, col Color) int {
	x0 := x
	for _, r := range s {
		g := f.glyphFor(r)
		for row := 0; row < f.H; row++ {
			bits := g.rows[row]
			if bits == 0 {
				continue
			}
			for b := 0; b < 16; b++ {
				if bits&(0x8000>>uint(b)) != 0 {
					c.Set(x+b, y+row, col)
				}
			}
		}
		x += int(g.adv)
	}
	return x - x0
}

// TextScaled draws s with every font pixel n by n pixels, and returns the width
// drawn. It is for the pairing PIN, which has to be readable across a desk.
func (c *Canvas) TextScaled(f *Font, x, y int, s string, col Color, n int) int {
	x0 := x
	for _, r := range s {
		g := f.glyphFor(r)
		for row := 0; row < f.H; row++ {
			bits := g.rows[row]
			if bits == 0 {
				continue
			}
			for b := 0; b < 16; b++ {
				if bits&(0x8000>>uint(b)) != 0 {
					c.Fill(Rect{x + b*n, y + row*n, n, n}, col)
				}
			}
		}
		x += int(g.adv) * n
	}
	return x - x0
}

// WidthScaled is the width TextScaled will use.
func (f *Font) WidthScaled(s string, n int) int { return f.Width(s) * n }

// TextC draws s centred on cx.
func (c *Canvas) TextC(f *Font, cx, y int, s string, col Color) {
	c.Text(f, cx-f.Width(s)/2, y, s, col)
}

// TextR draws s so it ends at x.
func (c *Canvas) TextR(f *Font, x, y int, s string, col Color) {
	c.Text(f, x-f.Width(s), y, s, col)
}

// Triangle fills an arrow head: dir is 0 up, 1 down, 2 left, 3 right.
func (c *Canvas) Triangle(cx, cy, size, dir int, col Color) {
	for i := 0; i < size; i++ {
		w := i
		switch dir {
		case 0:
			c.Fill(Rect{cx - w, cy - size/2 + i, 2*w + 1, 1}, col)
		case 1:
			c.Fill(Rect{cx - w, cy + size/2 - i, 2*w + 1, 1}, col)
		case 2:
			c.Fill(Rect{cx - size/2 + i, cy - w, 1, 2*w + 1}, col)
		case 3:
			c.Fill(Rect{cx + size/2 - i, cy - w, 1, 2*w + 1}, col)
		}
	}
}

// Disc fills a circle.
func (c *Canvas) Disc(cx, cy, r int, col Color) {
	for dy := -r; dy <= r; dy++ {
		for dx := -r; dx <= r; dx++ {
			if dx*dx+dy*dy <= r*r+r/2 {
				c.Set(cx+dx, cy+dy, col)
			}
		}
	}
}

// Image converts the canvas for PNG output.
func (c *Canvas) Image() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, c.W, c.H))
	for i, p := range c.Pix {
		img.Pix[i*4+0] = uint8(p >> 16)
		img.Pix[i*4+1] = uint8(p >> 8)
		img.Pix[i*4+2] = uint8(p)
		img.Pix[i*4+3] = 0xff
	}
	return img
}

// SavePNG writes the canvas to path.
func (c *Canvas) SavePNG(path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, c.Image())
}

var _ = color.RGBA{}
