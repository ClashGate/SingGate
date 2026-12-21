package config

import (
	"strings"
	"testing"

	"github.com/ClashGate/SingGate/internal/rulesets"
)

func TestRuleSetPresetsUseLocalPanelURL(t *testing.T) {
	settings := Settings{Domain: "panel.example.org", PanelPort: 28443}
	presets := RuleSetPresets(settings)
	if len(presets) < 10 {
		t.Fatalf("expected a useful rule-set catalog, got %d entries", len(presets))
	}
	for _, preset := range presets {
		if !strings.HasPrefix(preset.URL, "https://panel.example.org:28443/rule-sets/") ||
			strings.Contains(preset.URL, "raw.githubusercontent") || strings.Contains(preset.URL, "github.com") ||
			!strings.HasSuffix(preset.URL, ".srs") {
			t.Errorf("preset %q is not locally hosted: %q", preset.ID, preset.URL)
		}
	}
}

func TestRuleSetCatalogContainsRequiredFiles(t *testing.T) {
	required := map[string]bool{
		"geosite-cn.srs":                      false,
		"geoip-cn.srs":                        false,
		"ACL4SSR_UnBan_singbox.srs":           false,
		"ACL4SSR_Ruleset_SteamCN_singbox.srs": false,
	}
	for _, preset := range ruleSetCatalog {
		if _, ok := required[preset.File]; ok {
			required[preset.File] = true
		}
	}
	for file, found := range required {
		if !found {
			t.Errorf("catalog does not reference required bundled file %s", file)
		}
	}
}

func TestReferencedRuleSetsAreBundled(t *testing.T) {
	for _, preset := range ruleSetCatalog {
		if _, err := rulesets.Read(preset.File); err != nil {
			t.Errorf("catalog rule set %s is missing: %v", preset.File, err)
		}
	}
	for _, preset := range clientACLRuleSets {
		files := []string{aclRuleSetFile(preset.name, false)}
		if preset.dns != "" {
			files = append(files, aclRuleSetFile(preset.name, true))
		}
		for _, file := range files {
			if _, err := rulesets.Read(file); err != nil {
				t.Errorf("client template rule set %s is missing: %v", file, err)
			}
		}
	}
	if _, err := rulesets.Read("geoip-cn.srs"); err != nil {
		t.Errorf("client template geoip-cn.srs is missing: %v", err)
	}
}
