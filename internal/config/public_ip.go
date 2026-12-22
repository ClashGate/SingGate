package config

import "net/netip"

var nonPublicNetworks = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("3fff::/20"),
}

var publicIPv4Exceptions = []netip.Addr{
	netip.MustParseAddr("192.0.0.9"),
	netip.MustParseAddr("192.0.0.10"),
	netip.MustParseAddr("192.0.0.192"),
}

var publicIPv6Exceptions = []netip.Prefix{
	netip.MustParsePrefix("2001:1::1/128"),
	netip.MustParsePrefix("2001:1::2/128"),
	netip.MustParsePrefix("2001:3::/32"),
	netip.MustParsePrefix("2001:4:112::/48"),
	netip.MustParsePrefix("2001:20::/28"),
	netip.MustParsePrefix("2001:30::/28"),
}

// IsPublicIP follows the IANA special-purpose registries' globally reachable
// flag. IPv4-mapped addresses have exactly the same policy as native IPv4.
func IsPublicIP(ip netip.Addr) bool {
	if !ip.IsValid() || ip.Zone() != "" {
		return false
	}
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() || ip.IsUnspecified() || ip == netip.IPv4Unspecified() {
		return false
	}
	for _, exception := range publicIPv4Exceptions {
		if ip == exception {
			return true
		}
	}
	for _, exception := range publicIPv6Exceptions {
		if exception.Contains(ip) {
			return true
		}
	}
	if ip.Is6() && !netip.MustParsePrefix("2000::/3").Contains(ip) {
		return false
	}
	for _, network := range nonPublicNetworks {
		if network.Addr().Is4() == ip.Is4() && network.Contains(ip) {
			return false
		}
	}
	return true
}
