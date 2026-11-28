// SPDX-License-Identifier: MIT

// Package card is the source-independent model of a read chip card. Every
// CardSource (a Cardpeek export today, a PC/SC reader later) produces a Card,
// and the decoders and the user interface only ever see this model.
package card

import (
	"github.com/krichle/chiptales/internal/tlv"
)

// Card is everything read from one card.
type Card struct {
	Source        string // e.g. "Cardpeek export"
	SourceVersion string // e.g. "0.8.4"
	ATR           []byte
	Apps          []*App
	Extra         []*tlv.Node // card-level data objects outside any application
	Unrecognized  []Unknown   // input the source could not map to the model
	Warnings      []string
	// Limited is set when a reader read the card without GET PROCESSING
	// OPTIONS: data the card only gives after that command may be missing,
	// so a missing item does not mean that the card lacks it.
	Limited bool
}

// App is one application (or a PSE/PPSE directory) on the card.
type App struct {
	AID       []byte
	Directory bool // true for 1PAY.SYS.DDF01 / 2PAY.SYS.DDF01
	FCI       []*tlv.Node
	GPO       []*tlv.Node
	GetData   []*tlv.Node
	Records   []Record
	Log       *Log
}

// Record is one record read with READ RECORD.
type Record struct {
	SFI    int
	Number int
	Data   []*tlv.Node
	Raw    []byte // set when the record is not valid TLV
}

// Log is the transaction log of an application.
type Log struct {
	Format  []byte   // 9F4F value: tags and lengths of each record
	Records [][]byte // raw records, concatenated values in Format order
}

// Unknown is a piece of input that has no place in the model. It is shown
// to the user as unrecognised instead of being dropped silently.
type Unknown struct {
	Path  string
	Class string
	Label string
	ID    string
	Value []byte
	Text  string
}

// AllNodes returns every TLV node of the application, top-level only, in
// reading order: FCI, GPO, GET DATA, records.
func (a *App) AllNodes() []*tlv.Node {
	var out []*tlv.Node
	out = append(out, a.FCI...)
	out = append(out, a.GPO...)
	out = append(out, a.GetData...)
	for _, r := range a.Records {
		out = append(out, r.Data...)
	}
	return out
}

// Find returns the first data object with the tag anywhere in the application.
func (a *App) Find(t tlv.Tag) *tlv.Node {
	return tlv.Find(a.AllNodes(), t)
}

// AllNodes returns the data objects of all applications and card-level data.
func (c *Card) AllNodes() []*tlv.Node {
	var out []*tlv.Node
	for _, a := range c.Apps {
		out = append(out, a.AllNodes()...)
	}
	return append(out, c.Extra...)
}

// PaymentApps returns the applications that are not directories.
func (c *Card) PaymentApps() []*App {
	var out []*App
	for _, a := range c.Apps {
		if !a.Directory {
			out = append(out, a)
		}
	}
	return out
}

// LogEntry is one decoded transaction log record: values by tag.
type LogEntry map[tlv.Tag][]byte

// Entries splits the raw log records according to the log format.
func (l *Log) Entries() ([]LogEntry, error) {
	format, err := tlv.ParseDOL(l.Format)
	if err != nil {
		return nil, err
	}
	var out []LogEntry
	for _, rec := range l.Records {
		e := LogEntry{}
		i := 0
		for _, f := range format {
			if i+f.Length > len(rec) {
				break
			}
			e[f.Tag] = rec[i : i+f.Length]
			i += f.Length
		}
		out = append(out, e)
	}
	return out, nil
}
