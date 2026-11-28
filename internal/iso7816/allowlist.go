// SPDX-License-Identifier: MIT

package iso7816

// This file is the complete list of commands chiptales may ever send to a
// card. It is deliberately small and self-contained so it can be audited on
// its own. Every APDU must pass CheckCommand right before it is transmitted;
// there is no other path to the card reader.
//
// The check looks only at the instruction byte (INS), so no class byte (CLA)
// can turn a blocked command into an allowed one. CLA FF is rejected
// entirely: it addresses the reader itself (PC/SC pseudo-APDUs), not the card.

import "fmt"

// allowed lists every instruction chiptales may send. All are read-only.
var allowed = map[byte]string{
	0xA4: "SELECT",
	0xA8: "GET PROCESSING OPTIONS",
	0xB2: "READ RECORD",
	0xCA: "GET DATA",
	0xC0: "GET RESPONSE",
}

// BlockedError reports a command that is not on the allow-list.
type BlockedError struct {
	CLA, INS byte
	Reason   string
}

func (e *BlockedError) Error() string {
	return fmt.Sprintf("command blocked: CLA %02X INS %02X (%s): %s", e.CLA, e.INS, InsName(e.INS), e.Reason)
}

// CheckCommand returns nil only for a well-formed APDU whose instruction is on
// the allow-list.
func CheckCommand(apdu []byte) error {
	if len(apdu) < 4 {
		return &BlockedError{Reason: "APDU shorter than 4 bytes"}
	}
	cla, ins := apdu[0], apdu[1]
	if cla == 0xFF {
		return &BlockedError{CLA: cla, INS: ins, Reason: "reader pseudo-APDUs are not allowed"}
	}
	if _, ok := allowed[ins]; !ok {
		return &BlockedError{CLA: cla, INS: ins, Reason: "not on the read-only allow-list"}
	}
	return nil
}

// AllowedCommands returns the names of all allowed instructions.
func AllowedCommands() map[byte]string {
	out := make(map[byte]string, len(allowed))
	for k, v := range allowed {
		out[k] = v
	}
	return out
}
