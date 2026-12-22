package config

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"

	"github.com/ClashGate/SingGate/internal/rulesets"
)

// RuleSetPreset is a curated sing-box binary rule set for server-side routing.
// Remote sets start from bundled seeds and refresh from their upstreams.
type RuleSetPreset struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	NameEn string `json:"name_en"`
	URL    string `json:"url"`
	File   string `json:"-"`
}

const ruleSetTagPrefix = "policy-set-"

const (
	sagerGeoSiteBase = "https://raw.githubusercontent.com/SagerNet/sing-geosite/rule-set/"
	sagerGeoIPBase   = "https://raw.githubusercontent.com/SagerNet/sing-geoip/rule-set/"
	acl4ssrBase      = "https://raw.githubusercontent.com/pengchujin/tower/e84432bc247ccf9dd141a444b445658afaf33b78/Rulesets/ACL4SSR/079be51298965266e62a319d2f5770622314fc10/"
)

var ruleSetCatalog = []RuleSetPreset{
	{ID: "cn-domain", Name: "国内域名（GeoSite CN）", NameEn: "China domains (GeoSite CN)", URL: sagerGeoSiteBase + "geosite-cn.srs", File: "geosite-cn.srs"},
	{ID: "cn-ip", Name: "国内 IP（GeoIP CN）", NameEn: "China IP (GeoIP CN)", URL: sagerGeoIPBase + "geoip-cn.srs", File: "geoip-cn.srs"},
	{ID: "ads", Name: "广告与追踪", NameEn: "Ads & trackers", URL: sagerGeoSiteBase + "geosite-category-ads-all.srs", File: "geosite-category-ads-all.srs"},
	{ID: "acl4ssr-unban", Name: "ACL4SSR UnBan", NameEn: "ACL4SSR UnBan", URL: acl4ssrBase + "ACL4SSR_UnBan_singbox.srs", File: "ACL4SSR_UnBan_singbox.srs"},
	{ID: "google", Name: "Google", NameEn: "Google", URL: sagerGeoSiteBase + "geosite-google.srs", File: "geosite-google.srs"},
	{ID: "youtube", Name: "YouTube", NameEn: "YouTube", URL: sagerGeoSiteBase + "geosite-youtube.srs", File: "geosite-youtube.srs"},
	{ID: "netflix", Name: "Netflix", NameEn: "Netflix", URL: sagerGeoSiteBase + "geosite-netflix.srs", File: "geosite-netflix.srs"},
	{ID: "telegram", Name: "Telegram", NameEn: "Telegram", URL: sagerGeoSiteBase + "geosite-telegram.srs", File: "geosite-telegram.srs"},
	{ID: "github", Name: "GitHub", NameEn: "GitHub", URL: sagerGeoSiteBase + "geosite-github.srs", File: "geosite-github.srs"},
	{ID: "openai", Name: "OpenAI", NameEn: "OpenAI", URL: sagerGeoSiteBase + "geosite-openai.srs", File: "geosite-openai.srs"},
	{ID: "apple", Name: "Apple", NameEn: "Apple", URL: sagerGeoSiteBase + "geosite-apple.srs", File: "geosite-apple.srs"},
	{ID: "microsoft", Name: "Microsoft", NameEn: "Microsoft", URL: sagerGeoSiteBase + "geosite-microsoft.srs", File: "geosite-microsoft.srs"},
	{ID: "steam-cn", Name: "Steam 中国区", NameEn: "Steam China", URL: acl4ssrBase + "ACL4SSR_Ruleset_SteamCN_singbox.srs", File: "ACL4SSR_Ruleset_SteamCN_singbox.srs"},
}

func (preset RuleSetPreset) initialPath(root string) string {
	return filepath.Join(root, "rule-set-seeds", preset.File)
}

// PrepareServerRuleSets runs before the core can load a newly generated config.
// The unprivileged core reads these public rule sets but never writes them.
func PrepareServerRuleSets(p Paths) error {
	for _, preset := range ruleSetCatalog {
		data, err := rulesets.Read(preset.File)
		if err != nil {
			return err
		}
		path := preset.initialPath(p.Root)
		if existing, err := os.ReadFile(path); err == nil && bytes.Equal(existing, data) {
			continue
		}
		if err := AtomicWrite(path, data, 0644); err != nil {
			return err
		}
	}
	return nil
}

// RuleSetPresets returns a copy of the curated server-side catalog.
func RuleSetPresets(_ Settings) []RuleSetPreset {
	out := append([]RuleSetPreset(nil), ruleSetCatalog...)
	return out
}

func ruleSetPreset(id string) (RuleSetPreset, bool) {
	for _, preset := range ruleSetCatalog {
		if preset.ID == id {
			return preset, true
		}
	}
	return RuleSetPreset{}, false
}

func ruleSetBaseURL(settings Settings) string {
	base := strings.TrimRight(PanelBaseURL(settings), "/")
	if base == "" {
		base = "https://singgate.invalid"
	}
	return base + "/rule-sets/"
}

func localRuleSetURL(settings Settings, file string) string {
	return ruleSetBaseURL(settings) + file
}
