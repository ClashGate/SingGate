package panel

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
)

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

func checkedPublicIPs(ctx context.Context, host string) ([]netip.Addr, error) {
	if ip, err := netip.ParseAddr(host); err == nil {
		if !config.IsPublicIP(ip) {
			return nil, config.ErrImport
		}
		return []netip.Addr{ip.Unmap()}, nil
	}
	ips, err := lookupSourceIPs(ctx, host)
	if err != nil || len(ips) == 0 {
		return nil, config.ErrImport
	}
	checked := make([]netip.Addr, 0, len(ips))
	for _, ip := range ips {
		if !config.IsPublicIP(ip) {
			return nil, config.ErrImport
		}
		checked = append(checked, ip.Unmap())
	}
	return checked, nil
}

// Resolve once per connection, reject mixed answers and dial only a checked
// literal. Keep the original hostname for TLS. No environment proxy or pooling.
func publicDial(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, e := net.SplitHostPort(address)
	if e != nil {
		return nil, config.ErrImport
	}
	ips, e := checkedPublicIPs(ctx, host)
	if e != nil {
		return nil, e
	}
	for _, ip := range ips {
		c, e := dialSourceAddress(ctx, network, net.JoinHostPort(ip.String(), port))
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
	if _, err := checkedPublicIPs(r.Context(), r.URL.Hostname()); err != nil {
		return err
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
