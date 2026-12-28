package panel

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
	"github.com/ClashGate/SingGate/internal/update"
	"github.com/ClashGate/SingGate/internal/version"
)

func postJSON(t *testing.T, srv *Server, cookie *http.Cookie, csrf, url string, body any) (int, map[string]any) {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, url, bytes.NewReader(raw))
	req.AddCookie(cookie)
	req.Header.Set("X-CSRF-Token", csrf)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func getJSON(t *testing.T, srv *Server, cookie *http.Cookie, url string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, url, nil)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestUpdateCodesAreRegistered(t *testing.T) {
	known := map[string]bool{}
	for _, c := range AllMessageCodes {
		known[c] = true
	}
	for _, c := range []string{
		update.CodeCheckFailed, update.CodeCoreAssetMissing, update.CodeCoreDownloadFailed,
		update.CodeCoreBinaryBroken, update.CodeCoreTooOld, update.CodeCoreCheckFailed,
		update.CodeCoreRestartFailed, update.CodePanelAssetMissing,
	} {
		if !known[c] {
			t.Errorf("update code %q missing from AllMessageCodes (and i18n.ts API_MESSAGES)", c)
		}
	}
}

func TestSettingsAutoUpdateToggle(t *testing.T) {
	srv, p, pw, _ := setupTestServer(t)
	cookie, csrf := loginTestUser(t, srv, pw)

	code, out := postJSON(t, srv, cookie, csrf, "/api/settings", map[string]any{"auto_update": true})
	if code != http.StatusOK || out["code"] != CodeSettingsSaved {
		t.Fatalf("settings save: %d %v", code, out)
	}
	st, err := config.LoadState(p)
	if err != nil || !st.Settings.AutoUpdate {
		t.Fatalf("auto_update not persisted: %v %+v", err, st.Settings)
	}
	state, _ := out["state"].(map[string]any)
	settings, _ := state["settings"].(map[string]any)
	if settings["auto_update"] != true {
		t.Fatalf("state.settings.auto_update not true: %v", settings)
	}

	code, out = postJSON(t, srv, cookie, csrf, "/api/settings", map[string]any{})
	if code != http.StatusBadRequest {
		t.Fatalf("empty settings body must be rejected, got %d %v", code, out)
	}

	code, out = postJSON(t, srv, cookie, csrf, "/api/settings", map[string]any{"custom_server_enabled": true})
	if code != http.StatusOK || out["code"] != CodeSettingsSaved {
		t.Fatalf("advanced feature enable: %d %v", code, out)
	}
	st, err = config.LoadState(p)
	if err != nil || !st.Settings.CustomServerEnabled {
		t.Fatalf("custom_server_enabled not persisted: %v %+v", err, st.Settings)
	}
	state, _ = out["state"].(map[string]any)
	if state["custom_server_enabled"] != true {
		t.Fatalf("state.custom_server_enabled not true: %v", state)
	}
}

func TestClusterNodeNameSetting(t *testing.T) {
	srv, p, pw, _ := setupTestServer(t)
	cookie, csrf := loginTestUser(t, srv, pw)

	code, out := postJSON(t, srv, cookie, csrf, "/api/settings", map[string]any{"node_name": "  lab-01  "})
	if code != http.StatusOK || out["code"] != CodeSettingsSaved {
		t.Fatalf("save node name: %d %v", code, out)
	}
	st, err := config.LoadState(p)
	if err != nil || st.Settings.NodeName != "lab-01" {
		t.Fatalf("node name not persisted: %v %+v", err, st.Settings.NodeName)
	}
	code, out = postJSON(t, srv, cookie, csrf, "/api/settings", map[string]any{"node_name": "DIRECT"})
	if code != http.StatusBadRequest || out["code"] != CodeClusterNodeNameInvalid {
		t.Fatalf("invalid node name: %d %v", code, out)
	}
}

func TestCheckUpdateReportsNewerRelease(t *testing.T) {
	srv, _, pw, _ := setupTestServer(t)
	cookie, csrf := loginTestUser(t, srv, pw)

	srv.ops.CheckPanelLatest = func() (string, error) { return "99.01", nil }
	code, out := postJSON(t, srv, cookie, csrf, "/api/check-update", nil)
	if code != http.StatusOK || out["code"] != CodePanelUpdateAvailable || out["update_available"] != true {
		t.Fatalf("check-update newer: %d %v", code, out)
	}
	state, _ := out["state"].(map[string]any)
	updates, _ := state["updates"].(map[string]any)
	panelSlot, _ := updates["panel"].(map[string]any)
	if panelSlot["has_update"] != true || panelSlot["latest"] != "99.01" {
		t.Fatalf("panel slot not recorded: %v", panelSlot)
	}

	srv.ops.CheckPanelLatest = func() (string, error) { return version.Version, nil }
	_, out = postJSON(t, srv, cookie, csrf, "/api/check-update", nil)
	if out["code"] != CodePanelUpToDate || out["update_available"] != false {
		t.Fatalf("check-update same version: %v", out)
	}

	srv.ops.CheckPanelLatest = func() (string, error) { return "", errors.New("dial tcp: no route") }
	code, out = postJSON(t, srv, cookie, csrf, "/api/check-update", nil)
	if code != http.StatusBadRequest || out["code"] != CodeUpdateCheckFailed {
		t.Fatalf("check-update failure: %d %v", code, out)
	}
}

func TestUpgradeStartAndStatus(t *testing.T) {
	srv, p, pw, _ := setupTestServer(t)
	cookie, csrf := loginTestUser(t, srv, pw)

	started := 0
	srv.ops.StartUpgrade = func(pp config.Paths) error {
		started++
		raw := []byte(`{"state":"running","rc":0,"started_at":` + jsonInt(time.Now().Unix()) + `}`)
		return config.AtomicWrite(pp.UpgradeStatusJSON, raw, 0o600)
	}
	code, out := postJSON(t, srv, cookie, csrf, "/api/upgrade", nil)
	if code != http.StatusOK || out["code"] != CodeUpgradeStarted || started != 1 {
		t.Fatalf("upgrade start: %d %v", code, out)
	}
	// A second click while it runs is refused.
	code, out = postJSON(t, srv, cookie, csrf, "/api/upgrade", nil)
	if code != http.StatusBadRequest || out["code"] != CodeUpgradeRunning || started != 1 {
		t.Fatalf("upgrade while running: %d %v", code, out)
	}
	_, st := getJSON(t, srv, cookie, "/api/upgrade-status")
	if st["state"] != "running" || st["version"] != version.Version {
		t.Fatalf("upgrade-status running: %v", st)
	}

	done := []byte(`{"state":"done","rc":0,"started_at":` + jsonInt(time.Now().Unix()-5) + `,"finished_at":` + jsonInt(time.Now().Unix()) + `}`)
	if err := config.AtomicWrite(p.UpgradeStatusJSON, done, 0o600); err != nil {
		t.Fatal(err)
	}
	update.MarkCoreFailed(p, "download failed")
	_, st = getJSON(t, srv, cookie, "/api/upgrade-status")
	if st["state"] != "done" || st["core_failed"] != true {
		t.Fatalf("upgrade-status done with core failure: %v", st)
	}
}

func TestCoreUpdateBackgroundTask(t *testing.T) {
	srv, _, pw, _ := setupTestServer(t)
	cookie, csrf := loginTestUser(t, srv, pw)

	srv.ops.UpdateCore = func(_ config.Paths, swap sync.Locker) (update.CoreResult, error) {
		if swap == nil {
			return update.CoreResult{}, errors.New("swap lock must be passed")
		}
		return update.CoreResult{Changed: true, From: "1.14.9", To: "1.14.10"}, nil
	}
	code, out := postJSON(t, srv, cookie, csrf, "/api/core/update", nil)
	if code != http.StatusOK || out["running"] != true || out["code"] != CodeCoreUpdateStarted {
		t.Fatalf("core update start: %d %v", code, out)
	}

	deadline := time.Now().Add(3 * time.Second)
	for {
		_, task := getJSON(t, srv, cookie, "/api/core/task")
		if task["done"] == true {
			if task["ok"] != true || task["code"] != CodeCoreUpdated {
				t.Fatalf("core task result: %v", task)
			}
			params, _ := task["params"].(map[string]any)
			if params["to"] != "1.14.10" || task["state"] == nil {
				t.Fatalf("core task payload: %v", task)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("core task did not finish: %v", task)
		}
		time.Sleep(20 * time.Millisecond)
	}

	srv.ops.UpdateCore = func(config.Paths, sync.Locker) (update.CoreResult, error) {
		return update.CoreResult{}, &update.Error{Code: update.CodeCoreAssetMissing, Params: map[string]any{"version": "1.14.10", "arch": "amd64"}}
	}
	postJSON(t, srv, cookie, csrf, "/api/core/update", nil)
	deadline = time.Now().Add(3 * time.Second)
	for {
		_, task := getJSON(t, srv, cookie, "/api/core/task")
		if task["done"] == true && task["code"] == CodeCoreAssetMissing {
			if task["ok"] != false {
				t.Fatalf("failed core task must report ok=false: %v", task)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("failing core task did not finish: %v", task)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func jsonInt(n int64) string {
	raw, _ := json.Marshal(n)
	return string(raw)
}

func TestSwitchChannelRequiresExplicitTarget(t *testing.T) {
	srv, _, pw, _ := setupTestServer(t)
	cookie, csrf := loginTestUser(t, srv, pw)
	var channel string
	srv.ops.StartChannel = func(_ config.Paths, target string) error { channel = target; return nil }
	srv.ops.StartUpgrade = func(config.Paths) error { t.Fatal("normal upgrade invoked"); return nil }
	for _, target := range []string{"stable", "other", "test"} {
		status, _ := postJSON(t, srv, cookie, csrf, "/api/upgrade", map[string]string{"channel": target})
		if target == "test" {
			if status != 200 || channel != "test" {
				t.Fatalf("switch rejected: %d %s", status, channel)
			}
		} else if status != 400 || channel != "" {
			t.Fatal("invalid target accepted")
		}
	}
}

func TestSettingsRespectCertificateTask(t *testing.T) {
	s, p, pw, _ := setupTestServer(t)
	c, csrf := loginTestUser(t, s, pw)
	s.beginCertTask("renew")
	before, err := config.LoadState(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"mcp_enabled", "remote_control_enabled", "custom_server_enabled"} {
		status, res := postJSON(t, s, c, csrf, "/api/settings", map[string]bool{field: true})
		if status != 400 || res["code"] != CodeCertTaskRunning {
			t.Errorf("%s: %d %v", field, status, res["code"])
		}
	}
	for _, path := range []string{"/api/mcp/reset-token", "/api/remote-control/reset-token"} {
		status, res := postJSON(t, s, c, csrf, path, nil)
		if status != 400 || res["code"] != CodeCertTaskRunning {
			t.Errorf("%s: %d %v", path, status, res["code"])
		}
	}
	after, err := config.LoadState(p)
	if err != nil || before.Settings.MCPToken != after.Settings.MCPToken || before.Settings.RemoteControlToken != after.Settings.RemoteControlToken || after.Settings.CustomServerEnabled {
		t.Error("settings changed during a certificate task")
	}
}
