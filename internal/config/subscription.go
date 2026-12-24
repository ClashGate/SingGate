package config

import (
	"fmt"
	"net/url"
)

// ClashSubscriptionURL builds the clash.yaml subscription URL.
func ClashSubscriptionURL(settings Settings, subToken string) string {
	base := PanelBaseURL(settings)
	if base == "" || subToken == "" {
		return ""
	}
	return fmt.Sprintf("%s/sub/%s/clash.yaml", base, subToken)
}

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

// ClashSubscriptionImportURL builds the clash://install-config deep link for
// Clash/Mihomo clients (Clash Verge Rev, FlClash, Stash, etc.).
func ClashSubscriptionImportURL(settings Settings, subToken string) string {
	subURL := ClashSubscriptionURL(settings, subToken)
	if subURL == "" {
		return ""
	}
	name := "SingGate"
	if host := BaseDomain(settings); host != "" {
		name += " - " + host
	}
	q := url.Values{}
	q.Set("url", subURL)
	q.Set("name", name)
	link := &url.URL{
		Scheme:   "clash",
		Host:     "install-config",
		RawQuery: q.Encode(),
	}
	return link.String()
}
