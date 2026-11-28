// SPDX-License-Identifier: MIT

// Package about holds the fixed identity of the program.
//
// Name, author and repository are constants on purpose: Go's -ldflags -X can
// only overwrite package-level string variables, so constants cannot be
// replaced at build time. Only the version and commit are variables.
package about

import (
	"runtime/debug"
	"strings"
)

const (
	Name      = "chiptales"
	Tagline   = "read-only chip card decoder"
	Author    = "Šimon Kotršál"
	GitHub    = "krichle"
	Module    = "github.com/krichle/chiptales"
	URL       = "https://github.com/krichle/chiptales"
	License   = "MIT"
	Year      = "2026"
	Copyright = "Copyright (c) " + Year + " " + Author
)

// Release is the newest released version. The user guide states it, so the
// committed PDF names a real version instead of "dev". Raise it before
// tagging a release: the release workflow stops when the tag differs.
const Release = "v1.0.0"

// Set at build time, e.g.
// go build -ldflags "-X github.com/krichle/chiptales/internal/about.version=v0.1.0"
var (
	version = "dev"
	commit  = ""
)

// Version returns the program version. Builds without a release version
// (including Go's v0.0.0-<date>-<commit> pseudo-versions) report "dev".
func Version() string {
	if version != "dev" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok {
		v := bi.Main.Version
		if v != "" && v != "(devel)" && !strings.HasPrefix(v, "v0.0.0-") && !strings.Contains(v, "+dirty") {
			return v
		}
	}
	return version
}

// Commit returns the short VCS revision the binary was built from, if known.
func Commit() string {
	c := commit
	if c == "" {
		if bi, ok := debug.ReadBuildInfo(); ok {
			for _, s := range bi.Settings {
				if s.Key == "vcs.revision" {
					c = s.Value
				}
			}
		}
	}
	c = strings.TrimSpace(c)
	if len(c) > 12 {
		c = c[:12]
	}
	return c
}
