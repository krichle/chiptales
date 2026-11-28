// SPDX-License-Identifier: MIT

// Package cmd is the command line interface of chiptales.
package cmd

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/krichle/chiptales/internal/about"
	"github.com/krichle/chiptales/internal/atr"
	"github.com/krichle/chiptales/internal/card"
	"github.com/krichle/chiptales/internal/iso7816"
	"github.com/krichle/chiptales/internal/payment"
	"github.com/krichle/chiptales/internal/redact"
	"github.com/krichle/chiptales/internal/source/cardpeek"
	"github.com/krichle/chiptales/internal/tlv"
	"github.com/krichle/chiptales/internal/ui/browse"
	"github.com/krichle/chiptales/internal/ui/logo"
	"github.com/krichle/chiptales/internal/ui/prompt"
	"github.com/krichle/chiptales/internal/ui/render"
	"github.com/krichle/chiptales/internal/ui/style"
)

// Exit codes.
const (
	ExitOK    = 0
	ExitInput = 1 // the input could not be read or parsed
	ExitUsage = 2 // wrong command line
)

// Assets are files embedded by package main (go:embed cannot reach them from here).
type Assets struct {
	License string
	Notices string
}

// Env is everything a command needs from the outside world. Tests replace it.
type Env struct {
	Stdin          io.Reader
	Stdout, Stderr io.Writer
	Getenv         func(string) string
	// IsTerminal reports whether standard input is interactive; --unmask
	// needs it to ask for confirmation.
	IsTerminal func() bool
	// FromExplorer reports a start by double-click, by dropping a file on
	// the program or by a launcher of the installed packages; the window
	// would close as soon as the program ends.
	FromExplorer func() bool
	// Terminal is the real console input. The logo queries it even when Stdin
	// is wrapped (the interactive mode reads lines through a buffer).
	Terminal *os.File
	Assets   Assets
	// ForceColor keeps the colours although Stdout is not a terminal;
	// tools/mkguide uses it to put coloured example output into the guide.
	ForceColor bool
}

// DefaultEnv uses the real process streams.
func DefaultEnv(a Assets) Env {
	return Env{
		Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr,
		Getenv:       os.Getenv,
		IsTerminal:   func() bool { return style.IsTerminal(os.Stdin) },
		FromExplorer: startedInOwnWindow,
		Terminal:     os.Stdin,
		Assets:       a,
	}
}

type options struct {
	redact, unmask, noColor, ascii, raw, help bool
	width                                     int    // from COLUMNS; 0 = detect
	logo                                      string // --logo or CHIPTALES_LOGO

	// Only for read.
	reader, trace             string
	gpo, summaryView, logView bool
	readerFlags               []string // the reader flags given, for the error message
}

// valueFlags take a value, as --name=value or --name value.
var valueFlags = map[string]string{
	"logo":   "--logo needs a value: auto, sixel, blocks or ascii",
	"reader": "--reader needs a reader number or name (see chiptales readers)",
	"trace":  "--trace needs a file name",
}

type usageError struct{ msg string }

func (e usageError) Error() string { return e.msg }

type command struct {
	name, args, short string
	long              string
	run               func(e *Env, o options, args []string) error
}

var commands []command

func init() {
	commands = []command{
		{"show", "<export.xml>", "whole card tree with decoded values and explanations",
			"Shows every data object of the card: tag, name, length, decoded value, what it means\nand a short description. Use - to read the export from standard input.", runShow},
		{"summary", "<export.xml>", "one screen: brand, type, card number, expiry, holder, limits",
			"The most important facts: brand, credit/debit, card number, expiry, cardholder,\ncountry, currency, PIN tries, allowed use (AUC) and verification methods (CVM).", runSummary},
		{"log", "<export.xml>", "transaction log as a table", "Decodes the card's transaction log (9F4D + 9F4F) into a table.", runLog},
		{"browse", "<export.xml>", "interactive tree (arrows, Enter, / to search, q to quit)",
			"Interactive view: move with the arrow keys, Enter or Space folds a branch,\n/ searches, n and N jump between matches, q quits. Details of the selected tag are\nshown on the right.", runBrowse},
		{"read", "", "read the payment card in a PC/SC card reader", readHelp, runRead},
		{"readers", "", "list the connected card readers",
			"Lists the connected PC/SC card readers, whether a card is inserted and whether\nthe reader is contactless. The number is what read --reader takes.", runReaders},
		{"hex", "[\"<hex>\"]", "decode any TLV data (e.g. copied from Cardpeek's reader tab)",
			"Decodes BER-TLV hex. Spaces, new lines and colons are ignored. A status word at the\nend (e.g. 90 00) is explained separately. Without an argument the hex is read from\nstandard input.", runHex},
		{"atr", "[\"<hex>\"]", "explain an Answer To Reset", "Explains an ATR: convention, interface bytes, protocols, historical bytes and TCK.\nWithout an argument the hex is read from standard input.", runATR},
		{"sw", "<SW1SW2>", "meaning of a status word (e.g. 6A82, 63C2)", "Explains an ISO 7816-4 status word.", runSW},
		{"tag", "<tag>", "explain a tag from the dictionary (e.g. 9F07)", "Shows the dictionary entry of one tag. Accepts 9F07, 9f07 or 0x9F07.", runTag},
		{"tags", "[search]", "list known tags, optionally filtered", "Lists all tags of the dictionary. An optional search text filters by tag, name\nor description, e.g. chiptales tags currency.", runTags},
		{"licenses", "", "license of chiptales and its dependencies", "Prints the MIT license of chiptales and the licenses of all bundled dependencies.", runLicenses},
		{"version", "", "version, author and license", "Prints the version, copyright, license and repository.", runVersion},
		{"help", "[command]", "this help, or help for one command", "", nil},
	}
}

func findCommand(name string) *command {
	for i := range commands {
		if commands[i].name == name {
			return &commands[i]
		}
	}
	return nil
}

// Run executes the command line and returns the exit code.
func Run(args []string, e Env) int {
	if e.FromExplorer == nil || !e.FromExplorer() {
		return execute(args, e)
	}
	// Started from Explorer, the window would close as soon as the program
	// ends, so it becomes interactive instead. A file dropped on the program
	// is summarised first.
	if len(args) == 1 && isFile(args[0]) {
		return interactive(e, args[0])
	}
	if len(args) == 0 {
		return interactive(e, "")
	}
	code := execute(args, e)
	fmt.Fprint(e.Stderr, "\nPress Enter to close this window.")
	_, _ = bufio.NewReader(e.Stdin).ReadString('\n')
	return code
}

// cardCommands take an export file; in the interactive mode they reuse the
// last file when none is given.
var cardCommands = map[string]bool{"show": true, "summary": true, "log": true, "browse": true}

var interactiveHint = `
Type a command and press Enter, for example:
` + fmt.Sprintf("  %-29s(or drag the file into this window)", "summary "+examplePath) + `
  show / log / browse          (uses the last file)
  sw 63C2, tag 9F07, help
Tab suggests commands, folders, export files and tags.
Type exit to close this window.`

const promptText = "chiptales> "

// lineReader returns the next typed line; history holds the earlier ones.
type lineReader func(history []string) (string, error)

// interactive runs commands typed by the user until "exit" or end of input.
func interactive(e Env, dropped string) int {
	nameWindow(&e)
	c := &completer{}
	read, ok := terminalReader(&e, c)
	if !ok {
		in := bufio.NewReader(e.Stdin)
		e.Stdin = in
		read = func([]string) (string, error) {
			fmt.Fprint(e.Stdout, "\n"+promptText)
			return in.ReadString('\n')
		}
	}
	last := ""
	code := ExitOK
	if dropped != "" {
		last = dropped
		code = execute([]string{"summary", dropped}, e)
	} else {
		code = execute(nil, e)
	}
	fmt.Fprintln(e.Stdout, interactiveHint)
	var history []string
	for {
		c.last = last
		line, err := read(history)
		if errors.Is(err, prompt.ErrExit) {
			return code
		}
		if t := strings.TrimSpace(line); t != "" && (len(history) == 0 || history[len(history)-1] != t) {
			history = append(history, t)
		}
		args := splitArgs(line)
		if len(args) > 0 && isSelf(args[0]) {
			args = args[1:] // "chiptales summary x" typed out of habit
		}
		switch {
		case len(args) == 0:
			if err != nil {
				return code
			}
			continue
		case args[0] == "exit" || args[0] == "quit":
			return code
		case len(args) == 1 && isFile(args[0]):
			args = []string{"summary", args[0]}
		case cardCommands[args[0]] && len(positional(args)) == 1 && last != "":
			args = append(args, last)
		}
		if cardCommands[args[0]] {
			if p := positional(args); len(p) == 2 && isFile(p[1]) {
				last = p[1]
			}
		}
		code = execute(args, e)
		if err != nil {
			return code
		}
	}
}

// terminalReader reads lines with suggestions while typing. It needs a real
// terminal on both sides; otherwise lines are read plainly.
func terminalReader(e *Env, c *completer) (lineReader, bool) {
	out, ok := e.Stdout.(*os.File)
	if !ok || e.Terminal == nil || !style.IsTerminal(e.Terminal) || !style.IsTerminal(out) {
		return nil, false
	}
	noColor := e.Getenv != nil && e.Getenv("NO_COLOR") != ""
	t := style.New(out, style.Options{NoColor: noColor})
	return func(history []string) (string, error) {
		fmt.Fprintln(out)
		return prompt.Read(e.Terminal, out, t, prompt.Options{
			Prompt: promptText, Complete: c.complete, History: history,
		})
	}, true
}

// positional returns the arguments that are not flags.
func positional(args []string) []string {
	var out []string
	for _, a := range args {
		if !strings.HasPrefix(a, "-") || a == "-" {
			out = append(out, a)
		}
	}
	return out
}

// splitArgs splits a typed line like a shell: spaces separate arguments,
// double or single quotes group them. Backslashes are kept, since they are
// path separators on Windows.
func splitArgs(line string) []string {
	var out []string
	var cur strings.Builder
	var quote rune
	has := false
	for _, r := range strings.TrimSpace(line) {
		switch {
		case quote != 0 && r == quote:
			quote = 0
		case quote == 0 && (r == '"' || r == '\''):
			quote, has = r, true
		case quote == 0 && (r == ' ' || r == '\t'):
			if has {
				out = append(out, cur.String())
				cur.Reset()
				has = false
			}
		default:
			cur.WriteRune(r)
			has = true
		}
	}
	if has {
		out = append(out, cur.String())
	}
	return out
}

func isFile(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.Mode().IsRegular()
}

func execute(args []string, e Env) int {
	o, rest, err := parseFlags(args)
	if err == nil && o.redact && o.unmask {
		err = usageError{"--redact and --unmask cannot be used together"}
	}
	if err != nil {
		fmt.Fprintln(e.Stderr, "chiptales:", err)
		fmt.Fprintln(e.Stderr, "Run 'chiptales help' for usage.")
		return ExitUsage
	}
	if e.Getenv != nil {
		if e.Getenv("NO_COLOR") != "" {
			o.noColor = true
		}
		// COLUMNS sets the width when the output is not a terminal.
		if n, err := strconv.Atoi(e.Getenv("COLUMNS")); err == nil && n > 0 {
			o.width = n
		}
		if o.logo == "" {
			o.logo = e.Getenv("CHIPTALES_LOGO")
		}
	}
	if o.logo == "" {
		o.logo = logo.Auto
	}
	if !logo.ValidMode(o.logo) {
		fmt.Fprintf(e.Stderr, "chiptales: unknown logo mode %q (use auto, sixel, blocks or ascii)\n", o.logo)
		return ExitUsage
	}

	if len(rest) == 0 {
		printHelp(&e, o, "")
		return ExitOK
	}
	name, cmdArgs := rest[0], rest[1:]
	if name == "help" {
		topic := ""
		if len(cmdArgs) > 0 {
			topic = cmdArgs[0]
		}
		if topic != "" && findCommand(topic) == nil {
			fmt.Fprintf(e.Stderr, "chiptales: unknown command %q\n", topic)
			return ExitUsage
		}
		printHelp(&e, o, topic)
		return ExitOK
	}
	c := findCommand(name)
	if c == nil {
		fmt.Fprintf(e.Stderr, "chiptales: unknown command %q\nRun 'chiptales help' for usage.\n", name)
		return ExitUsage
	}
	if o.help {
		printHelp(&e, o, name)
		return ExitOK
	}
	if len(o.readerFlags) > 0 && c.name != "read" {
		fmt.Fprintf(e.Stderr, "chiptales: %s only works with read\n", o.readerFlags[0])
		return ExitUsage
	}
	if err := c.run(&e, o, cmdArgs); err != nil {
		var ue usageError
		if errors.As(err, &ue) {
			fmt.Fprintln(e.Stderr, "chiptales:", err)
			fmt.Fprintf(e.Stderr, "Usage: chiptales %s %s\n", c.name, c.args)
			return ExitUsage
		}
		fmt.Fprintln(e.Stderr, "chiptales:", err)
		var he hintError
		if errors.As(err, &he) {
			say(&e, he.hint)
		}
		return ExitInput
	}
	return ExitOK
}

// parseFlags accepts the common flags anywhere on the command line.
func parseFlags(args []string) (options, []string, error) {
	var o options
	var rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			rest = append(rest, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			rest = append(rest, a)
			continue
		}
		name, value, hasValue := strings.Cut(strings.TrimLeft(a, "-"), "=")
		if msg, ok := valueFlags[name]; ok {
			if !hasValue {
				if i+1 >= len(args) {
					return o, nil, usageError{msg}
				}
				i++
				value = args[i]
			}
			switch name {
			case "logo":
				o.logo = value
			case "reader":
				o.reader = value
				o.readerFlags = append(o.readerFlags, "--reader")
			case "trace":
				o.trace = value
				o.readerFlags = append(o.readerFlags, "--trace")
			}
			continue
		}
		if hasValue {
			return o, nil, usageError{fmt.Sprintf("flag %s takes no value", a)}
		}
		switch name {
		case "redact":
			o.redact = true
		case "unmask":
			o.unmask = true
		case "no-color", "no-colour":
			o.noColor = true
		case "ascii":
			o.ascii = true
		case "raw":
			o.raw = true
		case "h", "help":
			o.help = true
		case "version":
			rest = append([]string{"version"}, rest...)
		case "gpo":
			o.gpo = true
			o.readerFlags = append(o.readerFlags, a)
		case "summary":
			o.summaryView = true
			o.readerFlags = append(o.readerFlags, a)
		case "log":
			o.logView = true
			o.readerFlags = append(o.readerFlags, a)
		default:
			return o, nil, usageError{fmt.Sprintf("unknown flag %s", a)}
		}
	}
	return o, rest, nil
}

func (o options) mode() redact.Mode {
	switch {
	case o.redact:
		return redact.Redact
	case o.unmask:
		return redact.Unmask
	}
	return redact.Default
}

// newRenderer prepares the output. command and source fill the banner;
// cardData adds the privacy state to it.
func newRenderer(e *Env, o options, m *redact.Masker) *render.Renderer {
	t := style.New(e.Stdout, style.Options{NoColor: o.noColor, ASCII: o.ascii, Width: o.width, ForceColor: e.ForceColor})
	if m == nil {
		m = redact.New(o.mode())
	}
	r := render.New(e.Stdout, t, m, o.raw)
	r.Logo.Mode = o.logo
	// The terminal is only queried for the big logo, and only when both
	// standard input and output are real terminals.
	r.Logo.In = e.Terminal
	if r.Logo.In == nil {
		r.Logo.In, _ = e.Stdin.(*os.File)
	}
	r.Logo.Out, _ = e.Stdout.(*os.File)
	return r
}

func newCommandRenderer(e *Env, o options, m *redact.Masker, command, source string, cardData bool) *render.Renderer {
	r := newRenderer(e, o, m)
	r.Command, r.Source, r.CardData = command, sourceName(source), cardData
	return r
}

// sourceName shortens an input path to its file name for the banner.
func sourceName(s string) string {
	switch s {
	case "":
		return ""
	case "-":
		return "stdin"
	}
	return filepath.Base(s)
}

func printHelp(e *Env, o options, topic string) {
	r := newRenderer(e, o, nil)
	var b strings.Builder
	if topic != "" {
		c := findCommand(topic)
		fmt.Fprintf(&b, "Usage: chiptales %s %s\n\n", c.name, c.args)
		if c.long != "" {
			b.WriteString(c.long + "\n\n")
		} else {
			b.WriteString(c.short + "\n\n")
		}
		b.WriteString(flagHelp())
		r.BigLogo()
		writeRaw(r, b.String())
		_ = r.Flush()
		return
	}
	b.WriteString("Usage: chiptales <command> [arguments] [flags]\n\nCommands:\n")
	for _, c := range commands {
		left := c.name
		if c.args != "" {
			left += " " + c.args
		}
		fmt.Fprintf(&b, "  %-24s %s\n", left, c.short)
	}
	b.WriteString("\n" + flagHelp())
	b.WriteString("\nExamples:\n  chiptales summary card.xml\n  chiptales show card.xml --raw\n  chiptales sw 63C2\n  chiptales hex \"6F 1B 84 07 A0 00 00 00 03 10 10 A5 10 ...\"\n")
	b.WriteString("\nOnly use with cards you own. Everything runs offline.\n")
	b.WriteString(about.Copyright + " " + "- " + about.License + " License - " + about.URL + "\n")
	r.BigLogo()
	writeRaw(r, b.String())
	_ = r.Flush()
}

func flagHelp() string {
	return `Flags (before or after the command):
  --redact     also hide name, IBAN, BIC and expiry (for sharing output)
  --unmask     show the full card number (asks for confirmation)
  --no-color   plain ASCII text without colours (also: NO_COLOR=1)
  --ascii      ASCII characters instead of Unicode lines and symbols
  --raw        show the hex value of every item
  --logo=MODE  logo style: auto, sixel, blocks or ascii (also: CHIPTALES_LOGO)
  -h, --help   help for a command
`
}

func writeRaw(r *render.Renderer, s string) {
	r.Plain(s)
}

// loadCard reads an export and prepares the masker. --unmask is confirmed
// here, before anything is printed.
func loadCard(e *Env, o options, args []string) (*card.Card, *redact.Masker, error) {
	if len(args) != 1 {
		return nil, nil, usageError{"expected exactly one export file"}
	}
	if o.unmask {
		if err := confirmUnmask(e); err != nil {
			return nil, nil, err
		}
	}
	var src *cardpeek.Export
	if args[0] == "-" {
		src = cardpeek.FromReader("stdin", e.Stdin)
	} else {
		src = cardpeek.FromFile(args[0])
	}
	c, err := src.Read(context.Background())
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", args[0], err)
	}
	m := redact.New(o.mode())
	m.Learn(c.AllNodes())
	return c, m, nil
}

// confirmUnmask asks the user to type "unmask". Without an interactive
// terminal there is nobody to ask, so the flag is refused.
func confirmUnmask(e *Env) error {
	if e.IsTerminal == nil || !e.IsTerminal() {
		return usageError{"--unmask needs an interactive terminal to confirm; it cannot be used in scripts or with redirected input"}
	}
	fmt.Fprintln(e.Stderr, "WARNING: --unmask prints the full card number. Do not share this output.")
	fmt.Fprint(e.Stderr, "Type 'unmask' to continue: ")
	line, _ := bufio.NewReader(e.Stdin).ReadString('\n')
	if strings.TrimSpace(line) != "unmask" {
		return usageError{"--unmask was not confirmed"}
	}
	return nil
}

func runShow(e *Env, o options, args []string) error {
	c, m, err := loadCard(e, o, args)
	if err != nil {
		return err
	}
	r := newCommandRenderer(e, o, m, "show", args[0], true)
	r.Show(c)
	return r.Flush()
}

func runSummary(e *Env, o options, args []string) error {
	c, m, err := loadCard(e, o, args)
	if err != nil {
		return err
	}
	r := newCommandRenderer(e, o, m, "summary", args[0], true)
	r.Summary(c)
	return r.Flush()
}

func runLog(e *Env, o options, args []string) error {
	c, m, err := loadCard(e, o, args)
	if err != nil {
		return err
	}
	r := newCommandRenderer(e, o, m, "log", args[0], true)
	r.Log(c)
	return r.Flush()
}

func runBrowse(e *Env, o options, args []string) error {
	if len(args) == 1 && args[0] == "-" {
		return usageError{"browse needs the keyboard, so the export cannot come from standard input"}
	}
	c, m, err := loadCard(e, o, args)
	if err != nil {
		return err
	}
	t := style.New(e.Stdout, style.Options{NoColor: o.noColor, ASCII: o.ascii})
	return browse.Run(c, t, m, o.raw, sourceName(args[0]))
}

// hexArg returns the hex from the arguments or, without arguments, from stdin.
func hexArg(e *Env, args []string) ([]byte, error) {
	var s string
	if len(args) == 0 {
		b, err := io.ReadAll(e.Stdin)
		if err != nil {
			return nil, err
		}
		s = string(b)
	} else {
		s = strings.Join(args, " ")
	}
	if strings.TrimSpace(s) == "" {
		return nil, usageError{"no hex data given"}
	}
	b, err := tlv.DecodeHex(s)
	if err != nil {
		return nil, usageError{err.Error()}
	}
	return b, nil
}

func runHex(e *Env, o options, args []string) error {
	data, err := hexArg(e, args)
	if err != nil {
		return err
	}
	m := redact.New(o.mode())
	r := newCommandRenderer(e, o, m, "hex", "", true)
	r.Banner()
	perr := r.Hex(data)
	if err := r.Flush(); err != nil {
		return err
	}
	if perr != nil {
		return fmt.Errorf("the data is not complete, valid TLV")
	}
	return nil
}

func runATR(e *Env, o options, args []string) error {
	data, err := hexArg(e, args)
	if err != nil {
		return err
	}
	a, err := atr.Parse(data)
	if err != nil {
		return err
	}
	r := newCommandRenderer(e, o, nil, "atr", "", false)
	r.Banner()
	r.ATR(a)
	return r.Flush()
}

func runSW(e *Env, o options, args []string) error {
	if len(args) == 0 {
		return usageError{"expected a status word such as 6A82"}
	}
	sw, err := iso7816.ParseSW(strings.Join(args, ""))
	if err != nil {
		return usageError{err.Error()}
	}
	r := newCommandRenderer(e, o, nil, "sw", "", false)
	r.Banner()
	r.SW(sw)
	return r.Flush()
}

func runTag(e *Env, o options, args []string) error {
	if len(args) != 1 {
		return usageError{"expected one tag such as 9F07"}
	}
	t, err := tlv.ParseTag(args[0])
	if err != nil {
		return usageError{err.Error()}
	}
	r := newCommandRenderer(e, o, nil, "tag", "", false)
	r.Banner()
	info, ok := payment.LookupTag(t)
	if !ok {
		r.Warn("Tag " + t.String() + " is not in the dictionary.")
		if sim := payment.SimilarTags(t); len(sim) > 0 {
			var names []string
			for _, s := range sim {
				names = append(names, s.TagHex+" "+s.Name)
			}
			r.Note("Similar tags: " + strings.Join(names, "; "))
		}
		_ = r.Flush()
		return fmt.Errorf("unknown tag %s", t)
	}
	r.Tag(info)
	return r.Flush()
}

func runTags(e *Env, o options, args []string) error {
	r := newCommandRenderer(e, o, nil, "tags", strings.Join(args, " "), false)
	r.Tags(payment.SearchTags(strings.Join(args, " ")))
	return r.Flush()
}

func runLicenses(e *Env, o options, args []string) error {
	r := newCommandRenderer(e, o, nil, "licenses", "", false)
	r.Banner()
	r.Licenses(e.Assets.License, e.Assets.Notices)
	return r.Flush()
}

func runVersion(e *Env, o options, args []string) error {
	r := newRenderer(e, o, nil)
	r.Version()
	return r.Flush()
}

// commandNames is used by tests to check that every command is documented.
func commandNames() []string {
	var out []string
	for _, c := range commands {
		out = append(out, c.name)
	}
	sort.Strings(out)
	return out
}
