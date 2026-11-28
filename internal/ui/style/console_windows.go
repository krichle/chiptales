// SPDX-License-Identifier: MIT

//go:build windows

package style

import (
	"os"

	"golang.org/x/sys/windows"
)

// legacyConsole reports whether f is an old Windows console that cannot
// interpret escape sequences. Enabling virtual terminal processing succeeds
// on Windows 10 and later, including cmd.exe.
func legacyConsole(f *os.File) bool {
	h := windows.Handle(f.Fd())
	var mode uint32
	if err := windows.GetConsoleMode(h, &mode); err != nil {
		return true
	}
	if mode&windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING != 0 {
		return false
	}
	return windows.SetConsoleMode(h, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING) != nil
}
