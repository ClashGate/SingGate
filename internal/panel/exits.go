package panel

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"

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

func clampUTF8Bytes(s string, maxBytes int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.TrimSpace(s))
	if len(s) <= maxBytes {
		return s
	}
	out := make([]byte, 0, maxBytes)
	for _, r := range s {
		if len(out)+len(string(r)) > maxBytes {
			break
		}
		out = append(out, string(r)...)
	}
	return strings.TrimSpace(string(out))
}

func deriveSourceName(src config.Source) string {
	if src.URL != "" {
		if u, err := url.Parse(src.URL); err == nil {
			if host := clampUTF8Bytes(u.Hostname(), 112); host != "" {
				return host
			}
		}
		return "subscription"
	}
	if len(src.Nodes) > 0 {
		base := clampUTF8Bytes(src.Nodes[0].Tag, 96)
		if base == "" {
			base = "node"
		}
		if len(src.Nodes) > 1 {
			return fmt.Sprintf("%s (+%d)", base, len(src.Nodes)-1)
		}
		return base
	}
	return "node"
}

func uniqueSourceName(base string, existing []config.Source) string {
	taken := make(map[string]bool, len(existing))
	for _, s := range existing {
		taken[s.Name] = true
	}
	if !taken[base] {
		return base
	}
	prefix := clampUTF8Bytes(base, 112)
	for n := 2; ; n++ {
		cand := fmt.Sprintf("%s (%d)", prefix, n)
		if !taken[cand] {
			return cand
		}
	}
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
	autoName := action == "" && strings.TrimSpace(in.Name) == ""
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
		if autoName {
			src.Name = deriveSourceName(src)
		}
	}
	if err := s.changeSource(action, id, src, autoName); err != nil {
		if ve, ok := err.(*config.ValidationError); ok {
			s.writeJSON(w, r, 400, map[string]any{"ok": false, "code": ve.Code, "params": ve.Params})
			return
		}
		reject()
		return
	}
	s.respondMutation(w, r, true, CodeOK, nil, "", sess.CSRF)
}

func (s *Server) changeSource(action, id string, src config.Source, autoName bool) error {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	st, e := config.LoadState(s.paths)
	if e != nil {
		return e
	}
	used := map[string]bool{}
	for _, existing := range st.Sources {
		if action == "refresh" && existing.ID == id {
			continue
		}
		for _, node := range existing.Nodes {
			used[node.Tag] = true
		}
	}
	for _, node := range src.Nodes {
		if used[node.Tag] || config.ImportedTagInUse(st.ImportedNodes, node.Tag, true) {
			return config.NewValidationError(CodeDuplicateNodeName, map[string]any{"name": node.Tag})
		}
	}
	if action == "" {
		if autoName {
			src.Name = uniqueSourceName(src.Name, st.Sources)
		}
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
	if !config.ValidSources(st.Sources) {
		return config.ErrImport
	}
	if st.Routing.Validate(config.ServerTargetsForCluster(st.Sources, s.clusterCompileOptions())) != nil {
		return config.NewValidationError(CodeOutboundRoutingConflict, nil)
	}
	return config.SaveState(s.paths, st)
}
