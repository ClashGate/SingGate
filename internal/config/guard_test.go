package config

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/SingboxGate/SingboxGate/internal/version"
)

func repoRootFromConfigPkg(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}

// Quality gate mirroring ClashGate's check_guard.py:
// verifies version consistency, LF line endings on shell/unit files, and zero insecure flags in client builders.
func TestGuardVersionConsistency(t *testing.T) {
	root := repoRootFromConfigPkg(t)
	ver := version.Version

	// 1. install.sh
	installSh, err := os.ReadFile(filepath.Join(root, "install.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(installSh), `SG_VERSION="`+ver+`"`) {
		t.Errorf("install.sh SG_VERSION does not match version.Version (%s)", ver)
	}

	// 2. web/package.json
	pkgRaw, err := os.ReadFile(filepath.Join(root, "web", "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	var pkg struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(pkgRaw, &pkg); err != nil {
		t.Fatal(err)
	}
	if pkg.Version != ver+".0" {
		t.Errorf("web/package.json version %q does not match %q", pkg.Version, ver+".0")
	}

	// 3. README.md & README.en.md
	for _, name := range []string{"README.md", "README.en.md"} {
		raw, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), "v"+ver) {
			t.Errorf("%s does not reference v%s", name, ver)
		}
	}
}

func TestGuardLFLineEndings(t *testing.T) {
	root := repoRootFromConfigPkg(t)
	lfFiles := []string{
		"install.sh",
		"uninstall.sh",
		filepath.Join("scripts", "init", "singboxgate-core.service"),
		filepath.Join("scripts", "init", "singboxgate.service"),
	}
	for _, rel := range lfFiles {
		raw, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		if bytes.Contains(raw, []byte("\r\n")) {
			t.Errorf("%s contains CRLF line endings; must be LF-only", rel)
		}
	}
}

func TestGuardNoInsecureClientTemplates(t *testing.T) {
	for _, f := range []string{"protocols.go", "compiler.go"} {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(raw), "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "//") {
				continue
			}
			low := strings.ToLower(trimmed)
			if strings.Contains(low, `"insecure"`) || strings.Contains(low, "skip-cert-verify") {
				t.Errorf("%s:%d must never emit insecure or skip-cert-verify in client configs", f, i+1)
			}
		}
	}
}

// ClashGate rule: the About changelog starts with the current version and keeps at most 8 entries.
func TestGuardAboutChangelog(t *testing.T) {
	root := repoRootFromConfigPkg(t)
	raw, err := os.ReadFile(filepath.Join(root, "web", "src", "pages", "AboutPage.tsx"))
	if err != nil {
		t.Fatal(err)
	}
	entries := regexp.MustCompile(`\{\s*v:\s*'([0-9.]+)'`).FindAllStringSubmatch(string(raw), -1)
	if len(entries) == 0 {
		t.Fatal("AboutPage.tsx CHANGELOG has no entries")
	}
	if entries[0][1] != version.Version {
		t.Errorf("AboutPage.tsx CHANGELOG starts with %s, want %s", entries[0][1], version.Version)
	}
	if len(entries) > 8 {
		t.Errorf("AboutPage.tsx CHANGELOG has %d entries; keep at most 8", len(entries))
	}
}
