package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestAtomicWritePermissionContract(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows ACLs do not implement POSIX file permission bits")
	}
	path := filepath.Join(t.TempDir(), "state.json")
	if err := AtomicWrite(path, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("mode = %04o, want 0600", got)
	}
}

func TestAtomicWriteReplacementRetainsContent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := AtomicWrite(path, []byte("first\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := AtomicWrite(path, []byte("second\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "second\n" {
		t.Fatalf("replacement = %q, %v", data, err)
	}
}
