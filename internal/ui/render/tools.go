// SPDX-License-Identifier: MIT

package render

import (
	"fmt"
	"strings"

	"github.com/krichle/chiptales/internal/about"
	"github.com/krichle/chiptales/internal/atr"
	"github.com/krichle/chiptales/internal/iso7816"
	"github.com/krichle/chiptales/internal/payment"
	"github.com/krichle/chiptales/internal/tlv"
)

// Hex writes a TLV analysis of arbitrary input. A trailing status word, if
// the data ends with one, is explained separately.
func (r *Renderer) Hex(data []byte) error {
	sw, hasSW := splitStatusWord(data)
	if hasSW {
		data = data[:len(data)-2]
	}
	if iso7816.IsPINCommand(data) {
		cmd, _ := iso7816.FormatCommand(data)
		r.Warn("Input is a " + iso7816.InsName(data[1]) + " command; the PIN block is always hidden.")
		r.KVs([]KV{{Label: "Command", Value: cmd}}, " ")
		return nil
	}
	nodes, err := tlv.Parse(data)
	r.Section(fmt.Sprintf("TLV data (%d bytes)", len(data)))
	m := r.M
	m.Learn(nodes)
	ctx := payment.NewContext()
	ctx.Learn(nodes)
	r.Nodes(nodes, ctx, "")
	if err != nil {
		r.blank()
		r.Warn(err.Error())
		if te, ok := err.(*tlv.Error); ok && te.Offset < len(data) {
			r.line("   " + r.T.Dim.Render("unparsed rest: ") + r.st(r.T.Hex, tlv.Hex(data[te.Offset:])))
		}
	}
	if hasSW {
		r.blank()
		r.SW(sw)
	}
	return err
}

// splitStatusWord detects a status word appended after complete TLV data,
// as in responses copied from Cardpeek's reader tab.
func splitStatusWord(data []byte) (uint16, bool) {
	if len(data) < 2 {
		return 0, false
	}
	sw := uint16(data[len(data)-2])<<8 | uint16(data[len(data)-1])
	sw1 := data[len(data)-2]
	if sw1 != 0x90 && sw1 != 0x61 && sw1 != 0x62 && sw1 != 0x63 && (sw1 < 0x64 || sw1 > 0x6F) {
		return 0, false
	}
	if len(data) == 2 {
		return sw, true
	}
	// Split only when the data without the last two bytes is clean TLV, and
	// those two bytes either break the parse or would form a separate empty
	// object at the very end (90 00 reads as an empty tag 90).
	if head, err := tlv.Parse(data[:len(data)-2]); err != nil || len(head) == 0 {
		return 0, false
	}
	all, err := tlv.Parse(data)
	if err != nil {
		return sw, true
	}
	last := all[len(all)-1]
	return sw, last.Offset == len(data)-2
}

// SW explains a status word.
func (r *Renderer) SW(sw uint16) {
	st := iso7816.LookupSW(sw)
	style := r.T.Value
	switch st.Kind {
	case "warning", "error":
		style = r.T.Warn
	}
	note := ""
	if st.Pattern != "" && st.Pattern != st.SW {
		note = "matches " + st.Pattern
	}
	r.KVs([]KV{
		{Label: "Status word", Value: st.SW, Note: note},
		{Label: "Kind", Value: st.Kind},
	}, " ")
	for _, l := range strings.Split(st.Description, "\n") {
		r.line(" " + style.Render(l))
	}
}

// ATR writes the full analysis of an answer to reset.
func (r *Renderer) ATR(a *atr.ATR) {
	r.Section("Answer To Reset " + r.T.G.Dot + " " + tlv.Hex(a.Raw))
	var protos []string
	for _, p := range a.Protocols {
		protos = append(protos, fmt.Sprintf("T=%d", p))
	}
	rows := []KV{
		{Label: "TS", Value: fmt.Sprintf("%02X", a.Raw[0]), Note: a.Convention},
	}
	for _, it := range a.Interface {
		rows = append(rows, KV{Label: it.Name, Value: it.Value, Note: it.Meaning})
	}
	rows = append(rows, KV{Label: "Protocols", Value: strings.Join(protos, ", ")})
	switch {
	case a.TCK != nil && a.TCKValid:
		rows = append(rows, KV{Label: "TCK", Value: fmt.Sprintf("%02X", *a.TCK), Note: "check byte is correct"})
	case a.TCK != nil:
		rows = append(rows, KV{Label: "TCK", Value: fmt.Sprintf("%02X", *a.TCK), Note: "check byte is WRONG", Warn: true})
	default:
		rows = append(rows, KV{Label: "TCK", Value: "none", Note: "not used when only T=0 is offered"})
	}
	r.KVs(rows, " ")
	r.blank()
	r.Sub(fmt.Sprintf("Historical bytes (%d) %s %s", len(a.Historical), r.T.G.Dot, a.HistoricalFormat()))
	if len(a.Historical) > 0 {
		r.line(" " + r.st(r.T.Hex, tlv.Hex(a.Historical)))
	}
	var hist []KV
	for _, it := range a.HistItems {
		hist = append(hist, KV{Label: it.Name, Value: it.Value, Note: it.Meaning})
	}
	r.KVs(hist, " ")
	r.blank()
	if a.Known != nil {
		r.KVs([]KV{{Label: "Known card", Value: a.Known.Name, Note: a.Known.Note}}, " ")
	} else {
		r.Note("Not in the built-in list of known ATRs.")
	}
	for _, w := range a.Warnings {
		r.Warn(w)
	}
}

// Version writes the version information.
func (r *Renderer) Version() {
	r.BigLogo()
	rows := []KV{
		{Label: "Version", Value: about.Version()},
	}
	if c := about.Commit(); c != "" {
		rows = append(rows, KV{Label: "Commit", Value: c})
	}
	rows = append(rows,
		KV{Label: "Copyright", Value: strings.TrimPrefix(about.Copyright, "Copyright ")},
		KV{Label: "License", Value: about.License, Note: "third-party licenses: chiptales licenses"},
		KV{Label: "Source", Value: about.URL},
	)
	r.KVs(rows, " ")
}

// Licenses writes the program license and the bundled third-party notices.
func (r *Renderer) Licenses(license, notices string) {
	r.Section(about.Name + " license")
	r.line(strings.TrimRight(license, "\n"))
	r.blank()
	r.Section("Third-party licenses")
	r.line(strings.TrimRight(notices, "\n"))
}
