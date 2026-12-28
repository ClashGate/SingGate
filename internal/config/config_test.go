package config

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ClashGate/SingGate/internal/version"
)

func TestVersionCompare(t *testing.T) {
	order := []string{"0.01", "0.02", "0.09", "0.10", "0.99", "1.00"}
	for i := 0; i < len(order)-1; i++ {
		if version.Compare(order[i], order[i+1]) >= 0 {
			t.Fatalf("expected %s < %s", order[i], order[i+1])
		}
		if version.Compare(order[i+1], order[i]) <= 0 {
			t.Fatalf("expected %s > %s", order[i+1], order[i])
		}
	}
	if version.Compare("v0.01", "0.01") != 0 {
		t.Fatalf("expected v0.01 == 0.01")
	}
}

func TestPasswordHashAndVerify(t *testing.T) {
	h, err := HashPassword("s3cret-pass-123")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !strings.HasPrefix(h, "pbkdf2_sha256$600000$") {
		t.Fatalf("unexpected hash prefix: %s", h)
	}
	if !VerifyPassword("s3cret-pass-123", h) {
		t.Fatal("VerifyPassword failed for valid password")
	}
	if VerifyPassword("wrong-password", h) {
		t.Fatal("VerifyPassword succeeded for wrong password")
	}
}

func TestLoginRateLimitAndIPv6Bucket(t *testing.T) {
	if got := LoginBucket("[2001:db8:abcd:1234::99]:54321"); got != "2001:db8:abcd:1234::/64" {
		t.Fatalf("unexpected ipv6 bucket: %s", got)
	}
	if got := LoginBucket("203.0.113.10:12345"); got != "203.0.113.10" {
		t.Fatalf("unexpected ipv4 bucket: %s", got)
	}

	dir := t.TempDir()
	store := NewSessionStore(filepath.Join(dir, "sessions.json"))
	now := time.Now()

	// Trusted bucket survives global cap
	store.RecordLoginSuccess("198.51.100.1", now)
	for i := 0; i < 55; i++ {
		b := "203.0.113." + string(rune('1'+i%9)) + ":" + string(rune('a'+i%26))
		store.RecordLoginFailure(b, now)
	}
	if store.CheckRateLimit("198.51.100.1", now) {
		t.Fatal("trusted bucket should be spared from global cap")
	}
	if !store.CheckRateLimit("198.51.100.99", now) {
		t.Fatal("untrusted bucket should be blocked by global cap")
	}
}

func TestRandomAnyTLSPadding(t *testing.T) {
	lines := RandomAnyTLSPadding()
	if len(lines) < 7 || len(lines) > 10 {
		t.Fatalf("unexpected padding line count: %d (%v)", len(lines), lines)
	}
	if !regexp.MustCompile(`^stop=[6-9]$`).MatchString(lines[0]) {
		t.Fatalf("unexpected stop line: %s", lines[0])
	}
	if !strings.HasPrefix(lines[1], "0=") || !strings.HasPrefix(lines[3], "2=") {
		t.Fatalf("unexpected padding lines: %v", lines)
	}
}

func TestProtocolsAndCompileAndNoInsecure(t *testing.T) {
	dir := t.TempDir()
	p := NewPaths(dir)

	st := State{
		SchemaVersion: 1,
		Settings: Settings{
			CertMode:       CertModePort,
			Domain:         "vpn.example.com",
			ServerIP:       "203.0.113.10",
			TLSEnv:         TLSStaging,
			PanelPort:      28443,
			ClashAPIPort:   29090,
			ClashAPISecret: "secret123",
			Lang:           "zh",
			ListenAddr:     "::",
		},
	}

	noProbe := func(int, []string) bool { return true }
	hy2, err := BuildInbound(AddInboundInput{Kind: "hysteria2"}, st, noProbe)
	if err != nil {
		t.Fatalf("BuildInbound hy2: %v", err)
	}
	if hy2.Obfs != "" {
		t.Fatal("Hysteria2 must have obfs disabled by default")
	}
	st.Inbounds = append(st.Inbounds, hy2)

	tuic, err := BuildInbound(AddInboundInput{Kind: "tuic", CongestionControl: "bbr"}, st, noProbe)
	if err != nil {
		t.Fatalf("BuildInbound tuic: %v", err)
	}
	st.Inbounds = append(st.Inbounds, tuic)

	anytls, err := BuildInbound(AddInboundInput{Kind: "anytls"}, st, noProbe)
	if err != nil {
		t.Fatalf("BuildInbound anytls: %v", err)
	}
	st.Inbounds = append(st.Inbounds, anytls)

	// Verify firewall specs: Hysteria2/TUIC UDP only; AnyTLS TCP only.
	if got := strings.Join(FirewallSpecsForInbound(hy2), ","); !strings.HasSuffix(got, "/udp") {
		t.Fatalf("hy2 firewall spec should be udp: %s", got)
	}
	if got := strings.Join(FirewallSpecsForInbound(tuic), ","); !strings.HasSuffix(got, "/udp") {
		t.Fatalf("tuic firewall spec should be udp: %s", got)
	}
	if got := strings.Join(FirewallSpecsForInbound(anytls), ","); !strings.HasSuffix(got, "/tcp") {
		t.Fatalf("anytls firewall spec should be tcp: %s", got)
	}

	// Verify credential rotation preserves obfs choice & changes secrets.
	hy2Rot := RotateInboundCredentials(hy2)
	if hy2Rot.Password == hy2.Password || hy2Rot.Obfs != "" {
		t.Fatal("hy2 rotation failed")
	}
	tuicRot := RotateInboundCredentials(tuic)
	if tuicRot.UUID == tuic.UUID || tuicRot.Password == tuic.Password {
		t.Fatal("tuic rotation failed")
	}
	anyRot := RotateInboundCredentials(anytls)
	if anyRot.Password == anytls.Password {
		t.Fatal("anytls rotation failed")
	}

	// Compile server config & client singbox.json
	srvRaw, err := CompileServerConfig(p, st.Settings, st.Inbounds)
	if err != nil {
		t.Fatalf("CompileServerConfig: %v", err)
	}
	cliRaw, err := CompileClientSingboxConfig(st.Settings, st.Inbounds)
	if err != nil {
		t.Fatalf("CompileClientSingboxConfig: %v", err)
	}

	// Guard: client config and share URIs must NEVER contain insecure or skip-cert-verify.
	cliLower := strings.ToLower(string(cliRaw))
	if strings.Contains(cliLower, "insecure") || strings.Contains(cliLower, "skip-cert-verify") {
		t.Fatalf("client config must never contain insecure / skip-cert-verify:\n%s", cliRaw)
	}
	for _, inb := range st.Inbounds {
		uri := strings.ToLower(BuildShareURI(inb, st.Settings))
		if strings.Contains(uri, "insecure") || strings.Contains(uri, "skip-cert-verify") {
			t.Fatalf("share URI must never contain insecure: %s", uri)
		}
	}

	// Verify JSON parses cleanly.
	var parsed map[string]any
	if err := json.Unmarshal(srvRaw, &parsed); err != nil {
		t.Fatalf("server config invalid JSON: %v", err)
	}
	if err := json.Unmarshal(cliRaw, &parsed); err != nil {
		t.Fatalf("client config invalid JSON: %v", err)
	}

	// If SINGBOX_BIN is set, run real `sing-box check -c` on BOTH server and client configs!
	if sbBin := os.Getenv("SINGBOX_BIN"); sbBin != "" {
		p.CoreBin = sbBin
		srvPath := filepath.Join(dir, "server.json")
		cliPath := filepath.Join(dir, "client.json")
		_ = os.WriteFile(srvPath, srvRaw, 0o600)
		_ = os.WriteFile(cliPath, cliRaw, 0o600)
		if out, err := ValidateConfigFile(p, srvPath); err != nil {
			t.Fatalf("sing-box check server.json failed: %v\n%s", err, out)
		}
		if out, err := ValidateConfigFile(p, cliPath); err != nil {
			t.Fatalf("sing-box check client.json failed: %v\n%s", err, out)
		}
		// Also validate zero-node client config!
		zeroCli, err := CompileClientSingboxConfig(st.Settings, nil)
		if err != nil {
			t.Fatalf("CompileClientSingboxConfig zero: %v", err)
		}
		zeroPath := filepath.Join(dir, "client-zero.json")
		_ = os.WriteFile(zeroPath, zeroCli, 0o600)
		if out, err := ValidateConfigFile(p, zeroPath); err != nil {
			t.Fatalf("sing-box check client-zero.json failed: %v\n%s", err, out)
		}
	}
}

func TestUpdateInboundCredentialEditing(t *testing.T) {
	noProbe := func(int, []string) bool { return true }
	tuic, err := BuildInbound(AddInboundInput{Kind: "tuic", CongestionControl: "bbr"}, State{}, noProbe)
	if err != nil {
		t.Fatalf("BuildInbound: %v", err)
	}
	st := State{Inbounds: []Inbound{tuic}}

	renamed, err := UpdateInbound(AddInboundInput{Name: "Renamed"}, st, 0, noProbe)
	if err != nil {
		t.Fatalf("UpdateInbound preserve: %v", err)
	}
	if renamed.UUID != tuic.UUID || renamed.Password != tuic.Password {
		t.Fatal("omitted credential rotated the existing node")
	}

	const chosen = "chosen-password-42"
	explicit, err := UpdateInbound(AddInboundInput{
		Name: "Renamed", Credential: chosen, ChangeCredential: true,
	}, st, 0, noProbe)
	if err != nil {
		t.Fatalf("UpdateInbound explicit: %v", err)
	}
	if explicit.Password != chosen || explicit.UUID != tuic.UUID {
		t.Fatalf("explicit credential changed unexpected fields: %+v", explicit)
	}

	blank, err := UpdateInbound(AddInboundInput{
		Name: "Renamed", ChangeCredential: true,
	}, State{Inbounds: []Inbound{explicit}}, 0, noProbe)
	if err != nil {
		t.Fatalf("UpdateInbound random: %v", err)
	}
	if blank.Password == explicit.Password || blank.Password == "" || blank.UUID != explicit.UUID {
		t.Fatalf("blank credential did not rotate only the editable password: %+v", blank)
	}

	vmess, err := BuildInbound(AddInboundInput{Kind: "vmess-httpupgrade"}, State{}, noProbe)
	if err != nil {
		t.Fatalf("BuildInbound vmess: %v", err)
	}
	if _, err := UpdateInbound(AddInboundInput{
		Credential: "not-a-uuid", ChangeCredential: true,
	}, State{Inbounds: []Inbound{vmess}}, 0, noProbe); err == nil {
		t.Fatal("invalid VMess UUID was accepted")
	}
}

func TestBuildInboundAcceptsExplicitProtocolSettings(t *testing.T) {
	noProbe := func(int, []string) bool { return true }
	const uuid = "11111111-2222-4333-8444-555555555555"

	tuic, err := BuildInbound(AddInboundInput{
		Kind: "tuic", UUID: uuid, ChangeUUID: true, Password: "tuic-secret", ChangePassword: true,
	}, State{}, noProbe)
	if err != nil || tuic.UUID != uuid || tuic.Password != "tuic-secret" {
		t.Fatalf("explicit TUIC settings were not preserved: %+v %v", tuic, err)
	}

	hysteria, err := BuildInbound(AddInboundInput{
		Kind: "hysteria2", Password: "hy2-secret", ChangePassword: true,
		Obfs: "salamander", ChangeObfs: true, ObfsPassword: "obfs-secret", ChangeObfsPassword: true,
	}, State{}, noProbe)
	if err != nil || hysteria.Password != "hy2-secret" || hysteria.Obfs != "salamander" || hysteria.ObfsPassword != "obfs-secret" {
		t.Fatalf("explicit Hysteria2 settings were not preserved: %+v %v", hysteria, err)
	}

	anyTLS, err := BuildInbound(AddInboundInput{
		Kind: "anytls", Password: "any-secret", ChangePassword: true,
		ClientFingerprint: "firefox", ChangeFingerprint: true,
	}, State{}, noProbe)
	if err != nil || anyTLS.Password != "any-secret" || anyTLS.ClientFingerprint != "firefox" {
		t.Fatalf("explicit AnyTLS settings were not preserved: %+v %v", anyTLS, err)
	}

	naive, err := BuildInbound(AddInboundInput{
		Kind: "naive", Username: "owner", ChangeUsername: true, Password: "naive-secret", ChangePassword: true,
	}, State{}, noProbe)
	if err != nil || naive.Username != "owner" || naive.Password != "naive-secret" {
		t.Fatalf("explicit NaiveProxy settings were not preserved: %+v %v", naive, err)
	}

	shadow, err := BuildInbound(AddInboundInput{
		Kind: "shadowtls", Password: "outer-secret", ChangePassword: true,
		InnerPassword: "inner-secret", ChangeInnerPassword: true,
		SNI: "www.example.com", ClientFingerprint: "safari", ChangeFingerprint: true,
	}, State{}, noProbe)
	if err != nil || shadow.Password != "outer-secret" || shadow.InnerPassword != "inner-secret" ||
		shadow.SNI != "www.example.com" || shadow.ClientFingerprint != "safari" {
		t.Fatalf("explicit ShadowTLS settings were not preserved: %+v %v", shadow, err)
	}

	snell, err := BuildInbound(AddInboundInput{Kind: "snell", PSK: "snell-key", ChangePSK: true}, State{}, noProbe)
	if err != nil || snell.PSK != "snell-key" {
		t.Fatalf("explicit Snell PSK was not preserved: %+v %v", snell, err)
	}

	vmess, err := BuildInbound(AddInboundInput{
		Kind: "vmess-httpupgrade", UUID: uuid, ChangeUUID: true,
		ClientFingerprint: "chrome", ChangeFingerprint: true, WSHost: "cdn.example.com", WSPath: "/edge",
	}, State{}, noProbe)
	if err != nil || vmess.UUID != uuid || vmess.ClientFingerprint != "chrome" ||
		vmess.WSHost != "cdn.example.com" || vmess.WSPath != "/edge" {
		t.Fatalf("explicit VMess settings were not preserved: %+v %v", vmess, err)
	}
}

func TestBuildInboundRejectsInvalidProtocolSettings(t *testing.T) {
	noProbe := func(int, []string) bool { return true }
	tests := []struct {
		name  string
		input AddInboundInput
		code  string
	}{
		{"uuid", AddInboundInput{Kind: "tuic", UUID: "not-a-uuid", ChangeUUID: true}, "invalid_uuid"},
		{"password", AddInboundInput{Kind: "hysteria2", Password: "   ", ChangePassword: true}, "invalid_credential"},
		{"username", AddInboundInput{Kind: "naive", Username: "   ", ChangeUsername: true}, "invalid_username"},
		{"obfs", AddInboundInput{Kind: "hysteria2", Obfs: "unknown", ChangeObfs: true}, "invalid_obfs"},
		{"fingerprint", AddInboundInput{Kind: "anytls", ClientFingerprint: "unknown", ChangeFingerprint: true}, "invalid_fingerprint"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := BuildInbound(tc.input, State{}, noProbe)
			validation, ok := err.(*ValidationError)
			if !ok || validation.Code != tc.code {
				t.Fatalf("expected %s, got %v", tc.code, err)
			}
		})
	}
}

func TestUpdateInboundRotatesOnlyRequestedField(t *testing.T) {
	noProbe := func(int, []string) bool { return true }
	const uuid = "11111111-2222-4333-8444-555555555555"
	tuic, err := BuildInbound(AddInboundInput{
		Kind: "tuic", UUID: uuid, ChangeUUID: true, Password: "initial-secret", ChangePassword: true,
	}, State{}, noProbe)
	if err != nil {
		t.Fatal(err)
	}
	st := State{Inbounds: []Inbound{tuic}}

	renamed, err := UpdateInbound(AddInboundInput{Name: "Renamed"}, st, 0, noProbe)
	if err != nil {
		t.Fatal(err)
	}
	if renamed.UUID != uuid || renamed.Password != "initial-secret" {
		t.Fatal("editing unrelated fields changed credentials")
	}

	rotated, err := UpdateInbound(AddInboundInput{ChangePassword: true}, State{Inbounds: []Inbound{renamed}}, 0, noProbe)
	if err != nil {
		t.Fatal(err)
	}
	if rotated.UUID != uuid || rotated.Password == "" || rotated.Password == renamed.Password {
		t.Fatal("clearing the password field did not rotate only that field")
	}

	changedUUID, err := UpdateInbound(AddInboundInput{UUID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", ChangeUUID: true},
		State{Inbounds: []Inbound{rotated}}, 0, noProbe)
	if err != nil {
		t.Fatal(err)
	}
	if changedUUID.UUID != "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa" || changedUUID.Password != rotated.Password {
		t.Fatal("updating UUID changed the password or ignored the supplied UUID")
	}
}

func TestIPv6URLBracketing(t *testing.T) {
	s := Settings{
		CertMode:  CertModeIP,
		Domain:    "2001:db8::1",
		ServerIP:  "2001:db8::1",
		PanelPort: 28443,
	}
	if got := PanelBaseURL(s); got != "https://[2001:db8::1]:28443" {
		t.Fatalf("expected bracketed IPv6 panel URL, got %s", got)
	}
	if got := SubscriptionURL(s, "abcdef1234567890"); got != "https://[2001:db8::1]:28443/sub/abcdef1234567890/singbox.json" {
		t.Fatalf("unexpected IPv6 sub URL: %s", got)
	}
	inb := Inbound{Kind: ProtoHysteria2, Name: "Hy2", Port: 25000, Password: "pw"}
	uri := BuildShareURI(inb, s)
	if !strings.Contains(uri, "@[2001:db8::1]:25000/") {
		t.Fatalf("expected bracketed IPv6 in share URI, got %s", uri)
	}
}

func TestCertDiscoveryAndReloader(t *testing.T) {
	dir := t.TempDir()
	p := NewPaths(dir)

	// Generate a throw-away EC-384 test certificate in certmagic layout for an IPv4 address.
	priv, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "203.0.113.10"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(6 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{net.ParseIP("203.0.113.10")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatalf("CreateCertificate: %v", err)
	}
	keyDER, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		t.Fatalf("MarshalECPrivateKey: %v", err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})

	certDir := filepath.Join(p.ACMEDir, "certificates", "acme-staging-v02.api.letsencrypt.org-directory", "203.0.113.10")
	if err := os.MkdirAll(certDir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(certDir, "203.0.113.10.crt"), certPEM, 0o600)
	_ = os.WriteFile(filepath.Join(certDir, "203.0.113.10.key"), keyPEM, 0o600)

	settings := Settings{CertMode: CertModeIP, TLSEnv: TLSStaging, Domain: "203.0.113.10", ServerIP: "203.0.113.10"}
	info := InspectCert(p, settings)
	if !info.Present || !info.Valid || !info.IsIP || info.WarnDays != 2 {
		t.Fatalf("unexpected cert info: %+v", info)
	}

	reloader := NewCertReloader(p, func() Settings { return settings })
	tlsCert, err := reloader.GetCertificate(nil)
	if err != nil || tlsCert == nil {
		t.Fatalf("CertReloader failed: %v", err)
	}
}

func TestProportionalRenewal(t *testing.T) {
	start := time.Unix(100, 0)
	for _, life := range []time.Duration{36 * time.Hour, 160 * time.Hour, 45 * 24 * time.Hour, 90 * 24 * time.Hour} {
		if got := renewalStart(start, start.Add(life)); !got.Equal(start.Add(life * 2 / 3)) {
			t.Fatal(life, got)
		}
	}
}

func TestLocalTagsCannotHidePublishedNodes(t *testing.T) {
	for _, tc := range []struct{ kind, name, existing string }{
		{"shadowtls", "edge", "edge-st"}, {"anytls", "edge-st", "edge"},
	} {
		st := State{Inbounds: []Inbound{{Kind: ProtoShadowTLS, Name: tc.existing, Port: 21800}}}
		_, err := BuildInbound(AddInboundInput{Kind: tc.kind, Name: tc.name, Port: "21801"}, st, nil)
		if ve, ok := err.(*ValidationError); !ok || ve.Code != "duplicate_node_name" || ve.Params["name"] != "edge-st" {
			t.Errorf("conflicting detour accepted: %v", err)
		}
	}
	st := State{ImportedNodes: []ImportedNode{{Tag: "edge", Outbounds: []map[string]any{{"type": "shadowsocks"}, {"type": "shadowtls"}}}}}
	_, err := BuildInbound(AddInboundInput{Kind: "anytls", Name: "edge-1", Port: "21801"}, st, nil)
	if ve, ok := err.(*ValidationError); !ok || ve.Code != "duplicate_node_name" || ve.Params["name"] != "edge-1" {
		t.Errorf("import detour accepted: %v", err)
	}
}

func TestAutoNameSurvivesPortEdit(t *testing.T) {
	n, err := BuildInbound(AddInboundInput{Kind: "anytls", Port: "21771"}, State{}, nil)
	if err != nil || n.Name != "AnyTLS-21771" {
		t.Fatalf("initial name %q: %v", n.Name, err)
	}
	edited, err := UpdateInbound(AddInboundInput{Port: "21772"}, State{Inbounds: []Inbound{n}, Live: []Inbound{n}}, 0, nil)
	if err != nil || edited.Name != n.Name || edited.Port != 21772 {
		t.Fatalf("edited name %q: %v", edited.Name, err)
	}
}
