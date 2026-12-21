package panel

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
	"github.com/ClashGate/SingGate/internal/version"
)

const bridgeLimit = 32
const bridgePrefix = "bridge:"
const bridgeMaxJSON = 256 << 10

var bridgeMemberToken = regexp.MustCompile(`^[A-Za-z0-9_-]{32,96}$`)
var bridgeUUID = regexp.MustCompile("^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$")

type bridgeLink struct {
	Origin string `json:"origin"`
	Key    string `json:"key"`
}
type bridgeTicket struct {
	origin  string
	expires time.Time
}
type bridgeState struct {
	sync.Mutex
	tickets map[string]bridgeTicket
}
type bridgeNode struct {
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Server   string `json:"server,omitempty"`
	Port     int    `json:"port,omitempty"`
	SNI      string `json:"sni,omitempty"`
	UUID     string `json:"uuid,omitempty"`
	Password string `json:"password,omitempty"`
	CC       string `json:"cc,omitempty"`
}
type bridgeReply struct {
	Product string       `json:"product"`
	Version string       `json:"version"`
	Members []string     `json:"members"`
	Nodes   []bridgeNode `json:"nodes"`
	Token   string       `json:"token,omitempty"`
	URL     string       `json:"url,omitempty"`
}

func (s *Server) bridgePath() string { return filepath.Join(s.paths.Root, "bridge.json") }

// bridge.mu guards disk reads/writes, ticket issuance and redemption.
func (s *Server) readBridge() ([]bridgeLink, error) {
	raw, err := os.ReadFile(s.bridgePath())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil || len(raw) > 64<<10 {
		return nil, errPeer
	}
	var links []bridgeLink
	if json.Unmarshal(raw, &links) != nil || len(links) > bridgeLimit {
		return nil, errPeer
	}
	return links, nil
}
func findBridge(links []bridgeLink, origin string) int {
	return slices.IndexFunc(links, func(l bridgeLink) bool { return l.Origin == origin })
}
func bridgeViewName(name string) bool {
	return name != "" && len(name) <= 256 && !strings.ContainsAny(name, "\r\n\x00")
}

func bridgeTag(peer, name string) string { return makeImportedTag(peer, name) }
func bridgeSource(peer string) string    { return bridgePrefix + peer }

func bridgeOutbound(n bridgeNode) (map[string]any, bool) {
	if !config.NodeNameRe.MatchString(n.Name) || n.Port < 1 || n.Port > 65535 ||
		(!config.IsValidDomain(n.Server, false) && !config.IsIP(n.Server)) ||
		len(n.Password) < 1 || len(n.Password) > 256 || strings.ContainsAny(n.Password, "\r\n\x00") {
		return nil, false
	}
	o := map[string]any{"type": n.Kind, "tag": n.Name, "server": n.Server, "server_port": n.Port, "password": n.Password}
	switch n.Kind {
	case "shadowsocks":
		if n.SNI != "" || n.UUID != "" || n.CC != "" {
			return nil, false
		}
		o["method"] = "aes-256-gcm"
	case "anytls", "hysteria2", "tuic":
		if !config.IsValidDomain(n.SNI, false) && !config.IsIP(n.SNI) {
			return nil, false
		}
		tlsOptions := map[string]any{"enabled": true, "server_name": n.SNI}
		if n.Kind != "anytls" {
			tlsOptions["alpn"] = []string{"h3"}
		}
		o["tls"] = tlsOptions
		if n.Kind == "tuic" {
			if !bridgeUUID.MatchString(n.UUID) || !slices.Contains([]string{"bbr", "cubic", "new_reno"}, n.CC) {
				return nil, false
			}
			o["uuid"], o["congestion_control"], o["udp_relay_mode"] = n.UUID, n.CC, "native"
			o["zero_rtt_handshake"] = false
		} else if n.UUID != "" || n.CC != "" {
			return nil, false
		}
	default:
		return nil, false
	}
	return o, true
}

func (s *Server) bridgeSnapshot() (bridgeReply, error) {
	st, e := config.LoadState(s.paths)
	if e != nil || len(st.Live) > maxSummaries {
		return bridgeReply{}, errPeer
	}
	res := bridgeReply{Product: "singgate", Version: version.Version, Nodes: []bridgeNode{}, Members: []string{}}
	host := config.BaseDomain(st.Settings)
	for _, n := range st.Live {
		row := bridgeNode{Name: n.Name, Kind: string(n.Kind)}
		switch n.Kind {
		case config.ProtoHysteria2, config.ProtoAnyTLS, config.ProtoTUIC, config.ProtoShadowsocks:
			row.Server, row.Port, row.Password = host, n.Port, n.Password
			if n.Kind != config.ProtoShadowsocks {
				row.SNI = host
			}
			if n.Kind == config.ProtoTUIC {
				row.UUID, row.CC = n.UUID, n.CongestionControl
				if row.CC == "" {
					row.CC = "bbr"
				}
			}
			if _, ok := bridgeOutbound(row); !ok || n.Obfs != "" {
				row = bridgeNode{Name: n.Name, Kind: string(n.Kind)}
			}
		}
		res.Nodes = append(res.Nodes, row)
	}
	members, err := s.bridgeMemberOrigins()
	if err != nil {
		return bridgeReply{}, err
	}
	res.Members = members
	return res, nil
}

// Only the anchor's own native links are exported. Existing bridge links
// must never expand what another cluster member is allowed to introduce.
func (s *Server) bridgeMemberOrigins() ([]string, error) {
	s.cluster.Lock()
	defer s.cluster.Unlock()
	peers, err := s.peersLocked()
	if err != nil {
		return nil, err
	}
	members := make([]string, 0, len(peers))
	for _, p := range peers {
		if !p.LegacyLimited {
			members = append(members, p.Origin)
		}
	}
	return members, nil
}

func (s *Server) bridgeAuthorized(origin, key string) bool {
	s.bridge.Lock()
	defer s.bridge.Unlock()
	links, err := s.readBridge()
	i := findBridge(links, origin)
	return err == nil && i >= 0 && config.ConstantTimeEqual(links[i].Key, key)
}

func (s *Server) bridgeNativeLogin(ctx context.Context, supplied string) (string, error) {
	target, err := peerOrigin(supplied)
	if err != nil || target != supplied {
		return "", errPeer
	}
	members, err := s.bridgeMemberOrigins()
	if err != nil || !slices.Contains(members, target) {
		return "", errPeer
	}
	login, err := s.openPeerSSO(ctx, target)
	if err != nil {
		return "", err
	}
	members, err = s.bridgeMemberOrigins()
	if err != nil || !slices.Contains(members, target) {
		return "", errPeer
	}
	return login, nil
}

func isMemberLogin(raw, target string) bool {
	const prefix = "/cluster-login?token="
	t, ok := strings.CutPrefix(raw, target+prefix)
	return ok && bridgeMemberToken.MatchString(t)
}

func (s *Server) peerBridge(w http.ResponseWriter, r *http.Request) {
	fail := func() { s.writeJSON(w, r, 403, map[string]bool{"ok": false}) }
	if !s.httpsMode || r.TLS == nil || r.URL.RawQuery != "" {
		fail()
		return
	}
	action := r.PathValue("action")
	if action != "snapshot" && action != "sso" && action != "members" && action != "member-sso" {
		fail()
		return
	}
	key, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	origin := r.Header.Get("X-Bridge-Origin")
	if !ok || !validKey(key) || !strings.EqualFold(r.Header.Get("X-Bridge-Product"), "clashgate") {
		fail()
		return
	}
	s.bridge.Lock()
	links, err := s.readBridge()
	i := findBridge(links, origin)
	if err != nil || i < 0 || !config.ConstantTimeEqual(links[i].Key, key) {
		s.bridge.Unlock()
		fail()
		return
	}
	if action == "sso" {
		now := time.Now()
		for k, t := range s.bridge.tickets {
			if !t.expires.After(now) {
				delete(s.bridge.tickets, k)
			}
		}
		if len(s.bridge.tickets) >= bridgeLimit*2 {
			s.bridge.Unlock()
			fail()
			return
		}
		if s.bridge.tickets == nil {
			s.bridge.tickets = map[string]bridgeTicket{}
		}
		t := config.TokenHex(32)
		s.bridge.tickets[t] = bridgeTicket{origin, now.Add(30 * time.Second)}
		s.bridge.Unlock()
		s.writeJSON(w, r, 200, bridgeReply{Product: "singgate", Version: version.Version, Token: t})
		return
	}
	s.bridge.Unlock()
	out := bridgeReply{Product: "singgate", Version: version.Version}
	switch action {
	case "members":
		out.Nodes = []bridgeNode{}
		out.Members, err = s.bridgeMemberOrigins()
	case "member-sso":
		out.URL, err = s.bridgeNativeLogin(r.Context(), r.Header.Get("X-Bridge-Member"))
	default:
		out, err = s.bridgeSnapshot()
	}
	raw, e := json.Marshal(out)
	if err != nil || !s.bridgeAuthorized(origin, key) || e != nil || len(raw) > bridgeMaxJSON {
		fail()
		return
	}
	s.writeBytes(w, r, 200, "application/json", raw, "no-store")
}

func (s *Server) bridgeLogin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	t := q.Get("token")
	if !s.httpsMode || r.TLS == nil || len(q) != 1 || !validKey(t) {
		http.Redirect(w, r, "/login", 303)
		return
	}
	s.bridge.Lock()
	defer s.bridge.Unlock()
	entry, ok := s.bridge.tickets[t]
	delete(s.bridge.tickets, t)
	links, e := s.readBridge()
	if !ok || e != nil || !time.Now().Before(entry.expires) || findBridge(links, entry.origin) < 0 {
		http.Redirect(w, r, "/login", 303)
		return
	}
	if _, session, ok := s.currentSession(w, r); ok && session.PeerOrigin == "" {
		http.Redirect(w, r, "/", 303)
		return
	}
	session, _ := s.sessions.CreatePeerSession(bridgeSource(entry.origin))
	http.SetCookie(w, s.sessionCookie(session, int(config.SessionTTL.Seconds())))
	http.Redirect(w, r, "/", 303)
}

func (s *Server) callBridge(ctx context.Context, link bridgeLink, action, member string) (bridgeReply, error) {
	var out bridgeReply
	st, e := config.LoadState(s.paths)
	origin, e2 := peerOrigin(config.PanelBaseURL(st.Settings))
	if e != nil || e2 != nil || origin == link.Origin {
		return out, errPeer
	}
	req, e := http.NewRequestWithContext(ctx, "POST", link.Origin+"/api/bridge/v1/"+action, bytes.NewReader(nil))
	if e != nil {
		return out, e
	}
	req.Header.Set("Authorization", "Bearer "+link.Key)
	req.Header.Set("X-Bridge-Origin", origin)
	req.Header.Set("X-Bridge-Product", "singgate")
	if member != "" {
		req.Header.Set("X-Bridge-Member", member)
	}
	var tr http.RoundTripper = &http.Transport{DialContext: peerDial(st.Settings), TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}, DisableCompression: true, DisableKeepAlives: true, MaxResponseHeaderBytes: 8192}
	if s.cluster.transport != nil {
		tr = s.cluster.transport
	}
	cl := http.Client{Transport: tr, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return errPeer }}
	resp, e := cl.Do(req)
	if e != nil {
		return out, errPeer
	}
	defer resp.Body.Close()
	raw, e := io.ReadAll(io.LimitReader(resp.Body, bridgeMaxJSON+1))
	if e != nil || resp.StatusCode != 200 || len(raw) > bridgeMaxJSON || json.Unmarshal(raw, &out) != nil ||
		out.Product != "clashgate" || !panelVersion.MatchString(out.Version) || len(out.Nodes) > maxSummaries || len(out.Members) > bridgeLimit {
		return bridgeReply{}, errPeer
	}
	return out, nil
}

func (s *Server) manageBridge(w http.ResponseWriter, r *http.Request, _ string, sess config.Session) {
	fail := func() { s.writeJSON(w, r, 400, map[string]bool{"ok": false}) }
	if !s.httpsMode || r.TLS == nil {
		fail()
		return
	}
	var q struct{ Action, Origin, Key, Name, Member string }
	if status, _ := s.decodeJSONBody(r, &q); status != 0 {
		fail()
		return
	}
	// A peer-issued session cannot turn this panel into a sign-in relay.
	if sess.PeerOrigin != "" && q.Action != "list" {
		fail()
		return
	}
	st, e := config.LoadState(s.paths)
	if e != nil {
		fail()
		return
	}
	own, _ := peerOrigin(config.PanelBaseURL(st.Settings))
	if own == "" {
		fail()
		return
	}
	origin, e := peerOrigin(q.Origin)
	if q.Action != "list" && (e != nil || origin == own) {
		fail()
		return
	}
	s.bridge.Lock()
	links, e := s.readBridge()
	if e != nil {
		s.bridge.Unlock()
		fail()
		return
	}
	i := findBridge(links, origin)
	if q.Action == "save" || q.Action == "remove" {
		switch q.Action {
		case "save":
			if !validKey(q.Key) || i < 0 && len(links) >= bridgeLimit {
				s.bridge.Unlock()
				fail()
				return
			}
			for j, p := range links {
				if j != i && config.ConstantTimeEqual(p.Key, q.Key) {
					s.bridge.Unlock()
					fail()
					return
				}
			}
			link := bridgeLink{origin, q.Key}
			if i < 0 {
				links = append(links, link)
			} else {
				links[i] = link
			}
		case "remove":
			if i < 0 {
				s.bridge.Unlock()
				fail()
				return
			}
			links = slices.Delete(links, i, i+1)
		}
		raw, _ := json.Marshal(links)
		e = config.AtomicWrite(s.bridgePath(), raw, 0600)
		if e == nil {
			for k, t := range s.bridge.tickets {
				if t.origin == origin {
					delete(s.bridge.tickets, k)
				}
			}
			s.sessions.RevokePeerSessions(bridgeSource(origin))
		}
		s.bridge.Unlock()
		if e != nil {
			fail()
			return
		}
		if q.Action == "remove" {
			s.pruneImportedNodes(bridgeSource(origin))
		}
		s.bridgeList(w, r, links)
		return
	}
	if q.Action == "list" {
		s.bridge.Unlock()
		s.bridgeList(w, r, links)
		return
	}
	if i < 0 {
		s.bridge.Unlock()
		fail()
		return
	}
	link := links[i]
	s.bridge.Unlock()
	action := "snapshot"
	var member string
	switch q.Action {
	case "open":
		action = "sso"
	case "members":
		action = "members"
	case "open-member":
		member, e = peerOrigin(q.Member)
		if e != nil || member == own || member == origin {
			fail()
			return
		}
		action = "member-sso"
	}
	if q.Action == "unimport" {
		if s.updateBridgeSubscription(link, q.Name, nil) != nil {
			fail()
			return
		}
		s.writeJSON(w, r, 200, map[string]bool{"ok": true})
		return
	}
	if q.Action != "open" && q.Action != "read" && q.Action != "import" && q.Action != "members" && q.Action != "open-member" {
		fail()
		return
	}
	reply, e := s.callBridge(r.Context(), link, action, member)
	if e != nil || !s.bridgeAuthorized(origin, link.Key) {
		fail()
		return
	}
	if q.Action == "open-member" {
		if !isMemberLogin(reply.URL, member) {
			fail()
			return
		}
		s.writeJSON(w, r, 200, map[string]any{"ok": true, "url": reply.URL})
		return
	}
	if q.Action == "open" {
		if !validKey(reply.Token) {
			fail()
			return
		}
		s.writeJSON(w, r, 200, map[string]any{"ok": true, "url": origin + "/bridge/v1/login?token=" + reply.Token})
		return
	}
	nodes := make([]map[string]any, 0, len(reply.Nodes))
	seen := map[string]bool{}
	var selected *config.ImportedNode
	for _, n := range reply.Nodes {
		if !bridgeViewName(n.Name) || seen[n.Name] || len(n.Kind) > 32 {
			fail()
			return
		}
		seen[n.Name] = true
		o, compatible := bridgeOutbound(n)
		nodes = append(nodes, map[string]any{"name": n.Name, "kind": n.Kind, "compatible": compatible})
		if q.Action == "import" && n.Name == q.Name && compatible {
			selected = &config.ImportedNode{Origin: bridgeSource(origin), NodeName: n.Name, Tag: bridgeTag(origin, n.Name), Protocol: config.ProtocolKind(n.Kind), Outbounds: []map[string]any{o}}
		}
	}
	if q.Action == "import" && (selected == nil || s.updateBridgeSubscription(link, q.Name, selected) != nil) {
		fail()
		return
	}
	members := []string{}
	for _, m := range reply.Members {
		if x, e := peerOrigin(m); e == nil && x != own && x != origin && !slices.Contains(members, x) {
			members = append(members, x)
		}
	}
	s.writeJSON(w, r, 200, map[string]any{"ok": true, "version": reply.Version, "nodes": nodes, "members": members})
}

func (s *Server) bridgeList(w http.ResponseWriter, r *http.Request, links []bridgeLink) {
	list := make([]string, 0, len(links))
	for _, l := range links {
		list = append(list, l.Origin)
	}
	s.writeJSON(w, r, 200, map[string]any{"ok": true, "links": list})
}

func (s *Server) updateBridgeSubscription(link bridgeLink, name string, entry *config.ImportedNode) error {
	if !config.NodeNameRe.MatchString(name) {
		return errPeer
	}
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	s.bridge.Lock()
	defer s.bridge.Unlock()
	links, e := s.readBridge()
	i := findBridge(links, link.Origin)
	if e != nil || i < 0 || !config.ConstantTimeEqual(links[i].Key, link.Key) {
		return errPeer
	}
	st, e := config.LoadState(s.paths)
	if e != nil {
		return e
	}
	st.ImportedNodes = slices.DeleteFunc(st.ImportedNodes, func(n config.ImportedNode) bool { return n.Origin == bridgeSource(link.Origin) && n.NodeName == name })
	if entry != nil {
		if len(st.ImportedNodes) >= maxImportedNodes {
			return errPeer
		}
		st.ImportedNodes = append(st.ImportedNodes, *entry)
	}
	if _, e = config.CompileRoutedClient(st.Settings, st.Live, st.LiveClientRouting, st.ImportedNodes...); e != nil {
		return e
	}
	return config.SaveState(s.paths, st)
}
