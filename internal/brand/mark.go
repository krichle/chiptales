// SPDX-License-Identifier: MIT

// Package brand turns the vector mark (assets/brand/chiptales-mark.svg) into
// pixels and terminal cells. Everything is computed from the SVG paths, so the
// terminal logo always matches the official mark.
package brand

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/image/vector"

	"github.com/krichle/chiptales/assets"
)

// Point is a coordinate in SVG user units.
type Point struct{ X, Y float64 }

// Segment is one path command: 'M' move, 'L' line, 'Q' quadratic curve
// (control point, end point) or 'Z' close.
type Segment struct {
	Op  byte
	Pts []Point
}

// Mark is a single-colour vector shape with its view box.
type Mark struct {
	MinX, MinY, W, H float64
	Color            color.RGBA
	Segs             []Segment
}

var (
	reViewBox = regexp.MustCompile(`viewBox="([^"]+)"`)
	reFill    = regexp.MustCompile(`fill="#([0-9A-Fa-f]{6})"`)
	reD       = regexp.MustCompile(`\sd="([^"]+)"`)
	reToken   = regexp.MustCompile(`[A-DF-Za-df-z]|-?[0-9]*\.?[0-9]+(?:[eE][-+]?[0-9]+)?`)
)

// Gold is the brand colour of the mark.
var Gold = color.RGBA{0xD9, 0xA4, 0x2B, 0xFF}

// Official returns the embedded official mark.
func Official() *Mark {
	m, err := Parse(assets.MarkSVG)
	if err != nil {
		// The SVG is embedded at build time; a parse error is a broken build.
		panic("brand: " + err.Error())
	}
	return m
}

// Parse reads the view box, fill colour and path of a one-path SVG. Only the
// absolute commands M, L, H, V, Q and Z are supported, which is what the
// mark uses.
func Parse(svg []byte) (*Mark, error) {
	s := string(svg)
	vb := reViewBox.FindStringSubmatch(s)
	d := reD.FindStringSubmatch(s)
	if vb == nil || d == nil {
		return nil, fmt.Errorf("mark SVG needs a viewBox and a path")
	}
	f := strings.Fields(strings.ReplaceAll(vb[1], ",", " "))
	if len(f) != 4 {
		return nil, fmt.Errorf("bad viewBox %q", vb[1])
	}
	var box [4]float64
	for i, v := range f {
		x, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return nil, fmt.Errorf("bad viewBox %q", vb[1])
		}
		box[i] = x
	}
	m := &Mark{MinX: box[0], MinY: box[1], W: box[2], H: box[3], Color: Gold}
	if c := reFill.FindStringSubmatch(s); c != nil {
		v, _ := strconv.ParseUint(c[1], 16, 32)
		m.Color = color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 0xFF}
	}
	if err := m.parsePath(d[1]); err != nil {
		return nil, err
	}
	return m, nil
}

func (m *Mark) parsePath(d string) error {
	toks := reToken.FindAllString(d, -1)
	var cmd byte
	var cur Point
	i := 0
	num := func() (float64, error) {
		if i >= len(toks) {
			return 0, fmt.Errorf("path ends early")
		}
		v, err := strconv.ParseFloat(toks[i], 64)
		if err != nil {
			return 0, fmt.Errorf("expected a number, got %q", toks[i])
		}
		i++
		return v, nil
	}
	pt := func() (Point, error) {
		x, err := num()
		if err != nil {
			return Point{}, err
		}
		y, err := num()
		return Point{x, y}, err
	}
	for i < len(toks) {
		if t := toks[i]; len(t) == 1 && (t[0] < '0' || t[0] > '9') {
			cmd = t[0]
			i++
		}
		switch cmd {
		case 'M', 'L':
			p, err := pt()
			if err != nil {
				return err
			}
			m.Segs = append(m.Segs, Segment{Op: cmd, Pts: []Point{p}})
			cur = p
			if cmd == 'M' {
				cmd = 'L' // further pairs are implicit line-tos
			}
		case 'H':
			x, err := num()
			if err != nil {
				return err
			}
			cur = Point{x, cur.Y}
			m.Segs = append(m.Segs, Segment{Op: 'L', Pts: []Point{cur}})
		case 'V':
			y, err := num()
			if err != nil {
				return err
			}
			cur = Point{cur.X, y}
			m.Segs = append(m.Segs, Segment{Op: 'L', Pts: []Point{cur}})
		case 'Q':
			c, err := pt()
			if err != nil {
				return err
			}
			e, err := pt()
			if err != nil {
				return err
			}
			m.Segs = append(m.Segs, Segment{Op: 'Q', Pts: []Point{c, e}})
			cur = e
		case 'Z':
			m.Segs = append(m.Segs, Segment{Op: 'Z'})
		default:
			return fmt.Errorf("unsupported path command %q (only absolute M L H V Q Z)", string(cmd))
		}
	}
	return nil
}

// Aspect is width divided by height of the view box.
func (m *Mark) Aspect() float64 { return m.W / m.H }

// Coverage rasterises the mark into a w×h alpha image with anti-aliasing.
// The mark is scaled to the full height and centred horizontally.
func (m *Mark) Coverage(w, h int) *image.Alpha {
	dst := image.NewAlpha(image.Rect(0, 0, w, h))
	if w <= 0 || h <= 0 {
		return dst
	}
	s := float64(h) / m.H
	ox := (float64(w) - m.W*s) / 2
	tr := func(p Point) (float32, float32) {
		return float32((p.X-m.MinX)*s + ox), float32((p.Y - m.MinY) * s)
	}
	r := vector.NewRasterizer(w, h)
	for _, sg := range m.Segs {
		switch sg.Op {
		case 'M':
			r.MoveTo(tr(sg.Pts[0]))
		case 'L':
			r.LineTo(tr(sg.Pts[0]))
		case 'Q':
			cx, cy := tr(sg.Pts[0])
			ex, ey := tr(sg.Pts[1])
			r.QuadTo(cx, cy, ex, ey)
		case 'Z':
			r.ClosePath()
		}
	}
	r.Draw(dst, dst.Bounds(), image.Opaque, image.Point{})
	return dst
}

// Blend mixes fg over bg with coverage a (0..1) in linear light, which keeps
// anti-aliased edges from looking too dark.
func Blend(fg, bg color.RGBA, a float64) color.RGBA {
	if a <= 0 {
		return bg
	}
	if a >= 1 {
		return fg
	}
	mix := func(f, b uint8) uint8 {
		l := toLinear(f)*a + toLinear(b)*(1-a)
		return fromLinear(l)
	}
	return color.RGBA{mix(fg.R, bg.R), mix(fg.G, bg.G), mix(fg.B, bg.B), 0xFF}
}

func toLinear(c uint8) float64 {
	v := float64(c) / 255
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func fromLinear(l float64) uint8 {
	var v float64
	if l <= 0.0031308 {
		v = l * 12.92
	} else {
		v = 1.055*math.Pow(l, 1/2.4) - 0.055
	}
	return uint8(math.Round(math.Max(0, math.Min(1, v)) * 255))
}

// Hex formats a colour as #RRGGBB.
func Hex(c color.RGBA) string { return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B) }
