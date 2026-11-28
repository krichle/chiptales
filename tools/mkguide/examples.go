// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/krichle/chiptales/internal/cmd"
)

// Example output in the guides comes from the real program, run on the
// synthetic test card (docs/brand.md: "Generate example outputs from the
// real program"). A fenced block marked "terminal" holds the command on its
// first line; mkguide runs it and writes the output below it, so the
// Markdown on GitHub shows the same text as the PDF.
//
//	```terminal lines=1-30 columns=80
//	chiptales summary card.xml
//	```
//
// lines picks ranges of the output (1-based, "…" marks what is left out);
// columns sets the output width (default 80).

const (
	defaultColumns = 80
	syntheticCard  = "testdata/visa-synthetic.xml"
	ellipsis       = " …"
)

// segment is a run of text with one style, or the small logo.
type segment struct {
	text   string
	colour string // ink, grey, gold, green
	bold   bool
	logo   bool
}

// example is one generated terminal block.
type example struct {
	command string
	columns int
	lines   [][]segment // output lines, already shortened
}

type options struct {
	lines   [][2]int // 1-based inclusive ranges; empty = all
	columns int
}

func parseOptions(info string) (options, error) {
	o := options{columns: defaultColumns}
	for _, f := range strings.Fields(info)[1:] {
		k, v, _ := strings.Cut(f, "=")
		switch k {
		case "lines":
			for _, r := range strings.Split(v, ",") {
				a, b, ok := strings.Cut(r, "-")
				from, err1 := strconv.Atoi(a)
				to, err2 := strconv.Atoi(b)
				if !ok || err1 != nil || err2 != nil || from < 1 || to < from {
					return o, fmt.Errorf("bad range %q in %q", r, info)
				}
				o.lines = append(o.lines, [2]int{from, to})
			}
		case "columns":
			n, err := strconv.Atoi(v)
			if err != nil || n < 40 {
				return o, fmt.Errorf("bad columns in %q", info)
			}
			o.columns = n
		default:
			return o, fmt.Errorf("unknown option %q in %q", k, info)
		}
	}
	return o, nil
}

// runner runs chiptales commands on a copy of the synthetic card named
// card.xml, so the banner shows the name used in the text.
type runner struct{ dir string }

func newRunner() (*runner, error) {
	// The examples must not depend on where mkguide runs: on Windows outside
	// Windows Terminal chiptales would pick the reduced glyphs of the
	// classic console.
	if err := os.Setenv("TERM_PROGRAM", "chiptales-mkguide"); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "chiptales-guide-examples")
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.FromSlash(syntheticCard))
	if err != nil {
		return nil, err
	}
	return &runner{dir}, os.WriteFile(filepath.Join(dir, "card.xml"), data, 0o644)
}

func (r *runner) close() { os.RemoveAll(r.dir) }

// run returns the coloured output of one command line.
func (r *runner) run(command string, columns int) (string, error) {
	args := strings.Fields(command)
	if len(args) == 0 || args[0] != "chiptales" {
		return "", fmt.Errorf("example %q must start with chiptales", command)
	}
	args = args[1:]
	for i, a := range args {
		if a == "card.xml" {
			args[i] = filepath.Join(r.dir, "card.xml")
		}
		args[i] = strings.Trim(args[i], `"`)
	}
	var out, errb bytes.Buffer
	env := map[string]string{"COLUMNS": strconv.Itoa(columns), "CHIPTALES_LOGO": "ascii"}
	code := cmd.Run(args, cmd.Env{
		Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errb,
		Getenv:     func(k string) string { return env[k] },
		IsTerminal: func() bool { return false },
		ForceColor: true,
	})
	if code != cmd.ExitOK {
		return "", fmt.Errorf("example %q: exit %d: %s", command, code, errb.String())
	}
	return out.String(), nil
}

var sgrRe = regexp.MustCompile("\x1b\\[([0-9;]*)m")

// parseANSI turns one line of terminal output into styled segments. Only
// the colours of the chiptales theme are expected; anything else is ink.
func parseANSI(line string) []segment {
	var segs []segment
	cur := segment{colour: "ink"}
	add := func(t string) {
		if t == "" {
			return
		}
		if n := len(segs); n > 0 && segs[n-1].colour == cur.colour && segs[n-1].bold == cur.bold {
			segs[n-1].text += t
			return
		}
		s := cur
		s.text = t
		segs = append(segs, s)
	}
	pos := 0
	for _, m := range sgrRe.FindAllStringSubmatchIndex(line, -1) {
		add(line[pos:m[0]])
		pos = m[1]
		params := strings.Split(line[m[2]:m[3]], ";")
		for i := 0; i < len(params); i++ {
			switch params[i] {
			case "", "0":
				cur = segment{colour: "ink"}
			case "1":
				cur.bold = true
			case "22":
				cur.bold = false
			case "39":
				cur.colour = "ink"
			case "38":
				if i+4 < len(params) && params[i+1] == "2" {
					cur.colour = colourName(params[i+2], params[i+3], params[i+4])
					i += 4
				}
			}
		}
	}
	add(line[pos:])
	return segs
}

func colourName(r, g, b string) string {
	switch r + "," + g + "," + b {
	case "138,134,127":
		return "grey"
	case "217,164,43":
		return "gold"
	case "79,122,40":
		return "green"
	}
	return "ink"
}

func plain(segs []segment) string {
	var b strings.Builder
	for _, s := range segs {
		b.WriteString(s.text)
	}
	return b.String()
}

// bannerPrefix is how the one-line banner starts with --logo=ascii.
const bannerPrefix = " #  chiptales"

// shape turns raw output into the example lines: the banner gets the small
// logo, and only the chosen ranges are kept.
func shape(raw string, o options) [][]segment {
	text := strings.TrimRight(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	var all [][]segment
	for _, l := range strings.Split(text, "\n") {
		all = append(all, parseANSI(strings.TrimRight(l, " ")))
	}
	if len(all) > 0 && strings.HasPrefix(plain(all[0]), bannerPrefix) {
		all[0] = append([]segment{{logo: true}}, dropRunes(all[0], len([]rune(bannerPrefix)))...)
	}
	if len(o.lines) == 0 {
		return all
	}
	var out [][]segment
	last := 0
	for _, r := range o.lines {
		if r[0] > last+1 && len(out) > 0 {
			out = append(out, []segment{{text: ellipsis, colour: "grey"}})
		}
		for i := r[0]; i <= r[1] && i <= len(all); i++ {
			out = append(out, all[i-1])
		}
		last = r[1]
	}
	if last < len(all) {
		out = append(out, []segment{{text: ellipsis, colour: "grey"}})
	}
	return out
}

func dropRunes(segs []segment, n int) []segment {
	var out []segment
	for _, s := range segs {
		r := []rune(s.text)
		if n >= len(r) {
			n -= len(r)
			continue
		}
		s.text = string(r[n:])
		n = 0
		out = append(out, s)
	}
	return out
}

// markdownLines is how an example appears in the Markdown file: plain text,
// the logo as the square that the Unicode banner uses.
func markdownLines(lines [][]segment) []string {
	var out []string
	for _, l := range lines {
		var b strings.Builder
		for _, s := range l {
			if s.logo {
				b.WriteString(" ■  chiptales")
				continue
			}
			b.WriteString(s.text)
		}
		out = append(out, b.String())
	}
	return out
}

// updateExamples runs every terminal block of the Markdown and rewrites its
// output. It returns the new Markdown and the examples in order.
func updateExamples(md string, r *runner) (string, []example, error) {
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	var out []string
	var examples []example
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		out = append(out, l)
		if !strings.HasPrefix(l, "```terminal") {
			continue
		}
		o, err := parseOptions(strings.TrimPrefix(l, "```"))
		if err != nil {
			return "", nil, err
		}
		j := i + 1
		for j < len(lines) && !strings.HasPrefix(lines[j], "```") {
			j++
		}
		if j == i+1 || j >= len(lines) {
			return "", nil, fmt.Errorf("terminal block at line %d needs a command and a closing fence", i+1)
		}
		command := strings.TrimSpace(lines[i+1])
		raw, err := r.run(command, o.columns)
		if err != nil {
			return "", nil, err
		}
		ex := example{command: command, columns: o.columns, lines: shape(raw, o)}
		examples = append(examples, ex)
		out = append(out, command, "")
		out = append(out, markdownLines(ex.lines)...)
		out = append(out, lines[j])
		i = j
	}
	return strings.Join(out, "\n"), examples, nil
}
