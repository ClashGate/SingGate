package rulesets

import (
	"embed"
	"io/fs"
	"path"
	"strings"
)

//go:embed files/*.srs
var embedded embed.FS

// Read returns one bundled sing-box binary rule set by its catalog file name.
func Read(name string) ([]byte, error) {
	if name == "" || name != path.Base(name) || !strings.HasSuffix(name, ".srs") || strings.ContainsAny(name, `\/`) {
		return nil, fs.ErrNotExist
	}
	return embedded.ReadFile("files/" + name)
}

// Names lists the bundled files, primarily for integrity tests.
func Names() []string {
	entries, err := fs.ReadDir(embedded, "files")
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".srs") {
			out = append(out, entry.Name())
		}
	}
	return out
}
