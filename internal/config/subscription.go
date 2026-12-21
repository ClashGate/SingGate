package config

import "net/url"

// SubscriptionImportURL builds the remote-profile import deep link consumed by
// sing-box Apple clients and compatible clients.
func SubscriptionImportURL(settings Settings, subToken string) string {
	subURL := SubscriptionURL(settings, subToken)
	if subURL == "" {
		return ""
	}
	name := "SingGate"
	if host := BaseDomain(settings); host != "" {
		name += " - " + host
	}
	link := &url.URL{
		Scheme:   "sing-box",
		Host:     "import-remote-profile",
		RawQuery: url.Values{"url": []string{subURL}}.Encode(),
		Fragment: name,
	}
	return link.String()
}
