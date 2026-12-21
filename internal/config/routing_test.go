package config

import "testing"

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
