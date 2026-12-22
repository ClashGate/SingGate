package config

const serverReject = "singgate-reject"

// DefaultServerRouting follows the subscription's first-match order. Unlike a
// client subscription, a server must not automatically select an imported peer.
func DefaultServerRouting(lang string) Routing {
	var policy Routing
	for _, rs := range clientACLRuleSets {
		name := rs.outbound
		id := rs.tag
		// Direct rules recur at different priorities. Keep each run separate.
		switch rs.name {
		case "GoogleCN", "Ruleset_SteamCN":
			name = "Google / Steam 中国区"
			if lang == "en" {
				name = "Google / Steam China"
			}
		case "ChinaDomain":
			name, id = "中国直连", "cn"
			if lang == "en" {
				name = "China direct"
			}
		case "ChinaCompanyIp":
			continue // Included with ChinaDomain and GeoIP CN in cn.
		}
		if lang == "en" {
			if translated := serverGroupEnglish[name]; translated != "" {
				name = translated
			}
		}
		if rs.outbound == clientGroupProxy {
			policy.Final = name
		}
		n := len(policy.Groups)
		if n > 0 && policy.Groups[n-1].Name == name {
			g := &policy.Groups[n-1]
			g.RuleSets = append(g.RuleSets, id)
			continue
		}
		members := []string{"direct"}
		if rs.outbound == clientGroupReject || rs.outbound == clientGroupClean {
			members = []string{serverReject, "direct"}
		}
		policy.Groups = append(policy.Groups, RouteGroup{Name: name, Members: members, RuleSets: []string{id}})
	}
	return policy
}

var serverGroupEnglish = map[string]string{
	clientGroupDirect: "🎯 Direct", clientGroupReject: "🛑 Ad blocking", clientGroupClean: "🍃 App filtering",
	clientGroupGoogleFCM: "📢 Google FCM", clientGroupMicrosoft: "Ⓜ️ Microsoft", clientGroupApple: "🍎 Apple",
	clientGroupTelegram: "📲 Telegram", clientGroupMedia: "🌍 Streaming", clientGroupProxy: "🚀 Proxy selection",
}
