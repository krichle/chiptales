// SPDX-License-Identifier: MIT

package cardpeek

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/krichle/chiptales/internal/card"
	"github.com/krichle/chiptales/internal/source"
	"github.com/krichle/chiptales/internal/tlv"
)

var _ source.CardSource = (*Export)(nil)

func readSynthetic(t *testing.T) *card.Card {
	t.Helper()
	c, err := FromFile(filepath.Join("..", "..", "..", "testdata", "visa-synthetic.xml")).Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestSyntheticExport(t *testing.T) {
	c := readSynthetic(t)
	if c.SourceVersion != "0.8.4" {
		t.Errorf("version = %q", c.SourceVersion)
	}
	if tlv.Hex(c.ATR) != "3B6800000073C84013009000" {
		t.Errorf("ATR = %X", c.ATR)
	}
	if len(c.Apps) != 2 {
		t.Fatalf("apps = %d, want 2 (PSE + Visa)", len(c.Apps))
	}
	pse, visa := c.Apps[0], c.Apps[1]
	if !pse.Directory || visa.Directory {
		t.Errorf("directory flags: pse=%v visa=%v", pse.Directory, visa.Directory)
	}
	if tlv.Hex(visa.AID) != "A0000000031010" {
		t.Errorf("AID = %X", visa.AID)
	}
	if len(visa.FCI) != 1 || visa.FCI[0].Tag != 0x6F {
		t.Errorf("FCI = %+v", visa.FCI)
	}
	if n := visa.Find(0x9F4D); n == nil || tlv.Hex(n.Value) != "0B0A" {
		t.Errorf("9F4D inside BF0C not found: %+v", n)
	}
	if len(visa.GPO) != 1 || visa.GPO[0].Tag != 0x77 || visa.Find(0x94) == nil {
		t.Errorf("GPO = %+v", visa.GPO)
	}
	if len(visa.GetData) != 4 {
		t.Errorf("GET DATA objects = %d, want 4", len(visa.GetData))
	}
	if len(visa.Records) != 6 {
		t.Errorf("records = %d, want 6", len(visa.Records))
	}
	if r := visa.Records[1]; r.SFI != 2 || r.Number != 1 {
		t.Errorf("second record = SFI %d rec %d", r.SFI, r.Number)
	}
	if pan := visa.Find(0x5A); pan == nil || tlv.Hex(pan.Value) != "4111111111111111" {
		t.Errorf("PAN = %+v", pan)
	}
	if visa.Log == nil || len(visa.Log.Records) != 5 {
		t.Fatalf("log = %+v", visa.Log)
	}
	entries, err := visa.Log.Entries()
	if err != nil {
		t.Fatal(err)
	}
	if got := tlv.Hex(entries[0][0x9F02]); got != "000000034900" {
		t.Errorf("first log amount = %s", got)
	}
	if got := strings.TrimSpace(string(entries[2][0x9F4E])); got != "SAMPLE CAFE WIEN" {
		t.Errorf("third merchant = %q", got)
	}
	if len(c.Unrecognized) != 1 || c.Unrecognized[0].Class != "vendor-note" {
		t.Errorf("unrecognized = %+v", c.Unrecognized)
	}
	if len(c.Warnings) != 0 {
		t.Errorf("warnings = %v", c.Warnings)
	}
}

func parseString(t *testing.T, s string) *card.Card {
	t.Helper()
	c, err := FromReader("test", strings.NewReader(s)).Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestTolerantVariants(t *testing.T) {
	tests := []struct {
		name  string
		xml   string
		check func(*testing.T, *card.Card)
	}{
		{
			name: "legacy type attribute, CRLF, lowercase hex",
			xml: "<?xml version=\"1.0\"?>\r\n<cardpeek>\r\n<version>0.8.2</version>\r\n<node><attr name=\"classname\">card</attr>" +
				"<node><attr name=\"classname\">atr</attr><attr name=\"val\" type=\"bytes\">8:3b 00</attr></node></node></cardpeek>",
			check: func(t *testing.T, c *card.Card) {
				if tlv.Hex(c.ATR) != "3B00" || c.SourceVersion != "0.8.2" {
					t.Errorf("ATR %X version %q", c.ATR, c.SourceVersion)
				}
			},
		},
		{
			name: "nibble width and self-closing nodes",
			xml: `<cardpeek><node><attr name="classname">card</attr><node /><node><attr name="classname">application</attr><attr name="id">#A0000000031010</attr>` +
				`<node><attr name="classname">block</attr><attr name="id">5A</attr><attr name="val" encoding="bytes">4:4111111111111111</attr></node>` +
				`</node></node></cardpeek>`,
			check: func(t *testing.T, c *card.Card) {
				if len(c.Apps) != 1 || tlv.Hex(c.Apps[0].GetData[0].Value) != "4111111111111111" {
					t.Errorf("apps = %+v", c.Apps)
				}
			},
		},
		{
			name: "record stored as raw bytes",
			xml: `<cardpeek><node><attr name="classname">application</attr><attr name="id">#A0000000041010</attr>` +
				`<node><attr name="classname">file</attr><attr name="id">1</attr>` +
				`<node><attr name="classname">record</attr><attr name="id">1</attr><attr name="val" encoding="bytes">8:70035A0141</attr></node>` +
				`<node><attr name="classname">record</attr><attr name="id">2</attr><attr name="val" encoding="bytes">8:FFFF01</attr></node>` +
				`</node></node></cardpeek>`,
			check: func(t *testing.T, c *card.Card) {
				recs := c.Apps[0].Records
				if len(recs) != 2 || recs[0].Data[0].Tag != 0x70 || recs[1].Raw == nil {
					t.Errorf("records = %+v", recs)
				}
			},
		},
		{
			name: "invalid UTF-8 in a label",
			xml:  "<cardpeek><node><attr name=\"classname\">mystery</attr><attr name=\"label\">Caf\xe9</attr></node></cardpeek>",
			check: func(t *testing.T, c *card.Card) {
				if len(c.Unrecognized) != 1 || c.Unrecognized[0].Label != "Café" {
					t.Errorf("unrecognized = %+v", c.Unrecognized)
				}
			},
		},
		{
			name: "empty export warns",
			xml:  `<cardpeek><version>0.8.4</version></cardpeek>`,
			check: func(t *testing.T, c *card.Card) {
				if len(c.Warnings) == 0 {
					t.Error("expected a warning")
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.check(t, parseString(t, tt.xml))
		})
	}
}

func TestRejectsNonCardpeek(t *testing.T) {
	for _, in := range []string{`<html><body/></html>`, `<cardpeek><node>`, `not xml at all`} {
		if _, err := FromReader("x", strings.NewReader(in)).Read(context.Background()); err == nil {
			t.Errorf("%q should be rejected", in)
		}
	}
}

func TestDecodeValue(t *testing.T) {
	tests := []struct {
		in, enc string
		bytes   string
		text    string
	}{
		{"8:A000", "bytes", "A000", ""},
		{"4:123", "bytes", "1230", ""},
		{"1:10000001", "bytes", "81", ""},
		{"t:hello", "", "", "hello"},
		{"plain text", "", "", "plain text"},
		{"ABCD", "bytes", "ABCD", ""},
	}
	for _, tt := range tests {
		v := decodeValue(tt.in, tt.enc)
		if tt.bytes != "" && (!v.isBytes || tlv.Hex(v.bytes) != tt.bytes) {
			t.Errorf("decodeValue(%q) = %X", tt.in, v.bytes)
		}
		if tt.text != "" && (v.isBytes || v.text != tt.text) {
			t.Errorf("decodeValue(%q) = %q", tt.in, v.text)
		}
	}
}
