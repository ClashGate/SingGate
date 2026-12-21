package cli

import (
	"fmt"
	"os"

	"github.com/ClashGate/SingGate/internal/config"
	"github.com/ClashGate/SingGate/internal/panel"
)

func installRuntimeConfig(paths config.Paths, next []byte) error {
	tmp := paths.ConfigJSON + ".runtime-new"
	if err := config.AtomicWrite(tmp, next, 0o640); err != nil {
		return err
	}
	defer os.Remove(tmp)
	if _, err := config.ValidateConfigFile(paths, tmp); err != nil {
		return fmt.Errorf("validate dashboard config: %w", err)
	}
	return os.Rename(tmp, paths.ConfigJSON)
}

// ensureRuntimeAPIState persists the loopback API port and keeps the live core
// config in sync. It runs on startup/update and is safe to call once per load.
func ensureRuntimeAPIState(paths config.Paths) (bool, error) {
	st, err := config.LoadState(paths)
	if err != nil {
		return false, err
	}
	reserved := make([]int, 0, 1)
	if p := panel.ClusterInboundPort(paths); p > 0 {
		reserved = append(reserved, p)
	}
	changed, err := config.EnsureRuntimeAPI(&st, config.PortIsAvailable, reserved...)
	if err != nil || !changed {
		return false, err
	}

	if st.CustomActive() {
		oldBase := append([]byte(nil), st.DefaultConfig...)
		oldLive, err := os.ReadFile(paths.ConfigJSON)
		if err != nil {
			return false, err
		}
		newBase, err := panel.CompileLiveServer(paths, st, st.Settings)
		if err != nil {
			return false, err
		}
		next, err := config.RebaseCustom(oldBase, oldLive, newBase)
		if err != nil {
			return false, err
		}
		if err := installRuntimeConfig(paths, next); err != nil {
			return false, err
		}
		st.DefaultConfig = newBase
		if err := config.SaveState(paths, st); err != nil {
			_ = config.AtomicWrite(paths.ConfigJSON, oldLive, 0o640)
			return false, err
		}
		return true, nil
	}

	// A pending draft intentionally keeps the live config unchanged; the new
	// port takes effect on Apply, which compiles from the persisted state.
	if len(config.ComputePending(st)) > 0 {
		if err := config.SaveState(paths, st); err != nil {
			return false, err
		}
		return false, nil
	}

	oldConfig, oldErr := os.ReadFile(paths.ConfigJSON)
	next, err := panel.CompileLiveServer(paths, st, st.Settings)
	if err != nil {
		return false, err
	}
	if err := installRuntimeConfig(paths, next); err != nil {
		return false, err
	}
	if err := config.SaveState(paths, st); err != nil {
		if oldErr == nil {
			_ = config.AtomicWrite(paths.ConfigJSON, oldConfig, 0o640)
		}
		return false, err
	}
	return true, nil
}

func coreExpectedPorts(paths config.Paths, st config.State) []int {
	ports := make([]int, 0, len(st.Live)+2)
	for _, n := range st.Live {
		ports = append(ports, n.Port)
	}
	if p := panel.ClusterInboundPort(paths); p > 0 {
		ports = append(ports, p)
	}
	if p := st.Settings.SingBoxAPIPort; p > 0 {
		ports = append(ports, p)
	}
	return ports
}
