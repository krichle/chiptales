// SPDX-License-Identifier: MIT

package main

import (
	"strings"
	"testing"
)

// fake is a made-up number that passes the Luhn check. It is assembled at
// run time so that this file itself never contains it and passes the hook.
var fake = "40000012" + "34567899"

func spaced(sep string) string {
	return strings.Join([]string{fake[0:4], fake[4:8], fake[8:12], fake[12:16]}, sep)
}

func TestScan(t *testing.T) {
	tests := []struct {
		name   string
		text   string
		refuse bool
	}{
		{"test number allowed", "pan 4111111111111111 ok", false},
		{"spaced test number allowed", "4111 1111 1111 1111", false},
		{"other test numbers allowed", "5555555555554444 378282246310005 4222222222222", false},
		{"luhn-valid unknown number", "card " + fake + " here", true},
		{"spaced unknown number", spaced(" "), true},
		{"dashed unknown number", spaced("-"), true},
		{"fails luhn", fake[:15] + "0", false},
		{"starts with 7", "7" + fake[1:], false},
		{"too short", fake[:12], false},
		{"too long", fake + "0000", false},
		{"end of a longer run without separator", "123" + fake, false},
		{"track 2 with tag and length", "5713" + fake + "D2912201000001234F", true},
		{"track 2 with = separator", "1234" + fake + "=29122010000", true},
		{"test number in track 2", "57134111111111111111D2912201000001234F", false},
		{"after tag 5A in hex", "70125A08" + fake + "5F2403291231", true},
		{"after tag 5A, lowercase", "5a08" + fake, true},
		{"test number after tag 5A", "5A084111111111111111", false},
		{"ignore marker", fake + " // pancheck:ignore", false},
		{"double space breaks the run", fake[:4] + "  " + fake[4:], false},
	}
	for _, tt := range tests {
		// What matters is whether the commit is refused, not how many
		// overlapping candidates are reported.
		got := Scan("f", tt.text)
		if (len(got) > 0) != tt.refuse {
			t.Errorf("%s: findings %+v, refuse=%v", tt.name, got, tt.refuse)
		}
	}
}

func TestScanReportsLineAndMasks(t *testing.T) {
	got := Scan("a.txt", "first\nsecond "+fake+"\n")
	if len(got) != 1 || got[0].Line != 2 || got[0].Masked != fake[:6]+"******"+fake[12:] {
		t.Errorf("findings = %+v", got)
	}
}
