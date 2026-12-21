package panel

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/ClashGate/SingGate/internal/config"
)

func (s *Server) handleRouting(w http.ResponseWriter, r *http.Request, _ string, sess config.Session) {
	var policy *config.ClientRouting
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10))
	d.DisallowUnknownFields()
	if d.Decode(&policy) != nil || policy == nil || d.Decode(new(any)) != io.EOF {
		s.respondMutation(w, r, false, CodeInvalidRouting, nil, "", sess.CSRF)
		return
	}
	s.stateMu.Lock()
	st, err := config.LoadState(s.paths)
	if err == nil {
		if r.URL.Path == "/api/client-routing" {
			err = policy.ValidateClient()
			st.ClientRouting = policy.Clone()
		} else {
			err = policy.Validate(config.ServerTargets(st.Sources, s.clusterCompileOptions().Exits...))
			if policy.DisableRegional {
				err = config.ErrRouting
			}
			st.Routing = policy.Routing.Clone()
		}
		if err == nil {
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
