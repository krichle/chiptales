// SPDX-License-Identifier: MIT

package iso7816

import (
	"strings"
	"testing"

	"github.com/krichle/chiptales/internal/tlv"
)

func TestLookupSW(t *testing.T) {
	tests := []struct {
		in, kind, pattern, contains string
	}{
		{"9000", "ok", "9000", "Success"},
		{"6A82", "error", "6A82", "not found"},
		{"6a 83", "error", "6A83", "record not found"},
		{"63C2", "warning", "63CX", "2 tries left"},
		{"63C0", "warning", "63CX", "0 tries left"},
		{"6120", "ok", "61XX", "32 more bytes"},
		{"6C10", "error", "6CXX", "Le = 16"},
		{"6985", "error", "6985", "conditions of use"},
		{"6983", "error", "6983", "blocked"},
		{"6D00", "error", "6D00", "instruction"},
		{"6E00", "error", "6E00", "class"},
		{"6A99", "error", "6AXX", "P1-P2"},
		{"9F01", "unknown", "9XXX", "depends on the card"},
		{"0x6A82", "error", "6A82", "not found"},
	}
	for _, tt := range tests {
		sw, err := ParseSW(tt.in)
		if err != nil {
			t.Fatalf("ParseSW(%q): %v", tt.in, err)
		}
		got := LookupSW(sw)
		if got.Kind != tt.kind || got.Pattern != tt.pattern || !strings.Contains(got.Description, tt.contains) {
			t.Errorf("LookupSW(%s) = %+v", tt.in, got)
		}
	}
	if got := LookupSW(0x1234); got.Kind != "unknown" {
		t.Errorf("1234 = %+v", got)
	}
	for _, bad := range []string{"6A", "6A8282", "ZZZZ"} {
		if _, err := ParseSW(bad); err == nil {
			t.Errorf("ParseSW(%q) should fail", bad)
		}
	}
}

func TestFormatCommandRedactsPIN(t *testing.T) {
	tests := []struct {
		apdu     string
		want     string
		redacted bool
	}{
		{"0020008008241234FFFFFFFFFF", "0020008008****************", true},
		{"8024000008241234FFFFFFFFFF", "8024000008****************", true},
		{"002C000008241234FFFFFFFFFF00", "002C000008****************00", true},
		{"00A404000E315041592E5359532E444446303100", "00A404000E315041592E5359532E444446303100", false},
		{"0020008000", "0020008000", false},
	}
	for _, tt := range tests {
		b, err := tlv.DecodeHex(tt.apdu)
		if err != nil {
			t.Fatal(err)
		}
		got, red := FormatCommand(b)
		if got != tt.want || red != tt.redacted {
			t.Errorf("FormatCommand(%s) = %s,%v want %s,%v", tt.apdu, got, red, tt.want, tt.redacted)
		}
		if red && strings.Contains(got, "241234") {
			t.Errorf("PIN block leaked in %s", got)
		}
	}
}

func TestInsName(t *testing.T) {
	if InsName(0xA4) != "SELECT" || InsName(0x20) != "VERIFY" || InsName(0x01) != "unknown instruction" {
		t.Error("unexpected instruction names")
	}
}

func TestStatusWords(t *testing.T) {
	all := StatusWords()
	seen := map[string]bool{}
	for _, s := range all {
		if len(s.SW) != 4 || s.Description == "" {
			t.Errorf("bad entry %+v", s)
		}
		seen[s.SW] = true
	}
	for _, want := range []string{"9000", "63CX", "6A82"} {
		if !seen[want] {
			t.Errorf("%s missing", want)
		}
	}
	all[0].SW = "changed"
	if StatusWords()[0].SW == "changed" {
		t.Error("StatusWords must return a copy")
	}
}
