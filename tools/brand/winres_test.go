// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"encoding/binary"
	"testing"
	"unicode/utf16"
)

func TestSyso(t *testing.T) {
	pngs := map[int][]byte{16: []byte("png-16"), 256: []byte("png-256-data")}
	res := iconResources(pngs)
	if len(res) != 3 {
		t.Fatalf("want 2 icons and 1 group, got %d resources", len(res))
	}
	obj, err := syso("amd64", res)
	if err != nil {
		t.Fatal(err)
	}
	le := binary.LittleEndian
	if le.Uint16(obj[0:]) != 0x8664 || le.Uint16(obj[2:]) != 1 {
		t.Fatalf("bad COFF header % x", obj[:20])
	}
	sec := obj[20:60]
	if !bytes.HasPrefix(sec, []byte(".rsrc\x00")) {
		t.Fatalf("section name %q", sec[:8])
	}
	rawSize, rawPtr := le.Uint32(sec[16:]), le.Uint32(sec[20:])
	relocPtr, nRelocs := le.Uint32(sec[24:]), le.Uint16(sec[32:])
	if nRelocs != 3 {
		t.Errorf("relocations = %d, want one per data entry (3)", nRelocs)
	}
	data := obj[rawPtr : rawPtr+rawSize]
	// Every relocated data entry points at the right bytes.
	found := map[string]bool{}
	for i := 0; i < int(nRelocs); i++ {
		r := obj[int(relocPtr)+i*10:]
		if le.Uint16(r[8:]) != 0x0003 {
			t.Errorf("relocation type %#x", le.Uint16(r[8:]))
		}
		entry := data[le.Uint32(r[0:]):]
		off, size := le.Uint32(entry[0:]), le.Uint32(entry[4:])
		found[string(data[off:off+size])] = true
	}
	if !found["png-16"] || !found["png-256-data"] {
		t.Errorf("data entries do not point at the icon images: %v", found)
	}
	// The group directory lists 256 (stored as 0) first.
	var grp []byte
	for k := range found {
		if len(k) == 6+2*14 {
			grp = []byte(k)
		}
	}
	if grp == nil || le.Uint16(grp[4:]) != 2 || grp[6] != 0 || grp[6+14] != 16 {
		t.Errorf("group icon directory wrong: % x", grp)
	}
	for _, arch := range []string{"arm64", "386"} {
		if _, err := syso(arch, res); err != nil {
			t.Error(err)
		}
	}
	if _, err := syso("mips", res); err == nil {
		t.Error("unknown architectures must fail")
	}
}

// verBlock is one decoded block of a version resource.
type verBlock struct {
	key      string
	value    []byte
	text     bool
	children []verBlock
}

// parseVer decodes a version block the way Windows reads it, so the test
// checks the layout (lengths, 4-byte alignment) and not just the bytes.
func parseVer(t *testing.T, b []byte) verBlock {
	t.Helper()
	le := binary.LittleEndian
	n, valueLen, typ := int(le.Uint16(b)), int(le.Uint16(b[2:])), le.Uint16(b[4:])
	if n > len(b) {
		t.Fatalf("block length %d beyond %d bytes", n, len(b))
	}
	b = b[:n]
	var key []uint16
	i := 6
	for ; le.Uint16(b[i:]) != 0; i += 2 {
		key = append(key, le.Uint16(b[i:]))
	}
	i = align4(i + 2)
	blk := verBlock{key: string(utf16.Decode(key)), text: typ == 1}
	size := valueLen
	if blk.text {
		size *= 2
	}
	blk.value = b[i : i+size]
	i = align4(i + size)
	for i < n {
		c := parseVer(t, b[i:])
		blk.children = append(blk.children, c)
		i = align4(i + int(le.Uint16(b[i:])))
	}
	return blk
}

func align4(n int) int { return (n + 3) &^ 3 }

func TestVersionResource(t *testing.T) {
	res, err := versionResource("v1.2.3")
	if err != nil {
		t.Fatal(err)
	}
	if res.typ != rtVersion || res.id != 1 {
		t.Fatalf("resource %d/%d, want RT_VERSION/1", res.typ, res.id)
	}
	root := parseVer(t, res.data)
	le := binary.LittleEndian
	if root.key != "VS_VERSION_INFO" || len(root.value) != 52 || le.Uint32(root.value) != 0xFEEF04BD {
		t.Fatalf("bad root %q, value % x", root.key, root.value)
	}
	if ms, ls := le.Uint32(root.value[8:]), le.Uint32(root.value[12:]); ms != 1<<16|2 || ls != 3<<16 {
		t.Errorf("file version %#x %#x, want 1.2.3.0", ms, ls)
	}
	if len(root.children) != 2 || root.children[0].key != "StringFileInfo" || root.children[1].key != "VarFileInfo" {
		t.Fatalf("children %+v", root.children)
	}
	table := root.children[0].children[0]
	if table.key != "040904B0" {
		t.Errorf("string table %q, want 040904B0", table.key)
	}
	got := map[string]string{}
	for _, s := range table.children {
		u := make([]uint16, len(s.value)/2)
		for i := range u {
			u[i] = le.Uint16(s.value[2*i:])
		}
		if len(u) == 0 || u[len(u)-1] != 0 {
			t.Errorf("%s is not zero-terminated", s.key)
			continue
		}
		got[s.key] = string(utf16.Decode(u[:len(u)-1]))
	}
	want := map[string]string{
		"ProductName":     "chiptales",
		"ProductVersion":  "v1.2.3",
		"FileVersion":     "v1.2.3",
		"FileDescription": "chiptales, read-only chip card decoder",
		"LegalCopyright":  "Copyright © 2026 Šimon Kotršál",
		"CompanyName":     "Šimon Kotršál",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
	tr := root.children[1].children[0]
	if tr.key != "Translation" || le.Uint16(tr.value) != 0x0409 || le.Uint16(tr.value[2:]) != 1200 {
		t.Errorf("translation %q % x", tr.key, tr.value)
	}
}

func TestFileVersion(t *testing.T) {
	tests := []struct {
		in   string
		nums [4]uint16
		pre  bool
		ok   bool
	}{
		{"dev", [4]uint16{}, true, true},
		{"v0.1.0", [4]uint16{0, 1, 0, 0}, false, true},
		{"1.20.3", [4]uint16{1, 20, 3, 0}, false, true},
		{"v2.0.0-rc.1", [4]uint16{2, 0, 0, 0}, true, true},
		{"v2.0.0+build5", [4]uint16{2, 0, 0, 0}, false, true},
		{"v1.2", [4]uint16{}, false, false},
		{"v1.x.3", [4]uint16{}, false, false},
		{"v70000.0.0", [4]uint16{}, false, false},
		{"", [4]uint16{}, false, false},
	}
	for _, tt := range tests {
		nums, pre, err := fileVersion(tt.in)
		if (err == nil) != tt.ok {
			t.Errorf("%q: err = %v", tt.in, err)
			continue
		}
		if tt.ok && (nums != tt.nums || pre != tt.pre) {
			t.Errorf("%q = %v pre=%v, want %v pre=%v", tt.in, nums, pre, tt.nums, tt.pre)
		}
	}
}
