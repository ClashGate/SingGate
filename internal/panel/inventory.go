package panel

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
	"github.com/ClashGate/SingGate/internal/update"
	"github.com/ClashGate/SingGate/internal/version"
)

const (
	maxSummaries             = 256
	maxImportedNodes         = 128
	inventoryRefreshInterval = 10 * time.Minute
)

var errDenied = errors.New("peer access denied")
var errIncompatible = errors.New("incompatible member")
var tagSanitizeRe = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func peerScopedToken(scope, sender, receiver string) string {
	mac := hmac.New(sha256.New, []byte(sender))
	mac.Write([]byte("singgate/" + scope + "/v1/" + receiver))
	return hex.EncodeToString(mac.Sum(nil))
}

// Use distinct directional credentials bound to both halves of the link.
func inventoryToken(sender, receiver string) string {
	return peerScopedToken("inventory/read", sender, receiver)
}

func ssoToken(sender, receiver string) string {
	return peerScopedToken("sso", sender, receiver)
}

func upgradeToken(sender, receiver string) string {
	return peerScopedToken("upgrade", sender, receiver)
}

type nodeSummary struct {
	KindLabel       string              `json:"kind_label,omitempty"`
	Key             string              `json:"key,omitempty"`
	Incompatible    bool                `json:"incompatible,omitempty"`
	Name            string              `json:"name"`
	Protocol        config.ProtocolKind `json:"protocol"`
	Status          string              `json:"status"`
	ShareURI        string              `json:"share_uri,omitempty"`
	Outbounds       []map[string]any    `json:"outbounds,omitempty"`
	ClashCompatible bool                `json:"clash_compatible"`
}

type importedNodeView struct {
	Origin          string              `json:"origin"`
	NodeName        string              `json:"node_name"`
	Tag             string              `json:"tag"`
	Protocol        config.ProtocolKind `json:"protocol"`
	ShareURI        string              `json:"share_uri,omitempty"`
	ClashCompatible bool                `json:"clash_compatible"`
}

func (n nodeSummary) valid() bool {
	if n.Incompatible {
		return meshViewName(n.Name) && len(n.Protocol) > 0 && len(n.Protocol) <= 48 && len(n.Outbounds) == 0
	}
	if !config.NodeNameRe.MatchString(n.Name) || !config.IsSupportedProtocol(n.Protocol) {
		return false
	}
	if n.Status != "listening" && n.Status != "not-listening" && n.Status != "unknown" {
		return false
	}
	if len(n.Outbounds) > 2 {
		return false
	}
	for _, o := range n.Outbounds {
		if t, _ := o["type"].(string); t == "" {
			return false
		}
	}
	return true
}

func (s *Server) setInventory(origin string, enabled bool) error {
	s.cluster.Lock()
	defer s.cluster.Unlock()
	members, e := s.peersLocked()
	idx := resolvePeerIndex(members, origin)
	if e != nil || idx < 0 {
		return errPeer
	}
	members[idx].ShareInventory = enabled
	return s.savePeersLocked(members)
}

func (s *Server) inventoryAllowed(token string) bool {
	s.cluster.Lock()
	defer s.cluster.Unlock()
	members, e := s.peersLocked()
	if e != nil {
		return false
	}
	allowed := false
	for _, p := range members {
		if p.Product != "clashgate" && config.ConstantTimeEqual(token, inventoryToken(p.IncomingHash, digestKey(p.Outgoing))) && p.ShareInventory {
			allowed = true
		}
	}
	return allowed
}

func (s *Server) localInventory(token string) (peerMessage, error) {
	if !s.inventoryAllowed(token) || !s.cluster.reading.CompareAndSwap(false, true) {
		return peerMessage{}, errPeer
	}
	defer s.cluster.reading.Store(false)
	st, e := config.LoadState(s.paths)
	if e != nil || len(st.Live) > maxSummaries {
		return peerMessage{}, errIncompatible
	}
	status := s.ops.QueryCoreStatus(s.paths)
	list := make([]nodeSummary, 0, len(st.Live))
	for _, node := range st.Live {
		summary := nodeSummary{
			Key:             node.ID,
			Name:            node.Name,
			Protocol:        node.Kind,
			Status:          "unknown",
			ShareURI:        config.BuildShareURI(node, st.Settings),
			Outbounds:       config.BuildClientOutbounds(node, st.Settings),
			ClashCompatible: config.InboundClashCompatible(node),
		}
		if status.Active == "active" && (status.ListeningPorts[node.Port] ||
			node.Kind == config.ProtoCloudflared || node.Kind == config.ProtoTailscale && st.Settings.Tailscale.Enabled) {
			summary.Status = "listening"
		} else if status.Active == "inactive" || status.Active == "failed" || status.Active == "active" && len(status.ListeningPorts) > 0 {
			summary.Status = "not-listening"
		}
		if !summary.valid() {
			return peerMessage{}, errIncompatible
		}
		list = append(list, summary)
	}
	if !s.inventoryAllowed(token) {
		return peerMessage{}, errPeer
	}
	nodeName, _ := config.LocalClusterNodeName(st.Settings)
	return peerMessage{Nodes: &list, Version: version.Version, NodeName: nodeName}, nil
}

func (s *Server) readInventory(ctx context.Context, origin string) (clusterView, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	c := &s.cluster
	c.Lock()
	members, e := s.peersLocked()
	idx := resolvePeerIndex(members, origin)
	var target peerRecord
	if e == nil && idx >= 0 {
		target = members[idx]
	}
	c.Unlock()
	if e != nil || idx < 0 {
		return clusterView{}, errPeer
	}
	reply, e := s.refreshPeerSnapshot(ctx, target, "")
	result := "unreachable"
	if errors.Is(e, errDenied) {
		result = "denied"
	} else if errors.Is(e, errIncompatible) {
		result = "incompatible"
	} else if e == nil {
		result = "ok"
	}
	c.Lock()
	defer c.Unlock()
	current, err := s.peersLocked()
	if err != nil {
		return clusterView{}, errPeer
	}
	curIdx := findPeerIndex(current, target.Origin)
	if curIdx < 0 || current[curIdx].Outgoing != target.Outgoing {
		return clusterView{}, errPeer
	}
	if ctx.Err() != nil {
		return clusterView{}, ctx.Err()
	}
	status := "unreachable"
	if panelVersion.MatchString(reply.Version) {
		current[curIdx].Version = reply.Version
		status = "online"
	}
	if result != "unreachable" {
		status = "online"
	}
	current[curIdx].Offline = status == "unreachable"
	if !current[curIdx].Offline {
		current[curIdx].Last = time.Now().Unix()
	}
	if s.savePeersLocked(current) != nil {
		return clusterView{}, errPeer
	}
	mv := makeMemberView(current[curIdx], status)
	mv.Inventory = result
	if result == "ok" {
		mv.Nodes = reply.Nodes
	}
	s.upsertInventoryCache(mv)
	return buildClusterView(current, c.current(), s.importedViews(), target.Origin, &mv), nil
}

type inventoryCacheFile struct {
	UpdatedAt int64        `json:"updated_at"`
	Members   []memberView `json:"members"`
}

func (s *Server) loadInventoryCache(members []peerRecord) []memberView {
	if len(members) == 0 {
		return nil
	}
	s.invCacheMu.Lock()
	raw, err := os.ReadFile(s.paths.ClusterInventoryJSON)
	s.invCacheMu.Unlock()
	if err != nil {
		return nil
	}
	var file inventoryCacheFile
	if err := json.Unmarshal(raw, &file); err != nil || len(file.Members) == 0 {
		return nil
	}
	byOrigin := make(map[string]memberView, len(file.Members))
	for _, m := range file.Members {
		if m.Origin != "" {
			byOrigin[m.Origin] = m
		}
	}
	out := make([]memberView, 0, len(members))
	for _, m := range members {
		cached, ok := byOrigin[m.Origin]
		if !ok {
			continue
		}
		if m.Offline {
			cached.Status = "unreachable"
		} else {
			cached.Status = "online"
		}
		if m.NodeName != "" {
			cached.NodeName = m.NodeName
		}
		if m.Product != "" {
			cached.Product = m.Product
		}
		out = append(out, cached)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (s *Server) saveInventoryCache(views []memberView) {
	s.invCacheMu.Lock()
	defer s.invCacheMu.Unlock()
	if len(views) == 0 {
		_ = os.Remove(s.paths.ClusterInventoryJSON)
		return
	}
	payload := inventoryCacheFile{
		UpdatedAt: time.Now().Unix(),
		Members:   views,
	}
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return
	}
	raw = append(raw, '\n')
	_ = config.AtomicWrite(s.paths.ClusterInventoryJSON, raw, 0600)
}

func (s *Server) upsertInventoryCache(mv memberView) {
	if mv.Origin == "" {
		return
	}
	s.invCacheMu.Lock()
	defer s.invCacheMu.Unlock()
	var file inventoryCacheFile
	if raw, err := os.ReadFile(s.paths.ClusterInventoryJSON); err == nil {
		_ = json.Unmarshal(raw, &file)
	}
	replaced := false
	for i := range file.Members {
		if file.Members[i].Origin == mv.Origin {
			file.Members[i] = mv
			replaced = true
			break
		}
	}
	if !replaced {
		file.Members = append(file.Members, mv)
	}
	raw, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return
	}
	raw = append(raw, '\n')
	_ = config.AtomicWrite(s.paths.ClusterInventoryJSON, raw, 0600)
}

func (s *Server) pruneInventoryCache(keep map[string]bool) {
	s.invCacheMu.Lock()
	defer s.invCacheMu.Unlock()
	raw, err := os.ReadFile(s.paths.ClusterInventoryJSON)
	if err != nil {
		return
	}
	var file inventoryCacheFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return
	}
	kept := make([]memberView, 0, len(file.Members))
	for _, m := range file.Members {
		if keep[m.Origin] {
			kept = append(kept, m)
		}
	}
	if len(kept) == 0 {
		_ = os.Remove(s.paths.ClusterInventoryJSON)
		return
	}
	file.Members = kept
	out, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return
	}
	out = append(out, '\n')
	_ = config.AtomicWrite(s.paths.ClusterInventoryJSON, out, 0600)
}

func (s *Server) readAllInventory(ctx context.Context) (clusterView, error) {
	c := &s.cluster
	c.Lock()
	members, e := s.peersLocked()
	c.Unlock()
	if e != nil {
		return clusterView{}, errPeer
	}
	type itemRes struct {
		origin    string
		outgoing  string
		status    string
		inventory string
		nodes     *[]nodeSummary
		version   string
		nodeName  string
	}
	results := make([]itemRes, len(members))
	var wg sync.WaitGroup
	slots := make(chan struct{}, 4)
	for i, m := range members {
		wg.Add(1)
		go func(idx int, target peerRecord) {
			defer wg.Done()
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			case <-ctx.Done():
				return
			}
			reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			reply, err := s.refreshPeerSnapshot(reqCtx, target, "")
			res := itemRes{origin: target.Origin, outgoing: target.Outgoing, status: "unreachable", inventory: "unreachable"}
			if errors.Is(err, errDenied) {
				res.inventory = "denied"
				res.status = "online"
			} else if errors.Is(err, errIncompatible) {
				res.inventory = "incompatible"
				res.status = "online"
			} else if err == nil {
				res.inventory = "ok"
				res.status = "online"
				res.nodes = reply.Nodes
			}
			if panelVersion.MatchString(reply.Version) {
				res.version = reply.Version
				res.status = "online"
			}
			if reply.NodeName != "" {
				res.nodeName = reply.NodeName
			}
			results[idx] = res
		}(i, m)
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return clusterView{}, err
	}

	byOrigin := make(map[string]itemRes, len(results))
	for _, r := range results {
		byOrigin[r.origin] = r
	}

	c.Lock()
	defer c.Unlock()
	current, err := s.peersLocked()
	if err != nil {
		return clusterView{}, errPeer
	}
	dirty := false
	now := time.Now().Unix()
	for i := range current {
		r, ok := byOrigin[current[i].Origin]
		if !ok || r.outgoing != current[i].Outgoing {
			continue
		}
		offline := r.status != "online"
		if current[i].Offline != offline {
			current[i].Offline = offline
			dirty = true
		}
		if r.version != "" && current[i].Version != r.version {
			current[i].Version = r.version
			current[i].Last = now
			dirty = true
		} else if !offline {
			current[i].Last = now
			dirty = true
		}
		if r.nodeName != "" {
			if name, err := config.ValidateClusterNodeName(r.nodeName); err == nil && current[i].NodeName != name {
				current[i].NodeName = name
				dirty = true
			}
		}
	}
	if dirty {
		if err := s.savePeersLocked(current); err != nil {
			return clusterView{}, err
		}
	}
	views := make([]memberView, 0, len(current))
	for _, m := range current {
		r, ok := byOrigin[m.Origin]
		if !ok || r.outgoing != m.Outgoing {
			continue // a new pairing did not participate in this refresh
		}
		mv := makeMemberView(m, r.status)
		mv.Inventory = r.inventory
		mv.Nodes = r.nodes
		views = append(views, mv)
	}
	s.saveInventoryCache(views)
	return clusterView{Members: views, Pending: buildClusterView(nil, c.current(), nil, "", nil).Pending, Imported: s.importedViews()}, nil
}

// Keep requests for one peer ordered without letting a slow peer consume
// the timeout budget of the entire inventory. Never hold stateMu over I/O.
func (s *Server) beginInventory(ctx context.Context, origin string) (func(), error) {
	done := make(chan struct{})
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		active, loaded := s.inventoryActive.LoadOrStore(origin, done)
		if !loaded {
			return func() {
				s.inventoryActive.Delete(origin)
				close(done)
			}, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-active.(chan struct{}):
		}
	}
}

func (s *Server) refreshPeerSnapshot(ctx context.Context, target peerRecord, add string) (peerMessage, error) {
	finish, lockErr := s.beginInventory(ctx, target.Origin)
	if lockErr != nil {
		return peerMessage{}, lockErr
	}
	defer finish()
	token := inventoryToken(digestKey(target.Outgoing), target.IncomingHash)
	var reply peerMessage
	var err error
	if target.Product == "clashgate" {
		reply, err = s.meshReadNodes(ctx, target)
	} else {
		reply, err = s.callPeer(ctx, target.Origin, "inventory", token, "")
	}
	if err != nil {
		return reply, err
	}
	if reply.Nodes == nil {
		return peerMessage{}, errIncompatible
	}
	list := *reply.Nodes
	for i := range list {
		list[i].ClashCompatible = config.EvaluateOutboundsClashCompat(list[i].Protocol, list[i].Outbounds)
	}
	reply.Nodes = &list
	if err := s.reconcileImportedNodes(target, list, add); err != nil {
		// A local apply failure does not make the remote panel offline.
		return peerMessage{Version: reply.Version, NodeName: reply.NodeName}, err
	}
	return reply, nil
}

// Only a successful, unambiguous snapshot can remove an imported node. We
// leave entries with an unsupported/incomplete outbound unchanged.
func (s *Server) reconcileImportedNodes(target peerRecord, nodes []nodeSummary, add string) error {
	byName := make(map[string]nodeSummary, len(nodes))
	byKey := make(map[string]nodeSummary, len(nodes))
	for _, n := range nodes {
		if !n.valid() {
			return errIncompatible
		}
		if _, exists := byName[n.Name]; exists {
			if add != "" && n.Name == add {
				return config.NewValidationError(CodeDuplicateNodeName, map[string]any{"name": add})
			}
			return errIncompatible
		}
		if n.Key != "" {
			if _, ok := byKey[n.Key]; ok || len(n.Key) > 256 {
				return errIncompatible
			}
			byKey[n.Key] = n
		}
		byName[n.Name] = n
	}
	s.modeMu.RLock()
	defer s.modeMu.RUnlock()
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	unlock, err := update.AcquireLock(s.paths)
	if err != nil {
		if s.isCertTaskRunning() {
			return config.NewValidationError(CodeCertTaskRunning, nil)
		}
		return err
	}
	defer unlock()
	if s.isCertTaskRunning() {
		return config.NewValidationError(CodeCertTaskRunning, nil)
	}
	s.cluster.Lock()
	defer s.cluster.Unlock()
	peers, err := s.peersLocked()
	i := findPeerIndex(peers, target.Origin)
	if err != nil || i < 0 || peers[i].Outgoing != target.Outgoing || peers[i].IncomingHash != target.IncomingHash {
		return errPeer
	}
	st, err := config.LoadState(s.paths)
	if err != nil {
		return err
	}
	if add != "" {
		n, ok := byName[add]
		if !ok || n.Incompatible || len(n.Outbounds) == 0 {
			return errIncompatible
		}
	}
	kept := make([]config.ImportedNode, 0, len(st.ImportedNodes))
	changed := false
	for _, entry := range st.ImportedNodes {
		if entry.Origin == target.Origin {
			node, present := byName[entry.NodeName]
			if entry.NodeKey != "" {
				node, present = byKey[entry.NodeKey]
			}
			if present && (entry.NodeName != node.Name || entry.NodeKey != node.Key) {
				entry.NodeName, entry.NodeKey = node.Name, node.Key
				changed = true
			}
			if !present {
				changed = true
				continue
			}
			if entry.NodeName == add {
				add = ""
				if node.Protocol != entry.Protocol {
					entry.Protocol = node.Protocol
					changed = true
				}
			}
			if node.Protocol == entry.Protocol && len(node.Outbounds) > 0 &&
				(!reflect.DeepEqual(entry.Outbounds, node.Outbounds) || entry.ShareURI != node.ShareURI) {
				entry.ShareURI, entry.Outbounds = node.ShareURI, node.Outbounds
				changed = true
			}
			compat := config.EvaluateImportedClashCompat(entry)
			if entry.ClashCompatible == nil || *entry.ClashCompatible != compat {
				entry.ClashCompatible = config.BoolPtr(compat)
				changed = true
			}
		}
		kept = append(kept, entry)
	}
	if add != "" {
		if len(kept) >= maxImportedNodes {
			return errPeer
		}
		n := byName[add]
		tag := makeImportedTag(target.Origin, n.Name)
		used := map[string]bool{}
		for _, node := range append(config.CloneInbounds(st.Live), st.Inbounds...) {
			for _, o := range config.BuildClientOutbounds(node, st.Settings) {
				name, _ := o["tag"].(string)
				used[name] = true
			}
		}
		// Client-only endpoints do not occupy a server outbound tag.
		serverOutbound := !st.CustomActive()
		for _, outbound := range n.Outbounds {
			typ, _ := outbound["type"].(string)
			if config.IsClientEndpointType(typ) {
				serverOutbound = false
			}
		}
		if serverOutbound {
			for _, sources := range [][]config.Source{st.LiveSources, st.Sources} {
				for _, name := range config.ServerTargets(sources) {
					used[name] = true
				}
			}
			for _, policy := range []config.Routing{st.LiveRouting, st.Routing} {
				for _, group := range policy.Groups {
					used[group.Name] = true
				}
			}
		}
		conflicts := func(tag string) bool {
			return used[tag] || len(n.Outbounds) > 1 && used[tag+"-1"]
		}
		duplicate := func() error {
			return config.NewValidationError(CodeDuplicateNodeName, map[string]any{"name": n.Name})
		}
		if conflicts(tag) {
			return duplicate()
		}
		// Different origins can share a host or its truncated prefix.
		// Disambiguate only the new subscription tag, never the display name.
		otherPeer := false
		for _, entry := range kept {
			if entry.Tag == tag || len(entry.Outbounds) > 1 && entry.Tag+"-1" == tag ||
				len(n.Outbounds) > 1 && entry.Tag == tag+"-1" {
				if entry.Origin == target.Origin {
					return duplicate()
				}
				otherPeer = true
			}
			used[entry.Tag] = true
			if len(entry.Outbounds) > 1 {
				used[entry.Tag+"-1"] = true
			}
		}
		if otherPeer {
			tag += "-" + digestKey(target.Origin + "\n" + add)[:10]
		}
		if conflicts(tag) {
			return duplicate()
		}
		imp := config.ImportedNode{
			Origin:    target.Origin,
			NodeKey:   n.Key,
			NodeName:  add,
			Tag:       tag,
			Protocol:  n.Protocol,
			ShareURI:  n.ShareURI,
			Outbounds: n.Outbounds,
		}
		imp.ClashCompatible = config.BoolPtr(config.EvaluateImportedClashCompat(imp))
		kept = append(kept, imp)
		changed = true
	}
	if !changed {
		return nil
	}
	st.ImportedNodes = kept
	return s.saveImports(st, importSnapshot)
}

// Only a full inventory advances the timestamp. A manual refresh postpones
// the next sweep. Individual lookups and removals cannot mask stale peers.
func (s *Server) inventoryDelay(now time.Time) time.Duration {
	s.invCacheMu.Lock()
	defer s.invCacheMu.Unlock()
	raw, err := os.ReadFile(s.paths.ClusterInventoryJSON)
	var stamp struct {
		UpdatedAt int64 `json:"updated_at"`
	}
	if err != nil || json.Unmarshal(raw, &stamp) != nil || stamp.UpdatedAt <= 0 {
		return 0
	}
	age := now.Sub(time.Unix(stamp.UpdatedAt, 0))
	if age < 0 || age >= inventoryRefreshInterval {
		return 0
	}
	return inventoryRefreshInterval - age
}

func (s *Server) startInventoryRefresh(ctx context.Context) {
	go func() {
		timer := time.NewTimer(30 * time.Second)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				s.announceAddress(ctx, nil)
				delay := s.inventoryDelay(time.Now())
				if delay == 0 {
					_, _ = s.readAllInventory(ctx)
					delay = inventoryRefreshInterval
				}
				timer.Reset(delay)
			}
		}
	}()
}

func makeImportedTag(origin, nodeName string) string {
	host := origin
	if u, err := url.Parse(origin); err == nil && u.Hostname() != "" {
		host = u.Hostname()
	}
	host = strings.Trim(tagSanitizeRe.ReplaceAllString(host, "-"), "-")
	if len(host) > 24 {
		host = host[:24]
	}
	tag := host + "-" + nodeName
	if len(tag) > 64 {
		tag = tag[:64]
	}
	return tag
}

func (s *Server) importedViews() []importedNodeView {
	st, err := config.LoadState(s.paths)
	if err != nil || len(st.ImportedNodes) == 0 {
		return nil
	}
	return importedNodeViews(st.ImportedNodes)
}

func importedNodeViews(nodes []config.ImportedNode) []importedNodeView {
	out := make([]importedNodeView, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, importedNodeView{
			Origin:          n.Origin,
			NodeName:        n.NodeName,
			Tag:             n.Tag,
			Protocol:        n.Protocol,
			ShareURI:        n.ShareURI,
			ClashCompatible: config.ImportedClashCompatible(n),
		})
	}
	return out
}

// Import only from a fresh authorized snapshot. The browser selects a name,
// never a credential or a native outbound object.
func (s *Server) importMemberNode(ctx context.Context, origin, name string) error {
	if name == "" {
		return errPeer
	}
	if s.isCertTaskRunning() {
		return config.NewValidationError(CodeCertTaskRunning, nil)
	}
	s.cluster.Lock()
	peers, err := s.peersLocked()
	s.cluster.Unlock()
	i := resolvePeerIndex(peers, origin)
	if err != nil || i < 0 {
		return errPeer
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	_, err = s.refreshPeerSnapshot(ctx, peers[i], name)
	return err
}

type importChange int

const (
	importSnapshot importChange = iota
	removeImport
)

func (s *Server) saveImports(st config.State, change importChange) error {
	raw, err := config.CompileRoutedClient(st.Settings, st.Live, st.LiveClientRouting, st.ImportedNodes...)
	if err != nil {
		return err
	}
	if change == importSnapshot {
		tmp := s.paths.ConfigJSON + ".import-check"
		if err = config.AtomicWrite(tmp, raw, 0600); err != nil {
			return err
		}
		defer os.Remove(tmp)
		if _, err = s.ops.ValidateConfig(s.paths, tmp); err != nil {
			return errors.Join(errIncompatible, config.NewValidationError(CodeImportClientInvalid, nil))
		}
	}
	store, storeErr := s.readPeerStoreLocked()
	if storeErr != nil {
		return storeErr
	}
	cc := store.compileOptions()
	cc.Imported = st.ImportedNodes
	st.LiveRouting = config.SanitizeRouting(st.LiveRouting, config.ServerTargetsForCluster(st.LiveSources, cc))
	st.Routing = config.SanitizeRouting(st.Routing, config.ServerTargetsForCluster(st.Sources, cc))
	// For managed imports, commit the state only after the core accepts the
	// server config. Custom configs stay under user control.
	if st.CustomActive() {
		err = config.SaveState(s.paths, st)
	} else {
		err = s.reloadClusterLocked(st, cc, true)
	}
	if err != nil {
		return err
	}
	s.saveClientCopy(raw)
	s.saveClashCopy(st)
	return nil
}

func (s *Server) unimportMemberNode(origin, nodeName string) error {
	canonical, err := peerOrigin(origin)
	if err != nil || nodeName == "" {
		return errPeer
	}
	s.modeMu.RLock()
	defer s.modeMu.RUnlock()
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	unlock, err := update.AcquireLock(s.paths)
	if err != nil {
		if s.isCertTaskRunning() {
			return config.NewValidationError(CodeCertTaskRunning, nil)
		}
		return err
	}
	defer unlock()
	if s.isCertTaskRunning() {
		return config.NewValidationError(CodeCertTaskRunning, nil)
	}
	s.cluster.Lock()
	defer s.cluster.Unlock()
	st, err := config.LoadState(s.paths)
	if err != nil {
		return errPeer
	}
	kept := st.ImportedNodes[:0]
	for _, n := range st.ImportedNodes {
		if n.Origin == canonical && n.NodeName == nodeName {
			continue
		}
		kept = append(kept, n)
	}
	if len(kept) == len(st.ImportedNodes) {
		return nil
	}
	st.ImportedNodes = kept
	return s.saveImports(st, removeImport)
}
