package panel

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
	"github.com/ClashGate/SingGate/internal/version"
)

const maxSummaries = 256

var errDenied = errors.New("peer access denied")
var errIncompatible = errors.New("incompatible member")

// Use a distinct directional credential bound to both halves of the link.
// Neither health bearer alone grants inventory, even after local opt-in.
func inventoryToken(sender, receiver string) string {
	mac := hmac.New(sha256.New, []byte(sender))
	mac.Write([]byte("singgate/inventory/read/v1/" + receiver))
	return hex.EncodeToString(mac.Sum(nil))
}

type nodeSummary struct {
	Name     string              `json:"name"`
	Protocol config.ProtocolKind `json:"protocol"`
	Status   string              `json:"status"`
}

func (n nodeSummary) valid() bool {
	return config.NodeNameRe.MatchString(n.Name) && config.IsSupportedProtocol(n.Protocol) && (n.Status == "listening" || n.Status == "not-listening" || n.Status == "unknown")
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
		summary := nodeSummary{node.Name, node.Kind, "unknown"}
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
	token := inventoryToken(digestKey(target.Outgoing), target.IncomingHash)
	reply, e := s.callPeer(ctx, target.Origin, "inventory", token, "")
	result := "unreachable"
	// 0.07 rejects unknown actions with 403. Only probe health on explicit
	// refresh to distinguish that response from a disabled read scope.
	if errors.Is(e, errDenied) {
		result = "denied"
		health, err := s.callPeer(ctx, target.Origin, "health", target.Outgoing, "")
		if err == nil && panelVersion.MatchString(health.Version) {
			reply.Version = health.Version
			if version.Compare(health.Version, "0.08") < 0 {
				result = "incompatible"
			}
		}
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
	return buildClusterView(current, c.current(), target.Origin, &mv), nil
}
