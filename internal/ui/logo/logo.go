// SPDX-License-Identifier: MIT

// Package logo draws the chiptales logo in the terminal. The mark is always
// computed from the vector paths of assets/brand/chiptales-mark.svg:
//
//   - sixel:  a real image (8 rows high) on terminals that support Sixel;
//   - blocks: block characters with blended colours (5 rows), the fallback;
//   - ascii:  plain text for files, pipes, --no-color and --ascii.
package logo

import (
	"bytes"
	"fmt"
	"image/color"
	"math"
	"os"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/term"
	"github.com/muesli/termenv"

	"github.com/krichle/chiptales/internal/about"
	"github.com/krichle/chiptales/internal/brand"
	"github.com/krichle/chiptales/internal/ui/sixel"
	"github.com/krichle/chiptales/internal/ui/style"
	"github.com/krichle/chiptales/internal/ui/termquery"
)

// Modes accepted by --logo and CHIPTALES_LOGO.
const (
	Auto   = "auto"
	Sixel  = "sixel"
	Blocks = "blocks"
	ASCII  = "ascii"
)

// ValidMode reports whether s is a known logo mode.
func ValidMode(s string) bool {
	switch s {
	case Auto, Sixel, Blocks, ASCII:
		return true
	}
	return false
}

const (
	sixelRows  = 8
	blockRows  = 5
	textGap    = 3 // columns between the mark and the text
	defaultBgR = 0x0C
)

// DefaultBackground is assumed when the terminal does not report its colour.
var DefaultBackground = color.RGBA{defaultBgR, defaultBgR, defaultBgR, 0xFF}

// queryTerminal is replaced in tests.
var queryTerminal = func(in, out *os.File) termquery.Info {
	cols, rows, err := term.GetSize(out.Fd())
	if err != nil {
		cols, rows = 0, 0
	}
	return termquery.Query(in, out, rows, cols)
}

// isTTY is replaced in tests.
var isTTY = style.IsTerminal

// Options describe where the logo is drawn.
type Options struct {
	Mode    string   // auto, sixel, blocks or ascii
	In, Out *os.File // the terminal, when known; queried only for the big logo
}

func textLines(t *style.Theme) [3]string {
	return [3]string{
		t.Accent.Render(about.Name) + " " + t.Dim.Render(about.Version()),
		// A line of its own is set in sentence case.
		strings.ToUpper(about.Tagline[:1]) + about.Tagline[1:],
		t.Dim.Render(strings.TrimPrefix(about.URL, "https://")),
	}
}

// plan is the resolved way of drawing the mark.
type plan struct {
	kind         string // Sixel, Blocks or ASCII
	bg           color.RGBA
	cellW, cellH int
}

// resolve decides how to draw the mark. The terminal is queried only when
// both standard input and output are terminals and colours are on.
func resolve(t *style.Theme, o Options) plan {
	mode := o.Mode
	if mode == "" {
		mode = Auto
	}
	switch {
	case mode == ASCII:
		return plan{kind: ASCII}
	case mode == Sixel:
		// Forced: draw the image even if colours are off for text.
	case !t.Color:
		return plan{kind: ASCII} // blocks need colours
	case mode == Auto && t.ASCII:
		return plan{kind: ASCII}
	}
	var info termquery.Info
	if o.In != nil && o.Out != nil && isTTY(o.In) && isTTY(o.Out) {
		info = queryTerminal(o.In, o.Out)
	}
	p := plan{kind: Blocks, bg: DefaultBackground}
	if info.HasBackground {
		p.bg = info.Background
	}
	if mode == Sixel || (mode == Auto && info.Sixel && info.CellW > 0) {
		p.kind, p.cellW, p.cellH = Sixel, info.CellW, info.CellH
		if p.cellW <= 0 || p.cellH <= 0 {
			p.cellW, p.cellH = 10, 20 // forced Sixel on a terminal that did not say
		}
	}
	return p
}

// Big returns the large logo with name, version, tagline and repository.
func Big(t *style.Theme, o Options) string {
	switch p := resolve(t, o); p.kind {
	case Sixel:
		return bigSixel(t, p.bg, p.cellW, p.cellH)
	case Blocks:
		return bigBlocks(t, p.bg)
	default:
		return bigASCII(t)
	}
}
func bigASCII(t *style.Theme) string {
	art := [3]string{"=== ===", "### ###", "=== ==="}
	text := textLines(t)
	var b strings.Builder
	for i := range art {
		b.WriteString(" " + art[i] + strings.Repeat(" ", textGap) + text[i] + "\n")
	}
	return b.String()
}

func bigBlocks(t *style.Theme, bg color.RGBA) string {
	m := brand.Official()
	cols := m.Columns(blockRows)
	rows := renderCells(t, m.Blocks(cols, blockRows, t.Limited), bg, true)
	text := textLines(t)
	var b strings.Builder
	for i, row := range rows {
		b.WriteString(" " + row)
		if k := i - (blockRows-3)/2; k >= 0 && k < 3 {
			b.WriteString(strings.Repeat(" ", textGap) + text[k])
		}
		b.WriteString("\n")
	}
	return b.String()
}

// renderCells colours block cells. With blend the coverage is mixed with the
// background; without it every cell is either gold or empty, which keeps the
// tiny one-row mark crisp on any background.
func renderCells(t *style.Theme, cells [][]brand.Cell, bg color.RGBA, blend bool) []string {
	gold := brand.Official().Color
	var out []string
	for _, row := range cells {
		var b strings.Builder
		for _, c := range row {
			fg, bgc := c.Fg, c.Bg
			if !blend {
				fg, bgc = step(fg), step(bgc)
			}
			// Anti-aliasing leaves inner pixels at 254/255; show them as
			// the exact brand colour.
			fg, bgc = snap(fg), snap(bgc)
			const empty = 0.02
			switch {
			case fg < empty && bgc < empty:
				b.WriteString(" ")
			case bgc < empty:
				// Uncovered part: keep the terminal's own background.
				b.WriteString(paint(t, string(c.Rune), brand.Blend(gold, bg, fg), nil, false))
			case fg < empty:
				// Glyph part uncovered: reverse video draws the glyph in the
				// terminal's own background on a gold cell.
				b.WriteString(paint(t, string(c.Rune), brand.Blend(gold, bg, bgc), nil, true))
			default:
				bc := brand.Blend(gold, bg, bgc)
				b.WriteString(paint(t, string(c.Rune), brand.Blend(gold, bg, fg), &bc, false))
			}
		}
		out = append(out, b.String())
	}
	return out
}

// paint colours one glyph. In 24-bit mode the escape sequence is written
// directly so the brand gold stays exact (lipgloss rounds a channel down);
// other profiles use lipgloss' nearest-colour conversion.
func paint(t *style.Theme, s string, fg color.RGBA, bg *color.RGBA, reverse bool) string {
	if t.Profile == termenv.TrueColor {
		seq := fmt.Sprintf("38;2;%d;%d;%d", fg.R, fg.G, fg.B)
		if bg != nil {
			seq += fmt.Sprintf(";48;2;%d;%d;%d", bg.R, bg.G, bg.B)
		}
		if reverse {
			seq += ";7"
		}
		return "\x1b[" + seq + "m" + s + "\x1b[0m"
	}
	st := t.Renderer().NewStyle().Foreground(lipgloss.Color(brand.Hex(fg))).Reverse(reverse)
	if bg != nil {
		st = st.Background(lipgloss.Color(brand.Hex(*bg)))
	}
	return st.Render(s)
}

func snap(v float64) float64 {
	if v > 0.98 {
		return 1
	}
	return v
}

func step(v float64) float64 {
	if v >= 0.5 {
		return 1
	}
	return 0
}

// bigSixel draws the mark as an image of exactly 8 cell rows and writes the
// text to its right using cursor movements.
func bigSixel(t *style.Theme, bg color.RGBA, cellW, cellH int) string {
	m := brand.Official()
	h := sixelRows * cellH
	cols := int(math.Ceil(m.Aspect() * float64(h) / float64(cellW)))
	img := MarkImage(m, cols*cellW, h, bg)

	var b bytes.Buffer
	// Make room first so drawing the image never scrolls the screen.
	b.WriteString(strings.Repeat("\n", sixelRows))
	fmt.Fprintf(&b, "\x1b[%dA", sixelRows)
	b.WriteString("\x1b7")   // save cursor
	b.WriteString("\x1b[1C") // one column of margin, like all other output
	_ = sixel.Encode(&b, img)
	text := textLines(t)
	for i, line := range text {
		// Text on rows 3 to 5, three columns right of the image.
		fmt.Fprintf(&b, "\x1b8\x1b[%dB\x1b[%dC%s", 2+i, 1+cols+textGap, line)
	}
	fmt.Fprintf(&b, "\x1b8\x1b[%dB", sixelRows) // continue below the logo
	return b.String()
}

// shades is the number of coverage levels in the Sixel palette.
const shades = 32

// MarkImage rasterises the mark into a palette image: transparent where
// the mark is absent, otherwise one of 32 shades between background and gold.
func MarkImage(m *brand.Mark, w, h int, bg color.RGBA) *sixel.Image {
	cov := m.Coverage(w, h)
	img := &sixel.Image{W: w, H: h, Pix: make([]int, w*h)}
	index := map[int]int{}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			a := cov.AlphaAt(x, y).A
			if a == 0 {
				img.Pix[y*w+x] = sixel.Transparent
				continue
			}
			level := int(math.Ceil(float64(a) / 255 * shades))
			p, ok := index[level]
			if !ok {
				p = len(img.Palette)
				index[level] = p
				img.Palette = append(img.Palette, brand.Blend(m.Color, bg, float64(level)/shades))
			}
			img.Pix[y*w+x] = p
		}
	}
	return img
}

// Banner returns the one-line header of ordinary commands: the mark one row
// high, the program name, then grey details, and a thin rule below. On
// Sixel terminals the mark is a small image; browse passes Mode: Blocks
// because images do not survive its screen redraws.
func Banner(t *style.Theme, o Options, details ...string) string {
	var mark string
	switch p := resolve(t, o); p.kind {
	case Sixel:
		mark = inlineSixel(p.bg, p.cellW, p.cellH)
	case Blocks:
		m := brand.Official()
		mark = renderCells(t, m.Blocks(m.Columns(1), 1, t.Limited), p.bg, false)[0]
	default:
		mark = "■"
		if t.ASCII || o.Mode == ASCII {
			mark = "#"
		}
	}
	line := " " + mark + "  " + t.Accent.Render(about.Name)
	var parts []string
	for _, d := range details {
		if d != "" {
			parts = append(parts, d)
		}
	}
	if len(parts) > 0 {
		sep := " " + t.G.Dot + " "
		line += t.Dim.Render(sep + strings.Join(parts, sep))
	}
	rule := "─"
	if t.ASCII {
		rule = "-"
	}
	return line + "\n" + t.Dim.Render(strings.Repeat(rule, t.Width)) + "\n"
}

// inlineSixel draws the mark one cell row high at the cursor and leaves the
// cursor right after it on the same line.
func inlineSixel(bg color.RGBA, cellW, cellH int) string {
	m := brand.Official()
	cols := int(math.Ceil(m.Aspect() * float64(cellH) / float64(cellW)))
	var b bytes.Buffer
	// Make sure a line exists below, so the image cannot scroll the screen
	// and invalidate the saved cursor position.
	b.WriteString("\n\x1b[1A")
	fmt.Fprintf(&b, "\x1b[%dG", 2) // column 2: one column of margin
	b.WriteString("\x1b7")
	_ = sixel.Encode(&b, MarkImage(m, cols*cellW, cellH, bg))
	fmt.Fprintf(&b, "\x1b8\x1b[%dC", cols)
	return b.String()
}
