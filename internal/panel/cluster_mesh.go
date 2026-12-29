package panel

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
	"github.com/ClashGate/SingGate/internal/update"
	"github.com/ClashGate/SingGate/internal/version"
)

// ClusterInboundPort returns the persisted relay port even when the core is
// currently stopped, so other loopback services do not collide with it.
func ClusterInboundPort(p config.Paths) int {
	raw, err := os.ReadFile(filepath.Join(p.Root, "cluster.json"))
	if err != nil {
		return 0
	}
	var store struct {
		Inbound *config.ClusterInbound `json:"inbound"`
	}
	if json.Unmarshal(raw, &store) != nil || store.Inbound == nil || store.Inbound.Port <= 0 {
		return 0
	}
	return store.Inbound.Port
}

type clusterRelay struct {
	Server      string `json:"server"`
	Port        int    `json:"port"`
	Password    string `json:"password"`
	SNI         string `json:"sni"`
	Fingerprint string `json:"fingerprint,omitempty"`
}

func (r *clusterRelay) valid() bool {
	return r != nil && r.Server != "" && r.Port >= 1 && r.Port <= 65535 && r.Password != "" && len(r.Password) <= 128
}

type syncBundle struct {
	Password      string                 `json:"password"`
	PasswordHash  string                 `json:"password_hash"`
	AutoUpdate    bool                   `json:"auto_update"`
	MCPEnabled    bool                   `json:"mcp_enabled"`
	Lang          string                 `json:"lang"`
	Fragment      string                 `json:"fragment,omitempty"`
	Custom        *config.CustomSettings `json:"custom,omitempty"`
	Inbounds      []config.Inbound       `json:"inbounds"`
	Sources       []config.Source        `json:"sources,omitempty"`
	Routing       config.Routing         `json:"routing"`
	ClientRouting config.ClientRouting   `json:"client_routing"`
}

func clusterTagForOrigin(origin string) string {
	host := origin
	if u, err := url.Parse(origin); err == nil && u.Hostname() != "" {
		host = u.Hostname()
	}
	host = strings.Trim(tagSanitizeRe.ReplaceAllString(host, "-"), "-")
	if len(host) > 36 {
		host = host[:36]
	}
	return host + "|Cluster"
}

func (s *Server) readPeerStoreLocked() (peerStore, error) {
	b, e := os.ReadFile(s.peerPath())
	if os.IsNotExist(e) {
		return peerStore{}, nil
	}
	if e != nil {
		return peerStore{}, errPeer
	}
	var store peerStore
	if json.Unmarshal(b, &store) != nil || len(store.Members) > maxClusterMembers {
		return peerStore{}, errPeer
	}
	// v0.10 stored a single member. Keep its old permissions while requiring
	// a fresh pairing for the management scopes added after v0.10.
	var shape struct {
		Members json.RawMessage `json:"members"`
		Origin  string
	}
	if json.Unmarshal(b, &shape) != nil {
		return peerStore{}, errPeer
	}
	if len(shape.Members) == 0 && shape.Origin != "" {
		var legacy peerRecord
		if json.Unmarshal(b, &legacy) != nil || !validPeerRecord(legacy) {
			return peerStore{}, errPeer
		}
		legacy.Relay = nil
		legacy.LegacyLimited = true
		store.Members = []peerRecord{legacy}
	}
	seen := make(map[string]bool, len(store.Members))
	for _, p := range store.Members {
		if !validPeerRecord(p) || seen[p.Origin] {
			return peerStore{}, errPeer
		}
		seen[p.Origin] = true
	}
	return store, nil
}

func (s *Server) savePeerStoreLocked(store peerStore) error {
	if len(store.Members) == 0 {
		store.Inbound = nil
		if len(store.Removed) > 0 {
			b, _ := json.Marshal(store)
			return config.AtomicWrite(s.peerPath(), b, 0600)
		}
		if err := os.Remove(s.peerPath()); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	b, _ := json.Marshal(store)
	return config.AtomicWrite(s.peerPath(), b, 0600)
}

// clusterCompileOptions returns this machine's shared cluster inbound, all
// synced <host>|Cluster SingGate member exits, and imported cluster nodes for server config compilation.
func (s *Server) clusterCompileOptions() config.ClusterCompile {
	c := &s.cluster
	c.Lock()
	store, err := s.readPeerStoreLocked()
	c.Unlock()
	cc := config.ClusterCompile{}
	if err == nil {
		cc = store.compileOptions()
	}
	if st, err := config.LoadState(s.paths); err == nil && len(st.ImportedNodes) > 0 {
		cc.Imported = st.ImportedNodes
	}
	return cc
}

// CompileLiveServer is also used by CLI upgrades and certificate changes.
// A corrupt store must not silently turn a recompile into a cluster removal.
func CompileLiveServer(paths config.Paths, st config.State, settings config.Settings) ([]byte, error) {
	return compileLiveServer(paths, st, settings, false, false)
}

// CompileLiveServerACME forces the native ACME provider instead of pinning an existing cert file.
func CompileLiveServerACME(paths config.Paths, st config.State, settings config.Settings) ([]byte, error) {
	return compileLiveServer(paths, st, settings, true, false)
}

func compileLiveServer(paths config.Paths, st config.State, settings config.Settings, forceACME, pinAny bool) ([]byte, error) {
	if st.ManualConfig {
		return nil, config.ErrCustom
	}
	s := Server{paths: paths}
	store, err := s.readPeerStoreLocked()
	if err != nil {
		return nil, err
	}
	cc := store.compileOptions()
	cc.Imported = st.ImportedNodes
	cc.ForceACME = forceACME
	cc.PinAnyCert = pinAny
	return config.CompileRoutedServer(paths, settings, st.Live, st.LiveSources, st.LiveRouting, cc)
}

func (store peerStore) compileOptions() config.ClusterCompile {
	if len(store.Members) == 0 {
		return config.ClusterCompile{}
	}
	cc := config.ClusterCompile{Users: map[string]string{}}
	hasLegacy := false
	hasSingGate := false
	seenTags := map[string]int{}
	for _, m := range store.Members {
		// Cross-product ClashGate peers do not share AnyTLS mesh relays; each product
		// keeps its own native mesh and shares nodes explicitly via NodesPage imports.
		if m.Product == "clashgate" {
			continue
		}
		hasSingGate = true
		if m.Instance == "" {
			hasLegacy = true
		} else {
			cc.Users[m.Instance] = m.LocalRelay
		}
		if m.Relay.valid() {
			tag := m.relayTag()
			if seenTags[tag] > 0 {
				seenTags[tag]++
				base := strings.TrimSuffix(tag, "|Cluster")
				tag = fmt.Sprintf("%s-%d|Cluster", base, seenTags[tag])
			} else {
				seenTags[tag] = 1
			}
			cc.Exits = append(cc.Exits, config.ClusterExit{
				Tag:         tag,
				Server:      m.Relay.Server,
				Port:        m.Relay.Port,
				Password:    m.Relay.Password,
				SNI:         m.Relay.SNI,
				Fingerprint: m.Relay.Fingerprint,
			})
		}
	}
	if !hasSingGate {
		return config.ClusterCompile{}
	}
	cc.Inbound = store.Inbound
	if cc.Inbound != nil && !hasLegacy {
		in := *cc.Inbound
		in.Password = ""
		cc.Inbound = &in
	}
	return cc
}

func (s *Server) ensureClusterInbound(st config.State) (*config.ClusterInbound, bool, error) {
	c := &s.cluster
	c.Lock()
	defer c.Unlock()
	store, err := s.readPeerStoreLocked()
	if err != nil || len(store.Members) == 0 {
		return nil, false, errPeer
	}
	if store.Inbound != nil && store.Inbound.Port > 0 && store.Inbound.Password != "" {
		cp := *store.Inbound
		return &cp, false, nil
	}
	port, err := config.PickPort(config.UsedPorts(st), []string{"tcp"}, s.ops.PortIsAvailable)
	if err != nil {
		return nil, false, errPeer
	}
	inb := &config.ClusterInbound{
		Port:          port,
		Password:      config.TokenURLSafe(18),
		PaddingScheme: config.RandomAnyTLSPadding(),
	}
	store.Inbound = inb
	if err := s.savePeerStoreLocked(store); err != nil {
		return nil, false, errPeer
	}
	cp := *inb
	return &cp, true, nil
}

func cloneSources(src []config.Source) []config.Source {
	if len(src) == 0 {
		return nil
	}
	b, _ := json.Marshal(src)
	var out []config.Source
	_ = json.Unmarshal(b, &out)
	return out
}

func (s *Server) reloadServerWithCluster() error {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	st, err := config.LoadState(s.paths)
	if err != nil || st.ManualConfig {
		return errPeer
	}
	return s.reloadClusterLocked(st, s.clusterCompileOptions(), false)
}

// Caller holds stateMu. Publish changed routing/imports  only once the core has successfully loaded the matching config.
func (s *Server) reloadClusterLocked(st config.State, cc config.ClusterCompile, save bool) error {
	if st.ManualConfig {
		return errPeer
	}
	newCfg, err := config.CompileRoutedServer(s.paths, st.Settings, st.Live, st.LiveSources, st.LiveRouting, cc)
	if err != nil {
		return err
	}
	oldCfg, err := os.ReadFile(s.paths.ConfigJSON)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return s.installClusterConfig(st, cc, oldCfg, newCfg, func() error {
		if save {
			return config.SaveState(s.paths, st)
		}
		return nil
	})
}

func (s *Server) installClusterConfig(st config.State, cc config.ClusterCompile, oldCfg, newCfg []byte, commit func() error) error {
	tmpPath := s.paths.ConfigJSON + ".new"
	if err := config.AtomicWrite(tmpPath, newCfg, 0o640); err != nil {
		return err
	}
	defer os.Remove(tmpPath)
	if _, err := s.ops.ValidateConfig(s.paths, tmpPath); err != nil {
		return err
	}
	if err := config.AtomicWrite(s.paths.ConfigJSON, newCfg, 0o640); err != nil {
		return err
	}
	var fwSpecs []string
	clusterPort := 0
	for _, inb := range st.Live {
		fwSpecs = append(fwSpecs, config.FirewallSpecsForInbound(inb)...)
	}
	if cc.Inbound != nil && cc.Inbound.Port > 0 {
		clusterPort = cc.Inbound.Port
		fwSpecs = append(fwSpecs, fmt.Sprintf("%d/tcp", cc.Inbound.Port))
	}
	s.ops.OpenFirewall(fwSpecs)
	_, err := s.ops.ReloadCore(s.paths, config.ExpectedCorePorts(st, clusterPort))
	if err == nil {
		err = commit()
	}
	if err == nil {
		return nil
	}
	if oldCfg == nil {
		_ = os.Remove(s.paths.ConfigJSON)
	} else {
		if config.AtomicWrite(s.paths.ConfigJSON, oldCfg, 0640) != nil {
			return errRestore
		}
		if _, e := s.ops.RestartCore(); e != nil {
			return errRestore
		}
	}
	return err
}

func (s *Server) serveLocalRelay(token string) (peerMessage, error) {
	s.modeMu.RLock()
	defer s.modeMu.RUnlock()
	c := &s.cluster
	c.Lock()
	members, e := s.peersLocked()
	c.Unlock()
	idx := matchScopedPeer(members, "relay", token)
	if e != nil || idx < 0 || members[idx].Instance != "" {
		return peerMessage{}, errPeer
	}
	st, err := config.LoadState(s.paths)
	if err != nil || st.ManualConfig {
		return peerMessage{}, errPeer
	}
	inb, created, err := s.ensureClusterInbound(st)
	if err != nil {
		return peerMessage{}, errPeer
	}
	if created {
		if err := s.reloadServerWithCluster(); err != nil {
			return peerMessage{}, errPeer
		}
	}
	host := config.BaseDomain(st.Settings)
	return peerMessage{
		Version: version.Version,
		Relay: &clusterRelay{
			Server:      host,
			Port:        inb.Port,
			Password:    inb.Password,
			SNI:         host,
			Fingerprint: "chrome",
		},
	}, nil
}

func (s *Server) syncPeerRelay(ctx context.Context, origin string) (clusterView, error) {
	s.modeMu.RLock()
	defer s.modeMu.RUnlock()
	st, err := config.LoadState(s.paths)
	if err != nil || st.ManualConfig {
		return clusterView{}, errPeer
	}
	c := &s.cluster
	c.Lock()
	members, e := s.peersLocked()
	idx := resolvePeerIndex(members, origin)
	var target peerRecord
	if e == nil && idx >= 0 {
		target = members[idx]
	}
	c.Unlock()
	if e != nil || idx < 0 || target.Instance != "" {
		return clusterView{}, errPeer
	}
	tok := peerScopedToken("relay", digestKey(target.Outgoing), target.IncomingHash)
	reply, err := s.callPeer(ctx, target.Origin, "relay", tok, "")
	if err != nil || !reply.Relay.valid() {
		return clusterView{}, errPeer
	}
	c.Lock()
	store, err := s.readPeerStoreLocked()
	if err != nil {
		c.Unlock()
		return clusterView{}, errPeer
	}
	curIdx := findPeerIndex(store.Members, target.Origin)
	if curIdx < 0 || store.Members[curIdx].Outgoing != target.Outgoing {
		c.Unlock()
		return clusterView{}, errPeer
	}
	store.Members[curIdx].Relay = reply.Relay
	if panelVersion.MatchString(reply.Version) {
		store.Members[curIdx].Version = reply.Version
		store.Members[curIdx].Last = time.Now().Unix()
	}
	err = s.savePeerStoreLocked(store)
	c.Unlock()
	if err != nil {
		return clusterView{}, errPeer
	}
	if err := s.reloadServerWithCluster(); err != nil {
		return clusterView{}, errPeer
	}
	return s.clusterStatus()
}

// Only accept a verifier produced by this version's normal password writer.
func syncHashValid(v string) bool {
	fields := strings.Split(v, "$")
	if len(fields) != 4 || fields[0] != "pbkdf2_sha256" || fields[1] != strconv.Itoa(config.PBKDF2Iter) {
		return false
	}
	salt, e1 := base64.StdEncoding.DecodeString(fields[2])
	key, e2 := base64.StdEncoding.DecodeString(fields[3])
	return e1 == nil && e2 == nil && len(salt) == config.PBKDF2SaltLen && len(key) == config.PBKDF2KeyLen
}

func (s *Server) syncPorts(st config.State, cc config.ClusterCompile, nodes []config.Inbound) ([]string, error) {
	live := map[int]bool{}
	for _, n := range st.Live {
		live[n.Port] = true
	}
	st.Inbounds = nil
	used := config.UsedPorts(st)
	if cc.Inbound != nil {
		used[cc.Inbound.Port] = true
	}
	names := map[string]bool{"cluster-in": true}
	ids := map[string]bool{"": true}
	var changes []string
	for i, n := range nodes {
		// Cloudflared tunnels and Tailscale exits have no local listening port.
		portless := n.Kind == config.ProtoCloudflared || n.Kind == config.ProtoTailscale
		if !config.IsSupportedProtocol(n.Kind) || !config.NodeNameRe.MatchString(n.Name) || names[n.Name] || ids[n.ID] ||
			(portless && n.Port != 0) || (!portless && (n.Port < 1 || n.Port > 65535)) {
			return nil, errIncompatible
		}
		names[n.Name], ids[n.ID] = true, true
		if portless {
			continue
		}
		protos := config.ProtosForKind(n.Kind)
		if used[n.Port] || !live[n.Port] && !s.ops.PortIsAvailable(n.Port, protos) {
			p, err := config.PickPort(used, protos, s.ops.PortIsAvailable)
			if err != nil {
				return nil, err
			}
			changes = append(changes, fmt.Sprintf("%s %d → %d", n.Name, n.Port, p))
			nodes[i].Port = p
		}
		used[nodes[i].Port] = true
	}
	return changes, nil
}

func (s *Server) applyIncomingSync(token string, b *syncBundle, bucket string) (peerMessage, error) {
	var empty peerMessage
	if b == nil || !validKey(token) {
		return empty, errPeer
	}
	s.modeMu.Lock()
	defer s.modeMu.Unlock()
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	unlock, err := update.AcquireLock(s.paths)
	if err != nil {
		return empty, err
	}
	defer unlock()
	s.cluster.Lock()
	defer s.cluster.Unlock()
	store, err := s.readPeerStoreLocked()
	if err != nil || matchScopedPeer(store.Members, "sync-config", token) < 0 || s.isCertTaskRunning() {
		return empty, errPeer
	}
	auth, err := config.LoadPanelAuth(s.paths)
	now := time.Now()
	if err != nil || s.sessions.CheckRateLimit(bucket, now) {
		return empty, errPeer
	}
	if b.Password == "" || len(b.Password) > 2048 || !config.VerifyPassword(b.Password, auth.PasswordHash) {
		s.sessions.RecordLoginFailure(bucket, now)
		return empty, errMeshPassword
	}
	if !syncHashValid(b.PasswordHash) || len(b.Inbounds) > 256 || !config.ValidSources(b.Sources) {
		return empty, errIncompatible
	}
	old, err := config.LoadState(s.paths)
	if err != nil {
		return empty, err
	}
	if old.ManualConfig || old.CustomDraft != nil || b.Custom != nil {
		return empty, errIncompatible
	}
	cc := store.compileOptions()
	changes, err := s.syncPorts(old, cc, b.Inbounds)
	if err != nil {
		return empty, err
	}
	// Preserve machine identity, certificate, management listeners, subscription
	// token, imported member nodes and locally generated API credentials.
	st := old
	st.Settings.AutoUpdate, st.Settings.MCPEnabled, st.Settings.Lang = b.AutoUpdate, b.MCPEnabled, b.Lang
	if b.MCPEnabled && st.Settings.MCPToken == "" {
		st.Settings.MCPToken = config.TokenHex(8)
	}
	st.PendingSubToken = ""
	st.Inbounds, st.Live = b.Inbounds, config.CloneInbounds(b.Inbounds)
	st.Sources, st.LiveSources = b.Sources, cloneSources(b.Sources)
	cc.Imported = st.ImportedNodes
	st.Routing = config.SanitizeRouting(b.Routing, config.ServerTargetsForCluster(st.Sources, cc))
	st.LiveRouting = st.Routing.Clone()
	config.NormalizeClientRouting(&st)

	f, e := config.ParseFragment(b.Fragment, st.LiveSources, st.LiveRouting)
	if e != nil {
		return empty, errIncompatible
	}
	st.Settings.LiveFragment = f
	newCfg, err := config.CompileRoutedServer(s.paths, st.Settings, st.Live, st.LiveSources, st.LiveRouting, cc)
	if err != nil {
		return empty, errIncompatible
	}
	if err := s.prepareExternalRules(context.Background(), st.LiveRouting); err != nil {
		return empty, errIncompatible
	}
	st.DefaultConfig = nil
	client, err := config.CompileRoutedClient(st.Settings, st.Live, st.LiveClientRouting, st.ImportedNodes...)
	if err != nil {
		return empty, errIncompatible
	}
	tmp := s.paths.ConfigJSON + ".sync-client"
	if err = config.AtomicWrite(tmp, client, 0600); err != nil {
		return empty, err
	}
	defer os.Remove(tmp)
	if _, err = s.ops.ValidateConfig(s.paths, tmp); err != nil {
		return empty, errIncompatible
	}
	oldCfg, err := os.ReadFile(s.paths.ConfigJSON)
	if err != nil && !os.IsNotExist(err) {
		return empty, err
	}
	auth.PasswordHash = b.PasswordHash
	err = s.installClusterConfig(st, cc, oldCfg, newCfg, func() error {
		if err := config.SaveState(s.paths, st); err != nil {
			return err
		}
		if err := config.SavePanelAuth(s.paths, auth); err != nil {
			if config.SaveState(s.paths, old) != nil {
				return errRestore
			}
			return err
		}
		return nil
	})
	if err != nil {
		return empty, err
	}
	s.saveClientCopy(client)
	s.saveClashCopy(st)
	s.sessions.RevokeAll()
	return peerMessage{Version: version.Version, PortChanges: changes}, nil
}

func (s *Server) syncConfigToPeer(ctx context.Context, origin, password string) ([]string, error) {
	s.cluster.Lock()
	members, err := s.peersLocked()
	s.cluster.Unlock()
	i := resolvePeerIndex(members, origin)
	if err != nil || i < 0 {
		return nil, errPeer
	}
	p := members[i]
	if p.Product == "clashgate" {
		return nil, nil
	}
	if password == "" || len(password) > 2048 {
		return nil, errMeshPassword
	}
	// Snapshot under the lock, then release it before contacting another panel.
	s.stateMu.Lock()
	st, err := config.LoadState(s.paths)
	auth, e := config.LoadPanelAuth(s.paths)
	if err == nil && st.ManualConfig {
		err = errIncompatible
	}
	s.stateMu.Unlock()
	if err != nil || e != nil {
		return nil, errPeer
	}
	b := &syncBundle{Inbounds: st.Live, Sources: st.LiveSources, Routing: st.LiveRouting, ClientRouting: config.ClientRouting{},
		Password: password, PasswordHash: auth.PasswordHash, AutoUpdate: st.Settings.AutoUpdate, MCPEnabled: st.Settings.MCPEnabled, Lang: st.Settings.Lang, Fragment: st.Settings.LiveFragment}
	tok := peerScopedToken("sync-config", digestKey(p.Outgoing), p.IncomingHash)
	reply, err := s.callPeerPayload(ctx, p.Origin, "sync-config", tok, peerMessage{Sync: b})
	return reply.PortChanges, err
}
