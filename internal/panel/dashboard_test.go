package panel

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/ClashGate/SingGate/internal/config"
)

const dashboardTestSecret = "dash-secret-123"

func configureTestDashboard(t *testing.T, paths config.Paths, port int, secret string) config.State {
	t.Helper()
	st, err := config.LoadState(paths)
	if err != nil {
		t.Fatal(err)
	}
	st.Settings.SingBoxAPIPort = port
	st.Settings.ClashAPISecret = secret
	if err := config.SaveState(paths, st); err != nil {
		t.Fatal(err)
	}
	raw, err := config.CompileRoutedServer(paths, st.Settings, st.Live, st.LiveSources, st.LiveRouting)
	if err != nil {
		t.Fatal(err)
	}
	if err := config.AtomicWrite(paths.ConfigJSON, raw, 0o640); err != nil {
		t.Fatal(err)
	}
	return st
}

func serverPort(t *testing.T, rawURL string) int {
	t.Helper()
	parsed, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	_, portText, err := net.SplitHostPort(parsed.Host)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatal(err)
	}
	return port
}

func TestDashboardURLPointsToAuthenticatedLauncher(t *testing.T) {
	raw := zashboardURL(config.Settings{
		Domain:         "vpn.example.com",
		PanelPort:      28443,
		SingBoxAPIPort: 29091,
		ClashAPISecret: dashboardTestSecret,
	})
	if raw != "https://vpn.example.com:28443/dashboard-launch" {
		t.Fatalf("unexpected dashboard launcher URL: %s", raw)
	}
	if strings.Contains(raw, dashboardTestSecret) || strings.Contains(raw, "?") {
		t.Fatalf("launcher URL leaked secret data: %s", raw)
	}

	raw = zashboardURL(config.Settings{
		Domain:         "2001:db8::1",
		PanelPort:      443,
		SingBoxAPIPort: 29091,
		ClashAPISecret: dashboardTestSecret,
	})
	if raw != "https://[2001:db8::1]/dashboard-launch" {
		t.Fatalf("unexpected IPv6 launcher URL: %s", raw)
	}

	for _, settings := range []config.Settings{
		{PanelPort: 28443, SingBoxAPIPort: 29091, ClashAPISecret: dashboardTestSecret},
		{Domain: "vpn.example.com", PanelPort: 28443, ClashAPISecret: dashboardTestSecret},
		{Domain: "vpn.example.com", PanelPort: 28443, SingBoxAPIPort: 29091},
	} {
		if got := zashboardURL(settings); got != "" {
			t.Fatalf("incomplete settings produced %q", got)
		}
	}
}

func TestDashboardLauncherRequiresAuthAndSeedsOfficialDashboard(t *testing.T) {
	srv, paths, pw, _ := setupTestServer(t)
	st := configureTestDashboard(t, paths, 29091, dashboardTestSecret)

	req := httptest.NewRequest(http.MethodGet, "https://vpn.example.com:28443/dashboard-launch", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated launcher status = %d", rec.Code)
	}

	cookie, _ := loginTestUser(t, srv, pw)
	req = httptest.NewRequest(http.MethodGet, "https://vpn.example.com:28443/dashboard-launch", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "sing-box-dashboard.servers") {
		t.Fatalf("unexpected launcher response: %d %q", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		`const apiUrl = window.location.origin + "/singbox-api";`,
		`const secret = "dash-secret-123";`,
		`window.location.replace("/dashboard/");`,
		"localStorage.setItem(storageKey",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("launcher body missing %q", want)
		}
	}
	if strings.Contains(body, dashboardTestSecret+"@") {
		t.Fatalf("launcher embedded secret in URL")
	}
	if rec.Header().Get("Cache-Control") != "no-store" ||
		rec.Header().Get("Content-Type") != "text/html; charset=utf-8" ||
		rec.Header().Get("X-Robots-Tag") != "noindex, nofollow" {
		t.Fatalf("unexpected launcher headers: %v", rec.Header())
	}
	csp := rec.Header().Get("Content-Security-Policy")
	for _, required := range []string{
		"script-src 'self' 'unsafe-inline'",
		"connect-src 'self' ws: wss:",
		"worker-src 'self' blob:",
		"frame-ancestors 'none'",
	} {
		if !strings.Contains(csp, required) {
			t.Fatalf("launcher CSP %q missing %q", csp, required)
		}
	}
	if got := zashboardURL(st.Settings); got != "https://vpn.example.com:28443/dashboard-launch" {
		t.Fatalf("unexpected launcher URL: %s", got)
	}
}

func TestGetStateBackfillsRuntimeAPIAndApplyEnablesDashboard(t *testing.T) {
	srv, paths, pw, _ := setupTestServer(t)
	old, err := config.LoadState(paths)
	if err != nil {
		t.Fatal(err)
	}
	oldConfig, err := config.CompileRoutedServer(paths, old.Settings, old.Live, old.LiveSources, old.LiveRouting)
	if err != nil {
		t.Fatal(err)
	}
	if err := config.AtomicWrite(paths.ConfigJSON, oldConfig, 0o640); err != nil {
		t.Fatal(err)
	}

	cookie, csrf := loginTestUser(t, srv, pw)
	getState := func() (int, string) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "https://vpn.example.com:28443/api/state", nil)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		var payload struct {
			ZbURL string `json:"zb_url"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &payload)
		return rec.Code, payload.ZbURL
	}
	if status, zbURL := getState(); status != http.StatusOK || zbURL != "" {
		t.Fatalf("old state exposed dashboard before core config update: status=%d zb_url=%q", status, zbURL)
	}

	st, err := config.LoadState(paths)
	if err != nil {
		t.Fatal(err)
	}
	if st.Settings.SingBoxAPIPort <= 0 || st.Settings.ClashAPISecret == "" {
		t.Fatalf("state did not persist runtime API settings: %+v", st.Settings)
	}
	if st.Settings.SingBoxAPIPort == st.Settings.PanelPort || st.Settings.SingBoxAPIPort == st.Settings.ClashAPIPort || st.Settings.SingBoxAPIPort == st.Live[0].Port {
		t.Fatalf("runtime API port collides with managed ports: %+v", st.Settings)
	}

	req := httptest.NewRequest(http.MethodPost, "https://vpn.example.com:28443/api/apply", nil)
	req.AddCookie(cookie)
	req.Header.Set("X-CSRF-Token", csrf)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("apply failed: %d %s", rec.Code, rec.Body.String())
	}
	if status, zbURL := getState(); status != http.StatusOK || zbURL != "https://vpn.example.com:28443/dashboard-launch" {
		t.Fatalf("dashboard not exposed after apply: status=%d zb_url=%q", status, zbURL)
	}
	rawConfig, err := config.LoadState(paths)
	if err != nil {
		t.Fatal(err)
	}
	if !dashboardServiceConfigured(paths, rawConfig.Settings) {
		t.Fatal("compiled live config does not contain the official API service")
	}
}

type capturedProxyRequest struct {
	method      string
	path        string
	rawQuery    string
	host        string
	contentType string
	auth        string
	grpcWeb     string
	upgrade     string
	wsProtocol  string
}

func TestDashboardAndSingBoxAPIProxy(t *testing.T) {
	srv, paths, pw, _ := setupTestServer(t)
	cookie, _ := loginTestUser(t, srv, pw)
	seen := make(chan capturedProxyRequest, 8)
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen <- capturedProxyRequest{
			method:      r.Method,
			path:        r.URL.Path,
			rawQuery:    r.URL.RawQuery,
			host:        r.Host,
			contentType: r.Header.Get("Content-Type"),
			auth:        r.Header.Get("Authorization"),
			grpcWeb:     r.Header.Get("X-Grpc-Web"),
			upgrade:     r.Header.Get("Upgrade"),
			wsProtocol:  r.Header.Get("Sec-WebSocket-Protocol"),
		}
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Upstream-Only")
		w.Header().Set("Access-Control-Expose-Headers", "X-Upstream")
		w.Header().Set("Content-Type", "application/grpc-web+proto")
		w.Header().Set("X-Backend", "ok")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("proxied"))
	}))
	defer backend.Close()
	port := serverPort(t, backend.URL)
	configureTestDashboard(t, paths, port, dashboardTestSecret)

	req := httptest.NewRequest(http.MethodGet, "https://vpn.example.com:28443/dashboard/assets/index.js?x=1", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized || len(seen) != 0 {
		t.Fatalf("unauthenticated dashboard proxy status = %d, upstream requests = %d", rec.Code, len(seen))
	}

	req = httptest.NewRequest(http.MethodGet, "https://vpn.example.com:28443/dashboard/assets/index.js?x=1", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "proxied" {
		t.Fatalf("unexpected dashboard proxy response: %d %q", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Header().Get("Content-Security-Policy"), "worker-src 'self' blob:") {
		t.Fatalf("dashboard proxy missing route CSP: %q", rec.Header().Get("Content-Security-Policy"))
	}
	if values := rec.Header().Values("Access-Control-Allow-Origin"); len(values) != 0 {
		t.Fatalf("dashboard proxy leaked upstream CORS header: %q", values)
	}
	got := <-seen
	if got.method != http.MethodGet || got.path != "/dashboard/assets/index.js" || got.rawQuery != "x=1" || got.host != strings.TrimPrefix(backend.URL, "http://") {
		t.Fatalf("unexpected dashboard upstream request: %+v", got)
	}

	req = httptest.NewRequest(http.MethodPost, "https://vpn.example.com:28443/singbox-api/daemon.StartedService/ServerInfo?probe=1", nil)
	req.Header.Set("Content-Type", "application/grpc-web+proto")
	req.Header.Set("Authorization", "Bearer dashboard-token")
	req.Header.Set("X-Grpc-Web", "1")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized || len(seen) != 0 {
		t.Fatalf("unauthenticated API proxy status = %d, upstream requests = %d", rec.Code, len(seen))
	}

	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "proxied" {
		t.Fatalf("unexpected gRPC-Web proxy response: %d %q", rec.Code, rec.Body.String())
	}
	if values := rec.Header().Values("Access-Control-Allow-Origin"); len(values) != 0 {
		t.Fatalf("gRPC-Web proxy leaked upstream CORS header: %q", values)
	}
	got = <-seen
	if got.method != http.MethodPost || got.path != "/daemon.StartedService/ServerInfo" || got.rawQuery != "probe=1" ||
		got.contentType != "application/grpc-web+proto" || got.auth != "Bearer dashboard-token" || got.grpcWeb != "1" {
		t.Fatalf("unexpected gRPC-Web upstream request: %+v", got)
	}

	req = httptest.NewRequest(http.MethodGet, "https://vpn.example.com:28443/dashboard", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized || len(seen) != 0 {
		t.Fatalf("unauthenticated dashboard redirect = %d", rec.Code)
	}

	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/dashboard/" {
		t.Fatalf("dashboard redirect = %d %q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestSingBoxAPIProxyWebSocketUpgrade(t *testing.T) {
	srv, paths, pw, _ := setupTestServer(t)
	cookie, _ := loginTestUser(t, srv, pw)
	seen := make(chan capturedProxyRequest, 1)
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen <- capturedProxyRequest{
			method:     r.Method,
			path:       r.URL.Path,
			upgrade:    r.Header.Get("Upgrade"),
			wsProtocol: r.Header.Get("Sec-WebSocket-Protocol"),
			auth:       r.Header.Get("Authorization"),
		}
		hijacker, ok := w.(http.Hijacker)
		if !ok {
			http.Error(w, "no hijacker", http.StatusInternalServerError)
			return
		}
		conn, rw, err := hijacker.Hijack()
		if err != nil {
			return
		}
		_, _ = fmt.Fprint(rw, "HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Protocol: grpc-websockets\r\nSec-WebSocket-Accept: s3pPLMBiTxaQ9kYGzzhZRbK+xOo=\r\n\r\n")
		_ = rw.Flush()
		_ = conn.Close()
	}))
	defer backend.Close()
	configureTestDashboard(t, paths, serverPort(t, backend.URL), dashboardTestSecret)

	panel := httptest.NewServer(srv)
	defer panel.Close()
	panelURL, err := url.Parse(panel.URL)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := net.Dial("tcp", panelURL.Host)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_, err = fmt.Fprintf(conn,
		"GET /singbox-api/daemon.StartedService/Stream HTTP/1.1\r\nHost: %s\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nSec-WebSocket-Protocol: grpc-websockets\r\nAuthorization: Bearer dashboard-token\r\nOrigin: %s://%s\r\n\r\n",
		panelURL.Host, panelURL.Scheme, panelURL.Host+"\r\nCookie: "+cookie.String())
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: http.MethodGet})
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusSwitchingProtocols || resp.Header.Get("Sec-WebSocket-Protocol") != "grpc-websockets" {
		t.Fatalf("unexpected WebSocket upgrade response: %d %v", resp.StatusCode, resp.Header)
	}
	got := <-seen
	if got.path != "/daemon.StartedService/Stream" || !strings.EqualFold(got.upgrade, "websocket") ||
		got.wsProtocol != "grpc-websockets" || got.auth != "Bearer dashboard-token" {
		t.Fatalf("unexpected WebSocket upstream request: %+v", got)
	}
}

func TestClashAPIProxyPathCORSAndUpgrade(t *testing.T) {
	srv, paths, pw, _ := setupTestServer(t)
	cookie, _ := loginTestUser(t, srv, pw)
	seen := make(chan *http.Request, 4)
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen <- r.Clone(r.Context())
		if r.Header.Get("Upgrade") == "websocket" {
			http.Error(w, "upgrade would continue", http.StatusUpgradeRequired)
			return
		}
		w.Header().Add("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Upstream-Only")
		w.Header().Set("Access-Control-Expose-Headers", "X-Backend")
		w.Header().Set("X-Backend", "ok")
		_, _ = w.Write([]byte("proxied"))
	}))
	defer backend.Close()
	st, err := config.LoadState(paths)
	if err != nil {
		t.Fatal(err)
	}
	st.Settings.ClashAPIPort = serverPort(t, backend.URL)
	st.Settings.ClashAPISecret = dashboardTestSecret
	if err := config.SaveState(paths, st); err != nil {
		t.Fatal(err)
	}
	allowedOrigin := config.PanelBaseURL(st.Settings)
	if allowedOrigin != "https://vpn.example.com:28443" {
		t.Fatalf("unexpected canonical origin: %q", allowedOrigin)
	}

	req := httptest.NewRequest(http.MethodOptions, "https://vpn.example.com:28443/clash-api/version", nil)
	req.AddCookie(cookie)
	req.Header.Set("Origin", allowedOrigin)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent || len(rec.Header().Values("Access-Control-Allow-Origin")) != 1 ||
		rec.Header().Get("Access-Control-Allow-Origin") != allowedOrigin ||
		!strings.Contains(rec.Header().Get("Access-Control-Allow-Headers"), "Authorization") {
		t.Fatalf("unexpected preflight: %d %v", rec.Code, rec.Header())
	}

	req = httptest.NewRequest(http.MethodGet, "https://vpn.example.com:28443/clash-api/version?probe=1", nil)
	req.AddCookie(cookie)
	req.Header.Set("Origin", allowedOrigin)
	req.Header.Set("Authorization", "Bearer upstream-secret")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "proxied" ||
		len(rec.Header().Values("Access-Control-Allow-Origin")) != 1 ||
		rec.Header().Get("Access-Control-Allow-Origin") != allowedOrigin ||
		rec.Header().Get("Access-Control-Allow-Headers") != "Authorization, Content-Type" ||
		rec.Header().Get("Access-Control-Expose-Headers") != "" || rec.Header().Get("X-Backend") != "ok" {
		t.Fatalf("unexpected proxy response: %d %q %v", rec.Code, rec.Body.String(), rec.Header())
	}
	got := <-seen
	if got.URL.Path != "/version" || got.URL.RawQuery != "probe=1" || got.Header.Get("Authorization") != "Bearer upstream-secret" {
		t.Fatalf("unexpected upstream request: %s %s %q", got.URL.Path, got.URL.RawQuery, got.Header.Get("Authorization"))
	}

	req = httptest.NewRequest(http.MethodGet, "https://vpn.example.com:28443/clash-api/version", nil)
	req.AddCookie(cookie)
	req.Header.Set("Origin", "https://untrusted.example")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "proxied" {
		t.Fatalf("unexpected untrusted-origin response: %d %q", rec.Code, rec.Body.String())
	}
	if values := rec.Header().Values("Access-Control-Allow-Origin"); len(values) != 0 {
		t.Fatalf("untrusted origin received CORS header %q", values)
	}
	_ = <-seen

	req = httptest.NewRequest(http.MethodGet, "https://vpn.example.com:28443/clash-api/traffic?token=upstream-secret", nil)
	req.AddCookie(cookie)
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	got = <-seen
	if !strings.EqualFold(got.Header.Get("Connection"), "Upgrade") || got.Header.Get("Upgrade") != "websocket" || got.URL.Path != "/traffic" {
		t.Fatalf("websocket upgrade was not forwarded: %s %q", got.URL.Path, got.Header)
	}
}

func TestClashAPIProxyRequiresAuthentication(t *testing.T) {
	srv, paths, _, _ := setupTestServer(t)
	seen := make(chan struct{}, 1)
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { seen <- struct{}{} }))
	defer backend.Close()
	st, err := config.LoadState(paths)
	if err != nil {
		t.Fatal(err)
	}
	st.Settings.ClashAPIPort = serverPort(t, backend.URL)
	if err := config.SaveState(paths, st); err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{http.MethodGet, http.MethodOptions} {
		req := httptest.NewRequest(method, "https://vpn.example.com:28443/clash-api/version", nil)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized || len(seen) != 0 {
			t.Fatalf("anonymous %s: status %d, upstream calls %d", method, rec.Code, len(seen))
		}
	}
}
