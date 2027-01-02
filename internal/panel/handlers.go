package panel

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
	"github.com/ClashGate/SingGate/internal/version"
)

// ClientState is the complete dashboard payload returned by GET /api/state and every mutation.
type ClientState struct {
	CustomRevision      string                 `json:"custom_revision,omitempty"`
	CustomActive        bool                   `json:"custom_active"`
	CustomServerEnabled bool                   `json:"custom_server_enabled"`
	ManualConfig        bool                   `json:"manual_config"`
	ClientRouting       config.ClientRouting   `json:"client_routing"`
	Routing             config.Routing         `json:"routing"`
	RoutingRevision     string                 `json:"routing_revision"`
	RoutingDefaults     config.Routing         `json:"routing_defaults"`
	Targets             []string               `json:"route_targets"`
	RuleSetPresets      []config.RuleSetPreset `json:"rule_set_presets"`
	Version             string                 `json:"version"`
	CoreVersion         string                 `json:"core_version"`
	CSRF                string                 `json:"csrf"`
	DefaultLang         string                 `json:"default_lang"`
	PanelURL            string                 `json:"panel_url"`
	SubURL              string                 `json:"sub_url"`
	SubImportURL        string                 `json:"sub_import_url,omitempty"`
	ClashSubURL         string                 `json:"clash_sub_url,omitempty"`
	ClashImportURL      string                 `json:"clash_import_url,omitempty"`
	Settings            PublicSettings         `json:"settings"`
	Status              StatusView             `json:"status"`
	Cert                config.CertInfo        `json:"cert"`
	CertFailure         *config.CertFailure    `json:"cert_failure,omitempty"`
	RenewalFailure      *renewalFailure        `json:"renewal_failure,omitempty"`
	HostInfo            config.HostInfo        `json:"host_info"`
	Inbounds            []InboundView          `json:"inbounds"`
	ImportedNodes       []importedNodeView     `json:"imported_nodes,omitempty"`
	ClusterMemberCount  int                    `json:"cluster_member_count"`
	ClusterInventory    []memberView           `json:"cluster_inventory,omitempty"`
	Masque              MasqueState            `json:"masque"`
	AllNodes            config.ClientNodes     `json:"all_nodes"`
	BackupFailures      []string               `json:"backup_failures,omitempty"`
	Sources             []sourceView           `json:"sources"`
	PendingCount        int                    `json:"pending_count"`
	PendingItems        []config.PendingItem   `json:"pending_items"`
	Updates             UpdatesView            `json:"updates"`
	RepoURL             string                 `json:"repo_url"`
	ZbURL               string                 `json:"zb_url,omitempty"`
	ClashAPISecret      string                 `json:"clash_api_secret,omitempty"`
}

// PublicSettings exposes panel settings to the authenticated admin UI.
type PublicSettings struct {
	ManualSource         config.ManualSource     `json:"manual_source"`
	CertMode             config.CertMode         `json:"cert_mode"`
	Domain               string                  `json:"domain"`
	ServerIP             string                  `json:"server_ip"`
	TLSEnv               config.TLSEnv           `json:"tls_env"`
	PanelPort            int                     `json:"panel_port"`
	HasCFToken           bool                    `json:"has_cf_token"`
	AutoUpdate           bool                    `json:"auto_update"`
	MCPEnabled           bool                    `json:"mcp_enabled"`
	RemoteControlEnabled bool                    `json:"remote_control_enabled"`
	NodeName             string                  `json:"node_name,omitempty"`
	NodeNameSet          bool                    `json:"node_name_set,omitempty"`
	CustomServerEnabled  bool                    `json:"custom_server_enabled"`
	Tailscale            PublicTailscaleSettings `json:"tailscale"`
}

// StatusView summarizes runtime status, live node counts, and persistent traffic counters.
type StatusView struct {
	DownloadHistory   []config.DownloadSample `json:"download_history,omitempty"`
	Active            string                  `json:"active"`
	LiveTotal         int                     `json:"live_total"`
	LiveUp            int                     `json:"live_up"`
	InboundTotal      int                     `json:"inbound_total"`
	InboundListening  int                     `json:"inbound_listening"`
	UptimeS           *int64                  `json:"uptime_s"`
	TrafficUpBytes    uint64                  `json:"traffic_up_bytes"`
	TrafficDownBytes  uint64                  `json:"traffic_down_bytes"`
	TrafficTotalBytes uint64                  `json:"traffic_total_bytes"`
	TrafficDisplay    string                  `json:"traffic_display"`
}

// InboundView represents one row on the Nodes page (either a draft node or a pending-delete live node).
type InboundView struct {
	ID                string `json:"id"`
	Key               string `json:"key"`
	Name              string `json:"name"`
	Kind              string `json:"kind"`
	KindLabel         string `json:"kind_label"`
	Port              int    `json:"port"`
	CongestionControl string `json:"congestion_control,omitempty"`
	Username          string `json:"username,omitempty"`
	Password          string `json:"password,omitempty"`
	UUID              string `json:"uuid,omitempty"`
	PSK               string `json:"psk,omitempty"`
	SNI               string `json:"sni,omitempty"`
	InnerPassword     string `json:"inner_password,omitempty"`
	WSHost            string `json:"ws_host,omitempty"`
	WSPath            string `json:"ws_path,omitempty"`
	Obfs              string `json:"obfs,omitempty"`
	ObfsPassword      string `json:"obfs_password,omitempty"`
	BBRProfile        string `json:"bbr_profile,omitempty"`
	Masquerade        string `json:"masquerade,omitempty"`
	ClientFingerprint string `json:"client_fingerprint,omitempty"`
	Network           string `json:"network,omitempty"`
	TunnelToken       string `json:"tunnel_token,omitempty"`
	TunnelProtocol    string `json:"tunnel_protocol,omitempty"`
	PostQuantum       bool   `json:"post_quantum,omitempty"`
	TSAuthMode        string `json:"ts_auth_mode,omitempty"`
	TSAuthKey         string `json:"ts_auth_key,omitempty"`
	PublicKey         string `json:"public_key,omitempty"`
	ClashCompatible   bool   `json:"clash_compatible"`
	Listening         bool   `json:"listening"`
	PendingReload     bool   `json:"pending_reload"`
	PendingDelete     bool   `json:"pending_delete"`
	CanResetPassword  bool   `json:"can_reset_password"`
	ShareURI          string `json:"share_uri"`
	OutboundJSON      string `json:"outbound_json"`
	TrafficUpBytes    uint64 `json:"traffic_up_bytes"`
	TrafficDownBytes  uint64 `json:"traffic_down_bytes"`
	TrafficTotalBytes uint64 `json:"traffic_total_bytes"`
	TrafficDisplay    string `json:"traffic_display"`
}

func protocolLabel(kind config.ProtocolKind) string {
	if label := config.ProtocolLabels[kind]; label != "" {
		return label
	}
	return string(kind)
}

// Resolve labels locally for both cached and freshly fetched member nodes.
func panelInventory(members []memberView) []memberView {
	for _, member := range members {
		if member.Nodes != nil {
			nodes := *member.Nodes
			for i := range nodes {
				nodes[i].KindLabel = protocolLabel(nodes[i].Protocol)
			}
		}
	}
	return members
}

func (s *Server) buildClientState(csrf string) ClientState {
	st, err := config.LoadState(s.paths)
	if err != nil {
		st = config.State{}
	}
	auth, _ := config.LoadPanelAuth(s.paths)

	// Poll traffic outside stateMu (never hold lock during HTTP I/O).
	traffic := s.traffic.Poll(st.Settings)
	coreSt := s.ops.QueryCoreStatus(s.paths)
	certInfo := config.InspectCert(s.paths, st.Settings)
	hostInfo := s.ops.GetHostInfo(st.Settings)

	pendingItems := config.ComputePending(st)
	pendingIDs := config.PendingInboundIDs(st)

	liveByID := make(map[string]config.Inbound, len(st.Live))
	liveUp := 0
	for _, ln := range st.Live {
		liveByID[ln.ID] = ln
		if ((ln.Kind == config.ProtoCloudflared || (ln.Kind == config.ProtoTailscale && st.Settings.Tailscale.Enabled)) && coreSt.Active == "active") || (ln.Port > 0 && coreSt.ListeningPorts[ln.Port]) {
			liveUp++
		}
	}

	inboundViews := make([]InboundView, 0, len(st.Inbounds)+len(st.Live))
	exportable := make([]config.Inbound, 0, len(st.Live))
	draftListening := 0

	for _, inb := range st.Inbounds {
		isPending := pendingIDs[inb.ID]
		isListening := !isPending && (((inb.Kind == config.ProtoCloudflared || (inb.Kind == config.ProtoTailscale && st.Settings.Tailscale.Enabled)) && coreSt.Active == "active") || (inb.Port > 0 && coreSt.ListeningPorts[inb.Port]))
		if isListening {
			draftListening++
		}
		nt := traffic.ByNode[inb.Name]
		if inb.Kind == config.ProtoShadowTLS {
			inner := traffic.ByNode[inb.Name+"-ss-in"]
			nt.Up += inner.Up
			nt.Down += inner.Down
		}
		ntTotal := nt.Up + nt.Down

		// Draft isolation: never hand out unapplied credentials or share links.
		shareURI := ""
		outboundJSON := ""
		if !isPending {
			if liveNode, ok := liveByID[inb.ID]; ok {
				shareURI = config.BuildShareURI(liveNode, st.Settings)
				outboundJSON = config.BuildClientOutboundJSON(liveNode, st.Settings)
				exportable = append(exportable, liveNode)
			}
		}

		tsAuthKey := ""
		if inb.TSAuthMode == "custom" {
			tsAuthKey = inb.TSAuthKey
		}

		inboundViews = append(inboundViews, InboundView{
			ID:                inb.ID,
			Key:               "inb:" + inb.ID,
			Name:              inb.Name,
			Kind:              string(inb.Kind),
			KindLabel:         protocolLabel(inb.Kind),
			Port:              inb.Port,
			CongestionControl: inb.CongestionControl,
			Username:          inb.Username,
			Password:          inb.Password,
			UUID:              inb.UUID,
			PSK:               inb.PSK,
			SNI:               inb.SNI,
			InnerPassword:     inb.InnerPassword,
			WSHost:            inb.WSHost,
			WSPath:            inb.WSPath,
			Obfs:              inb.Obfs,
			ObfsPassword:      inb.ObfsPassword,
			BBRProfile:        inb.BBRProfile,
			Masquerade:        inb.Masquerade,
			ClientFingerprint: inb.ClientFingerprint,
			Network:           inb.Network,
			TunnelToken:       inb.TunnelToken,
			TunnelProtocol:    inb.TunnelProtocol,
			PostQuantum:       inb.PostQuantum,
			TSAuthMode:        inb.TSAuthMode,
			TSAuthKey:         tsAuthKey,
			PublicKey:         inb.PublicKey,
			ClashCompatible:   config.InboundClashCompatible(inb),
			Listening:         isListening,
			PendingReload:     isPending,
			PendingDelete:     false,
			CanResetPassword:  false,
			ShareURI:          shareURI,
			OutboundJSON:      outboundJSON,
			TrafficUpBytes:    nt.Up,
			TrafficDownBytes:  nt.Down,
			TrafficTotalBytes: ntTotal,
			TrafficDisplay:    config.FormatBytes(ntTotal),
		})
	}

	// Nodes deleted in draft stay visible (struck through) until Apply.
	for _, gone := range config.PendingDeletedInbounds(st) {
		inboundViews = append(inboundViews, InboundView{
			ID:               gone.ID,
			Key:              "gone:" + gone.ID,
			Name:             gone.Name,
			Kind:             string(gone.Kind),
			KindLabel:        protocolLabel(gone.Kind),
			Port:             gone.Port,
			ClashCompatible:  config.InboundClashCompatible(gone),
			Listening:        ((gone.Kind == config.ProtoCloudflared || (gone.Kind == config.ProtoTailscale && st.Settings.Tailscale.Enabled)) && coreSt.Active == "active") || (gone.Port > 0 && coreSt.ListeningPorts[gone.Port]),
			PendingReload:    true,
			PendingDelete:    true,
			CanResetPassword: false,
		})
	}

	allNodes, _ := config.BuildClientNodes(st.Settings, exportable, st.ImportedNodes)

	totalTraffic := traffic.TotalUp + traffic.TotalDown
	defaultLang := st.Settings.Lang
	if defaultLang != "en" {
		defaultLang = "zh"
	}

	var certFailure *config.CertFailure
	if st.Settings.CertMode != config.CertModeManual || st.Settings.ManualSource.External() {
		certFailure = config.LoadCertFailure(s.paths)
	}

	s.cluster.Lock()
	peerStore, peerStoreErr := s.readPeerStoreLocked()
	s.cluster.Unlock()
	clusterMemberCount := 0
	var cc config.ClusterCompile
	var clusterInventory []memberView
	if peerStoreErr == nil {
		clusterMemberCount = len(peerStore.Members)
		cc = peerStore.compileOptions()
		clusterInventory = s.loadInventoryCache(peerStore.Members)
	}
	cc.Imported = st.ImportedNodes

	ts := publicTailscale(st.Settings.Tailscale)
	if csrf != "" {
		ts.AuthKey = st.Settings.Tailscale.AuthKey
	}
	var customRevision string
	if st.CustomActive() && csrf != "" {
		customRevision = editorRevision(st)
	}
	return ClientState{
		CustomRevision:      customRevision,
		CustomActive:        st.CustomActive(),
		CustomServerEnabled: st.CustomActive(),
		ManualConfig:        st.ManualConfig,
		ClientRouting:       st.ClientRouting,
		Routing:             st.Routing,
		RoutingRevision:     draftRevision(st.Routing),
		Targets:             config.ServerTargetsForCluster(st.Sources, cc),
		ClusterMemberCount:  clusterMemberCount,
		ClusterInventory:    panelInventory(clusterInventory),
		Masque:              s.loadMasqueState(),
		RoutingDefaults:     config.DefaultServerRouting(st.Settings.Lang),
		RuleSetPresets:      config.RuleSetPresets(st.Settings),
		Version:             version.Running,
		CoreVersion:         coreSt.Version,
		CSRF:                csrf,
		DefaultLang:         defaultLang,
		PanelURL:            config.PanelBaseURL(st.Settings),
		SubURL:              config.SubscriptionURL(st.Settings, auth.SubToken),
		SubImportURL:        config.SubscriptionImportURL(st.Settings, auth.SubToken),
		ClashSubURL:         config.ClashSubscriptionURL(st.Settings, auth.SubToken),
		ClashImportURL:      config.ClashSubscriptionImportURL(st.Settings, auth.SubToken),
		Settings: PublicSettings{
			ManualSource:         st.Settings.ManualSource,
			CertMode:             st.Settings.CertMode,
			Domain:               st.Settings.Domain,
			ServerIP:             st.Settings.ServerIP,
			TLSEnv:               st.Settings.TLSEnv,
			PanelPort:            st.Settings.PanelPort,
			HasCFToken:           st.Settings.CFToken != "",
			AutoUpdate:           st.Settings.AutoUpdate,
			MCPEnabled:           st.Settings.MCPEnabled,
			RemoteControlEnabled: st.Settings.RemoteControlEnabled,
			NodeName:             func() string { name, _ := config.LocalClusterNodeName(st.Settings); return name }(),
			NodeNameSet:          func() bool { _, set := config.LocalClusterNodeName(st.Settings); return set }(),
			CustomServerEnabled:  st.CustomActive(),
			Tailscale:            ts,
		},
		Status: StatusView{
			DownloadHistory:   s.traffic.DownloadHistory(),
			Active:            coreSt.Active,
			LiveTotal:         len(st.Live),
			LiveUp:            liveUp,
			InboundTotal:      len(st.Inbounds),
			InboundListening:  draftListening,
			UptimeS:           coreSt.UptimeS,
			TrafficUpBytes:    traffic.TotalUp,
			TrafficDownBytes:  traffic.TotalDown,
			TrafficTotalBytes: totalTraffic,
			TrafficDisplay:    config.FormatBytes(totalTraffic),
		},
		Cert:           certInfo,
		CertFailure:    certFailure,
		RenewalFailure: lastRenewalFailure(s.paths, st.Settings, certInfo),
		HostInfo:       hostInfo,
		Inbounds:       inboundViews,
		ImportedNodes:  importedNodeViews(st.ImportedNodes),
		AllNodes:       allNodes,
		BackupFailures: s.failedClientCopies(),
		Sources:        sourceViews(st.Sources),
		PendingCount:   len(pendingItems),
		PendingItems:   pendingItems,
		Updates:        s.buildUpdatesView(coreSt.Version),
		RepoURL:        version.RepoURL,
		ZbURL: func() string {
			if !dashboardServiceConfigured(s.paths, st.Settings) {
				return ""
			}
			return zashboardURL(st.Settings)
		}(),
		ClashAPISecret: st.Settings.ClashAPISecret,
	}
}

func (s *Server) respondMutation(w http.ResponseWriter, r *http.Request, ok bool, code string, params map[string]any, detail string, csrf string) {
	status := http.StatusOK
	if !ok {
		status = http.StatusBadRequest
	}
	payload := map[string]any{
		"ok":    ok,
		"code":  code,
		"state": s.buildClientState(csrf),
	}
	if len(params) > 0 {
		payload["params"] = params
	}
	if detail != "" {
		payload["detail"] = detail
	}
	s.writeJSON(w, r, status, payload)
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	s.writeBytes(w, r, http.StatusOK, "text/plain; charset=utf-8", []byte("ok"), "no-store")
}

func (s *Server) handleSubscription(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	file := r.PathValue("file")

	if (file != "singbox.json" && file != "clash.yaml") || len(token) < 16 || len(token) > 128 {
		http.NotFound(w, r)
		return
	}
	auth, err := config.LoadPanelAuth(s.paths)
	if err != nil || auth.SubToken == "" || !config.ConstantTimeEqual(token, auth.SubToken) {
		http.NotFound(w, r)
		return
	}
	st, err := config.LoadState(s.paths)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	// Draft isolation: subscriptions ALWAYS compile from st.Live only.
	if file == "clash.yaml" {
		body, err := config.CompileClientClashConfig(st.Settings, st.Live, st.ImportedNodes...)
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Disposition", `inline; filename="clash.yaml"`)
		w.Header().Set("profile-update-interval", "24")
		s.writeBytes(w, r, http.StatusOK, "text/yaml; charset=utf-8", body, "no-store")
		return
	}
	body, err := config.CompileRoutedClient(st.Settings, st.Live, st.LiveClientRouting, st.ImportedNodes...)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Disposition", `inline; filename="singbox.json"`)
	w.Header().Set("profile-update-interval", "24")
	s.writeBytes(w, r, http.StatusOK, "application/json; charset=utf-8", body, "no-store")
}

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	st, _ := config.LoadState(s.paths)
	coreSt := s.ops.QueryCoreStatus(s.paths)
	defLang := st.Settings.Lang
	if defLang != "en" {
		defLang = "zh"
	}
	_, sess, ok := s.currentSession(w, r)
	if !ok {
		s.writeJSON(w, r, http.StatusOK, map[string]any{
			"authenticated": false,
			"version":       version.Running,
			"core_version":  coreSt.Version,
			"default_lang":  defLang,
		})
		return
	}
	s.writeJSON(w, r, http.StatusOK, map[string]any{
		"authenticated": true,
		"csrf":          sess.CSRF,
		"version":       version.Running,
		"core_version":  coreSt.Version,
		"default_lang":  defLang,
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if status, code := s.decodeJSONBody(r, &body); status != 0 {
		s.writeJSON(w, r, status, map[string]any{"ok": false, "code": code})
		return
	}

	// Direct HTTPS (no reverse proxy): never trust X-Forwarded-For.
	bucket := config.LoginBucket(r.RemoteAddr)
	now := time.Now()
	if s.sessions.CheckRateLimit(bucket, now) {
		s.writeJSON(w, r, http.StatusTooManyRequests, map[string]any{
			"ok":   false,
			"code": CodeRateLimited,
		})
		return
	}

	auth, err := config.LoadPanelAuth(s.paths)
	if err != nil {
		s.writeJSON(w, r, http.StatusInternalServerError, map[string]any{
			"ok":   false,
			"code": CodeInternalError,
		})
		return
	}

	if config.ConstantTimeEqual(body.Username, auth.Username) && config.VerifyPassword(body.Password, auth.PasswordHash) {
		tok, sess := s.sessions.RecordLoginSuccess(bucket, now)
		http.SetCookie(w, s.sessionCookie(tok, int(config.SessionTTL.Seconds())))
		s.writeJSON(w, r, http.StatusOK, map[string]any{
			"ok":    true,
			"code":  CodeOK,
			"csrf":  sess.CSRF,
			"state": s.buildClientState(sess.CSRF),
		})
		return
	}

	s.sessions.RecordLoginFailure(bucket, now)
	s.writeJSON(w, r, http.StatusUnauthorized, map[string]any{
		"ok":   false,
		"code": CodeInvalidCredentials,
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request, tok string, _ config.Session) {
	s.sessions.Delete(tok)
	http.SetCookie(w, s.sessionCookie("", -1))
	s.writeJSON(w, r, http.StatusOK, map[string]any{"ok": true, "code": CodeOK})
}

func (s *Server) handleGetState(w http.ResponseWriter, r *http.Request, _ string, sess config.Session) {
	s.ensureRuntimeAPIState()
	s.writeJSON(w, r, http.StatusOK, s.buildClientState(sess.CSRF))
}

func (s *Server) ensureRuntimeAPIState() {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	st, err := config.LoadState(s.paths)
	if err != nil {
		return
	}
	reserved := make([]int, 0, 1)
	if p := ClusterInboundPort(s.paths); p > 0 {
		reserved = append(reserved, p)
	}
	changed, err := config.EnsureRuntimeAPI(&st, s.ops.PortIsAvailable, reserved...)
	if err == nil && changed {
		_ = config.SaveState(s.paths, st)
	}
}

func (s *Server) handleServerConfig(w http.ResponseWriter, r *http.Request, _ string, _ config.Session) {
	s.stateMu.Lock()
	raw, err := os.ReadFile(s.paths.ConfigJSON)
	s.stateMu.Unlock()
	if err != nil {
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Content-Disposition", `inline; filename="config.json"`)
	s.writeBytes(w, r, http.StatusOK, "application/json; charset=utf-8", raw, "no-store")
}

type inboundInput struct {
	Kind              string  `json:"kind"`
	Name              string  `json:"name"`
	Port              string  `json:"port"`
	CongestionControl string  `json:"tuic_cc"`
	SNI               string  `json:"sni"`
	WSHost            *string `json:"ws_host"`
	WSPath            string  `json:"ws_path"`
	Credential        *string `json:"credential"`
	Username          *string `json:"username"`
	Password          *string `json:"password"`
	UUID              *string `json:"uuid"`
	PSK               *string `json:"psk"`
	InnerPassword     *string `json:"inner_password"`
	Obfs              *string `json:"obfs"`
	ObfsPassword      *string `json:"obfs_password"`
	BBRProfile        *string `json:"bbr_profile"`
	Masquerade        *string `json:"masquerade"`
	ClientFingerprint *string `json:"client_fingerprint"`
	Network           *string `json:"network"`
	TunnelToken       *string `json:"tunnel_token"`
	TunnelProtocol    *string `json:"tunnel_protocol"`
	PostQuantum       *bool   `json:"post_quantum"`
	TSAuthMode        *string `json:"ts_auth_mode"`
	TSAuthKey         *string `json:"ts_auth_key"`
	ReqID             string  `json:"req_id"`
}

func (b inboundInput) settings() config.AddInboundInput {
	input := config.AddInboundInput{Kind: b.Kind, Name: b.Name, Port: b.Port,
		CongestionControl: b.CongestionControl, SNI: b.SNI, WSPath: b.WSPath,
		PostQuantum: b.PostQuantum}
	set := func(value *string, target *string, changed *bool) {
		if value != nil {
			*target = *value
			*changed = true
		}
	}
	set(b.WSHost, &input.WSHost, &input.ChangeWSHost)
	set(b.Credential, &input.Credential, &input.ChangeCredential)
	set(b.Username, &input.Username, &input.ChangeUsername)
	set(b.Password, &input.Password, &input.ChangePassword)
	set(b.UUID, &input.UUID, &input.ChangeUUID)
	set(b.PSK, &input.PSK, &input.ChangePSK)
	set(b.InnerPassword, &input.InnerPassword, &input.ChangeInnerPassword)
	set(b.Obfs, &input.Obfs, &input.ChangeObfs)
	set(b.ObfsPassword, &input.ObfsPassword, &input.ChangeObfsPassword)
	set(b.BBRProfile, &input.BBRProfile, &input.ChangeBBRProfile)
	set(b.Masquerade, &input.Masquerade, &input.ChangeMasquerade)
	set(b.ClientFingerprint, &input.ClientFingerprint, &input.ChangeFingerprint)
	set(b.Network, &input.Network, &input.ChangeNetwork)
	set(b.TunnelToken, &input.TunnelToken, &input.ChangeTunnelToken)
	set(b.TunnelProtocol, &input.TunnelProtocol, &input.ChangeTunnelProto)
	set(b.TSAuthMode, &input.TSAuthMode, &input.ChangeTSAuthMode)
	set(b.TSAuthKey, &input.TSAuthKey, &input.ChangeTSAuthKey)
	return input
}

// POST /api/inbounds/refresh: refresh cluster-imported nodes from peers and re-evaluate
// Clash/Mihomo protocol compatibility for all local and imported nodes.
func (s *Server) handleRefreshInbounds(w http.ResponseWriter, r *http.Request, _ string, sess config.Session) {
	// Refresh cluster member node cache and imported nodes outside stateMu (involves peer HTTP I/O).
	view, err := s.readAllInventory(r.Context())
	if err != nil {
		s.respondMutation(w, r, false, CodePeerFailed, nil, "", sess.CSRF)
		return
	}

	s.stateMu.Lock()
	st, err := config.LoadState(s.paths)
	if err != nil {
		s.stateMu.Unlock()
		s.respondMutation(w, r, false, CodeInternalError, nil, err.Error(), sess.CSRF)
		return
	}
	for i := range st.Inbounds {
		st.Inbounds[i].ClashCompatible = config.BoolPtr(config.EvaluateClashCompat(st.Inbounds[i]))
	}
	for i := range st.Live {
		st.Live[i].ClashCompatible = config.BoolPtr(config.EvaluateClashCompat(st.Live[i]))
	}
	for i := range st.ImportedNodes {
		st.ImportedNodes[i].ClashCompatible = config.BoolPtr(config.EvaluateImportedClashCompat(st.ImportedNodes[i]))
	}
	if err := config.SaveState(s.paths, st); err != nil {
		s.stateMu.Unlock()
		s.respondMutation(w, r, false, CodeInternalError, nil, err.Error(), sess.CSRF)
		return
	}
	s.refreshClientCopies(st)
	s.stateMu.Unlock()

	if params := view.inventoryFailures(); params != nil {
		s.respondMutation(w, r, true, CodeInventoryPartial, params, "", sess.CSRF)
		return
	}
	s.respondMutation(w, r, true, CodeInboundsRefreshed, nil, "", sess.CSRF)
}

func (s *Server) handleAddInbound(w http.ResponseWriter, r *http.Request, _ string, sess config.Session) {
	var body inboundInput
	if status, code := s.decodeJSONBody(r, &body); status != 0 {
		s.writeJSON(w, r, status, map[string]any{"ok": false, "code": code})
		return
	}

	s.stateMu.Lock()
	now := time.Now()
	for k, v := range s.recentAdds {
		if now.Sub(v.at) > 60*time.Second {
			delete(s.recentAdds, k)
		}
	}
	if body.ReqID != "" {
		if prev, ok := s.recentAdds[body.ReqID]; ok {
			s.stateMu.Unlock()
			s.respondMutation(w, r, true, CodeInboundAdded, map[string]any{
				"kind": config.ProtocolLabels[prev.inbound.Kind],
				"name": prev.inbound.Name,
				"port": prev.inbound.Port,
			}, "", sess.CSRF)
			return
		}
	}

	st, err := config.LoadState(s.paths)
	if err != nil {
		s.stateMu.Unlock()
		s.respondMutation(w, r, false, CodeInternalError, nil, err.Error(), sess.CSRF)
		return
	}

	inb, err := config.BuildInbound(body.settings(), st, s.ops.PortIsAvailable)
	if err != nil {
		s.stateMu.Unlock()
		var ve *config.ValidationError
		if errors.As(err, &ve) {
			s.respondMutation(w, r, false, ve.Code, ve.Params, "", sess.CSRF)
			return
		}
		s.respondMutation(w, r, false, CodeBadRequest, nil, err.Error(), sess.CSRF)
		return
	}

	st.Inbounds = append(st.Inbounds, inb)
	if err := config.SaveState(s.paths, st); err != nil {
		s.stateMu.Unlock()
		s.respondMutation(w, r, false, CodeInternalError, nil, err.Error(), sess.CSRF)
		return
	}
	if body.ReqID != "" {
		s.recentAdds[body.ReqID] = recentAddEntry{at: now, inbound: inb}
	}
	s.stateMu.Unlock()

	s.respondMutation(w, r, true, CodeInboundAdded, map[string]any{
		"kind": config.ProtocolLabels[inb.Kind],
		"name": inb.Name,
		"port": inb.Port,
	}, "", sess.CSRF)
}

func (s *Server) handleEditInbound(w http.ResponseWriter, r *http.Request, _ string, sess config.Session) {
	var body inboundInput
	if status, code := s.decodeJSONBody(r, &body); status != 0 {
		s.writeJSON(w, r, status, map[string]any{"ok": false, "code": code})
		return
	}
	s.stateMu.Lock()
	st, err := config.LoadState(s.paths)
	if err != nil {
		s.stateMu.Unlock()
		s.respondMutation(w, r, false, CodeInternalError, nil, "", sess.CSRF)
		return
	}
	for i, n := range st.Inbounds {
		if n.ID != r.PathValue("id") {
			continue
		}
		edited, err := config.UpdateInbound(body.settings(), st, i, s.ops.PortIsAvailable)
		if err != nil {
			s.stateMu.Unlock()
			var ve *config.ValidationError
			if errors.As(err, &ve) {
				s.respondMutation(w, r, false, ve.Code, ve.Params, "", sess.CSRF)
				return
			}
			s.respondMutation(w, r, false, CodeBadRequest, nil, "", sess.CSRF)
			return
		}
		st.Inbounds[i] = edited
		err = config.SaveState(s.paths, st)
		s.stateMu.Unlock()
		if err != nil {
			s.respondMutation(w, r, false, CodeInternalError, nil, "", sess.CSRF)
			return
		}
		s.respondMutation(w, r, true, CodeInboundEdited, map[string]any{"name": edited.Name}, "", sess.CSRF)
		return
	}
	s.stateMu.Unlock()
	s.respondMutation(w, r, false, CodeInboundNotFound, nil, "", sess.CSRF)
}

func (s *Server) handleDeleteInbound(w http.ResponseWriter, r *http.Request, _ string, sess config.Session) {
	id := r.PathValue("id")
	s.stateMu.Lock()
	clear(s.recentAdds)

	st, err := config.LoadState(s.paths)
	if err != nil {
		s.stateMu.Unlock()
		s.respondMutation(w, r, false, CodeInternalError, nil, err.Error(), sess.CSRF)
		return
	}

	idx := -1
	for i, n := range st.Inbounds {
		if n.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		s.stateMu.Unlock()
		s.respondMutation(w, r, false, CodeInboundNotFound, nil, "", sess.CSRF)
		return
	}
	removed := st.Inbounds[idx]
	st.Inbounds = append(st.Inbounds[:idx], st.Inbounds[idx+1:]...)
	if err := config.SaveState(s.paths, st); err != nil {
		s.stateMu.Unlock()
		s.respondMutation(w, r, false, CodeInternalError, nil, err.Error(), sess.CSRF)
		return
	}
	s.stateMu.Unlock()

	s.respondMutation(w, r, true, CodeInboundDeleted, map[string]any{
		"name": removed.Name,
	}, "", sess.CSRF)
}

func (s *Server) handleResetInbound(w http.ResponseWriter, r *http.Request, _ string, sess config.Session) {
	id := r.PathValue("id")
	s.stateMu.Lock()

	st, err := config.LoadState(s.paths)
	if err != nil {
		s.stateMu.Unlock()
		s.respondMutation(w, r, false, CodeInternalError, nil, err.Error(), sess.CSRF)
		return
	}

	idx := -1
	for i, n := range st.Inbounds {
		if n.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		s.stateMu.Unlock()
		s.respondMutation(w, r, false, CodeInboundNotFound, nil, "", sess.CSRF)
		return
	}
	st.Inbounds[idx] = config.RotateInboundCredentials(st.Inbounds[idx])
	name := st.Inbounds[idx].Name
	if err := config.SaveState(s.paths, st); err != nil {
		s.stateMu.Unlock()
		s.respondMutation(w, r, false, CodeInternalError, nil, err.Error(), sess.CSRF)
		return
	}
	s.stateMu.Unlock()

	s.respondMutation(w, r, true, CodeInboundReset, map[string]any{
		"name": name,
	}, "", sess.CSRF)
}

func (s *Server) handleApply(w http.ResponseWriter, r *http.Request, _ string, sess config.Session) {
	mode := applyPanel
	if r.ContentLength != 0 {
		var body struct {
			ReplaceLegacy bool `json:"replace_legacy"`
		}
		if status, code := s.decodeJSONBody(r, &body); status != 0 {
			s.writeJSON(w, r, status, map[string]any{"ok": false, "code": code})
			return
		}
		if body.ReplaceLegacy {
			mode = applyLegacy
		}
	}
	err := s.applyManagedDraft(mode)
	if err != nil {
		code, detail, ok := applyErrorInfo(err)
		if !ok {
			code, detail = CodeInternalError, err.Error()
		}
		s.respondMutation(w, r, false, code, nil, detail, sess.CSRF)
		return
	}
	s.respondMutation(w, r, true, CodeConfigApplied, nil, "", sess.CSRF)
}

func (s *Server) handleDiscard(w http.ResponseWriter, r *http.Request, _ string, sess config.Session) {
	s.stateMu.Lock()
	clear(s.recentAdds)

	st, err := config.LoadState(s.paths)
	if err != nil {
		s.stateMu.Unlock()
		s.respondMutation(w, r, false, CodeInternalError, nil, err.Error(), sess.CSRF)
		return
	}
	st.CustomDraft = nil
	st.Inbounds = config.CloneInbounds(st.Live)
	st.Sources = st.LiveSources
	st.Routing = st.LiveRouting.Clone()
	st.ClientRouting = st.LiveClientRouting.Clone()
	st.PendingSubToken = ""
	if err := config.SaveState(s.paths, st); err != nil {
		s.stateMu.Unlock()
		s.respondMutation(w, r, false, CodeInternalError, nil, err.Error(), sess.CSRF)
		return
	}
	s.stateMu.Unlock()

	s.respondMutation(w, r, true, CodeDraftDiscarded, nil, "", sess.CSRF)
}

func (s *Server) handleResetSub(w http.ResponseWriter, r *http.Request, _ string, sess config.Session) {
	s.stateMu.Lock()
	st, err := config.LoadState(s.paths)
	if err != nil {
		s.stateMu.Unlock()
		s.respondMutation(w, r, false, CodeInternalError, nil, err.Error(), sess.CSRF)
		return
	}
	st.PendingSubToken = config.TokenHex(24)
	if err := config.SaveState(s.paths, st); err != nil {
		s.stateMu.Unlock()
		s.respondMutation(w, r, false, CodeInternalError, nil, err.Error(), sess.CSRF)
		return
	}
	s.stateMu.Unlock()

	s.respondMutation(w, r, true, CodeSubResetPending, nil, "", sess.CSRF)
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request, tok string, sess config.Session) {
	var body struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
		ConfirmPassword string `json:"confirm_password"`
	}
	if status, code := s.decodeJSONBody(r, &body); status != 0 {
		s.writeJSON(w, r, status, map[string]any{"ok": false, "code": code})
		return
	}

	if len(body.NewPassword) < 8 {
		s.respondMutation(w, r, false, CodePasswordTooShort, nil, "", sess.CSRF)
		return
	}
	if body.ConfirmPassword != "" && body.NewPassword != body.ConfirmPassword {
		s.respondMutation(w, r, false, CodePasswordMismatch, nil, "", sess.CSRF)
		return
	}

	s.stateMu.Lock()
	auth, err := config.LoadPanelAuth(s.paths)
	if err != nil {
		s.stateMu.Unlock()
		s.respondMutation(w, r, false, CodeInternalError, nil, err.Error(), sess.CSRF)
		return
	}
	if !config.VerifyPassword(body.CurrentPassword, auth.PasswordHash) {
		s.stateMu.Unlock()
		s.respondMutation(w, r, false, CodeWrongCurrentPass, nil, "", sess.CSRF)
		return
	}
	newHash, err := config.HashPassword(body.NewPassword)
	if err != nil {
		s.stateMu.Unlock()
		s.respondMutation(w, r, false, CodeInternalError, nil, err.Error(), sess.CSRF)
		return
	}
	auth.PasswordHash = newHash
	if err := config.SavePanelAuth(s.paths, auth); err != nil {
		s.stateMu.Unlock()
		s.respondMutation(w, r, false, CodeInternalError, nil, err.Error(), sess.CSRF)
		return
	}
	s.stateMu.Unlock()

	// Revoke all other sessions; current browser stays signed in.
	s.sessions.RevokeOthers(tok)
	s.respondMutation(w, r, true, CodePasswordChanged, nil, "", sess.CSRF)
}

func maskSecrets(raw string, settings config.Settings) string {
	out := raw
	if settings.CFToken != "" {
		out = strings.ReplaceAll(out, settings.CFToken, "***")
	}
	if settings.ClashAPISecret != "" {
		out = strings.ReplaceAll(out, settings.ClashAPISecret, "***")
	}
	if settings.MCPToken != "" {
		out = strings.ReplaceAll(out, settings.MCPToken, "***")
	}
	if settings.RemoteControlToken != "" {
		out = strings.ReplaceAll(out, settings.RemoteControlToken, "***")
	}
	if settings.Tailscale.AuthKey != "" {
		out = strings.ReplaceAll(out, settings.Tailscale.AuthKey, "***")
	}
	if len(out) > 1200 {
		out = out[len(out)-1200:]
	}
	return fmt.Sprint(out)
}

// Local copies are secondary to the committed live config. Keep per-file
// warnings visible across polls until that specific copy succeeds.
func (s *Server) writeClientCopy(name string, raw []byte, err error) {
	if err == nil {
		err = os.MkdirAll(s.paths.ClientDir, 0700)
	}
	if err == nil {
		err = config.AtomicWrite(filepath.Join(s.paths.ClientDir, name), raw, 0600)
	}
	s.copyMu.Lock()
	defer s.copyMu.Unlock()
	if err == nil {
		delete(s.copyFailures, name)
		return
	}
	if s.copyFailures == nil {
		s.copyFailures = make(map[string]bool)
	}
	s.copyFailures[name] = true
	log.Printf("client backup %s failed (%T)", name, err)
}

func (s *Server) failedClientCopies() []string {
	s.copyMu.Lock()
	defer s.copyMu.Unlock()
	var names []string
	for _, name := range []string{"singbox.json", "clash.yaml"} {
		if s.copyFailures[name] {
			names = append(names, name)
		}
	}
	return names
}

func (s *Server) saveClientCopy(raw []byte) {
	s.writeClientCopy("singbox.json", raw, nil)
}

func (s *Server) saveClashCopy(st config.State) {
	raw, err := config.CompileClientClashConfig(st.Settings, st.Live, st.ImportedNodes...)
	s.writeClientCopy("clash.yaml", raw, err)
}

func (s *Server) refreshClientCopies(st config.State) {
	raw, err := config.CompileRoutedClient(st.Settings, st.Live, st.LiveClientRouting, st.ImportedNodes...)
	s.writeClientCopy("singbox.json", raw, err)
	s.saveClashCopy(st)
}
