// SPDX-License-Identifier: MIT

package cmd

import (
	"strings"
	"testing"
)

func TestAppBundle(t *testing.T) {
	tests := map[string]string{
		"/Applications/chiptales.app/Contents/MacOS/chiptales":          "/Applications/chiptales.app",
		"/Users/a/Apps/My Tools/chiptales.app/Contents/MacOS/chiptales": "/Users/a/Apps/My Tools/chiptales.app",
		"/usr/local/bin/chiptales":                                      "",
		"/opt/x.app/chiptales":                                          "",
		`C:\Program Files\chiptales\chiptales.exe`:                      "",
	}
	for exe, want := range tests {
		if got := appBundle(exe); got != want {
			t.Errorf("appBundle(%q) = %q, want %q", exe, got, want)
		}
	}
}

// The launchers of the packages ask for the window mode with CHIPTALES_WINDOW=1.
func TestWindowEnv(t *testing.T) {
	t.Setenv(windowEnv, "1")
	if !startedInOwnWindow() {
		t.Error("CHIPTALES_WINDOW=1 must start the window mode")
	}
}

// The examples of the hint stay aligned whatever the example path is.
func TestInteractiveHint(t *testing.T) {
	lines := strings.Split(interactiveHint, "\n")
	if len(lines) < 4 || !strings.Contains(lines[2], examplePath) {
		t.Fatalf("hint:\n%s", interactiveHint)
	}
	if a, b := strings.Index(lines[2], "(or drag"), strings.Index(lines[3], "(uses"); a != b {
		t.Errorf("hint columns differ (%d, %d):\n%s", a, b, interactiveHint)
	}
}

// Output to a buffer (tests, pipes) never gets the title sequence.
func TestNameWindowOnlyInTerminal(t *testing.T) {
	var out strings.Builder
	nameWindow(&Env{Stdout: &out})
	if out.Len() != 0 {
		t.Errorf("title written to a buffer: %q", out.String())
	}
}
