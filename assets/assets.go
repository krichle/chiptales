// SPDX-License-Identifier: MIT

// Package assets embeds the brand files that the program itself needs. The
// SVG in brand/ is the single source of the mark; the terminal logo is
// computed from it at run time.
package assets

import _ "embed"

// MarkSVG is assets/brand/chiptales-mark.svg.
//
//go:embed brand/chiptales-mark.svg
var MarkSVG []byte
