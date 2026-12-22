package config

import (
	"os"
	"slices"
	"testing"
)

func TestDefaultServerRouting(t *testing.T) {
	p := NewPaths(t.TempDir())
	if err := PrepareServerRuleSets(p); err != nil {
		t.Fatal(err)
	}
	for _, lang := range []string{"zh", "en"} {
		policy := DefaultServerRouting(lang)
		plan, err := policy.compile(ServerTargets(nil), p.Root)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"Ⓜ️ Microsoft", "🍎 Apple", "📲 Telegram", "🌍 Streaming", "🚀 Proxy selection", "🇨🇳 China Direct"}
		if len(plan.rules) != 8 || !plan.reject || len(plan.selectors) != len(want) || policy.Final != want[4] {
			t.Fatal("wrong default selectors or fallback")
		}
		for i, sel := range plan.selectors {
			if sel["tag"] != want[i] || sel["default"] != "direct" ||
				!slices.Equal(sel["outbounds"].([]string), []string{"direct", serverReject}) {
				t.Fatalf("unexpected selector %v", sel)
			}
		}
		for i, rule := range plan.rules {
			if rule["outbound"] != want[min(i, 5)] || rule["rule_set"] != plan.sets[i]["tag"] {
				t.Fatalf("unexpected rule %v", rule)
			}
			if _, err := os.Stat(plan.sets[i]["initial_path"].(string)); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestAIAndChinaPresets(t *testing.T) {
	p := NewPaths(t.TempDir())
	if err := PrepareServerRuleSets(p); err != nil {
		t.Fatal(err)
	}
	var ids []string
	cn := 0
	for _, set := range RuleSetPresets(Settings{}) {
		switch set.ID {
		case "cn-ip", "cn-domain", "acl4ssr-china-domain", "acl4ssr-china-company-ip":
			t.Fatal("split China choice")
		case "cn":
			cn++
		}
		if set.Category == "AI" {
			ids = append(ids, set.ID)
		}
	}
	if cn != 1 || len(ids) < 14 {
		t.Fatal("missing China or AI presets")
	}
	policy := DefaultServerRouting("zh")
	policy.Groups = append([]RouteGroup{{Name: "AI", Members: []string{"direct"}, RuleSets: ids}}, policy.Groups...)
	raw, err := CompileRoutedServer(p, Settings{CertMode: CertModeManual}, nil, nil, policy)
	if err != nil {
		t.Fatal(err)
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

func TestDashboardMembers(t *testing.T) {
	policy := DefaultServerRouting("zh")
	targets := append(ServerTargets(nil), "sample")
	plan, err := policy.compile(targets, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for i, selector := range plan.selectors {
		if !slices.Equal(selector["outbounds"].([]string), targets) || selector["default"] != "direct" || len(policy.Groups[i].Members) != 2 {
			t.Fatal("expected dynamic dashboard options without changing draft or default")
		}
	}
}
