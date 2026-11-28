// SPDX-License-Identifier: MIT

package payment

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// docs/tag-reference.md must list every dictionary tag, and its "Decoder"
// column must match the decoder registry.
func TestTagReferenceIsComplete(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "docs", "tag-reference.md"))
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]string{}
	for _, line := range strings.Split(string(b), "\n") {
		cells := strings.Split(line, "|")
		if len(cells) < 6 || !strings.HasPrefix(strings.TrimSpace(cells[1]), "`") {
			continue
		}
		tag := strings.Trim(strings.TrimSpace(cells[1]), "`")
		rows[tag] = strings.TrimSpace(cells[4])
	}
	for _, ti := range Tags() {
		dec, ok := rows[ti.TagHex]
		if !ok {
			t.Errorf("tag %s missing from docs/tag-reference.md", ti.TagHex)
			continue
		}
		if (dec == "yes") != HasDecoder(ti.Tag) {
			t.Errorf("tag %s: docs say decoder=%q, registry says %v", ti.TagHex, dec, HasDecoder(ti.Tag))
		}
	}
	if len(rows) != len(Tags()) {
		t.Errorf("docs list %d tags, dictionary has %d", len(rows), len(Tags()))
	}
}
