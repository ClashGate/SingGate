package rulesets

import (
	"bytes"
	"testing"
)

func TestEmbeddedRuleSetsAreSingBoxBinarySets(t *testing.T) {
	names := Names()
	if len(names) == 0 {
		t.Fatal("no bundled rule sets")
	}
	required := "ACL4SSR_UnBan_singbox.srs"
	found := false
	for _, name := range names {
		data, err := Read(name)
		if err != nil || len(data) < 4 || !bytes.Equal(data[:3], []byte("SRS")) {
			t.Errorf("%s is not a valid bundled SRS file: %v", name, err)
		}
		if name == required {
			found = true
		}
	}
	if !found {
		t.Errorf("required bundled rule set %s is missing", required)
	}
	for _, name := range []string{"", "../x.srs", `dir\file.srs`, "file.txt"} {
		if _, err := Read(name); err == nil {
			t.Errorf("unsafe rule-set name %q was accepted", name)
		}
	}
}
