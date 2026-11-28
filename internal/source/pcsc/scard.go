// SPDX-License-Identifier: MIT

//go:build windows || cgo

package pcsc

import (
	"errors"
	"fmt"

	"github.com/ebfe/scard"
)

// Available reports whether this build can use card readers. On Windows it
// always can (winscard.dll); on Linux and macOS only builds with cgo can.
const Available = true

// Readers lists the connected card readers and whether a card is in them.
func Readers() ([]ReaderInfo, error) {
	ctx, err := scard.EstablishContext()
	if err != nil {
		return nil, serviceError(err)
	}
	defer ctx.Release()
	return listReaders(ctx)
}

// noReaders reports whether listing the readers failed only because there
// are none. Besides the documented error, Windows can answer the size query
// with success and an empty list and then fail the read of that list with
// "unexpected error"; the scard package makes both calls.
func noReaders(err error) bool {
	return errors.Is(err, scard.ErrNoReadersAvailable) || errors.Is(err, scard.ErrUnexpected)
}

func listReaders(ctx *scard.Context) ([]ReaderInfo, error) {
	names, err := ctx.ListReaders()
	if noReaders(err) {
		return nil, nil
	}
	if err != nil {
		return nil, serviceError(err)
	}
	states := make([]scard.ReaderState, len(names))
	for i, n := range names {
		states[i] = scard.ReaderState{Reader: n, CurrentState: scard.StateUnaware}
	}
	// A zero timeout only reads the current state.
	if err := ctx.GetStatusChange(states, 0); err != nil && !errors.Is(err, scard.ErrTimeout) {
		return nil, serviceError(err)
	}
	out := make([]ReaderInfo, len(names))
	for i, st := range states {
		out[i] = ReaderInfo{
			Index:       i + 1,
			Name:        names[i],
			CardPresent: st.EventState&scard.StatePresent != 0,
			Contactless: IsContactless(names[i], st.Atr),
		}
	}
	return out, nil
}

// Open connects to the card in the chosen reader (see pick). The card is
// held in a transaction until Close, so no other program talks to it in
// between, and it is never reset.
func Open(selector string) (*Reader, error) {
	ctx, err := scard.EstablishContext()
	if err != nil {
		return nil, serviceError(err)
	}
	readers, err := listReaders(ctx)
	if err != nil {
		ctx.Release()
		return nil, err
	}
	info, err := pick(readers, selector)
	if err != nil {
		ctx.Release()
		return nil, err
	}
	if !info.CardPresent {
		ctx.Release()
		return nil, fmt.Errorf("%w %s", ErrNoCard, info.Name)
	}
	c, err := ctx.Connect(info.Name, scard.ShareShared, scard.ProtocolAny)
	if err != nil {
		ctx.Release()
		return nil, fmt.Errorf("cannot connect to the card in %s: %w", info.Name, err)
	}
	st, err := c.Status()
	if err != nil {
		c.Disconnect(scard.LeaveCard)
		ctx.Release()
		return nil, fmt.Errorf("cannot read the card status: %w", err)
	}
	if err := c.BeginTransaction(); err != nil {
		c.Disconnect(scard.LeaveCard)
		ctx.Release()
		return nil, fmt.Errorf("the card is in use by another program: %w", err)
	}
	info.Contactless = IsContactless(info.Name, st.Atr)
	return &Reader{
		Info: info,
		ATR:  st.Atr,
		t:    scardTransport{c},
		close: func() error {
			c.EndTransaction(scard.LeaveCard)
			err := c.Disconnect(scard.LeaveCard)
			ctx.Release()
			return err
		},
	}, nil
}

// scardTransport sends APDUs with SCardTransmit. Nothing else of the PC/SC
// API that could reach the card or the reader (Control, SetAttrib) is used.
type scardTransport struct{ c *scard.Card }

func (t scardTransport) Transmit(apdu []byte) ([]byte, error) {
	return t.c.Transmit(apdu)
}

func serviceError(err error) error {
	if errors.Is(err, scard.ErrNoService) || errors.Is(err, scard.ErrServiceStopped) {
		return fmt.Errorf("the smart card service is not running: %w", err)
	}
	return fmt.Errorf("card reader error: %w", err)
}
