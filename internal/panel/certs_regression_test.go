package panel

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
)

func TestClientStateDoesNotExposeCloudflareToken(t *testing.T) {
	srv, paths, _, _ := setupTestServer(t)
	state, err := config.LoadState(paths)
	if err != nil {
		t.Fatal(err)
	}
	state.Settings.CFToken = "cloudflare-secret-token"
	if err := config.SaveState(paths, state); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(srv.buildClientState("csrf"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte(`"cf_token"`)) || bytes.Contains(data, []byte(state.Settings.CFToken)) {
		t.Fatalf("client state exposes Cloudflare credential: %s", data)
	}
	if !bytes.Contains(data, []byte(`"has_cf_token":true`)) {
		t.Fatalf("saved-token status is missing: %s", data)
	}
}

func TestCertDomainRollbackRestoresAbsentCertificateAndWaitsForControlPlanes(t *testing.T) {
	srv, paths, _, _ := setupTestServer(t)
	state, err := config.LoadState(paths)
	if err != nil {
		t.Fatal(err)
	}
	state.Settings.CertMode = config.CertModeManual
	state.Settings.SingBoxAPIPort = 21104
	state.Settings.ClashAPIPort = 29090
	state.Settings.ClashAPISecret = "runtime-secret"
	if err := config.SaveState(paths, state); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(paths.CertsNewDir, 0o750); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"fullchain.pem", "privkey.pem"} {
		if err := os.WriteFile(filepath.Join(paths.CertsNewDir, name), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var reloads [][]int
	srv.ops.ReloadCore = func(_ config.Paths, ports []int) (string, error) {
		reloads = append(reloads, append([]int(nil), ports...))
		if len(reloads) == 1 {
			return "injected reload failure", errors.New("reload failed")
		}
		return "", nil
	}
	srv.runCertDomainTask(config.CertModeManual, "new.example.com", "", true)
	for _, name := range []string{paths.ManualCertPath(), paths.ManualKeyPath()} {
		if _, err := os.Stat(name); !os.IsNotExist(err) {
			t.Fatalf("new certificate survived rollback: %s", name)
		}
	}
	want := []int{24443, 21104, 29090}
	if len(reloads) != 2 || !reflect.DeepEqual(reloads[0], want) || !reflect.DeepEqual(reloads[1], want) {
		t.Fatalf("reload ports = %v, want two complete attempts %v", reloads, want)
	}
	srv.certTaskMu.Lock()
	task := srv.certTask
	srv.certTaskMu.Unlock()
	if task.done != true || task.ok || task.code != CodeCoreReloadFailed {
		t.Fatalf("certificate task = %+v", task)
	}
}

func TestCertDomainRejectsSameAddressAcrossModes(t *testing.T) {
	srv, paths, pw, _ := setupTestServer(t)
	cookie, csrf := loginTestUser(t, srv, pw)
	for _, tc := range []struct{ domain, ip, target string }{
		{"vpn.example.com", "", "https://VPN.example.com.:28443/"},
		{"", "203.0.113.10", "203.0.113.10"},
		{"2001:db8::1", "", "[2001:db8:0:0:0:0:0:1]"},
	} {
		st, err := config.LoadState(paths)
		if err != nil {
			t.Fatal(err)
		}
		st.Settings.Domain, st.Settings.ServerIP = tc.domain, tc.ip
		if err := config.SaveState(paths, st); err != nil {
			t.Fatal(err)
		}
		_, res := postJSON(t, srv, cookie, csrf, "/api/cert/domain", map[string]string{"domain": tc.target, "mode": "manual"})
		if res["code"] != CodeCertDomainUnchanged || srv.isCertTaskRunning() {
			t.Fatalf("unexpected result for %s: %v", tc.target, res["code"])
		}
	}
}

func TestCertDomainPreservesNodes(t *testing.T) {
	for _, pending := range []bool{false, true} {
		srv, paths, pw, sub := setupTestServer(t)
		cookie, csrf := loginTestUser(t, srv, pw)
		srv.ops.WaitForCert = func(p config.Paths, _ config.Settings, _ time.Duration) (config.CertInfo, string, error) {
			if pending {
				st, err := config.LoadState(p)
				if err != nil {
					return config.CertInfo{}, "", err
				}
				st.PendingSubToken = config.TokenHex(24)
				if err := config.SaveState(p, st); err != nil {
					return config.CertInfo{}, "", err
				}
			}
			return config.CertInfo{Valid: true}, "", nil
		}
		_, res := postJSON(t, srv, cookie, csrf, "/api/cert/domain", map[string]string{"domain": "203.0.113.10", "mode": "ip"})
		if res["running"] != true {
			t.Fatalf("task not started: %v", res["code"])
		}
		for deadline := time.Now().Add(5 * time.Second); srv.isCertTaskRunning(); {
			if time.Now().After(deadline) {
				t.Fatal("certificate task timeout")
			}
			time.Sleep(5 * time.Millisecond)
		}
		_, result := getJSON(t, srv, cookie, "/api/cert/task")
		st, err := config.LoadState(paths)
		if err != nil {
			t.Fatal(err)
		}
		auth, err := config.LoadPanelAuth(paths)
		if err != nil {
			t.Fatal(err)
		}
		if !config.VerifyPassword(pw, auth.PasswordHash) || auth.PanelPort != 28443 || st.Settings.PanelPort != 28443 {
			t.Fatal("panel credentials changed")
		}
		if pending {
			if result["code"] != CodeCertPendingDrafts || st.PendingSubToken == "" || auth.SubToken != sub || st.Settings.Domain != "vpn.example.com" || st.Live[0].Password != "initial-password-1" {
				t.Fatalf("pending draft not protected: %v", result["code"])
			}
			continue
		}
		if result["ok"] != true || st.Settings.Domain != "203.0.113.10" || auth.SubToken != sub || auth.SubToken == "" ||
			len(st.Live) != 1 || st.Live[0].Kind != config.ProtoHysteria2 || st.Live[0].Password == "" || st.Live[0].Password != "initial-password-1" || st.Live[0].ID != "aabbccddeeff" || st.Live[0].Port != 24443 || !reflect.DeepEqual(st.Live, st.Inbounds) {
			t.Fatalf("incomplete address rotation: %v", result["code"])
		}
	}
}

func TestCertDomainStateWriteFailureRestoresOriginalState(t *testing.T) {
	srv, paths, pw, sub := setupTestServer(t)
	before, err := config.LoadState(paths)
	if err != nil {
		t.Fatal(err)
	}
	const original = "original core config"
	if err := config.AtomicWrite(paths.ConfigJSON, []byte(original), 0o640); err != nil {
		t.Fatal(err)
	}
	reloads := 0
	srv.ops.ReloadCore = func(_ config.Paths, _ []int) (string, error) {
		reloads++
		if reloads == 2 {
			// Simulate a state write failure after validation.
			srv.paths.StateJSON = filepath.Dir(paths.StateJSON)
		}
		return "", nil
	}
	srv.runCertDomainTask(config.CertModeManual, "new.example.com", "", false)
	if srv.certTask.ok || srv.certTask.code != CodeInternalError || reloads != 3 {
		t.Fatalf("unexpected task result %v after %d reloads", srv.certTask.code, reloads)
	}
	after, err := config.LoadState(paths)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("failed to restore original state: %v", err)
	}
	raw, err := os.ReadFile(paths.ConfigJSON)
	if err != nil || string(raw) != original {
		t.Fatalf("failed to restore core config: %v", err)
	}
	auth, err := config.LoadPanelAuth(paths)
	if err != nil || auth.SubToken != sub || !config.VerifyPassword(pw, auth.PasswordHash) {
		t.Fatal("original credentials changed")
	}
}

func TestCertificateRecovery(t *testing.T) {
	srv, p, _, token := setupTestServer(t)
	old := []byte("original")
	if err := os.WriteFile(p.ConfigJSON, old, 0o640); err != nil {
		t.Fatal(err)
	}
	ops := srv.ops
	ops.PortIsAvailable = func(int, []string) bool { return false }
	if err := RepairCertificate(p, ops, true); !errors.Is(err, ErrValidationPortsBusy) {
		t.Fatalf("expected port conflict, got %v", err)
	}
	ops.PortIsAvailable = func(port int, _ []string) bool { return port == 443 }
	ops.WaitForCert = func(config.Paths, config.Settings, time.Duration) (config.CertInfo, string, error) {
		return config.CertInfo{}, "", errors.New("timeout")
	}
	if err := RepairCertificate(p, ops, false); err == nil {
		t.Fatal("expected repair failure")
	}
	if got, err := os.ReadFile(p.ConfigJSON); err != nil || !bytes.Equal(got, old) {
		t.Fatalf("failed to roll back: %v", err)
	}
	if err := RepairCertificate(p, ops, true); err != nil {
		t.Fatal(err)
	}
	st, err := config.LoadState(p)
	if err != nil || st.Settings.ValidationPort() != 443 || len(st.Live) != 1 || st.Live[0].Password != "initial-password-1" {
		t.Fatalf("unexpected state after recovery: %v", err)
	}
	auth, err := config.LoadPanelAuth(p)
	if err != nil || auth.SubToken != token {
		t.Fatal("subscription changed")
	}
	raw, err := os.ReadFile(p.ConfigJSON)
	if err != nil || !bytes.Contains(raw, []byte("disable_http_challenge")) || bytes.Contains(raw, []byte("disable_tls_alpn_challenge")) {
		t.Fatalf("wrong ACME challenge: %v", err)
	}
}
