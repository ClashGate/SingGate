package panel

// Existing-panel enrollment uses the same HTTPS form protocol as ClashGate's
// cluster. AnyTLS is only the link transport; it is not the panel login.
import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
	"github.com/ClashGate/SingGate/internal/version"
)

const meshVersion = 1

var errMeshPassword = errors.New("bad panel password")
var errMeshVersion = errors.New("incompatible cluster version")
var errMeshKey = errors.New("revoked cluster link")

type meshMember struct {
	Instance string `json:"instance"`
	Name     string `json:"name"`
	URL      string `json:"url"`
	Since    int64  `json:"since"`
}

type meshReply struct {
	Nodes *[]meshNode `json:"nodes,omitempty"`
	meshMember
	OK      bool          `json:"ok"`
	Mesh    int           `json:"anytls_cluster"`
	Product string        `json:"product"`
	Version string        `json:"version"`
	Code    string        `json:"code"`
	Token   string        `json:"token,omitempty"`
	Ticket  string        `json:"ticket,omitempty"`
	Node    *clusterRelay `json:"node,omitempty"`
	Members []meshMember  `json:"members"`
}

type meshTicket struct {
	instance string
	expires  time.Time
}

func (s *Server) meshIdentity() (meshMember, error) {
	st, err := config.LoadState(s.paths)
	if err != nil {
		return meshMember{}, err
	}
	addr, err := peerOrigin(config.PanelBaseURL(st.Settings))
	if err != nil {
		return meshMember{}, err
	}
	// Stable per installation without depending on the public URL or a password.
	s.meshIdentityMu.Lock()
	defer s.meshIdentityMu.Unlock()
	path := filepath.Join(s.paths.Root, "cluster-instance")
	b, err := os.ReadFile(path)
	id := string(b)
	if os.IsNotExist(err) {
		id = config.TokenHex(16)
		err = config.AtomicWrite(path, []byte(id), 0600)
	}
	if err != nil || !meshID(id) {
		return meshMember{}, errPeer
	}
	name := strings.TrimSuffix(clusterTagForOrigin(addr), "|Cluster")
	if len(name) > 11 {
		name = name[:11]
	}
	name = "sg-" + name + "-" + id[:4]
	return meshMember{Instance: id, URL: addr, Name: name}, nil
}

func meshID(v string) bool { return len(v) == 32 && validKey(v+v) }
func meshSecret(v string) bool {
	if len(v) < 32 || len(v) > 128 {
		return false
	}
	for _, c := range v {
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

func (s *Server) meshHTTP(ctx context.Context, origin, action string, data url.Values) (meshReply, error) {
	var out meshReply
	canon, err := peerOrigin(origin)
	st, e := config.LoadState(s.paths)
	if err != nil || e != nil || canon != origin || origin == config.PanelBaseURL(st.Settings) {
		return out, errPeer
	}
	method := http.MethodGet
	if data != nil {
		method = http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, method, origin+"/api/cluster/"+action, strings.NewReader(data.Encode()))
	if err != nil {
		return out, errPeer
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var transport http.RoundTripper = &http.Transport{DialContext: peerDial(st.Settings), TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}, DisableKeepAlives: true, MaxResponseHeaderBytes: 8192}
	if s.cluster.transport != nil {
		transport = s.cluster.transport
	}
	c := http.Client{Transport: transport, Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return errPeer }}
	res, err := c.Do(req)
	if err != nil {
		return out, errPeer
	}
	defer res.Body.Close()
	limit := int64(65536)
	if action == "inbounds" {
		limit = 512 * 1024
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || int64(len(b)) > limit || json.Unmarshal(b, &out) != nil || len(out.Members) > 64 {
		return meshReply{}, errPeer
	}
	switch out.Code {
	case "bad_password":
		return meshReply{}, errMeshPassword
	case "bad_token":
		return meshReply{}, errMeshKey
	}
	if res.StatusCode != 200 || action != "hello" && !out.OK {
		return meshReply{}, errPeer
	}
	return out, nil
}

func (s *Server) meshHello(ctx context.Context, target string) (meshReply, error) {
	m, err := s.meshHTTP(ctx, target, "hello", nil)
	if err != nil {
		return m, err
	}
	if m.Mesh != meshVersion || !meshID(m.Instance) || m.Product != "singgate" && m.Product != "clashgate" {
		return m, errMeshVersion
	}
	return m, nil
}

func meshFields(id meshMember, p peerRecord) url.Values {
	return url.Values{"instance": {id.Instance}, "key": {p.Outgoing}, "name": {id.Name}, "url": {id.URL}, "version": {version.Version}}
}

func (s *Server) meshMembers(skip string) []meshMember {
	c := &s.cluster
	c.Lock()
	defer c.Unlock()
	records, _ := s.peersLocked()
	out := []meshMember{}
	for _, p := range records {
		if p.Instance != "" && p.Instance != skip {
			out = append(out, meshMember{Instance: p.Instance, Name: strings.TrimSuffix(clusterTagForOrigin(p.Origin), "|Cluster"), URL: p.Origin, Since: p.Since})
		}
	}
	return out
}

func (s *Server) meshRemoved(instance string, since int64) bool {
	s.cluster.Lock()
	defer s.cluster.Unlock()
	store, _ := s.readPeerStoreLocked()
	ts := store.Removed[instance]
	return ts > 0 && time.Now().Unix()-ts < 30*86400 && since <= ts
}

func (s *Server) meshGet(instance string) (peerRecord, bool) {
	s.cluster.Lock()
	defer s.cluster.Unlock()
	members, _ := s.peersLocked()
	for _, p := range members {
		if p.Instance == instance && instance != "" {
			return p, true
		}
	}
	return peerRecord{}, false
}

func (s *Server) meshOffer() (*config.ClusterInbound, error) {
	st, err := config.LoadState(s.paths)
	if err != nil || st.CustomActive() {
		return nil, errPeer
	}
	s.cluster.Lock()
	store, err := s.readPeerStoreLocked()
	s.cluster.Unlock()
	if err != nil {
		return nil, err
	}
	if store.Inbound != nil {
		return store.Inbound, nil
	}
	used := map[int]bool{80: true, 443: true, st.Settings.PanelPort: true, st.Settings.ClashAPIPort: true}
	for _, x := range append(append([]config.Inbound{}, st.Inbounds...), st.Live...) {
		used[x.Port] = true
	}
	p, err := config.PickPort(used, []string{"tcp"}, s.ops.PortIsAvailable)
	if err != nil {
		return nil, errPeer
	}
	return &config.ClusterInbound{Port: p, Password: config.TokenURLSafe(18), PaddingScheme: config.RandomAnyTLSPadding()}, nil
}

// Serialize local disk/core changes, not callbacks. Final commit verifies the
// advertised listener survived competing joins; a failed link is rolled back.
func (s *Server) meshApply(p peerRecord, in *config.ClusterInbound, remove bool) error {
	s.modeMu.RLock()
	defer s.modeMu.RUnlock()
	s.meshApplyMu.Lock()
	defer s.meshApplyMu.Unlock()
	st, e := config.LoadState(s.paths)
	if e != nil || st.CustomActive() {
		return errPeer
	}
	s.cluster.Lock()
	old, e := s.readPeerStoreLocked()
	if e != nil {
		s.cluster.Unlock()
		return e
	}
	next := peerStore{Inbound: old.Inbound, Members: append([]peerRecord{}, old.Members...), Removed: map[string]int64{}}
	for k, v := range old.Removed {
		if time.Now().Unix()-v < 30*86400 {
			next.Removed[k] = v
		}
	}
	idx := findPeerIndex(next.Members, p.Origin)
	if remove {
		if idx < 0 || next.Members[idx].Outgoing != p.Outgoing {
			s.cluster.Unlock()
			return errPeer
		}
		next.Members = append(next.Members[:idx], next.Members[idx+1:]...)
		next.Removed[p.Instance] = time.Now().Unix()
	} else {
		if idx >= 0 || len(next.Members) >= maxClusterMembers || in == nil || (old.Inbound != nil && old.Inbound.Port != in.Port) {
			s.cluster.Unlock()
			return errPeer
		}
		for _, x := range next.Members {
			if x.Instance == p.Instance || clusterTagForOrigin(x.Origin) == clusterTagForOrigin(p.Origin) {
				s.cluster.Unlock()
				return errPeer
			}
		}
		next.Inbound = in
		next.Members = append(next.Members, p)
		delete(next.Removed, p.Instance)
	}
	e = s.savePeerStoreLocked(next)
	s.cluster.Unlock()
	if e != nil {
		return e
	}
	if e = s.reloadServerWithCluster(); e != nil {
		s.cluster.Lock()
		_ = s.savePeerStoreLocked(old)
		s.cluster.Unlock()
		return errPeer
	}
	if remove {
		s.cluster.Lock()
		s.cluster.purgeSSOLocked(p.Origin)
		s.cluster.Unlock()
		s.sessions.RevokePeerSessions(p.Origin)
		s.pruneImportedNodes(p.Origin)
	}
	return nil
}

func meshRelay(origin string, p *clusterRelay) *clusterRelay {
	if p == nil || p.Port < 1 || p.Port > 65535 || !meshSecret(p.Password) {
		return nil
	}
	u, _ := url.Parse(origin)
	if u == nil || u.Hostname() == "" {
		return nil
	}
	return &clusterRelay{Port: p.Port, Password: p.Password, Server: u.Hostname(), SNI: u.Hostname()}
}

func (s *Server) meshPair(ctx context.Context, target, pwd, ticket, expected string) (meshReply, error) {
	var empty meshReply
	origin, err := peerOrigin(target)
	if err != nil {
		return empty, err
	}
	id, err := s.meshIdentity()
	if err != nil || origin == id.URL {
		return empty, errPeer
	}
	remote, err := s.meshHello(ctx, origin)
	if err != nil {
		return empty, err
	}
	if remote.Instance == id.Instance || expected != "" && expected != remote.Instance || ticket != "" && s.meshRemoved(remote.Instance, 0) {
		return empty, errPeer
	}
	if existing, ok := s.meshGet(remote.Instance); ok {
		if existing.Origin == origin && ticket != "" {
			return empty, nil
		}
		return empty, errPeer
	}
	in, err := s.meshOffer()
	if err != nil {
		return empty, err
	}
	p := peerRecord{Origin: origin, Outgoing: config.TokenHex(32), Instance: remote.Instance, Product: remote.Product, Since: time.Now().Unix(), LocalRelay: config.TokenHex(32), ShareInventory: true}
	p.IncomingHash = digestKey(p.Outgoing)
	form := meshFields(id, p)
	form.Set("transport", "anytls")
	form.Set("port", strconv.Itoa(in.Port))
	form.Set("node_password", p.LocalRelay)
	if ticket != "" {
		form.Set("ticket", ticket)
	} else {
		form.Set("password", pwd)
	}
	reply, err := s.meshHTTP(ctx, origin, "join", form)
	if err != nil {
		if err == errPeer {
			s.meshRollback(ctx, id, p)
		}
		return empty, err
	}
	p.Version, p.Last = reply.Version, time.Now().Unix()
	p.Relay = meshRelay(origin, reply.Node)
	if p.Relay == nil || s.meshApply(p, in, false) != nil {
		s.meshRollback(ctx, id, p)
		return empty, errPeer
	}
	return reply, nil
}

func (s *Server) meshRollback(ctx context.Context, id meshMember, p peerRecord) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 8*time.Second)
	defer cancel()
	_, _ = s.meshHTTP(ctx, p.Origin, "leave", meshFields(id, p))
}

func (s *Server) meshOfferTicket(ctx context.Context, target, joiner peerRecord) (string, error) {
	id, err := s.meshIdentity()
	if err != nil {
		return "", err
	}
	ticket := config.TokenHex(32)
	f := meshFields(id, target)
	f.Set("from_instance", joiner.Instance)
	f.Set("ticket_hash", digestKey(ticket))
	f.Set("since", strconv.FormatInt(joiner.Since, 10))
	_, err = s.meshHTTP(ctx, target.Origin, "expect", f)
	return ticket, err
}

func (s *Server) meshSync(ctx context.Context) int {
	id, err := s.meshIdentity()
	if err != nil {
		return 1
	}
	snapshot := func() []peerRecord {
		s.cluster.Lock()
		defer s.cluster.Unlock()
		v, _ := s.peersLocked()
		return v
	}
	failures := 0
	known := map[string]bool{id.Instance: true}
	records := snapshot()
	for _, m := range records {
		if m.Instance != "" {
			known[m.Instance] = true
		}
	}
	views := map[string]map[string]bool{}
	for i := 0; i < len(records) && i < maxClusterMembers; i++ {
		m := records[i]
		if m.Instance == "" {
			continue
		}
		if ctx.Err() != nil {
			return failures + 1
		}
		rep, err := s.meshHTTP(ctx, m.Origin, "status", meshFields(id, m))
		if err != nil {
			failures++
			continue
		}
		views[m.Instance] = map[string]bool{}
		for _, candidate := range rep.Members {
			if !meshID(candidate.Instance) {
				continue
			}
			views[m.Instance][candidate.Instance] = true
			if known[candidate.Instance] || s.meshRemoved(candidate.Instance, candidate.Since) {
				continue
			}
			if ctx.Err() != nil {
				return failures + 1
			}
			f := meshFields(id, m)
			f.Set("target", candidate.Instance)
			introduced, e := s.meshHTTP(ctx, m.Origin, "introduce", f)
			if e != nil || introduced.Instance != candidate.Instance || introduced.URL != candidate.URL || !meshSecret(introduced.Ticket) {
				failures++
				continue
			}
			if _, e = s.meshPair(ctx, introduced.URL, "", introduced.Ticket, introduced.Instance); e != nil {
				failures++
				continue
			}
			known[candidate.Instance] = true
			if p, ok := s.meshGet(candidate.Instance); ok {
				records = append(records, p)
			}
		}
	}
	for i, a := range records {
		if views[a.Instance] == nil {
			continue
		}
		for _, b := range records[i+1:] {
			if views[b.Instance] == nil || views[a.Instance][b.Instance] || views[b.Instance][a.Instance] {
				continue
			}
			if ctx.Err() != nil {
				return failures + 1
			}
			t, err := s.meshOfferTicket(ctx, b, a)
			if err != nil {
				failures++
				continue
			}
			f := meshFields(id, a)
			f.Set("target_instance", b.Instance)
			f.Set("target_url", b.Origin)
			f.Set("ticket", t)
			if _, err = s.meshHTTP(ctx, a.Origin, "connect", f); err != nil {
				failures++
			}
		}
	}
	return failures
}

func (s *Server) handleMesh(w http.ResponseWriter, r *http.Request) {
	send := func(status int, obj any) { s.writeJSON(w, r, status, obj) }
	fail := func(status int, code string) { send(status, meshReply{Code: code}) }
	if !s.httpsMode || r.TLS == nil || r.URL.RawQuery != "" {
		fail(403, "bad_request")
		return
	}
	action := r.PathValue("action")
	id, e := s.meshIdentity()
	if e != nil {
		fail(503, "unavailable")
		return
	}
	if r.Method == http.MethodGet {
		if action != "hello" {
			fail(404, "bad_request")
			return
		}
		send(200, meshReply{OK: true, meshMember: id, Mesh: meshVersion, Product: "singgate", Version: version.Version})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") || r.ParseForm() != nil {
		fail(400, "bad_request")
		return
	}
	form := r.PostForm
	instance, key := form.Get("instance"), form.Get("key")
	if !meshID(instance) || !meshSecret(key) || instance == id.Instance {
		fail(400, "bad_request")
		return
	}
	c := &s.cluster
	if action == "join" {
		bucket, now := config.LoginBucket(r.RemoteAddr), time.Now()
		if s.sessions.CheckRateLimit(bucket, now) {
			fail(429, "rate_limited")
			return
		}
		if form.Get("transport") != "anytls" {
			fail(400, "incompatible")
			return
		}
		if ticket := form.Get("ticket"); ticket != "" {
			d := digestKey(ticket)
			c.Lock()
			t := s.meshTickets[d]
			if t.instance == instance {
				delete(s.meshTickets, d)
			}
			c.Unlock()
			if t.instance != instance || !now.Before(t.expires) || s.meshRemoved(instance, 0) {
				s.sessions.RecordLoginFailure(bucket, now)
				fail(403, "bad_ticket")
				return
			}
		} else {
			auth, err := config.LoadPanelAuth(s.paths)
			if err != nil || !config.VerifyPassword(form.Get("password"), auth.PasswordHash) {
				s.sessions.RecordLoginFailure(bucket, now)
				fail(401, "bad_password")
				return
			}
		}
		origin, err := peerOrigin(form.Get("url"))
		if err != nil || origin == id.URL {
			fail(400, "bad_request")
			return
		}
		port, _ := strconv.Atoi(form.Get("port"))
		relay := meshRelay(origin, &clusterRelay{Server: origin, Port: port, Password: form.Get("node_password")})
		if relay == nil {
			fail(400, "bad_request")
			return
		}
		remote, err := s.meshHello(r.Context(), origin)
		if err != nil || remote.Instance != instance {
			fail(400, "unreachable_back")
			return
		}
		if _, exists := s.meshGet(instance); exists {
			fail(409, "already")
			return
		}
		in, err := s.meshOffer()
		if err != nil {
			fail(409, "custom_mode")
			return
		}
		p := peerRecord{Origin: origin, IncomingHash: digestKey(key), Outgoing: key, Instance: instance, Product: remote.Product, Since: now.Unix(), LocalRelay: config.TokenHex(32), Relay: relay, Version: remote.Version, Last: now.Unix(), ShareInventory: true}
		if err = s.meshApply(p, in, false); err != nil {
			fail(500, "apply_failed")
			return
		}
		send(200, meshReply{OK: true, meshMember: id, Version: version.Version, Node: &clusterRelay{Port: in.Port, Password: p.LocalRelay}, Members: s.meshMembers(instance)})
		return
	}
	p, ok := s.meshGet(instance)
	if !ok || !config.ConstantTimeEqual(p.IncomingHash, digestKey(key)) {
		fail(403, "bad_token")
		return
	}
	reply := meshReply{OK: true, meshMember: id, Version: version.Version}
	switch action {
	case "status":
		reply.Members = s.meshMembers(instance)
	case "sso":
		c.Lock()
		current, err := s.peersLocked()
		idx := findPeerIndex(current, p.Origin)
		c.purgeSSOLocked("")
		if err != nil || idx < 0 || current[idx].Outgoing != p.Outgoing || len(c.ssoTokens) >= 64 {
			c.Unlock()
			fail(403, "bad_token")
			return
		}
		if c.ssoTokens == nil {
			c.ssoTokens = map[string]ssoEntry{}
		}
		reply.Token = config.TokenHex(32)
		c.ssoTokens[reply.Token] = ssoEntry{origin: p.Origin, expires: time.Now().Add(ssoTokenTTL)}
		c.Unlock()
	case "expect":
		joiner, hash := form.Get("from_instance"), form.Get("ticket_hash")
		if !meshID(joiner) || joiner == id.Instance || !validKey(hash) {
			fail(400, "bad_request")
			return
		}
		since, _ := strconv.ParseInt(form.Get("since"), 10, 64)
		if s.meshRemoved(joiner, since) {
			fail(409, "left")
			return
		}
		now := time.Now()
		c.Lock()
		if s.meshTickets == nil {
			s.meshTickets = map[string]meshTicket{}
		}
		for k, v := range s.meshTickets {
			if !now.Before(v.expires) {
				delete(s.meshTickets, k)
			}
		}
		if len(s.meshTickets) >= 64 {
			c.Unlock()
			fail(429, "rate_limited")
			return
		}
		s.meshTickets[hash] = meshTicket{instance: joiner, expires: now.Add(5 * time.Minute)}
		c.Unlock()
	case "introduce":
		target, found := s.meshGet(form.Get("target"))
		if !found || target.Instance == p.Instance {
			fail(404, "bad_request")
			return
		}
		reply.meshMember = meshMember{Instance: target.Instance, URL: target.Origin}
		reply.Ticket, e = s.meshOfferTicket(r.Context(), target, p)
		if e != nil {
			fail(502, "unreachable")
			return
		}
	case "connect":
		ticket := form.Get("ticket")
		target := form.Get("target_instance")
		if !meshID(target) || !meshSecret(ticket) {
			fail(400, "bad_request")
			return
		}
		if _, e = s.meshPair(r.Context(), form.Get("target_url"), "", ticket, target); e != nil {
			fail(502, "unreachable")
			return
		}
	case "inbounds":
		if p.Product != "clashgate" || !p.ShareInventory {
			fail(403, "forbidden")
			return
		}
		nodes, err := s.meshExportNodes()
		if err != nil {
			fail(500, "unavailable")
			return
		}
		reply.Nodes = &nodes
	case "apply":
		// SingGate commits and reloads before acknowledging join; nothing is staged.
	case "forget":
		target, ok := s.meshGet(form.Get("target"))
		if ok && target.Instance != p.Instance && s.meshApply(target, nil, true) != nil {
			fail(500, "apply_failed")
			return
		}
	case "leave":
		if s.meshApply(p, nil, true) != nil {
			fail(500, "apply_failed")
			return
		}
	default:
		fail(404, "incompatible")
		return
	}
	send(200, reply)
}
