package config

import (
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ClashGate/SingGate/internal/version"
)

const (
	ACMEStagingURL = "https://acme-staging-v02.api.letsencrypt.org/directory"
	ACMETag        = "acme"
)

// ResolveListenAddr chooses the sing-box inbound listen address.
// Uses explicit Settings.ListenAddr if set. An IPv6-only target remains IPv6;
// otherwise only a verified dual-stack socket uses the IPv6 wildcard.
func ResolveListenAddr(settings Settings) string {
	// "::" and "0.0.0.0" were persisted by older automatic selection, so they are not
	// treated as permanent overrides when the target IP family or dual-stack changes.
	if settings.ListenAddr != "" && settings.ListenAddr != "::" && settings.ListenAddr != "0.0.0.0" {
		return settings.ListenAddr
	}
	if strings.Contains(settings.ServerIP, ":") || strings.Contains(settings.Domain, ":") {
		if SupportsIPv6Bind() {
			return "::"
		}
		return "0.0.0.0"
	}
	if SupportsDualStackBind() {
		return "::"
	}
	return "0.0.0.0"
}

// CompileServerConfig compiles State (using the supplied inbound list) into a sing-box 1.14+ JSON config.
func CompileServerConfig(p Paths, settings Settings, inbounds []Inbound, sources ...Source) ([]byte, error) {
	return CompileRoutedServer(p, settings, inbounds, sources, Routing{})
}
func CompileRoutedServer(p Paths, settings Settings, inbounds []Inbound, sources []Source, policy Routing, cluster ...ClusterCompile) ([]byte, error) {
	var cc ClusterCompile
	if len(cluster) > 0 {
		cc = cluster[0]
	}
	plan, err := policy.compile(ServerTargetsForCluster(sources, cc), p.Root)
	if err != nil {
		return nil, err
	}
	listenAddr := ResolveListenAddr(settings)

	cfg := map[string]any{
		"log": map[string]any{
			"level":     "warn",
			"timestamp": true,
		},
		"dns": map[string]any{
			"servers": []map[string]any{
				{
					"tag":  "local",
					"type": "local",
				},
			},
			"final": "local",
		},
	}

	if settings.CertMode == CertModeCFOrigin {
		domains := acmeDomains(settings)
		originProvider := map[string]any{
			"type":               "cloudflare-origin-ca",
			"tag":                ACMETag,
			"domain":             domains,
			"data_directory":     p.ACMEDir,
			"request_type":       "origin-ecc",
			"requested_validity": 5475,
		}
		tok := strings.TrimSpace(settings.CFToken)
		if strings.HasPrefix(tok, "v1.0-") {
			originProvider["origin_ca_key"] = tok
		} else if tok != "" {
			originProvider["api_token"] = tok
		}
		cfg["certificate_providers"] = []map[string]any{originProvider}
	} else if settings.CertMode != CertModeManual {
		acmeProvider := ACMEProvider(p, settings)
		cfg["certificate_providers"] = []map[string]any{acmeProvider}
	}

	compiledInbounds := make([]map[string]any, 0, len(inbounds))
	compiledEndpoints := make([]map[string]any, 0)
	for _, inb := range inbounds {
		tlsObj := buildServerTLS(p, settings, inb.Kind)
		switch inb.Kind {
		case ProtoHysteria2:
			entry := map[string]any{
				"type":                    "hysteria2",
				"tag":                     inb.Name,
				"listen":                  listenAddr,
				"listen_port":             inb.Port,
				"ignore_client_bandwidth": false,
				"users": []map[string]any{
					{
						"name":     "user",
						"password": inb.Password,
					},
				},
				"tls": tlsObj,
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
				entry["obfs"] = obfsObj
			} else if inb.Masquerade != "" {
				entry["masquerade"] = inb.Masquerade
			}
			if inb.BBRProfile != "" {
				entry["bbr_profile"] = inb.BBRProfile
			}
			compiledInbounds = append(compiledInbounds, entry)

		case ProtoTUIC:
			cc := inb.CongestionControl
			if cc == "" {
				cc = "bbr"
			}
			compiledInbounds = append(compiledInbounds, map[string]any{
				"type":               "tuic",
				"tag":                inb.Name,
				"listen":             listenAddr,
				"listen_port":        inb.Port,
				"congestion_control": cc,
				"zero_rtt_handshake": false,
				"users": []map[string]any{
					{
						"name":     "user",
						"uuid":     inb.UUID,
						"password": inb.Password,
					},
				},
				"tls": tlsObj,
			})

		case ProtoReality:
			compiledInbounds = append(compiledInbounds, realityInbound(inb, listenAddr))
		case ProtoAnyTLS:
			entry := map[string]any{
				"type":        "anytls",
				"tag":         inb.Name,
				"listen":      listenAddr,
				"listen_port": inb.Port,
				"users": []map[string]any{
					{
						"name":     "user",
						"password": inb.Password,
					},
				},
				"tls": tlsObj,
			}
			if len(inb.PaddingScheme) > 0 {
				entry["padding_scheme"] = inb.PaddingScheme
			}
			compiledInbounds = append(compiledInbounds, entry)

		case ProtoNaive:
			compiledInbounds = append(compiledInbounds, map[string]any{
				"type":                    "naive",
				"tag":                     inb.Name,
				"listen":                  listenAddr,
				"listen_port":             inb.Port,
				"quic_congestion_control": "bbr",
				"users": []map[string]any{
					{
						"username": inb.Username,
						"password": inb.Password,
					},
				},
				"tls": tlsObj,
			})

		case ProtoSnell:
			compiledInbounds = append(compiledInbounds, map[string]any{
				"type":        "snell",
				"tag":         inb.Name,
				"listen":      listenAddr,
				"listen_port": inb.Port,
				"version":     6,
				"psk":         inb.PSK,
				"mode":        "default",
			})

		case ProtoShadowTLS:
			sni := inb.SNI
			if sni == "" {
				sni = ShadowTLSSNIPool[0]
			}
			innerTag := inb.Name + "-ss-in"
			compiledInbounds = append(compiledInbounds,
				map[string]any{
					"type":        "shadowtls",
					"tag":         inb.Name,
					"listen":      listenAddr,
					"listen_port": inb.Port,
					"version":     3,
					"users": []map[string]any{
						{
							"name":     "user",
							"password": inb.Password,
						},
					},
					"handshake": map[string]any{
						"server":      sni,
						"server_port": 443,
					},
					"strict_mode": true,
					"detour":      innerTag,
				},
				map[string]any{
					"type":     "shadowsocks",
					"tag":      innerTag,
					"listen":   "127.0.0.1",
					"method":   "aes-256-gcm",
					"password": inb.InnerPassword,
				},
			)

		case ProtoVMessHTTPUpgrade, ProtoVMessWS:
			wsPath := inb.WSPath
			if wsPath == "" {
				wsPath = "/"
			}
			transport := "httpupgrade"
			if inb.Kind == ProtoVMessWS {
				transport = "ws"
			}
			compiledInbounds = append(compiledInbounds, map[string]any{
				"type":        "vmess",
				"tag":         inb.Name,
				"listen":      listenAddr,
				"listen_port": inb.Port,
				"users": []map[string]any{
					{
						"name":    "user",
						"uuid":    inb.UUID,
						"alterId": 0,
					},
				},
				"tls": tlsObj,
				"transport": map[string]any{
					"type": transport,
					"path": wsPath,
				},
			})

		case ProtoShadowsocks:
			compiledInbounds = append(compiledInbounds, map[string]any{
				"type":        "shadowsocks",
				"tag":         inb.Name,
				"listen":      listenAddr,
				"listen_port": inb.Port,
				"method":      "aes-256-gcm",
				"password":    inb.Password,
			})

		case ProtoMixed:
			compiledInbounds = append(compiledInbounds, map[string]any{
				"type":        "mixed",
				"tag":         inb.Name,
				"listen":      listenAddr,
				"listen_port": inb.Port,
				"users": []map[string]any{
					{
						"username": inb.Username,
						"password": inb.Password,
					},
				},
			})

		case ProtoHTTP:
			compiledInbounds = append(compiledInbounds, map[string]any{
				"type":        "http",
				"tag":         inb.Name,
				"listen":      listenAddr,
				"listen_port": inb.Port,
				"users": []map[string]any{
					{
						"username": inb.Username,
						"password": inb.Password,
					},
				},
				"version": []int{1, 2, 3},
				"tls":     tlsObj,
			})

		case ProtoCloudflared:
			entry := map[string]any{
				"type":  "cloudflared",
				"tag":   inb.Name,
				"token": inb.TunnelToken,
			}
			if inb.TunnelProtocol != "" && inb.TunnelProtocol != "auto" {
				entry["protocol"] = inb.TunnelProtocol
			}
			if inb.PostQuantum {
				entry["post_quantum"] = true
			}
			compiledInbounds = append(compiledInbounds, entry)

		case ProtoTailscale:
			// Client-only endpoint referencing this server's Cluster Tailscale exit node.
			continue

		case ProtoMASQUE:
			idx := vpnSubnetIdx(inb)
			compiledEndpoints = append(compiledEndpoints, map[string]any{
				"type":        "masque-server",
				"tag":         inb.Name,
				"listen":      listenAddr,
				"listen_port": inb.Port,
				"users": []map[string]any{
					{
						"username": inb.Username,
						"password": inb.Password,
					},
				},
				"version": []int{1, 2, 3},
				"tls":     tlsObj,
				"address": []string{
					fmt.Sprintf("10.200.%d.1/24", idx),
					fmt.Sprintf("fd00:200:%d::1/64", idx),
				},
			})

		case ProtoIKEv2:
			idx := vpnSubnetIdx(inb)
			localID := BaseDomain(settings)
			if localID == "" {
				localID = "singgate"
			}
			compiledEndpoints = append(compiledEndpoints, map[string]any{
				"type":               "ikev2-server",
				"tag":                inb.Name,
				"listen":             listenAddr,
				"listen_port":        inb.Port,
				"nat_traversal_port": inb.Port,
				"local_id":           localID,
				"pre_shared_key":     inb.PSK,
				"post_quantum":       "preferred",
				"address": []string{
					fmt.Sprintf("10.201.%d.1/24", idx),
					fmt.Sprintf("fd00:201:%d::1/64", idx),
				},
			})

		case ProtoSSTP:
			idx := vpnSubnetIdx(inb)
			compiledEndpoints = append(compiledEndpoints, map[string]any{
				"type":        "sstp-server",
				"tag":         inb.Name,
				"listen":      listenAddr,
				"listen_port": inb.Port,
				"tls":         tlsObj,
				"address":     []string{fmt.Sprintf("10.202.%d.1/24", idx)},
				"users": []map[string]any{
					{
						"username": inb.Username,
						"password": inb.Password,
					},
				},
			})

		case ProtoWireGuard:
			idx := vpnSubnetIdx(inb)
			peer := map[string]any{
				"public_key": inb.ClientPublicKey,
			}
			if inb.PSK != "" {
				peer["pre_shared_key"] = inb.PSK
			}
			compiledEndpoints = append(compiledEndpoints, map[string]any{
				"type": "wireguard",
				"tag":  inb.Name,
				"address": []string{
					fmt.Sprintf("10.203.%d.1/24", idx),
					fmt.Sprintf("fd00:203:%d::1/64", idx),
				},
				"private_key": inb.PrivateKey,
				"listen_port": inb.Port,
				"peers":       []map[string]any{peer},
			})

		case ProtoOpenVPN:
			idx := vpnSubnetIdx(inb)
			netProto := inb.Network
			if netProto != "tcp" {
				netProto = "udp"
			}
			compiledEndpoints = append(compiledEndpoints, map[string]any{
				"type":        "openvpn-server",
				"tag":         inb.Name,
				"listen":      listenAddr,
				"listen_port": inb.Port,
				"mode":        "tls",
				"network":     netProto,
				"topology":    "subnet",
				"address": []string{
					fmt.Sprintf("10.204.%d.1/24", idx),
					fmt.Sprintf("fd00:204:%d::1/64", idx),
				},
				"users": []map[string]any{
					{
						"username": inb.Username,
						"password": inb.Password,
					},
				},
				"tls": map[string]any{
					"certificate":               []string{inb.TLSCertPEM},
					"key":                       []string{inb.TLSKeyPEM},
					"verify_client_certificate": "none",
					"remote_certificate_tls":    "none",
				},
			})
		}
	}

	if cc.Inbound != nil && cc.Inbound.Port > 0 && (cc.Inbound.Password != "" || len(cc.Users) > 0) {
		users := []map[string]any{}
		if cc.Inbound.Password != "" {
			users = append(users, map[string]any{"name": "cluster", "password": cc.Inbound.Password})
		}
		for _, name := range slices.Sorted(maps.Keys(cc.Users)) {
			users = append(users, map[string]any{"name": name, "password": cc.Users[name]})
		}
		entry := map[string]any{
			"type":        "anytls",
			"tag":         "cluster-in",
			"listen":      listenAddr,
			"listen_port": cc.Inbound.Port,
			"users":       users,
			"tls":         buildServerTLS(p, settings, ProtoAnyTLS),
		}
		if len(cc.Inbound.PaddingScheme) > 0 {
			entry["padding_scheme"] = cc.Inbound.PaddingScheme
		}
		compiledInbounds = append(compiledInbounds, entry)
	}

	ts := settings.Tailscale
	if ts.Enabled {
		ep := map[string]any{
			"type":            "tailscale",
			"tag":             "tailscale-ep",
			"state_directory": filepath.Join(p.Root, "tailscale"),
		}
		if ts.AuthKey != "" {
			ep["auth_key"] = ts.AuthKey
		}
		if ts.ControlURL != "" {
			ep["control_url"] = ts.ControlURL
		}
		tsHost := strings.TrimSpace(ts.Hostname)
		if tsHost == "" {
			tsHost = TailscaleHostnameFromNodeName(settings)
		}
		ep["hostname"] = tsHost
		if ts.AdvertiseExitNode {
			ep["advertise_exit_node"] = true
		}
		if len(ts.AdvertiseRoutes) > 0 {
			ep["advertise_routes"] = ts.AdvertiseRoutes
		}
		if ts.SSHServer {
			ep["ssh_server"] = true
		}
		compiledEndpoints = append(compiledEndpoints, ep)
	}

	cfg["inbounds"] = compiledInbounds
	exits := []any{map[string]string{"type": "direct", "tag": "direct"}}
	usedExitTags := map[string]bool{"direct": true, serverReject: true}
	var allEndpoints []any
	for _, ep := range compiledEndpoints {
		allEndpoints = append(allEndpoints, ep)
	}
	for _, src := range sources {
		for _, n := range src.Nodes {
			if IsClientEndpointType(n.Type) {
				allEndpoints = append(allEndpoints, n)
			} else {
				exits = append(exits, n)
			}
			if n.Tag != "" {
				usedExitTags[n.Tag] = true
			}
		}
	}
	if len(allEndpoints) > 0 {
		cfg["endpoints"] = allEndpoints
	}
	for _, ce := range cc.Exits {
		if ce.Tag == "" || ce.Server == "" || ce.Port <= 0 || ce.Password == "" {
			continue
		}
		fp := ce.Fingerprint
		if fp == "" {
			fp = "chrome"
		}
		sni := ce.SNI
		if sni == "" {
			sni = ce.Server
		}
		exits = append(exits, map[string]any{
			"type":        "anytls",
			"tag":         ce.Tag,
			"server":      ce.Server,
			"server_port": ce.Port,
			"password":    ce.Password,
			"tls": map[string]any{
				"enabled":     true,
				"server_name": sni,
				"utls": map[string]any{
					"enabled":     true,
					"fingerprint": fp,
				},
			},
		})
		usedExitTags[ce.Tag] = true
	}
	for _, imp := range cc.Imported {
		if !importedServerEligible(imp) || usedExitTags[imp.Tag] {
			continue
		}
		prefix := imp.Tag
		origPrimary, _ := imp.Outbounds[0]["tag"].(string)
		cloned := make([]map[string]any, 0, len(imp.Outbounds))
		conflict := false
		for i, o := range imp.Outbounds {
			cp := make(map[string]any, len(o))
			for k, v := range o {
				cp[k] = v
			}
			newTag := prefix
			if i > 0 {
				newTag = fmt.Sprintf("%s-%d", prefix, i)
			}
			if usedExitTags[newTag] {
				conflict = true
				break
			}
			cp["tag"] = newTag
			if i == 0 && len(imp.Outbounds) > 1 {
				if det, ok := cp["detour"].(string); ok && det != "" && det != origPrimary {
					cp["detour"] = fmt.Sprintf("%s-1", prefix)
				}
			}
			cloned = append(cloned, cp)
		}
		if conflict {
			continue
		}
		for _, o := range cloned {
			if tag, _ := o["tag"].(string); tag != "" {
				usedExitTags[tag] = true
			}
			exits = append(exits, o)
		}
	}
	if plan.reject {
		exits = append(exits, map[string]string{"type": "block", "tag": serverReject})
	}
	for _, sel := range plan.selectors {
		exits = append(exits, sel)
	}
	cfg["outbounds"] = exits
	cfg["route"] = map[string]any{
		"default_domain_resolver": "local",
		"final":                   "direct",
	}

	route := cfg["route"].(map[string]any)
	if plan.remote {
		// No detour: the HTTP client dials directly by default. Both 1.14
		// and 1.15 reject an explicit detour to an unconfigured direct outbound.
		const serverHTTPClient = "singgate-rule-set"
		route["default_http_client"] = serverHTTPClient
		cfg["http_clients"] = []map[string]any{
			{
				"tag":             serverHTTPClient,
				"engine":          "go",
				"domain_resolver": "local",
			},
		}
	}
	var rules []map[string]any
	relay := cc.Inbound != nil && cc.Inbound.Port > 0 && (cc.Inbound.Password != "" || len(cc.Users) > 0)
	if relay {
		// Prevent multi-hop cluster loops: cluster inbound always goes direct.
		rules = append(rules, map[string]any{"inbound": []string{"cluster-in"}, "outbound": "direct"})
	}
	if len(plan.rules) > 0 {
		rules = append(rules, plan.rules...)
		route["rule_set"] = plan.sets
	}
	if len(rules) > 0 {
		route["rules"] = rules
	}
	if policy.Final != "" {
		route["final"] = policy.Final
	}
	if err := mergeFragment(cfg, settings.LiveFragment, sources, policy, relay); err != nil {
		return nil, err
	}
	if settings.ClashAPIPort > 0 && settings.ClashAPISecret != "" {
		cfg["experimental"] = map[string]any{
			"clash_api": map[string]any{
				"external_controller": fmt.Sprintf("127.0.0.1:%d", settings.ClashAPIPort),
				"secret":              settings.ClashAPISecret,
			},
		}
	}
	var services []map[string]any
	if settings.SingBoxAPIPort > 0 && settings.ClashAPISecret != "" {
		dashboard := map[string]any{"enabled": true}
		if p.DashboardDir != "" {
			dashboard["path"] = p.DashboardDir
		}
		services = append(services, map[string]any{
			"type":        "api",
			"tag":         "singgate-api",
			"listen":      "127.0.0.1",
			"listen_port": settings.SingBoxAPIPort,
			"secret":      settings.ClashAPISecret,
			"dashboard":   dashboard,
		})
	}
	if ts.DERPEnabled && ts.DERPPort > 0 {
		derpSvc := map[string]any{
			"type":        "derp",
			"tag":         "singgate-derp",
			"listen":      listenAddr,
			"listen_port": ts.DERPPort,
			"config_path": filepath.Join(p.Root, "tailscale", "derp.key"),
			"tls":         buildServerTLS(p, settings, ""),
		}
		if ts.Enabled {
			derpSvc["verify_client_endpoint"] = []string{"tailscale-ep"}
		}
		if ts.DERPSTUNPort > 0 {
			derpSvc["stun"] = map[string]any{
				"enabled":     true,
				"listen":      listenAddr,
				"listen_port": ts.DERPSTUNPort,
			}
		}
		services = append(services, derpSvc)
	}
	if len(services) > 0 {
		cfg["services"] = services
	}

	// Once issued, managed TLS uses files. Only the bounded renewal job
	// should run an ACME provider, otherwise CertMagic retries independently.
	if ManagedACME(settings) && p.Root != "" && !cc.ForceACME {
		discover := DiscoverValidCertFiles
		if cc.PinAnyCert {
			discover = DiscoverCertFiles
		}
		if crt, key, err := discover(p, settings); err == nil {
			delete(cfg, "certificate_providers")
			for _, entries := range [][]map[string]any{compiledInbounds, compiledEndpoints, services} {
				for _, entry := range entries {
					if tls, ok := entry["tls"].(map[string]any); ok && tls["certificate_provider"] == ACMETag {
						delete(tls, "certificate_provider")
						tls["certificate_path"] = crt
						tls["key_path"] = key
					}
				}
			}
		}
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

func ACMEProvider(p Paths, settings Settings) map[string]any {
	domains := acmeDomains(settings)
	provider := acmeProviderURL(settings)
	acmeProvider := map[string]any{
		"type":                "acme",
		"tag":                 ACMETag,
		"domain":              domains,
		"data_directory":      p.ACMEDir,
		"default_server_name": BaseDomain(settings),
		"provider":            provider,
		"key_type":            "p384",
	}
	if (settings.CertMode == CertModeIP || (len(domains) > 0 && IsIP(domains[0]))) && (provider == "letsencrypt" || provider == ACMEStagingURL) {
		acmeProvider["profile"] = "shortlived"
	}
	if settings.Email != "" {
		acmeProvider["email"] = settings.Email
	}
	switch settings.CertMode {
	case CertModeDNS:
		acmeProvider["dns01_challenge"] = map[string]any{
			"provider":  "cloudflare",
			"api_token": settings.CFToken,
		}
	default:
		if settings.ValidationPort() == 443 {
			acmeProvider["disable_http_challenge"] = true
		} else {
			acmeProvider["disable_tls_alpn_challenge"] = true
		}
	}
	return acmeProvider
}

func acmeDomains(settings Settings) []string {
	d := strings.TrimSpace(settings.Domain)
	if d == "" {
		d = strings.TrimSpace(settings.ServerIP)
	}
	if strings.HasPrefix(d, "*.") {
		base := strings.TrimPrefix(d, "*.")
		return []string{d, base}
	}
	return []string{d}
}

func acmeProviderURL(settings Settings) string {
	if settings.ACMEServer != "" {
		return settings.ACMEServer
	}
	if settings.TLSEnv == TLSStaging {
		return ACMEStagingURL
	}
	return "letsencrypt"
}

func buildServerTLS(p Paths, settings Settings, kind ProtocolKind) map[string]any {
	tlsObj := map[string]any{
		"enabled": true,
	}
	if kind == ProtoHysteria2 || kind == ProtoTUIC {
		tlsObj["alpn"] = []string{"h3"}
	}
	if settings.CertMode == CertModeManual {
		certPath, keyPath := p.EffectiveManualPaths(settings)
		tlsObj["certificate_path"] = certPath
		tlsObj["key_path"] = keyPath
	} else {
		tlsObj["certificate_provider"] = ACMETag
	}
	return tlsObj
}

// CompileClientSingboxConfig generates a clean sing-box 1.14 native client config (singbox.json)
// from the LIVE inbound list only (never from draft inbounds).
func CompileClientSingboxConfig(settings Settings, liveInbounds []Inbound) ([]byte, error) {
	return CompileRoutedClient(settings, liveInbounds, ClientRouting{})
}

// ClientNodes is the node-only portion of a subscription, without policy groups.
type ClientNodes struct {
	Outbounds []map[string]any `json:"outbounds,omitempty"`
	Endpoints []map[string]any `json:"endpoints,omitempty"`
}

// BuildClientNodes keeps exports and subscriptions on the same tag and detour rules.
func BuildClientNodes(settings Settings, liveInbounds []Inbound, imported []ImportedNode) (ClientNodes, []string) {
	nodeTags := make([]string, 0, len(liveInbounds)+len(imported))
	nodeOutbounds := make([]map[string]any, 0, len(liveInbounds)+len(imported))
	usedTags := map[string]bool{
		"proxy":              true,
		"auto":               true,
		"direct":             true,
		clientOutboundDirect: true,
		clientOutboundReject: true,
		clientGroupGlobal:    true,
		clientGroupProxy:     true,
		clientGroupAuto:      true,
		clientGroupMedia:     true,
		clientGroupTelegram:  true,
		clientGroupMicrosoft: true,
		clientGroupApple:     true,
		clientGroupGoogleFCM: true,
		clientGroupDirect:    true,
		clientGroupReject:    true,
		clientGroupClean:     true,
		clientGroupFinal:     true,
	}

	for _, inb := range liveInbounds {
		outs := BuildClientOutbounds(inb, settings)
		if len(outs) == 0 {
			continue
		}
		candidateTags := []string{inb.Name}
		for _, o := range outs {
			if tag, _ := o["tag"].(string); tag != "" {
				candidateTags = append(candidateTags, tag)
			}
		}
		conflict := false
		for _, tag := range candidateTags {
			if usedTags[tag] {
				conflict = true
				break
			}
		}
		if conflict {
			continue
		}
		nodeTags = append(nodeTags, inb.Name)
		for _, tag := range candidateTags {
			usedTags[tag] = true
		}
		nodeOutbounds = append(nodeOutbounds, outs...)
	}

	for _, imp := range imported {
		if imp.Tag == "" || usedTags[imp.Tag] || len(imp.Outbounds) == 0 {
			continue
		}
		// Clone and re-tag outbounds so ShadowTLS detours and primary tags never collide.
		prefix := imp.Tag
		origPrimary, _ := imp.Outbounds[0]["tag"].(string)
		cloned := make([]map[string]any, 0, len(imp.Outbounds))
		conflict := false
		for i, o := range imp.Outbounds {
			cp := make(map[string]any, len(o))
			for k, v := range o {
				cp[k] = v
			}
			var newTag string
			if i == 0 {
				newTag = prefix
			} else {
				newTag = fmt.Sprintf("%s-%d", prefix, i)
			}
			if usedTags[newTag] {
				conflict = true
				break
			}
			cp["tag"] = newTag
			if i == 0 && len(imp.Outbounds) > 1 {
				if det, ok := cp["detour"].(string); ok && det != "" && det != origPrimary {
					cp["detour"] = fmt.Sprintf("%s-1", prefix)
				}
			}
			cloned = append(cloned, cp)
		}
		if conflict {
			continue
		}
		nodeTags = append(nodeTags, prefix)
		for _, o := range cloned {
			if tag, _ := o["tag"].(string); tag != "" {
				usedTags[tag] = true
			}
		}
		nodeOutbounds = append(nodeOutbounds, cloned...)
	}

	var nodes ClientNodes
	for _, o := range nodeOutbounds {
		if typ, _ := o["type"].(string); IsClientEndpointType(typ) {
			nodes.Endpoints = append(nodes.Endpoints, o)
		} else {
			nodes.Outbounds = append(nodes.Outbounds, o)
		}
	}
	return nodes, nodeTags
}

// CompileRoutedClient always emits the fixed ACL4SSR client template. The
// policy argument and persisted ClientRouting fields are retained only for
// state-file and wire compatibility; legacy custom values are ignored.
func CompileRoutedClient(settings Settings, liveInbounds []Inbound, _ ClientRouting, imported ...ImportedNode) ([]byte, error) {
	nodes, nodeTags := BuildClientNodes(settings, liveInbounds, imported)
	autoNodes := nodeTags
	if len(autoNodes) == 0 {
		autoNodes = []string{clientOutboundDirect}
	}
	outbounds := []map[string]any{
		clientSelector(clientGroupGlobal, clientGlobalBase(nodeTags), nodeTags),
		clientSelector(clientGroupProxy, []string{clientGroupAuto, clientOutboundDirect}, nodeTags),
		{
			"type":      "urltest",
			"tag":       clientGroupAuto,
			"outbounds": autoNodes,
			"url":       "https://www.gstatic.com/generate_204",
			"interval":  "3m",
			"tolerance": 50,
		},
		clientSelector(clientGroupMedia, []string{clientGroupProxy, clientGroupAuto, clientGroupDirect}, nodeTags),
		clientSelector(clientGroupTelegram, []string{clientGroupProxy, clientGroupDirect}, nodeTags),
		clientSelector(clientGroupMicrosoft, []string{clientGroupDirect, clientGroupProxy}, nodeTags),
		clientSelector(clientGroupApple, []string{clientGroupProxy, clientGroupDirect}, nodeTags),
		clientSelector(clientGroupGoogleFCM, []string{clientGroupProxy, clientGroupDirect, clientGroupAuto}, nodeTags),
		clientSelector(clientGroupDirect, []string{clientOutboundDirect, clientGroupProxy, clientGroupAuto}, nodeTags),
		clientSelector(clientGroupReject, []string{clientOutboundReject, clientOutboundDirect}, nil),
		clientSelector(clientGroupClean, []string{clientOutboundReject, clientOutboundDirect}, nil),
		clientSelector(clientGroupFinal, []string{clientGroupProxy, clientGroupDirect, clientGroupAuto}, nodeTags),
	}
	outbounds = append(outbounds, nodes.Outbounds...)
	outbounds = append(outbounds,
		map[string]any{"type": "block", "tag": clientOutboundReject},
		map[string]any{"type": "direct", "tag": clientOutboundDirect},
	)

	resolveRule := map[string]any{"action": "resolve"}
	if version.ReleaseChannel == "test" {
		resolveRule["route_only"] = true
	}
	prefixRules := []map[string]any{
		{"action": "sniff"},
		{
			"type":   "logical",
			"mode":   "or",
			"action": "hijack-dns",
			"rules": []map[string]any{
				{"protocol": "dns"},
				{"port": 53},
			},
		},
		resolveRule,
		{"clash_mode": "全局代理", "action": "route", "outbound": clientGroupGlobal},
		{"clash_mode": "直接连接", "action": "route", "outbound": clientOutboundDirect},
	}
	rules := append([]map[string]any{}, prefixRules...)
	rules = append(rules, clientRegionalRules()...)
	sets := clientRegionalRuleSets(settings)
	dnsRules := clientDNSRules()
	rules = append(rules, map[string]any{
		"action":     "route",
		"clash_mode": "规则判定",
		"outbound":   clientGroupFinal,
	})

	dns := map[string]any{
		"servers": []map[string]any{
			{
				"tag":         "remote",
				"type":        "https",
				"server":      "1.1.1.1",
				"server_port": 443,
				"path":        "/dns-query",
				"detour":      clientGroupAuto,
				"tls": map[string]any{
					"enabled":     true,
					"server_name": "cloudflare-dns.com",
				},
			},
			{
				"tag":         "local",
				"type":        "https",
				"server":      "223.5.5.5",
				"server_port": 443,
				"path":        "/dns-query",
				"tls": map[string]any{
					"enabled":     true,
					"server_name": "dns.alidns.com",
				},
			},
			{
				"tag":         "remote-global",
				"type":        "https",
				"server":      "1.1.1.1",
				"server_port": 443,
				"path":        "/dns-query",
				"detour":      clientGroupGlobal,
				"tls": map[string]any{
					"enabled":     true,
					"server_name": "cloudflare-dns.com",
				},
			},
			{
				"tag":         "remote-cn",
				"type":        "https",
				"server":      "8.8.8.8",
				"server_port": 443,
				"path":        "/dns-query",
				"detour":      clientGroupAuto,
				"tls": map[string]any{
					"enabled":     true,
					"server_name": "dns.google",
				},
			},
		},
		"final":           "remote",
		"optimistic":      true,
		"reverse_mapping": true,
	}
	if len(dnsRules) > 0 {
		dns["rules"] = dnsRules
	}

	route := map[string]any{
		"auto_detect_interface":   true,
		"default_domain_resolver": "local",
		"default_http_client":     clientHTTPClient,
		"final":                   clientGroupFinal,
		"rules":                   rules,
	}
	if len(sets) > 0 {
		route["rule_set"] = sets
	}

	cfg := map[string]any{
		"log": map[string]any{
			"level":     "warn",
			"timestamp": true,
		},
		"dns": dns,
		"experimental": map[string]any{
			"cache_file": map[string]any{
				"enabled":      true,
				"store_dns":    true,
				"store_fakeip": false,
			},
			"clash_api": map[string]any{
				"default_mode": "规则判定",
			},
		},
		"http_clients": []map[string]any{
			{
				"tag":             clientHTTPClient,
				"engine":          "go",
				"detour":          clientGroupFinal,
				"domain_resolver": "local",
			},
		},
		"inbounds": []map[string]any{
			{
				"type":         "tun",
				"tag":          "tun-in",
				"address":      []string{"172.19.0.1/30", "fdfe:dcba:9876::1/126"},
				"auto_route":   true,
				"strict_route": true,
			},
			{
				"type":        "mixed",
				"tag":         "mixed-in",
				"listen":      "127.0.0.1",
				"listen_port": 7890,
			},
		},
		"outbounds": outbounds,
		"route":     route,
	}
	if len(nodes.Endpoints) > 0 {
		cfg["endpoints"] = nodes.Endpoints
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}
