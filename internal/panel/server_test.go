package panel

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/SingboxGate/SingboxGate/internal/config"
)

func setupTestServer(t *testing.T) (*Server, config.Paths, string, string) {
	t.Helper()
	dir := t.TempDir()
	p := config.NewPaths(dir)
	pw := "AdminPass1234!"
	pwHash, err := config.HashPassword(pw)
	if err != nil {
		t.Fatal(err)
	}
	subTok := config.TokenHex(24)
	if err := config.SavePanelAuth(p, config.PanelAuth{
		Username:     "admin",
		PasswordHash: pwHash,
		SubToken:     subTok,
		PanelPort:    28443,
	}); err != nil {
		t.Fatal(err)
	}

	hy2 := config.Inbound{
		ID:       "aabbccddeeff",
		Kind:     config.ProtoHysteria2,
		Name:     "Hysteria2",
		Port:     24443,
		Password: "initial-password-1",
	}
	st := config.State{
		SchemaVersion: 1,
		Settings: config.Settings{
			CertMode:   config.CertModePort,
			Domain:     "vpn.example.com",
			ServerIP:   "203.0.113.10",
			TLSEnv:     config.TLSStaging,
			PanelPort:  28443,
			Lang:       "zh",
			ListenAddr: "::",
		},
		Inbounds: []config.Inbound{hy2},
		Live:     []config.Inbound{hy2},
	}
	if err := config.SaveState(p, st); err != nil {
		t.Fatal(err)
	}

	dist := fstest.MapFS{
		"index.html":    {Data: []byte("<!doctype html><html><body>ok</body></html>")},
		"theme-init.js": {Data: []byte("// theme init\n")},
	}

	ops := &CoreOps{
		PortIsAvailable: func(int, []string) bool { return true },
		ValidateConfig:  func(config.Paths, string) (string, error) { return "", nil },
		ReloadCore:      func(config.Paths, []int) (string, error) { return "", nil },
		RestartCore:     func() (string, error) { return "", nil },
		OpenFirewall:    func([]string) {},
		QueryCoreStatus: func(config.Paths) config.CoreRuntimeStatus {
			return config.CoreRuntimeStatus{
				Active:         "active",
				Version:        "1.14.10",
				ListeningPorts: map[int]bool{24443: true},
			}
		},
		GetHostInfo: func(config.Settings) config.HostInfo {
			return config.HostInfo{IPv4: "203.0.113.10", IPStack: "ipv4", OSName: "Ubuntu 24.04", SysUptimeS: 3600}
		},
	}

	srv := NewServer(p, dist, false, ops)
	return srv, p, pw, subTok
}

func loginTestUser(t *testing.T, srv *Server, pw string) (*http.Cookie, string) {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"username": "admin", "password": pw})
	req := httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewReader(body))
	req.RemoteAddr = "198.51.100.5:40000"
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		OK   bool   `json:"ok"`
		CSRF string `json:"csrf"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || !resp.OK || resp.CSRF == "" {
		t.Fatalf("unexpected login body: %s", rec.Body.String())
	}
	var cookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == SessionCookieName {
			cookie = c
		}
	}
	if cookie == nil {
		t.Fatal("session cookie not set")
	}
	return cookie, resp.CSRF
}

func TestHealthzAndSecurityHeaders(t *testing.T) {
	srv, _, _, _ := setupTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "ok" {
		t.Fatalf("unexpected healthz: %d %q", rec.Code, rec.Body.String())
	}
	if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") || strings.Contains(csp, "unsafe-inline'") && strings.Contains(csp, "script-src 'self' 'unsafe-inline'") {
		t.Fatalf("CSP header weakened: %s", csp)
	}
}

func TestAuthCSRFAndLoginRedirect(t *testing.T) {
	srv, _, pw, _ := setupTestServer(t)

	// Unauthenticated /api/state -> 401
	req := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	cookie, csrf := loginTestUser(t, srv, pw)

	// Signed-in visit to /login redirects to /
	req = httptest.NewRequest(http.MethodGet, "/login", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/" {
		t.Fatalf("expected 303 to /, got %d %s", rec.Code, rec.Header().Get("Location"))
	}

	// POST without CSRF -> 403
	req = httptest.NewRequest(http.MethodPost, "/api/discard", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without CSRF, got %d", rec.Code)
	}

	// POST with CSRF -> 200
	req = httptest.NewRequest(http.MethodPost, "/api/discard", nil)
	req.AddCookie(cookie)
	req.Header.Set("X-CSRF-Token", csrf)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with CSRF, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestDraftIsolationSubscriptionAndApply(t *testing.T) {
	srv, p, pw, subTok := setupTestServer(t)
	cookie, csrf := loginTestUser(t, srv, pw)

	// Wrong sub token -> 404
	req := httptest.NewRequest(http.MethodGet, "/sub/wrongtoken0000000000000000/singbox.json", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("wrong sub token should return 404, got %d", rec.Code)
	}

	// Wrong sub filename -> 404
	req = httptest.NewRequest(http.MethodGet, "/sub/"+subTok+"/clash.yaml", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unsupported sub file in v0.01 should return 404, got %d", rec.Code)
	}

	// Add a TUIC node (draft only)
	addBody := `{"kind":"tuic","name":"MyTUIC","port":"25555","tuic_cc":"bbr","req_id":"r1"}`
	req = httptest.NewRequest(http.MethodPost, "/api/inbounds", strings.NewReader(addBody))
	req.AddCookie(cookie)
	req.Header.Set("X-CSRF-Token", csrf)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("add inbound failed: %d %s", rec.Code, rec.Body.String())
	}

	// Duplicate req_id must deduplicate without creating a second node
	req = httptest.NewRequest(http.MethodPost, "/api/inbounds", strings.NewReader(addBody))
	req.AddCookie(cookie)
	req.Header.Set("X-CSRF-Token", csrf)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("dedup add failed: %d", rec.Code)
	}
	var addResp struct {
		State ClientState `json:"state"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &addResp)
	if len(addResp.State.Inbounds) != 2 {
		t.Fatalf("expected 2 inbounds after dedup, got %d", len(addResp.State.Inbounds))
	}
	for _, iv := range addResp.State.Inbounds {
		if iv.Name == "MyTUIC" && (iv.ShareURI != "" || iv.OutboundJSON != "" || !iv.PendingReload) {
			t.Fatalf("draft node must not leak share URI or outbound JSON before Apply: %+v", iv)
		}
	}

	// Subscription MUST NOT contain draft node MyTUIC before Apply
	req = httptest.NewRequest(http.MethodGet, "/sub/"+subTok+"/singbox.json", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("sub expected 200, got %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "MyTUIC") {
		t.Fatal("subscription leaked unapplied draft node!")
	}

	// Apply config -> MyTUIC becomes live and appears in subscription & client backup
	req = httptest.NewRequest(http.MethodPost, "/api/apply", nil)
	req.AddCookie(cookie)
	req.Header.Set("X-CSRF-Token", csrf)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("apply failed: %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/sub/"+subTok+"/singbox.json", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "MyTUIC") {
		t.Fatal("subscription missing MyTUIC after Apply")
	}
	if _, err := os.Stat(filepath.Join(p.ClientDir, "singbox.json")); err != nil {
		t.Fatalf("client backup not written: %v", err)
	}
}

func TestPasswordChangeRevokesOtherSessions(t *testing.T) {
	srv, _, pw, _ := setupTestServer(t)
	cookie1, csrf1 := loginTestUser(t, srv, pw)
	cookie2, _ := loginTestUser(t, srv, pw)

	body := `{"current_password":"AdminPass1234!","new_password":"NewStrongPass99!","confirm_password":"NewStrongPass99!"}`
	req := httptest.NewRequest(http.MethodPost, "/api/password", strings.NewReader(body))
	req.AddCookie(cookie1)
	req.Header.Set("X-CSRF-Token", csrf1)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("change password failed: %d %s", rec.Code, rec.Body.String())
	}

	// Session 1 stays valid
	req = httptest.NewRequest(http.MethodGet, "/api/state", nil)
	req.AddCookie(cookie1)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("current session should stay valid, got %d", rec.Code)
	}

	// Session 2 is revoked
	req = httptest.NewRequest(http.MethodGet, "/api/state", nil)
	req.AddCookie(cookie2)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("other session should be revoked (401), got %d", rec.Code)
	}
}
