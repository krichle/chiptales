// SPDX-License-Identifier: MIT

// Command pancheck refuses commits that contain something that looks like a
// real card number: 13 to 19 digits (optionally split by single spaces or
// dashes) starting with 2-6, passing the Luhn check, and not on the list of
// public test numbers.
//
//	go run ./tools/pancheck        check staged files (pre-commit hook)
//	go run ./tools/pancheck -all   check all tracked files (CI)
//
// Enable the hook once per clone: git config core.hooksPath .githooks
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// testNumbers are published test card numbers that may appear in the repository.
var testNumbers = map[string]bool{
	"4111111111111111": true, // Visa
	"4012888888881881": true, // Visa
	"4222222222222":    true, // Visa (13 digits)
	"5555555555554444": true, // Mastercard
	"5105105105105100": true, // Mastercard
	"2223000048400011": true, // Mastercard (2-series)
	"378282246310005":  true, // American Express
	"6759649826438453": true, // Maestro
}

// Finding is a suspicious number in a file.
type Finding struct {
	File   string
	Line   int
	Masked string
}

func main() {
	all := flag.Bool("all", false, "check all tracked files instead of the staged ones")
	flag.Parse()

	var files []string
	var err error
	if *all {
		files, err = gitList("ls-files", "-z")
	} else {
		files, err = gitList("diff", "--cached", "--name-only", "--diff-filter=ACMR", "-z")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "pancheck:", err)
		os.Exit(2)
	}

	var findings []Finding
	for _, f := range files {
		var content []byte
		if *all {
			content, err = os.ReadFile(f)
		} else {
			// The staged version is what will be committed.
			content, err = exec.Command("git", "show", ":"+f).Output()
		}
		if err != nil {
			continue
		}
		if bytes.IndexByte(content, 0) >= 0 {
			continue // binary
		}
		findings = append(findings, Scan(f, string(content))...)
	}
	if len(findings) == 0 {
		return
	}
	fmt.Fprintln(os.Stderr, "pancheck: possible real card numbers found, commit refused:")
	for _, f := range findings {
		fmt.Fprintf(os.Stderr, "  %s:%d  %s\n", f.File, f.Line, f.Masked)
	}
	fmt.Fprintln(os.Stderr, "Use only the public test numbers (e.g. 4111 1111 1111 1111). Never commit real card data.")
	os.Exit(1)
}

func gitList(args ...string) ([]string, error) {
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	var files []string
	for _, f := range strings.Split(string(out), "\x00") {
		if f != "" {
			files = append(files, f)
		}
	}
	return files, nil
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// ignoreMarker on a line skips that line (for deliberate, reviewed exceptions).
const ignoreMarker = "pancheck:ignore"

// Scan returns suspicious numbers in text.
func Scan(file, text string) []Finding {
	var out []Finding
	seen := map[string]bool{}
	for n, line := range strings.Split(text, "\n") {
		if strings.Contains(line, ignoreMarker) {
			continue
		}
		for _, d := range candidates(line) {
			if !luhn(d) || testNumbers[d] || seen[fmt.Sprint(n, d)] {
				continue
			}
			seen[fmt.Sprint(n, d)] = true
			k := len(d)
			out = append(out, Finding{File: file, Line: n + 1, Masked: d[:6] + strings.Repeat("*", k-10) + d[k-4:]})
		}
	}
	return out
}

// isTrack2Separator reports whether line[j] is a track 2 field separator
// followed by at least seven digits (YYMM expiry and service code).
func isTrack2Separator(line string, j int) bool {
	if j >= len(line) || (line[j] != 'D' && line[j] != 'd' && line[j] != '=') {
		return false
	}
	n := 0
	for k := j + 1; k < len(line) && isDigit(line[k]); k++ {
		n++
	}
	return n >= 7
}

func plausible(d string) bool {
	return len(d) >= 13 && len(d) <= 19 && d[0] >= '2' && d[0] <= '6'
}

// candidates returns digit strings in a line that could be card numbers:
//   - whole runs of 13-19 digits, optionally split by single spaces or dashes;
//   - track 2 data: the digits right before a D or = separator that is
//     followed by expiry and service code, even when a tag and length
//     precede them in a hex dump;
//   - the value after tag 5A (Application PAN) in hex.
func candidates(line string) []string {
	var out []string
	for i := 0; i < len(line); i++ {
		if !isDigit(line[i]) || (i > 0 && isDigit(line[i-1])) {
			continue
		}
		digits := []byte{line[i]}
		j := i + 1
		for j < len(line) {
			if isDigit(line[j]) {
				digits = append(digits, line[j])
				j++
				continue
			}
			if (line[j] == ' ' || line[j] == '-') && j+1 < len(line) && isDigit(line[j+1]) {
				j++
				continue
			}
			break
		}
		d := string(digits)
		if plausible(d) {
			out = append(out, d)
		} else if len(d) > 19 && isTrack2Separator(line, j) {
			for k := 13; k <= 19; k++ {
				if s := d[len(d)-k:]; plausible(s) {
					out = append(out, s)
				}
			}
		}
		i = j - 1
	}
	up := strings.ToUpper(line)
	for i := strings.Index(up, "5A"); i >= 0; {
		rest := up[i+2:]
		if len(rest) >= 2 {
			var l int
			if _, err := fmt.Sscanf(rest[:2], "%02X", &l); err == nil && l >= 6 && l <= 10 && len(rest) >= 2+2*l {
				v := strings.TrimRight(rest[2:2+2*l], "F")
				if plausible(v) && strings.Trim(v, "0123456789") == "" {
					out = append(out, v)
				}
			}
		}
		next := strings.Index(up[i+2:], "5A")
		if next < 0 {
			break
		}
		i += 2 + next
	}
	return out
}

func luhn(d string) bool {
	sum, double := 0, false
	for i := len(d) - 1; i >= 0; i-- {
		v := int(d[i] - '0')
		if double {
			v *= 2
			if v > 9 {
				v -= 9
			}
		}
		sum += v
		double = !double
	}
	return sum%10 == 0
}
