package config

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// ManualSource identifies the read-only originals. Empty paths mean a local upload.
type ManualSource struct {
	Cert string `json:"cert"`
	Key  string `json:"key"`
}

func (src ManualSource) External() bool { return src.Cert != "" || src.Key != "" }

type ManualPair struct {
	Source     ManualSource
	Chain, Key []byte
	Leaf       *x509.Certificate
	Staged     bool
}

func readPEM(name string) ([]byte, error) {
	const limit = 1 << 20
	if info, err := os.Stat(name); err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, errors.New("unreadable")
	}
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(b) > limit {
		return nil, errors.New("unreadable")
	}
	return b, nil
}

// ManualCandidate represents one valid certificate/key pair discovered in a directory.
type ManualCandidate struct {
	Source ManualSource `json:"source"`
	Labels []string     `json:"labels"`
}

func blockedManualDir(p Paths, resolved string, includeTmp bool) bool {
	blocked := []string{p.ACMEDir, filepath.Join(p.Root, "renewed"), "/proc", "/sys", "/dev"}
	if includeTmp {
		blocked = append(blocked, "/tmp", "/var/tmp")
	}
	for _, b := range blocked {
		if b == "" {
			continue
		}
		if rb, err := filepath.EvalSymlinks(b); err == nil {
			b = rb
		}
		if rel, e := filepath.Rel(b, resolved); e == nil && filepath.IsLocal(rel) {
			return true
		}
	}
	return false
}

// DiscoverManualPairs finds all valid, unexpired certificate/key pairs inside dir.
// When a directory holds multiple pairs (e.g. Caddy / nginx), callers can let the user pick by domain/IP.
func DiscoverManualPairs(p Paths, dir string) ([]ManualCandidate, error) {
	dir = strings.TrimSpace(dir)
	if !filepath.IsAbs(dir) || strings.Contains(dir, "..") {
		return nil, errors.New("manual_path")
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, errors.New("manual_read")
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.IsDir() {
		return nil, errors.New("manual_path")
	}
	if blockedManualDir(p, resolved, true) {
		return nil, errors.New("manual_path")
	}

	entries, err := os.ReadDir(resolved)
	if err != nil {
		return nil, errors.New("manual_read")
	}
	var certFiles, keyFiles []string
	var fileBytes = map[string][]byte{}
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(ent.Name()))
		if ext != ".pem" && ext != ".crt" && ext != ".cer" && ext != ".key" {
			continue
		}
		cand := filepath.Join(resolved, ent.Name())
		b, e := readPEM(cand)
		if e != nil {
			continue
		}
		if bytes.Contains(b, []byte("-----BEGIN CERTIFICATE-----")) && !strings.Contains(strings.ToLower(ent.Name()), "key") {
			certFiles = append(certFiles, cand)
			fileBytes[cand] = b
		}
		if bytes.Contains(b, []byte("PRIVATE KEY-----")) {
			keyFiles = append(keyFiles, cand)
			fileBytes[cand] = b
		}
	}
	if len(certFiles) == 0 || len(keyFiles) == 0 {
		return nil, errors.New("manual_read")
	}

	var out []ManualCandidate
	seenLabels := map[string]bool{}
	var lastErr error
	for _, cf := range certFiles {
		for _, kf := range keyFiles {
			pair, e := ParseManual(fileBytes[cf], fileBytes[kf])
			if e != nil {
				lastErr = e
				continue
			}
			var labels []string
			for _, d := range pair.Leaf.DNSNames {
				d = strings.ToLower(strings.TrimSpace(d))
				if d != "" && !slices.Contains(labels, d) {
					labels = append(labels, d)
				}
			}
			for _, ip := range pair.Leaf.IPAddresses {
				s := ip.String()
				if s != "" && !slices.Contains(labels, s) {
					labels = append(labels, s)
				}
			}
			if len(labels) == 0 {
				lastErr = errors.New("manual_target")
				continue
			}
			dedupKey := strings.Join(labels, "\x00")
			if seenLabels[dedupKey] {
				break
			}
			seenLabels[dedupKey] = true
			out = append(out, ManualCandidate{
				Source: ManualSource{Cert: cf, Key: kf},
				Labels: labels,
			})
			break
		}
	}
	if len(out) == 0 {
		if lastErr != nil {
			return nil, lastErr
		}
		return nil, errors.New("manual_read")
	}
	return out, nil
}

// ResolveManualDir finds a certificate chain and private key inside a single server directory.
func ResolveManualDir(p Paths, dir string) (ManualSource, error) {
	cands, err := DiscoverManualPairs(p, dir)
	if err != nil {
		return ManualSource{}, err
	}
	return cands[0].Source, nil
}

// Never change permissions or ownership of the source. Resolve symlinks anew on
// each check because certificate clients commonly rotate their targets.
func ReadManual(p Paths, src ManualSource, staged bool) (*ManualPair, error) {
	crt, key := p.ManualCertPath(), p.ManualKeyPath()
	if src.External() {
		for i, name := range []string{src.Cert, src.Key} {
			if !filepath.IsAbs(name) {
				return nil, errors.New("manual_path")
			}
			resolved, err := filepath.EvalSymlinks(name)
			if err != nil {
				return nil, errors.New("manual_read")
			}
			if blockedManualDir(p, resolved, false) {
				return nil, errors.New("manual_path")
			}
			if i == 0 {
				crt = resolved
			} else {
				key = resolved
			}
		}
	} else if staged {
		crt = filepath.Join(p.CertsNewDir, "fullchain.pem")
		key = filepath.Join(p.CertsNewDir, "privkey.pem")
	}
	chain, e1 := readPEM(crt)
	secret, e2 := readPEM(key)
	if e1 != nil || e2 != nil {
		return nil, errors.New("manual_read")
	}
	m, err := ParseManual(chain, secret)
	if err != nil {
		return nil, err
	}
	m.Source = src
	m.Staged = staged && !src.External()
	return m, nil
}

func ParseManual(chain, secret []byte) (*ManualPair, error) {
	// Only copy actual certificate and key blocks, never unrelated source data.
	var clean []byte
	for rest := chain; len(rest) > 0; {
		b, tail := pem.Decode(rest)
		if b == nil {
			break
		}
		rest = tail
		if b.Type == "CERTIFICATE" {
			clean = append(clean, pem.EncodeToMemory(b)...)
		}
	}
	var block *pem.Block
	for rest := secret; len(rest) > 0; {
		b, tail := pem.Decode(rest)
		if b == nil {
			break
		}
		rest = tail
		if strings.HasSuffix(b.Type, "PRIVATE KEY") {
			block = b
			break
		}
	}
	if block == nil {
		return nil, errors.New("manual_pair")
	}
	secret = pem.EncodeToMemory(block)
	pair, err := tls.X509KeyPair(clean, secret)
	if err != nil {
		return nil, errors.New("manual_pair")
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return nil, errors.New("manual_pair")
	}
	now := time.Now()
	if now.Before(leaf.NotBefore) || !now.Before(leaf.NotAfter) {
		return nil, errors.New("manual_validity")
	}
	return &ManualPair{Chain: clean, Key: secret, Leaf: leaf}, nil
}

func (m *ManualPair) Covers(host string) bool {
	return (IsIP(host) || IsValidDomain(host, false)) && m.Leaf.VerifyHostname(host) == nil
}

type ManualChoices struct {
	Host      string   `json:"host"`
	Hosts     []string `json:"hosts"`
	Wildcards []string `json:"wildcards"`
}

// A failed DNS lookup is not evidence that a name is a safe default.
func (m *ManualPair) Choices(ctx context.Context, current, serverIP string) (ManualChoices, error) {
	return m.choose(ctx, current, localAddresses(serverIP), net.DefaultResolver.LookupIPAddr)
}

func localAddresses(serverIP string) map[string]bool {
	local := map[string]bool{}
	if ip := net.ParseIP(serverIP); ip != nil {
		local[ip.String()] = true
	}
	if addrs, e := net.InterfaceAddrs(); e == nil {
		for _, a := range addrs {
			if ip, _, e := net.ParseCIDR(a.String()); e == nil && ip.IsGlobalUnicast() {
				local[ip.String()] = true
			}
		}
	}
	return local
}

func (m *ManualPair) ValidTarget(host, current, serverIP string) bool {
	if !m.Covers(host) {
		return false
	}
	ip := net.ParseIP(host)
	return ip == nil || host == current || localAddresses(serverIP)[ip.String()]
}

func (m *ManualPair) choose(ctx context.Context, current string, local map[string]bool, lookup func(context.Context, string) ([]net.IPAddr, error)) (ManualChoices, error) {
	var c ManualChoices
	for _, name := range m.Leaf.DNSNames {
		name = strings.ToLower(name)
		if strings.HasPrefix(name, "*.") && IsValidDomain(name, true) {
			if !slices.Contains(c.Wildcards, name) {
				c.Wildcards = append(c.Wildcards, name)
			}
		} else if m.Covers(name) && !slices.Contains(c.Hosts, name) {
			c.Hosts = append(c.Hosts, name)
		}
	}
	for _, ip := range m.Leaf.IPAddresses {
		if local[ip.String()] && !slices.Contains(c.Hosts, ip.String()) {
			c.Hosts = append(c.Hosts, ip.String())
		}
	}
	if current != "" && m.Covers(current) {
		c.Host = current
		if !slices.Contains(c.Hosts, current) {
			c.Hosts = append(c.Hosts, current)
		}
		return c, nil
	}
	if len(c.Hosts) == 0 && len(c.Wildcards) == 0 {
		return c, errors.New("manual_target")
	}
	if len(c.Hosts) == 1 && len(c.Wildcards) == 0 {
		c.Host = c.Hosts[0]
		return c, nil
	}
	if len(c.Hosts) > 0 && len(c.Hosts) <= 32 {
		ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		var matched []string
		for _, h := range c.Hosts {
			if local[h] {
				matched = append(matched, h)
				continue
			}
			ips, e := lookup(ctx, h)
			if e != nil {
				continue
			}
			for _, ip := range ips {
				if local[ip.IP.String()] {
					matched = append(matched, h)
					break
				}
			}
		}
		if len(matched) == 1 && ctx.Err() == nil {
			c.Host = matched[0]
		}
	}
	return c, nil
}

func (m *ManualPair) Unchanged(p Paths) bool {
	a, _ := os.ReadFile(p.ManualCertPath())
	b, _ := os.ReadFile(p.ManualKeyPath())
	return bytes.Equal(a, m.Chain) && bytes.Equal(b, m.Key)
}

func (m *ManualPair) Install(p Paths) error {
	if err := AtomicWrite(p.ManualKeyPath(), m.Key, 0640); err != nil {
		return err
	}
	return AtomicWrite(p.ManualCertPath(), m.Chain, 0640)
}
