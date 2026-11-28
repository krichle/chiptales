// SPDX-License-Identifier: MIT

package pcsc

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/krichle/chiptales/internal/card"
	"github.com/krichle/chiptales/internal/source/cardpeek"
	"github.com/krichle/chiptales/internal/source/pcsc/pcsctest"
	"github.com/krichle/chiptales/internal/tlv"
)

func loadSynthetic(t *testing.T) *card.Card {
	t.Helper()
	c, err := cardpeek.FromFile("../../../testdata/visa-synthetic.xml").Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func paymentApp(c *card.Card) *card.App {
	for _, a := range c.Apps {
		if !a.Directory {
			return a
		}
	}
	return nil
}

func TestReadWithGPO(t *testing.T) {
	ref := loadSynthetic(t)
	sim := &pcsctest.Card{Ref: ref, GPORequired: true}
	res, err := readCard(sim, ref.ATR, false, Options{GPO: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Limited {
		t.Error("a read with GPO is not limited")
	}
	got, want := paymentApp(res.Card), paymentApp(ref)
	if got == nil || !bytes.Equal(got.AID, want.AID) {
		t.Fatalf("application not found: %+v", res.Card.Apps)
	}
	if len(got.Records) != len(want.Records) || len(got.GPO) == 0 || len(got.GetData) != 4 {
		t.Errorf("records %d (want %d), GPO %d, GET DATA %d", len(got.Records), len(want.Records), len(got.GPO), len(got.GetData))
	}
	if got.Log == nil || len(got.Log.Records) != 5 || !bytes.Equal(got.Log.Format, want.Log.Format) {
		t.Errorf("log = %+v", got.Log)
	}
	if n := sim.Count(0xA8); n != 1 {
		t.Errorf("GET PROCESSING OPTIONS sent %d times, want once", n)
	}
	if len(res.Card.Warnings) != 0 {
		t.Errorf("warnings: %v", res.Card.Warnings)
	}
	// The directory was read from the PSE.
	if len(res.Card.Apps) != 2 || !res.Card.Apps[0].Directory || len(res.Card.Apps[0].Records) != 1 {
		t.Errorf("PSE directory missing: %+v", res.Card.Apps[0])
	}
	if len(sim.Blocked) != 0 {
		t.Errorf("blocked commands reached the card: % X", sim.Blocked)
	}
	if len(res.Trace) != len(sim.Sent) {
		t.Errorf("trace has %d exchanges, %d were sent", len(res.Trace), len(sim.Sent))
	}
}

func TestReadLimited(t *testing.T) {
	ref := loadSynthetic(t)
	sim := &pcsctest.Card{Ref: ref}
	res, err := readCard(sim, ref.ATR, false, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Limited || sim.Count(0xA8) != 0 {
		t.Fatalf("limited mode must not send GET PROCESSING OPTIONS (sent %d)", sim.Count(0xA8))
	}
	got := paymentApp(res.Card)
	if len(got.Records) != len(paymentApp(ref).Records) || len(got.GPO) != 0 {
		t.Errorf("blind read found %d records, want %d", len(got.Records), len(paymentApp(ref).Records))
	}
	if got.Log == nil || len(got.Log.Records) != 5 {
		t.Errorf("log not read in limited mode: %+v", got.Log)
	}
	// SFI 11 (the log) is not part of the blind read; at most SFI 1 to 10
	// with 16 records each.
	for _, a := range sim.Sent {
		if a[1] == 0xB2 && int(a[3]>>3) > blindSFIs && int(a[3]>>3) != 11 || a[1] == 0xB2 && int(a[2]) > blindRecords {
			t.Errorf("READ RECORD outside the blind range: % X", a)
		}
	}
}

// A card that refuses READ RECORD before GPO: limited mode reads only the
// FCI, GET DATA and the log, and stays silent about 6985.
func TestReadLimitedCardRefuses(t *testing.T) {
	ref := loadSynthetic(t)
	sim := &pcsctest.Card{Ref: ref, GPORequired: true, SFIError: map[int]uint16{4: 0x6D00}}
	res, err := readCard(sim, ref.ATR, false, Options{})
	if err != nil {
		t.Fatal(err)
	}
	got := paymentApp(res.Card)
	if len(got.Records) != 0 || got.Log == nil || len(got.GetData) != 4 {
		t.Errorf("records %d, log %v, GET DATA %d", len(got.Records), got.Log != nil, len(got.GetData))
	}
	// Only the unusual status word is reported.
	if len(res.Card.Warnings) != 1 || !strings.Contains(res.Card.Warnings[0], "SFI 4 record 1: 6D00") {
		t.Errorf("warnings = %q", res.Card.Warnings)
	}
}

// Some cards number the records of a file from 2: the blind read still finds
// them, up to a first record of blindLead.
func TestReadLimitedLateFirstRecord(t *testing.T) {
	tests := []struct {
		shift, missing int
	}{
		{0, 0},
		{1, 0},
		{blindLead - 1, 0},
		{blindLead, 1},
	}
	for _, tt := range tests {
		ref := loadSynthetic(t)
		app := paymentApp(ref)
		for i := range app.Records {
			if app.Records[i].SFI == 1 {
				app.Records[i].Number += tt.shift
			}
		}
		sim := &pcsctest.Card{Ref: ref}
		res, err := readCard(sim, ref.ATR, false, Options{})
		if err != nil {
			t.Fatal(err)
		}
		if got, want := len(paymentApp(res.Card).Records), len(app.Records)-tt.missing; got != want {
			t.Errorf("first record %d: blind read found %d records, want %d", 1+tt.shift, got, want)
		}
		if len(res.Card.Warnings) != 0 {
			t.Errorf("first record %d: warnings %q", 1+tt.shift, res.Card.Warnings)
		}
	}
}

func TestReadT0(t *testing.T) {
	ref := loadSynthetic(t)
	plain := &pcsctest.Card{Ref: ref}
	want, err := readCard(plain, ref.ATR, false, Options{GPO: true})
	if err != nil {
		t.Fatal(err)
	}
	t0 := &pcsctest.Card{Ref: ref, T0: true}
	got, err := readCard(t0, ref.ATR, false, Options{GPO: true})
	if err != nil {
		t.Fatal(err)
	}
	if t0.Count(0xC0) == 0 {
		t.Fatal("the T=0 card should have needed GET RESPONSE")
	}
	a, b := paymentApp(want.Card), paymentApp(got.Card)
	if !bytes.Equal(pcsctest.Encode(a.FCI), pcsctest.Encode(b.FCI)) || len(a.Records) != len(b.Records) || len(a.GetData) != len(b.GetData) {
		t.Errorf("T=0 read differs: records %d/%d, GET DATA %d/%d", len(a.Records), len(b.Records), len(a.GetData), len(b.GetData))
	}
}

func TestDiscoveryFallbacks(t *testing.T) {
	ref := loadSynthetic(t)
	ppse := &pcsctest.Card{Ref: ref, NoPSE: true}
	res, err := readCard(ppse, nil, true, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Card.Apps[0].Directory && string(res.Card.Apps[0].AID) != "2PAY.SYS.DDF01" || paymentApp(res.Card) == nil {
		t.Errorf("PPSE fallback: %+v", res.Card.Apps)
	}

	none := &pcsctest.Card{Ref: ref, NoPSE: true, NoPPSE: true}
	res, err = readCard(none, nil, false, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Card.Apps) != 1 || tlv.Hex(res.Card.Apps[0].AID) != "A0000000031010" {
		t.Errorf("known AID fallback found %+v", res.Card.Apps)
	}

	empty := &pcsctest.Card{Ref: &card.Card{}, NoPSE: true, NoPPSE: true}
	if _, err := readCard(empty, nil, false, Options{}); !errors.Is(err, errNoApplication) {
		t.Errorf("a card without applications: %v", err)
	}
}

func TestPDOLData(t *testing.T) {
	pdol, _ := tlv.DecodeHex("9F66049F02069F03069F1A0295055F2A029A039C019F3704")
	contact := pdolData(pdol, false)
	contactless := pdolData(pdol, true)
	wantContact := "00000000" + "000000000000" + "000000000000" + "0203" + "0000000000" + "0203" + "000000" + "00" + "00000000"
	if tlv.Hex(contact) != wantContact {
		t.Errorf("contact PDOL data = %s", tlv.Hex(contact))
	}
	if !strings.HasPrefix(tlv.Hex(contactless), "36004000") || tlv.Hex(contactless)[8:] != wantContact[8:] {
		t.Errorf("contactless PDOL data = %s", tlv.Hex(contactless))
	}
	// A longer country field keeps the number right-aligned.
	long, _ := tlv.DecodeHex("9F1A03")
	if got := tlv.Hex(pdolData(long, false)); got != "000203" {
		t.Errorf("right alignment: %s", got)
	}
	if pdolData(nil, false) != nil {
		t.Error("no PDOL, no data")
	}
}

func TestWithLe(t *testing.T) {
	tests := map[string]string{
		"00A40400":                               "00A4040010",
		"80CA9F1700":                             "80CA9F1710",
		"00A404000E315041592E5359532E4444463031": "00A404000E315041592E5359532E444446303110",
		"00A404000E315041592E5359532E444446303100": "00A404000E315041592E5359532E444446303110",
	}
	for in, want := range tests {
		b, _ := tlv.DecodeHex(in)
		if got := tlv.Hex(withLe(b, 0x10)); got != want {
			t.Errorf("withLe(%s) = %s, want %s", in, got, want)
		}
	}
}

// Commands outside the allow-list never reach the transport.
func TestBlockedCommandNeverSent(t *testing.T) {
	sim := &pcsctest.Card{Ref: &card.Card{}}
	s := &session{t: sim}
	for _, apdu := range [][]byte{{0x00, 0x20, 0x00, 0x80, 0x00}, {0x80, 0xAE, 0x80, 0x00, 0x00}, {0xFF, 0xCA, 0x00, 0x00, 0x00}} {
		if _, _, err := s.exchange(apdu); err == nil {
			t.Errorf("% X was not blocked", apdu)
		}
	}
	if len(sim.Sent) != 0 {
		t.Errorf("%d blocked commands reached the card", len(sim.Sent))
	}
}

func TestPick(t *testing.T) {
	readers := []ReaderInfo{
		{Index: 1, Name: "ACS ACR39U ICC Reader 0"},
		{Index: 2, Name: "ACS ACR1252 1S CL Reader PICC 0", CardPresent: true},
		{Index: 3, Name: "ACS ACR1252 1S CL Reader SAM 0"},
	}
	tests := []struct {
		sel, want string
		ok        bool
	}{
		{"", "ACS ACR1252 1S CL Reader PICC 0", true}, // the only one with a card
		{"1", "ACS ACR39U ICC Reader 0", true},
		{"acr39", "ACS ACR39U ICC Reader 0", true},
		{"ACR1252", "", false}, // two match
		{"9", "", false},
		{"nothing", "", false},
	}
	for _, tt := range tests {
		got, err := pick(readers, tt.sel)
		if (err == nil) != tt.ok || got.Name != tt.want {
			t.Errorf("pick(%q) = %q, %v", tt.sel, got.Name, err)
		}
	}
	if _, err := pick(nil, ""); !errors.Is(err, ErrNoReaders) {
		t.Errorf("no readers: %v", err)
	}
	two := []ReaderInfo{{Index: 1, Name: "A"}, {Index: 2, Name: "B"}}
	if _, err := pick(two, ""); err == nil {
		t.Error("two readers without cards need --reader")
	}
	if got, _ := pick(readers[:1], ""); got.Index != 1 {
		t.Error("a single reader is picked without --reader")
	}
}

func TestIsContactless(t *testing.T) {
	tests := []struct {
		name string
		atr  string
		want bool
	}{
		{"ACS ACR39U ICC Reader 0", "3B6800000073C84013009000", false},
		{"Generic Smart Card Reader", "3B8880010000000000718100F9", true},
		{"ACS ACR1252 1S CL Reader PICC 0", "", true},
		{"Identiv uTrust 3700 F Contactless Reader 0", "", true},
		{"Gemalto USB SmartCard Reader 0", "3B6E00000031C071D66438D003008290009000", false},
	}
	for _, tt := range tests {
		atr, _ := tlv.DecodeHex(tt.atr)
		if got := IsContactless(tt.name, atr); got != tt.want {
			t.Errorf("IsContactless(%q, %s) = %v", tt.name, tt.atr, got)
		}
	}
}

// One Reader reads one card once.
func TestReaderReadsOnce(t *testing.T) {
	ref := loadSynthetic(t)
	r := &Reader{Info: ReaderInfo{Name: "Simulated reader"}, ATR: ref.ATR, t: &pcsctest.Card{Ref: ref}}
	c, err := r.Read(context.Background())
	if err != nil || c.SourceVersion != "Simulated reader" || r.Result == nil || !r.Result.Limited {
		t.Fatalf("read: %v %+v", err, r.Result)
	}
	if _, err := r.Read(context.Background()); err == nil {
		t.Error("a second read of the same connection must fail")
	}
}

// Reading from a reader is for payment cards only: identity applications
// are never selected, neither from a directory nor by trying known AIDs.
func TestOnlyPaymentApplications(t *testing.T) {
	ref := loadSynthetic(t)
	emrtd := []byte{0xA0, 0x00, 0x00, 0x02, 0x47, 0x10, 0x01}
	// A PPSE that lists a passport application next to the payment one.
	ref.Apps = append(ref.Apps, &card.App{AID: emrtd, FCI: []*tlv.Node{{Tag: 0x6F, Value: tlv.Encode(0x84, emrtd)}}})
	sim := &pcsctest.Card{Ref: ref, NoPSE: true}
	res, err := readCard(sim, nil, true, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range res.Card.Apps {
		if bytes.Equal(a.AID, emrtd) {
			t.Error("the passport application was read")
		}
	}
	for _, apdu := range sim.Sent {
		if apdu[1] == 0xA4 && bytes.Contains(apdu, emrtd) {
			t.Errorf("SELECT of a passport application was sent: % X", apdu)
		}
	}
	for _, aid := range knownAIDs() {
		if strings.HasPrefix(aid, "A000000247") {
			t.Errorf("%s is tried by direct selection", aid)
		}
	}
	if !isPaymentAID([]byte{0xA0, 0, 0, 0, 3, 0x10, 0x10}) || isPaymentAID(emrtd) || !isPaymentAID([]byte{0xF0, 1, 2, 3, 4}) {
		t.Error("isPaymentAID: Visa and unknown AIDs are payment, eMRTD is not")
	}
}

// Two known AIDs that select the same application read it once.
func TestDirectSelectionReadsAnApplicationOnce(t *testing.T) {
	ref := loadSynthetic(t)
	old := knownAIDs
	t.Cleanup(func() { knownAIDs = old })
	knownAIDs = func() []string { return []string{"A0000000031010", "A000000003", "A0000000041010"} }
	sim := &pcsctest.Card{Ref: ref, NoPSE: true, NoPPSE: true}
	res, err := readCard(sim, nil, false, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Card.Apps) != 1 || tlv.Hex(res.Card.Apps[0].AID) != "A0000000031010" {
		t.Errorf("applications: %d", len(res.Card.Apps))
	}
}
