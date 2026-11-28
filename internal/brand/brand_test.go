// SPDX-License-Identifier: MIT

package brand

import (
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOfficialMark(t *testing.T) {
	m := Official()
	if m.MinX != 14 || m.MinY != 24 || m.W != 92 || m.H != 73 {
		t.Errorf("view box = %v %v %v %v", m.MinX, m.MinY, m.W, m.H)
	}
	if m.Color != Gold {
		t.Errorf("colour = %v, want #D9A42B", m.Color)
	}
	var closes int
	for _, s := range m.Segs {
		if s.Op == 'Z' {
			closes++
		}
	}
	if closes != 6 {
		t.Errorf("mark has %d closed shapes, want 6 (3 bands x 2 halves)", closes)
	}
	// The embedded file is the one in the repository.
	disk, err := os.ReadFile(filepath.Join("..", "..", "assets", "brand", "chiptales-mark.svg"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(disk), "M63.5 24L98 30") {
		t.Error("assets/brand/chiptales-mark.svg is not the official geometry")
	}
}

func TestParseErrors(t *testing.T) {
	for _, svg := range []string{
		`<svg><path d="M0 0"/></svg>`,
		`<svg viewBox="0 0 1"><path d="M0 0"/></svg>`,
		`<svg viewBox="0 0 1 1"><path d="M0 0 C1 1 2 2 3 3"/></svg>`,
		`<svg viewBox="0 0 1 1"><path d="M0"/></svg>`,
	} {
		if _, err := Parse([]byte(svg)); err == nil {
			t.Errorf("Parse(%s) should fail", svg)
		}
	}
}

func TestCoverage(t *testing.T) {
	m := Official()
	img := m.Coverage(92, 73) // one pixel per unit
	at := func(x, y float64) uint8 { return img.AlphaAt(int(x-m.MinX), int(y-m.MinY)).A }
	tests := []struct {
		name string
		x, y float64
		on   bool
	}{
		{"middle of the left middle band", 35, 60, true},
		{"middle of the right top band", 80, 36, true},
		{"centre gap", 60, 60, false},
		{"cut between top and middle band", 80, 46.5, false},
		{"above the outer top edge", 104, 25, false},
		{"bottom right band", 90, 88, true},
	}
	for _, tt := range tests {
		a := at(tt.x, tt.y)
		if (a > 200) != tt.on || (a > 0 && a < 200) {
			t.Errorf("%s: coverage %d, want on=%v", tt.name, a, tt.on)
		}
	}
}

func TestBlend(t *testing.T) {
	bg := color.RGBA{0x0C, 0x0C, 0x0C, 0xFF}
	if Blend(Gold, bg, 0) != bg || Blend(Gold, bg, 1) != Gold {
		t.Error("blend ends are wrong")
	}
	half := Blend(color.RGBA{255, 255, 255, 255}, color.RGBA{0, 0, 0, 255}, 0.5)
	// 50 % linear light is about 188 in sRGB, not 128.
	if half.R < 185 || half.R > 190 {
		t.Errorf("linear blend of white and black = %d", half.R)
	}
	if Hex(Gold) != "#D9A42B" {
		t.Errorf("Hex = %s", Hex(Gold))
	}
}

func TestBlocks(t *testing.T) {
	m := Official()
	rows := 4
	cols := m.Columns(rows)
	if cols != 11 {
		t.Errorf("columns for 4 rows = %d, want 11", cols)
	}
	cells := m.Blocks(cols, rows, false)
	if len(cells) != rows || len(cells[0]) != cols {
		t.Fatalf("size %dx%d", len(cells), len(cells[0]))
	}
	// The centre column falls into the gap between the halves.
	mid := cols / 2
	for r := 0; r < rows; r++ {
		c := cells[r][mid]
		if c.Fg > 0.6 && c.Bg > 0.6 {
			t.Errorf("row %d: centre cell is solid (%+v), the gap is lost", r, c)
		}
	}
	// Bands are solid somewhere in every row.
	for r := 0; r < rows; r++ {
		solid := false
		for _, c := range cells[r] {
			if c.Fg > 0.9 || c.Bg > 0.9 {
				solid = true
			}
		}
		if !solid {
			t.Errorf("row %d has no solid gold", r)
		}
	}
	// Left and right halves mirror each other.
	for r := 0; r < rows; r++ {
		for c := 0; c < cols/2; c++ {
			l, rr := cells[r][c], cells[r][cols-1-c]
			if abs(l.Fg+l.Bg-rr.Fg-rr.Bg) > 0.35 {
				t.Errorf("row %d col %d: halves differ (%+v vs %+v)", r, c, l, rr)
			}
		}
	}
}

func TestBlocksSafeGlyphs(t *testing.T) {
	m := Official()
	for _, row := range m.Blocks(m.Columns(5), 5, true) {
		for _, c := range row {
			if !strings.ContainsRune(" ▀▌", c.Rune) {
				t.Fatalf("safe rendering used %q, which classic console fonts lack", c.Rune)
			}
		}
	}
	full := map[rune]bool{}
	for _, row := range m.Blocks(m.Columns(5), 5, false) {
		for _, c := range row {
			full[c.Rune] = true
		}
	}
	if len(full) <= 3 {
		t.Errorf("full rendering should use finer glyphs too, got %v", full)
	}
}

func abs(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}
