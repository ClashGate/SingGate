package panel

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
	"github.com/ClashGate/SingGate/internal/version"
)

const (
	maxSummaries          = 256
	maxImportedNodes      = 128
	importRefreshInterval = 5 * time.Minute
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
	Incompatible bool                `json:"incompatible,omitempty"`
	Name         string              `json:"name"`
	Protocol     config.ProtocolKind `json:"protocol"`
	Status       string              `json:"status"`
	ShareURI     string              `json:"share_uri,omitempty"`
	Outbounds    []map[string]any    `json:"outbounds,omitempty"`
}

type importedNodeView struct {
	Origin   string              `json:"origin"`
	NodeName string              `json:"node_name"`
	Tag      string              `json:"tag"`
	Protocol config.ProtocolKind `json:"protocol"`
	ShareURI string              `json:"share_uri,omitempty"`
}

func (n nodeSummary) valid() bool {
	if n.Incompatible {
		return bridgeViewName(n.Name) && len(n.Protocol) > 0 && len(n.Protocol) <= 48 && len(n.Outbounds) == 0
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
		if config.ConstantTimeEqual(token, inventoryToken(p.IncomingHash, digestKey(p.Outgoing))) && p.ShareInventory {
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
			Name:      node.Name,
			Protocol:  node.Kind,
			Status:    "unknown",
			ShareURI:  config.BuildShareURI(node, st.Settings),
			Outbounds: config.BuildClientOutbounds(node, st.Settings),
		}
		if status.Active == "active" && status.ListeningPorts[node.Port] {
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
	return peerMessage{Nodes: &list, Version: version.Version}, nil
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
	reply, e := s.refreshPeerSnapshot(ctx, target)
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
	status := "unreachable"
	if panelVersion.MatchString(reply.Version) {
		current[curIdx].Version = reply.Version
		current[curIdx].Last = time.Now().Unix()
		if s.savePeersLocked(current) != nil {
			return clusterView{}, errPeer
		}
		status = "online"
	}
	mv := makeMemberView(current[curIdx], status)
	mv.Inventory = result
	if result == "ok" {
		mv.Nodes = reply.Nodes
	}
	return buildClusterView(current, c.current(), s.importedViews(), target.Origin, &mv), nil
}

// Serialize snapshot fetch and reconciliation so concurrent refreshes cannot
// apply older credentials after newer ones. Do not hold a state lock over I/O.
func (s *Server) refreshPeerSnapshot(ctx context.Context, target peerRecord) (peerMessage, error) {
	s.inventorySyncMu.Lock()
	defer s.inventorySyncMu.Unlock()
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
	if err := s.reconcileImportedNodes(target, *reply.Nodes); err != nil {
		return peerMessage{}, err
	}
	return reply, nil
}

// Only a successful, unambiguous snapshot can remove an imported node. We
// leave entries with an unsupported/incomplete outbound unchanged.
func (s *Server) reconcileImportedNodes(target peerRecord, nodes []nodeSummary) error {
	byName := make(map[string]nodeSummary, len(nodes))
	for _, n := range nodes {
		if _, exists := byName[n.Name]; exists || !n.valid() {
			return errIncompatible
		}
		byName[n.Name] = n
	}
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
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
	kept := make([]config.ImportedNode, 0, len(st.ImportedNodes))
	changed := false
	for _, entry := range st.ImportedNodes {
		if entry.Origin == target.Origin {
			node, present := byName[entry.NodeName]
			if !present {
				changed = true
				continue
			}
			if node.Protocol == entry.Protocol && len(node.Outbounds) > 0 &&
				(!reflect.DeepEqual(entry.Outbounds, node.Outbounds) || entry.ShareURI != node.ShareURI) {
				entry.ShareURI, entry.Outbounds = node.ShareURI, node.Outbounds
				changed = true
			}
		}
		kept = append(kept, entry)
	}
	if !changed {
		return nil
	}
	st.ImportedNodes = kept
	if _, err := config.CompileRoutedClient(st.Settings, st.Live, st.LiveClientRouting, kept...); err != nil {
		return err
	}
	return config.SaveState(s.paths, st)
}

func (s *Server) refreshImportedNodes(ctx context.Context) {
	st, err := config.LoadState(s.paths)
	if err != nil || len(st.ImportedNodes) == 0 {
		return
	}
	origins := make(map[string]bool)
	for _, node := range st.ImportedNodes {
		origins[node.Origin] = true
	}
	s.cluster.Lock()
	peers, err := s.peersLocked()
	s.cluster.Unlock()
	if err != nil {
		return
	}
	for _, target := range peers {
		if ctx.Err() != nil {
			return
		}
		if origins[target.Origin] {
			request, cancel := context.WithTimeout(ctx, 12*time.Second)
			_, _ = s.refreshPeerSnapshot(request, target)
			cancel()
		}
	}
}

func (s *Server) startImportedNodeRefresh(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(importRefreshInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.refreshImportedNodes(ctx)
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
	out := make([]importedNodeView, 0, len(st.ImportedNodes))
	for _, n := range st.ImportedNodes {
		out = append(out, importedNodeView{
			Origin:   n.Origin,
			NodeName: n.NodeName,
			Tag:      n.Tag,
			Protocol: n.Protocol,
			ShareURI: n.ShareURI,
		})
	}
	return out
}

func (s *Server) importMemberNode(origin string, node *nodeSummary) error {
	if node == nil || !node.valid() || len(node.Outbounds) == 0 {
		return errPeer
	}
	s.cluster.Lock()
	members, e := s.peersLocked()
	idx := resolvePeerIndex(members, origin)
	var canonical string
	if e == nil && idx >= 0 {
		canonical = members[idx].Origin
	}
	s.cluster.Unlock()
	if e != nil || idx < 0 {
		return errPeer
	}

	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	st, err := config.LoadState(s.paths)
	if err != nil {
		return errPeer
	}
	tag := makeImportedTag(canonical, node.Name)
	entry := config.ImportedNode{
		Origin:    canonical,
		NodeName:  node.Name,
		Tag:       tag,
		Protocol:  node.Protocol,
		ShareURI:  node.ShareURI,
		Outbounds: node.Outbounds,
	}
	updated := false
	for i, existing := range st.ImportedNodes {
		if existing.Origin == canonical && existing.NodeName == node.Name {
			st.ImportedNodes[i] = entry
			updated = true
			break
		}
	}
	if !updated {
		if len(st.ImportedNodes) >= maxImportedNodes {
			return errPeer
		}
		st.ImportedNodes = append(st.ImportedNodes, entry)
	}
	return config.SaveState(s.paths, st)
}

func (s *Server) unimportMemberNode(origin, nodeName string) error {
	canonical, err := peerOrigin(origin)
	if err != nil || nodeName == "" {
		return errPeer
	}
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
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
	st.ImportedNodes = kept
	return config.SaveState(s.paths, st)
}

func (s *Server) pruneImportedNodes(origin string) {
	if origin == "" {
		return
	}
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	st, err := config.LoadState(s.paths)
	if err != nil || len(st.ImportedNodes) == 0 {
		return
	}
	kept := make([]config.ImportedNode, 0, len(st.ImportedNodes))
	changed := false
	for _, n := range st.ImportedNodes {
		if n.Origin == origin {
			changed = true
			continue
		}
		kept = append(kept, n)
	}
	if changed {
		st.ImportedNodes = kept
		_ = config.SaveState(s.paths, st)
	}
}
