package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
)

// Custom mode edits a redacted native document. Only explicitly reconstructed
// fields reach the core. All other fields come from the trusted live compiler.
const MaxCustom = 4 << 20

var ErrCustom = errors.New("invalid or unsupported custom configuration")

// Reject duplicate keys and deeply nested documents before decoding to maps.
func customValue(d *json.Decoder, depth int) (any, error) {
	if depth > 24 {
		return nil, ErrCustom
	}
	t, err := d.Token()
	if err != nil {
		return nil, ErrCustom
	}
	switch t {
	case json.Delim('{'):
		m := map[string]any{}
		for d.More() {
			key, e := d.Token()
			k, ok := key.(string)
			if e != nil || !ok {
				return nil, ErrCustom
			}
			if _, exists := m[k]; exists {
				return nil, ErrCustom
			}
			v, e := customValue(d, depth+1)
			if e != nil {
				return nil, e
			}
			m[k] = v
		}
		_, err = d.Token()
		return m, err
	case json.Delim('['):
		a := []any{}
		for d.More() {
			v, e := customValue(d, depth+1)
			if e != nil {
				return nil, e
			}
			a = append(a, v)
		}
		_, err = d.Token()
		return a, err
	}
	return t, nil
}
func customObject(raw []byte) (map[string]any, error) {
	if len(raw) > MaxCustom {
		return nil, ErrCustom
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	v, err := customValue(d, 0)
	m, ok := v.(map[string]any)
	if err != nil || !ok || d.Decode(new(any)) != io.EOF {
		return nil, ErrCustom
	}
	return m, nil
}

func maskDocument(x any) {
	switch v := x.(type) {
	case []any:
		for _, item := range v {
			maskDocument(item)
		}
	case map[string]any:
		for key, item := range v {
			switch key {
			case "users", "password", "username", "secret", "uuid", "psk", "api_token", "email", "path", "private_key", "key_path", "certificate_path",
				"token", "origin_ca_key", "auth_key", "pre_shared_key", "key", "client_key":
				v[key] = "[managed]"
			default:
				maskDocument(item)
			}
		}
	}
}
func EditorDocument(raw []byte) ([]byte, error) {
	doc, err := customObject(raw)
	if err != nil {
		return nil, err
	}
	maskDocument(doc)
	return json.MarshalIndent(doc, "", "  ")
}

type customLog struct {
	Level     string `json:"level"`
	Timestamp bool   `json:"timestamp"`
}
type customMatch struct {
	Domain string `json:"domain,omitempty"`
	Suffix string `json:"domain_suffix,omitempty"`
	Prefix string `json:"ip_cidr,omitempty"`
}

func (m customMatch) valid() bool {
	value := m.Suffix
	if m.Domain != "" {
		value = "=" + m.Domain
	}
	if m.Prefix != "" {
		value = m.Prefix
	}
	normalized, e := matchRule(value)
	if e != nil {
		return false
	}
	expected, _ := json.Marshal(m)
	actual, _ := json.Marshal(normalized)
	return bytes.Equal(expected, actual)
}

type customSet struct {
	Type           string        `json:"type"`
	Tag            string        `json:"tag"`
	Format         string        `json:"format,omitempty"`
	URL            string        `json:"url,omitempty"`
	Path           string        `json:"path,omitempty"`
	HTTPClient     string        `json:"http_client,omitempty"`
	UpdateInterval string        `json:"update_interval,omitempty"`
	InitialPath    string        `json:"initial_path,omitempty"`
	Rules          []customMatch `json:"rules,omitempty"`
}
type customRule struct {
	customMatch
	Set      string   `json:"rule_set,omitempty"`
	Inbound  []string `json:"inbound,omitempty"`
	Action   string   `json:"action,omitempty"`
	Outbound string   `json:"outbound"`
}
type customRoute struct {
	Resolver          string       `json:"default_domain_resolver"`
	DefaultHTTPClient string       `json:"default_http_client,omitempty"`
	Final             string       `json:"final"`
	Rules             []customRule `json:"rules,omitempty"`
	Sets              []customSet  `json:"rule_set,omitempty"`
}

func collectCustomTargets(doc map[string]any) []string {
	var targets []string
	for _, section := range []string{"outbounds", "endpoints"} {
		items, _ := doc[section].([]any)
		for _, item := range items {
			obj, _ := item.(map[string]any)
			if tag, _ := obj["tag"].(string); tag != "" && !slices.Contains(targets, tag) {
				targets = append(targets, tag)
			}
		}
	}
	return targets
}

func nonInlineSets(sets []customSet) []customSet {
	var out []customSet
	for _, s := range sets {
		if s.Type != "inline" {
			out = append(out, s)
		}
	}
	return out
}

func (r customRoute) valid(targets []string) bool {
	if r.Resolver != "local" || !slices.Contains(targets, r.Final) || len(r.Sets) > 96 || len(r.Rules) > 1024 {
		return false
	}
	sets := map[string]bool{}
	total := 0
	for _, s := range r.Sets {
		if s.Tag == "" || sets[s.Tag] {
			return false
		}
		if s.Type != "inline" {
			sets[s.Tag] = true
			continue
		}
		total += len(s.Rules)
		if total > 2048 || !validLabel(s.Tag) || len(s.Rules) == 0 ||
			s.Format != "" || s.URL != "" || s.Path != "" || s.HTTPClient != "" || s.UpdateInterval != "" || s.InitialPath != "" {
			return false
		}
		sets[s.Tag] = true
		for _, m := range s.Rules {
			if !m.valid() {
				return false
			}
		}
	}
	for _, rule := range r.Rules {
		if len(rule.Inbound) > 0 || rule.Action != "route" || !slices.Contains(targets, rule.Outbound) {
			return false
		}
		if rule.Set != "" {
			if !sets[rule.Set] || rule.customMatch != (customMatch{}) {
				return false
			}
		} else if !rule.valid() {
			return false
		}
	}
	return true
}

// A canonical round trip also rejects unknown keys, nulls and case aliases.
func decodeSection(v any, dst any) bool {
	b, e := json.Marshal(v)
	if e != nil || json.Unmarshal(b, dst) != nil {
		return false
	}
	result, _ := json.Marshal(dst)
	var normalized any
	return json.Unmarshal(result, &normalized) == nil && reflect.DeepEqual(v, normalized)
}
func CustomCandidate(base, edited []byte) ([]byte, error) {
	trusted, e := customObject(base)
	if e != nil {
		return nil, e
	}
	input, e := customObject(edited)
	if e != nil {
		return nil, e
	}
	masked, _ := customObject(base)
	maskDocument(masked)
	var baseRoute, maskedRoute, route customRoute
	var log customLog
	if !decodeSection(trusted["route"], &baseRoute) || !decodeSection(masked["route"], &maskedRoute) {
		return nil, ErrCustom
	}
	if !decodeSection(input["log"], &log) || !slices.Contains([]string{"warn", "error", "fatal"}, log.Level) || !decodeSection(input["route"], &route) {
		return nil, ErrCustom
	}
	// Compiler-owned default_http_client and non-inline rule sets are read-only.
	if route.DefaultHTTPClient != maskedRoute.DefaultHTTPClient || !reflect.DeepEqual(nonInlineSets(route.Sets), nonInlineSets(maskedRoute.Sets)) {
		return nil, ErrCustom
	}
	targets := collectCustomTargets(trusted)
	exits, _ := trusted["outbounds"].([]any)
	// The first cluster rule is owned by the compiler. It must precede all user rules.
	editable := route
	if hasClusterInbound(trusted) {
		if len(route.Rules) == 0 || !reflect.DeepEqual(route.Rules[0], clusterDirectRule()) {
			return nil, ErrCustom
		}
		editable.Rules = route.Rules[1:]
	}
	if !editable.valid(targets) {
		return nil, ErrCustom
	}
	// Only the preferred member of an existing selector is editable.
	submitted, _ := input["outbounds"].([]any)
	original, _ := masked["outbounds"].([]any)
	if len(submitted) != len(exits) {
		return nil, ErrCustom
	}
	for i, out := range exits {
		obj, _ := out.(map[string]any)
		if obj["type"] != "selector" {
			continue
		}
		entry, _ := submitted[i].(map[string]any)
		preferred, ok := entry["default"].(string)
		members, _ := obj["outbounds"].([]any)
		if !ok || !slices.Contains(members, any(preferred)) {
			return nil, ErrCustom
		}
		obj["default"] = preferred
		original[i].(map[string]any)["default"] = preferred
	}
	for _, k := range []string{"log", "route"} {
		delete(masked, k)
		delete(input, k)
	}
	if !reflect.DeepEqual(masked, input) {
		return nil, ErrCustom
	}
	// Restore unmasked compiler-owned non-inline rule_set entries (e.g. local paths).
	rawExt := nonInlineSets(baseRoute.Sets)
	extIdx := 0
	for i := range route.Sets {
		if route.Sets[i].Type != "inline" {
			route.Sets[i] = rawExt[extIdx]
			extIdx++
		}
	}
	trusted["log"] = log
	trusted["route"] = route
	b, e := json.MarshalIndent(trusted, "", "  ")
	if e != nil || len(b) >= MaxCustom {
		return nil, ErrCustom
	}
	return append(b, '\n'), nil
}

// Never treat arbitrary on-disk directives as trusted. Keep the original bytes
// (including formatting) only if they describe the managed live configuration.
func ManagedDefault(p Paths, st State, raw []byte, cluster ...ClusterCompile) bool {
	compiled, e := CompileRoutedServer(p, st.Settings, st.Live, st.LiveSources, st.LiveRouting, cluster...)
	if e != nil {
		return false
	}
	actual, e := customObject(raw)
	if e != nil {
		return false
	}
	expected, e := customObject(compiled)
	if e == nil && reflect.DeepEqual(actual, expected) {
		return true
	}
	if !ManagedACME(st.Settings) || p.Root == "" {
		return false
	}
	var acmeCC ClusterCompile
	if len(cluster) > 0 {
		acmeCC = cluster[0]
	}
	acmeCC.ForceACME = true
	acmeCompiled, e := CompileRoutedServer(p, st.Settings, st.Live, st.LiveSources, st.LiveRouting, acmeCC)
	if e != nil {
		return false
	}
	acmeExpected, e := customObject(acmeCompiled)
	if e != nil {
		return false
	}
	return sameExceptManagedTLS(p, actual, acmeExpected)
}

func sameExceptManagedTLS(p Paths, actual, acmeExpected map[string]any) bool {
	if _, has := acmeExpected["certificate_providers"]; !has {
		return false
	}
	if _, has := actual["certificate_providers"]; has {
		return false
	}
	delete(acmeExpected, "certificate_providers")
	if !normalizeManagedTLSPaths(p, actual) {
		return false
	}
	return reflect.DeepEqual(actual, acmeExpected)
}

func isManagedCertFile(p Paths, rawPath string) bool {
	clean := filepath.Clean(strings.TrimSpace(rawPath))
	if clean == "" {
		return false
	}
	for _, base := range []string{p.ACMEDir, filepath.Join(p.Root, "renewed")} {
		if base == "" {
			continue
		}
		if rel, err := filepath.Rel(filepath.Clean(base), clean); err == nil && filepath.IsLocal(rel) {
			return true
		}
	}
	return false
}

func normalizeManagedTLSPaths(p Paths, doc map[string]any) bool {
	for _, section := range []string{"inbounds", "endpoints", "services"} {
		entries, ok := doc[section].([]any)
		if !ok {
			continue
		}
		for _, item := range entries {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			tlsObj, ok := m["tls"].(map[string]any)
			if !ok {
				continue
			}
			crt, hasCrt := tlsObj["certificate_path"].(string)
			key, hasKey := tlsObj["key_path"].(string)
			if hasCrt || hasKey {
				if !hasCrt || !hasKey || !isManagedCertFile(p, crt) || !isManagedCertFile(p, key) {
					return false
				}
				delete(tlsObj, "certificate_path")
				delete(tlsObj, "key_path")
				tlsObj["certificate_provider"] = ACMETag
			}
		}
	}
	return true
}
func (s State) CustomActive() bool { return s.Settings.CustomServerEnabled }

func hasClusterInbound(doc map[string]any) bool {
	inbounds, _ := doc["inbounds"].([]any)
	for _, x := range inbounds {
		in, _ := x.(map[string]any)
		if in["tag"] == "cluster-in" && in["type"] == "anytls" {
			return true
		}
	}
	return false
}

func clusterDirectRule() customRule {
	return customRule{Inbound: []string{"cluster-in"}, Outbound: "direct"}
}

// ReadCustomSettings exports only allowed editor fields. Certificates, local
// credentials and other generated sections stay on their original panel.
func ReadCustomSettings(base, live []byte) (*CustomSettings, error) {
	redacted, err := EditorDocument(live)
	if err != nil {
		return nil, err
	}
	if _, err = CustomCandidate(base, redacted); err != nil {
		return nil, err
	}
	doc, e := customObject(redacted)
	if e != nil {
		return nil, ErrCustom
	}
	c := &CustomSettings{Preferred: map[string]string{}}
	if !decodeSection(doc["log"], &c.Log) || !decodeSection(doc["route"], &c.Route) {
		return nil, ErrCustom
	}
	exits, _ := doc["outbounds"].([]any)
	for _, out := range exits {
		obj, _ := out.(map[string]any)
		if obj["type"] == "selector" {
			tag, _ := obj["tag"].(string)
			pref, _ := obj["default"].(string)
			c.Preferred[tag] = pref
		}
	}
	return c, nil
}

// RebaseCustom preserves edits when cluster membership changes.
func RebaseCustom(base, live, next []byte) ([]byte, error) {
	c, err := ReadCustomSettings(base, live)
	if err != nil {
		return nil, err
	}
	return c.Apply(next)
}

func (c CustomSettings) Apply(next []byte) ([]byte, error) {
	fresh, err := customObject(next)
	if err != nil {
		return nil, err
	}
	maskDocument(fresh)
	var freshRoute customRoute
	if !decodeSection(fresh["route"], &freshRoute) {
		return nil, ErrCustom
	}
	fresh["log"] = c.Log
	preferred := c.Preferred
	targets := map[string]bool{}
	for _, name := range collectCustomTargets(fresh) {
		targets[name] = true
	}
	if exits, ok := fresh["outbounds"].([]any); ok {
		for _, x := range exits {
			o := x.(map[string]any)
			name, _ := o["tag"].(string)
			if o["type"] == "selector" && slices.Contains(o["outbounds"].([]any), any(preferred[name])) {
				o["default"] = preferred[name]
			}
		}
	}
	route := customRoute{
		Resolver:          freshRoute.Resolver,
		DefaultHTTPClient: freshRoute.DefaultHTTPClient,
		Final:             c.Route.Final,
	}
	if !targets[route.Final] {
		route.Final = "direct"
	}
	setTags := map[string]bool{}
	for _, s := range freshRoute.Sets {
		if s.Type != "inline" {
			route.Sets = append(route.Sets, s)
			setTags[s.Tag] = true
		}
	}
	for _, s := range c.Route.Sets {
		if s.Type == "inline" && !setTags[s.Tag] {
			route.Sets = append(route.Sets, s)
			setTags[s.Tag] = true
		}
	}
	var rules []customRule
	if hasClusterInbound(fresh) {
		rules = append(rules, clusterDirectRule())
	}
	for _, rule := range c.Route.Rules {
		if len(rule.Inbound) == 0 && targets[rule.Outbound] && (rule.Set == "" || setTags[rule.Set]) {
			rules = append(rules, rule)
		}
	}
	route.Rules = rules
	fresh["route"] = route
	edited, err := json.Marshal(fresh)
	if err != nil {
		return nil, err
	}
	return CustomCandidate(next, edited)
}
