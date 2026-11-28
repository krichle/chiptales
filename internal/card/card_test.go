// SPDX-License-Identifier: MIT

package card

import (
	"testing"

	"github.com/krichle/chiptales/internal/tlv"
)

func TestLogEntries(t *testing.T) {
	l := &Log{
		Format: []byte{0x9A, 0x03, 0x9F, 0x02, 0x06},
		Records: [][]byte{
			{0x26, 0x10, 0x28, 0x00, 0x00, 0x00, 0x03, 0x49, 0x00},
			{0x26, 0x10}, // truncated record: keeps what fits
		},
	}
	e, err := l.Entries()
	if err != nil {
		t.Fatal(err)
	}
	if len(e) != 2 || tlv.Hex(e[0][0x9A]) != "261028" || tlv.Hex(e[0][0x9F02]) != "000000034900" {
		t.Errorf("entries = %v", e)
	}
	if _, ok := e[1][0x9A]; ok {
		t.Error("truncated field must be left out")
	}
	if _, err := (&Log{Format: []byte{0x9F}}).Entries(); err == nil {
		t.Error("broken format must fail")
	}
}

func TestFindAndPaymentApps(t *testing.T) {
	pan := &tlv.Node{Tag: 0x5A, Value: []byte{0x41}}
	c := &Card{Apps: []*App{
		{Directory: true},
		{Records: []Record{{SFI: 1, Number: 1, Data: []*tlv.Node{{Tag: 0x70, Children: []*tlv.Node{pan}}}}}},
	}}
	apps := c.PaymentApps()
	if len(apps) != 1 || apps[0].Find(0x5A) != pan {
		t.Errorf("payment apps = %+v", apps)
	}
	if len(c.AllNodes()) != 1 {
		t.Errorf("all nodes = %d", len(c.AllNodes()))
	}
}
