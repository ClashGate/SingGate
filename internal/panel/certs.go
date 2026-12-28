package panel

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
	"github.com/ClashGate/SingGate/internal/update"
)

func (s *Server) portAvailableOrCoreOwned(port int, protos []string) bool {
	return s.ops.PortIsAvailable(port, protos) || s.ops.QueryCoreStatus(s.paths).ListeningPorts[port]
}

type certTaskState struct {
	running   bool
	done      bool
	ok        bool
	action    string // mode, domain, renew or auto-renew
	startedAt time.Time
	code      string
	params    map[string]any
	detail    string
}

func (s *Server) handleCertTask(w http.ResponseWriter, r *http.Request, _ string, sess config.Session) {
	s.certTaskMu.Lock()
	task := s.certTask
	s.certTaskMu.Unlock()

	elapsed := 0
	if !task.startedAt.IsZero() {
		elapsed = int(time.Since(task.startedAt).Seconds())
		if elapsed < 0 {
			elapsed = 0
		}
	}

	payload := map[string]any{
		"ok":      task.ok || task.running,
		"running": task.running,
		"done":    task.done,
		"elapsed": elapsed,
		"action":  task.action,
		"code":    task.code,
	}
	if len(task.params) > 0 {
		payload["params"] = task.params
	}
	if task.detail != "" {
		payload["detail"] = task.detail
	}
	if task.done {
		payload["state"] = s.buildClientState(sess.CSRF)
	}
	s.writeJSON(w, r, http.StatusOK, payload)
}

func (s *Server) isCertTaskRunning() bool {
	s.certTaskMu.Lock()
	defer s.certTaskMu.Unlock()
	return s.certTask.running
}

func (s *Server) beginCertTask(action string) bool {
	s.certTaskMu.Lock()
	defer s.certTaskMu.Unlock()
	if s.certTask.running {
		return false
	}
	s.certTask = certTaskState{
		running:   true,
		done:      false,
		ok:        false,
		action:    action,
		startedAt: time.Now(),
		code:      CodeCertTaskStarted,
	}
	return true
}

func (s *Server) finishCertTask(ok bool, code string, params map[string]any, detail string) {
	s.certTaskMu.Lock()
	s.certTask.running = false
	s.certTask.done = true
	s.certTask.ok = ok
	s.certTask.code = code
	s.certTask.params = params
	s.certTask.detail = detail
	if ok && (s.certTask.action == "mode" || s.certTask.action == "domain") {
		select {
		case s.certWake <- struct{}{}:
		default:
		}
	}
	s.certTaskMu.Unlock()
}

// handleCertToken updates the Cloudflare API Token in DNS mode WITHOUT re-issuing a certificate.
func (s *Server) handleCertToken(w http.ResponseWriter, r *http.Request, _ string, sess config.Session) {
	var body struct {
		CFToken string `json:"cf_token"`
	}
	if status, code := s.decodeJSONBody(r, &body); status != 0 {
		s.writeJSON(w, r, status, map[string]any{"ok": false, "code": code})
		return
	}
	if s.isCertTaskRunning() {
		s.respondMutation(w, r, false, CodeCertTaskRunning, nil, "", sess.CSRF)
		return
	}

	st, err := config.LoadState(s.paths)
	if err != nil {
		s.respondMutation(w, r, false, CodeInternalError, nil, err.Error(), sess.CSRF)
		return
	}
	if st.Settings.CertMode != config.CertModeDNS && st.Settings.CertMode != config.CertModeCFOrigin {
		s.respondMutation(w, r, false, CodeCertNotDNSMode, nil, "", sess.CSRF)
		return
	}

	tok := strings.TrimSpace(body.CFToken)
	if tok == "" {
		s.respondMutation(w, r, false, CodeCertCFTokenRequired, nil, "", sess.CSRF)
		return
	}
	if !config.ValidateCFTokenFormat(tok) || (st.Settings.CertMode == config.CertModeDNS && strings.HasPrefix(tok, "v1.0-")) {
		s.respondMutation(w, r, false, CodeCertCFTokenInvalid, nil, "", sess.CSRF)
		return
	}
	if tok == st.Settings.CFToken {
		s.respondMutation(w, r, false, CodeCertCFTokenUnchanged, nil, "", sess.CSRF)
		return
	}

	// Verify token against Cloudflare Zones API outside stateMu.
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	errCode, errDetail := s.ops.CheckCFToken(ctx, tok, st.Settings.Domain)
	cancel()
	if errCode != "" {
		s.respondMutation(w, r, false, errCode, nil, errDetail, sess.CSRF)
		return
	}

	ok, code, detail := s.applyCFTokenOnly(tok)
	s.respondMutation(w, r, ok, code, nil, detail, sess.CSRF)
}

func (s *Server) applyCFTokenOnly(tok string) (bool, string, string) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()

	st, err := config.LoadState(s.paths)
	if err != nil {
		return false, CodeInternalError, err.Error()
	}
	oldCfg, oldCfgErr := os.ReadFile(s.paths.ConfigJSON)

	candSettings := st.Settings
	candSettings.CFToken = tok

	compiled, err := CompileLiveServer(s.paths, st, candSettings)
	if err != nil {
		return false, CodeInternalError, err.Error()
	}
	tmpPath := s.paths.ConfigJSON + ".new"
	if err := config.AtomicWrite(tmpPath, compiled, 0o640); err != nil {
		return false, CodeInternalError, err.Error()
	}
	if out, err := s.ops.ValidateConfig(s.paths, tmpPath); err != nil {
		_ = os.Remove(tmpPath)
		return false, CodeConfigCheckFailed, maskSecrets(out, candSettings)
	}
	if err := os.Rename(tmpPath, s.paths.ConfigJSON); err != nil {
		_ = os.Remove(tmpPath)
		return false, CodeInternalError, err.Error()
	}

	expectedPorts := config.ExpectedCorePorts(st, ClusterInboundPort(s.paths))
	if out, err := s.ops.ReloadCore(s.paths, expectedPorts); err != nil {
		if oldCfgErr == nil {
			_ = config.AtomicWrite(s.paths.ConfigJSON, oldCfg, 0o640)
		} else if os.IsNotExist(oldCfgErr) {
			_ = os.Remove(s.paths.ConfigJSON)
		}
		_, _ = s.ops.RestartCore()
		detail := maskSecrets(out, candSettings)
		if detail == "" {
			detail = err.Error()
		}
		return false, CodeCoreReloadFailed, detail
	}

	st.Settings.CFToken = tok
	if err := config.SaveState(s.paths, st); err != nil {
		return false, CodeInternalError, err.Error()
	}
	_ = os.Remove(recordFile(s.paths))
	config.ClearCertFailure(s.paths)
	select {
	case s.certWake <- struct{}{}:
	default:
	}
	return true, CodeCertCFTokenUpdated, ""
}

// handleCertMode switches certificate mode for the current host (ip / port / dns / cf-origin / manual).
func (s *Server) handleCertMode(w http.ResponseWriter, r *http.Request, _ string, sess config.Session) {
	var body struct {
		Mode    string `json:"mode"`
		CFToken string `json:"cf_token"`
	}
	if status, code := s.decodeJSONBody(r, &body); status != 0 {
		s.writeJSON(w, r, status, map[string]any{"ok": false, "code": code})
		return
	}
	if s.isCertTaskRunning() {
		s.respondMutation(w, r, false, CodeCertTaskRunning, nil, "", sess.CSRF)
		return
	}

	mode := config.CertMode(strings.ToLower(strings.TrimSpace(body.Mode)))
	if mode != config.CertModeIP && mode != config.CertModePort && mode != config.CertModeDNS && mode != config.CertModeCFOrigin && mode != config.CertModeManual {
		s.respondMutation(w, r, false, CodeCertModeInvalid, nil, "", sess.CSRF)
		return
	}

	st, err := config.LoadState(s.paths)
	if err != nil {
		s.respondMutation(w, r, false, CodeInternalError, nil, err.Error(), sess.CSRF)
		return
	}
	target := strings.TrimSpace(st.Settings.Domain)
	if target == "" {
		target = strings.TrimSpace(st.Settings.ServerIP)
	}
	cfToken := strings.TrimSpace(body.CFToken)

	// Already DNS / CF Origin CA mode: if only the Cloudflare token changed, update without re-issuing.
	if (mode == config.CertModeDNS || mode == config.CertModeCFOrigin) && st.Settings.CertMode == mode {
		if cfToken == "" || cfToken == st.Settings.CFToken {
			s.respondMutation(w, r, false, CodeCertModeUnchanged, nil, "", sess.CSRF)
			return
		}
		if !config.ValidateCFTokenFormat(cfToken) || (mode == config.CertModeDNS && strings.HasPrefix(cfToken, "v1.0-")) {
			s.respondMutation(w, r, false, CodeCertCFTokenInvalid, nil, "", sess.CSRF)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		errCode, errDetail := s.ops.CheckCFToken(ctx, cfToken, target)
		cancel()
		if errCode != "" {
			s.respondMutation(w, r, false, errCode, nil, errDetail, sess.CSRF)
			return
		}
		ok, code, detail := s.applyCFTokenOnly(cfToken)
		s.respondMutation(w, r, ok, code, nil, detail, sess.CSRF)
		return
	}

	if mode == st.Settings.CertMode && mode != config.CertModeManual {
		s.respondMutation(w, r, false, CodeCertModeUnchanged, nil, "", sess.CSRF)
		return
	}

	// Host compatibility checks for mode-only switch (use /api/cert/domain to switch between IP and domain).
	switch mode {
	case config.CertModeIP:
		if !config.IsIP(target) {
			s.respondMutation(w, r, false, CodeCertUseDomainChange, nil, "", sess.CSRF)
			return
		}
	case config.CertModePort:
		if config.IsIP(target) {
			s.respondMutation(w, r, false, CodeCertPortNeedsDomain, nil, "", sess.CSRF)
			return
		}
		if strings.HasPrefix(target, "*.") {
			s.respondMutation(w, r, false, CodeCertWildcardNeedsDNS, nil, "", sess.CSRF)
			return
		}
	case config.CertModeDNS, config.CertModeCFOrigin:
		if config.IsIP(target) {
			s.respondMutation(w, r, false, CodeCertIPNoDNS, nil, "", sess.CSRF)
			return
		}
		if cfToken == "" {
			if mode == config.CertModeDNS && strings.HasPrefix(strings.TrimSpace(st.Settings.CFToken), "v1.0-") {
				s.respondMutation(w, r, false, CodeCertCFTokenRequired, nil, "", sess.CSRF)
				return
			}
			cfToken = st.Settings.CFToken
		}
		if cfToken == "" {
			s.respondMutation(w, r, false, CodeCertCFTokenRequired, nil, "", sess.CSRF)
			return
		}
		if !config.ValidateCFTokenFormat(cfToken) || (mode == config.CertModeDNS && strings.HasPrefix(cfToken, "v1.0-")) {
			s.respondMutation(w, r, false, CodeCertCFTokenInvalid, nil, "", sess.CSRF)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		errCode, errDetail := s.ops.CheckCFToken(ctx, cfToken, target)
		cancel()
		if errCode != "" {
			s.respondMutation(w, r, false, errCode, nil, errDetail, sess.CSRF)
			return
		}
	case config.CertModeManual:
		// Validate manual files synchronously and apply immediately.
		config.AutoDiscoverManualCert(s.paths.CertsDir)
		if _, err := config.ValidateCertPair(s.paths.ManualCertPath(), s.paths.ManualKeyPath(), target); err != nil {
			s.respondMutation(w, r, false, CodeCertManualInvalid, nil, err.Error(), sess.CSRF)
			return
		}
		ok, code, detail := s.applyManualModeSwitch()
		s.respondMutation(w, r, ok, code, nil, detail, sess.CSRF)
		return
	}

	// Preflight for port-based modes (port / ip)
	if mode == config.CertModePort {
		if resolved, matched := s.ops.CheckDNS(target, st.Settings); !matched {
			detail := strings.Join(resolved, ", ")
			s.respondMutation(w, r, false, CodeCertDNSMismatch, map[string]any{"domain": target}, detail, sess.CSRF)
			return
		}
	}
	if _, available := st.Settings.SelectValidationPort(mode, s.portAvailableOrCoreOwned); !available {
		s.respondMutation(w, r, false, CodeCertPort80Busy, nil, "", sess.CSRF)
		return
	}

	if !s.beginCertTask("mode") {
		s.respondMutation(w, r, false, CodeCertTaskRunning, nil, "", sess.CSRF)
		return
	}

	go s.runCertModeTask(mode, cfToken)

	s.writeJSON(w, r, http.StatusOK, map[string]any{
		"ok":      true,
		"running": true,
		"code":    CodeCertTaskStarted,
	})
}

func (s *Server) applyManualModeSwitch() (bool, string, string) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()

	st, err := config.LoadState(s.paths)
	if err != nil {
		return false, CodeInternalError, err.Error()
	}
	oldCfg, oldCfgErr := os.ReadFile(s.paths.ConfigJSON)

	candSettings := st.Settings
	candSettings.CertMode = config.CertModeManual

	compiled, err := CompileLiveServer(s.paths, st, candSettings)
	if err != nil {
		return false, CodeInternalError, err.Error()
	}
	tmpPath := s.paths.ConfigJSON + ".new"
	if err := config.AtomicWrite(tmpPath, compiled, 0o640); err != nil {
		return false, CodeInternalError, err.Error()
	}
	if out, err := s.ops.ValidateConfig(s.paths, tmpPath); err != nil {
		_ = os.Remove(tmpPath)
		return false, CodeConfigCheckFailed, maskSecrets(out, candSettings)
	}
	if err := os.Rename(tmpPath, s.paths.ConfigJSON); err != nil {
		_ = os.Remove(tmpPath)
		return false, CodeInternalError, err.Error()
	}

	expectedPorts := config.ExpectedCorePorts(st, ClusterInboundPort(s.paths))
	if out, err := s.ops.ReloadCore(s.paths, expectedPorts); err != nil {
		if oldCfgErr == nil {
			_ = config.AtomicWrite(s.paths.ConfigJSON, oldCfg, 0o640)
		} else if os.IsNotExist(oldCfgErr) {
			_ = os.Remove(s.paths.ConfigJSON)
		}
		_, _ = s.ops.RestartCore()
		detail := maskSecrets(out, candSettings)
		if detail == "" {
			detail = err.Error()
		}
		return false, CodeCoreReloadFailed, detail
	}

	st.Settings.CertMode = config.CertModeManual
	st.Settings.ManualSource = config.ManualSource{}
	if err := config.SaveState(s.paths, st); err != nil {
		return false, CodeInternalError, err.Error()
	}
	_ = os.Remove(recordFile(s.paths))
	config.ClearCertFailure(s.paths)
	s.certReload.Invalidate()
	return true, CodeCertManualLoaded, ""
}

func (s *Server) runCertModeTask(mode config.CertMode, cfToken string) {
	s.modeMu.RLock()
	defer s.modeMu.RUnlock()
	unlock, err := update.AcquireLock(s.paths)
	if err != nil {
		s.finishCertTask(false, CodeCertTaskRunning, nil, err.Error())
		return
	}
	defer unlock()
	st, err := config.LoadState(s.paths)
	if err != nil {
		s.finishCertTask(false, CodeInternalError, nil, err.Error())
		return
	}
	if st.CustomActive() {
		s.finishCertTask(false, CodeCustomLocked, nil, "")
		return
	}
	oldCfg, oldCfgErr := os.ReadFile(s.paths.ConfigJSON)
	oldExpectedPorts := config.ExpectedCorePorts(st, ClusterInboundPort(s.paths))
	rollback := func() {
		if oldCfgErr == nil {
			_ = config.AtomicWrite(s.paths.ConfigJSON, oldCfg, 0o640)
		}
		_, _ = s.ops.ReloadCore(s.paths, oldExpectedPorts)
	}

	candSettings := st.Settings
	candSettings.CertMode = mode
	validationPort, available := st.Settings.SelectValidationPort(mode, s.portAvailableOrCoreOwned)
	if !available {
		s.finishCertTask(false, CodeCertPort80Busy, nil, "")
		return
	}
	candSettings.ACMETLSALPN = validationPort == 443
	if mode == config.CertModeDNS || mode == config.CertModeCFOrigin {
		candSettings.CFToken = cfToken
	}

	compiled, err := CompileLiveServerACME(s.paths, st, candSettings)
	if err != nil {
		s.finishCertTask(false, CodeInternalError, nil, err.Error())
		return
	}
	tmpPath := s.paths.ConfigJSON + ".cert-new"
	defer os.Remove(tmpPath)
	if err := config.AtomicWrite(tmpPath, compiled, 0o640); err != nil {
		s.finishCertTask(false, CodeInternalError, nil, err.Error())
		return
	}
	if out, err := s.ops.ValidateConfig(s.paths, tmpPath); err != nil {
		_ = os.Remove(tmpPath)
		detail := maskSecrets(out, candSettings)
		config.SaveCertFailure(s.paths, mode, CodeConfigCheckFailed, detail)
		s.finishCertTask(false, CodeConfigCheckFailed, nil, detail)
		return
	}
	if err := os.Rename(tmpPath, s.paths.ConfigJSON); err != nil {
		_ = os.Remove(tmpPath)
		s.finishCertTask(false, CodeInternalError, nil, err.Error())
		return
	}

	if mode == config.CertModeIP || mode == config.CertModePort {
		s.ops.OpenFirewall([]string{fmt.Sprintf("%d/tcp", validationPort)})
	}

	expectedPorts := config.ExpectedCorePorts(st, ClusterInboundPort(s.paths))
	if out, err := s.ops.ReloadCore(s.paths, expectedPorts); err != nil {
		rollback()
		detail := maskSecrets(out, candSettings)
		if detail == "" {
			detail = err.Error()
		}
		config.SaveCertFailure(s.paths, mode, CodeCoreReloadFailed, detail)
		s.finishCertTask(false, CodeCoreReloadFailed, nil, detail)
		return
	}

	if _, logOut, err := s.ops.WaitForCert(s.paths, candSettings, 120*time.Second); err != nil {
		rollback()
		detail := maskSecrets(logOut, candSettings)
		if detail == "" {
			detail = err.Error()
		}
		code := config.ClassifyCertFailure(detail, mode)
		config.SaveCertFailure(s.paths, mode, code, detail)
		s.finishCertTask(false, code, nil, detail)
		return
	}

	s.stateMu.Lock()
	cur, err := config.LoadState(s.paths)
	if err != nil {
		rollback()
		s.stateMu.Unlock()
		s.finishCertTask(false, CodeInternalError, nil, err.Error())
		return
	}
	cur.Settings.CertMode = mode
	cur.Settings.ManualSource = config.ManualSource{}
	cur.Settings.ACMETLSALPN = candSettings.ACMETLSALPN
	if mode == config.CertModeDNS || mode == config.CertModeCFOrigin {
		cur.Settings.CFToken = cfToken
	}
	if config.ManagedACME(cur.Settings) {
		finalCfg, cerr := CompileLiveServer(s.paths, cur, cur.Settings)
		if cerr != nil {
			rollback()
			s.stateMu.Unlock()
			s.finishCertTask(false, CodeInternalError, nil, cerr.Error())
			return
		}
		if cerr = config.AtomicWrite(tmpPath, finalCfg, 0o640); cerr != nil {
			rollback()
			s.stateMu.Unlock()
			s.finishCertTask(false, CodeInternalError, nil, cerr.Error())
			return
		}
		if out, cerr := s.ops.ValidateConfig(s.paths, tmpPath); cerr != nil {
			_ = os.Remove(tmpPath)
			rollback()
			s.stateMu.Unlock()
			s.finishCertTask(false, CodeConfigCheckFailed, nil, maskSecrets(out, cur.Settings))
			return
		}
		if cerr = os.Rename(tmpPath, s.paths.ConfigJSON); cerr != nil {
			_ = os.Remove(tmpPath)
			rollback()
			s.stateMu.Unlock()
			s.finishCertTask(false, CodeInternalError, nil, cerr.Error())
			return
		}
		if out, cerr := s.ops.ReloadCore(s.paths, config.ExpectedCorePorts(cur, ClusterInboundPort(s.paths))); cerr != nil {
			rollback()
			s.stateMu.Unlock()
			detail := maskSecrets(out, cur.Settings)
			if detail == "" {
				detail = cerr.Error()
			}
			s.finishCertTask(false, CodeCoreReloadFailed, nil, detail)
			return
		}
	}
	if err := config.SaveState(s.paths, cur); err != nil {
		rollback()
		s.stateMu.Unlock()
		s.finishCertTask(false, CodeInternalError, nil, err.Error())
		return
	}
	_ = os.Remove(recordFile(s.paths))
	config.ClearCertFailure(s.paths)
	s.certReload.Invalidate()
	s.stateMu.Unlock()

	s.finishCertTask(true, CodeCertSwitched, nil, "")
}

// handleCertDomain switches domain or IP (and certificate mode).
// Refuses while pending drafts exist; obtains & validates the new cert first (full rollback on failure),
// keeping existing nodes, credentials and subscription tokens.
func (s *Server) handleCertDomain(w http.ResponseWriter, r *http.Request, _ string, sess config.Session) {
	var body struct {
		Mode    string `json:"mode"`
		Domain  string `json:"domain"`
		CFToken string `json:"cf_token"`
	}
	if status, code := s.decodeJSONBody(r, &body); status != 0 {
		s.writeJSON(w, r, status, map[string]any{"ok": false, "code": code})
		return
	}
	if s.isCertTaskRunning() {
		s.respondMutation(w, r, false, CodeCertTaskRunning, nil, "", sess.CSRF)
		return
	}

	st, err := config.LoadState(s.paths)
	if err != nil {
		s.respondMutation(w, r, false, CodeInternalError, nil, err.Error(), sess.CSRF)
		return
	}
	if len(config.ComputePending(st)) > 0 {
		s.respondMutation(w, r, false, CodeCertPendingDrafts, nil, "", sess.CSRF)
		return
	}

	mode := config.CertMode(strings.ToLower(strings.TrimSpace(body.Mode)))
	if mode != config.CertModeIP && mode != config.CertModePort && mode != config.CertModeDNS && mode != config.CertModeCFOrigin && mode != config.CertModeManual {
		s.respondMutation(w, r, false, CodeCertModeInvalid, nil, "", sess.CSRF)
		return
	}

	target := config.NormalizeHost(body.Domain)
	if mode == config.CertModeIP && target == "" {
		target = config.NormalizeHost(st.Settings.ServerIP)
		if target == "" {
			hi := s.ops.GetHostInfo(st.Settings)
			if hi.IPv4 != "" {
				target = hi.IPv4
			} else if hi.IPv6 != "" {
				target = hi.IPv6
			}
		}
	}

	switch mode {
	case config.CertModeIP:
		if !config.IsIP(target) {
			s.respondMutation(w, r, false, CodeCertDomainInvalid, nil, "", sess.CSRF)
			return
		}
	case config.CertModePort:
		if strings.HasPrefix(target, "*.") {
			s.respondMutation(w, r, false, CodeCertWildcardNeedsDNS, nil, "", sess.CSRF)
			return
		}
		if !config.IsValidDomain(target, false) {
			s.respondMutation(w, r, false, CodeCertDomainInvalid, nil, "", sess.CSRF)
			return
		}
	case config.CertModeDNS, config.CertModeCFOrigin:
		if config.IsIP(target) {
			s.respondMutation(w, r, false, CodeCertIPNoDNS, nil, "", sess.CSRF)
			return
		}
		if !config.IsValidDomain(target, true) {
			s.respondMutation(w, r, false, CodeCertDomainInvalid, nil, "", sess.CSRF)
			return
		}
	case config.CertModeManual:
		if !config.IsIP(target) && !config.IsValidDomain(target, false) {
			s.respondMutation(w, r, false, CodeCertDomainInvalid, nil, "", sess.CSRF)
			return
		}
	}

	current := config.NormalizeHost(st.Settings.Domain)
	if current == "" {
		current = config.NormalizeHost(st.Settings.ServerIP)
	}
	if ip := net.ParseIP(target); target == current || (ip != nil && ip.Equal(net.ParseIP(current))) {
		s.respondMutation(w, r, false, CodeCertDomainUnchanged, nil, "", sess.CSRF)
		return
	}

	cfToken := strings.TrimSpace(body.CFToken)
	if mode == config.CertModeDNS || mode == config.CertModeCFOrigin {
		if cfToken == "" {
			if mode == config.CertModeDNS && strings.HasPrefix(strings.TrimSpace(st.Settings.CFToken), "v1.0-") {
				s.respondMutation(w, r, false, CodeCertCFTokenRequired, nil, "", sess.CSRF)
				return
			}
			cfToken = st.Settings.CFToken
		}
		if cfToken == "" {
			s.respondMutation(w, r, false, CodeCertCFTokenRequired, nil, "", sess.CSRF)
			return
		}
		if !config.ValidateCFTokenFormat(cfToken) || (mode == config.CertModeDNS && strings.HasPrefix(cfToken, "v1.0-")) {
			s.respondMutation(w, r, false, CodeCertCFTokenInvalid, nil, "", sess.CSRF)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		errCode, errDetail := s.ops.CheckCFToken(ctx, cfToken, target)
		cancel()
		if errCode != "" {
			s.respondMutation(w, r, false, errCode, nil, errDetail, sess.CSRF)
			return
		}
	}

	if mode == config.CertModePort {
		if resolved, matched := s.ops.CheckDNS(target, st.Settings); !matched {
			detail := strings.Join(resolved, ", ")
			s.respondMutation(w, r, false, CodeCertDNSMismatch, map[string]any{"domain": target}, detail, sess.CSRF)
			return
		}
	}

	if _, available := st.Settings.SelectValidationPort(mode, s.portAvailableOrCoreOwned); !available {
		s.respondMutation(w, r, false, CodeCertPort80Busy, nil, "", sess.CSRF)
		return
	}

	// For manual mode, verify certs.new/ (preferred) or certs/ matches the target domain before starting.
	useCertsNew := false
	if mode == config.CertModeManual {
		config.AutoDiscoverManualCert(s.paths.CertsNewDir)
		newCrt := filepath.Join(s.paths.CertsNewDir, "fullchain.pem")
		newKey := filepath.Join(s.paths.CertsNewDir, "privkey.pem")
		if _, err := config.ValidateCertPair(newCrt, newKey, target); err == nil {
			useCertsNew = true
		} else {
			config.AutoDiscoverManualCert(s.paths.CertsDir)
			if _, err2 := config.ValidateCertPair(s.paths.ManualCertPath(), s.paths.ManualKeyPath(), target); err2 != nil {
				s.respondMutation(w, r, false, CodeCertManualInvalid, nil, err2.Error(), sess.CSRF)
				return
			}
		}
	}

	if !s.beginCertTask("domain") {
		s.respondMutation(w, r, false, CodeCertTaskRunning, nil, "", sess.CSRF)
		return
	}

	go s.runCertDomainTask(mode, target, cfToken, useCertsNew)

	s.writeJSON(w, r, http.StatusOK, map[string]any{
		"ok":      true,
		"running": true,
		"code":    CodeCertTaskStarted,
	})
}

func (s *Server) runCertDomainTask(mode config.CertMode, target, cfToken string, useCertsNew bool) {
	s.applyAddress(mode, target, cfToken, useCertsNew, nil)
}

func (s *Server) applyAddress(mode config.CertMode, target, cfToken string, useCertsNew bool, pair *config.ManualPair) {
	s.modeMu.RLock()
	defer s.modeMu.RUnlock()
	unlock, err := update.AcquireLock(s.paths)
	if err != nil {
		s.finishCertTask(false, CodeCertTaskRunning, nil, err.Error())
		return
	}
	defer unlock()
	st, err := config.LoadState(s.paths)
	if err != nil {
		s.finishCertTask(false, CodeInternalError, nil, err.Error())
		return
	}
	if st.CustomActive() {
		s.finishCertTask(false, CodeCustomLocked, nil, "")
		return
	}
	oldCfg, oldCfgErr := os.ReadFile(s.paths.ConfigJSON)
	oldManualCrt := config.BackupCertFile(s.paths.ManualCertPath())
	oldManualKey := config.BackupCertFile(s.paths.ManualKeyPath())
	clusterPort := ClusterInboundPort(s.paths)
	oldExpectedPorts := config.ExpectedCorePorts(st, clusterPort)

	rollback := func() {
		if useCertsNew || (pair != nil && !pair.Source.External()) {
			_ = oldManualCrt.Restore(s.paths.ManualCertPath())
			_ = oldManualKey.Restore(s.paths.ManualKeyPath())
		}
		if oldCfgErr == nil {
			_ = config.AtomicWrite(s.paths.ConfigJSON, oldCfg, 0o640)
		}
		_, _ = s.ops.ReloadCore(s.paths, oldExpectedPorts)
	}

	if pair != nil {
		if !pair.Covers(target) {
			rollback()
			s.finishCertTask(false, CodeCertManualInvalid, nil, "")
			return
		}
		if pair.Source.External() {
			config.EnsureCoreReadCapability()
		} else if pair.Install(s.paths) != nil {
			rollback()
			s.finishCertTask(false, CodeCertManualInvalid, nil, "")
			return
		}
	} else if useCertsNew {
		newCrtBytes, err1 := os.ReadFile(filepath.Join(s.paths.CertsNewDir, "fullchain.pem"))
		newKeyBytes, err2 := os.ReadFile(filepath.Join(s.paths.CertsNewDir, "privkey.pem"))
		if err1 != nil || err2 != nil {
			s.finishCertTask(false, CodeCertManualInvalid, nil, "failed to read certs.new files")
			return
		}
		if err := config.AtomicWrite(s.paths.ManualKeyPath(), newKeyBytes, 0o640); err != nil {
			rollback()
			s.finishCertTask(false, CodeInternalError, nil, err.Error())
			return
		}
		if err := config.AtomicWrite(s.paths.ManualCertPath(), newCrtBytes, 0o640); err != nil {
			rollback()
			s.finishCertTask(false, CodeInternalError, nil, err.Error())
			return
		}
	}

	// Step 1: Obtain / verify the new certificate FIRST before touching state.json or panel.json.
	candSettings := st.Settings
	candSettings.CertMode = mode
	if pair != nil {
		candSettings.ManualSource = pair.Source
	} else {
		candSettings.ManualSource = config.ManualSource{}
	}
	validationPort, available := st.Settings.SelectValidationPort(mode, s.portAvailableOrCoreOwned)
	if !available {
		rollback()
		s.finishCertTask(false, CodeCertPort80Busy, nil, "")
		return
	}
	candSettings.ACMETLSALPN = validationPort == 443
	candSettings.Domain = target
	if mode == config.CertModeIP {
		candSettings.ServerIP = target
	}
	if mode == config.CertModeDNS || mode == config.CertModeCFOrigin {
		candSettings.CFToken = cfToken
	}

	tmpPath := s.paths.ConfigJSON + ".cert-new"
	defer os.Remove(tmpPath)
	// A parsed manual pair needs only the final validated reload.
	if pair == nil {
		probeCfg, err := CompileLiveServerACME(s.paths, st, candSettings)
		if err != nil {
			rollback()
			s.finishCertTask(false, CodeInternalError, nil, err.Error())
			return
		}

		if err := config.AtomicWrite(tmpPath, probeCfg, 0o640); err != nil {
			rollback()
			s.finishCertTask(false, CodeInternalError, nil, err.Error())
			return
		}
		if out, err := s.ops.ValidateConfig(s.paths, tmpPath); err != nil {
			_ = os.Remove(tmpPath)
			rollback()
			detail := maskSecrets(out, candSettings)
			config.SaveCertFailure(s.paths, mode, CodeConfigCheckFailed, detail)
			s.finishCertTask(false, CodeConfigCheckFailed, nil, detail)
			return
		}
		if err := os.Rename(tmpPath, s.paths.ConfigJSON); err != nil {
			_ = os.Remove(tmpPath)
			rollback()
			s.finishCertTask(false, CodeInternalError, nil, err.Error())
			return
		}

		if mode == config.CertModeIP || mode == config.CertModePort {
			s.ops.OpenFirewall([]string{fmt.Sprintf("%d/tcp", validationPort)})
		}

		expectedLivePorts := config.ExpectedCorePorts(st, clusterPort)
		if out, err := s.ops.ReloadCore(s.paths, expectedLivePorts); err != nil {
			rollback()
			detail := maskSecrets(out, candSettings)
			if detail == "" {
				detail = err.Error()
			}
			config.SaveCertFailure(s.paths, mode, CodeCoreReloadFailed, detail)
			s.finishCertTask(false, CodeCoreReloadFailed, nil, detail)
			return
		}

		if mode != config.CertModeManual {
			if _, logOut, err := s.ops.WaitForCert(s.paths, candSettings, 120*time.Second); err != nil {
				rollback()
				detail := maskSecrets(logOut, candSettings)
				if detail == "" {
					detail = err.Error()
				}
				code := config.ClassifyCertFailure(detail, mode)
				config.SaveCertFailure(s.paths, mode, code, detail)
				s.finishCertTask(false, code, nil, detail)
				return
			}
		}

	}

	// Commit the new address without changing credentials or subscriptions.
	s.stateMu.Lock()
	cur, err := config.LoadState(s.paths)
	if err != nil {
		rollback()
		s.stateMu.Unlock()
		s.finishCertTask(false, CodeInternalError, nil, err.Error())
		return
	}
	// A draft can appear while ACME is waiting. Do not change its base address.
	if len(config.ComputePending(cur)) > 0 && (pair == nil || config.BaseDomain(cur.Settings) != target) {
		rollback()
		s.stateMu.Unlock()
		s.finishCertTask(false, CodeCertPendingDrafts, nil, "")
		return
	}
	oldHost := config.BaseDomain(cur.Settings)
	cur.Settings.CertMode = mode
	cur.Settings.ManualSource = config.ManualSource{}
	if pair != nil {
		cur.Settings.ManualSource = pair.Source
	}
	cur.Settings.ACMETLSALPN = candSettings.ACMETLSALPN
	cur.Settings.Domain = target
	if mode == config.CertModeIP {
		cur.Settings.ServerIP = target
	}
	if mode == config.CertModeDNS || mode == config.CertModeCFOrigin {
		cur.Settings.CFToken = cfToken
	}
	cur.Settings.ListenAddr = config.ResolveListenAddr(cur.Settings)
	if err := config.RefreshOpenVPNCertsForHost(&cur, oldHost, config.BaseDomain(cur.Settings)); err != nil {
		rollback()
		s.stateMu.Unlock()
		s.finishCertTask(false, CodeInternalError, nil, err.Error())
		return
	}

	finalCfg, err := CompileLiveServer(s.paths, cur, cur.Settings)
	if err != nil {
		rollback()
		s.stateMu.Unlock()
		s.finishCertTask(false, CodeInternalError, nil, err.Error())
		return
	}
	if err := config.AtomicWrite(tmpPath, finalCfg, 0o640); err != nil {
		rollback()
		s.stateMu.Unlock()
		s.finishCertTask(false, CodeInternalError, nil, err.Error())
		return
	}
	if out, err := s.ops.ValidateConfig(s.paths, tmpPath); err != nil {
		_ = os.Remove(tmpPath)
		rollback()
		s.stateMu.Unlock()
		s.finishCertTask(false, CodeConfigCheckFailed, nil, maskSecrets(out, cur.Settings))
		return
	}
	if err := os.Rename(tmpPath, s.paths.ConfigJSON); err != nil {
		_ = os.Remove(tmpPath)
		rollback()
		s.stateMu.Unlock()
		s.finishCertTask(false, CodeInternalError, nil, err.Error())
		return
	}

	s.ops.OpenFirewall(config.CollectFirewallSpecs(cur.Settings, cur.Live))
	if out, err := s.ops.ReloadCore(s.paths, config.ExpectedCorePorts(cur, clusterPort)); err != nil {
		rollback()
		s.stateMu.Unlock()
		detail := maskSecrets(out, cur.Settings)
		if detail == "" {
			detail = err.Error()
		}
		s.finishCertTask(false, CodeCoreReloadFailed, nil, detail)
		return
	}

	if err := config.SaveState(s.paths, cur); err != nil {
		rollback()
		s.stateMu.Unlock()
		s.finishCertTask(false, CodeInternalError, nil, err.Error())
		return
	}
	s.refreshClientCopies(cur)
	if useCertsNew {
		_ = os.RemoveAll(s.paths.CertsNewDir)
	}
	_ = os.Remove(recordFile(s.paths))
	config.ClearCertFailure(s.paths)
	s.certReload.Invalidate()
	newPanelURL := config.PanelBaseURL(cur.Settings)
	s.stateMu.Unlock()

	if pair != nil && config.BaseDomain(st.Settings) == target {
		s.finishCertTask(true, CodeCertManualLoaded, nil, "")
		return
	}
	synced, total := s.announceAddress(context.Background(), func(done, count int) {
		s.certTaskMu.Lock()
		s.certTask.params = map[string]any{"synced": done, "total": count, "url": newPanelURL}
		s.certTaskMu.Unlock()
	})
	s.finishCertTask(true, CodeCertDomainChanged, map[string]any{
		"synced": synced, "total": total,
		"domain": target,
		"url":    newPanelURL,
	}, "")
}
