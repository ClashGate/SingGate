package panel

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/ClashGate/SingGate/internal/config"
)

func TestBackupRestoreStateFailure(t *testing.T) {
	srv, p, pw, _ := setupTestServer(t)
	cookie, csrf := loginTestUser(t, srv, pw)
	st, err := config.LoadState(p)
	if err != nil {
		t.Fatal(err)
	}
	archive, err := config.ExportBackup(st, nil)
	if err != nil {
		t.Fatal(err)
	}
	client := filepath.Join(p.ClientDir, "singbox.json")
	for _, path := range []string{p.ConfigJSON, client} {
		if err := config.AtomicWrite(path, []byte("original"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	restarted := false
	srv.ops.ReloadCore = func(config.Paths, []int) (string, error) {
		srv.paths.StateJSON = t.TempDir() // An atomic file rename over a directory must fail.
		return "", nil
	}
	srv.ops.RestartCore = func() (string, error) {
		srv.paths.StateJSON = p.StateJSON
		restarted = true
		return "", nil
	}
	r := httptest.NewRequest("POST", "/api/backup/restore", bytes.NewReader(archive))
	r.AddCookie(cookie)
	r.Header.Set("X-CSRF-Token", csrf)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, r)
	if !restarted || w.Code == http.StatusOK {
		t.Fatalf("missing rollback, status %d", w.Code)
	}
	for _, path := range []string{p.ConfigJSON, client} {
		if raw, err := os.ReadFile(path); err != nil || string(raw) != "original" {
			t.Fatalf("changed %s: %v", path, err)
		}
	}
}
