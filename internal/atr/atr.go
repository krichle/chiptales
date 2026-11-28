// SPDX-License-Identifier: MIT

// Package atr explains a card's Answer To Reset (ISO/IEC 7816-3): the
// transmission convention, interface bytes, protocols, historical bytes
// (including compact-TLV) and the check byte.
package atr

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/krichle/chiptales/internal/payment"
	"github.com/krichle/chiptales/internal/tlv"
)

//go:embed data/atrs.json
var dataFS embed.FS

// Item is one explained part of the ATR.
type Item struct {
	Name    string // e.g. "TA1" or "Country code"
	Value   string // hex or text
	Meaning string
}

// Known is an entry of the built-in ATR list.
type Known struct {
	ATR  string `json:"atr"`
	Name string `json:"name"`
	Note string `json:"note"`
}

// ATR is a parsed answer to reset.
type ATR struct {
	Raw         []byte
	Convention  string
	Interface   []Item
	Protocols   []int
	Historical  []byte
	HistItems   []Item
	TCK         *byte
	TCKValid    bool
	Warnings    []string
	Known       *Known
	historyKind string
}

var known []Known

func init() {
	b, err := dataFS.ReadFile("data/atrs.json")
	if err != nil {
		panic(err)
	}
	var doc struct {
		ATRs []Known `json:"atrs"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		panic("atr: atrs.json: " + err.Error())
	}
	known = doc.ATRs
}

// Clock rate conversion factor Fi and maximum frequency for each TA1 high nibble.
var fiTable = [16]struct {
	fi   int
	fmax string
}{
	{372, "4"}, {372, "5"}, {558, "6"}, {744, "8"}, {1116, "12"}, {1488, "16"}, {1860, "20"}, {0, ""},
	{0, ""}, {512, "5"}, {768, "7.5"}, {1024, "10"}, {1536, "15"}, {2048, "20"}, {0, ""}, {0, ""},
}

// Baud rate adjustment factor Di for each TA1 low nibble.
var diTable = [16]int{0, 1, 2, 4, 8, 16, 32, 64, 12, 20, 0, 0, 0, 0, 0, 0}

// Parse decodes an ATR. Problems are collected as warnings, so a partly
// broken ATR is still explained as far as possible.
func Parse(raw []byte) (*ATR, error) {
	if len(raw) < 2 {
		return nil, fmt.Errorf("ATR must have at least 2 bytes (TS and T0)")
	}
	a := &ATR{Raw: raw}
	switch raw[0] {
	case 0x3B:
		a.Convention = "direct convention"
	case 0x3F:
		a.Convention = "inverse convention"
	default:
		a.Convention = "invalid"
		a.Warnings = append(a.Warnings, fmt.Sprintf("TS byte %02X is neither 3B nor 3F", raw[0]))
	}

	t0 := raw[1]
	k := int(t0 & 0x0F)
	a.Interface = append(a.Interface, Item{Name: "T0", Value: fmt.Sprintf("%02X", t0), Meaning: fmt.Sprintf("%d historical bytes; next: %s", k, presentList(t0>>4, 1))})

	pos := 2
	y := t0 >> 4
	group := 1
	needTCK := false
	for {
		for bit, letter := range []string{"A", "B", "C", "D"} {
			if y&(1<<bit) == 0 {
				continue
			}
			if pos >= len(raw) {
				a.Warnings = append(a.Warnings, fmt.Sprintf("T%s%d is announced but missing", letter, group))
				return a, nil
			}
			v := raw[pos]
			pos++
			name := fmt.Sprintf("T%s%d", letter, group)
			it := Item{Name: name, Value: fmt.Sprintf("%02X", v), Meaning: explainInterface(letter, group, v)}
			if letter == "D" {
				p := int(v & 0x0F)
				a.Protocols = append(a.Protocols, p)
				if p != 0 {
					needTCK = true
				}
				it.Meaning = fmt.Sprintf("protocol T=%d; next: %s", p, presentList(v>>4, group+1))
			}
			a.Interface = append(a.Interface, it)
		}
		if y&0x08 == 0 {
			break
		}
		y = raw[pos-1] >> 4
		group++
	}
	if len(a.Protocols) == 0 {
		// Without TD1 the card speaks T=0 only.
		a.Protocols = []int{0}
	}
	a.Protocols = uniq(a.Protocols)

	if pos+k > len(raw) {
		a.Warnings = append(a.Warnings, fmt.Sprintf("%d historical bytes announced, only %d present", k, len(raw)-pos))
		k = len(raw) - pos
	}
	a.Historical = raw[pos : pos+k]
	pos += k
	a.HistItems, a.historyKind = explainHistorical(a.Historical)

	if needTCK {
		if pos >= len(raw) {
			a.Warnings = append(a.Warnings, "TCK check byte is required but missing")
		} else {
			tck := raw[pos]
			a.TCK = &tck
			x := byte(0)
			for _, b := range raw[1 : pos+1] {
				x ^= b
			}
			a.TCKValid = x == 0
			if !a.TCKValid {
				a.Warnings = append(a.Warnings, "TCK check byte does not match")
			}
			pos++
		}
	}
	if pos < len(raw) {
		a.Warnings = append(a.Warnings, fmt.Sprintf("%d unexpected bytes after the ATR", len(raw)-pos))
	}
	a.Known = lookupKnown(raw)
	return a, nil
}

// HistoricalFormat names the format of the historical bytes.
func (a *ATR) HistoricalFormat() string { return a.historyKind }

func presentList(y byte, group int) string {
	var p []string
	for bit, letter := range []string{"A", "B", "C", "D"} {
		if y&(1<<bit) != 0 {
			p = append(p, fmt.Sprintf("T%s%d", letter, group))
		}
	}
	if len(p) == 0 {
		return "none"
	}
	return strings.Join(p, " ")
}

func uniq(in []int) []int {
	seen := map[int]bool{}
	var out []int
	for _, v := range in {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

func explainInterface(letter string, group int, v byte) string {
	switch {
	case letter == "A" && group == 1:
		f, d := fiTable[v>>4], diTable[v&0x0F]
		if f.fi == 0 || d == 0 {
			return "clock and speed factors (reserved values)"
		}
		return fmt.Sprintf("Fi=%d (max %s MHz), Di=%d: speed factor %d clock cycles per bit", f.fi, f.fmax, d, f.fi/d)
	case letter == "B" && group == 1:
		return "programming voltage (deprecated, normally 00)"
	case letter == "C" && group == 1:
		if v == 0xFF {
			return "minimum guard time"
		}
		return fmt.Sprintf("extra guard time of %d units", v)
	case letter == "C" && group == 2:
		return fmt.Sprintf("T=0 waiting time integer %d", v)
	case letter == "A" && group == 2:
		if v&0x10 != 0 {
			return fmt.Sprintf("specific mode T=%d, parameters implicit", v&0x0F)
		}
		return fmt.Sprintf("specific mode T=%d", v&0x0F)
	case letter == "A" && group >= 3:
		return fmt.Sprintf("T=1 maximum block size (IFSC) %d bytes", v)
	case letter == "B" && group >= 3:
		return fmt.Sprintf("T=1 waiting times: BWI %d, CWI %d", v>>4, v&0x0F)
	case letter == "C" && group >= 3:
		if v&1 != 0 {
			return "T=1 error detection: CRC"
		}
		return "T=1 error detection: LRC"
	}
	return "protocol parameter"
}

var compactTags = map[byte]string{
	0x1: "Country code",
	0x2: "Issuer identification number",
	0x3: "Card service data",
	0x4: "Initial access data",
	0x5: "Card issuer's data",
	0x6: "Pre-issuing data",
	0x7: "Card capabilities",
	0x8: "Status indicator",
	0xF: "Application identifier",
}

func explainHistorical(h []byte) ([]Item, string) {
	if len(h) == 0 {
		return nil, "none"
	}
	switch h[0] {
	case 0x80:
		return compactTLV(h[1:]), "compact-TLV (category 80)"
	case 0x00:
		items := []Item{}
		if len(h) >= 4 {
			body := h[1 : len(h)-3]
			if len(body) > 0 {
				items = append(items, Item{Name: "Proprietary data", Value: tlv.Hex(body)})
			}
			st := h[len(h)-3:]
			items = append(items, Item{Name: "Status", Value: tlv.Hex(st), Meaning: "life cycle and status word"})
		}
		return items, "proprietary with status (category 00)"
	case 0x10:
		return []Item{{Name: "DIR data reference", Value: tlv.Hex(h[1:])}}, "DIR data reference (category 10)"
	}
	return []Item{{Name: "Proprietary", Value: tlv.Hex(h), Meaning: printableOrEmpty(h)}}, "proprietary"
}

func compactTLV(b []byte) []Item {
	var items []Item
	for i := 0; i < len(b); {
		tag, l := b[i]>>4, int(b[i]&0x0F)
		i++
		if i+l > len(b) {
			items = append(items, Item{Name: "Truncated object", Value: tlv.Hex(b[i-1:])})
			break
		}
		v := b[i : i+l]
		i += l
		name, ok := compactTags[tag]
		if !ok {
			name = fmt.Sprintf("Object %X", tag)
		}
		it := Item{Name: name, Value: tlv.Hex(v)}
		switch tag {
		case 0x1:
			it.Meaning = countryName(tlv.Hex(v))
		case 0x2:
			it.Meaning = explainIIN(tlv.Hex(v))
		case 0x8:
			it.Meaning = "card life cycle and/or status word"
		case 0xF:
			if app, ok := payment.LookupAID(tlv.Hex(v)); ok {
				it.Meaning = app.Product
			}
		}
		items = append(items, it)
	}
	return items
}

// explainIIN recognises national registrations: an issuer number starting
// with D followed by a three-digit country code.
func explainIIN(iin string) string {
	if len(iin) >= 4 && iin[0] == 'D' {
		if c, ok := payment.LookupCountry(iin[1:4]); ok {
			return "national registration (D + " + iin[1:4] + " = " + c.Name + ")"
		}
	}
	return ""
}

func countryName(code string) string {
	if c, ok := payment.LookupCountry(code); ok {
		return c.Name
	}
	return ""
}

func printableOrEmpty(b []byte) string {
	for _, c := range b {
		if c < 0x20 || c > 0x7E {
			return ""
		}
	}
	return `"` + string(b) + `"`
}

func lookupKnown(raw []byte) *Known {
	h := tlv.Hex(raw)
	for i := range known {
		pattern := strings.ToUpper(strings.ReplaceAll(known[i].ATR, " ", ""))
		if len(pattern) != len(h) {
			continue
		}
		ok := true
		for j := 0; j < len(h); j += 2 {
			if pattern[j:j+2] != "XX" && pattern[j:j+2] != h[j:j+2] {
				ok = false
				break
			}
		}
		if ok {
			return &known[i]
		}
	}
	return nil
}
