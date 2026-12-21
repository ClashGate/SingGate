package panel

import (
	"net/http/httptest"
	"testing"
)

func TestBackupUnavailable(t *testing.T) {
	s, _, pw, _ := setupTestServer(t)
	cookie, csrf := loginTestUser(t, s, pw)
	for _, path := range []string{"/api/backup", "/api/restore", "/api/backup/export", "/api/backup/restore"} {
		for _, method := range []string{"GET", "POST"} {
			r := httptest.NewRequest(method, path, nil)
			r.AddCookie(cookie)
			r.Header.Set("X-CSRF-Token", csrf)
			w := httptest.NewRecorder()
			s.ServeHTTP(w, r)
			if w.Code != 404 && w.Code != 405 {
				t.Fatalf("%s %s returned %d", method, path, w.Code)
			}
		}
	}
}
