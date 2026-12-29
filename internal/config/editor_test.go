package config

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestServerEditorPreservesHiddenRouting(t *testing.T) {
	var n Exit
	if err := json.Unmarshal([]byte(`{"type":"vless","tag":"exit","server":"old.example.net","server_port":8443,"uuid":"private-uuid","transport":{"type":"ws","path":"/private"},"tls":{"enabled":true,"server_name":"old.example.net"}}`), &n); err != nil {
		t.Fatal(err)
	}
	st := State{Inbounds: []Inbound{{ID: "in1", Kind: ProtoHysteria2, Name: "Local", Port: 28777, Password: "private-password"}},
		Sources:       []Source{{ID: "src", Name: "Office", URL: "https://example.net/private-feed", Nodes: []Exit{n}}},
		ImportedNodes: []ImportedNode{{Tag: "remote-import", Outbounds: []map[string]any{{"type": "tuic", "password": "private-peer"}}}},
		Routing: Routing{Final: "remote-import", Groups: []RouteGroup{
			{Name: "work", Members: []string{"peer|Cluster", "exit", "remote-import", "direct"}, Matches: []string{"example.org"}},
			{Name: "hidden", Members: []string{"remote-import"}, Matches: []string{"peer.example.org"}},
		}}}
	cc := ClusterCompile{Inbound: &ClusterInbound{Port: 28999, Password: "private-cluster"}, Exits: []ClusterExit{{Tag: "peer|Cluster"}}, Imported: st.ImportedNodes}
	doc, e := ServerEditorDocument(st)
	if e != nil {
		t.Fatal(e)
	}
	for _, secret := range []string{"private", "peer", "remote-import", "hidden", "cluster-in", "|Cluster"} {
		if strings.Contains(doc, secret) {
			t.Fatalf("editor leaked %q", secret)
		}
	}
	edited := strings.NewReplacer("Local", "NewLocal", "28777", "28778", "old.example.net", "new.example.net", `"tag": "exit"`, `"tag": "new-exit"`, "example.org", "example.com").Replace(doc)
	next, e := StageServerEditor(st, []byte(edited), cc, nil)
	if e != nil {
		t.Fatal(e)
	}
	if next.Inbounds[0].Name != "NewLocal" || next.Inbounds[0].Port != 28778 || next.Inbounds[0].Password != st.Inbounds[0].Password || st.Inbounds[0].Port != 28777 {
		t.Fatal("bad inbound update")
	}
	got := next.Sources[0].Nodes[0]
	b, _ := json.Marshal(got)
	if next.Sources[0].URL != st.Sources[0].URL || got.Tag != "new-exit" || got.Server != "new.example.net" || got.TLS.Name != got.Server || got.UUID != n.UUID || !strings.Contains(string(b), "/private") {
		t.Fatal("native exit lost fields")
	}
	if next.Routing.Final != st.Routing.Final || !reflect.DeepEqual(next.Routing.Groups[1], st.Routing.Groups[1]) || next.Routing.Groups[0].Matches[0] != "example.com" || !reflect.DeepEqual(next.Routing.Groups[0].Members, []string{"peer|Cluster", "new-exit", "remote-import", "direct"}) {
		t.Fatal("unexpected route or hidden priority")
	}
	for _, change := range [][2]string{
		{"28777", "28999"}, {"28777", "443"}, {`"in1"`, `"unknown"`}, {`"exit"`, `"remote-import"`}, {`"exit"`, `"peer|Cluster"`},
		{`"direct"`, `"missing"`}, {`"type": "hysteria2"`, `"type": "tuic"`}, {`"tag": "Local"`, `"tag": "Local","password":"unsafe"`},
		{`"tag": "Local"`, `"tag": "Local","tag":"duplicate"`}, {`"server_port": 8443`, `"server_port": 0`},
	} {
		bad := strings.Replace(doc, change[0], change[1], 1)
		if _, e := StageServerEditor(st, []byte(bad), cc, nil); bad == doc || e == nil {
			t.Errorf("accepted invalid change %q", change)
		}
	}
}

func TestServerEditorRoutingRoundTrip(t *testing.T) {
	st := State{Routing: DefaultServerRouting("en")}
	raw, err := ServerEditorDocument(st)
	if err != nil {
		t.Fatal(err)
	}
	got, err := StageServerEditor(st, []byte(raw), ClusterCompile{}, nil)
	if err != nil || !reflect.DeepEqual(got.Routing, st.Routing) || got.CustomDraft != nil {
		t.Fatal("unchanged defaults became a draft", err)
	}
	raw = strings.Replace(raw, `"all_exits": true`, `"all_exits": false`, 1)
	got, err = StageServerEditor(st, []byte(raw), ClusterCompile{}, nil)
	if err != nil || got.Routing.Groups[0].AllExits || !got.Routing.Groups[1].AllExits {
		t.Fatal("all_exits did not toggle", err)
	}
	st.Settings.LiveFragment = `{"route":{"rules":[{"domain_suffix":"one.example","outbound":"direct"}],"final":"direct"}}`
	raw, err = ServerEditorDocument(st)
	if err != nil {
		t.Fatal(err)
	}
	got, err = StageServerEditor(st, []byte(strings.Replace(raw, "one.example", "two.example", 1)), ClusterCompile{}, nil)
	if err != nil || len(got.Routing.Groups) != len(st.Routing.Groups)+1 || got.Routing.Groups[0].Matches[0] != "two.example" || got.Routing.Final != "direct" || got.CustomDraft == nil || *got.CustomDraft != "" {
		t.Fatal("legacy override did not move to panel rules", err)
	}
}
