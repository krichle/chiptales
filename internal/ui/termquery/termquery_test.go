// SPDX-License-Identifier: MIT

package termquery

import (
	"image/color"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name  string
		reply string
		want  Info
	}{
		{
			name: "Windows Terminal 1.22+ with Sixel",
			reply: "\x1b]11;rgb:0c0c/0c0c/0c0c\x1b\\" + "\x1b[6;20;10t" + "\x1b[4;800;1200t" +
				"\x1b[?61;4;6;7;14;21;22;23;24;28;32;42c",
			want: Info{Answered: true, Sixel: true, CellW: 10, CellH: 20, Background: color.RGBA{12, 12, 12, 255}, HasBackground: true},
		},
		{
			name:  "older Windows Terminal, no Sixel, no pixel sizes",
			reply: "\x1b]11;rgb:1e1e/1e1e/1e1e\x07\x1b[?61;6;7;14;21;22;23;24;28;32;42c",
			want:  Info{Answered: true, Background: color.RGBA{30, 30, 30, 255}, HasBackground: true},
		},
		{
			name:  "conhost answers only DA1",
			reply: "\x1b[?1;0c",
			want:  Info{Answered: true},
		},
		{
			name:  "cell size from the text area (14t)",
			reply: "\x1b[4;600;800t\x1b[?62;4c",
			want:  Info{Answered: true, Sixel: true, CellW: 10, CellH: 20},
		},
		{
			name:  "8-bit and 12-bit colour components",
			reply: "\x1b]11;rgb:ff/80/0\x1b\\\x1b[?1;2c",
			want:  Info{Answered: true, Background: color.RGBA{255, 128, 0, 255}, HasBackground: true},
		},
		{
			name:  "no answer",
			reply: "",
			want:  Info{},
		},
		{
			name:  "attribute 4 must be a whole parameter",
			reply: "\x1b[?64;42c",
			want:  Info{Answered: true},
		},
	}
	for _, tt := range tests {
		got := Parse([]byte(tt.reply), 30, 80)
		if got != tt.want {
			t.Errorf("%s:\n got %+v\nwant %+v", tt.name, got, tt.want)
		}
	}
}
