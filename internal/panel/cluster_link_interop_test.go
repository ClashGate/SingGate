package panel

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ClashGate/SingGate/internal/config"
)

type meshLoopback map[string]string

func (m meshLoopback) RoundTrip(req *http.Request) (*http.Response, error) {
	address := m["https://"+req.URL.Host]
	if address == "" {
		return nil, errPeer
	}
	dst, _ := url.Parse(address)
	r := req.Clone(req.Context())
	r.URL.Scheme, r.URL.Host = dst.Scheme, dst.Host
	r.Host = dst.Host
	return http.DefaultTransport.RoundTrip(r)
}

func TestExistingPanelClashGateInterop(t *testing.T) {
	repo := os.Getenv("CLASHGATE_FIXTURE_REPO")
	if repo == "" {
		t.Skip("set CLASHGATE_FIXTURE_REPO to run both projects' handlers")
	}
	routes := meshLoopback{}
	start := func(host string) (*Server, string) {
		s, p, pw, _ := setupTestServer(t)
		st, _ := config.LoadState(p)
		st.Settings.Domain, st.Settings.PanelPort = host, 443
		if config.SaveState(p, st) != nil {
			t.Fatal("fixture")
		}
		s.httpsMode = true
		s.cluster.transport = routes
		listener := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.TLS = &tls.ConnectionState{}
			s.ServeHTTP(w, r)
		}))
		t.Cleanup(listener.Close)
		routes["https://"+host] = listener.URL
		return s, pw
	}
	a, pw := start("music.example.net")
	c, _ := start("other.example.net")
	d, _ := start("third.example.net")
	wire, _ := json.Marshal(routes)
	root := t.TempDir()
	dir := filepath.Join(root, "etc", "clashgate")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("python3", "testdata/clashgate_cluster_fixture.py")
	cmd.Env = append(os.Environ(), "PYTHONPATH="+filepath.Join(repo, "panel"), "CLASHGATE_ROOT="+root, "FIXTURE_ROUTES="+string(wire))
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	line, err := bufio.NewReader(output).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	cg := "http://127.0.0.1:" + strings.TrimSpace(line)
	routes["https://clash.example.net"] = cg
	if _, err = a.meshPair(context.Background(), "https://other.example.net", pw, "", ""); err != nil {
		t.Fatal(err)
	}

	// Existing ClashGate cluster form initiates the first mixed link.
	post := func(path string, form url.Values) ([]byte, int) {
		t.Helper()
		req, _ := http.NewRequest(http.MethodPost, cg+path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("X-Requested-With", "fetch")
		req.Header.Set("Cookie", "cs_session=fixture-user")
		formRes, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer formRes.Body.Close()
		b, _ := io.ReadAll(formRes.Body)
		return b, formRes.StatusCode
	}
	body, httpStatus := post("/cluster/add", url.Values{"csrf": {"preview"}, "url": {"https://music.example.net"}, "password": {pw}})
	var result struct{ OK bool }
	if json.Unmarshal(body, &result) != nil || !result.OK || httpStatus != 200 {
		t.Fatalf("ClashGate add: %d %s", httpStatus, body)
	}
	if len(c.clusterCompileOptions().Exits) != 2 || len(a.clusterCompileOptions().Exits) != 2 {
		t.Fatal("missing reciprocal mixed links")
	}

	// SingGate initiates the next mixed link with only the ClashGate password.
	if _, err = d.meshPair(context.Background(), "https://clash.example.net", "fixture-clash-pass", "", ""); err != nil {
		t.Fatal(err)
	}
	if n := d.meshSync(context.Background()); n != 0 {
		t.Fatalf("mesh errors: %d", n)
	}
	for _, s := range []*Server{a, c, d} {
		if len(s.clusterCompileOptions().Exits) != 3 {
			t.Fatal("not a complete mixed mesh")
		}
	}
	raw, err := os.ReadFile(filepath.Join(dir, "cluster.json"))
	if err != nil {
		t.Fatal(err)
	}
	var state struct {
		Links []struct {
			ID      string
			Product string
			Out     map[string]any
		}
		Port int `json:"anytls_port"`
	}
	if json.Unmarshal(raw, &state) != nil || state.Port == 0 || len(state.Links) != 3 {
		t.Fatal("ClashGate state missing mixed links")
	}
	for _, l := range state.Links {
		if l.Product != "singgate" || l.Out["password"] == nil {
			t.Fatal("ClashGate did not render a mixed exit")
		}
	}
	sgURL, err := a.openPeerSSO(context.Background(), "https://clash.example.net")
	if err != nil || !strings.HasPrefix(sgURL, "https://clash.example.net/cluster-login?token=") {
		t.Fatal("SingGate to ClashGate login", err)
	}
	redeem := func(raw string) *http.Response {
		t.Helper()
		u, _ := url.Parse(raw)
		cli := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		dest := routes["https://"+u.Host] + u.RequestURI()
		res, e := cli.Get(dest)
		if e != nil {
			t.Fatal(e)
		}
		res.Body.Close()
		return res
	}
	if len(redeem(sgURL).Cookies()) == 0 || len(redeem(sgURL).Cookies()) != 0 {
		t.Fatal("ClashGate sign-in not one-use")
	}
	body, httpStatus = post("/cluster/open", url.Values{"csrf": {"preview"}, "id": {state.Links[0].ID}})
	var reply struct {
		OK  bool
		URL string
	}
	if json.Unmarshal(body, &reply) != nil || !reply.OK || httpStatus != 200 {
		t.Fatalf("ClashGate to SingGate login: %d %s", httpStatus, body)
	}
	if len(redeem(reply.URL).Cookies()) == 0 || len(redeem(reply.URL).Cookies()) != 0 {
		t.Fatal("SingGate sign-in not one-use")
	}
}
