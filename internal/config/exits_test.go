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
