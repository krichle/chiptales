// SPDX-License-Identifier: MIT

package render

import (
	"bytes"
	"context"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/krichle/chiptales/internal/card"
	"github.com/krichle/chiptales/internal/redact"
	"github.com/krichle/chiptales/internal/source/cardpeek"
	"github.com/krichle/chiptales/internal/tlv"
	"github.com/krichle/chiptales/internal/ui/style"
)

func renderLog(t *testing.T, width int) string {
	t.Helper()
	c, err := cardpeek.FromFile(filepath.Join("..", "..", "..", "testdata", "visa-synthetic.xml")).Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	th := style.New(&buf, style.Options{ASCII: true, Width: width})
	r := New(&buf, th, redact.New(redact.Default), false)
	r.Log(c)
	return r.String()
}

func TestLogLayoutFollowsWidth(t *testing.T) {
	wide := renderLog(t, 140)
	if !strings.Contains(wide, "ATC  Merchant") || !strings.Contains(wide, "SAMPLE GROCERY PRAHA") {
		t.Errorf("wide terminal should get a table:\n%s", wide)
	}
	narrow := renderLog(t, 80)
	if strings.Contains(narrow, "ATC  Merchant") || !strings.Contains(narrow, "Purchase - SAMPLE GROCERY PRAHA") {
		t.Errorf("narrow terminal should get the list layout:\n%s", narrow)
	}
	for _, out := range []string{wide, narrow} {
		for _, l := range strings.Split(out, "\n") {
			if len([]rune(l)) > 140 {
				t.Errorf("line longer than the terminal: %q", l)
			}
		}
	}
}

func TestSplitStatusWord(t *testing.T) {
	tests := []struct {
		hex  string
		sw   uint16
		want bool
	}{
		{"5A0841111111111111119000", 0x9000, true},
		{"9000", 0x9000, true},
		{"6A82", 0x6A82, true},
		{"5A084111111111111111", 0, false},
		{"5A0841111111111111116C", 0, false}, // one stray byte is not a status word
	}
	for _, tt := range tests {
		b := mustHex(tt.hex)
		sw, ok := splitStatusWord(b)
		if ok != tt.want || (ok && sw != tt.sw) {
			t.Errorf("splitStatusWord(%s) = %04X,%v", tt.hex, sw, ok)
		}
	}
}

// Without a log, the reason comes from the export alone.
func TestLogMissingReason(t *testing.T) {
	fci := func(logEntry string) []*tlv.Node {
		if logEntry == "" {
			return []*tlv.Node{{Tag: 0x84, Value: []byte{0xA0, 0, 0, 0, 3, 0x10, 0x10}}}
		}
		v, _ := tlv.DecodeHex(logEntry)
		return []*tlv.Node{{Tag: 0x6F, Children: []*tlv.Node{{Tag: 0xA5, Children: []*tlv.Node{
			{Tag: 0xBF0C, Children: []*tlv.Node{{Tag: 0x9F4D, Value: v}}},
		}}}}}
	}
	tests := []struct {
		name    string
		app     *card.App
		want    string
		notWant string
	}{
		{"no 9F4D", &card.App{FCI: fci("")}, "does not announce one", "SFI"},
		{"log not read", &card.App{FCI: fci("0B0A")}, "SFI 11 with up to 10 records (9F4D), but the export contains none", "holds"},
		{"records not marked as log", &card.App{FCI: fci("0B0A"), Records: []card.Record{
			{SFI: 11, Number: 1, Raw: []byte{1}}, {SFI: 11, Number: 2, Raw: []byte{2}}, {SFI: 2, Number: 1},
		}}, "holds 2 records of that file", "none of its records"},
	}
	for _, tt := range tests {
		got := logMissingReason(tt.app)
		if !strings.Contains(got, tt.want) || strings.Contains(got, tt.notWant) {
			t.Errorf("%s: %q", tt.name, got)
		}
	}

	// The log command prints the reason for every application.
	var buf bytes.Buffer
	th := style.New(&buf, style.Options{ASCII: true, Width: 100})
	r := New(&buf, th, redact.New(redact.Default), false)
	r.Log(&card.Card{Apps: []*card.App{{AID: []byte{0xA0, 0, 0, 0, 3, 0x10, 0x10}, FCI: fci("0B0A")}}})
	if out := r.String(); !strings.Contains(out, "No transaction log found.") || !strings.Contains(out, "Cardpeek did not read the log") {
		t.Errorf("log output:\n%s", out)
	}
}

// After a limited read a missing item may just not have been read, so the
// summary must not claim that the card lacks it.
func TestSummaryLimitedRead(t *testing.T) {
	aid := []byte{0xA0, 0, 0, 0, 3, 0x10, 0x10}
	render := func(limited bool) string {
		var buf bytes.Buffer
		th := style.New(&buf, style.Options{ASCII: true, Width: 100})
		r := New(&buf, th, redact.New(redact.Default), false)
		r.Summary(&card.Card{Limited: limited, Apps: []*card.App{{AID: aid, FCI: []*tlv.Node{{Tag: 0x84, Value: aid}}}}})
		return r.String()
	}
	limited := render(true)
	for _, label := range []string{"Card number", "Expires", "Cardholder"} {
		if !regexp.MustCompile(label + ` +not read  limited mode; --gpo reads all records`).MatchString(limited) {
			t.Errorf("limited summary: %s is not marked as not read:\n%s", label, limited)
		}
	}
	if strings.Contains(limited, "not stored on the chip  many cards") {
		t.Error("a limited read must not say that the name is not on the chip")
	}
	full := render(false)
	if !regexp.MustCompile(`Cardholder +not stored on the chip`).MatchString(full) || strings.Contains(full, "not read") {
		t.Errorf("summary of a full read or an export:\n%s", full)
	}
}
