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
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
	"github.com/ClashGate/SingGate/internal/update"
	"github.com/ClashGate/SingGate/internal/version"
)

const meshVersion = 1

var errMeshPassword = errors.New("bad panel password")
var errMeshVersion = errors.New("incompatible cluster version")
var errMeshAlready = errors.New("panel already linked")
var errMeshKey = errors.New("revoked cluster link")

type meshMember struct {
	Instance string `json:"instance"`
	Name     string `json:"name"`
	NodeName string `json:"node_name,omitempty"`
	URL      string `json:"url"`
	Since    int64  `json:"since"`
}

type meshReply struct {
	Proof    string      `json:"proof,omitempty"`
	Accepted string      `json:"accepted_url,omitempty"`
	Nodes    *[]meshNode `json:"nodes,omitempty"`
	meshMember
	OK      bool             `json:"ok"`
	Mesh    int              `json:"anytls_cluster"`
	Product string           `json:"product"`
	Version string           `json:"version"`
	Code    string           `json:"code"`
	Token   string           `json:"token,omitempty"`
	Ticket  string           `json:"ticket,omitempty"`
	Node    *clusterRelay    `json:"node,omitempty"`
	Members []meshMember     `json:"members"`
	Removed map[string]int64 `json:"removed,omitempty"`
}

type meshTicket struct {
	broker   string
	since    int64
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
	nodeName, _ := config.LocalClusterNodeName(st.Settings)
	name := strings.TrimSpace(nodeName)
	if name == "" || len([]rune(name)) > 20 {
		name = strings.TrimSuffix(clusterTagForOrigin(addr), "|Cluster")
		if len(name) > 11 {
			name = name[:11]
		}
		name = "sg-" + name + "-" + id[:4]
	}
	return meshMember{Instance: id, URL: addr, Name: name, NodeName: nodeName}, nil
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
	if action == "hello" && res.StatusCode == 404 {
		return out, errMeshVersion
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || int64(len(b)) > limit || json.Unmarshal(b, &out) != nil || len(out.Members) > 64 {
		return meshReply{}, errPeer
	}
	switch out.Code {
	case "bad_password":
		return meshReply{}, errMeshPassword
	case "bad_token":
		if res.StatusCode == http.StatusForbidden {
			return meshReply{}, errMeshKey
		}
	case "already":
		return meshReply{}, errMeshAlready
	case "incompatible":
		return meshReply{}, errMeshVersion
	case "forbidden":
		return meshReply{}, errDenied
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
			out = append(out, meshMember{Instance: p.Instance, Name: strings.TrimSuffix(clusterTagForOrigin(p.Origin), "|Cluster"), NodeName: p.NodeName, URL: p.Origin, Since: p.Since})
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
	if err != nil || s.isCertTaskRunning() {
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
	p, err := config.PickPort(config.UsedPorts(st), []string{"tcp"}, s.ops.PortIsAvailable)
	if err != nil {
		return nil, errPeer
	}
	return &config.ClusterInbound{Port: p, Password: config.TokenURLSafe(18), PaddingScheme: config.RandomAnyTLSPadding()}, nil
}

// Apply one join or a set of removals in one reload. Hold locks in the same
// order as managed Apply. No calls to other panels occur inside the transaction.
func (s *Server) commitMesh(add *peerRecord, in *config.ClusterInbound, drop []peerRecord, tombstone bool) error {
	s.modeMu.RLock()
	defer s.modeMu.RUnlock()
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	unlock, err := update.AcquireLock(s.paths)
	if err != nil {
		return err
	}
	defer unlock()
	st, err := config.LoadState(s.paths)
	if err != nil || s.isCertTaskRunning() {
		return errPeer
	}
	s.cluster.Lock()
	defer s.cluster.Unlock()
	old, err := s.readPeerStoreLocked()
	if err != nil {
		return err
	}
	if add == nil && len(drop) == 0 {
		return s.reconcileMeshLocked(st, old)
	}
	if st.CustomActive() {
		before := old.compileOptions()
		before.Imported = st.ImportedNodes
		if !config.ManagedDefault(s.paths, st, st.DefaultConfig, before) {
			return errPeer
		}
	}
	next := peerStore{Inbound: old.Inbound, Members: slices.Clone(old.Members), Removed: map[string]int64{}}
	now := time.Now().Unix()
	for k, v := range old.Removed {
		if now-v < 30*86400 {
			next.Removed[k] = v
		}
	}
	if add != nil {
		if len(next.Members) >= maxClusterMembers || in == nil || (old.Inbound != nil && old.Inbound.Port != in.Port) {
			return errPeer
		}
		for _, x := range next.Members {
			if x.Instance == add.Instance || x.Origin == add.Origin || x.relayTag() == add.relayTag() {
				return errMeshAlready
			}
		}
		for _, nodes := range [][]config.Inbound{st.Live, st.Inbounds} {
			for _, n := range nodes {
				if n.Port == in.Port || n.Name == "cluster-in" {
					return errPeer
				}
			}
		}
		next.Inbound = in
		add.Since = max(add.Since, old.Removed[add.Instance]+1)
		next.Members = append(next.Members, *add)
		delete(next.Removed, add.Instance)
	}
	for _, p := range drop {
		i := findPeerIndex(next.Members, p.Origin)
		if i < 0 && len(drop) == 1 && add == nil && !tombstone {
			// A concurrent forget already removed this same link.
			return nil
		}
		// Legacy links have no instance ID. Revalidate both credentials after
		// reacquiring the locks so a stale request cannot remove a new pairing.
		if i < 0 || next.Members[i].Outgoing != p.Outgoing || next.Members[i].IncomingHash != p.IncomingHash ||
			next.Members[i].Instance != p.Instance || (tombstone && p.Instance == "") {
			return errPeer
		}
		next.Members = slices.Delete(next.Members, i, i+1)
		if tombstone {
			next.Removed[p.Instance] = max(now, p.Since)
		}
		st.ImportedNodes = slices.DeleteFunc(st.ImportedNodes, func(n config.ImportedNode) bool { return n.Origin == p.Origin })
	}
	cc := next.compileOptions()
	cc.Imported = st.ImportedNodes
	if len(drop) > 0 {
		st.LiveRouting = config.SanitizeRouting(st.LiveRouting, config.ServerTargetsForCluster(st.LiveSources, cc))
		st.Routing = config.SanitizeRouting(st.Routing, config.ServerTargetsForCluster(st.Sources, cc))
	}
	if err = s.savePeerStoreLocked(next); err != nil {
		return err
	}
	if err = s.reloadClusterLocked(st, cc, len(drop) > 0); err != nil {
		if s.savePeerStoreLocked(old) != nil {
			return errRestore
		}
		return err
	}
	if len(drop) > 0 {
		keep := make(map[string]bool, len(next.Members))
		for _, m := range next.Members {
			keep[m.Origin] = true
		}
		s.pruneInventoryCache(keep)
		s.refreshClientCopies(st)
	}
	for _, p := range drop {
		s.cluster.purgeSSOLocked(p.Origin)
		s.sessions.RevokePeerSessions(p.Origin)
		for hash, ticket := range s.meshTickets {
			if p.Instance != "" && (ticket.broker == p.Instance || ticket.instance == p.Instance) {
				delete(s.meshTickets, hash)
			}
		}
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
	if remote.Instance == id.Instance || expected != "" && expected != remote.Instance {
		return empty, errPeer
	}
	if existing, ok := s.meshGet(remote.Instance); ok {
		if existing.Origin == origin && ticket != "" {
			return empty, nil
		}
		return empty, errMeshAlready
	}
	in, err := s.meshOffer()
	if err != nil {
		return empty, err
	}
	remoteName := remote.NodeName
	if remoteName == "" {
		remoteName = remote.Name
	}
	p := peerRecord{Origin: origin, Outgoing: config.TokenHex(32), Instance: remote.Instance, Product: remote.Product, NodeName: remoteName, Since: time.Now().Unix(), LocalRelay: config.TokenHex(32), ShareInventory: true}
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
	if replyName := reply.NodeName; replyName != "" {
		p.NodeName = replyName
	} else if reply.Name != "" {
		p.NodeName = reply.Name
	}
	p.Version, p.Last = reply.Version, time.Now().Unix()
	p.Relay = meshRelay(origin, reply.Node)
	if p.Relay == nil || reply.Instance != "" && reply.Instance != remote.Instance || !panelVersion.MatchString(reply.Version) || s.commitMesh(&p, in, nil, false) != nil {
		s.meshRollback(ctx, id, p)
		return empty, errPeer
	}
	return reply, nil
}

func (s *Server) meshRollback(ctx context.Context, id meshMember, p peerRecord) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 8*time.Second)
	defer cancel()
	form := meshFields(id, p)
	form.Set("rollback", "1")
	_, _ = s.meshHTTP(ctx, p.Origin, "leave", form)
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

// Notify after the local reload, without holding locks across panel calls.
// A removed member gets leave(all), the others get forget(target). A voluntary
// departure only drops links to this machine.
func (s *Server) notifyMesh(ctx context.Context, id meshMember, peers []peerRecord, target, skip string) int {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	results := make(chan error, len(peers))
	count := 0
	for _, p := range peers {
		if p.Instance == "" || p.Instance == skip {
			continue
		}
		count++
		go func() {
			form, action := meshFields(id, p), "leave"
			if target != "" {
				if target == p.Instance {
					form.Set("all", "1")
				} else {
					form.Set("target", target)
					action = "forget"
				}
			}
			_, err := s.meshHTTP(ctx, p.Origin, action, form)
			results <- err
		}()
	}
	failed := 0
	for range count {
		if err := <-results; err != nil && !errors.Is(err, errMeshKey) {
			failed++
		}
	}
	return failed
}

func (s *Server) disconnectMesh(ctx context.Context, action, origin string) (int, error) {
	if action == "leave-all" || action == "leave" && origin == "" {
		return s.leaveMesh(ctx, nil)
	}
	s.cluster.Lock()
	peers, err := s.peersLocked()
	s.cluster.Unlock()
	i := resolvePeerIndex(peers, origin)
	if err != nil || i < 0 {
		return 0, errPeer
	}
	target := peers[i]
	if target.Instance == "" {
		return 0, s.detach(ctx, action, origin)
	}
	id, err := s.meshIdentity()
	if err != nil {
		return 0, err
	}
	if err = s.commitMesh(nil, nil, []peerRecord{target}, true); err != nil {
		return 0, err
	}
	return s.notifyMesh(ctx, id, peers, target.Instance, ""), nil
}

func (s *Server) leaveMesh(ctx context.Context, sender *peerRecord) (int, error) {
	id, err := s.meshIdentity()
	if err != nil {
		return 0, err
	}
	s.cluster.Lock()
	peers, err := s.peersLocked()
	s.cluster.Unlock()
	if err != nil {
		return 0, err
	}
	skip := ""
	if sender != nil {
		i := findPeerIndex(peers, sender.Origin)
		if i < 0 || peers[i].Outgoing != sender.Outgoing {
			return 0, errPeer
		}
		skip = sender.Instance
	}
	var drop []peerRecord
	for _, p := range peers {
		if sender == nil || p.Instance != "" {
			drop = append(drop, p)
		}
	}
	if err = s.commitMesh(nil, nil, drop, false); err != nil {
		return 0, err
	}
	failed := s.notifyMesh(ctx, id, drop, "", skip)
	for _, p := range drop {
		if p.Instance == "" {
			notify, cancel := context.WithTimeout(ctx, 2*time.Second)
			_, err := s.callPeer(notify, p.Origin, "unlink", p.Outgoing, "")
			cancel()
			if err != nil {
				failed++
			}
		}
	}
	return failed, nil
}

func (s *Server) updatePeerProbe(origin, outgoing string, offline bool, ver, remoteName string) {
	s.cluster.Lock()
	defer s.cluster.Unlock()
	current, err := s.peersLocked()
	if err != nil {
		return
	}
	idx := findPeerIndex(current, origin)
	if idx < 0 || current[idx].Outgoing != outgoing {
		return
	}
	changed := current[idx].Offline != offline
	current[idx].Offline = offline
	if !offline {
		current[idx].Last = time.Now().Unix()
		changed = true
		if panelVersion.MatchString(ver) && current[idx].Version != ver {
			current[idx].Version = ver
		}
		if remoteName != "" {
			if name, err := config.ValidateClusterNodeName(remoteName); err == nil && current[idx].NodeName != name {
				current[idx].NodeName = name
			}
		}
	}
	if changed {
		_ = s.savePeersLocked(current)
	}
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
	// Also repair a missed apply when the last peer has already disappeared.
	if s.commitMesh(nil, nil, nil, false) != nil {
		failures++
	}
	removed := map[string]int64{}
	var unreachable []peerRecord
	hints := map[string][]string{}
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
		probe, cancel := context.WithTimeout(ctx, 8*time.Second)
		rep, err := s.meshHTTP(probe, m.Origin, "status", meshFields(id, m))
		cancel()
		if errors.Is(err, errMeshKey) {
			// Only an authenticated HTTPS endpoint explicitly revoking the
			// link can trigger cleanup. Keep ordinary offline members.
			// Revocation can mean we were expelled. Never tell other peers that the caller left.
			if s.commitMesh(nil, nil, []peerRecord{m}, false) != nil {
				failures++
			}
			continue
		}
		if err != nil {
			s.updatePeerProbe(m.Origin, m.Outgoing, true, "", "")
			unreachable = append(unreachable, m)
			continue
		}
		if m.Product != "clashgate" {
			now := time.Now().Unix()
			for inst, at := range rep.Removed {
				if meshID(inst) && at > now-30*86400 && at <= now+60 {
					removed[inst] = max(removed[inst], at)
				}
			}
		}
		repName := rep.NodeName
		if repName == "" {
			repName = rep.Name
		}
		s.updatePeerProbe(m.Origin, m.Outgoing, false, rep.Version, repName)
		views[m.Instance] = map[string]bool{}
		for _, candidate := range rep.Members {
			if !meshID(candidate.Instance) {
				continue
			}
			views[m.Instance][candidate.Instance] = true
			if known[candidate.Instance] {
				if candidate.Instance != id.Instance && candidate.URL != "" {
					hints[candidate.Instance] = append(hints[candidate.Instance], candidate.URL)
				}
				continue
			}
			if s.meshRemoved(candidate.Instance, candidate.Since) {
				f := meshFields(id, m)
				f.Set("target", candidate.Instance)
				if _, err := s.meshHTTP(ctx, m.Origin, "forget", f); err != nil {
					failures++
				}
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
	// An absent entry in a partial view is not evidence of departure.
	// Only act on an explicit removal newer than the unavailable link.
	var departed []peerRecord
unavailable:
	for _, peer := range unreachable {
		for _, raw := range hints[peer.Instance] {
			if raw != peer.Origin && s.acceptAddress(ctx, id, peer, raw) == nil {
				continue unavailable
			}
		}
		if at := removed[peer.Instance]; peer.Product != "clashgate" && at > 0 && at >= peer.Since {
			departed = append(departed, peer)
		} else {
			failures++
		}
	}
	if len(departed) != 0 && s.commitMesh(nil, nil, departed, true) != nil {
		failures += len(departed)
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
			f.Set("target_since", strconv.FormatInt(b.Since, 10))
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
	if action == "address-proof" {
		nonce := form.Get("nonce")
		p, ok := s.meshGet(instance)
		if !meshID(instance) || !validKey(nonce) || !ok {
			fail(403, "bad_request")
			return
		}
		send(200, meshReply{OK: true, meshMember: id, Proof: addressMAC(p.Outgoing, id.Instance, instance, id.URL, nonce)})
		return
	}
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
			if t.instance != instance || !now.Before(t.expires) || s.meshRemoved(instance, t.since) {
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
		remoteName := remote.NodeName
		if remoteName == "" {
			remoteName = remote.Name
		}
		if remoteName == "" {
			remoteName = strings.TrimSpace(form.Get("name"))
		}
		p := peerRecord{Origin: origin, IncomingHash: digestKey(key), Outgoing: key, Instance: instance, Product: remote.Product, NodeName: remoteName, Since: now.Unix(), LocalRelay: config.TokenHex(32), Relay: relay, Version: remote.Version, Last: now.Unix(), ShareInventory: true}
		if err = s.commitMesh(&p, in, nil, false); err != nil {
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
		if raw := form.Get("url"); raw != "" {
			if err := s.acceptAddress(r.Context(), id, p, raw); err != nil {
				fail(409, "address_unverified")
				return
			}
			reply.Accepted = raw
		}
		reply.Members = s.meshMembers(instance)
		if p.Product != "clashgate" {
			c.Lock()
			store, err := s.readPeerStoreLocked()
			c.Unlock()
			if err != nil {
				fail(500, "unavailable")
				return
			}
			reply.Removed = store.Removed
		}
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
		members, err := s.peersLocked()
		i := findPeerIndex(members, p.Origin)
		if err != nil || i < 0 || members[i].Outgoing != p.Outgoing {
			c.Unlock()
			fail(403, "bad_token")
			return
		}
		s.meshTickets[hash] = meshTicket{broker: p.Instance, since: since, instance: joiner, expires: now.Add(5 * time.Minute)}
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
		since, _ := strconv.ParseInt(form.Get("target_since"), 10, 64)
		if !meshID(target) || !meshSecret(ticket) || s.meshRemoved(target, since) {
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
		target := form.Get("target")
		if !meshID(target) || target == p.Instance || target == id.Instance {
			fail(400, "bad_request")
			return
		}
		if gone, ok := s.meshGet(target); ok {
			if err := s.commitMesh(nil, nil, []peerRecord{gone}, true); err == nil {
				break
			}
		}
		// The expelled panel can send leave before the initiator sends
		// forget. Record removal even when that link has already gone.
		c.Lock()
		store, err := s.readPeerStoreLocked()
		if err == nil {
			for _, m := range store.Members {
				if m.Instance == target {
					err = errPeer
				}
			}
			if err == nil {
				if store.Removed == nil {
					store.Removed = map[string]int64{}
				}
				store.Removed[target] = max(store.Removed[target], time.Now().Unix())
				err = s.savePeerStoreLocked(store)
			}
		}
		c.Unlock()
		if err != nil {
			fail(500, "apply_failed")
			return
		}
	case "leave":
		if form.Get("all") == "1" {
			if _, err := s.leaveMesh(r.Context(), &p); err != nil {
				fail(500, "apply_failed")
				return
			}
		} else if s.commitMesh(nil, nil, []peerRecord{p}, form.Get("rollback") != "1") != nil {
			fail(500, "apply_failed")
			return
		}
	default:
		fail(404, "incompatible")
		return
	}
	send(200, reply)
}
