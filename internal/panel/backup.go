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
		s.respondMutation(w, r, false, CodeBadRequest, nil, "", sess.CSRF)
		return
	}
	b, err := config.DecodeBackup(raw)
	if err != nil {
		s.respondMutation(w, r, false, CodeBadRequest, nil, err.Error(), sess.CSRF)
		return
	}

	s.stateMu.Lock()
	st, err := config.LoadState(s.paths)
	if err != nil {
		s.stateMu.Unlock()
		s.respondMutation(w, r, false, CodeInternalError, nil, err.Error(), sess.CSRF)
		return
	}
	plan, err := b.Plan(s.paths, st, s.ops.PortIsAvailable, s.clusterCompileOptions())
	if err != nil {
		s.stateMu.Unlock()
		s.respondMutation(w, r, false, CodeBadRequest, nil, err.Error(), sess.CSRF)
		return
	}
	tmpPath := s.paths.ConfigJSON + ".restore"
	if err := config.AtomicWrite(tmpPath, plan.Server, 0o640); err != nil {
		s.stateMu.Unlock()
		s.respondMutation(w, r, false, CodeInternalError, nil, err.Error(), sess.CSRF)
		return
	}
	defer os.Remove(tmpPath)
	if detail, err := s.ops.ValidateConfig(s.paths, tmpPath); err != nil {
		s.stateMu.Unlock()
		s.respondMutation(w, r, false, CodeConfigCheckFailed, nil, detail, sess.CSRF)
		return
	}

	oldCfg, _ := os.ReadFile(s.paths.ConfigJSON)
	if err := config.AtomicWrite(s.paths.ConfigJSON, plan.Server, 0o640); err != nil {
		s.stateMu.Unlock()
		s.respondMutation(w, r, false, CodeInternalError, nil, err.Error(), sess.CSRF)
		return
	}
	var fwSpecs []string
	var ports []int
	for _, inb := range plan.State.Live {
		fwSpecs = append(fwSpecs, config.FirewallSpecsForInbound(inb)...)
		ports = append(ports, inb.Port)
	}
	if cc := s.clusterCompileOptions(); cc.Inbound != nil && cc.Inbound.Port > 0 {
		fwSpecs = append(fwSpecs, fmt.Sprintf("%d/tcp", cc.Inbound.Port))
		ports = append(ports, cc.Inbound.Port)
	}
	s.ops.OpenFirewall(fwSpecs)
	if detail, err := s.ops.ReloadCore(s.paths, ports); err != nil {
		if len(oldCfg) > 0 {
			_ = config.AtomicWrite(s.paths.ConfigJSON, oldCfg, 0o640)
			_, _ = s.ops.RestartCore()
		}
		s.stateMu.Unlock()
		s.respondMutation(w, r, false, CodeCoreReloadFailed, nil, detail, sess.CSRF)
		return
	}
	if len(plan.Client) > 0 {
		_ = config.AtomicWrite(s.paths.Root+"/client/singbox.json", plan.Client, 0o640)
	}
	if err := config.SaveState(s.paths, plan.State); err != nil {
		s.stateMu.Unlock()
		s.respondMutation(w, r, false, CodeInternalError, nil, err.Error(), sess.CSRF)
		return
	}
	s.stateMu.Unlock()
	s.respondMutation(w, r, true, CodeConfigApplied, nil, "", sess.CSRF)
}
