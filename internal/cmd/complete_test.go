// SPDX-License-Identifier: MIT

package cmd

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestComplete(t *testing.T) {
	dir := t.TempDir()
	for _, d := range []string{"Cards", "My Cards", ".hidden", "$Recycle.Bin"} {
		if err := os.Mkdir(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"card.xml", "notes.txt", filepath.Join("My Cards", "a b.xml"), filepath.Join("Cards", "visa.XML")} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("<x/>"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	sep := string(filepath.Separator)
	c := &completer{dir: dir}

	tests := []struct {
		line  string
		lines []string // expected Line of every item, in order
		usage string   // expected part of the usage text
	}{
		{"su", []string{"summary "}, ""},
		{"s", []string{"show ", "summary ", "sw "}, ""},
		{"SU", []string{"summary "}, ""},
		{"ex", []string{"exit "}, ""},
		{"sumary", nil, `Nothing starts with "sumary"`},
		{"card", []string{"card.xml ", "Cards" + sep}, ""},
		{"chiptales su", []string{"chiptales summary "}, ""},
		{"summary ", []string{"summary card.xml ", "summary Cards" + sep, `summary "My Cards` + sep}, "summary <export.xml>"},
		{"summary ca", []string{"summary card.xml ", "summary Cards" + sep}, ""},
		{"summary Cards" + sep, []string{"summary Cards" + sep + "visa.XML "}, ""},
		{`summary "My Cards` + sep, []string{`summary "My Cards` + sep + `a b.xml" `}, ""},
		{"summary .", []string{"summary .hidden" + sep}, ""},
		{"show card.xml ", nil, "show <export.xml>"},
		{"summary --r", []string{"summary --redact ", "summary --raw "}, ""},
		{"summary --lo", []string{"summary --logo="}, ""},
		{"summary --logo=s", []string{"summary --logo=sixel "}, ""},
		{"summary --logo ", []string{"summary --logo auto ", "summary --logo sixel ", "summary --logo blocks ", "summary --logo ascii "}, ""},
		{"help sw", []string{"help sw "}, "help [command]"},
		{"tag 9F07", []string{"tag 9F07 "}, "tag <tag>"},
		{"tag 0x9f07", []string{"tag 9F07 "}, ""},
		{"sw 63C", []string{"sw 63C"}, ""},
		{"sw 6a8", []string{"sw 6A80 ", "sw 6A81 ", "sw 6A82 ", "sw 6A83 ", "sw 6A84 ", "sw 6A85 ", "sw 6A86 ", "sw 6A87 ", "sw 6A88 ", "sw 6A89 ", "sw 6A8A "}, ""},
		{"sw 6A", []string{"sw 6A00 ", "sw 6A80 ", "sw 6A81 ", "sw 6A82 ", "sw 6A83 ", "sw 6A84 ", "sw 6A85 ", "sw 6A86 ", "sw 6A87 ", "sw 6A88 ", "sw 6A89 ", "sw 6A8A ", "sw 6A"}, ""},
		{"sw 63c2", []string{"sw 63C2 "}, ""},
		{"frob x", nil, `Unknown command "frob"`},
		{"exit ", nil, ""},
	}
	for _, tt := range tests {
		h := c.complete(tt.line)
		var got []string
		for _, it := range h.Items {
			got = append(got, it.Line)
		}
		if tt.lines != nil || len(got) > 0 {
			if strings.Join(got, "|") != strings.Join(tt.lines, "|") {
				t.Errorf("complete(%q) = %q, want %q", tt.line, got, tt.lines)
			}
		}
		if !strings.Contains(h.Usage, tt.usage) {
			t.Errorf("complete(%q) usage %q, want it to contain %q", tt.line, h.Usage, tt.usage)
		}
	}

	// Every command shows up on an empty line, with its description.
	h := c.complete("")
	if len(h.Items) != len(commands)+1 || h.Items[0].Note == "" {
		t.Errorf("empty line offers %d items, want every command and exit", len(h.Items))
	}
	// The last export is mentioned where Enter alone would reuse it.
	c.last = filepath.Join(dir, "card.xml")
	if h := c.complete("log "); !strings.Contains(h.Usage, "Enter alone uses card.xml") {
		t.Errorf("usage %q does not mention the last file", h.Usage)
	}
	// A tag note is the tag's name.
	if h := c.complete("tag 9F07"); len(h.Items) != 1 || h.Items[0].Note != "Application Usage Control (AUC)" {
		t.Errorf("tag item %+v", h.Items)
	}
	// 63CX completes to a full code with the explanation filled in.
	if h := c.complete("sw 63C2"); len(h.Items) != 1 || !strings.Contains(h.Items[0].Note, "2") {
		t.Errorf("sw item %+v", h.Items)
	}
	if runtime.GOOS == "windows" {
		if h := c.complete("summary c:"); len(h.Items) != 1 || h.Items[0].Line != `summary c:\` {
			t.Errorf("drive letter items %+v", h.Items)
		}
	}
}

func TestLastArg(t *testing.T) {
	tests := []struct {
		line   string
		done   []string
		cur    string
		start  int
		quoted bool
	}{
		{"", nil, "", 0, false},
		{"sum", nil, "sum", 0, false},
		{"summary ", []string{"summary"}, "", 8, false},
		{`summary C:\x`, []string{"summary"}, `C:\x`, 8, false},
		{`show "C:\My Cards\a`, []string{"show"}, `C:\My Cards\a`, 5, true},
		{`show "C:\My Cards\a.xml" `, []string{"show", `C:\My Cards\a.xml`}, "", 25, false},
		{`  log  x`, []string{"log"}, "x", 7, false},
	}
	for _, tt := range tests {
		done, cur, start, quoted := lastArg(tt.line)
		if strings.Join(done, "|") != strings.Join(tt.done, "|") || cur != tt.cur || start != tt.start || quoted != tt.quoted {
			t.Errorf("lastArg(%q) = %q %q %d %v, want %q %q %d %v",
				tt.line, done, cur, start, quoted, tt.done, tt.cur, tt.start, tt.quoted)
		}
	}
}

// Every suggested flag is documented in the help and accepted by the parser.
func TestFlagHints(t *testing.T) {
	help := flagHelp()
	for _, f := range flagHints {
		name := strings.TrimSuffix(f.name, "=")
		if !strings.Contains(help, name) {
			t.Errorf("%s is suggested but not in the help", name)
		}
		arg := name
		if strings.HasSuffix(f.name, "=") {
			arg = f.name + "auto"
		}
		if _, _, err := parseFlags([]string{arg}); err != nil {
			t.Errorf("%s is suggested but rejected: %v", arg, err)
		}
	}
	for _, l := range logoHints {
		if _, _, err := parseFlags([]string{"--logo=" + l.name}); err != nil {
			t.Error(err)
		}
	}
}

func TestCompleteRead(t *testing.T) {
	withReader(t, contactReader, nil)
	c := &completer{}
	h := c.complete("read --g")
	if len(h.Items) != 1 || h.Items[0].Line != "read --gpo " {
		t.Errorf("read flags: %+v", h.Items)
	}
	if h := c.complete("summary --g"); len(h.Items) != 0 {
		t.Errorf("--gpo is only offered for read: %+v", h.Items)
	}
	h = c.complete("read --reader ")
	if len(h.Items) != 1 || h.Items[0].Line != "read --reader 1 " || !strings.Contains(h.Items[0].Note, "Simulated Reader 0") {
		t.Errorf("reader numbers: %+v", h.Items)
	}
	// Every read flag is documented in the help of read and accepted.
	for _, f := range readFlagHints {
		if !strings.Contains(readHelp, f.name) {
			t.Errorf("%s is suggested but not in the read help", f.name)
		}
		args := []string{f.name}
		if _, ok := valueFlags[strings.TrimPrefix(f.name, "--")]; ok {
			args = append(args, "x")
		}
		if _, _, err := parseFlags(args); err != nil {
			t.Errorf("%s is suggested but rejected: %v", f.name, err)
		}
	}
}
