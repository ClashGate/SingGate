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

// One installation, one link. Invitations and return challenges live only
// in memory. The outbound key is needed for health requests. Store only a
// digest of the opposite direction's key. Never expose this record to the UI.
type peerRecord struct {
	ShareInventory                 bool `json:"share_inventory,omitempty"`
	Origin, IncomingHash, Outgoing string
	Version                        string
	Last                           int64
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

func peerView(p *peerRecord, status string) clusterView {
	return clusterView{Origin: p.Origin, Version: p.Version, Last: p.Last, Status: status, Sharing: p.ShareInventory}
}

type clusterView struct {
	Sharing   bool           `json:"sharing"`
	Inventory string         `json:"inventory,omitempty"`
	Nodes     *[]nodeSummary `json:"nodes,omitempty"`
	Origin    string         `json:"origin,omitempty"`
	Version   string         `json:"version,omitempty"`
	Last      int64          `json:"last,omitempty"`
	Status    string         `json:"status"`
	Expires   int64          `json:"expires,omitempty"`
}

func digestKey(k string) string { h := sha256.Sum256([]byte(k)); return hex.EncodeToString(h[:]) }
func validKey(k string) bool {
	if len(k) != 64 {
		return false
	}
	_, e := hex.DecodeString(k)
	return e == nil
}

var panelVersion = regexp.MustCompile(`^[0-9]{1,6}\.[0-9]{1,6}(\.[0-9]{1,6})?$`)

func (s *Server) peerPath() string { return filepath.Join(s.paths.Root, "cluster.json") }

// All disk operations and invitation transitions are serialized, never
// across network calls. Deleting the record revokes authorization locally.
func (s *Server) peerLocked() (*peerRecord, error) {
	b, e := os.ReadFile(s.peerPath())
	if errors.Is(e, os.ErrNotExist) {
		return nil, nil
	}
	var p peerRecord
	if e != nil || json.Unmarshal(b, &p) != nil || !validKey(p.IncomingHash) || !validKey(p.Outgoing) {
		return nil, errPeer
	}
	if origin, e := peerOrigin(p.Origin); e != nil || origin != p.Origin {
		return nil, errPeer
	}
	return &p, nil
}
func (s *Server) savePeerLocked(p peerRecord) error {
	b, _ := json.Marshal(p)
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
	p, e := s.peerLocked()
	if e != nil {
		return clusterView{}, e
	}
	if p != nil {
		return peerView(p, "paired"), nil
	}
	if pending := c.current(); pending != nil {
		return clusterView{Origin: pending.origin, Expires: pending.expires.Unix(), Status: pending.action}, nil
	}
	return clusterView{Status: "empty"}, nil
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
	p, e := s.peerLocked()
	if e != nil || p != nil || c.current() != nil {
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
	v, e := s.clusterStatus()
	if e != nil || v.Status != "paired" || v.Origin != q.origin {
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
	c.pending = nil
	return out, s.savePeerLocked(peerRecord{ShareInventory: true, Origin: q.origin, IncomingHash: digestKey(incoming), Outgoing: key})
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
	p, e := s.peerLocked()
	if e != nil || p == nil || !config.ConstantTimeEqual(p.IncomingHash, digestKey(token)) {
		return empty, errPeer
	}
	switch action {
	case "health":
		return peerMessage{Version: version.Version}, nil
	case "unlink":
		return empty, os.Remove(s.peerPath())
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

func (s *Server) checkPeer(ctx context.Context) (clusterView, error) {
	c := &s.cluster
	c.Lock()
	p, e := s.peerLocked()
	c.Unlock()
	if e != nil || p == nil {
		return clusterView{}, errPeer
	}
	result, e := s.callPeer(ctx, p.Origin, "health", p.Outgoing, "")
	c.Lock()
	defer c.Unlock()
	current, readErr := s.peerLocked()
	if readErr != nil || current == nil || current.Outgoing != p.Outgoing {
		return clusterView{}, errPeer
	}
	status := "unreachable"
	if e == nil && panelVersion.MatchString(result.Version) {
		current.Version = result.Version
		current.Last = time.Now().Unix()
		if e = s.savePeerLocked(*current); e != nil {
			return clusterView{}, errPeer
		}
		status = "online"
	}
	return peerView(current, status), nil
}

func (s *Server) detach(ctx context.Context, action string) error {
	c := &s.cluster
	c.Lock()
	if action == "cancel" {
		c.pending = nil
		c.Unlock()
		return nil
	}
	p, e := s.peerLocked()
	if e != nil || p == nil {
		c.Unlock()
		return errPeer
	}
	e = os.Remove(s.peerPath())
	c.Unlock()
	if e != nil {
		return errPeer
	}
	if action == "leave" {
		notify, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		_, _ = s.callPeer(notify, p.Origin, "unlink", p.Outgoing, "")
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
		view, err = s.checkPeer(r.Context())
	case "leave", "remove", "cancel":
		err = s.detach(r.Context(), req.Action)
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
