// SPDX-License-Identifier: MIT

package cmd

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"

	"github.com/krichle/chiptales/internal/about"
	"github.com/krichle/chiptales/internal/redact"
	"github.com/krichle/chiptales/internal/source/pcsc"
	"github.com/krichle/chiptales/internal/tlv"
	"github.com/krichle/chiptales/internal/ui/render"
	"github.com/krichle/chiptales/internal/ui/style"
)

const readHelp = `Reads the payment card in a PC/SC card reader and shows everything, like show.
chiptales sends only read commands: SELECT, GET PROCESSING OPTIONS, READ RECORD,
GET DATA and GET RESPONSE. Every other command is blocked in the code.

  --reader <n|name>  which reader to use (see chiptales readers)
  --gpo              also send GET PROCESSING OPTIONS for a full read; it increases
                     the card's transaction counter by one, which the bank can see
  --trace <file>     save the commands and responses, redacted as with --redact
  --summary, --log   show the summary or the transaction log instead

Without --gpo the card is read in limited mode, which may miss some records.
A contactless card is read only after you confirm it, and at most once per run.`

// Hooks replaced in tests: the reader layer and the terminal check.
var (
	listReaders = pcsc.Readers
	openReader  = pcsc.Open
)

// contactlessRead is set after the first contactless read: one run reads at
// most one contactless card (docs/roadmap.md).
var contactlessRead bool

func runReaders(e *Env, o options, args []string) error {
	if len(args) > 0 {
		return usageError{"readers takes no arguments"}
	}
	list, err := listReaders()
	if err != nil {
		return err
	}
	r := newCommandRenderer(e, o, nil, "readers", "", false)
	r.Banner()
	if len(list) == 0 {
		r.Note("No card reader found. Connect one and try again.")
		r.Note(noReaderHelp(runtime.GOOS))
		return r.Flush()
	}
	var rows []render.KV
	for _, rd := range list {
		state := "no card"
		if rd.CardPresent {
			state = "card inserted"
		}
		kind := "contact"
		if rd.Contactless {
			kind = "contactless"
		}
		rows = append(rows, render.KV{Label: fmt.Sprint(rd.Index), Value: rd.Name, Note: state + " " + r.T.G.Dot + " " + kind})
	}
	r.KVs(rows, " ")
	r.Note("Read a card with: chiptales read --reader <number>")
	return r.Flush()
}

func runRead(e *Env, o options, args []string) error {
	if len(args) > 0 {
		return usageError{"read takes no file; it reads the card in the reader (choose one with --reader)"}
	}
	if o.summaryView && o.logView {
		return usageError{"choose either --summary or --log"}
	}
	if o.unmask {
		if err := confirmUnmask(e); err != nil {
			return err
		}
	}
	if o.trace != "" {
		// Fail before touching the card rather than lose the trace.
		if _, err := os.Stat(o.trace); err == nil {
			return fmt.Errorf("%s already exists; choose another file for --trace", o.trace)
		}
	}
	rd, err := openReader(o.reader)
	if errors.Is(err, pcsc.ErrNoReaders) {
		return hintError{err, noReaderHelp(runtime.GOOS)}
	}
	if err != nil {
		return err
	}
	defer rd.Close()

	if rd.Info.Contactless {
		if contactlessRead {
			return errors.New("chiptales reads at most one contactless card per run; start it again to read another")
		}
		if err := confirmContactless(e, rd.Info.Name); err != nil {
			return err
		}
		contactlessRead = true
	}
	if o.gpo {
		say(e, "Note: --gpo sends GET PROCESSING OPTIONS. It increases the card's transaction counter (ATC) by one, which the bank can see.")
	}
	rd.Options = pcsc.Options{GPO: o.gpo}
	c, readErr := rd.Read(context.Background())
	if o.trace != "" && rd.Result != nil {
		if err := writeTrace(o.trace, rd); err != nil {
			return err
		}
		fmt.Fprintf(e.Stderr, "Trace saved to %s (redacted).\n", o.trace)
	}
	if readErr != nil {
		return readErr
	}

	m := redact.New(o.mode())
	m.Learn(c.AllNodes())
	r := newCommandRenderer(e, o, m, "read", rd.Info.Name, true)
	switch {
	case o.summaryView:
		r.Summary(c)
	case o.logView:
		r.Log(c)
	default:
		r.Show(c)
	}
	if rd.Result.Limited {
		r.NoteLine(pcsc.LimitedNote)
	}
	return r.Flush()
}

// say writes a message to standard error, wrapped at word boundaries to the
// terminal width, so that the terminal does not break words.
func say(e *Env, msg string) {
	width := 80
	if f, ok := e.Stderr.(*os.File); ok && style.IsTerminal(f) {
		width = style.New(f, style.Options{}).Width
	}
	for _, l := range style.Wrap(msg, width-1) {
		fmt.Fprintln(e.Stderr, l)
	}
}

// confirmContactless asks before every contactless read, so that no card
// is read by accident, for example one in a bag near the reader.
func confirmContactless(e *Env, reader string) error {
	if e.IsTerminal == nil || !e.IsTerminal() {
		return usageError{"a contactless read needs an interactive terminal to confirm it"}
	}
	say(e, reader+" is a contactless reader. chiptales reads the card on it now, once.")
	say(e, "Make sure it is your own card and that no other card is near the reader.")
	fmt.Fprint(e.Stderr, "Type 'read' to continue: ")
	line, _ := bufio.NewReader(e.Stdin).ReadString('\n')
	if strings.TrimSpace(line) != "read" {
		return usageError{"the contactless read was not confirmed"}
	}
	return nil
}

// writeTrace saves the commands and responses. It is always redacted as with
// --redact, whatever the output mode, and never overwrites a file.
func writeTrace(path string, rd *pcsc.Reader) error {
	m := redact.New(redact.Redact)
	m.Learn(rd.Result.Card.AllNodes())
	var b strings.Builder
	fmt.Fprintf(&b, "# chiptales %s APDU trace, redacted as with --redact\n", about.Version())
	fmt.Fprintf(&b, "# reader: %s\n", rd.Info.Name)
	fmt.Fprintf(&b, "# ATR: %s\n", tlv.Hex(rd.ATR))
	b.WriteString("# > command, < response with status word\n")
	for _, ex := range rd.Result.Trace {
		b.WriteString(m.Apply("> "+tlv.Hex(ex.Command)) + "\n")
		if ex.Err != "" {
			b.WriteString("! " + ex.Err + "\n")
			continue
		}
		b.WriteString(m.Apply("< "+tlv.Hex(ex.Response)) + "\n")
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("cannot save the trace: %w", err)
	}
	if _, err := f.WriteString(b.String()); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
