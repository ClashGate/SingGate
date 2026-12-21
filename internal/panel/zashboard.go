package panel

import (
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"

	"github.com/ClashGate/SingGate/internal/config"
)

const zashboardOrigin = "https://board.zash.run.place"

// zashboardURL builds a one-click Zashboard setup URL pointing at the panel's
// HTTPS /clash-api reverse proxy with the sing-box Clash API secret prefilled.
func zashboardURL(settings config.Settings) string {
	host := config.BaseDomain(settings)
	if host == "" || settings.ClashAPIPort <= 0 || settings.ClashAPISecret == "" {
		return ""
	}
	port := settings.PanelPort
	if port <= 0 {
		port = 443
	}
	q := url.Values{}
	q.Set("protocol", "https")
	q.Set("hostname", config.BracketHost(host))
	q.Set("port", strconv.Itoa(port))
	q.Set("secondaryPath", "/clash-api")
	q.Set("secret", settings.ClashAPISecret)
	q.Set("type", "clash")
	q.Set("label", "SingGate")
	q.Set("disableUpgradeCore", "1")
	q.Set("disableTunMode", "1")
	return zashboardOrigin + "/#/setup?" + q.Encode()
}

// handleClashAPIProxy reverse-proxies /clash-api/* to sing-box's local Clash API
// (127.0.0.1:<clash_api_port>). sing-box enforces Bearer / ?token secret auth.
func (s *Server) handleClashAPIProxy(w http.ResponseWriter, r *http.Request) {
	if origin := r.Header.Get("Origin"); origin == zashboardOrigin {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		w.Header().Set("Access-Control-Allow-Private-Network", "true")
		w.Header().Set("Access-Control-Max-Age", "600")
		w.Header().Set("Vary", "Origin")
	}
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	st, err := config.LoadState(s.paths)
	if err != nil || st.Settings.ClashAPIPort <= 0 {
		http.NotFound(w, r)
		return
	}
	target, err := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", st.Settings.ClashAPIPort))
	if err != nil {
		http.Error(w, "bad gateway", http.StatusBadGateway)
		return
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	origDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		origDirector(req)
		trimmed := strings.TrimPrefix(req.URL.Path, "/clash-api")
		if trimmed == "" {
			trimmed = "/"
		}
		req.URL.Path = trimmed
		req.URL.RawPath = ""
		req.Host = target.Host
	}
	proxy.ServeHTTP(w, r)
}
