package panel

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/ClashGate/SingGate/internal/config"
)

var meshUUID = regexp.MustCompile("^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$")

type commonNode struct {
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Server   string `json:"server,omitempty"`
	Port     int    `json:"port,omitempty"`
	SNI      string `json:"sni,omitempty"`
	UUID     string `json:"uuid,omitempty"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
	Protocol string `json:"protocol,omitempty"`
	CC       string `json:"cc,omitempty"`
}

func meshViewName(name string) bool {
	return name != "" && len(name) <= 256 && !strings.ContainsAny(name, "\r\n\x00")
}

func commonOutbound(n commonNode) (map[string]any, bool) {
	if !config.NodeNameRe.MatchString(n.Name) || n.Port < 1 || n.Port > 65535 ||
		(!config.IsValidDomain(n.Server, false) && !config.IsIP(n.Server)) ||
		len(n.Password) < 1 || len(n.Password) > 256 || strings.ContainsAny(n.Password, "\r\n\x00") {
		return nil, false
	}
	o := map[string]any{"type": n.Kind, "tag": n.Name, "server": n.Server, "server_port": n.Port, "password": n.Password}
	switch n.Kind {
	case "shadowsocks":
		if n.SNI != "" || n.UUID != "" || n.CC != "" || n.Username != "" || n.Protocol != "" {
			return nil, false
		}
		o["method"] = "aes-256-gcm"
	case "naive":
		if n.UUID != "" || n.CC != "" ||
			len(n.Username) < 1 || len(n.Username) > 64 || strings.ContainsAny(n.Username, ":\r\n\x00") ||
			(!config.IsValidDomain(n.SNI, false) && !config.IsIP(n.SNI)) ||
			(n.Protocol != "" && n.Protocol != "https" && n.Protocol != "quic") {
			return nil, false
		}
		o["username"] = n.Username
		o["udp_over_tcp"] = true
		if n.Protocol == "quic" {
			o["quic"] = true
		}
		o["tls"] = map[string]any{"enabled": true, "server_name": n.SNI}
	case "anytls", "hysteria2", "tuic":
		if n.Username != "" || n.Protocol != "" || (!config.IsValidDomain(n.SNI, false) && !config.IsIP(n.SNI)) {
			return nil, false
		}
		tlsOptions := map[string]any{"enabled": true, "server_name": n.SNI}
		if n.Kind != "anytls" {
			tlsOptions["alpn"] = []string{"h3"}
		}
		o["tls"] = tlsOptions
		if n.Kind == "tuic" {
			if !meshUUID.MatchString(n.UUID) || !slices.Contains([]string{"bbr", "cubic", "new_reno"}, n.CC) {
				return nil, false
			}
			o["uuid"], o["congestion_control"], o["udp_relay_mode"] = n.UUID, n.CC, "native"
			o["zero_rtt_handshake"] = false
		} else if n.UUID != "" || n.CC != "" {
			return nil, false
		}
	default:
		return nil, false
	}
	return o, true
}

type meshNode struct {
	Port          int             `json:"port"`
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
	Type              string   `json:"type"`
	Server            string   `json:"server"`
	Port              int      `json:"port"`
	Username          string   `json:"username,omitempty"`
	Password          string   `json:"password"`
	Protocol          string   `json:"protocol,omitempty"`
	SNI               string   `json:"sni,omitempty"`
	UUID              string   `json:"uuid,omitempty"`
	CC                string   `json:"congestion-controller,omitempty"`
	Cipher            string   `json:"cipher,omitempty"`
	UDP               bool     `json:"udp,omitempty"`
	UDPOverTCP        bool     `json:"udp-over-tcp,omitempty"`
	UDPOverTCPVersion int      `json:"udp-over-tcp-version,omitempty"`
	UDPRelayMode      string   `json:"udp-relay-mode,omitempty"`
	SkipVerify        bool     `json:"skip-cert-verify,omitempty"`
	Obfs              string   `json:"obfs,omitempty"`
	Plugin            string   `json:"plugin,omitempty"`
	ALPN              []string `json:"alpn,omitempty"`
	ReduceRTT         bool     `json:"reduce-rtt,omitempty"`
}

func (s *Server) meshExportNodes() ([]meshNode, error) {
	st, err := config.LoadState(s.paths)
	if err != nil || len(st.Live) > maxSummaries {
		return nil, errPeer
	}
	status := s.ops.QueryCoreStatus(s.paths)
	nodes := make([]meshNode, 0, len(st.Live))
	host := config.BaseDomain(st.Settings)
	for _, local := range st.Live {
		n := commonNode{Name: local.Name, Kind: string(local.Kind), Port: local.Port, Server: host, Password: local.Password}
		if local.Kind != config.ProtoShadowsocks {
			n.SNI = host
		}
		if local.Kind == config.ProtoNaive {
			n.Username = local.Username
			n.Protocol = "https"
		}
		if local.Kind == config.ProtoTUIC {
			n.UUID, n.CC = local.UUID, local.CongestionControl
			if n.CC == "" {
				n.CC = "bbr"
			}
		}
		row := meshNode{Port: n.Port, Listening: status.ListeningPorts[n.Port], Key: "node:" + local.ID, Name: n.Name, Kind: n.Kind, KindLabel: protocolLabel(local.Kind)}
		if _, ok := commonOutbound(n); ok && local.Obfs == "" {
			c := &meshNodeClient{Type: n.Kind, Server: n.Server, Port: n.Port, Username: n.Username, Password: n.Password, Protocol: n.Protocol, SNI: n.SNI, UUID: n.UUID, CC: n.CC, UDP: true}
			switch n.Kind {
			case "shadowsocks":
				c.Type, c.Cipher = "ss", "aes-256-gcm"
			case "naive":
				c.UDPOverTCP = true
			case "tuic":
				c.UDPRelayMode = "native"
			}
			if n.Kind == "hysteria2" || n.Kind == "tuic" {
				c.ALPN = []string{"h3"}
			}
			row.Client = c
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
	if !panelVersion.MatchString(rep.Version) || rep.Nodes == nil || len(*rep.Nodes) > maxSummaries {
		return peerMessage{}, errIncompatible
	}
	rows := make([]nodeSummary, 0, len(*rep.Nodes))
	for _, n := range *rep.Nodes {
		status := "not-listening"
		if n.Listening {
			status = "listening"
		}
		row := nodeSummary{Key: n.Key, Name: n.Name, Protocol: config.ProtocolKind(n.Kind), Status: status, Incompatible: true}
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
			sni := c.SNI
			if k == "naive" && sni == "" {
				sni = c.Server
			}
			cand := commonNode{Name: n.Name, Kind: k, Server: c.Server, Port: c.Port, SNI: sni, UUID: c.UUID, Username: c.Username, Password: c.Password, Protocol: c.Protocol, CC: cc}
			if o, ok := commonOutbound(cand); ok && k == n.Kind {
				row.Outbounds = []map[string]any{o}
				row.Incompatible = false
			}
		}
		row.ClashCompatible = config.EvaluateOutboundsClashCompat(row.Protocol, row.Outbounds)
		if !row.valid() || strings.TrimSpace(n.Name) != n.Name {
			return peerMessage{}, errIncompatible
		}
		rows = append(rows, row)
	}
	nodeName := rep.NodeName
	if nodeName == "" {
		nodeName = rep.Name
	}
	return peerMessage{Nodes: &rows, Version: rep.Version, NodeName: nodeName}, nil
}
