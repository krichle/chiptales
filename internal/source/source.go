// SPDX-License-Identifier: MIT

// Package source defines where card data comes from. Each implementation
// turns its input into the shared card model, so decoders and output never
// depend on the origin of the data.
package source

import (
	"context"

	"github.com/krichle/chiptales/internal/card"
)

// CardSource produces one card.
//
// Implementations:
//   - source/cardpeek: a Cardpeek XML export (phase 1)
//   - source/pcsc: a PC/SC card reader (phase 2)
type CardSource interface {
	// Name describes the source for messages, e.g. "Cardpeek export card.xml".
	Name() string
	// Read returns the card. It must not change the card's state beyond
	// what the read-only command allow-list permits.
	Read(ctx context.Context) (*card.Card, error)
}
