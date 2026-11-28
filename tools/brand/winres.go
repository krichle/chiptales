// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/krichle/chiptales/internal/about"
)

// This file writes the program icon and version information as a Windows
// resource object (.syso). "go build" links rsrc_windows_<arch>.syso from the
// main package folder automatically, which gives chiptales.exe its icon and
// the Details tab of its properties in Explorer.
//
// A .syso is a COFF object file with one ".rsrc" section that holds the
// resource tree: type -> id -> language -> data. Each data entry points to
// its bytes with a section-relative address that the linker fixes up via a
// relocation.

// Resource types.
const (
	rtIcon      = 3
	rtGroupIcon = 14
	rtVersion   = 16
)

// Machine types and the matching "address relative to image base" relocation.
var machines = map[string]struct {
	machine uint16
	reloc   uint16
}{
	"amd64": {0x8664, 0x0003}, // IMAGE_REL_AMD64_ADDR32NB
	"arm64": {0xAA64, 0x0002}, // IMAGE_REL_ARM64_ADDR32NB
	"386":   {0x014C, 0x0007}, // IMAGE_REL_I386_DIR32NB
}

// resource is one leaf of the tree.
type resource struct {
	typ, id uint16
	data    []byte
}

// iconResources turns PNG icon images (one per size) into RT_ICON entries
// and the RT_GROUP_ICON directory that lists them.
func iconResources(pngs map[int][]byte) []resource {
	sizes := make([]int, 0, len(pngs))
	for s := range pngs {
		sizes = append(sizes, s)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(sizes)))
	var res []resource
	var grp bytes.Buffer
	binary.Write(&grp, binary.LittleEndian, [3]uint16{0, 1, uint16(len(sizes))})
	for i, s := range sizes {
		id := uint16(i + 1)
		dim := uint8(s)
		if s >= 256 {
			dim = 0 // 0 means 256 in icon directories
		}
		binary.Write(&grp, binary.LittleEndian, struct {
			W, H, Colours, Reserved uint8
			Planes, Bits            uint16
			Size                    uint32
			ID                      uint16
		}{dim, dim, 0, 0, 1, 32, uint32(len(pngs[s])), id})
		res = append(res, resource{rtIcon, id, pngs[s]})
	}
	return append(res, resource{rtGroupIcon, 1, grp.Bytes()})
}

// versionResource is what Explorer shows on the Details tab of the file's
// properties: description, version, product name, copyright and language.
// The texts come from package about, so they cannot drift from the program.
func versionResource(version string) (resource, error) {
	nums, pre, err := fileVersion(version)
	if err != nil {
		return resource{}, err
	}
	var flags uint32
	if pre {
		flags = 0x2 // VS_FF_PRERELEASE
	}
	ms, ls := uint32(nums[0])<<16|uint32(nums[1]), uint32(nums[2])<<16|uint32(nums[3])
	var fixed bytes.Buffer
	binary.Write(&fixed, binary.LittleEndian, [13]uint32{
		0xFEEF04BD, 0x00010000, // signature, structure version 1.0
		ms, ls, ms, ls, // file and product version
		0x3F, flags,
		0x00040004, // VOS_NT_WINDOWS32
		0x1,        // VFT_APP
		0, 0, 0,
	})

	strs := [][2]string{
		{"CompanyName", about.Author},
		{"FileDescription", about.Name + ", " + about.Tagline},
		{"FileVersion", version},
		{"InternalName", about.Name},
		{"LegalCopyright", strings.Replace(about.Copyright, "(c)", "©", 1)},
		{"OriginalFilename", about.Name + ".exe"},
		{"ProductName", about.Name},
		{"ProductVersion", version},
		{"Comments", about.URL},
	}
	var table [][]byte
	for _, s := range strs {
		v := utf16z(s[1])
		table = append(table, verNode(s[0], v, uint16(len(v)/2), true))
	}
	// English (United States), Unicode: the program's output is English.
	const lang, codepage = 0x0409, 1200
	var translation bytes.Buffer
	binary.Write(&translation, binary.LittleEndian, [2]uint16{lang, codepage})

	root := verNode("VS_VERSION_INFO", fixed.Bytes(), uint16(fixed.Len()), false,
		verNode("StringFileInfo", nil, 0, true,
			verNode(fmt.Sprintf("%04X%04X", lang, codepage), nil, 0, true, table...)),
		verNode("VarFileInfo", nil, 0, true,
			verNode("Translation", translation.Bytes(), uint16(translation.Len()), false)))
	return resource{rtVersion, 1, root}, nil
}

// fileVersion turns "v1.2.3" or "1.2.3-rc.1" into the four numbers of the
// fixed version. A suffix, or "dev" (version 0.0.0.0), marks a pre-release.
func fileVersion(v string) (nums [4]uint16, pre bool, err error) {
	if v == "dev" {
		return nums, true, nil
	}
	core, suffix, _ := strings.Cut(strings.TrimPrefix(v, "v"), "-")
	core, _, _ = strings.Cut(core, "+")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return nums, false, fmt.Errorf("version %q is neither dev nor vMAJOR.MINOR.PATCH", v)
	}
	for i, p := range parts {
		n, err := strconv.ParseUint(p, 10, 16)
		if err != nil {
			return nums, false, fmt.Errorf("version %q is neither dev nor vMAJOR.MINOR.PATCH", v)
		}
		nums[i] = uint16(n)
	}
	return nums, suffix != "", nil
}

// verNode encodes one block of the version resource: length, value length,
// type (1 = text), key, value and children, each starting on 4 bytes.
// valueLen counts characters for text values and bytes otherwise.
func verNode(key string, value []byte, valueLen uint16, text bool, children ...[]byte) []byte {
	var b bytes.Buffer
	typ := uint16(0)
	if text {
		typ = 1
	}
	binary.Write(&b, binary.LittleEndian, [3]uint16{0, valueLen, typ})
	b.Write(utf16z(key))
	pad4(&b)
	b.Write(value)
	for _, c := range children {
		pad4(&b)
		b.Write(c)
	}
	out := b.Bytes()
	binary.LittleEndian.PutUint16(out, uint16(len(out)))
	return out
}

// utf16z encodes s as little-endian UTF-16 with a terminating zero.
func utf16z(s string) []byte {
	var b bytes.Buffer
	for _, u := range utf16.Encode([]rune(s)) {
		binary.Write(&b, binary.LittleEndian, u)
	}
	b.Write([]byte{0, 0})
	return b.Bytes()
}

func pad4(b *bytes.Buffer) {
	for b.Len()%4 != 0 {
		b.WriteByte(0)
	}
}

// syso builds the COFF object for one architecture.
func syso(arch string, res []resource) ([]byte, error) {
	m, ok := machines[arch]
	if !ok {
		return nil, fmt.Errorf("unsupported architecture %q", arch)
	}
	sort.Slice(res, func(i, j int) bool {
		if res[i].typ != res[j].typ {
			return res[i].typ < res[j].typ
		}
		return res[i].id < res[j].id
	})

	// Group leaves by type.
	var types []uint16
	byType := map[uint16][]resource{}
	for _, r := range res {
		if _, ok := byType[r.typ]; !ok {
			types = append(types, r.typ)
		}
		byType[r.typ] = append(byType[r.typ], r)
	}

	const dirSize, entrySize, dataEntrySize = 16, 8, 16
	const langNeutral = 0x0409 // English (United States), the common default

	// Layout: root directory, type directories, language directories, data
	// entries, then the data itself (8-byte aligned).
	rootLen := dirSize + entrySize*len(types)
	typeDirLen := 0
	for _, t := range types {
		typeDirLen += dirSize + entrySize*len(byType[t])
	}
	langDirLen := len(res) * (dirSize + entrySize)
	dataEntriesOff := rootLen + typeDirLen + langDirLen
	dataOff := align8(dataEntriesOff + dataEntrySize*len(res))

	var sec bytes.Buffer
	w := func(v any) { binary.Write(&sec, binary.LittleEndian, v) }
	dir := func(n int) {
		w(struct {
			Chars, Time              uint32
			Major, Minor, Named, IDs uint16
		}{0, 0, 0, 0, 0, uint16(n)})
	}

	// Root: one entry per type, pointing to the type directories.
	dir(len(types))
	off := rootLen
	for _, t := range types {
		w([2]uint32{uint32(t), 0x80000000 | uint32(off)})
		off += dirSize + entrySize*len(byType[t])
	}
	// Type directories: one entry per id, pointing to language directories.
	langOff := rootLen + typeDirLen
	leaf := 0
	for _, t := range types {
		dir(len(byType[t]))
		for _, r := range byType[t] {
			w([2]uint32{uint32(r.id), 0x80000000 | uint32(langOff+leaf*(dirSize+entrySize))})
			leaf++
		}
	}
	// Language directories: one language each, pointing to a data entry.
	ordered := make([]resource, 0, len(res))
	for _, t := range types {
		ordered = append(ordered, byType[t]...)
	}
	for i := range ordered {
		dir(1)
		w([2]uint32{langNeutral, uint32(dataEntriesOff + i*dataEntrySize)})
	}
	// Data entries; OffsetToData is relocated by the linker.
	var relocs []uint32
	pos := dataOff
	for _, r := range ordered {
		relocs = append(relocs, uint32(sec.Len()))
		w([4]uint32{uint32(pos), uint32(len(r.data)), 0, 0})
		pos = align8(pos + len(r.data))
	}
	for sec.Len() < dataOff {
		sec.WriteByte(0)
	}
	for _, r := range ordered {
		sec.Write(r.data)
		for sec.Len()%8 != 0 {
			sec.WriteByte(0)
		}
	}

	// COFF file: header, one section header, section data, relocations,
	// one symbol for the section, empty string table.
	const fileHeader, sectionHeader, relocSize, symbolSize = 20, 40, 10, 18
	rawOff := fileHeader + sectionHeader
	relocOff := rawOff + sec.Len()
	symOff := relocOff + relocSize*len(relocs)

	var out bytes.Buffer
	o := func(v any) { binary.Write(&out, binary.LittleEndian, v) }
	o(struct {
		Machine, Sections          uint16
		Time, SymPtr, Symbols      uint32
		OptHeader, Characteristics uint16
	}{m.machine, 1, 0, uint32(symOff), 1, 0, 0})
	o(struct {
		Name                                  [8]byte
		VSize, VAddr, RawSize, RawPtr, RelPtr uint32
		LinePtr                               uint32
		Relocs, Lines                         uint16
		Characteristics                       uint32
	}{[8]byte{'.', 'r', 's', 'r', 'c'}, 0, 0, uint32(sec.Len()), uint32(rawOff), uint32(relocOff), 0,
		uint16(len(relocs)), 0, 0x40000040}) // initialised data, readable
	out.Write(sec.Bytes())
	for _, r := range relocs {
		o(struct {
			Addr, Sym uint32
			Type      uint16
		}{r, 0, m.reloc})
	}
	o(struct {
		Name              [8]byte
		Value             uint32
		Section           int16
		Type              uint16
		Class, AuxSymbols uint8
	}{[8]byte{'.', 'r', 's', 'r', 'c'}, 0, 1, 0, 3, 0}) // static symbol of section 1
	o(uint32(4)) // string table: just its own size
	return out.Bytes(), nil
}

func align8(n int) int { return (n + 7) &^ 7 }
