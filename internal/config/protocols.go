package config

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var (
	NodeNameRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,48}$`)
	UUIDRe     = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

	AnyTLSFingerprintPool = []string{"chrome", "safari", "firefox", "ios"}

	ShadowTLSSNIPool = []string{
		"www.microsoft.com",
		"www.apple.com",
		"addons.mozilla.org",
		"www.amd.com",
		"www.nvidia.com",
		"www.samsung.com",
		"www.cisco.com",
		"www.oracle.com",
	}

	DefaultNodeNames = map[ProtocolKind]string{
		ProtoHysteria2:        "Hysteria2",
		ProtoTUIC:             "TUIC",
		ProtoAnyTLS:           "AnyTLS",
		ProtoReality:          "VLESS-Reality",
		ProtoNaive:            "NaiveProxy",
		ProtoSnell:            "Snell",
		ProtoShadowTLS:        "ShadowTLS",
		ProtoVMessHTTPUpgrade: "VMess-HTTPUpgrade",
		ProtoVMessWS:          "VMess-WS",
		ProtoShadowsocks:      "Shadowsocks",
		ProtoMixed:            "Mixed",
		ProtoMASQUE:           "MASQUE",
		ProtoHTTP:             "HTTPS-Proxy",
		ProtoIKEv2:            "IKEv2",
		ProtoSSTP:             "SSTP",
		ProtoWireGuard:        "WireGuard",
		ProtoOpenVPN:          "OpenVPN",
		ProtoCloudflared:      "Cloudflared",
		ProtoTailscale:        "Tailscale",
	}

	ProtocolLabels = map[ProtocolKind]string{
		ProtoHysteria2:        "Hysteria2",
		ProtoTUIC:             "TUIC",
		ProtoAnyTLS:           "AnyTLS",
		ProtoReality:          "VLESS-Reality",
		ProtoNaive:            "NaiveProxy",
		ProtoSnell:            "Snell v6",
		ProtoShadowTLS:        "ShadowTLS v3",
		ProtoVMessHTTPUpgrade: "VMess + HTTPUpgrade",
		ProtoVMessWS:          "VMess + WS (legacy)",
		ProtoShadowsocks:      "Shadowsocks",
		ProtoMixed:            "Mixed",
		ProtoMASQUE:           "MASQUE (HTTP/3 VPN)",
		ProtoHTTP:             "HTTPS Proxy (H2/H3)",
		ProtoIKEv2:            "IKEv2 VPN",
		ProtoSSTP:             "SSTP VPN",
		ProtoWireGuard:        "WireGuard",
		ProtoOpenVPN:          "OpenVPN",
		ProtoCloudflared:      "Cloudflared",
		ProtoTailscale:        "Tailscale",
	}

	reservedNodeNames = map[string]bool{
		"DIRECT":      true,
		"REJECT":      true,
		"REJECT-DROP": true,
		"PASS":        true,
		"COMPATIBLE":  true,
		"GLOBAL":      true,
		"CLUSTER-IN":  true,
		"PROXY":       true,
		"AUTO":        true,
	}
)

// ValidationError carries a structured error code and template params for frontend i18n.
type ValidationError struct {
	Code   string
	Params map[string]any
}

func (e *ValidationError) Error() string {
	return e.Code
}

func NewValidationError(code string, params map[string]any) *ValidationError {
	return &ValidationError{Code: code, Params: params}
}

// TokenURLSafe returns a base64url (no padding) token from n random bytes, matching Python secrets.token_urlsafe(n).
func TokenURLSafe(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// TokenHex returns 2*n lowercase hex chars from n random bytes, matching Python secrets.token_hex(n).
func TokenHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// NewUUIDv4 generates a random RFC 4122 v4 UUID.
func NewUUIDv4() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func cryptoRandInt(minVal, maxVal int) int {
	if maxVal <= minVal {
		return minVal
	}
	n, err := rand.Int(rand.Reader, big.NewInt(int64(maxVal-minVal+1)))
	if err != nil {
		panic(err)
	}
	return minVal + int(n.Int64())
}

// RandomAnyTLSPadding generates a randomized AnyTLS padding scheme matching ClashGate's exact algorithm.
func RandomAnyTLSPadding() []string {
	stop := cryptoRandInt(6, 9)
	p0 := cryptoRandInt(30, 60)
	p1Lo := cryptoRandInt(100, 160)
	p1Hi := cryptoRandInt(320, 450)
	p2A := fmt.Sprintf("%d-%d", cryptoRandInt(300, 400), cryptoRandInt(500, 600))
	p2B := fmt.Sprintf("%d-%d", cryptoRandInt(500, 600), cryptoRandInt(950, 1150))
	p2C := fmt.Sprintf("%d-%d", cryptoRandInt(550, 650), cryptoRandInt(1100, 1300))
	p2D := fmt.Sprintf("%d-%d", cryptoRandInt(450, 550), cryptoRandInt(900, 1100))
	p3Fixed := cryptoRandInt(10, 18)
	p3Range := fmt.Sprintf("%d-%d", cryptoRandInt(400, 500), cryptoRandInt(850, 1050))

	lines := make([]string, 0, stop+1)
	lines = append(lines,
		fmt.Sprintf("stop=%d", stop),
		fmt.Sprintf("0=%d-%d", p0, p0),
		fmt.Sprintf("1=%d-%d", p1Lo, p1Hi),
		fmt.Sprintf("2=%s,c,%s,c,%s,c,%s", p2A, p2B, p2C, p2D),
		fmt.Sprintf("3=%d-%d,%s", p3Fixed, p3Fixed, p3Range),
	)
	for idx := 4; idx < stop; idx++ {
		lo := cryptoRandInt(400, 550)
		hi := cryptoRandInt(950, 1250)
		lines = append(lines, fmt.Sprintf("%d=%d-%d", idx, lo, hi))
	}
	return lines
}

// BracketHost wraps bare IPv6 literals in square brackets for URLs and Host headers.
func BracketHost(host string) string {
	h := strings.TrimSpace(host)
	if strings.Contains(h, ":") && !(strings.HasPrefix(h, "[") && strings.HasSuffix(h, "]")) {
		return "[" + h + "]"
	}
	return h
}

// IsIP reports whether s is a valid IPv4 or IPv6 literal (with or without brackets).
func IsIP(s string) bool {
	h := strings.TrimSpace(s)
	if strings.HasPrefix(h, "[") && strings.HasSuffix(h, "]") {
		h = h[1 : len(h)-1]
	}
	return net.ParseIP(h) != nil
}

// BaseDomain strips a leading "*." wildcard prefix or falls back to ServerIP.
func BaseDomain(settings Settings) string {
	d := strings.TrimSpace(settings.Domain)
	d = strings.TrimPrefix(d, "*.")
	if d != "" {
		return d
	}
	return strings.TrimSpace(settings.ServerIP)
}

// PanelBaseURL builds the canonical HTTPS panel URL with IPv6 bracketing.
func PanelBaseURL(settings Settings) string {
	host := BaseDomain(settings)
	if host == "" {
		return ""
	}
	port := settings.PanelPort
	if port <= 0 {
		port = 8443
	}
	uh := BracketHost(host)
	if port == 443 {
		return "https://" + uh
	}
	return fmt.Sprintf("https://%s:%d", uh, port)
}

// SubscriptionURL builds the singbox.json subscription URL.
func SubscriptionURL(settings Settings, subToken string) string {
	base := PanelBaseURL(settings)
	if base == "" || subToken == "" {
		return ""
	}
	return fmt.Sprintf("%s/sub/%s/singbox.json", base, subToken)
}

// IsSupportedProtocol reports whether kind is a supported inbound protocol.
func IsSupportedProtocol(kind ProtocolKind) bool {
	_, ok := ProtocolLabels[kind]
	return ok
}

// ProtosForKind returns the transport protocols ("tcp" / "udp") required by an inbound kind.
func ProtosForKind(kind ProtocolKind) []string {
	switch kind {
	case ProtoHysteria2, ProtoTUIC, ProtoIKEv2, ProtoWireGuard, ProtoOpenVPN:
		return []string{"udp"}
	case ProtoNaive, ProtoSnell, ProtoShadowsocks, ProtoMASQUE, ProtoHTTP:
		return []string{"tcp", "udp"}
	case ProtoReality, ProtoAnyTLS, ProtoShadowTLS, ProtoVMessHTTPUpgrade, ProtoMixed, ProtoSSTP:
		return []string{"tcp"}
	case ProtoCloudflared, ProtoTailscale:
		return nil
	default:
		return []string{"tcp"}
	}
}

// FirewallSpecsForInbound returns firewall port/proto strings (e.g. "24443/udp" or "24445/tcp").
func FirewallSpecsForInbound(inb Inbound) []string {
	if inb.Port <= 0 || inb.Kind == ProtoCloudflared || inb.Kind == ProtoTailscale {
		return nil
	}
	protos := ProtosForKind(inb.Kind)
	if inb.Kind == ProtoOpenVPN && inb.Network == "tcp" {
		protos = []string{"tcp"}
	}
	out := make([]string, 0, len(protos))
	for _, pr := range protos {
		out = append(out, fmt.Sprintf("%d/%s", inb.Port, pr))
	}
	return out
}

// ValidationPort keeps the chosen challenge stable across reloads and renewals.
func (s Settings) ValidationPort() int {
	if s.CertMode != CertModeIP && s.CertMode != CertModePort {
		return 0
	}
	if s.ACMETLSALPN {
		return 443
	}
	return 80
}

// SelectValidationPort probes the preferred validation port first, then falls back
// to the alternate challenge port (80 <-> 443) if busy.
func (s Settings) SelectValidationPort(mode CertMode, available func(int, []string) bool) (int, bool) {
	if mode != CertModeIP && mode != CertModePort {
		return 0, true
	}
	candidates := []int{80, 443}
	if s.ValidationPort() == 443 {
		candidates = []int{443, 80}
	}
	for _, port := range candidates {
		if available(port, []string{"tcp"}) {
			return port, true
		}
	}
	return 0, false
}

// CollectFirewallSpecs returns deduplicated port/proto specs for the panel, ACME, DERP, and inbounds.
func CollectFirewallSpecs(settings Settings, inbounds []Inbound) []string {
	seen := map[string]bool{}
	var out []string
	add := func(spec string) {
		if !seen[spec] {
			seen[spec] = true
			out = append(out, spec)
		}
	}
	if port := settings.ValidationPort(); port != 0 {
		add(fmt.Sprintf("%d/tcp", port))
	}
	if settings.PanelPort > 0 {
		add(fmt.Sprintf("%d/tcp", settings.PanelPort))
	}
	if settings.Tailscale.DERPEnabled {
		if settings.Tailscale.DERPPort > 0 {
			add(fmt.Sprintf("%d/tcp", settings.Tailscale.DERPPort))
		}
		if settings.Tailscale.DERPSTUNPort > 0 {
			add(fmt.Sprintf("%d/udp", settings.Tailscale.DERPSTUNPort))
		}
	}
	for _, inb := range inbounds {
		if inb.Port > 0 {
			for _, spec := range FirewallSpecsForInbound(inb) {
				add(spec)
			}
		}
	}
	return out
}

// AddInboundInput captures user input from the panel add-node form or CLI.
type AddInboundInput struct {
	Kind                string
	Name                string
	Port                string
	CongestionControl   string
	SNI                 string
	WSHost              string
	ChangeWSHost        bool
	WSPath              string
	Credential          string
	ChangeCredential    bool
	Username            string
	ChangeUsername      bool
	Password            string
	ChangePassword      bool
	UUID                string
	ChangeUUID          bool
	PSK                 string
	ChangePSK           bool
	InnerPassword       string
	ChangeInnerPassword bool
	Obfs                string
	ChangeObfs          bool
	ObfsPassword        string
	ChangeObfsPassword  bool
	BBRProfile          string
	ChangeBBRProfile    bool
	Masquerade          string
	ChangeMasquerade    bool
	ClientFingerprint   string
	ChangeFingerprint   bool
	Network             string
	ChangeNetwork       bool
	TunnelToken         string
	ChangeTunnelToken   bool
	TunnelProtocol      string
	ChangeTunnelProto   bool
	PostQuantum         *bool
	TSAuthMode          string
	ChangeTSAuthMode    bool
	TSAuthKey           string
	ChangeTSAuthKey     bool
}

// BuildInbound validates input, allocates a port if blank, and generates a new Inbound with secure defaults.
func BuildInbound(in AddInboundInput, st State, portCheck func(port int, protos []string) bool) (Inbound, error) {
	kind := ProtocolKind(strings.ToLower(strings.TrimSpace(in.Kind)))
	if !IsSupportedProtocol(kind) || kind == ProtoVMessWS {
		return Inbound{}, NewValidationError("invalid_protocol", nil)
	}
	return configureInbound(in, st, Inbound{Kind: kind}, portCheck)
}

// UpdateInbound changes managed settings without replacing the node or its
// identity. Omitted fields are preserved. A requested field with a value is
// applied exactly; a requested field that is blank is regenerated.
func UpdateInbound(in AddInboundInput, st State, index int, portCheck func(port int, protos []string) bool) (Inbound, error) {
	current := st.Inbounds[index]
	if !IsSupportedProtocol(current.Kind) || (in.Kind != "" && ProtocolKind(in.Kind) != current.Kind) {
		return Inbound{}, NewValidationError("invalid_protocol", nil)
	}
	if strings.TrimSpace(in.Name) == "" {
		in.Name = current.Name
	}
	if current.Kind != ProtoCloudflared && current.Kind != ProtoTailscale && strings.TrimSpace(in.Port) == "" {
		in.Port = strconv.Itoa(current.Port)
	}
	st.Inbounds = slices.Delete(slices.Clone(st.Inbounds), index, index+1)
	return configureInbound(in, st, current, portCheck)
}

func validInboundSecret(value string) bool {
	if len(value) == 0 || len(value) > 128 || strings.TrimSpace(value) == "" {
		return false
	}
	for _, char := range value {
		if char < 0x20 || char == 0x7f {
			return false
		}
	}
	return true
}

func validTunnelToken(value string) bool {
	if len(value) < 16 || len(value) > 2048 || strings.TrimSpace(value) == "" {
		return false
	}
	for _, char := range value {
		if char <= 0x20 || char == 0x7f {
			return false
		}
	}
	return true
}

func validInboundUsername(value string) bool {
	return len(value) > 0 && len(value) <= 64 && validInboundSecret(value)
}

func protocolUsesPassword(kind ProtocolKind) bool {
	switch kind {
	case ProtoHysteria2, ProtoTUIC, ProtoAnyTLS, ProtoNaive, ProtoShadowTLS, ProtoShadowsocks, ProtoMixed,
		ProtoMASQUE, ProtoHTTP, ProtoSSTP, ProtoOpenVPN:
		return true
	default:
		return false
	}
}

func protocolUsesUUID(kind ProtocolKind) bool {
	return kind == ProtoReality || kind == ProtoTUIC || kind == ProtoVMessHTTPUpgrade || kind == ProtoVMessWS
}

func protocolUsesUsername(kind ProtocolKind) bool {
	switch kind {
	case ProtoNaive, ProtoMixed, ProtoMASQUE, ProtoHTTP, ProtoSSTP, ProtoOpenVPN:
		return true
	default:
		return false
	}
}

func protocolUsesPSK(kind ProtocolKind) bool {
	return kind == ProtoSnell || kind == ProtoIKEv2 || kind == ProtoWireGuard
}

func protocolUsesFingerprint(kind ProtocolKind) bool {
	return kind == ProtoReality || kind == ProtoAnyTLS || kind == ProtoShadowTLS || kind == ProtoVMessHTTPUpgrade || kind == ProtoVMessWS
}

func setOptionalSecret(current *string, value string, generate func() string) error {
	if value == "" {
		*current = generate()
		return nil
	}
	if !validInboundSecret(value) {
		return NewValidationError("invalid_credential", nil)
	}
	*current = value
	return nil
}

func setOptionalUUID(current *string, value string) error {
	if value == "" {
		*current = NewUUIDv4()
		return nil
	}
	if !UUIDRe.MatchString(value) {
		return NewValidationError("invalid_uuid", nil)
	}
	*current = strings.ToLower(value)
	return nil
}

func setOptionalUsername(current *string, value string) error {
	if value == "" {
		*current = "u" + TokenHex(5)
		return nil
	}
	if !validInboundUsername(value) {
		return NewValidationError("invalid_username", nil)
	}
	*current = value
	return nil
}

func applyCredentialInput(in AddInboundInput, inb Inbound) (Inbound, error) {
	if in.ChangeCredential {
		switch {
		case protocolUsesUUID(inb.Kind) && inb.Kind != ProtoTUIC:
			if err := setOptionalUUID(&inb.UUID, in.Credential); err != nil {
				return Inbound{}, err
			}
		case inb.Kind == ProtoSnell || inb.Kind == ProtoIKEv2:
			if err := setOptionalSecret(&inb.PSK, in.Credential, func() string { return TokenURLSafe(18) }); err != nil {
				return Inbound{}, err
			}
		case protocolUsesPassword(inb.Kind):
			if err := setOptionalSecret(&inb.Password, in.Credential, func() string { return TokenURLSafe(18) }); err != nil {
				return Inbound{}, err
			}
		default:
			return Inbound{}, NewValidationError("invalid_protocol", nil)
		}
	}

	if in.ChangeUsername && protocolUsesUsername(inb.Kind) {
		if err := setOptionalUsername(&inb.Username, in.Username); err != nil {
			return Inbound{}, err
		}
	}
	if in.ChangePassword && protocolUsesPassword(inb.Kind) {
		if err := setOptionalSecret(&inb.Password, in.Password, func() string { return TokenURLSafe(18) }); err != nil {
			return Inbound{}, err
		}
	}
	if in.ChangeUUID && protocolUsesUUID(inb.Kind) {
		if err := setOptionalUUID(&inb.UUID, in.UUID); err != nil {
			return Inbound{}, err
		}
	}
	if in.ChangePSK && protocolUsesPSK(inb.Kind) {
		gen := func() string { return TokenURLSafe(18) }
		if inb.Kind == ProtoWireGuard {
			gen = GenerateWireGuardPSK
		}
		if err := setOptionalSecret(&inb.PSK, in.PSK, gen); err != nil {
			return Inbound{}, err
		}
	}
	if in.ChangeInnerPassword && inb.Kind == ProtoShadowTLS {
		if err := setOptionalSecret(&inb.InnerPassword, in.InnerPassword, func() string { return TokenURLSafe(24) }); err != nil {
			return Inbound{}, err
		}
	}
	if in.ChangeObfs && inb.Kind == ProtoHysteria2 {
		obfs := strings.ToLower(strings.TrimSpace(in.Obfs))
		switch obfs {
		case "", "off":
			inb.Obfs = ""
			inb.ObfsPassword = ""
		case "salamander", "gecko":
			inb.Obfs = obfs
			inb.Masquerade = ""
		default:
			return Inbound{}, NewValidationError("invalid_obfs", nil)
		}
	}
	if in.ChangeObfsPassword && inb.Kind == ProtoHysteria2 && (inb.Obfs == "salamander" || inb.Obfs == "gecko") {
		if in.ObfsPassword == "" {
			inb.ObfsPassword = TokenURLSafe(16)
		} else if !validInboundSecret(in.ObfsPassword) {
			return Inbound{}, NewValidationError("invalid_credential", nil)
		} else {
			inb.ObfsPassword = in.ObfsPassword
		}
	}
	if in.ChangeBBRProfile && inb.Kind == ProtoHysteria2 {
		profile := strings.ToLower(strings.TrimSpace(in.BBRProfile))
		switch profile {
		case "", "default":
			inb.BBRProfile = ""
		case "conservative", "standard", "aggressive":
			inb.BBRProfile = profile
		default:
			return Inbound{}, NewValidationError("invalid_bbr_profile", nil)
		}
	}
	if in.ChangeMasquerade && inb.Kind == ProtoHysteria2 {
		raw := strings.TrimSpace(in.Masquerade)
		if raw == "" || inb.Obfs != "" {
			inb.Masquerade = ""
		} else {
			u, err := url.Parse(raw)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || len(raw) > 256 || strings.ContainsAny(raw, " \t\r\n") {
				return Inbound{}, NewValidationError("invalid_masquerade", nil)
			}
			inb.Masquerade = u.String()
		}
	}
	if in.ChangeFingerprint && protocolUsesFingerprint(inb.Kind) {
		fp := strings.ToLower(strings.TrimSpace(in.ClientFingerprint))
		if fp == "" {
			fp = AnyTLSFingerprintPool[cryptoRandInt(0, len(AnyTLSFingerprintPool)-1)]
		}
		if !slices.Contains(AnyTLSFingerprintPool, fp) {
			return Inbound{}, NewValidationError("invalid_fingerprint", nil)
		}
		inb.ClientFingerprint = fp
	}
	if in.ChangeNetwork && inb.Kind == ProtoOpenVPN {
		netw := strings.ToLower(strings.TrimSpace(in.Network))
		if netw == "" {
			netw = "udp"
		}
		if netw != "udp" && netw != "tcp" {
			return Inbound{}, NewValidationError("invalid_network", nil)
		}
		inb.Network = netw
	}
	if in.ChangeTunnelToken && inb.Kind == ProtoCloudflared {
		tok := strings.TrimSpace(in.TunnelToken)
		if !validTunnelToken(tok) {
			return Inbound{}, NewValidationError("invalid_tunnel_token", nil)
		}
		inb.TunnelToken = tok
	}
	if in.ChangeTunnelProto && inb.Kind == ProtoCloudflared {
		tp := strings.ToLower(strings.TrimSpace(in.TunnelProtocol))
		switch tp {
		case "", "auto":
			inb.TunnelProtocol = "auto"
		case "quic", "http2", "h2mux":
			inb.TunnelProtocol = tp
		default:
			return Inbound{}, NewValidationError("invalid_tunnel_protocol", nil)
		}
	}
	if in.PostQuantum != nil && inb.Kind == ProtoCloudflared {
		inb.PostQuantum = *in.PostQuantum
	}
	if in.ChangeTSAuthMode && inb.Kind == ProtoTailscale {
		mode := strings.ToLower(strings.TrimSpace(in.TSAuthMode))
		switch mode {
		case "", "reuse", "custom", "login":
			inb.TSAuthMode = mode
		default:
			return Inbound{}, NewValidationError("invalid_tailscale", nil)
		}
	}
	if in.ChangeTSAuthKey && inb.Kind == ProtoTailscale {
		inb.TSAuthKey = strings.TrimSpace(in.TSAuthKey)
	}
	return inb, nil
}

func configureInbound(in AddInboundInput, st State, inb Inbound, portCheck func(port int, protos []string) bool) (Inbound, error) {
	kind := inb.Kind
	creating := inb.ID == ""
	portState := st
	if !creating {
		portState.Live = make([]Inbound, 0, len(st.Live))
		for _, n := range st.Live {
			if n.ID != inb.ID {
				portState.Live = append(portState.Live, n)
			}
		}
	}
	usedPorts := UsedPorts(portState)
	livePorts := make(map[int]bool, len(st.Live))
	for _, n := range st.Live {
		if n.Port > 0 {
			livePorts[n.Port] = true
		}
	}

	var port int
	if kind == ProtoCloudflared || kind == ProtoTailscale {
		port = 0
	} else {
		portStr := strings.TrimSpace(in.Port)
		protos := ProtosForKind(kind)
		if kind == ProtoOpenVPN && (strings.EqualFold(strings.TrimSpace(in.Network), "tcp") || (!in.ChangeNetwork && inb.Network == "tcp")) {
			protos = []string{"tcp"}
		}
		if portStr != "" {
			p, err := strconv.Atoi(portStr)
			if err != nil || p < 1 || p > 65535 {
				return Inbound{}, NewValidationError("invalid_port", nil)
			}
			if usedPorts[p] {
				return Inbound{}, NewValidationError("port_in_use", map[string]any{"port": p})
			}
			// A port still held by our running core for a node deleted in the draft will be freed on Apply.
			if !livePorts[p] && portCheck != nil && !portCheck(p, protos) {
				return Inbound{}, NewValidationError("port_in_use", map[string]any{"port": p})
			}
			port = p
		} else {
			p, err := PickPort(usedPorts, protos, portCheck)
			if err != nil {
				return Inbound{}, NewValidationError("no_free_port", nil)
			}
			port = p
		}
	}

	existingNames := make(map[string]bool, len(st.Inbounds))
	for _, n := range st.Inbounds {
		existingNames[n.Name] = true
	}

	name := strings.TrimSpace(in.Name)
	defName := DefaultNodeNames[kind]
	if name == "" {
		if port > 0 {
			name = fmt.Sprintf("%s-%d", defName, port)
			if existingNames[name] {
				name = fmt.Sprintf("%s-%d-%s", defName, port, TokenHex(2))
			}
		} else if !existingNames[defName] {
			name = defName
		} else {
			name = fmt.Sprintf("%s-%s", defName, TokenHex(2))
		}
	}
	if !NodeNameRe.MatchString(name) {
		return Inbound{}, NewValidationError("invalid_node_name", nil)
	}
	if reservedNodeNames[strings.ToUpper(name)] {
		return Inbound{}, NewValidationError("reserved_node_name", map[string]any{"name": name})
	}
	if existingNames[name] {
		return Inbound{}, NewValidationError("duplicate_node_name", map[string]any{"name": name})
	}
	if kind != ProtoCloudflared && (creating || name != inb.Name) {
		tags := []string{name}
		if kind == ProtoShadowTLS {
			tags = append(tags, name+"-st")
		}
		for _, tag := range tags {
			if ImportedTagInUse(st.ImportedNodes, tag, false) {
				return Inbound{}, NewValidationError("duplicate_node_name", map[string]any{"name": tag})
			}
			for _, other := range st.Inbounds {
				if other.Kind != ProtoCloudflared && (other.Name == tag || other.Kind == ProtoShadowTLS && other.Name+"-st" == tag) {
					return Inbound{}, NewValidationError("duplicate_node_name", map[string]any{"name": tag})
				}
			}
		}
	}

	var err error
	inb, err = applyCredentialInput(in, inb)
	if err != nil {
		return Inbound{}, err
	}
	inb.Name, inb.Port = name, port

	switch kind {
	case ProtoTUIC:
		cc := strings.TrimSpace(in.CongestionControl)
		if !creating && cc == "" && inb.CongestionControl != "" {
			cc = inb.CongestionControl
		} else if cc != "bbr" && cc != "cubic" && cc != "new_reno" {
			cc = "bbr"
		}
		inb.CongestionControl = cc
	case ProtoReality:
		target := strings.ToLower(strings.TrimSpace(in.SNI))
		if target == "" {
			target = inb.SNI
		}
		if target == "" {
			target = randomRealityTarget(BaseDomain(st.Settings))
		}
		if !IsValidDomain(target, false) || strings.EqualFold(target, BaseDomain(st.Settings)) {
			return Inbound{}, NewValidationError("invalid_sni", nil)
		}
		inb.SNI = target
		if inb.ClientFingerprint == "" {
			inb.ClientFingerprint = "chrome"
		}
	case ProtoShadowTLS:
		sni := NormalizeHost(in.SNI)
		if sni == "" {
			sni = inb.SNI
			if creating {
				sni = ShadowTLSSNIPool[cryptoRandInt(0, len(ShadowTLSSNIPool)-1)]
			}
		} else if !IsValidDomain(sni, false) {
			return Inbound{}, NewValidationError("invalid_sni", nil)
		}
		inb.SNI = sni
	case ProtoVMessHTTPUpgrade, ProtoVMessWS:
		wsHost := inb.WSHost
		if creating || in.ChangeWSHost || strings.TrimSpace(in.WSHost) != "" {
			wsHost = NormalizeHost(in.WSHost)
			if wsHost != "" && !IsValidDomain(wsHost, false) && !IsIP(wsHost) {
				return Inbound{}, NewValidationError("invalid_ws_host", nil)
			}
		}
		wsPath := strings.TrimSpace(in.WSPath)
		if wsPath == "" {
			wsPath = inb.WSPath
			if creating {
				wsPath = "/" + TokenHex(6)
			}
		} else {
			normPath, ok := NormalizeWSPath(wsPath)
			if !ok {
				return Inbound{}, NewValidationError("invalid_ws_path", nil)
			}
			wsPath = normPath
		}
		inb.WSHost = wsHost
		inb.WSPath = wsPath
	case ProtoCloudflared:
		if strings.TrimSpace(inb.TunnelToken) == "" {
			return Inbound{}, NewValidationError("invalid_tunnel_token", nil)
		}
		if inb.TunnelProtocol == "" {
			inb.TunnelProtocol = "auto"
		}
	case ProtoTailscale:
		if !st.Settings.Tailscale.Enabled {
			return Inbound{}, NewValidationError("tailscale_not_enabled", nil)
		}
		if inb.TSAuthMode == "" {
			if strings.TrimSpace(st.Settings.Tailscale.AuthKey) != "" {
				inb.TSAuthMode = "reuse"
			} else {
				inb.TSAuthMode = "login"
			}
		}
		switch inb.TSAuthMode {
		case "reuse":
			if strings.TrimSpace(st.Settings.Tailscale.AuthKey) == "" {
				return Inbound{}, NewValidationError("tailscale_key_missing", nil)
			}
			inb.TSAuthKey = ""
		case "custom":
			if !validTailscaleAuthKey(inb.TSAuthKey) {
				return Inbound{}, NewValidationError("tailscale_key_missing", nil)
			}
		case "login":
			inb.TSAuthKey = ""
		default:
			return Inbound{}, NewValidationError("invalid_tailscale", nil)
		}
	case ProtoOpenVPN:
		if inb.Network != "tcp" {
			inb.Network = "udp"
		}
	}
	if !creating {
		if inb.Kind == ProtoHysteria2 && (inb.Obfs == "salamander" || inb.Obfs == "gecko") && inb.ObfsPassword == "" {
			inb.ObfsPassword = TokenURLSafe(16)
		}
		inb.ClashCompatible = BoolPtr(EvaluateClashCompat(inb))
		return inb, nil
	}

	inb.ID, inb.Created = TokenHex(6), time.Now().Unix()
	switch kind {
	case ProtoHysteria2:
		if inb.Password == "" {
			inb.Password = TokenURLSafe(18)
		}
		if (inb.Obfs == "salamander" || inb.Obfs == "gecko") && inb.ObfsPassword == "" {
			inb.ObfsPassword = TokenURLSafe(16)
		}
	case ProtoTUIC:
		if inb.UUID == "" {
			inb.UUID = NewUUIDv4()
		}
		if inb.Password == "" {
			inb.Password = TokenURLSafe(18)
		}
	case ProtoReality:
		if inb.UUID == "" {
			inb.UUID = NewUUIDv4()
		}
		rotateReality(&inb)
	case ProtoAnyTLS:
		if inb.Password == "" {
			inb.Password = TokenURLSafe(18)
		}
		if len(inb.PaddingScheme) == 0 {
			inb.PaddingScheme = RandomAnyTLSPadding()
		}
		if inb.ClientFingerprint == "" {
			inb.ClientFingerprint = AnyTLSFingerprintPool[cryptoRandInt(0, len(AnyTLSFingerprintPool)-1)]
		}
	case ProtoNaive, ProtoMixed, ProtoHTTP:
		if inb.Username == "" {
			inb.Username = "u" + TokenHex(5)
		}
		if inb.Password == "" {
			inb.Password = TokenURLSafe(18)
		}
	case ProtoMASQUE, ProtoSSTP:
		inb.SubnetIdx = AllocateVPNSubnetIdx(st, kind, "")
		if inb.Username == "" {
			inb.Username = "u" + TokenHex(5)
		}
		if inb.Password == "" {
			inb.Password = TokenURLSafe(18)
		}
	case ProtoIKEv2:
		inb.SubnetIdx = AllocateVPNSubnetIdx(st, kind, "")
		if inb.PSK == "" {
			inb.PSK = TokenURLSafe(18)
		}
	case ProtoWireGuard:
		inb.SubnetIdx = AllocateVPNSubnetIdx(st, kind, "")
		if inb.PrivateKey == "" {
			priv, pub, gerr := GenerateWireGuardKeypair()
			if gerr != nil {
				return Inbound{}, gerr
			}
			inb.PrivateKey, inb.PublicKey = priv, pub
		}
		if inb.ClientPrivateKey == "" {
			cpriv, cpub, gerr := GenerateWireGuardKeypair()
			if gerr != nil {
				return Inbound{}, gerr
			}
			inb.ClientPrivateKey, inb.ClientPublicKey = cpriv, cpub
		}
		if inb.PSK == "" {
			inb.PSK = GenerateWireGuardPSK()
		}
	case ProtoOpenVPN:
		inb.SubnetIdx = AllocateVPNSubnetIdx(st, kind, "")
		if inb.Network != "tcp" {
			inb.Network = "udp"
		}
		if inb.Username == "" {
			inb.Username = "u" + TokenHex(5)
		}
		if inb.Password == "" {
			inb.Password = TokenURLSafe(18)
		}
		if inb.TLSCertPEM == "" || inb.TLSKeyPEM == "" {
			certPEM, keyPEM, cerr := GenerateOpenVPNSelfSignedTLS(BaseDomain(st.Settings))
			if cerr != nil {
				return Inbound{}, cerr
			}
			inb.TLSCertPEM, inb.TLSKeyPEM = certPEM, keyPEM
		}
	case ProtoSnell:
		if inb.PSK == "" {
			inb.PSK = TokenURLSafe(18)
		}
	case ProtoShadowTLS:
		if inb.Password == "" {
			inb.Password = TokenURLSafe(18)
		}
		if inb.InnerPassword == "" {
			inb.InnerPassword = TokenURLSafe(24)
		}
		if inb.ClientFingerprint == "" {
			inb.ClientFingerprint = AnyTLSFingerprintPool[cryptoRandInt(0, len(AnyTLSFingerprintPool)-1)]
		}
	case ProtoVMessHTTPUpgrade:
		if inb.UUID == "" {
			inb.UUID = NewUUIDv4()
		}
		if inb.ClientFingerprint == "" {
			inb.ClientFingerprint = AnyTLSFingerprintPool[cryptoRandInt(0, len(AnyTLSFingerprintPool)-1)]
		}
	case ProtoShadowsocks:
		if inb.Password == "" {
			inb.Password = TokenURLSafe(18)
		}
	}
	inb.ClashCompatible = BoolPtr(EvaluateClashCompat(inb))
	return inb, nil
}

// RotateInboundCredentials returns a copy of inb with freshly rotated credentials per protocol rules.
func RotateInboundCredentials(inb Inbound) Inbound {
	cp := inb
	switch cp.Kind {
	case ProtoHysteria2:
		cp.Password = TokenURLSafe(18)
		// Preserve obfs choice; renew obfs password only if obfs was enabled.
		if cp.Obfs != "" {
			cp.ObfsPassword = TokenURLSafe(16)
		}
	case ProtoTUIC:
		cp.UUID = NewUUIDv4()
		cp.Password = TokenURLSafe(18)
	case ProtoReality:
		cp.UUID = NewUUIDv4()
		rotateReality(&cp)
	case ProtoAnyTLS:
		cp.Password = TokenURLSafe(18)
		cp.PaddingScheme = RandomAnyTLSPadding()
		if cp.ClientFingerprint == "" {
			cp.ClientFingerprint = AnyTLSFingerprintPool[cryptoRandInt(0, len(AnyTLSFingerprintPool)-1)]
		}
	case ProtoNaive:
		if cp.Username == "" {
			cp.Username = "u" + TokenHex(5)
		}
		cp.Password = TokenURLSafe(18)
	case ProtoSnell:
		cp.PSK = TokenURLSafe(18)
	case ProtoShadowTLS:
		cp.Password = TokenURLSafe(18)
		cp.InnerPassword = TokenURLSafe(24)
		if cp.SNI == "" {
			cp.SNI = ShadowTLSSNIPool[cryptoRandInt(0, len(ShadowTLSSNIPool)-1)]
		}
		if cp.ClientFingerprint == "" {
			cp.ClientFingerprint = AnyTLSFingerprintPool[cryptoRandInt(0, len(AnyTLSFingerprintPool)-1)]
		}
	case ProtoVMessHTTPUpgrade, ProtoVMessWS:
		cp.UUID = NewUUIDv4()
		if cp.WSPath == "" {
			cp.WSPath = "/" + TokenHex(6)
		}
	case ProtoShadowsocks:
		cp.Password = TokenURLSafe(18)
	case ProtoMixed, ProtoHTTP, ProtoMASQUE, ProtoSSTP, ProtoOpenVPN:
		if cp.Username == "" {
			cp.Username = "u" + TokenHex(5)
		}
		cp.Password = TokenURLSafe(18)
	case ProtoIKEv2:
		cp.PSK = TokenURLSafe(18)
	case ProtoWireGuard:
		if cpriv, cpub, err := GenerateWireGuardKeypair(); err == nil {
			cp.ClientPrivateKey, cp.ClientPublicKey = cpriv, cpub
		}
		cp.PSK = GenerateWireGuardPSK()
	}
	return cp
}

// UsedPorts returns ports reserved by the system, panel, runtime APIs, DERP, and current inbounds.
func UsedPorts(st State) map[int]bool {
	used := map[int]bool{
		80:  true,
		443: st.Settings.CertMode != CertModeManual && st.Settings.CertMode != CertModeDNS && st.Settings.CertMode != CertModeCFOrigin,
	}
	if st.Settings.PanelPort > 0 {
		used[st.Settings.PanelPort] = true
	}
	if st.Settings.ClashAPIPort > 0 {
		used[st.Settings.ClashAPIPort] = true
	}
	if st.Settings.SingBoxAPIPort > 0 {
		used[st.Settings.SingBoxAPIPort] = true
	}
	if st.Settings.Tailscale.DERPEnabled {
		if st.Settings.Tailscale.DERPPort > 0 {
			used[st.Settings.Tailscale.DERPPort] = true
		}
		if st.Settings.Tailscale.DERPSTUNPort > 0 {
			used[st.Settings.Tailscale.DERPSTUNPort] = true
		}
	}
	for _, n := range st.Inbounds {
		if n.Port > 0 {
			used[n.Port] = true
		}
	}
	for _, n := range st.Live {
		if n.Port > 0 {
			used[n.Port] = true
		}
	}
	return used
}

// PickPort selects a free random port in [20000, 39999].
func PickPort(used map[int]bool, protos []string, portCheck func(port int, protos []string) bool) (int, error) {
	for i := 0; i < 1000; i++ {
		p := cryptoRandInt(20000, 39999)
		if used[p] {
			continue
		}
		if portCheck == nil || portCheck(p, protos) {
			return p, nil
		}
	}
	return 0, errors.New("no free random port available")
}

// BuildShareURI produces the standard share link for an inbound (never emits insecure / skip-cert-verify).
func BuildShareURI(inb Inbound, settings Settings) string {
	host := BaseDomain(settings)
	if host == "" {
		return ""
	}
	address := BracketHost(host) + ":" + strconv.Itoa(inb.Port)
	frag := url.PathEscape(inb.Name)

	switch inb.Kind {
	case ProtoHysteria2:
		q := url.Values{}
		q.Set("sni", host)
		q.Set("alpn", "h3")
		if inb.Obfs != "" && inb.ObfsPassword != "" {
			q.Set("obfs", inb.Obfs)
			q.Set("obfs-password", inb.ObfsPassword)
		}
		return shareURI("hysteria2", url.User(inb.Password), address, q, inb.Name)

	case ProtoTUIC:
		cc := inb.CongestionControl
		if cc == "" {
			cc = "bbr"
		}
		q := url.Values{}
		q.Set("congestion_control", cc)
		q.Set("alpn", "h3")
		q.Set("sni", host)
		q.Set("udp_relay_mode", "native")
		return shareURI("tuic", url.UserPassword(inb.UUID, inb.Password), address, q, inb.Name)

	case ProtoReality:
		q := url.Values{"type": {"tcp"}, "flow": {visionFlow}, "encryption": {"none"}}
		addShareTLS(q, realityOutbound(inb, host)["tls"])
		return shareURI("vless", url.User(inb.UUID), address, q, inb.Name)
	case ProtoAnyTLS:
		q := url.Values{}
		q.Set("sni", host)
		if inb.ClientFingerprint != "" {
			q.Set("client_fingerprint", inb.ClientFingerprint)
		}
		return shareURI("anytls", url.User(inb.Password), address, q, inb.Name)

	case ProtoNaive:
		return shareURI("naive+https", url.UserPassword(inb.Username, inb.Password), address, nil, inb.Name)

	case ProtoSnell:
		return shareURI("snell", url.User(inb.PSK), address, url.Values{"version": {"6"}}, inb.Name)

	case ProtoShadowTLS:
		sni := inb.SNI
		if sni == "" {
			sni = ShadowTLSSNIPool[0]
		}
		userInfo := base64.RawURLEncoding.EncodeToString([]byte("aes-256-gcm:" + inb.InnerPassword))
		pluginVal := fmt.Sprintf("shadow-tls;host=%s;password=%s;version=3", sni, inb.Password)
		q := url.Values{}
		q.Set("plugin", pluginVal)
		return fmt.Sprintf("ss://%s@%s/?%s#%s", userInfo, address, q.Encode(), frag)

	case ProtoVMessHTTPUpgrade, ProtoVMessWS:
		targetHost := inb.WSHost
		if targetHost == "" {
			targetHost = host
		}
		wsPath := inb.WSPath
		if wsPath == "" {
			wsPath = "/"
		}
		transport := "httpupgrade"
		if inb.Kind == ProtoVMessWS {
			transport = "ws"
		}
		vObj := map[string]string{
			"v":    "2",
			"ps":   inb.Name,
			"add":  targetHost,
			"port": strconv.Itoa(inb.Port),
			"id":   inb.UUID,
			"aid":  "0",
			"scy":  "auto",
			"net":  transport,
			"type": "none",
			"host": targetHost,
			"path": wsPath,
			"tls":  "tls",
			"sni":  targetHost,
		}
		raw, err := json.Marshal(vObj)
		if err != nil {
			return ""
		}
		return "vmess://" + base64.StdEncoding.EncodeToString(raw)

	case ProtoShadowsocks:
		userInfo := base64.RawURLEncoding.EncodeToString([]byte("aes-256-gcm:" + inb.Password))
		return shareURI("ss", url.User(userInfo), address, nil, inb.Name)

	case ProtoMixed:
		return shareURI("socks5", url.UserPassword(inb.Username, inb.Password), address, nil, inb.Name)

	case ProtoHTTP:
		return shareURI("https", url.UserPassword(inb.Username, inb.Password), address, nil, inb.Name)

	case ProtoWireGuard:
		idx := vpnSubnetIdx(inb)
		q := url.Values{}
		q.Set("publickey", inb.PublicKey)
		if inb.PSK != "" {
			q.Set("presharedkey", inb.PSK)
		}
		q.Set("address", fmt.Sprintf("10.203.%d.2/32,fd00:203:%d::2/128", idx, idx))
		return fmt.Sprintf("wireguard://%s@%s/?%s#%s",
			url.QueryEscape(inb.ClientPrivateKey), address, q.Encode(), frag)
	}
	return ""
}

// BuildClientOutbounds returns one or more sing-box 1.14/1.15 client outbound or endpoint objects for an inbound.
// ShadowTLS v3 returns 2 outbounds (the primary shadowsocks aes-256-gcm outbound + its shadowtls detour).
// Endpoint-based protocols (masque-client, ikev2-client, sstp-client, wireguard, openvpn-client) are placed into
// top-level "endpoints" by CompileRoutedClient while keeping their tag selectable in proxy groups.
// Never sets certificate-verification bypass fields.
func BuildClientOutbounds(inb Inbound, settings Settings) []map[string]any {
	host := BaseDomain(settings)
	switch inb.Kind {
	case ProtoHysteria2:
		out := map[string]any{
			"type":        "hysteria2",
			"tag":         inb.Name,
			"server":      host,
			"server_port": inb.Port,
			"password":    inb.Password,
			"tls": map[string]any{
				"enabled":     true,
				"server_name": host,
				"alpn":        []string{"h3"},
			},
		}
		if inb.Obfs != "" && inb.ObfsPassword != "" {
			obfsObj := map[string]any{
				"type":     inb.Obfs,
				"password": inb.ObfsPassword,
			}
			if inb.Obfs == "gecko" {
				obfsObj["min_packet_size"] = 512
				obfsObj["max_packet_size"] = 1200
			}
			out["obfs"] = obfsObj
		}
		if inb.BBRProfile != "" {
			out["bbr_profile"] = inb.BBRProfile
		}
		return []map[string]any{out}

	case ProtoTUIC:
		cc := inb.CongestionControl
		if cc == "" {
			cc = "bbr"
		}
		return []map[string]any{{
			"type":               "tuic",
			"tag":                inb.Name,
			"server":             host,
			"server_port":        inb.Port,
			"uuid":               inb.UUID,
			"password":           inb.Password,
			"congestion_control": cc,
			"udp_relay_mode":     "native",
			"zero_rtt_handshake": false,
			"tls": map[string]any{
				"enabled":     true,
				"server_name": host,
				"alpn":        []string{"h3"},
			},
		}}

	case ProtoReality:
		return []map[string]any{realityOutbound(inb, host)}
	case ProtoAnyTLS:
		tlsObj := map[string]any{
			"enabled":     true,
			"server_name": host,
		}
		if inb.ClientFingerprint != "" {
			tlsObj["utls"] = map[string]any{
				"enabled":     true,
				"fingerprint": inb.ClientFingerprint,
			}
		}
		return []map[string]any{{
			"type":        "anytls",
			"tag":         inb.Name,
			"server":      host,
			"server_port": inb.Port,
			"password":    inb.Password,
			"tls":         tlsObj,
		}}

	case ProtoNaive:
		return []map[string]any{{
			"type":         "naive",
			"tag":          inb.Name,
			"server":       host,
			"server_port":  inb.Port,
			"username":     inb.Username,
			"password":     inb.Password,
			"udp_over_tcp": true,
			"tls": map[string]any{
				"enabled":     true,
				"server_name": host,
			},
		}}

	case ProtoSnell:
		return []map[string]any{{
			"type":        "snell",
			"tag":         inb.Name,
			"server":      host,
			"server_port": inb.Port,
			"version":     6,
			"psk":         inb.PSK,
			"mode":        "default",
		}}

	case ProtoShadowTLS:
		sni := inb.SNI
		if sni == "" {
			sni = ShadowTLSSNIPool[0]
		}
		fp := inb.ClientFingerprint
		if fp == "" {
			fp = "chrome"
		}
		detourTag := inb.Name + "-st"
		return []map[string]any{
			{
				"type":     "shadowsocks",
				"tag":      inb.Name,
				"method":   "aes-256-gcm",
				"password": inb.InnerPassword,
				"detour":   detourTag,
			},
			{
				"type":        "shadowtls",
				"tag":         detourTag,
				"server":      host,
				"server_port": inb.Port,
				"version":     3,
				"password":    inb.Password,
				"tls": map[string]any{
					"enabled":     true,
					"server_name": sni,
					"utls": map[string]any{
						"enabled":     true,
						"fingerprint": fp,
					},
				},
			},
		}

	case ProtoVMessHTTPUpgrade, ProtoVMessWS:
		targetHost := inb.WSHost
		if targetHost == "" {
			targetHost = host
		}
		wsPath := inb.WSPath
		if wsPath == "" {
			wsPath = "/"
		}
		fp := inb.ClientFingerprint
		if fp == "" {
			fp = "chrome"
		}
		transport := map[string]any{"type": "httpupgrade", "host": targetHost, "path": wsPath}
		if inb.Kind == ProtoVMessWS {
			transport = map[string]any{"type": "ws", "path": wsPath, "headers": map[string]any{"Host": targetHost}}
		}
		return []map[string]any{{
			"type":        "vmess",
			"tag":         inb.Name,
			"server":      targetHost,
			"server_port": inb.Port,
			"uuid":        inb.UUID,
			"security":    "auto",
			"alter_id":    0,
			"tls": map[string]any{
				"enabled":     true,
				"server_name": targetHost,
				"utls": map[string]any{
					"enabled":     true,
					"fingerprint": fp,
				},
			},
			"transport": transport,
		}}

	case ProtoShadowsocks:
		return []map[string]any{{
			"type":        "shadowsocks",
			"tag":         inb.Name,
			"server":      host,
			"server_port": inb.Port,
			"method":      "aes-256-gcm",
			"password":    inb.Password,
		}}

	case ProtoMixed:
		return []map[string]any{{
			"type":        "socks",
			"tag":         inb.Name,
			"server":      host,
			"server_port": inb.Port,
			"version":     "5",
			"username":    inb.Username,
			"password":    inb.Password,
		}}

	case ProtoHTTP:
		return []map[string]any{{
			"type":        "http",
			"tag":         inb.Name,
			"server":      host,
			"server_port": inb.Port,
			"username":    inb.Username,
			"password":    inb.Password,
			"version":     3,
			"tls": map[string]any{
				"enabled":     true,
				"server_name": host,
			},
		}}

	case ProtoMASQUE:
		return []map[string]any{{
			"type":        "masque-client",
			"tag":         inb.Name,
			"server":      host,
			"server_port": inb.Port,
			"username":    inb.Username,
			"password":    inb.Password,
			"version":     3,
			"tls": map[string]any{
				"enabled":     true,
				"server_name": host,
			},
		}}

	case ProtoIKEv2:
		remoteID := host
		if remoteID == "" {
			remoteID = "singgate"
		}
		return []map[string]any{{
			"type":               "ikev2-client",
			"tag":                inb.Name,
			"server":             host,
			"server_port":        inb.Port,
			"transport":          "udp_encapsulation",
			"nat_traversal_port": inb.Port,
			"remote_id":          remoteID,
			"pre_shared_key":     inb.PSK,
			"post_quantum":       "preferred",
		}}

	case ProtoSSTP:
		return []map[string]any{{
			"type":        "sstp-client",
			"tag":         inb.Name,
			"server":      host,
			"server_port": inb.Port,
			"username":    inb.Username,
			"password":    inb.Password,
			"tls": map[string]any{
				"enabled":     true,
				"server_name": host,
			},
		}}

	case ProtoWireGuard:
		idx := vpnSubnetIdx(inb)
		peer := map[string]any{
			"address":    host,
			"port":       inb.Port,
			"public_key": inb.PublicKey,
		}
		if inb.PSK != "" {
			peer["pre_shared_key"] = inb.PSK
		}
		return []map[string]any{{
			"type":        "wireguard",
			"tag":         inb.Name,
			"address":     []string{fmt.Sprintf("10.203.%d.2/32", idx), fmt.Sprintf("fd00:203:%d::2/128", idx)},
			"private_key": inb.ClientPrivateKey,
			"peers":       []map[string]any{peer},
		}}

	case ProtoOpenVPN:
		netProto := inb.Network
		if netProto != "tcp" {
			netProto = "udp"
		}
		return []map[string]any{{
			"type":        "openvpn-client",
			"tag":         inb.Name,
			"server":      host,
			"server_port": inb.Port,
			"mode":        "tls",
			"network":     netProto,
			"username":    inb.Username,
			"password":    inb.Password,
			"tls": map[string]any{
				"server_name":            host,
				"certificate":            []string{inb.TLSCertPEM},
				"remote_certificate_tls": "none",
			},
		}}

	case ProtoCloudflared:
		return nil

	case ProtoTailscale:
		exitNode := ResolveTailscaleExitNode(settings)
		if exitNode == "" {
			return nil
		}
		ep := map[string]any{
			"type":      "tailscale",
			"tag":       inb.Name,
			"exit_node": exitNode,
		}
		if cu := strings.TrimSpace(settings.Tailscale.ControlURL); cu != "" {
			ep["control_url"] = cu
		}
		if key := resolveTailscaleAuthKey(inb, settings); key != "" {
			ep["auth_key"] = key
		}
		return []map[string]any{ep}
	}
	return nil
}

// ResolveTailscaleExitNode returns the Tailscale hostname clients should use as exit node.
func ResolveTailscaleExitNode(settings Settings) string {
	if h := strings.TrimSpace(settings.Tailscale.Hostname); h != "" {
		return h
	}
	return TailscaleHostnameFromNodeName(settings)
}

func resolveTailscaleAuthKey(inb Inbound, settings Settings) string {
	switch inb.TSAuthMode {
	case "reuse":
		return strings.TrimSpace(settings.Tailscale.AuthKey)
	case "custom":
		return strings.TrimSpace(inb.TSAuthKey)
	default:
		return ""
	}
}

func validTailscaleAuthKey(value string) bool {
	if len(value) == 0 || len(value) > 256 || strings.TrimSpace(value) == "" {
		return false
	}
	for _, char := range value {
		if char <= 0x20 || char == 0x7f {
			return false
		}
	}
	return true
}

// BuildClientOutbound returns the primary sing-box 1.14 client outbound object for one inbound.
func BuildClientOutbound(inb Inbound, settings Settings) map[string]any {
	outs := BuildClientOutbounds(inb, settings)
	if len(outs) == 0 {
		return nil
	}
	return outs[0]
}

// BuildClientOutboundJSON renders a single node's sing-box outbound JSON formatted nicely.
func BuildClientOutboundJSON(inb Inbound, settings Settings) string {
	outs := BuildClientOutbounds(inb, settings)
	if len(outs) == 0 {
		return ""
	}
	var payload any = outs[0]
	if len(outs) > 1 {
		payload = outs
	}
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return ""
	}
	return string(raw)
}
