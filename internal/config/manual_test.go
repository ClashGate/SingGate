package config

import (
	"context"
	"crypto/x509"
	"net"
	"testing"
)

func TestManualDNSSelection(t *testing.T) {
	pair := ManualPair{Leaf: &x509.Certificate{DNSNames: []string{"a.example.org", "b.example.org", "a.example.org"}}}
	local := map[string]bool{"192.0.2.5": true}
	var calls int
	lookup := func(_ context.Context, h string) ([]net.IPAddr, error) {
		calls++
		ip := "192.0.2.5"
		if h == "a.example.org" {
			ip = "192.0.2.6"
		}
		return []net.IPAddr{{IP: net.ParseIP(ip)}}, nil
	}
	for _, tc := range []struct {
		current, want string
		both          bool
		queries       int
	}{
		{"a.example.org", "a.example.org", false, 0},
		{"", "b.example.org", false, 2},
		{"", "", true, 2},
	} {
		calls = 0
		local["192.0.2.6"] = tc.both
		got, err := pair.choose(context.Background(), tc.current, local, lookup)
		if err != nil || got.Host != tc.want || len(got.Hosts) != 2 || calls != tc.queries {
			t.Fatalf("%+v %v calls=%d", got, err, calls)
		}
	}
}
