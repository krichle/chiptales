// SPDX-License-Identifier: MIT

package cmd

import (
	"os"
	"strings"

	"github.com/krichle/chiptales/internal/about"
	"github.com/krichle/chiptales/internal/ui/style"
)

// windowEnv is set to 1 by the launchers of the installed packages (the
// macOS app and the Linux menu entry). They open a terminal window just for
// chiptales, which closes when the program ends, so the program behaves as
// after a double-click on Windows.
const windowEnv = "CHIPTALES_WINDOW"

func startedInOwnWindow() bool {
	return os.Getenv(windowEnv) == "1" || startedFromExplorer()
}

// nameWindow gives the window the program opened in its name, instead of
// the path of the executable or the name of the shell.
func nameWindow(e *Env) {
	if f, ok := e.Stdout.(*os.File); ok && style.IsTerminal(f) {
		setWindowTitle(f, about.Name)
	}
}

// appBundle returns the macOS app bundle that contains the executable, or ""
// when the program does not run from one.
func appBundle(exe string) string {
	const marker = ".app/Contents/MacOS/"
	if i := strings.Index(exe, marker); i > 0 {
		return exe[:i+len(".app")]
	}
	return ""
}
