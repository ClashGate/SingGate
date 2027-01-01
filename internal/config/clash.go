package config

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/ClashGate/SingGate/internal/version"
)

//go:embed resources/clash.yaml.tpl
var clashYAMLTemplate string

func BoolPtr(v bool) *bool {
	return &v
}

// EvaluateClashCompat reports whether a local inbound protocol and its active options
// can be exported to Clash / Mihomo clients.
func EvaluateClashCompat(inb Inbound) bool {
	switch inb.Kind {
	case ProtoHysteria2:
		// Mihomo supports standard Hysteria2 and Salamander obfuscation, not Gecko.
		return inb.Obfs == "" || inb.Obfs == "salamander"
	case ProtoReality, ProtoTUIC, ProtoAnyTLS, ProtoNaive, ProtoSnell, ProtoShadowTLS,
		ProtoVMessHTTPUpgrade, ProtoVMessWS, ProtoShadowsocks, ProtoMixed,
		ProtoHTTP, ProtoWireGuard, ProtoTailscale:
		return true
	default:
		// sing-box-only protocols are unsupported by Clash / Mihomo.
		return false
	}
}

// InboundClashCompatible returns the stored Clash compatibility flag if present,
// otherwise evaluates it from the inbound's protocol and options.
func InboundClashCompatible(inb Inbound) bool {
	if inb.ClashCompatible != nil {
		return *inb.ClashCompatible
	}
	return EvaluateClashCompat(inb)
}

// EvaluateOutboundsClashCompat reports whether a cluster node's client outbounds
// can be converted into a Clash / Mihomo proxy entry.
func EvaluateOutboundsClashCompat(protocol ProtocolKind, outbounds []map[string]any) bool {
	if len(outbounds) == 0 {
		// Fall back to protocol-level check when only summary metadata is available.
		return EvaluateClashCompat(Inbound{Kind: protocol})
	}
	_, ok := buildClashProxyFromOutbounds("probe", protocol, outbounds)
	return ok
}

// EvaluateImportedClashCompat evaluates Clash / Mihomo compatibility for an imported cluster node.
func EvaluateImportedClashCompat(imp ImportedNode) bool {
	return EvaluateOutboundsClashCompat(imp.Protocol, imp.Outbounds)
}

// ImportedClashCompatible returns the stored Clash compatibility flag if present,
// otherwise evaluates it from the imported node's outbounds.
func ImportedClashCompatible(imp ImportedNode) bool {
	if imp.ClashCompatible != nil {
		return *imp.ClashCompatible
	}
	return EvaluateImportedClashCompat(imp)
}

// BuildClashProxy builds a single Clash / Mihomo YAML proxy object for a local inbound.
// Returns (nil, false) when the inbound is not supported by Clash / Mihomo.
func BuildClashProxy(inb Inbound, settings Settings) (map[string]any, bool) {
	if !EvaluateClashCompat(inb) {
		return nil, false
	}
	if inb.Kind == ProtoTailscale {
		exitNode := ResolveTailscaleExitNode(settings)
		if exitNode == "" {
			return nil, false
		}
		p := map[string]any{
			"name":      inb.Name,
			"type":      "tailscale",
			"exit-node": exitNode,
			"udp":       true,
		}
		if cu := strings.TrimSpace(settings.Tailscale.ControlURL); cu != "" {
			p["control-url"] = cu
		}
		if key := resolveTailscaleAuthKey(inb, settings); key != "" {
			p["auth-key"] = key
		}
		return p, true
	}
	host := BaseDomain(settings)
	if host == "" {
		return nil, false
	}
	switch inb.Kind {
	case ProtoHysteria2:
		p := map[string]any{
			"name":     inb.Name,
			"type":     "hysteria2",
			"server":   host,
			"port":     inb.Port,
			"password": inb.Password,
			"sni":      host,
			"alpn":     []string{"h3"},
		}
		if inb.Obfs == "salamander" && inb.ObfsPassword != "" {
			p["obfs"] = "salamander"
			p["obfs-password"] = inb.ObfsPassword
		}
		return p, true

	case ProtoTUIC:
		cc := inb.CongestionControl
		if cc == "" {
			cc = "bbr"
		}
		return map[string]any{
			"name":                  inb.Name,
			"type":                  "tuic",
			"server":                host,
			"port":                  inb.Port,
			"uuid":                  inb.UUID,
			"password":              inb.Password,
			"sni":                   host,
			"alpn":                  []string{"h3"},
			"congestion-controller": cc,
			"udp-relay-mode":        "native",
			"reduce-rtt":            false,
			"udp":                   true,
		}, true

	case ProtoReality:
		return buildClashProxyFromOutbounds(inb.Name, inb.Kind, BuildClientOutbounds(inb, settings))
	case ProtoAnyTLS:
		p := map[string]any{
			"name":     inb.Name,
			"type":     "anytls",
			"server":   host,
			"port":     inb.Port,
			"password": inb.Password,
			"sni":      host,
			"udp":      true,
		}
		if inb.ClientFingerprint != "" {
			p["client-fingerprint"] = inb.ClientFingerprint
		}
		return p, true

	case ProtoNaive:
		return map[string]any{
			"name":         inb.Name,
			"type":         "naive",
			"server":       host,
			"port":         inb.Port,
			"username":     inb.Username,
			"password":     inb.Password,
			"sni":          host,
			"protocol":     "https",
			"udp":          true,
			"udp-over-tcp": true,
		}, true

	case ProtoSnell:
		return map[string]any{
			"name":    inb.Name,
			"type":    "snell",
			"server":  host,
			"port":    inb.Port,
			"psk":     inb.PSK,
			"version": 6,
			"udp":     true,
		}, true

	case ProtoShadowTLS:
		sni := inb.SNI
		if sni == "" {
			sni = ShadowTLSSNIPool[0]
		}
		fp := inb.ClientFingerprint
		if fp == "" {
			fp = "chrome"
		}
		return map[string]any{
			"name":     inb.Name,
			"type":     "ss",
			"server":   host,
			"port":     inb.Port,
			"cipher":   "aes-256-gcm",
			"password": inb.InnerPassword,
			"udp":      true,
			"plugin":   "shadow-tls",
			"plugin-opts": map[string]any{
				"host":               sni,
				"password":           inb.Password,
				"version":            3,
				"client-fingerprint": fp,
			},
		}, true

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
		wsOpts := map[string]any{
			"path":    wsPath,
			"headers": map[string]any{"Host": targetHost},
		}
		if inb.Kind == ProtoVMessHTTPUpgrade {
			wsOpts["v2ray-http-upgrade"] = true
		}
		return map[string]any{
			"name":               inb.Name,
			"type":               "vmess",
			"server":             targetHost,
			"port":               inb.Port,
			"uuid":               inb.UUID,
			"alterId":            0,
			"cipher":             "auto",
			"tls":                true,
			"servername":         targetHost,
			"client-fingerprint": fp,
			"network":            "ws",
			"ws-opts":            wsOpts,
			"udp":                true,
		}, true

	case ProtoShadowsocks:
		return map[string]any{
			"name":     inb.Name,
			"type":     "ss",
			"server":   host,
			"port":     inb.Port,
			"cipher":   "aes-256-gcm",
			"password": inb.Password,
			"udp":      true,
		}, true

	case ProtoMixed:
		return map[string]any{
			"name":     inb.Name,
			"type":     "socks5",
			"server":   host,
			"port":     inb.Port,
			"username": inb.Username,
			"password": inb.Password,
			"udp":      true,
		}, true

	case ProtoHTTP:
		return map[string]any{
			"name":     inb.Name,
			"type":     "http",
			"server":   host,
			"port":     inb.Port,
			"username": inb.Username,
			"password": inb.Password,
			"tls":      true,
			"sni":      host,
		}, true

	case ProtoWireGuard:
		idx := vpnSubnetIdx(inb)
		p := map[string]any{
			"name":        inb.Name,
			"type":        "wireguard",
			"server":      host,
			"port":        inb.Port,
			"ip":          fmt.Sprintf("10.203.%d.2", idx),
			"ipv6":        fmt.Sprintf("fd00:203:%d::2", idx),
			"private-key": inb.ClientPrivateKey,
			"public-key":  inb.PublicKey,
			"udp":         true,
		}
		if inb.PSK != "" {
			p["pre-shared-key"] = inb.PSK
		}
		return p, true
	}
	return nil, false
}

func jsonIntValue(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, n > 0
	case int64:
		return int(n), n > 0
	case float64:
		return int(n), n == float64(int(n)) && n > 0
	case json.Number:
		parsed, err := strconv.Atoi(string(n))
		return parsed, err == nil && parsed > 0
	default:
		return 0, false
	}
}

func mapObj(m map[string]any, key string) map[string]any {
	v, _ := m[key].(map[string]any)
	return v
}

func mapStrSlice(m map[string]any, key string) []string {
	switch raw := m[key].(type) {
	case []string:
		return raw
	case []any:
		out := make([]string, 0, len(raw))
		for _, item := range raw {
			if s, ok := item.(string); ok && s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func buildClashProxyFromOutbounds(name string, _ ProtocolKind, outbounds []map[string]any) (map[string]any, bool) {
	if name == "" || len(outbounds) == 0 {
		return nil, false
	}
	primary := outbounds[0]
	kind := mapString(primary, "type")
	server := mapString(primary, "server")
	port, hasPort := jsonIntValue(primary["server_port"])
	tlsObj := mapObj(primary, "tls")
	sni := mapString(tlsObj, "server_name")
	if sni == "" {
		sni = server
	}
	fp := mapString(mapObj(tlsObj, "utls"), "fingerprint")

	switch kind {
	case "hysteria2":
		if server == "" || !hasPort {
			return nil, false
		}
		obfs := mapObj(primary, "obfs")
		obfsType := mapString(obfs, "type")
		if obfsType != "" && obfsType != "salamander" {
			return nil, false
		}
		p := map[string]any{
			"name":     name,
			"type":     "hysteria2",
			"server":   server,
			"port":     port,
			"password": mapString(primary, "password"),
			"sni":      sni,
			"alpn":     []string{"h3"},
		}
		if obfsType == "salamander" {
			if pw := mapString(obfs, "password"); pw != "" {
				p["obfs"] = "salamander"
				p["obfs-password"] = pw
			}
		}
		return p, true

	case "tuic":
		if server == "" || !hasPort {
			return nil, false
		}
		cc := mapString(primary, "congestion_control")
		if cc == "" {
			cc = "bbr"
		}
		alpn := mapStrSlice(tlsObj, "alpn")
		if len(alpn) == 0 {
			alpn = []string{"h3"}
		}
		return map[string]any{
			"name":                  name,
			"type":                  "tuic",
			"server":                server,
			"port":                  port,
			"uuid":                  mapString(primary, "uuid"),
			"password":              mapString(primary, "password"),
			"sni":                   sni,
			"alpn":                  alpn,
			"congestion-controller": cc,
			"udp-relay-mode":        "native",
			"reduce-rtt":            false,
			"udp":                   true,
		}, true

	case "vless":
		reality := mapObj(tlsObj, "reality")
		pk, sid := mapString(reality, "public_key"), mapString(reality, "short_id")
		uuid := mapString(primary, "uuid")
		if !hasPort || server == "" || pk == "" || sid == "" || fp == "" || uuid == "" || mapString(primary, "flow") != visionFlow || reality["enabled"] != true || tlsObj["enabled"] != true || primary["transport"] != nil {
			return nil, false
		}
		return map[string]any{"name": name, "type": "vless", "server": server, "port": port, "uuid": uuid,
			"network": "tcp", "flow": visionFlow, "tls": true, "udp": true, "servername": sni, "client-fingerprint": fp,
			"reality-opts": map[string]any{"public-key": pk, "short-id": sid}}, true
	case "anytls":
		if server == "" || !hasPort {
			return nil, false
		}
		p := map[string]any{
			"name":     name,
			"type":     "anytls",
			"server":   server,
			"port":     port,
			"password": mapString(primary, "password"),
			"sni":      sni,
			"udp":      true,
		}
		if fp != "" {
			p["client-fingerprint"] = fp
		}
		return p, true

	case "naive":
		if server == "" || !hasPort {
			return nil, false
		}
		proto := "https"
		if q, ok := primary["quic"].(bool); ok && q {
			proto = "quic"
		}
		p := map[string]any{
			"name":         name,
			"type":         "naive",
			"server":       server,
			"port":         port,
			"sni":          sni,
			"protocol":     proto,
			"udp":          true,
			"udp-over-tcp": true,
		}
		if u := mapString(primary, "username"); u != "" {
			p["username"] = u
		}
		if pw := mapString(primary, "password"); pw != "" {
			p["password"] = pw
		}
		return p, true

	case "snell":
		if server == "" || !hasPort {
			return nil, false
		}
		ver, ok := jsonIntValue(primary["version"])
		if !ok {
			ver = 6
		}
		return map[string]any{
			"name":    name,
			"type":    "snell",
			"server":  server,
			"port":    port,
			"psk":     mapString(primary, "psk"),
			"version": ver,
			"udp":     true,
		}, true

	case "shadowsocks":
		method := mapString(primary, "method")
		password := mapString(primary, "password")
		if method == "" || password == "" {
			return nil, false
		}
		if len(outbounds) >= 2 && mapString(outbounds[1], "type") == "shadowtls" {
			st := outbounds[1]
			stServer := mapString(st, "server")
			stPort, ok := jsonIntValue(st["server_port"])
			if stServer == "" || !ok {
				return nil, false
			}
			stTLS := mapObj(st, "tls")
			stSNI := mapString(stTLS, "server_name")
			if stSNI == "" {
				stSNI = stServer
			}
			stFP := mapString(mapObj(stTLS, "utls"), "fingerprint")
			if stFP == "" {
				stFP = "chrome"
			}
			ver, ok := jsonIntValue(st["version"])
			if !ok {
				ver = 3
			}
			return map[string]any{
				"name":     name,
				"type":     "ss",
				"server":   stServer,
				"port":     stPort,
				"cipher":   method,
				"password": password,
				"udp":      true,
				"plugin":   "shadow-tls",
				"plugin-opts": map[string]any{
					"host":               stSNI,
					"password":           mapString(st, "password"),
					"version":            ver,
					"client-fingerprint": stFP,
				},
			}, true
		}
		if server == "" || !hasPort {
			return nil, false
		}
		return map[string]any{
			"name":     name,
			"type":     "ss",
			"server":   server,
			"port":     port,
			"cipher":   method,
			"password": password,
			"udp":      true,
		}, true

	case "vmess":
		if server == "" || !hasPort {
			return nil, false
		}
		tr := mapObj(primary, "transport")
		trType := mapString(tr, "type")
		if trType != "ws" && trType != "httpupgrade" {
			return nil, false
		}
		wsPath := mapString(tr, "path")
		if wsPath == "" {
			wsPath = "/"
		}
		wsHost := mapString(tr, "host")
		if wsHost == "" {
			wsHost = mapString(mapObj(tr, "headers"), "Host")
		}
		if wsHost == "" {
			wsHost = sni
		}
		wsOpts := map[string]any{
			"path":    wsPath,
			"headers": map[string]any{"Host": wsHost},
		}
		if trType == "httpupgrade" {
			wsOpts["v2ray-http-upgrade"] = true
		}
		p := map[string]any{
			"name":       name,
			"type":       "vmess",
			"server":     server,
			"port":       port,
			"uuid":       mapString(primary, "uuid"),
			"alterId":    0,
			"cipher":     "auto",
			"tls":        true,
			"servername": sni,
			"network":    "ws",
			"ws-opts":    wsOpts,
			"udp":        true,
		}
		if fp != "" {
			p["client-fingerprint"] = fp
		}
		return p, true

	case "socks":
		if server == "" || !hasPort {
			return nil, false
		}
		p := map[string]any{
			"name":   name,
			"type":   "socks5",
			"server": server,
			"port":   port,
			"udp":    true,
		}
		if u := mapString(primary, "username"); u != "" {
			p["username"] = u
		}
		if pw := mapString(primary, "password"); pw != "" {
			p["password"] = pw
		}
		return p, true

	case "http":
		if server == "" || !hasPort {
			return nil, false
		}
		p := map[string]any{
			"name":   name,
			"type":   "http",
			"server": server,
			"port":   port,
			"tls":    true,
			"sni":    sni,
		}
		if u := mapString(primary, "username"); u != "" {
			p["username"] = u
		}
		if pw := mapString(primary, "password"); pw != "" {
			p["password"] = pw
		}
		return p, true

	case "wireguard":
		privKey := mapString(primary, "private_key")
		peers, _ := primary["peers"].([]any)
		var peer map[string]any
		if len(peers) > 0 {
			peer, _ = peers[0].(map[string]any)
		} else if typed, ok := primary["peers"].([]map[string]any); ok && len(typed) > 0 {
			peer = typed[0]
		}
		if peer == nil || privKey == "" {
			return nil, false
		}
		pServer := mapString(peer, "address")
		pPort, ok := jsonIntValue(peer["port"])
		pubKey := mapString(peer, "public_key")
		if pServer == "" || !ok || pubKey == "" {
			return nil, false
		}
		p := map[string]any{
			"name":        name,
			"type":        "wireguard",
			"server":      pServer,
			"port":        pPort,
			"private-key": privKey,
			"public-key":  pubKey,
			"udp":         true,
		}
		for _, addr := range mapStrSlice(primary, "address") {
			ip := strings.SplitN(addr, "/", 2)[0]
			if strings.Contains(ip, ":") {
				p["ipv6"] = ip
			} else if ip != "" {
				p["ip"] = ip
			}
		}
		if psk := mapString(peer, "pre_shared_key"); psk != "" {
			p["pre-shared-key"] = psk
		}
		return p, true
	}
	return nil, false
}

// BuildClashProxyFromImported converts a cluster-imported node into a Clash / Mihomo proxy entry.
func BuildClashProxyFromImported(imp ImportedNode) (map[string]any, bool) {
	if imp.Tag == "" || len(imp.Outbounds) == 0 {
		return nil, false
	}
	return buildClashProxyFromOutbounds(imp.Tag, imp.Protocol, imp.Outbounds)
}

// CompileClientClashConfig renders a single-file ACL4SSR Clash / Mihomo YAML configuration
// from live local inbounds and imported cluster nodes, filtering out Clash-unsupported nodes.
func CompileClientClashConfig(settings Settings, liveInbounds []Inbound, imported ...ImportedNode) ([]byte, error) {
	usedNames := map[string]bool{
		"DIRECT":  true,
		"REJECT":  true,
		"GLOBAL":  true,
		"🚀 节点选择":  true,
		"♻️ 自动选择": true,
		"🌍 国外媒体":  true,
		"📲 电报信息":  true,
		"Ⓜ️ 微软服务": true,
		"🍎 苹果服务":  true,
		"📢 谷歌FCM": true,
		"🎯 全球直连":  true,
		"🛑 全球拦截":  true,
		"🍃 应用净化":  true,
		"🐟 漏网之鱼":  true,
	}

	proxies := make([]map[string]any, 0, len(liveInbounds)+len(imported))
	proxyNames := make([]string, 0, len(liveInbounds)+len(imported))

	for _, inb := range liveInbounds {
		if !InboundClashCompatible(inb) || usedNames[inb.Name] {
			continue
		}
		p, ok := BuildClashProxy(inb, settings)
		if !ok {
			continue
		}
		usedNames[inb.Name] = true
		proxies = append(proxies, p)
		proxyNames = append(proxyNames, inb.Name)
	}

	for _, imp := range imported {
		if !ImportedClashCompatible(imp) || usedNames[imp.Tag] {
			continue
		}
		p, ok := BuildClashProxyFromImported(imp)
		if !ok {
			continue
		}
		usedNames[imp.Tag] = true
		proxies = append(proxies, p)
		proxyNames = append(proxyNames, imp.Tag)
	}

	var proxyLines strings.Builder
	for i, p := range proxies {
		raw, err := json.Marshal(p)
		if err != nil {
			return nil, err
		}
		if i > 0 {
			proxyLines.WriteByte('\n')
		}
		proxyLines.WriteString("  - ")
		proxyLines.Write(raw)
	}

	var nameLines strings.Builder
	for i, n := range proxyNames {
		raw, err := json.Marshal(n)
		if err != nil {
			return nil, err
		}
		if i > 0 {
			nameLines.WriteByte('\n')
		}
		nameLines.WriteString("      - ")
		nameLines.Write(raw)
	}

	var out strings.Builder
	lines := strings.SplitAfter(clashYAMLTemplate, "\n")
	inAutoGroup := false
	for i, line := range lines {
		trimmed := strings.TrimRight(line, "\r\n")
		if trimmed == "proxies:" && i+1 < len(lines) && strings.TrimRight(lines[i+1], "\r\n") == "@@PROXIES@@" && len(proxies) == 0 {
			out.WriteString("proxies: []\n")
			continue
		}
		if trimmed == "@@PROXIES@@" {
			if len(proxies) > 0 {
				out.WriteString(proxyLines.String())
				out.WriteByte('\n')
			}
			continue
		}
		if strings.Contains(trimmed, `name: "♻️ 自动选择"`) {
			inAutoGroup = true
		} else if strings.HasPrefix(trimmed, "  - name: ") || trimmed == "rules:" {
			inAutoGroup = false
		}
		if trimmed == "@@PROXY_NAMES@@" {
			if len(proxyNames) > 0 {
				out.WriteString(nameLines.String())
				out.WriteByte('\n')
			} else if inAutoGroup {
				// url-test group requires at least one member.
				out.WriteString("      - \"DIRECT\"\n")
			}
			continue
		}
		out.WriteString(strings.ReplaceAll(line, "@@VERSION@@", version.Version))
	}
	return []byte(out.String()), nil
}
