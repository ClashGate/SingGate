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

	"github.com/ClashGate/SingGate/internal/config"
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

	// Clash subscription returns 200 YAML
	req = httptest.NewRequest(http.MethodGet, "/sub/"+subTok+"/clash.yaml", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "proxies:") {
		t.Fatalf("clash.yaml should return 200 YAML, got %d", rec.Code)
	}

	// Wrong sub filename -> 404
	req = httptest.NewRequest(http.MethodGet, "/sub/"+subTok+"/unknown.txt", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unsupported sub file should return 404, got %d", rec.Code)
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
	if batch, err := json.Marshal(addResp.State.AllNodes); err != nil || strings.Contains(string(batch), "MyTUIC") || len(addResp.State.AllNodes.Outbounds) == 0 {
		t.Fatalf("batch must include only applied nodes: %s (%v)", batch, err)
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

func TestManagedInboundEditStaysInDraft(t *testing.T) {
	srv, p, pw, token := setupTestServer(t)
	cookie, csrf := loginTestUser(t, srv, pw)
	mutate := func(path, body string) string {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.AddCookie(cookie)
		req.Header.Set("X-CSRF-Token", csrf)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		var reply struct{ Code string }
		if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
		return reply.Code
	}
	load := func() config.State {
		t.Helper()
		st, err := config.LoadState(p)
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	subscription := func() string {
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/sub/"+token+"/singbox.json", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("subscription: %d", rec.Code)
		}
		return rec.Body.String()
	}
	if got := mutate("/api/inbounds", `{"kind":"tuic","name":"Second","port":"25555","tuic_cc":"bbr"}`); got != CodeInboundAdded {
		t.Fatal(got)
	}
	if got := mutate("/api/apply", ""); got != CodeConfigApplied {
		t.Fatal(got)
	}
	original := load().Live[1]
	route := "/api/inbounds/" + original.ID + "/edit"
	srv.ops.PortIsAvailable = func(p int, _ []string) bool { return p != original.Port }
	for body, want := range map[string]string{
		`{"port":"24443"}`:     "port_in_use",
		`{"name":"Hysteria2"}`: "duplicate_node_name",
		`{"kind":"anytls"}`:    "invalid_protocol",
	} {
		if got := mutate(route, body); got != want {
			t.Errorf("%s yielded %s, want %s", body, got, want)
		}
	}
	if got := load(); len(config.ComputePending(got)) != 0 {
		t.Fatal("invalid edits changed the draft")
	}
	edit := `{"kind":"tuic","name":"Edited","port":"25555","tuic_cc":"cubic"}`
	if got := mutate(route, edit); got != CodeInboundEdited {
		t.Fatal(got)
	}
	st := load()
	n := st.Inbounds[1]
	if n.ID != original.ID || n.UUID != original.UUID || n.Password != original.Password || n.Created != original.Created ||
		n.CongestionControl != "cubic" || n.Port != original.Port || n.Name != "Edited" ||
		st.Live[1].Name != "Second" || len(config.ComputePending(st)) != 1 {
		t.Fatal("edit did not preserve identity or draft isolation")
	}
	if strings.Contains(subscription(), "Edited") {
		t.Fatal("draft leaked into subscription")
	}
	mutate("/api/discard", "")
	if load().Inbounds[1].Name != "Second" {
		t.Fatal("discard did not restore live data")
	}
	if mutate(route, edit) != CodeInboundEdited || mutate("/api/apply", "") != CodeConfigApplied {
		t.Fatal("could not apply edit")
	}
	if !strings.Contains(subscription(), "Edited") || load().Live[1].UUID != original.UUID {
		t.Fatal("live subscription or identity was not preserved")
	}
}

func TestManagedInboundCredentialEdit(t *testing.T) {
	srv, p, pw, _ := setupTestServer(t)
	cookie, csrf := loginTestUser(t, srv, pw)
	post := func(path, body string) string {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.AddCookie(cookie)
		req.Header.Set("X-CSRF-Token", csrf)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		var reply struct{ Code string }
		if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
		return reply.Code
	}
	before, err := config.LoadState(p)
	if err != nil {
		t.Fatal(err)
	}
	route := "/api/inbounds/" + before.Live[0].ID + "/edit"

	const chosen = "owner-chosen-secret-24"
	body := `{"name":"Hysteria2","port":"24443","credential":"` + chosen + `"}`
	if got := post(route, body); got != CodeInboundEdited {
		t.Fatalf("explicit edit: %s", got)
	}
	st, err := config.LoadState(p)
	if err != nil {
		t.Fatal(err)
	}
	if st.Inbounds[0].Password != chosen || st.Live[0].Password != before.Live[0].Password {
		t.Fatal("explicit credential was not stored in the draft only")
	}
	if got := post("/api/discard", ""); got != CodeDraftDiscarded {
		t.Fatalf("discard: %s", got)
	}

	if got := post(route, `{"credential":""}`); got != CodeInboundEdited {
		t.Fatalf("blank credential edit: %s", got)
	}
	st, err = config.LoadState(p)
	if err != nil {
		t.Fatal(err)
	}
	if st.Inbounds[0].Password == "" || st.Inbounds[0].Password == before.Live[0].Password {
		t.Fatal("blank credential did not generate a new secret")
	}
	if got := post(route, `{"credential":"   "}`); got != CodeInvalidCredential {
		t.Fatalf("whitespace credential: %s", got)
	}

	if got := post(route, `{"password":"visibly-editable","obfs":"salamander","obfs_password":"obfs-editable"}`); got != CodeInboundEdited {
		t.Fatalf("protocol-specific edit: %s", got)
	}
	st, err = config.LoadState(p)
	if err != nil {
		t.Fatal(err)
	}
	if st.Inbounds[0].Password != "visibly-editable" || st.Inbounds[0].Obfs != "salamander" || st.Inbounds[0].ObfsPassword != "obfs-editable" {
		t.Fatal("protocol-specific fields were not stored")
	}

	req := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	var state ClientState
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &state) != nil {
		t.Fatalf("state after edit: %d %s", rec.Code, rec.Body.String())
	}
	if len(state.Inbounds) == 0 || state.Inbounds[0].Password != "visibly-editable" ||
		state.Inbounds[0].Obfs != "salamander" || state.Inbounds[0].ObfsPassword != "obfs-editable" {
		t.Fatal("editable protocol fields are missing from the admin state")
	}
	if state.Inbounds[0].OutboundJSON != "" || state.Inbounds[0].ShareURI != "" {
		t.Fatal("pending draft exposed a copyable live configuration")
	}
	if got := post(route, `{"obfs":"unsupported"}`); got != CodeInvalidObfs {
		t.Fatalf("invalid obfs: %s", got)
	}

	const explicitUUID = "11111111-2222-4333-8444-555555555555"
	addBody := `{"kind":"tuic","name":"ExplicitTUIC","uuid":"` + explicitUUID + `","password":"explicit-password","tuic_cc":"cubic"}`
	if got := post("/api/inbounds", addBody); got != CodeInboundAdded {
		t.Fatalf("protocol-specific add: %s", got)
	}
	st, err = config.LoadState(p)
	if err != nil {
		t.Fatal(err)
	}
	added := st.Inbounds[len(st.Inbounds)-1]
	if added.Kind != config.ProtoTUIC || added.UUID != explicitUUID || added.Password != "explicit-password" || added.CongestionControl != "cubic" {
		t.Fatalf("explicit add settings were not stored: %+v", added)
	}
}

func TestV010VMessWSStateAndSubscription(t *testing.T) {
	srv, p, _, token := setupTestServer(t)
	st, err := config.LoadState(p)
	if err != nil {
		t.Fatal(err)
	}
	var legacy config.Inbound
	if err := json.Unmarshal([]byte(`{"id":"fedcba987654","kind":"vmess-ws","name":"OldWS","port":24444,"uuid":"11111111-2222-4333-8444-555555555555","ws_host":"vpn.example.com","ws_path":"/legacy"}`), &legacy); err != nil {
		t.Fatal(err)
	}
	st.Inbounds, st.Live = []config.Inbound{legacy}, []config.Inbound{legacy}
	if err := config.SaveState(p, st); err != nil {
		t.Fatal(err)
	}
	st, err = config.LoadState(p)
	if err != nil || len(st.Live) != 1 || st.Live[0].Kind != config.ProtoVMessWS {
		t.Fatalf("read v0.10 config: %v", err)
	}
	raw, err := config.CompileServerConfig(p, st.Settings, st.Live)
	if err != nil || !bytes.Contains(raw, []byte(`"type": "ws"`)) || !bytes.Contains(raw, []byte(`"/legacy"`)) {
		t.Fatalf("v0.10 server transport missing: %v", err)
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/sub/"+token+"/singbox.json", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "OldWS") ||
		!strings.Contains(rec.Body.String(), `"type": "ws"`) || !strings.Contains(rec.Body.String(), legacy.UUID) {
		t.Fatal("v0.10 subscription lost its old node or transport")
	}
	if !strings.HasPrefix(config.BuildShareURI(legacy, st.Settings), "vmess://") {
		t.Fatal("v0.10 share URI missing")
	}
	if _, err := config.BuildInbound(config.AddInboundInput{Kind: "vmess-ws"}, st, nil); err == nil {
		t.Fatal("legacy-only protocol offered for new nodes")
	}
}
