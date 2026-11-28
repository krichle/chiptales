// SPDX-License-Identifier: MIT

// Package cardpeek reads the XML file Cardpeek writes with "Save" in its card
// view. The format is described in docs/cardpeek-xml-format.md. This is an
// independent implementation written from that description; it contains no
// Cardpeek code.
//
// The parser is tolerant: anything it does not understand is kept as an
// unrecognised node instead of causing an error.
package cardpeek

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/krichle/chiptales/internal/card"
	"github.com/krichle/chiptales/internal/tlv"
)

// Export is a CardSource backed by a Cardpeek XML export.
type Export struct {
	path string
	r    io.Reader
}

// FromFile reads the export at path ("-" means standard input).
func FromFile(path string) *Export { return &Export{path: path} }

// FromReader reads an export from r.
func FromReader(name string, r io.Reader) *Export { return &Export{path: name, r: r} }

// Name implements source.CardSource.
func (e *Export) Name() string { return "Cardpeek export " + e.path }

// Read implements source.CardSource.
func (e *Export) Read(_ context.Context) (*card.Card, error) {
	var data []byte
	var err error
	switch {
	case e.r != nil:
		data, err = io.ReadAll(e.r)
	case e.path == "-":
		data, err = io.ReadAll(os.Stdin)
	default:
		data, err = os.ReadFile(e.path)
	}
	if err != nil {
		return nil, err
	}
	return Parse(data)
}

// node is a generic tree node as written by Cardpeek.
type node struct {
	attrs    map[string]value
	children []*node
}

type value struct {
	bytes   []byte
	text    string
	isBytes bool
}

func (n *node) get(name string) string {
	v, ok := n.attrs[name]
	if !ok {
		return ""
	}
	if v.isBytes {
		return tlv.Hex(v.bytes)
	}
	return v.text
}

func (n *node) bytesVal() ([]byte, bool) {
	v, ok := n.attrs["val"]
	if !ok || !v.isBytes {
		return nil, false
	}
	return v.bytes, true
}

// Parse converts Cardpeek XML into the card model.
func Parse(data []byte) (*card.Card, error) {
	root, version, err := parseXML(data)
	if err != nil {
		return nil, err
	}
	c := &card.Card{Source: "Cardpeek export", SourceVersion: version}
	for _, top := range root {
		if top.get("classname") == "card" {
			for _, ch := range top.children {
				interpretCardChild(c, ch, top.get("label"))
			}
			continue
		}
		interpretCardChild(c, top, "")
	}
	if len(c.Apps) == 0 && c.ATR == nil {
		c.Warnings = append(c.Warnings, "No ATR and no application found; is this an export of a payment card?")
	}
	return c, nil
}

// parseXML reads the generic node tree with a streaming decoder, so that
// unknown elements and attributes are simply skipped.
func parseXML(data []byte) ([]*node, string, error) {
	data = toValidUTF8(data)
	// Cardpeek writes a non-standard declaration (type= instead of
	// encoding=); drop the declaration so no parser has to care.
	if bytes.HasPrefix(bytes.TrimSpace(data), []byte("<?xml")) {
		trimmed := bytes.TrimSpace(data)
		if end := bytes.Index(trimmed, []byte("?>")); end > 0 {
			data = trimmed[end+2:]
		}
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false

	var stack []*node
	var roots []*node
	var version string
	sawRoot := false
	var inAttr *struct {
		name, enc string
		text      strings.Builder
	}
	inVersion := false
	var versionText strings.Builder

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, "", fmt.Errorf("not a valid Cardpeek export: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "cardpeek":
				sawRoot = true
			case "version":
				inVersion = true
				versionText.Reset()
			case "node":
				n := &node{attrs: map[string]value{}}
				if len(stack) > 0 {
					p := stack[len(stack)-1]
					p.children = append(p.children, n)
				} else {
					roots = append(roots, n)
				}
				stack = append(stack, n)
			case "attr":
				inAttr = &struct {
					name, enc string
					text      strings.Builder
				}{}
				for _, a := range t.Attr {
					switch a.Name.Local {
					case "name":
						inAttr.name = a.Value
					case "encoding", "type":
						// "type" was used before Cardpeek 0.8.3.
						inAttr.enc = a.Value
					}
				}
			}
		case xml.CharData:
			if inAttr != nil {
				inAttr.text.Write(t)
			} else if inVersion {
				versionText.Write(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "version":
				inVersion = false
				version = strings.TrimSpace(versionText.String())
			case "node":
				if len(stack) > 0 {
					stack = stack[:len(stack)-1]
				}
			case "attr":
				if inAttr != nil && len(stack) > 0 && inAttr.name != "" {
					stack[len(stack)-1].attrs[inAttr.name] = decodeValue(inAttr.text.String(), inAttr.enc)
				}
				inAttr = nil
			}
		}
	}
	if !sawRoot {
		return nil, "", fmt.Errorf("not a Cardpeek export: the <cardpeek> root element is missing")
	}
	return roots, version, nil
}

// toValidUTF8 reads bytes that are not valid UTF-8 as ISO 8859-1, which is
// what such bytes in card data most likely are.
func toValidUTF8(b []byte) []byte {
	if utf8.Valid(b) {
		return b
	}
	var out bytes.Buffer
	for len(b) > 0 {
		r, size := utf8.DecodeRune(b)
		if r == utf8.RuneError && size == 1 {
			out.WriteRune(rune(b[0]))
		} else {
			out.Write(b[:size])
		}
		b = b[size:]
	}
	return out.Bytes()
}

// decodeValue turns attribute text into bytes or text. Byte values look like
// "8:A000…" where the number is the bit width of each element (8 = hex bytes,
// 4 = nibbles, 1 = bits).
func decodeValue(s, enc string) value {
	raw := strings.TrimSpace(s)
	if len(raw) >= 2 && raw[1] == ':' && strings.ContainsRune("8421", rune(raw[0])) {
		if b, ok := decodeBytes(raw[0], raw[2:]); ok {
			return value{bytes: b, isBytes: true}
		}
	}
	if enc == "bytes" {
		// Bytes without a width prefix: read as plain hex.
		if b, ok := decodeBytes('8', raw); ok {
			return value{bytes: b, isBytes: true}
		}
	}
	s = strings.TrimPrefix(s, "t:")
	return value{text: strings.ReplaceAll(s, "\r\n", "\n")}
}

func decodeBytes(width byte, digits string) ([]byte, bool) {
	var clean []byte
	for i := 0; i < len(digits); i++ {
		c := digits[i]
		switch {
		case c >= '0' && c <= '9', c >= 'a' && c <= 'f', c >= 'A' && c <= 'F':
			clean = append(clean, c)
		case c == ' ', c == '\n', c == '\r', c == '\t':
		default:
			return nil, false
		}
	}
	hexVal := func(c byte) byte {
		switch {
		case c >= '0' && c <= '9':
			return c - '0'
		case c >= 'a' && c <= 'f':
			return c - 'a' + 10
		}
		return c - 'A' + 10
	}
	switch width {
	case '8', '4':
		// Nibble strings are packed two per byte; an odd count is padded
		// with a zero nibble on the right.
		if len(clean)%2 == 1 {
			clean = append(clean, '0')
		}
		out := make([]byte, len(clean)/2)
		for i := range out {
			out[i] = hexVal(clean[2*i])<<4 | hexVal(clean[2*i+1])
		}
		return out, true
	case '1':
		out := make([]byte, (len(clean)+7)/8)
		for i, c := range clean {
			if c != '0' && c != '1' {
				return nil, false
			}
			if c == '1' {
				out[i/8] |= 0x80 >> (i % 8)
			}
		}
		return out, true
	}
	return nil, false
}

// decorations are nodes Cardpeek adds next to the data; they carry Cardpeek's
// own interpretation, which chiptales replaces with its own decoding.
var decorations = map[string]bool{
	"afl information":          true,
	"possibly identified card": true,
}

func isDecoration(n *node) bool {
	return decorations[strings.ToLower(n.get("label"))]
}

func interpretCardChild(c *card.Card, n *node, parent string) {
	class := strings.ToLower(n.get("classname"))
	switch {
	case class == "atr":
		if b, ok := n.bytesVal(); ok && c.ATR == nil {
			c.ATR = b
		}
	case class == "application":
		c.Apps = append(c.Apps, interpretApp(c, n))
	default:
		if t, ok := toTLV(n); ok {
			c.Extra = append(c.Extra, t)
			return
		}
		if isDecoration(n) {
			return
		}
		addUnknown(c, n, parent)
	}
}

func interpretApp(c *card.Card, n *node) *card.App {
	app := &card.App{}
	id := strings.TrimPrefix(n.get("id"), "#")
	if b, err := tlv.DecodeHex(id); err == nil {
		app.AID = b
	}
	if s := string(app.AID); s == "1PAY.SYS.DDF01" || s == "2PAY.SYS.DDF01" {
		app.Directory = true
	}
	path := "application " + id

	for _, ch := range n.children {
		class := strings.ToLower(ch.get("classname"))
		label := strings.ToLower(ch.get("label"))
		switch {
		case class == "header" || strings.Contains(label, "select"):
			app.FCI = append(app.FCI, nodeData(c, ch, path)...)
		case strings.Contains(label, "processing"):
			app.GPO = append(app.GPO, nodeData(c, ch, path)...)
		case class == "file" && strings.Contains(label, "log"):
			app.Log = interpretLog(ch)
		case class == "file":
			sfi, _ := strconv.Atoi(ch.get("id"))
			for _, rec := range ch.children {
				if strings.ToLower(rec.get("classname")) == "item" && strings.Contains(strings.ToLower(rec.get("label")), "log") {
					// Proprietary log layout: raw records below a "log data" item.
					app.Log = interpretRawLog(app.Log, rec)
					continue
				}
				app.Records = append(app.Records, interpretRecord(c, rec, sfi, path))
			}
		default:
			if t, ok := toTLV(ch); ok {
				app.GetData = append(app.GetData, t)
				continue
			}
			if isDecoration(ch) {
				continue
			}
			addUnknown(c, ch, path)
		}
	}
	return app
}

// nodeData returns the TLV objects of a response node: parsed from its raw
// value when present, otherwise rebuilt from its child items.
func nodeData(c *card.Card, n *node, path string) []*tlv.Node {
	if b, ok := n.bytesVal(); ok && len(b) > 0 {
		nodes, err := tlv.Parse(b)
		if err == nil {
			return nodes
		}
		c.Warnings = append(c.Warnings, fmt.Sprintf("%s: %s: %v", path, n.get("label"), err))
	}
	var out []*tlv.Node
	for _, ch := range n.children {
		if t, ok := toTLV(ch); ok {
			out = append(out, t)
		} else if !isDecoration(ch) {
			addUnknown(c, ch, path)
		}
	}
	return out
}

func interpretRecord(c *card.Card, n *node, sfi int, path string) card.Record {
	num, _ := strconv.Atoi(n.get("id"))
	rec := card.Record{SFI: sfi, Number: num}
	for _, ch := range n.children {
		if t, ok := toTLV(ch); ok {
			rec.Data = append(rec.Data, t)
		} else if !isDecoration(ch) {
			addUnknown(c, ch, fmt.Sprintf("%s / SFI %d record %d", path, sfi, num))
		}
	}
	if len(rec.Data) == 0 {
		if b, ok := n.bytesVal(); ok {
			if nodes, err := tlv.Parse(b); err == nil && len(nodes) > 0 {
				rec.Data = nodes
			} else {
				rec.Raw = b
			}
		}
	}
	return rec
}

func interpretLog(n *node) *card.Log {
	l := &card.Log{}
	for _, ch := range n.children {
		class := strings.ToLower(ch.get("classname"))
		label := strings.ToLower(ch.get("label"))
		switch {
		case strings.Contains(label, "format"):
			if b, ok := ch.bytesVal(); ok {
				l.Format = b
			}
		case class == "record":
			if b, ok := ch.bytesVal(); ok {
				l.Records = append(l.Records, b)
				continue
			}
			// Records are stored as one item per field; join them back
			// into the raw record in field order.
			var rec []byte
			for _, f := range ch.children {
				if b, ok := f.bytesVal(); ok {
					rec = append(rec, b...)
				}
			}
			l.Records = append(l.Records, rec)
		}
	}
	return l
}

func interpretRawLog(l *card.Log, n *node) *card.Log {
	if l == nil {
		l = &card.Log{}
	}
	for _, rec := range n.children {
		if b, ok := rec.bytesVal(); ok {
			l.Records = append(l.Records, b)
		}
	}
	return l
}

// toTLV rebuilds a TLV object from a node whose id is a tag. Children of a
// primitive tag are Cardpeek's decorations (bit lists, AFL items) and are
// ignored; children of a constructed tag are its nested objects.
func toTLV(n *node) (*tlv.Node, bool) {
	id := n.get("id")
	if id == "" || strings.HasPrefix(id, "#") {
		return nil, false
	}
	tag, err := tlv.ParseTag(id)
	if err != nil {
		return nil, false
	}
	raw, hasBytes := n.bytesVal()
	if tag.Constructed() {
		if hasBytes {
			if kids, err := tlv.Parse(raw); err == nil {
				return &tlv.Node{Tag: tag, Value: raw, Children: kids}, true
			}
		}
		var kids []*tlv.Node
		var value []byte
		for _, ch := range n.children {
			if k, ok := toTLV(ch); ok {
				kids = append(kids, k)
				value = append(value, tlv.Encode(k.Tag, k.Value)...)
			}
		}
		if len(kids) == 0 && !hasBytes {
			return nil, false
		}
		if len(kids) == 0 {
			return &tlv.Node{Tag: tag, Value: raw}, true
		}
		return &tlv.Node{Tag: tag, Value: value, Children: kids}, true
	}
	if !hasBytes {
		return nil, false
	}
	return &tlv.Node{Tag: tag, Value: raw}, true
}

func addUnknown(c *card.Card, n *node, path string) {
	u := card.Unknown{
		Path:  path,
		Class: n.get("classname"),
		Label: n.get("label"),
		ID:    n.get("id"),
	}
	if b, ok := n.bytesVal(); ok {
		u.Value = b
	} else {
		u.Text = n.get("val")
	}
	c.Unrecognized = append(c.Unrecognized, u)
}
