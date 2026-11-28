// SPDX-License-Identifier: MIT

// Command notices regenerates legal/THIRD_PARTY_NOTICES with go-licenses,
// including transitive dependencies. Dependencies differ per operating
// system, so go-licenses runs for every release target and the results are
// merged. With -check it only verifies that the committed file is up to date
// (used in CI).
//
//	go run ./tools/notices          rewrite legal/THIRD_PARTY_NOTICES
//	go run ./tools/notices -check   fail if it is out of date
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// Pinned so the output does not change with new go-licenses releases.
const goLicenses = "github.com/google/go-licenses@v1.6.0"

var out = filepath.Join("legal", "THIRD_PARTY_NOTICES")

var targets = []string{"windows", "linux", "darwin"}

const header = `THIRD-PARTY SOFTWARE NOTICES

chiptales is distributed under the MIT License (see LICENSE). It includes the
following third-party Go modules (all platforms). This file is generated with
go-licenses by "go run ./tools/notices"; do not edit it by hand.
`

const notes = `
================================================================================
Notes

The Go standard library and runtime are compiled into the program as well.
They are under the same BSD 3-Clause license as golang.org/x/sys above
(Copyright 2009 The Go Authors).

github.com/mattn/go-localereader: the module ships no license file. Its
README states: "License: MIT", "Author: Yasuhiro Matsumoto (a.k.a. mattn)".

================================================================================
Fonts
License: SIL Open Font License 1.1
--------------------------------------------------------------------------------
The fonts are not part of the chiptales program. They are in assets/fonts of
the source repository and are used for the brand files and the documentation:

- Inter SemiBold: the word "chiptales" in the logo files in assets/brand is
  drawn from its outlines.
- IBM Plex Sans and IBM Plex Mono: the PDF user guides and the tagline in
  social-preview.png.

Their licences follow.
`

// fontLicences are appended after the notes, one per font family.
var fontLicences = []struct{ name, file string }{
	{"Inter", filepath.Join("assets", "fonts", "inter", "OFL.txt")},
	{"IBM Plex (Sans and Mono)", filepath.Join("assets", "fonts", "ibm-plex-sans", "OFL.txt")},
}

func main() {
	check := flag.Bool("check", false, "only verify that "+out+" is up to date")
	flag.Parse()

	got, err := generate()
	if err != nil {
		fmt.Fprintln(os.Stderr, "notices:", err)
		os.Exit(1)
	}
	if *check {
		have, err := os.ReadFile(out)
		if err != nil {
			fmt.Fprintln(os.Stderr, "notices:", err)
			os.Exit(1)
		}
		if !bytes.Equal(normalize(have), got) {
			fmt.Fprintln(os.Stderr, "notices: "+out+" is out of date; run: go run ./tools/notices")
			os.Exit(1)
		}
		return
	}
	if err := os.WriteFile(out, got, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "notices:", err)
		os.Exit(1)
	}
}

func generate() ([]byte, error) {
	// Build go-licenses once for this machine; GOOS is then only applied to
	// the code it analyses.
	bin, err := os.MkdirTemp("", "chiptales-notices")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(bin)
	install := exec.Command("go", "install", goLicenses)
	install.Env = append(os.Environ(), "GOBIN="+bin)
	if msg, err := install.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("installing go-licenses: %v\n%s", err, msg)
	}
	tool := filepath.Join(bin, "go-licenses")
	if _, err := os.Stat(tool + ".exe"); err == nil {
		tool += ".exe"
	}

	blocks := map[string]string{}
	for _, goos := range targets {
		report, err := run(tool, goos)
		if err != nil {
			return nil, err
		}
		for _, b := range strings.Split(report, "@@MODULE ")[1:] {
			name := strings.SplitN(b, "\n", 2)[0]
			blocks[name] = strings.TrimRight(b, "\n")
		}
	}
	names := make([]string, 0, len(blocks))
	for n := range blocks {
		names = append(names, n)
	}
	sort.Strings(names)
	var buf strings.Builder
	buf.WriteString(header)
	for _, n := range names {
		buf.WriteString("\n================================================================================\n")
		buf.WriteString(blocks[n] + "\n")
	}
	buf.WriteString(notes)
	for _, f := range fontLicences {
		ofl, err := os.ReadFile(f.file)
		if err != nil {
			return nil, err
		}
		buf.WriteString("\n--------------------------------------------------------------------------------\n")
		buf.WriteString(f.name + "\n\n")
		buf.WriteString(strings.TrimRight(strings.ReplaceAll(string(ofl), "\r\n", "\n"), "\n") + "\n")
	}
	return normalize([]byte(buf.String())), nil
}

func run(tool, goos string) (string, error) {
	tpl := filepath.Join("tools", "notices", "notices.tpl")
	cmd := exec.Command(tool, "report", ".",
		"--ignore", "github.com/krichle/chiptales",
		"--template", tpl)
	cmd.Env = append(os.Environ(), "GOOS="+goos, "GOARCH=amd64")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	// go-licenses exits non-zero when one module lacks a license file
	// (go-localereader); the notes document that case, so only an empty
	// report is treated as failure.
	err := cmd.Run()
	if !strings.Contains(stdout.String(), "@@MODULE ") {
		return "", fmt.Errorf("go-licenses (GOOS=%s) produced no report: %v\n%s", goos, err, stderr.String())
	}
	return strings.ReplaceAll(stdout.String(), "\r\n", "\n"), nil
}

func normalize(b []byte) []byte {
	s := strings.ReplaceAll(string(b), "\r\n", "\n")
	return []byte(strings.TrimRight(s, "\n") + "\n")
}
