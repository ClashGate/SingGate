package panel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"strings"
	"testing"

	"github.com/ClashGate/SingGate/internal/config"
)

type failingBody struct{ err error }

func (b failingBody) Read([]byte) (int, error) { return 0, b.err }
func (failingBody) Close() error               { return nil }

func TestSourcePolicy(t *testing.T) {
	for _, addr := range []string{"127.0.0.1", "10.0.0.1", "172.16.0.1", "192.168.1.1", "169.254.10.1", "::ffff:127.0.0.1", "::1", "fe80::1", "fc00::1", "100.64.0.1", "::", "224.0.0.1", "64:ff9b::1"} {
		if config.IsPublicIP(netip.MustParseAddr(addr)) {
			t.Errorf("accepted %s", addr)
		}
	}
	for _, addr := range []string{"8.8.8.8", "::ffff:8.8.8.8", "1.1.1.1", "1.0.0.1", "9.9.9.9", "1.2.3.4", "168.63.129.16", "192.0.0.192", "192.31.196.1", "192.52.193.1", "192.175.48.1", "2001:1::1", "2001:1::2", "2001:3::1", "2001:4:112::1", "2001:4860:4860::8888"} {
		if !config.IsPublicIP(netip.MustParseAddr(addr)) {
			t.Errorf("public address rejected: %s", addr)
		}
	}
	for _, addr := range []string{"0.0.0.0", "255.255.255.255", "192.0.0.1", "240.0.0.1", "2001:db8::1"} {
		if config.IsPublicIP(netip.MustParseAddr(addr)) {
			t.Errorf("non-public address accepted: %s", addr)
		}
	}
	for _, u := range []string{"http://example.org", "https://127.0.0.1", "https://[::1]"} {
		if _, err := fetchSubscription(context.Background(), u); err == nil {
			t.Fatal("expected denied destination")
		}
	}
	r := httptest.NewRequest("GET", "https://example.org", nil)
	r.Header.Set("Referer", "https://example.org/sub")
	oldLookup := lookupSourceIPs
	lookupSourceIPs = func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("8.8.8.8")}, nil
	}
	t.Cleanup(func() { lookupSourceIPs = oldLookup })
	if err := allowRedirect(r, nil); err != nil || r.Header.Get("Referer") != "" {
		t.Fatalf("redirect policy: first=%v referer=%q", err, r.Header.Get("Referer"))
	}
	if err := allowRedirect(r, make([]*http.Request, 4)); err == nil {
		t.Fatal("excessive redirects accepted")
	}
	r.URL.Scheme = "http"
	if allowRedirect(r, nil) == nil {
		t.Fatal("downgrade allowed")
	}
	r = httptest.NewRequest("GET", "https://example.org", nil)
	r.Header.Set("Authorization", "Bearer subscription-secret")
	r.Header.Set("Referer", "https://provider.example/sub")
	if allowRedirect(r, nil) != nil || r.Header.Get("Authorization") != "" || r.Header.Get("Referer") != "" {
		t.Fatal("redirect retained sensitive headers")
	}
	r = httptest.NewRequest("GET", "https://127.0.0.1/private", nil)
	if allowRedirect(r, nil) == nil {
		t.Fatal("loopback redirect accepted")
	}
	lookupSourceIPs = func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
	}
	r = httptest.NewRequest("GET", "https://redirect.example.org", nil)
	if allowRedirect(r, nil) == nil {
		t.Fatal("private redirect target accepted")
	}
}

func TestSubscriptionDialsOnlyCheckedLiteral(t *testing.T) {
	oldLookup, oldDial := lookupSourceIPs, dialSourceAddress
	t.Cleanup(func() { lookupSourceIPs, dialSourceAddress = oldLookup, oldDial })
	lookupSourceIPs = func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("8.8.8.8")}, nil
	}
	dialSourceAddress = func(_ context.Context, network, address string) (net.Conn, error) {
		if network != "tcp" || address != "8.8.8.8:443" {
			t.Fatalf("dialed unchecked address %q over %q", address, network)
		}
		left, right := net.Pipe()
		_ = left.Close()
		_ = right.Close()
		return left, nil
	}
	if _, err := publicDial(context.Background(), "tcp", "provider.example:443"); err != nil {
		t.Fatal(err)
	}
	lookupSourceIPs = func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("8.8.8.8"), netip.MustParseAddr("127.0.0.1")}, nil
	}
	if _, err := publicDial(context.Background(), "tcp", "provider.example:443"); err == nil {
		t.Fatal("mixed public/private DNS answers accepted")
	}
	dialed := 0
	dialSourceAddress = func(context.Context, string, string) (net.Conn, error) {
		dialed++
		return nil, errors.New("injected dial failure")
	}
	lookupSourceIPs = func(context.Context, string) ([]netip.Addr, error) {
		t.Fatal("literal IP unexpectedly resolved through DNS")
		return nil, nil
	}
	if _, err := publicDial(context.Background(), "tcp", "8.8.8.8:443"); err == nil {
		t.Fatal("dial error was lost")
	}
	if dialed != 1 {
		t.Fatalf("literal public IP dial attempts = %d, want 1", dialed)
	}
	for _, address := range []string{"127.0.0.1:443", "169.254.169.254:443", "[::ffff:127.0.0.1]:443", "192.0.2.1:443"} {
		if _, err := publicDial(context.Background(), "tcp", address); err == nil {
			t.Errorf("unsafe literal address accepted: %s", address)
		}
	}
	if dialed != 1 {
		t.Fatalf("unsafe literal addresses reached dialer: attempts = %d", dialed)
	}
	lookupSourceIPs = func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("8.8.8.8"), netip.MustParseAddr("192.0.2.1")}, nil
	}
	if _, err := publicDial(context.Background(), "tcp", "provider.example:443"); err == nil || dialed != 1 {
		t.Fatal("mixed public and reserved answers reached the dialer")
	}
}

func TestSubscriptionRedirectUsesCheckedDial(t *testing.T) {
	oldLookup, oldDial := lookupSourceIPs, dialSourceAddress
	t.Cleanup(func() { lookupSourceIPs, dialSourceAddress = oldLookup, oldDial })
	answers := map[string][]netip.Addr{
		"source.example": {netip.MustParseAddr("8.8.8.8")},
		"next.example":   {netip.MustParseAddr("127.0.0.1")},
	}
	lookupSourceIPs = func(_ context.Context, host string) ([]netip.Addr, error) {
		return answers[host], nil
	}
	dials := []string{}
	dialSourceAddress = func(_ context.Context, _, address string) (net.Conn, error) {
		dials = append(dials, address)
		left, right := net.Pipe()
		go func() {
			defer right.Close()
			_, _ = io.WriteString(right, "HTTP/1.1 302 Found\r\nLocation: https://next.example/private\r\nContent-Length: 0\r\n\r\n")
		}()
		return left, nil
	}
	if _, err := fetchSubscription(context.Background(), "https://source.example/list"); err == nil {
		t.Fatal("private redirect target accepted")
	}
	if len(dials) != 1 || dials[0] != "8.8.8.8:443" {
		t.Fatalf("redirect dial chain = %v", dials)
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
	fetchErr := errors.New("upstream returned 500")
	s.fetchSource = func(context.Context, string) (string, error) { return "", fetchErr }
	s.sourceHTTP = &http.Client{}
	body := post(endpoint, `{"name":"provider","url":"`+fixture+`"}`, http.StatusBadGateway)
	if !strings.Contains(body, CodeSourceFetchFailed) || !strings.Contains(body, "500") {
		t.Fatalf("upstream error lost actionable detail: %s", body)
	}
	convertReq, _ := json.Marshal(map[string]string{"raw": node})
	post("/api/convert", string(convertReq), http.StatusOK)
	post("/api/convert", `{"raw":"invalid-node"}`, http.StatusBadRequest)
	s.sourceHTTP = nil
	s.fetchSource = func(context.Context, string) (string, error) { return "", fetchErr }
	body = post(endpoint, `{"name":"provider","url":"`+fixture+`"}`, http.StatusBadRequest)
	if !strings.Contains(body, CodeInvalidImport) {
		t.Fatalf("custom fetch hook compatibility changed: %s", body)
	}

	// Auto-naming when source name is omitted (manual -> node tag, remote -> URL hostname)
	manualNoName, _ := json.Marshal(map[string]string{"raw": `{"type":"socks","tag":"edge-auto","server":"example.org","server_port":1081}`})
	post(endpoint, string(manualNoName), http.StatusOK)
	sources := state().Sources
	if sources[len(sources)-1].Name != "edge-auto" {
		t.Fatalf("expected auto manual source name edge-auto, got %q", sources[len(sources)-1].Name)
	}
	s.fetchSource = func(context.Context, string) (string, error) {
		return `{"type":"socks","tag":"sub-auto","server":"example.org","server_port":1082}`, nil
	}
	post(endpoint, `{"url":"`+fixture+`"}`, http.StatusOK)
	sources = state().Sources
	if sources[len(sources)-1].Name != "provider.example.org" {
		t.Fatalf("expected auto remote source name provider.example.org, got %q", sources[len(sources)-1].Name)
	}
	s.fetchSource = func(context.Context, string) (string, error) {
		return `{"type":"socks","tag":"sub-auto-2","server":"example.org","server_port":1083}`, nil
	}
	post(endpoint, `{"url":"`+fixture+`"}`, http.StatusOK)
	sources = state().Sources
	if sources[len(sources)-1].Name != "provider.example.org (2)" {
		t.Fatalf("expected disambiguated remote source name provider.example.org (2), got %q", sources[len(sources)-1].Name)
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

func TestSubscriptionReadErrorIsReported(t *testing.T) {
	want := errors.New("connection reset")
	resp := &http.Response{StatusCode: http.StatusOK, ContentLength: -1, Body: failingBody{err: want}}
	if _, err := readSubscription(resp); !errors.Is(err, want) {
		t.Fatalf("read error = %v, want %v", err, want)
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

func TestOutboundConflictReasons(t *testing.T) {
	s, p, pw, _ := setupTestServer(t)
	c, csrf := loginTestUser(t, s, pw)
	raw := `{"type":"http","tag":"office","server":"example.org","server_port":8080}`
	s.fetchSource = func(context.Context, string) (string, error) { return raw, nil }
	if status, res := postJSON(t, s, c, csrf, "/api/outbounds", map[string]string{"url": "https://provider.example.org/list"}); status != 200 {
		t.Fatal(res["code"])
	}
	if status, res := postJSON(t, s, c, csrf, "/api/outbounds", map[string]string{"raw": raw}); status != 400 || res["code"] != CodeDuplicateNodeName {
		t.Errorf("duplicate tag: %v", res["code"])
	}
	if status, res := postJSON(t, s, c, csrf, "/api/routing", config.Routing{Final: "office"}); status != 200 {
		t.Fatal(res["code"])
	}
	st, err := config.LoadState(p)
	if err != nil {
		t.Fatal(err)
	}
	raw = strings.Replace(raw, "office", "branch", 1)
	for _, action := range []string{"delete", "refresh"} {
		status, res := postJSON(t, s, c, csrf, "/api/outbounds/"+st.Sources[0].ID+"/"+action, nil)
		if status != 400 || res["code"] != "outbound_routing_conflict" {
			t.Errorf("%s did not explain routing conflict: %v", action, res["code"])
		}
	}
	after, err := config.LoadState(p)
	if err != nil || len(after.Sources) != 1 || after.Sources[0].Nodes[0].Tag != "office" {
		t.Fatal("rejection changed the draft")
	}
}
