package panel

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"runtime"
	"testing"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
	"github.com/ClashGate/SingGate/internal/update"
)

func TestManagedMutationWithWaitingModeSwitch(t *testing.T) {
	for _, path := range []string{"/api/apply", "/api/tailscale"} {
		t.Run(path, func(t *testing.T) {
			s, _, _, _ := setupTestServer(t)
			// requireManaged already holds the reader while a switch queues for the writer.
			s.modeMu.RLock()
			switched := make(chan struct{})
			go func() { s.modeMu.Lock(); s.modeMu.Unlock(); close(switched) }()
			deadline := time.Now().Add(2 * time.Second)
			for s.modeMu.TryRLock() {
				s.modeMu.RUnlock()
				runtime.Gosched()
				if time.Now().After(deadline) {
					s.modeMu.RUnlock()
					t.Fatal("writer did not queue")
				}
			}
			handler := s.handleApply
			if path == "/api/tailscale" {
				handler = s.handleTailscale
			}
			done := make(chan struct{})
			go func() {
				handler(httptest.NewRecorder(), httptest.NewRequest("POST", path, bytes.NewBufferString("{}")), "", config.Session{})
				close(done)
			}()
			select {
			case <-done:
			case <-time.After(2 * time.Second):
				t.Error("mutation blocked behind the writer while holding a read lock")
			}
			s.modeMu.RUnlock()
			<-switched
			<-done
		})
	}
}

func TestManagedMutationsYieldToUpdate(t *testing.T) {
	s, p, pw, _ := setupTestServer(t)
	c, csrf := loginTestUser(t, s, pw)
	st, err := config.LoadState(p)
	if err != nil {
		t.Fatal(err)
	}
	archive, err := config.ExportBackup(st, nil)
	if err != nil {
		t.Fatal(err)
	}
	unlock, err := update.AcquireLock(p)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	s.ops.ReloadCore = func(config.Paths, []int) (string, error) { t.Error("reloaded during update"); return "", nil }
	for _, path := range []string{"/api/apply", "/api/tailscale", "/api/backup/restore"} {
		body := []byte("{}")
		if path == "/api/backup/restore" {
			body = archive
		}
		r := httptest.NewRequest("POST", path, bytes.NewReader(body))
		r.AddCookie(c)
		r.Header.Set("X-CSRF-Token", csrf)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		var reply struct{ Code string }
		if json.Unmarshal(w.Body.Bytes(), &reply) != nil || w.Code != 400 || reply.Code != CodeUpgradeRunning {
			t.Errorf("%s: %d %s", path, w.Code, reply.Code)
		}
	}
}
