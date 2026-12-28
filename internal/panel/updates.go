package panel

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
	"github.com/ClashGate/SingGate/internal/update"
	"github.com/ClashGate/SingGate/internal/version"
)

// Settings and maintenance (v0.03), copied from ClashGate cg_update.py and cg_http.py:
// panel update check + detached self-upgrade, background sing-box core update, weekly check and auto update.

// UpdatesView is the cached version check shown on the home status rail and the Settings page.
type UpdatesView struct {
	Channel   string      `json:"channel"`
	Core      update.Slot `json:"core"`
	Panel     update.Slot `json:"panel"`
	Upgrading bool        `json:"upgrading"`
}

type coreTaskState struct {
	running   bool
	done      bool
	ok        bool
	startedAt time.Time
	code      string
	params    map[string]any
	detail    string
}

func (s *Server) buildUpdatesView(coreVersion string) UpdatesView {
	core, panel := update.PublicView(s.paths, coreVersion)
	return UpdatesView{Channel: update.Channel(), Core: core, Panel: panel, Upgrading: update.UpgradeRunning(s.paths, time.Now())}
}

// POST /api/settings {auto_update?, mcp_enabled?, remote_control_enabled?, custom_server_enabled?, node_name?}
func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request, _ string, sess config.Session) {
	var body struct {
		AutoUpdate           *bool   `json:"auto_update"`
		MCPEnabled           *bool   `json:"mcp_enabled"`
		RemoteControlEnabled *bool   `json:"remote_control_enabled"`
		CustomServerEnabled  *bool   `json:"custom_server_enabled"`
		NodeName             *string `json:"node_name"`
	}
	if status, code := s.decodeJSONBody(r, &body); status != 0 {
		s.writeJSON(w, r, status, map[string]any{"ok": false, "code": code})
		return
	}
	if body.AutoUpdate == nil && body.MCPEnabled == nil && body.RemoteControlEnabled == nil && body.CustomServerEnabled == nil && body.NodeName == nil {
		s.respondMutation(w, r, false, CodeBadRequest, nil, "", sess.CSRF)
		return
	}
	if body.CustomServerEnabled != nil {
		code, err := s.setCustomMode(*body.CustomServerEnabled)
		if err != nil {
			if code == "" {
				code = CodeCustomInvalid
			}
			s.respondMutation(w, r, false, code, nil, "", sess.CSRF)
			return
		}
		if body.AutoUpdate == nil && body.MCPEnabled == nil && body.RemoteControlEnabled == nil && body.NodeName == nil {
			s.respondMutation(w, r, true, CodeSettingsSaved, nil, "", sess.CSRF)
			return
		}
	}
	s.stateMu.Lock()
	if (body.MCPEnabled != nil || body.RemoteControlEnabled != nil) && s.isCertTaskRunning() {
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
	if body.AutoUpdate != nil {
		st.Settings.AutoUpdate = *body.AutoUpdate
	}
	enablingMCP := body.MCPEnabled != nil && *body.MCPEnabled && !st.Settings.MCPEnabled
	if body.MCPEnabled != nil {
		st.Settings.MCPEnabled = *body.MCPEnabled
		if *body.MCPEnabled && st.Settings.MCPToken == "" {
			st.Settings.MCPToken = config.TokenHex(8)
		}
	}
	enablingRC := body.RemoteControlEnabled != nil && *body.RemoteControlEnabled && !st.Settings.RemoteControlEnabled
	if body.RemoteControlEnabled != nil {
		st.Settings.RemoteControlEnabled = *body.RemoteControlEnabled
		if *body.RemoteControlEnabled && st.Settings.RemoteControlToken == "" {
			st.Settings.RemoteControlToken = config.TokenHex(8)
		}
	}
	if body.NodeName != nil {
		name, err := config.ValidateLocalClusterNodeName(*body.NodeName)
		if err != nil {
			s.stateMu.Unlock()
			s.respondMutation(w, r, false, CodeClusterNodeNameInvalid, nil, "", sess.CSRF)
			return
		}
		st.Settings.NodeName = name
	}
	if err := config.SaveState(s.paths, st); err != nil {
		s.stateMu.Unlock()
		s.respondMutation(w, r, false, CodeInternalError, nil, err.Error(), sess.CSRF)
		return
	}
	s.stateMu.Unlock()
	if enablingMCP {
		s.respondMCPCredentials(w, r, sess.CSRF, st.Settings.MCPToken)
		return
	}
	if enablingRC {
		s.respondRemoteControlCredentials(w, r, sess.CSRF, st.Settings.RemoteControlToken)
		return
	}
	s.respondMutation(w, r, true, CodeSettingsSaved, nil, "", sess.CSRF)
}

// POST /api/check-update: latest SingGate release vs the running version (ClashGate do_check_update).
// The GitHub request runs without holding stateMu.
func (s *Server) handleCheckUpdate(w http.ResponseWriter, r *http.Request, _ string, sess config.Session) {
	latest, err := s.ops.CheckPanelLatest()
	if err != nil {
		s.respondMutation(w, r, false, CodeUpdateCheckFailed, nil, err.Error(), sess.CSRF)
		return
	}
	update.RecordPanel(s.paths, latest)
	has := update.Newer(latest, version.Running)
	code := CodePanelUpToDate
	if has {
		code = CodePanelUpdateAvailable
	}
	s.writeJSON(w, r, http.StatusOK, map[string]any{
		"ok":               true,
		"code":             code,
		"params":           map[string]any{"latest": latest, "current": version.Running},
		"update_available": has,
		"state":            s.buildClientState(sess.CSRF),
	})
}

// Serialize the preflight and job launch with the panel's core-only updater.
func (s *Server) startUpgrade(channel string) error {
	s.coreTaskMu.Lock()
	defer s.coreTaskMu.Unlock()
	if s.coreTask.running || update.UpgradeRunning(s.paths, time.Now()) {
		return update.ErrBusy
	}
	if channel != "" {
		return s.ops.StartChannel(s.paths, channel)
	}
	return s.ops.StartUpgrade(s.paths)
}

// POST /api/upgrade without a channel updates the current channel.
func (s *Server) handleUpgrade(w http.ResponseWriter, r *http.Request, _ string, sess config.Session) {
	var body struct {
		Channel string `json:"channel"`
	}
	if status, code := s.decodeJSONBody(r, &body); status != 0 {
		s.writeJSON(w, r, status, map[string]any{"ok": false, "code": code})
		return
	}
	if body.Channel != "" && (!update.ValidChannel(body.Channel) || body.Channel == update.Channel()) {
		s.respondMutation(w, r, false, CodeBadRequest, nil, "", sess.CSRF)
		return
	}
	if err := s.startUpgrade(body.Channel); err != nil {
		if errors.Is(err, update.ErrBusy) {
			s.respondMutation(w, r, false, CodeUpgradeRunning, nil, "", sess.CSRF)
			return
		}
		s.respondMutation(w, r, false, CodeUpgradeStartFailed, nil, err.Error(), sess.CSRF)
		return
	}
	s.respondMutation(w, r, true, CodeUpgradeStarted, nil, "", sess.CSRF)
}

// GET /api/upgrade-status: numbers from upgrade-status.json plus the running version; after the panel
// restarts on the new binary, "version" changes, which the page also takes as done (ClashGate).
func (s *Server) handleUpgradeStatus(w http.ResponseWriter, r *http.Request, _ string, _ config.Session) {
	st := update.LoadUpgradeStatus(s.paths)
	payload := map[string]any{
		"state":       st.State,
		"rc":          st.RC,
		"started_at":  st.StartedAt,
		"finished_at": st.FinishedAt,
		"from":        st.From,
		"version":     version.Running,
	}
	if st.State == "running" && time.Since(time.Unix(st.StartedAt, 0)) >= update.UpgradeStaleAfter {
		payload["stale"] = true
	}
	if st.State == "done" {
		if st.RC == 0 && update.CoreFailedSince(s.paths, st.StartedAt) {
			payload["core_failed"] = true
		}
		if st.RC != 0 {
			payload["tail"] = update.UpgradeLogTail(s.paths, 4)
		}
	}
	s.writeJSON(w, r, http.StatusOK, payload)
}

// POST /api/core/update: start (or attach to) a background core update; a core restart never cuts the request.
func (s *Server) handleCoreUpdate(w http.ResponseWriter, r *http.Request, _ string, _ config.Session) {
	s.coreTaskMu.Lock()
	if s.coreTask.running {
		s.coreTaskMu.Unlock()
		s.writeJSON(w, r, http.StatusOK, map[string]any{"ok": true, "running": true, "code": CodeCoreUpdateRunning})
		return
	}
	if update.UpgradeRunning(s.paths, time.Now()) {
		s.coreTaskMu.Unlock()
		s.writeJSON(w, r, http.StatusBadRequest, map[string]any{"ok": false, "code": CodeUpgradeRunning})
		return
	}
	if s.isCertTaskRunning() {
		s.coreTaskMu.Unlock()
		s.writeJSON(w, r, http.StatusBadRequest, map[string]any{"ok": false, "code": CodeCertTaskRunning})
		return
	}
	s.coreTask = coreTaskState{running: true, startedAt: time.Now(), code: CodeCoreUpdateStarted}
	s.coreTaskMu.Unlock()

	go s.runCoreUpdate()
	s.writeJSON(w, r, http.StatusOK, map[string]any{"ok": true, "running": true, "code": CodeCoreUpdateStarted})
}

func (s *Server) runCoreUpdate() {
	ok := true
	code := ""
	var params map[string]any
	detail := ""

	res, err := s.ops.UpdateCore(s.paths, &s.stateMu)
	switch {
	case err != nil:
		ok = false
		var ue *update.Error
		if errors.As(err, &ue) {
			code, params, detail = ue.Code, ue.Params, ue.Detail
		} else {
			code, detail = CodeCoreUpdateFailed, err.Error()
		}
		if st, lerr := config.LoadState(s.paths); lerr == nil {
			detail = maskSecrets(detail, st.Settings)
		}
	case !res.Changed:
		code = CodeCoreUpToDate
		params = map[string]any{"version": res.To}
	default:
		from := res.From
		if from == "" {
			from = "—"
		}
		code = CodeCoreUpdated
		params = map[string]any{"from": from, "to": res.To}
	}

	s.coreTaskMu.Lock()
	s.coreTask = coreTaskState{
		running:   false,
		done:      true,
		ok:        ok,
		startedAt: s.coreTask.startedAt,
		code:      code,
		params:    params,
		detail:    detail,
	}
	s.coreTaskMu.Unlock()
}

// GET /api/core/task
func (s *Server) handleCoreTask(w http.ResponseWriter, r *http.Request, _ string, sess config.Session) {
	s.coreTaskMu.Lock()
	task := s.coreTask
	s.coreTaskMu.Unlock()

	elapsed := 0
	if !task.startedAt.IsZero() {
		elapsed = int(time.Since(task.startedAt).Seconds())
	}
	payload := map[string]any{
		"ok":      task.ok || task.running,
		"running": task.running,
		"done":    task.done,
		"elapsed": elapsed,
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

// StartUpdateWatcher checks versions weekly and applies auto update once a week when enabled
// (ClashGate start_weekly_update_check: hourly loop, weekly due checks).
func (s *Server) StartUpdateWatcher(ctx context.Context) {
	go func() {
		// Let the panel settle first (it may have just been restarted by an upgrade).
		timer := time.NewTimer(2 * time.Minute)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			}
			s.updateWatchOnce(time.Now())
			timer.Reset(time.Hour)
		}
	}()
}

func (s *Server) updateWatchOnce(now time.Time) {
	cs := update.LoadCheck(s.paths)
	coreCur := s.ops.QueryCoreStatus(s.paths).Version
	if update.Due(cs.Core, now) {
		if latest, err := s.ops.CheckCoreLatest(); err == nil {
			update.RecordCore(s.paths, coreCur, latest)
		} else {
			log.Printf("sing-box version check failed: %v", err)
		}
	}
	if update.Due(cs.Panel, now) {
		if latest, err := s.ops.CheckPanelLatest(); err == nil {
			update.RecordPanel(s.paths, latest)
		} else {
			log.Printf("SingGate version check failed: %v", err)
		}
	}
	s.applyAutoUpdate(now)
}

func (s *Server) applyAutoUpdate(now time.Time) {
	st, err := config.LoadState(s.paths)
	if err != nil || !st.Settings.AutoUpdate {
		return
	}
	cs := update.LoadCheck(s.paths)
	if now.Sub(time.Unix(cs.AutoAppliedAt, 0)) < update.CheckInterval {
		return
	}
	panelHas := cs.Panel.HasUpdate
	if latest, err := s.ops.CheckPanelLatest(); err == nil {
		update.RecordPanel(s.paths, latest)
		panelHas = update.Newer(latest, version.Running)
	}
	if !panelHas {
		update.MarkAutoApplied(s.paths, now)
		return
	}
	if update.UpgradeRunning(s.paths, now) {
		return
	}
	// Mark first: `singgate update` restarts this panel, so nothing after it would run.
	update.MarkAutoApplied(s.paths, now)
	if err := s.startUpgrade(""); err != nil {
		log.Printf("auto update failed to start: %v", err)
		return
	}
	log.Printf("auto update started (detached): panel and sing-box core")
}
