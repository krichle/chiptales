// SPDX-License-Identifier: MIT

package cmd

import (
	"bufio"
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite golden files")

var synthetic = filepath.Join("..", "..", "testdata", "visa-synthetic.xml")

type result struct {
	code           int
	stdout, stderr string
}

func run(t *testing.T, stdin string, tty bool, args ...string) result {
	t.Helper()
	var out, errb bytes.Buffer
	e := Env{
		Stdin:      strings.NewReader(stdin),
		Stdout:     &out,
		Stderr:     &errb,
		Getenv:     func(string) string { return "" },
		IsTerminal: func() bool { return tty },
		Assets:     Assets{License: "MIT License\n\nCopyright (c) 2026 Šimon Kotršál\n", Notices: "test notices\n"},
	}
	code := Run(args, e)
	return result{code, out.String(), errb.String()}
}

// TestGolden compares the plain-text output of each command with a file in
// testdata/golden. Run "go test ./internal/cmd -update" after intended changes.
func TestGolden(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"summary", []string{"summary", synthetic}},
		{"show", []string{"show", synthetic}},
		{"show-raw", []string{"show", synthetic, "--raw"}},
		{"show-redact", []string{"--redact", "show", synthetic}},
		{"summary-redact", []string{"summary", synthetic, "--redact"}},
		{"log", []string{"log", synthetic}},
		{"hex", []string{"hex", "6F 1B 84 07 A0 00 00 00 03 10 10 A5 10 50 0B 56 49 53 41 20 43 52 45 44 49 54 87 01 01 90 00"}},
		{"hex-verify", []string{"hex", "00 20 00 80 08 24 12 34 FF FF FF FF FF"}},
		{"atr-czech-id", []string{"atr", "3B7E94000080 25D2031001005600000002 0200"}},
		{"sw-63c2", []string{"sw", "63C2"}},
		{"tag-9f07", []string{"tag", "9F07"}},
		{"tags-currency", []string{"tags", "currency"}},
		{"help", []string{"help"}},
		{"help-show", []string{"show", "--help"}},
		{"version", []string{"version"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := run(t, "", false, append(tt.args, "--ascii")...)
			if res.code != ExitOK {
				t.Fatalf("exit %d: %s", res.code, res.stderr)
			}
			golden := filepath.Join("..", "..", "testdata", "golden", tt.name+".txt")
			if *update {
				if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(golden, []byte(res.stdout), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("%v (run with -update to create it)", err)
			}
			if res.stdout != strings.ReplaceAll(string(want), "\r\n", "\n") {
				t.Errorf("output differs from %s; run with -update if the change is intended\n--- got ---\n%s", golden, res.stdout)
			}
		})
	}
}

func TestPrivacy(t *testing.T) {
	const fullPAN = "4111111111111111"
	const fullPANSpaced = "4111 1111 1111 1111"
	const discretionary = "0000012345678"

	for _, args := range [][]string{
		{"show", synthetic, "--raw"},
		{"summary", synthetic},
		{"log", synthetic},
		{"show", synthetic},
	} {
		res := run(t, "", false, args...)
		for _, secret := range []string{fullPAN, fullPANSpaced, discretionary} {
			if strings.Contains(res.stdout, secret) {
				t.Errorf("%v leaks %q", args, secret)
			}
		}
		if !strings.Contains(res.stdout, "4111 11** **** 1111") && args[0] != "log" {
			t.Errorf("%v does not show the masked PAN", args)
		}
	}

	red := run(t, "", false, "show", synthetic, "--raw", "--redact")
	for _, secret := range []string{"SAMPLE/CARDHOLDER", "CZ0000000000000000000000", "TESTCZPP", "2029-12-31", fullPAN, discretionary} {
		if strings.Contains(red.stdout, secret) {
			t.Errorf("--redact leaks %q", secret)
		}
	}

	un := run(t, "unmask\n", true, "summary", synthetic, "--unmask")
	if un.code != ExitOK || !strings.Contains(un.stdout, fullPANSpaced) {
		t.Errorf("--unmask with confirmation: exit %d\n%s%s", un.code, un.stdout, un.stderr)
	}
	unRaw := run(t, "unmask\n", true, "show", synthetic, "--unmask", "--raw")
	if strings.Contains(unRaw.stdout, discretionary) {
		t.Error("--unmask must still hide discretionary data")
	}
}

func TestUnmaskNeedsConfirmation(t *testing.T) {
	tests := []struct {
		name  string
		stdin string
		tty   bool
	}{
		{"no terminal", "unmask\n", false},
		{"wrong answer", "yes\n", true},
		{"no answer", "", true},
	}
	for _, tt := range tests {
		res := run(t, tt.stdin, tt.tty, "summary", synthetic, "--unmask")
		if res.code != ExitUsage || strings.Contains(res.stdout, "4111 1111") {
			t.Errorf("%s: exit %d, stdout %q", tt.name, res.code, res.stdout)
		}
	}
}

func TestExitCodes(t *testing.T) {
	tests := []struct {
		args []string
		code int
	}{
		{[]string{}, ExitOK},
		{[]string{"help", "log"}, ExitOK},
		{[]string{"--version"}, ExitOK},
		{[]string{"frobnicate"}, ExitUsage},
		{[]string{"help", "frobnicate"}, ExitUsage},
		{[]string{"show"}, ExitUsage},
		{[]string{"show", "a.xml", "b.xml"}, ExitUsage},
		{[]string{"show", synthetic, "--bogus"}, ExitUsage},
		{[]string{"show", synthetic, "--redact", "--unmask"}, ExitUsage},
		{[]string{"show", "does-not-exist.xml"}, ExitInput},
		{[]string{"sw"}, ExitUsage},
		{[]string{"sw", "6A"}, ExitUsage},
		{[]string{"tag", "9F7A"}, ExitInput},
		{[]string{"tag", "9F"}, ExitUsage},
		{[]string{"hex", "6F"}, ExitInput},
		{[]string{"hex", "XYZ"}, ExitUsage},
		{[]string{"atr", "3B"}, ExitInput},
		{[]string{"browse", "-"}, ExitUsage},
		{[]string{"licenses"}, ExitOK},
	}
	for _, tt := range tests {
		res := run(t, "", false, tt.args...)
		if res.code != tt.code {
			t.Errorf("%v: exit %d, want %d (%s)", tt.args, res.code, tt.code, res.stderr)
		}
	}
}

func TestStdinInput(t *testing.T) {
	xml, err := os.ReadFile(synthetic)
	if err != nil {
		t.Fatal(err)
	}
	res := run(t, string(xml), false, "summary", "-")
	if res.code != ExitOK || !strings.Contains(res.stdout, "Visa") {
		t.Errorf("summary from stdin: exit %d %s", res.code, res.stderr)
	}
	res = run(t, "3B7E94000080 25D2031001005600000002 0200\n", false, "atr")
	if res.code != ExitOK || !strings.Contains(res.stdout, "Czech") {
		t.Errorf("atr from stdin: exit %d %s", res.code, res.stderr)
	}
}

func TestLicensesAndVersion(t *testing.T) {
	res := run(t, "", false, "licenses")
	if !strings.Contains(res.stdout, "Šimon Kotršál") || !strings.Contains(res.stdout, "test notices") {
		t.Errorf("licenses output: %s", res.stdout)
	}
	v := run(t, "", false, "version")
	for _, want := range []string{"chiptales", "Šimon Kotršál", "MIT", "https://github.com/krichle/chiptales"} {
		if !strings.Contains(v.stdout, want) {
			t.Errorf("version lacks %q", want)
		}
	}
}

func TestEnvironment(t *testing.T) {
	var out bytes.Buffer
	env := map[string]string{"COLUMNS": "140", "NO_COLOR": "1"}
	e := Env{
		Stdin: strings.NewReader(""), Stdout: &out, Stderr: &bytes.Buffer{},
		Getenv:     func(k string) string { return env[k] },
		IsTerminal: func() bool { return false },
	}
	if code := Run([]string{"log", synthetic, "--ascii"}, e); code != ExitOK {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(out.String(), "ATC  Merchant") {
		t.Errorf("COLUMNS=140 should give the table layout:\n%s", out.String())
	}
	if strings.Contains(out.String(), "\x1b[") {
		t.Error("NO_COLOR output contains escape sequences")
	}
}

func TestStartedFromExplorer(t *testing.T) {
	runExplorer := func(stdin string, args ...string) (result, *strings.Reader) {
		var out, errb bytes.Buffer
		in := strings.NewReader(stdin)
		e := Env{
			Stdin: in, Stdout: &out, Stderr: &errb,
			Getenv:       func(string) string { return "" },
			IsTerminal:   func() bool { return false },
			FromExplorer: func() bool { return true },
		}
		code := Run(args, e)
		return result{code, out.String(), errb.String()}, in
	}

	// Double-click: help, then commands typed by the user until exit.
	res, _ := runExplorer("sw 63C2\n\nfrobnicate\ntag 9F07\nexit\nsw 9000\n")
	if res.code != ExitOK || !strings.Contains(res.stdout, "Usage: chiptales") || !strings.Contains(res.stdout, "Type exit to close") {
		t.Errorf("double-click output:\n%s", res.stdout)
	}
	if !strings.Contains(res.stdout, "63C2  matches 63CX") || !strings.Contains(res.stdout, "Application Usage Control") {
		t.Errorf("typed commands did not run:\n%s", res.stdout)
	}
	if !strings.Contains(res.stderr, `unknown command "frobnicate"`) {
		t.Error("an unknown command must report an error and keep going")
	}
	if strings.Contains(res.stdout, "Status word  9000") {
		t.Error("exit must stop reading commands")
	}

	// A dropped export gets the summary; then a path dragged into the
	// window, and commands without a file reuse the last one.
	q := `"` + synthetic + `"`
	res, _ = runExplorer("log\nchiptales.exe show\n"+q+"\n", synthetic)
	if res.code != ExitOK || strings.Count(res.stdout, "Card summary") != 2 ||
		!strings.Contains(res.stdout, "Transaction log") || !strings.Contains(res.stdout, "Select response (FCI)") {
		t.Errorf("dropped file session: exit %d\n%s%s", res.code, res.stdout, res.stderr)
	}

	// Other arguments run once and wait for Enter.
	res, _ = runExplorer("\n", "sw", "6A82")
	if !strings.Contains(res.stdout, "6A82") || !strings.Contains(res.stderr, "Press Enter to close") {
		t.Errorf("one-off command: %s%s", res.stdout, res.stderr)
	}

	// From a shell nothing waits.
	plain := run(t, "", false)
	if strings.Contains(plain.stderr, "Press Enter") {
		t.Error("a shell start must not wait")
	}
}

// The interactive mode wraps Stdin in a buffer; the logo must still get the
// real terminal, or it can never ask for Sixel support.
func TestLogoUsesRealTerminal(t *testing.T) {
	e := Env{Stdin: bufio.NewReader(os.Stdin), Stdout: &bytes.Buffer{}, Terminal: os.Stdin}
	r := newRenderer(&e, options{logo: "auto"}, nil)
	if r.Logo.In != os.Stdin {
		t.Error("logo must query the real terminal, not the buffered reader")
	}
	e.Terminal = nil
	e.Stdin = os.Stdin
	if r := newRenderer(&e, options{logo: "auto"}, nil); r.Logo.In != os.Stdin {
		t.Error("without Terminal the logo falls back to Stdin when it is a file")
	}
}

func TestSplitArgs(t *testing.T) {
	tests := map[string][]string{
		`summary C:\cards\card.xml`:            {"summary", `C:\cards\card.xml`},
		`  show  "C:\My Cards\a b.xml" --raw `: {"show", `C:\My Cards\a b.xml`, "--raw"},
		`hex '6F 1B 84'`:                       {"hex", "6F 1B 84"},
		`""`:                                   {""},
		"":                                     nil,
		"sw\t63C2\r\n":                         {"sw", "63C2"},
	}
	for in, want := range tests {
		got := splitArgs(in)
		if strings.Join(got, "|") != strings.Join(want, "|") || len(got) != len(want) {
			t.Errorf("splitArgs(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEveryCommandHasHelp(t *testing.T) {
	help := run(t, "", false, "help").stdout
	for _, name := range commandNames() {
		if !strings.Contains(help, "  "+name) {
			t.Errorf("command %s missing from help", name)
		}
	}
}
