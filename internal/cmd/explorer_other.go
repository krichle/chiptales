// SPDX-License-Identifier: MIT

//go:build !windows

package cmd

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
)

// startedFromExplorer is only meaningful on Windows.
func startedFromExplorer() bool { return false }

// examplePath is the export path shown in the hint of the interactive mode.
const examplePath = "/path/to/card.xml"

// setWindowTitle uses the xterm title sequence, which practically every
// terminal understands. Terminal on macOS also shows the icon of
// chiptales.app in the title bar when the app's file is the window's
// document (OSC 6).
func setWindowTitle(f *os.File, title string) {
	fmt.Fprintf(f, "\x1b]0;%s\a", title)
	if runtime.GOOS != "darwin" || os.Getenv("TERM_PROGRAM") != "Apple_Terminal" {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	if app := appBundle(exe); app != "" {
		fmt.Fprintf(f, "\x1b]6;%s\a", (&url.URL{Scheme: "file", Path: app}).String())
	}
}
