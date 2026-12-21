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
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodGet, sso, nil)
		w := httptest.NewRecorder()
		c.ServeHTTP(w, req)
		if (i == 0) != (len(w.Result().Cookies()) == 1) {
			t.Fatal("sign-in must be single use")
		}
	}
	v, _ = api(a, "aaa.example.net", "leave", "https://ccc.example.net", "", 200)
	if findMember(v, "https://ccc.example.net") != nil || len(a.clusterCompileOptions().Users) != 2 {
		t.Fatal("removed link credentials still active")
	}
	if st, _ := c.clusterStatus(); findMember(st, "https://aaa.example.net") != nil {
		t.Fatal("orphan remote link")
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
	a.ops.ReloadCore = func(config.Paths, []int) (string, error) { return "", errors.New("test reload failure") }
	if _, err := a.meshPair(context.Background(), "https://right.example.net", pw, "", ""); err == nil {
		t.Fatal("accepted failed core")
	}
	for _, s := range []*Server{a, b} {
		if v, e := s.clusterStatus(); e != nil || len(v.Members) != 0 {
			t.Fatalf("left side-effects: %+v %v", v, e)
		}
	}
}
