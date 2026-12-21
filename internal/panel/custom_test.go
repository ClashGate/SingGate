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
	if e != nil || strings.Contains(v.Document, st.Settings.ClashAPISecret) || strings.Contains(v.Document, st.Sources[0].Nodes[0].Password) {
		t.Fatal("editor redaction failed")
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
	seedLegacy(t, p, original, edit)
	legacy, _ := config.LoadState(p)
	active, live, e := s.customView(legacy)
	if e != nil {
		t.Fatal(e)
	}
	validate := s.ops.ValidateConfig
	s.ops.ValidateConfig = func(config.Paths, string) (string, error) { return "", errors.New("failed") }
	if s.restoreDefault(active.Revision) == nil {
		t.Fatal("validation failure accepted")
	}
	verify(live, true)
	s.ops.ValidateConfig = validate
	if core := os.Getenv("SINGGATE_TEST_CORE"); core != "" {
		s.ops.ValidateConfig = func(paths config.Paths, file string) (string, error) {
			paths.CoreBin = core
			return config.ValidateConfigFile(paths, file)
		}
	}
	if s.restoreDefault(v.Revision) == nil {
		t.Fatal("stale revision accepted")
	}
	reload := s.ops.ReloadCore
	s.ops.ReloadCore = func(config.Paths, []int) (string, error) { return "", errors.New("failed") }
	if s.restoreDefault(active.Revision) == nil {
		t.Fatal("reload failure accepted")
	}
	verify(live, true)
	s.ops.ReloadCore = reload
	if e := s.restoreDefault(active.Revision); e != nil {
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
	post(endpoint, edit, 400)
	if view().Active {
		t.Fatal("enabled custom mode")
	}
	seedLegacy(t, p, raw, []byte(edit["document"]))
	edit["revision"] = view().Revision
	edit["document"] = v.Document
	post(endpoint, edit, 400)
	if view().Document != strings.Replace(v.Document, `"warn"`, `"error"`, 1) {
		t.Fatal("legacy configuration changed")
	}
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

func seedLegacy(t *testing.T, p config.Paths, base, edit []byte) {
	t.Helper()
	st, e := config.LoadState(p)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := config.CustomCandidate(base, edit)
	if e != nil {
		t.Fatal(e)
	}
	st.DefaultConfig = base
	if config.SaveState(p, st) != nil || config.AtomicWrite(p.ConfigJSON, raw, 0640) != nil {
		t.Fatal("seed legacy")
	}
}
