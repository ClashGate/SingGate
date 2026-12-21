package panel

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
)

type testBridgeRemote struct{}

func (testBridgeRemote) RoundTrip(r *http.Request) (*http.Response, error) {
	code := 200
	obj := bridgeReply{Product: "clashgate", Version: "1.66", Members: []string{"https://next.example.org"},
		Nodes: []bridgeNode{{Name: "remote", Kind: "hysteria2", Server: "peer.example.org", Port: 24444, SNI: "peer.example.org", Password: "fixture-remote-key"},
			{Name: "unsupported", Kind: "vless-reality"}}}
	if r.URL.Path == "/api/bridge/v1/sso" {
		obj.Token = strings.Repeat("b", 64)
	}
	if r.Header.Get("X-Bridge-Origin") != "https://vpn.example.com:28443" || r.Header.Get("X-Bridge-Product") != "singgate" ||
		r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) {
		code = 403
	}
	b, _ := json.Marshal(obj)
	return &http.Response{StatusCode: code, Body: io.NopCloser(bytes.NewReader(b)), Header: make(http.Header)}, nil
}
func TestBridgePairSSOAndSubscription(t *testing.T) {
	s, p, pw, sub := setupTestServer(t)
	s.httpsMode = true
	s.cluster.transport = testBridgeRemote{}
	c, csrf := loginTestUser(t, s, pw)
	peer := "https://peer.example.org"
	key := strings.Repeat("a", 64)
	manage := func(action string, cookie *http.Cookie, token string) (int, map[string]any) {
		t.Helper()
		raw, _ := json.Marshal(map[string]string{"action": action, "origin": peer, "key": key, "name": "remote"})
		r := httptest.NewRequest("POST", "https://vpn.example.com:28443/api/bridge/manage", bytes.NewReader(raw))
		r.AddCookie(cookie)
		r.Header.Set("X-CSRF-Token", token)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		var result map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &result)
		if bytes.Contains(w.Body.Bytes(), []byte("fixture-remote-key")) || bytes.Contains(w.Body.Bytes(), []byte(key)) {
			t.Fatal("management response reveals credentials")
		}
		return w.Code, result
	}
	if code, _ := manage("save", c, csrf); code != 200 {
		t.Fatalf("save: %d", code)
	}
	raw, e := s.readBridge()
	if e != nil || len(raw) != 1 || raw[0].Origin != peer {
		t.Fatal("link not saved")
	}
	wire := func(action, auth string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "https://vpn.example.com:28443/api/bridge/v1/"+action, nil)
		r.Header.Set("Authorization", "Bearer "+auth)
		r.Header.Set("X-Bridge-Origin", peer)
		r.Header.Set("X-Bridge-Product", "clashgate")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	if wire("snapshot", strings.Repeat("f", 64)).Code != 403 || wire("sync-config", key).Code != 403 {
		t.Fatal("out-of-scope request accepted")
	}
	var snap bridgeReply
	inventory := wire("snapshot", key)
	if inventory.Code != 200 || json.Unmarshal(inventory.Body.Bytes(), &snap) != nil || snap.Product != "singgate" || len(snap.Nodes) != 1 || snap.Nodes[0].Password == "" {
		t.Fatal("authenticated snapshot did not export applied nodes")
	}
	if code, obj := manage("read", c, csrf); code != 200 || len(obj["nodes"].([]any)) != 2 || len(obj["members"].([]any)) != 1 {
		t.Fatal("missing peer view")
	}
	if code, obj := manage("open", c, csrf); code != 200 || obj["url"] != peer+"/bridge/v1/login?token="+strings.Repeat("b", 64) {
		t.Fatal("outgoing SSO failed")
	}
	if code, _ := manage("import", c, csrf); code != 200 {
		t.Fatalf("import: %d", code)
	}
	subView := func() string {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest("GET", "/sub/"+sub+"/singbox.json", nil))
		return w.Body.String()
	}
	if !strings.Contains(subView(), "fixture-remote-key") {
		t.Fatal("import missing in subscription")
	}
	var ticket bridgeReply
	json.Unmarshal(wire("sso", key).Body.Bytes(), &ticket)
	login := func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest("GET", "https://vpn.example.com:28443/bridge/v1/login?token="+ticket.Token, nil))
		return w
	}
	r := login()
	if r.Header().Get("Location") != "/" || len(r.Result().Cookies()) != 1 || login().Header().Get("Location") != "/login" {
		t.Fatal("ticket was not single-use")
	}
	sessionCookie := r.Result().Cookies()[0]
	peerSession, _, ok := s.sessions.Get(sessionCookie.Value, time.Now())
	if !ok || peerSession.PeerOrigin != bridgeSource(peer) {
		t.Fatal("bad peer session")
	}
	if code, _ := manage("remove", sessionCookie, peerSession.CSRF); code != 400 {
		t.Fatal("peer linked or unlinked another peer")
	}
	if code, _ := manage("remove", c, csrf); code != 200 {
		t.Fatalf("disconnect: %d", code)
	}
	if strings.Contains(subView(), "fixture-remote-key") {
		t.Fatal("node survived revocation")
	}
	if _, _, ok = s.sessions.Get(sessionCookie.Value, time.Now()); ok {
		t.Fatal("session survived revocation")
	}
	if st, _ := config.LoadState(p); len(st.ImportedNodes) != 0 {
		t.Fatal("orphan import")
	}
}

func TestBridgeOpensOnlyNativeMembers(t *testing.T) {
	anchor, _, _, _ := setupTestServer(t)
	target, _, _, _ := setupTestServer(t)
	anchor.httpsMode, target.httpsMode = true, true
	const p = "https://requester.example.org"
	const a = "https://anchor.example.org"
	const b = "https://other.example.org"
	key := strings.Repeat("a", 64)
	out, in := strings.Repeat("b", 64), strings.Repeat("c", 64)
	anchor.cluster.transport = localPeers{"other.example.org": target}
	if err := anchor.savePeersLocked([]peerRecord{{Origin: b, IncomingHash: digestKey(in), Outgoing: out}}); err != nil {
		t.Fatal(err)
	}
	if err := target.savePeersLocked([]peerRecord{{Origin: a, IncomingHash: digestKey(out), Outgoing: in}}); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal([]bridgeLink{{Origin: p, Key: key}})
	if err := config.AtomicWrite(anchor.bridgePath(), raw, 0600); err != nil {
		t.Fatal(err)
	}
	request := func(action, member string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", a+"/api/bridge/v1/"+action, nil)
		r.Header.Set("Authorization", "Bearer "+key)
		r.Header.Set("X-Bridge-Origin", p)
		r.Header.Set("X-Bridge-Product", "clashgate")
		r.Header.Set("X-Bridge-Member", member)
		w := httptest.NewRecorder()
		anchor.ServeHTTP(w, r)
		return w
	}
	var view bridgeReply
	w := request("members", "")
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &view) != nil || len(view.Members) != 1 || view.Members[0] != b || len(view.Nodes) != 0 {
		t.Fatal("directory should expose the native member and no node data")
	}
	if request("member-sso", "https://not-enrolled.example.org").Code != 403 || request("sync-config", b).Code != 403 {
		t.Fatal("request escaped native membership or login scope")
	}
	w = request("member-sso", b)
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &view) != nil || !isMemberLogin(view.URL, b) {
		t.Fatalf("native member open: %d", w.Code)
	}
	for _, want := range []string{"/", "/login"} {
		w := httptest.NewRecorder()
		target.ServeHTTP(w, httptest.NewRequest("GET", view.URL, nil))
		if w.Header().Get("Location") != want {
			t.Fatalf("ticket returned %s, expected %s", w.Header().Get("Location"), want)
		}
	}
	if err := anchor.savePeersLocked(nil); err != nil {
		t.Fatal(err)
	}
	if request("member-sso", b).Code != 403 {
		t.Fatal("removed member still opens")
	}
}
