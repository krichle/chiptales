// SPDX-License-Identifier: MIT

package browse

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/krichle/chiptales/internal/redact"
	"github.com/krichle/chiptales/internal/source/cardpeek"
	"github.com/krichle/chiptales/internal/ui/style"
)

func testModel(t *testing.T, mode redact.Mode) *model {
	t.Helper()
	c, err := cardpeek.FromFile(filepath.Join("..", "..", "..", "testdata", "visa-synthetic.xml")).Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	m := redact.New(mode)
	m.Learn(c.AllNodes())
	th := style.New(&bytes.Buffer{}, style.Options{ASCII: true, Width: 120})
	md := newModel(c, th, m, false, "visa-synthetic.xml")
	md.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	return md
}

func key(s string) tea.KeyMsg {
	switch s {
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	case "up":
		return tea.KeyMsg{Type: tea.KeyUp}
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func TestViewShowsHeaderAndTree(t *testing.T) {
	md := testModel(t, redact.Default)
	v := md.View()
	for _, want := range []string{"chiptales", "Šimon Kotršál", "Application A0000000031010", "q quit"} {
		if !strings.Contains(v, want) {
			t.Errorf("view lacks %q", want)
		}
	}
}

func TestNavigationAndFolding(t *testing.T) {
	md := testModel(t, redact.Default)
	n := len(md.rows)
	md.Update(key("down"))
	if md.cursor != 1 {
		t.Fatalf("cursor = %d", md.cursor)
	}
	md.Update(key("up"))
	md.Update(key("up"))
	if md.cursor != 0 {
		t.Fatalf("cursor below zero: %d", md.cursor)
	}
	md.Update(key("enter")) // fold the root
	if len(md.rows) != 1 {
		t.Errorf("folded root shows %d rows", len(md.rows))
	}
	md.Update(key("enter"))
	if len(md.rows) != n {
		t.Errorf("unfolded root shows %d rows, want %d", len(md.rows), n)
	}
}

func TestSearchFindsAndMasks(t *testing.T) {
	md := testModel(t, redact.Default)
	md.Update(key("/"))
	for _, r := range "5F24" {
		md.Update(key(string(r)))
	}
	md.Update(key("enter"))
	sel := md.rows[md.cursor].it.title
	if !strings.HasPrefix(sel, "5F24") {
		t.Fatalf("search selected %q", sel)
	}
	md.query = "4111"
	md.find(true)
	if strings.Contains(md.View(), "4111111111111111") || strings.Contains(md.View(), "4111 1111 1111 1111") {
		t.Error("browse shows an unmasked card number")
	}
	md.query = "no such text"
	md.find(true)
	if !strings.Contains(md.status, "no match") {
		t.Errorf("status = %q", md.status)
	}
}

func TestQuit(t *testing.T) {
	md := testModel(t, redact.Default)
	_, cmd := md.Update(key("q"))
	if cmd == nil {
		t.Fatal("q must quit")
	}
}
