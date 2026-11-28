// SPDX-License-Identifier: MIT

package sixel

import (
	"bufio"
	"bytes"
	"image/color"
	"strings"
	"testing"
)

// fixed is a 10x8 image: a red 10-pixel line in row 0, a blue square in
// rows 2-7 at x 2..5, the rest transparent.
func fixed() *Image {
	img := &Image{W: 10, H: 8, Palette: []color.RGBA{{255, 0, 0, 255}, {0, 0, 255, 255}}}
	img.Pix = make([]int, img.W*img.H)
	for i := range img.Pix {
		img.Pix[i] = Transparent
	}
	for x := 0; x < 10; x++ {
		img.Pix[x] = 0
	}
	for y := 2; y < 8; y++ {
		for x := 2; x < 6; x++ {
			img.Pix[y*img.W+x] = 1
		}
	}
	return img
}

func TestEncodeGolden(t *testing.T) {
	var b bytes.Buffer
	if err := Encode(&b, fixed()); err != nil {
		t.Fatal(err)
	}
	// Band 0 (rows 0-5): red is bit 0 in all 10 columns -> '@' x10 = !10@;
	// blue covers rows 2-5 (bits 2..5 = 60) at x 2..5 -> "??" then !4{.
	// Band 1 (rows 6-7): blue bits 0..1 = 3 -> 'B' at x 2..5.
	want := "\x1bP0;1;0q\"1;1;10;8" +
		"#0;2;100;0;0#1;2;0;0;100" +
		"#0!10@$#1??!4{" +
		"-" +
		"#1??!4B" +
		"\x1b\\"
	if got := b.String(); got != want {
		t.Errorf("Encode\n got %q\nwant %q", got, want)
	}
}

func TestRLE(t *testing.T) {
	tests := map[string]string{
		"???":      "???",
		"~~~~":     "!4~",
		"@@@AAAAA": "@@@!5A",
		"":         "",
	}
	for in, want := range tests {
		var b bytes.Buffer
		w := bufio.NewWriter(&b)
		writeRLE(w, []byte(in))
		w.Flush()
		if b.String() != want {
			t.Errorf("RLE(%q) = %q, want %q", in, b.String(), want)
		}
	}
}

func TestEncodeErrors(t *testing.T) {
	if Encode(&bytes.Buffer{}, &Image{W: 2, H: 2, Pix: []int{0}}) == nil {
		t.Error("pixel count mismatch must fail")
	}
	big := &Image{W: 1, H: 1, Pix: []int{0}, Palette: make([]color.RGBA, 257)}
	if Encode(&bytes.Buffer{}, big) == nil {
		t.Error("too many colours must fail")
	}
}

func TestTransparentImage(t *testing.T) {
	img := &Image{W: 3, H: 7, Pix: make([]int, 21)}
	for i := range img.Pix {
		img.Pix[i] = Transparent
	}
	var b bytes.Buffer
	if err := Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(b.String(), "#0") {
		t.Errorf("a fully transparent image selects no colour: %q", b.String())
	}
}
