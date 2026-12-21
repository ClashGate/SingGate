package panel

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
	"github.com/ClashGate/SingGate/internal/version"
)

const maxClusterMembers = 32

// Multiple manually paired links per installation. Invitations and return
// challenges live only in memory. Outgoing keys authorize peer calls; store
// only a digest of each peer's incoming key. Never expose this file to the UI.
type peerRecord struct {
	ShareInventory                 bool `json:"share_inventory,omitempty"`
	Origin, IncomingHash, Outgoing string
	Version                        string
	Last                           int64
}
type peerStore struct {
	Members []peerRecord `json:"members"`
}
type pendingPair struct {
	origin, action, digest string
	expires                time.Time
}
type clusterState struct {
	reading atomic.Bool
	sync.Mutex
	pending   *pendingPair
	transport http.RoundTripper // isolated fixture transport in tests
}

type memberView struct {
	Origin    string         `json:"origin"`
	Version   string         `json:"version,omitempty"`
	Last      int64          `json:"last,omitempty"`
	Status    string         `json:"status"`
	Sharing   bool           `json:"sharing"`
	Inventory string         `json:"inventory,omitempty"`
	Nodes     *[]nodeSummary `json:"nodes,omitempty"`
}

type pendingView struct {
	Origin  string `json:"origin"`
	Status  string `json:"status"`
	Expires int64  `json:"expires"`
}

type clusterView struct {
	Members []memberView `json:"members"`
	Pending *pendingView `json:"pending,omitempty"`
}

func makeMemberView(p peerRecord, status string) memberView {
	return memberView{
		Origin:  p.Origin,
		Version: p.Version,
		Last:    p.Last,
		Status:  status,
		Sharing: p.ShareInventory,
	}
}

func buildClusterView(members []peerRecord, pending *pendingPair, overrideOrigin string, override *memberView) clusterView {
	views := make([]memberView, 0, len(members))
	for _, m := range members {
		if override != nil && m.Origin == overrideOrigin {
			views = append(views, *override)
		} else {
			views = append(views, makeMemberView(m, "paired"))
		}
	}
	v := clusterView{Members: views}
	if pending != nil {
		v.Pending = &pendingView{
			Origin:  pending.origin,
			Status:  pending.action,
			Expires: pending.expires.Unix(),
		}
	}
	return v
}

func digestKey(k string) string { h := sha256.Sum256([]byte(k)); return hex.EncodeToString(h[:]) }
func validKey(k string) bool {
	if len(k) != 64 {
		return false
	}
	_, e := hex.DecodeString(k)
	return e == nil
}

func validPeerRecord(p peerRecord) bool {
	if !validKey(p.IncomingHash) || !validKey(p.Outgoing) {
		return false
	}
	origin, e := peerOrigin(p.Origin)
	return e == nil && origin == p.Origin
}

func findPeerIndex(members []peerRecord, origin string) int {
	for i, m := range members {
		if m.Origin == origin {
			return i
		}
	}
	return -1
}

func resolvePeerIndex(members []peerRecord, raw string) int {
	if raw == "" {
		if len(members) == 1 {
			return 0
		}
		return -1
	}
	origin, e := peerOrigin(raw)
	if e != nil {
		return -1
	}
	return findPeerIndex(members, origin)
}

func matchIncomingPeer(members []peerRecord, token string) int {
	digest := digestKey(token)
	matched := -1
	for i, m := range members {
		if config.ConstantTimeEqual(m.IncomingHash, digest) {
			matched = i
		}
	}
	return matched
}

var panelVersion = regexp.MustCompile(`^[0-9]{1,6}\.[0-9]{1,6}(\.[0-9]{1,6})?$`)

func (s *Server) peerPath() string { return filepath.Join(s.paths.Root, "cluster.json") }

// All disk operations and invitation transitions are serialized, never
// across network calls. Supports seamless read of legacy single-peer files.
func (s *Server) peersLocked() ([]peerRecord, error) {
	b, e := os.ReadFile(s.peerPath())
	if errors.Is(e, os.ErrNotExist) {
		return nil, nil
	}
	if e != nil {
		return nil, errPeer
	}
	var raw map[string]json.RawMessage
	if json.Unmarshal(b, &raw) != nil {
		return nil, errPeer
	}
	var members []peerRecord
	if _, hasMembers := raw["members"]; hasMembers {
		var store peerStore
		if json.Unmarshal(b, &store) != nil {
			return nil, errPeer
		}
		members = store.Members
	} else {
		var single peerRecord
		if json.Unmarshal(b, &single) != nil {
			return nil, errPeer
		}
		members = []peerRecord{single}
	}
	if len(members) > maxClusterMembers {
		return nil, errPeer
	}
	seen := make(map[string]bool, len(members))
	for _, p := range members {
		if !validPeerRecord(p) || seen[p.Origin] {
			return nil, errPeer
		}
		seen[p.Origin] = true
	}
	return members, nil
}

func (s *Server) savePeersLocked(members []peerRecord) error {
	if len(members) == 0 {
		if err := os.Remove(s.peerPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	b, _ := json.Marshal(peerStore{Members: members})
	return config.AtomicWrite(s.peerPath(), b, 0600)
}

func (c *clusterState) current() *pendingPair {
	if c.pending != nil && !time.Now().Before(c.pending.expires) {
		c.pending = nil
	}
	return c.pending
}

func (s *Server) clusterStatus() (clusterView, error) {
	c := &s.cluster
	c.Lock()
	defer c.Unlock()
	members, e := s.peersLocked()
	if e != nil {
		return clusterView{}, e
	}
	return buildClusterView(members, c.current(), "", nil), nil
}

func (s *Server) beginPair(raw, action, key string) (*pendingPair, error) {
	origin, e := peerOrigin(raw)
	if e != nil {
		return nil, errPeer
	}
	st, e := config.LoadState(s.paths)
	if e != nil {
		return nil, errPeer
	}
	own, e := peerOrigin(config.PanelBaseURL(st.Settings))
	if e != nil || own == origin {
		return nil, errPeer
	}
	c := &s.cluster
	c.Lock()
	defer c.Unlock()
	members, e := s.peersLocked()
	if e != nil || c.current() != nil || len(members) >= maxClusterMembers || findPeerIndex(members, origin) >= 0 {
		return nil, errPeer
	}
	c.pending = &pendingPair{origin, action, digestKey(key), time.Now().Add(5 * time.Minute)}
	return c.pending, nil
}

func (s *Server) cancelPair(q *pendingPair) {
	c := &s.cluster
	c.Lock()
	defer c.Unlock()
	if c.pending == q {
		c.pending = nil
	}
}

func (s *Server) join(ctx context.Context, origin, invite string) error {
	if !validKey(invite) {
		return errPeer
	}
	nonce := config.TokenHex(32)
	q, e := s.beginPair(origin, "confirm", nonce)
	if e != nil {
		return e
	}
	defer s.cancelPair(q)
	// Only the manually supplied HTTPS origin receives this one-use nonce.
	// It must call back on the origin preapproved by the inviter.
	_, e = s.callPeer(ctx, q.origin, "redeem", invite, nonce)
	if e != nil {
		return errPeer
	}
	c := &s.cluster
	c.Lock()
	members, e := s.peersLocked()
	c.Unlock()
	if e != nil || findPeerIndex(members, q.origin) < 0 {
		return errPeer
	}
	return nil
}

func (s *Server) pair(ctx context.Context, action, token, key string) (peerMessage, error) {
	var empty peerMessage
	if !validKey(key) {
		return empty, errPeer
	}
	c := &s.cluster
	c.Lock()
	q := c.current()
	if q == nil || q.action != action || !config.ConstantTimeEqual(q.digest, digestKey(token)) {
		c.Unlock()
		return empty, errPeer
	}
	// Consume before I/O. Concurrent requests cannot reuse the invitation.
	q.action = "pairing"
	c.Unlock()
	defer s.cancelPair(q)
	incoming := config.TokenHex(32)
	out := peerMessage{Key: incoming}
	if action == "redeem" {
		reply, e := s.callPeer(ctx, q.origin, "confirm", key, incoming)
		if e != nil || !validKey(reply.Key) {
			return empty, errPeer
		}
		key = reply.Key
		out = empty
	}
	c.Lock()
	defer c.Unlock()
	if c.current() != q {
		return empty, errPeer
	}
	members, e := s.peersLocked()
	if e != nil || len(members) >= maxClusterMembers || findPeerIndex(members, q.origin) >= 0 {
		return empty, errPeer
	}
	c.pending = nil
	members = append(members, peerRecord{
		ShareInventory: true,
		Origin:         q.origin,
		IncomingHash:   digestKey(incoming),
		Outgoing:       key,
	})
	return out, s.savePeersLocked(members)
}

func (s *Server) peerAction(ctx context.Context, action, token, key string) (peerMessage, error) {
	var empty peerMessage
	if !validKey(token) {
		return empty, errPeer
	}
	if action == "inventory" {
		return s.localInventory(token)
	}
	if action == "redeem" || action == "confirm" {
		return s.pair(ctx, action, token, key)
	}
	c := &s.cluster
	c.Lock()
	defer c.Unlock()
	members, e := s.peersLocked()
	if e != nil {
		return empty, errPeer
	}
	idx := matchIncomingPeer(members, token)
	if idx < 0 {
		return empty, errPeer
	}
	switch action {
	case "health":
		return peerMessage{Version: version.Version}, nil
	case "unlink":
		next := append(members[:idx:idx], members[idx+1:]...)
		return empty, s.savePeersLocked(next)
	}
	return empty, errPeer
}

func (s *Server) handlePeer(w http.ResponseWriter, r *http.Request) {
	msg, e := parsePeer(r.Body)
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if s.httpsMode && r.TLS != nil && ok && e == nil && r.URL.RawQuery == "" {
		reply, err := s.peerAction(r.Context(), r.PathValue("action"), token, msg.Key)
		if err == errIncompatible {
			s.writeJSON(w, r, 422, peerMessage{})
			return
		}
		if err == nil {
			s.writeJSON(w, r, 200, reply)
			return
		}
	}
	s.writeJSON(w, r, 403, peerMessage{})
}

func (s *Server) checkPeer(ctx context.Context, origin string) (clusterView, error) {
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
	result, e := s.callPeer(ctx, target.Origin, "health", target.Outgoing, "")
	c.Lock()
	defer c.Unlock()
	current, readErr := s.peersLocked()
	if readErr != nil {
		return clusterView{}, errPeer
	}
	curIdx := findPeerIndex(current, target.Origin)
	if curIdx < 0 || current[curIdx].Outgoing != target.Outgoing {
		return clusterView{}, errPeer
	}
	status := "unreachable"
	if e == nil && panelVersion.MatchString(result.Version) {
		current[curIdx].Version = result.Version
		current[curIdx].Last = time.Now().Unix()
		if e = s.savePeersLocked(current); e != nil {
			return clusterView{}, errPeer
		}
		status = "online"
	}
	mv := makeMemberView(current[curIdx], status)
	return buildClusterView(current, c.current(), target.Origin, &mv), nil
}

func (s *Server) detach(ctx context.Context, action, origin string) error {
	c := &s.cluster
	c.Lock()
	if action == "cancel" {
		c.pending = nil
		c.Unlock()
		return nil
	}
	members, e := s.peersLocked()
	idx := resolvePeerIndex(members, origin)
	if e != nil || idx < 0 {
		c.Unlock()
		return errPeer
	}
	target := members[idx]
	next := append(members[:idx:idx], members[idx+1:]...)
	e = s.savePeersLocked(next)
	c.Unlock()
	if e != nil {
		return errPeer
	}
	if action == "leave" {
		notify, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		_, _ = s.callPeer(notify, target.Origin, "unlink", target.Outgoing, "")
	}
	return nil
}

func (s *Server) handleCluster(w http.ResponseWriter, r *http.Request, _ string, _ config.Session) {
	fail := func() { s.writeJSON(w, r, 400, map[string]any{"ok": false, "code": CodePeerFailed}) }
	var req struct{ Action, Origin, Invitation string }
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
	d.DisallowUnknownFields()
	if !s.httpsMode || r.TLS == nil || d.Decode(&req) != nil || d.Decode(new(any)) != io.EOF {
		fail()
		return
	}
	var invite string
	var err error
	var view clusterView
	switch req.Action {
	case "status":
	case "invite":
		invite = config.TokenHex(32)
		_, err = s.beginPair(req.Origin, "redeem", invite)
	case "join":
		err = s.join(r.Context(), req.Origin, req.Invitation)
	case "grant-inventory", "revoke-inventory":
		err = s.setInventory(req.Origin, req.Action == "grant-inventory")
	case "inventory":
		view, err = s.readInventory(r.Context(), req.Origin)
	case "check":
		view, err = s.checkPeer(r.Context(), req.Origin)
	case "leave", "remove", "cancel":
		err = s.detach(r.Context(), req.Action, req.Origin)
	default:
		fail()
		return
	}
	if err == nil && req.Action != "check" && req.Action != "inventory" {
		view, err = s.clusterStatus()
	}
	if err != nil {
		fail()
		return
	}
	s.writeJSON(w, r, 200, map[string]any{"ok": true, "cluster": view, "invitation": invite})
}
