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
	AllExits bool     `json:"all_exits,omitempty"`
	Name     string   `json:"name"`
	Members  []string `json:"members"`
	Matches  []string `json:"matches"`
	RuleSets []string `json:"rule_sets,omitempty"`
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
	targets := []string{"direct", serverReject}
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

func importedServerEligible(imp ImportedNode) bool {
	if imp.Tag == "" || len(imp.Outbounds) == 0 {
		return false
	}
	for _, o := range imp.Outbounds {
		if typ, _ := o["type"].(string); typ == "" || IsClientEndpointType(typ) {
			return false
		}
	}
	return true
}

// ImportedTagInUse includes ShadowTLS detours, which are never routing targets.
func ImportedTagInUse(imports []ImportedNode, tag string, server bool) bool {
	for _, imp := range imports {
		if server && !importedServerEligible(imp) {
			continue
		}
		if imp.Tag == tag || len(imp.Outbounds) > 1 && imp.Tag+"-1" == tag {
			return true
		}
	}
	return false
}

func ServerTargetsForCluster(sources []Source, cc ClusterCompile) []string {
	targets := ServerTargets(sources, cc.Exits...)
	seen := make(map[string]bool, len(targets))
	for _, t := range targets {
		seen[t] = true
	}
	for _, imp := range cc.Imported {
		if !importedServerEligible(imp) || seen[imp.Tag] {
			continue
		}
		targets = append(targets, imp.Tag)
		seen[imp.Tag] = true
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
		ruleSets := make([]string, 0, len(g.RuleSets))
		seenRuleSets := map[string]bool{}
		for _, id := range g.RuleSets {
			_, external := ExternalRuleID(id)
			if _, ok := ruleSetPreset(id); (ok || external) && !seenRuleSets[id] {
				ruleSets = append(ruleSets, id)
				seenRuleSets[id] = true
			}
		}
		if len(g.Matches) == 0 && len(ruleSets) == 0 {
			continue
		}
		out.Groups = append(out.Groups, RouteGroup{
			AllExits: g.AllExits,
			Name:     g.Name,
			Members:  members,
			Matches:  append([]string(nil), g.Matches...),
			RuleSets: ruleSets,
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
	remote, reject         bool
}

func (r Routing) compile(targets []string, root string) (compiledRouting, error) {
	var c compiledRouting
	if len(r.Groups) > 32 {
		return c, ErrRouting
	}
	allowed := map[string]bool{}
	for _, t := range targets {
		allowed[t] = true
	}
	c.reject = r.Final == serverReject
	external := map[string]bool{}
	names := map[string]bool{}
	total := 0
	for _, g := range r.Groups {
		if !validLabel(g.Name) || names[g.Name] || allowed[g.Name] || len(g.Members) == 0 || len(g.Members) > 64 ||
			len(g.Matches) == 0 && len(g.RuleSets) == 0 || len(g.RuleSets) > 32 {
			return c, ErrRouting
		}
		names[g.Name] = true
		seen := map[string]bool{}
		for _, tag := range g.Members {
			if !allowed[tag] || seen[tag] {
				return c, ErrRouting
			}
			seen[tag] = true
			if tag == serverReject {
				c.reject = true
			}
		}
		total += len(g.Matches) + len(g.RuleSets)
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
		// Resolve optional Dashboard choices at compile time. Removing a
		// source must not leave a dangling reference in a saved rule.
		members := g.Members
		if g.AllExits {
			members = append([]string(nil), g.Members...)
			for _, target := range targets {
				if !seen[target] {
					members = append(members, target)
					seen[target] = true
					if target == serverReject {
						c.reject = true
					}
				}
			}
		}
		c.selectors = append(c.selectors, map[string]any{"type": "selector", "tag": g.Name, "outbounds": members, "default": members[0]})
		if len(matches) > 0 {
			set := "policy-" + g.Name
			c.sets = append(c.sets, map[string]any{"type": "inline", "tag": set, "rules": matches})
			c.rules = append(c.rules, map[string]any{"rule_set": set, "action": "route", "outbound": g.Name})
		}
		seenRuleSets := map[string]bool{}
		for _, id := range g.RuleSets {
			if key, ok := ExternalRuleID(id); ok {
				if seenRuleSets[key] {
					return c, ErrRouting
				}
				seenRuleSets[key] = true
				tag := ruleSetTagPrefix + key
				if !external[key] {
					if len(external) >= 32 {
						return c, ErrRouting
					}
					external[key] = true
					path, _ := ExternalRulePath(root, id)
					c.sets = append(c.sets, map[string]any{"type": "local", "format": "binary", "tag": tag, "path": path})
				}
				c.rules = append(c.rules, map[string]any{"rule_set": tag, "action": "route", "outbound": g.Name})
				continue
			}
			for _, part := range ruleSetParts(id) {
				preset, ok := ruleSetPreset(part)
				if !ok || seenRuleSets[preset.ID] {
					return c, ErrRouting
				}
				seenRuleSets[preset.ID] = true
				tag := ruleSetTagPrefix + preset.ID
				if !c.remoteSet(tag) {
					set := clientRemoteRuleSet(tag, preset.URL)
					set["initial_path"] = preset.initialPath(root)
					c.sets = append(c.sets, set)
				}
				c.remote = true
				c.rules = append(c.rules, map[string]any{"rule_set": tag, "action": "route", "outbound": g.Name})
			}
		}
	}
	if r.Final != "" && !allowed[r.Final] && !names[r.Final] {
		return c, ErrRouting
	}
	return c, nil
}
func (r Routing) Validate(targets []string) error {
	_, err := r.compile(targets, "")
	return err
}

func (r Routing) Clone() Routing {
	if len(r.Groups) == 0 {
		return Routing{Final: r.Final}
	}
	groups := make([]RouteGroup, len(r.Groups))
	for i, g := range r.Groups {
		g.Members = append([]string(nil), g.Members...)
		g.Matches = append([]string(nil), g.Matches...)
		g.RuleSets = append([]string(nil), g.RuleSets...)
		groups[i] = g
	}
	return Routing{Groups: groups, Final: r.Final}
}

func (c *compiledRouting) remoteSet(tag string) bool {
	for _, set := range c.sets {
		if set["tag"] == tag {
			return true
		}
	}
	return false
}

// ClientRouting is retained only for state-file and cluster wire compatibility.
// Client subscriptions always use the fixed ACL4SSR template; legacy values
// are ignored and normalized away.
type ClientRouting struct {
	Routing
	DisableRegional bool `json:"disable_regional,omitempty"`
}

func (r ClientRouting) Clone() ClientRouting { r.Routing = r.Routing.Clone(); return r }

// NormalizeClientRouting clears legacy editable client routing from draft and
// live state so it cannot appear as pending work or affect subscriptions.
func NormalizeClientRouting(st *State) {
	if st == nil {
		return
	}
	st.ClientRouting = ClientRouting{}
	st.LiveClientRouting = ClientRouting{}
}
