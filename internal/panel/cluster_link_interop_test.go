package panel

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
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

type meshLoopback struct {
	routes    map[string]string
	transport *http.Transport
}

func (m meshLoopback) RoundTrip(req *http.Request) (*http.Response, error) {
	address := m.routes["https://"+req.URL.Host]
	if address == "" {
		return nil, errPeer
	}
	dst, _ := url.Parse(address)
	r := req.Clone(req.Context())
	r.URL.Scheme, r.URL.Host = dst.Scheme, dst.Host
	r.Host = dst.Host
	return m.transport.RoundTrip(r)
}

func TestExistingPanelClashGateInterop(t *testing.T) {
	repo := os.Getenv("CLASHGATE_FIXTURE_REPO")
	if repo == "" {
		t.Skip("set CLASHGATE_FIXTURE_REPO to run both projects' handlers")
	}
	// Use real verified HTTPS on loopback without changing machine trust or DNS.
	root := t.TempDir()
	certFile, keyFile := filepath.Join(root, "local.pem"), filepath.Join(root, "local.key")
	gen := exec.Command("openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-subj", "/CN=localhost", "-addext", "subjectAltName=IP:127.0.0.1", "-days", "1", "-keyout", keyFile, "-out", certFile)
	if err := gen.Run(); err != nil {
		t.Fatal(err)
	}
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	roots.AddCert(leaf)
	wireTransport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}}
	t.Cleanup(wireTransport.CloseIdleConnections)
	client := &http.Client{Transport: wireTransport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	routes := map[string]string{}
	start := func(host string) (*Server, string) {
		s, p, pw, _ := setupTestServer(t)
		st, _ := config.LoadState(p)
		st.Settings.Domain, st.Settings.PanelPort = host, 443
		if config.SaveState(p, st) != nil {
			t.Fatal("fixture")
		}
		s.httpsMode = true
		s.cluster.transport = meshLoopback{routes, wireTransport}
		listener := httptest.NewUnstartedServer(s)
		listener.TLS = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
		listener.StartTLS()
		t.Cleanup(listener.Close)
		routes["https://"+host] = listener.URL
		return s, pw
	}
	a, pw := start("music.example.net")
	c, _ := start("other.example.net")
	d, _ := start("third.example.net")
	routes["https://moved.example.net"] = routes["https://music.example.net"]
	wire, _ := json.Marshal(routes)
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
	cg := "https://127.0.0.1:" + strings.TrimSpace(line)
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
		formRes, e := client.Do(req)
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
	if len(c.clusterCompileOptions().Exits) != 1 || len(a.clusterCompileOptions().Exits) != 1 {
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
		if len(s.clusterCompileOptions().Exits) != 2 {
			t.Fatal("not a complete mixed mesh")
		}
	}
	raw, err := os.ReadFile(filepath.Join(dir, "cluster.json"))
	if err != nil {
		t.Fatal(err)
	}
	var state struct {
		Instance string
		Links    []struct {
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
	if os.Getenv("SINGGATE_TEST_CORE") != "" && os.Getenv("MIHOMO_TEST_CORE") != "" {
		smoke := exec.Command("python3", "testdata/mesh_cores.py", a.paths.ConfigJSON, dir)
		output, err := smoke.CombinedOutput()
		t.Log(string(output))
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err = a.syncConfigToPeer(context.Background(), "https://clash.example.net", ""); err != nil {
		t.Fatal("SingGate tried to sync to a mixed target")
	}
	targets, _ := json.Marshal([]map[string]string{{"id": state.Links[0].ID}})
	body, httpStatus = post("/cluster/sync-config", url.Values{"csrf": {"preview"}, "targets": {string(targets)}})
	var skipped struct {
		OK      bool
		Results []json.RawMessage
	}
	if httpStatus != 200 || json.Unmarshal(body, &skipped) != nil || !skipped.OK || skipped.Results == nil || len(skipped.Results) != 0 {
		t.Fatalf("ClashGate did not skip SingGate: %d %s", httpStatus, body)
	}
	st, _ := config.LoadState(a.paths)
	st.Settings.Domain = "moved.example.net"
	if err := config.SaveState(a.paths, st); err != nil {
		t.Fatal(err)
	}
	if n, total := a.announceAddress(context.Background(), nil); n != 3 || total != 3 {
		t.Fatalf("address sync %d/%d", n, total)
	}
	moved, err := os.ReadFile(filepath.Join(dir, "cluster.json"))
	if err != nil || !strings.Contains(string(moved), "https://moved.example.net") {
		t.Fatal("stale address in ClashGate")
	}
	sgURL, err := a.openPeerSSO(context.Background(), "https://clash.example.net")
	if err != nil || !strings.HasPrefix(sgURL, "https://clash.example.net/cluster-login?token=") {
		t.Fatal("SingGate to ClashGate login", err)
	}
	redeem := func(raw string) *http.Response {
		t.Helper()
		u, _ := url.Parse(raw)
		dest := routes["https://"+u.Host] + u.RequestURI()
		res, e := client.Get(dest)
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
	if pending, err := a.disconnectMesh(context.Background(), "remove", "https://third.example.net"); err != nil || pending != 0 {
		t.Fatalf("mixed remove %d %v", pending, err)
	}
	raw, err = os.ReadFile(filepath.Join(dir, "cluster.json"))
	if err != nil || json.Unmarshal(raw, &state) != nil || len(state.Links) != 2 || len(d.clusterCompileOptions().Users) != 0 {
		t.Fatal("mixed removal left links")
	}

	const dest = "https://relocated.example.net"
	routes[dest] = cg
	if err := os.WriteFile(filepath.Join(root, "move"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	identity, _ := a.meshIdentity()
	peer, found := a.meshGet(state.Instance)
	if !found {
		t.Fatal("missing ClashGate identity")
	}
	if err := a.acceptAddress(context.Background(), identity, peer, dest); err != nil {
		t.Fatal(err)
	}
	movedLogin, err := a.openPeerSSO(context.Background(), dest)
	if err != nil || !strings.HasPrefix(movedLogin, dest+"/cluster-login?") || len(redeem(movedLogin).Cookies()) == 0 {
		t.Fatal("relocated ClashGate sign-in", err)
	}
}
