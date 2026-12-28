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
	edit := []byte(strings.Replace(v.Document, `"level": "warn"`, `"level": "debug"`, 1))
	if string(edit) == v.Document {
		t.Fatal("fixture missing log level")
	}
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
	if s.switchCustom(v.Revision, false, edit) == nil {
		t.Fatal("save accepted before custom mode")
	}
	verify(original, false)
	if e := s.switchCustom(v.Revision, false, nil); e != nil {
		t.Fatal(e)
	}
	opened := verify(original, true)
	validate := s.ops.ValidateConfig
	s.ops.ValidateConfig = func(config.Paths, string) (string, error) { return "", errors.New("failed") }
	if s.switchCustom(opened.Revision, false, edit) == nil {
		t.Fatal("failed validation accepted")
	}
	verify(original, true)
	s.ops.ValidateConfig = validate
	if core := os.Getenv("SINGGATE_TEST_CORE"); core != "" {
		s.ops.ValidateConfig = func(paths config.Paths, file string) (string, error) {
			paths.CoreBin = core
			return config.ValidateConfigFile(paths, file)
		}
	}
	if e := s.switchCustom(opened.Revision, false, edit); e != nil {
		t.Fatal(e)
	}
	live, e := os.ReadFile(p.ConfigJSON)
	if e != nil || !bytes.Contains(live, []byte(`"level": "debug"`)) || bytes.Contains(live, []byte("[managed]")) {
		t.Fatal("custom not applied")
	}
	active := verify(live, true)
	if s.switchCustom(opened.Revision, false, edit) == nil {
		t.Fatal("stale edit accepted")
	}
	verify(live, true)
	next := bytes.Replace(live, []byte(`"level": "debug"`), []byte(`"level": "info"`), 1)
	s.ops.ReloadCore = func(config.Paths, []int) (string, error) { return "", errors.New("failed") }
	s.ops.RestartCore = func() (string, error) { return "", nil }
	if s.switchCustom(active.Revision, false, next) == nil {
		t.Fatal("reload failure accepted")
	}
	verify(live, true)
	var reloads int
	s.ops.ReloadCore = func(config.Paths, []int) (string, error) {
		reloads++
		return "", nil
	}
	if e := s.switchCustom(active.Revision, true, nil); e != nil {
		t.Fatal(e)
	}
	if reloads != 0 {
		t.Fatal("leaving custom reloaded the core")
	}
	verify(live, false)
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
	off := post(endpoint, read, 400)
	if bytes.Contains(off, []byte(st.Live[0].Password)) {
		t.Fatal("custom read while off returned the configuration")
	}
	post("/api/settings", map[string]bool{"custom_server_enabled": true}, 200)
	post(endpoint, read, 401)
	post(endpoint, read, 403)
	view := func() customView {
		b := post(endpoint, read, 200)
		var result struct{ Custom customView }
		if json.Unmarshal(b, &result) != nil || !bytes.Contains(b, []byte(st.Live[0].Password)) || bytes.Contains(b, []byte("[managed]")) {
			t.Fatal("editor did not show the real configuration")
		}
		return result.Custom
	}
	v := view()
	if !v.Active {
		t.Fatal("mode not active")
	}
	edited := strings.Replace(v.Document, `"level": "warn"`, `"level": "error"`, 1)
	if edited == v.Document {
		t.Fatal("fixture missing log level")
	}
	edit := map[string]string{"action": "apply", "revision": v.Revision, "document": edited}
	for _, path := range []string{"/api/client-routing", "/api/apply", "/api/discard", "/api/reset-sub"} {
		post(path, nil, 409)
	}
	if got, err := os.ReadFile(p.ConfigJSON); err != nil || !bytes.Equal(got, raw) {
		t.Fatal("locked panel routes wrote config.json")
	}
	post(endpoint, edit, 200)
	live, err := os.ReadFile(p.ConfigJSON)
	if err != nil || !bytes.Contains(live, []byte(`"level": "error"`)) || bytes.Contains(live, []byte("[managed]")) {
		t.Fatal("validated edit was not saved")
	}
	active := view()
	if !active.Active {
		t.Fatal("mode not active")
	}
	post(endpoint, map[string]string{"action": "restore", "revision": active.Revision}, 200)
	after, err := os.ReadFile(p.ConfigJSON)
	if err != nil || !bytes.Equal(after, live) {
		t.Fatal("leaving custom mode changed config.json")
	}
	post("/api/routing", map[string]string{"final": "direct"}, 200)
}

func TestCustomLockDirection(t *testing.T) {
	s, p, pw, _ := setupTestServer(t)
	const original = "{}\n"
	if e := config.AtomicWrite(p.ConfigJSON, []byte(original), 0640); e != nil {
		t.Fatal(e)
	}
	c, csrf := loginTestUser(t, s, pw)
	post := func(path string, body any) (int, map[string]any) {
		t.Helper()
		return postJSON(t, s, c, csrf, path, body)
	}
	rejected := func(body any) {
		t.Helper()
		status, res := post("/api/custom", body)
		if status < 400 || res["ok"] == true || res["code"] == CodeCustomLocked {
			t.Fatalf("custom api while off: %d %v", status, res)
		}
	}
	rejected(map[string]string{"action": "read"})
	rejected(map[string]string{"action": "apply", "revision": "x", "document": "{}"})
	if got, e := os.ReadFile(p.ConfigJSON); e != nil || string(got) != original {
		t.Fatalf("rejected custom write changed config.json: %q %v", got, e)
	}
	status, res := post("/api/settings", map[string]bool{"custom_server_enabled": true})
	if status != 200 || res["ok"] != true {
		t.Fatalf("settings toggle: %d %v", status, res)
	}
	if got, e := os.ReadFile(p.ConfigJSON); e != nil || string(got) != original {
		t.Fatalf("turning custom on rewrote config.json: %q %v", got, e)
	}
	status, res = post("/api/routing", map[string]string{"final": "direct"})
	if status == 409 || res["code"] == CodeCustomLocked {
		t.Fatalf("routing while custom is on: %d %v", status, res)
	}
	status, res = post("/api/cert/mode", map[string]string{"mode": "nope"})
	if status == 409 || res["code"] == CodeCustomLocked {
		t.Fatalf("certificate while custom is on: %d %v", status, res)
	}
}

func TestCustomBusyReportsCertTask(t *testing.T) {
	s, p, v, original := customFixture(t)
	if e := s.switchCustom(v.Revision, false, nil); e != nil {
		t.Fatal(e)
	}
	st, e := config.LoadState(p)
	if e != nil {
		t.Fatal(e)
	}
	view, _, e := s.customView(st)
	if e != nil {
		t.Fatal(e)
	}
	edit := []byte(strings.Replace(view.Document, `"level": "warn"`, `"level": "debug"`, 1))
	if string(edit) == view.Document {
		t.Fatal("fixture missing log level")
	}
	s.certTaskMu.Lock()
	s.certTask = certTaskState{running: true, action: "mode"}
	s.certTaskMu.Unlock()
	for name, run := range map[string]func() error{
		"save":    func() error { return s.saveCustom(view.Revision, edit) },
		"reset":   func() error { return s.resetCustom(view.Revision) },
		"restore": func() error { return s.switchCustom(view.Revision, true, nil) },
	} {
		var ve *config.ValidationError
		if err := run(); !errors.As(err, &ve) || ve.Code != CodeCertTaskRunning {
			t.Errorf("%s during cert task = %v; want %s", name, err, CodeCertTaskRunning)
		}
	}
	if got, e := os.ReadFile(p.ConfigJSON); e != nil || !bytes.Equal(got, original) {
		t.Fatal("busy custom mutation changed config.json")
	}
}

func TestCustomResetKeepsMode(t *testing.T) {
	s, p, v, original := customFixture(t)
	var reloads int
	reload := s.ops.ReloadCore
	s.ops.ReloadCore = func(paths config.Paths, ports []int) (string, error) {
		reloads++
		return reload(paths, ports)
	}
	if s.resetCustom(v.Revision) == nil {
		t.Fatal("reset accepted while custom mode is off")
	}
	if reloads != 0 {
		t.Fatal("rejected reset reloaded the core")
	}
	got, e := os.ReadFile(p.ConfigJSON)
	if e != nil || !bytes.Equal(got, original) {
		t.Fatal("rejected reset changed config.json")
	}
	if e = s.switchCustom(v.Revision, false, nil); e != nil {
		t.Fatal(e)
	}
	if reloads != 0 {
		t.Fatal("opening custom mode reloaded the core")
	}
	st, e := config.LoadState(p)
	if e != nil || !st.CustomActive() {
		t.Fatal("custom mode did not open")
	}
	view, _, e := s.customView(st)
	if e != nil {
		t.Fatal(e)
	}
	edited := strings.Replace(view.Document, `"level": "warn"`, `"level": "debug"`, 1)
	if edited == view.Document {
		t.Fatal("fixture missing log level")
	}
	if e = s.switchCustom(view.Revision, false, []byte(edited)); e != nil {
		t.Fatal(e)
	}
	if reloads != 1 {
		t.Fatal("save did not reload the core")
	}
	st, e = config.LoadState(p)
	if e != nil || !st.CustomActive() || !st.ManualConfig {
		t.Fatal("save did not keep the hand edit in custom mode")
	}
	view, _, e = s.customView(st)
	if e != nil {
		t.Fatal(e)
	}
	reloads = 0
	if e = s.resetCustom(view.Revision); e != nil {
		t.Fatal(e)
	}
	if reloads != 1 {
		t.Fatalf("reset reloaded the core %d times", reloads)
	}
	st, e = config.LoadState(p)
	if e != nil || !st.CustomActive() || st.ManualConfig {
		t.Fatal("reset closed custom mode")
	}
	compiled, e := config.CompileRoutedServer(p, st.Settings, st.Inbounds, st.Sources, st.Routing, s.clusterCompileOptions())
	if e != nil {
		t.Fatal(e)
	}
	got, e = os.ReadFile(p.ConfigJSON)
	if e != nil || !bytes.Equal(got, compiled) || bytes.Contains(got, []byte(`"level": "debug"`)) {
		t.Fatalf("reset did not write the panel config: %s", got)
	}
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

func TestLeaveCustomModeWithPendingDraft(t *testing.T) {
	s, p, _, _ := setupTestServer(t)
	const original = "{}\n"
	if e := config.AtomicWrite(p.ConfigJSON, []byte(original), 0640); e != nil {
		t.Fatal(e)
	}
	st, e := config.LoadState(p)
	if e != nil {
		t.Fatal(e)
	}
	st.Inbounds[0].Name = "Hysteria2-draft"
	if e = config.SaveState(p, st); e != nil {
		t.Fatal(e)
	}
	if len(config.ComputePending(st)) == 0 {
		t.Fatal("fixture has no draft")
	}
	if _, e = s.setCustomMode(true); e == nil {
		t.Fatal("entered custom mode with a pending draft")
	}
	st, e = config.LoadState(p)
	if e != nil || st.CustomActive() || st.Inbounds[0].Name != "Hysteria2-draft" {
		t.Fatal("rejected enter changed custom mode or the draft")
	}
	st.Settings.CustomServerEnabled = true
	if e = config.SaveState(p, st); e != nil {
		t.Fatal(e)
	}
	s.stateMu.Lock()
	applyErr := s.applyDraft()
	s.stateMu.Unlock()
	if code, _, ok := applyErrorInfo(applyErr); !ok || code != CodeCustomLocked {
		t.Fatalf("panel apply while custom = %v", applyErr)
	}
	if _, e = s.callMCPTool("apply_config", nil); e == nil {
		t.Fatal("MCP apply while custom")
	}
	if got, e := os.ReadFile(p.ConfigJSON); e != nil || string(got) != original {
		t.Fatalf("apply wrote config.json while custom mode was on: %q %v", got, e)
	}
	if _, e = s.setCustomMode(false); e != nil {
		t.Fatal(e)
	}
	if got, e := os.ReadFile(p.ConfigJSON); e != nil || string(got) != original {
		t.Fatalf("leaving custom mode wrote config.json: %q %v", got, e)
	}
	st, e = config.LoadState(p)
	if e != nil || st.CustomActive() || len(config.ComputePending(st)) == 0 || st.Inbounds[0].Name != "Hysteria2-draft" {
		t.Fatalf("draft was not kept after leaving custom mode: %+v %v", st, e)
	}
}
