package config

import (
	"testing"
)

func TestTailscaleInboundValidationAndOutputs(t *testing.T) {
	base := State{
		Settings: Settings{
			Domain:   "node.example.com",
			NodeName: "Tokyo-1",
			Tailscale: TailscaleSettings{
				Enabled:    false,
				AuthKey:    "tskey-auth-server",
				ControlURL: "https://hs.example.com",
			},
		},
	}

	// Disabled local Tailscale must reject.
	if _, err := BuildInbound(AddInboundInput{Kind: "tailscale", Name: "TS"}, base, nil); err == nil {
		t.Fatal("expected error when tailscale is disabled")
	} else if ve, ok := err.(*ValidationError); !ok || ve.Code != "tailscale_not_enabled" {
		t.Fatalf("expected tailscale_not_enabled, got %v", err)
	}

	base.Settings.Tailscale.Enabled = true

	// Reuse mode copies server AuthKey into sing-box and Clash configs without storing it on Inbound.
	inb, err := BuildInbound(AddInboundInput{
		Kind:             "tailscale",
		Name:             "TS-Reuse",
		TSAuthMode:       "reuse",
		ChangeTSAuthMode: true,
	}, base, nil)
	if err != nil {
		t.Fatalf("unexpected error creating reuse tailscale inbound: %v", err)
	}
	if inb.Port != 0 || inb.TSAuthMode != "reuse" || inb.TSAuthKey != "" {
		t.Fatalf("unexpected reuse inbound state: %+v", inb)
	}
	outs := BuildClientOutbounds(inb, base.Settings)
	if len(outs) != 1 || outs[0]["type"] != "tailscale" || outs[0]["exit_node"] != "tokyo-1" || outs[0]["auth_key"] != "tskey-auth-server" || outs[0]["control_url"] != "https://hs.example.com" {
		t.Fatalf("unexpected sing-box tailscale endpoint: %+v", outs)
	}
	cp, ok := BuildClashProxy(inb, base.Settings)
	if !ok || cp["type"] != "tailscale" || cp["exit-node"] != "tokyo-1" || cp["auth-key"] != "tskey-auth-server" || cp["control-url"] != "https://hs.example.com" || cp["udp"] != true {
		t.Fatalf("unexpected clash tailscale proxy: ok=%v proxy=%+v", ok, cp)
	}

	// Login mode omits auth_key / auth-key.
	loginInb, err := BuildInbound(AddInboundInput{
		Kind:             "tailscale",
		Name:             "TS-Login",
		TSAuthMode:       "login",
		ChangeTSAuthMode: true,
	}, base, nil)
	if err != nil {
		t.Fatalf("unexpected error creating login tailscale inbound: %v", err)
	}
	loginOuts := BuildClientOutbounds(loginInb, base.Settings)
	if _, hasKey := loginOuts[0]["auth_key"]; hasKey {
		t.Fatalf("login mode should omit auth_key: %+v", loginOuts[0])
	}
	loginClash, ok := BuildClashProxy(loginInb, base.Settings)
	if !ok {
		t.Fatal("expected login tailscale clash proxy")
	}
	if _, hasKey := loginClash["auth-key"]; hasKey {
		t.Fatalf("login mode should omit auth-key: %+v", loginClash)
	}

	// Custom mode requires a non-empty key and uses it.
	if _, err := BuildInbound(AddInboundInput{
		Kind:             "tailscale",
		Name:             "TS-Custom-Bad",
		TSAuthMode:       "custom",
		ChangeTSAuthMode: true,
	}, base, nil); err == nil {
		t.Fatal("expected error for empty custom auth key")
	}
	customInb, err := BuildInbound(AddInboundInput{
		Kind:             "tailscale",
		Name:             "TS-Custom",
		TSAuthMode:       "custom",
		ChangeTSAuthMode: true,
		TSAuthKey:        "tskey-auth-client",
		ChangeTSAuthKey:  true,
	}, base, nil)
	if err != nil {
		t.Fatalf("unexpected error creating custom tailscale inbound: %v", err)
	}
	customOuts := BuildClientOutbounds(customInb, base.Settings)
	if customOuts[0]["auth_key"] != "tskey-auth-client" {
		t.Fatalf("expected custom auth_key, got %+v", customOuts[0])
	}
	customClash, ok := BuildClashProxy(customInb, base.Settings)
	if !ok || customClash["auth-key"] != "tskey-auth-client" {
		t.Fatalf("expected custom clash auth-key, got ok=%v %+v", ok, customClash)
	}

	// Reuse mode without server key must fail.
	noKey := base
	noKey.Settings.Tailscale.AuthKey = ""
	if _, err := BuildInbound(AddInboundInput{
		Kind:             "tailscale",
		Name:             "TS-NoKey",
		TSAuthMode:       "reuse",
		ChangeTSAuthMode: true,
	}, noKey, nil); err == nil {
		t.Fatal("expected error when reusing missing server auth key")
	} else if ve, ok := err.(*ValidationError); !ok || ve.Code != "tailscale_key_missing" {
		t.Fatalf("expected tailscale_key_missing, got %v", err)
	}
}
