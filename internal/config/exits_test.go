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
	if _, err := ParseExits(n + "\n" + n); err == nil {
		t.Fatal("concatenated JSON was treated as base64")
	}
	deep := n
	for range 11000 {
		deep = `{"tls":` + deep + `}`
	}
	if _, err := ParseExits(deep); err == nil {
		t.Fatal("deeply nested unsafe outbound accepted")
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

func TestBuildExitShareURIRoundTrip(t *testing.T) {
	cases := []string{
		`{"type":"vless","tag":"vless","server":"example.org","server_port":443,"uuid":"11111111-2222-3333-4444-555555555555","flow":"xtls-rprx-vision","tls":{"enabled":true,"server_name":"edge.example.org","alpn":["h2","http/1.1"],"utls":{"enabled":true,"fingerprint":"chrome"}},"transport":{"type":"ws","path":"/ws","headers":{"Host":"edge.example.org"}}}`,
		`{"type":"vmess","tag":"vmess","server":"example.org","server_port":443,"uuid":"11111111-2222-3333-4444-555555555555","security":"auto","alter_id":0,"tls":{"enabled":true,"server_name":"edge.example.org"},"transport":{"type":"ws","path":"/ws","headers":{"Host":"edge.example.org"}}}`,
		`{"type":"shadowsocks","tag":"ss","server":"example.org","server_port":8388,"method":"aes-256-gcm","` + fieldPassword + `":"secret"}`,
		`{"type":"trojan","tag":"trojan","server":"example.org","server_port":443,"` + fieldPassword + `":"secret","tls":{"enabled":true,"server_name":"example.org"}}`,
		`{"type":"hysteria2","tag":"hy2","server":"example.org","server_port":443,"` + fieldPassword + `":"secret","obfs":{"type":"salamander","` + fieldPassword + `":"obfs"},"tls":{"enabled":true,"server_name":"example.org","alpn":["h3"]}}`,
		`{"type":"tuic","tag":"tuic","server":"example.org","server_port":443,"uuid":"11111111-2222-3333-4444-555555555555","` + fieldPassword + `":"secret","congestion_control":"bbr","udp_relay_mode":"native","tls":{"enabled":true,"server_name":"example.org"}}`,
		`{"type":"anytls","tag":"anytls","server":"example.org","server_port":443,"` + fieldPassword + `":"secret","tls":{"enabled":true,"server_name":"example.org","utls":{"enabled":true,"fingerprint":"chrome"}}}`,
		`{"type":"naive","tag":"naive","server":"example.org","server_port":443,"username":"user","` + fieldPassword + `":"secret","tls":{"enabled":true,"server_name":"example.org"}}`,
		`{"type":"snell","tag":"snell","server":"example.org","server_port":443,"version":6,"psk":"secret","mode":"default"}`,
		`{"type":"http","tag":"http","server":"example.org","server_port":8080,"username":"user","` + fieldPassword + `":"secret"}`,
		`{"type":"http","tag":"http-anon","server":"example.org","server_port":8080}`,
		`{"type":"socks","tag":"socks","server":"example.org","server_port":1080,"username":"user","` + fieldPassword + `":"secret"}`,
		`{"type":"socks","tag":"socks-anon","server":"example.org","server_port":1080}`,
	}
	for index, raw := range cases {
		original, err := ParseExits(raw)
		if err != nil || len(original) != 1 {
			t.Fatalf("parse original case %d: %v", index, err)
		}
		link := BuildExitShareURI(original[0])
		if link == "" {
			t.Fatalf("empty share link for %s", original[0].Type)
		}
		roundTrip, err := ParseExits(link)
		if err != nil || len(roundTrip) != 1 {
			t.Fatalf("parse %s link %q: %v", original[0].Type, link, err)
		}
		if roundTrip[0].Type != original[0].Type || roundTrip[0].Tag != original[0].Tag ||
			roundTrip[0].Server != original[0].Server || roundTrip[0].Port != original[0].Port {
			t.Fatalf("%s roundtrip changed identity: %+v -> %+v", original[0].Type, original[0], roundTrip[0])
		}
	}
}

func TestLocalInboundShareLinksImportAsExits(t *testing.T) {
	settings := Settings{Domain: "example.org", ServerIP: "203.0.113.1"}
	cases := []Inbound{
		{Kind: ProtoHysteria2, Name: "hy2", Port: 24001, Password: "secret", Obfs: "salamander", ObfsPassword: "obfs"},
		{Kind: ProtoTUIC, Name: "tuic", Port: 24002, UUID: NewUUIDv4(), Password: "secret", CongestionControl: "bbr"},
		{Kind: ProtoAnyTLS, Name: "anytls", Port: 24003, Password: "secret", ClientFingerprint: "chrome"},
		{Kind: ProtoNaive, Name: "naive", Port: 24004, Username: "user", Password: "secret"},
		{Kind: ProtoSnell, Name: "snell", Port: 24005, PSK: "secret"},
		{Kind: ProtoVMessHTTPUpgrade, Name: "vmess", Port: 24006, UUID: NewUUIDv4(), WSPath: "/up"},
		{Kind: ProtoShadowsocks, Name: "ss", Port: 24007, Password: "secret"},
		{Kind: ProtoMixed, Name: "mixed", Port: 24008, Username: "user", Password: "secret"},
	}
	for _, inbound := range cases {
		link := BuildShareURI(inbound, settings)
		nodes, err := ParseExits(link)
		if err != nil || len(nodes) != 1 {
			t.Fatalf("%s local link %q was not importable: %v", inbound.Kind, link, err)
		}
	}
}

func TestShareLinkCredentialsAndOptions(t *testing.T) {
	const password = "a b+c:@/%#?"
	settings := Settings{Domain: "example.org"}
	for _, kind := range []ProtocolKind{ProtoHysteria2, ProtoAnyTLS, ProtoTUIC, ProtoNaive, ProtoMixed, ProtoHTTP, ProtoSnell} {
		in := Inbound{Kind: kind, Name: "test", Port: 24001, Password: password, Username: "user", UUID: NewUUIDv4(), PSK: password}
		nodes, err := ParseExits(BuildShareURI(in, settings))
		if err != nil || len(nodes) != 1 {
			t.Errorf("%s: cannot import local share link: %v", kind, err)
			continue
		}
		fields, err := exitFields(nodes[0])
		key := fieldPassword
		if kind == ProtoSnell {
			key = "psk"
		}
		if err != nil || mapString(fields, key) != password {
			t.Errorf("%s: credentials changed during export", kind)
		}
	}

	nodes, err := ParseExits("tuic://" + NewUUIDv4() + ":secret@example.org:443?udp_relay_mode=quic&serverName=edge.example.org")
	if err != nil || len(nodes) != 1 || nodes[0].Relay != "quic" || nodes[0].TLS == nil || nodes[0].TLS.Name != "edge.example.org" {
		t.Error("TUIC lost independent relay mode or SNI")
	}
	nodes, err = ParseExits("anytls://secret@example.org:443?security=tls&client_fingerprint=chrome")
	if err != nil || len(nodes) != 1 || nodes[0].TLS == nil || nodes[0].TLS.UTLS == nil || nodes[0].TLS.UTLS.Fingerprint != "chrome" {
		t.Error("explicit TLS lost client fingerprint")
	}
	for _, security := range []string{"reality", "unknown"} {
		if _, err := ParseExits("vless://" + NewUUIDv4() + "@example.org:443?security=" + security); err == nil {
			t.Errorf("imported invalid %s settings without TLS", security)
		}
	}
}
