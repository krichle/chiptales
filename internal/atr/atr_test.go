// SPDX-License-Identifier: MIT

package atr

import (
	"strings"
	"testing"

	"github.com/krichle/chiptales/internal/tlv"
)

func parse(t *testing.T, s string) *ATR {
	t.Helper()
	b, err := tlv.DecodeHex(s)
	if err != nil {
		t.Fatal(err)
	}
	a, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func item(a *ATR, name string) *Item {
	for i := range a.Interface {
		if a.Interface[i].Name == name {
			return &a.Interface[i]
		}
	}
	return nil
}

func TestCzechIDCard(t *testing.T) {
	a := parse(t, "3B7E94000080 25D2031001005600000002 0200")
	if a.Convention != "direct convention" {
		t.Errorf("convention = %s", a.Convention)
	}
	for _, want := range []struct{ name, value string }{{"TA1", "94"}, {"TB1", "00"}, {"TC1", "00"}} {
		it := item(a, want.name)
		if it == nil || it.Value != want.value {
			t.Errorf("%s = %+v, want %s", want.name, it, want.value)
		}
	}
	if item(a, "TD1") != nil {
		t.Error("TD1 must be absent")
	}
	if len(a.Protocols) != 1 || a.Protocols[0] != 0 {
		t.Errorf("protocols = %v, want [0]", a.Protocols)
	}
	if a.TCK != nil {
		t.Error("T=0 only ATR must not have TCK")
	}
	if len(a.Historical) != 14 {
		t.Errorf("historical bytes = %d, want 14", len(a.Historical))
	}
	if !strings.HasPrefix(a.HistoricalFormat(), "compact-TLV") {
		t.Errorf("format = %s", a.HistoricalFormat())
	}
	if len(a.HistItems) != 2 {
		t.Fatalf("compact-TLV items = %+v", a.HistItems)
	}
	iin := a.HistItems[0]
	if iin.Name != "Issuer identification number" || iin.Value != "D203100100" || !strings.Contains(iin.Meaning, "Czechia") {
		t.Errorf("IIN = %+v", iin)
	}
	cid := a.HistItems[1]
	if cid.Name != "Card issuer's data" || cid.Value != "000000020200" {
		t.Errorf("issuer data = %+v", cid)
	}
	if a.Known == nil || !strings.Contains(a.Known.Name, "Czech") {
		t.Errorf("not recognised as Czech ID: %+v", a.Known)
	}
	if len(a.Warnings) != 0 {
		t.Errorf("warnings = %v", a.Warnings)
	}
	if !strings.Contains(item(a, "TA1").Meaning, "Fi=512") {
		t.Errorf("TA1 meaning = %s", item(a, "TA1").Meaning)
	}
}

func TestT1WithTCK(t *testing.T) {
	// TD1 announces T=0, TD2 announces T=1, so a TCK must follow.
	h := "80318065B0831100C883009000"
	raw, _ := tlv.DecodeHex("3B8D8001" + h)
	x := byte(0)
	for _, b := range raw[1:] {
		x ^= b
	}
	full := tlv.Hex(append(raw, x))
	a := parse(t, full)
	if len(a.Protocols) != 2 || a.Protocols[0] != 0 || a.Protocols[1] != 1 {
		t.Errorf("protocols = %v", a.Protocols)
	}
	if a.TCK == nil || !a.TCKValid {
		t.Errorf("TCK = %v valid %v", a.TCK, a.TCKValid)
	}
	bad := parse(t, tlv.Hex(append(raw, x^0xFF)))
	if bad.TCKValid || len(bad.Warnings) == 0 {
		t.Error("wrong TCK must be reported")
	}
}

func TestBrokenATRs(t *testing.T) {
	tests := []struct {
		in   string
		warn string
	}{
		{"3BF0", "announced but missing"},
		{"3B05AABB", "historical bytes announced"},
		{"4B00", "TS byte"},
		{"3B0011", "unexpected bytes"},
	}
	for _, tt := range tests {
		a := parse(t, tt.in)
		if !strings.Contains(strings.Join(a.Warnings, "|"), tt.warn) {
			t.Errorf("%s warnings = %v, want %q", tt.in, a.Warnings, tt.warn)
		}
	}
	if _, err := Parse([]byte{0x3B}); err == nil {
		t.Error("one-byte ATR must fail")
	}
}
