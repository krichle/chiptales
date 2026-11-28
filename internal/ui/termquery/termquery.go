// SPDX-License-Identifier: MIT

// Package termquery asks the terminal about its capabilities: Sixel support
// (DA1), the size of a character cell in pixels (XTWINOPS) and the
// background colour (OSC 11).
package termquery

import (
	"bytes"
	"image/color"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/x/term"
	"github.com/muesli/cancelreader"
)

// Info is what the terminal told us.
type Info struct {
	Answered      bool // the terminal replied to DA1 at all
	Sixel         bool // DA1 lists attribute 4
	CellW, CellH  int  // cell size in pixels, 0 when unknown
	Background    color.RGBA
	HasBackground bool
}

// Queries sent in one go. DA1 comes last: every terminal answers it and
// answers arrive in order, so its reply means the others are in (or will
// never come).
const queries = "\x1b]11;?\x1b\\" + // background colour
	"\x1b[16t" + // cell size in pixels
	"\x1b[14t" + // text area size in pixels
	"\x1b[c" // primary device attributes

// Timeout is the longest the program waits for the terminal.
const Timeout = 150 * time.Millisecond

// Query asks the terminal on in/out. It must only be called when both are
// terminals. rows and cols are the window size in cells, used when the
// terminal reports only the text area size.
func Query(in, out *os.File, rows, cols int) Info {
	state, err := term.MakeRaw(in.Fd())
	if err != nil {
		return Info{}
	}
	defer term.Restore(in.Fd(), state)

	r, err := cancelreader.NewReader(in)
	if err != nil {
		return Info{}
	}
	defer r.Close()

	chunks := make(chan []byte, 16)
	go func() {
		defer close(chunks)
		buf := make([]byte, 256)
		for {
			n, err := r.Read(buf)
			if n > 0 {
				chunks <- append([]byte(nil), buf[:n]...)
			}
			if err != nil {
				return
			}
		}
	}()

	if _, err := out.WriteString(queries); err != nil {
		r.Cancel()
		return Info{}
	}
	var got []byte
	deadline := time.After(Timeout)
wait:
	for {
		select {
		case c, ok := <-chunks:
			if !ok {
				break wait
			}
			got = append(got, c...)
			if reDA1.Match(got) {
				break wait
			}
		case <-deadline:
			break wait
		}
	}
	r.Cancel()
	for range chunks {
		// Drain until the reader goroutine has stopped.
	}
	return Parse(got, rows, cols)
}

var (
	reDA1  = regexp.MustCompile(`\x1b\[\?([0-9;]*)c`)
	reCell = regexp.MustCompile(`\x1b\[6;([0-9]+);([0-9]+)t`)
	reArea = regexp.MustCompile(`\x1b\[4;([0-9]+);([0-9]+)t`)
	reBg   = regexp.MustCompile(`\x1b\]11;rgb:([0-9A-Fa-f]{1,4})/([0-9A-Fa-f]{1,4})/([0-9A-Fa-f]{1,4})(?:\x07|\x1b\\)`)
)

// Parse interprets the terminal's replies.
func Parse(reply []byte, rows, cols int) Info {
	var in Info
	if m := reDA1.FindSubmatch(reply); m != nil {
		in.Answered = true
		for _, p := range strings.Split(string(m[1]), ";") {
			if p == "4" {
				in.Sixel = true
			}
		}
	}
	if m := reCell.FindSubmatch(reply); m != nil {
		in.CellH, in.CellW = atoi(m[1]), atoi(m[2])
	} else if m := reArea.FindSubmatch(reply); m != nil && rows > 0 && cols > 0 {
		in.CellH, in.CellW = atoi(m[1])/rows, atoi(m[2])/cols
	}
	if in.CellW <= 0 || in.CellH <= 0 {
		in.CellW, in.CellH = 0, 0
	}
	if m := reBg.FindSubmatch(reply); m != nil {
		in.Background = color.RGBA{scale(m[1]), scale(m[2]), scale(m[3]), 0xFF}
		in.HasBackground = true
	}
	return in
}

func atoi(b []byte) int {
	n, _ := strconv.Atoi(string(b))
	return n
}

// scale converts a 1-4 digit hex component to 8 bits.
func scale(h []byte) uint8 {
	v, _ := strconv.ParseUint(string(bytes.ToLower(h)), 16, 32)
	max := uint64(1)<<(4*uint(len(h))) - 1
	return uint8((v*255 + max/2) / max)
}
