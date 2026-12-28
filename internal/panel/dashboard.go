package panel

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
)

const (
	singBoxAPIBasePath  = "/singbox-api"
	dashboardBasePath   = "/dashboard/"
	dashboardLaunchPath = "/dashboard-launch"

	// Official sing-box dashboard uses an inline theme script, a PWA service
	// worker, and WebSocket streams on the same origin.
	dashboardCSPHeader = "default-src 'self'; " +
		"script-src 'self' 'unsafe-inline'; " +
		"style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' data: blob:; " +
		"font-src 'self'; " +
		"connect-src 'self' ws: wss:; " +
		"worker-src 'self' blob:; " +
		"manifest-src 'self'; " +
		"object-src 'none'; " +
		"base-uri 'self'; " +
		"form-action 'self'; " +
		"frame-ancestors 'none'"
)

func dashboardAvailable(settings config.Settings) bool {
	return settings.SingBoxAPIPort > 0 && settings.ClashAPISecret != ""
}

func dashboardURLs(settings config.Settings) (apiPath, launchURL string, ok bool) {
	if !dashboardAvailable(settings) {
		return "", "", false
	}
	base := config.PanelBaseURL(settings)
	if base == "" {
		return "", "", false
	}
	parsed, err := url.Parse(base)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
		return "", "", false
	}
	return base + singBoxAPIBasePath, base + dashboardLaunchPath, true
}

// zashboardURL keeps the existing zb_url wire field name while pointing at
// the authenticated launcher for the official sing-box dashboard.
func zashboardURL(settings config.Settings) string {
	_, launchURL, ok := dashboardURLs(settings)
	if !ok {
		return ""
	}
	return launchURL
}

func isDashboardRoute(path string) bool {
	return path == "/dashboard" || path == dashboardLaunchPath || strings.HasPrefix(path, dashboardBasePath)
}

func dashboardOptionEnabled(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return false
	}
	var enabled bool
	if json.Unmarshal(raw, &enabled) == nil {
		return enabled
	}
	var path string
	if json.Unmarshal(raw, &path) == nil {
		return path != ""
	}
	var options struct {
		Enabled bool `json:"enabled"`
	}
	return json.Unmarshal(raw, &options) == nil && options.Enabled
}

func dashboardServiceConfigured(paths config.Paths, settings config.Settings) bool {
	if !dashboardAvailable(settings) {
		return false
	}
	raw, err := os.ReadFile(paths.ConfigJSON)
	if err != nil {
		return false
	}
	var doc struct {
		Services []struct {
			Type       string          `json:"type"`
			Listen     string          `json:"listen"`
			ListenPort int             `json:"listen_port"`
			Secret     string          `json:"secret"`
			Dashboard  json.RawMessage `json:"dashboard"`
		} `json:"services"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return false
	}
	for _, svc := range doc.Services {
		if svc.Type == "api" &&
			svc.Listen == "127.0.0.1" &&
			svc.ListenPort == settings.SingBoxAPIPort &&
			svc.Secret == settings.ClashAPISecret &&
			dashboardOptionEnabled(svc.Dashboard) {
			return true
		}
	}
	return false
}

func stripAccessControlHeaders(header http.Header) {
	for key := range header {
		if strings.HasPrefix(strings.ToLower(key), "access-control-") {
			header.Del(key)
		}
	}
}

var loopbackProxyTransport = &http.Transport{
	Proxy:                 nil,
	DialContext:           (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
	ForceAttemptHTTP2:     false,
	MaxIdleConns:          32,
	MaxIdleConnsPerHost:   16,
	IdleConnTimeout:       60 * time.Second,
	ExpectContinueTimeout: 1 * time.Second,
}

func loopbackReverseProxy(port int, stripPrefix string) (*httputil.ReverseProxy, error) {
	target, err := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", port))
	if err != nil {
		return nil, err
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.Transport = loopbackProxyTransport
	proxy.FlushInterval = -1
	origDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		origDirector(req)
		if stripPrefix != "" {
			trimmed := strings.TrimPrefix(req.URL.Path, stripPrefix)
			if trimmed == "" {
				trimmed = "/"
			}
			req.URL.Path = trimmed
		}
		req.URL.RawPath = ""
		req.Host = target.Host
	}
	// Own CORS headers at the panel gateway. Upstream sing-box responses use a
	// wildcard, which would otherwise accumulate with panel-set headers.
	proxy.ModifyResponse = func(resp *http.Response) error {
		stripAccessControlHeaders(resp.Header)
		return nil
	}
	return proxy, nil
}

func clearStreamDeadlines(w http.ResponseWriter) {
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Time{})
	_ = rc.SetWriteDeadline(time.Time{})
}

func (s *Server) handleDashboardRedirect(w http.ResponseWriter, r *http.Request, _ string, _ config.Session) {
	http.Redirect(w, r, dashboardBasePath, http.StatusFound)
}

func (s *Server) handleDashboardProxy(w http.ResponseWriter, r *http.Request, _ string, _ config.Session) {
	st, err := config.LoadState(s.paths)
	if err != nil || !dashboardServiceConfigured(s.paths, st.Settings) {
		http.NotFound(w, r)
		return
	}
	proxy, err := loopbackReverseProxy(st.Settings.SingBoxAPIPort, "")
	if err != nil {
		http.Error(w, "bad gateway", http.StatusBadGateway)
		return
	}
	proxy.ServeHTTP(w, r)
}

func (s *Server) handleSingBoxAPIGateway(w http.ResponseWriter, r *http.Request) {
	if _, sess, ok := s.currentSession(w, r); ok {
		s.handleSingBoxAPIProxy(w, r, "", sess)
		return
	}
	st, err := config.LoadState(s.paths)
	if err != nil || !st.Settings.RemoteControlEnabled || st.Settings.RemoteControlToken == "" {
		s.writeJSON(w, r, http.StatusUnauthorized, map[string]any{"ok": false, "code": CodeUnauthorized})
		return
	}
	authz := strings.TrimSpace(r.Header.Get("Authorization"))
	token, hasBearer := strings.CutPrefix(authz, "Bearer ")
	if !hasBearer {
		token = r.URL.Query().Get("token")
	}
	if strings.TrimSpace(token) == "" || !config.ConstantTimeEqual(strings.TrimSpace(token), st.Settings.RemoteControlToken) {
		s.writeJSON(w, r, http.StatusUnauthorized, map[string]any{"ok": false, "code": CodeUnauthorized})
		return
	}
	if !dashboardServiceConfigured(s.paths, st.Settings) {
		http.NotFound(w, r)
		return
	}
	clearStreamDeadlines(w)
	proxy, err := loopbackReverseProxy(st.Settings.SingBoxAPIPort, singBoxAPIBasePath)
	if err != nil {
		http.Error(w, "bad gateway", http.StatusBadGateway)
		return
	}
	origDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		origDirector(req)
		req.Header.Set("Authorization", "Bearer "+st.Settings.ClashAPISecret)
		q := req.URL.Query()
		if q.Has("token") {
			q.Set("token", st.Settings.ClashAPISecret)
			req.URL.RawQuery = q.Encode()
		}
	}
	proxy.ServeHTTP(w, r)
}

func (s *Server) handleRemoteControlResetToken(w http.ResponseWriter, r *http.Request, _ string, sess config.Session) {
	s.stateMu.Lock()
	if s.isCertTaskRunning() {
		s.stateMu.Unlock()
		s.respondMutation(w, r, false, CodeCertTaskRunning, nil, "", sess.CSRF)
		return
	}
	st, err := config.LoadState(s.paths)
	if err != nil {
		s.stateMu.Unlock()
		s.respondMutation(w, r, false, CodeInternalError, nil, err.Error(), sess.CSRF)
		return
	}
	if !st.Settings.RemoteControlEnabled {
		s.stateMu.Unlock()
		s.respondMutation(w, r, false, CodeBadRequest, nil, "", sess.CSRF)
		return
	}
	st.Settings.RemoteControlToken = config.TokenHex(8)
	if err := config.SaveState(s.paths, st); err != nil {
		s.stateMu.Unlock()
		s.respondMutation(w, r, false, CodeInternalError, nil, err.Error(), sess.CSRF)
		return
	}
	s.stateMu.Unlock()
	s.respondRemoteControlCredentials(w, r, sess.CSRF, st.Settings.RemoteControlToken)
}

func (s *Server) respondRemoteControlCredentials(w http.ResponseWriter, r *http.Request, csrf, token string) {
	s.writeJSON(w, r, http.StatusOK, map[string]any{
		"ok": true, "code": CodeSettingsSaved, "state": s.buildClientState(csrf), "remote_control_token": token,
	})
}

func (s *Server) handleSingBoxAPIProxy(w http.ResponseWriter, r *http.Request, _ string, _ config.Session) {
	st, err := config.LoadState(s.paths)
	if err != nil || !dashboardServiceConfigured(s.paths, st.Settings) {
		http.NotFound(w, r)
		return
	}
	// gRPC-Web streams and WebSockets outlive the panel's regular HTTP read/write
	// deadlines. Let the upstream request own its connection lifetime.
	clearStreamDeadlines(w)
	proxy, err := loopbackReverseProxy(st.Settings.SingBoxAPIPort, singBoxAPIBasePath)
	if err != nil {
		http.Error(w, "bad gateway", http.StatusBadGateway)
		return
	}
	proxy.ServeHTTP(w, r)
}

func jsonStringLiteral(value string) string {
	raw, _ := json.Marshal(value)
	return string(raw)
}

func (s *Server) handleDashboardLaunch(w http.ResponseWriter, r *http.Request, _ string, _ config.Session) {
	st, err := config.LoadState(s.paths)
	if err != nil || !dashboardServiceConfigured(s.paths, st.Settings) {
		http.NotFound(w, r)
		return
	}
	if _, _, ok := dashboardURLs(st.Settings); !ok {
		http.NotFound(w, r)
		return
	}

	body := fmt.Sprintf(`<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <meta name="robots" content="noindex,nofollow">
  <title>SingGate</title>
</head>
<body>
  <p id="status">正在打开 singbox dashboard…</p>
  <script>
    (() => {
      const apiUrl = window.location.origin + %s;
      const secret = %s;
      const storageKey = "sing-box-dashboard.servers";
      const id = "singgate";
      const state = { servers: [], activeId: id };
      try {
        const parsed = JSON.parse(localStorage.getItem(storageKey) || "null");
        if (parsed && Array.isArray(parsed.servers)) {
          state.servers = parsed.servers.filter((server) =>
            server && typeof server === "object" &&
            typeof server.id === "string" &&
            typeof server.url === "string" && server.url !== ""
          );
        }
      } catch (_) {}
      const entry = { id, name: "SingGate", url: apiUrl, secret };
      const index = state.servers.findIndex((server) => server.id === id);
      if (index >= 0) {
        state.servers[index] = entry;
      } else {
        state.servers.push(entry);
      }
      try {
        localStorage.setItem(storageKey, JSON.stringify(state));
        window.location.replace(%s);
      } catch (_) {
        document.getElementById("status").textContent = "无法写入浏览器存储，请允许本站使用 localStorage 后重试。";
      }
    })();
  </script>
  <noscript>请启用 JavaScript 以打开 singbox dashboard。</noscript>
</body>
</html>
`, jsonStringLiteral(singBoxAPIBasePath), jsonStringLiteral(st.Settings.ClashAPISecret), jsonStringLiteral(dashboardBasePath))

	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	s.writeBytes(w, r, http.StatusOK, "text/html; charset=utf-8", []byte(body), "no-store")
}

// handleClashAPIProxy reverse-proxies /clash-api/* to sing-box's local Clash API
// (127.0.0.1:<clash_api_port>). sing-box enforces Bearer / ?token secret auth.
func (s *Server) handleClashAPIProxy(w http.ResponseWriter, r *http.Request, _ string, _ config.Session) {
	st, err := config.LoadState(s.paths)
	if err != nil || st.Settings.ClashAPIPort <= 0 {
		http.NotFound(w, r)
		return
	}

	// The embedded dashboard is same-origin, but keep the proxy usable by a
	// separately hosted dashboard on the panel's canonical origin.
	if origin := r.Header.Get("Origin"); origin != "" && origin == config.PanelBaseURL(st.Settings) {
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
	// Clash API /traffic, /logs and /connections streams outlive standard HTTP deadlines.
	clearStreamDeadlines(w)
	proxy, err := loopbackReverseProxy(st.Settings.ClashAPIPort, "/clash-api")
	if err != nil {
		http.Error(w, "bad gateway", http.StatusBadGateway)
		return
	}
	proxy.ServeHTTP(w, r)
}
