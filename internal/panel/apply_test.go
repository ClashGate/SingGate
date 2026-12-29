package panel

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ClashGate/SingGate/internal/config"
)

func TestApplyDraftRotatesSubscriptionAndUsesRuntimeAPI(t *testing.T) {
	srv, paths, _, _ := setupTestServer(t)
	st, err := config.LoadState(paths)
	if err != nil {
		t.Fatal(err)
	}
	st.PendingSubToken = config.TokenHex(24)
	if err := config.SaveState(paths, st); err != nil {
		t.Fatal(err)
	}
	oldAuth, err := config.LoadPanelAuth(paths)
	if err != nil {
		t.Fatal(err)
	}
	var expected []int
	srv.ops.ReloadCore = func(_ config.Paths, ports []int) (string, error) {
		expected = append([]int(nil), ports...)
		return "", nil
	}
	srv.stateMu.Lock()
	err = srv.applyDraft(applyPanel)
	srv.stateMu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	newAuth, err := config.LoadPanelAuth(paths)
	if err != nil || newAuth.SubToken != st.PendingSubToken || newAuth.SubToken == oldAuth.SubToken {
		t.Fatalf("subscription rotation = %+v, %v", newAuth, err)
	}
	newState, err := config.LoadState(paths)
	if err != nil || newState.PendingSubToken != "" || newState.Settings.SingBoxAPIPort == 0 {
		t.Fatalf("applied state = %+v, %v", newState, err)
	}
	newAuth, err = config.LoadPanelAuth(paths)
	if err != nil {
		t.Fatal(err)
	}
	foundAPI := false
	for _, port := range expected {
		if port == newState.Settings.SingBoxAPIPort {
			foundAPI = true
		}
	}
	if !foundAPI {
		t.Fatalf("runtime API port missing from reload: %v", expected)
	}
}

func TestApplyDraftReloadFailureRestoresConfigAndDraft(t *testing.T) {
	srv, paths, _, _ := setupTestServer(t)
	if err := config.AtomicWrite(paths.ConfigJSON, []byte("old configuration\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	st, err := config.LoadState(paths)
	if err != nil {
		t.Fatal(err)
	}
	st.Inbounds[0].Name = "draft-name"
	st.PendingSubToken = config.TokenHex(24)
	if err := config.SaveState(paths, st); err != nil {
		t.Fatal(err)
	}
	oldAuth, err := config.LoadPanelAuth(paths)
	if err != nil {
		t.Fatal(err)
	}
	srv.ops.ReloadCore = func(config.Paths, []int) (string, error) {
		return "reload failed", errors.New("reload failed")
	}
	restarts := 0
	srv.ops.RestartCore = func() (string, error) {
		restarts++
		return "", nil
	}
	srv.stateMu.Lock()
	err = srv.applyDraft(applyPanel)
	srv.stateMu.Unlock()
	if code, _, ok := applyErrorInfo(err); !ok || code != CodeCoreReloadFailed {
		t.Fatalf("error = %v", err)
	}
	content, err := os.ReadFile(paths.ConfigJSON)
	if err != nil || string(content) != "old configuration\n" {
		t.Fatalf("config rollback = %q, %v", content, err)
	}
	newState, _ := config.LoadState(paths)
	newAuth, _ := config.LoadPanelAuth(paths)
	if newState.Inbounds[0].Name != "draft-name" || newState.PendingSubToken != st.PendingSubToken || newAuth.SubToken != oldAuth.SubToken || restarts != 1 {
		t.Fatalf("rollback state = %+v, restarts = %d", newState, restarts)
	}
}

func TestApplyDraftCommitFailureRestoresStateAuthAndCore(t *testing.T) {
	srv, paths, _, _ := setupTestServer(t)
	const oldConfig = "old configuration\n"
	st, err := config.LoadState(paths)
	if err != nil {
		t.Fatal(err)
	}
	st.Inbounds[0].Name = "draft-name"
	st.PendingSubToken = config.TokenHex(24)
	if err := config.SaveState(paths, st); err != nil {
		t.Fatal(err)
	}
	oldStateRaw, err := os.ReadFile(paths.StateJSON)
	if err != nil {
		t.Fatal(err)
	}
	oldAuthRaw, err := os.ReadFile(paths.PanelJSON)
	if err != nil {
		t.Fatal(err)
	}
	oldState := config.CloneState(st)
	oldState.Inbounds = config.CloneInbounds(st.Live)
	oldState.PendingSubToken = ""
	var reloads [][]int
	srv.ops.ReloadCore = func(_ config.Paths, ports []int) (string, error) {
		reloads = append(reloads, append([]int(nil), ports...))
		return "", nil
	}
	restarts := 0
	srv.ops.RestartCore = func() (string, error) {
		restarts++
		return "", nil
	}
	auth, err := config.LoadPanelAuth(paths)
	if err != nil {
		t.Fatal(err)
	}
	auth.SubToken = st.PendingSubToken
	st.Live = config.CloneInbounds(st.Inbounds)
	st.PendingSubToken = ""
	saveAuth := func(_ config.Paths, auth config.PanelAuth) error {
		return config.SavePanelAuth(paths, auth)
	}
	saveState := func(_ config.Paths, state config.State) error {
		if state.PendingSubToken != "" {
			return config.SaveState(paths, state)
		}
		return errors.New("injected state commit failure")
	}
	err = srv.commitAppliedStateWith(st, nil, func(commitErr error) error {
		if err := config.AtomicWrite(paths.PanelJSON, oldAuthRaw, 0o600); err != nil {
			return errors.Join(commitErr, err, errRestore)
		}
		if err := config.AtomicWrite(paths.StateJSON, oldStateRaw, 0o600); err != nil {
			return errors.Join(commitErr, err, errRestore)
		}
		if restoreErr := srv.restoreCommittedConfig(oldState, 0, []byte(oldConfig), nil); restoreErr != nil {
			return errors.Join(commitErr, restoreErr, errRestore)
		}
		return commitErr
	}, saveAuth, saveState, auth)
	if err == nil || !strings.Contains(err.Error(), "injected state commit failure") {
		t.Fatal("commit failure was not reported")
	}
	stateRaw, stateErr := os.ReadFile(paths.StateJSON)
	authRaw, authErr := os.ReadFile(paths.PanelJSON)
	configRaw, configErr := os.ReadFile(paths.ConfigJSON)
	if stateErr != nil || authErr != nil || configErr != nil ||
		!bytes.Equal(stateRaw, oldStateRaw) || !bytes.Equal(authRaw, oldAuthRaw) || string(configRaw) != oldConfig {
		t.Fatalf("rollback did not restore original files: state=%v auth=%v config=%v", stateErr, authErr, configErr)
	}
	if len(reloads) != 1 || !slices.Equal(reloads[0], []int{st.Live[0].Port}) {
		t.Fatalf("rollback ports = %v", reloads)
	}
	if restarts != 0 {
		t.Fatalf("unexpected core restarts = %d", restarts)
	}
}

func TestMCPApplyRejectsCustomMode(t *testing.T) {
	srv, paths, _, _ := setupTestServer(t)
	st, err := config.LoadState(paths)
	if err != nil {
		t.Fatal(err)
	}
	st.Settings.CustomServerEnabled = true
	if err := config.SaveState(paths, st); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.callMCPTool("apply_config", nil); err == nil {
		t.Fatal("MCP applied a managed draft over custom configuration")
	}
}

func TestImportReloadFailurePreservesStateAndClientCopy(t *testing.T) {
	srv, paths, _, _ := setupTestServer(t)
	st, err := config.LoadState(paths)
	if err != nil {
		t.Fatal(err)
	}
	st.ImportedNodes = []config.ImportedNode{{
		Origin: "https://peer.example.org", NodeName: "remote", Tag: "peer-remote",
		Protocol: config.ProtoHysteria2, Outbounds: config.BuildClientOutbounds(st.Live[0], st.Settings),
	}}
	if err := config.AtomicWrite(paths.ConfigJSON, []byte("previous"), 0640); err != nil {
		t.Fatal(err)
	}
	srv.saveClientCopy([]byte("previous client"))
	reloadErr := errors.New("simulated reload failure")
	srv.ops.ReloadCore = func(config.Paths, []int) (string, error) { return "", reloadErr }
	if err := srv.saveImports(st, importSnapshot); !errors.Is(err, reloadErr) {
		t.Fatalf("expected reload failure, got %v", err)
	}
	after, err := config.LoadState(paths)
	if err != nil || len(after.ImportedNodes) != 0 {
		t.Fatalf("failed import persisted: %v", err)
	}
	for path, want := range map[string]string{paths.ConfigJSON: "previous", filepath.Join(paths.ClientDir, "singbox.json"): "previous client"} {
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Fatalf("failed import changed %s: %v", path, err)
		}
	}
}
