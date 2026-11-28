// SPDX-License-Identifier: MIT

// Package iso7816 explains ISO/IEC 7816-4 status words and command APDUs, and
// holds the read-only command allow-list (allowlist.go).
package iso7816

import (
	"embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/krichle/chiptales/internal/tlv"
)

//go:embed data/sw.json
var dataFS embed.FS

// Status is the explanation of a status word.
type Status struct {
	SW          string // the status word as 4 hex digits
	Pattern     string // the table entry that matched, e.g. 63CX
	Kind        string // ok, warning, error or unknown
	Description string
}

type swEntry struct {
	SW   string `json:"sw"`
	Kind string `json:"kind"`
	Desc string `json:"desc"`
}

var swTable []swEntry

func init() {
	b, err := dataFS.ReadFile("data/sw.json")
	if err != nil {
		panic(err)
	}
	var doc struct {
		SW []swEntry `json:"sw"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		panic("iso7816: sw.json: " + err.Error())
	}
	swTable = doc.SW
}

var wildcard = regexp.MustCompile(`\bX{1,2}\b`)

// ParseSW accepts "6A82", "6a 82" or "0x6A82".
func ParseSW(s string) (uint16, error) {
	b, err := tlv.DecodeHex(s)
	if err != nil || len(b) != 2 {
		return 0, fmt.Errorf("status word must be 2 bytes (4 hex digits), got %q", s)
	}
	return uint16(b[0])<<8 | uint16(b[1]), nil
}

// LookupSW explains a status word. The most specific table entry wins:
// exact codes first, then entries with fewer X wildcards.
func LookupSW(sw uint16) Status {
	code := fmt.Sprintf("%04X", sw)
	best, bestX := -1, 5
	for i, e := range swTable {
		x := strings.Count(e.SW, "X")
		if x < bestX && matches(e.SW, code) {
			best, bestX = i, x
		}
	}
	if best < 0 {
		return Status{SW: code, Kind: "unknown", Description: "Unknown status word."}
	}
	e := swTable[best]
	desc := e.Desc
	if bestX > 0 {
		// Replace the X placeholder in the text with the actual value.
		hexPart := code[4-bestX:]
		n, _ := strconv.ParseUint(hexPart, 16, 16)
		desc = wildcard.ReplaceAllString(desc, strconv.FormatUint(n, 10))
	}
	return Status{SW: code, Pattern: e.SW, Kind: e.Kind, Description: desc}
}

// StatusWords lists every entry of the table, for suggestions while typing.
// In SW and Pattern, X stands for any hex digit.
func StatusWords() []Status {
	out := make([]Status, len(swTable))
	for i, e := range swTable {
		out[i] = Status{SW: e.SW, Pattern: e.SW, Kind: e.Kind, Description: e.Desc}
	}
	return out
}

func matches(pattern, code string) bool {
	if len(pattern) != 4 {
		return false
	}
	for i := 0; i < 4; i++ {
		if pattern[i] != 'X' && pattern[i] != code[i] {
			return false
		}
	}
	return true
}

// insNames names common instructions, for messages and for explaining
// commands found in input data.
var insNames = map[byte]string{
	0x04: "DEACTIVATE FILE",
	0x0E: "ERASE BINARY",
	0x16: "CARD BLOCK",
	0x18: "APPLICATION UNBLOCK",
	0x1E: "APPLICATION BLOCK",
	0x20: "VERIFY",
	0x22: "MANAGE SECURITY ENVIRONMENT",
	0x24: "CHANGE REFERENCE DATA (PIN change)",
	0x2A: "PERFORM SECURITY OPERATION",
	0x2C: "RESET RETRY COUNTER (PIN unblock)",
	0x44: "ACTIVATE FILE",
	0x70: "MANAGE CHANNEL",
	0x82: "EXTERNAL AUTHENTICATE",
	0x84: "GET CHALLENGE",
	0x88: "INTERNAL AUTHENTICATE",
	0xA4: "SELECT",
	0xA8: "GET PROCESSING OPTIONS",
	0xAE: "GENERATE APPLICATION CRYPTOGRAM",
	0xB0: "READ BINARY",
	0xB2: "READ RECORD",
	0xC0: "GET RESPONSE",
	0xCA: "GET DATA",
	0xCB: "GET DATA",
	0xD0: "WRITE BINARY",
	0xD2: "WRITE RECORD",
	0xD6: "UPDATE BINARY",
	0xDA: "PUT DATA",
	0xDB: "PUT DATA",
	0xDC: "UPDATE RECORD",
	0xE0: "CREATE FILE",
	0xE2: "APPEND RECORD",
	0xE4: "DELETE FILE",
}

// InsName names an instruction byte.
func InsName(ins byte) string {
	if n, ok := insNames[ins]; ok {
		return n
	}
	return "unknown instruction"
}

// pinCommands carry PIN material in their data field.
var pinCommands = map[byte]bool{0x20: true, 0x24: true, 0x2C: true}

// IsPINCommand reports whether the APDU is VERIFY, PIN change or PIN unblock.
func IsPINCommand(apdu []byte) bool {
	return len(apdu) >= 2 && pinCommands[apdu[1]]
}

// FormatCommand formats a command APDU as hex. The data field of PIN
// commands is always replaced with asterisks; no option can turn that off.
func FormatCommand(apdu []byte) (s string, pinRedacted bool) {
	if !IsPINCommand(apdu) || len(apdu) <= 5 {
		return tlv.Hex(apdu), false
	}
	lc := int(apdu[4])
	end := 5 + lc
	if end > len(apdu) {
		end = len(apdu)
	}
	return tlv.Hex(apdu[:5]) + strings.Repeat("**", end-5) + tlv.Hex(apdu[end:]), true
}
