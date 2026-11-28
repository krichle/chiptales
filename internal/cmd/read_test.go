// SPDX-License-Identifier: MIT

package cmd

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/krichle/chiptales/internal/source/cardpeek"
	"github.com/krichle/chiptales/internal/source/pcsc"
	"github.com/krichle/chiptales/internal/source/pcsc/pcsctest"
)

// withReader replaces the reader layer with a simulated card built from the
// synthetic test card.
func withReader(t *testing.T, info pcsc.ReaderInfo, tune func(*pcsctest.Card)) *pcsctest.Card {
	t.Helper()
	ref, err := cardpeek.FromFile(synthetic).Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	sim := &pcsctest.Card{Ref: ref}
	if tune != nil {
		tune(sim)
	}
	oldList, oldOpen := listReaders, openReader
	t.Cleanup(func() { listReaders, openReader, contactlessRead = oldList, oldOpen, false })
	listReaders = func() ([]pcsc.ReaderInfo, error) { return []pcsc.ReaderInfo{info}, nil }
	openReader = func(string) (*pcsc.Reader, error) { return pcsc.NewReader(info, ref.ATR, sim), nil }
	return sim
}

var contactReader = pcsc.ReaderInfo{Index: 1, Name: "Simulated Reader 0", CardPresent: true}

func TestReaders(t *testing.T) {
	withReader(t, contactReader, nil)
	res := run(t, "", false, "readers", "--ascii")
	if res.code != ExitOK || !strings.Contains(res.stdout, " 1  Simulated Reader 0  card inserted - contact") {
		t.Errorf("readers (exit %d):\n%s%s", res.code, res.stdout, res.stderr)
	}
	listReaders = func() ([]pcsc.ReaderInfo, error) { return nil, nil }
	if res := run(t, "", false, "readers"); !strings.Contains(res.stdout, "No card reader found") || !strings.Contains(res.stdout, "without installing a driver") {
		t.Errorf("no readers:\n%s", res.stdout)
	}
	listReaders = func() ([]pcsc.ReaderInfo, error) { return nil, errors.New("the smart card service is not running") }
	if res := run(t, "", false, "readers"); res.code != ExitInput || !strings.Contains(res.stderr, "service is not running") {
		t.Errorf("service error: exit %d %s", res.code, res.stderr)
	}
}

func TestReadLimited(t *testing.T) {
	sim := withReader(t, contactReader, nil)
	res := run(t, "", false, "read", "--summary", "--ascii")
	if res.code != ExitOK {
		t.Fatalf("exit %d: %s", res.code, res.stderr)
	}
	for _, want := range []string{"read - Simulated Reader 0 - PAN masked", "Card summary", "4111 11** **** 1111", pcsc.LimitedNote} {
		if !strings.Contains(res.stdout, want) {
			t.Errorf("output lacks %q:\n%s", want, res.stdout)
		}
	}
	if sim.Count(0xA8) != 0 || len(sim.Blocked) != 0 {
		t.Errorf("limited read sent GPO %d times, %d blocked commands", sim.Count(0xA8), len(sim.Blocked))
	}
}

func TestReadWithGPO(t *testing.T) {
	sim := withReader(t, contactReader, func(s *pcsctest.Card) { s.GPORequired = true })
	res := run(t, "", false, "read", "--gpo", "--log", "--ascii")
	if res.code != ExitOK {
		t.Fatalf("exit %d: %s", res.code, res.stderr)
	}
	if !strings.Contains(res.stdout, "SAMPLE GROCERY PRAHA") || strings.Contains(res.stdout, "Limited mode") {
		t.Errorf("log output:\n%s", res.stdout)
	}
	if !strings.Contains(strings.Join(strings.Fields(res.stderr), " "), "increases the card's transaction counter (ATC) by one") || sim.Count(0xA8) != 1 {
		t.Errorf("GPO warning or command missing: %q, GPO sent %d times", res.stderr, sim.Count(0xA8))
	}
}

func TestReadContactless(t *testing.T) {
	info := contactReader
	info.Contactless = true
	sim := withReader(t, info, nil)
	if res := run(t, "", false, "read"); res.code != ExitUsage || !strings.Contains(res.stderr, "needs an interactive terminal") || len(sim.Sent) != 0 {
		t.Errorf("contactless without a terminal: exit %d %s, %d APDUs sent", res.code, res.stderr, len(sim.Sent))
	}
	if res := run(t, "no\n", true, "read"); res.code != ExitUsage || len(sim.Sent) != 0 {
		t.Errorf("unconfirmed contactless read: exit %d, %d APDUs sent", res.code, len(sim.Sent))
	}
	res := run(t, "read\n", true, "read", "--summary")
	if res.code != ExitOK || !strings.Contains(res.stderr, "contactless reader") || !strings.Contains(res.stdout, "Card summary") {
		t.Fatalf("confirmed contactless read: exit %d\n%s%s", res.code, res.stdout, res.stderr)
	}
	// One contactless card per run.
	if res := run(t, "read\n", true, "read"); res.code != ExitInput || !strings.Contains(res.stderr, "at most one contactless card") {
		t.Errorf("second contactless read: exit %d %s", res.code, res.stderr)
	}
}

func TestReadTrace(t *testing.T) {
	withReader(t, contactReader, nil)
	path := filepath.Join(t.TempDir(), "trace.txt")
	res := run(t, "", false, "read", "--trace", path, "--unmask")
	if res.code != ExitUsage {
		t.Fatalf("--unmask without a terminal must still be refused: exit %d", res.code)
	}
	res = run(t, "", false, "read", "--trace", path)
	if res.code != ExitOK {
		t.Fatalf("exit %d: %s", res.code, res.stderr)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	trace := string(b)
	if !strings.Contains(trace, "> 00A404000E315041592E5359532E444446303100") || !strings.Contains(trace, "# reader: Simulated Reader 0") {
		t.Errorf("trace lacks the PSE select:\n%.400s", trace)
	}
	// Redacted as with --redact: no full card number, no name.
	for _, secret := range []string{"4111111111111111", "53414D504C452F43415244484F4C444552"} {
		if strings.Contains(trace, secret) {
			t.Errorf("trace contains %s", secret)
		}
	}
	if !strings.Contains(trace, "411111******1111") {
		t.Error("trace should keep the masked card number")
	}
	// An existing file is never overwritten, and the card is not read.
	sim := withReader(t, contactReader, nil)
	if res := run(t, "", false, "read", "--trace", path); res.code != ExitInput || !strings.Contains(res.stderr, "already exists") || len(sim.Sent) != 0 {
		t.Errorf("existing trace file: exit %d %s, %d APDUs sent", res.code, res.stderr, len(sim.Sent))
	}
}

func TestReadUsage(t *testing.T) {
	withReader(t, contactReader, nil)
	tests := [][]string{
		{"read", "card.xml"},
		{"read", "--summary", "--log"},
		{"summary", synthetic, "--gpo"},
		{"show", synthetic, "--reader", "1"},
		{"read", "--trace"},
	}
	for _, args := range tests {
		if res := run(t, "", false, args...); res.code != ExitUsage {
			t.Errorf("%v: exit %d, want %d (%s)", args, res.code, ExitUsage, res.stderr)
		}
	}
	openReader = func(string) (*pcsc.Reader, error) { return nil, pcsc.ErrNoReaders }
	if res := run(t, "", false, "read"); res.code != ExitInput || !strings.Contains(res.stderr, "no card reader found") || !strings.Contains(res.stderr, "without installing a driver") {
		t.Errorf("no reader: exit %d %s", res.code, res.stderr)
	}
}

// Messages to standard error wrap at word boundaries.
func TestSayWraps(t *testing.T) {
	var errb strings.Builder
	say(&Env{Stderr: &errb}, strings.Repeat("word ", 30)+"end.")
	for _, l := range strings.Split(strings.TrimRight(errb.String(), "\n"), "\n") {
		if len(l) > 79 || strings.HasPrefix(l, "ord") {
			t.Errorf("line %q is too long or starts inside a word", l)
		}
	}
}

// The advice for a missing reader names the place to look on each system.
func TestNoReaderHelp(t *testing.T) {
	tests := []struct{ goos, want string }{
		{"windows", "Device Manager"},
		{"darwin", "reader maker's website"},
		{"linux", "pcscd.socket"},
		{"linux", "libccid"},
		{"freebsd", "pcscd.socket"},
	}
	for _, tt := range tests {
		if got := noReaderHelp(tt.goos); !strings.Contains(got, tt.want) || !strings.Contains(got, "without installing a driver") {
			t.Errorf("noReaderHelp(%q) = %q, want it to mention %q", tt.goos, got, tt.want)
		}
	}
}
