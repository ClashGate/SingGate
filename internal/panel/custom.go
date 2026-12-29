package panel

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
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

// A fragment is a projection of user-owned fields only. Never put the core
// file, even a masked copy, in an editor response.
func fragmentView(st config.State) customView {
	live := st.Settings.LiveFragment
	draft := live
	if st.CustomDraft != nil {
		draft = *st.CustomDraft
	}
	if draft == "" {
		draft = "{}"
	}
	if live == "" {
		live = "{}"
	}
	revision, _ := json.Marshal([]any{st.CustomActive(), st.ManualConfig, st.CustomDraft, live, st.Routing, st.Sources})
	return customView{Active: st.CustomActive(), Document: draft, Revision: fmt.Sprintf("%x", sha256.Sum256(revision))}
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
		if errors.Is(e, update.ErrBusy) {
			return CodeUpgradeRunning, e
		}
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
	st.Settings.CustomServerEnabled = enabled
	st.DefaultConfig = nil
	if e = config.SaveState(s.paths, st); e != nil {
		return "", e
	}
	return "", nil
}

// Saving a fragment never writes config.json or starts the core.
func (s *Server) saveCustom(revision string, document []byte) error {
	if len(document) == 0 || len(document) > config.MaxCustom {
		return config.ErrCustom
	}
	s.modeMu.RLock()
	defer s.modeMu.RUnlock()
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
	if revision != fragmentView(st).Revision {
		return config.NewValidationError(CodeCustomStale, nil)
	}
	next, e := config.ParseFragment(string(document), st.Sources, st.Routing)
	if e != nil {
		return e
	}
	st.CustomDraft = &next
	if next == st.Settings.LiveFragment && !st.ManualConfig {
		st.CustomDraft = nil
	}
	return config.SaveState(s.paths, st)
}

var errRestore = fmt.Errorf("restore failed")

// Hold the read lock through the entire mutation, including a slow source
// refresh. Only legacy manual files still require a managed-mode guard.
func (s *Server) withModeLock(rejectLegacy bool, next authedHandler) http.HandlerFunc {
	return s.requireAuth(true, func(w http.ResponseWriter, r *http.Request, tok string, sess config.Session) {
		s.modeMu.RLock()
		defer s.modeMu.RUnlock()
		if rejectLegacy {
			st, e := config.LoadState(s.paths)
			if e != nil || st.ManualConfig {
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
	return fragmentView(st), nil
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
	case "save":
		if e := s.saveCustom(req.Revision, []byte(req.Document)); e != nil {
			rejectError(e)
			return
		}
		s.respondMutation(w, r, true, CodeSettingsSaved, nil, "", sess.CSRF)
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
