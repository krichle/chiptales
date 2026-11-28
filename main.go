// SPDX-License-Identifier: MIT

// Command chiptales is an offline, read-only decoder for chip card data.
package main

import (
	_ "embed"
	"os"

	"github.com/krichle/chiptales/internal/cmd"
)

// The license texts live in the repository root, which go:embed can only
// reach from this package.

//go:embed LICENSE
var license string

//go:embed legal/THIRD_PARTY_NOTICES
var notices string

func main() {
	os.Exit(cmd.Run(os.Args[1:], cmd.DefaultEnv(cmd.Assets{License: license, Notices: notices})))
}
