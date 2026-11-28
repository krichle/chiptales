// SPDX-License-Identifier: MIT

package cmd

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"github.com/krichle/chiptales/internal/about"
	"github.com/krichle/chiptales/internal/iso7816"
	"github.com/krichle/chiptales/internal/payment"
	"github.com/krichle/chiptales/internal/ui/prompt"
)

// completer suggests what to type next in the interactive mode: commands,
// flags, folders and export files, tags and status words.
type completer struct {
	dir  string // folder that relative paths start from; "" = current
	last string // the last export file, reused by card commands
}

// flagHints are the flags offered while typing; a test keeps them in step
// with flagHelp and parseFlags.
var flagHints = []struct{ name, note string }{
	{"--redact", "also hide name, IBAN, BIC and expiry"},
	{"--unmask", "show the full card number (asks first)"},
	{"--no-color", "plain ASCII text without colours"},
	{"--ascii", "ASCII instead of Unicode lines and symbols"},
	{"--raw", "show the hex value of every item"},
	{"--logo=", "logo style: auto, sixel, blocks or ascii"},
	{"--help", "help for the command"},
}

// readFlagHints are the flags of read only.
var readFlagHints = []struct{ name, note string }{
	{"--reader", "which card reader (see readers)"},
	{"--gpo", "full read; increases the transaction counter"},
	{"--trace", "save the commands and responses, redacted"},
	{"--summary", "show the summary instead of everything"},
	{"--log", "show the transaction log instead of everything"},
}

var logoHints = []struct{ name, note string }{
	{"auto", "ask the terminal (default)"},
	{"sixel", "image"},
	{"blocks", "coloured block characters"},
	{"ascii", "plain text"},
}

// maxFileItems keeps huge folders from flooding the list.
const maxFileItems = 300

func (c *completer) complete(line string) prompt.Hints {
	done, cur, start, quoted := lastArg(line)
	if len(done) > 0 && isSelf(done[0]) {
		done = done[1:] // "chiptales summary ..." typed out of habit
	}
	var h prompt.Hints
	add := func(text, note, insert string, more bool) {
		l := line[:start] + insert
		if !more {
			l += " "
		}
		h.Items = append(h.Items, prompt.Item{Text: text, Note: note, Line: l})
	}

	if len(done) == 0 {
		if !quoted && !looksLikePath(cur) {
			for _, cm := range commands {
				if hasPrefixFold(cm.name, cur) {
					add(cm.name, cm.short, cm.name, false)
				}
			}
			if hasPrefixFold("exit", cur) {
				add("exit", "close the window", "exit", false)
			}
		}
		if len(h.Items) == 0 && cur != "" {
			c.files(cur, quoted, add) // a bare export path shows its summary
		}
		if len(h.Items) == 0 && cur != "" {
			h.Usage = fmt.Sprintf("Nothing starts with %q. Type help to list the commands.", cur)
		}
		return h
	}

	name, args := done[0], done[1:]
	if name == "exit" || name == "quit" {
		return h
	}
	cm := findCommand(name)
	if cm == nil {
		if !isFile(name) {
			h.Usage = fmt.Sprintf("Unknown command %q. Type help to list the commands.", name)
			return h
		}
		h.Usage = "summary of " + filepath.Base(name)
	} else {
		h.Usage = cm.name
		if cm.args != "" {
			h.Usage += " " + cm.args
		}
		h.Usage += " · " + cm.short
	}

	// Flags and their values.
	if len(args) > 0 && args[len(args)-1] == "--reader" {
		readers, _ := listReaders()
		for _, rd := range readers {
			n := strconv.Itoa(rd.Index)
			if hasPrefixFold(n, cur) {
				note := "no card"
				if rd.CardPresent {
					note = "card inserted"
				}
				add(n, rd.Name+" · "+note, n, false)
			}
		}
		return h
	}
	if len(args) > 0 && args[len(args)-1] == "--logo" {
		for _, l := range logoHints {
			if hasPrefixFold(l.name, cur) {
				add(l.name, l.note, l.name, false)
			}
		}
		return h
	}
	if v, ok := strings.CutPrefix(cur, "--logo="); ok {
		for _, l := range logoHints {
			if hasPrefixFold(l.name, v) {
				add("--logo="+l.name, l.note, "--logo="+l.name, false)
			}
		}
		return h
	}
	if strings.HasPrefix(cur, "-") {
		hints := flagHints
		if cm != nil && cm.name == "read" {
			hints = append(append(hints[:0:0], readFlagHints...), flagHints...)
		}
		for _, f := range hints {
			if hasPrefixFold(f.name, cur) {
				add(f.name, f.note, f.name, strings.HasSuffix(f.name, "="))
			}
		}
		return h
	}
	if cm == nil || len(positional(args)) > 0 {
		return h
	}

	switch {
	case cardCommands[cm.name]:
		if cur == "" && c.last != "" {
			h.Usage += " · Enter alone uses " + filepath.Base(c.last)
		}
		c.files(cur, quoted, add)
	case cm.name == "help":
		for _, o := range commands {
			if hasPrefixFold(o.name, cur) {
				add(o.name, o.short, o.name, false)
			}
		}
	case cm.name == "tag":
		q := strings.ToUpper(strings.TrimPrefix(strings.TrimPrefix(cur, "0x"), "0X"))
		for _, t := range payment.Tags() {
			if strings.HasPrefix(t.TagHex, q) {
				add(t.TagHex, t.Name, t.TagHex, false)
			}
		}
	case cm.name == "sw":
		swItems(strings.ToUpper(cur), add)
	}
	return h
}

// swItems offers status words that start with what is typed. An entry like
// 63CX stands for 16 codes, so it completes up to the X and lets the user
// type the last digit.
func swItems(cur string, add func(text, note, insert string, more bool)) {
	if len(cur) > 4 {
		return
	}
	for _, s := range iso7816.StatusWords() {
		if !swPrefix(s.Pattern, cur) {
			continue
		}
		x := strings.IndexByte(s.Pattern, 'X')
		switch {
		case x < 0:
			add(s.Pattern, s.Description, s.Pattern, false)
		case len(cur) == 4:
			code := cur
			if st := iso7816.LookupSW(parseSWHex(code)); st.Pattern == s.Pattern {
				add(code, st.Description, code, false)
			}
		case len(cur) <= x:
			add(s.Pattern, s.Description, s.Pattern[:x], true)
		}
		// A general entry such as 6AXX adds nothing to a half-typed code;
		// the exact codes it covers are listed on their own.
	}
}

// swPrefix reports whether cur can start a code that pattern matches.
func swPrefix(pattern, cur string) bool {
	for i := 0; i < len(cur); i++ {
		p := pattern[i]
		if p == 'X' {
			if !strings.ContainsRune("0123456789ABCDEF", rune(cur[i])) {
				return false
			}
		} else if p != cur[i] {
			return false
		}
	}
	return true
}

func parseSWHex(s string) uint16 {
	sw, err := iso7816.ParseSW(s)
	if err != nil {
		return 0
	}
	return sw
}

// files offers folders and XML files that complete the path being typed.
// Folders end with a separator and keep the list open for the next level.
func (c *completer) files(cur string, quoted bool, add func(text, note, insert string, more bool)) {
	seps := "/"
	if runtime.GOOS == "windows" {
		seps = `/\`
		if len(cur) == 2 && cur[1] == ':' && isLetter(cur[0]) {
			root := cur + `\`
			add(root, "drive", quotePath(root, quoted, true), true)
			return
		}
	}
	i := strings.LastIndexAny(cur, seps)
	dirPart, base := cur[:i+1], cur[i+1:]
	sep := string(filepath.Separator)
	if i >= 0 {
		sep = cur[i : i+1]
	}
	list := dirPart
	if list == "" {
		list = "."
	}
	if c.dir != "" && !filepath.IsAbs(list) {
		list = filepath.Join(c.dir, list)
	}
	entries, err := os.ReadDir(list)
	if err != nil {
		return
	}
	var files, dirs []string
	for _, e := range entries {
		name := e.Name()
		// Hidden and system entries ($Recycle.Bin) only when asked for.
		if (name[0] == '.' || name[0] == '$') && !strings.HasPrefix(base, name[:1]) {
			continue
		}
		if !hasPrefixFold(name, base) {
			continue
		}
		dir := e.IsDir()
		if e.Type()&fs.ModeSymlink != 0 {
			st, err := os.Stat(filepath.Join(list, name))
			if err != nil {
				continue
			}
			dir = st.IsDir()
		}
		switch {
		case dir:
			dirs = append(dirs, name)
		case strings.EqualFold(filepath.Ext(name), ".xml"):
			files = append(files, name)
		}
	}
	byName := func(s []string) {
		sort.Slice(s, func(i, j int) bool { return strings.ToLower(s[i]) < strings.ToLower(s[j]) })
	}
	byName(files)
	byName(dirs)
	// Exports first: they are what the card commands are looking for.
	n := 0
	for _, f := range files {
		if n++; n > maxFileItems {
			return
		}
		add(f, "XML file", quotePath(dirPart+f, quoted, false), false)
	}
	for _, d := range dirs {
		if n++; n > maxFileItems {
			return
		}
		add(d+sep, "folder", quotePath(dirPart+d+sep, quoted, true), true)
	}
}

// quotePath puts a path with spaces in double quotes. A folder keeps its
// quote open, so the path can go on.
func quotePath(p string, quoted, dir bool) string {
	if !quoted && !strings.ContainsAny(p, " \t'") {
		return p
	}
	if dir {
		return `"` + p
	}
	return `"` + p + `"`
}

// lastArg splits a line like splitArgs and also returns the argument being
// typed: its text without quotes, where it starts in the line, and whether it
// opened a quote. After a trailing space the argument is empty.
func lastArg(line string) (done []string, cur string, start int, quoted bool) {
	var b strings.Builder
	var quote rune
	has := false
	for i, r := range line {
		switch {
		case quote != 0 && r == quote:
			quote = 0
		case quote == 0 && (r == '"' || r == '\''):
			if !has {
				start, quoted = i, true
			}
			quote, has = r, true
		case quote == 0 && (r == ' ' || r == '\t'):
			if has {
				done = append(done, b.String())
				b.Reset()
				has, quoted = false, false
			}
		default:
			if !has {
				start = i
			}
			b.WriteRune(r)
			has = true
		}
	}
	if !has {
		return done, "", len(line), false
	}
	return done, b.String(), start, quoted
}

func looksLikePath(s string) bool {
	if strings.ContainsAny(s, `/\`) || strings.HasPrefix(s, ".") || strings.HasPrefix(s, "~") {
		return true
	}
	return len(s) >= 2 && s[1] == ':' && isLetter(s[0])
}

func isSelf(s string) bool {
	return strings.TrimSuffix(strings.ToLower(s), ".exe") == about.Name
}

func isLetter(b byte) bool { return (b|0x20) >= 'a' && (b|0x20) <= 'z' }

// hasPrefixFold matches the way the prompt matches its grey completion, so
// what the list offers and what appears after the cursor agree.
func hasPrefixFold(s, prefix string) bool {
	return strings.HasPrefix(strings.ToLower(s), strings.ToLower(prefix))
}
