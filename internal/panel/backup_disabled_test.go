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

func TestMCPCredentialResponse(t *testing.T) {
	s, _, pw, _ := setupTestServer(t)
	cookie, csrf := loginTestUser(t, s, pw)
	request := func(path, body string) string {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		if body == "" {
			r.Method = http.MethodGet
		}
		r.AddCookie(cookie)
		r.Header.Set("X-CSRF-Token", csrf)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("%s returned %d", path, w.Code)
		}
		return w.Body.String()
	}
	credential := func(raw string) string {
		t.Helper()
		var res struct {
			Token string `json:"mcp_token"`
		}
		if json.Unmarshal([]byte(raw), &res) != nil || len(res.Token) != 64 || strings.Count(raw, res.Token) != 1 {
			t.Fatal("expected a single credential outside of client state")
		}
		return res.Token
	}
	enable := `{"mcp_enabled":true}`
	first := credential(request("/api/settings", enable))
	for _, response := range []string{request("/api/state", ""), request("/api/settings", enable), request("/api/session", "")} {
		if strings.Contains(response, first) {
			t.Fatal("secret repeated in state or idempotent enable")
		}
	}
	second := credential(request("/api/mcp/reset-token", "{}"))
	if first == second || strings.Contains(request("/api/state", ""), second) {
		t.Fatal("reset must issue a fresh credential only once")
	}
}
