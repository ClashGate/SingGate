package panel

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/ClashGate/SingGate/internal/config"
)

type sourceView struct {
	ID     string           `json:"id"`
	Name   string           `json:"name"`
	Remote bool             `json:"remote"`
	Tags   []string         `json:"tags"`
	Nodes  []sourceNodeView `json:"nodes"`
}

type sourceNodeView struct {
	Tag      string `json:"tag"`
	Type     string `json:"type"`
	Endpoint string `json:"endpoint"`
	ShareURI string `json:"share_uri,omitempty"`
}

func sourceViews(sources []config.Source) []sourceView {
	views := make([]sourceView, 0, len(sources))
	for _, src := range sources {
		v := sourceView{ID: src.ID, Name: src.Name, Remote: src.URL != ""}
		for _, n := range src.Nodes {
			v.Tags = append(v.Tags, n.Tag+" · "+n.Type)
			v.Nodes = append(v.Nodes, sourceNodeView{
				Tag:      n.Tag,
				Type:     n.Type,
				Endpoint: net.JoinHostPort(n.Server, strconv.Itoa(int(n.Port))),
				ShareURI: config.BuildExitShareURI(n),
			})
		}
		views = append(views, v)
	}
	return views
}

func (s *Server) handleExits(w http.ResponseWriter, r *http.Request, _ string, sess config.Session) {
	reject := func() { s.writeJSON(w, r, 400, map[string]any{"ok": false, "code": CodeInvalidImport}) }
	var in struct{ Raw, URL, Name string }
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2*config.MaxImport))
	d.DisallowUnknownFields()
	if d.Decode(&in) != nil || d.Decode(new(any)) != io.EOF {
		reject()
		return
	}
	id := r.PathValue("id")
	action := r.PathValue("action")
	if action == "" {
		if strings.TrimSpace(in.Name) == "" {
			reject()
			return
		}
	}
	src := config.Source{ID: config.TokenHex(16), Name: strings.TrimSpace(in.Name), URL: strings.TrimSpace(in.URL)}
	switch action {
	case "refresh":
		s.stateMu.Lock()
		st, e := config.LoadState(s.paths)
		s.stateMu.Unlock()
		i := slices.IndexFunc(st.Sources, func(x config.Source) bool { return x.ID == id })
		if e != nil || i < 0 || st.Sources[i].URL == "" {
			reject()
			return
		}
		src = st.Sources[i]
	case "delete":
	case "":
		if r.URL.Path == "/api/convert" && src.URL != "" || (src.URL == "") == (in.Raw == "") {
			reject()
			return
		}
	default:
		reject()
		return
	}
	if action != "delete" {
		var err error
		if src.URL != "" {
			in.Raw, err = s.fetchSource(r.Context(), src.URL)
			if err != nil {
				status := http.StatusBadRequest
				code := CodeInvalidImport
				if s.sourceHTTP != nil {
					status = http.StatusBadGateway
					code = CodeSourceFetchFailed
				}
				s.writeJSON(w, r, status, map[string]any{"ok": false, "code": code, "detail": err.Error()})
				return
			}
		}
		src.Nodes, err = config.ParseExits(in.Raw)
		if err != nil {
			reject()
			return
		}
		if r.URL.Path == "/api/convert" {
			s.writeJSON(w, r, 200, map[string]any{"ok": true, "nodes": src.Nodes})
			return
		}
	}
	if err := s.changeSource(action, id, src); err != nil {
		reject()
		return
	}
	s.respondMutation(w, r, true, CodeOK, nil, "", sess.CSRF)
}

func (s *Server) changeSource(action, id string, src config.Source) error {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	st, e := config.LoadState(s.paths)
	if e != nil {
		return e
	}
	if action == "" {
		st.Sources = append(st.Sources, src)
	} else {
		i := slices.IndexFunc(st.Sources, func(x config.Source) bool { return x.ID == id })
		if i < 0 {
			return config.ErrImport
		}
		if action == "delete" {
			st.Sources = slices.Delete(st.Sources, i, i+1)
		} else {
			if st.Sources[i].URL != src.URL {
				return config.ErrImport
			}
			st.Sources[i] = src
		}
	}
	if !config.ValidSources(st.Sources) || st.Routing.Validate(config.ServerTargets(st.Sources, s.clusterCompileOptions().Exits...)) != nil {
		return config.ErrImport
	}
	return config.SaveState(s.paths, st)
}
