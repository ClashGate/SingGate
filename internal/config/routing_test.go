package config

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestRoutingValidation(t *testing.T) {
	good := RouteGroup{Name: "work", Members: []string{"direct"}, Matches: []string{"example.org", "2001:db8::/32"}}
	for _, groups := range [][]RouteGroup{
		{good, good}, {{"direct", good.Members, good.Matches}}, {{"bad", []string{"bad"}, good.Matches}}, {{"bad", []string{"direct", "direct"}, good.Matches}}, {{"bad", good.Members, nil}}, {{"bad", good.Members, []string{"https://example.org"}}}, {{"bad", good.Members, []string{"192.0.2.1/34"}}},
	} {
		if (Routing{Groups: groups}).Validate([]string{"direct"}) == nil {
			t.Fatal("invalid group accepted")
		}
	}
	r := Routing{Groups: []RouteGroup{good}}
	if err := r.Validate([]string{"direct"}); err != nil {
		t.Fatal(err)
	}
	r.Clone().Groups[0].Matches[0] = "changed"
	if good.Matches[0] != "example.org" {
		t.Fatal("aliased live rules")
	}
}

func TestClientRoutingDefaults(t *testing.T) {
	nodes := []Inbound{{Name: "office", Kind: ProtoMixed, Port: 1080, Password: TokenHex(8), Username: TokenHex(6)}}
	settings := Settings{Domain: "example.org"}
	original, err := CompileClientSingboxConfig(settings, nodes)
	if err != nil {
		t.Fatal(err)
	}
	var st State
	if err = json.Unmarshal([]byte(`{"schema_version":1}`), &st); err != nil {
		t.Fatal(err)
	}
	raw, err := CompileRoutedClient(settings, nodes, st.LiveClientRouting)
	if err != nil || !bytes.Equal(raw, original) || len(ComputePending(st)) != 0 {
		t.Fatal("upgrade changed defaults")
	}
	st.ClientRouting.Groups = []RouteGroup{{Name: "office", Members: []string{"direct"}, Matches: []string{"example.org"}}}
	raw, err = CompileRoutedClient(settings, nodes, st.ClientRouting)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Route struct {
			Rules []map[string]any
			Final string
			Sets  []map[string]any `json:"rule_set"`
		}
	}
	if json.Unmarshal(raw, &doc) != nil || doc.Route.Final != "proxy" || len(doc.Route.Sets) != 3 || len(doc.Route.Rules) != 5 || doc.Route.Rules[2]["ip_is_private"] != true || doc.Route.Rules[3]["outbound"] != "client:office" || doc.Route.Rules[4]["outbound"] != "direct" {
		t.Fatal("incorrect policy order")
	}
}
