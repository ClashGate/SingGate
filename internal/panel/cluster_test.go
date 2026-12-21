package panel

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
	"github.com/ClashGate/SingGate/internal/version"
)

type localPeers map[string]*Server

func (peers localPeers) RoundTrip(req *http.Request) (*http.Response, error) {
	s := peers[req.URL.Host]
	if s == nil || req.URL.Scheme != "https" || req.URL.RawQuery != "" || req.URL.User != nil {
		return nil, errPeer
	}
	req.TLS = &tls.ConnectionState{}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	return w.Result(), nil
}

type clusterReply struct {
	Cluster    clusterView
	Invitation string
}

func findMember(v clusterView, origin string) *memberView {
	for i := range v.Members {
		if v.Members[i].Origin == origin {
			return &v.Members[i]
		}
	}
	return nil
}

func TestPeerPairing(t *testing.T) {
	peers := localPeers{}
	panel := func(host string) (*Server, func(string, string, string, int) clusterReply) {
		s, p, pw, _ := setupTestServer(t)
		st, _ := config.LoadState(p)
		st.Settings.Domain = host
		st.Settings.PanelPort = 443
		if config.SaveState(p, st) != nil {
			t.Fatal("fixture")
		}
		s.httpsMode = true
		s.cluster.transport = peers
		peers[host] = s
		c, csrf := loginTestUser(t, s, pw)
		return s, func(action, origin, code string, want int) clusterReply {
			t.Helper()
			b, _ := json.Marshal(map[string]string{"action": action, "origin": origin, "invitation": code})
			r := httptest.NewRequest("POST", "https://"+host+"/api/cluster", bytes.NewReader(b))
			if want != 401 {
				r.AddCookie(c)
			}
			if want != 403 {
				r.Header.Set("X-CSRF-Token", csrf)
			}
			w := httptest.NewRecorder()
			s.ServeHTTP(w, r)
			if w.Code != want || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("%s %d", action, w.Code)
			}
			var res clusterReply
			if json.Unmarshal(w.Body.Bytes(), &res) != nil || action != "invite" && res.Invitation != "" {
				t.Fatal("invalid response")
			}
			return res
		}
	}
	a, callA := panel("a.example.org")
	b, callB := panel("b.example.org")
	const originA = "https://a.example.org"
	const originB = "https://b.example.org"
	callA("invite", originB, "", 401)
	callA("invite", originB, "", 403)
	callA("invite", originA, "", 400)
	code := callA("invite", originB, "", 200).Invitation
	a.cluster.pending.expires = time.Now().Add(-time.Minute)
	callB("join", originA, code, 400)
	code = callA("invite", originB, "", 200).Invitation
	callB("join", originA, code, 200)
	if _, e := a.peerAction(context.Background(), "redeem", code, config.TokenHex(32)); e == nil {
		t.Fatal("reused invitation")
	}
	for _, s := range []*Server{a, b} {
		fi, e := os.Stat(s.peerPath())
		if e != nil || fi.Mode().Perm() != 0600 {
			t.Fatal("peer permissions")
		}
		state, _ := os.ReadFile(s.paths.StateJSON)
		members, _ := s.peersLocked()
		if len(members) != 1 || !members[0].ShareInventory || bytes.Contains(state, []byte(members[0].Outgoing)) {
			t.Fatal("peer isolation")
		}
	}
	if m := findMember(callA("check", originB, "", 200).Cluster, originB); m == nil || m.Status != "online" || m.Version != version.Version || m.Last == 0 {
		t.Fatal("health")
	}
	callB("check", originA, "", 200)
	bMembers, _ := b.peersLocked()
	p := bMembers[0]
	callA("grant-inventory", originB, "", 401)
	callA("grant-inventory", originB, "", 403)
	callA("grant-inventory", originA, "", 400)
	if m := findMember(callB("inventory", originA, "", 200).Cluster, originA); m == nil || m.Inventory != "ok" {
		t.Fatal("new pair must share A->B")
	}
	if m := findMember(callA("inventory", originB, "", 200).Cluster, originB); m == nil || m.Inventory != "ok" {
		t.Fatal("new pair must share B->A")
	}
	callA("revoke-inventory", originB, "", 200)
	if m := findMember(callB("inventory", originA, "", 200).Cluster, originA); m == nil || m.Nodes != nil || m.Inventory == "ok" {
		t.Fatal("revocation did not persist")
	}
	st, _ := config.LoadState(a.paths)
	st.Inbounds[0].Name = "draft"
	if config.SaveState(a.paths, st) != nil {
		t.Fatal("fixture")
	}
	if m := findMember(callA("grant-inventory", originB, "", 200).Cluster, originB); m == nil || !m.Sharing {
		t.Fatal("grant not saved")
	}
	if _, e := a.peerAction(context.Background(), "inventory", p.Outgoing, ""); e == nil {
		t.Fatal("health token read inventory")
	}
	scoped := inventoryToken(digestKey(p.Outgoing), p.IncomingHash)
	if _, e := a.peerAction(context.Background(), "health", scoped, ""); e == nil {
		t.Fatal("inventory token escalated")
	}
	m := findMember(callB("inventory", originA, "", 200).Cluster, originA)
	if m == nil || !m.Sharing || m.Inventory != "ok" || m.Nodes == nil || len(*m.Nodes) != 1 || (*m.Nodes)[0] != (nodeSummary{st.Live[0].Name, st.Live[0].Kind, "listening"}) {
		t.Fatal("wrong live inventory")
	}
	encoded, _ := json.Marshal(*m.Nodes)
	var fields []map[string]any
	if json.Unmarshal(encoded, &fields) != nil || len(fields[0]) != 3 || bytes.Contains(encoded, []byte(st.Live[0].Password)) {
		t.Fatal("unexpected fields")
	}
	callA("revoke-inventory", originB, "", 200)
	if _, e := a.peerAction(context.Background(), "inventory", scoped, ""); e == nil {
		t.Fatal("scope remained active")
	}
	callA("grant-inventory", originB, "", 200)
	r := httptest.NewRequest("POST", originA+"/api/cluster", strings.NewReader("{}"))
	r.Header.Set("Authorization", "Bearer "+p.Outgoing)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	if w.Code != 401 {
		t.Fatal("peer allowed admin operation")
	}
	delete(peers, "b.example.org")
	if m := findMember(callA("inventory", originB, "", 200).Cluster, originB); m == nil || m.Inventory != "unreachable" {
		t.Fatal("offline inventory")
	}

	if m := findMember(callA("check", originB, "", 200).Cluster, originB); m == nil || m.Status != "unreachable" || m.Last == 0 {
		t.Fatal("offline history")
	}
	callA("leave", originB, "", 200)
	if _, e := a.peerAction(context.Background(), "inventory", scoped, ""); e == nil {
		t.Fatal("removed peer read inventory")
	}
	if _, e := a.peerAction(context.Background(), "health", p.Outgoing, ""); e == nil {
		t.Fatal("revoked access")
	}
	callB("remove", originA, "", 200)
	peers["b.example.org"] = b
	code = callA("invite", originB, "", 200).Invitation
	callB("join", originA, code, 200)
	callB("leave", originA, "", 200)
	if v := callA("status", "", "", 200).Cluster; len(v.Members) != 0 || v.Pending != nil {
		t.Fatal("online unlink failed")
	}
}

func TestMultiMemberCluster(t *testing.T) {
	peers := localPeers{}
	panel := func(host string) (*Server, func(string, string, string, int) clusterReply) {
		s, p, pw, _ := setupTestServer(t)
		st, _ := config.LoadState(p)
		st.Settings.Domain = host
		st.Settings.PanelPort = 443
		if config.SaveState(p, st) != nil {
			t.Fatal("fixture")
		}
		s.httpsMode = true
		s.cluster.transport = peers
		peers[host] = s
		c, csrf := loginTestUser(t, s, pw)
		return s, func(action, origin, code string, want int) clusterReply {
			t.Helper()
			b, _ := json.Marshal(map[string]string{"action": action, "origin": origin, "invitation": code})
			r := httptest.NewRequest("POST", "https://"+host+"/api/cluster", bytes.NewReader(b))
			r.AddCookie(c)
			r.Header.Set("X-CSRF-Token", csrf)
			w := httptest.NewRecorder()
			s.ServeHTTP(w, r)
			if w.Code != want {
				t.Fatalf("%s %s: got %d want %d", host, action, w.Code, want)
			}
			var res clusterReply
			if json.Unmarshal(w.Body.Bytes(), &res) != nil {
				t.Fatal("invalid response")
			}
			return res
		}
	}
	a, callA := panel("a.example.org")
	_, callB := panel("b.example.org")
	_, callC := panel("c.example.org")
	const originA = "https://a.example.org"
	const originB = "https://b.example.org"
	const originC = "https://c.example.org"

	// Pair A with B, then A with C.
	codeAB := callA("invite", originB, "", 200).Invitation
	callB("join", originA, codeAB, 200)
	// Duplicate invite to already-paired B must fail.
	callA("invite", originB, "", 400)

	codeAC := callA("invite", originC, "", 200).Invitation
	callC("join", originA, codeAC, 200)

	statusA := callA("status", "", "", 200).Cluster
	if len(statusA.Members) != 2 || findMember(statusA, originB) == nil || findMember(statusA, originC) == nil {
		t.Fatalf("expected 2 members on A, got %+v", statusA.Members)
	}
	// Ambiguous empty origin with >1 member must fail.
	callA("check", "", "", 400)
	callA("remove", "", "", 400)

	// Per-member health checks.
	if m := findMember(callA("check", originB, "", 200).Cluster, originB); m == nil || m.Status != "online" {
		t.Fatal("check B failed")
	}
	if m := findMember(callA("check", originC, "", 200).Cluster, originC); m == nil || m.Status != "online" {
		t.Fatal("check C failed")
	}

	// Revoking inventory for B on A must NOT affect C.
	callA("revoke-inventory", originB, "", 200)
	if m := findMember(callB("inventory", originA, "", 200).Cluster, originA); m == nil || m.Inventory != "denied" {
		t.Fatal("B should be denied after revocation")
	}
	if m := findMember(callC("inventory", originA, "", 200).Cluster, originA); m == nil || m.Inventory != "ok" {
		t.Fatal("C should still read A inventory")
	}

	// B leaves A -> A removes ONLY B and keeps C working.
	callB("leave", originA, "", 200)
	statusA = callA("status", "", "", 200).Cluster
	if len(statusA.Members) != 1 || findMember(statusA, originC) == nil {
		t.Fatalf("expected only C remaining on A, got %+v", statusA.Members)
	}
	if m := findMember(callC("inventory", originA, "", 200).Cluster, originA); m == nil || m.Inventory != "ok" {
		t.Fatal("C link broken after B left")
	}

	// Removing last member removes cluster.json cleanly.
	callA("remove", originC, "", 200)
	if _, err := os.Stat(a.peerPath()); !os.IsNotExist(err) {
		t.Fatal("cluster.json should be removed when no members remain")
	}
}

func TestLegacySinglePeerCompatAndCap(t *testing.T) {
	s, _, _, _ := setupTestServer(t)
	legacy := peerRecord{
		ShareInventory: false,
		Origin:         "https://legacy.example.org",
		IncomingHash:   digestKey(config.TokenHex(32)),
		Outgoing:       config.TokenHex(32),
		Version:        "0.08",
		Last:           1700000000,
	}
	raw, _ := json.Marshal(legacy)
	if err := config.AtomicWrite(s.peerPath(), raw, 0600); err != nil {
		t.Fatal(err)
	}
	members, err := s.peersLocked()
	if err != nil || len(members) != 1 || members[0] != legacy {
		t.Fatalf("legacy single-peer read failed: err=%v members=%+v", err, members)
	}

	// Cap at maxClusterMembers.
	full := make([]peerRecord, 0, maxClusterMembers)
	for i := 0; i < maxClusterMembers; i++ {
		full = append(full, peerRecord{
			ShareInventory: true,
			Origin:         "https://m" + string(rune('a'+i/26)) + string(rune('a'+i%26)) + ".example.org",
			IncomingHash:   digestKey(config.TokenHex(32)),
			Outgoing:       config.TokenHex(32),
		})
	}
	if err := s.savePeersLocked(full); err != nil {
		t.Fatal(err)
	}
	if _, err := s.beginPair("https://overflow.example.org", "redeem", config.TokenHex(32)); err == nil {
		t.Fatal("expected member cap rejection")
	}
}

type redirectPeer struct{ calls int }

func (r *redirectPeer) RoundTrip(*http.Request) (*http.Response, error) {
	r.calls++
	return &http.Response{StatusCode: 302, Header: http.Header{"Location": {"https://example.org/"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
}
func TestPeerPolicy(t *testing.T) {
	for _, u := range []string{"http://example.org", "https://localhost", "https://10.0.0.1", "https://[::1]", "https://169.254.169.254", "https://168.63.129.16", "https://example.org/path", "https://example.org?q=x", "https://example.org:0"} {
		if _, e := peerOrigin(u); e == nil {
			t.Fatal("invalid origin accepted")
		}
	}
	ip := netip.MustParseAddr("8.8.8.8")
	if checkPeerIPs([]netip.Addr{ip}, map[netip.Addr]bool{ip: true}) == nil || checkPeerIPs([]netip.Addr{ip, netip.MustParseAddr("127.0.0.1")}, nil) == nil {
		t.Fatal("self or mixed address accepted")
	}
	s, _, _, _ := setupTestServer(t)
	rt := &redirectPeer{}
	s.cluster.transport = rt
	if _, e := s.callPeer(context.Background(), "https://example.org", "health", config.TokenHex(32), ""); e == nil || rt.calls != 1 {
		t.Fatal("redirect accepted")
	}
	if _, e := parsePeer(strings.NewReader(strings.Repeat(" ", 1025) + "{}")); e == nil {
		t.Fatal("oversize response")
	}
}

type inventoryFixture string

func (f inventoryFixture) RoundTrip(r *http.Request) (*http.Response, error) {
	status := 200
	body := string(f)
	if body == "legacy" || body == "denied" {
		if r.URL.Path == "/api/peer/health" {
			if body == "legacy" {
				body = `{"version":"0.07"}`
			} else {
				body = `{"version":"0.08"}`
			}
		} else {
			status = 403
		}
	}
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestInventoryResponses(t *testing.T) {
	s, _, _, _ := setupTestServer(t)
	p := peerRecord{Origin: "https://member.example.org", IncomingHash: digestKey(config.TokenHex(32)), Outgoing: config.TokenHex(32)}
	if s.savePeersLocked([]peerRecord{p}) != nil {
		t.Fatal("fixture")
	}
	for input, want := range map[string]string{"legacy": "incompatible", "denied": "denied", strings.Repeat(" ", 65537): "incompatible", `{"version":"0.08","nodes":[{"name":"node","protocol":"mixed","status":"unknown","extra":"unexpected"}]}`: "incompatible", `{"version":"0.08","nodes":[]}`: "ok"} {
		s.cluster.transport = inventoryFixture(input)
		v, e := s.readInventory(context.Background(), p.Origin)
		m := findMember(v, p.Origin)
		if e != nil || m == nil || m.Inventory != want {
			t.Fatalf("expected %s got %+v", want, m)
		}
	}
}
