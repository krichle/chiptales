// SPDX-License-Identifier: MIT

package tlv

import (
	"bytes"
	"errors"
	"testing"
)

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := DecodeHex(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestReadTag(t *testing.T) {
	tests := []struct {
		in      string
		want    Tag
		n       int
		wantErr bool
	}{
		{"5A", 0x5A, 1, false},
		{"9F07", 0x9F07, 2, false},
		{"BF0C", 0xBF0C, 2, false},
		{"5F2D", 0x5F2D, 2, false},
		{"DF8101", 0xDF8101, 3, false},
		{"9F", 0, 0, true},
		{"9F8181818101", 0, 0, true},
	}
	for _, tt := range tests {
		got, n, err := ReadTag(mustHex(t, tt.in))
		if (err != nil) != tt.wantErr {
			t.Errorf("ReadTag(%s) err = %v, wantErr %v", tt.in, err, tt.wantErr)
			continue
		}
		if !tt.wantErr && (got != tt.want || n != tt.n) {
			t.Errorf("ReadTag(%s) = %X,%d want %X,%d", tt.in, got, n, tt.want, tt.n)
		}
	}
}

func TestReadLength(t *testing.T) {
	tests := []struct {
		in      string
		want, n int
		wantErr bool
	}{
		{"05", 5, 1, false},
		{"7F", 127, 1, false},
		{"8180", 128, 2, false},
		{"820100", 256, 3, false},
		{"80", 0, 0, true},
		{"82FF", 0, 0, true},
		{"85FFFFFFFFFF", 0, 0, true},
	}
	for _, tt := range tests {
		got, n, err := ReadLength(mustHex(t, tt.in))
		if (err != nil) != tt.wantErr {
			t.Errorf("ReadLength(%s) err = %v", tt.in, err)
			continue
		}
		if !tt.wantErr && (got != tt.want || n != tt.n) {
			t.Errorf("ReadLength(%s) = %d,%d want %d,%d", tt.in, got, n, tt.want, tt.n)
		}
	}
}

func TestTagString(t *testing.T) {
	tests := []struct {
		tag  Tag
		want string
		cons bool
	}{
		{0x5A, "5A", false},
		{0x9F07, "9F07", false},
		{0x6F, "6F", true},
		{0xBF0C, "BF0C", true},
		{0x70, "70", true},
		{0xDF8101, "DF8101", false},
		{0xFF8101, "FF8101", true},
	}
	for _, tt := range tests {
		if got := tt.tag.String(); got != tt.want {
			t.Errorf("String() = %s, want %s", got, tt.want)
		}
		if got := tt.tag.Constructed(); got != tt.cons {
			t.Errorf("%s Constructed() = %v, want %v", tt.want, got, tt.cons)
		}
	}
}

func TestParseTag(t *testing.T) {
	tests := []struct {
		in      string
		want    Tag
		wantErr bool
	}{
		{"9F07", 0x9F07, false},
		{"9f07", 0x9F07, false},
		{"0x9F07", 0x9F07, false},
		{"9F 07", 0x9F07, false},
		{"5A", 0x5A, false},
		{"9F", 0, true},   // incomplete multi-byte tag
		{"5A01", 0, true}, // two tags glued together
		{"ZZ", 0, true},
		{"", 0, true},
	}
	for _, tt := range tests {
		got, err := ParseTag(tt.in)
		if (err != nil) != tt.wantErr || got != tt.want {
			t.Errorf("ParseTag(%q) = %X, %v", tt.in, got, err)
		}
	}
}

func TestParseNested(t *testing.T) {
	// SELECT response: 6F { 84 AID, A5 { 50 label, 87 priority } }
	data := mustHex(t, "6F1B8407A0000000031010A510500B5649534120435245444954870101")
	nodes, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 1 || nodes[0].Tag != 0x6F {
		t.Fatalf("want one 6F node, got %v", nodes)
	}
	fci := nodes[0]
	if len(fci.Children) != 2 {
		t.Fatalf("6F children = %d, want 2", len(fci.Children))
	}
	if got := Find(nodes, 0x50); got == nil || string(got.Value) != "VISA CREDIT" {
		t.Fatalf("label not found: %v", got)
	}
	if got := Find(nodes, 0x87); got == nil || got.Offset != 26 {
		t.Fatalf("87 offset = %v, want 26", got)
	}
	var count int
	Walk(nodes, func(*Node, int) { count++ })
	if count != 5 {
		t.Errorf("walk visited %d nodes, want 5", count)
	}
}

func TestParsePaddingAndLongLength(t *testing.T) {
	val := bytes.Repeat([]byte{0xAB}, 130)
	data := append([]byte{0x00, 0x00, 0x9F, 0x10, 0x81, 130}, val...)
	data = append(data, 0xFF, 0xFF)
	nodes, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 1 || nodes[0].Tag != 0x9F10 || nodes[0].Len() != 130 || nodes[0].Offset != 2 {
		t.Fatalf("unexpected result %+v", nodes)
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		name   string
		in     string
		offset int
		parsed int
	}{
		{"value too short", "5A0841111111", 0, 0},
		{"second object truncated", "5001415A08411111", 3, 1},
		{"truncated multi-byte tag", "9F", 0, 0},
		{"missing length", "5A", 1, 0},
	}
	for _, tt := range tests {
		nodes, err := Parse(mustHex(t, tt.in))
		var te *Error
		if !errors.As(err, &te) {
			t.Errorf("%s: want *Error, got %v", tt.name, err)
			continue
		}
		if te.Offset != tt.offset || len(nodes) != tt.parsed {
			t.Errorf("%s: offset %d parsed %d, want %d/%d (%v)", tt.name, te.Offset, len(nodes), tt.offset, tt.parsed, err)
		}
	}
}

func TestConstructedWithBadContentKeepsRaw(t *testing.T) {
	// 70 is constructed, but its content is not valid TLV.
	nodes, err := Parse(mustHex(t, "7003AABBCC"))
	if err != nil {
		t.Fatal(err)
	}
	if nodes[0].ChildErr == nil || nodes[0].Children != nil || nodes[0].Len() != 3 {
		t.Fatalf("expected raw value with ChildErr, got %+v", nodes[0])
	}
}

func TestParseDOL(t *testing.T) {
	dol, err := ParseDOL(mustHex(t, "9F66049F02065F2A029A039C01"))
	if err != nil {
		t.Fatal(err)
	}
	want := []DOLEntry{{0x9F66, 4}, {0x9F02, 6}, {0x5F2A, 2}, {0x9A, 3}, {0x9C, 1}}
	if len(dol) != len(want) {
		t.Fatalf("got %d entries", len(dol))
	}
	for i := range want {
		if dol[i] != want[i] {
			t.Errorf("entry %d = %+v, want %+v", i, dol[i], want[i])
		}
	}
	if _, err := ParseDOL(mustHex(t, "9F")); err == nil {
		t.Error("want error for truncated DOL")
	}
}

func TestEncodeRoundTrip(t *testing.T) {
	for _, l := range []int{0, 1, 127, 128, 255, 256, 70000} {
		val := bytes.Repeat([]byte{0x42}, l)
		enc := Encode(0x9F4F, val)
		nodes, err := Parse(enc)
		if err != nil || len(nodes) != 1 || nodes[0].Tag != 0x9F4F || nodes[0].Len() != l {
			t.Errorf("round trip of %d bytes failed: %v", l, err)
		}
	}
}

func TestDecodeHex(t *testing.T) {
	tests := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"6F 1A 84", "6F1A84", false},
		{"6f:1a:84", "6F1A84", false},
		{"0x6F1A\n84", "6F1A84", false},
		{"6F1", "", true},
		{"GG", "", true},
	}
	for _, tt := range tests {
		got, err := DecodeHex(tt.in)
		if (err != nil) != tt.wantErr || (!tt.wantErr && Hex(got) != tt.want) {
			t.Errorf("DecodeHex(%q) = %X, %v", tt.in, got, err)
		}
	}
}
