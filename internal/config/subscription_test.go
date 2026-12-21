package config

import (
	"net/url"
	"strings"
	"testing"
)

func TestSubscriptionImportURL(t *testing.T) {
	settings := Settings{Domain: "vpn.example.com", PanelPort: 28443}
	token := strings.Repeat("a", 32)
	link := SubscriptionImportURL(settings, token)
	if !strings.HasPrefix(link, "sing-box://import-remote-profile?") {
		t.Fatalf("unexpected import scheme: %s", link)
	}
	parsed, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Host != "import-remote-profile" ||
		parsed.Query().Get("url") != "https://vpn.example.com:28443/sub/"+token+"/singbox.json" ||
		parsed.Fragment != "SingGate - vpn.example.com" {
		t.Fatalf("unexpected import link: %s", link)
	}
	if SubscriptionImportURL(Settings{}, token) != "" || SubscriptionImportURL(settings, "") != "" {
		t.Fatal("incomplete import inputs should produce no link")
	}
}
