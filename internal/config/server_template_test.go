package config

import (
	"os"
	"path/filepath"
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
		if len(plan.rules) != len(clientACLRuleSets)+1 || !plan.reject || policy.Final == "" {
			t.Fatal("missing template rules, fallback or block outbound")
		}
		for i, rule := range plan.rules {
			file := "geoip-cn.srs"
			want := "direct"
			if i < len(clientACLRuleSets) {
				rs := clientACLRuleSets[i]
				file = aclRuleSetFile(rs.name, false)
				if rs.outbound == clientGroupReject || rs.outbound == clientGroupClean {
					want = serverReject
				}
				if rs.outbound == clientGroupProxy && rule["outbound"] != policy.Final {
					t.Fatal("unmatched traffic must follow proxy selection")
				}
			}
			set := plan.sets[i]
			if rule["rule_set"] != set["tag"] || filepath.Base(set["initial_path"].(string)) != file {
				t.Fatalf("wrong rule at %d", i)
			}
			found := false
			for _, s := range plan.selectors {
				if s["tag"] == rule["outbound"] && s["default"] == want {
					found = true
				}
			}
			if !found {
				t.Fatalf("unexpected default for %v", rule)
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
