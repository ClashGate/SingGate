package panel

import (
	"bytes"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ClashGate/SingGate/internal/config"
)

func TestTailscaleDraftAndCopies(t *testing.T) {
	s, p, pw, token := setupTestServer(t)
	c, csrf := loginTestUser(t, s, pw)
	post := func(path string, payload any) map[string]any {
		t.Helper()
		status, res := postJSON(t, s, c, csrf, path, payload)
		if status != 200 {
			t.Fatalf("%s: %d %v", path, status, res["code"])
		}
		return res["state"].(map[string]any)
	}
	key := config.TokenHex(16)
	post("/api/tailscale", map[string]any{"enabled": true, "hostname": "first", "advertise_exit_node": true, "auth_key": key})
	post("/api/inbounds", map[string]any{"kind": "tailscale", "ts_auth_mode": "login"})
	post("/api/apply", nil)
	st, err := config.LoadState(p)
	if err != nil || len(st.Live) != 2 {
		t.Fatal("missing applied endpoint")
	}
	path := "/api/inbounds/" + st.Live[1].ID + "/edit"
	for _, edit := range []map[string]string{{"ts_auth_mode": "reuse"}, {"ts_auth_mode": "custom", "ts_auth_key": config.TokenHex(16)}, {"ts_auth_key": config.TokenHex(16)}} {
		view := post(path, edit)
		if view["pending_count"] != float64(1) {
			t.Errorf("auth edit lost from pending count: %v", view["pending_count"])
		}
		node := view["inbounds"].([]any)[1].(map[string]any)
		if node["pending_reload"] != true || node["outbound_json"] != "" && node["outbound_json"] != nil {
			t.Error("draft still exports the previous endpoint")
		}
		post("/api/apply", nil)
	}
	post("/api/tailscale", map[string]any{"enabled": true, "hostname": "second", "advertise_exit_node": true})
	for _, file := range []string{"singbox.json", "clash.yaml"} {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest("GET", "/sub/"+token+"/"+file, nil))
		raw, err := os.ReadFile(filepath.Join(p.ClientDir, file))
		if err != nil || !bytes.Contains(w.Body.Bytes(), []byte("second")) || !bytes.Equal(raw, w.Body.Bytes()) {
			t.Errorf("%s local copy disagrees with subscription: %v", file, err)
		}
	}
}

func TestDERPPortsAndRollback(t *testing.T) {
	s, p, pw, _ := setupTestServer(t)
	c, csrf := loginTestUser(t, s, pw)
	save := func(port, stun int) (int, map[string]any) {
		return postJSON(t, s, c, csrf, "/api/tailscale", map[string]any{"derp_enabled": true, "derp_port": port, "derp_stun_port": stun})
	}
	status, res := save(28700, 0)
	if status != 200 {
		t.Fatal(res["code"])
	}
	ts := res["state"].(map[string]any)["settings"].(map[string]any)["tailscale"].(map[string]any)
	if ts["derp_stun_port"] != float64(0) {
		t.Errorf("disabled STUN lost on round trip: %v", ts["derp_stun_port"])
	}
	st, err := config.LoadState(p)
	if err != nil {
		t.Fatal(err)
	}
	st.Inbounds[0].Port = 24555
	if err := config.SaveState(p, st); err != nil {
		t.Fatal(err)
	}
	var reloads [][]int
	s.ops.ReloadCore = func(_ config.Paths, ports []int) (string, error) {
		reloads = append(reloads, ports)
		if len(reloads) == 1 {
			return "", errors.New("injected failure")
		}
		return "", nil
	}
	if status, res := save(28701, 3478); status != 400 || res["code"] != CodeCoreReloadFailed {
		t.Fatal("expected reload failure")
	}
	if len(reloads) != 2 || !slices.Equal(reloads[1], config.ExpectedCorePorts(st, 0)) {
		t.Errorf("rollback used draft listeners: %v", reloads)
	}
	s.ops.PortIsAvailable = func(port int, _ []string) bool { return port != 28700 && port != 29999 }
	if status, _ := save(28700, 0); status != 200 {
		t.Error("unchanged active DERP port rejected")
	}
	for _, pair := range [][2]int{{29999, 0}, {28700, 29999}} {
		if status, res := save(pair[0], pair[1]); status != 400 || res["code"] != CodePortInUse {
			t.Errorf("busy port accepted: %v", pair)
		}
	}
}
