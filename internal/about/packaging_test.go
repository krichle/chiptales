// SPDX-License-Identifier: MIT

package about

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var issParam = regexp.MustCompile(`(\w+): "([^"]*)"`)

// installedFiles returns the names the Windows installer gives the files it
// puts in the program folder.
func installedFiles(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "packaging", "windows", "chiptales.iss"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, line := range strings.Split(string(b), "\n") {
		if !strings.HasPrefix(line, "Source:") {
			continue
		}
		p := map[string]string{}
		for _, m := range issParam.FindAllStringSubmatch(line, -1) {
			p[m[1]] = m[2]
		}
		if p["DestDir"] != "{app}" {
			continue
		}
		name := p["DestName"]
		if name == "" {
			name = p["Source"][strings.LastIndex(p["Source"], `\`)+1:]
		}
		names = append(names, name)
	}
	if len(names) == 0 {
		t.Fatal("no files installed in {app}")
	}
	return names
}

// Windows opens a file with a double-click only when it knows its extension,
// and Notepad shows Markdown as raw markup, so the program folder holds
// programs, plain text and PDF only.
func TestInstalledFilesOpenOnWindows(t *testing.T) {
	ok := map[string]bool{".exe": true, ".txt": true, ".pdf": true}
	for _, name := range installedFiles(t) {
		if !ok[filepath.Ext(name)] {
			t.Errorf("installed file %q does not open with a double-click", name)
		}
	}
}

func TestWindowsReadmeListsInstalledFiles(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "packaging", "windows", "README.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range installedFiles(t) {
		if name != "README.txt" && !strings.Contains(string(b), "\n"+name+" ") {
			t.Errorf("README.txt does not list %s", name)
		}
	}
	for _, w := range []string{URL, Author} {
		if !strings.Contains(string(b), w) {
			t.Errorf("README.txt does not contain %q", w)
		}
	}
}
