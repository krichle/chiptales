// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image/png"
	"path/filepath"
	"strings"
	"testing"

	"github.com/krichle/chiptales/internal/brand"
)

func testFont(t *testing.T) *text {
	t.Helper()
	f, err := loadFont(filepath.Join("..", "..", "assets", "fonts", wordFont))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestTracking(t *testing.T) {
	f := testFont(t)
	plain, _, err := f.shape("chiptales", 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	tight, _, err := f.shape("chiptales", 100, trackingEm)
	if err != nil {
		t.Fatal(err)
	}
	_, pMax := plain.inkBounds()
	_, tMax := tight.inkBounds()
	// Eight gaps between nine letters, each 1.5 % of the size narrower.
	if got, want := pMax.X-tMax.X, 8*0.015*100; got < want-0.01 || got > want+0.01 {
		t.Errorf("tracking narrowed the word by %.3f, want %.3f", got, want)
	}
}

func TestLockupFiles(t *testing.T) {
	l, err := buildLogo(brand.Official(), testFont(t), 100)
	if err != nil {
		t.Fatal(err)
	}
	// The logo keeps the protective zone around the ink on every side.
	zone := l.inkMin.X
	if l.inkMin.Y != zone || l.width-l.inkMax.X != zone || l.height-l.inkMax.Y != zone {
		t.Errorf("zone differs between sides: %+v", l)
	}
	// The lockup is cut exactly to the ink.
	w, h := l.inkMax.X-l.inkMin.X, l.inkMax.Y-l.inkMin.Y
	viewBox := fmt.Sprintf(`viewBox="%s %s %s %s"`, num(l.inkMin.X), num(l.inkMin.Y), num(w), num(h))
	if s := l.lockupSVG(ink); !strings.Contains(s, viewBox) {
		t.Errorf("lockup view box, want %s in %.120s", viewBox, s)
	}
	for name, tc := range map[string]struct {
		svg  string
		want []string
	}{
		"light": {l.svg(ink), []string{`fill="#D9A42B"`, `fill="#151413"`}},
		"dark":  {l.svg(white), []string{`fill="#D9A42B"`, `fill="#FFFFFF"`}},
		"plate": {l.plateSVG(), []string{`fill="#0E0E0E"`, `fill="#D9A42B"`, `fill="#FFFFFF"`}},
	} {
		for _, w := range tc.want {
			if !strings.Contains(tc.svg, w) {
				t.Errorf("%s logo lacks %s", name, w)
			}
		}
	}
}

// The .icns file holds every type with a PNG of its pixel size, and its
// lengths add up.
func TestIcns(t *testing.T) {
	m := brand.Official()
	images := map[int][]byte{}
	for _, px := range []int{16, 32, 64, 128, 256, 512, 1024} {
		b, err := iconPNG(m, px)
		if err != nil {
			t.Fatal(err)
		}
		images[px] = b
	}
	f := icns(images)
	if string(f[:4]) != "icns" || int(binary.BigEndian.Uint32(f[4:8])) != len(f) {
		t.Fatalf("header % X, file length %d", f[:8], len(f))
	}
	var codes []string
	for p := 8; p < len(f); {
		code, n := string(f[p:p+4]), int(binary.BigEndian.Uint32(f[p+4:p+8]))
		cfg, err := png.DecodeConfig(bytes.NewReader(f[p+8 : p+n]))
		if err != nil {
			t.Fatalf("%s: %v", code, err)
		}
		for _, ty := range icnsTypes {
			if ty.code == code && (cfg.Width != ty.px || cfg.Height != ty.px) {
				t.Errorf("%s is %dx%d, want %d", code, cfg.Width, cfg.Height, ty.px)
			}
		}
		codes = append(codes, code)
		p += n
	}
	if len(codes) != len(icnsTypes) {
		t.Errorf("types %v", codes)
	}
}
