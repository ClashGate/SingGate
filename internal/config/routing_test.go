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
		{good, good}, {{"direct", good.Members, good.Matches}}, {{"bad", []string{"bad"}, good.Matches}}, {{"bad", []string{"direct", "direct"}, good.Matches}}, {{"bad", good.Members, nil}}, {{"bad", good.Members, []string{"https://example.org"}}}, {{"bad", good.Members, []string{"192.0.2.1/34"}}},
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
	st.ClientRouting.Groups = []RouteGroup{{Name: "office", Members: []string{"direct"}, Matches: []string{"example.org"}}}
	raw, err = CompileRoutedClient(settings, nodes, st.ClientRouting)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Route struct {
			Rules []map[string]any
			Final string
			Sets  []map[string]any `json:"rule_set"`
		}
	}
	if json.Unmarshal(raw, &doc) != nil || doc.Route.Final != clientGroupFinal || len(doc.Route.Sets) != 29 || len(doc.Route.Rules) != 22 || doc.Route.Rules[5]["outbound"] != "client:office" || doc.Route.Rules[6]["outbound"] != clientGroupDirect || doc.Route.Rules[21]["clash_mode"] != "规则判定" {
		t.Fatal("incorrect policy order")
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
	if !bytes.Contains(raw, []byte("ACL4SSR_ChinaDomain_singbox.srs")) || !bytes.Contains(raw, []byte("SagerNet/sing-geoip/rule-set/geoip-cn.srs")) {
		t.Fatal("expected remote ACL4SSR and SagerNet rule sets")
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

	policy := ClientRouting{
		Routing: Routing{
			Groups: []RouteGroup{{Name: "work", Members: []string{"proxy", "direct"}, Matches: []string{"example.net"}}},
			Final:  "work",
		},
		DisableRegional: true,
	}
	custom, err := CompileRoutedClient(settings, nodes, policy)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(custom, []byte("raw.githubusercontent.com")) || bytes.Contains(custom, []byte("ACL4SSR_")) || !bytes.Contains(custom, []byte("client:work")) || !bytes.Contains(custom, []byte(clientGroupProxy)) || !bytes.Contains(custom, []byte(clientOutboundDirect)) {
		t.Fatal("disable_regional did not remove regional rules or map client routing targets")
	}
	if core != "" {
		dir := t.TempDir()
		paths := NewPaths(dir)
		paths.CoreBin = core
		path := filepath.Join(dir, "client-custom.json")
		if err := os.WriteFile(path, custom, 0o600); err != nil {
			t.Fatal(err)
		}
		if output, err := ValidateConfigFile(paths, path); err != nil {
			t.Fatalf("sing-box check failed for custom client policy: %v\n%s", err, output)
		}
	}
}
