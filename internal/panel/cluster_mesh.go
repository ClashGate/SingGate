package panel

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
	"github.com/ClashGate/SingGate/internal/version"
)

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
	Inbounds      []config.Inbound     `json:"inbounds"`
	Sources       []config.Source      `json:"sources,omitempty"`
	Routing       config.Routing       `json:"routing"`
	ClientRouting config.ClientRouting `json:"client_routing"`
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

// clusterCompileOptions returns this machine's shared cluster inbound and all
// synced <host>|Cluster member exits for server config compilation.
func (s *Server) clusterCompileOptions() config.ClusterCompile {
	c := &s.cluster
	c.Lock()
	store, err := s.readPeerStoreLocked()
	c.Unlock()
	if err != nil || len(store.Members) == 0 {
		return config.ClusterCompile{}
	}
	cc := config.ClusterCompile{Inbound: store.Inbound, Users: map[string]string{}}
	hasLegacy := false
	for _, m := range store.Members {
		if m.Instance == "" {
			hasLegacy = true
		} else {
			cc.Users[m.Instance] = m.LocalRelay
		}
	}
	if cc.Inbound != nil && !hasLegacy {
		in := *cc.Inbound
		in.Password = ""
		cc.Inbound = &in
	}
	for _, m := range store.Members {
		if m.Relay.valid() {
			cc.Exits = append(cc.Exits, config.ClusterExit{
				Tag:         clusterTagForOrigin(m.Origin),
				Server:      m.Relay.Server,
				Port:        m.Relay.Port,
				Password:    m.Relay.Password,
				SNI:         m.Relay.SNI,
				Fingerprint: m.Relay.Fingerprint,
			})
		}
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
	used := map[int]bool{
		80: true, 443: true,
		st.Settings.PanelPort:    true,
		st.Settings.ClashAPIPort: true,
	}
	for _, n := range st.Inbounds {
		used[n.Port] = true
	}
	for _, n := range st.Live {
		used[n.Port] = true
	}
	port, err := config.PickPort(used, []string{"tcp"}, s.ops.PortIsAvailable)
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
	if err != nil || len(st.DefaultConfig) > 0 {
		return errPeer
	}
	cc := s.clusterCompileOptions()
	newCfg, err := config.CompileRoutedServer(s.paths, st.Settings, st.Live, st.LiveSources, st.LiveRouting, cc)
	if err != nil {
		return err
	}
	tmpPath := s.paths.ConfigJSON + ".new"
	if err := config.AtomicWrite(tmpPath, newCfg, 0o640); err != nil {
		return err
	}
	defer os.Remove(tmpPath)
	if _, err := s.ops.ValidateConfig(s.paths, tmpPath); err != nil {
		return err
	}
	oldCfg, _ := os.ReadFile(s.paths.ConfigJSON)
	if err := config.AtomicWrite(s.paths.ConfigJSON, newCfg, 0o640); err != nil {
		return err
	}
	var fwSpecs []string
	var ports []int
	for _, inb := range st.Live {
		fwSpecs = append(fwSpecs, config.FirewallSpecsForInbound(inb)...)
		ports = append(ports, inb.Port)
	}
	if cc.Inbound != nil && cc.Inbound.Port > 0 {
		fwSpecs = append(fwSpecs, fmt.Sprintf("%d/tcp", cc.Inbound.Port))
		ports = append(ports, cc.Inbound.Port)
	}
	s.ops.OpenFirewall(fwSpecs)
	if _, err := s.ops.ReloadCore(s.paths, ports); err != nil {
		if len(oldCfg) > 0 {
			_ = config.AtomicWrite(s.paths.ConfigJSON, oldCfg, 0o640)
			_, _ = s.ops.RestartCore()
		}
		return err
	}
	return nil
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
	if err != nil || st.CustomActive() {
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
	if err != nil || st.CustomActive() {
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

func (s *Server) applyIncomingSync(token string, bundle *syncBundle) (peerMessage, error) {
	if bundle == nil {
		return peerMessage{}, errPeer
	}
	c := &s.cluster
	c.Lock()
	members, e := s.peersLocked()
	c.Unlock()
	if e != nil || matchScopedPeer(members, "sync-config", token) < 0 {
		return peerMessage{}, errPeer
	}
	if !config.ValidSources(bundle.Sources) || bundle.ClientRouting.ValidateClient() != nil {
		return peerMessage{}, errIncompatible
	}

	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	st, err := config.LoadState(s.paths)
	if err != nil || len(st.DefaultConfig) > 0 {
		return peerMessage{}, errPeer
	}
	cc := s.clusterCompileOptions()
	validTargets := config.ServerTargets(bundle.Sources, cc.Exits...)
	sanitizedRouting := config.SanitizeRouting(bundle.Routing, validTargets)
	if sanitizedRouting.Validate(validTargets) != nil {
		return peerMessage{}, errIncompatible
	}
	newCfg, err := config.CompileRoutedServer(s.paths, st.Settings, bundle.Inbounds, bundle.Sources, sanitizedRouting, cc)
	if err != nil {
		return peerMessage{}, errIncompatible
	}
	tmpPath := s.paths.ConfigJSON + ".sync"
	if err := config.AtomicWrite(tmpPath, newCfg, 0o640); err != nil {
		return peerMessage{}, errPeer
	}
	defer os.Remove(tmpPath)
	if _, err := s.ops.ValidateConfig(s.paths, tmpPath); err != nil {
		return peerMessage{}, errIncompatible
	}

	oldCfg, _ := os.ReadFile(s.paths.ConfigJSON)
	if err := config.AtomicWrite(s.paths.ConfigJSON, newCfg, 0o640); err != nil {
		return peerMessage{}, errPeer
	}
	var fwSpecs []string
	var ports []int
	for _, inb := range bundle.Inbounds {
		fwSpecs = append(fwSpecs, config.FirewallSpecsForInbound(inb)...)
		ports = append(ports, inb.Port)
	}
	if cc.Inbound != nil && cc.Inbound.Port > 0 {
		fwSpecs = append(fwSpecs, fmt.Sprintf("%d/tcp", cc.Inbound.Port))
		ports = append(ports, cc.Inbound.Port)
	}
	s.ops.OpenFirewall(fwSpecs)
	if _, err := s.ops.ReloadCore(s.paths, ports); err != nil {
		if len(oldCfg) > 0 {
			_ = config.AtomicWrite(s.paths.ConfigJSON, oldCfg, 0o640)
			_, _ = s.ops.RestartCore()
		}
		return peerMessage{}, errPeer
	}

	st.Inbounds = config.CloneInbounds(bundle.Inbounds)
	st.Live = config.CloneInbounds(bundle.Inbounds)
	st.Sources = cloneSources(bundle.Sources)
	st.LiveSources = cloneSources(bundle.Sources)
	st.Routing = sanitizedRouting.Clone()
	st.LiveRouting = sanitizedRouting.Clone()
	st.ClientRouting = bundle.ClientRouting.Clone()
	st.LiveClientRouting = bundle.ClientRouting.Clone()
	if err := config.SaveState(s.paths, st); err != nil {
		return peerMessage{}, errPeer
	}
	return peerMessage{Version: version.Version}, nil
}

func (s *Server) syncConfigToPeer(ctx context.Context, origin string) error {
	c := &s.cluster
	c.Lock()
	members, e := s.peersLocked()
	idx := resolvePeerIndex(members, origin)
	var target peerRecord
	if e == nil && idx >= 0 {
		target = members[idx]
	}
	c.Unlock()
	if e != nil || idx < 0 || target.Product == "clashgate" {
		return errPeer
	}
	st, err := config.LoadState(s.paths)
	if err != nil {
		return errPeer
	}
	bundle := &syncBundle{
		Inbounds:      config.CloneInbounds(st.Live),
		Sources:       cloneSources(st.LiveSources),
		Routing:       st.LiveRouting.Clone(),
		ClientRouting: st.LiveClientRouting.Clone(),
	}
	tok := peerScopedToken("sync-config", digestKey(target.Outgoing), target.IncomingHash)
	_, err = s.callPeerPayload(ctx, target.Origin, "sync-config", tok, peerMessage{Sync: bundle})
	return err
}
