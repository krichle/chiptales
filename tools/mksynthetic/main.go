// SPDX-License-Identifier: MIT

// Command mksynthetic writes testdata/visa-synthetic.xml: a Cardpeek-style
// export of an INVENTED Visa card. Every value is made up; the card number is
// the public test number 4111 1111 1111 1111. Generating the file from TLV
// values keeps all lengths consistent.
//
//	go run ./tools/mksynthetic
package main

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/krichle/chiptales/internal/payment"
	"github.com/krichle/chiptales/internal/tlv"
)

func main() {
	out := filepath.Join("testdata", "visa-synthetic.xml")
	if len(os.Args) > 1 {
		out = os.Args[1]
	}
	if err := os.WriteFile(out, build(), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "mksynthetic:", err)
		os.Exit(1)
	}
}

func h(s string) []byte {
	b, err := hex.DecodeString(strings.ReplaceAll(s, " ", ""))
	if err != nil {
		panic(err)
	}
	return b
}

// obj is a TLV object to be written both as raw bytes and as a node tree.
type obj struct {
	tag  tlv.Tag
	val  []byte
	kids []obj
}

func p(tag tlv.Tag, v []byte) obj    { return obj{tag: tag, val: v} }
func ps(tag tlv.Tag, s string) obj   { return obj{tag: tag, val: []byte(s)} }
func c(tag tlv.Tag, kids ...obj) obj { return obj{tag: tag, kids: kids} }
func (o obj) encode() []byte         { return tlv.Encode(o.tag, o.value()) }
func encodeAll(objs ...obj) (out []byte) {
	for _, o := range objs {
		out = append(out, o.encode()...)
	}
	return out
}

func (o obj) value() []byte {
	if o.kids == nil {
		return o.val
	}
	return encodeAll(o.kids...)
}

type xw struct {
	buf   bytes.Buffer
	depth int
}

func (w *xw) line(s string) {
	w.buf.WriteString(strings.Repeat("  ", w.depth))
	w.buf.WriteString(s)
	w.buf.WriteByte('\n')
}

func esc(s string) string {
	var b bytes.Buffer
	_ = xmlEscape(&b, s)
	return b.String()
}

func xmlEscape(b *bytes.Buffer, s string) error {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&apos;")
	_, err := b.WriteString(r.Replace(s))
	return err
}

func (w *xw) text(name, v string) {
	w.line(fmt.Sprintf(`<attr name="%s">%s</attr>`, name, esc(v)))
}

func (w *xw) bytes(name string, v []byte) {
	w.line(fmt.Sprintf(`<attr name="%s" encoding="bytes">8:%s</attr>`, name, strings.ToUpper(hex.EncodeToString(v))))
}

func (w *xw) open(class, label string) {
	w.line("<node>")
	w.depth++
	w.text("classname", class)
	w.text("label", label)
}

func (w *xw) close() {
	w.depth--
	w.line("</node>")
}

// item writes a TLV object the way the export stores it: constructed tags as
// nodes with children, primitive tags with their value.
func (w *xw) item(o obj) {
	w.open("item", payment.TagName(o.tag))
	w.text("id", o.tag.String())
	w.text("size", fmt.Sprint(len(o.value())))
	if o.kids == nil {
		w.bytes("val", o.val)
	} else {
		for _, k := range o.kids {
			w.item(k)
		}
	}
	w.close()
}

func (w *xw) response(class, label string, objs ...obj) {
	raw := encodeAll(objs...)
	w.open(class, label)
	w.text("size", fmt.Sprint(len(raw)))
	w.bytes("val", raw)
	for _, o := range objs {
		w.item(o)
	}
	w.close()
}

func (w *xw) record(n int, objs ...obj) {
	w.open("record", "record")
	w.text("id", fmt.Sprint(n))
	for _, o := range objs {
		w.item(o)
	}
	w.close()
}

func build() []byte {
	visa := h("A0000000031010")
	pse := []byte("1PAY.SYS.DDF01")

	// Log format: date, time, amount, other amount, country, currency,
	// merchant, transaction type, ATC.
	logFormat := h("9A03 9F2103 9F0206 9F0306 9F1A02 5F2A02 9F4E14 9C01 9F3602")
	type tx struct {
		date, time, amount, country, currency, merchant, typ, atc string
	}
	txs := []tx{
		{"261028", "140211", "000000034900", "0203", "0203", "SAMPLE GROCERY PRAHA", "00", "0042"},
		{"261025", "091540", "000000120000", "0203", "0203", "SAMPLE BANK ATM", "01", "0041"},
		{"261020", "184703", "000000001250", "0040", "0978", "SAMPLE CAFE WIEN", "00", "0040"},
		{"261012", "120005", "000000002999", "0276", "0978", "SAMPLE BOOKS BERLIN", "00", "003F"},
		{"261003", "080102", "000000015000", "0203", "0203", "SAMPLE FUEL BRNO", "09", "003E"},
	}

	w := &xw{}
	w.buf.WriteString(`<?xml version="1.0" type="UTF-8"?>` + "\n")
	w.line("<cardpeek>")
	w.depth++
	w.line("<version>0.8.4</version>")
	w.open("card", "EMV")
	w.text("alt", "SYNTHETIC TEST CARD - all values are invented, not a real card")

	w.open("atr", "cold ATR")
	atr := h("3B6800000073C84013009000")
	w.text("size", fmt.Sprint(len(atr)))
	w.bytes("val", atr)
	w.close()

	// Payment System Environment directory.
	w.open("application", "application")
	w.text("id", "#"+strings.ToUpper(hex.EncodeToString(pse)))
	w.response("header", "answer to select",
		c(0x6F, p(0x84, pse), c(0xA5, p(0x88, h("01")), ps(0x5F2D, "csen"))))
	w.open("file", "file")
	w.text("id", "1")
	w.record(1, c(0x70, c(0x61, p(0x4F, visa), ps(0x50, "VISA CREDIT"), p(0x87, h("01")))))
	w.close()
	w.close()

	// The Visa application.
	w.open("application", "application")
	w.text("id", "#A0000000031010")
	w.response("header", "answer to select",
		c(0x6F,
			p(0x84, visa),
			c(0xA5,
				ps(0x50, "VISA CREDIT"),
				p(0x87, h("01")),
				p(0x9F38, h("9F6604 9F0206 9F0306 9F1A02 9505 5F2A02 9A03 9C01 9F3704")),
				ps(0x5F2D, "csen"),
				p(0x9F11, h("01")),
				ps(0x9F12, "Visa Credit"),
				c(0xBF0C, p(0x9F4D, h("0B0A"))),
			)))
	w.response("block", "processing_options",
		c(0x77,
			p(0x82, h("3900")),
			p(0x94, h("08010100 10010301 18010200")),
		))

	// GET DATA results sit directly below the application.
	for _, o := range []obj{
		p(0x9F36, h("0042")),
		p(0x9F13, h("0040")),
		p(0x9F17, h("03")),
		p(0x9F4F, logFormat),
	} {
		w.open("block", payment.TagName(o.tag))
		w.text("id", o.tag.String())
		w.text("size", fmt.Sprint(len(o.val)))
		w.bytes("val", o.val)
		w.close()
	}

	w.open("file", "file")
	w.text("id", "1")
	w.record(1, c(0x70,
		p(0x57, h("4111111111111111 D2912201 0000012345678F")),
		ps(0x5F20, "SAMPLE/CARDHOLDER"),
		ps(0x9F1F, "0000012345678"),
	))
	w.close()

	w.open("file", "file")
	w.text("id", "2")
	w.record(1, c(0x70,
		p(0x5A, h("4111111111111111")),
		p(0x5F24, h("291231")),
		p(0x5F25, h("241201")),
		p(0x5F28, h("0203")),
		p(0x5F34, h("01")),
		p(0x5F30, h("0201")),
		p(0x9F07, h("FF00")),
		p(0x9F08, h("0096")),
		p(0x9F0D, h("DC4000A800")),
		p(0x9F0E, h("0010000000")),
		p(0x9F0F, h("DC4004F800")),
		p(0x8E, h("00000000 00000000 4203 1E03 1F00")),
		p(0x9F42, h("0203")),
		p(0x9F44, h("02")),
		ps(0x5F53, "CZ0000000000000000000000"),
		ps(0x5F54, "TESTCZPP"),
	))
	w.record(2, c(0x70,
		p(0x8C, h("9F0206 9F0306 9F1A02 9505 5F2A02 9A03 9C01 9F3704 9F3501 9F4502 9F4C08 9F3403")),
		p(0x8D, h("8A02 9F0206 9F0306 9F1A02 9505 5F2A02 9A03 9C01 9F3704")),
		p(0x9F49, h("9F3704")),
	))
	w.record(3, c(0x70,
		p(0x8F, h("09")),
		p(0x9F32, h("03")),
		p(0x92, bytes.Repeat([]byte{0x5A, 0xA5}, 18)),
	))
	w.close()

	w.open("file", "file")
	w.text("id", "3")
	w.record(1, c(0x70,
		p(0x9F46, bytes.Repeat([]byte{0x11, 0x22, 0x33, 0x44}, 32)),
		p(0x9F47, h("03")),
		p(0x9F4A, h("82")),
	))
	w.record(2, c(0x70,
		p(0x90, bytes.Repeat([]byte{0xAB, 0xCD}, 72)),
		p(0x9F69, h("01 00000000 0000")),
		p(0xDF7F, h("CAFE")), // an issuer-proprietary tag no dictionary knows
	))
	w.close()

	// Transaction log.
	w.open("file", "log file")
	w.text("id", "11")
	w.open("block", "log format")
	w.bytes("val", logFormat)
	w.text("alt", "9A[3] 9F21[3] 9F02[6] 9F03[6] 9F1A[2] 5F2A[2] 9F4E[20] 9C[1] 9F36[2]")
	w.close()
	format, _ := tlv.ParseDOL(logFormat)
	for i, t := range txs {
		merchant := []byte(t.merchant)
		merchant = append(merchant, bytes.Repeat([]byte(" "), 20-len(merchant))...)
		values := map[tlv.Tag][]byte{
			0x9A: h(t.date), 0x9F21: h(t.time), 0x9F02: h(t.amount), 0x9F03: h("000000000000"),
			0x9F1A: h(t.country), 0x5F2A: h(t.currency), 0x9F4E: merchant, 0x9C: h(t.typ), 0x9F36: h(t.atc),
		}
		w.open("record", "record")
		w.text("id", fmt.Sprint(i+1))
		for _, f := range format {
			w.open("item", payment.TagName(f.Tag))
			w.text("size", fmt.Sprint(f.Length))
			w.bytes("val", values[f.Tag])
			w.close()
		}
		w.close()
	}
	w.close()

	// A node no part of chiptales understands, to show tolerant parsing.
	w.open("vendor-note", "synthetic unknown node")
	w.text("val", "This node is intentionally unknown.")
	w.close()

	w.close() // application
	w.close() // card
	w.depth--
	w.line("</cardpeek>")
	return w.buf.Bytes()
}
