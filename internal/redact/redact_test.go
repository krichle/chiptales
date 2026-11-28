// SPDX-License-Identifier: MIT

package redact

import (
	"strings"
	"testing"

	"github.com/krichle/chiptales/internal/tlv"
)

func nodes(t *testing.T, hexes ...string) []*tlv.Node {
	t.Helper()
	var out []*tlv.Node
	for _, h := range hexes {
		b, err := tlv.DecodeHex(h)
		if err != nil {
			t.Fatal(err)
		}
		n, err := tlv.Parse(b)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, n...)
	}
	return out
}

func TestMaskPAN(t *testing.T) {
	tests := map[string]string{
		"4111111111111111":    "411111******1111",
		"4222222222222":       "422222***2222",
		"6759649826438453123": "675964*********3123",
		"123456789012":        "********9012",
		"1234":                "****",
	}
	for in, want := range tests {
		if got := MaskPAN(in); got != want {
			t.Errorf("MaskPAN(%s) = %s, want %s", in, got, want)
		}
	}
}

// card has a PAN, track 2 with discretionary data, track 1, name, IBAN,
// BIC, expiry and issuer discretionary data.
func card(t *testing.T) []*tlv.Node {
	track1 := tlv.Hex([]byte("B4111111111111111^SAMPLE/CARDHOLDER^2912201000123456"))
	return nodes(t,
		"5A084111111111111111",
		"5713"+"4111111111111111"+"D2912201"+"0000012345678F",
		"56"+tlv.Hex([]byte{byte(len(track1) / 2)})+track1,
		"5F2011"+tlv.Hex([]byte("SAMPLE/CARDHOLDER")),
		"5F5318"+tlv.Hex([]byte("CZ0000000000000000000099")),
		"5F5408"+tlv.Hex([]byte("TESTCZPP")),
		"5F2403291231",
		"9F1F0D"+tlv.Hex([]byte("0000012345678")),
	)
}

func TestDefaultMode(t *testing.T) {
	m := New(Default)
	m.Learn(card(t))
	tests := []struct{ in, want string }{
		{"PAN 4111111111111111", "PAN 411111******1111"},
		{"PAN 4111 1111 1111 1111", "PAN 4111 11** **** 1111"},
		{"4111111111111111D29122010000012345678F", "411111******1111D2912201*************F"},
		{"name SAMPLE/CARDHOLDER", "name SAMPLE/CARDHOLDER"},
		{"B4111111111111111^SAMPLE/CARDHOLDER^2912201000123456", "B411111******1111^SAMPLE/CARDHOLDER^2912201*********"},
		{"0000012345678", "*************"},
		{"2029-12-31", "2029-12-31"},
	}
	for _, tt := range tests {
		if got := m.Apply(tt.in); got != tt.want {
			t.Errorf("Apply(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestRedactMode(t *testing.T) {
	m := New(Redact)
	m.Learn(card(t))
	out := m.Apply("SAMPLE/CARDHOLDER CZ0000000000000000000099 TESTCZPP 2029-12-31 291231 4111111111111111 " +
		"4111111111111111D29122010000012345678F")
	for _, secret := range []string{"SAMPLE/CARDHOLDER", "CZ0000000000000000000099", "TESTCZPP", "2029-12-31", "291231", "4111111111111111", "12345678"} {
		if strings.Contains(out, secret) {
			t.Errorf("%q leaked in %q", secret, out)
		}
	}
	if !strings.Contains(out, "411111******1111D****201") {
		t.Errorf("track 2 = %q", out)
	}
}

func TestUnmaskMode(t *testing.T) {
	m := New(Unmask)
	m.Learn(card(t))
	if got := m.Apply("4111 1111 1111 1111"); got != "4111 1111 1111 1111" {
		t.Errorf("unmask changed PAN: %q", got)
	}
	// Discretionary data stays hidden even when unmasked.
	got := m.Apply("4111111111111111D29122010000012345678F")
	if got != "4111111111111111D2912201*************F" {
		t.Errorf("track 2 with --unmask = %q", got)
	}
	if strings.Contains(m.Apply("0000012345678"), "12345678") {
		t.Error("9F1F leaked with --unmask")
	}
}

func TestTrack1Hex(t *testing.T) {
	m := New(Default)
	m.Learn(card(t))
	raw := tlv.Hex([]byte("B4111111111111111^SAMPLE/CARDHOLDER^2912201000123456"))
	got := m.Apply(raw)
	if strings.Contains(got, tlv.Hex([]byte("000123456"))) || !strings.Contains(got, "**") {
		t.Errorf("track 1 hex not masked: %s", got)
	}
}

func TestNilMasker(t *testing.T) {
	var m *Masker
	if m.Apply("x") != "x" {
		t.Error("nil masker must pass text through")
	}
}
