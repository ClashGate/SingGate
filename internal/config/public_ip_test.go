package config

import (
	"net/netip"
	"testing"
)

func TestPublicIPAddressPolicy(t *testing.T) {
	for _, test := range []struct {
		address string
		public  bool
	}{
		{"8.8.8.8", true},
		{"1.1.1.1", true},
		{"168.63.129.16", true},
		{"192.0.0.9", true},
		{"192.0.0.10", true},
		{"192.0.0.192", true},
		{"192.31.196.1", true},
		{"192.52.193.1", true},
		{"192.175.48.1", true},
		{"2001:1::1", true},
		{"2001:1::2", true},
		{"2001:3::1", true},
		{"2001:4:112::1", true},
		{"2001:20::1", true},
		{"2001:30::1", true},
		{"2001:4860:4860::8888", true},
		{"2620:4f:8000::1", true},
		{"::ffff:8.8.8.8", true},
		{"::ffff:192.0.0.192", true},
		{"0.0.0.0", false},
		{"0.0.0.1", false},
		{"127.0.0.1", false},
		{"10.0.0.1", false},
		{"172.16.0.1", false},
		{"192.168.1.1", false},
		{"169.254.169.254", false},
		{"100.64.0.1", false},
		{"192.0.0.1", false},
		{"192.0.0.8", false},
		{"192.0.0.11", false},
		{"192.0.2.1", false},
		{"192.88.99.1", false},
		{"198.18.0.1", false},
		{"198.51.100.1", false},
		{"203.0.113.1", false},
		{"224.0.0.1", false},
		{"240.0.0.1", false},
		{"255.255.255.255", false},
		{"::", false},
		{"::1", false},
		{"fc00::1", false},
		{"fd12:3456::1", false},
		{"fe80::1", false},
		{"fe80::1%eth0", false},
		{"ff02::1", false},
		{"64:ff9b::1", false},
		{"100::1", false},
		{"2001::1", false},
		{"2001:2::1", false},
		{"2001:5::1", false},
		{"2001:10::1", false},
		{"2001:db8::1", false},
		{"2002::1", false},
		{"3fff::1", false},
		{"2001:4860:4860::8888%eth0", false},
		{"::ffff:127.0.0.1", false},
		{"::ffff:169.254.169.254", false},
		{"::ffff:10.0.0.1", false},
	} {
		t.Run(test.address, func(t *testing.T) {
			ip := netip.MustParseAddr(test.address)
			if got := IsPublicIP(ip); got != test.public {
				t.Fatalf("IsPublicIP(%s) = %t, want %t", ip, got, test.public)
			}
			if ip.Is4In6() && IsPublicIP(ip) != IsPublicIP(ip.Unmap()) {
				t.Fatalf("mapped and native policy differ for %s", ip)
			}
		})
	}
	if IsPublicIP(netip.Addr{}) {
		t.Fatal("invalid address accepted")
	}
}
