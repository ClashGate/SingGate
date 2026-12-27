package config

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func selfSignedECPEM(t *testing.T, dns string, notBefore, notAfter time.Time) ([]byte, []byte) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: dns},
		DNSNames:     []string{dns},
		NotBefore:    notBefore,
		NotAfter:     notAfter,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatal(err)
	}
	kder, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	crt := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	key := append(
		pem.EncodeToMemory(&pem.Block{Type: "EC PARAMETERS", Bytes: []byte{0x06, 0x08, 0x2a, 0x86, 0x48, 0xce, 0x3d, 0x03, 0x01, 0x07}}),
		pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kder})...,
	)
	return crt, key
}

func TestNormalizeHostUppercaseAndIPv6Port(t *testing.T) {
	if got := NormalizeHost("HTTPS://Example.COM:8443/path"); got != "example.com" {
		t.Fatalf("got %q", got)
	}
	if got := NormalizeHost("HTTP://[2001:DB8::1]:8443/foo"); got != "2001:db8::1" {
		t.Fatalf("got %q", got)
	}
}

func TestParseManualSkipsECParameters(t *testing.T) {
	now := time.Now()
	crt, key := selfSignedECPEM(t, "vpn.example.com", now.Add(-time.Hour), now.Add(24*time.Hour))
	m, err := ParseManual(crt, key)
	if err != nil {
		t.Fatalf("ParseManual failed: %v", err)
	}
	if !m.Covers("vpn.example.com") {
		t.Fatal("expected cert to cover vpn.example.com")
	}
}

func TestACMEPinningEndpointsAndExpiredCert(t *testing.T) {
	p := NewPaths(t.TempDir())
	settings := Settings{CertMode: CertModePort, Domain: "vpn.example.com", ServerIP: "203.0.113.10"}
	dir := filepath.Join(p.ACMEDir, "certificates", "acme-v02.api.letsencrypt.org-directory", "vpn.example.com")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	crtPath := filepath.Join(dir, "vpn.example.com.crt")
	keyPath := filepath.Join(dir, "vpn.example.com.key")

	// Expired cert must NOT be pinned.
	expCrt, expKey := selfSignedECPEM(t, "vpn.example.com", time.Now().Add(-48*time.Hour), time.Now().Add(-time.Hour))
	_ = os.WriteFile(crtPath, expCrt, 0o600)
	_ = os.WriteFile(keyPath, expKey, 0o600)
	inb, err := BuildInbound(AddInboundInput{Kind: "sstp", Name: "sstp1", Port: "24443"}, State{Settings: settings}, func(int, []string) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	raw, err := CompileRoutedServer(p, settings, []Inbound{inb}, nil, Routing{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"certificate_providers"`) {
		t.Fatal("expired cert should not delete certificate_providers")
	}

	// Valid cert must pin compiledEndpoints (sstp-server) and delete certificate_providers.
	valCrt, valKey := selfSignedECPEM(t, "vpn.example.com", time.Now().Add(-time.Hour), time.Now().Add(48*time.Hour))
	_ = os.WriteFile(crtPath, valCrt, 0o600)
	_ = os.WriteFile(keyPath, valKey, 0o600)
	raw, err = CompileRoutedServer(p, settings, []Inbound{inb}, nil, Routing{})
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if _, has := doc["certificate_providers"]; has {
		t.Fatal("valid cert should pin and delete certificate_providers")
	}
	eps := doc["endpoints"].([]any)
	tlsObj := eps[0].(map[string]any)["tls"].(map[string]any)
	if _, has := tlsObj["certificate_provider"]; has {
		t.Fatal("endpoint tls still references deleted certificate_provider")
	}
	if tlsObj["certificate_path"] != crtPath {
		t.Fatalf("unexpected endpoint cert path: %v", tlsObj["certificate_path"])
	}

	// ForceACME must keep certificate_providers for explicit probe.
	raw, err = CompileRoutedServer(p, settings, []Inbound{inb}, nil, Routing{}, ClusterCompile{ForceACME: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"certificate_providers"`) {
		t.Fatal("ForceACME should retain certificate_providers")
	}
}

func TestCustomMaskingEndpointsAndRemoteRuleSet(t *testing.T) {
	p := NewPaths(t.TempDir())
	settings := Settings{
		CertMode: CertModeManual,
		CFToken:  "cf-origin-secret",
		Tailscale: TailscaleSettings{
			Enabled: true,
			AuthKey: "tskey-secret",
		},
	}
	inb := Inbound{ID: "cf1", Kind: ProtoCloudflared, Name: "cf", Port: 0, TunnelToken: "tunnel-secret"}
	src := []Source{{
		Name: "warp",
		ID:   "w1",
		Nodes: []Exit{{
			Type: "masque-client",
			Tag:  "warp-ep",
		}},
	}}
	policy := DefaultServerRouting("")
	base, err := CompileRoutedServer(p, settings, []Inbound{inb}, src, policy)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := EditorDocument(base)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"tunnel-secret", "tskey-secret"} {
		if strings.Contains(string(doc), secret) {
			t.Fatalf("EditorDocument leaked secret %q", secret)
		}
	}
	// Editing log level and routing final to endpoint tag must succeed on fresh DefaultServerRouting.
	edited := strings.Replace(string(doc), `"level": "warn"`, `"level": "error"`, 1)
	edited = strings.Replace(edited, `"final": "🚀 Proxy selection"`, `"final": "warp-ep"`, 1)
	cand, err := CustomCandidate(base, []byte(edited))
	if err != nil {
		t.Fatalf("CustomCandidate rejected valid DefaultServerRouting + endpoint edit: %v", err)
	}
	if !strings.Contains(string(cand), `"final": "warp-ep"`) || !strings.Contains(string(cand), `"default_http_client": "singgate-rule-set"`) {
		t.Fatal("CustomCandidate lost expected route fields")
	}
}

func TestBackupRestoreAllowsPrivilegedPortAndExistingCloudflared(t *testing.T) {
	p := NewPaths(t.TempDir())
	st := State{
		Settings: Settings{CertMode: CertModeManual, Domain: "vpn.example.com"},
		Live:     []Inbound{{ID: "cf1", Kind: ProtoCloudflared, Name: "cf-node", Port: 0, TunnelToken: "tok"}},
	}
	st.Inbounds = CloneInbounds(st.Live)
	b := Backup{
		Format:  backupFormat,
		Version: "0.48",
		Managed: &defaultBackup{
			Nodes: []NodeSpec{
				{Name: "cf-node", Kind: ProtoCloudflared, Port: 0},
				{Name: "https-node", Kind: ProtoNaive, Port: 844},
			},
			Server: Routing{},
		},
	}
	plan, err := b.Plan(p, st, func(int, []string) bool { return true })
	if err != nil {
		t.Fatalf("expected privileged port 844 + existing cloudflared restore to succeed, got %v", err)
	}
	if len(plan.Added) != 1 || plan.Added[0].Port != 844 {
		t.Fatalf("unexpected added nodes: %#v", plan.Added)
	}
}

func TestParseVMessLinkHTTPUpgradeAndNilFields(t *testing.T) {
	payload, _ := json.Marshal(map[string]any{
		"add":  "cdn.example.com",
		"port": 443,
		"id":   "11111111-2222-4333-8444-555555555555",
		"net":  "httpupgrade",
		"host": "edge.example.com",
		"path": "/up",
		"tls":  "tls",
	})
	ex, err := parseVMessLink("vmess://" + base64.StdEncoding.EncodeToString(payload))
	if err != nil {
		t.Fatalf("parseVMessLink failed: %v", err)
	}
	rawExit, err := json.Marshal(ex)
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]any
	if err := json.Unmarshal(rawExit, &obj); err != nil {
		t.Fatal(err)
	}
	tr := obj["transport"].(map[string]any)
	if tr["host"] != "edge.example.com" {
		t.Fatalf("expected top-level transport.host, got %#v", tr)
	}
	if _, has := tr["headers"]; has {
		t.Fatalf("httpupgrade should not put host in headers: %#v", tr)
	}
}

func selfSignedECMultiSAN(t *testing.T, dns []string, notBefore, notAfter time.Time) ([]byte, []byte) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(notAfter.UnixNano()),
		Subject:      pkix.Name{CommonName: dns[0]},
		DNSNames:     dns,
		NotBefore:    notBefore,
		NotAfter:     notAfter,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatal(err)
	}
	kder, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kder})
}

func TestCertIssuerIsolationAndWildcardOriginCA(t *testing.T) {
	p := NewPaths(t.TempDir())
	now := time.Now()
	// 15-year Cloudflare Origin CA wildcard+apex cert
	origDir := filepath.Join(p.ACMEDir, "certificates", "cloudflare-origin-ca-origin-ecc", "wildcard_.example.comexample.com")
	_ = os.MkdirAll(origDir, 0o755)
	oc, ok := selfSignedECMultiSAN(t, []string{"*.example.com", "example.com"}, now.Add(-time.Hour), now.Add(15*365*24*time.Hour))
	_ = os.WriteFile(filepath.Join(origDir, "wildcard_.example.comexample.com.crt"), oc, 0o600)
	_ = os.WriteFile(filepath.Join(origDir, "wildcard_.example.comexample.com.key"), ok, 0o600)

	// 90-day Let's Encrypt cert
	leDir := filepath.Join(p.ACMEDir, "certificates", "acme-v02.api.letsencrypt.org-directory", "example.com")
	_ = os.MkdirAll(leDir, 0o755)
	lc, lk := selfSignedECMultiSAN(t, []string{"example.com"}, now.Add(-time.Hour), now.Add(90*24*time.Hour))
	_ = os.WriteFile(filepath.Join(leDir, "example.com.crt"), lc, 0o600)
	_ = os.WriteFile(filepath.Join(leDir, "example.com.key"), lk, 0o600)

	// Switching to port mode must pick LE cert, never 15y Origin CA.
	gotCrt, _, err := DiscoverCertFiles(p, Settings{CertMode: CertModePort, Domain: "example.com"})
	if err != nil || !strings.Contains(gotCrt, "acme-v02.api.letsencrypt.org-directory") {
		t.Fatalf("port mode selected wrong issuer: %q err=%v", gotCrt, err)
	}
	// Wildcard cf-origin mode must discover the combined NamesKey cert even when LE exists.
	gotCrt, _, err = DiscoverCertFiles(p, Settings{CertMode: CertModeCFOrigin, Domain: "*.example.com"})
	if err != nil || !strings.Contains(gotCrt, "cloudflare-origin-ca-origin-ecc") {
		t.Fatalf("cf-origin wildcard missed Origin CA cert: %q err=%v", gotCrt, err)
	}
	// Wildcard certMatchesTarget must reject wildcard-only cert that lacks apex coverage.
	wcOnly, wcKey := selfSignedECMultiSAN(t, []string{"*.example.com"}, now.Add(-time.Hour), now.Add(90*24*time.Hour))
	_ = os.WriteFile(filepath.Join(leDir, "wc.crt"), wcOnly, 0o600)
	_ = os.WriteFile(filepath.Join(leDir, "wc.key"), wcKey, 0o600)
	leaf, err := parseLeafCert(filepath.Join(leDir, "wc.crt"))
	if err != nil {
		t.Fatal(err)
	}
	if certMatchesTarget(leaf, "*.example.com") {
		t.Fatal("wildcard-only cert without apex SAN must not satisfy *.example.com")
	}
}

func TestStagingIPShortlivedProfileAndResolveListenAddr(t *testing.T) {
	p := NewPaths(t.TempDir())
	prov := ACMEProvider(p, Settings{CertMode: CertModeIP, TLSEnv: TLSStaging, Domain: "203.0.113.10"})
	if prov["profile"] != "shortlived" {
		t.Fatalf("staging IP ACME provider missing shortlived profile: %#v", prov)
	}
	addr := ResolveListenAddr(Settings{ListenAddr: "0.0.0.0", Domain: "2001:db8::1", ServerIP: "2001:db8::1"})
	if SupportsIPv6Bind() && addr != "::" {
		t.Fatalf("expected persisted 0.0.0.0 to upgrade to :: for IPv6 target, got %q", addr)
	}
}

func TestManagedDefaultAllowsExpiredACMEPin(t *testing.T) {
	p := NewPaths(t.TempDir())
	settings := Settings{CertMode: CertModePort, Domain: "vpn.example.com", ServerIP: "203.0.113.10"}
	dir := filepath.Join(p.ACMEDir, "certificates", "acme-v02.api.letsencrypt.org-directory", "vpn.example.com")
	_ = os.MkdirAll(dir, 0o755)
	crt, key := selfSignedECPEM(t, "vpn.example.com", time.Now().Add(-time.Hour), time.Now().Add(48*time.Hour))
	_ = os.WriteFile(filepath.Join(dir, "vpn.example.com.crt"), crt, 0o600)
	_ = os.WriteFile(filepath.Join(dir, "vpn.example.com.key"), key, 0o600)
	inb, err := BuildInbound(AddInboundInput{Kind: "hysteria2", Name: "hy1", Port: "24444"}, State{Settings: settings}, func(int, []string) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	st := State{Settings: settings, Live: []Inbound{inb}, LiveRouting: DefaultServerRouting("")}
	pinned, err := CompileRoutedServer(p, st.Settings, st.Live, nil, st.LiveRouting)
	if err != nil {
		t.Fatal(err)
	}
	// Expire the cert on disk while keeping the pinned DefaultConfig snapshot.
	expCrt, expKey := selfSignedECPEM(t, "vpn.example.com", time.Now().Add(-48*time.Hour), time.Now().Add(-time.Hour))
	_ = os.WriteFile(filepath.Join(dir, "vpn.example.com.crt"), expCrt, 0o600)
	_ = os.WriteFile(filepath.Join(dir, "vpn.example.com.key"), expKey, 0o600)
	if !ManagedDefault(p, st, pinned) {
		t.Fatal("ManagedDefault should still recognize pinned default config after cert expiry")
	}
}

func TestCertReloaderInvalidateAndAutoDiscoverCombinedPEM(t *testing.T) {
	p := NewPaths(t.TempDir())
	_ = os.MkdirAll(p.CertsDir, 0o755)
	crt, key := selfSignedECPEM(t, "vpn.example.com", time.Now().Add(-time.Hour), time.Now().Add(48*time.Hour))
	combined := append(append([]byte{}, crt...), key...)
	_ = os.WriteFile(filepath.Join(p.CertsDir, "bundle.pem"), combined, 0o600)
	AutoDiscoverManualCert(p.CertsDir)
	gotCrt, _ := os.ReadFile(p.ManualCertPath())
	gotKey, _ := os.ReadFile(p.ManualKeyPath())
	if strings.Contains(string(gotCrt), "PRIVATE KEY") {
		t.Fatal("AutoDiscoverManualCert leaked private key into fullchain.pem")
	}
	if !strings.Contains(string(gotKey), "PRIVATE KEY") || strings.Contains(string(gotKey), "BEGIN CERTIFICATE") {
		t.Fatal("AutoDiscoverManualCert did not isolate private key block")
	}

	settings := Settings{CertMode: CertModeManual, Domain: "vpn.example.com"}
	rel := NewCertReloader(p, func() Settings { return settings })
	first, err := rel.GetCertificate(nil)
	if err != nil || first == nil {
		t.Fatalf("initial load failed: %v", err)
	}
	rel.Invalidate()
	if rel.cached == nil {
		t.Fatal("Invalidate must preserve cached fallback certificate")
	}
}
