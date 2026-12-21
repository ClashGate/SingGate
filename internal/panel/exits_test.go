package panel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"strings"
	"testing"

	"github.com/ClashGate/SingGate/internal/config"
)

func TestSourcePolicy(t *testing.T) {
	for _, addr := range []string{"127.0.0.1", "10.0.0.1", "172.16.0.1", "192.168.1.1", "169.254.10.1", "::ffff:127.0.0.1", "::1", "fe80::1", "fc00::1", "100.64.0.1", "::", "224.0.0.1", "64:ff9b::1"} {
		if publicIP(netip.MustParseAddr(addr)) {
			t.Errorf("accepted %s", addr)
		}
	}
	if !publicIP(netip.MustParseAddr("8.8.8.8")) {
		t.Fatal("public IPv4 rejected")
	}
	for _, u := range []string{"http://example.org", "https://127.0.0.1", "https://[::1]"} {
		if _, err := fetchSubscription(context.Background(), u); err == nil {
			t.Fatal("expected denied destination")
		}
	}
	r := httptest.NewRequest("GET", "https://example.org", nil)
	r.Header.Set("Referer", "https://example.org/sub")
	if allowRedirect(r, nil) != nil || r.Header.Get("Referer") != "" || allowRedirect(r, make([]*http.Request, 4)) == nil {
		t.Fatal("redirect policy")
	}
	r.URL.Scheme = "http"
	if allowRedirect(r, nil) == nil {
		t.Fatal("downgrade allowed")
	}
}

func TestOutboundLifecycle(t *testing.T) {
	s, p, pw, token := setupTestServer(t)
	c, csrf := loginTestUser(t, s, pw)
	const node = `{"type":"socks","tag":"office","server":"example.org","server_port":1080}`
	const endpoint = "/api/outbounds"
	const fixture = "https://provider.example.org/list"
	input, _ := json.Marshal(map[string]string{"name": "manual", "raw": node})
	for _, path := range []string{endpoint, "/api/convert", endpoint + "/x/delete", endpoint + "/x/refresh"} {
		for _, code := range []int{401, 403} {
			r := httptest.NewRequest("POST", path, nil)
			if code == 403 {
				r.AddCookie(c)
			}
			w := httptest.NewRecorder()
			s.ServeHTTP(w, r)
			if w.Code != code {
				t.Fatalf("%s: %d", path, w.Code)
			}
		}
	}
	post := func(path, body string, want int) string {
		t.Helper()
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		r.AddCookie(c)
		r.Header.Set("X-CSRF-Token", csrf)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != want || strings.Contains(w.Body.String(), fixture) {
			t.Fatalf("unexpected result for %s (%d)", path, w.Code)
		}
		return w.Body.String()
	}
	state := func() config.State {
		st, e := config.LoadState(p)
		if e != nil {
			t.Fatal(e)
		}
		return st
	}
	if !strings.Contains(post("/api/convert", string(input), 200), "office") || len(state().Sources) != 0 {
		t.Fatal("conversion mutated state or missing output")
	}
	post(endpoint, string(input), 200)
	post(endpoint, string(input), 400)
	if len(state().LiveSources) != 0 || len(config.ComputePending(state())) != 1 {
		t.Fatal("draft isolation")
	}
	post("/api/discard", "{}", 200)
	if len(state().Sources) != 0 {
		t.Fatal("discard failed")
	}
	content := node
	s.fetchSource = func(_ context.Context, u string) (string, error) {
		if u != fixture {
			t.Fatal("unexpected source")
		}
		return content, nil
	}
	post(endpoint, `{"name":"provider","url":"`+fixture+`"}`, 200)
	path := endpoint + "/" + state().Sources[0].ID
	post("/api/apply", "{}", 200)
	before, e := os.ReadFile(p.ConfigJSON)
	if e != nil || !bytes.Contains(before, []byte("office")) || bytes.Contains(before, []byte(fixture)) || len(state().LiveSources) != 1 {
		t.Fatal("compiled config")
	}
	r := httptest.NewRequest("GET", "/sub/"+token+"/singbox.json", nil)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 200 || strings.Contains(w.Body.String(), "office") {
		t.Fatal("client subscription isolation")
	}
	content = "invalid"
	post(path+"/refresh", "{}", 400)
	if len(config.ComputePending(state())) != 0 {
		t.Fatal("failed refresh changed state")
	}
	content = strings.Replace(node, "office", "branch", 1)
	post(path+"/refresh", "{}", 200)
	if state().LiveSources[0].Nodes[0].Tag != "office" || state().Sources[0].Nodes[0].Tag != "branch" {
		t.Fatal("refresh isolation")
	}
	reload := s.ops.ReloadCore
	s.ops.ReloadCore = func(config.Paths, []int) (string, error) { return "", errors.New("test reload failure") }
	post("/api/apply", "{}", 400)
	after, _ := os.ReadFile(p.ConfigJSON)
	if !bytes.Equal(before, after) || state().LiveSources[0].Nodes[0].Tag != "office" {
		t.Fatal("rollback failed")
	}
	s.ops.ReloadCore = reload
	post("/api/apply", "{}", 200)
	post(path+"/delete", "{}", 200)
	if len(state().Sources) != 0 || len(state().LiveSources) != 1 {
		t.Fatal("delete isolation")
	}
	post("/api/discard", "{}", 200)
	if state().Sources[0].Nodes[0].Tag != "branch" {
		t.Fatal("discard deletion")
	}
}

func TestSubscriptionBounds(t *testing.T) {
	for _, size := range []int{config.MaxImport, config.MaxImport + 1} {
		resp := &http.Response{StatusCode: 200, ContentLength: -1, Body: io.NopCloser(strings.NewReader(strings.Repeat("a", size)))}
		data, err := readSubscription(resp)
		if size == config.MaxImport && (len(data) != size || err != nil) || size > config.MaxImport && err == nil {
			t.Fatal("incorrect streamed response limit")
		}
	}
}

func TestSourceViewsExposeShareLinks(t *testing.T) {
	nodes, err := config.ParseExits("vless://11111111-2222-3333-4444-555555555555@example.org:443?security=tls&sni=edge.example.org#edge")
	if err != nil {
		t.Fatal(err)
	}
	views := sourceViews([]config.Source{{ID: "source", Name: "manual", Nodes: nodes}})
	if len(views) != 1 || len(views[0].Nodes) != 1 || views[0].Nodes[0].Endpoint != "example.org:443" ||
		!strings.HasPrefix(views[0].Nodes[0].ShareURI, "vless://") {
		t.Fatalf("source view did not expose exportable node data: %+v", views)
	}
}
