package cli

import (
	"errors"
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/ClashGate/SingGate/internal/config"
	"github.com/ClashGate/SingGate/internal/update"
)

func TestCmdUpdateReturnsPanelDownloadFailure(t *testing.T) {
	originalCore, originalSelf := updateCoreForCLI, updateSelfForCLI
	t.Cleanup(func() { updateCoreForCLI, updateSelfForCLI = originalCore, originalSelf })
	updateCoreForCLI = func(config.Paths, update.CoreOptions) (update.CoreResult, error) {
		return update.CoreResult{}, nil
	}
	updateSelfForCLI = func(config.Paths, string) (update.SelfResult, error) {
		return update.SelfResult{}, errors.New("download unavailable")
	}
	paths := config.NewPaths(t.TempDir())
	if err := os.MkdirAll(paths.Root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := config.SaveState(paths, config.State{}); err != nil {
		t.Fatal(err)
	}
	if err := config.SavePanelAuth(paths, config.PanelAuth{}); err != nil {
		t.Fatal(err)
	}
	err := cmdUpdate(paths, printer{})
	if err == nil || !strings.Contains(err.Error(), "download unavailable") {
		t.Fatal("panel update failure was reported as success")
	}
}

func TestFinishUpdateReturnsValidationFailure(t *testing.T) {
	originalValidate := validateConfigForCLI
	t.Cleanup(func() { validateConfigForCLI = originalValidate })
	validateConfigForCLI = func(config.Paths, string) (string, error) {
		return "invalid test configuration", errors.New("validation failed")
	}
	paths := config.NewPaths(t.TempDir())
	st := config.State{Settings: config.Settings{
		CertMode: config.CertModeManual, Domain: "vpn.example.com", PanelPort: 28443,
		SingBoxAPIPort: 29091, ClashAPISecret: "secret",
	}}
	if err := config.SaveState(paths, st); err != nil {
		t.Fatal(err)
	}
	paths.CoreBin = os.Args[0]
	err := finishUpdate(paths, printer{}, false, false)
	if err == nil || !strings.Contains(err.Error(), "新配置未通过校验") {
		t.Fatal("configuration validation failure was reported as success")
	}
}

func TestFailedCoreRestartPreservesBackupAndReturnsError(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("uses Linux update service flow")
	}
	paths := config.NewPaths(t.TempDir())
	st := config.State{Settings: config.Settings{
		CertMode: config.CertModeManual, Domain: "vpn.example.com", PanelPort: 28443,
		SingBoxAPIPort: 29091, ClashAPISecret: "secret",
	}}
	if err := config.SaveState(paths, st); err != nil {
		t.Fatal(err)
	}
	paths.CoreBin = os.Args[0]
	originalValidate := validateConfigForCLI
	t.Cleanup(func() { validateConfigForCLI = originalValidate })
	validateConfigForCLI = func(config.Paths, string) (string, error) { return "", nil }
	originalRestart, originalRestore, originalDrop := restartCoreForCLI, restoreCoreForCLI, dropCoreForCLI
	t.Cleanup(func() {
		restartCoreForCLI, restoreCoreForCLI, dropCoreForCLI = originalRestart, originalRestore, originalDrop
	})
	restartCoreForCLI = func(config.Paths) (string, error) { return "crashed", errors.New("core not active") }
	restoreCoreForCLI = func(config.Paths) bool { return false }
	dropCoreForCLI = func(config.Paths) { t.Fatal("backup removed after failed restart") }
	if err := finishUpdate(paths, printer{}, true, false); err == nil {
		t.Fatal("failed core restart was reported as success")
	}
}
