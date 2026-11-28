// SPDX-License-Identifier: MIT

// Package pcsc reads payment cards directly from a PC/SC card reader (phase
// 2). It follows the read-only rules of docs/roadmap.md:
//
//   - every APDU passes iso7816.CheckCommand right before it is sent, and
//     only SCardTransmit reaches the card;
//   - GET PROCESSING OPTIONS only with --gpo, otherwise "limited mode";
//   - one Reader reads one card once; contactless reads are confirmed by
//     the caller every time.
//
// The reading sequence (session.go) only needs a Transport, so it is tested
// against a simulated card. The PC/SC part (scard.go) uses
// github.com/ebfe/scard: winscard.dll on Windows, pcsclite through cgo on
// Linux and macOS; builds without cgo get scard_none.go instead.
package pcsc
