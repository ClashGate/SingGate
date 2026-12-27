package config

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// CertMagicSafeName mirrors certmagic's storage safe-filename convention.
func CertMagicSafeName(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = strings.ReplaceAll(s, "*", "wildcard_")
	s = strings.ReplaceAll(s, ":", "-")
	return s
}

type certCandidate struct {
	certPath string
	keyPath  string
	modTime  time.Time
	leaf     *x509.Certificate
}

func ManagedACME(s Settings) bool {
	return s.CertMode == CertModeIP || s.CertMode == CertModePort || s.CertMode == CertModeDNS
}

// Keep renewed pairs separate from the core account store and manual uploads.
func RenewedDir(p Paths, s Settings) string {
	return filepath.Join(p.Root, "renewed", fmt.Sprintf("%x", sha256.Sum256([]byte(acmeProviderURL(s)+"\x00"+string(s.CertMode)+"\x00"+strings.ToLower(acmeDomains(s)[0])))))
}

func renewalStart(start, end time.Time) time.Time { return end.Add(-end.Sub(start) / 3) }

func expectedCertIssuerDir(settings Settings) string {
	if settings.CertMode == CertModeCFOrigin {
		return "cloudflare-origin-ca-origin-ecc"
	}
	prov := acmeProviderURL(settings)
	switch prov {
	case "letsencrypt":
		return "acme-v02.api.letsencrypt.org-directory"
	case ACMEStagingURL:
		return "acme-staging-v02.api.letsencrypt.org-directory"
	default:
		u, err := url.Parse(prov)
		s := prov
		if err == nil && (u.Host != "" || u.Path != "") {
			s = u.Host + u.Path
		}
		s = strings.ToLower(strings.TrimSpace(s))
		s = strings.ReplaceAll(s, "*", "wildcard_")
		s = strings.NewReplacer("/", "-", ":", "-", "\\", "-").Replace(s)
		return strings.Trim(s, "-")
	}
}

// DiscoverCertFiles locates the active certificate and key paths for the current settings.
// In manual mode it uses certs/fullchain.pem & privkey.pem.
// In ACME/Origin CA modes it scopes strictly to the active issuer directory and selects
// the best matching pair covering BaseDomain(settings).
func DiscoverCertFiles(p Paths, settings Settings) (string, string, error) {
	return discoverCertFiles(p, settings, false)
}

// DiscoverValidCertFiles returns only an unexpired certificate/key pair for config pinning.
func DiscoverValidCertFiles(p Paths, settings Settings) (string, string, error) {
	return discoverCertFiles(p, settings, true)
}

func discoverCertFiles(p Paths, settings Settings, requireValid bool) (string, string, error) {
	if settings.CertMode == CertModeManual {
		certPath := p.ManualCertPath()
		keyPath := p.ManualKeyPath()
		if _, err := os.Stat(certPath); err != nil {
			return "", "", err
		}
		if _, err := os.Stat(keyPath); err != nil {
			return "", "", err
		}
		return certPath, keyPath, nil
	}

	target := strings.TrimSpace(settings.Domain)
	if target == "" {
		target = strings.TrimSpace(settings.ServerIP)
	}
	baseTarget := BaseDomain(settings)
	isWildcard := strings.HasPrefix(target, "*.")
	issuerDir := expectedCertIssuerDir(settings)
	safeNames := []string{CertMagicSafeName(target)}
	if baseSafe := CertMagicSafeName(baseTarget); baseSafe != safeNames[0] {
		safeNames = append(safeNames, baseSafe)
	}

	seen := map[string]bool{}
	var candidates []certCandidate
	now := time.Now()

	tryAdd := func(crtPath string) {
		if seen[crtPath] {
			return
		}
		seen[crtPath] = true
		keyPath := strings.TrimSuffix(crtPath, ".crt") + ".key"
		st, err := os.Stat(crtPath)
		if err != nil || st.IsDir() {
			return
		}
		if kst, err := os.Stat(keyPath); err != nil || kst.IsDir() {
			return
		}
		leaf, err := parseLeafCert(crtPath)
		if err != nil {
			return
		}
		if requireValid && !now.Before(leaf.NotAfter) {
			return
		}
		if !certMatchesTarget(leaf, target) {
			return
		}
		if settings.CertMode == CertModeCFOrigin && isWildcard && leaf.VerifyHostname("sub."+baseTarget) != nil {
			return
		}
		if _, err := tls.LoadX509KeyPair(crtPath, keyPath); err != nil {
			return
		}
		candidates = append(candidates, certCandidate{
			certPath: crtPath,
			keyPath:  keyPath,
			modTime:  st.ModTime(),
			leaf:     leaf,
		})
	}

	if settings.CertMode == CertModeCFOrigin {
		pattern := filepath.Join(p.ACMEDir, "certificates", issuerDir, "*", "*.crt")
		matches, _ := filepath.Glob(pattern)
		for _, m := range matches {
			tryAdd(m)
		}
	} else {
		// 1. Direct certmagic layout globs scoped to the active issuer directory.
		for _, sn := range safeNames {
			if sn == "" {
				continue
			}
			pattern := filepath.Join(p.ACMEDir, "certificates", issuerDir, sn, sn+".crt")
			matches, _ := filepath.Glob(pattern)
			for _, m := range matches {
				tryAdd(m)
			}
		}

		if ManagedACME(settings) && p.Root != "" {
			matches, _ := filepath.Glob(filepath.Join(RenewedDir(p, settings), "*.crt"))
			for _, m := range matches {
				tryAdd(m)
			}
		}
		// 2. Fallback scan across all cert dirs under the active issuer only.
		pattern := filepath.Join(p.ACMEDir, "certificates", issuerDir, "*", "*.crt")
		matches, _ := filepath.Glob(pattern)
		for _, m := range matches {
			tryAdd(m)
		}
	}

	if len(candidates) == 0 {
		return "", "", os.ErrNotExist
	}

	// Prefer wildcard+apex coverage for wildcard targets, then latest NotAfter, then newest mtime.
	sort.Slice(candidates, func(i, j int) bool {
		if isWildcard {
			iBoth := candidates[i].leaf.VerifyHostname(baseTarget) == nil && candidates[i].leaf.VerifyHostname("sub."+baseTarget) == nil
			jBoth := candidates[j].leaf.VerifyHostname(baseTarget) == nil && candidates[j].leaf.VerifyHostname("sub."+baseTarget) == nil
			if iBoth != jBoth {
				return iBoth
			}
		}
		if !candidates[i].leaf.NotAfter.Equal(candidates[j].leaf.NotAfter) {
			return candidates[i].leaf.NotAfter.After(candidates[j].leaf.NotAfter)
		}
		return candidates[i].modTime.After(candidates[j].modTime)
	})
	return candidates[0].certPath, candidates[0].keyPath, nil
}

func parseLeafCert(certPath string) (*x509.Certificate, error) {
	raw, err := os.ReadFile(certPath)
	if err != nil {
		return nil, err
	}
	for {
		block, rest := pem.Decode(raw)
		if block == nil {
			return nil, errors.New("no certificate PEM block found")
		}
		if block.Type == "CERTIFICATE" {
			return x509.ParseCertificate(block.Bytes)
		}
		raw = rest
	}
}

func certMatchesTarget(leaf *x509.Certificate, target string) bool {
	if leaf == nil {
		return false
	}
	t := strings.TrimSpace(target)
	if t == "" {
		return true
	}
	if strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") {
		t = t[1 : len(t)-1]
	}
	if ip := net.ParseIP(t); ip != nil {
		for _, cip := range leaf.IPAddresses {
			if cip.Equal(ip) {
				return true
			}
		}
		return false
	}
	if strings.HasPrefix(t, "*.") {
		base := strings.TrimPrefix(t, "*.")
		return leaf.VerifyHostname(base) == nil
	}
	return leaf.VerifyHostname(t) == nil
}

// ValidateCertPair checks that certPath and keyPath form a valid, unexpired pair matching target.
func ValidateCertPair(certPath, keyPath, target string) (*x509.Certificate, error) {
	leaf, err := parseLeafCert(certPath)
	if err != nil {
		return nil, fmt.Errorf("invalid certificate: %w", err)
	}
	now := time.Now()
	if now.Before(leaf.NotBefore.Add(-5 * time.Minute)) {
		return nil, fmt.Errorf("certificate not valid until %s", leaf.NotBefore.Format("2006-01-02 15:04"))
	}
	if now.After(leaf.NotAfter) {
		return nil, fmt.Errorf("certificate expired at %s", leaf.NotAfter.Format("2006-01-02 15:04"))
	}
	if target != "" && !certMatchesTarget(leaf, target) {
		return nil, fmt.Errorf("certificate does not cover %s", target)
	}
	if _, err := tls.LoadX509KeyPair(certPath, keyPath); err != nil {
		return nil, fmt.Errorf("certificate and private key do not match: %w", err)
	}
	return leaf, nil
}

// InspectCert returns structured certificate status for the panel and CLI.
func InspectCert(p Paths, settings Settings) CertInfo {
	target := BaseDomain(settings)
	isIP := IsIP(target) || settings.CertMode == CertModeIP
	warnDays := 14
	if isIP {
		warnDays = 2
	}
	info := CertInfo{
		IsIP:     isIP,
		WarnDays: warnDays,
		ACMEPort: settings.ValidationPort(),
	}

	certPath, keyPath, err := DiscoverCertFiles(p, settings)
	if err != nil {
		info.Error = err.Error()
		return info
	}
	info.Present = true
	info.CertPath = certPath
	info.KeyPath = keyPath

	leaf, err := parseLeafCert(certPath)
	if err != nil {
		info.Error = err.Error()
		return info
	}

	issuer := leaf.Issuer.CommonName
	if issuer == "" && len(leaf.Issuer.Organization) > 0 {
		issuer = leaf.Issuer.Organization[0]
	}
	subject := leaf.Subject.CommonName
	if subject == "" && len(leaf.DNSNames) > 0 {
		subject = leaf.DNSNames[0]
	}
	if subject == "" && len(leaf.IPAddresses) > 0 {
		subject = leaf.IPAddresses[0].String()
	}

	now := time.Now()
	rem := leaf.NotAfter.Sub(now)
	days := int(rem / (24 * time.Hour))
	hours := int(rem / time.Hour)
	if hours < 0 {
		hours = 0
	}

	info.Issuer = issuer
	info.Subject = subject
	info.NotAfter = leaf.NotAfter.Unix()
	if ManagedACME(settings) && leaf.NotAfter.After(leaf.NotBefore) {
		info.RenewAt = renewalStart(leaf.NotBefore, leaf.NotAfter).Unix()
		info.RenewalDue = now.Unix() >= info.RenewAt
	}
	info.Expires = leaf.NotAfter.Local().Format("2006-01-02 15:04")
	info.DaysLeft = &days
	info.HoursLeft = &hours
	info.Valid = now.Before(leaf.NotAfter) && now.After(leaf.NotBefore.Add(-5*time.Minute))
	return info
}

// CertReloader implements hot-reloading TLS GetCertificate with a 30-second cache so renewals
// obtained by sing-box apply to the panel without restarting singgate.service.
type CertReloader struct {
	paths    Paths
	settings func() Settings
	interval time.Duration

	mu        sync.RWMutex
	cached    *tls.Certificate
	certPath  string
	keyPath   string
	certMtime time.Time
	keyMtime  time.Time
	checkedAt time.Time
}

// NewCertReloader creates a hot-reloading TLS certificate provider.
func NewCertReloader(p Paths, settingsFn func() Settings) *CertReloader {
	return &CertReloader{
		paths:    p,
		settings: settingsFn,
		interval: 30 * time.Second,
	}
}

// GetCertificate satisfies tls.Config.GetCertificate.
func (r *CertReloader) GetCertificate(_ *tls.ClientHelloInfo) (*tls.Certificate, error) {
	now := time.Now()
	r.mu.RLock()
	if r.cached != nil && now.Sub(r.checkedAt) < r.interval {
		cert := r.cached
		r.mu.RUnlock()
		return cert, nil
	}
	r.mu.RUnlock()

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cached != nil && time.Since(r.checkedAt) < r.interval {
		return r.cached, nil
	}

	certPath, keyPath, err := DiscoverCertFiles(r.paths, r.settings())
	if err != nil {
		if r.cached != nil {
			r.checkedAt = time.Now().Add(-r.interval + time.Second)
			return r.cached, nil
		}
		return nil, fmt.Errorf("no HTTPS certificate found: %w", err)
	}

	cst, err1 := os.Stat(certPath)
	kst, err2 := os.Stat(keyPath)
	if err1 == nil && err2 == nil && r.cached != nil &&
		certPath == r.certPath && keyPath == r.keyPath &&
		cst.ModTime().Equal(r.certMtime) && kst.ModTime().Equal(r.keyMtime) {
		r.checkedAt = time.Now()
		return r.cached, nil
	}

	pair, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		if r.cached != nil {
			r.checkedAt = time.Now().Add(-r.interval + time.Second)
			return r.cached, nil
		}
		return nil, err
	}
	r.cached = &pair
	r.certPath = certPath
	r.keyPath = keyPath
	if err1 == nil {
		r.certMtime = cst.ModTime()
	}
	if err2 == nil {
		r.keyMtime = kst.ModTime()
	}
	r.checkedAt = time.Now()
	return r.cached, nil
}

// Invalidate forces the next TLS handshake to reload from disk while keeping the cached cert as fallback.
func (r *CertReloader) Invalidate() {
	r.mu.Lock()
	r.checkedAt = time.Time{}
	r.certPath = ""
	r.keyPath = ""
	r.certMtime = time.Time{}
	r.keyMtime = time.Time{}
	r.mu.Unlock()
}

var (
	domainLabelRe = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
	cfTokenRe     = regexp.MustCompile(`^[A-Za-z0-9._-]{20,256}$`)
	wsPathRe      = regexp.MustCompile(`^/[A-Za-z0-9._~/%-]{0,127}$`)
)

// NormalizeHost strips scheme, trailing path, brackets around IPv6, and whitespace.
func NormalizeHost(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "https://") {
		s = s[len("https://"):]
	} else if strings.HasPrefix(lower, "http://") {
		s = s[len("http://"):]
	}
	if idx := strings.IndexByte(s, '/'); idx >= 0 {
		s = s[:idx]
	}
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "[") {
		if h, _, err := net.SplitHostPort(s); err == nil {
			s = h
		} else if strings.HasSuffix(s, "]") {
			s = s[1 : len(s)-1]
		}
	} else if strings.Count(s, ":") == 1 {
		// Strip :port for IPv4 or hostnames (not bare IPv6 which has multiple colons).
		if h, _, err := net.SplitHostPort(s); err == nil {
			s = h
		}
	}
	return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(s), "."))
}

// IsValidDomain checks whether s is a valid FQDN (optionally with a leading "*." wildcard).
func IsValidDomain(s string, allowWildcard bool) bool {
	if s == "" || len(s) > 253 || IsIP(s) {
		return false
	}
	d := strings.ToLower(strings.TrimSpace(s))
	if strings.HasPrefix(d, "*.") {
		if !allowWildcard {
			return false
		}
		d = strings.TrimPrefix(d, "*.")
	}
	if strings.Contains(d, "*") {
		return false
	}
	parts := strings.Split(d, ".")
	if len(parts) < 2 {
		return false
	}
	for _, p := range parts {
		if !domainLabelRe.MatchString(p) {
			return false
		}
	}
	// Last label (TLD) must be at least 2 letters and not purely numeric.
	tld := parts[len(parts)-1]
	if len(tld) < 2 {
		return false
	}
	allDigits := true
	for _, r := range tld {
		if r < '0' || r > '9' {
			allDigits = false
			break
		}
	}
	return !allDigits
}

// NormalizeWSPath ensures a leading slash and checks safe WebSocket path characters.
func NormalizeWSPath(raw string) (string, bool) {
	p := strings.TrimSpace(raw)
	if p == "" {
		return "", false
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	if !wsPathRe.MatchString(p) || strings.Contains(p, "..") {
		return "", false
	}
	return p, true
}

// ValidateCFTokenFormat performs a syntactic check on a Cloudflare API Token or Origin CA Key.
func ValidateCFTokenFormat(token string) bool {
	return cfTokenRe.MatchString(strings.TrimSpace(token))
}

// CheckCloudflareToken verifies the Cloudflare API Token and confirms it can see the target domain's zone.
// Returns (errorCode, detail) where errorCode == "" means valid.
func CheckCloudflareToken(ctx context.Context, token, domain string) (string, string) {
	tok := strings.TrimSpace(token)
	if !ValidateCFTokenFormat(tok) {
		return "cert_cf_token_invalid", ""
	}
	base := strings.TrimPrefix(NormalizeHost(domain), "*.")
	if base == "" || IsIP(base) {
		return "cert_ip_no_dns", ""
	}
	if strings.HasPrefix(tok, "v1.0-") {
		// Cloudflare Origin CA User Service Keys authenticate directly against
		// the Origin CA endpoint rather than the Bearer /zones API.
		return "", ""
	}

	labels := strings.Split(base, ".")
	if len(labels) < 2 {
		return "cert_domain_invalid", ""
	}
	client := &http.Client{Timeout: 12 * time.Second}

	for i := 0; i <= len(labels)-2; i++ {
		cand := strings.Join(labels[i:], ".")
		apiURL := "https://api.cloudflare.com/client/v4/zones?name=" + url.QueryEscape(cand) + "&per_page=1"
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
		if err != nil {
			return "cert_cf_api_unreachable", err.Error()
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Accept", "application/json")

		resp, err := client.Do(req)
		if err != nil {
			return "cert_cf_api_unreachable", err.Error()
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		_ = resp.Body.Close()

		var parsed struct {
			Success bool `json:"success"`
			Errors  []struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			} `json:"errors"`
			Result []struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"result"`
		}
		_ = json.Unmarshal(raw, &parsed)

		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			msg := ""
			if len(parsed.Errors) > 0 {
				msg = parsed.Errors[0].Message
			}
			return "cert_cf_token_bad", msg
		}
		if !parsed.Success {
			msg := ""
			if len(parsed.Errors) > 0 {
				msg = parsed.Errors[0].Message
			}
			return "cert_cf_token_bad", msg
		}
		if len(parsed.Result) > 0 {
			return "", ""
		}
	}
	return "cert_cf_zone_missing", base
}

// CheckDNSPointsHere checks whether domain's DNS A/AAAA records include this server's public IP.
func CheckDNSPointsHere(domain string, settings Settings) ([]string, bool) {
	base := strings.TrimPrefix(NormalizeHost(domain), "*.")
	if base == "" {
		return nil, false
	}
	ips, err := net.LookupIP(base)
	if err != nil || len(ips) == 0 {
		return nil, false
	}

	localIPs := map[string]bool{}
	if ip := net.ParseIP(strings.TrimSpace(settings.ServerIP)); ip != nil {
		localIPs[ip.String()] = true
	}
	hi := GetHostInfo(settings)
	if hi.IPv4 != "" {
		localIPs[hi.IPv4] = true
	}
	if hi.IPv6 != "" {
		localIPs[hi.IPv6] = true
	}

	resolved := make([]string, 0, len(ips))
	matched := false
	for _, ip := range ips {
		s := ip.String()
		resolved = append(resolved, s)
		if localIPs[s] {
			matched = true
		}
	}
	return resolved, matched
}

// AutoDiscoverManualCert promotes any single PEM cert/key file in dir to fullchain.pem / privkey.pem,
// copying only CERTIFICATE blocks into fullchain.pem and the first PRIVATE KEY block into privkey.pem.
func AutoDiscoverManualCert(dir string) {
	crtPath := filepath.Join(dir, "fullchain.pem")
	keyPath := filepath.Join(dir, "privkey.pem")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	if _, err := os.Stat(crtPath); err != nil {
		for _, e := range entries {
			if e.IsDir() || e.Name() == "privkey.pem" || strings.HasSuffix(e.Name(), ".key") {
				continue
			}
			fp := filepath.Join(dir, e.Name())
			raw, err := os.ReadFile(fp)
			if err != nil || !strings.Contains(string(raw), "BEGIN CERTIFICATE") {
				continue
			}
			var clean []byte
			for rest := raw; len(rest) > 0; {
				b, tail := pem.Decode(rest)
				if b == nil {
					break
				}
				rest = tail
				if b.Type == "CERTIFICATE" {
					clean = append(clean, pem.EncodeToMemory(b)...)
				}
			}
			if len(clean) > 0 {
				_ = AtomicWrite(crtPath, clean, 0o640)
				break
			}
		}
	}
	if _, err := os.Stat(keyPath); err != nil {
		for _, e := range entries {
			if e.IsDir() || e.Name() == "fullchain.pem" {
				continue
			}
			fp := filepath.Join(dir, e.Name())
			raw, err := os.ReadFile(fp)
			if err != nil || !strings.Contains(string(raw), "PRIVATE KEY") {
				continue
			}
			var keyBlock *pem.Block
			for rest := raw; len(rest) > 0; {
				b, tail := pem.Decode(rest)
				if b == nil {
					break
				}
				rest = tail
				if strings.HasSuffix(b.Type, "PRIVATE KEY") {
					keyBlock = b
					break
				}
			}
			if keyBlock != nil {
				_ = AtomicWrite(keyPath, pem.EncodeToMemory(keyBlock), 0o640)
				break
			}
		}
	}
}

// LoadCertFailure reads cert-failed.json if present.
func LoadCertFailure(p Paths) *CertFailure {
	data, err := os.ReadFile(p.CertFailedJSON)
	if err != nil {
		return nil
	}
	var cf CertFailure
	if err := json.Unmarshal(data, &cf); err != nil || cf.Code == "" {
		return nil
	}
	return &cf
}

// SaveCertFailure persists a certificate issuance/switch failure (incrementing consecutive failure count).
func SaveCertFailure(p Paths, mode CertMode, code, detail string) {
	fails := 1
	if prev := LoadCertFailure(p); prev != nil {
		fails = prev.Fails + 1
	}
	if len(detail) > 600 {
		detail = detail[len(detail)-600:]
	}
	cf := CertFailure{
		At:     time.Now().Unix(),
		Mode:   mode,
		Fails:  fails,
		Code:   code,
		Detail: strings.TrimSpace(detail),
	}
	raw, err := json.MarshalIndent(cf, "", "  ")
	if err != nil {
		return
	}
	_ = AtomicWrite(p.CertFailedJSON, append(raw, '\n'), 0o600)
}

// ClearCertFailure deletes cert-failed.json.
func ClearCertFailure(p Paths) {
	_ = os.Remove(p.CertFailedJSON)
}

func coreServiceState() (active, subState string, restarts int) {
	restarts = -1
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, _ := exec.CommandContext(ctx, "systemctl", "is-active", CoreService).CombinedOutput()
	active = strings.TrimSpace(string(out))
	showOut, err := exec.CommandContext(ctx, "systemctl", "show", CoreService, "-p", "SubState", "-p", "NRestarts", "--value").CombinedOutput()
	if err == nil {
		lines := strings.Split(strings.TrimSpace(string(showOut)), "\n")
		if len(lines) >= 1 {
			subState = strings.TrimSpace(lines[0])
		}
		if len(lines) >= 2 {
			if n, convErr := strconv.Atoi(strings.TrimSpace(lines[1])); convErr == nil {
				restarts = n
			}
		}
	}
	return active, subState, restarts
}

// WaitForACMECert blocks until sing-box has a valid certificate matching settings, or fails/times out.
func WaitForACMECert(p Paths, settings Settings, timeout time.Duration) (CertInfo, string, error) {
	deadline := time.Now().Add(timeout)
	initRestarts := -1
	if runtime.GOOS == "linux" {
		_, _, initRestarts = coreServiceState()
	}
	for {
		act := "active"
		if runtime.GOOS == "linux" {
			var subState string
			var curRestarts int
			act, subState, curRestarts = coreServiceState()
			if act == "failed" || act == "inactive" || subState == "auto-restart" || (initRestarts >= 0 && curRestarts > initRestarts) {
				jctx, jcancel := context.WithTimeout(context.Background(), 5*time.Second)
				jlog, _ := exec.CommandContext(jctx, "journalctl", "-u", CoreService, "-n", "25", "--no-pager").CombinedOutput()
				jcancel()
				return InspectCert(p, settings), strings.TrimSpace(string(jlog)), errors.New("sing-box exited before certificate was issued")
			}
		}
		info := InspectCert(p, settings)
		if info.Present && info.Valid && act == "active" {
			return info, "", nil
		}
		if time.Now().After(deadline) {
			var jlog []byte
			if runtime.GOOS == "linux" {
				jctx, jcancel := context.WithTimeout(context.Background(), 5*time.Second)
				jlog, _ = exec.CommandContext(jctx, "journalctl", "-u", CoreService, "-n", "25", "--no-pager").CombinedOutput()
				jcancel()
			}
			return info, strings.TrimSpace(string(jlog)), fmt.Errorf("timed out waiting for certificate (%ds)", int(timeout.Seconds()))
		}
		time.Sleep(1500 * time.Millisecond)
	}
}

// ClassifyCertFailure maps raw ACME / sing-box log snippets to a user-friendly structured error code.
func ClassifyCertFailure(logOut string, mode CertMode) string {
	low := strings.ToLower(logOut)
	switch {
	case strings.Contains(low, "ratelimit") || strings.Contains(low, "too many certificates") || strings.Contains(low, "rate limit"):
		return "cert_rate_limited"
	case strings.Contains(low, "cloudflare") && (strings.Contains(low, "403") || strings.Contains(low, "401") || strings.Contains(low, "unauthorized") || strings.Contains(low, "invalid")):
		return "cert_cf_token_bad"
	case strings.Contains(low, "address already in use") && (strings.Contains(low, ":80") || strings.Contains(low, ":443")):
		return "cert_port80_busy"
	case strings.Contains(low, "connection refused") || strings.Contains(low, "timeout during connect") || strings.Contains(low, "port 80"):
		return "cert_port80_unreachable"
	case strings.Contains(low, "nxdomain") || strings.Contains(low, "no such host") || strings.Contains(low, "dns problem"):
		return "cert_dns_mismatch"
	default:
		if mode == CertModeDNS {
			return "cert_dns_issue_failed"
		}
		return "cert_issue_failed"
	}
}
