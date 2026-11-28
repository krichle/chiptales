// SPDX-License-Identifier: MIT

//go:build !windows && !cgo

package pcsc

import "errors"

// Available reports whether this build can use card readers. On Linux and
// macOS the PC/SC library needs cgo; this build was made without it.
const Available = false

// ErrUnavailable explains why this build cannot read cards.
var ErrUnavailable = errors.New("this build of chiptales cannot use card readers (built without cgo); build it on this system with cgo and pcsclite, or read a Cardpeek export instead")

// Readers is not available without cgo.
func Readers() ([]ReaderInfo, error) { return nil, ErrUnavailable }

// Open is not available without cgo.
func Open(string) (*Reader, error) { return nil, ErrUnavailable }
