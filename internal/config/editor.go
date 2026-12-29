package config

import (
	"encoding/json"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// Only panel-owned draft fields belong here. Never start from the compiled file:
// it also contains peer nodes, generated secrets and management listeners.
type serverEditor struct {
	Inbounds  []editorInbound `json:"inbounds"`
	Outbounds []editorExit    `json:"outbounds"`
	Route     editorRoute     `json:"route"`
	Log       *fragmentLog    `json:"log,omitempty"`
	DNS       *fragmentDNS    `json:"dns,omitempty"`
}

type editorInbound struct {
	ID             string       `json:"id"`
	Type           ProtocolKind `json:"type"`
	Tag            string       `json:"tag"`
	Port           int          `json:"listen_port,omitempty"`
	SNI            string       `json:"sni,omitempty"`
	WSHost         string       `json:"ws_host,omitempty"`
	WSPath         string       `json:"ws_path,omitempty"`
	CC             string       `json:"congestion_control,omitempty"`
	Obfs           string       `json:"obfs,omitempty"`
	BBR            string       `json:"bbr_profile,omitempty"`
	Masquerade     string       `json:"masquerade,omitempty"`
	Fingerprint    string       `json:"client_fingerprint,omitempty"`
	Network        string       `json:"network,omitempty"`
	TunnelProtocol string       `json:"tunnel_protocol,omitempty"`
}

type editorExit struct {
	ID         string `json:"id"`
	Type       string `json:"type"`
	Tag        string `json:"tag"`
	Server     string `json:"server"`
	Port       uint16 `json:"server_port"`
	ServerName string `json:"server_name,omitempty"`
}

type editorRoute struct {
	Rules []RouteGroup `json:"rules"`
	Final string       `json:"final,omitempty"`
	// Only present for old custom rules that predate shared panel drafts.
	Prepend []customRule `json:"prepend,omitempty"`
}

func inboundFields(n Inbound) editorInbound {
	return editorInbound{ID: n.ID, Type: n.Kind, Tag: n.Name, Port: n.Port, SNI: n.SNI,
		WSHost: n.WSHost, WSPath: n.WSPath, CC: n.CongestionControl, Obfs: n.Obfs, BBR: n.BBRProfile,
		Masquerade: n.Masquerade, Fingerprint: n.ClientFingerprint, Network: n.Network, TunnelProtocol: n.TunnelProtocol}
}

func editorExitFields(src Source, i int) editorExit {
	n := src.Nodes[i]
	v := editorExit{ID: src.ID + "/" + strconv.Itoa(i), Type: n.Type, Tag: n.Tag, Server: n.Server, Port: n.Port}
	if n.TLS != nil {
		v.ServerName = n.TLS.Name
	}
	return v
}

func reservedRelay(tag string) bool {
	return tag == "cluster-in" || strings.Contains(tag, "|Cluster")
}

func localMembers(members, targets []string) []string {
	var visible []string
	for _, m := range members {
		if !reservedRelay(m) && slices.Contains(targets, m) {
			visible = append(visible, m)
		}
	}
	return visible
}

func defaultEditorLog() *fragmentLog { return &fragmentLog{Level: "warn", Timestamp: BoolPtr(true)} }
func defaultEditorDNS() *fragmentDNS { return &fragmentDNS{Final: "local"} }

func (r editorRoute) hasTarget(targets []string, name string) bool {
	return !reservedRelay(name) && (slices.Contains(targets, name) || slices.ContainsFunc(r.Rules, func(g RouteGroup) bool { return g.Name == name }))
}

func editorFor(st State) (serverEditor, error) {
	d := serverEditor{Inbounds: []editorInbound{}, Outbounds: []editorExit{}, Route: editorRoute{Rules: []RouteGroup{}}}
	for _, n := range st.Inbounds {
		if !reservedRelay(n.Name) {
			d.Inbounds = append(d.Inbounds, inboundFields(n))
		}
	}
	for _, src := range st.Sources {
		for i, n := range src.Nodes {
			if !reservedRelay(n.Tag) {
				d.Outbounds = append(d.Outbounds, editorExitFields(src, i))
			}
		}
	}
	targets := ServerTargets(st.Sources)
	for _, g := range st.Routing.Groups {
		if reservedRelay(g.Name) {
			continue
		}
		g.Members = localMembers(g.Members, targets)
		if len(g.Members) == 0 {
			continue
		}
		if len(g.Matches) == 0 {
			g.Matches = []string{}
		}
		d.Route.Rules = append(d.Route.Rules, g)
	}
	final := st.Routing.Final
	if final == "" {
		final = "direct"
	}
	if d.Route.hasTarget(targets, final) {
		d.Route.Final = final
	}
	raw := st.Settings.LiveFragment
	if st.CustomDraft != nil {
		raw = *st.CustomDraft
	}
	if raw != "" {
		var f fragment
		if err := json.Unmarshal([]byte(raw), &f); err != nil {
			return d, ErrCustom
		}
		if f.Route != nil {
			d.Route.Prepend = f.Route.Rules
			// A legacy single-target rule maps to a panel selector with one member.
			// Keep the original override if conversion would change selector semantics
			// or exceed the panel limits.
			if groups, ok := legacyGroups(st, f.Route.Rules); ok && len(d.Route.Rules) == len(st.Routing.Groups) {
				d.Route.Rules = append(groups, d.Route.Rules...)
				d.Route.Prepend = nil
			}
			if f.Route.Final != "" {
				d.Route.Final = f.Route.Final
			}
		}
		d.Log, d.DNS = f.Log, f.DNS
	}
	if d.Log == nil {
		d.Log = defaultEditorLog()
	}
	if d.DNS == nil {
		d.DNS = defaultEditorDNS()
	}
	return d, nil
}

func legacyGroups(st State, rules []customRule) ([]RouteGroup, bool) {
	if len(rules) == 0 || len(rules)+len(st.Routing.Groups) > 32 {
		return nil, false
	}
	targets := ServerTargets(st.Sources)
	total := len(rules)
	for _, g := range st.Routing.Groups {
		total += len(g.Matches) + len(g.RuleSets)
	}
	if total > 1024 {
		return nil, false
	}
	var groups []RouteGroup
	for i, rule := range rules {
		name := "Custom " + strconv.Itoa(i+1)
		if !slices.Contains(targets, rule.Outbound) || reservedRelay(rule.Outbound) ||
			slices.Contains(targets, name) || ImportedTagInUse(st.ImportedNodes, name, true) ||
			slices.ContainsFunc(st.Routing.Groups, func(g RouteGroup) bool { return g.Name == name }) {
			return nil, false
		}
		match := rule.Suffix
		if rule.Domain != "" {
			match = "=" + rule.Domain
		}
		if rule.Prefix != "" {
			match = rule.Prefix
		}
		groups = append(groups, RouteGroup{Name: name, Members: []string{rule.Outbound}, Matches: []string{match}})
	}
	return groups, true
}

func ServerEditorDocument(st State) (string, error) {
	d, e := editorFor(st)
	if e != nil {
		return "", e
	}
	b, e := json.MarshalIndent(d, "", "  ")
	if e != nil || len(b) > MaxCustom {
		return "", ErrCustom
	}
	return string(b), nil
}

func (v editorInbound) update(st State, i int, cc ClusterCompile, available func(int, []string) bool) error {
	n := st.Inbounds[i]
	if v == inboundFields(n) {
		return nil
	}
	if cc.Inbound != nil && v.Port > 0 && v.Port == cc.Inbound.Port {
		return NewValidationError("port_in_use", map[string]any{"port": v.Port})
	}
	if v.Type != n.Kind || v.ID != n.ID || reservedRelay(v.Tag) || v.Tag == "" || (v.Port == 0) != (n.Port == 0) {
		return ErrCustom
	}
	input := AddInboundInput{
		Kind: string(v.Type), Name: v.Tag, Port: strconv.Itoa(v.Port), SNI: v.SNI,
		WSHost: v.WSHost, ChangeWSHost: v.WSHost != n.WSHost, WSPath: v.WSPath, CongestionControl: v.CC,
		Obfs: v.Obfs, ChangeObfs: v.Obfs != n.Obfs, BBRProfile: v.BBR, ChangeBBRProfile: v.BBR != n.BBRProfile,
		Masquerade: v.Masquerade, ChangeMasquerade: v.Masquerade != n.Masquerade,
		ClientFingerprint: v.Fingerprint, ChangeFingerprint: v.Fingerprint != n.ClientFingerprint,
		Network: v.Network, ChangeNetwork: v.Network != n.Network, TunnelProtocol: v.TunnelProtocol, ChangeTunnelProto: v.TunnelProtocol != n.TunnelProtocol,
	}
	next, e := UpdateInbound(input, st, i, available)
	if e != nil {
		return e
	}
	// A field belonging to another protocol must never be silently ignored.
	if inboundFields(next) != v {
		return ErrCustom
	}
	st.Inbounds[i] = next
	return nil
}

// Patch the stored native JSON rather than rebuilding an outbound from its
// public projection. This preserves credentials and protocol-specific options.
func (v editorExit) update(src Source, i int) error {
	old := editorExitFields(src, i)
	if v == old {
		return nil
	}
	if v.ID != old.ID || v.Type != old.Type || reservedRelay(v.Tag) {
		return ErrImport
	}
	raw, e := json.Marshal(src.Nodes[i])
	if e != nil {
		return ErrImport
	}
	obj, e := decodeJSONNumberMap(raw)
	if e != nil {
		return ErrImport
	}
	obj["tag"], obj["server"], obj["server_port"] = v.Tag, v.Server, v.Port
	if v.ServerName != old.ServerName {
		tls, ok := obj["tls"].(map[string]any)
		if !ok {
			return ErrImport
		}
		if v.ServerName == "" {
			delete(tls, "server_name")
		} else if validServerName(v.ServerName) {
			tls["server_name"] = v.ServerName
		} else {
			return ErrImport
		}
	}
	n, e := parsedExitFromMap(obj)
	if e != nil {
		return e
	}
	src.Nodes[i] = n
	return nil
}

// A membership referring to a peer must survive ordinary edits in place.
// If the group also has local exits, keep the hidden members at their priority.
func restoreMembers(original, local, edited []string) []string {
	var result []string
	for _, m := range original {
		if !slices.Contains(local, m) {
			result = append(result, m)
		} else if len(edited) > 0 {
			result = append(result, edited[0])
			edited = edited[1:]
		}
	}
	return append(result, edited...)
}

func editorRouting(st State, before, after editorRoute, sources []Source, rename map[string]string, cc ClusterCompile) (Routing, error) {
	targets := ServerTargets(sources)
	oldTargets := ServerTargets(st.Sources)
	resolve := func(name string) string {
		if tag, ok := rename[name]; ok {
			return tag
		}
		return name
	}
	r := Routing{Final: resolve(after.Final)}
	if before.Final == "" {
		if after.Final != "" {
			return r, ErrRouting
		}
		r.Final = st.Routing.Final
	} else if r.Final == "direct" && st.Routing.Final == "" {
		r.Final = ""
	}
	for i, g := range after.Rules {
		if len(g.Members) == 0 || reservedRelay(g.Name) || ImportedTagInUse(st.ImportedNodes, g.Name, true) {
			return r, ErrRouting
		}
		for j, m := range g.Members {
			m = resolve(m)
			if reservedRelay(m) || !slices.Contains(targets, m) {
				return r, ErrRouting
			}
			g.Members[j] = m
		}
		after.Rules[i] = g
	}
	if before.Final != "" && r.Final != "" && !after.hasTarget(targets, r.Final) {
		return r, ErrRouting
	}
	r.Groups = after.Rules
	for i, g := range st.Routing.Groups {
		visible := localMembers(g.Members, oldTargets)
		if len(visible) == 0 || reservedRelay(g.Name) {
			r.Groups = slices.Insert(r.Groups, min(i, len(r.Groups)), g)
		} else if len(visible) != len(g.Members) {
			k := slices.IndexFunc(r.Groups, func(x RouteGroup) bool { return x.Name == g.Name })
			if k < 0 {
				return r, ErrRouting
			}
			r.Groups[k].Members = restoreMembers(g.Members, visible, r.Groups[k].Members)
		}
	}
	if err := r.Validate(ServerTargetsForCluster(sources, cc)); err != nil {
		return r, err
	}
	return r.Clone(), nil
}

// RouteGroup omits false and empty optional fields on the wire. Accept their
// explicit JSON forms as well, without relaxing the strict field checks.
func normalizeEditorRules(obj map[string]any) {
	route, _ := obj["route"].(map[string]any)
	rules, _ := route["rules"].([]any)
	for _, value := range rules {
		g, ok := value.(map[string]any)
		if !ok {
			continue
		}
		if g["all_exits"] == false {
			delete(g, "all_exits")
		}
		if sets, ok := g["rule_sets"].([]any); ok && len(sets) == 0 {
			delete(g, "rule_sets")
		}
		if _, ok := g["matches"]; !ok {
			g["matches"] = []any{}
		}
	}
}

// StageServerEditor returns a new draft. No caller-owned state is mutated on
// error. Node creation/deletion stays in the panel's dedicated workflows.
func StageServerEditor(st State, data []byte, cc ClusterCompile, available func(int, []string) bool) (State, error) {
	var d serverEditor
	obj, e := customObject(data)
	normalizeEditorRules(obj)
	if e != nil || !decodeSection(obj, &d) || d.Inbounds == nil || d.Outbounds == nil || d.Route.Rules == nil {
		return st, ErrCustom
	}
	before, e := editorFor(st)
	if e != nil || len(d.Inbounds) != len(before.Inbounds) || len(d.Outbounds) != len(before.Outbounds) {
		return st, ErrCustom
	}
	next := CloneState(st)
	ins := map[string]editorInbound{}
	for _, n := range d.Inbounds {
		ins[n.ID] = n
	}
	for i, n := range st.Inbounds {
		if reservedRelay(n.Name) {
			continue
		}
		v, ok := ins[n.ID]
		if !ok {
			return st, ErrCustom
		}
		if e := v.update(next, i, cc, available); e != nil {
			return st, e
		}
	}
	outs := map[string]editorExit{}
	for _, v := range d.Outbounds {
		outs[v.ID] = v
	}
	rename := map[string]string{}
	oldTargets := ServerTargets(st.Sources)
	for _, src := range next.Sources {
		for i, n := range src.Nodes {
			if reservedRelay(n.Tag) {
				continue
			}
			old := editorExitFields(src, i)
			v, ok := outs[old.ID]
			if !ok {
				return st, ErrImport
			}
			if v.Tag != old.Tag {
				if ImportedTagInUse(st.ImportedNodes, v.Tag, true) || slices.Contains(oldTargets, v.Tag) {
					return st, ErrImport
				}
				rename[old.Tag] = v.Tag
			}
			if e := v.update(src, i); e != nil {
				return st, e
			}
		}
	}
	if !ValidSources(next.Sources) {
		return st, ErrImport
	}
	next.Routing, e = editorRouting(st, before.Route, d.Route, next.Sources, rename, cc)
	if e != nil {
		return st, e
	}
	overrides := fragment{}
	if d.Log != nil && !reflect.DeepEqual(d.Log, defaultEditorLog()) {
		overrides.Log = d.Log
	}
	if d.DNS != nil && !reflect.DeepEqual(d.DNS, defaultEditorDNS()) {
		overrides.DNS = d.DNS
	}
	if len(d.Route.Prepend) > 0 {
		if !reflect.DeepEqual(d.Route.Prepend, before.Route.Prepend) {
			return st, ErrCustom
		}
		for i, r := range d.Route.Prepend {
			if tag, ok := rename[r.Outbound]; ok {
				d.Route.Prepend[i].Outbound = tag
			}
		}
		overrides.Route = &fragmentRoute{Rules: d.Route.Prepend}
	}
	raw, _ := json.Marshal(overrides)
	f, e := ParseFragment(string(raw), next.Sources, next.Routing)
	if e != nil {
		return st, e
	}
	next.CustomDraft = nil
	if st.ManualConfig || f != st.Settings.LiveFragment {
		next.CustomDraft = &f
	}
	return next, nil
}
