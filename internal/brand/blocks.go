// SPDX-License-Identifier: MIT

package brand

import (
	"math"
	"strings"
)

// Sub-samples per terminal cell. Cells are about twice as tall as wide.
const (
	subW = 8
	subH = 16
)

// Cell is one terminal cell of the block rendering: a glyph whose "on" part
// has coverage Fg and whose "off" part has coverage Bg (0 = background,
// 1 = full mark colour).
type Cell struct {
	Rune   rune
	Fg, Bg float64
}

type glyph struct {
	r    rune
	mask [subH][subW]bool
	// safe glyphs exist in every console font, including the classic
	// Windows console; the others need a modern terminal or font.
	safe bool
}

// Block elements from the Basic Multilingual Plane: half, quadrant and eighth
// blocks. Only the half blocks are in every console font (see safe).
var glyphs = func() []glyph {
	var gs []glyph
	add := func(r rune, on func(x, y int) bool) {
		g := glyph{r: r, safe: strings.ContainsRune(" ▀▌", r)}
		for y := 0; y < subH; y++ {
			for x := 0; x < subW; x++ {
				g.mask[y][x] = on(x, y)
			}
		}
		gs = append(gs, g)
	}
	add(' ', func(x, y int) bool { return false })
	add('▀', func(x, y int) bool { return y < subH/2 })
	add('▌', func(x, y int) bool { return x < subW/2 })
	add('▔', func(x, y int) bool { return y < subH/8 })
	add('▕', func(x, y int) bool { return x >= subW-subW/8 })
	for k, r := range []rune("▁▂▃▅▆▇") {
		n := []int{1, 2, 3, 5, 6, 7}[k]
		add(r, func(x, y int) bool { return y >= subH-subH*n/8 })
	}
	for k, r := range []rune("▏▎▍▋▊▉") {
		n := []int{1, 2, 3, 5, 6, 7}[k]
		add(r, func(x, y int) bool { return x < subW*n/8 })
	}
	quads := map[rune][4]bool{
		'▘': {true, false, false, false}, '▝': {false, true, false, false},
		'▖': {false, false, true, false}, '▗': {false, false, false, true},
		'▚': {true, false, false, true}, '▞': {false, true, true, false},
	}
	for _, r := range []rune("▘▝▖▗▚▞") {
		q := quads[r]
		add(r, func(x, y int) bool { return q[(y/(subH/2))*2+x/(subW/2)] })
	}
	return gs
}()

// Columns returns how many terminal cells wide the mark is at the given
// height in rows, assuming cells twice as tall as wide.
func (m *Mark) Columns(rows int) int {
	return int(math.Ceil(m.Aspect() * float64(rows) * 2))
}

// Blocks renders the mark into rows×cols cells. Each cell gets the glyph and
// the two coverages that best match the anti-aliased image; together with
// colour blending this shows details thinner than a cell, such as the cuts.
// With safeOnly only half blocks are used (with two colours they also cover
// ▄, ▐ and █), for consoles whose fonts lack the finer block elements.
func (m *Mark) Blocks(cols, rows int, safeOnly bool) [][]Cell {
	img := m.Coverage(cols*subW, rows*subH)
	out := make([][]Cell, rows)
	var cov [subH][subW]float64
	for r := 0; r < rows; r++ {
		out[r] = make([]Cell, cols)
		for c := 0; c < cols; c++ {
			for y := 0; y < subH; y++ {
				for x := 0; x < subW; x++ {
					cov[y][x] = float64(img.AlphaAt(c*subW+x, r*subH+y).A) / 255
				}
			}
			out[r][c] = bestCell(&cov, safeOnly)
		}
	}
	return out
}

func bestCell(cov *[subH][subW]float64, safeOnly bool) Cell {
	best := Cell{Rune: ' '}
	bestErr := math.Inf(1)
	for i := range glyphs {
		g := &glyphs[i]
		if safeOnly && !g.safe {
			continue
		}
		var sOn, sOff float64
		var nOn, nOff int
		for y := 0; y < subH; y++ {
			for x := 0; x < subW; x++ {
				if g.mask[y][x] {
					sOn += cov[y][x]
					nOn++
				} else {
					sOff += cov[y][x]
					nOff++
				}
			}
		}
		var on, off float64
		if nOn > 0 {
			on = sOn / float64(nOn)
		}
		if nOff > 0 {
			off = sOff / float64(nOff)
		}
		var e float64
		for y := 0; y < subH; y++ {
			for x := 0; x < subW; x++ {
				d := cov[y][x] - off
				if g.mask[y][x] {
					d = cov[y][x] - on
				}
				e += d * d
			}
		}
		// Prefer simpler glyphs when the error is practically equal.
		if e < bestErr-1e-9 {
			bestErr = e
			best = Cell{Rune: g.r, Fg: on, Bg: off}
		}
	}
	if best.Rune == ' ' {
		// A space shows only the background; keep its coverage in Bg.
		best.Fg = best.Bg
	}
	return best
}
