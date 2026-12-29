package config

import (
	"encoding/json"
	"testing"
)

func TestFragmentBoundary(t *testing.T) {
	for _, raw := range []string{
		`{"inbounds":[]}`, `{"outbounds":[]}`, `{"experimental":{}}`, `{"log":{"output":"file"}}`,
		`{"log":{"level":"warn","level":"info"}}`, `{"dns":{"servers":[{"type":"udp","tag":"local","server":"1.1.1.1"}]}}`,
		`{"route":{"rules":[{"inbound":["cluster-in"],"outbound":"direct"}]}}`,
		`{"route":{"final":"peer|Cluster"}}`, `{"route":{"rules":[{"domain":"example.org","outbound":"unknown"}]}}`,
		`{"route":{"rule_set":[]}}`, `{"dns":{"servers":[{"type":"tls","tag":"up","server":"1.1.1.1","tls":{"insecure":true}}]}}`,
	} {
		if _, err := ParseFragment(raw, nil, Routing{}); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
	raw := `{"dns":{"servers":[{"type":"udp","tag":"up","server":"1.1.1.1"}],"final":"up"},"route":{"rules":[{"domain_suffix":"example.org","outbound":"direct"}]}}`
	cc := ClusterCompile{Inbound: &ClusterInbound{Port: 8888, Password: "secret"}}
	b, e := CompileRoutedServer(NewPaths(t.TempDir()), Settings{CertMode: CertModeManual, LiveFragment: raw}, nil, nil, Routing{}, cc)
	if e != nil {
		t.Fatal(e)
	}
	var doc struct {
		Route struct{ Rules []customRule }
		DNS   struct{ Servers []map[string]any }
	}
	if json.Unmarshal(b, &doc) != nil || len(doc.DNS.Servers) != 2 || doc.DNS.Servers[0]["tag"] != "local" || len(doc.Route.Rules) != 2 || len(doc.Route.Rules[0].Inbound) != 1 || doc.Route.Rules[0].Inbound[0] != "cluster-in" || doc.Route.Rules[0].Outbound != "direct" || doc.Route.Rules[1].Suffix != "example.org" {
		t.Fatal("incorrect relay order or DNS")
	}
}
