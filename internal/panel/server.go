package panel

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net"
	"net/http"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
	"github.com/ClashGate/SingGate/internal/update"
)

const (
	SessionCookieName = "sg_session"
	MaxJSONBodyBytes  = 2 * 1024 * 1024

	// Strict CSP: zero inline scripts (theme-init.js is loaded as an external script from 'self'),
	// no eval, no third-party CDNs or beacons.
	CSPHeader = "default-src 'self'; " +
		"script-src 'self'; " +
		"style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' data:; " +
		"font-src 'self'; " +
		"connect-src 'self'; " +
		"object-src 'none'; " +
		"base-uri 'none'; " +
		"form-action 'self'; " +
		"frame-ancestors 'none'"
)

// CoreOps abstracts OS/core operations so tests can inject deterministic stubs.
type CoreOps struct {
	IssueRenewal    func(config.Paths, config.Settings, config.CertInfo) ([]byte, []byte, string)
	PortIsAvailable func(port int, protos []string) bool
	ValidateConfig  func(p config.Paths, configPath string) (string, error)
	ReloadCore      func(p config.Paths, expectedPorts []int) (string, error)
	RestartCore     func() (string, error)
	QueryCoreStatus func(p config.Paths) config.CoreRuntimeStatus
	OpenFirewall    func(specs []string)
	GetHostInfo     func(settings config.Settings) config.HostInfo
	WaitForCert     func(p config.Paths, settings config.Settings, timeout time.Duration) (config.CertInfo, string, error)
	CheckCFToken    func(ctx context.Context, token, domain string) (string, string)
	CheckDNS        func(domain string, settings config.Settings) ([]string, bool)

	// Maintenance (v0.03)
	UpdateCore       func(p config.Paths, swap sync.Locker) (update.CoreResult, error)
	CheckCoreLatest  func() (string, error)
	CheckPanelLatest func() (string, error)
	StartUpgrade     func(p config.Paths) error
	StartChannel     func(config.Paths, string) error
}

func latestReleaseVersion(slug string) (string, error) {
	rel, err := update.FetchChannelRelease(slug, update.Channel())
	if err != nil {
		return "", err
	}
	return rel.Version(), nil
}

// DefaultCoreOps returns production OS/systemd implementations.
func DefaultCoreOps() CoreOps {
	return CoreOps{
		IssueRenewal:    issueRenewal,
		PortIsAvailable: config.PortIsAvailable,
		ValidateConfig:  config.ValidateConfigFile,
		ReloadCore:      config.ReloadOrRestartCore,
		RestartCore:     config.RestartCore,
		QueryCoreStatus: config.QueryCoreStatus,
		OpenFirewall:    config.OpenFirewall,
		GetHostInfo:     config.GetHostInfo,
		WaitForCert:     config.WaitForACMECert,
		CheckCFToken:    config.CheckCloudflareToken,
		CheckDNS:        config.CheckDNSPointsHere,
		UpdateCore: func(p config.Paths, swap sync.Locker) (update.CoreResult, error) {
			unlock, err := update.AcquireLock(p)
			if err != nil {
				return update.CoreResult{}, err
			}
			defer unlock()
			return update.UpdateCore(p, update.CoreOptions{Swap: swap, Restart: true})
		},
		CheckCoreLatest:  func() (string, error) { return latestReleaseVersion(update.CoreRepo) },
		CheckPanelLatest: func() (string, error) { return latestReleaseVersion(update.PanelSlug()) },
		StartUpgrade:     update.StartUpgradeJob,
		StartChannel:     update.StartChannelJob,
	}
}

type recentAddEntry struct {
	at      time.Time
	inbound config.Inbound
}

// Server serves the SingGate HTTPS panel, REST API, and subscription endpoint.
type Server struct {
	copyMu        sync.Mutex
	copyFailures  map[string]bool
	cluster       clusterState
	invCacheMu    sync.Mutex
	masqueMu      sync.Mutex
	masqueRunning bool
	fetchSource   func(context.Context, string) (string, error)
	sourceHTTP    *http.Client
	paths         config.Paths
	distFS        fs.FS
	ops           CoreOps
	httpsMode     bool

	meshIdentityMu  sync.Mutex
	meshTickets     map[string]meshTicket // guarded by cluster mutex
	stateMu         sync.Mutex
	inventoryActive sync.Map     // peer origin -> chan struct{} closed after reconciliation
	modeMu          sync.RWMutex // serialize mode transitions against managed mutations
	recentAdds      map[string]recentAddEntry
	certWake        chan struct{}
	certTaskMu      sync.Mutex
	certTask        certTaskState
	coreTaskMu      sync.Mutex
	coreTask        coreTaskState
	deployMu        sync.Mutex
	deployTask      deployTaskState
	sessions        *config.SessionStore
	traffic         *config.TrafficTracker
	certReload      *config.CertReloader
	etagCacheMu     sync.RWMutex
	etagCache       map[string]string
	mux             *http.ServeMux
}

// NewServer constructs a configured panel HTTP handler.
func NewServer(p config.Paths, distFS fs.FS, httpsMode bool, ops *CoreOps) *Server {
	co := DefaultCoreOps()
	if ops != nil {
		if ops.IssueRenewal != nil {
			co.IssueRenewal = ops.IssueRenewal
		}
		if ops.PortIsAvailable != nil {
			co.PortIsAvailable = ops.PortIsAvailable
		}
		if ops.ValidateConfig != nil {
			co.ValidateConfig = ops.ValidateConfig
		}
		if ops.ReloadCore != nil {
			co.ReloadCore = ops.ReloadCore
		}
		if ops.RestartCore != nil {
			co.RestartCore = ops.RestartCore
		}
		if ops.QueryCoreStatus != nil {
			co.QueryCoreStatus = ops.QueryCoreStatus
		}
		if ops.OpenFirewall != nil {
			co.OpenFirewall = ops.OpenFirewall
		}
		if ops.GetHostInfo != nil {
			co.GetHostInfo = ops.GetHostInfo
		}
		if ops.WaitForCert != nil {
			co.WaitForCert = ops.WaitForCert
		}
		if ops.CheckCFToken != nil {
			co.CheckCFToken = ops.CheckCFToken
		}
		if ops.CheckDNS != nil {
			co.CheckDNS = ops.CheckDNS
		}
		if ops.UpdateCore != nil {
			co.UpdateCore = ops.UpdateCore
		}
		if ops.CheckCoreLatest != nil {
			co.CheckCoreLatest = ops.CheckCoreLatest
		}
		if ops.CheckPanelLatest != nil {
			co.CheckPanelLatest = ops.CheckPanelLatest
		}
		if ops.StartChannel != nil {
			co.StartChannel = ops.StartChannel
		}
		if ops.StartUpgrade != nil {
			co.StartUpgrade = ops.StartUpgrade
		}
	}

	s := &Server{
		certWake:    make(chan struct{}, 1),
		fetchSource: fetchSubscription,
		sourceHTTP:  sourceSubscriptionClient(),
		paths:       p,
		distFS:      distFS,
		ops:         co,
		httpsMode:   httpsMode,
		recentAdds:  map[string]recentAddEntry{},
		sessions:    config.NewSessionStore(p.Sessions),
		traffic:     config.NewTrafficTracker(p),
		etagCache:   map[string]string{},
		mux:         http.NewServeMux(),
	}
	s.certReload = config.NewCertReloader(p, func() config.Settings {
		st, err := config.LoadState(p)
		if err != nil {
			return config.Settings{}
		}
		return st.Settings
	})
	s.registerRoutes()
	return s
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("GET /healthz", s.handleHealthz)
	s.mux.HandleFunc("GET /cluster-login", s.handleClusterLogin)
	for _, method := range []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"} {
		s.mux.HandleFunc(method+" /clash-api/", s.requireAuth(false, s.handleClashAPIProxy))
	}
	s.mux.HandleFunc("GET /sub/{token}/{file}", s.handleSubscription)
	s.mux.HandleFunc("POST /api/login", s.handleLogin)
	s.mux.HandleFunc("GET /api/session", s.handleSession)

	// Authenticated routes
	s.mux.HandleFunc("GET /api/state", s.requireAuth(false, s.handleGetState))
	s.mux.HandleFunc("GET /api/cluster/hello", func(w http.ResponseWriter, r *http.Request) { r.SetPathValue("action", "hello"); s.handleMesh(w, r) })
	s.mux.HandleFunc("POST /api/cluster/{action}", s.handleMesh)
	s.mux.HandleFunc("POST /api/cluster", s.requireAuth(true, s.handleCluster))
	s.mux.HandleFunc("POST /api/cluster/deploy", s.requireAuth(true, s.handleClusterDeploy))
	s.mux.HandleFunc("GET /api/cluster/deploy-task", s.requireAuth(false, s.handleClusterDeployTask))
	s.mux.HandleFunc("POST /api/peer/{action}", s.handlePeer)
	s.mux.HandleFunc("POST /api/custom", s.requireAuth(true, s.handleCustom))
	s.mux.HandleFunc("GET /api/custom/schema", s.requireAuth(false, s.handleCustomSchema))
	s.mux.HandleFunc("GET /config/server.json", s.requireAuth(false, s.handleServerConfig))
	s.mux.HandleFunc("POST /api/logout", s.requireAuth(true, s.handleLogout))
	s.mux.HandleFunc("POST /api/convert", s.requireAuth(true, s.handleExits))
	for _, path := range []string{"POST /api/outbounds", "POST /api/outbounds/{id}/{action}"} {
		s.mux.HandleFunc(path, s.requireManaged(s.handleExits))
	}
	s.mux.HandleFunc("POST /api/masque/register", s.requireManaged(s.handleMasqueRegister))
	s.mux.HandleFunc("POST /api/inbounds", s.requireManaged(s.handleAddInbound))
	s.mux.HandleFunc("POST /api/inbounds/refresh", s.requireAuth(true, s.handleRefreshInbounds))
	s.mux.HandleFunc("POST /api/inbounds/{id}/edit", s.requireManaged(s.handleEditInbound))
	s.mux.HandleFunc("POST /api/inbounds/{id}/delete", s.requireManaged(s.handleDeleteInbound))
	s.mux.HandleFunc("POST /api/inbounds/{id}/reset", s.requireManaged(s.handleResetInbound))
	s.mux.HandleFunc("POST /api/client-routing", s.requireManaged(s.handleRouting))
	s.mux.HandleFunc("POST /api/routing", s.requireManaged(s.handleRouting))
	s.mux.HandleFunc("POST /api/apply", s.requireManaged(s.handleApply))
	s.mux.HandleFunc("POST /api/discard", s.requireManaged(s.handleDiscard))
	s.mux.HandleFunc("POST /api/password", s.requireAuth(true, s.handleChangePassword))
	s.mux.HandleFunc("POST /api/reset-sub", s.requireManaged(s.handleResetSub))
	s.mux.HandleFunc("GET /api/cert/task", s.requireAuth(false, s.handleCertTask))
	s.mux.HandleFunc("POST /api/cert/renew", s.requireManaged(s.handleRenew))
	s.mux.HandleFunc("POST /api/cert/manual", s.requireManaged(s.handleManual))
	s.mux.HandleFunc("POST /api/cert/mode", s.requireManaged(s.handleCertMode))
	s.mux.HandleFunc("POST /api/cert/token", s.requireManaged(s.handleCertToken))
	s.mux.HandleFunc("POST /api/cert/domain", s.requireManaged(s.handleCertDomain))
	s.mux.HandleFunc("POST /api/settings", s.requireAuth(true, s.handleSettings))
	s.mux.HandleFunc("POST /api/tailscale", s.requireManaged(s.handleTailscale))
	s.mux.HandleFunc("GET /api/backup", s.requireAuth(false, s.handleBackupExport))
	s.mux.HandleFunc("POST /api/backup/restore", s.requireAuth(true, s.handleBackupRestore))
	s.mux.HandleFunc("POST /api/mcp/reset-token", s.requireAuth(true, s.handleMCPResetToken))
	s.mux.HandleFunc("POST /mcp", s.handleMCP)
	s.mux.HandleFunc("GET /mcp", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Allow", "POST")
		w.WriteHeader(http.StatusMethodNotAllowed)
	})
	s.mux.HandleFunc("POST /api/remote-control/reset-token", s.requireAuth(true, s.handleRemoteControlResetToken))
	s.mux.HandleFunc("POST /api/check-update", s.requireAuth(true, s.handleCheckUpdate))
	s.mux.HandleFunc("POST /api/upgrade", s.requireAuth(true, s.handleUpgrade))
	s.mux.HandleFunc("GET /api/upgrade-status", s.requireAuth(false, s.handleUpgradeStatus))
	s.mux.HandleFunc("POST /api/core/update", s.requireAuth(true, s.handleCoreUpdate))
	s.mux.HandleFunc("GET /api/core/task", s.requireAuth(false, s.handleCoreTask))

	// Static assets + SPA fallback
	s.mux.HandleFunc("GET /rule-sets/{name}", s.handleRuleSet)
	s.mux.HandleFunc("GET /dashboard", s.requireAuth(false, s.handleDashboardRedirect))
	s.mux.HandleFunc("GET /dashboard/", s.requireAuth(false, s.handleDashboardProxy))
	s.mux.HandleFunc("GET /dashboard-launch", s.requireAuth(false, s.handleDashboardLaunch))
	for _, m := range []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"} {
		s.mux.HandleFunc(m+" /singbox-api/", s.handleSingBoxAPIGateway)
	}
	s.mux.HandleFunc("GET /", s.handleStaticOrSPA)
}

var subLogRedactRe = regexp.MustCompile(`/sub/[^/\s"]+`)

// ServeHTTP applies security headers, safe redacted logging, and optional gzip compression.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if isDashboardRoute(r.URL.Path) {
		w.Header().Set("Content-Security-Policy", dashboardCSPHeader)
	} else {
		w.Header().Set("Content-Security-Policy", CSPHeader)
	}

	s.mux.ServeHTTP(w, r)
}

// StartTrafficPoller runs a background Clash API traffic poller until ctx is cancelled.
func (s *Server) StartTrafficPoller(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				st, err := config.LoadState(s.paths)
				if err == nil {
					s.traffic.PollWithSaveInterval(st.Settings, 10*time.Second)
				}
			}
		}
	}()
}

// ListenAndServe starts the panel server (HTTPS with hot-reloading certificate by default,
// or HTTP when httpsMode is false for local preview/testing).
func (s *Server) ListenAndServe(ctx context.Context, listenAddr string) error {
	s.StartTrafficPoller(ctx)
	s.StartUpdateWatcher(ctx)
	if s.httpsMode {
		s.startInventoryRefresh(ctx)
		go s.watchCertificate(ctx)
	}

	httpSrv := &http.Server{
		Addr:              listenAddr,
		Handler:           s,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutCtx)
	}()

	if !s.httpsMode {
		ln, err := net.Listen("tcp", listenAddr)
		if err != nil {
			return err
		}
		log.Printf("SingGate panel preview listening on http://%s", ln.Addr().String())
		return httpSrv.Serve(ln)
	}

	// Verify at startup that a valid certificate exists (never fall back to self-signed!).
	if _, err := s.certReload.GetCertificate(nil); err != nil {
		return fmt.Errorf("panel HTTPS startup aborted (no valid certificate): %w", err)
	}

	httpSrv.TLSConfig = &tls.Config{
		MinVersion:     tls.VersionTLS12,
		GetCertificate: s.certReload.GetCertificate,
	}

	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return err
	}
	tlsLn := tls.NewListener(ln, httpSrv.TLSConfig)
	log.Printf("SingGate panel listening on https://%s", ln.Addr().String())
	return httpSrv.Serve(tlsLn)
}

func (s *Server) sessionCookie(tok string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     SessionCookieName,
		Value:    tok,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.httpsMode,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   maxAge,
	}
}

func (s *Server) currentSession(w http.ResponseWriter, r *http.Request) (string, config.Session, bool) {
	c, err := r.Cookie(SessionCookieName)
	if err != nil || c.Value == "" {
		return "", config.Session{}, false
	}
	sess, refreshed, ok := s.sessions.Get(c.Value, time.Now())
	if !ok {
		return "", config.Session{}, false
	}
	if sess.PeerOrigin != "" {
		s.cluster.Lock()
		members, err := s.peersLocked()
		s.cluster.Unlock()
		if err != nil || findPeerIndex(members, sess.PeerOrigin) < 0 {
			s.sessions.Delete(c.Value)
			return "", config.Session{}, false
		}
	}
	if refreshed && w != nil {
		http.SetCookie(w, s.sessionCookie(c.Value, int(config.SessionTTL.Seconds())))
	}
	return c.Value, sess, true
}

type authedHandler func(w http.ResponseWriter, r *http.Request, tok string, sess config.Session)

func (s *Server) requireAuth(checkCSRF bool, next authedHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tok, sess, ok := s.currentSession(w, r)
		if !ok {
			s.writeJSON(w, r, http.StatusUnauthorized, map[string]any{
				"ok":   false,
				"code": CodeUnauthorized,
			})
			return
		}
		if checkCSRF {
			hdr := r.Header.Get("X-CSRF-Token")
			if !config.ConstantTimeEqual(hdr, sess.CSRF) {
				s.writeJSON(w, r, http.StatusForbidden, map[string]any{
					"ok":   false,
					"code": CodeCSRFInvalid,
				})
				return
			}
		}
		next(w, r, tok, sess)
	}
}

func (s *Server) decodeJSONBody(r *http.Request, dst any) (int, string) {
	body, err := io.ReadAll(io.LimitReader(r.Body, MaxJSONBodyBytes+1))
	if err != nil {
		return http.StatusBadRequest, CodeBadRequest
	}
	if len(body) > MaxJSONBodyBytes {
		return http.StatusRequestEntityTooLarge, CodeBodyTooLarge
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return 0, ""
	}
	if err := json.Unmarshal(body, dst); err != nil {
		return http.StatusBadRequest, CodeBadRequest
	}
	return 0, ""
}

func acceptsGzip(r *http.Request) bool {
	if r.Method == http.MethodHead {
		return false
	}
	for _, part := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		seg := strings.TrimSpace(part)
		enc, params, _ := strings.Cut(seg, ";")
		if strings.EqualFold(strings.TrimSpace(enc), "gzip") {
			p := strings.ReplaceAll(strings.TrimSpace(params), " ", "")
			return p != "q=0" && p != "q=0.0" && p != "q=0.00" && p != "q=0.000"
		}
	}
	return false
}

func (s *Server) writeBytes(w http.ResponseWriter, r *http.Request, status int, ctype string, data []byte, cacheControl string) {
	if cacheControl == "" {
		cacheControl = "no-store"
	}
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Cache-Control", cacheControl)

	if len(data) >= 1024 && acceptsGzip(r) && isCompressible(ctype) {
		var buf bytes.Buffer
		gz, err := gzip.NewWriterLevel(&buf, gzip.DefaultCompression)
		if err == nil {
			_, _ = gz.Write(data)
			if gz.Close() == nil {
				w.Header().Set("Content-Encoding", "gzip")
				w.Header().Set("Vary", "Accept-Encoding")
				data = buf.Bytes()
			}
		}
	}
	w.WriteHeader(status)
	_, _ = w.Write(data)
}

func isCompressible(ctype string) bool {
	return strings.HasPrefix(ctype, "text/") ||
		strings.HasPrefix(ctype, "application/javascript") ||
		strings.HasPrefix(ctype, "application/json") ||
		strings.HasPrefix(ctype, "image/svg+xml")
}

func (s *Server) writeJSON(w http.ResponseWriter, r *http.Request, status int, payload any) {
	raw, err := json.Marshal(payload)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	s.writeBytes(w, r, status, "application/json; charset=utf-8", raw, "no-store")
}

func (s *Server) handleStaticOrSPA(w http.ResponseWriter, r *http.Request) {
	if s.distFS == nil {
		http.Error(w, "frontend assets not embedded", http.StatusNotFound)
		return
	}

	reqPath := path.Clean("/" + r.URL.Path)

	// Signed-in visits to /login redirect to / (ClashGate 1.54 behavior).
	if reqPath == "/login" {
		if _, _, ok := s.currentSession(w, r); ok {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
	}

	rel := strings.TrimPrefix(reqPath, "/")
	if rel != "" && !strings.Contains(rel, "..") {
		if data, err := fs.ReadFile(s.distFS, rel); err == nil {
			s.serveEmbeddedFile(w, r, rel, data)
			return
		}
	}

	// SPA routes fall back to index.html; unknown API or asset paths return 404.
	if reqPath == "/bridge/v1/login" || strings.HasPrefix(reqPath, "/api/") || strings.HasPrefix(reqPath, "/assets/") || strings.HasPrefix(reqPath, "/sub/") {
		http.NotFound(w, r)
		return
	}

	indexData, err := fs.ReadFile(s.distFS, "index.html")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	s.writeBytes(w, r, http.StatusOK, "text/html; charset=utf-8", indexData, "no-store")
}

func (s *Server) serveEmbeddedFile(w http.ResponseWriter, r *http.Request, rel string, data []byte) {
	etag := s.fileETag(rel, data)
	w.Header().Set("ETag", etag)
	if inm := strings.TrimSpace(r.Header.Get("If-None-Match")); inm == etag || inm == "*" {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	ext := strings.ToLower(filepath.Ext(rel))
	ctype := mime.TypeByExtension(ext)
	switch ext {
	case ".js", ".mjs":
		ctype = "application/javascript; charset=utf-8"
	case ".css":
		ctype = "text/css; charset=utf-8"
	case ".svg":
		ctype = "image/svg+xml"
	case ".woff2":
		ctype = "font/woff2"
	case ".woff":
		ctype = "font/woff"
	case ".png":
		ctype = "image/png"
	case ".webp":
		ctype = "image/webp"
	case ".ico":
		ctype = "image/x-icon"
	case ".pdf":
		ctype = "application/pdf"
	case ".json":
		ctype = "application/json; charset=utf-8"
	default:
		if ctype == "" {
			ctype = "application/octet-stream"
		}
	}

	cacheCtrl := "no-cache"
	if strings.HasPrefix(rel, "assets/") {
		cacheCtrl = "public, max-age=31536000, immutable"
	} else if ext == ".woff2" || ext == ".woff" || ext == ".png" || ext == ".svg" || ext == ".ico" {
		cacheCtrl = "public, max-age=604800"
	}
	s.writeBytes(w, r, http.StatusOK, ctype, data, cacheCtrl)
}

func (s *Server) fileETag(rel string, data []byte) string {
	s.etagCacheMu.RLock()
	if tag, ok := s.etagCache[rel]; ok {
		s.etagCacheMu.RUnlock()
		return tag
	}
	s.etagCacheMu.RUnlock()

	sum := sha256.Sum256(data)
	tag := `W/"` + hex.EncodeToString(sum[:6]) + `"`
	s.etagCacheMu.Lock()
	s.etagCache[rel] = tag
	s.etagCacheMu.Unlock()
	return tag
}

// RedactPathForLog masks subscription tokens before logging paths.
func RedactPathForLog(p string) string {
	return subLogRedactRe.ReplaceAllString(p, "/sub/<token>")
}
