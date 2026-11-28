// SPDX-License-Identifier: MIT

// Package tlv parses BER-TLV data as used on chip cards (ISO/IEC 7816-4,
// ISO/IEC 8825-1): multi-byte tags, multi-byte lengths and nested
// constructed objects.
package tlv

import (
	"encoding/hex"
	"fmt"
	"strings"
)

// Tag is a BER-TLV tag, stored with its bytes packed big-endian
// (e.g. 0x9F07 for the two-byte tag 9F 07).
type Tag uint32

// String returns the tag as upper-case hex, e.g. "9F07".
func (t Tag) String() string {
	return strings.ToUpper(hex.EncodeToString(t.Bytes()))
}

// Bytes returns the encoded tag bytes.
func (t Tag) Bytes() []byte {
	switch {
	case t > 0xFFFFFF:
		return []byte{byte(t >> 24), byte(t >> 16), byte(t >> 8), byte(t)}
	case t > 0xFFFF:
		return []byte{byte(t >> 16), byte(t >> 8), byte(t)}
	case t > 0xFF:
		return []byte{byte(t >> 8), byte(t)}
	default:
		return []byte{byte(t)}
	}
}

// Constructed reports whether the tag announces nested TLV content.
func (t Tag) Constructed() bool {
	return t.Bytes()[0]&0x20 != 0
}

// ParseTag parses a tag written as hex ("9F07", "9f07", "0x9F07", "9F 07").
func ParseTag(s string) (Tag, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "0x"), "0X")
	s = strings.ReplaceAll(s, " ", "")
	b, err := hex.DecodeString(s)
	if err != nil || len(b) == 0 || len(b) > 4 {
		return 0, fmt.Errorf("invalid tag %q", s)
	}
	t, n, err := ReadTag(b)
	if err != nil || n != len(b) {
		return 0, fmt.Errorf("invalid tag %q: not a complete BER-TLV tag", s)
	}
	return t, nil
}

// Error describes malformed TLV data and where it starts.
type Error struct {
	Offset int
	Msg    string
}

func (e *Error) Error() string {
	return fmt.Sprintf("tlv: %s at offset %d", e.Msg, e.Offset)
}

// ReadTag decodes the tag at the start of b and returns it with its length in bytes.
func ReadTag(b []byte) (Tag, int, error) {
	if len(b) == 0 {
		return 0, 0, &Error{0, "missing tag"}
	}
	t := Tag(b[0])
	n := 1
	// Low five bits all set: the tag number continues in following bytes,
	// each with bit 8 set except the last.
	if b[0]&0x1F == 0x1F {
		for {
			if n >= len(b) {
				return 0, 0, &Error{0, "truncated tag"}
			}
			if n >= 4 {
				return 0, 0, &Error{0, "tag longer than 4 bytes"}
			}
			t = t<<8 | Tag(b[n])
			n++
			if b[n-1]&0x80 == 0 {
				break
			}
		}
	}
	return t, n, nil
}

// ReadLength decodes the BER length at the start of b and returns the length
// value and the number of bytes it occupied.
func ReadLength(b []byte) (int, int, error) {
	if len(b) == 0 {
		return 0, 0, &Error{0, "missing length"}
	}
	first := b[0]
	if first < 0x80 {
		return int(first), 1, nil
	}
	count := int(first & 0x7F)
	if count == 0 {
		return 0, 0, &Error{0, "indefinite length is not allowed"}
	}
	if count > 4 {
		return 0, 0, &Error{0, fmt.Sprintf("length field of %d bytes is too long", count)}
	}
	if len(b) < 1+count {
		return 0, 0, &Error{0, "truncated length"}
	}
	l := 0
	for _, c := range b[1 : 1+count] {
		l = l<<8 | int(c)
	}
	return l, 1 + count, nil
}

// Node is one parsed TLV object.
type Node struct {
	Tag      Tag
	Value    []byte
	Children []*Node // set for constructed tags whose value parsed cleanly
	Offset   int     // offset of the tag within the outermost buffer
	// ChildErr is set when a constructed tag's value is not valid TLV; the
	// value is then kept as raw bytes instead of failing the whole parse.
	ChildErr error
}

// Len returns the length of the value.
func (n *Node) Len() int { return len(n.Value) }

// Parse decodes all TLV objects in b. Padding bytes 00 and FF between
// objects are skipped, as chip cards may insert them. On malformed input the
// objects decoded so far are returned together with an *Error.
func Parse(b []byte) ([]*Node, error) {
	return parse(b, 0)
}

func parse(b []byte, base int) ([]*Node, error) {
	var out []*Node
	i := 0
	for i < len(b) {
		if b[i] == 0x00 || b[i] == 0xFF {
			i++
			continue
		}
		start := i
		tag, n, err := ReadTag(b[i:])
		if err != nil {
			return out, at(err, base+i)
		}
		i += n
		l, n, err := ReadLength(b[i:])
		if err != nil {
			return out, at(err, base+i)
		}
		i += n
		if l > len(b)-i {
			return out, &Error{base + start, fmt.Sprintf("tag %s claims %d bytes but only %d remain", tag, l, len(b)-i)}
		}
		node := &Node{Tag: tag, Value: b[i : i+l], Offset: base + start}
		if tag.Constructed() && l > 0 {
			kids, err := parse(node.Value, base+i)
			if err != nil {
				node.ChildErr = err
			} else {
				node.Children = kids
			}
		}
		out = append(out, node)
		i += l
	}
	return out, nil
}

func at(err error, off int) error {
	if e, ok := err.(*Error); ok {
		return &Error{off + e.Offset, e.Msg}
	}
	return err
}

// EncodeLength returns the BER encoding of a length.
func EncodeLength(l int) []byte {
	switch {
	case l < 0x80:
		return []byte{byte(l)}
	case l <= 0xFF:
		return []byte{0x81, byte(l)}
	case l <= 0xFFFF:
		return []byte{0x82, byte(l >> 8), byte(l)}
	default:
		return []byte{0x83, byte(l >> 16), byte(l >> 8), byte(l)}
	}
}

// Encode returns the BER-TLV encoding of tag and value.
func Encode(t Tag, value []byte) []byte {
	out := append(t.Bytes(), EncodeLength(len(value))...)
	return append(out, value...)
}

// Find returns the first node with the given tag, searching depth-first.
func Find(nodes []*Node, tag Tag) *Node {
	for _, n := range nodes {
		if n.Tag == tag {
			return n
		}
		if f := Find(n.Children, tag); f != nil {
			return f
		}
	}
	return nil
}

// Walk calls fn for every node depth-first, with its nesting depth.
func Walk(nodes []*Node, fn func(n *Node, depth int)) {
	var walk func([]*Node, int)
	walk = func(ns []*Node, d int) {
		for _, n := range ns {
			fn(n, d)
			walk(n.Children, d+1)
		}
	}
	walk(nodes, 0)
}

// DOLEntry is one entry of a Data Object List: a tag and the length the card
// expects for it, without a value.
type DOLEntry struct {
	Tag    Tag
	Length int
}

// ParseDOL decodes a Data Object List (PDOL, CDOL1, CDOL2, DDOL, log format).
func ParseDOL(b []byte) ([]DOLEntry, error) {
	var out []DOLEntry
	i := 0
	for i < len(b) {
		tag, n, err := ReadTag(b[i:])
		if err != nil {
			return out, at(err, i)
		}
		i += n
		l, n, err := ReadLength(b[i:])
		if err != nil {
			return out, at(err, i)
		}
		i += n
		out = append(out, DOLEntry{Tag: tag, Length: l})
	}
	return out, nil
}

// DecodeHex turns user-pasted hex into bytes. Spaces, newlines, tabs, colons
// and dashes are ignored, and an optional 0x prefix is accepted.
func DecodeHex(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "0x"), "0X")
	clean := strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\n', '\r', '\t', ':', '-':
			return -1
		}
		return r
	}, s)
	if len(clean)%2 != 0 {
		return nil, fmt.Errorf("hex has an odd number of digits (%d)", len(clean))
	}
	b, err := hex.DecodeString(clean)
	if err != nil {
		return nil, fmt.Errorf("invalid hex: %w", err)
	}
	return b, nil
}

// Hex formats bytes as upper-case hex without separators.
func Hex(b []byte) string {
	return strings.ToUpper(hex.EncodeToString(b))
}
