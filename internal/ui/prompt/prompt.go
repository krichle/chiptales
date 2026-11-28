// SPDX-License-Identifier: MIT

// Package prompt reads one command line in a terminal and helps while the
// user types: matching suggestions below the line, the rest of the selected
// one in grey after the cursor, and a short usage hint. What to suggest is up
// to the caller; this package only draws and handles the keys.
package prompt

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/krichle/chiptales/internal/ui/style"
)

// Item is one suggestion.
type Item struct {
	Text string // shown in the list, e.g. "summary" or "card.xml"
	Note string // a short explanation next to it
	Line string // the whole input line after choosing the item
}

// Hints is what the prompt shows below the input line.
type Hints struct {
	Usage string // how the command being typed is used, or why nothing matches
	Items []Item
}

// Options configure Read.
type Options struct {
	Prompt   string
	Complete func(line string) Hints
	History  []string // earlier lines, oldest first
}

// ErrExit is returned when the user leaves with Ctrl+C or Ctrl+D on an
// empty line.
var ErrExit = errors.New("prompt: exit")

// maxItems is how many suggestions are visible at once; the list scrolls.
const maxItems = 8

// Read shows the prompt on out, reads keys from in and returns the entered
// line. When it returns, only the prompt and the line stay on the screen.
func Read(in, out *os.File, t *style.Theme, o Options) (string, error) {
	p := tea.NewProgram(newModel(t, o), tea.WithInput(in), tea.WithOutput(out))
	res, err := p.Run()
	if err != nil {
		return "", err
	}
	m := res.(*model)
	if m.exit {
		return "", ErrExit
	}
	return m.ti.Value(), nil
}

type model struct {
	ti       textinput.Model
	t        *style.Theme
	complete func(string) Hints
	history  []string

	hints    Hints
	hintsFor string // the line the hints were computed for
	computed bool
	sel      int  // selected suggestion
	moved    bool // the user picked a suggestion with the arrow keys
	open     bool // the suggestion list is visible
	hist     int  // position in history while browsing it, -1 otherwise
	draft    string
	width    int
	done     bool // Enter: the line is final
	exit     bool
}

func newModel(t *style.Theme, o Options) *model {
	ti := textinput.New()
	ti.Prompt = o.Prompt
	ti.PromptStyle = t.Gold
	ti.PlaceholderStyle = t.Dim
	ti.CompletionStyle = t.Dim
	// Without colours the grey rest of a suggestion would look typed.
	ti.ShowSuggestions = t.Color
	// Tab and the arrows belong to the suggestion list, not to textinput.
	ti.KeyMap.AcceptSuggestion.SetEnabled(false)
	ti.KeyMap.NextSuggestion.SetEnabled(false)
	ti.KeyMap.PrevSuggestion.SetEnabled(false)
	ti.Focus()
	complete := o.Complete
	if complete == nil {
		complete = func(string) Hints { return Hints{} }
	}
	m := &model{ti: ti, t: t, complete: complete, history: o.History, hist: -1}
	m.refresh()
	return m
}

func (m *model) Init() tea.Cmd { return textinput.Blink }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.ti.Width = max(10, msg.Width-lipgloss.Width(m.ti.Prompt)-1)
		return m, nil
	case tea.KeyMsg:
		if cmd, handled := m.key(msg); handled {
			return m, cmd
		}
	}
	before := m.ti.Value()
	var cmd tea.Cmd
	m.ti, cmd = m.ti.Update(msg)
	if m.ti.Value() != before {
		m.hist, m.moved, m.sel = -1, false, 0
		m.open = m.ti.Value() != ""
	}
	m.refresh()
	return m, cmd
}

// key handles the keys that drive the suggestions and history; everything
// else edits the line.
func (m *model) key(msg tea.KeyMsg) (tea.Cmd, bool) {
	switch msg.String() {
	case "ctrl+c":
		if m.ti.Value() != "" {
			m.setLine("")
			m.open = false
			return nil, true
		}
		m.exit = true
		return tea.Quit, true
	case "ctrl+d":
		if m.ti.Value() == "" {
			m.exit = true
			return tea.Quit, true
		}
	case "enter":
		if it, ok := m.selected(); ok && m.moved {
			m.accept(it)
			return nil, true
		}
		m.done = true
		return tea.Quit, true
	case "tab":
		if !m.open || !m.atEnd() {
			m.open = true
			m.ti.CursorEnd()
			m.refresh()
			return nil, true
		}
		if it, ok := m.selected(); ok {
			m.accept(it)
		}
		return nil, true
	case "shift+tab":
		m.move(-1)
		return nil, true
	case "up", "down":
		d := 1
		if msg.String() == "up" {
			d = -1
		}
		if m.hist < 0 && m.listShown() {
			m.move(d)
		} else {
			m.browse(d)
		}
		return nil, true
	case "right", "end":
		if it, ok := m.selected(); ok && m.atEnd() && m.ghost(it) {
			m.accept(it)
			return nil, true
		}
	case "esc":
		if m.open {
			m.open = false
		} else {
			m.setLine("")
		}
		m.refresh()
		return nil, true
	}
	return nil, false
}

// refresh recomputes the suggestions when the line changed and tells
// textinput which one to show in grey after the cursor.
func (m *model) refresh() {
	v := m.ti.Value()
	if !m.computed || v != m.hintsFor {
		m.hints, m.hintsFor, m.computed = m.complete(v), v, true
		if m.sel >= len(m.hints.Items) {
			m.sel = 0
		}
	}
	if it, ok := m.selected(); ok && m.listShown() {
		m.ti.SetSuggestions([]string{it.Line})
	} else {
		m.ti.SetSuggestions(nil)
	}
}

func (m *model) selected() (Item, bool) {
	if m.sel < 0 || m.sel >= len(m.hints.Items) {
		return Item{}, false
	}
	return m.hints.Items[m.sel], true
}

func (m *model) listShown() bool {
	return m.open && m.atEnd() && len(m.hints.Items) > 0
}

func (m *model) atEnd() bool {
	return m.ti.Position() == len([]rune(m.ti.Value()))
}

// ghost reports whether the item continues what is typed, so its rest can be
// shown and taken with the right arrow.
func (m *model) ghost(it Item) bool {
	v := m.ti.Value()
	return len(it.Line) > len(v) && strings.HasPrefix(strings.ToLower(it.Line), strings.ToLower(v))
}

func (m *model) move(d int) {
	n := len(m.hints.Items)
	if n == 0 {
		return
	}
	m.sel = (m.sel + d + n) % n
	m.moved = true
	m.refresh()
}

// accept puts the item into the line and shows what can follow it.
func (m *model) accept(it Item) {
	m.setLine(it.Line)
	m.open = true
	m.refresh()
}

func (m *model) setLine(s string) {
	m.ti.SetValue(s)
	m.ti.CursorEnd()
	m.sel, m.moved, m.hist = 0, false, -1
}

// browse walks through earlier lines; d is -1 for older, +1 for newer.
func (m *model) browse(d int) {
	n := len(m.history)
	switch {
	case n == 0:
		return
	case m.hist < 0 && d < 0:
		m.draft, m.hist = m.ti.Value(), n-1
	case m.hist < 0:
		return
	default:
		m.hist += d
	}
	if m.hist < 0 {
		m.hist = 0
	}
	line := m.draft
	if m.hist >= n {
		m.hist = -1
	} else {
		line = m.history[m.hist]
	}
	m.ti.SetValue(line)
	m.ti.CursorEnd()
	m.sel, m.moved, m.open = 0, false, false
	m.refresh()
}

func (m *model) View() string {
	if m.done || m.exit {
		// The final frame stays on the screen; the program's output follows
		// on the next line (the renderer clears the last, empty line).
		return m.ti.PromptStyle.Render(m.ti.Prompt) + m.ti.Value() + "\n"
	}
	var b strings.Builder
	b.WriteString(m.ti.View())
	for _, l := range m.hintLines() {
		b.WriteString("\n")
		if m.width > 0 {
			l = ansi.Truncate(l, m.width-1, m.t.G.Ellipsis)
		}
		b.WriteString(l)
	}
	return b.String()
}

// marker points at the selected suggestion; the classic console's fonts
// lack "›".
func (m *model) marker() string {
	if m.t.ASCII || m.t.Limited {
		return ">"
	}
	return "›"
}

func (m *model) hintLines() []string {
	dot := " " + m.t.G.Dot + " "
	up, updown := "↑", "↑↓"
	if m.t.ASCII {
		up, updown = "Up", "Up/Down"
	}
	if !m.open {
		if m.ti.Value() == "" {
			return []string{"  " + m.t.Dim.Render("Tab suggests commands"+dot+up+" earlier commands"+dot+"exit closes the window")}
		}
		return nil
	}
	var lines []string
	if m.hints.Usage != "" {
		lines = append(lines, "  "+m.t.Desc.Render(m.hints.Usage))
	}
	items := m.hints.Items
	if len(items) == 0 || !m.atEnd() {
		return lines
	}
	colW := 0
	for _, it := range items {
		colW = max(colW, lipgloss.Width(it.Text))
	}
	colW = min(colW, 32)
	top := 0
	if m.sel >= maxItems {
		top = m.sel - maxItems + 1
	}
	marker := m.marker()
	for i := top; i < len(items) && i < top+maxItems; i++ {
		it := items[i]
		text := ansi.Truncate(it.Text, colW, m.t.G.Ellipsis)
		pad := strings.Repeat(" ", colW-lipgloss.Width(text))
		if i == m.sel {
			lines = append(lines, "  "+m.t.Gold.Render(marker+" "+text)+pad+"  "+m.t.Desc.Render(it.Note))
		} else {
			lines = append(lines, "    "+m.t.Name.Render(text)+pad+"  "+m.t.Desc.Render(it.Note))
		}
	}
	keys := "Tab completes" + dot + updown + " chooses" + dot + "Esc hides"
	if len(items) > maxItems {
		keys = fmt.Sprintf("%d/%d", m.sel+1, len(items)) + dot + keys
	}
	return append(lines, "  "+m.t.Dim.Render(keys))
}
