package panel

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ClashGate/SingGate/internal/config"
)

func TestBackupExportAndRestore(t *testing.T) {
	s, _, pw, _ := setupTestServer(t)
	cookie, csrf := loginTestUser(t, s, pw)

	// Export backup
	expReq := httptest.NewRequest("GET", "/api/backup", nil)
	expReq.AddCookie(cookie)
	expW := httptest.NewRecorder()
	s.ServeHTTP(expW, expReq)
	if expW.Code != http.StatusOK || expW.Header().Get("Content-Type") != "application/gzip" || expW.Body.Len() == 0 {
		t.Fatalf("export failed: %d len=%d", expW.Code, expW.Body.Len())
	}

	// Restore exported backup
	resReq := httptest.NewRequest("POST", "/api/backup/restore", bytes.NewReader(expW.Body.Bytes()))
	resReq.AddCookie(cookie)
	resReq.Header.Set("X-CSRF-Token", csrf)
	resW := httptest.NewRecorder()
	s.ServeHTTP(resW, resReq)
	if resW.Code != http.StatusOK {
		t.Fatalf("restore failed: %d %s", resW.Code, resW.Body.String())
	}
}

func TestMCPJSONRPC(t *testing.T) {
	s, p, pw, _ := setupTestServer(t)
	cookie, csrf := loginTestUser(t, s, pw)

	// Disabled by default -> 404
	r0 := httptest.NewRequest("POST", "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`))
	w0 := httptest.NewRecorder()
	s.ServeHTTP(w0, r0)
	if w0.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when disabled, got %d", w0.Code)
	}

	// Enable MCP via /api/settings
	enReq := httptest.NewRequest("POST", "/api/settings", strings.NewReader(`{"mcp_enabled":true}`))
	enReq.AddCookie(cookie)
	enReq.Header.Set("X-CSRF-Token", csrf)
	enW := httptest.NewRecorder()
	s.ServeHTTP(enW, enReq)
	if enW.Code != http.StatusOK {
		t.Fatalf("enable mcp failed: %d", enW.Code)
	}
	st, _ := config.LoadState(p)
	if !st.Settings.MCPEnabled || st.Settings.MCPToken == "" {
		t.Fatal("mcp token not generated")
	}

	// Bad token -> 401
	r1 := httptest.NewRequest("POST", "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`))
	r1.Header.Set("Authorization", "Bearer wrong")
	w1 := httptest.NewRecorder()
	s.ServeHTTP(w1, r1)
	if w1.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w1.Code)
	}

	// Valid initialize & tools/call get_status
	for _, body := range []string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"get_status"}}`,
	} {
		req := httptest.NewRequest("POST", "/mcp", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+st.Settings.MCPToken)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		var resp map[string]any
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &resp) != nil || resp["result"] == nil {
			t.Fatalf("mcp call failed: %d %s", w.Code, w.Body.String())
		}
	}
}
