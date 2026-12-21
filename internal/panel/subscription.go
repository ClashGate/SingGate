package panel

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
)

var specialNetworks = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("2001::/32"),
	netip.MustParsePrefix("2001:2::/48"), netip.MustParsePrefix("2001:10::/28"),
	netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("3fff::/20"),
}

var globallyRoutableIPv4Exceptions = []netip.Addr{
	netip.MustParseAddr("192.0.0.9"),
	netip.MustParseAddr("192.0.0.10"),
	netip.MustParseAddr("192.0.0.192"),
}

func publicIP(ip netip.Addr) bool {
	if ip.Is4In6() {
		return false
	}
	ip = ip.Unmap()
	if ip.Is4() {
		if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() || ip == netip.MustParseAddr("255.255.255.255") {
			return false
		}
		if slices.Contains(globallyRoutableIPv4Exceptions, ip) {
			return true
		}
		for _, prefix := range specialNetworks {
			if prefix.Addr().Is4() && prefix.Contains(ip) {
				return false
			}
		}
		return true
	}
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" || !netip.MustParsePrefix("2000::/3").Contains(ip) {
		return false
	}
	for _, p := range specialNetworks {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

var lookupSourceIPs = func(ctx context.Context, host string) ([]netip.Addr, error) {
	return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
}

var dialSourceAddress = func(ctx context.Context, network, address string) (net.Conn, error) {
	dialer := net.Dialer{Timeout: 4 * time.Second}
	return dialer.DialContext(ctx, network, address)
}

func sourceURL(u *url.URL) bool {
	return u != nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.Fragment == "" && len(u.String()) <= 4096
}

// Resolve once per connection, reject mixed answers and dial only a checked
// literal. Keep the original hostname for TLS. No environment proxy or pooling.
func publicDial(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, e := net.SplitHostPort(address)
	if e != nil {
		return nil, config.ErrImport
	}
	ips, e := lookupSourceIPs(ctx, host)
	if e != nil || len(ips) == 0 {
		return nil, config.ErrImport
	}
	for _, ip := range ips {
		if !publicIP(ip) {
			return nil, config.ErrImport
		}
	}
	for _, ip := range ips {
		c, e := dialSourceAddress(ctx, network, net.JoinHostPort(ip.Unmap().String(), port))
		if e == nil {
			return c, nil
		}
	}
	return nil, config.ErrImport
}
func allowRedirect(r *http.Request, via []*http.Request) error {
	if len(via) > 3 || !sourceURL(r.URL) {
		return config.ErrImport
	}
	host := r.URL.Hostname()
	if ip, err := netip.ParseAddr(host); err == nil {
		if !publicIP(ip) {
			return config.ErrImport
		}
	} else {
		ips, err := lookupSourceIPs(r.Context(), host)
		if err != nil || len(ips) == 0 {
			return config.ErrImport
		}
		for _, ip := range ips {
			if !publicIP(ip) {
				return config.ErrImport
			}
		}
	}
	r.Header.Del("Referer")
	r.Header.Del("Authorization")
	return nil
}
func fetchSubscription(ctx context.Context, raw string) (string, error) {
	req, e := http.NewRequestWithContext(ctx, "GET", raw, nil)
	if e != nil || !sourceURL(req.URL) {
		return "", config.ErrImport
	}
	resp, e := sourceSubscriptionClient().Do(req)
	if e != nil {
		return "", config.ErrImport
	}
	return readSubscription(resp)
}

func sourceSubscriptionClient() *http.Client {
	return &http.Client{Timeout: 12 * time.Second, CheckRedirect: allowRedirect, Transport: &http.Transport{
		DialContext: publicDial, DisableKeepAlives: true, DisableCompression: true, MaxResponseHeaderBytes: 32768,
	}}
}

func readSubscription(resp *http.Response) (string, error) {
	defer resp.Body.Close()
	if resp.StatusCode != 200 || resp.ContentLength > config.MaxImport {
		return "", config.ErrImport
	}
	b, e := io.ReadAll(io.LimitReader(resp.Body, config.MaxImport+1))
	if e != nil {
		return "", fmt.Errorf("read subscription: %w", e)
	}
	if len(b) > config.MaxImport {
		return "", config.ErrImport
	}
	return string(b), nil
}
