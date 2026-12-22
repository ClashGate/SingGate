package config

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestRoutingValidation(t *testing.T) {
	good := RouteGroup{Name: "work", Members: []string{"direct"}, Matches: []string{"example.org", "2001:db8::/32"}}
	for _, groups := range [][]RouteGroup{
		{good, good},
		{{Name: "direct", Members: good.Members, Matches: good.Matches}},
		{{Name: "bad", Members: []string{"bad"}, Matches: good.Matches}},
		{{Name: "bad", Members: []string{"direct", "direct"}, Matches: good.Matches}},
		{{Name: "bad", Members: good.Members}},
		{{Name: "bad", Members: good.Members, Matches: []string{"https://example.org"}}},
		{{Name: "bad", Members: good.Members, Matches: []string{"192.0.2.1/34"}}},
		{{Name: "bad", Members: good.Members, RuleSets: []string{"missing"}}},
		{{Name: "bad", Members: good.Members, RuleSets: []string{"google", "google"}}},
	} {
		if (Routing{Groups: groups}).Validate([]string{"direct"}) == nil {
			t.Fatal("invalid group accepted")
		}
	}
	r := Routing{Groups: []RouteGroup{good}}
	if err := r.Validate([]string{"direct"}); err != nil {
		t.Fatal(err)
	}
	r.Clone().Groups[0].Matches[0] = "changed"
	if good.Matches[0] != "example.org" {
		t.Fatal("aliased live rules")
	}

	withSet := Routing{Groups: []RouteGroup{{Name: "ai", Members: []string{"direct"}, RuleSets: []string{"openai", "github"}}}}
	plan, err := withSet.compile([]string{"direct"}, t.TempDir())
	if err != nil || !plan.remote || len(plan.rules) != 2 || len(plan.sets) != 2 {
		t.Fatalf("remote rule-set compile failed: %+v %v", plan, err)
	}
	openAI, _ := ruleSetPreset("openai")
	if plan.rules[0]["rule_set"] != "policy-set-openai" || plan.sets[0]["url"] != openAI.URL {
		t.Fatal("unexpected remote rule-set shape")
	}
	cloned := withSet.Clone()
	cloned.Groups[0].RuleSets[0] = "ads"
	if withSet.Groups[0].RuleSets[0] != "openai" {
		t.Fatal("aliased preset rule sets")
	}
}

func TestClientRoutingDefaults(t *testing.T) {
	nodes := []Inbound{{Name: "office", Kind: ProtoMixed, Port: 1080, Password: TokenHex(8), Username: TokenHex(6)}}
	settings := Settings{Domain: "example.org"}
	original, err := CompileClientSingboxConfig(settings, nodes)
	if err != nil {
		t.Fatal(err)
	}
	var st State
	if err = json.Unmarshal([]byte(`{"schema_version":1}`), &st); err != nil {
		t.Fatal(err)
	}
	raw, err := CompileRoutedClient(settings, nodes, st.LiveClientRouting)
	if err != nil || !bytes.Equal(raw, original) || len(ComputePending(st)) != 0 {
		t.Fatal("upgrade changed defaults")
	}

	legacy := ClientRouting{
		Routing: Routing{
			Groups: []RouteGroup{{Name: "office", Members: []string{"direct"}, Matches: []string{"example.org"}}},
			Final:  "office",
		},
		DisableRegional: true,
	}
	raw, err = CompileRoutedClient(settings, nodes, legacy)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw, original) {
		t.Fatal("legacy client routing changed the fixed template")
	}
	st.ClientRouting = legacy
	st.LiveClientRouting = ClientRouting{Routing: Routing{Final: "missing"}}
	if len(ComputePending(st)) != 0 {
		t.Fatal("legacy client routing produced pending work")
	}
	legacyPath := NewPaths(t.TempDir())
	legacyJSON, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacyPath.StateJSON, legacyJSON, 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadState(legacyPath)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.ClientRouting.DisableRegional || len(loaded.ClientRouting.Groups) != 0 || loaded.ClientRouting.Final != "" ||
		loaded.LiveClientRouting.DisableRegional || len(loaded.LiveClientRouting.Groups) != 0 || loaded.LiveClientRouting.Final != "" {
		t.Fatal("loaded state retained legacy client routing")
	}
	p := NewPaths(t.TempDir())
	if err := SaveState(p, st); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(p.StateJSON)
	if err != nil {
		t.Fatal(err)
	}
	var persisted State
	if err := json.Unmarshal(saved, &persisted); err != nil {
		t.Fatal(err)
	}
	if persisted.ClientRouting.DisableRegional || len(persisted.ClientRouting.Groups) != 0 || persisted.ClientRouting.Final != "" ||
		persisted.LiveClientRouting.DisableRegional || len(persisted.LiveClientRouting.Groups) != 0 || persisted.LiveClientRouting.Final != "" {
		t.Fatal("saved state retained legacy client routing")
	}
	var doc struct {
		Route struct {
			Rules []map[string]any
			Final string
			Sets  []map[string]any `json:"rule_set"`
		}
	}
	if json.Unmarshal(raw, &doc) != nil || doc.Route.Final != clientGroupFinal || len(doc.Route.Sets) != 28 || len(doc.Route.Rules) != 21 || doc.Route.Rules[5]["outbound"] != clientGroupDirect || doc.Route.Rules[20]["clash_mode"] != "规则判定" {
		t.Fatal("incorrect fixed template shape")
	}
}

func TestACL4SSRClientTemplateIsLightweightAndValid(t *testing.T) {
	nodes := []Inbound{{Name: "office", Kind: ProtoMixed, Port: 1080, Password: TokenHex(8), Username: TokenHex(6)}}
	settings := Settings{Domain: "example.org"}
	raw, err := CompileClientSingboxConfig(settings, nodes)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("generated ACL4SSR client config: %d bytes", len(raw))
	if len(raw) > 32<<10 {
		t.Fatalf("generated client config is unexpectedly large: %d bytes", len(raw))
	}
	for _, forbidden := range []string{"download_detour", "insecure"} {
		if bytes.Contains(bytes.ToLower(raw), []byte(forbidden)) {
			t.Fatalf("generated client config contains %q", forbidden)
		}
	}
	var doc struct {
		HTTPClients []map[string]any `json:"http_clients"`
		Route       struct {
			Rules    []map[string]any
			RuleSets []map[string]any `json:"rule_set"`
			Final    string
			HTTP     string `json:"default_http_client"`
		}
		Experimental struct {
			ClashAPI map[string]any `json:"clash_api"`
		}
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.HTTPClients) != 1 || doc.Route.HTTP != clientHTTPClient || doc.Route.Final != clientGroupFinal || len(doc.Route.Rules) != 21 || len(doc.Route.RuleSets) != 28 {
		t.Fatalf("unexpected ACL4SSR template shape: %+v", doc)
	}
	if !bytes.Contains(raw, []byte("/rule-sets/ACL4SSR_ChinaDomain_singbox.srs")) || !bytes.Contains(raw, []byte("/rule-sets/geoip-cn.srs")) {
		t.Fatal("expected locally hosted rule sets")
	}
	if bytes.Contains(raw, []byte("raw.githubusercontent.com")) {
		t.Fatal("subscription still points at an external rule-set host")
	}
	if doc.Experimental.ClashAPI["default_mode"] != "规则判定" {
		t.Fatal("missing clash rule mode")
	}

	core := os.Getenv("SINGGATE_TEST_CORE")
	if core == "" {
		core = os.Getenv("SINGBOX_BIN")
	}
	if core != "" {
		dir := t.TempDir()
		paths := NewPaths(dir)
		paths.CoreBin = core
		for name, config := range map[string][]byte{"client.json": raw} {
			path := filepath.Join(dir, name)
			if err := os.WriteFile(path, config, 0o600); err != nil {
				t.Fatal(err)
			}
			if output, err := ValidateConfigFile(paths, path); err != nil {
				t.Fatalf("sing-box check failed: %v\n%s\n%s", err, output, config)
			}
		}
		zero, err := CompileClientSingboxConfig(settings, nil)
		if err != nil {
			t.Fatal(err)
		}
		zeroPath := filepath.Join(dir, "client-zero.json")
		if err := os.WriteFile(zeroPath, zero, 0o600); err != nil {
			t.Fatal(err)
		}
		if output, err := ValidateConfigFile(paths, zeroPath); err != nil {
			t.Fatalf("sing-box check failed for zero-node config: %v\n%s", err, output)
		}
	}

	legacy := ClientRouting{
		Routing: Routing{
			Groups: []RouteGroup{{Name: "work", Members: []string{"proxy", "direct"}, Matches: []string{"example.net"}}},
			Final:  "work",
		},
		DisableRegional: true,
	}
	fixed, err := CompileRoutedClient(settings, nodes, legacy)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(fixed, raw) {
		t.Fatal("legacy client routing was not ignored")
	}
}

func TestDirectOnlyServerPresets(t *testing.T) {
	p := NewPaths(t.TempDir())
	if err := PrepareServerRuleSets(p); err != nil {
		t.Fatal(err)
	}
	policy := Routing{Groups: []RouteGroup{
		{Name: "国内直连", Members: []string{"direct"}, RuleSets: []string{"cn-domain", "cn-ip"}},
		{Name: "广告拦截", Members: []string{"direct"}, RuleSets: []string{"ads"}},
		{Name: "AI", Members: []string{"direct"}, RuleSets: []string{"openai", "google"}},
	}}
	raw, err := CompileRoutedServer(p, Settings{CertMode: CertModeManual}, nil, nil, policy)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		HTTP      []map[string]any `json:"http_clients"`
		Outbounds []struct {
			Tag, Default string
			Outbounds    []string
		}
		Route struct {
			Final string
			Sets  []struct {
				Path string `json:"initial_path"`
				URL  string
			} `json:"rule_set"`
		}
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.HTTP) != 1 || doc.HTTP[0]["detour"] != nil || doc.Route.Final != "direct" || len(doc.Route.Sets) != 5 || len(doc.Outbounds) != 4 || doc.Outbounds[0].Tag != "direct" {
		t.Fatal("expected direct dialing, five presets and three groups")
	}
	for i, g := range policy.Groups {
		out := doc.Outbounds[i+1]
		if out.Tag != g.Name || out.Default != "direct" || len(out.Outbounds) != 1 || out.Outbounds[0] != "direct" {
			t.Fatalf("unexpected selector %+v", out)
		}
	}
	for _, set := range doc.Route.Sets {
		data, err := os.ReadFile(set.Path)
		if err != nil || !bytes.HasPrefix(data, []byte("SRS")) || set.URL == "" {
			t.Fatalf("missing initial or upstream rules: %+v", set)
		}
	}
	if core := os.Getenv("SINGBOX_BIN"); core != "" {
		p.CoreBin = core
		if err := os.WriteFile(p.ConfigJSON, raw, 0600); err != nil {
			t.Fatal(err)
		}
		if out, err := ValidateConfigFile(p, p.ConfigJSON); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
}
