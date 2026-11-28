// SPDX-License-Identifier: MIT

// Package pcsctest provides a simulated payment card for tests. It answers
// APDUs with the data of a card model, normally the synthetic test card, so
// the reading sequence can be tested without a reader and without real card
// data.
package pcsctest

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/krichle/chiptales/internal/card"
	"github.com/krichle/chiptales/internal/iso7816"
	"github.com/krichle/chiptales/internal/tlv"
)

// Status words the simulated card answers with.
const (
	OK               = 0x9000
	RecordNotFound   = 0x6A83
	FileNotFound     = 0x6A82
	ConditionsNotMet = 0x6985
	DataNotFound     = 0x6A88
	InsNotSupported  = 0x6D00
)

// Card is a simulated card built from a card model.
type Card struct {
	Ref    *card.Card
	NoPSE  bool // no PSE directory, as on a contactless interface
	NoPPSE bool // no PPSE either: applications must be selected directly
	T0     bool // answer like a T=0 card: 61xx and 6Cxx
	// GPORequired makes READ RECORD fail with 6985 until GPO was sent.
	GPORequired bool
	// SFIError answers every READ RECORD of an SFI with this status word.
	SFIError map[int]uint16

	// Sent holds every APDU the card received; Blocked those that are not
	// on the read-only allow-list (always empty when chiptales works).
	Sent, Blocked [][]byte

	selected *card.App
	gpoDone  bool
	pending  []byte
}

// Transmit answers one APDU.
func (s *Card) Transmit(apdu []byte) ([]byte, error) {
	s.Sent = append(s.Sent, append([]byte(nil), apdu...))
	if err := iso7816.CheckCommand(apdu); err != nil {
		s.Blocked = append(s.Blocked, apdu)
		return nil, errors.New("simulated card: blocked command reached the card")
	}
	data, status := s.answer(apdu)
	if s.T0 && status == OK && len(data) > 0 && apdu[1] != 0xC0 {
		if apdu[1] == 0xCA && apdu[len(apdu)-1] == 0x00 {
			return withSW(nil, 0x6C00|uint16(len(data))), nil // wrong Le: ask again
		}
		s.pending = data
		return withSW(nil, 0x6100|uint16(len(data))), nil
	}
	return withSW(data, status), nil
}

// Count returns how many APDUs with this instruction were sent.
func (s *Card) Count(ins byte) int {
	n := 0
	for _, a := range s.Sent {
		if len(a) > 1 && a[1] == ins {
			n++
		}
	}
	return n
}

func withSW(data []byte, sw uint16) []byte {
	return append(append([]byte(nil), data...), byte(sw>>8), byte(sw))
}

// Encode writes data objects back to BER-TLV.
func Encode(nodes []*tlv.Node) []byte {
	var out []byte
	for _, n := range nodes {
		out = append(out, tlv.Encode(n.Tag, n.Value)...)
	}
	return out
}

func (s *Card) app(aid []byte) *card.App {
	for _, a := range s.Ref.Apps {
		if bytes.Equal(a.AID, aid) {
			return a
		}
	}
	return nil
}

func (s *Card) answer(apdu []byte) ([]byte, uint16) {
	switch apdu[1] {
	case 0xC0:
		d := s.pending
		s.pending = nil
		return d, OK
	case 0xA4:
		if len(apdu) < 5 || len(apdu) < 5+int(apdu[4]) {
			return nil, 0x6700
		}
		aid := apdu[5 : 5+int(apdu[4])]
		switch {
		case string(aid) == "1PAY.SYS.DDF01" && s.NoPSE, string(aid) == "2PAY.SYS.DDF01" && s.NoPPSE:
			return nil, FileNotFound
		case string(aid) == "2PAY.SYS.DDF01":
			// The PPSE lists the applications in its FCI.
			var entries []byte
			for _, a := range s.Ref.Apps {
				if !a.Directory {
					entries = append(entries, tlv.Encode(0x61, tlv.Encode(0x4F, a.AID))...)
				}
			}
			return tlv.Encode(0x6F, append(tlv.Encode(0x84, aid), tlv.Encode(0xA5, tlv.Encode(0xBF0C, entries))...)), OK
		}
		a := s.app(aid)
		if a == nil {
			// Partial selection: the first application whose AID starts
			// with the given bytes.
			for _, c := range s.Ref.Apps {
				if !c.Directory && bytes.HasPrefix(c.AID, aid) {
					a = c
					break
				}
			}
		}
		if a == nil {
			return nil, FileNotFound
		}
		s.selected, s.gpoDone = a, false
		return Encode(a.FCI), OK
	case 0xA8:
		if s.selected == nil {
			return nil, ConditionsNotMet
		}
		s.gpoDone = true
		return Encode(s.selected.GPO), OK
	case 0xB2:
		return s.readRecord(int(apdu[3]>>3), int(apdu[2]))
	case 0xCA:
		if s.selected == nil {
			return nil, DataNotFound
		}
		tag := tlv.Tag(uint32(apdu[2])<<8 | uint32(apdu[3]))
		for _, n := range s.selected.GetData {
			if n.Tag == tag {
				return tlv.Encode(n.Tag, n.Value), OK
			}
		}
		return nil, DataNotFound
	}
	return nil, InsNotSupported
}

func (s *Card) readRecord(sfi, num int) ([]byte, uint16) {
	if st, ok := s.SFIError[sfi]; ok {
		return nil, st
	}
	if s.selected == nil {
		return nil, ConditionsNotMet
	}
	if s.GPORequired && !s.gpoDone && !s.selected.Directory {
		return nil, ConditionsNotMet
	}
	if n := tlv.Find(s.selected.FCI, 0x9F4D); n != nil && len(n.Value) == 2 && int(n.Value[0]) == sfi && s.selected.Log != nil {
		if num <= len(s.selected.Log.Records) {
			return s.selected.Log.Records[num-1], OK
		}
		return nil, RecordNotFound
	}
	found := false
	for _, r := range s.selected.Records {
		if r.SFI != sfi {
			continue
		}
		found = true
		if r.Number == num {
			if r.Raw != nil {
				return r.Raw, OK
			}
			return Encode(r.Data), OK
		}
	}
	if !found {
		return nil, FileNotFound
	}
	return nil, RecordNotFound
}

// String helps in test failures.
func (s *Card) String() string {
	return fmt.Sprintf("simulated card: %d APDUs sent, %d blocked", len(s.Sent), len(s.Blocked))
}
