package panel

import (
	"context"
	"strings"

	"github.com/ClashGate/SingGate/internal/config"
)

type meshNode struct {
	Key           string          `json:"key,omitempty"`
	Name          string          `json:"name"`
	Kind          string          `json:"kind"`
	KindLabel     string          `json:"kind_label,omitempty"`
	Listening     bool            `json:"listening"`
	Incompatible  bool            `json:"incompatible,omitempty"`
	Client        *meshNodeClient `json:"client,omitempty"`
	PendingReload bool            `json:"pending_reload,omitempty"`
	PendingDelete bool            `json:"pending_delete,omitempty"`
}

type meshNodeClient struct {
	Type         string   `json:"type"`
	Server       string   `json:"server"`
	Port         int      `json:"port"`
	Password     string   `json:"password"`
	SNI          string   `json:"sni,omitempty"`
	UUID         string   `json:"uuid,omitempty"`
	CC           string   `json:"congestion-controller,omitempty"`
	Cipher       string   `json:"cipher,omitempty"`
	UDP          bool     `json:"udp,omitempty"`
	UDPRelayMode string   `json:"udp-relay-mode,omitempty"`
	SkipVerify   bool     `json:"skip-cert-verify,omitempty"`
	Obfs         string   `json:"obfs,omitempty"`
	Plugin       string   `json:"plugin,omitempty"`
	ALPN         []string `json:"alpn,omitempty"`
	ReduceRTT    bool     `json:"reduce-rtt,omitempty"`
}

func (s *Server) meshExportNodes() ([]meshNode, error) {
	rep, err := s.bridgeSnapshot()
	if err != nil {
		return nil, err
	}
	status := s.ops.QueryCoreStatus(s.paths)
	nodes := make([]meshNode, 0, len(rep.Nodes))
	for _, n := range rep.Nodes {
		row := meshNode{Key: "node:" + n.Name, Name: n.Name, Kind: n.Kind, KindLabel: n.Kind}
		if _, ok := bridgeOutbound(n); ok {
			c := &meshNodeClient{Type: n.Kind, Server: n.Server, Port: n.Port, Password: n.Password, SNI: n.SNI, UUID: n.UUID, CC: n.CC, UDP: true}
			switch n.Kind {
			case "shadowsocks":
				c.Type, c.Cipher = "ss", "aes-256-gcm"
			case "tuic":
				c.UDPRelayMode = "native"
			}
			if n.Kind == "hysteria2" || n.Kind == "tuic" {
				c.ALPN = []string{"h3"}
			}
			row.Client = c
			row.Listening = status.ListeningPorts[n.Port]
		} else {
			row.Incompatible = true
		}
		nodes = append(nodes, row)
	}
	return nodes, nil
}

func (s *Server) meshReadNodes(ctx context.Context, p peerRecord) (peerMessage, error) {
	id, err := s.meshIdentity()
	if err != nil {
		return peerMessage{}, err
	}
	rep, err := s.meshHTTP(ctx, p.Origin, "inbounds", meshFields(id, p))
	if err != nil {
		return peerMessage{}, err
	}
	if rep.Nodes == nil || len(*rep.Nodes) > maxSummaries {
		return peerMessage{}, errIncompatible
	}
	rows := make([]nodeSummary, 0, len(*rep.Nodes))
	for _, n := range *rep.Nodes {
		status := "not-listening"
		if n.Listening {
			status = "listening"
		}
		row := nodeSummary{Name: n.Name, Protocol: config.ProtocolKind(n.Kind), Status: status, Incompatible: true}
		c := n.Client
		if c != nil && !n.Incompatible && !n.PendingReload && !n.PendingDelete && !c.SkipVerify && !c.ReduceRTT && c.Obfs == "" && c.Plugin == "" &&
			(c.UDPRelayMode == "" || c.UDPRelayMode == "native") && (len(c.ALPN) == 0 || len(c.ALPN) == 1 && c.ALPN[0] == "h3") {
			k := c.Type
			if k == "ss" && c.Cipher == "aes-256-gcm" {
				k = "shadowsocks"
			}
			cc := c.CC
			if k == "tuic" && cc == "" {
				cc = "bbr"
			}
			cand := bridgeNode{Name: n.Name, Kind: k, Server: c.Server, Port: c.Port, SNI: c.SNI, UUID: c.UUID, CC: cc, Password: c.Password}
			if o, ok := bridgeOutbound(cand); ok && k == n.Kind {
				row.Outbounds = []map[string]any{o}
				row.Incompatible = false
			}
		}
		if !row.valid() || strings.TrimSpace(n.Name) != n.Name {
			return peerMessage{}, errIncompatible
		}
		rows = append(rows, row)
	}
	return peerMessage{Nodes: &rows, Version: rep.Version}, nil
}
