package panel

import (
	"context"
	"crypto/sha256"
	"encoding/json"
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

// Caller holds stateMu. Never return a file that differs from the managed
// baseline in a protected section, even if modified externally.
func (s *Server) customView(st config.State) (customView, []byte, error) {
	var view customView
	raw, e := os.ReadFile(s.paths.ConfigJSON)
	if e != nil {
		return view, nil, config.ErrCustom
	}
	base := raw
	if st.CustomActive() {
		base = st.DefaultConfig
	}
	if !config.ManagedDefault(s.paths, st, base, s.clusterCompileOptions()) {
		return view, nil, config.ErrCustom
	}
	doc, e := config.EditorDocument(raw)
	if e != nil {
		return view, nil, e
	}
	if st.CustomActive() {
		if _, e = config.CustomCandidate(base, doc); e != nil {
			return view, nil, e
		}
	}
	view.Active = st.CustomActive()
	view.Document = string(doc)
	view.Revision = fmt.Sprintf("%t-%x", view.Active, sha256.Sum256(doc))
	return view, raw, nil
}

// No separate custom draft is published. Commit the mode only after reload.
// Managed listener ports cannot change, so no firewall operations are needed.
func (s *Server) switchCustom(revision string, restore bool, document []byte) error {
	s.modeMu.Lock()
	defer s.modeMu.Unlock()
	unlock, e := update.AcquireLock(s.paths)
	if e != nil {
		return config.ErrCustom
	}
	defer unlock()
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	st, e := config.LoadState(s.paths)
	if e != nil || s.isCertTaskRunning() || len(config.ComputePending(st)) != 0 {
		return config.ErrCustom
	}
	view, old, e := s.customView(st)
	if e != nil || revision != view.Revision {
		return config.ErrCustom
	}
	var next []byte
	if restore {
		if !view.Active || len(document) != 0 {
			return config.ErrCustom
		}
		next = st.DefaultConfig
		if fresh, ferr := CompileLiveServer(s.paths, st, st.Settings); ferr == nil {
			var curObj, freshObj any
			if json.Unmarshal(next, &curObj) == nil && json.Unmarshal(fresh, &freshObj) == nil {
				curBytes, _ := json.Marshal(curObj)
				freshBytes, _ := json.Marshal(freshObj)
				if string(curBytes) != string(freshBytes) {
					next = fresh
				}
			}
		}
		st.DefaultConfig = nil
	} else {
		if !view.Active {
			st.DefaultConfig = old
		}
		next, e = config.CustomCandidate(st.DefaultConfig, document)
		if e != nil {
			return e
		}
	}
	tmp := s.paths.ConfigJSON + ".custom-new"
	if e = config.AtomicWrite(tmp, next, 0600); e != nil {
		return config.ErrCustom
	}
	defer os.Remove(tmp)
	if _, e = s.ops.ValidateConfig(s.paths, tmp); e != nil {
		return config.ErrCustom
	}
	if e = config.AtomicWrite(s.paths.ConfigJSON, next, 0640); e != nil {
		return config.ErrCustom
	}
	clusterPort := 0
	if cc := s.clusterCompileOptions(); cc.Inbound != nil && cc.Inbound.Port > 0 {
		clusterPort = cc.Inbound.Port
	}
	ports := config.ExpectedCorePorts(st, clusterPort)
	if _, e = s.ops.ReloadCore(s.paths, ports); e == nil {
		if e = config.SaveState(s.paths, st); e == nil {
			if restore {
				select {
				case s.certWake <- struct{}{}:
				default:
				}
			}
			return nil
		}
	}
	if config.AtomicWrite(s.paths.ConfigJSON, old, 0640) != nil {
		return errRestore
	}
	if _, e = s.ops.RestartCore(); e != nil {
		return errRestore
	}
	return config.ErrCustom
}

var errRestore = fmt.Errorf("restore failed")

// Hold the read lock through the entire mutation, including a slow source
// refresh. A transition also checks for asynchronous certificate work.
func (s *Server) requireManaged(next authedHandler) http.HandlerFunc {
	return s.requireAuth(true, func(w http.ResponseWriter, r *http.Request, tok string, sess config.Session) {
		s.modeMu.RLock()
		defer s.modeMu.RUnlock()
		st, e := config.LoadState(s.paths)
		if e != nil || st.CustomActive() {
			s.writeJSON(w, r, http.StatusConflict, map[string]any{"ok": false, "code": CodeCustomLocked})
			return
		}
		next(w, r, tok, sess)
	})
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
	if d.Decode(&req) != nil || d.Decode(new(any)) != io.EOF {
		reject(CodeCustomInvalid)
		return
	}
	switch req.Action {
	case "read":
		st, err := config.LoadState(s.paths)
		if err != nil {
			reject(CodeCustomLocked)
			return
		}
		view, e := s.readCustom()
		if e != nil {
			reject(CodeCustomInvalid)
			return
		}
		if !st.Settings.CustomServerEnabled && !st.CustomActive() {
			reject(CodeCustomLocked)
			return
		}
		s.writeJSON(w, r, http.StatusOK, map[string]any{"ok": true, "custom": view})
	case "apply", "restore":
		st, err := config.LoadState(s.paths)
		if err != nil || (!st.Settings.CustomServerEnabled && !st.CustomActive()) {
			reject(CodeCustomLocked)
			return
		}
		e := s.switchCustom(req.Revision, req.Action == "restore", []byte(req.Document))
		if e == errRestore {
			reject(CodeCustomRestore)
			return
		}
		if e != nil {
			reject(CodeCustomInvalid)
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
