// SPDX-License-Identifier: MIT

//go:build !windows

package style

import "os"

// legacyConsole is only a concern on Windows.
func legacyConsole(*os.File) bool { return false }
