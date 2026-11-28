// SPDX-License-Identifier: MIT

// Package style holds the look of chiptales: colours, line-drawing glyphs
// (Unicode or ASCII) and terminal width detection.
package style

import (
	"io"
	"os"
	"runtime"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/term"
	"github.com/muesli/termenv"
)

// Glyphs are the characters used for trees, boxes and bit lists.
type Glyphs struct {
	Branch, Last, Pipe, Space string
	Yes, No, Arrow, Dot       string
	Ellipsis                  string
}

var unicodeGlyphs = Glyphs{
	Branch: "├─ ", Last: "└─ ", Pipe: "│  ", Space: "   ",
	Yes: "✓", No: "✗", Arrow: "→", Dot: "·", Ellipsis: "…",
}

var asciiGlyphs = Glyphs{
	Branch: "|- ", Last: "`- ", Pipe: "|  ", Space: "   ",
	Yes: "[x]", No: "[ ]", Arrow: "->", Dot: "-", Ellipsis: "~",
}

// Theme bundles everything that depends on the output capabilities.
type Theme struct {
	Color bool
	ASCII bool
	// Limited marks the classic Windows console, whose fonts lack many
	// symbols; only basic block and box characters are used there.
	Limited bool
	Width   int
	G       Glyphs
	// Profile is the colour profile of the output (TrueColor, ANSI256, Ascii).
	Profile termenv.Profile
	r       *lipgloss.Renderer

	// The palette follows docs/brand.md: labels in the default colour,
	// values bold, secondary information grey, warnings gold, "OK" marks
	// muted green. Gold is the one accent (prompt, selection).
	Title, Tag, Name, Value, Meaning, Desc, Hex, Warn, Dim, OK, Bad, Accent lipgloss.Style
	Gold, Box                                                               lipgloss.Style
}

// Brand colours (docs/brand.md).
const (
	gold  = lipgloss.Color("#D9A42B")
	grey  = lipgloss.Color("#8A867F")
	green = lipgloss.Color("#4F7A28")
)

// Options select the theme.
type Options struct {
	NoColor bool // --no-color or NO_COLOR
	ASCII   bool // --ascii
	Width   int  // 0 = detect
	// ForceColor keeps colours on even when w is not a terminal (tests).
	ForceColor bool
}

// IsTerminal reports whether f is an interactive terminal.
func IsTerminal(f *os.File) bool { return term.IsTerminal(f.Fd()) }

// New builds a theme for writing to w. Colour and Unicode are turned off
// automatically when w is not a terminal that supports them.
func New(w io.Writer, o Options) *Theme {
	t := &Theme{Color: !o.NoColor, ASCII: o.ASCII, Width: o.Width}
	f, isFile := w.(*os.File)
	tty := isFile && term.IsTerminal(f.Fd())
	if !tty && !o.ForceColor {
		t.Color = false
	}
	if t.Width == 0 {
		t.Width = 80
		if tty {
			if wd, _, err := term.GetSize(f.Fd()); err == nil && wd > 0 {
				t.Width = wd
			}
		}
	}
	if t.Width < 60 {
		t.Width = 60
	}
	t.r = lipgloss.NewRenderer(w)
	if t.Color {
		if o.ForceColor {
			t.r.SetColorProfile(termenv.TrueColor)
		} else if tty && !legacyConsole(f) {
			t.r.SetColorProfile(colorProfile())
		} else {
			// A console without escape sequence support gets plain ASCII text.
			t.Color, t.ASCII = false, true
		}
	}
	if !t.Color {
		// Without colours (--no-color, NO_COLOR, a file or a pipe) the
		// output is plain ASCII.
		t.r.SetColorProfile(termenv.Ascii)
		t.ASCII = true
	}
	t.Profile = t.r.ColorProfile()
	t.Limited = classicConsole()
	t.G = unicodeGlyphs
	if t.Limited {
		// Check marks are missing from Consolas; these two are not.
		t.G.Yes, t.G.No = "√", "×"
	}
	if t.ASCII {
		t.G = asciiGlyphs
	}
	t.styles()
	return t
}

func (t *Theme) styles() {
	s := t.r.NewStyle
	t.Title = s().Bold(true)  // section headings
	t.Accent = s().Bold(true) // subheadings and the name in the logo
	t.Tag = s()
	t.Name = s()
	t.Value = s().Bold(true)
	t.Meaning = s()
	t.Desc = s().Foreground(grey)
	t.Hex = s().Foreground(grey)
	t.Dim = s().Foreground(grey)
	t.Warn = s().Foreground(gold)
	t.OK = s().Foreground(green)
	t.Bad = s().Foreground(grey)
	t.Gold = s().Foreground(gold)
	// Square corners: the brand has no rounded shapes.
	border := lipgloss.NormalBorder()
	if t.ASCII {
		border = lipgloss.Border{Top: "-", Bottom: "-", Left: "|", Right: "|", TopLeft: "+", TopRight: "+", BottomLeft: "+", BottomRight: "+"}
	}
	t.Box = s().Border(border).BorderForeground(grey).Padding(0, 1)
}

// WithWidth returns a copy of the theme for a different width, keeping the
// colour decision of the original output.
func (t *Theme) WithWidth(width int) *Theme {
	c := *t
	c.Width = width
	return &c
}

// Renderer returns the lipgloss renderer bound to the output.
func (t *Theme) Renderer() *lipgloss.Renderer { return t.r }

// classicConsole reports the Windows console host (conhost): Windows without
// Windows Terminal (WT_SESSION) or another terminal program (TERM_PROGRAM).
func classicConsole() bool {
	return runtime.GOOS == "windows" && os.Getenv("WT_SESSION") == "" && os.Getenv("TERM_PROGRAM") == ""
}

// colorProfile picks 24-bit colour where the terminal supports it; the logo
// blends shades of gold that 256 colours approximate poorly. The Windows
// console has supported 24-bit colour since Windows 10.
func colorProfile() termenv.Profile {
	ct := strings.ToLower(os.Getenv("COLORTERM"))
	if ct == "truecolor" || ct == "24bit" || os.Getenv("WT_SESSION") != "" || runtime.GOOS == "windows" {
		return termenv.TrueColor
	}
	return termenv.ANSI256
}

// Section returns a section heading spanning the width: the title in bold
// on a thin grey rule.
func (t *Theme) Section(title string) string {
	rule := "─"
	if t.ASCII {
		rule = "-"
	}
	n := t.Width - lipgloss.Width(title) - 4
	if n < 3 {
		n = 3
	}
	return t.Dim.Render(rule+rule) + " " + t.Title.Render(title) + " " + t.Dim.Render(strings.Repeat(rule, n))
}

// Wrap breaks text into lines of at most width display cells.
func Wrap(text string, width int) []string {
	if width < 20 {
		width = 20
	}
	var lines []string
	for _, para := range strings.Split(text, "\n") {
		words := strings.Fields(para)
		line := ""
		for _, w := range words {
			switch {
			case line == "":
				line = w
			case lipgloss.Width(line)+1+lipgloss.Width(w) <= width:
				line += " " + w
			default:
				lines = append(lines, line)
				line = w
			}
		}
		lines = append(lines, line)
	}
	return lines
}
