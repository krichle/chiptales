// SPDX-License-Identifier: MIT

package style

import (
	"bytes"
	"strings"
	"testing"
)

// Without colours the output falls back to plain ASCII (docs/brand.md).
func TestNoColourIsASCII(t *testing.T) {
	tests := []struct {
		name        string
		o           Options
		color, asci bool
	}{
		{"redirected output", Options{}, false, true},
		{"--no-color", Options{NoColor: true, ForceColor: true}, false, true},
		{"colours", Options{ForceColor: true}, true, false},
		{"colours with --ascii", Options{ForceColor: true, ASCII: true}, true, true},
	}
	for _, tt := range tests {
		th := New(&bytes.Buffer{}, tt.o)
		if th.Color != tt.color || th.ASCII != tt.asci {
			t.Errorf("%s: Color=%v ASCII=%v, want %v %v", tt.name, th.Color, th.ASCII, tt.color, tt.asci)
		}
		if tt.asci && th.G.Yes != "[x]" {
			t.Errorf("%s: glyphs are not ASCII", tt.name)
		}
	}
}

func TestSection(t *testing.T) {
	th := New(&bytes.Buffer{}, Options{Width: 60})
	got := th.Section("Card summary")
	if !strings.HasPrefix(got, "-- Card summary --") || len(got) != 60 {
		t.Errorf("Section = %q (%d columns), want a thin rule across 60 columns", got, len(got))
	}
	coloured := New(&bytes.Buffer{}, Options{Width: 60, ForceColor: true}).Section("Card summary")
	if !strings.Contains(coloured, "\x1b[1mCard summary") || !strings.Contains(coloured, "38;2;138;134;127") {
		t.Errorf("coloured section should have a bold title and a grey rule: %q", coloured)
	}
}
