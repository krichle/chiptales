// SPDX-License-Identifier: MIT

// Package sixel encodes small palette images as DEC Sixel graphics.
//
// The encoder is deliberately minimal: a palette of at most 256 colours,
// transparent pixels (P2=1, so unset pixels keep the terminal background),
// 1:1 pixel aspect through raster attributes, and run-length compression.
package sixel

import (
	"bufio"
	"fmt"
	"image/color"
	"io"
)

// Transparent marks a pixel that is not drawn.
const Transparent = -1

// Image is a palette image: Pix holds one palette index per pixel, row by
// row, or Transparent.
type Image struct {
	W, H    int
	Pix     []int
	Palette []color.RGBA
}

// At returns the palette index at (x, y).
func (m *Image) At(x, y int) int { return m.Pix[y*m.W+x] }

// Encode writes img as one Sixel sequence (DCS ... ST).
func Encode(w io.Writer, img *Image) error {
	if img.W <= 0 || img.H <= 0 || len(img.Pix) != img.W*img.H {
		return fmt.Errorf("sixel: invalid image %dx%d with %d pixels", img.W, img.H, len(img.Pix))
	}
	if len(img.Palette) > 256 {
		return fmt.Errorf("sixel: palette has %d colours, at most 256 are allowed", len(img.Palette))
	}
	bw := bufio.NewWriter(w)
	// P1=0 (aspect from raster attributes), P2=1 (unset pixels stay
	// transparent), P3=0; then raster attributes: 1:1 aspect, width, height.
	fmt.Fprintf(bw, "\x1bP0;1;0q\"1;1;%d;%d", img.W, img.H)
	for i, c := range img.Palette {
		// Colours are given in percent (0-100) in the RGB colour space.
		fmt.Fprintf(bw, "#%d;2;%d;%d;%d", i, pct(c.R), pct(c.G), pct(c.B))
	}
	row := make([]byte, img.W)
	for band := 0; band < img.H; band += 6 {
		// Colours used in this band, in palette order for a stable output.
		used := make([]bool, len(img.Palette))
		for y := band; y < band+6 && y < img.H; y++ {
			for x := 0; x < img.W; x++ {
				if p := img.At(x, y); p != Transparent {
					used[p] = true
				}
			}
		}
		first := true
		for ci, ok := range used {
			if !ok {
				continue
			}
			for x := 0; x < img.W; x++ {
				var bits byte
				for dy := 0; dy < 6 && band+dy < img.H; dy++ {
					if img.At(x, band+dy) == ci {
						bits |= 1 << dy
					}
				}
				row[x] = '?' + bits
			}
			if !first {
				bw.WriteByte('$') // carriage return: next colour over the same band
			}
			first = false
			fmt.Fprintf(bw, "#%d", ci)
			writeRLE(bw, trimEmpty(row))
		}
		if band+6 < img.H {
			bw.WriteByte('-') // next band
		}
	}
	bw.WriteString("\x1b\\")
	return bw.Flush()
}

func pct(v uint8) int { return (int(v)*100 + 127) / 255 }

// trimEmpty drops trailing empty sixels, which draw nothing.
func trimEmpty(row []byte) []byte {
	n := len(row)
	for n > 0 && row[n-1] == '?' {
		n--
	}
	return row[:n]
}

// writeRLE writes sixel characters, compressing runs longer than three as !n.
func writeRLE(w *bufio.Writer, row []byte) {
	for i := 0; i < len(row); {
		j := i
		for j < len(row) && row[j] == row[i] {
			j++
		}
		n := j - i
		if n > 3 {
			fmt.Fprintf(w, "!%d%c", n, row[i])
		} else {
			for k := 0; k < n; k++ {
				w.WriteByte(row[i])
			}
		}
		i = j
	}
}
