package panel

import (
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"

	"github.com/ClashGate/SingGate/internal/config"
)

// PublicTailscaleSettings includes the saved key only in authenticated panel responses.
type PublicTailscaleSettings struct {
	Enabled           bool     `json:"enabled"`
	HasAuthKey        bool     `json:"has_auth_key"`
	AuthKey           string   `json:"auth_key,omitempty"`
	ControlURL        string   `json:"control_url,omitempty"`
	Hostname          string   `json:"hostname,omitempty"`
	AdvertiseExitNode bool     `json:"advertise_exit_node"`
	AdvertiseRoutes   []string `json:"advertise_routes,omitempty"`
	SSHServer         bool     `json:"ssh_server"`
	DERPEnabled       bool     `json:"derp_enabled"`
	DERPPort          int      `json:"derp_port,omitempty"`
	DERPSTUNPort      int      `json:"derp_stun_port"`
}

func publicTailscale(ts config.TailscaleSettings) PublicTailscaleSettings {
	return PublicTailscaleSettings{
		Enabled:           ts.Enabled,
		HasAuthKey:        strings.TrimSpace(ts.AuthKey) != "",
		ControlURL:        ts.ControlURL,
		Hostname:          ts.Hostname,
		AdvertiseExitNode: ts.AdvertiseExitNode,
		AdvertiseRoutes:   ts.AdvertiseRoutes,
		SSHServer:         ts.SSHServer,
		DERPEnabled:       ts.DERPEnabled,
		DERPPort:          ts.DERPPort,
		DERPSTUNPort:      ts.DERPSTUNPort,
	}
}

type tailscaleRequest struct {
	Enabled           bool     `json:"enabled"`
	AuthKey           *string  `json:"auth_key"`
	ControlURL        string   `json:"control_url"`
	Hostname          string   `json:"hostname"`
	AdvertiseExitNode bool     `json:"advertise_exit_node"`
	AdvertiseRoutes   []string `json:"advertise_routes"`
	SSHServer         bool     `json:"ssh_server"`
	DERPEnabled       bool     `json:"derp_enabled"`
	DERPPort          int      `json:"derp_port"`
	DERPSTUNPort      int      `json:"derp_stun_port"`
}

// POST /api/tailscale updates server-side Tailscale (Exit Node / SSH) and self-hosted DERP settings and reloads sing-box.
func (s *Server) handleTailscale(w http.ResponseWriter, r *http.Request, _ string, sess config.Session) {
	var body tailscaleRequest
	if status, code := s.decodeJSONBody(r, &body); status != 0 {
		s.writeJSON(w, r, status, map[string]any{"ok": false, "code": code})
		return
	}

	unlock, code := s.lockConfigUpdate()
	if code != "" {
		s.respondMutation(w, r, false, code, nil, "", sess.CSRF)
		return
	}
	defer unlock()
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	if s.isCertTaskRunning() {
		s.respondMutation(w, r, false, CodeCertTaskRunning, nil, "", sess.CSRF)
		return
	}

	st, err := config.LoadState(s.paths)
	if err != nil {
		s.respondMutation(w, r, false, CodeInternalError, nil, err.Error(), sess.CSRF)
		return
	}
	oldState := st
	oldTS := st.Settings.Tailscale

	next := config.TailscaleSettings{
		Enabled:           body.Enabled,
		AuthKey:           oldTS.AuthKey,
		ControlURL:        strings.TrimSpace(body.ControlURL),
		Hostname:          strings.TrimSpace(body.Hostname),
		AdvertiseExitNode: body.AdvertiseExitNode,
		SSHServer:         body.SSHServer,
		DERPEnabled:       body.DERPEnabled,
		DERPPort:          body.DERPPort,
		DERPSTUNPort:      body.DERPSTUNPort,
	}
	if body.AuthKey != nil {
		next.AuthKey = strings.TrimSpace(*body.AuthKey)
	}
	if next.ControlURL != "" {
		u, uerr := url.Parse(next.ControlURL)
		if uerr != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || len(next.ControlURL) > 256 {
			s.respondMutation(w, r, false, CodeInvalidTailscale, nil, "", sess.CSRF)
			return
		}
		next.ControlURL = u.String()
	}
	if next.Hostname != "" {
		validHost := len(next.Hostname) <= 63 && next.Hostname[0] != '-' && next.Hostname[len(next.Hostname)-1] != '-'
		for i := 0; validHost && i < len(next.Hostname); i++ {
			c := next.Hostname[i]
			validHost = (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-'
		}
		if !validHost {
			s.respondMutation(w, r, false, CodeInvalidTailscale, nil, "", sess.CSRF)
			return
		}
	}
	var routes []string
	for _, raw := range body.AdvertiseRoutes {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		pfx, perr := netip.ParsePrefix(trimmed)
		if perr != nil {
			s.respondMutation(w, r, false, CodeInvalidTailscale, nil, "", sess.CSRF)
			return
		}
		routes = append(routes, pfx.Masked().String())
	}
	next.AdvertiseRoutes = routes

	if next.DERPEnabled {
		// Exclude previously used DERP ports from collision map so re-saving same ports succeeds.
		portState := st
		portState.Settings.Tailscale.DERPEnabled = false
		used := config.UsedPorts(portState)
		if port := ClusterInboundPort(s.paths); port > 0 {
			used[port] = true
		}
		if next.DERPPort == 0 {
			if oldTS.DERPPort > 0 && !used[oldTS.DERPPort] {
				next.DERPPort = oldTS.DERPPort
			} else {
				picked, perr := config.PickPort(used, []string{"tcp"}, s.ops.PortIsAvailable)
				if perr != nil {
					s.respondMutation(w, r, false, CodeNoFreePort, nil, "", sess.CSRF)
					return
				}
				next.DERPPort = picked
			}
		}
		if next.DERPPort < 1 || next.DERPPort > 65535 {
			s.respondMutation(w, r, false, CodeInvalidPort, nil, "", sess.CSRF)
			return
		}
		if used[next.DERPPort] || ((!oldTS.DERPEnabled || next.DERPPort != oldTS.DERPPort) &&
			!s.ops.PortIsAvailable(next.DERPPort, []string{"tcp"})) {
			s.respondMutation(w, r, false, CodePortInUse, map[string]any{"port": next.DERPPort}, "", sess.CSRF)
			return
		}
		used[next.DERPPort] = true

		if next.DERPSTUNPort < 0 || next.DERPSTUNPort > 65535 {
			s.respondMutation(w, r, false, CodeInvalidPort, nil, "", sess.CSRF)
			return
		}
		if next.DERPSTUNPort > 0 && (used[next.DERPSTUNPort] ||
			(!oldTS.DERPEnabled || next.DERPSTUNPort != oldTS.DERPSTUNPort) && !s.ops.PortIsAvailable(next.DERPSTUNPort, []string{"udp"})) {
			s.respondMutation(w, r, false, CodePortInUse, map[string]any{"port": next.DERPSTUNPort}, "", sess.CSRF)
			return
		}
	} else {
		// Preserve last chosen ports when disabled so re-enabling remembers them.
		if next.DERPPort == 0 {
			next.DERPPort = oldTS.DERPPort
		}
		if next.DERPSTUNPort == 0 {
			next.DERPSTUNPort = oldTS.DERPSTUNPort
		}
	}

	st.Settings.Tailscale = next
	if next.Enabled || next.DERPEnabled {
		_ = config.EnsureCoreDir(s.paths.Root+"/tailscale", 0o750)
		_ = config.EnsureCoreDir(s.paths.Root+"/Taildrop", 0o750)
	}

	cc := s.clusterCompileOptions()
	serverRaw, err := config.CompileRoutedServer(s.paths, st.Settings, st.Live, st.LiveSources, st.LiveRouting, cc)
	if err != nil {
		s.respondMutation(w, r, false, CodeConfigCheckFailed, nil, maskSecrets(err.Error(), st.Settings), sess.CSRF)
		return
	}
	tmpCfgPath := s.paths.ConfigJSON + ".ts.new"
	if err := config.AtomicWrite(tmpCfgPath, serverRaw, 0o640); err != nil {
		s.respondMutation(w, r, false, CodeInternalError, nil, err.Error(), sess.CSRF)
		return
	}
	defer os.Remove(tmpCfgPath)
	if out, err := s.ops.ValidateConfig(s.paths, tmpCfgPath); err != nil {
		s.respondMutation(w, r, false, CodeConfigCheckFailed, nil, maskSecrets(out, st.Settings), sess.CSRF)
		return
	}

	// Open any new DERP/STUN firewall ports before reloading (SingGate uses an open-only firewall policy).
	if next.DERPEnabled {
		var specs []string
		if next.DERPPort > 0 {
			specs = append(specs, fmt.Sprintf("%d/tcp", next.DERPPort))
		}
		if next.DERPSTUNPort > 0 {
			specs = append(specs, fmt.Sprintf("%d/udp", next.DERPSTUNPort))
		}
		if len(specs) > 0 {
			s.ops.OpenFirewall(specs)
		}
	}

	oldCfg, oldCfgErr := os.ReadFile(s.paths.ConfigJSON)
	if err := os.Rename(tmpCfgPath, s.paths.ConfigJSON); err != nil {
		s.respondMutation(w, r, false, CodeInternalError, nil, err.Error(), sess.CSRF)
		return
	}
	clusterPort := 0
	if cc.Inbound != nil {
		clusterPort = cc.Inbound.Port
	}
	if out, err := s.ops.ReloadCore(s.paths, config.ExpectedCorePorts(st, clusterPort)); err != nil {
		_ = s.restoreCommittedConfig(oldState, clusterPort, oldCfg, oldCfgErr)
		s.respondMutation(w, r, false, CodeCoreReloadFailed, nil, maskSecrets(out, st.Settings), sess.CSRF)
		return
	}
	if err := config.SaveState(s.paths, st); err != nil {
		_ = s.restoreCommittedConfig(oldState, clusterPort, oldCfg, oldCfgErr)
		s.respondMutation(w, r, false, CodeInternalError, nil, err.Error(), sess.CSRF)
		return
	}

	s.refreshClientCopies(st)
	s.respondMutation(w, r, true, CodeSettingsSaved, nil, "", sess.CSRF)
}
