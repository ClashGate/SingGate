package config

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ClashGate/SingGate/internal/version"
)

func TestEvaluateClashCompatMatrix(t *testing.T) {
	cases := []struct {
		name string
		inb  Inbound
		want bool
	}{
		{"hysteria2-plain", Inbound{Kind: ProtoHysteria2}, true},
		{"hysteria2-salamander", Inbound{Kind: ProtoHysteria2, Obfs: "salamander"}, true},
		{"hysteria2-gecko", Inbound{Kind: ProtoHysteria2, Obfs: "gecko"}, false},
		{"tuic", Inbound{Kind: ProtoTUIC}, true},
		{"anytls", Inbound{Kind: ProtoAnyTLS}, true},
		{"naive", Inbound{Kind: ProtoNaive}, true},
		{"snell", Inbound{Kind: ProtoSnell}, true},
		{"shadowtls", Inbound{Kind: ProtoShadowTLS}, true},
		{"vmess-httpupgrade", Inbound{Kind: ProtoVMessHTTPUpgrade}, true},
		{"vmess-ws", Inbound{Kind: ProtoVMessWS}, true},
		{"shadowsocks", Inbound{Kind: ProtoShadowsocks}, true},
		{"mixed", Inbound{Kind: ProtoMixed}, true},
		{"masque", Inbound{Kind: ProtoMASQUE}, false},
	}
	for _, tc := range cases {
		if got := EvaluateClashCompat(tc.inb); got != tc.want {
			t.Errorf("%s: EvaluateClashCompat=%v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestCompileClientClashConfigFilteringAndFallback(t *testing.T) {
	settings := Settings{
		CertMode:  CertModePort,
		Domain:    "vpn.example.com",
		PanelPort: 28443,
	}
	inbounds := []Inbound{
		{ID: "1", Kind: ProtoHysteria2, Name: "Hy2OK", Port: 24443, Password: "pw1"},
		{ID: "2", Kind: ProtoHysteria2, Name: "Hy2Gecko", Port: 24444, Password: "pw2", Obfs: "gecko", ObfsPassword: "obfs"},
		{ID: "3", Kind: ProtoNaive, Name: "NaiveOK", Port: 24445, Username: "u", Password: "pw3"},
		{ID: "4", Kind: ProtoAnyTLS, Name: "AnyTLSOK", Port: 24446, Password: "pw4", ClientFingerprint: "chrome"},
	}
	imported := []ImportedNode{
		{
			Origin:   "https://peer.example.com:28443",
			NodeName: "PeerTUIC",
			Tag:      "Peer-TUIC",
			Protocol: ProtoTUIC,
			Outbounds: []map[string]any{{
				"type":               "tuic",
				"tag":                "Peer-TUIC",
				"server":             "peer.example.com",
				"server_port":        25555,
				"uuid":               "11111111-1111-1111-1111-111111111111",
				"password":           "peerpw",
				"congestion_control": "bbr",
				"tls":                map[string]any{"enabled": true, "server_name": "peer.example.com"},
			}},
		},
		{
			Origin:   "https://peer.example.com:28443",
			NodeName: "PeerNaive",
			Tag:      "Peer-Naive",
			Protocol: ProtoNaive,
			Outbounds: []map[string]any{{
				"type":         "naive",
				"tag":          "Peer-Naive",
				"server":       "peer.example.com",
				"server_port":  25556,
				"username":     "u",
				"password":     "p",
				"udp_over_tcp": true,
				"tls":          map[string]any{"enabled": true, "server_name": "peer.example.com"},
			}},
		},
	}

	outBytes, err := CompileClientClashConfig(settings, inbounds, imported...)
	if err != nil {
		t.Fatalf("CompileClientClashConfig: %v", err)
	}
	out := string(outBytes)
	if !strings.Contains(out, "Hy2OK") || !strings.Contains(out, "AnyTLSOK") || !strings.Contains(out, "NaiveOK") || !strings.Contains(out, "Peer-TUIC") || !strings.Contains(out, "Peer-Naive") {
		t.Fatalf("expected compatible local & cluster nodes (including Naive) in clash.yaml")
	}
	if strings.Contains(out, "Hy2Gecko") {
		t.Fatalf("expected Clash-incompatible nodes to be filtered out")
	}
	if strings.Contains(strings.ToLower(out), "skip-cert-verify") {
		t.Fatalf("clash.yaml must never emit skip-cert-verify")
	}

	// Fallback when zero Clash-compatible nodes exist.
	emptyBytes, err := CompileClientClashConfig(settings, []Inbound{
		{ID: "3", Kind: ProtoHysteria2, Name: "Hy2GeckoOnly", Port: 24445, Password: "pw3", Obfs: "gecko", ObfsPassword: "obfs"},
	})
	if err != nil {
		t.Fatalf("CompileClientClashConfig empty fallback: %v", err)
	}
	empty := string(emptyBytes)
	if !strings.Contains(empty, "proxies: []") {
		t.Fatalf("expected empty proxies array fallback when no nodes are Clash-compatible")
	}
	if !strings.Contains(empty, "name: \"♻️ 自动选择\"") || !strings.Contains(empty, "DIRECT") {
		t.Fatalf("expected auto-select group to fall back cleanly to DIRECT")
	}
}

func compactJSON(t *testing.T, raw []byte) string {
	t.Helper()
	var buf strings.Builder
	if err := json.NewEncoder(&buf).Encode(json.RawMessage(raw)); err != nil {
		t.Fatalf("compact json: %v", err)
	}
	return buf.String()
}

func TestServerConfigHysteria2OptionsAndCFOriginCA(t *testing.T) {
	p := NewPaths(t.TempDir())
	st := State{
		Settings: Settings{
			CertMode:   CertModeCFOrigin,
			Domain:     "cdn.example.com",
			CFToken:    "v1.0-origin-ca-secret-token-1234567890",
			ListenAddr: "::",
		},
		Live: []Inbound{
			{
				ID:           "g1",
				Kind:         ProtoHysteria2,
				Name:         "Hy2Gecko",
				Port:         24443,
				Password:     "secret1",
				Obfs:         "gecko",
				ObfsPassword: "obfs-secret",
				BBRProfile:   "aggressive",
				Masquerade:   "https://should-be-ignored-with-obfs.example",
			},
			{
				ID:         "m1",
				Kind:       ProtoHysteria2,
				Name:       "Hy2Masq",
				Port:       24444,
				Password:   "secret2",
				BBRProfile: "conservative",
				Masquerade: "https://example.com",
			},
		},
	}

	raw, err := CompileServerConfig(p, st.Settings, st.Live)
	if err != nil {
		t.Fatal(err)
	}
	txt := compactJSON(t, raw)

	if !strings.Contains(txt, `"type":"cloudflare-origin-ca"`) || !strings.Contains(txt, `"origin_ca_key":"v1.0-origin-ca-secret-token-1234567890"`) || !strings.Contains(txt, `"requested_validity":5475`) {
		t.Fatalf("expected cloudflare-origin-ca provider with origin_ca_key and 5475 validity, got: %s", txt)
	}
	if !strings.Contains(txt, `"type":"gecko"`) || !strings.Contains(txt, `"min_packet_size":512`) || !strings.Contains(txt, `"max_packet_size":1200`) {
		t.Fatalf("expected gecko obfs packet size bounds in server config")
	}
	if !strings.Contains(txt, `"bbr_profile":"aggressive"`) || !strings.Contains(txt, `"bbr_profile":"conservative"`) {
		t.Fatalf("expected bbr_profile in hysteria2 inbounds")
	}
	if !strings.Contains(txt, `"masquerade":"https://example.com"`) {
		t.Fatalf("expected masquerade URL on plain hysteria2 inbound")
	}
	if strings.Contains(txt, "should-be-ignored-with-obfs.example") {
		t.Fatalf("masquerade must not be emitted when obfs is active")
	}

	// Non-v1.0 token should map to api_token for Origin CA.
	st.Settings.CFToken = "cf_api_token_1234567890abcdef"
	raw2, err := CompileServerConfig(p, st.Settings, st.Live)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(compactJSON(t, raw2), `"api_token":"cf_api_token_1234567890abcdef"`) {
		t.Fatalf("expected api_token for non-v1.0 Origin CA token")
	}
}

func TestClientConfigNativeTUNOptimisticDNSAndTestRouteOnly(t *testing.T) {
	settings := Settings{CertMode: CertModePort, Domain: "vpn.example.com", PanelPort: 28443}
	inbounds := []Inbound{{ID: "1", Kind: ProtoHysteria2, Name: "Hy2", Port: 24443, Password: "pw"}}

	oldChan := version.ReleaseChannel
	defer func() { version.ReleaseChannel = oldChan }()

	version.ReleaseChannel = "stable"
	stableBytes, err := CompileClientSingboxConfig(settings, inbounds)
	if err != nil {
		t.Fatal(err)
	}
	stableJSON := compactJSON(t, stableBytes)
	if strings.Contains(stableJSON, `"stack":"mixed"`) {
		t.Fatalf("client TUN should omit deprecated stack:mixed to enable native stack")
	}
	if !strings.Contains(stableJSON, `"optimistic":true`) || !strings.Contains(stableJSON, `"store_dns":true`) {
		t.Fatalf("client config should enable optimistic DNS cache and store_dns")
	}
	if strings.Contains(stableJSON, `"route_only":true`) {
		t.Fatalf("route_only must NOT be enabled on stable channel")
	}

	version.ReleaseChannel = "test"
	testBytes, err := CompileClientSingboxConfig(settings, inbounds)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(compactJSON(t, testBytes), `"route_only":true`) {
		t.Fatalf("route_only must be enabled on test channel")
	}
}
