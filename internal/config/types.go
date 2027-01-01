package config

// CertMode identifies how HTTPS certificates are obtained.
type CertMode string

const (
	CertModeIP       CertMode = "ip"
	CertModePort     CertMode = "port"
	CertModeDNS      CertMode = "dns"
	CertModeCFOrigin CertMode = "cf-origin"
	CertModeManual   CertMode = "manual"
)

// TLSEnv controls which ACME CA endpoint sing-box contacts.
type TLSEnv string

const (
	TLSProduction TLSEnv = "production"
	TLSStaging    TLSEnv = "staging"
)

// ProtocolKind identifies supported inbound protocols.
type ProtocolKind string

const (
	ProtoHysteria2        ProtocolKind = "hysteria2"
	ProtoTUIC             ProtocolKind = "tuic"
	ProtoReality          ProtocolKind = "vless-reality"
	ProtoAnyTLS           ProtocolKind = "anytls"
	ProtoNaive            ProtocolKind = "naive"
	ProtoSnell            ProtocolKind = "snell"
	ProtoShadowTLS        ProtocolKind = "shadowtls"
	ProtoVMessHTTPUpgrade ProtocolKind = "vmess-httpupgrade"
	ProtoVMessWS          ProtocolKind = "vmess-ws" // v0.10 installations only
	ProtoShadowsocks      ProtocolKind = "shadowsocks"
	ProtoMixed            ProtocolKind = "mixed"
	ProtoMASQUE           ProtocolKind = "masque"
	ProtoHTTP             ProtocolKind = "http"
	ProtoIKEv2            ProtocolKind = "ikev2"
	ProtoSSTP             ProtocolKind = "sstp"
	ProtoWireGuard        ProtocolKind = "wireguard"
	ProtoOpenVPN          ProtocolKind = "openvpn"
	ProtoCloudflared      ProtocolKind = "cloudflared"
	ProtoTailscale        ProtocolKind = "tailscale"
)

// TailscaleSettings configures the server-side sing-box Tailscale endpoint (Exit Node, SSH) and optional self-hosted DERP relay.
type TailscaleSettings struct {
	Enabled           bool     `json:"enabled,omitempty"`
	AuthKey           string   `json:"auth_key,omitempty"`
	ControlURL        string   `json:"control_url,omitempty"`
	Hostname          string   `json:"hostname,omitempty"`
	AdvertiseExitNode bool     `json:"advertise_exit_node,omitempty"`
	AdvertiseRoutes   []string `json:"advertise_routes,omitempty"`
	SSHServer         bool     `json:"ssh_server,omitempty"`
	DERPEnabled       bool     `json:"derp_enabled,omitempty"`
	DERPPort          int      `json:"derp_port,omitempty"`
	DERPSTUNPort      int      `json:"derp_stun_port,omitempty"`
}

// Settings holds persisted server and certificate settings in state.json.
type Settings struct {
	CertMode       CertMode     `json:"cert_mode"`
	ManualSource   ManualSource `json:"manual_source,omitempty"`
	Domain         string       `json:"domain"`
	ServerIP       string       `json:"server_ip"`
	TLSEnv         TLSEnv       `json:"tls_env"`
	ACMETLSALPN    bool         `json:"acme_tls_alpn,omitempty"`
	ACMEServer     string       `json:"acme_server,omitempty"`
	CFToken        string       `json:"cf_token,omitempty"`
	Email          string       `json:"email,omitempty"`
	PanelPort      int          `json:"panel_port"`
	ClashAPIPort   int          `json:"clash_api_port"`
	ClashAPISecret string       `json:"clash_api_secret"`
	// SingBoxAPIPort is the loopback gRPC-Web API used by the official dashboard.
	SingBoxAPIPort int    `json:"singbox_api_port,omitempty"`
	Lang           string `json:"lang"`
	ListenAddr     string `json:"listen_addr,omitempty"`
	// AutoUpdate: weekly automatic update of the panel and the sing-box core (v0.03, ClashGate auto_update).
	AutoUpdate bool `json:"auto_update,omitempty"`
	// MCP JSON-RPC API (v0.15, off by default).
	MCPEnabled bool   `json:"mcp_enabled,omitempty"`
	MCPToken   string `json:"mcp_token,omitempty"`
	// Official sing-box graphical client Remote Control over /singbox-api (v0.39, off by default).
	RemoteControlEnabled bool   `json:"remote_control_enabled,omitempty"`
	RemoteControlToken   string `json:"remote_control_token,omitempty"`
	// NodeName is the friendly name shown to other panels in a cluster.
	NodeName     string `json:"node_name,omitempty"`
	LiveFragment string `json:"live_fragment,omitempty"`
	// CustomServerEnabled opens the fragment editor.
	// Turning it on or off does not copy the file, restore a template, or reload the core.
	CustomServerEnabled bool `json:"custom_server_enabled,omitempty"`
	// Tailscale configures optional Exit Node, Tailscale SSH, and self-hosted DERP (v0.42).
	Tailscale TailscaleSettings `json:"tailscale,omitempty"`
}

// Inbound represents one managed proxy inbound node.
type Inbound struct {
	ID                string       `json:"id"`
	Kind              ProtocolKind `json:"kind"`
	Name              string       `json:"name"`
	Port              int          `json:"port"`
	Created           int64        `json:"created"`
	Password          string       `json:"password,omitempty"`
	Username          string       `json:"username,omitempty"`
	UUID              string       `json:"uuid,omitempty"`
	PSK               string       `json:"psk,omitempty"`
	SNI               string       `json:"sni,omitempty"`
	InnerPassword     string       `json:"inner_password,omitempty"`
	WSHost            string       `json:"ws_host,omitempty"`
	WSPath            string       `json:"ws_path,omitempty"`
	CongestionControl string       `json:"congestion_control,omitempty"`
	Obfs              string       `json:"obfs,omitempty"`
	ObfsPassword      string       `json:"obfs_password,omitempty"`
	BBRProfile        string       `json:"bbr_profile,omitempty"`
	Masquerade        string       `json:"masquerade,omitempty"`
	ShortID           string       `json:"short_id,omitempty"`
	PaddingScheme     []string     `json:"padding_scheme,omitempty"`
	ClientFingerprint string       `json:"client_fingerprint,omitempty"`
	ClashCompatible   *bool        `json:"clash_compatible,omitempty"`
	PrivateKey        string       `json:"private_key,omitempty"`
	PublicKey         string       `json:"public_key,omitempty"`
	ClientPrivateKey  string       `json:"client_private_key,omitempty"`
	ClientPublicKey   string       `json:"client_public_key,omitempty"`
	TLSCertPEM        string       `json:"tls_cert_pem,omitempty"`
	TLSKeyPEM         string       `json:"tls_key_pem,omitempty"`
	Network           string       `json:"network,omitempty"`
	TunnelToken       string       `json:"tunnel_token,omitempty"`
	TunnelProtocol    string       `json:"tunnel_protocol,omitempty"`
	PostQuantum       bool         `json:"post_quantum,omitempty"`
	TSAuthMode        string       `json:"ts_auth_mode,omitempty"`
	TSAuthKey         string       `json:"ts_auth_key,omitempty"`
	SubnetIdx         int          `json:"subnet_idx,omitempty"`
}

// ClusterInbound describes this machine's shared AnyTLS cluster relay inbound (stored in cluster.json).
type ClusterInbound struct {
	Port          int      `json:"port"`
	Password      string   `json:"password"`
	PaddingScheme []string `json:"padding_scheme,omitempty"`
}

// ClusterExit describes one remote cluster member's relay outbound (<name>|Cluster).
type ClusterExit struct {
	Tag         string `json:"tag"`
	Server      string `json:"server"`
	Port        int    `json:"port"`
	Password    string `json:"password"`
	SNI         string `json:"sni"`
	Fingerprint string `json:"fingerprint,omitempty"`
}

// ClusterCompile passes machine-local cluster mesh entries and imported cluster nodes into server config compilation.
type ClusterCompile struct {
	Inbound    *ClusterInbound
	Users      map[string]string
	Exits      []ClusterExit
	Imported   []ImportedNode
	ForceACME  bool
	PinAnyCert bool
}

// ImportedNode stores a cluster member's live node imported into this server's client subscription.
type ImportedNode struct {
	NodeKey         string           `json:"node_key,omitempty"`
	Origin          string           `json:"origin"`
	NodeName        string           `json:"node_name"`
	Tag             string           `json:"tag"`
	Protocol        ProtocolKind     `json:"protocol"`
	ShareURI        string           `json:"share_uri,omitempty"`
	Outbounds       []map[string]any `json:"outbounds"`
	ClashCompatible *bool            `json:"clash_compatible,omitempty"`
}

// State is the authoritative state stored in state.json.
// Inbounds is the draft; Live is the currently running baseline served to clients.
type State struct {
	CustomDraft       *string        `json:"custom_draft,omitempty"`   // nil means no change, empty string stages reset.
	DefaultConfig     []byte         `json:"default_config,omitempty"` // Legacy snapshot. LoadState drops it and does not write it back to config.json.
	ManualConfig      bool           `json:"manual_config,omitempty"`  // config.json has edits made while direct editing was open.
	ClientRouting     ClientRouting  `json:"client_routing"`
	LiveClientRouting ClientRouting  `json:"live_client_routing"`
	Routing           Routing        `json:"routing"`
	LiveRouting       Routing        `json:"live_routing"`
	Sources           []Source       `json:"sources,omitempty"`
	LiveSources       []Source       `json:"live_sources,omitempty"`
	ImportedNodes     []ImportedNode `json:"imported_nodes,omitempty"`
	SchemaVersion     int            `json:"schema_version"`
	Settings          Settings       `json:"settings"`
	Inbounds          []Inbound      `json:"inbounds"`
	Live              []Inbound      `json:"live"`
	PendingSubToken   string         `json:"pending_sub_token,omitempty"`
}

// PanelAuth is stored in panel.json (0600).
type PanelAuth struct {
	Username     string `json:"username"`
	PasswordHash string `json:"password_hash"`
	SubToken     string `json:"sub_token"`
	PanelPort    int    `json:"panel_port"`
}

// Session represents one signed-in browser session persisted in sessions.json.
type Session struct {
	CSRF       string `json:"csrf"`
	Exp        int64  `json:"exp"`
	PeerOrigin string `json:"peer_origin,omitempty"`
}

// NodeTraffic holds accumulated traffic for a single inbound tag.
type NodeTraffic struct {
	Up   uint64 `json:"up"`
	Down uint64 `json:"down"`
}

// TrafficStore persists cumulative counters across sing-box SIGHUP reloads/restarts.
type TrafficStore struct {
	TotalUp      uint64                 `json:"total_up"`
	TotalDown    uint64                 `json:"total_down"`
	LastCoreUp   uint64                 `json:"last_core_up"`
	LastCoreDown uint64                 `json:"last_core_down"`
	ByNode       map[string]NodeTraffic `json:"by_node"`
}

// PendingItem describes one unapplied draft change compared to Live.
type PendingItem struct {
	Op   string `json:"op"` // "add", "delete", "reset-password", "reset-sub"
	Kind string `json:"kind"`
	Name string `json:"name"`
	Port int    `json:"port,omitempty"`
}

// CertInfo describes the active HTTPS certificate metadata.
type CertInfo struct {
	RenewAt    int64 `json:"renew_at,omitempty"`
	RenewalDue bool  `json:"renewal_due"`

	Present   bool   `json:"present"`
	Valid     bool   `json:"valid"`
	CertPath  string `json:"cert_path,omitempty"`
	KeyPath   string `json:"key_path,omitempty"`
	Issuer    string `json:"issuer"`
	Subject   string `json:"subject"`
	NotAfter  int64  `json:"not_after"`
	Expires   string `json:"expires"`
	DaysLeft  *int   `json:"days_left"`
	HoursLeft *int   `json:"hours_left"`
	IsIP      bool   `json:"is_ip"`
	ACMEPort  int    `json:"acme_port,omitempty"`
	WarnDays  int    `json:"warn_days"`
	Error     string `json:"error,omitempty"`
}

// CertFailure persists the latest ACME/certificate issuance or switch failure in cert-failed.json.
type CertFailure struct {
	At     int64    `json:"at"`
	Mode   CertMode `json:"mode"`
	Fails  int      `json:"fails"`
	Code   string   `json:"code"`
	Detail string   `json:"detail,omitempty"`
}

// HostInfo holds public network and host metadata shown on the Home page.
type HostInfo struct {
	IPv4       string `json:"ipv4,omitempty"`
	IPv6       string `json:"ipv6,omitempty"`
	IPStack    string `json:"ip_stack,omitempty"` // "dual", "ipv4", "ipv6"
	OSName     string `json:"os_name,omitempty"`
	Hostname   string `json:"hostname,omitempty"`
	SysUptimeS int64  `json:"sys_uptime_s"`
}
