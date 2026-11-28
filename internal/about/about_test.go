// SPDX-License-Identifier: MIT

package about

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The identity constants are duplicated in LICENSE and go.mod. These tests fail
// when only one copy is edited, so the name and author cannot drift silently.

func TestCopyrightMatchesLicense(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "LICENSE"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), Copyright) {
		t.Fatalf("LICENSE does not contain %q", Copyright)
	}
	if !strings.HasPrefix(string(b), License+" License") {
		t.Fatalf("LICENSE is not the %s license", License)
	}
}

// The installers carry the author, repository and copyright too.
func TestPackagingMatchesIdentity(t *testing.T) {
	files := map[string][]string{
		"packaging/windows/chiptales.iss": {"AppName=" + Name, "AppPublisher=" + Author, "AppPublisherURL=" + URL, "AppCopyright=" + Copyright},
		"packaging/macos/Info.plist":      {"<string>" + Name + "</string>", "<string>" + Copyright + "</string>"},
		"packaging/linux/nfpm.yaml":       {"name: " + Name, "maintainer: " + Author, "homepage: " + URL, "license: " + License},
	}
	for name, want := range files {
		b, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range want {
			if !strings.Contains(string(b), w) {
				t.Errorf("%s does not contain %q", name, w)
			}
		}
	}
}

func TestModuleMatchesGoMod(t *testing.T) {
	f, err := os.Open(filepath.Join("..", "..", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Scan()
	if got := strings.TrimSpace(strings.TrimPrefix(sc.Text(), "module")); got != Module {
		t.Fatalf("go.mod module = %q, want %q", got, Module)
	}
}

// Every Go file must start with the SPDX license identifier.
func TestSPDXHeaders(t *testing.T) {
	const want = "// SPDX-License-Identifier: MIT"
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == ".git" || d.Name() == "docs-cs" || d.Name() == "dist") {
			return filepath.SkipDir
		}
		if d.IsDir() || filepath.Ext(path) != ".go" {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		first := strings.SplitN(string(b), "\n", 2)[0]
		if strings.TrimRight(first, "\r") != want {
			t.Errorf("%s: first line must be %q", path, want)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestIdentityIsConsistent(t *testing.T) {
	tests := []struct {
		name, got, want string
	}{
		{"url", URL, "https://" + Module},
		{"module owner", Module, "github.com/" + GitHub + "/" + Name},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("%s = %q, want %q", tt.name, tt.got, tt.want)
		}
	}
}
