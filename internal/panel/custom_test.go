package panel

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/ClashGate/SingGate/internal/config"
)

func customFixture(t *testing.T) (*Server, config.Paths, customView, []byte) {
	t.Helper()
	s, p, _, _ := setupTestServer(t)
	st, e := config.LoadState(p)
	if e != nil {
		t.Fatal(e)
	}
	st.Settings.CertMode = config.CertModeManual
	st.Settings.ClashAPISecret = config.TokenHex(16)
	st.Settings.ClashAPIPort = 19090
	st.Live = nil
	st.Inbounds = nil
	st.LiveSources = []config.Source{{Name: "sample", ID: "one", Nodes: []config.Exit{{Type: "socks", Tag: "sample", Server: "192.0.2.17", Port: 1080, Username: config.TokenHex(4), Password: config.TokenHex(16)}}}}
	st.Sources = st.LiveSources
	st.LiveRouting = config.Routing{Groups: []config.RouteGroup{{Name: "office", Members: []string{"direct", "sample"}, Matches: []string{"example.org", "=one.example.org", "192.0.2.0/24"}}}}
	st.Routing = st.LiveRouting.Clone()
	if e = config.SaveState(p, st); e != nil {
		t.Fatal(e)
	}
	raw, e := config.CompileRoutedServer(p, st.Settings, st.Live, st.LiveSources, st.LiveRouting)
	if e != nil {
		t.Fatal(e)
	}
	raw = append(raw, '\n')
	if e = config.AtomicWrite(p.ConfigJSON, raw, 0640); e != nil {
		t.Fatal(e)
	}
	v, _, e := s.customView(st)
	if e != nil || !strings.Contains(v.Document, st.Sources[0].Nodes[0].Password) || strings.Contains(v.Document, "[managed]") {
		t.Fatal("editor did not show the real configuration")
	}
	return s, p, v, raw
}

func TestCustomTransaction(t *testing.T) {
	s, p, v, original := customFixture(t)
	edit := []byte(strings.Replace(strings.Replace(v.Document, `"default": "direct"`, `"default": "sample"`, 1), `"final": "direct"`, `"final": "sample"`, 1))
	verify := func(want []byte, active bool) customView {
		t.Helper()
		st, e := config.LoadState(p)
		if e != nil || st.CustomActive() != active || len(config.ComputePending(st)) > 0 || st.Routing.Final != "" {
			t.Fatal("mode isolation")
		}
		view, actual, e := s.customView(st)
		if e != nil || !bytes.Equal(actual, want) {
			t.Fatal("file not preserved")
		}
		return view
	}
	validate := s.ops.ValidateConfig
	s.ops.ValidateConfig = func(config.Paths, string) (string, error) { return "", errors.New("failed") }
	if s.switchCustom(v.Revision, false, edit) == nil {
		t.Fatal("failed validation accepted")
	}
	verify(original, false)
	s.ops.ValidateConfig = validate
	if core := os.Getenv("SINGGATE_TEST_CORE"); core != "" {
		s.ops.ValidateConfig = func(paths config.Paths, file string) (string, error) {
			paths.CoreBin = core
			return config.ValidateConfigFile(paths, file)
		}
	}
	if e := s.switchCustom(v.Revision, false, edit); e != nil {
		t.Fatal(e)
	}
	live, e := os.ReadFile(p.ConfigJSON)
	if e != nil || !bytes.Contains(live, []byte(`"default": "sample"`)) || !bytes.Contains(live, []byte(`"final": "sample"`)) {
		t.Fatal("custom not applied")
	}
	active := verify(live, true)
	if s.switchCustom(v.Revision, false, edit) == nil {
		t.Fatal("stale edit accepted")
	}
	reload := s.ops.ReloadCore
	s.ops.ReloadCore = func(config.Paths, []int) (string, error) { return "", errors.New("failed") }
	if s.switchCustom(active.Revision, true, nil) == nil {
		t.Fatal("reload failure accepted")
	}
	verify(live, true)
	s.ops.ReloadCore = reload
	if e := s.switchCustom(active.Revision, true, nil); e != nil {
		t.Fatal(e)
	}
	verify(original, false)
}

func TestCustomRestrictions(t *testing.T) {
	_, _, v, base := customFixture(t)
	for _, test := range [][2]string{
		{`"level": "warn"`, `"level":"debug"`}, {`"level": "warn"`, `"output":"file"`}, {`"level": "warn"`, `"level":"warn","level":"warn"`},
		{`"type": "local"`, `"type":"https"`}, {`"server_port": 1080`, `"server_port":1081`},
		{`"final": "direct"`, `"final":"unknown"`}, {`"final": "direct"`, `"final":"direct","rule_set":[{"type":"remote","tag":"test"}]`},
		{`"inbounds": []`, `"inbounds":[{"type":"tun"}]`}, {"127.0.0.1", "0.0.0.0"}, {`"default": "direct"`, `"default": "missing"`},
	} {
		edit := strings.Replace(v.Document, test[0], test[1], 1)
		if edit == v.Document {
			t.Fatalf("fixture missing %s", test[0])
		}
		if _, err := config.CustomCandidate(base, []byte(edit)); err == nil {
			t.Fatalf("accepted change to %s", test[0])
		}
	}
}

func TestCustomHTTP(t *testing.T) {
	s, p, pw, _ := setupTestServer(t)
	st, _ := config.LoadState(p)
	raw, e := config.CompileRoutedServer(p, st.Settings, st.Live, nil, st.LiveRouting)
	if e != nil || config.AtomicWrite(p.ConfigJSON, raw, 0640) != nil {
		t.Fatal("fixture")
	}
	c, csrf := loginTestUser(t, s, pw)
	post := func(path string, body any, want int) []byte {
		t.Helper()
		b, _ := json.Marshal(body)
		r := httptest.NewRequest("POST", path, bytes.NewReader(b))
		if want != 401 {
			r.AddCookie(c)
		}
		if want != 403 {
			r.Header.Set("X-CSRF-Token", csrf)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s: %d wanted %d", path, w.Code, want)
		}
		return w.Body.Bytes()
	}
	const endpoint = "/api/custom"
	read := map[string]string{"action": "read"}
	post(endpoint, read, 400)
	post("/api/settings", map[string]bool{"custom_server_enabled": true}, 200)
	post(endpoint, read, 401)
	post(endpoint, read, 403)
	view := func() customView {
		b := post(endpoint, read, 200)
		var result struct{ Custom customView }
		if json.Unmarshal(b, &result) != nil || bytes.Contains(b, []byte(st.Live[0].Password)) {
			t.Fatal("unmasked editor")
		}
		return result.Custom
	}
	v := view()
	edit := map[string]string{"action": "apply", "revision": v.Revision, "document": strings.Replace(v.Document, `"warn"`, `"error"`, 1)}
	post("/api/routing", map[string]string{"final": "direct"}, 200)
	post(endpoint, edit, 400)
	post("/api/discard", nil, 200)
	post(endpoint, edit, 200)
	for _, path := range []string{"/api/routing", "/api/client-routing", "/api/inbounds", "/api/outbounds", "/api/apply", "/api/discard", "/api/cert/domain", "/api/reset-sub"} {
		post(path, nil, 409)
	}
	active := view()
	if !active.Active {
		t.Fatal("mode not active")
	}
	post(endpoint, map[string]string{"action": "restore", "revision": active.Revision}, 200)
	post("/api/routing", map[string]string{"final": "direct"}, 200)
}

func TestCustomModeKeepsOneConfig(t *testing.T) {
	s, p, v, original := customFixture(t)
	var reloads int
	reload := s.ops.ReloadCore
	s.ops.ReloadCore = func(paths config.Paths, ports []int) (string, error) {
		reloads++
		return reload(paths, ports)
	}
	if e := s.switchCustom(v.Revision, false, nil); e != nil {
		t.Fatal(e)
	}
	if reloads != 0 {
		t.Fatal("entering custom reloaded the core")
	}
	got, e := os.ReadFile(p.ConfigJSON)
	if e != nil || !bytes.Equal(got, original) {
		t.Fatal("entering custom changed config.json")
	}
	st, e := config.LoadState(p)
	if e != nil || !st.CustomActive() || len(st.DefaultConfig) != 0 {
		t.Fatal("custom mode did not open on the same file")
	}
	view, _, e := s.customView(st)
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(view.Document, st.Sources[0].Nodes[0].Password) || strings.Contains(view.Document, "[managed]") {
		t.Fatal("editor did not show the real configuration")
	}
	edit := strings.Replace(view.Document, `"level": "warn"`, `"level": "debug"`, 1)
	if edit == view.Document {
		t.Fatal("fixture missing log level")
	}
	if _, err := config.CustomCandidate(original, []byte(edit)); err == nil {
		t.Fatal("old whitelist accepted the edit")
	}
	if e = s.switchCustom(view.Revision, false, []byte(edit)); e != nil {
		t.Fatal(e)
	}
	live, e := os.ReadFile(p.ConfigJSON)
	if e != nil || !bytes.Contains(live, []byte(`"level": "debug"`)) || bytes.Contains(live, []byte("[managed]")) {
		t.Fatal("validated edit was not saved")
	}
	if !bytes.Contains(live, []byte(st.Sources[0].Nodes[0].Password)) {
		t.Fatal("save dropped a real credential")
	}
	st, e = config.LoadState(p)
	if e != nil {
		t.Fatal(e)
	}
	view, _, e = s.customView(st)
	if e != nil {
		t.Fatal(e)
	}
	reloadsBeforeExit := reloads
	if e = s.switchCustom(view.Revision, true, nil); e != nil {
		t.Fatal(e)
	}
	if reloads != reloadsBeforeExit {
		t.Fatal("leaving custom reloaded the core")
	}
	after, e := os.ReadFile(p.ConfigJSON)
	if e != nil || !bytes.Equal(after, live) {
		t.Fatal("leaving custom changed config.json")
	}
	st, e = config.LoadState(p)
	if e != nil || st.CustomActive() || len(st.DefaultConfig) != 0 {
		t.Fatal("custom mode stayed open")
	}
}
