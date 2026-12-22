package config

const serverReject = "singgate-reject"

// Server selectors use stable English names regardless of panel language.
// Keep the subscription's ACL4SSR template independent.
func DefaultServerRouting(_ string) Routing {
	var policy Routing
	for _, item := range []struct{ name, id string }{
		{"Ⓜ️ Microsoft", "acl4ssr-microsoft"},
		{"🍎 Apple", "acl4ssr-apple"},
		{"📲 Telegram", "acl4ssr-telegram"},
		{"🌍 Streaming", "acl4ssr-proxy-media"},
		{"🚀 Proxy selection", "acl4ssr-proxy-lite"},
		{"🇨🇳 China Direct", "cn"},
	} {
		policy.Groups = append(policy.Groups, RouteGroup{
			Name: item.name, AllExits: true, Members: []string{"direct", serverReject}, RuleSets: []string{item.id},
		})
		if item.id == "acl4ssr-proxy-lite" {
			policy.Final = item.name
		}
	}
	return policy
}
