package panel

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
	"github.com/ClashGate/SingGate/internal/update"
	"github.com/ClashGate/SingGate/internal/version"
)

const (
	maxClusterMembers = 32
	ssoTokenTTL       = 30 * time.Second
)

// Multiple manually paired links per installation. Invitations, return
// challenges, and one-time SSO tokens live only in memory.
type peerRecord struct {
	StableTag                      string `json:"stable_tag,omitempty"`
	Announced                      string `json:"announced,omitempty"`
	Instance                       string `json:"instance,omitempty"`
	Product                        string `json:"product,omitempty"`
	NodeName                       string `json:"node_name,omitempty"`
	Since                          int64  `json:"since,omitempty"`
	LocalRelay                     string `json:"local_relay,omitempty"`
	ShareInventory                 bool   `json:"share_inventory,omitempty"`
	LegacyLimited                  bool   `json:"legacy_limited,omitempty"`
	Origin, IncomingHash, Outgoing string
	Version                        string
	Last                           int64
	Offline                        bool          `json:"offline,omitempty"`
	Relay                          *clusterRelay `json:"relay,omitempty"`
}
type peerStore struct {
	Removed map[string]int64       `json:"removed,omitempty"`
	Inbound *config.ClusterInbound `json:"inbound,omitempty"`
	Members []peerRecord           `json:"members"`
}
type pendingPair struct {
	origin, action, digest string
	expires                time.Time
}
type ssoEntry struct {
	origin  string
	expires time.Time
}
type clusterState struct {
	reading atomic.Bool
	sync.Mutex
	pending   *pendingPair
	ssoTokens map[string]ssoEntry
	transport http.RoundTripper // isolated fixture transport in tests
}

type memberView struct {
	Product   string         `json:"product,omitempty"`
	NodeName  string         `json:"node_name,omitempty"`
	Origin    string         `json:"origin"`
	Version   string         `json:"version,omitempty"`
	Last      int64          `json:"last,omitempty"`
	Status    string         `json:"status"`
	Sharing   bool           `json:"sharing"`
	RelayTag  string         `json:"relay_tag,omitempty"`
	Inventory string         `json:"inventory,omitempty"`
	Nodes     *[]nodeSummary `json:"nodes,omitempty"`
}

type pendingView struct {
	Origin  string `json:"origin"`
	Status  string `json:"status"`
	Expires int64  `json:"expires"`
}

type clusterView struct {
	PendingMesh int                `json:"pending_mesh,omitempty"`
	Members     []memberView       `json:"members"`
	Pending     *pendingView       `json:"pending,omitempty"`
	Imported    []importedNodeView `json:"imported,omitempty"`
}

func (v clusterView) inventoryFailures() map[string]any {
	failed := 0
	for _, member := range v.Members {
		if member.Inventory != "ok" {
			failed++
		}
	}
	if failed == 0 {
		return nil
	}
	return map[string]any{"failed": failed, "total": len(v.Members)}
}

func makeMemberView(p peerRecord, status string) memberView {
	mv := memberView{
		Origin:   p.Origin,
		Product:  p.Product,
		NodeName: p.NodeName,
		Version:  p.Version,
		Last:     p.Last,
		Status:   status,
		Sharing:  p.ShareInventory,
	}
	if p.Relay.valid() {
		mv.RelayTag = p.relayTag()
	}
	return mv
}

func buildClusterView(members []peerRecord, pending *pendingPair, imported []importedNodeView, overrideOrigin string, override *memberView) clusterView {
	views := make([]memberView, 0, len(members))
	for _, m := range members {
		if override != nil && m.Origin == overrideOrigin {
			views = append(views, *override)
		} else {
			status := "online"
			if m.Offline {
				status = "unreachable"
			}
			views = append(views, makeMemberView(m, status))
		}
	}
	v := clusterView{Members: views, Imported: imported}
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
	if !validKey(p.IncomingHash) || p.Instance == "" && !validKey(p.Outgoing) || p.Instance != "" && (!meshID(p.Instance) || !meshSecret(p.Outgoing) || !meshSecret(p.LocalRelay) || p.Product != "singgate" && p.Product != "clashgate") {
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
		if m.Product != "clashgate" && config.ConstantTimeEqual(m.IncomingHash, digest) {
			matched = i
		}
	}
	return matched
}

func matchScopedPeer(members []peerRecord, scope, token string) int {
	matched := -1
	for i, m := range members {
		if !m.LegacyLimited && m.Product != "clashgate" && config.ConstantTimeEqual(token, peerScopedToken(scope, m.IncomingHash, digestKey(m.Outgoing))) {
			matched = i
		}
	}
	return matched
}

var panelVersion = regexp.MustCompile(`^[0-9]{1,6}\.[0-9]{1,6}(\.[0-9]{1,6})?$`)

func (s *Server) peerPath() string { return filepath.Join(s.paths.Root, "cluster.json") }

// All disk operations and invitation transitions are serialized, never across network calls.
func (s *Server) peersLocked() ([]peerRecord, error) {
	store, err := s.readPeerStoreLocked()
	return store.Members, err
}

func (s *Server) savePeersLocked(members []peerRecord) error {
	store, err := s.readPeerStoreLocked()
	if err != nil {
		return err
	}
	store.Members = members
	return s.savePeerStoreLocked(store)
}

func (c *clusterState) current() *pendingPair {
	if c.pending != nil && !time.Now().Before(c.pending.expires) {
		c.pending = nil
	}
	return c.pending
}

func (c *clusterState) purgeSSOLocked(origin string) {
	now := time.Now()
	for k, e := range c.ssoTokens {
		if !now.Before(e.expires) || (origin != "" && e.origin == origin) {
			delete(c.ssoTokens, k)
		}
	}
}

func (s *Server) clusterStatus() (clusterView, error) {
	c := &s.cluster
	c.Lock()
	members, e := s.peersLocked()
	pending := c.current()
	c.Unlock()
	if e != nil {
		return clusterView{}, e
	}
	return buildClusterView(members, pending, s.importedViews(), "", nil), nil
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

func (s *Server) issueLocalSSO(token string) (peerMessage, error) {
	c := &s.cluster
	c.Lock()
	defer c.Unlock()
	members, e := s.peersLocked()
	if e != nil {
		return peerMessage{}, errPeer
	}
	idx := matchScopedPeer(members, "sso", token)
	if idx < 0 {
		return peerMessage{}, errPeer
	}
	if c.ssoTokens == nil {
		c.ssoTokens = map[string]ssoEntry{}
	}
	c.purgeSSOLocked("")
	oneTime := config.TokenHex(32)
	c.ssoTokens[oneTime] = ssoEntry{origin: members[idx].Origin, expires: time.Now().Add(ssoTokenTTL)}
	return peerMessage{Token: oneTime, Version: version.Version}, nil
}

func (s *Server) triggerLocalUpgrade(token string) (peerMessage, error) {
	c := &s.cluster
	c.Lock()
	members, e := s.peersLocked()
	c.Unlock()
	if e != nil || matchScopedPeer(members, "upgrade", token) < 0 {
		return peerMessage{}, errPeer
	}
	if update.UpgradeRunning(s.paths, time.Now()) {
		return peerMessage{Version: version.Version}, nil
	}
	if err := s.startUpgrade(""); err != nil {
		return peerMessage{}, errPeer
	}
	return peerMessage{Version: version.Version}, nil
}

func (s *Server) peerAction(ctx context.Context, action, token, key string) (peerMessage, error) {
	return s.peerActionMsg(ctx, action, token, peerMessage{Key: key})
}

func (s *Server) peerActionMsg(ctx context.Context, action, token string, msg peerMessage) (peerMessage, error) {
	var empty peerMessage
	if !validKey(token) {
		return empty, errPeer
	}
	switch action {
	case "inventory":
		return s.localInventory(token)
	case "sso":
		return s.issueLocalSSO(token)
	case "upgrade":
		return s.triggerLocalUpgrade(token)
	case "relay":
		return s.serveLocalRelay(token)
	case "redeem", "confirm":
		return s.pair(ctx, action, token, msg.Key)
	}
	c := &s.cluster
	c.Lock()
	members, e := s.peersLocked()
	if e != nil {
		c.Unlock()
		return empty, errPeer
	}
	idx := matchIncomingPeer(members, token)
	if idx < 0 {
		c.Unlock()
		return empty, errPeer
	}
	switch action {
	case "health":
		c.Unlock()
		return peerMessage{Version: version.Version}, nil
	case "unlink":
		if members[idx].Instance != "" {
			c.Unlock()
			return empty, errPeer
		}
		target := members[idx]
		c.Unlock()
		return empty, s.commitMesh(nil, nil, []peerRecord{target}, false)
	}
	c.Unlock()
	return empty, errPeer
}

func (s *Server) handlePeer(w http.ResponseWriter, r *http.Request) {
	action := r.PathValue("action")
	limit := int64(1024)
	if action == "sync-config" {
		limit = 1024 * 1024
	}
	msg, e := parsePeerLimit(r.Body, limit)
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if s.httpsMode && r.TLS != nil && ok && e == nil && r.URL.RawQuery == "" {
		var reply peerMessage
		var err error
		if action == "sync-config" {
			reply, err = s.applyIncomingSync(token, msg.Sync, config.LoginBucket(r.RemoteAddr))
			if err == errMeshPassword {
				s.writeJSON(w, r, 401, peerMessage{})
				return
			}
		} else {
			reply, err = s.peerActionMsg(r.Context(), action, token, msg)
		}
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

// GET /cluster-login?token=<one-time>: exchanges a peer-issued SSO token for a browser session.
func (s *Server) handleClusterLogin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	tok := r.URL.Query().Get("token")
	if !s.httpsMode || r.TLS == nil || !validKey(tok) {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}
	existingToken, existing, signedIn := s.currentSession(nil, r)
	c := &s.cluster
	c.Lock()
	c.purgeSSOLocked("")
	entry, ok := c.ssoTokens[tok]
	delete(c.ssoTokens, tok)
	members, e := s.peersLocked()
	stillPaired := ok && e == nil && findPeerIndex(members, entry.origin) >= 0
	defer c.Unlock()
	if !stillPaired {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}
	// Redeem the ticket once, but never replace a password login with peer scope.
	if signedIn && existing.PeerOrigin == "" {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	if signedIn {
		s.sessions.Delete(existingToken)
	}
	sessTok, _ := s.sessions.CreatePeerSession(entry.origin)
	http.SetCookie(w, s.sessionCookie(sessTok, int(config.SessionTTL.Seconds())))
	http.Redirect(w, r, "/", http.StatusFound)
}

func (s *Server) openPeerSSO(ctx context.Context, origin string) (string, error) {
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
		return "", errPeer
	}
	if target.Instance != "" {
		id, err := s.meshIdentity()
		if err != nil {
			return "", err
		}
		rep, err := s.meshHTTP(ctx, target.Origin, "sso", meshFields(id, target))
		if err != nil || !meshSecret(rep.Token) {
			return "", errPeer
		}
		return target.Origin + "/cluster-login?token=" + rep.Token, nil
	}
	tok := ssoToken(digestKey(target.Outgoing), target.IncomingHash)
	reply, err := s.callPeer(ctx, target.Origin, "sso", tok, "")
	if err != nil || !validKey(reply.Token) {
		return "", errPeer
	}
	return target.Origin + "/cluster-login?token=" + reply.Token, nil
}

func (s *Server) upgradePeer(ctx context.Context, origin string) error {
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
		return errPeer
	}
	if target.Product == "clashgate" {
		id, err := s.meshIdentity()
		if err != nil {
			return err
		}
		_, err = s.meshHTTP(ctx, target.Origin, "upgrade", meshFields(id, target))
		return err
	}
	tok := upgradeToken(digestKey(target.Outgoing), target.IncomingHash)
	_, err := s.callPeer(ctx, target.Origin, "upgrade", tok, "")
	return err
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
	var result peerMessage
	remoteNodeName := ""
	if target.Instance != "" {
		id, err := s.meshIdentity()
		if err != nil {
			return clusterView{}, err
		}
		answer, err := s.meshHTTP(ctx, target.Origin, "status", meshFields(id, target))
		e = err
		result.Version = answer.Version
		remoteNodeName = answer.NodeName
		if remoteNodeName == "" {
			remoteNodeName = answer.Name
		}
	} else {
		result, e = s.callPeer(ctx, target.Origin, "health", target.Outgoing, "")
	}
	c.Lock()
	current, readErr := s.peersLocked()
	if readErr != nil {
		c.Unlock()
		return clusterView{}, errPeer
	}
	curIdx := findPeerIndex(current, target.Origin)
	if curIdx < 0 || current[curIdx].Outgoing != target.Outgoing {
		c.Unlock()
		return clusterView{}, errPeer
	}
	status := "unreachable"
	if e == nil && panelVersion.MatchString(result.Version) {
		current[curIdx].Version = result.Version
		current[curIdx].Last = time.Now().Unix()
		current[curIdx].Offline = false
		if name, err := config.ValidateClusterNodeName(remoteNodeName); err == nil {
			current[curIdx].NodeName = name
		}
		if e = s.savePeersLocked(current); e != nil {
			c.Unlock()
			return clusterView{}, errPeer
		}
		status = "online"
	} else if !current[curIdx].Offline {
		current[curIdx].Offline = true
		_ = s.savePeersLocked(current)
	}
	mv := makeMemberView(current[curIdx], status)
	pending := c.current()
	c.Unlock()
	return buildClusterView(current, pending, s.importedViews(), target.Origin, &mv), nil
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
	if target.Instance != "" {
		c.Unlock()
		return errPeer // mesh links must go through commitMesh
	}
	c.Unlock()
	if err := s.commitMesh(nil, nil, []peerRecord{target}, false); err != nil {
		return err
	}
	if action == "leave" {
		notify, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		_, _ = s.callPeer(notify, target.Origin, "unlink", target.Outgoing, "")
	}
	return nil
}

// addPanel completes the same mesh and inventory setup for manual and SSH installs.
func (s *Server) addPanel(ctx context.Context, origin, password string) (int, error) {
	if _, err := s.meshPair(ctx, origin, password, "", ""); err != nil {
		return 0, err
	}
	syncCtx, cancel := context.WithTimeout(ctx, 50*time.Second)
	defer cancel()
	pending := s.meshSync(syncCtx)
	go func() {
		warmCtx, warmCancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer warmCancel()
		_, _ = s.readAllInventory(warmCtx)
	}()
	return pending, nil
}

func (s *Server) handleCluster(w http.ResponseWriter, r *http.Request, _ string, sess config.Session) {
	fail := func() { s.writeJSON(w, r, 400, map[string]any{"ok": false, "code": CodePeerFailed}) }
	var req struct {
		Action     string `json:"action"`
		Origin     string `json:"origin"`
		Invitation string `json:"invitation"`
		Password   string `json:"password"`
		NodeName   string `json:"node_name"`
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768))
	d.DisallowUnknownFields()
	if !s.httpsMode || r.TLS == nil || d.Decode(&req) != nil || d.Decode(new(any)) != io.EOF {
		fail()
		return
	}
	var invite, openURL string
	var err error
	var view clusterView
	pendingMesh := 0
	var changes []string
	switch req.Action {
	case "add":
		if req.Password == "" || len(req.Password) > 2048 {
			fail()
			return
		}
		pendingMesh, err = s.addPanel(r.Context(), req.Origin, req.Password)
	case "mesh-sync":
		ctx, cancel := context.WithTimeout(r.Context(), 50*time.Second)
		defer cancel()
		pendingMesh = s.meshSync(ctx)
		go func() {
			warmCtx, warmCancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer warmCancel()
			_, _ = s.readAllInventory(warmCtx)
		}()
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
	case "all-inventory":
		view, err = s.readAllInventory(r.Context())
	case "import-node":
		err = s.importMemberNode(r.Context(), req.Origin, req.NodeName)
	case "unimport-node":
		err = s.unimportMemberNode(req.Origin, req.NodeName)
	case "open":
		openURL, err = s.openPeerSSO(r.Context(), req.Origin)
	case "upgrade":
		err = s.upgradePeer(r.Context(), req.Origin)
	case "sync-relay":
		view, err = s.syncPeerRelay(r.Context(), req.Origin)
	case "sync-config":
		changes, err = s.syncConfigToPeer(r.Context(), req.Origin, req.Password)
	case "check":
		view, err = s.checkPeer(r.Context(), req.Origin)
	case "leave-all", "leave", "remove":
		pendingMesh, err = s.disconnectMesh(r.Context(), req.Action, req.Origin)
	case "cancel":
		err = s.detach(r.Context(), req.Action, req.Origin)
	default:
		fail()
		return
	}
	if err == nil && req.Action != "check" && req.Action != "inventory" && req.Action != "all-inventory" && req.Action != "sync-relay" {
		view, err = s.clusterStatus()
	}
	if err != nil {
		var validation *config.ValidationError
		if (req.Action == "import-node" || req.Action == "unimport-node") && errors.As(err, &validation) &&
			(validation.Code == CodeDuplicateNodeName || validation.Code == CodeCertTaskRunning || validation.Code == CodeImportClientInvalid) {
			params := validation.Params
			if validation.Code == CodeImportClientInvalid {
				params = map[string]any{"name": req.NodeName}
			}
			s.writeJSON(w, r, 400, map[string]any{"ok": false, "code": validation.Code, "params": params})
			return
		}
		code := CodePeerFailed
		if errors.Is(err, errMeshPassword) {
			code = CodeInvalidCredentials
		}
		if errors.Is(err, errMeshAlready) {
			code = CodeMeshAlready
		}
		if errors.Is(err, errMeshVersion) {
			code = CodeMeshVersion
		}
		s.writeJSON(w, r, 400, map[string]any{"ok": false, "code": code})
		return
	}
	view.PendingMesh = pendingMesh
	resp := map[string]any{"ok": true, "cluster": view, "invitation": invite}
	switch req.Action {
	case "all-inventory", "import-node", "unimport-node", "remove", "leave", "leave-all":
		state := s.buildClientState(sess.CSRF)
		if req.Action == "all-inventory" {
			state.ClusterInventory = panelInventory(view.Members)
			if params := view.inventoryFailures(); params != nil {
				resp["code"] = CodeInventoryPartial
				resp["params"] = params
			}
		}
		resp["state"] = state
	}
	if len(changes) > 0 {
		resp["port_changes"] = changes
	}
	if openURL != "" {
		resp["url"] = openURL
	}
	s.writeJSON(w, r, 200, resp)
}
