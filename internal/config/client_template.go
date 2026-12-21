package config

import "strings"

const (
	acl4ssrRuleSetBase = "https://raw.githubusercontent.com/pengchujin/tower/e84432bc247ccf9dd141a444b445658afaf33b78/Rulesets/ACL4SSR/079be51298965266e62a319d2f5770622314fc10"

	clientGroupGlobal    = "全局代理"
	clientGroupProxy     = "🚀 节点选择"
	clientGroupAuto      = "♻️ 自动选择"
	clientGroupMedia     = "🌍 国外媒体"
	clientGroupTelegram  = "📲 电报信息"
	clientGroupMicrosoft = "Ⓜ️ 微软服务"
	clientGroupApple     = "🍎 苹果服务"
	clientGroupGoogleFCM = "📢 谷歌FCM"
	clientGroupDirect    = "🎯 全球直连"
	clientGroupReject    = "🛑 全球拦截"
	clientGroupClean     = "🍃 应用净化"
	clientGroupFinal     = "🐟 漏网之鱼"

	clientOutboundDirect = "DIRECT"
	clientOutboundReject = "REJECT"
	clientHTTPClient     = "acl4ssr-rule-set"
)

type clientACLRuleSet struct {
	name     string
	tag      string
	outbound string
	dns      string
}

// The names, order and DNS policy follow Tower's ACL4SSR sing-box template
// supplied by the owner. Only the converted .srs files are linked; none of
// their contents are embedded in the generated subscription.
var clientACLRuleSets = []clientACLRuleSet{
	{"LocalAreaNetwork", "acl4ssr-local-area-network", clientGroupDirect, "local"},
	{"UnBan", "acl4ssr-unban", clientGroupDirect, "local"},
	{"BanAD", "acl4ssr-banad", clientGroupReject, "remote"},
	{"BanProgramAD", "acl4ssr-ban-program-ad", clientGroupClean, "remote"},
	{"Ruleset_GoogleFCM", "acl4ssr-google-fcm", clientGroupGoogleFCM, "remote"},
	{"GoogleCN", "acl4ssr-google-cn", clientGroupDirect, "local"},
	{"Ruleset_SteamCN", "acl4ssr-steam-cn", clientGroupDirect, "local"},
	{"Microsoft", "acl4ssr-microsoft", clientGroupMicrosoft, "local"},
	{"Apple", "acl4ssr-apple", clientGroupApple, "remote"},
	{"Telegram", "acl4ssr-telegram", clientGroupTelegram, "remote"},
	{"ProxyMedia", "acl4ssr-proxy-media", clientGroupMedia, "remote"},
	{"ProxyLite", "acl4ssr-proxy-lite", clientGroupProxy, "remote"},
	{"ChinaDomain", "acl4ssr-china-domain", clientGroupDirect, "local"},
	{"ChinaCompanyIp", "acl4ssr-china-company-ip", clientGroupDirect, ""},
}

func aclRuleSetURL(name string, dns bool) string {
	suffix := "_singbox.srs"
	if dns {
		suffix = "_singbox_domain.srs"
	}
	return acl4ssrRuleSetBase + "/ACL4SSR_" + name + suffix
}

func clientRegionalRuleSets() []map[string]any {
	sets := make([]map[string]any, 0, len(clientACLRuleSets)*2+1)
	for _, rs := range clientACLRuleSets {
		sets = append(sets, clientRemoteRuleSet(rs.tag, aclRuleSetURL(rs.name, false)))
	}
	for _, rs := range clientACLRuleSets {
		if rs.dns != "" {
			sets = append(sets, clientRemoteRuleSet(rs.tag+"-dns", aclRuleSetURL(rs.name, true)))
		}
	}
	sets = append(sets, clientRemoteRuleSet(
		"geoip-cn",
		"https://raw.githubusercontent.com/SagerNet/sing-geoip/rule-set/geoip-cn.srs",
	))
	return sets
}

func clientRemoteRuleSet(tag, url string) map[string]any {
	return map[string]any{
		"tag":             tag,
		"type":            "remote",
		"format":          "binary",
		"url":             url,
		"update_interval": "1d",
	}
}

func clientRegionalRules() []map[string]any {
	rules := make([]map[string]any, 0, len(clientACLRuleSets)+1)
	for _, rs := range clientACLRuleSets {
		rules = append(rules, map[string]any{
			"rule_set": []string{rs.tag},
			"outbound": rs.outbound,
		})
	}
	rules = append(rules, map[string]any{
		"rule_set": []string{"geoip-cn"},
		"outbound": clientGroupDirect,
	})
	return rules
}

func clientDNSRules() []map[string]any {
	rules := []map[string]any{
		{
			"clash_mode": "直接连接",
			"action":     "route",
			"server":     "local",
		},
		{
			"clash_mode": "全局代理",
			"action":     "route",
			"server":     "remote-global",
		},
	}
	for _, rs := range clientACLRuleSets {
		if rs.dns == "" {
			continue
		}
		rules = append(rules, map[string]any{
			"rule_set": []string{rs.tag + "-dns"},
			"action":   "route",
			"server":   rs.dns,
		})
	}
	rules = append(rules,
		map[string]any{
			"client_subnet": "114.114.114.0/24",
			"query_type":    []string{"A", "AAAA"},
			"action":        "evaluate",
			"server":        "remote-cn",
		},
		map[string]any{
			"match_response": true,
			"rule_set":       []string{"geoip-cn"},
			"action":         "respond",
		},
	)
	return rules
}

func clientChoices(base, nodes []string) []string {
	out := make([]string, 0, len(base)+len(nodes))
	seen := make(map[string]bool, len(base)+len(nodes))
	for _, tags := range [][]string{base, nodes} {
		for _, tag := range tags {
			if !seen[tag] {
				seen[tag] = true
				out = append(out, tag)
			}
		}
	}
	return out
}

func clientSelector(tag string, base, nodes []string) map[string]any {
	choices := clientChoices(base, nodes)
	return map[string]any{
		"type":      "selector",
		"tag":       tag,
		"outbounds": choices,
		"default":   choices[0],
	}
}

func clientGlobalBase(nodes []string) []string {
	if len(nodes) > 0 {
		return []string{clientGroupAuto}
	}
	return []string{clientOutboundDirect}
}

func clientClientRoutingTarget(tag string) string {
	switch strings.TrimSpace(tag) {
	case "proxy":
		return clientGroupProxy
	case "direct":
		return clientOutboundDirect
	default:
		return tag
	}
}
