package config

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestParseExits(t *testing.T) {
	const n = `{"type":"http","server":"example.org","tag":"office","server_port":8080}`
	for _, raw := range []string{n, `{"outbounds":[{"type":"direct","tag":"direct"},` + n + `],"route":{}}`, base64.StdEncoding.EncodeToString([]byte(n)), "hy2://" + TokenHex(12) + "@example.org:443?sni=example.org#office"} {
		nodes, e := ParseExits(raw)
		if e != nil || len(nodes) != 1 || nodes[0].Tag != "office" {
			t.Fatal("valid input rejected")
		}
	}
	for _, raw := range []string{"", n + n, "[" + n + "," + n + "]", strings.Replace(n, "8080", "65536", 1), strings.Replace(n, "office", "direct", 1), strings.Replace(n, "8080", `8080,"tls":{"enabled":true,"insecure":true}`, 1), strings.Repeat(" ", MaxImport+1) + n} {
		if _, e := ParseExits(raw); e == nil {
			t.Fatal("bad input accepted")
		}
	}
}

func TestPanelOutboundImport(t *testing.T) {
	for _, kind := range []ProtocolKind{ProtoMixed, ProtoNaive, ProtoAnyTLS, ProtoTUIC, ProtoHysteria2} {
		in := Inbound{Kind: kind, Name: "sample", Port: 443, Username: TokenHex(6), Password: TokenHex(12), UUID: NewUUIDv4()}
		raw := BuildClientOutboundJSON(in, Settings{Domain: "example.org", ServerIP: "203.0.113.1"})
		nodes, e := ParseExits(raw)
		if e != nil || len(nodes) != 1 || nodes[0].Tag != in.Name || nodes[0].Password != in.Password {
			t.Errorf("roundtrip failed for %s", kind)
		}
	}
}

func TestParseModernExitFormats(t *testing.T) {
	const vmessPayload = `eyJ2IjoiMiIsInBzIjoiYnJhbmNoIiwiYWRkIjoiZXhhbXBsZS5vcmciLCJwb3J0IjoiNDQzIiwiaWQiOiIxMTExMTExMS0yMjIyLTMzMzMtNDQ0NC01NTU1NTU1NTU1NTUiLCJhaWQiOiIwIiwibmV0Ijoid3MiLCJwYXRoIjoiL3dzIiwiaG9zdCI6ImVkZ2UuZXhhbXBsZS5vcmciLCJ0bHMiOiJ0bHMiLCJzbmkiOiJleGFtcGxlLm9yZyJ9`
	cases := []struct {
		raw, kind, tag string
	}{
		{`{"outbounds":[{"type":"selector","tag":"proxy"},{"type":"vless","tag":"edge","server":"example.org","server_port":443,"uuid":"11111111-2222-3333-4444-555555555555","tls":{"enabled":true,"server_name":"edge.example.org"}}]}`, "vless", "edge"},
		{"vless://11111111-2222-3333-4444-555555555555@example.org:443?security=tls&sni=edge.example.org&type=ws&path=%2Fws#edge", "vless", "edge"},
		{"ss://YWVzLTI1Ni1nY206c2VjcmV0@example.org:8388#ss", "shadowsocks", "ss"},
		{"vmess://" + vmessPayload, "vmess", "branch"},
	}
	for _, tc := range cases {
		nodes, err := ParseExits(tc.raw)
		if err != nil || len(nodes) != 1 || nodes[0].Type != tc.kind || nodes[0].Tag != tc.tag {
			t.Errorf("parse %s: nodes=%+v err=%v", tc.kind, nodes, err)
		}
	}
	for _, raw := range []string{
		`{"type":"vless","tag":"unsafe","server":"example.org","server_port":443,"uuid":"11111111-2222-3333-4444-555555555555","tls":{"enabled":true,"insecure":true}}`,
		`{"type":"vless","tag":"detour","server":"example.org","server_port":443,"uuid":"11111111-2222-3333-4444-555555555555","detour":"direct"}`,
		`{"outbounds":[{"type":"vless","tag":"unsafe","server":"example.org","server_port":443,"uuid":"11111111-2222-3333-4444-555555555555","tls":{"enabled":true,"insecure":true}}]}`,
	} {
		if _, err := ParseExits(raw); err == nil {
			t.Fatalf("unsafe outbound accepted: %s", raw)
		}
	}
}
