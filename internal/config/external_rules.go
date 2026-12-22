package config

import (
	"crypto/sha256"
	"fmt"
	"net/netip"
	"net/url"
	"path/filepath"
	"strings"
)

// External rule IDs are source URLs. The core sees only a generated local
// filename. DNS answers and redirects are checked separately at download time.
func ExternalRuleID(raw string) (string, bool) {
	if len(raw) > 4096 || !strings.HasPrefix(raw, "https://") || strings.ContainsAny(raw, " \t\r\n#") {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Hostname() == "" || !strings.HasSuffix(strings.ToLower(u.Path), ".srs") {
		return "", false
	}
	if ip, err := netip.ParseAddr(u.Hostname()); err == nil && !IsPublicIP(ip) {
		return "", false
	}
	return fmt.Sprintf("external-%x", sha256.Sum256([]byte(raw))), true
}

func ExternalRulePath(root, raw string) (string, bool) {
	id, ok := ExternalRuleID(raw)
	if !ok {
		return "", false
	}
	return filepath.Join(root, "rule-set-imports", id+".srs"), true
}
