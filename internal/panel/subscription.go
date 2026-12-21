package panel

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
)

var specialNetworks = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("3fff::/20"),
}

func publicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" || ip.Is6() && !netip.MustParsePrefix("2000::/3").Contains(ip) {
		return false
	}
	for _, p := range specialNetworks {
		if p.Contains(ip) {
			return false
		}
	}
	return true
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
	ips, e := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if e != nil || len(ips) == 0 {
		return nil, config.ErrImport
	}
	for _, ip := range ips {
		if !publicIP(ip) {
			return nil, config.ErrImport
		}
	}
	d := net.Dialer{Timeout: 4 * time.Second}
	for _, ip := range ips {
		c, e := d.DialContext(ctx, network, net.JoinHostPort(ip.Unmap().String(), port))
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
	r.Header.Del("Referer")
	return nil
}
func fetchSubscription(ctx context.Context, raw string) (string, error) {
	req, e := http.NewRequestWithContext(ctx, "GET", raw, nil)
	if e != nil || !sourceURL(req.URL) {
		return "", config.ErrImport
	}
	client := http.Client{Timeout: 12 * time.Second, CheckRedirect: allowRedirect, Transport: &http.Transport{
		DialContext: publicDial, DisableKeepAlives: true, DisableCompression: true, MaxResponseHeaderBytes: 32768,
	}}
	resp, e := client.Do(req)
	if e != nil {
		return "", config.ErrImport
	}
	return readSubscription(resp)
}

func readSubscription(resp *http.Response) (string, error) {
	defer resp.Body.Close()
	if resp.StatusCode != 200 || resp.ContentLength > config.MaxImport {
		return "", config.ErrImport
	}
	b, e := io.ReadAll(io.LimitReader(resp.Body, config.MaxImport+1))
	if e != nil || len(b) > config.MaxImport {
		return "", config.ErrImport
	}
	return string(b), nil
}
