package panel

import (
	"errors"
	"fmt"
	"os"

	"github.com/ClashGate/SingGate/internal/config"
	"github.com/ClashGate/SingGate/internal/update"
)

// Callers already hold modeMu. Reentering its read lock can deadlock
// against a queued custom-mode switch or backup restore.
func (s *Server) lockConfigUpdate() (func(), string) {
	unlock, err := update.AcquireLock(s.paths)
	if err == nil {
		return unlock, ""
	}
	if s.isCertTaskRunning() {
		return nil, CodeCertTaskRunning
	}
	if errors.Is(err, update.ErrBusy) {
		return nil, CodeUpgradeRunning
	}
	return nil, CodeInternalError
}

type applyMode uint8

const (
	applyPanel applyMode = iota
	applyLegacy
	applyMCP
)

func (s *Server) applyManagedDraft(mode applyMode) error {
	unlock, code := s.lockConfigUpdate()
	if code != "" {
		return &applyError{code: code}
	}
	defer unlock()
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	return s.applyDraft(mode)
}

// Caller holds stateMu. The caller still owns the managed-mode read lock.
func (s *Server) applyDraft(mode applyMode) error {
	st, err := config.LoadState(s.paths)
	if err != nil {
		return err
	}
	if mode == applyMCP && (st.CustomActive() || st.CustomDraft != nil) || st.ManualConfig && (mode != applyLegacy || st.CustomDraft == nil) {
		return &applyError{code: CodeCustomLocked}
	}
	if s.isCertTaskRunning() {
		return &applyError{code: CodeCertTaskRunning}
	}
	oldState := config.CloneState(st)
	if st.CustomDraft != nil {
		st.Settings.LiveFragment = *st.CustomDraft
		st.CustomDraft = nil
	}
	oldStateRaw, err := os.ReadFile(s.paths.StateJSON)
	if err != nil {
		return err
	}
	reserved := make([]int, 0, 1)
	if port := ClusterInboundPort(s.paths); port > 0 {
		reserved = append(reserved, port)
	}
	if _, err := config.EnsureRuntimeAPI(&st, s.ops.PortIsAvailable, reserved...); err != nil {
		return err
	}

	clientRaw, err := config.CompileRoutedClient(st.Settings, st.Inbounds, st.ClientRouting, st.ImportedNodes...)
	if err != nil {
		return &applyError{code: CodeConfigCheckFailed}
	}
	cluster := s.clusterCompileOptions()
	newCfg, err := config.CompileRoutedServer(s.paths, st.Settings, st.Inbounds, st.Sources, st.Routing, cluster)
	if err != nil {
		if errors.Is(err, config.ErrCustom) {
			return &applyError{code: CodeCustomInvalid}
		}
		return &applyError{code: CodeInvalidRouting, detail: err.Error()}
	}

	oldCfg, oldCfgErr := os.ReadFile(s.paths.ConfigJSON)
	if oldCfgErr != nil && !os.IsNotExist(oldCfgErr) {
		return oldCfgErr
	}
	tmpCfgPath := s.paths.ConfigJSON + ".new"
	if err := config.AtomicWrite(tmpCfgPath, newCfg, 0o640); err != nil {
		return err
	}
	defer os.Remove(tmpCfgPath)
	if out, err := s.ops.ValidateConfig(s.paths, tmpCfgPath); err != nil {
		return &applyError{code: CodeConfigCheckFailed, detail: maskSecrets(out, st.Settings)}
	}

	// LoadPanelAuth is the source of the active subscription token. Validate it
	// before starting a reload, instead of silently ignoring a damaged auth file.
	auth, authErr := config.LoadPanelAuth(s.paths)
	if authErr != nil {
		return authErr
	}
	oldAuthRaw, err := os.ReadFile(s.paths.PanelJSON)
	if err != nil {
		return err
	}
	if st.ManualConfig {
		if oldCfgErr != nil {
			return oldCfgErr
		}
		if err := config.AtomicWrite(s.paths.ConfigJSON+".before-fragments", oldCfg, 0600); err != nil {
			return err
		}
	}
	if err := os.Rename(tmpCfgPath, s.paths.ConfigJSON); err != nil {
		return err
	}

	specs := config.CollectFirewallSpecs(st.Settings, st.Inbounds)
	if cluster.Inbound != nil {
		specs = append(specs, fmt.Sprintf("%d/tcp", cluster.Inbound.Port))
	}
	s.ops.OpenFirewall(specs)

	clusterPort := 0
	if cluster.Inbound != nil {
		clusterPort = cluster.Inbound.Port
	}
	if out, err := s.ops.ReloadCore(s.paths, expectedCorePorts(st, clusterPort)); err != nil {
		detail := maskSecrets(out, st.Settings)
		if detail == "" {
			detail = err.Error()
		}
		if restoreErr := s.restoreAppliedConfig(oldCfg, oldCfgErr); restoreErr != nil {
			return errors.Join(&applyError{code: CodeCoreReloadFailed, detail: detail}, errRestore)
		}
		return &applyError{code: CodeCoreReloadFailed, detail: detail}
	}

	st.Live = config.CloneInbounds(st.Inbounds)
	st.LiveSources = cloneSources(st.Sources)
	st.LiveRouting = st.Routing.Clone()
	st.LiveClientRouting = st.ClientRouting.Clone()
	pendingToken := st.PendingSubToken
	rotatingToken := pendingToken != ""
	if st.PendingSubToken != "" {
		auth.SubToken = st.PendingSubToken
		st.PendingSubToken = ""
	}
	st.ManualConfig = false
	return s.commitAppliedState(st, oldState, auth, rotatingToken, oldAuthRaw, oldStateRaw, oldCfg, oldCfgErr, clusterPort, clientRaw)
}

func (s *Server) restoreAppliedConfig(oldCfg []byte, oldCfgErr error) error {
	if oldCfgErr == nil {
		if err := config.AtomicWrite(s.paths.ConfigJSON, oldCfg, 0o640); err != nil {
			return err
		}
	} else if !os.IsNotExist(oldCfgErr) {
		return oldCfgErr
	} else if err := os.Remove(s.paths.ConfigJSON); err != nil && !os.IsNotExist(err) {
		return err
	}
	_, err := s.ops.RestartCore()
	return err
}

func (s *Server) commitAppliedState(st config.State, oldState config.State, auth config.PanelAuth, rotatingToken bool, oldAuthRaw, oldStateRaw, oldCfg []byte, oldCfgErr error, clusterPort int, clientRaw []byte) error {
	rollback := func(commitErr error) error {
		if rotatingToken {
			if err := config.AtomicWrite(s.paths.PanelJSON, oldAuthRaw, 0o600); err != nil {
				return errors.Join(commitErr, err, errRestore)
			}
		}
		if err := config.AtomicWrite(s.paths.StateJSON, oldStateRaw, 0o600); err != nil {
			return errors.Join(commitErr, err, errRestore)
		}
		if restoreErr := s.restoreCommittedConfig(oldState, clusterPort, oldCfg, oldCfgErr); restoreErr != nil {
			return errors.Join(commitErr, restoreErr, errRestore)
		}
		return commitErr
	}
	return s.commitAppliedStateWith(st, clientRaw, rollback, config.SavePanelAuth, config.SaveState, auth)
}

func (s *Server) commitAppliedStateWith(st config.State, clientRaw []byte, rollback func(error) error, saveAuth func(config.Paths, config.PanelAuth) error, saveState func(config.Paths, config.State) error, auth config.PanelAuth) error {
	if err := saveAuth(s.paths, auth); err != nil {
		return rollback(err)
	}
	if err := saveState(s.paths, st); err != nil {
		return rollback(err)
	}
	s.saveClientCopy(clientRaw)
	s.saveClashCopy(st)
	return nil
}

func expectedCorePorts(st config.State, clusterPort int) []int {
	ports := make([]int, 0, len(st.Inbounds)+3)
	seen := make(map[int]bool)
	add := func(port int) {
		if port > 0 && port <= 65535 && !seen[port] {
			ports = append(ports, port)
			seen[port] = true
		}
	}
	for _, inbound := range st.Inbounds {
		add(inbound.Port)
	}
	if st.Settings.Tailscale.DERPEnabled {
		add(st.Settings.Tailscale.DERPPort)
		add(st.Settings.Tailscale.DERPSTUNPort)
	}
	add(clusterPort)
	add(st.Settings.SingBoxAPIPort)
	add(st.Settings.ClashAPIPort)
	return ports
}

func (s *Server) restoreCommittedConfig(oldState config.State, clusterPort int, oldCfg []byte, oldCfgErr error) error {
	if oldCfgErr == nil {
		if err := config.AtomicWrite(s.paths.ConfigJSON, oldCfg, 0o640); err != nil {
			return err
		}
	} else if err := os.Remove(s.paths.ConfigJSON); err != nil && !os.IsNotExist(err) {
		return err
	}
	out, err := s.ops.ReloadCore(s.paths, config.ExpectedCorePorts(oldState, clusterPort))
	if err != nil {
		if out != "" {
			return fmt.Errorf("%s: %w", maskSecrets(out, oldState.Settings), err)
		}
		return err
	}
	return nil
}

type applyError struct {
	code   string
	detail string
}

func (e *applyError) Error() string {
	if e.detail != "" {
		return e.detail
	}
	return e.code
}

func applyErrorInfo(err error) (string, string, bool) {
	var applyErr *applyError
	if errors.As(err, &applyErr) {
		return applyErr.code, applyErr.detail, true
	}
	return "", "", false
}
