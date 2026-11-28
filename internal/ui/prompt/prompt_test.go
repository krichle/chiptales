// SPDX-License-Identifier: MIT

package prompt

import (
	"bytes"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/krichle/chiptales/internal/ui/style"
)

// words is a tiny completer: the first word from a fixed list.
func words(line string) Hints {
	var h Hints
	for _, w := range []string{"show", "summary", "sw"} {
		if strings.HasPrefix(w, line) && line != w+" " {
			h.Items = append(h.Items, Item{Text: w, Note: "note " + w, Line: w + " "})
		}
	}
	if strings.HasPrefix(line, "summary ") {
		h.Usage = "summary <export.xml>"
	}
	return h
}

func newTest(history ...string) *model {
	t := style.New(&bytes.Buffer{}, style.Options{ForceColor: true})
	m := newModel(t, Options{Prompt: "chiptales> ", Complete: words, History: history})
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	return m
}

func typeText(m *model, s string) {
	for _, r := range s {
		m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
}

func press(m *model, k tea.KeyType) tea.Cmd {
	_, cmd := m.Update(tea.KeyMsg{Type: k})
	return cmd
}

func isQuit(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func view(m *model) string { return ansi.Strip(m.View()) }

func TestTypingShowsSuggestions(t *testing.T) {
	m := newTest()
	if v := view(m); !strings.Contains(v, "Tab suggests commands") || strings.Contains(v, "summary") {
		t.Errorf("empty line should only show the key hint:\n%s", v)
	}
	typeText(m, "s")
	v := view(m)
	for _, want := range []string{m.marker() + " show", "note show", "summary", "sw", "Tab completes"} {
		if !strings.Contains(v, want) {
			t.Errorf("view after 's' lacks %q:\n%s", want, v)
		}
	}
	// The rest of the selected suggestion appears after the cursor.
	if first := strings.SplitN(v, "\n", 2)[0]; !strings.Contains(first, "chiptales> show") {
		t.Errorf("no grey completion in %q", first)
	}

	press(m, tea.KeyDown)
	if v := view(m); !strings.Contains(v, m.marker()+" summary") {
		t.Errorf("down did not select summary:\n%s", v)
	}
	press(m, tea.KeyTab)
	if got := m.ti.Value(); got != "summary " {
		t.Fatalf("tab gave %q", got)
	}
	if v := view(m); !strings.Contains(v, "summary <export.xml>") {
		t.Errorf("usage missing after completion:\n%s", v)
	}
}

func TestEnter(t *testing.T) {
	// Enter runs what is typed, not the suggestion.
	m := newTest()
	typeText(m, "su")
	if cmd := press(m, tea.KeyEnter); !isQuit(cmd) || m.ti.Value() != "su" {
		t.Errorf("enter: quit=%v value %q", isQuit(cmd), m.ti.Value())
	}
	if v := m.View(); ansi.Strip(v) != "chiptales> su\n" {
		t.Errorf("final frame %q, want only the prompt and the line", v)
	}

	// After picking with the arrows, Enter takes the pick first.
	m = newTest()
	typeText(m, "s")
	press(m, tea.KeyDown)
	if cmd := press(m, tea.KeyEnter); isQuit(cmd) || m.ti.Value() != "summary " {
		t.Errorf("enter after a pick: quit=%v value %q", isQuit(cmd), m.ti.Value())
	}
	if !isQuit(press(m, tea.KeyEnter)) {
		t.Error("second enter must run the line")
	}
}

func TestRightArrowTakesCompletion(t *testing.T) {
	m := newTest()
	typeText(m, "summ")
	press(m, tea.KeyRight)
	if got := m.ti.Value(); got != "summary " {
		t.Errorf("right arrow gave %q", got)
	}
}

func TestHistory(t *testing.T) {
	m := newTest("sw 9000", "summary a.xml")
	press(m, tea.KeyUp)
	if got := m.ti.Value(); got != "summary a.xml" {
		t.Fatalf("up gave %q", got)
	}
	press(m, tea.KeyUp)
	press(m, tea.KeyUp) // stays at the oldest
	if got := m.ti.Value(); got != "sw 9000" {
		t.Fatalf("up up gave %q", got)
	}
	press(m, tea.KeyDown)
	press(m, tea.KeyDown)
	if got := m.ti.Value(); got != "" {
		t.Errorf("down past the newest should restore the empty line, got %q", got)
	}
}

func TestEscAndCtrlC(t *testing.T) {
	m := newTest()
	typeText(m, "s")
	press(m, tea.KeyEsc)
	if v := view(m); strings.Contains(v, "note show") || m.ti.Value() != "s" {
		t.Errorf("esc should hide the list and keep the line:\n%s", v)
	}
	press(m, tea.KeyTab)
	if v := view(m); !strings.Contains(v, "note show") {
		t.Errorf("tab should bring the list back:\n%s", v)
	}
	press(m, tea.KeyEsc)
	press(m, tea.KeyEsc)
	if m.ti.Value() != "" {
		t.Errorf("second esc should clear the line, got %q", m.ti.Value())
	}

	typeText(m, "sw")
	if cmd := press(m, tea.KeyCtrlC); isQuit(cmd) || m.ti.Value() != "" {
		t.Error("ctrl+c on a typed line clears it")
	}
	if cmd := press(m, tea.KeyCtrlC); !isQuit(cmd) || !m.exit {
		t.Error("ctrl+c on an empty line exits")
	}
}

func TestLongListScrolls(t *testing.T) {
	many := func(string) Hints {
		var h Hints
		for i := 0; i < 20; i++ {
			s := string(rune('a' + i))
			h.Items = append(h.Items, Item{Text: s, Line: s})
		}
		return h
	}
	st := style.New(&bytes.Buffer{}, style.Options{ForceColor: true})
	m := newModel(st, Options{Prompt: "> ", Complete: many})
	m.Update(tea.WindowSizeMsg{Width: 80})
	press(m, tea.KeyTab)
	for i := 0; i < 10; i++ {
		press(m, tea.KeyDown)
	}
	v := view(m)
	if !strings.Contains(v, m.marker()+" k") || strings.Contains(v, "  a ") || !strings.Contains(v, "11/20") {
		t.Errorf("list did not scroll to the selection:\n%s", v)
	}
	if n := strings.Count(v, "\n"); n != maxItems+1 {
		t.Errorf("%d lines below the input, want %d items and the key line", n, maxItems)
	}
}

func TestNoColorHasNoGreyCompletion(t *testing.T) {
	st := style.New(&bytes.Buffer{}, style.Options{NoColor: true})
	m := newModel(st, Options{Prompt: "> ", Complete: words})
	typeText(m, "summ")
	if first := strings.SplitN(m.View(), "\n", 2)[0]; strings.Contains(first, "summary") {
		t.Errorf("without colours the completion must not look typed: %q", first)
	}
}
