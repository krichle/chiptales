// SPDX-License-Identifier: MIT

package iso7816

import (
	"errors"
	"testing"
)

// classes covers the interindustry class, the proprietary payment class and
// logical channel / secure messaging variants.
var classes = []byte{0x00, 0x80, 0x84, 0x8C, 0x01, 0x03, 0x0C, 0x40, 0xE0}

func TestAllowedCommandsPass(t *testing.T) {
	for ins := range allowed {
		for _, cla := range classes {
			if err := CheckCommand([]byte{cla, ins, 0x00, 0x00, 0x00}); err != nil {
				t.Errorf("CLA %02X INS %02X should be allowed: %v", cla, ins, err)
			}
		}
	}
	if len(allowed) != 5 {
		t.Fatalf("allow-list has %d entries; review any change to it", len(allowed))
	}
}

func TestBlockedCommands(t *testing.T) {
	blocked := map[byte]string{
		0x20: "VERIFY",
		0x24: "CHANGE REFERENCE DATA",
		0x2C: "RESET RETRY COUNTER",
		0xAE: "GENERATE APPLICATION CRYPTOGRAM",
		0x88: "INTERNAL AUTHENTICATE",
		0x84: "GET CHALLENGE",
		0x82: "EXTERNAL AUTHENTICATE",
		0xD6: "UPDATE BINARY",
		0xDC: "UPDATE RECORD",
		0xE2: "APPEND RECORD",
		0xDA: "PUT DATA",
		0xDB: "PUT DATA",
		0xD0: "WRITE BINARY",
		0xD2: "WRITE RECORD",
		0x0E: "ERASE BINARY",
		0xE0: "CREATE FILE",
		0xE4: "DELETE FILE",
		0x44: "ACTIVATE FILE",
		0x04: "DEACTIVATE FILE",
		0x16: "CARD BLOCK",
		0x18: "APPLICATION UNBLOCK",
		0x1E: "APPLICATION BLOCK",
		0x22: "MANAGE SECURITY ENVIRONMENT",
		0x2A: "PERFORM SECURITY OPERATION",
		0x70: "MANAGE CHANNEL",
		0xCB: "GET DATA (odd INS)",
		0xB0: "READ BINARY",
	}
	for ins, name := range blocked {
		for _, cla := range classes {
			err := CheckCommand([]byte{cla, ins, 0x00, 0x00, 0x04, 0x01, 0x02, 0x03, 0x04})
			var be *BlockedError
			if !errors.As(err, &be) {
				t.Errorf("%s (CLA %02X INS %02X) must be blocked", name, cla, ins)
			}
		}
	}
}

func TestEveryOtherInstructionBlocked(t *testing.T) {
	for i := 0; i < 256; i++ {
		ins := byte(i)
		err := CheckCommand([]byte{0x00, ins, 0x00, 0x00})
		_, isAllowed := allowed[ins]
		if isAllowed != (err == nil) {
			t.Errorf("INS %02X: allowed=%v err=%v", ins, isAllowed, err)
		}
	}
}

func TestReaderPseudoAPDUBlocked(t *testing.T) {
	for ins := range allowed {
		if CheckCommand([]byte{0xFF, ins, 0x00, 0x00}) == nil {
			t.Errorf("CLA FF INS %02X must be blocked", ins)
		}
	}
}

func TestMalformedAPDUBlocked(t *testing.T) {
	for _, apdu := range [][]byte{nil, {}, {0x00}, {0x00, 0xA4}, {0x00, 0xB2, 0x01}} {
		if CheckCommand(apdu) == nil {
			t.Errorf("APDU %X must be blocked", apdu)
		}
	}
}
