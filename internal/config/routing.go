package config

import (
	"errors"
	"net/netip"
	"regexp"
	"strings"
)

// Each group is one selector and an inline rule set. Only concrete destinations
// can be members, so a selector cannot reference itself or form a cycle.
type Routing struct {
	Groups []RouteGroup `json:"groups,omitempty"`
	Final  string       `json:"final,omitempty"`
}
type RouteGroup struct {
	Name    string   `json:"name"`
	Members []string `json:"members"`
	Matches []string `json:"matches"`
}

var ErrRouting = errors.New("invalid routing policy")
var domainLabel = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)

func matchRule(value string) (map[string]any, error) {
	if p, err := netip.ParsePrefix(value); err == nil {
		return map[string]any{"ip_cidr": p.Masked().String()}, nil
	}
	domain, exact := strings.CutPrefix(value, "=")
	if len(domain) > 253 || !strings.Contains(domain, ".") {
		return nil, ErrRouting
	}
	if _, err := netip.ParseAddr(domain); err == nil {
		return nil, ErrRouting
	}
	for _, label := range strings.Split(domain, ".") {
		if !domainLabel.MatchString(label) {
			return nil, ErrRouting
		}
	}
	key := "domain_suffix"
	if exact {
		key = "domain"
	}
	return map[string]any{key: strings.ToLower(domain)}, nil
}
func ServerTargets(sources []Source, clusterExits ...ClusterExit) []string {
	targets := []string{"direct"}
	for _, src := range sources {
		for _, node := range src.Nodes {
			targets = append(targets, node.Tag)
		}
	}
	for _, exit := range clusterExits {
		if exit.Tag != "" {
			targets = append(targets, exit.Tag)
		}
	}
	return targets
}

// SanitizeRouting strips references to unavailable targets (e.g. unknown or self |Cluster exits)
// when syncing routing rules to another cluster member.
func SanitizeRouting(r Routing, validTargets []string) Routing {
	allowed := make(map[string]bool, len(validTargets))
	for _, t := range validTargets {
		allowed[t] = true
	}
	out := Routing{}
	groupNames := map[string]bool{}
	for _, g := range r.Groups {
		members := make([]string, 0, len(g.Members))
		for _, m := range g.Members {
			if allowed[m] {
				members = append(members, m)
			}
		}
		if len(members) == 0 {
			continue
		}
		out.Groups = append(out.Groups, RouteGroup{
			Name:    g.Name,
			Members: members,
			Matches: append([]string(nil), g.Matches...),
		})
		groupNames[g.Name] = true
	}
	if r.Final != "" && (allowed[r.Final] || groupNames[r.Final]) {
		out.Final = r.Final
	}
	return out
}

type compiledRouting struct {
	selectors, rules, sets []map[string]any
}

func (r Routing) compile(targets []string) (compiledRouting, error) {
	var c compiledRouting
	if len(r.Groups) > 32 {
		return c, ErrRouting
	}
	allowed := map[string]bool{}
	for _, t := range targets {
		allowed[t] = true
	}
	names := map[string]bool{}
	total := 0
	for _, g := range r.Groups {
		if !validLabel(g.Name) || names[g.Name] || allowed[g.Name] || len(g.Members) == 0 || len(g.Members) > 64 || len(g.Matches) == 0 {
			return c, ErrRouting
		}
		names[g.Name] = true
		seen := map[string]bool{}
		for _, tag := range g.Members {
			if !allowed[tag] || seen[tag] {
				return c, ErrRouting
			}
			seen[tag] = true
		}
		total += len(g.Matches)
		if total > 1024 {
			return c, ErrRouting
		}
		var matches []map[string]any
		for _, value := range g.Matches {
			m, err := matchRule(value)
			if err != nil {
				return c, err
			}
			matches = append(matches, m)
		}
		set := "policy-" + g.Name
		c.selectors = append(c.selectors, map[string]any{"type": "selector", "tag": g.Name, "outbounds": g.Members, "default": g.Members[0]})
		c.sets = append(c.sets, map[string]any{"type": "inline", "tag": set, "rules": matches})
		c.rules = append(c.rules, map[string]any{"rule_set": set, "action": "route", "outbound": g.Name})
	}
	if r.Final != "" && !allowed[r.Final] && !names[r.Final] {
		return c, ErrRouting
	}
	return c, nil
}
func (r Routing) Validate(targets []string) error { _, err := r.compile(targets); return err }

func (r Routing) Clone() Routing {
	if len(r.Groups) == 0 {
		return Routing{Final: r.Final}
	}
	groups := make([]RouteGroup, len(r.Groups))
	for i, g := range r.Groups {
		g.Members = append([]string(nil), g.Members...)
		g.Matches = append([]string(nil), g.Matches...)
		groups[i] = g
	}
	return Routing{Groups: groups, Final: r.Final}
}

// ClientRouting belongs only to generated subscriptions. Keep the original
// regional rules and DNS behavior unless the administrator opts out.
type ClientRouting struct {
	Routing
	DisableRegional bool `json:"disable_regional,omitempty"`
}

func (r ClientRouting) Clone() ClientRouting { r.Routing = r.Routing.Clone(); return r }
func (r ClientRouting) Configured() bool {
	return r.DisableRegional || len(r.Groups) > 0 || r.Final != ""
}
func (r ClientRouting) ValidateClient() error {
	_, _, err := r.compileClient()
	return err
}
func (r ClientRouting) compileClient() (compiledRouting, string, error) {
	publicTargets := []string{"proxy", "direct"}
	if err := r.Validate(publicTargets); err != nil {
		return compiledRouting{}, "", err
	}
	// Node names cannot contain ':'. Namespace selectors to survive node changes.
	policy := r.Routing.Clone()
	for i, g := range policy.Groups {
		for j, member := range g.Members {
			policy.Groups[i].Members[j] = clientClientRoutingTarget(member)
		}
		name := "client:" + g.Name
		if r.Final == g.Name {
			policy.Final = name
		}
		policy.Groups[i].Name = name
	}
	if policy.Final != "" {
		policy.Final = clientClientRoutingTarget(policy.Final)
	}
	c, err := policy.compile([]string{clientGroupProxy, clientOutboundDirect})
	return c, policy.Final, err
}
