// SPDX-License-Identifier: MIT

// Package redact hides personal card data in everything chiptales prints.
//
// Three levels exist:
//
//   - Default: the card number (PAN) is masked to at most the first 6 and last 4 digits.
//   - Redact:  in addition, name, IBAN, BIC and expiry date are hidden.
//   - Unmask:  the full PAN is shown (only after explicit confirmation).
//
// Issuer discretionary data of the magnetic stripe equivalents and PIN
// blocks are hidden at every level; no option turns that off.
//
// A Masker learns the sensitive values from the card and then replaces them
// in any output string, in decimal, grouped and hex form.
package redact

import (
	"sort"
	"strings"

	"github.com/krichle/chiptales/internal/payment"
	"github.com/krichle/chiptales/internal/tlv"
)

// Mode is the redaction level.
type Mode int

const (
	Default Mode = iota
	Redact
	Unmask
)

// Masker replaces sensitive values in output text.
type Masker struct {
	mode  Mode
	pairs map[string]string
	list  []pair // sorted, longest first
}

type pair struct{ from, to string }

// New returns a Masker for the mode.
func New(mode Mode) *Masker {
	return &Masker{mode: mode, pairs: map[string]string{}}
}

// Mode returns the redaction level.
func (m *Masker) Mode() Mode { return m.mode }

// MaskPAN keeps at most the first 6 and last 4 digits. Short numbers keep
// only the last 4.
func MaskPAN(pan string) string {
	n := len(pan)
	if n <= 4 {
		return strings.Repeat("*", n)
	}
	keepStart := 6
	if n < 13 {
		keepStart = 0
	}
	if keepStart+4 > n {
		keepStart = n - 4
	}
	return pan[:keepStart] + strings.Repeat("*", n-keepStart-4) + pan[n-4:]
}

func group4(s string) string {
	var parts []string
	for len(s) > 4 {
		parts = append(parts, s[:4])
		s = s[4:]
	}
	return strings.Join(append(parts, s), " ")
}

func (m *Masker) add(from, to string) {
	if from == "" || from == to {
		return
	}
	// Very short values would match unrelated text; they are hidden by
	// the decoders instead.
	if len(from) < 4 {
		return
	}
	m.pairs[from] = to
	m.list = m.list[:0]
	for f, t := range m.pairs {
		m.list = append(m.list, pair{f, t})
	}
	sort.Slice(m.list, func(i, j int) bool {
		if len(m.list[i].from) != len(m.list[j].from) {
			return len(m.list[i].from) > len(m.list[j].from)
		}
		return m.list[i].from < m.list[j].from
	})
}

func stars(n int) string { return strings.Repeat("*", n) }

// AddPAN registers a card number.
func (m *Masker) AddPAN(pan string) {
	if m.mode == Unmask || pan == "" {
		return
	}
	masked := MaskPAN(pan)
	m.add(pan, masked)
	m.add(group4(pan), group4(masked))
}

// Learn walks TLV data and registers every sensitive value it finds.
func (m *Masker) Learn(nodes []*tlv.Node) {
	tlv.Walk(nodes, func(n *tlv.Node, _ int) {
		switch n.Tag {
		case 0x5A:
			pan := strings.TrimRight(tlv.Hex(n.Value), "F")
			m.AddPAN(pan)
			m.add(tlv.Hex(n.Value), m.maskDigits(tlv.Hex(n.Value), pan))
		case 0x57, 0x9F6B:
			m.learnTrack2(n.Value)
		case 0x56:
			m.learnTrack1(n.Value)
		case 0x9F1F, 0x9F20:
			// Always hidden, whatever the mode.
			m.add(tlv.Hex(n.Value), stars(2*len(n.Value)))
			m.add(string(n.Value), stars(len(n.Value)))
		case 0x5F20, 0x9F0B, 0x5F53, 0x5F54:
			if m.mode == Redact {
				m.add(tlv.Hex(n.Value), stars(2*len(n.Value)))
				text := strings.TrimSpace(string(n.Value))
				m.add(text, stars(len(text)))
			}
		case 0x5F24:
			if m.mode == Redact {
				m.add(tlv.Hex(n.Value), stars(2*len(n.Value)))
				if d, ok := payment.FormatDate(tlv.Hex(n.Value)); ok {
					m.add(d, "****-**-**")
				}
			}
		}
	})
}

// maskDigits masks the PAN part of a hex/digit string that starts with it.
func (m *Masker) maskDigits(s, pan string) string {
	if m.mode == Unmask || !strings.HasPrefix(s, pan) {
		return s
	}
	return MaskPAN(pan) + s[len(pan):]
}

func (m *Masker) learnTrack2(v []byte) {
	h := tlv.Hex(v)
	t, ok := payment.ParseTrack2(v)
	if !ok {
		m.add(h, stars(len(h)))
		return
	}
	m.AddPAN(t.PAN)
	pan := t.PAN
	if m.mode != Unmask {
		pan = MaskPAN(t.PAN)
	}
	exp := t.Expiry
	if m.mode == Redact {
		exp = stars(len(exp))
	}
	// PAN, separator, expiry, service code, then discretionary digits and
	// the F padding.
	rest := h[len(t.PAN)+1+4+3:]
	disc := strings.TrimRight(rest, "F")
	masked := pan + "D" + exp + t.ServiceCode + stars(len(disc)) + rest[len(disc):]
	m.add(h, masked)
}

func (m *Masker) learnTrack1(v []byte) {
	t, ok := payment.ParseTrack1(v)
	if !ok {
		m.add(tlv.Hex(v), stars(2*len(v)))
		m.add(string(v), stars(len(v)))
		return
	}
	m.AddPAN(t.PAN)
	s := string(v)
	parts := strings.SplitN(s, "^", 3)
	pan, name, tail := t.PAN, parts[1], parts[2]
	if m.mode != Unmask {
		pan = MaskPAN(pan)
	}
	exp := tail[:4]
	if m.mode == Redact {
		name = stars(len(name))
		exp = stars(4)
		if n := strings.TrimSpace(parts[1]); n != "" {
			m.add(n, stars(len(n)))
		}
	}
	masked := strings.Replace(parts[0], t.PAN, pan, 1) + "^" + name + "^" + exp + tail[4:7] + stars(len(tail)-7)
	m.add(s, masked)
	m.add(tlv.Hex(v), hexLike(s, masked))
}

// hexLike formats orig as hex, writing "**" for every character that is
// masked in masked (both strings have the same length).
func hexLike(orig, masked string) string {
	var b strings.Builder
	for i := 0; i < len(orig); i++ {
		if i < len(masked) && masked[i] == '*' && orig[i] != '*' {
			b.WriteString("**")
		} else {
			b.WriteString(tlv.Hex([]byte{orig[i]}))
		}
	}
	return b.String()
}

// Apply returns s with every registered sensitive value replaced.
func (m *Masker) Apply(s string) string {
	if m == nil {
		return s
	}
	for _, p := range m.list {
		if strings.Contains(s, p.from) {
			s = strings.ReplaceAll(s, p.from, p.to)
		}
	}
	return s
}
