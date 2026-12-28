package panel

import (
	"fmt"
	"io"
	"net/http"
	"os"

	"github.com/ClashGate/SingGate/internal/config"
)

// GET /api/backup: export a portable gzipped JSON backup (no certs, no credentials, no cluster.json).
func (s *Server) handleBackupExport(w http.ResponseWriter, r *http.Request, _ string, _ config.Session) {
	s.stateMu.Lock()
	st, err := config.LoadState(s.paths)
	live, _ := os.ReadFile(s.paths.ConfigJSON)
	s.stateMu.Unlock()
	if err != nil {
		s.writeJSON(w, r, http.StatusInternalServerError, map[string]any{"ok": false, "code": CodeInternalError})
		return
	}
	archive, err := config.ExportBackup(st, live)
	if err != nil {
		s.writeJSON(w, r, http.StatusBadRequest, map[string]any{"ok": false, "code": CodeBadRequest})
		return
	}
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", `attachment; filename="singgate-backup.json.gz"`)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(archive)
}

// POST /api/backup/restore: validate and atomically restore a portable backup archive.
func (s *Server) handleBackupRestore(w http.ResponseWriter, r *http.Request, _ string, sess config.Session) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, config.MaxArchive+1))
	if err != nil || len(raw) == 0 || len(raw) > config.MaxArchive {
		s.respondMutation(w, r, false, CodeBackupInvalid, nil, "", sess.CSRF)
		return
	}
	b, err := config.DecodeBackup(raw)
	if err == config.ErrBackupVersion {
		s.respondMutation(w, r, false, CodeBackupVersionMismatch, nil, "", sess.CSRF)
		return
	}
	if err != nil {
		s.respondMutation(w, r, false, CodeBackupInvalid, nil, "", sess.CSRF)
		return
	}
	rejectPlan := func(st config.State, err error) {
		code := CodeBadRequest
		if err == config.ErrBackupNode {
			code = CodeBackupNodeConflict
		} else if len(config.ComputePending(st)) != 0 {
			code = CodeBackupPendingDrafts
		}
		s.respondMutation(w, r, false, code, nil, "", sess.CSRF)
	}

	s.stateMu.Lock()
	stPre, err := config.LoadState(s.paths)
	clusterPre := s.clusterCompileOptions()
	s.stateMu.Unlock()
	if err != nil {
		s.respondMutation(w, r, false, CodeInternalError, nil, err.Error(), sess.CSRF)
		return
	}
	planPre, err := b.Plan(s.paths, stPre, s.ops.PortIsAvailable, clusterPre)
	if err != nil {
		rejectPlan(stPre, err)
		return
	}
	if err := s.prepareExternalRules(r.Context(), planPre.State.LiveRouting); err != nil {
		s.respondMutation(w, r, false, CodeRuleFetchFailed, nil, "", sess.CSRF)
		return
	}

	s.modeMu.Lock()
	unlock, code := s.lockConfigUpdate()
	if code != "" {
		s.modeMu.Unlock()
		s.respondMutation(w, r, false, code, nil, "", sess.CSRF)
		return
	}
	defer unlock()
	s.stateMu.Lock()
	if s.isCertTaskRunning() {
		s.stateMu.Unlock()
		s.modeMu.Unlock()
		s.respondMutation(w, r, false, CodeCertTaskRunning, nil, "", sess.CSRF)
		return
	}
	st, err := config.LoadState(s.paths)
	if err != nil {
		s.stateMu.Unlock()
		s.modeMu.Unlock()
		s.respondMutation(w, r, false, CodeInternalError, nil, err.Error(), sess.CSRF)
		return
	}
	cluster := s.clusterCompileOptions()
	plan, err := b.Plan(s.paths, st, s.ops.PortIsAvailable, cluster)
	if err != nil {
		s.stateMu.Unlock()
		s.modeMu.Unlock()
		rejectPlan(st, err)
		return
	}
	tmpPath := s.paths.ConfigJSON + ".restore"
	if err := config.AtomicWrite(tmpPath, plan.Server, 0o640); err != nil {
		s.stateMu.Unlock()
		s.modeMu.Unlock()
		s.respondMutation(w, r, false, CodeInternalError, nil, err.Error(), sess.CSRF)
		return
	}
	defer os.Remove(tmpPath)
	if detail, err := s.ops.ValidateConfig(s.paths, tmpPath); err != nil {
		s.stateMu.Unlock()
		s.modeMu.Unlock()
		s.respondMutation(w, r, false, CodeConfigCheckFailed, nil, maskSecrets(detail, st.Settings), sess.CSRF)
		return
	}

	oldCfg, oldErr := os.ReadFile(s.paths.ConfigJSON)
	if oldErr != nil && !os.IsNotExist(oldErr) {
		s.stateMu.Unlock()
		s.modeMu.Unlock()
		s.respondMutation(w, r, false, CodeInternalError, nil, oldErr.Error(), sess.CSRF)
		return
	}
	if err := config.AtomicWrite(s.paths.ConfigJSON, plan.Server, 0o640); err != nil {
		s.stateMu.Unlock()
		s.modeMu.Unlock()
		s.respondMutation(w, r, false, CodeInternalError, nil, err.Error(), sess.CSRF)
		return
	}
	var fwSpecs []string
	for _, inb := range plan.State.Live {
		fwSpecs = append(fwSpecs, config.FirewallSpecsForInbound(inb)...)
	}
	clusterPort := 0
	if cluster.Inbound != nil && cluster.Inbound.Port > 0 {
		clusterPort = cluster.Inbound.Port
		fwSpecs = append(fwSpecs, fmt.Sprintf("%d/tcp", clusterPort))
	}
	s.ops.OpenFirewall(fwSpecs)
	rollback := func(code, detail string) {
		if err := s.restoreAppliedConfig(oldCfg, oldErr); err != nil {
			code = CodeCustomRestore
			detail = err.Error()
		}
		s.stateMu.Unlock()
		s.modeMu.Unlock()
		s.respondMutation(w, r, false, code, nil, maskSecrets(detail, st.Settings), sess.CSRF)
	}
	if detail, err := s.ops.ReloadCore(s.paths, expectedCorePorts(plan.State, clusterPort)); err != nil {
		rollback(CodeCoreReloadFailed, detail)
		return
	}
	if err := config.SaveState(s.paths, plan.State); err != nil {
		rollback(CodeInternalError, err.Error())
		return
	}
	if len(plan.Client) > 0 {
		s.saveClientCopy(plan.Client)
	}
	s.saveClashCopy(plan.State)
	s.stateMu.Unlock()
	s.modeMu.Unlock()
	s.respondMutation(w, r, true, CodeConfigApplied, nil, "", sess.CSRF)
}
