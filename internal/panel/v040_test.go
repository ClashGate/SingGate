package panel

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ClashGate/SingGate/internal/config"
)

func TestV040InboundsCompatAndRefreshAndClashSub(t *testing.T) {
	srv, p, pw, subTok := setupTestServer(t)
	cookie, csrf := loginTestUser(t, srv, pw)

	// Add NaiveProxy (Clash-incompatible) and Hysteria2 with Gecko + BBR (Clash-incompatible)
	for _, body := range []string{
		`{"kind":"naive","name":"NaiveNode","port":"25560","req_id":"r-naive"}`,
		`{"kind":"hysteria2","name":"GeckoNode","port":"25561","obfs":"gecko","bbr_profile":"aggressive","req_id":"r-gecko"}`,
		`{"kind":"hysteria2","name":"MasqNode","port":"25562","obfs":"off","bbr_profile":"conservative","masquerade":"https://example.com","req_id":"r-masq"}`,
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/inbounds", strings.NewReader(body))
		req.AddCookie(cookie)
		req.Header.Set("X-CSRF-Token", csrf)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("add inbound failed: %d %s", rec.Code, rec.Body.String())
		}
	}

	// Reject invalid bbr_profile and invalid masquerade
	for _, tc := range []struct {
		body string
		code string
	}{
		{`{"kind":"hysteria2","name":"BadBBR","port":"25563","bbr_profile":"turbo","req_id":"bad1"}`, CodeInvalidBBRProfile},
		{`{"kind":"hysteria2","name":"BadMasq","port":"25564","masquerade":"ftp://example.com","req_id":"bad2"}`, CodeInvalidMasquerade},
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/inbounds", strings.NewReader(tc.body))
		req.AddCookie(cookie)
		req.Header.Set("X-CSRF-Token", csrf)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.code) {
			t.Fatalf("expected 400 %s, got %d %s", tc.code, rec.Code, rec.Body.String())
		}
	}

	// Apply so all nodes become live
	req := httptest.NewRequest(http.MethodPost, "/api/apply", nil)
	req.AddCookie(cookie)
	req.Header.Set("X-CSRF-Token", csrf)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("apply failed: %d %s", rec.Code, rec.Body.String())
	}

	// Verify /sub/{token}/clash.yaml keeps Hysteria2 + MasqNode + NaiveNode and omits GeckoNode
	req = httptest.NewRequest(http.MethodGet, "/sub/"+subTok+"/clash.yaml", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("clash.yaml failed: %d", rec.Code)
	}
	yamlBody := rec.Body.String()
	if !strings.Contains(yamlBody, "Hysteria2") || !strings.Contains(yamlBody, "MasqNode") || !strings.Contains(yamlBody, "NaiveNode") {
		t.Fatalf("expected Clash-compatible nodes (including NaiveNode) in clash.yaml")
	}
	if strings.Contains(yamlBody, "GeckoNode") {
		t.Fatalf("expected GeckoNode to be filtered out of clash.yaml")
	}

	// Corrupt stored ClashCompatible flags on disk and verify POST /api/inbounds/refresh re-evaluates them
	st, err := config.LoadState(p)
	if err != nil {
		t.Fatal(err)
	}
	for i := range st.Inbounds {
		if st.Inbounds[i].Name == "NaiveNode" {
			st.Inbounds[i].ClashCompatible = config.BoolPtr(false)
		}
		if st.Inbounds[i].Name == "GeckoNode" {
			st.Inbounds[i].ClashCompatible = config.BoolPtr(true)
		}
	}
	if err := config.SaveState(p, st); err != nil {
		t.Fatal(err)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/inbounds/refresh", nil)
	req.AddCookie(cookie)
	req.Header.Set("X-CSRF-Token", csrf)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("refresh inbounds failed: %d %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Code  string      `json:"code"`
		State ClientState `json:"state"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Code != CodeInboundsRefreshed {
		t.Fatalf("expected %s, got %s", CodeInboundsRefreshed, resp.Code)
	}
	compatByName := map[string]bool{}
	for _, iv := range resp.State.Inbounds {
		compatByName[iv.Name] = iv.ClashCompatible
	}
	if !compatByName["NaiveNode"] || compatByName["GeckoNode"] || !compatByName["Hysteria2"] || !compatByName["MasqNode"] {
		t.Fatalf("unexpected compat map after refresh: %+v", compatByName)
	}
}

func TestV040RemoteControlBearerAuthAndReset(t *testing.T) {
	srv, p, pw, _ := setupTestServer(t)
	cookie, csrf := loginTestUser(t, srv, pw)

	// Start a mock sing-box loopback API server that expects ClashAPISecret
	upstreamSecret := "upstream-clash-secret-123"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+upstreamSecret {
			http.Error(w, "bad upstream secret", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":"1.15.0-beta.5"}`))
	}))
	defer upstream.Close()

	// Point State SingBoxAPIPort to mock upstream and write matching ConfigJSON API service
	var upstreamPort int
	if idx := strings.LastIndex(upstream.URL, ":"); idx > 0 {
		for _, ch := range upstream.URL[idx+1:] {
			upstreamPort = upstreamPort*10 + int(ch-'0')
		}
	}
	st, err := config.LoadState(p)
	if err != nil {
		t.Fatal(err)
	}
	st.Settings.SingBoxAPIPort = upstreamPort
	st.Settings.ClashAPISecret = upstreamSecret
	if err := config.SaveState(p, st); err != nil {
		t.Fatal(err)
	}
	serverJSON, err := config.CompileServerConfig(p, st.Settings, st.Live)
	if err != nil {
		t.Fatal(err)
	}
	if err := config.AtomicWrite(p.ConfigJSON, serverJSON, 0o640); err != nil {
		t.Fatal(err)
	}

	// Disabled by default -> anonymous Bearer fails with 401
	req := httptest.NewRequest(http.MethodGet, "/singbox-api/version", nil)
	req.Header.Set("Authorization", "Bearer anything")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when remote control disabled, got %d", rec.Code)
	}

	// Enable remote control -> returns one-time remote_control_token
	req = httptest.NewRequest(http.MethodPost, "/api/settings", strings.NewReader(`{"remote_control_enabled":true}`))
	req.AddCookie(cookie)
	req.Header.Set("X-CSRF-Token", csrf)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("enable remote control failed: %d %s", rec.Code, rec.Body.String())
	}
	var enableResp struct {
		Token string `json:"remote_control_token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &enableResp)
	if len(enableResp.Token) != 16 {
		t.Fatalf("expected 16-char generated remote_control_token, got %q", enableResp.Token)
	}

	// Valid Bearer token proxies to upstream with rewritten ClashAPISecret
	req = httptest.NewRequest(http.MethodGet, "/singbox-api/version", nil)
	req.Header.Set("Authorization", "Bearer "+enableResp.Token)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "1.15.0-beta.5") {
		t.Fatalf("expected 200 from remote control proxy, got %d %s", rec.Code, rec.Body.String())
	}

	// Valid ?token= query parameter also authenticates (for WebSocket clients)
	req = httptest.NewRequest(http.MethodGet, "/singbox-api/version?token="+enableResp.Token, nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for query token auth, got %d %s", rec.Code, rec.Body.String())
	}

	// Reset token -> old token stops working, new token works
	req = httptest.NewRequest(http.MethodPost, "/api/remote-control/reset-token", nil)
	req.AddCookie(cookie)
	req.Header.Set("X-CSRF-Token", csrf)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("reset remote control token failed: %d %s", rec.Code, rec.Body.String())
	}
	var resetResp struct {
		Token string `json:"remote_control_token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &resetResp)
	if resetResp.Token == "" || resetResp.Token == enableResp.Token {
		t.Fatalf("expected rotated remote_control_token")
	}

	req = httptest.NewRequest(http.MethodGet, "/singbox-api/version", nil)
	req.Header.Set("Authorization", "Bearer "+enableResp.Token)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("old token should return 401 after reset, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/singbox-api/version", nil)
	req.Header.Set("Authorization", "Bearer "+resetResp.Token)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("new token should return 200, got %d", rec.Code)
	}
}

func TestV040CustomSchemaEndpoint(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell mock script")
	}
	srv, p, pw, _ := setupTestServer(t)
	cookie, _ := loginTestUser(t, srv, pw)

	if err := os.MkdirAll(filepath.Dir(p.CoreBin), 0755); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\nif [ \"$1\" = \"schema\" ]; then echo '{\"$schema\":\"https://json-schema.org/draft/2020-12/schema\",\"title\":\"sing-box\"}'; exit 0; fi\nexit 1\n"
	if err := os.WriteFile(p.CoreBin, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/custom/schema", nil)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 from /api/custom/schema, got %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"title":"sing-box"`) {
		t.Fatalf("unexpected schema body: %s", rec.Body.String())
	}
}
