package config

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	PBKDF2Iter           = 600000
	PBKDF2SaltLen        = 16
	PBKDF2KeyLen         = 32
	SessionTTL           = 14 * 24 * time.Hour
	SessionRefreshWindow = 24 * time.Hour
	LoginWindow          = 10 * time.Minute
	LoginMaxFailsPerIP   = 5
	LoginMaxFailsTotal   = 50
	MaxTrustedBuckets    = 256
)

// HashPassword hashes pw with PBKDF2-HMAC-SHA256 (600,000 iterations, 16-byte random salt).
// Format: pbkdf2_sha256$<iter>$<b64 salt>$<b64 dk>
func HashPassword(pw string) (string, error) {
	salt := make([]byte, PBKDF2SaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	dk, err := pbkdf2.Key(sha256.New, pw, salt, PBKDF2Iter, PBKDF2KeyLen)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("pbkdf2_sha256$%d$%s$%s",
		PBKDF2Iter,
		base64.StdEncoding.EncodeToString(salt),
		base64.StdEncoding.EncodeToString(dk),
	), nil
}

// VerifyPassword verifies pw against a stored pbkdf2_sha256 hash in constant time.
func VerifyPassword(pw, stored string) bool {
	parts := strings.Split(stored, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2_sha256" {
		return false
	}
	iter, err := strconv.Atoi(parts[1])
	if err != nil || iter < 1000 {
		return false
	}
	salt, err := base64.StdEncoding.DecodeString(parts[2])
	if err != nil || len(salt) == 0 {
		return false
	}
	expected, err := base64.StdEncoding.DecodeString(parts[3])
	if err != nil || len(expected) == 0 {
		return false
	}
	actual, err := pbkdf2.Key(sha256.New, pw, salt, iter, len(expected))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(actual, expected) == 1
}

// ConstantTimeEqual compares two strings in constant time.
func ConstantTimeEqual(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// LoginBucket maps an IPv4 address to itself, or an IPv6 address to its /64 network prefix.
func LoginBucket(remoteAddr string) string {
	host := strings.TrimSpace(remoteAddr)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.TrimPrefix(host, "[")
	host = strings.TrimSuffix(host, "]")
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	addr = addr.Unmap()
	if addr.Is6() {
		prefix, err := addr.Prefix(64)
		if err == nil {
			return prefix.Masked().String()
		}
	}
	return addr.String()
}

// SessionStore manages signed-in sessions and login rate limiting with a dedicated mutex.
type SessionStore struct {
	mu       sync.Mutex
	path     string
	sessions map[string]Session
	fails    map[string][]time.Time
	trusted  map[string]time.Time
}

// NewSessionStore loads existing non-expired sessions from sessions.json.
func NewSessionStore(sessionsPath string) *SessionStore {
	s := &SessionStore{
		path:     sessionsPath,
		sessions: map[string]Session{},
		fails:    map[string][]time.Time{},
		trusted:  map[string]time.Time{},
	}
	s.loadLocked()
	return s
}

func (s *SessionStore) loadLocked() {
	raw, err := os.ReadFile(s.path)
	if err != nil {
		return
	}
	var disk map[string]Session
	if err := json.Unmarshal(raw, &disk); err != nil {
		return
	}
	now := time.Now().Unix()
	for tok, item := range disk {
		if tok != "" && item.CSRF != "" && item.Exp > now {
			s.sessions[tok] = item
		}
	}
}

func (s *SessionStore) saveLocked() {
	now := time.Now().Unix()
	clean := make(map[string]Session, len(s.sessions))
	for tok, item := range s.sessions {
		if tok != "" && item.CSRF != "" && item.Exp > now {
			clean[tok] = item
		}
	}
	s.sessions = clean
	raw, err := json.MarshalIndent(clean, "", "  ")
	if err != nil {
		return
	}
	raw = append(raw, '\n')
	_ = AtomicWrite(s.path, raw, 0o600)
}

// CheckRateLimit returns true if bucket is currently blocked by per-IP or global login limits.
func (s *SessionStore) CheckRateLimit(bucket string, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneFailsLocked(now)
	if len(s.fails[bucket]) >= LoginMaxFailsPerIP {
		return true
	}
	total := 0
	for _, list := range s.fails {
		total += len(list)
	}
	if total >= LoginMaxFailsTotal {
		if t, ok := s.trusted[bucket]; !ok || now.Sub(t) >= SessionTTL {
			return true
		}
	}
	return false
}

// RecordLoginFailure logs a failed login attempt for bucket.
func (s *SessionStore) RecordLoginFailure(bucket string, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneFailsLocked(now)
	s.fails[bucket] = append(s.fails[bucket], now)
}

// RecordLoginSuccess clears failure history for bucket, marks it trusted, and creates a new session.
func (s *SessionStore) RecordLoginSuccess(bucket string, now time.Time) (string, Session) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.fails, bucket)
	for k, t := range s.trusted {
		if now.Sub(t) >= SessionTTL {
			delete(s.trusted, k)
		}
	}
	if len(s.trusted) < MaxTrustedBuckets || !s.trusted[bucket].IsZero() {
		s.trusted[bucket] = now
	}
	tok := TokenURLSafe(32)
	sess := Session{
		CSRF: TokenURLSafe(24),
		Exp:  now.Add(SessionTTL).Unix(),
	}
	s.sessions[tok] = sess
	s.saveLocked()
	return tok, sess
}

func (s *SessionStore) pruneFailsLocked(now time.Time) {
	cutoff := now.Add(-LoginWindow)
	for k, list := range s.fails {
		kept := list[:0]
		for _, ts := range list {
			if ts.After(cutoff) {
				kept = append(kept, ts)
			}
		}
		if len(kept) == 0 {
			delete(s.fails, k)
		} else {
			s.fails[k] = kept
		}
	}
}

// Get validates a session token and slides its expiration if older than 24 hours.
// Returns (session, refreshed, ok).
func (s *SessionStore) Get(tok string, now time.Time) (Session, bool, bool) {
	if tok == "" {
		return Session{}, false, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[tok]
	if !ok || sess.Exp <= now.Unix() {
		if ok {
			delete(s.sessions, tok)
			s.saveLocked()
		}
		return Session{}, false, false
	}
	refreshed := false
	if time.Until(time.Unix(sess.Exp, 0)) < SessionTTL-SessionRefreshWindow {
		sess.Exp = now.Add(SessionTTL).Unix()
		s.sessions[tok] = sess
		s.saveLocked()
		refreshed = true
	}
	return sess, refreshed, true
}

// Delete removes one session token (logout).
func (s *SessionStore) Delete(tok string) {
	if tok == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.sessions[tok]; ok {
		delete(s.sessions, tok)
		s.saveLocked()
	}
}

// RevokeOthers invalidates every session except keepTok (after password change).
func (s *SessionStore) RevokeOthers(keepTok string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	changed := false
	for tok := range s.sessions {
		if tok != keepTok {
			delete(s.sessions, tok)
			changed = true
		}
	}
	if changed {
		s.saveLocked()
	}
}

// CreatePeerSession creates a browser session tagged with the issuing cluster peer origin.
func (s *SessionStore) CreatePeerSession(peerOrigin string) (string, Session) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tok := TokenHex(32)
	sess := Session{
		CSRF:       TokenHex(24),
		Exp:        time.Now().Add(SessionTTL).Unix(),
		PeerOrigin: peerOrigin,
	}
	s.sessions[tok] = sess
	s.saveLocked()
	return tok, sess
}

// RevokePeerSessions immediately invalidates all SSO sessions issued for peerOrigin.
func (s *SessionStore) RevokePeerSessions(peerOrigin string) {
	if peerOrigin == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	changed := false
	for tok, sess := range s.sessions {
		if sess.PeerOrigin == peerOrigin {
			delete(s.sessions, tok)
			changed = true
		}
	}
	if changed {
		s.saveLocked()
	}
}

// RevokeAll invalidates every active session (e.g. CLI reset-password).
func (s *SessionStore) RevokeAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions = map[string]Session{}
	s.saveLocked()
}

// MovePeerSessions preserves existing sign-ins and keeps revocation tied to the new origin.
func (s *SessionStore) MovePeerSessions(old, next string) {
	if old == "" || old == next {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	changed := false
	for tok, sess := range s.sessions {
		if sess.PeerOrigin == old {
			sess.PeerOrigin = next
			s.sessions[tok] = sess
			changed = true
		}
	}
	if changed {
		s.saveLocked()
	}
}
