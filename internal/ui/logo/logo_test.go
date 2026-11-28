// SPDX-License-Identifier: MIT

package logo

import (
	"bytes"
	"image/color"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"

	"github.com/krichle/chiptales/internal/brand"
	"github.com/krichle/chiptales/internal/ui/sixel"
	"github.com/krichle/chiptales/internal/ui/style"
	"github.com/krichle/chiptales/internal/ui/termquery"
)

func theme(colour, ascii bool) *style.Theme {
	return style.New(&bytes.Buffer{}, style.Options{ForceColor: colour, NoColor: !colour, ASCII: ascii, Width: 80})
}

// fakeTerminal makes Big believe it talks to a terminal that answers info.
func fakeTerminal(t *testing.T, info termquery.Info) Options {
	t.Helper()
	oldTTY, oldQuery := isTTY, queryTerminal
	isTTY = func(*os.File) bool { return true }
	queryTerminal = func(in, out *os.File) termquery.Info { return info }
	t.Cleanup(func() { isTTY, queryTerminal = oldTTY, oldQuery })
	return Options{Mode: Auto, In: os.Stdin, Out: os.Stdout}
}

var reEsc = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func plain(s string) string { return reEsc.ReplaceAllString(s, "") }

func TestBigASCII(t *testing.T) {
	for _, tt := range []struct {
		name string
		th   *style.Theme
		mode string
	}{
		{"no colour", theme(false, false), Auto},
		{"--ascii", theme(true, true), Auto},
		{"forced ascii", theme(true, false), ASCII},
		{"blocks need colour", theme(false, false), Blocks},
	} {
		out := plain(Big(tt.th, Options{Mode: tt.mode}))
		lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
		if len(lines) != 3 || !strings.HasPrefix(lines[0], " === ===") || !strings.Contains(lines[1], "### ###   Read-only chip card decoder") ||
			!strings.Contains(lines[2], "github.com/krichle/chiptales") {
			t.Errorf("%s: ASCII logo =\n%s", tt.name, out)
		}
	}
}

func TestBigBlocks(t *testing.T) {
	out := Big(theme(true, false), Options{Mode: Auto})
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) != blockRows {
		t.Fatalf("block logo has %d lines, want %d", len(lines), blockRows)
	}
	// Text sits on the middle three rows, right of the mark.
	if !strings.Contains(plain(lines[1]), "chiptales") || !strings.Contains(plain(lines[2]), "Read-only chip card decoder") ||
		!strings.Contains(plain(lines[3]), "github.com/krichle/chiptales") {
		t.Errorf("text rows wrong:\n%s", plain(out))
	}
	if strings.Contains(plain(lines[0]), "chiptales") || strings.Contains(plain(lines[4]), "chiptales") {
		t.Error("first and last rows hold only the mark")
	}
	if !regexp.MustCompile("38;2;217;164;43[;m]").MatchString(out) {
		t.Error("full coverage must use the brand gold #D9A42B in 24-bit colour")
	}
	if strings.Contains(out, "\x1bP") {
		t.Error("block logo must not contain Sixel data")
	}
}

func TestBigSixel(t *testing.T) {
	o := fakeTerminal(t, termquery.Info{Answered: true, Sixel: true, CellW: 10, CellH: 20})
	out := Big(theme(true, false), o)
	if !strings.HasPrefix(out, strings.Repeat("\n", 8)+"\x1b[8A\x1b7\x1b[1C\x1bP0;1;0q\"1;1;") {
		t.Errorf("Sixel logo must reserve 8 rows, save the cursor and start the image: %q", out[:min(60, len(out))])
	}
	// 8 rows x 20 px = 160 px high; width = ceil(92/73*160/10) = 21 cells = 210 px.
	if !strings.Contains(out, "\"1;1;210;160#") {
		t.Errorf("raster attributes wrong: %q", out[:min(80, len(out))])
	}
	for i, want := range []string{"chiptales", "Read-only chip card decoder", "github.com/krichle/chiptales"} {
		pos := "\x1b8\x1b[" + string(rune('2'+i)) + "B\x1b[25C"
		k := strings.Index(out, pos)
		if k < 0 || !strings.Contains(plain(out[k:]), want) {
			t.Errorf("text line %d not placed at row %d, column 26", i+1, 3+i)
		}
	}
	if !strings.HasSuffix(out, "\x1b8\x1b[8B") {
		t.Errorf("cursor must end below the logo: %q", out[len(out)-20:])
	}
}

func TestAutoFallsBackToBlocks(t *testing.T) {
	for _, info := range []termquery.Info{
		{Answered: true},                       // conhost, older Windows Terminal
		{Answered: true, Sixel: true},          // Sixel but no cell size
		{},                                     // no answer at all
		{Answered: true, CellW: 10, CellH: 20}, // sizes but no Sixel
	} {
		o := fakeTerminal(t, info)
		if out := Big(theme(true, false), o); strings.Contains(out, "\x1bP") {
			t.Errorf("%+v: expected blocks, got Sixel", info)
		}
	}
}

func TestForcedSixelWithoutAnswer(t *testing.T) {
	out := Big(theme(false, false), Options{Mode: Sixel})
	if !strings.Contains(out, "\x1bP0;1;0q\"1;1;210;160") {
		t.Errorf("forced Sixel must use the default 10x20 cell: %q", out[:min(80, len(out))])
	}
}

func TestBackgroundFromTerminal(t *testing.T) {
	light := color.RGBA{0xFF, 0xFF, 0xFF, 0xFF}
	o := fakeTerminal(t, termquery.Info{Answered: true, Background: light, HasBackground: true})
	out := Big(theme(true, false), o)
	// Partly covered edges are blended towards white, so some colour must
	// be lighter than the gold.
	if !regexp.MustCompile(`38;2;2[2-5][0-9];`).MatchString(out) {
		t.Error("edges should blend with the reported light background")
	}
}

func TestMarkImage(t *testing.T) {
	m := brand.Official()
	img := MarkImage(m, 92, 73, DefaultBackground)
	if len(img.Palette) == 0 || len(img.Palette) > 32 {
		t.Fatalf("palette has %d colours, want 1..32", len(img.Palette))
	}
	at := func(x, y int) int { return img.Pix[(y)*img.W+x] }
	if at(46, 40) != sixel.Transparent { // centre gap
		t.Error("the gap between the halves must be transparent")
	}
	if p := at(20, 36); p == sixel.Transparent || img.Palette[p] != brand.Gold { // inside a band
		t.Error("a fully covered pixel must be exactly the brand gold")
	}
	var b bytes.Buffer
	if err := sixel.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
}

func TestBanner(t *testing.T) {
	tests := []struct {
		name string
		th   *style.Theme
		mark string
	}{
		{"ascii", theme(false, true), " #  chiptales"},
		{"no colour is ASCII", theme(false, false), " #  chiptales"},
	}
	for _, tt := range tests {
		out := Banner(tt.th, Options{}, "summary", "card.xml", "", "PAN masked")
		lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
		if len(lines) != 2 || !strings.HasPrefix(lines[0], tt.mark) || lipgloss.Width(lines[1]) != 80 {
			t.Errorf("%s banner =\n%s", tt.name, out)
		}
		if !strings.Contains(lines[0], "summary") || !strings.Contains(lines[0], "card.xml") || !strings.Contains(lines[0], "PAN masked") {
			t.Errorf("%s banner lacks details: %q", tt.name, lines[0])
		}
	}
	coloured := Banner(theme(true, false), Options{}, "sw")
	if !regexp.MustCompile("38;2;217;164;43[;m]").MatchString(coloured) || !strings.Contains(plain(coloured), "chiptales · sw") {
		t.Errorf("coloured banner = %q", coloured)
	}
}

func TestBannerSixel(t *testing.T) {
	o := fakeTerminal(t, termquery.Info{Answered: true, Sixel: true, CellW: 10, CellH: 20})
	out := Banner(theme(true, false), o, "summary", "card.xml", "PAN masked")
	// One row high: 20 px; ceil(92/73*20/10) = 3 cells = 30 px wide.
	if !strings.Contains(out, "\n\x1b[1A\x1b[2G\x1b7\x1bP0;1;0q\"1;1;30;20") {
		t.Errorf("inline image missing or not one row high: %q", out[:min(80, len(out))])
	}
	if !strings.Contains(out, "\x1b8\x1b[3C") || !strings.Contains(plain(out), "chiptales · summary · card.xml · PAN masked") {
		t.Errorf("text must follow the image on the same line: %q", plain(out))
	}
	// browse forces blocks: no image even on a Sixel terminal.
	if strings.Contains(Banner(theme(true, false), Options{Mode: Blocks, In: os.Stdin, Out: os.Stdout}, "browse"), "\x1bP") {
		t.Error("blocks mode must not emit Sixel")
	}
}

func TestValidMode(t *testing.T) {
	for _, m := range []string{"auto", "sixel", "blocks", "ascii"} {
		if !ValidMode(m) {
			t.Errorf("%s should be valid", m)
		}
	}
	if ValidMode("png") || ValidMode("") {
		t.Error("unknown modes must be rejected")
	}
}
