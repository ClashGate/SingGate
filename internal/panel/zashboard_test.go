package panel

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/ClashGate/SingGate/internal/config"
)

func TestZashboardURLUsesOfficialSetupFields(t *testing.T) {
	raw := zashboardURL(config.Settings{
		Domain:         "vpn.example.com",
		PanelPort:      28443,
		ClashAPIPort:   19090,
		ClashAPISecret: "fixture-secret",
	})
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Scheme != "https" || parsed.Host != "board.zash.run.place" || !strings.HasPrefix(parsed.Fragment, "/setup?") {
		t.Fatalf("unexpected Zashboard URL: %s", raw)
	}
	query, err := url.ParseQuery(strings.TrimPrefix(parsed.Fragment, "/setup?"))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"protocol":           "https",
		"hostname":           "vpn.example.com",
		"port":               "28443",
		"secondaryPath":      "/clash-api",
		"secret":             "fixture-secret",
		"type":               "clash",
		"label":              "SingGate",
		"disableUpgradeCore": "1",
		"disableTunMode":     "1",
	}
	for key, value := range want {
		if got := query.Get(key); got != value {
			t.Fatalf("%s = %q, want %q in %s", key, got, value, raw)
		}
	}
	if query.Has("path") || query.Has("http") {
		t.Fatalf("legacy setup fields remain in %s", raw)
	}
}

func TestClashAPIProxyPathCORSAndUpgrade(t *testing.T) {
	srv, paths, _, _ := setupTestServer(t)
	seen := make(chan *http.Request, 2)
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen <- r.Clone(r.Context())
		if r.Header.Get("Upgrade") == "websocket" {
			http.Error(w, "upgrade would continue", http.StatusUpgradeRequired)
			return
		}
		w.Header().Set("X-Backend", "ok")
		_, _ = w.Write([]byte("proxied"))
	}))
	defer backend.Close()
	target, err := url.Parse(backend.URL)
	if err != nil {
		t.Fatal(err)
	}
	var port int
	for _, char := range target.Port() {
		port = port*10 + int(char-'0')
	}
	st, err := config.LoadState(paths)
	if err != nil {
		t.Fatal(err)
	}
	st.Settings.ClashAPIPort = port
	st.Settings.ClashAPISecret = "fixture-secret"
	if err := config.SaveState(paths, st); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodOptions, "https://panel.example/clash-api/version", nil)
	req.Header.Set("Origin", zashboardOrigin)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent || rec.Header().Get("Access-Control-Allow-Origin") != zashboardOrigin ||
		!strings.Contains(rec.Header().Get("Access-Control-Allow-Headers"), "Authorization") {
		t.Fatalf("unexpected preflight: %d %v", rec.Code, rec.Header())
	}

	req = httptest.NewRequest(http.MethodGet, "https://panel.example/clash-api/version?probe=1", nil)
	req.Header.Set("Origin", zashboardOrigin)
	req.Header.Set("Authorization", "Bearer upstream-secret")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "proxied" || rec.Header().Get("Access-Control-Allow-Origin") != zashboardOrigin {
		t.Fatalf("unexpected proxy response: %d %q %v", rec.Code, rec.Body.String(), rec.Header())
	}
	got := <-seen
	if got.URL.Path != "/version" || got.URL.RawQuery != "probe=1" || got.Header.Get("Authorization") != "Bearer upstream-secret" {
		t.Fatalf("unexpected upstream request: %s %s %q", got.URL.Path, got.URL.RawQuery, got.Header.Get("Authorization"))
	}

	req = httptest.NewRequest(http.MethodGet, "https://panel.example/clash-api/traffic?token=upstream-secret", nil)
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	got = <-seen
	if !strings.EqualFold(got.Header.Get("Connection"), "Upgrade") || got.Header.Get("Upgrade") != "websocket" || got.URL.Path != "/traffic" {
		t.Fatalf("websocket upgrade was not forwarded: %s %q", got.URL.Path, got.Header)
	}
}
