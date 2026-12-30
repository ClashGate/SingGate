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
	"reflect"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
	"github.com/ClashGate/SingGate/internal/update"
)

type customView struct {
	Active   bool   `json:"active"`
	Revision string `json:"revision"`
	Document string `json:"document"`
}

func draftRevision(value any) string {
	raw, _ := json.Marshal(value)
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

func editorRevision(st config.State) string {
	return draftRevision([]any{st.CustomActive(), st.ManualConfig, st.CustomDraft, st.Settings.LiveFragment, st.Inbounds, st.Sources, st.Routing, st.ImportedNodes})
}

func editorView(st config.State) (customView, error) {
	doc, e := config.ServerEditorDocument(st)
	if e != nil {
		return customView{}, e
	}
	return customView{Active: st.CustomActive(), Document: doc, Revision: editorRevision(st)}, nil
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

// Fetch new SRS files outside the state lock. Recheck the entire draft before
// committing, so a concurrent panel edit cannot be lost during a download.
func (s *Server) saveCustom(ctx context.Context, revision string, document []byte) error {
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
	// The first pass checks the whole document before doing any network I/O.
	// A second pass is needed only for a new or changed external rule source.
	stage := func(ready bool) (*config.Routing, error) {
		s.stateMu.Lock()
		defer s.stateMu.Unlock()
		st, err := config.LoadState(s.paths)
		if err != nil || !st.CustomActive() {
			return nil, config.ErrCustom
		}
		if s.isCertTaskRunning() {
			return nil, config.NewValidationError(CodeCertTaskRunning, nil)
		}
		if revision != editorRevision(st) {
			return nil, config.NewValidationError(CodeCustomStale, nil)
		}
		next, err := config.StageServerEditor(st, document, s.clusterCompileOptions(), s.ops.PortIsAvailable)
		if err != nil {
			return nil, err
		}
		if !ready && !reflect.DeepEqual(st.Routing, next.Routing) {
			for _, g := range next.Routing.Groups {
				for _, id := range g.RuleSets {
					if _, external := config.ExternalRuleID(id); external {
						return &next.Routing, nil
					}
				}
			}
		}
		return nil, config.SaveState(s.paths, next)
	}
	policy, err := stage(false)
	if err != nil || policy == nil {
		return err
	}
	if err := s.prepareExternalRules(ctx, *policy); err != nil {
		return config.NewValidationError(CodeRuleFetchFailed, nil)
	}
	_, err = stage(true)
	return err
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
	return editorView(st)
}

func (s *Server) handleCustom(w http.ResponseWriter, r *http.Request, _ string, sess config.Session) {
	var req struct{ Action, Revision, Document string }
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2*config.MaxCustom))
	d.DisallowUnknownFields()
	reject := func(code string) { s.writeJSON(w, r, http.StatusBadRequest, map[string]any{"ok": false, "code": code}) }
	rejectError := func(e error) {
		var ve *config.ValidationError
		if errors.Is(e, config.ErrRouting) {
			reject(CodeInvalidRouting)
			return
		}
		if errors.Is(e, config.ErrImport) {
			reject(CodeInvalidImport)
			return
		}
		if errors.As(e, &ve) {
			s.writeJSON(w, r, http.StatusBadRequest, map[string]any{"ok": false, "code": ve.Code, "params": ve.Params})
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
		if e := s.saveCustom(r.Context(), req.Revision, []byte(req.Document)); e != nil {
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
