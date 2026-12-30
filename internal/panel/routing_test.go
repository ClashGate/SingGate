package panel

import (
	"bytes"
	"errors"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/ClashGate/SingGate/internal/config"
)

// Only use a real core when explicitly selected. Never start a service.
func routingFixture(t *testing.T, endpoint string) (*Server, config.Paths, func(string, string, int), string) {
	t.Helper()
	s, p, pw, token := setupTestServer(t)
	st, err := config.LoadState(p)
	if err != nil {
		t.Fatal(err)
	}
	st.Settings.CertMode = config.CertModeManual
	st.Inbounds = nil
	st.Live = nil
	if err = config.SaveState(p, st); err != nil {
		t.Fatal(err)
	}
	c, csrf := loginTestUser(t, s, pw)
	post := func(path, body string, want int) {
		t.Helper()
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		if want != 401 {
			r.AddCookie(c)
		}
		if want != 403 {
			r.Header.Set("X-CSRF-Token", csrf)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s status %d, want %d", path, w.Code, want)
		}
	}
	post(endpoint, "{}", 401)
	post(endpoint, "{}", 403)
	for _, bad := range []string{"null", "{} {}", "{\"url\":\"https://example.org\"}", `{"final":"missing"}`, strings.Repeat(" ", 1<<19) + "{}"} {
		post(endpoint, bad, 400)
	}
	return s, p, post, token
}
func TestServerRouting(t *testing.T) {
	const path = "/api/routing"
	s, p, post, _ := routingFixture(t, path)
	post("/api/outbounds", `{"name":"sample","raw":"{\"type\":\"socks\",\"tag\":\"sample\",\"server\":\"192.0.2.17\",\"server_port\":1080}"}`, 200)
	post(path, `{"groups":[{"name":"office","members":["sample","direct"],"matches":["=app.example.org","192.0.2.0/24"]},{"name":"ai","members":["sample"],"rule_sets":["openai"]},{"name":"general","members":["direct"],"matches":["example.org"]}],"final":"general"}`, 200)
	st, err := config.LoadState(p)
	if err != nil || len(st.LiveRouting.Groups) != 0 || len(st.Routing.Groups) != 3 {
		t.Fatal("draft isolation")
	}
	post("/api/outbounds/"+st.Sources[0].ID+"/delete", "{}", 400)
	checked := false
	s.ops.ValidateConfig = func(paths config.Paths, file string) (string, error) {
		b, e := os.ReadFile(file)
		if e != nil || bytes.Contains(b, []byte("certificate_providers")) || !bytes.Contains(b, []byte("192.0.2.17")) || !bytes.Contains(b, []byte(`"type": "inline"`)) ||
			!bytes.Contains(b, []byte("policy-set-openai")) || !bytes.Contains(b, []byte("https://raw.githubusercontent.com/SagerNet/sing-geosite/rule-set/geosite-openai.srs")) ||
			!bytes.Contains(b, []byte(`"default_http_client": "singgate-rule-set"`)) ||
			bytes.Index(b, []byte("policy-office")) >= bytes.Index(b, []byte("policy-general")) {
			t.Fatal("unexpected server config")
		}
		if core := os.Getenv("SINGGATE_TEST_CORE"); core != "" {
			paths.CoreBin = core
			if msg, e := config.ValidateConfigFile(paths, file); e != nil {
				t.Fatalf("check: %v %s", e, msg)
			}
			t.Log("sing-box check passed for server")
		}
		checked = true
		return "", nil
	}
	post("/api/apply", "{}", 200)
	if !checked {
		t.Fatal("validation skipped")
	}
	post(path, "{}", 200)
	before, _ := os.ReadFile(p.ConfigJSON)
	s.ops.ValidateConfig = func(config.Paths, string) (string, error) { return "", errors.New("fixture failure") }
	post("/api/apply", "{}", 400)
	after, _ := os.ReadFile(p.ConfigJSON)
	if !bytes.Equal(before, after) {
		t.Fatal("changed config on failed validation")
	}
	post("/api/discard", "{}", 200)
	st, err = config.LoadState(p)
	if err != nil || st.Routing.Final != "general" || len(config.ComputePending(st)) != 0 {
		t.Fatal("discard did not restore routing")
	}
}

func TestClientRoutingIsFixed(t *testing.T) {
	const path = "/api/client-routing"
	s, p, post, token := routingFixture(t, path)
	st, err := config.LoadState(p)
	if err != nil {
		t.Fatal(err)
	}
	st.Inbounds = []config.Inbound{{Kind: config.ProtoMixed, ID: "local", Name: "office", Port: 1080, Username: config.TokenHex(8), Password: config.TokenHex(12)}}
	st.Live = config.CloneInbounds(st.Inbounds)
	if err = config.SaveState(p, st); err != nil {
		t.Fatal(err)
	}
	sub := func() []byte {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest("GET", "/sub/"+token+"/singbox.json", nil))
		if w.Code != 200 {
			t.Fatal("subscription failed")
		}
		return w.Body.Bytes()
	}
	original := sub()
	if !bytes.Contains(original, []byte("ACL4SSR_ChinaDomain_singbox.srs")) {
		t.Fatal("default regional policy missing")
	}
	post(path, `{"groups":[{"name":"office","members":["direct","proxy"],"matches":["example.org"]}],"disable_regional":true,"final":"office"}`, 400)
	if !bytes.Equal(original, sub()) {
		t.Fatal("rejected client routing changed subscription")
	}
	st, err = config.LoadState(p)
	if err != nil || len(config.ComputePending(st)) > 0 || len(st.LiveRouting.Groups) > 0 ||
		st.ClientRouting.DisableRegional || len(st.ClientRouting.Groups) > 0 || st.ClientRouting.Final != "" ||
		st.LiveClientRouting.DisableRegional || len(st.LiveClientRouting.Groups) > 0 || st.LiveClientRouting.Final != "" {
		t.Fatal("rejected client routing changed state")
	}
}

func TestServerRoutingDirectOnlyApply(t *testing.T) {
	s, p, post, _ := routingFixture(t, "/api/routing")
	if err := config.PrepareServerRuleSets(p); err != nil {
		t.Fatal(err)
	}
	if core := os.Getenv("SINGGATE_TEST_CORE"); core != "" {
		s.ops.ValidateConfig = func(paths config.Paths, file string) (string, error) {
			paths.CoreBin = core
			return config.ValidateConfigFile(paths, file)
		}
	}
	post("/api/routing", `{"groups":[
		{"name":"国内直连","members":["direct"],"rule_sets":["cn-domain","cn-ip"]},
		{"name":"广告拦截","members":["direct"],"rule_sets":["ads"]},
		{"name":"AI","members":["direct"],"rule_sets":["openai","google"]}
	],"final":"direct"}`, 200)
	post("/api/apply", "{}", 200)
	st, err := config.LoadState(p)
	if err != nil || len(st.Sources) != 0 || len(st.LiveRouting.Groups) != 3 {
		t.Fatalf("expected three applied groups without external outbounds: %v", err)
	}
}

func TestRoutingRejectsStalePanelDraft(t *testing.T) {
	s, p, pw, _ := setupTestServer(t)
	c, csrf := loginTestUser(t, s, pw)
	base := s.buildClientState(csrf).RoutingRevision
	if base == "" {
		t.Fatal("missing routing revision")
	}
	save := func(revision, final string, status int, code string) {
		t.Helper()
		got, res := postJSON(t, s, c, csrf, "/api/routing", map[string]string{"revision": revision, "final": final})
		if got != status || res["code"] != code {
			t.Fatalf("routing: %d %v", got, res["code"])
		}
	}
	save(base, "reject", 200, CodeOK)
	save(base, "direct", 400, CodeRoutingChanged)
	st, err := config.LoadState(p)
	if err != nil || st.Routing.Final != "reject" {
		t.Fatal("stale write replaced the newer draft", err)
	}
	save(s.buildClientState(csrf).RoutingRevision, "direct", 200, CodeOK)
}
