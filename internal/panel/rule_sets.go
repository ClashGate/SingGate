package panel

import (
	"net/http"

	"github.com/ClashGate/SingGate/internal/rulesets"
)

func (s *Server) handleRuleSet(w http.ResponseWriter, r *http.Request) {
	data, err := rulesets.Read(r.PathValue("name"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	s.writeBytes(w, r, http.StatusOK, "application/octet-stream", data, "public, max-age=3600")
}
