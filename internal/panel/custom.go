package panel

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
	"github.com/ClashGate/SingGate/internal/update"
)

type customView struct {
	Active   bool   `json:"active"`
	Revision string `json:"revision"`
	Document string `json:"document"`
}

// Caller holds stateMu. The editor shows the on-disk file unchanged so a later
// save cannot write "[managed]" back over real credentials.
func (s *Server) customView(st config.State) (customView, []byte, error) {
	var view customView
	raw, e := os.ReadFile(s.paths.ConfigJSON)
	if e != nil {
		return view, nil, config.ErrCustom
	}
	view.Active = st.CustomActive()
	view.Document = string(raw)
	view.Revision = fmt.Sprintf("%t-%x", view.Active, sha256.Sum256(raw))
	return view, raw, nil
}

// switchCustom opens or closes direct editing. A nil document only changes the
// mode. A non-nil document is a save and is written only after sing-box accepts
// it. Neither direction copies config.json or reloads the core on a mode change.
func (s *Server) switchCustom(revision string, restore bool, document []byte) error {
	if restore {
		if len(document) != 0 {
			return config.ErrCustom
		}
		code, err := s.setCustomMode(false)
		if err != nil && code == CodeCertTaskRunning {
			return config.NewValidationError(code, nil)
		}
		return err
	}
	if document == nil {
		_, err := s.setCustomMode(true)
		return err
	}
	return s.saveCustom(revision, document)
}

// A running certificate task or a busy update lock is reported as its own
// panel code instead of a generic invalid custom configuration.
func (s *Server) customBusyError(lockErr error) error {
	if s.isCertTaskRunning() {
		return config.NewValidationError(CodeCertTaskRunning, nil)
	}
	if errors.Is(lockErr, update.ErrBusy) {
		return config.NewValidationError(CodeUpgradeRunning, nil)
	}
	return config.ErrCustom
}

// setCustomMode is the one switch shared by the settings toggle and the custom
// page. It does not write config.json and does not reload the core.
func (s *Server) setCustomMode(enabled bool) (string, error) {
	s.modeMu.Lock()
	defer s.modeMu.Unlock()
	unlock, e := update.AcquireLock(s.paths)
	if e != nil {
		return "", config.ErrCustom
	}
	defer unlock()
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	st, e := config.LoadState(s.paths)
	if e != nil {
		return "", e
	}
	if s.isCertTaskRunning() {
		return CodeCertTaskRunning, config.ErrCustom
	}
	// Drafts block entry only. Leaving must stay available: apply and discard
	// are already refused while editing is open, so a pending check here would
	// trap the file in custom mode.
	if enabled && len(config.ComputePending(st)) != 0 {
		return CodeCustomInvalid, config.ErrCustom
	}
	st.Settings.CustomServerEnabled = enabled
	st.DefaultConfig = nil
	if e = config.SaveState(s.paths, st); e != nil {
		return "", e
	}
	return "", nil
}

// saveCustom writes the editor bytes after the existing sing-box check. A failed
// check leaves config.json untouched. Success reloads the core so the file that
// was just validated is the one the core runs.
func (s *Server) saveCustom(revision string, document []byte) error {
	if len(document) == 0 || len(document) > config.MaxCustom {
		return config.ErrCustom
	}
	s.modeMu.Lock()
	defer s.modeMu.Unlock()
	unlock, e := update.AcquireLock(s.paths)
	if e != nil {
		return s.customBusyError(e)
	}
	defer unlock()
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	st, e := config.LoadState(s.paths)
	if e != nil || !st.CustomActive() {
		return config.ErrCustom
	}
	if s.isCertTaskRunning() {
		return config.NewValidationError(CodeCertTaskRunning, nil)
	}
	view, old, e := s.customView(st)
	if e != nil || revision != view.Revision {
		return config.ErrCustom
	}
	tmp := s.paths.ConfigJSON + ".custom-new"
	if e = config.AtomicWrite(tmp, document, 0600); e != nil {
		return config.ErrCustom
	}
	defer os.Remove(tmp)
	if _, e = s.ops.ValidateConfig(s.paths, tmp); e != nil {
		return config.ErrCustom
	}
	if e = config.AtomicWrite(s.paths.ConfigJSON, document, 0640); e != nil {
		return config.ErrCustom
	}
	clusterPort := 0
	if cc := s.clusterCompileOptions(); cc.Inbound != nil && cc.Inbound.Port > 0 {
		clusterPort = cc.Inbound.Port
	}
	ports := config.ExpectedCorePorts(st, clusterPort)
	if _, e = s.ops.ReloadCore(s.paths, ports); e != nil {
		if config.AtomicWrite(s.paths.ConfigJSON, old, 0640) != nil {
			return errRestore
		}
		if _, e = s.ops.RestartCore(); e != nil {
			return errRestore
		}
		return config.ErrCustom
	}
	st.ManualConfig = true
	st.DefaultConfig = nil
	if e = config.SaveState(s.paths, st); e != nil {
		if config.AtomicWrite(s.paths.ConfigJSON, old, 0640) != nil {
			return errRestore
		}
		if _, e2 := s.ops.ReloadCore(s.paths, ports); e2 != nil {
			if _, e2 = s.ops.RestartCore(); e2 != nil {
				return errRestore
			}
		}
		return config.ErrCustom
	}
	return nil
}

// resetCustom replaces config.json with the config compiled from the current
// panel state. It reloads the core and leaves custom mode open.
func (s *Server) resetCustom(revision string) error {
	s.modeMu.Lock()
	defer s.modeMu.Unlock()
	unlock, e := update.AcquireLock(s.paths)
	if e != nil {
		return s.customBusyError(e)
	}
	defer unlock()
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	st, e := config.LoadState(s.paths)
	if e != nil || !st.CustomActive() {
		return config.ErrCustom
	}
	if s.isCertTaskRunning() {
		return config.NewValidationError(CodeCertTaskRunning, nil)
	}
	view, old, e := s.customView(st)
	if e != nil || revision != view.Revision {
		return config.ErrCustom
	}
	cc := s.clusterCompileOptions()
	compiled, e := config.CompileRoutedServer(s.paths, st.Settings, st.Inbounds, st.Sources, st.Routing, cc)
	if e != nil || len(compiled) == 0 {
		return config.ErrCustom
	}
	tmp := s.paths.ConfigJSON + ".custom-new"
	if e = config.AtomicWrite(tmp, compiled, 0600); e != nil {
		return config.ErrCustom
	}
	defer os.Remove(tmp)
	if _, e = s.ops.ValidateConfig(s.paths, tmp); e != nil {
		return config.ErrCustom
	}
	if e = config.AtomicWrite(s.paths.ConfigJSON, compiled, 0640); e != nil {
		return config.ErrCustom
	}
	clusterPort := 0
	if cc.Inbound != nil && cc.Inbound.Port > 0 {
		clusterPort = cc.Inbound.Port
	}
	ports := config.ExpectedCorePorts(st, clusterPort)
	if _, e = s.ops.ReloadCore(s.paths, ports); e != nil {
		if config.AtomicWrite(s.paths.ConfigJSON, old, 0640) != nil {
			return errRestore
		}
		if _, e = s.ops.RestartCore(); e != nil {
			return errRestore
		}
		return config.ErrCustom
	}
	st.Live = config.CloneInbounds(st.Inbounds)
	st.LiveSources = cloneSources(st.Sources)
	st.LiveRouting = st.Routing.Clone()
	st.ManualConfig = false
	st.DefaultConfig = nil
	if e = config.SaveState(s.paths, st); e != nil {
		if config.AtomicWrite(s.paths.ConfigJSON, old, 0640) != nil {
			return errRestore
		}
		if _, e2 := s.ops.ReloadCore(s.paths, ports); e2 != nil {
			if _, e2 = s.ops.RestartCore(); e2 != nil {
				return errRestore
			}
		}
		return config.ErrCustom
	}
	return nil
}

var errRestore = fmt.Errorf("restore failed")

// Hold the read lock through the entire mutation, including a slow source
// refresh. refuseCustom keeps routes such as panel apply closed while custom
// editing is open. Certificate, routing, node, and outbound calls pass false.
func (s *Server) withModeLock(refuseCustom bool, next authedHandler) http.HandlerFunc {
	return s.requireAuth(true, func(w http.ResponseWriter, r *http.Request, tok string, sess config.Session) {
		s.modeMu.RLock()
		defer s.modeMu.RUnlock()
		if refuseCustom {
			st, e := config.LoadState(s.paths)
			if e != nil || st.CustomActive() {
				s.writeJSON(w, r, http.StatusConflict, map[string]any{"ok": false, "code": CodeCustomLocked})
				return
			}
		}
		next(w, r, tok, sess)
	})
}

func (s *Server) requireManaged(next authedHandler) http.HandlerFunc {
	return s.withModeLock(true, next)
}

func (s *Server) allowCustom(next authedHandler) http.HandlerFunc {
	return s.withModeLock(false, next)
}

func (s *Server) readCustom() (customView, error) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	st, e := config.LoadState(s.paths)
	if e != nil {
		return customView{}, e
	}
	v, _, e := s.customView(st)
	return v, e
}

func (s *Server) handleCustom(w http.ResponseWriter, r *http.Request, _ string, sess config.Session) {
	var req struct{ Action, Revision, Document string }
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2*config.MaxCustom))
	d.DisallowUnknownFields()
	reject := func(code string) { s.writeJSON(w, r, http.StatusBadRequest, map[string]any{"ok": false, "code": code}) }
	rejectError := func(e error) {
		var ve *config.ValidationError
		if errors.As(e, &ve) {
			reject(ve.Code)
			return
		}
		reject(CodeCustomInvalid)
	}
	if d.Decode(&req) != nil || d.Decode(new(any)) != io.EOF {
		reject(CodeCustomInvalid)
		return
	}
	switch req.Action {
	case "read":
		view, e := s.readCustom()
		if e != nil || !view.Active {
			reject(CodeCustomInvalid)
			return
		}
		s.writeJSON(w, r, http.StatusOK, map[string]any{"ok": true, "custom": view})
	case "apply":
		e := s.switchCustom(req.Revision, false, []byte(req.Document))
		if e == errRestore {
			reject(CodeCustomRestore)
			return
		}
		if e != nil {
			rejectError(e)
			return
		}
		s.respondMutation(w, r, true, CodeConfigApplied, nil, "", sess.CSRF)
	case "reset":
		e := s.resetCustom(req.Revision)
		if e == errRestore {
			reject(CodeCustomRestore)
			return
		}
		if e != nil {
			rejectError(e)
			return
		}
		s.respondMutation(w, r, true, CodeConfigApplied, nil, "", sess.CSRF)
	case "restore":
		// Leaving direct editing does not restore a template or rewrite the file.
		e := s.switchCustom(req.Revision, true, nil)
		if e == errRestore {
			reject(CodeCustomRestore)
			return
		}
		if e != nil {
			rejectError(e)
			return
		}
		s.respondMutation(w, r, true, CodeConfigApplied, nil, "", sess.CSRF)
	default:
		reject(CodeCustomInvalid)
	}
}

func (s *Server) handleCustomSchema(w http.ResponseWriter, r *http.Request, _ string, _ config.Session) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, s.paths.CoreBin, "schema").Output()
	if err != nil || len(out) == 0 {
		s.writeJSON(w, r, http.StatusBadRequest, map[string]any{"ok": false, "code": CodeSchemaFailed})
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="sing-box-schema.json"`)
	s.writeBytes(w, r, http.StatusOK, "application/json; charset=utf-8", out, "no-store")
}
