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
	"runtime"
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
		if e != nil || runtime.GOOS != "windows" && fi.Mode().Perm() != 0600 {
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
	if m == nil || !m.Sharing || m.Inventory != "ok" || m.Nodes == nil || len(*m.Nodes) != 1 || (*m.Nodes)[0].Name != st.Live[0].Name || (*m.Nodes)[0].Protocol != st.Live[0].Kind || (*m.Nodes)[0].Status != "listening" || (*m.Nodes)[0].ShareURI == "" || len((*m.Nodes)[0].Outbounds) == 0 {
		t.Fatal("wrong live inventory")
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

func TestClusterSSOUpgradeAndImport(t *testing.T) {
	peers := localPeers{}
	upgraded := false
	panel := func(host string) (*Server, func(map[string]any, int) map[string]any) {
		s, p, pw, _ := setupTestServer(t)
		st, _ := config.LoadState(p)
		st.Settings.Domain = host
		st.Settings.PanelPort = 443
		if config.SaveState(p, st) != nil {
			t.Fatal("fixture")
		}
		s.httpsMode = true
		s.cluster.transport = peers
		s.ops.StartUpgrade = func(config.Paths) error { upgraded = true; return nil }
		peers[host] = s
		c, csrf := loginTestUser(t, s, pw)
		return s, func(payload map[string]any, want int) map[string]any {
			t.Helper()
			b, _ := json.Marshal(payload)
			r := httptest.NewRequest("POST", "https://"+host+"/api/cluster", bytes.NewReader(b))
			r.AddCookie(c)
			r.Header.Set("X-CSRF-Token", csrf)
			w := httptest.NewRecorder()
			s.ServeHTTP(w, r)
			if w.Code != want {
				t.Fatalf("%s %v: got %d want %d", host, payload["action"], w.Code, want)
			}
			var res map[string]any
			_ = json.Unmarshal(w.Body.Bytes(), &res)
			return res
		}
	}
	a, callA := panel("a.example.org")
	b, callB := panel("b.example.org")
	const originA = "https://a.example.org"
	const originB = "https://b.example.org"

	inv := callA(map[string]any{"action": "invite", "origin": originB}, 200)["invitation"].(string)
	callB(map[string]any{"action": "join", "origin": originA, "invitation": inv}, 200)

	// 1. SSO quick-open from A -> B
	openRes := callA(map[string]any{"action": "open", "origin": originB}, 200)
	ssoURL, _ := openRes["url"].(string)
	if !strings.HasPrefix(ssoURL, originB+"/cluster-login?token=") {
		t.Fatalf("unexpected sso url: %q", ssoURL)
	}
	loginReq := httptest.NewRequest("GET", ssoURL, nil)
	loginReq.TLS = &tls.ConnectionState{}
	loginW := httptest.NewRecorder()
	b.ServeHTTP(loginW, loginReq)
	if loginW.Code != http.StatusFound || loginW.Header().Get("Location") != "/" {
		t.Fatalf("sso login failed: %d %s", loginW.Code, loginW.Header().Get("Location"))
	}
	var ssoCookie *http.Cookie
	for _, ck := range loginW.Result().Cookies() {
		if ck.Name == SessionCookieName {
			ssoCookie = ck
		}
	}
	if ssoCookie == nil || ssoCookie.Value == "" {
		t.Fatal("missing sso session cookie")
	}
	// One-time token reuse must redirect to /login
	replayW := httptest.NewRecorder()
	b.ServeHTTP(replayW, loginReq)
	if replayW.Header().Get("Location") != "/login" {
		t.Fatal("reused sso token accepted")
	}

	// 2. Remote upgrade A -> B
	callA(map[string]any{"action": "upgrade", "origin": originB}, 200)
	if !upgraded {
		t.Fatal("remote upgrade did not trigger StartUpgrade on B")
	}

	// 3. Import B's node into A's client subscription and verify /sub includes it
	bInv, _ := b.localInventory(inventoryToken(digestKey(func() string { m, _ := a.peersLocked(); return m[0].Outgoing }()), func() string { m, _ := a.peersLocked(); return m[0].IncomingHash }()))
	if bInv.Nodes == nil || len(*bInv.Nodes) == 0 {
		t.Fatal("missing B live nodes")
	}
	request := map[string]any{"action": "import-node", "origin": originB, "node_name": (*bInv.Nodes)[0].Name}
	a.beginCertTask("renew")
	for _, action := range []string{"import-node", "unimport-node"} {
		result := callA(map[string]any{"action": action, "origin": originB, "node_name": request["node_name"]}, 400)
		if result["code"] != CodeCertTaskRunning {
			t.Errorf("%s during cert task: %v", action, result["code"])
		}
	}
	a.finishCertTask(true, CodeRenewed, nil, "")
	missing := callA(map[string]any{"action": "import-node", "origin": originB, "node_name": "missing"}, 400)
	if missing["code"] != CodePeerFailed || missing["params"] != nil {
		t.Fatalf("missing node: %v", missing)
	}
	remote, err := config.LoadState(b.paths)
	if err != nil {
		t.Fatal(err)
	}
	other := remote.Live[0]
	other.ID += "-other"
	remote.Live = append(remote.Live, other)
	if err := config.SaveState(b.paths, remote); err != nil {
		t.Fatal(err)
	}
	ambiguous := callA(request, 400)
	names, _ := ambiguous["params"].(map[string]any)
	if ambiguous["code"] != CodeDuplicateNodeName || names["name"] != other.Name {
		t.Fatalf("ambiguous inventory: %v", ambiguous)
	}
	remote.Live[len(remote.Live)-1].ID = remote.Live[0].ID
	if err := config.SaveState(b.paths, remote); err != nil {
		t.Fatal(err)
	}
	repeated := callA(request, 400)
	repeatedNames, _ := repeated["params"].(map[string]any)
	if repeated["code"] != CodeDuplicateNodeName || repeatedNames["name"] != other.Name {
		t.Errorf("duplicate row: %v", repeated["code"])
	}
	remote.Live = remote.Live[:len(remote.Live)-1]
	if err := config.SaveState(b.paths, remote); err != nil {
		t.Fatal(err)
	}
	validate := a.ops.ValidateConfig
	a.ops.ValidateConfig = func(config.Paths, string) (string, error) { return "duplicate tag: private diagnostic", errPeer }
	rejected := callA(request, 400)
	a.ops.ValidateConfig = validate
	rawRejected, _ := json.Marshal(rejected)
	rejectedParams, _ := rejected["params"].(map[string]any)
	if rejected["code"] != "import_client_invalid" || rejectedParams["name"] != other.Name || bytes.Contains(rawRejected, []byte("private diagnostic")) {
		t.Errorf("client rejection did not return a safe error: %v", rejected["code"])
	}
	// Equal remote and local display names are valid. Only the generated tag clashes.
	local, err := config.LoadState(a.paths)
	if err != nil {
		t.Fatal(err)
	}
	original := local.Live[0].Name
	local.Live[0].Name = makeImportedTag(originB, (*bInv.Nodes)[0].Name)
	if err := config.SaveState(a.paths, local); err != nil {
		t.Fatal(err)
	}
	duplicate := callA(request, 400)
	params, _ := duplicate["params"].(map[string]any)
	if duplicate["code"] != CodeDuplicateNodeName || params["name"] != (*bInv.Nodes)[0].Name {
		t.Fatalf("duplicate response: %v", duplicate)
	}
	if after, err := config.LoadState(a.paths); err != nil || len(after.ImportedNodes) != 0 {
		t.Fatalf("failed import persisted: %v", err)
	}
	local.Live[0].Name = original
	tag := makeImportedTag(originB, other.Name)
	local.LiveSources = append(local.LiveSources, config.Source{Nodes: []config.Exit{{Tag: tag, Type: "http"}}})
	if err := config.SaveState(a.paths, local); err != nil {
		t.Fatal(err)
	}
	serverConflict := callA(request, 400)
	if serverConflict["code"] != CodeDuplicateNodeName {
		t.Fatalf("server outbound collision: %v", serverConflict)
	}
	local.LiveSources = local.LiveSources[:len(local.LiveSources)-1]
	// A single outbound does not use the optional detour tag.
	local.Inbounds = append(local.Inbounds, local.Live[0])
	local.Inbounds[len(local.Inbounds)-1].ID += "-detour"
	local.Inbounds[len(local.Inbounds)-1].Name = tag + "-1"
	if err := config.SaveState(a.paths, local); err != nil {
		t.Fatal(err)
	}
	callA(request, 200)

	authA, _ := config.LoadPanelAuth(a.paths)
	subReq := httptest.NewRequest("GET", originA+"/sub/"+authA.SubToken+"/singbox.json", nil)
	subW := httptest.NewRecorder()
	a.ServeHTTP(subW, subReq)
	if subW.Code != 200 || !strings.Contains(subW.Body.String(), "b.example.org-"+(*bInv.Nodes)[0].Name) {
		t.Fatalf("imported node missing from subscription: %d", subW.Code)
	}

	// Import refresh uses only the remote live snapshot; failures do not prune.
	currentB, _ := config.LoadState(b.paths)
	currentB.Live[0].Password = "fixture-rotated-password"
	if err := config.SaveState(b.paths, currentB); err != nil {
		t.Fatal(err)
	}
	if _, err := a.readAllInventory(context.Background()); err != nil {
		t.Fatal(err)
	}
	subW = httptest.NewRecorder()
	a.ServeHTTP(subW, subReq)
	if !strings.Contains(subW.Body.String(), "fixture-rotated-password") {
		t.Fatal("credential refresh missing from subscription")
	}
	if !strings.Contains(subW.Body.String(), "b.example.org-"+(*bInv.Nodes)[0].Name) {
		t.Fatal("refresh changed the imported tag")
	}
	currentB.Live[0].Name = "Renamed"
	if err := config.SaveState(b.paths, currentB); err != nil {
		t.Fatal(err)
	}
	if _, err := a.readAllInventory(context.Background()); err != nil {
		t.Fatal(err)
	}
	renamed, _ := config.LoadState(a.paths)
	if len(renamed.ImportedNodes) != 1 || renamed.ImportedNodes[0].NodeName != "Renamed" || !strings.HasPrefix(renamed.ImportedNodes[0].Tag, "b.example.org-Hysteria2") {
		t.Fatal("applied rename broke subscription identity")
	}
	currentB.Live[0].Name = "Hysteria2"
	delete(peers, "b.example.org")
	if _, err := a.readAllInventory(context.Background()); err != nil {
		t.Fatal(err)
	}
	panelState := a.buildClientState("test")
	if len(panelState.ClusterInventory) != 1 || panelState.ClusterInventory[0].Status != "unreachable" || len(panelState.ImportedNodes) != 1 {
		t.Fatal("offline peer or its local import disappeared from the panel")
	}
	stAfterOffline, _ := config.LoadState(a.paths)
	if len(stAfterOffline.ImportedNodes) != 1 {
		t.Fatal("offline member caused pruning")
	}
	peers["b.example.org"] = b
	savedLive := currentB.Live
	currentB.Live = nil
	if err := config.SaveState(b.paths, currentB); err != nil {
		t.Fatal(err)
	}
	callA(map[string]any{"action": "inventory", "origin": originB}, 200)
	stAfterDelete, _ := config.LoadState(a.paths)
	if len(stAfterDelete.ImportedNodes) != 0 {
		t.Fatal("confirmed remote deletion failed to prune the import")
	}
	currentB.Live = savedLive
	if err := config.SaveState(b.paths, currentB); err != nil {
		t.Fatal(err)
	}
	callA(map[string]any{"action": "import-node", "origin": originB, "node_name": (*bInv.Nodes)[0].Name}, 200)

	// 3.5 Sync relay mesh A -> B and verify <host>|Cluster exit + cluster-in inbound
	relayRes := callA(map[string]any{"action": "sync-relay", "origin": originB}, 200)
	if relayRes["ok"] != true {
		t.Fatal("sync-relay failed")
	}
	cfgA, _ := os.ReadFile(a.paths.ConfigJSON)
	bRecs, _ := a.peersLocked()
	var bTag string
	for _, m := range bRecs {
		if m.Origin == originB {
			bTag = m.relayTag()
		}
	}
	if bTag == "" || !strings.HasSuffix(bTag, "|Cluster") || !strings.Contains(string(cfgA), bTag) {
		t.Fatalf("missing %q exit in A config.json", bTag)
	}
	cfgB, _ := os.ReadFile(b.paths.ConfigJSON)
	if !strings.Contains(string(cfgB), `"cluster-in"`) {
		t.Fatal("missing cluster-in inbound in B config.json")
	}

	// 3.6 Sync config A -> B (portable inbounds/sources/routing without overwriting B domain)
	callA(map[string]any{"action": "sync-config", "origin": originB, "password": "bad"}, 400)
	callA(map[string]any{"action": "sync-config", "origin": originB, "password": "AdminPass1234!"}, 200)
	stB, _ := config.LoadState(b.paths)
	if stB.Settings.Domain != "b.example.org" {
		t.Fatal("sync-config overwrote target domain")
	}

	// 4. Leaving revokes SSO session on B and prunes imported nodes on A
	callA(map[string]any{"action": "leave", "origin": originB}, 200)
	if _, _, ok := b.sessions.Get(ssoCookie.Value, time.Now()); ok {
		t.Fatal("sso session not revoked after leave")
	}
	stA, _ := config.LoadState(a.paths)
	if len(stA.ImportedNodes) != 0 {
		t.Fatal("imported nodes not pruned after leave")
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

func TestV010PeerKeepsOnlyLegacyPermissions(t *testing.T) {
	srv, _, _, _ := setupTestServer(t)
	in, out := strings.Repeat("1", 64), strings.Repeat("2", 64)
	raw := []byte(`{"Origin":"https://example.com","IncomingHash":"` + digestKey(in) +
		`","Outgoing":"` + out + `","Version":"0.10","Last":123,"share_inventory":true}`)
	if err := os.WriteFile(srv.peerPath(), raw, 0600); err != nil {
		t.Fatal(err)
	}
	members, err := srv.peersLocked()
	if err != nil || len(members) != 1 || !members[0].ShareInventory || !members[0].LegacyLimited ||
		matchIncomingPeer(members, in) != 0 {
		t.Fatalf("old pairing not preserved: %v", err)
	}
	if _, err := srv.issueLocalSSO(peerScopedToken("sso", digestKey(in), digestKey(out))); err == nil {
		t.Fatal("old pairing must not acquire newer management permissions")
	}
	if err := srv.savePeersLocked(members); err != nil {
		t.Fatal(err)
	}
	members, err = srv.peersLocked()
	if err != nil || len(members) != 1 || !members[0].LegacyLimited {
		t.Fatalf("legacy restriction did not survive write: %v", err)
	}
}
