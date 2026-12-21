package panel

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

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
