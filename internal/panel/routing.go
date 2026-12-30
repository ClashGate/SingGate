package panel

import (
	"encoding/json"
	"io"
	"net/http"
	"reflect"

	"github.com/ClashGate/SingGate/internal/config"
)

func (s *Server) handleRouting(w http.ResponseWriter, r *http.Request, _ string, sess config.Session) {
	if r.URL.Path == "/api/client-routing" {
		s.respondMutation(w, r, false, CodeInvalidRouting, nil, "", sess.CSRF)
		return
	}
	var req *struct {
		config.Routing
		Revision string `json:"revision"`
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10))
	d.DisallowUnknownFields()
	if d.Decode(&req) != nil || req == nil || d.Decode(new(any)) != io.EOF {
		s.respondMutation(w, r, false, CodeInvalidRouting, nil, "", sess.CSRF)
		return
	}
	// Validate shape and targets before network I/O, then recheck targets
	// under the write lock in case they changed during the download.
	s.stateMu.Lock()
	snapshot, loadErr := config.LoadState(s.paths)
	s.stateMu.Unlock()
	if loadErr != nil {
		s.respondMutation(w, r, false, CodeInternalError, nil, "", sess.CSRF)
		return
	}
	// Catch edits made before the request arrived. Older clients omit the revision.
	if req.Revision != "" && req.Revision != draftRevision(snapshot.Routing) {
		s.respondMutation(w, r, false, CodeRoutingChanged, nil, "", sess.CSRF)
		return
	}
	policy := req.Routing
	if policy.Validate(config.ServerTargetsForCluster(snapshot.Sources, s.clusterCompileOptions())) != nil {
		s.respondMutation(w, r, false, CodeInvalidRouting, nil, "", sess.CSRF)
		return
	}
	if err := s.prepareExternalRules(r.Context(), policy); err != nil {
		s.respondMutation(w, r, false, CodeRuleFetchFailed, nil, "", sess.CSRF)
		return
	}
	s.stateMu.Lock()
	st, err := config.LoadState(s.paths)
	if err == nil && !reflect.DeepEqual(snapshot.Routing, st.Routing) {
		s.stateMu.Unlock()
		s.respondMutation(w, r, false, CodeRoutingChanged, nil, "", sess.CSRF)
		return
	}
	if err == nil {
		err = policy.Validate(config.ServerTargetsForCluster(st.Sources, s.clusterCompileOptions()))
		if err == nil {
			st.Routing = policy.Clone()
			err = config.SaveState(s.paths, st)
		}
	}
	s.stateMu.Unlock()
	if err != nil {
		code := CodeInternalError
		if err == config.ErrRouting {
			code = CodeInvalidRouting
		}
		s.respondMutation(w, r, false, code, nil, "", sess.CSRF)
		return
	}
	s.respondMutation(w, r, true, CodeOK, nil, "", sess.CSRF)
}
