// SPDX-License-Identifier: MIT

// Command brand generates the brand assets in assets/brand from the mark
// (assets/brand/chiptales-mark.svg) and the fonts in assets/fonts, and the
// Windows resources of chiptales.exe (icon and version information). The
// outputs are committed, so this only needs to run when the brand or the
// identity in internal/about changes:
//
//	go run ./tools/brand
//
// Release builds stamp their version with -version v1.2.3; -check verifies
// that the committed files are up to date.
//
// Rules implemented here are documented in docs/brand.md.
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"

	"github.com/krichle/chiptales/internal/about"
	"github.com/krichle/chiptales/internal/brand"
)

// Colours from docs/brand.md.
var (
	ink       = color.RGBA{0x15, 0x14, 0x13, 0xFF} // wordmark on light backgrounds
	white     = color.RGBA{0xFF, 0xFF, 0xFF, 0xFF} // wordmark on dark backgrounds
	night     = color.RGBA{0x0E, 0x0E, 0x0E, 0xFF} // dark surfaces
	coverGrey = color.RGBA{0xB9, 0xB5, 0xAD, 0xFF} // tagline on Night
)

const (
	gapEm      = 0.28   // space between mark and word, in font sizes
	trackingEm = -0.015 // letter-spacing of the wordmark, in font sizes
	iconMargin = 0.12   // margin around the mark in the square icon
)

// Font files in assets/fonts.
var (
	wordFont    = filepath.Join("inter", "Inter-SemiBold.ttf")
	taglineFont = filepath.Join("ibm-plex-sans", "IBMPlexSans-Light.ttf")
)

// pt is a point; seg is one path command with absolute points.
type pt struct{ X, Y float64 }

type seg struct {
	op  byte // M, L, Q, Z
	pts []pt
}

type shape []seg

func (s shape) bounds() (min, max pt) {
	min, max = pt{math.Inf(1), math.Inf(1)}, pt{math.Inf(-1), math.Inf(-1)}
	for _, sg := range s {
		for _, p := range sg.pts {
			min.X, min.Y = math.Min(min.X, p.X), math.Min(min.Y, p.Y)
			max.X, max.Y = math.Max(max.X, p.X), math.Max(max.Y, p.Y)
		}
	}
	return
}

// inkBounds returns the extent of the drawn outline. Unlike bounds it
// follows quadratic curves instead of their control points, which matters
// for the rounded corners of the mark.
func (s shape) inkBounds() (min, max pt) {
	min, max = pt{math.Inf(1), math.Inf(1)}, pt{math.Inf(-1), math.Inf(-1)}
	add := func(p pt) {
		min.X, min.Y = math.Min(min.X, p.X), math.Min(min.Y, p.Y)
		max.X, max.Y = math.Max(max.X, p.X), math.Max(max.Y, p.Y)
	}
	var cur pt
	for _, sg := range s {
		switch sg.op {
		case 'M', 'L':
			cur = sg.pts[0]
			add(cur)
		case 'Q':
			c, e := sg.pts[0], sg.pts[1]
			for i := 1; i <= 256; i++ {
				t := float64(i) / 256
				add(pt{(1-t)*(1-t)*cur.X + 2*t*(1-t)*c.X + t*t*e.X, (1-t)*(1-t)*cur.Y + 2*t*(1-t)*c.Y + t*t*e.Y})
			}
			cur = e
		}
	}
	return
}

func (s shape) transform(scale, dx, dy float64) shape {
	out := make(shape, len(s))
	for i, sg := range s {
		n := seg{op: sg.op}
		for _, p := range sg.pts {
			n.pts = append(n.pts, pt{p.X*scale + dx, p.Y*scale + dy})
		}
		out[i] = n
	}
	return out
}

func num(v float64) string {
	s := strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64)
	if s == "-0" {
		s = "0"
	}
	return s
}

// d formats the shape as SVG path data with absolute commands.
func (s shape) d() string {
	var b strings.Builder
	for _, sg := range s {
		b.WriteByte(sg.op)
		for i, p := range sg.pts {
			if i > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(num(p.X) + " " + num(p.Y))
		}
	}
	return b.String()
}

// fill rasterises the shape onto dst in colour c (anti-aliased, source-over).
func (s shape) fill(dst *image.RGBA, c color.RGBA) {
	b := dst.Bounds()
	r := vector.NewRasterizer(b.Dx(), b.Dy())
	r.DrawOp = draw.Over
	f := func(p pt) (float32, float32) { return float32(p.X), float32(p.Y) }
	for _, sg := range s {
		switch sg.op {
		case 'M':
			r.MoveTo(f(sg.pts[0]))
		case 'L':
			r.LineTo(f(sg.pts[0]))
		case 'Q':
			cx, cy := f(sg.pts[0])
			ex, ey := f(sg.pts[1])
			r.QuadTo(cx, cy, ex, ey)
		case 'Z':
			r.ClosePath()
		}
	}
	r.Draw(dst, b, image.NewUniform(c), image.Point{})
}

func markShape(m *brand.Mark) shape {
	var s shape
	for _, sg := range m.Segs {
		n := seg{op: sg.Op}
		for _, p := range sg.Pts {
			n.pts = append(n.pts, pt{p.X - m.MinX, p.Y - m.MinY})
		}
		s = append(s, n)
	}
	return s
}

// text lays out a string in the font at the given size with its baseline at
// y=0 (y grows down), using the font's advances and kern table.
type text struct {
	f    *sfnt.Font
	buf  sfnt.Buffer
	upem fixed.Int26_6
}

func loadFont(path string) (*text, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	f, err := sfnt.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &text{f: f, upem: fixed.Int26_6(f.UnitsPerEm()) << 6}, nil
}

func (t *text) glyph(r rune) (sfnt.GlyphIndex, error) {
	g, err := t.f.GlyphIndex(&t.buf, r)
	if err == nil && g == 0 {
		err = fmt.Errorf("glyph for %q missing", r)
	}
	return g, err
}

// shape returns the outlines of s at size px and the outline of every rune
// separately (for measuring single letters). tracking is extra space between
// letters in font sizes (negative is tighter).
func (t *text) shape(s string, size, tracking float64) (shape, map[rune]shape, error) {
	scale := size / float64(t.f.UnitsPerEm())
	units := func(v fixed.Int26_6) float64 { return float64(v) / 64 * scale }
	var out shape
	per := map[rune]shape{}
	pen := 0.0
	var prev sfnt.GlyphIndex
	for i, r := range s {
		g, err := t.glyph(r)
		if err != nil {
			return nil, nil, err
		}
		if i > 0 {
			if k, err := t.f.Kern(&t.buf, prev, g, t.upem, font.HintingNone); err == nil {
				pen += units(k)
			}
		}
		segs, err := t.f.LoadGlyph(&t.buf, g, t.upem, nil)
		if err != nil {
			return nil, nil, err
		}
		var gs shape
		open := false
		for _, sg := range segs {
			p := func(i int) pt { return pt{pen + units(sg.Args[i].X), units(sg.Args[i].Y)} }
			switch sg.Op {
			case sfnt.SegmentOpMoveTo:
				if open {
					gs = append(gs, seg{op: 'Z'})
				}
				gs = append(gs, seg{op: 'M', pts: []pt{p(0)}})
				open = true
			case sfnt.SegmentOpLineTo:
				gs = append(gs, seg{op: 'L', pts: []pt{p(0)}})
			case sfnt.SegmentOpQuadTo:
				gs = append(gs, seg{op: 'Q', pts: []pt{p(0), p(1)}})
			case sfnt.SegmentOpCubeTo:
				return nil, nil, fmt.Errorf("cubic outlines are not supported; use the TTF files")
			}
		}
		if open {
			gs = append(gs, seg{op: 'Z'})
		}
		out = append(out, gs...)
		if _, ok := per[r]; !ok {
			per[r] = gs
		}
		adv, err := t.f.GlyphAdvance(&t.buf, g, t.upem, font.HintingNone)
		if err != nil {
			return nil, nil, err
		}
		pen += units(adv) + tracking*size
		prev = g
	}
	return out, per, nil
}

// logo is the horizontal lockup: mark and word, positioned in a box that
// includes the protective zone.
type logo struct {
	mark, word     shape
	width, height  float64
	inkMin, inkMax pt // the logo without the protective zone
}

// glyphBounds returns the ink box of one glyph from the font's glyph
// metrics, scaled to size, relative to the baseline (y grows down).
func (t *text) glyphBounds(r rune, size float64) (min, max pt, err error) {
	g, err := t.glyph(r)
	if err != nil {
		return pt{}, pt{}, err
	}
	b, _, err := t.f.GlyphBounds(&t.buf, g, t.upem, font.HintingNone)
	if err != nil {
		return pt{}, pt{}, err
	}
	scale := size / float64(t.f.UnitsPerEm())
	u := func(v fixed.Int26_6) float64 { return float64(v) / 64 * scale }
	return pt{u(b.Min.X), u(b.Min.Y)}, pt{u(b.Max.X), u(b.Max.Y)}, nil
}

// topLetters are the letters whose tops the mark aligns with. The dot of
// "i" reaches a little higher in Inter but is not a letter top.
const topLetters = "htl"

// markRange returns where the mark starts and ends, relative to the baseline
// (y grows down): from the top of the tallest of h, t and l down to one third
// of the descender depth of "p" below the baseline.
func markRange(semibold *text, size float64) (top, bottom float64, err error) {
	top = math.Inf(1)
	for _, r := range topLetters {
		min, _, err := semibold.glyphBounds(r, size)
		if err != nil {
			return 0, 0, err
		}
		top = math.Min(top, min.Y)
	}
	_, pMax, err := semibold.glyphBounds('p', size)
	if err != nil {
		return 0, 0, err
	}
	return top, pMax.Y / 3, nil
}

// buildLogo follows the brand rules (docs/brand.md): the mark fills the range
// from the top of the tallest letter to a third of the depth of "p" below the
// baseline, the gap is 0.28 x font size, and the protective zone is the
// height of "c" on every side.
func buildLogo(m *brand.Mark, semibold *text, size float64) (*logo, error) {
	word, _, err := semibold.shape(about.Name, size, trackingEm)
	if err != nil {
		return nil, err
	}
	top, bottom, err := markRange(semibold, size)
	if err != nil {
		return nil, err
	}
	cMin, cMax, err := semibold.glyphBounds('c', size)
	if err != nil {
		return nil, err
	}
	zone := cMax.Y - cMin.Y
	// Scale the drawn mark (not its view box) so that its highest and
	// lowest points meet the range exactly.
	ms := markShape(m)
	mMin, mMax := ms.inkBounds()
	markH := bottom - top
	markS := markH / (mMax.Y - mMin.Y)
	markW := (mMax.X - mMin.X) * markS

	wMin, _ := word.inkBounds()
	l := &logo{}
	// The top of the tallest letter and the top of the mark share a line.
	baseline := zone - top
	l.mark = ms.transform(markS, zone-mMin.X*markS, zone-mMin.Y*markS)
	wordX := zone + markW + gapEm*size - wMin.X
	l.word = word.transform(1, wordX, baseline)
	// The ink box follows the outlines; the descender of "p" reaches below
	// the mark.
	_, wMax := l.word.inkBounds()
	l.inkMin = pt{zone, zone}
	l.inkMax = pt{wMax.X, math.Max(zone+markH, wMax.Y)}
	l.width = l.inkMax.X + zone
	l.height = l.inkMax.Y + zone
	return l, nil
}

// lockupSVG is the logo cut to its ink, without the protective zone, for
// document layouts that size the lockup by its visible height.
func (l *logo) lockupSVG(textColour color.RGBA) string {
	w, h := l.inkMax.X-l.inkMin.X, l.inkMax.Y-l.inkMin.Y
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="%s %s %s %s" width="%s" height="%s" role="img" aria-label="chiptales">`+
		`<path fill="%s" d="%s"/><path fill="%s" d="%s"/></svg>`+"\n",
		num(l.inkMin.X), num(l.inkMin.Y), num(w), num(h), num(w), num(h),
		brand.Hex(brand.Gold), l.mark.d(), brand.Hex(textColour), l.word.d())
}

func (l *logo) svg(textColour color.RGBA) string {
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %s %s" width="%s" height="%s" role="img" aria-label="chiptales">`+
		`<path fill="%s" d="%s"/><path fill="%s" d="%s"/></svg>`+"\n",
		num(l.width), num(l.height), num(l.width), num(l.height),
		brand.Hex(brand.Gold), l.mark.d(), brand.Hex(textColour), l.word.d())
}

// plateSVG puts the logo for dark backgrounds on its own Night plate, so one
// image reads well on light and dark pages alike. GitHub picks <picture>
// sources by the system colour scheme, not by the theme chosen on GitHub,
// which shows the wrong variant when the two differ. It is the one allowed
// rounded plate (docs/brand.md, section 8). The plate covers the whole
// protective zone; its corner radius is half of that zone.
func (l *logo) plateSVG() string {
	r := l.inkMin.Y / 2
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %s %s" width="%s" height="%s" role="img" aria-label="chiptales">`+
		`<rect width="%s" height="%s" rx="%s" fill="%s"/>`+
		`<path fill="%s" d="%s"/><path fill="%s" d="%s"/></svg>`+"\n",
		num(l.width), num(l.height), num(l.width), num(l.height),
		num(l.width), num(l.height), num(r), brand.Hex(night),
		brand.Hex(brand.Gold), l.mark.d(), brand.Hex(white), l.word.d())
}

// iconShape centres the mark in a square of the given side with a margin.
func iconShape(m *brand.Mark, side float64) shape {
	inner := side * (1 - 2*iconMargin)
	s := inner / math.Max(m.W, m.H)
	dx := (side - m.W*s) / 2
	dy := (side - m.H*s) / 2
	return markShape(m).transform(s, dx, dy)
}

func iconSVG(m *brand.Mark) string {
	const side = 128.0
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %s %s" width="%s" height="%s"><path fill="%s" d="%s"/></svg>`+"\n",
		num(side), num(side), num(side), num(side), brand.Hex(brand.Gold), iconShape(m, side).d())
}

func iconPNG(m *brand.Mark, px int) ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, px, px))
	iconShape(m, float64(px)).fill(img, brand.Gold)
	var b bytes.Buffer
	err := png.Encode(&b, img)
	return b.Bytes(), err
}

// ico packs PNG images into a .ico file (PNG entries, supported since Windows Vista).
func ico(images map[int][]byte, sizes []int) []byte {
	var b bytes.Buffer
	binary.Write(&b, binary.LittleEndian, [3]uint16{0, 1, uint16(len(sizes))})
	offset := 6 + 16*len(sizes)
	for _, s := range sizes {
		dim := uint8(s)
		if s >= 256 {
			dim = 0
		}
		binary.Write(&b, binary.LittleEndian, struct {
			W, H, Colours, Reserved uint8
			Planes, Bits            uint16
			Size, Offset            uint32
		}{dim, dim, 0, 0, 1, 32, uint32(len(images[s])), uint32(offset)})
		offset += len(images[s])
	}
	for _, s := range sizes {
		b.Write(images[s])
	}
	return b.Bytes()
}

// icnsTypes are the image types of a macOS .icns file, each for one pixel
// size; the Retina types (ic11 to ic14) reuse the image of the doubled size.
var icnsTypes = []struct {
	code string
	px   int
}{
	{"icp4", 16}, {"icp5", 32}, {"icp6", 64}, {"ic07", 128}, {"ic08", 256}, {"ic09", 512}, {"ic10", 1024},
	{"ic11", 32}, {"ic12", 64}, {"ic13", 256}, {"ic14", 512},
}

// icns packs PNG images into a .icns file (PNG entries, supported since
// Mac OS X 10.7).
func icns(images map[int][]byte) []byte {
	var body bytes.Buffer
	for _, t := range icnsTypes {
		body.WriteString(t.code)
		binary.Write(&body, binary.BigEndian, uint32(8+len(images[t.px])))
		body.Write(images[t.px])
	}
	var b bytes.Buffer
	b.WriteString("icns")
	binary.Write(&b, binary.BigEndian, uint32(8+body.Len()))
	b.Write(body.Bytes())
	return b.Bytes()
}

// social renders the GitHub preview: Night background, the logo at about
// 55 % of the width, the tagline below it in IBM Plex Sans Light, the colour
// of the cover tagline.
func social(m *brand.Mark, semibold, tagline *text) ([]byte, error) {
	const W, H = 1280, 640
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	draw.Draw(img, img.Bounds(), image.NewUniform(night), image.Point{}, draw.Src)

	l, err := buildLogo(m, semibold, 100)
	if err != nil {
		return nil, err
	}
	inkW := l.inkMax.X - l.inkMin.X
	inkH := l.inkMax.Y - l.inkMin.Y
	s := 0.55 * W / inkW
	size := 100 * s // font size of the word in pixels

	// A line of its own is set in sentence case.
	tag, _, err := tagline.shape(strings.ToUpper(about.Tagline[:1])+about.Tagline[1:], 0.36*size, 0)
	if err != nil {
		return nil, err
	}
	tMin, tMax := tag.inkBounds()
	gap := 0.42 * size
	blockH := inkH*s + gap + (tMax.Y - tMin.Y)
	top := (H - blockH) / 2
	dx := (W-inkW*s)/2 - l.inkMin.X*s
	dy := top - l.inkMin.Y*s
	l.mark.transform(s, dx, dy).fill(img, brand.Gold)
	l.word.transform(s, dx, dy).fill(img, white)
	tx := (W-(tMax.X-tMin.X))/2 - tMin.X
	ty := top + inkH*s + gap - tMin.Y
	tag.transform(1, tx, ty).fill(img, coverGrey)

	var b bytes.Buffer
	err = png.Encode(&b, img)
	return b.Bytes(), err
}

func main() {
	fonts := flag.String("fonts", filepath.Join("assets", "fonts"), "folder with the brand fonts")
	out := flag.String("out", filepath.Join("assets", "brand"), "output folder")
	sysoDir := flag.String("syso", ".", "folder of package main, for the Windows resources")
	version := flag.String("version", "dev", "version in the Windows resources: dev or vMAJOR.MINOR.PATCH")
	check := flag.Bool("check", false, "only check that the committed files are up to date")
	flag.Parse()
	files, err := generate(*fonts, *out, *sysoDir, *version)
	if err == nil {
		err = writeOrCheck(files, *check)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "brand:", err)
		os.Exit(1)
	}
}

// generate renders every output into memory, keyed by its path.
func generate(fonts, out, sysoDir, version string) (map[string][]byte, error) {
	files := map[string][]byte{}
	m := brand.Official()

	// The resources of chiptales.exe: every icon size rendered from the
	// vectors, and the version information.
	appIconSizes := []int{16, 20, 24, 32, 40, 48, 64, 96, 128, 256}
	appIcons := map[int][]byte{}
	for _, px := range appIconSizes {
		b, err := iconPNG(m, px)
		if err != nil {
			return nil, err
		}
		appIcons[px] = b
	}
	ver, err := versionResource(version)
	if err != nil {
		return nil, err
	}
	for _, arch := range []string{"amd64", "arm64"} {
		obj, err := syso(arch, append(iconResources(appIcons), ver))
		if err != nil {
			return nil, err
		}
		files[filepath.Join(sysoDir, "rsrc_windows_"+arch+".syso")] = obj
	}

	semibold, err := loadFont(filepath.Join(fonts, wordFont))
	if err != nil {
		return nil, err
	}
	light, err := loadFont(filepath.Join(fonts, taglineFont))
	if err != nil {
		return nil, err
	}
	l, err := buildLogo(m, semibold, 100)
	if err != nil {
		return nil, err
	}
	asset := func(name string, data []byte) { files[filepath.Join(out, name)] = data }
	asset("chiptales-logo-light.svg", []byte(l.svg(ink)))
	asset("chiptales-logo-dark.svg", []byte(l.svg(white)))
	asset("chiptales-lockup-light.svg", []byte(l.lockupSVG(ink)))
	asset("chiptales-lockup-dark.svg", []byte(l.lockupSVG(white)))
	asset("chiptales-logo-plate.svg", []byte(l.plateSVG()))
	asset("chiptales-icon.svg", []byte(iconSVG(m)))

	pngs := map[int][]byte{}
	for _, px := range []int{512, 256, 128, 64, 48, 32, 16} {
		b, err := iconPNG(m, px)
		if err != nil {
			return nil, err
		}
		pngs[px] = b
		if px != 48 { // 48 px is only used inside the favicon
			asset(fmt.Sprintf("chiptales-icon-%d.png", px), b)
		}
	}
	asset("favicon.ico", ico(pngs, []int{16, 32, 48}))

	// The program icon for the installers: Windows (the sizes of the exe
	// icon) and the macOS app.
	asset("chiptales.ico", ico(appIcons, appIconSizes))
	mac := map[int][]byte{}
	for _, px := range []int{16, 32, 64, 128, 256, 512, 1024} {
		b, err := iconPNG(m, px)
		if err != nil {
			return nil, err
		}
		mac[px] = b
	}
	asset("chiptales.icns", icns(mac))

	sp, err := social(m, semibold, light)
	if err != nil {
		return nil, err
	}
	asset("social-preview.png", sp)
	return files, nil
}

// writeOrCheck writes the files, or with check only compares them with the
// committed ones (CI).
func writeOrCheck(files map[string][]byte, check bool) error {
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	var stale []string
	for _, n := range names {
		if check {
			if old, err := os.ReadFile(n); err != nil || !bytes.Equal(old, files[n]) {
				stale = append(stale, n)
			}
			continue
		}
		if err := os.WriteFile(n, files[n], 0o644); err != nil {
			return err
		}
		fmt.Printf("wrote %s (%d bytes)\n", n, len(files[n]))
	}
	if len(stale) > 0 {
		return fmt.Errorf("out of date, run go run ./tools/brand: %s", strings.Join(stale, ", "))
	}
	return nil
}
