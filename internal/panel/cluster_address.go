package panel

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
	"github.com/ClashGate/SingGate/internal/update"
)

// Never send a link key to a proposed address. Even a trusted introduction
// is only a hint until the peer proves possession at its own canonical URL.
func addressMAC(key, sender, receiver, origin, nonce string) string {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(strings.Join([]string{"cluster-address-v1", sender, receiver, origin, nonce}, "\n")))
	return hex.EncodeToString(mac.Sum(nil))
}
func (p peerRecord) relayTag() string {
	if p.StableTag != "" {
		return p.StableTag
	}
	if name := strings.TrimSpace(p.NodeName); name != "" {
		if sanitized := strings.Trim(tagSanitizeRe.ReplaceAllString(name, "-"), "-"); sanitized != "" {
			if len(sanitized) > 36 {
				sanitized = sanitized[:36]
			}
			return sanitized + "|Cluster"
		}
	}
	return clusterTagForOrigin(p.Origin)
}

func (s *Server) acceptAddress(ctx context.Context, self meshMember, p peerRecord, raw string) error {
	if raw == "" || raw == p.Origin {
		return nil
	}
	origin, err := peerOrigin(raw)
	if err != nil || origin == self.URL || p.Instance == "" {
		return errPeer
	}
	if origin == p.Origin {
		return nil
	}
	nonce := config.TokenHex(32)
	probe, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	rep, err := s.meshHTTP(probe, origin, "address-proof", url.Values{"instance": {self.Instance}, "nonce": {nonce}})
	if err != nil || rep.Instance != p.Instance || rep.URL != origin || !config.ConstantTimeEqual(rep.Proof, addressMAC(p.Outgoing, p.Instance, self.Instance, origin, nonce)) {
		return errPeer
	}
	return s.moveAddress(p, origin)
}

func (s *Server) moveAddress(p peerRecord, origin string) error {
	s.modeMu.RLock()
	defer s.modeMu.RUnlock()
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	unlock, err := update.AcquireLock(s.paths)
	if err != nil {
		return err
	}
	defer unlock()
	if s.isCertTaskRunning() {
		return errPeer
	}
	s.cluster.Lock()
	defer s.cluster.Unlock()
	old, err := s.readPeerStoreLocked()
	if err != nil {
		return err
	}
	idx := findPeerIndex(old.Members, p.Origin)
	if idx < 0 || findPeerIndex(old.Members, origin) >= 0 {
		return errPeer
	}
	m := old.Members[idx]
	if m.Instance != p.Instance || m.Outgoing != p.Outgoing || m.IncomingHash != p.IncomingHash {
		return errPeer
	}
	st, err := config.LoadState(s.paths)
	if err != nil {
		return err
	}
	prev, _ := url.Parse(m.Origin)
	dst, _ := url.Parse(origin)
	before, after := prev.Hostname(), dst.Hostname()
	m.StableTag = m.relayTag()
	m.Origin, m.Last, m.Offline = origin, time.Now().Unix(), false
	if m.Relay != nil {
		r := *m.Relay
		r.Server, r.SNI = after, after
		m.Relay = &r
	}
	next := old
	next.Members = slices.Clone(old.Members)
	next.Members[idx] = m
	imported := false
	for i := range st.ImportedNodes {
		n := &st.ImportedNodes[i]
		if n.Origin != p.Origin {
			continue
		}
		imported = true
		n.Origin = origin
		for _, out := range n.Outbounds {
			if out["server"] == before {
				out["server"] = after
			}
			if out["remote_id"] == before {
				out["remote_id"] = after
			}
			if tls, ok := out["tls"].(map[string]any); ok && tls["server_name"] == before {
				tls["server_name"] = after
			}
			if tr, ok := out["transport"].(map[string]any); ok {
				if tr["host"] == before {
					tr["host"] = after
				}
				if hdrs, ok := tr["headers"].(map[string]any); ok && hdrs["Host"] == before {
					hdrs["Host"] = after
				}
			}
			if peers, ok := out["peers"].([]any); ok {
				for _, item := range peers {
					if pm, ok := item.(map[string]any); ok && pm["address"] == before {
						pm["address"] = after
					}
				}
			}
		}
		if strings.HasPrefix(n.ShareURI, "vmess://") {
			rawPayload := strings.TrimPrefix(n.ShareURI, "vmess://")
			if decoded, decErr := base64.StdEncoding.DecodeString(rawPayload); decErr == nil {
				var obj map[string]any
				if json.Unmarshal(decoded, &obj) == nil {
					dirty := false
					for _, k := range []string{"add", "host", "sni"} {
						if obj[k] == before {
							obj[k] = after
							dirty = true
						}
					}
					if dirty {
						if encoded, encErr := json.Marshal(obj); encErr == nil {
							n.ShareURI = "vmess://" + base64.StdEncoding.EncodeToString(encoded)
						}
					}
				}
			}
		} else if u, e := url.Parse(n.ShareURI); e == nil && u.Hostname() == before {
			port := u.Port()
			u.Host = config.BracketHost(after)
			if port != "" {
				u.Host += ":" + port
			}
			q := u.Query()
			for _, k := range []string{"sni", "peer", "server_name", "host"} {
				if q.Get(k) == before {
					q.Set(k, after)
					u.RawQuery = q.Encode()
				}
			}
			n.ShareURI = u.String()
		}
	}
	cc := next.compileOptions()
	cc.Imported = st.ImportedNodes
	if err = s.savePeerStoreLocked(next); err != nil {
		return err
	}
	if m.Product != "clashgate" || imported {
		if err = s.reloadClusterLocked(st, cc, true); err != nil {
			if s.savePeerStoreLocked(old) != nil {
				return errRestore
			}
			return err
		}
	}
	s.sessions.MovePeerSessions(p.Origin, origin)
	for tok, v := range s.cluster.ssoTokens {
		if v.origin == p.Origin {
			v.origin = origin
			s.cluster.ssoTokens[tok] = v
		}
	}
	keep := map[string]bool{}
	for _, x := range next.Members {
		keep[x.Origin] = true
	}
	s.pruneInventoryCache(keep)
	if imported {
		s.refreshClientCopies(st)
	}
	return nil
}

// The acknowledgement is scoped to this link and our current URL. Missing
// acknowledgements survive restarts and are retried on the inventory timer.
func (s *Server) announceAddress(ctx context.Context, progress func(int, int)) (int, int) {
	s.cluster.Lock()
	members, err := s.peersLocked()
	s.cluster.Unlock()
	if err != nil || len(members) == 0 {
		return 0, 0
	}
	id, err := s.meshIdentity()
	if err != nil {
		return 0, len(members)
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	replies := make(chan peerRecord, len(members))
	total := 0
	for _, m := range members {
		if m.Instance == "" || m.Announced == id.URL {
			continue
		}
		total++
		go func(p peerRecord) {
			rep, e := s.meshHTTP(ctx, p.Origin, "status", meshFields(id, p))
			if e != nil || rep.Accepted != id.URL || rep.Instance != p.Instance {
				p.Instance = ""
			}
			replies <- p
		}(m)
	}
	if total == 0 {
		return 0, 0
	}
	if progress != nil {
		progress(0, total)
	}
	ack := map[string]peerRecord{}
	for range total {
		p := <-replies
		if p.Instance != "" {
			ack[p.Instance] = p
		}
		if progress != nil {
			progress(len(ack), total)
		}
	}
	if len(ack) > 0 {
		s.cluster.Lock()
		defer s.cluster.Unlock()
		store, e := s.readPeerStoreLocked()
		if e == nil {
			for i, p := range store.Members {
				if a, ok := ack[p.Instance]; ok && a.Outgoing == p.Outgoing && a.Origin == p.Origin {
					store.Members[i].Announced = id.URL
				}
			}
			_ = s.savePeerStoreLocked(store)
		}
	}
	return len(ack), total
}
