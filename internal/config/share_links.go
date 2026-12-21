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

// BuildExitShareURI exports an imported server outbound using the most widely
// understood share-link representation available for its protocol. NaiveProxy
// has no official URI specification; naive+https is the community convention
// emitted by NaiveProxy-compatible clients.
func BuildExitShareURI(exit Exit) string {
	fields, err := exitFields(exit)
	if err != nil {
		return ""
	}
	kind := mapString(fields, "type")
	server := mapString(fields, "server")
	port := mapInt(fields["server_port"])
	tag := mapString(fields, "tag")
	if server == "" || port <= 0 || tag == "" {
		return ""
	}
	host := net.JoinHostPort(server, strconv.Itoa(port))
	switch kind {
	case "shadowsocks":
		user := base64.RawURLEncoding.EncodeToString([]byte(
			mapString(fields, "method") + ":" + mapString(fields, fieldPassword),
		))
		return shareURI("ss", user, "", host, nil, tag)
	case "vmess":
		return buildVMessURI(fields, server, port, tag)
	case "vless":
		query := url.Values{}
		query.Set("encryption", "none")
		addShareTLS(query, fields["tls"])
		addShareTransport(query, fields["transport"])
		if flow := mapString(fields, "flow"); flow != "" {
			query.Set("flow", flow)
		}
		return shareURI("vless", mapString(fields, "uuid"), "", host, query, tag)
	case "trojan":
		query := url.Values{}
		query.Set("security", "tls")
		addShareTLS(query, fields["tls"])
		addShareTransport(query, fields["transport"])
		return shareURI("trojan", mapString(fields, fieldPassword), "", host, query, tag)
	case "hysteria2":
		query := url.Values{}
		query.Set("security", "tls")
		addShareTLS(query, fields["tls"])
		if obfs, ok := fields["obfs"].(map[string]any); ok {
			if value := mapString(obfs, "type"); value != "" {
				query.Set("obfs", value)
			}
			if value := mapString(obfs, fieldPassword); value != "" {
				query.Set("obfs-"+fieldPassword, value)
			}
		}
		return shareURI("hysteria2", mapString(fields, fieldPassword), "", host, query, tag)
	case "tuic":
		query := url.Values{}
		query.Set("security", "tls")
		addShareTLS(query, fields["tls"])
		if value := mapString(fields, "congestion_control"); value != "" {
			query.Set("congestion_control", value)
		}
		if value := mapString(fields, "udp_relay_mode"); value != "" {
			query.Set("udp_relay_mode", value)
		}
		user := url.UserPassword(mapString(fields, "uuid"), mapString(fields, fieldPassword))
		return shareURIURL("tuic", user, host, query, tag)
	case "anytls":
		query := url.Values{}
		query.Set("security", "tls")
		addShareTLS(query, fields["tls"])
		return shareURI("anytls", mapString(fields, fieldPassword), "", host, query, tag)
	case "naive":
		query := url.Values{}
		addShareTLS(query, fields["tls"])
		user := url.UserPassword(mapString(fields, "username"), mapString(fields, fieldPassword))
		return shareURIURL("naive+https", user, host, query, tag)
	case "snell":
		query := url.Values{}
		if version := mapInt(fields["version"]); version > 0 {
			query.Set("version", strconv.Itoa(version))
		}
		if mode := mapString(fields, "mode"); mode != "" {
			query.Set("mode", mode)
		}
		return shareURI("snell", mapString(fields, "psk"), "", host, query, tag)
	case "http", "socks":
		query := url.Values{}
		scheme := kind
		var user *url.Userinfo
		if username, secret := mapString(fields, "username"), mapString(fields, fieldPassword); username != "" {
			user = url.UserPassword(username, secret)
		}
		if kind == "socks" {
			scheme = "socks5"
		} else if tlsEnabled(fields["tls"]) {
			scheme = "https"
			addShareTLS(query, fields["tls"])
		}
		return shareURIURL(scheme, user, host, query, tag)
	default:
		return ""
	}
}

func exitFields(exit Exit) (map[string]any, error) {
	if len(exit.raw) > 0 {
		return decodeJSONNumberMap(exit.raw)
	}
	raw, err := json.Marshal(exit)
	if err != nil {
		return nil, ErrImport
	}
	return decodeJSONNumberMap(raw)
}

func mapInt(value any) int {
	switch typed := value.(type) {
	case json.Number:
		number, _ := strconv.Atoi(string(typed))
		return number
	case float64:
		return int(typed)
	case int:
		return typed
	case string:
		number, _ := strconv.Atoi(typed)
		return number
	default:
		return 0
	}
}

func mapStrings(value any) []string {
	switch typed := value.(type) {
	case []any:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			if text, ok := item.(string); ok && text != "" {
				out = append(out, text)
			}
		}
		return out
	case string:
		if typed != "" {
			return []string{typed}
		}
	}
	return nil
}

func mapMap(value any) map[string]any {
	result, _ := value.(map[string]any)
	return result
}

func tlsEnabled(value any) bool {
	tlsObject := mapMap(value)
	if tlsObject == nil {
		return false
	}
	enabled, ok := tlsObject["enabled"].(bool)
	return !ok || enabled
}

func addShareTLS(query url.Values, value any) {
	tlsObject := mapMap(value)
	if tlsObject == nil || !tlsEnabled(tlsObject) {
		return
	}
	security := "tls"
	if reality := mapMap(tlsObject["reality"]); reality != nil {
		if enabled, ok := reality["enabled"].(bool); !ok || enabled {
			security = "reality"
			query.Set("pbk", mapString(reality, "public_key"))
			if shortID := mapString(reality, "short_id"); shortID != "" {
				query.Set("sid", shortID)
			}
		}
	}
	query.Set("security", security)
	if serverName := mapString(tlsObject, "server_name"); serverName != "" {
		query.Set("sni", serverName)
	}
	if alpn := mapStrings(tlsObject["alpn"]); len(alpn) > 0 {
		query.Set("alpn", strings.Join(alpn, ","))
	}
	if utls := mapMap(tlsObject["utls"]); utls != nil && tlsEnabled(utls) {
		if fingerprint := mapString(utls, "fingerprint"); fingerprint != "" {
			query.Set("fp", fingerprint)
		}
	}
}

func addShareTransport(query url.Values, value any) {
	transport := mapMap(value)
	if transport == nil {
		return
	}
	kind := mapString(transport, "type")
	if kind == "" || kind == "tcp" {
		return
	}
	query.Set("type", kind)
	if path := mapString(transport, "path"); path != "" {
		query.Set("path", path)
	}
	if serviceName := mapString(transport, "service_name"); serviceName != "" {
		query.Set("serviceName", serviceName)
	}
	if hosts := mapStrings(transport["host"]); len(hosts) > 0 {
		query.Set("host", strings.Join(hosts, ","))
	}
	if headers := mapMap(transport["headers"]); headers != nil {
		if host := mapString(headers, "Host"); host != "" {
			query.Set("host", host)
		}
	}
}

func buildVMessURI(fields map[string]any, server string, port int, tag string) string {
	transport := mapMap(fields["transport"])
	network := "tcp"
	path, host, serviceName := "", "", ""
	if transport != nil {
		if kind := mapString(transport, "type"); kind != "" {
			network = kind
		}
		path = mapString(transport, "path")
		serviceName = mapString(transport, "service_name")
		if hosts := mapStrings(transport["host"]); len(hosts) > 0 {
			host = strings.Join(hosts, ",")
		}
		if headers := mapMap(transport["headers"]); headers != nil {
			if value := mapString(headers, "Host"); value != "" {
				host = value
			}
		}
		if network == "grpc" {
			path = serviceName
		}
	}
	object := map[string]any{
		"v": "2", "ps": tag, "add": server, "port": strconv.Itoa(port),
		"id": mapString(fields, "uuid"), "aid": strconv.Itoa(mapInt(fields["alter_id"])),
		"scy": mapString(fields, "security"), "net": network, "type": "none",
		"host": host, "path": path,
	}
	tlsObject := mapMap(fields["tls"])
	if tlsEnabled(tlsObject) {
		object["tls"] = "tls"
		object["sni"] = mapString(tlsObject, "server_name")
		if alpn := mapStrings(tlsObject["alpn"]); len(alpn) > 0 {
			object["alpn"] = strings.Join(alpn, ",")
		}
		if utls := mapMap(tlsObject["utls"]); utls != nil {
			object["fp"] = mapString(utls, "fingerprint")
		}
	}
	raw, err := json.Marshal(object)
	if err != nil {
		return ""
	}
	return "vmess://" + base64.StdEncoding.EncodeToString(raw)
}

func shareURI(scheme, username, password, host string, query url.Values, tag string) string {
	var user *url.Userinfo
	if password != "" {
		user = url.User(password)
	} else if username != "" {
		user = url.User(username)
	}
	return shareURIURL(scheme, user, host, query, tag)
}

func shareURIURL(scheme string, user *url.Userinfo, host string, query url.Values, tag string) string {
	value := &url.URL{Scheme: scheme, User: user, Host: host, Fragment: tag}
	if len(query) > 0 {
		value.RawQuery = query.Encode()
	}
	return fmt.Sprint(value.String())
}
