// SPDX-License-Identifier: MIT

//go:build windows

package cmd

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32                  = windows.NewLazySystemDLL("kernel32.dll")
	procGetConsoleProcessList = kernel32.NewProc("GetConsoleProcessList")
	procSetConsoleTitleW      = kernel32.NewProc("SetConsoleTitleW")
)

// startedFromExplorer reports whether Windows created a console just for
// this process, which happens when the program is double-clicked or a file
// is dropped on it. From a shell, the shell shares the console as well.
func startedFromExplorer() bool {
	var ids [2]uint32
	n, _, _ := procGetConsoleProcessList.Call(uintptr(unsafe.Pointer(&ids[0])), uintptr(len(ids)))
	return n == 1
}

// examplePath is the export path shown in the hint of the interactive mode.
const examplePath = `C:\path\card.xml`

// setWindowTitle names the console, both in the classic console window and
// in Windows Terminal. The icon is the one of chiptales.exe in the classic
// window, and the one of the chiptales profile the installer adds in
// Windows Terminal.
func setWindowTitle(_ *os.File, title string) {
	if p, err := windows.UTF16PtrFromString(title); err == nil {
		_, _, _ = procSetConsoleTitleW.Call(uintptr(unsafe.Pointer(p)))
	}
}
