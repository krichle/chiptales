// SPDX-License-Identifier: MIT

//go:build windows || cgo

package pcsc

import (
	"errors"
	"fmt"
	"testing"

	"github.com/ebfe/scard"
)

func TestNoReaders(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"success", nil, false},
		{"no readers", scard.ErrNoReadersAvailable, true},
		{"empty list on Windows", scard.ErrUnexpected, true},
		{"wrapped", fmt.Errorf("list: %w", scard.ErrNoReadersAvailable), true},
		{"service stopped", scard.ErrNoService, false},
		{"other error", errors.New("broken"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := noReaders(tt.err); got != tt.want {
				t.Errorf("noReaders(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}
