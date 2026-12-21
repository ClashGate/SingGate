package config

import "strings"

// RuleSetPreset is a curated sing-box binary rule set. The bundled .srs file
// is served by this panel, so the core never fetches it from an upstream host.
type RuleSetPreset struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	NameEn string `json:"name_en"`
	URL    string `json:"url"`
	File   string `json:"-"`
}

const ruleSetTagPrefix = "policy-set-"

var ruleSetCatalog = []RuleSetPreset{
	{ID: "cn-domain", Name: "国内域名（GeoSite CN）", NameEn: "China domains (GeoSite CN)", File: "geosite-cn.srs"},
	{ID: "cn-ip", Name: "国内 IP（GeoIP CN）", NameEn: "China IP (GeoIP CN)", File: "geoip-cn.srs"},
	{ID: "ads", Name: "广告与追踪拦截", NameEn: "Ads & trackers", File: "geosite-category-ads-all.srs"},
	{ID: "acl4ssr-unban", Name: "ACL4SSR UnBan", NameEn: "ACL4SSR UnBan", File: "ACL4SSR_UnBan_singbox.srs"},
	{ID: "google", Name: "Google", NameEn: "Google", File: "geosite-google.srs"},
	{ID: "youtube", Name: "YouTube", NameEn: "YouTube", File: "geosite-youtube.srs"},
	{ID: "netflix", Name: "Netflix", NameEn: "Netflix", File: "geosite-netflix.srs"},
	{ID: "telegram", Name: "Telegram", NameEn: "Telegram", File: "geosite-telegram.srs"},
	{ID: "github", Name: "GitHub", NameEn: "GitHub", File: "geosite-github.srs"},
	{ID: "openai", Name: "OpenAI", NameEn: "OpenAI", File: "geosite-openai.srs"},
	{ID: "apple", Name: "Apple", NameEn: "Apple", File: "geosite-apple.srs"},
	{ID: "microsoft", Name: "Microsoft", NameEn: "Microsoft", File: "geosite-microsoft.srs"},
	{ID: "steam-cn", Name: "Steam 中国区", NameEn: "Steam China", File: "ACL4SSR_Ruleset_SteamCN_singbox.srs"},
}

// RuleSetPresets returns a copy of the curated server-side catalog.
func RuleSetPresets(settings Settings) []RuleSetPreset {
	out := append([]RuleSetPreset(nil), ruleSetCatalog...)
	for i := range out {
		out[i].URL = ruleSetBaseURL(settings) + out[i].File
	}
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
