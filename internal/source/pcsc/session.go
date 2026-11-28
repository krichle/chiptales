// SPDX-License-Identifier: MIT

package pcsc

import (
	"errors"
	"fmt"
	"sort"

	"github.com/krichle/chiptales/internal/card"
	"github.com/krichle/chiptales/internal/iso7816"
	"github.com/krichle/chiptales/internal/payment"
	"github.com/krichle/chiptales/internal/tlv"
)

// Transport sends one APDU to the card and returns the response with its
// status word. The PC/SC reader implements it; tests use a simulated card.
type Transport interface {
	Transmit(apdu []byte) ([]byte, error)
}

// Options control how much is read.
type Options struct {
	// GPO sends GET PROCESSING OPTIONS (--gpo). It increases the card's
	// transaction counter by one; without it chiptales reads in limited mode.
	GPO bool
}

// Exchange is one command and its response, for the trace.
type Exchange struct {
	Command, Response []byte
	Err               string
}

// Result is what one read produced.
type Result struct {
	Card    *card.Card
	Limited bool // read without GET PROCESSING OPTIONS
	Trace   []Exchange
}

// LimitedNote is printed after every read in limited mode.
const LimitedNote = "Limited mode: card was read without GET PROCESSING OPTIONS, some records may be missing. Use --gpo for a full read."

// Status words the reading sequence reacts to.
const (
	swOK               = 0x9000
	swRecordNotFound   = 0x6A83
	swFileNotFound     = 0x6A82
	swConditionsNotMet = 0x6985
)

// The GET DATA objects of the reading sequence: PIN try counter, ATC, last
// online ATC and the log format.
var getDataTags = []tlv.Tag{0x9F17, 0x9F36, 0x9F13, 0x9F4F}

// Blind reading in limited mode: SFI 1 to 10, records 1 to 16. A file whose
// first records are missing is tried up to record 4 before it is given up.
const (
	blindSFIs    = 10
	blindRecords = 16
	blindLead    = 4
	maxRounds    = 8 // GET RESPONSE / corrected-Le rounds per command
)

var (
	pse  = []byte("1PAY.SYS.DDF01")
	ppse = []byte("2PAY.SYS.DDF01")
)

// knownAIDs lists the AIDs tried when a card has no directory; tests
// replace it.
var knownAIDs = payment.KnownPaymentAIDs

// errNoApplication is returned when no payment application answers.
var errNoApplication = errors.New("no payment application found on the card")

type session struct {
	t           Transport
	contactless bool
	trace       []Exchange
	warnings    []string
}

// readCard runs the whole reading sequence (docs/roadmap.md) on one card.
func readCard(t Transport, atr []byte, contactless bool, o Options) (*Result, error) {
	s := &session{t: t, contactless: contactless}
	c := &card.Card{Source: "PC/SC card reader", ATR: atr}
	aids, dirs := s.discover()
	c.Apps = append(c.Apps, dirs...)
	res := &Result{Card: c, Limited: !o.GPO}
	for _, aid := range aids {
		app, limited := s.readApp(aid, o)
		res.Limited = res.Limited || limited
		c.Apps = append(c.Apps, app)
	}
	c.Warnings = s.warnings
	c.Limited = res.Limited
	res.Trace = s.trace
	if len(aids) == 0 {
		return res, errNoApplication
	}
	return res, nil
}

// exchange checks the command against the read-only allow-list, sends it
// and follows the T=0 rules: 61xx fetches the rest with GET RESPONSE, 6Cxx
// repeats the command with the corrected Le.
func (s *session) exchange(apdu []byte) ([]byte, uint16, error) {
	var data []byte
	for round := 0; round < maxRounds; round++ {
		if err := iso7816.CheckCommand(apdu); err != nil {
			return nil, 0, err
		}
		resp, err := s.t.Transmit(apdu)
		ex := Exchange{Command: append([]byte(nil), apdu...), Response: append([]byte(nil), resp...)}
		if err != nil {
			ex.Err = err.Error()
		}
		s.trace = append(s.trace, ex)
		if err != nil {
			return nil, 0, err
		}
		if len(resp) < 2 {
			return nil, 0, fmt.Errorf("response shorter than a status word: % X", resp)
		}
		sw1, sw2 := resp[len(resp)-2], resp[len(resp)-1]
		data = append(data, resp[:len(resp)-2]...)
		switch sw1 {
		case 0x61:
			apdu = []byte{0x00, 0xC0, 0x00, 0x00, sw2}
		case 0x6C:
			apdu = withLe(apdu, sw2)
		default:
			return data, uint16(sw1)<<8 | uint16(sw2), nil
		}
	}
	return nil, 0, fmt.Errorf("card kept asking for more rounds after % X", apdu[:4])
}

// withLe returns the command with its Le set to le.
func withLe(apdu []byte, le byte) []byte {
	out := append([]byte(nil), apdu...)
	switch {
	case len(out) == 4: // case 1
		return append(out, le)
	case len(out) == 5: // case 2: the fifth byte is Le
		out[4] = le
		return out
	}
	lc := int(out[4])
	if len(out) == 5+lc { // case 3
		return append(out, le)
	}
	out[len(out)-1] = le // case 4
	return out
}

func (s *session) warn(format string, args ...any) {
	s.warnings = append(s.warnings, fmt.Sprintf(format, args...))
}

func swText(sw uint16) string {
	st := iso7816.LookupSW(sw)
	return st.SW + " (" + st.Description + ")"
}

func (s *session) selectAID(aid []byte) ([]byte, uint16, error) {
	apdu := append([]byte{0x00, 0xA4, 0x04, 0x00, byte(len(aid))}, aid...)
	return s.exchange(append(apdu, 0x00))
}

func (s *session) readRecord(sfi, rec int) ([]byte, uint16, error) {
	return s.exchange([]byte{0x00, 0xB2, byte(rec), byte(sfi<<3 | 4), 0x00})
}

func (s *session) getData(t tlv.Tag) ([]byte, uint16, error) {
	b := t.Bytes()
	p1, p2 := byte(0), b[0]
	if len(b) == 2 {
		p1, p2 = b[0], b[1]
	}
	return s.exchange([]byte{0x80, 0xCA, p1, p2, 0x00})
}

func (s *session) gpo(pdolData []byte) ([]byte, uint16, error) {
	apdu := []byte{0x80, 0xA8, 0x00, 0x00, byte(len(pdolData) + 2), 0x83, byte(len(pdolData))}
	apdu = append(apdu, pdolData...)
	return s.exchange(append(apdu, 0x00))
}

// selected accepts a successful SELECT, including warnings such as 6283
// (application blocked), which still return the FCI.
func selected(sw uint16) bool { return sw == swOK || sw>>8 == 0x62 || sw>>8 == 0x63 }

func parseTLV(b []byte) []*tlv.Node {
	nodes, err := tlv.Parse(b)
	if err != nil {
		return nil
	}
	return nodes
}

func record(sfi, num int, data []byte) card.Record {
	r := card.Record{SFI: sfi, Number: num}
	if nodes, err := tlv.Parse(data); err == nil && len(nodes) > 0 {
		r.Data = nodes
	} else {
		r.Raw = data
	}
	return r
}

// discover finds the payment applications: from the PSE directory (contact),
// the PPSE (contactless), or by selecting known AIDs one by one.
func (s *session) discover() (aids [][]byte, dirs []*card.App) {
	if fci, sw, err := s.selectAID(pse); err == nil && selected(sw) {
		dir := &card.App{AID: pse, Directory: true, FCI: parseTLV(fci)}
		if n := tlv.Find(dir.FCI, 0x88); n != nil && len(n.Value) == 1 {
			sfi := int(n.Value[0])
			for rec := 1; rec <= blindRecords; rec++ {
				data, sw, err := s.readRecord(sfi, rec)
				if err != nil || sw != swOK {
					break
				}
				dir.Records = append(dir.Records, record(sfi, rec, data))
			}
		}
		dirs = append(dirs, dir)
		aids = directoryAIDs(dir)
	}
	if len(aids) == 0 {
		if fci, sw, err := s.selectAID(ppse); err == nil && selected(sw) {
			dir := &card.App{AID: ppse, Directory: true, FCI: parseTLV(fci)}
			dirs = append(dirs, dir)
			aids = directoryAIDs(dir)
		}
	}
	if len(aids) == 0 {
		// Two known AIDs can select the same application (partial
		// selection), so the name the card answers with (84) counts.
		seen := map[string]bool{}
		for _, known := range knownAIDs() {
			aid, err := tlv.DecodeHex(known)
			if err != nil {
				continue
			}
			fci, sw, err := s.selectAID(aid)
			if err != nil || !selected(sw) {
				continue
			}
			if n := tlv.Find(parseTLV(fci), 0x84); n != nil && len(n.Value) > 0 {
				aid = n.Value
			}
			if !seen[string(aid)] {
				seen[string(aid)] = true
				aids = append(aids, aid)
			}
		}
	}
	return aids, dirs
}

// isPaymentAID rejects applications known not to be payment applications,
// such as travel documents; unknown AIDs are assumed to be payment ones.
func isPaymentAID(aid []byte) bool {
	app, ok := payment.LookupAID(tlv.Hex(aid))
	return !ok || app.IsPayment()
}

// directoryAIDs lists the applications of a PSE or PPSE, highest priority
// (lowest 87 value, 0 = none) first.
func directoryAIDs(dir *card.App) [][]byte {
	type entry struct {
		aid  []byte
		prio int
	}
	var entries []entry
	seen := map[string]bool{}
	visit := func(nodes []*tlv.Node) {
		tlv.Walk(nodes, func(n *tlv.Node, _ int) {
			if n.Tag != 0x61 {
				return
			}
			aid := tlv.Find(n.Children, 0x4F)
			if aid == nil || len(aid.Value) == 0 || seen[string(aid.Value)] || !isPaymentAID(aid.Value) {
				return
			}
			seen[string(aid.Value)] = true
			prio := 16
			if p := tlv.Find(n.Children, 0x87); p != nil && len(p.Value) == 1 && p.Value[0]&0x0F != 0 {
				prio = int(p.Value[0] & 0x0F)
			}
			entries = append(entries, entry{aid.Value, prio})
		})
	}
	visit(dir.FCI)
	for _, r := range dir.Records {
		visit(r.Data)
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].prio < entries[j].prio })
	var out [][]byte
	for _, e := range entries {
		out = append(out, e.aid)
	}
	return out
}

// readApp reads one application. It reports whether the records were read
// in limited mode.
func (s *session) readApp(aid []byte, o Options) (*card.App, bool) {
	app := &card.App{AID: aid}
	fci, sw, err := s.selectAID(aid)
	if err != nil || !selected(sw) {
		s.selectFailed(aid, sw, err)
		return app, !o.GPO
	}
	app.FCI = parseTLV(fci)
	logSFI, logMax := 0, 0
	if n := tlv.Find(app.FCI, 0x9F4D); n != nil && len(n.Value) == 2 {
		logSFI, logMax = int(n.Value[0]), int(n.Value[1])
	}

	limited := true
	if o.GPO {
		var pdol []byte
		if n := tlv.Find(app.FCI, 0x9F38); n != nil {
			pdol = n.Value
		}
		resp, sw, err := s.gpo(pdolData(pdol, s.contactless))
		switch {
		case err != nil:
			s.warn("GET PROCESSING OPTIONS failed (%v); read in limited mode instead", err)
		case sw != swOK:
			s.warn("GET PROCESSING OPTIONS: %s; read in limited mode instead", swText(sw))
		default:
			app.GPO = parseTLV(resp)
			s.readAFL(app)
			limited = false
		}
	}
	if limited {
		s.readBlind(app, logSFI)
	}

	for _, t := range getDataTags {
		data, sw, err := s.getData(t)
		if err == nil && sw == swOK {
			app.GetData = append(app.GetData, parseTLV(data)...)
		}
	}

	if logSFI > 0 {
		l := &card.Log{}
		if n := tlv.Find(app.GetData, 0x9F4F); n != nil {
			l.Format = n.Value
		}
		for rec := 1; rec <= logMax; rec++ {
			data, sw, err := s.readRecord(logSFI, rec)
			if err != nil || sw != swOK {
				break
			}
			l.Records = append(l.Records, data)
		}
		app.Log = l
	}
	return app, limited
}

func (s *session) selectFailed(aid []byte, sw uint16, err error) {
	if err != nil {
		s.warn("SELECT %s failed: %v", tlv.Hex(aid), err)
		return
	}
	s.warn("SELECT %s: %s", tlv.Hex(aid), swText(sw))
}

// readAFL reads the records the card lists in its Application File Locator.
func (s *session) readAFL(app *card.App) {
	var afl []byte
	if n := tlv.Find(app.GPO, 0x94); n != nil {
		afl = n.Value
	} else if n := tlv.Find(app.GPO, 0x80); n != nil && len(n.Value) >= 2 {
		afl = n.Value[2:] // format 1: AIP, then the AFL
	}
	entries, err := payment.ParseAFL(afl)
	if err != nil {
		s.warn("the AFL cannot be decoded: %v", err)
		return
	}
	for _, e := range entries {
		for rec := e.First; rec <= e.Last; rec++ {
			data, sw, err := s.readRecord(e.SFI, rec)
			switch {
			case err != nil:
				s.warn("READ RECORD SFI %d record %d failed: %v", e.SFI, rec, err)
			case sw != swOK:
				s.warn("READ RECORD SFI %d record %d: %s", e.SFI, rec, swText(sw))
			default:
				app.Records = append(app.Records, record(e.SFI, rec, data))
			}
		}
	}
}

// readBlind tries SFI 1 to 10, records 1 to 16, without knowing the AFL.
// 6A83 ends an SFI once one of its records was read; before that it ends
// the SFI only at record blindLead, because some cards number the records
// of a file from 2. 6A82 and 6985 skip an SFI, any other error is noted.
// The log file is read separately.
func (s *session) readBlind(app *card.App, logSFI int) {
	for sfi := 1; sfi <= blindSFIs; sfi++ {
		if sfi == logSFI {
			continue
		}
		found := false
		for rec := 1; rec <= blindRecords; rec++ {
			data, sw, err := s.readRecord(sfi, rec)
			if err != nil {
				s.warn("READ RECORD SFI %d record %d failed: %v", sfi, rec, err)
				break
			}
			if sw == swOK {
				app.Records = append(app.Records, record(sfi, rec, data))
				found = true
				continue
			}
			if sw == swRecordNotFound && !found && rec < blindLead {
				continue
			}
			if sw != swRecordNotFound && sw != swFileNotFound && sw != swConditionsNotMet {
				s.warn("READ RECORD SFI %d record %d: %s", sfi, rec, swText(sw))
			}
			break
		}
	}
}

// Terminal values for the PDOL. Everything else is zero, as a terminal that
// asks for nothing in particular would send.
var (
	terminalCountry = []byte{0x02, 0x03} // 203, Czechia (9F1A)
	currencyCZK     = []byte{0x02, 0x03} // 203, CZK (5F2A)
	// Terminal Transaction Qualifiers (9F66) for contactless reads: EMV mode
	// and contact chip supported, online PIN and signature supported,
	// consumer device CVM supported.
	ttq = []byte{0x36, 0x00, 0x40, 0x00}
)

// pdolData fills the PDOL with the defaults of docs/roadmap.md: zeros,
// country and currency 203, and the TTQ only for contactless reads.
func pdolData(pdol []byte, contactless bool) []byte {
	entries, err := tlv.ParseDOL(pdol)
	if err != nil {
		return nil
	}
	var out []byte
	for _, e := range entries {
		v := make([]byte, e.Length)
		switch e.Tag {
		case 0x9F1A:
			rightAlign(v, terminalCountry)
		case 0x5F2A:
			rightAlign(v, currencyCZK)
		case 0x9F66:
			if contactless {
				copy(v, ttq)
			}
		}
		out = append(out, v...)
	}
	return out
}

// rightAlign puts a numeric value at the end of v, as BCD numbers are padded
// with leading zeros.
func rightAlign(v, num []byte) {
	if len(num) > len(v) {
		num = num[len(num)-len(v):]
	}
	copy(v[len(v)-len(num):], num)
}
