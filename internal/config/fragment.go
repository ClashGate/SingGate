package config

import (
	"encoding/json"
	"net/netip"
	"slices"
	"strings"
)

// A fragment has no access to the raw document. Keep this schema closed,
// including nested objects. It is also the portable backup and sync format.
type fragment struct {
	Log   *fragmentLog   `json:"log,omitempty"`
	DNS   *fragmentDNS   `json:"dns,omitempty"`
	Route *fragmentRoute `json:"route,omitempty"`
}

type fragmentLog struct {
	Level     string `json:"level,omitempty"`
	Timestamp *bool  `json:"timestamp,omitempty"`
}

type fragmentDNS struct {
	Servers []struct {
		Type   string `json:"type"`
		Tag    string `json:"tag"`
		Server string `json:"server"`
		Port   uint16 `json:"server_port,omitempty"`
		TLS    *struct {
			ServerName string `json:"server_name"`
		} `json:"tls,omitempty"`
	} `json:"servers,omitempty"`
	Final        string `json:"final,omitempty"`
	Strategy     string `json:"strategy,omitempty"`
	DisableCache *bool  `json:"disable_cache,omitempty"`
}

type fragmentRoute struct {
	Rules []customRule `json:"rules,omitempty"`
	Final string       `json:"final,omitempty"`
}

func ParseFragment(raw string, sources []Source, policy Routing) (string, error) {
	if raw == "" {
		return "", nil
	}
	doc, err := customObject([]byte(raw))
	var f fragment
	if err != nil || !decodeSection(doc, &f) {
		return "", ErrCustom
	}
	if len(doc) == 0 {
		return "", nil
	}
	if l := f.Log; l != nil && !slices.Contains([]string{"", "trace", "debug", "info", "warn", "error", "fatal", "panic"}, l.Level) {
		return "", ErrCustom
	}
	if d := f.DNS; d != nil {
		if len(d.Servers) > 32 || !slices.Contains([]string{"", "ipv4_only", "ipv6_only", "prefer_ipv4", "prefer_ipv6"}, d.Strategy) {
			return "", ErrCustom
		}
		tags := map[string]bool{"local": true}
		for _, s := range d.Servers {
			ip, e := netip.ParseAddr(s.Server)
			if e != nil || ip.Zone() != "" || !validLabel(s.Tag) || tags[s.Tag] || strings.Contains(s.Tag, "|Cluster") || !slices.Contains([]string{"tcp", "udp", "tls", "https"}, s.Type) {
				return "", ErrCustom
			}
			if s.TLS != nil {
				if s.Type != "tls" && s.Type != "https" || s.TLS.ServerName == "" {
					return "", ErrCustom
				}
				if _, err := matchRule("=" + s.TLS.ServerName); err != nil {
					return "", ErrCustom
				}
			}
			tags[s.Tag] = true
		}
		if d.Final != "" && !tags[d.Final] {
			return "", ErrCustom
		}
	}
	if r := f.Route; r != nil {
		// Only panel sources and group names. Never expose or resolve peer tags.
		targets := map[string]bool{"direct": true}
		for _, src := range sources {
			for _, n := range src.Nodes {
				targets[n.Tag] = true
			}
		}
		for _, g := range policy.Groups {
			targets[g.Name] = true
		}
		allowed := func(tag string) bool {
			return targets[tag] && tag != "" && tag != "cluster-in" && !strings.Contains(tag, "|Cluster")
		}
		if len(r.Rules) > 1024 || r.Final != "" && !allowed(r.Final) {
			return "", ErrCustom
		}
		for _, rule := range r.Rules {
			if !allowed(rule.Outbound) || len(rule.Inbound) != 0 || rule.Set != "" || rule.Action != "" && rule.Action != "route" || !rule.valid() {
				return "", ErrCustom
			}
		}
	}
	out, e := json.MarshalIndent(f, "", "  ")
	return string(out), e
}

// Apply only after the compiler has installed its mandatory relay rule.
func mergeFragment(cfg map[string]any, raw string, sources []Source, policy Routing, relay bool) error {
	if raw == "" {
		return nil
	}
	normalized, err := ParseFragment(raw, sources, policy)
	if err != nil || normalized == "" {
		return ErrCustom
	}
	doc, err := customObject([]byte(normalized))
	if err != nil {
		return err
	}
	for k, section := range doc {
		dst := cfg[k].(map[string]any)
		for key, v := range section.(map[string]any) {
			switch key {
			case "servers":
				servers := dst[key].([]map[string]any)
				for _, s := range v.([]any) {
					servers = append(servers, s.(map[string]any))
				}
				dst[key] = servers
			case "rules":
				managed, _ := dst[key].([]map[string]any)
				var rules []map[string]any
				if relay {
					rules = append(rules, managed[0])
					managed = managed[1:]
				}
				for _, r := range v.([]any) {
					rules = append(rules, r.(map[string]any))
				}
				dst[key] = append(rules, managed...)
			default:
				dst[key] = v
			}
		}
	}
	return nil
}
