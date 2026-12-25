package config

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestMasqueClientExitCompilesToEndpoints(t *testing.T) {
	raw := `{
		"type": "masque-client",
		"tag": "⛅️ Cloudflare-MASQUE",
		"server": "162.159.198.1",
		"server_port": 443,
		"protocol": "cf-connect-ip",
		"path": "/",
		"headers": {"Host": "cloudflareaccess.com", "cf-connect-proto": "cf-connect-ip"},
		"version": 3,
		"http2_connect_mode": "plain",
		"disable_capsule_context_id": true,
		"address": ["172.16.0.2/32", "2606:4700:110::2/128"],
		"mtu": 1280,
		"tls": {
			"enabled": true,
			"server_name": "consumer-masque.cloudflareclient.com",
			"certificate_public_key_sha256": ["AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="],
			"client_certificate": ["-----BEGIN CERTIFICATE-----", "AAA", "-----END CERTIFICATE-----"],
			"client_key": ["-----BEGIN EC PRIVATE KEY-----", "BBB", "-----END EC PRIVATE KEY-----"]
		}
	}`
	exits, err := ParseExits(raw)
	if err != nil {
		t.Fatalf("ParseExits rejected masque-client: %v", err)
	}
	if len(exits) != 1 || exits[0].Type != "masque-client" {
		t.Fatalf("unexpected parsed exits: %+v", exits)
	}
	sources := []Source{{ID: "s1", Name: "CF", Nodes: exits}}
	targets := ServerTargets(sources)
	if !slices.Contains(targets, "⛅️ Cloudflare-MASQUE") {
		t.Fatalf("expected MASQUE tag in ServerTargets, got %v", targets)
	}
	cfgBytes, err := CompileRoutedServer(NewPaths(t.TempDir()), Settings{}, nil, sources, Routing{})
	if err != nil {
		t.Fatalf("CompileRoutedServer failed: %v", err)
	}
	var cfg struct {
		Endpoints []map[string]any `json:"endpoints"`
		Outbounds []map[string]any `json:"outbounds"`
	}
	if err := json.Unmarshal(cfgBytes, &cfg); err != nil {
		t.Fatalf("unmarshal compiled config: %v", err)
	}
	if len(cfg.Endpoints) != 1 || cfg.Endpoints[0]["type"] != "masque-client" {
		t.Fatalf("expected masque-client in top-level endpoints, got %+v", cfg.Endpoints)
	}
	for _, ob := range cfg.Outbounds {
		if ob["type"] == "masque-client" {
			t.Fatalf("masque-client must not appear in outbounds: %+v", cfg.Outbounds)
		}
	}
}
