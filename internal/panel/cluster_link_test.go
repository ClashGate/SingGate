package panel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/ClashGate/SingGate/internal/config"
)

func TestAddExistingPanelBuildsNativeMesh(t *testing.T) {
	peers := localPeers{}
	base := func(host string) (*Server, config.Paths, string) {
		s, p, pw, _ := setupTestServer(t)
		st, _ := config.LoadState(p)
		st.Settings.Domain = host
		st.Settings.PanelPort = 443
		if err := config.SaveState(p, st); err != nil {
			t.Fatal(err)
		}
		s.httpsMode = true
		s.cluster.transport = peers
		peers[host] = s
		return s, p, pw
	}
	a, pa, pw := base("aaa.example.net")
	b, pb, _ := base("bbb.example.net")
	c, pc, _ := base("ccc.example.net")
	d, pd, _ := base("ddd.example.net")
	api := func(s *Server, host, action, target, password string, status int) (clusterView, string) {
		t.Helper()
		cookie, csrf := loginTestUser(t, s, pw)
		body, _ := json.Marshal(map[string]string{"action": action, "origin": target, "password": password})
		req := httptest.NewRequest(http.MethodPost, "https://"+host+"/api/cluster", bytes.NewReader(body))
		req.Header.Set("X-CSRF-Token", csrf)
		req.AddCookie(cookie)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s: %d %s", action, w.Code, w.Body.String())
		}
		var out struct {
			Cluster clusterView
			URL     string
			Code    string
		}
		if json.Unmarshal(w.Body.Bytes(), &out) != nil {
			t.Fatal("invalid response")
		}
		if status == 400 && out.Code != CodeInvalidCredentials {
			t.Fatalf("wrong error %q", out.Code)
		}
		return out.Cluster, out.URL
	}
	api(b, "bbb.example.net", "add", "https://ccc.example.net", pw, 200)
	api(a, "aaa.example.net", "add", "https://ddd.example.net", pw, 200)
	api(a, "aaa.example.net", "add", "https://bbb.example.net", "bad-fixture-password", 400)
	v, _ := api(a, "aaa.example.net", "add", "https://bbb.example.net", pw, 200)
	if len(v.Members) != 3 || v.PendingMesh != 0 {
		t.Fatalf("incomplete mesh: %+v", v)
	}
	for _, x := range []struct {
		s *Server
		p config.Paths
	}{{a, pa}, {b, pb}, {c, pc}, {d, pd}} {
		if st, _ := x.s.clusterStatus(); len(st.Members) != 3 {
			t.Fatalf("incomplete reciprocal membership: %+v", st)
		}
		cc := x.s.clusterCompileOptions()
		if len(cc.Exits) != 3 || len(cc.Users) != 3 || cc.Inbound == nil || cc.Inbound.Password != "" {
			t.Fatal("wrong live inbound/outbound data")
		}
		raw, err := os.ReadFile(x.p.ConfigJSON)
		if err != nil || strings.Count(string(raw), `"type": "anytls"`) != 4 {
			t.Fatalf("incorrect compiled config: %v", err)
		}
	}
	_, sso := api(a, "aaa.example.net", "open", "https://ccc.example.net", "", 200)
	if !strings.HasPrefix(sso, "https://ccc.example.net/cluster-login?token=") {
		t.Fatal("invalid sign-in URL")
	}
	owner, _ := loginTestUser(t, c, pw)
	_, ownerSSO := api(a, "aaa.example.net", "open", "https://ccc.example.net", "", 200)
	visit := httptest.NewRequest(http.MethodGet, ownerSSO, nil)
	visit.AddCookie(owner)
	redirect := httptest.NewRecorder()
	c.ServeHTTP(redirect, visit)
	if len(redirect.Result().Cookies()) != 0 || redirect.Header().Get("Location") != "/" {
		t.Fatal("SSO replaced the owner login")
	}
	var peerCookie *http.Cookie
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodGet, sso, nil)
		w := httptest.NewRecorder()
		c.ServeHTTP(w, req)
		if (i == 0) != (len(w.Result().Cookies()) == 1) {
			t.Fatal("sign-in must be single use")
		}
		if i == 0 {
			peerCookie = w.Result().Cookies()[0]
		}
	}
	if _, err := a.meshPair(context.Background(), "https://ccc.example.net", pw, "", ""); !errors.Is(err, errMeshAlready) {
		t.Fatal("duplicate add was not rejected")
	}
	v, _ = api(a, "aaa.example.net", "remove", "https://ccc.example.net", "", 200)
	if findMember(v, "https://ccc.example.net") != nil || len(a.clusterCompileOptions().Users) != 2 {
		t.Fatal("removed link credentials still active")
	}
	for _, s := range []*Server{a, b, d} {
		if len(s.clusterCompileOptions().Users) != 2 {
			t.Fatal("other members did not forget removed panel")
		}
	}
	if len(c.clusterCompileOptions().Users) != 0 {
		t.Fatal("removed member still linked")
	}
	for cookie, want := range map[*http.Cookie]bool{owner: true, peerCookie: false} {
		r := httptest.NewRequest("GET", "https://ccc.example.net/", nil)
		r.AddCookie(cookie)
		if _, _, ok := c.currentSession(nil, r); ok != want {
			t.Fatal("wrong session lifetime after expulsion")
		}
	}
	v, _ = api(a, "aaa.example.net", "add", "https://ccc.example.net", pw, 200)
	if v.PendingMesh != 0 || len(c.clusterCompileOptions().Users) != 3 {
		t.Fatal("removed panel could not rejoin")
	}
	v, _ = api(b, "bbb.example.net", "leave-all", "", "", 200)
	if len(v.Members) != 0 {
		t.Fatal("voluntary leave retained members")
	}
	for _, s := range []*Server{a, c, d} {
		if len(s.clusterCompileOptions().Users) != 2 {
			t.Fatal("leave broke unrelated links")
		}
	}
}

func TestExistingPanelRollsBackBothEndsOnLocalCoreFailure(t *testing.T) {
	peers := localPeers{}
	add := func(host string) (*Server, string) {
		s, p, pw, _ := setupTestServer(t)
		st, _ := config.LoadState(p)
		st.Settings.Domain, st.Settings.PanelPort = host, 443
		if config.SaveState(p, st) != nil {
			t.Fatal("fixture")
		}
		s.httpsMode = true
		s.cluster.transport = peers
		peers[host] = s
		return s, pw
	}
	a, _ := add("left.example.net")
	b, pw := add("right.example.net")
	reload := a.ops.ReloadCore
	a.ops.ReloadCore = func(config.Paths, []int) (string, error) { return "", errors.New("test reload failure") }
	if _, err := a.meshPair(context.Background(), "https://right.example.net", pw, "", ""); err == nil {
		t.Fatal("accepted failed core")
	}
	for _, s := range []*Server{a, b} {
		if v, e := s.clusterStatus(); e != nil || len(v.Members) != 0 {
			t.Fatalf("left side-effects: %+v %v", v, e)
		}
	}
	a.ops.ReloadCore = reload
	ctx := context.Background()
	if _, err := a.meshPair(ctx, "https://right.example.net", pw, "", ""); err != nil {
		t.Fatal("retry after rollback", err)
	}
	delete(peers, "right.example.net")
	if a.meshSync(ctx) == 0 || len(a.clusterCompileOptions().Users) != 1 {
		t.Fatal("temporary failure evicted member")
	}
	if pending, err := a.leaveMesh(ctx, nil); err != nil || pending != 1 {
		t.Fatal("expected offline departure warning", err)
	}
	peers["right.example.net"] = b
	if b.meshSync(ctx) != 0 || len(b.clusterCompileOptions().Users) != 0 {
		t.Fatal("failed to reconcile departure")
	}
	store, err := b.readPeerStoreLocked()
	if err != nil || len(store.Removed) != 0 {
		t.Fatal("a revoked link was broadcast as a departure", err)
	}
}

func TestSyncPasswordPortsAndCustomMesh(t *testing.T) {
	a, pa, _, _ := setupTestServer(t)
	b, pb, pw, sub := setupTestServer(t)
	ctx := context.Background()
	peers := localPeers{"one.example.net": a, "two.example.net": b}
	for host, s := range peers {
		st, _ := config.LoadState(s.paths)
		st.Settings.Domain, st.Settings.PanelPort = host, 443
		// Give each peer a distinct relay tag even when both run on the same host.
		st.Settings.NodeName = host
		if s == a {
			st.Settings.AutoUpdate = true
			st.Live[0].Name = "New"
			st.Live[0].Port = 28443
			st.Inbounds = config.CloneInbounds(st.Live)
		} else {
			st.Settings.ClashAPIPort = 28443
		}
		if err := config.SaveState(s.paths, st); err != nil {
			t.Fatal(err)
		}
		s.httpsMode = true
		s.cluster.transport = peers
	}
	auth, _ := config.LoadPanelAuth(pa)
	auth.PasswordHash, _ = config.HashPassword("new-sync-password")
	if err := config.SavePanelAuth(pa, auth); err != nil {
		t.Fatal(err)
	}
	origin := "https://two.example.net"
	if _, err := a.meshPair(ctx, origin, pw, "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := a.setCustomMode(true); err != nil {
		t.Fatal(err)
	}
	view, err := a.readCustom()
	if err != nil || strings.Contains(view.Document, "|Cluster") || strings.Contains(view.Document, "cluster-in") || !strings.Contains(view.Document, "New") {
		t.Fatal("cluster leaked", err)
	}
	if err = a.saveCustom(ctx, view.Revision, []byte(strings.Replace(view.Document, `"level": "warn"`, `"level": "error"`, 1))); err != nil {
		t.Fatal(err)
	}
	if err = a.applyManagedDraft(applyPanel); err != nil {
		t.Fatal(err)
	}
	if _, err = a.syncConfigToPeer(ctx, origin, "wrong"); !errors.Is(err, errMeshPassword) {
		t.Fatal("missing wrong-password error", err)
	}
	before, _ := os.ReadFile(pb.ConfigJSON)
	reload := b.ops.ReloadCore
	b.ops.ReloadCore = func(config.Paths, []int) (string, error) { return "", errors.New("reload") }
	if _, err = a.syncConfigToPeer(ctx, origin, pw); err == nil {
		t.Fatal("failed reload accepted")
	}
	after, _ := os.ReadFile(pb.ConfigJSON)
	if !bytes.Equal(before, after) {
		t.Fatal("partial sync persisted")
	}
	b.ops.ReloadCore = reload
	changes, err := a.syncConfigToPeer(ctx, origin, pw)
	if err != nil || len(changes) != 1 {
		t.Fatal("missing port adjustment", changes, err)
	}
	st, _ := config.LoadState(pb)
	updated, _ := config.LoadPanelAuth(pb)
	if !config.VerifyPassword("new-sync-password", updated.PasswordHash) || updated.SubToken != sub || st.Live[0].Name != "New" || st.Live[0].Port == 28443 || !st.Settings.AutoUpdate || st.Settings.Domain != "two.example.net" {
		t.Fatal("sync scope")
	}
	v, err := editorView(st)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(pb.ConfigJSON)
	if err != nil || !strings.Contains(v.Document, `"level": "error"`) || strings.Contains(v.Document, "Cluster") || !bytes.Contains(raw, []byte("one.example.net|Cluster")) || !bytes.Contains(raw, []byte(`"level": "error"`)) {
		t.Fatal("missing local relay or exposed peer", err)
	}
	if _, err = b.leaveMesh(ctx, nil); err != nil {
		t.Fatal(err)
	}
	afterLeave, err := b.readCustom()
	if err != nil || v.Document != afterLeave.Document {
		t.Fatal("fragment changed on leave", err)
	}
}

func TestMeshMissedLeaveAndOrphanRepair(t *testing.T) {
	ctx := context.Background()
	peers := localPeers{}
	makePeer := func(host string) (*Server, string) {
		s, p, pw, _ := setupTestServer(t)
		st, _ := config.LoadState(p)
		st.Settings.Domain, st.Settings.PanelPort = host, 443
		if err := config.SaveState(p, st); err != nil {
			t.Fatal(err)
		}
		s.httpsMode = true
		s.cluster.transport = peers
		peers[host] = s
		return s, pw
	}
	a, _ := makePeer("a.example.org")
	b, pw := makePeer("b.example.org")
	c, _ := makePeer("c.example.org")
	for _, pair := range []struct {
		from *Server
		host string
	}{{a, "b"}, {a, "c"}, {b, "c"}} {
		if _, err := pair.from.meshPair(ctx, "https://"+pair.host+".example.org", pw, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	delete(peers, "c.example.org")
	if misses, err := b.leaveMesh(ctx, nil); err != nil || misses != 1 {
		t.Fatal(misses, err)
	}
	delete(peers, "b.example.org")
	peers["c.example.org"] = c
	if n := c.meshSync(ctx); n != 0 || len(c.clusterCompileOptions().Users) != 1 {
		t.Fatal("missed leave was not recovered", n)
	}
	raw, err := os.ReadFile(c.paths.ConfigJSON)
	aRec, _ := c.peersLocked()
	var liveATag string
	for _, m := range aRec {
		if m.Origin == "https://a.example.org" {
			liveATag = m.relayTag()
		}
	}
	if err != nil || liveATag == "" || !bytes.Contains(raw, []byte(liveATag)) || bytes.Count(raw, []byte("|Cluster")) == 0 || bytes.Contains(raw, []byte("b.example.org|Cluster")) {
		t.Fatal("wrong live exits", liveATag, err)
	}
	if _, err := c.leaveMesh(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(c.paths.ConfigJSON, raw, 0640); err != nil {
		t.Fatal(err)
	}
	reloads := 0
	c.ops.ReloadCore = func(config.Paths, []int) (string, error) { reloads++; return "", nil }
	for range 2 {
		if n := c.meshSync(ctx); n != 0 {
			t.Fatal("empty reconciliation", n)
		}
	}
	raw, err = os.ReadFile(c.paths.ConfigJSON)
	if err != nil || bytes.Contains(raw, []byte("|Cluster")) || bytes.Contains(raw, []byte("cluster-in")) || reloads != 1 {
		t.Fatal("stale config or unnecessary reload", reloads, err)
	}
}

func TestMoveAddress(t *testing.T) {
	ctx := context.Background()
	peers := localPeers{}
	makePeer := func(host string) *Server {
		s, p, _, _ := setupTestServer(t)
		st, _ := config.LoadState(p)
		st.Settings.Domain, st.Settings.PanelPort = host, 443
		if err := config.SaveState(p, st); err != nil {
			t.Fatal(err)
		}
		s.httpsMode = true
		s.cluster.transport = peers
		peers[host] = s
		return s
	}
	a, b, c := makePeer("a.example.org"), makePeer("b.example.org"), makePeer("c.example.org")
	for _, pair := range []struct {
		from *Server
		host string
	}{{a, "b"}, {a, "c"}, {b, "c"}} {
		if _, err := pair.from.meshPair(ctx, "https://"+pair.host+".example.org", "AdminPass1234!", "", ""); err != nil {
			t.Fatal(err)
		}
	}
	id, _ := a.meshIdentity()
	bid, _ := b.meshIdentity()
	old, _ := b.meshGet(id.Instance)
	if err := b.importMemberNode(ctx, id.URL, "Hysteria2"); err != nil {
		t.Fatal(err)
	}
	before, _ := config.LoadState(b.paths)
	if len(before.ImportedNodes) != 1 {
		t.Fatal("missing import")
	}
	if err := b.acceptAddress(ctx, bid, old, "https://c.example.org"); err == nil {
		t.Fatal("accepted wrong identity")
	}
	delete(peers, "a.example.org")
	delete(peers, "c.example.org")
	peers["moved.example.org"] = a
	st, _ := config.LoadState(a.paths)
	st.Settings.Domain = "moved.example.org"
	if config.SaveState(a.paths, st) != nil {
		t.Fatal("save")
	}
	next, _ := a.meshIdentity()
	reload := b.ops.ReloadCore
	b.ops.ReloadCore = func(config.Paths, []int) (string, error) { return "", errors.New("rejected") }
	if err := b.acceptAddress(ctx, bid, old, next.URL); err == nil {
		t.Fatal("missed failed apply")
	}
	if cur, _ := b.meshGet(id.Instance); cur.Origin != old.Origin {
		t.Fatal("no rollback")
	}
	b.ops.ReloadCore = reload
	if n, total := a.announceAddress(ctx, nil); n != 1 || total != 2 {
		t.Fatalf("acknowledged %d/%d", n, total)
	}
	cur, _ := b.meshGet(id.Instance)
	if cur.Origin != next.URL || cur.relayTag() != old.relayTag() || cur.Outgoing != old.Outgoing || cur.Relay.Password != old.Relay.Password || cur.Relay.Server != "moved.example.org" || cur.Relay.SNI != cur.Relay.Server {
		t.Fatal("lost relay")
	}
	after, _ := config.LoadState(b.paths)
	if len(after.ImportedNodes) != 1 || after.ImportedNodes[0].Tag != before.ImportedNodes[0].Tag || after.ImportedNodes[0].Origin != next.URL || after.ImportedNodes[0].Outbounds[0]["server"] != "moved.example.org" {
		t.Fatal("stale imported node")
	}
	if u, e := b.openPeerSSO(ctx, next.URL); e != nil || !strings.HasPrefix(u, next.URL+"/cluster-login?") {
		t.Fatal("sign-in", e)
	}
	peers["c.example.org"] = c
	if n := c.meshSync(ctx); n != 0 {
		t.Fatal("offline recovery", n)
	}
	if cur, _ := c.meshGet(id.Instance); cur.Origin != next.URL {
		t.Fatal("missed broker hint")
	}
	if n, total := a.announceAddress(ctx, nil); n != 1 || total != 1 {
		t.Fatalf("retry %d/%d", n, total)
	}
	if _, total := a.announceAddress(ctx, nil); total != 0 {
		t.Fatal("already acknowledged")
	}
}

func TestSyncPortsKeepsPortlessInbounds(t *testing.T) {
	s, p, _, _ := setupTestServer(t)
	st, err := config.LoadState(p)
	if err != nil {
		t.Fatal(err)
	}
	nodes := []config.Inbound{
		{ID: "cf1", Kind: config.ProtoCloudflared, Name: "cf", Port: 0},
		{ID: "ts1", Kind: config.ProtoTailscale, Name: "ts", Port: 0},
	}
	changes, err := s.syncPorts(st, config.ClusterCompile{}, nodes)
	if err != nil || len(changes) != 0 || nodes[0].Port != 0 || nodes[1].Port != 0 {
		t.Fatalf("portless sync: changes=%v ports=%d,%d err=%v", changes, nodes[0].Port, nodes[1].Port, err)
	}
}
