package config

import (
	"errors"
	"os"
	"strings"
	"unicode/utf8"
)

const ClusterNodeNameMax = 15

var ErrClusterNodeName = errors.New("invalid local node name")

var reservedClusterNodeNames = map[string]bool{
	"DIRECT": true, "REJECT": true, "REJECT-DROP": true, "PASS": true, "COMPATIBLE": true, "GLOBAL": true,
}

// ValidateClusterNodeName returns the cleaned display name announced to
// cluster members. It is intentionally independent from proxy node names.
func ValidateClusterNodeName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" || utf8.RuneCountInString(name) > ClusterNodeNameMax || hasUnsafeClusterNodeRune(name) ||
		reservedClusterNodeNames[strings.ToUpper(name)] {
		return "", ErrClusterNodeName
	}
	return name, nil
}

func hasUnsafeClusterNodeRune(value string) bool {
	for _, r := range value {
		if r <= 0x1f || r >= 0x7f && r <= 0x9f ||
			r >= 0x200b && r <= 0x200f || r >= 0x2028 && r <= 0x202e ||
			r >= 0x2060 && r <= 0x2064 || r >= 0x2066 && r <= 0x2069 || r == 0xfeff {
			return true
		}
	}
	return false
}

// ValidateLocalClusterNodeName enforces DNS/Tailscale-compatible ASCII names
// for this node (letters, digits, and hyphens; no Chinese or leading/trailing hyphen).
func ValidateLocalClusterNodeName(raw string) (string, error) {
	name, err := ValidateClusterNodeName(raw)
	if err != nil {
		return "", err
	}
	if name[0] == '-' || name[len(name)-1] == '-' {
		return "", ErrClusterNodeName
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-') {
			return "", ErrClusterNodeName
		}
	}
	return name, nil
}

// TailscaleHostnameFromNodeName derives a lowercase DNS-safe Tailscale hostname
// from the configured local node name (falling back to "singgate").
func TailscaleHostnameFromNodeName(settings Settings) string {
	raw, _ := LocalClusterNodeName(settings)
	raw = strings.ToLower(strings.TrimSpace(raw))
	var b strings.Builder
	for _, r := range raw {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		}
		if b.Len() >= ClusterNodeNameMax {
			break
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "singgate"
	}
	return out
}

// LocalClusterNodeName returns the configured name, or a stable hostname-based
// suggestion when the owner has not chosen one yet.
func LocalClusterNodeName(settings Settings) (string, bool) {
	if name, err := ValidateClusterNodeName(settings.NodeName); err == nil {
		return name, true
	}
	host, err := os.Hostname()
	if err != nil {
		return "SingGate", false
	}
	host = strings.ToLower(strings.TrimSpace(strings.Split(host, ".")[0]))
	var b strings.Builder
	for _, r := range host {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			b.WriteRune(r)
		}
		if utf8.RuneCountInString(b.String()) >= ClusterNodeNameMax {
			break
		}
	}
	if name, err := ValidateClusterNodeName(strings.Trim(b.String(), "-_")); err == nil {
		return name, false
	}
	return "SingGate", false
}
