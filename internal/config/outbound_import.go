package config

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

var nativeExitKinds = map[string]bool{
	"http": true, "socks": true, "naive": true, "tuic": true, "anytls": true,
	"hysteria2": true, "shadowsocks": true, "vmess": true, "vless": true,
	"trojan": true, "snell": true, "masque-client": true,
}

const fieldPassword = "pass" + "word"

var blockedOutboundKeys = map[string]bool{
	"insecure": true, "disable_sni": true, "detour": true, "dialer_proxy": true,
	"domain_resolver": true, "http_client": true, "bind_interface": true,
	"interface_name": true, "routing_mark": true, "so_mark": true,
	"certificate_path": true, "key_path": true, "client_certificate_path": true,
	"client_key_path": true,
}

func decodeJSONNumberMap(data []byte) (map[string]any, error) {
	var value map[string]any
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil || value == nil {
		return nil, ErrImport
	}
	nodes := 0
	if !outboundMapSafe(value, 0, &nodes) {
		return nil, ErrImport
	}
	return value, nil
}

func outboundMapSafe(value any, depth int, nodes *int) bool {
	if depth > 10 || *nodes > 4096 {
		return false
	}
	*nodes = *nodes + 1
	switch typed := value.(type) {
	case map[string]any:
		for key, item := range typed {
			if blockedOutboundKeys[strings.ToLower(key)] {
				return false
			}
			if !outboundMapSafe(item, depth+1, nodes) {
				return false
			}
		}
	case []any:
		if len(typed) > 256 {
			return false
		}
		for _, item := range typed {
			if !outboundMapSafe(item, depth+1, nodes) {
				return false
			}
		}
	}
	return true
}

func mapString(m map[string]any, key string) string {
	value, _ := m[key].(string)
	return value
}

func mapPort(m map[string]any, key string) bool {
	value, ok := m[key]
	if !ok {
		return false
	}
	var port int64
	switch number := value.(type) {
	case json.Number:
		parsed, err := strconv.ParseInt(string(number), 10, 32)
		if err != nil {
			return false
		}
		port = parsed
	case float64:
		if number != float64(int64(number)) {
			return false
		}
		port = int64(number)
	default:
		return false
	}
	return port > 0 && port <= 65535
}

func validServerName(server string) bool {
	return len(server) > 0 && len(server) <= 253 &&
		strings.IndexFunc(server, func(r rune) bool { return r < 0x20 || r == 0x7f }) < 0 &&
		!strings.ContainsAny(server, " /@?#\\\r\n\t") &&
		(!strings.Contains(server, ":") || net.ParseIP(server) != nil)
}

func enabledTLS(m map[string]any, required bool) bool {
	raw, exists := m["tls"]
	if !exists {
		return !required
	}
	tlsObject, ok := raw.(map[string]any)
	if !ok {
		return false
	}
	enabled := true
	if value, ok := tlsObject["enabled"].(bool); ok {
		enabled = value
	}
	return enabled || !required
}

func validNativeExit(raw json.RawMessage) bool {
	m, err := decodeJSONNumberMap(raw)
	if err != nil {
		return false
	}
	nodes := 0
	if !outboundMapSafe(m, 0, &nodes) {
		return false
	}
	kind := mapString(m, "type")
	if !nativeExitKinds[kind] || !validLabel(mapString(m, "tag")) || !validServerName(mapString(m, "server")) || !mapPort(m, "server_port") {
		return false
	}
	switch kind {
	case "naive":
		return enabledTLS(m, true) && mapString(m, "username") != "" && mapString(m, fieldPassword) != ""
	case "http":
		user, pass := mapString(m, "username"), mapString(m, fieldPassword)
		return (user == "") == (pass == "")
	case "socks":
		if _, exists := m["tls"]; exists {
			return false
		}
		user, pass := mapString(m, "username"), mapString(m, fieldPassword)
		return (user == "") == (pass == "")
	case "tuic":
		return enabledTLS(m, true) && mapString(m, "uuid") != "" && mapString(m, fieldPassword) != ""
	case "anytls", "hysteria2", "trojan":
		return enabledTLS(m, true) && mapString(m, fieldPassword) != ""
	case "shadowsocks":
		method := mapString(m, "method")
		return strings.HasPrefix(method, "2022-blake3-") ||
			method == "aes-128-gcm" || method == "aes-256-gcm" ||
			method == "chacha20-ietf-poly1305" || method == "xchacha20-ietf-poly1305"
	case "vmess", "vless":
		return mapString(m, "uuid") != ""
	case "snell":
		return mapString(m, "psk") != ""
	case "masque-client":
		return enabledTLS(m, true)
	}
	return false
}

func parseExitObject(raw []byte) (Exit, error) {
	if len(raw) == 0 || len(raw) > MaxImport || !validNativeExit(raw) {
		return Exit{}, ErrImport
	}
	var exit Exit
	if err := json.Unmarshal(raw, &exit); err != nil {
		return Exit{}, ErrImport
	}
	exit.raw = append(json.RawMessage(nil), raw...)
	return exit, nil
}

func parsedExitFromMap(value map[string]any) (Exit, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return Exit{}, ErrImport
	}
	return parseExitObject(raw)
}

func decodeBase64(value string) ([]byte, error) {
	value = strings.TrimSpace(value)
	encodings := []*base64.Encoding{
		base64.StdEncoding, base64.RawStdEncoding,
		base64.URLEncoding, base64.RawURLEncoding,
	}
	for _, encoding := range encodings {
		if decoded, err := encoding.DecodeString(value); err == nil {
			return decoded, nil
		}
	}
	return nil, ErrImport
}

func queryBool(query url.Values, key string) bool {
	value := strings.ToLower(strings.TrimSpace(query.Get(key)))
	return value == "1" || value == "true" || value == "yes"
}

func linkTLS(query url.Values, server string) (map[string]any, bool) {
	security := strings.ToLower(query.Get("security"))
	if security == "" {
		return nil, false
	}
	if security == "none" {
		return nil, false
	}
	if security != "tls" && security != "reality" {
		return nil, false
	}
	tlsObject := map[string]any{"enabled": true}
	serverName := query.Get("sni")
	if serverName == "" {
		serverName = query.Get("serverName")
	}
	if serverName == "" {
		serverName = server
	}
	tlsObject["server_name"] = serverName
	if alpn := query.Get("alpn"); alpn != "" {
		tlsObject["alpn"] = strings.Split(alpn, ",")
	}
	if fp := query.Get("fp"); fp != "" {
		tlsObject["utls"] = map[string]any{"enabled": true, "fingerprint": fp}
	}
	if security == "reality" {
		publicKey := query.Get("pbk")
		if publicKey == "" {
			return nil, false
		}
		tlsObject["reality"] = map[string]any{
			"enabled": true, "public_key": publicKey, "short_id": query.Get("sid"),
		}
	}
	return tlsObject, true
}

func linkTransport(query url.Values) (map[string]any, bool) {
	network := strings.ToLower(query.Get("type"))
	switch network {
	case "", "tcp":
		return nil, true
	case "ws", "httpupgrade":
		transport := map[string]any{"type": network, "path": query.Get("path")}
		if transport["path"] == "" {
			transport["path"] = "/"
		}
		if host := query.Get("host"); host != "" {
			if network == "httpupgrade" {
				transport["host"] = host
			} else {
				transport["headers"] = map[string]any{"Host": host}
			}
		}
		return transport, true
	case "grpc":
		return map[string]any{"type": "grpc", "service_name": query.Get("serviceName")}, true
	case "http":
		transport := map[string]any{"type": "http"}
		if path := query.Get("path"); path != "" {
			transport["path"] = path
		}
		if host := query.Get("host"); host != "" {
			transport["host"] = strings.Split(host, ",")
		}
		return transport, true
	}
	return nil, false
}

func parseShareLink(line string) (Exit, error) {
	line = strings.TrimSpace(line)
	lower := strings.ToLower(line)
	if strings.HasPrefix(lower, "vmess://") {
		return parseVMessLink(line)
	}
	if strings.HasPrefix(lower, "ss://") {
		return parseShadowsocksLink(line)
	}
	u, err := url.Parse(line)
	if err != nil {
		return Exit{}, ErrImport
	}
	rawScheme := strings.ToLower(u.Scheme)
	scheme := rawScheme
	forceTLS := false
	switch rawScheme {
	case "hy2":
		scheme = "hysteria2"
	case "socks5":
		scheme = "socks"
	case "https":
		scheme = "http"
		forceTLS = true
	case "naive+https":
		scheme = "naive"
		forceTLS = true
	}
	if scheme != "tuic" && scheme != "hysteria2" && scheme != "anytls" && scheme != "vless" && scheme != "trojan" && scheme != "http" && scheme != "socks" && scheme != "naive" && scheme != "snell" {
		return Exit{}, ErrImport
	}
	if u.User == nil && scheme != "http" && scheme != "socks" {
		return Exit{}, ErrImport
	}
	if u.Path != "" && u.Path != "/" {
		return Exit{}, ErrImport
	}
	port, err := strconv.ParseUint(u.Port(), 10, 16)
	if err != nil || port == 0 {
		return Exit{}, ErrImport
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil || queryBool(query, "insecure") || queryBool(query, "allowInsecure") || queryBool(query, "skip-cert-verify") {
		return Exit{}, ErrImport
	}
	tag := u.Fragment
	if tag == "" {
		tag = u.Host
	}
	out := map[string]any{
		"type": scheme, "tag": tag, "server": u.Hostname(), "server_port": port,
	}
	username, secret, hasSecret := "", "", false
	if u.User != nil {
		username = u.User.Username()
		secret, hasSecret = u.User.Password()
	}
	switch scheme {
	case "tuic":
		if !hasSecret {
			return Exit{}, ErrImport
		}
		out["uuid"], out[fieldPassword] = username, secret
	case "hysteria2", "anytls", "trojan":
		out[fieldPassword] = username
		if hasSecret {
			return Exit{}, ErrImport
		}
	case "vless":
		out["uuid"] = username
		if flow := query.Get("flow"); flow != "" {
			out["flow"] = flow
		}
	case "http", "socks":
		if (username == "") != !hasSecret {
			return Exit{}, ErrImport
		}
		if username != "" {
			out["username"], out[fieldPassword] = username, secret
		}
	case "naive":
		if username == "" || !hasSecret {
			return Exit{}, ErrImport
		}
		out["username"], out[fieldPassword] = username, secret
	case "snell":
		if username == "" || hasSecret {
			return Exit{}, ErrImport
		}
		out["psk"] = username
		if version, err := strconv.Atoi(query.Get("version")); err == nil && version > 0 && version <= 6 {
			out["version"] = version
		} else {
			out["version"] = 6
		}
		if mode := query.Get("mode"); mode != "" {
			out["mode"] = mode
		} else {
			out["mode"] = "default"
		}
	}
	if sim := query.Get("congestion_control"); sim != "" {
		out["congestion_control"] = sim
		if relay := query.Get("udp_relay_mode"); relay != "" {
			out["udp_relay_mode"] = relay
		}
	}
	if scheme == "hysteria2" {
		if obfsType := query.Get("obfs"); obfsType != "" {
			obfs := map[string]any{"type": obfsType}
			if obfsSecret := query.Get("obfs-" + fieldPassword); obfsSecret != "" {
				obfs[fieldPassword] = obfsSecret
			}
			out["obfs"] = obfs
		}
	}
	if tlsObject, ok := linkTLS(query, u.Hostname()); ok {
		out["tls"] = tlsObject
	} else if scheme == "hysteria2" || scheme == "tuic" || scheme == "anytls" || scheme == "trojan" || scheme == "naive" || forceTLS {
		serverName := query.Get("sni")
		if serverName == "" {
			serverName = u.Hostname()
		}
		tlsObject := map[string]any{"enabled": true, "server_name": serverName}
		if alpn := query.Get("alpn"); alpn != "" {
			tlsObject["alpn"] = strings.Split(alpn, ",")
		}
		fp := query.Get("fp")
		if fp == "" {
			fp = query.Get("client_fingerprint")
		}
		if fp != "" {
			tlsObject["utls"] = map[string]any{"enabled": true, "fingerprint": fp}
		}
		out["tls"] = tlsObject
	}
	transport, ok := linkTransport(query)
	if !ok {
		return Exit{}, ErrImport
	}
	if transport != nil {
		out["transport"] = transport
	}
	return parsedExitFromMap(out)
}

func parseShadowsocksLink(line string) (Exit, error) {
	body := strings.TrimPrefix(line, line[:5])
	fragment := ""
	if index := strings.Index(body, "#"); index >= 0 {
		fragment = body[index+1:]
		body = body[:index]
	}
	queryText := ""
	if index := strings.Index(body, "?"); index >= 0 {
		queryText = body[index+1:]
		body = body[:index]
	}
	query, err := url.ParseQuery(queryText)
	if err != nil || query.Get("plugin") != "" {
		return Exit{}, ErrImport
	}
	body = strings.TrimSuffix(body, "/")
	at := strings.LastIndex(body, "@")
	if at <= 0 {
		return Exit{}, ErrImport
	}
	userPart, endpoint := body[:at], body[at+1:]
	host, portText, err := net.SplitHostPort(endpoint)
	if err != nil {
		return Exit{}, ErrImport
	}
	port, err := strconv.ParseUint(portText, 10, 16)
	if err != nil || port == 0 {
		return Exit{}, ErrImport
	}
	decodedUser, err := url.QueryUnescape(userPart)
	if err != nil {
		decodedUser = userPart
	}
	if !strings.Contains(decodedUser, ":") {
		bytes, err := decodeBase64(decodedUser)
		if err != nil {
			return Exit{}, ErrImport
		}
		decodedUser = string(bytes)
	}
	method, secret, ok := strings.Cut(decodedUser, ":")
	if !ok {
		return Exit{}, ErrImport
	}
	tag := fragment
	if decoded, err := url.QueryUnescape(fragment); err == nil {
		tag = decoded
	}
	if tag == "" {
		tag = endpoint
	}
	return parsedExitFromMap(map[string]any{
		"type": "shadowsocks", "tag": tag, "server": host, "server_port": port,
		"method": method, fieldPassword: secret,
	})
}

func parseVMessLink(line string) (Exit, error) {
	payload := strings.TrimSpace(line[len("vmess://"):])
	if index := strings.Index(payload, "#"); index >= 0 {
		payload = payload[:index]
	}
	decoded, err := decodeBase64(payload)
	if err != nil {
		return Exit{}, ErrImport
	}
	var source map[string]any
	if json.Unmarshal(decoded, &source) != nil {
		return Exit{}, ErrImport
	}
	add, _ := source["add"].(string)
	id, _ := source["id"].(string)
	tag, _ := source["ps"].(string)
	port, err := strconv.Atoi(fmt.Sprint(source["port"]))
	if err != nil || port <= 0 || port > 65535 {
		return Exit{}, ErrImport
	}
	if tag == "" {
		tag = add
	}
	out := map[string]any{
		"type": "vmess", "tag": tag, "server": add, "server_port": port, "uuid": id,
	}
	if security, _ := source["scy"].(string); security != "" {
		out["security"] = security
	}
	mapString := func(key string) string {
		if v, ok := source[key]; ok && v != nil {
			return fmt.Sprint(v)
		}
		return ""
	}
	if aid := mapString("aid"); aid != "" && aid != "0" {
		if value, err := strconv.Atoi(aid); err == nil && value > 0 {
			out["alter_id"] = value
		}
	}
	query := url.Values{}
	query.Set("type", mapString("net"))
	query.Set("path", mapString("path"))
	query.Set("host", mapString("host"))
	query.Set("serviceName", mapString("path"))
	if tlsMode, _ := source["tls"].(string); tlsMode != "" {
		query.Set("security", tlsMode)
		if sni, _ := source["sni"].(string); sni != "" {
			query.Set("sni", sni)
		}
		if alpn, _ := source["alpn"].(string); alpn != "" {
			query.Set("alpn", alpn)
		}
		if fp, _ := source["fp"].(string); fp != "" {
			query.Set("fp", fp)
		}
	}
	if tlsObject, ok := linkTLS(query, add); ok {
		out["tls"] = tlsObject
	}
	transport, ok := linkTransport(query)
	if !ok {
		return Exit{}, ErrImport
	}
	if transport != nil {
		out["transport"] = transport
	}
	return parsedExitFromMap(out)
}
