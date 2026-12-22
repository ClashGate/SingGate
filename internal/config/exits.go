package config

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"
	"unicode"
)

const MaxImport = 512 << 10

var ErrImport = errors.New("invalid or unsupported outbound data")

// A source owns one immutable snapshot. URLs never enter the compiled config.
type Source struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	URL   string `json:"url,omitempty"`
	Nodes []Exit `json:"nodes"`
}

// Explicit schema excludes file paths, dial overrides and insecure TLS options.
type Exit struct {
	Type     string      `json:"type"`
	Tag      string      `json:"tag"`
	Server   string      `json:"server"`
	Port     uint16      `json:"server_port"`
	Version  ExitVersion `json:"version,omitempty"`
	Username string      `json:"username,omitempty"`
	Password string      `json:"password,omitempty"`
	UUID     string      `json:"uuid,omitempty"`
	CC       string      `json:"congestion_control,omitempty"`
	Relay    string      `json:"udp_relay_mode,omitempty"`
	Zero     bool        `json:"zero_rtt_handshake,omitempty"`
	TLS      *ExitTLS    `json:"tls,omitempty"`
	raw      json.RawMessage
}

type ExitVersion string

func (v *ExitVersion) UnmarshalJSON(data []byte) error {
	var text string
	if json.Unmarshal(data, &text) == nil {
		*v = ExitVersion(text)
		return nil
	}
	var number json.Number
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&number); err != nil {
		return err
	}
	*v = ExitVersion(number.String())
	return nil
}

type ExitTLS struct {
	Enabled bool     `json:"enabled"`
	Name    string   `json:"server_name,omitempty"`
	ALPN    []string `json:"alpn,omitempty"`
	UTLS    *struct {
		Enabled     bool   `json:"enabled"`
		Fingerprint string `json:"fingerprint"`
	} `json:"utls,omitempty"`
}

func validLabel(s string) bool {
	return len(s) > 0 && len(s) <= 128 && strings.TrimSpace(s) == s && strings.IndexFunc(s, unicode.IsControl) < 0
}

// MarshalJSON keeps the original native sing-box fields for imported exits.
// Existing in-memory structs without raw data retain the typed representation.
func (n Exit) MarshalJSON() ([]byte, error) {
	if len(n.raw) > 0 {
		return append([]byte(nil), n.raw...), nil
	}
	type plain Exit
	return json.Marshal(plain(n))
}

func (n *Exit) UnmarshalJSON(data []byte) error {
	type plain Exit
	var value plain
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	*n = Exit(value)
	n.raw = append([]byte(nil), data...)
	return nil
}

func (n Exit) valid() bool {
	if !validLabel(n.Tag) || n.Tag == "direct" || n.Tag == serverReject || n.Port == 0 {
		return false
	}
	if len(n.Server) == 0 || len(n.Server) > 253 || strings.IndexFunc(n.Server, unicode.IsControl) >= 0 || strings.ContainsAny(n.Server, " /@?#\\\r\n\t") || strings.Contains(n.Server, ":") && net.ParseIP(n.Server) == nil {
		return false
	}
	if len(n.raw) > 0 {
		return validNativeExit(n.raw)
	}
	if n.TLS != nil && !n.TLS.Enabled {
		return false
	}
	if n.Type == "socks" && n.Version != "" && n.Version != "5" && n.Version != "4" && n.Version != "4a" {
		return false
	}
	if n.Type != "tuic" && (n.UUID != "" || n.CC != "" || n.Relay != "" || n.Zero) {
		return false
	}
	switch n.Type {
	case "naive":
		return n.TLS != nil && n.Username != "" && n.Password != ""
	case "http", "socks":
		return (n.Type == "http" || n.TLS == nil) && (n.Username == "") == (n.Password == "")
	case "tuic", "anytls", "hysteria2":
		return n.TLS != nil && n.Username == "" && n.Password != "" && (n.Type != "tuic" || n.UUID != "")
	}
	return false
}
func parseLink(line string) (Exit, error) {
	return parseShareLink(line)
}

func parseLegacyLink(line string) (Exit, error) {
	u, e := url.Parse(line)
	if e != nil || u.User == nil || u.Path != "" && u.Path != "/" {
		return Exit{}, ErrImport
	}
	port, e := strconv.ParseUint(u.Port(), 10, 16)
	if e != nil {
		return Exit{}, ErrImport
	}
	q, e := url.ParseQuery(u.RawQuery)
	if e != nil {
		return Exit{}, ErrImport
	}
	for k, v := range q {
		if len(v) != 1 || k != "sni" && k != "alpn" && k != "congestion_control" && k != "udp_relay_mode" {
			return Exit{}, ErrImport
		}
	}
	n := Exit{Type: u.Scheme, Server: u.Hostname(), Tag: u.Fragment, Port: uint16(port), Password: u.User.Username(), TLS: &ExitTLS{Enabled: true, Name: q.Get("sni")}, CC: q.Get("congestion_control"), Relay: q.Get("udp_relay_mode")}
	if n.Tag == "" {
		n.Tag = u.Host
	}
	if n.Type == "hy2" {
		n.Type = "hysteria2"
	}
	if n.Type != "tuic" && n.Type != "hysteria2" && n.Type != "anytls" {
		return Exit{}, ErrImport
	}
	if p, ok := u.User.Password(); ok {
		if n.Type != "tuic" {
			return Exit{}, ErrImport
		}
		n.UUID, n.Password = n.Password, p
	}
	if a := q.Get("alpn"); a != "" {
		n.TLS.ALPN = strings.Split(a, ",")
	}
	return n, nil
}

// ParseExits accepts native objects, arrays, full subscriptions or share links.
func ParseExits(raw string) ([]Exit, error) {
	if len(raw) > MaxImport {
		return nil, ErrImport
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, ErrImport
	}
	if !strings.ContainsAny(raw, "[{:") && strings.IndexByte(raw, '\n') < 0 && strings.IndexByte(raw, '\r') < 0 {
		b, e := base64.RawStdEncoding.DecodeString(strings.TrimRight(raw, "="))
		if e != nil {
			return nil, ErrImport
		}
		raw = strings.TrimSpace(string(b))
	}
	var nodes []Exit
	if strings.HasPrefix(raw, "{") || strings.HasPrefix(raw, "[") {
		var parts []json.RawMessage
		fullConfig := false
		if raw[0] == '{' {
			var doc struct {
				Outbounds json.RawMessage `json:"outbounds"`
			}
			if json.Unmarshal([]byte(raw), &doc) != nil {
				return nil, ErrImport
			}
			if doc.Outbounds == nil {
				parts = []json.RawMessage{[]byte(raw)}
			} else {
				fullConfig = true
				raw = string(doc.Outbounds)
			}
		}
		if parts == nil && json.Unmarshal([]byte(raw), &parts) != nil {
			return nil, ErrImport
		}
		if len(parts) > 260 {
			return nil, ErrImport
		}
		for _, p := range parts {
			var fields map[string]any
			if json.Unmarshal(p, &fields) != nil {
				if fullConfig {
					continue
				}
				return nil, ErrImport
			}
			kind, _ := fields["type"].(string)
			switch kind {
			case "selector", "urltest", "direct", "block":
				continue
			}
			n, err := parseExitObject(p)
			if err != nil {
				// A complete sing-box config may also contain outbound types
				// that cannot safely be imported as a server exit.
				if fullConfig {
					continue
				}
				return nil, ErrImport
			}
			nodes = append(nodes, n)
		}
	} else {
		for _, line := range strings.Split(raw, "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			n, e := parseLink(line)
			if e != nil || !n.valid() || len(nodes) >= 256 {
				return nil, ErrImport
			}
			nodes = append(nodes, n)
		}
	}
	if !ValidSources([]Source{{Name: "import", Nodes: nodes}}) {
		return nil, ErrImport
	}
	return nodes, nil
}

func ValidSources(sources []Source) bool {
	names, tags := map[string]bool{}, map[string]bool{}
	for _, s := range sources {
		if !validLabel(s.Name) || names[s.Name] || len(s.Nodes) == 0 || len(s.Nodes) > 256 {
			return false
		}
		names[s.Name] = true
		for _, n := range s.Nodes {
			if tags[n.Tag] || !n.valid() {
				return false
			}
			tags[n.Tag] = true
		}
	}
	b, _ := json.Marshal(sources)
	return len(tags) <= 512 && len(sources) <= 128 && len(b) <= 2<<20
}
