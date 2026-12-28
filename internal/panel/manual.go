package panel

import (
	"crypto/sha256"
	"fmt"
	"net/http"

	"github.com/ClashGate/SingGate/internal/config"
	"github.com/ClashGate/SingGate/internal/update"
)

// A preview returns SAN choices and a public certificate fingerprint only.
// Re-read on confirmation so an external rotation cannot silently change the selection.
func (s *Server) handleManual(w http.ResponseWriter, r *http.Request, _ string, sess config.Session) {
	var body struct {
		Dir         string              `json:"dir"`
		Source      config.ManualSource `json:"source"`
		Chain       string              `json:"chain"`
		Key         string              `json:"key"`
		Domain      string              `json:"domain"`
		Fingerprint string              `json:"fingerprint"`
	}
	fail := func(code string) { s.writeJSON(w, r, 200, map[string]any{"ok": false, "code": code}) }
	if status, code := s.decodeJSONBody(r, &body); status != 0 {
		s.writeJSON(w, r, status, map[string]any{"ok": false, "code": code})
		return
	}
	st, err := config.LoadState(s.paths)
	if err != nil {
		fail(CodeInternalError)
		return
	}
	if s.isCertTaskRunning() {
		fail(CodeCertTaskRunning)
		return
	}
	var pair *config.ManualPair
	if body.Source.External() {
		pair, err = config.ReadManual(s.paths, body.Source, false)
	} else if body.Dir != "" {
		cands, e := config.DiscoverManualPairs(s.paths, body.Dir)
		if e != nil {
			fail(e.Error())
			return
		}
		if len(cands) > 1 && body.Fingerprint == "" {
			s.writeJSON(w, r, 200, map[string]any{
				"ok":         true,
				"need_pick":  true,
				"candidates": cands,
			})
			return
		}
		pair, err = config.ReadManual(s.paths, cands[0].Source, false)
	} else {
		pair, err = config.ParseManual([]byte(body.Chain), []byte(body.Key))
	}
	if err != nil {
		fail(err.Error())
		return
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(pair.Leaf.Raw))
	current := config.BaseDomain(st.Settings)
	if body.Fingerprint == "" {
		choices, e := pair.Choices(r.Context(), current, st.Settings.ServerIP)
		if e != nil {
			fail(e.Error())
			return
		}
		sameSource := st.Settings.CertMode == config.CertModeManual &&
			pair.Source == st.Settings.ManualSource &&
			pair.Source.External()
		s.writeJSON(w, r, 200, map[string]any{
			"ok":          true,
			"choices":     choices,
			"fingerprint": digest,
			"source":      pair.Source,
			"same_source": sameSource,
		})
		return
	}
	if digest != body.Fingerprint {
		fail(CodeManualChanged)
		return
	}
	host := config.NormalizeHost(body.Domain)
	if !pair.ValidTarget(host, current, st.Settings.ServerIP) {
		fail(CodeManualTarget)
		return
	}
	if host != current && len(config.ComputePending(st)) != 0 {
		fail(CodeCertPendingDrafts)
		return
	}
	action := "mode"
	if host != current {
		action = "domain"
	}
	if !s.beginCertTask(action) {
		fail(CodeCertTaskRunning)
		return
	}
	go s.applyAddress(config.CertModeManual, host, "", false, pair)
	s.writeJSON(w, r, 200, map[string]any{"ok": true, "running": true, "code": CodeCertTaskStarted})
}

// Use the existing six-hour certificate watcher. Never adopt a new address
// from an unattended renewal or modify files owned by the other service.
func (s *Server) syncExternal(expected config.Settings) {
	p := s.paths
	m, err := config.ReadManual(p, expected.ManualSource, false)
	s.modeMu.RLock()
	defer s.modeMu.RUnlock()
	unlock, lockErr := update.AcquireLock(p)
	if lockErr != nil {
		return
	}
	defer unlock()
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	st, e := config.LoadState(p)
	if e != nil || st.CustomActive() || s.isCertTaskRunning() || st.Settings.CertMode != config.CertModeManual || st.Settings.ManualSource != expected.ManualSource || st.Settings.Domain != expected.Domain {
		return
	}
	fail := func(code string) { config.SaveCertFailure(p, config.CertModeManual, code, "") }
	if err != nil {
		fail(err.Error())
		return
	}
	if !m.Covers(config.BaseDomain(st.Settings)) {
		fail(CodeManualTarget)
		return
	}
	if m.Unchanged(p) {
		config.ClearCertFailure(p)
		return
	}
	oldCert, oldKey := config.BackupCertFile(p.ManualCertPath()), config.BackupCertFile(p.ManualKeyPath())
	if m.Install(p) != nil || activateCertificate(p, s.ops, st) != nil {
		_ = oldCert.Restore(p.ManualCertPath())
		_ = oldKey.Restore(p.ManualKeyPath())
		_, _ = s.ops.ReloadCore(p, config.ExpectedCorePorts(st, ClusterInboundPort(p)))
		s.certReload.Invalidate()
		fail(CodeRenewApply)
		return
	}
	s.certReload.Invalidate()
	config.ClearCertFailure(p)
}
