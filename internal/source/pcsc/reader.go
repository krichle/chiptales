// SPDX-License-Identifier: MIT

package pcsc

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/krichle/chiptales/internal/card"
)

// ReaderInfo describes one connected card reader.
type ReaderInfo struct {
	Index       int // 1-based, as --reader takes it
	Name        string
	CardPresent bool
	Contactless bool
}

// Reader is an open connection to the card in one reader. It implements
// source.CardSource; one Reader reads one card once.
type Reader struct {
	Info    ReaderInfo
	ATR     []byte
	Options Options
	// Result is set by Read: the limited-mode flag and the trace.
	Result *Result

	t     Transport
	close func() error
}

// NewReader wraps a transport that is not a PC/SC reader, for example the
// simulated card of package pcsctest.
func NewReader(info ReaderInfo, atr []byte, t Transport) *Reader {
	return &Reader{Info: info, ATR: atr, t: t}
}

// Name describes the source for messages and the banner.
func (r *Reader) Name() string { return "card reader " + r.Info.Name }

// Read runs the reading sequence on the card.
func (r *Reader) Read(ctx context.Context) (*card.Card, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if r.Result != nil {
		return nil, errors.New("this card has already been read; chiptales reads one card once per run")
	}
	res, err := readCard(r.t, r.ATR, r.Info.Contactless, r.Options)
	r.Result = res
	if res != nil {
		res.Card.SourceVersion = r.Info.Name
	}
	if err != nil {
		return nil, err
	}
	return res.Card, nil
}

// Close ends the connection without resetting the card.
func (r *Reader) Close() error {
	if r.close == nil {
		return nil
	}
	err := r.close()
	r.close = nil
	return err
}

// IsContactless reports a contactless (ISO 14443) card or reader: PC/SC
// readers build the ATR of a contactless card as 3B 8x 80 01 …, and the
// reader names usually say so.
func IsContactless(readerName string, atr []byte) bool {
	if len(atr) >= 4 && atr[0] == 0x3B && atr[1]&0xF0 == 0x80 && atr[2] == 0x80 && atr[3] == 0x01 {
		return true
	}
	name := strings.ToLower(readerName)
	for _, w := range []string{"contactless", "picc", " cl ", "nfc"} {
		if strings.Contains(name+" ", w) {
			return true
		}
	}
	return false
}

// pick chooses the reader for --reader: empty picks the only reader or the
// only one with a card; a number is the index from "chiptales readers";
// anything else must match exactly one reader name (case-insensitive part).
func pick(readers []ReaderInfo, selector string) (ReaderInfo, error) {
	if len(readers) == 0 {
		return ReaderInfo{}, ErrNoReaders
	}
	if selector == "" {
		if len(readers) == 1 {
			return readers[0], nil
		}
		var withCard []ReaderInfo
		for _, r := range readers {
			if r.CardPresent {
				withCard = append(withCard, r)
			}
		}
		if len(withCard) == 1 {
			return withCard[0], nil
		}
		return ReaderInfo{}, errors.New("several card readers are connected; choose one with --reader (see chiptales readers)")
	}
	// A number is always a reader number, never part of a name.
	if _, err := strconv.Atoi(selector); err == nil {
		for _, r := range readers {
			if selector == strconv.Itoa(r.Index) {
				return r, nil
			}
		}
		return ReaderInfo{}, errors.New("there is no card reader number " + selector + " (see chiptales readers)")
	}
	var match []ReaderInfo
	for _, r := range readers {
		if strings.Contains(strings.ToLower(r.Name), strings.ToLower(selector)) {
			match = append(match, r)
		}
	}
	switch len(match) {
	case 1:
		return match[0], nil
	case 0:
		return ReaderInfo{}, errors.New("no card reader matches " + `"` + selector + `"` + " (see chiptales readers)")
	}
	return ReaderInfo{}, errors.New("more than one card reader matches " + `"` + selector + `"` + "; use its number from chiptales readers")
}

// Errors of the reader layer.
var (
	ErrNoReaders = errors.New("no card reader found; connect one and try again")
	ErrNoCard    = errors.New("there is no card in the reader")
)
