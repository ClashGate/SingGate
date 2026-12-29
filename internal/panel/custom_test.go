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
	v, err := editorView(st)
	if err != nil {
		t.Fatal(err)
	}
	return s, p, v, raw
}

func TestCustomTransaction(t *testing.T) {
	s, p, v, original := customFixture(t)
	edit := []byte(`{"log":{"level":"debug"}}`)
	if s.saveCustom(t.Context(), v.Revision, edit) == nil {
		t.Fatal("accepted while disabled")
	}
	if _, err := s.setCustomMode(true); err != nil {
		t.Fatal(err)
	}
	v, _ = s.readCustom()
	edit = []byte(strings.Replace(v.Document, `"level": "warn"`, `"level": "debug"`, 1))
	if !strings.Contains(v.Document, "office") || s.saveCustom(t.Context(), v.Revision, edit) != nil {
		t.Fatal("initial save")
	}
	if s.saveCustom(t.Context(), v.Revision, []byte("{}")) == nil {
		t.Fatal("stale save")
	}
	check := func() {
		t.Helper()
		raw, _ := os.ReadFile(p.ConfigJSON)
		st, _ := config.LoadState(p)
		if !bytes.Equal(raw, original) || st.CustomDraft == nil || st.Settings.LiveFragment != "" {
			t.Fatal("live changed or draft lost")
		}
	}
	check()
	validate, reload := s.ops.ValidateConfig, s.ops.ReloadCore
	s.ops.ValidateConfig = func(config.Paths, string) (string, error) { return "", errors.New("invalid") }
	if s.applyManagedDraft(applyPanel) == nil {
		t.Fatal("validation failure ignored")
	}
	check()
	s.ops.ValidateConfig = validate
	s.ops.ReloadCore = func(config.Paths, []int) (string, error) { return "", errors.New("failed") }
	s.ops.RestartCore = func() (string, error) { return "", nil }
	if s.applyManagedDraft(applyPanel) == nil {
		t.Fatal("reload failure ignored")
	}
	check()
	s.ops.ReloadCore = reload
	if err := s.applyManagedDraft(applyPanel); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(p.ConfigJSON)
	st, _ := config.LoadState(p)
	if st.ManualConfig || st.CustomDraft != nil || !bytes.Contains(raw, []byte(`"level": "debug"`)) || !bytes.Contains(raw, []byte(st.Sources[0].Nodes[0].Password)) {
		t.Fatal("apply failed")
	}
	v, _ = s.readCustom()
	if s.saveCustom(t.Context(), v.Revision, []byte(strings.Replace(v.Document, `"level": "debug"`, `"level": "warn"`, 1))) != nil || s.applyManagedDraft(applyPanel) != nil {
		t.Fatal("reset")
	}
	raw, _ = os.ReadFile(p.ConfigJSON)
	if !bytes.Contains(raw, []byte(`"level": "warn"`)) {
		t.Fatal("reset didn't restore managed default")
	}
}

func TestLegacyRequiresExplicitReplacement(t *testing.T) {
	s, p, _, old := customFixture(t)
	st, _ := config.LoadState(p)
	st.ManualConfig = true
	st.Settings.CustomServerEnabled = true
	if err := config.SaveState(p, st); err != nil {
		t.Fatal(err)
	}
	if s.applyManagedDraft(applyLegacy) == nil {
		t.Fatal("missing replacement draft")
	}
	v, _ := s.readCustom()
	if s.saveCustom(t.Context(), v.Revision, []byte(v.Document)) != nil || s.applyManagedDraft(applyPanel) == nil {
		t.Fatal("missing confirmation")
	}
	if err := s.applyManagedDraft(applyLegacy); err != nil {
		t.Fatal(err)
	}
	backup, err := os.ReadFile(p.ConfigJSON + ".before-fragments")
	if err != nil || !bytes.Equal(backup, old) {
		t.Fatal("missing backup")
	}
}

func TestCustomRestrictions(t *testing.T) {
	_, _, _, base := customFixture(t)
	v := customView{Document: string(base)}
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
	b := post(endpoint, read, 200)
	var result struct{ Custom customView }
	if json.Unmarshal(b, &result) != nil || !strings.Contains(result.Custom.Document, st.Inbounds[0].Name) || bytes.Contains(b, []byte(st.Live[0].Password)) {
		t.Fatal("editor exposed config")
	}
	save := map[string]string{"action": "save", "revision": result.Custom.Revision, "document": string(raw)}
	post(endpoint, save, 400)
	save["document"] = strings.Replace(result.Custom.Document, `"level": "warn"`, `"level": "info"`, 1)
	post(endpoint, save, 200)
	post(endpoint, save, 400)
	r := httptest.NewRequest("GET", "/config/server.json", nil)
	r.AddCookie(c)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 200 || !bytes.Equal(raw, w.Body.Bytes()) {
		t.Fatal("read-only live view changed")
	}
	post("/api/discard", map[string]any{}, 200)
	st, _ = config.LoadState(p)
	if st.CustomDraft != nil {
		t.Fatal("draft remained after discard")
	}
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
	s, _, _, _ := customFixture(t)
	if _, e := s.setCustomMode(true); e != nil {
		t.Fatal(e)
	}
	view, _ := s.readCustom()
	s.certTaskMu.Lock()
	s.certTask = certTaskState{running: true, action: "mode"}
	s.certTaskMu.Unlock()
	var ve *config.ValidationError
	if err := s.saveCustom(t.Context(), view.Revision, []byte("{}")); !errors.As(err, &ve) || ve.Code != CodeCertTaskRunning {
		t.Fatalf("cert busy: %v", err)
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
	if _, e = s.setCustomMode(true); e != nil {
		t.Fatal(e)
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

func TestCustomAndPanelShareDraft(t *testing.T) {
	s, p, _, old := customFixture(t)
	st, _ := config.LoadState(p)
	st.Settings.CustomServerEnabled = true
	st.Inbounds = []config.Inbound{{ID: "id1", Kind: config.ProtoHysteria2, Name: "Original", Port: 28765, Password: "keep-me"}}
	st.Live = config.CloneInbounds(st.Inbounds)
	if err := config.SaveState(p, st); err != nil {
		t.Fatal(err)
	}
	v, err := s.readCustom()
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.NewReplacer("Original", "Updated", "192.0.2.17", "192.0.2.18", "example.org", "example.com").Replace(v.Document)
	if err = s.saveCustom(t.Context(), v.Revision, []byte(edited)); err != nil {
		t.Fatal(err)
	}
	current := s.buildClientState("csrf")
	if current.Inbounds[0].Name != "Updated" || current.Sources[0].Nodes[0].Endpoint != "192.0.2.18:1080" || current.Routing.Groups[0].Matches[0] != "example.com" || current.PendingCount != 3 {
		t.Fatalf("panel does not reflect all edits: %+v", current.PendingItems)
	}
	raw, _ := os.ReadFile(p.ConfigJSON)
	if !bytes.Equal(raw, old) {
		t.Fatal("draft modified live file")
	}
	v, err = s.readCustom()
	if err != nil || v.Revision != current.CustomRevision {
		t.Fatal("revision mismatch", err)
	}
	st, _ = config.LoadState(p)
	st.Inbounds[0].Name = "FromPanel"
	if err = config.SaveState(p, st); err != nil {
		t.Fatal(err)
	}
	var ve *config.ValidationError
	if err = s.saveCustom(t.Context(), v.Revision, []byte(edited)); !errors.As(err, &ve) || ve.Code != CodeCustomStale {
		t.Fatal("concurrent edit overwritten", err)
	}
	v, err = s.readCustom()
	if err != nil || !strings.Contains(v.Document, "FromPanel") {
		t.Fatal("panel edit not visible in editor")
	}
	if err = s.applyManagedDraft(applyPanel); err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile(p.ConfigJSON)
	if err != nil {
		t.Fatal(err)
	}
	for _, term := range []string{"FromPanel", "keep-me", "192.0.2.18", "example.com"} {
		if !bytes.Contains(raw, []byte(term)) {
			t.Fatal("missing applied value", term)
		}
	}
}
