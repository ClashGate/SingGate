package panel

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
)

var errPeer = errors.New("peer unavailable")

// Accept an origin only. Paths are fixed by the protocol and redirects are
// never followed. No environment proxies, resolver fallback or shared pool.
func peerOrigin(raw string) (string, error) {
	if len(raw) > 300 {
		return "", errPeer
	}
	u, e := url.Parse(raw)
	if e != nil || !sourceURL(u) || u.RawQuery != "" || u.ForceQuery || u.RawPath != "" || u.Path != "" && u.Path != "/" || strings.ContainsAny(raw, "#%") || strings.HasSuffix(u.Host, ":") {
		return "", errPeer
	}
	host := strings.ToLower(u.Hostname())
	if ip, e := netip.ParseAddr(host); e == nil {
		if !peerIP(ip) {
			return "", errPeer
		}
		host = ip.Unmap().String()
	} else if !config.IsValidDomain(host, false) || host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") {
		return "", errPeer
	}
	port := 443
	if u.Port() != "" {
		port, e = strconv.Atoi(u.Port())
		if e != nil || port < 1 || port > 65535 {
			return "", errPeer
		}
	}
	if port == 443 {
		return "https://" + config.BracketHost(host), nil
	}
	return "https://" + net.JoinHostPort(host, strconv.Itoa(port)), nil
}

func peerIP(ip netip.Addr) bool {
	return config.IsPublicIP(ip) && ip.Unmap() != netip.MustParseAddr("168.63.129.16")
}
func checkPeerIPs(ips []netip.Addr, self map[netip.Addr]bool) error {
	if len(ips) == 0 {
		return errPeer
	}
	for _, ip := range ips {
		if !peerIP(ip) || self[ip.Unmap()] {
			return errPeer
		}
	}
	return nil
}

func peerDial(settings config.Settings) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, e := net.SplitHostPort(address)
		if e != nil {
			return nil, errPeer
		}
		self := map[netip.Addr]bool{}
		addrs, e := net.InterfaceAddrs()
		if e != nil {
			return nil, errPeer
		}
		for _, addr := range addrs {
			if p, e := netip.ParsePrefix(addr.String()); e == nil {
				self[p.Addr().Unmap()] = true
			}
		}
		if ip, e := netip.ParseAddr(settings.ServerIP); e == nil {
			self[ip.Unmap()] = true
		}
		own := config.BaseDomain(settings)
		if own == "" || strings.EqualFold(host, own) {
			return nil, errPeer
		}
		ownIPs, e := net.DefaultResolver.LookupNetIP(ctx, "ip", own)
		if e != nil || len(ownIPs) == 0 {
			return nil, errPeer
		}
		for _, ip := range ownIPs {
			self[ip.Unmap()] = true
		}
		ips, e := checkedPublicIPs(ctx, host)
		if e != nil || checkPeerIPs(ips, self) != nil {
			return nil, errPeer
		}
		d := net.Dialer{Timeout: 3 * time.Second}
		for _, ip := range ips {
			c, e := d.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
			if e == nil {
				return c, nil
			}
		}
		return nil, errPeer
	}
}

type peerMessage struct {
	PortChanges []string       `json:"port_changes,omitempty"`
	Nodes       *[]nodeSummary `json:"nodes,omitempty"`
	Relay       *clusterRelay  `json:"relay,omitempty"`
	Sync        *syncBundle    `json:"sync,omitempty"`
	Key         string         `json:"key,omitempty"`
	Token       string         `json:"token,omitempty"`
	Version     string         `json:"version,omitempty"`
	NodeName    string         `json:"node_name,omitempty"`
}

func parsePeer(r io.Reader) (peerMessage, error) {
	return parsePeerLimit(r, 1024)
}

func parsePeerLimit(r io.Reader, limit int64) (peerMessage, error) {
	var m peerMessage
	raw, e := io.ReadAll(io.LimitReader(r, limit+1))
	if e != nil || int64(len(raw)) > limit {
		return m, errPeer
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&m) != nil || d.Decode(new(any)) != io.EOF {
		return m, errPeer
	}
	return m, nil
}

func (s *Server) callPeer(ctx context.Context, origin, action, token, key string) (peerMessage, error) {
	return s.callPeerPayload(ctx, origin, action, token, peerMessage{Key: key})
}

func (s *Server) callPeerPayload(ctx context.Context, origin, action, token string, payload peerMessage) (peerMessage, error) {
	var empty peerMessage
	st, e := config.LoadState(s.paths)
	canonical, invalid := peerOrigin(origin)
	if e != nil || invalid != nil || canonical != origin || origin == config.PanelBaseURL(st.Settings) {
		return empty, errPeer
	}
	b, _ := json.Marshal(payload)
	req, e := http.NewRequestWithContext(ctx, "POST", origin+"/api/peer/"+action, bytes.NewReader(b))
	if e != nil {
		return empty, errPeer
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	var transport http.RoundTripper = &http.Transport{DialContext: peerDial(st.Settings), TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}, DisableCompression: true, DisableKeepAlives: true, MaxResponseHeaderBytes: 8192}
	if s.cluster.transport != nil {
		transport = s.cluster.transport
	}
	timeout := 10 * time.Second
	if action == "sync-config" {
		timeout = 60 * time.Second
	}
	client := http.Client{Transport: transport, Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return errPeer }}
	resp, e := client.Do(req)
	if e != nil {
		return empty, errPeer
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 {
		return empty, errMeshPassword
	}
	if resp.StatusCode == 403 {
		return empty, errDenied
	}
	if resp.StatusCode == 422 || resp.StatusCode == 404 {
		return empty, errIncompatible
	}
	if resp.StatusCode != 200 {
		return empty, errPeer
	}
	if action == "inventory" {
		const maxInventoryBytes = 512 * 1024
		raw, e := io.ReadAll(io.LimitReader(resp.Body, maxInventoryBytes+1))
		if e != nil || len(raw) > maxInventoryBytes {
			return empty, errIncompatible
		}
		var reply peerMessage
		d := json.NewDecoder(bytes.NewReader(raw))
		d.DisallowUnknownFields()
		if d.Decode(&reply) != nil || d.Decode(new(any)) != io.EOF || reply.Key != "" || reply.Token != "" || reply.Nodes == nil || len(*reply.Nodes) > maxSummaries || !panelVersion.MatchString(reply.Version) {
			return empty, errIncompatible
		}
		for _, n := range *reply.Nodes {
			if !n.valid() {
				return empty, errIncompatible
			}
		}
		return reply, nil
	}
	if action == "sync-config" {
		return parsePeerLimit(resp.Body, 32768)
	}
	return parsePeer(resp.Body)
}
