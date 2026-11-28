// SPDX-License-Identifier: MIT

// Package browse is the interactive tree view (chiptales browse).
package browse

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/krichle/chiptales/internal/about"
	"github.com/krichle/chiptales/internal/atr"
	"github.com/krichle/chiptales/internal/card"
	"github.com/krichle/chiptales/internal/redact"
	"github.com/krichle/chiptales/internal/ui/logo"
	"github.com/krichle/chiptales/internal/ui/render"
	"github.com/krichle/chiptales/internal/ui/style"
)

var atrParse = atr.Parse

// Run starts the interactive view and returns when the user quits. source
// is the file name shown in the banner.
func Run(c *card.Card, t *style.Theme, m *redact.Masker, raw bool, source string) error {
	_, err := tea.NewProgram(newModel(c, t, m, raw, source), tea.WithAltScreen()).Run()
	return err
}

type model struct {
	theme   *style.Theme
	root    *item
	rows    []row
	cursor  int
	offset  int
	width   int
	height  int
	detail  viewport.Model
	search  textinput.Model
	typing  bool
	query   string
	matches []*item
	status  string
	banner  string
}

func newModel(c *card.Card, t *style.Theme, m *redact.Masker, raw bool, source string) *model {
	b := &builder{theme: t, m: m, raw: raw}
	ti := textinput.New()
	ti.Prompt = "/"
	ti.Placeholder = "tag, name or value"
	md := &model{theme: t, root: b.build(c), search: ti, width: 100, height: 30}
	md.detail = viewport.New(40, 20)
	md.banner = logo.Banner(t, logo.Options{Mode: logo.Blocks}, "browse", m.Apply(source), render.PrivacyLabel(m.Mode()))
	md.refresh()
	return md
}

func (m *model) Init() tea.Cmd { return nil }

func (m *model) treeWidth() int { return m.width * 45 / 100 }

func (m *model) bodyHeight() int {
	h := m.height - 5 // banner (2) + blank + footer + spare line
	if h < 3 {
		h = 3
	}
	return h
}

func (m *model) refresh() {
	var sel *item
	if m.cursor < len(m.rows) {
		sel = m.rows[m.cursor].it
	}
	m.rows = m.rows[:0]
	m.root.visible(m.theme.G, "", true, true, &m.rows)
	for i, r := range m.rows {
		if r.it == sel {
			m.cursor = i
		}
	}
	if m.cursor >= len(m.rows) {
		m.cursor = len(m.rows) - 1
	}
	m.updateDetail()
}

func (m *model) updateDetail() {
	m.detail.Width = m.width - m.treeWidth() - 3
	m.detail.Height = m.bodyHeight()
	it := m.rows[m.cursor].it
	content := ""
	if it.detail != nil {
		content = it.detail(m.detail.Width)
	}
	m.detail.SetContent(content)
	m.detail.GotoTop()
	// Keep the cursor visible.
	h := m.bodyHeight()
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+h {
		m.offset = m.cursor - h + 1
	}
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.updateDetail()
		return m, nil
	case tea.KeyMsg:
		if m.typing {
			switch msg.String() {
			case "enter":
				m.typing = false
				m.query = m.search.Value()
				m.find(true)
				return m, nil
			case "esc":
				m.typing = false
				m.search.Blur()
				return m, nil
			}
			var cmd tea.Cmd
			m.search, cmd = m.search.Update(msg)
			return m, cmd
		}
		switch msg.String() {
		case "q", "ctrl+c", "esc":
			return m, tea.Quit
		case "up", "k":
			m.move(-1)
		case "down", "j":
			m.move(1)
		case "pgup":
			m.move(-m.bodyHeight())
		case "pgdown":
			m.move(m.bodyHeight())
		case "home", "g":
			m.move(-len(m.rows))
		case "end", "G":
			m.move(len(m.rows))
		case "enter", " ", "right", "l", "left", "h":
			it := m.rows[m.cursor].it
			if len(it.children) > 0 {
				switch msg.String() {
				case "right", "l":
					it.expanded = true
				case "left", "h":
					it.expanded = false
				default:
					it.expanded = !it.expanded
				}
				m.refresh()
			}
		case "/":
			m.typing = true
			m.search.SetValue("")
			m.search.Focus()
			return m, textinput.Blink
		case "n":
			m.find(true)
		case "N":
			m.find(false)
		case "shift+down", "J":
			m.detail.LineDown(1)
		case "shift+up", "K":
			m.detail.LineUp(1)
		}
	}
	return m, nil
}

func (m *model) move(d int) {
	m.cursor += d
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= len(m.rows) {
		m.cursor = len(m.rows) - 1
	}
	m.updateDetail()
}

// find selects the next (or previous) item whose title contains the query,
// expanding its parents so it becomes visible.
func (m *model) find(forward bool) {
	q := strings.ToLower(strings.TrimSpace(m.query))
	if q == "" {
		return
	}
	type hit struct {
		it   *item
		path []*item
	}
	var hits []hit
	m.root.walk(func(it *item, path []*item) {
		if strings.Contains(strings.ToLower(it.title), q) {
			hits = append(hits, hit{it, path})
		}
	})
	if len(hits) == 0 {
		m.status = "no match for " + q
		return
	}
	cur := m.rows[m.cursor].it
	idx := -1
	for i, h := range hits {
		if h.it == cur {
			idx = i
		}
	}
	if forward {
		idx = (idx + 1) % len(hits)
	} else {
		idx = (idx - 1 + len(hits)) % len(hits)
	}
	h := hits[idx]
	for _, p := range h.path {
		p.expanded = true
	}
	m.rows = m.rows[:0]
	m.root.visible(m.theme.G, "", true, true, &m.rows)
	for i, r := range m.rows {
		if r.it == h.it {
			m.cursor = i
		}
	}
	m.updateDetail()
	m.status = fmt.Sprintf("match %d of %d", idx+1, len(hits))
}

func (m *model) View() string {
	t := m.theme
	tw := m.treeWidth()
	h := m.bodyHeight()
	var left []string
	for i := m.offset; i < len(m.rows) && i < m.offset+h; i++ {
		r := m.rows[i]
		marker := ""
		if len(r.it.children) > 0 && !r.it.expanded {
			marker = " +"
		}
		line := r.prefix + r.it.title + marker
		line = truncate(line, tw-1)
		if i == m.cursor {
			line = t.Renderer().NewStyle().Reverse(true).Render(line)
		}
		left = append(left, line)
	}
	for len(left) < h {
		left = append(left, "")
	}
	leftPane := t.Renderer().NewStyle().Width(tw).Render(strings.Join(left, "\n"))
	sep := strings.Repeat(t.Dim.Render("│")+"\n", h)
	if t.ASCII {
		sep = strings.Repeat(t.Dim.Render("|")+"\n", h)
	}
	body := lipgloss.JoinHorizontal(lipgloss.Top, leftPane, " ", strings.TrimRight(sep, "\n"), " ", m.detail.View())

	footer := t.Dim.Render("arrows move  enter fold  / search  n/N next/prev  J/K scroll detail  q quit  " + t.G.Dot + "  " + about.Copyright)
	if m.typing {
		footer = m.search.View()
	} else if m.status != "" {
		footer = t.Meaning.Render(m.status) + "   " + footer
	}
	return m.banner + "\n" + body + "\n" + footer
}

func truncate(s string, w int) string {
	if lipgloss.Width(s) <= w {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && lipgloss.Width(string(r))+1 > w {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}
