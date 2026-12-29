package panel

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/ClashGate/SingGate/internal/config"
	"github.com/ClashGate/SingGate/internal/version"
)

// POST /api/mcp/reset-token: rotate the MCP Bearer token for signed-in admins.
func (s *Server) handleMCPResetToken(w http.ResponseWriter, r *http.Request, _ string, sess config.Session) {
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
	if !st.Settings.MCPEnabled {
		s.stateMu.Unlock()
		s.respondMutation(w, r, false, CodeBadRequest, nil, "", sess.CSRF)
		return
	}
	st.Settings.MCPToken = config.TokenHex(8)
	if err := config.SaveState(s.paths, st); err != nil {
		s.stateMu.Unlock()
		s.respondMutation(w, r, false, CodeInternalError, nil, err.Error(), sess.CSRF)
		return
	}
	s.stateMu.Unlock()
	s.respondMCPCredentials(w, r, sess.CSRF, st.Settings.MCPToken)
}

// Keep the bearer credential out of session snapshots and periodic state reads.
func (s *Server) respondMCPCredentials(w http.ResponseWriter, r *http.Request, csrf, token string) {
	s.writeJSON(w, r, http.StatusOK, map[string]any{
		"ok": true, "code": CodeSettingsSaved, "state": s.buildClientState(csrf), "mcp_token": token,
	})
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

func mcpResult(id, result any) map[string]any {
	return map[string]any{"jsonrpc": "2.0", "id": id, "result": result}
}

func mcpError(id any, code int, msg string) map[string]any {
	return map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": code, "message": msg}}
}

func mcpToolText(v any) map[string]any {
	b, _ := json.MarshalIndent(v, "", "  ")
	return map[string]any{"content": []map[string]any{{"type": "text", "text": string(b)}}}
}

const mcpVersion = "2025-11-25"

func supportedMCPVersion(v string) bool {
	switch v {
	case mcpVersion, "2025-06-18", "2025-03-26", "2024-11-05":
		return true
	}
	return false
}

var errUnknownMCPTool = errors.New("unknown tool")

func mcpKinds() []string {
	kinds := make([]string, 0, len(config.ProtocolLabels))
	for kind := range config.ProtocolLabels {
		if kind != config.ProtoVMessWS && kind != config.ProtoCloudflared && kind != config.ProtoTailscale {
			kinds = append(kinds, string(kind))
		}
	}
	slices.Sort(kinds)
	return kinds
}

// POST /mcp: JSON-RPC 2.0 MCP server authenticated with Bearer token (off by default).
func (s *Server) handleMCP(w http.ResponseWriter, r *http.Request) {
	st, err := config.LoadState(s.paths)
	if err != nil || !st.Settings.MCPEnabled || st.Settings.MCPToken == "" {
		http.NotFound(w, r)
		return
	}
	if origins := r.Header.Values("Origin"); len(origins) != 0 && (len(origins) != 1 || !strings.EqualFold(origins[0], "https://"+r.Host)) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || !config.ConstantTimeEqual(strings.TrimSpace(token), st.Settings.MCPToken) {
		w.Header().Set("WWW-Authenticate", "Bearer")
		s.writeJSON(w, r, http.StatusUnauthorized, mcpError(nil, -32001, "unauthorized"))
		return
	}

	if v := r.Header.Get("MCP-Protocol-Version"); v != "" && !supportedMCPVersion(v) {
		s.writeJSON(w, r, http.StatusBadRequest, mcpError(nil, -32600, "unsupported protocol version"))
		return
	}
	var req rpcRequest
	if status, _ := s.decodeJSONBody(r, &req); status != 0 {
		s.writeJSON(w, r, status, mcpError(nil, -32700, "invalid JSON"))
		return
	}
	if req.JSONRPC != "2.0" || req.Method == "" || (len(req.ID) > 0 && req.ID[0] != '"' && !isRPCInteger(req.ID)) {
		s.writeJSON(w, r, http.StatusBadRequest, mcpError(nil, -32600, "invalid request"))
		return
	}
	// Never execute a mutation without an ID, even when sent as a notification.
	if len(req.ID) == 0 {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	switch req.Method {
	case "ping":
		s.writeJSON(w, r, http.StatusOK, mcpResult(req.ID, struct{}{}))
	case "initialize":
		var init struct {
			Version string `json:"protocolVersion"`
		}
		if len(req.Params) > 0 && json.Unmarshal(req.Params, &init) != nil {
			s.writeJSON(w, r, http.StatusOK, mcpError(req.ID, -32602, "invalid params"))
			return
		}
		if !supportedMCPVersion(init.Version) {
			init.Version = mcpVersion
		}
		s.writeJSON(w, r, http.StatusOK, mcpResult(req.ID, map[string]any{
			"protocolVersion": init.Version,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "SingGate", "version": version.Running},
		}))
	case "tools/list":
		s.writeJSON(w, r, http.StatusOK, mcpResult(req.ID, map[string]any{
			"tools": []map[string]any{
				{"name": "get_status", "description": "Get SingGate panel and singbox core status, traffic, and pending draft count.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
				{"name": "list_nodes", "description": "List inbound proxy nodes with protocol, port, and listening status.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
				{"name": "list_cluster", "description": "List locally known cluster members and their last observed status.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
				{"name": "get_certificate", "description": "Check HTTPS certificate validity, expiry and validation port.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
				{"name": "list_pending", "description": "Inspect all pending changes before applying or discarding them.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
				{"name": "get_subscription", "description": "Get live singbox and Clash subscription URLs. Treat both as secrets.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
				{"name": "add_node", "description": "Stage a new inbound node in the draft.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"kind": map[string]any{"type": "string", "enum": mcpKinds()}, "name": map[string]any{"type": "string"}, "port": map[string]any{"type": []string{"integer", "string"}, "minimum": 1, "maximum": 65535, "pattern": "^[0-9]{1,5}$"}}, "required": []string{"kind"}}},
				{"name": "delete_node", "description": "Stage deletion of an inbound node by name or id.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"name": map[string]any{"type": "string"}}, "required": []string{"name"}}},
				{"name": "apply_config", "description": "Validate and apply pending drafts to singbox.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
				{"name": "discard_draft", "description": "Discard all pending draft changes.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
			},
		}))
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if json.Unmarshal(req.Params, &p) != nil || p.Name == "" {
			s.writeJSON(w, r, http.StatusOK, mcpError(req.ID, -32602, "invalid params"))
			return
		}
		res, toolErr := s.callMCPTool(p.Name, p.Arguments)
		if errors.Is(toolErr, errUnknownMCPTool) {
			s.writeJSON(w, r, http.StatusOK, mcpError(req.ID, -32602, "unknown tool"))
			return
		}
		if toolErr != nil {
			message := maskSecrets(toolErr.Error(), st.Settings)
			if code, _, ok := applyErrorInfo(toolErr); ok {
				message = code
			}
			result := mcpToolText(map[string]string{"error": message})
			result["isError"] = true
			s.writeJSON(w, r, http.StatusOK, mcpResult(req.ID, result))
			return
		}
		s.writeJSON(w, r, http.StatusOK, mcpResult(req.ID, mcpToolText(res)))
	default:
		s.writeJSON(w, r, http.StatusOK, mcpError(req.ID, -32601, "method not found"))
	}
}

func isRPCInteger(raw json.RawMessage) bool {
	_, err := strconv.ParseInt(string(raw), 10, 64)
	return err == nil
}

func (s *Server) callMCPTool(name string, rawArgs json.RawMessage) (any, error) {
	if len(rawArgs) == 0 {
		rawArgs = json.RawMessage("{}")
	}
	var args struct {
		Kind string          `json:"kind"`
		Name string          `json:"name"`
		Port json.RawMessage `json:"port"`
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(rawArgs, &fields) != nil || fields == nil || json.Unmarshal(rawArgs, &args) != nil {
		return nil, errors.New("invalid arguments")
	}
	delete(fields, "_meta")
	if name == "add_node" {
		delete(fields, "kind")
		delete(fields, "port")
	}
	if name == "add_node" || name == "delete_node" {
		delete(fields, "name")
	}
	if len(fields) != 0 {
		return nil, errors.New("unexpected argument")
	}
	switch name {
	case "list_cluster":
		view, err := s.clusterStatus()
		if err != nil {
			return nil, err
		}
		return view.Members, nil
	case "get_certificate", "list_pending":
		st, err := config.LoadState(s.paths)
		if err != nil {
			return nil, err
		}
		if name == "list_pending" {
			return config.ComputePending(st), nil
		}
		cert := config.InspectCert(s.paths, st.Settings)
		return map[string]any{
			"mode": st.Settings.CertMode, "present": cert.Present, "valid": cert.Valid,
			"expires": cert.Expires, "hours_left": cert.HoursLeft, "validation_port": cert.ACMEPort,
		}, nil
	case "get_status":
		cs := s.buildClientState("")
		return map[string]any{
			"version":       cs.Version,
			"core_version":  cs.CoreVersion,
			"active":        cs.Status.Active,
			"live_nodes":    cs.Status.LiveTotal,
			"listening":     cs.Status.LiveUp,
			"traffic":       cs.Status.TrafficDisplay,
			"pending_count": cs.PendingCount,
		}, nil

	case "list_nodes":
		cs := s.buildClientState("")
		type row struct {
			ID        string `json:"id"`
			Name      string `json:"name"`
			Kind      string `json:"kind"`
			Port      int    `json:"port"`
			Listening bool   `json:"listening"`
			Pending   bool   `json:"pending"`
			Deleting  bool   `json:"pending_delete"`
		}
		rows := make([]row, 0, len(cs.Inbounds))
		for _, n := range cs.Inbounds {
			rows = append(rows, row{n.ID, n.Name, n.Kind, n.Port, n.Listening, n.PendingReload || n.PendingDelete, n.PendingDelete})
		}
		return rows, nil

	case "get_subscription":
		st, err := config.LoadState(s.paths)
		if err != nil {
			return nil, err
		}
		auth, err := config.LoadPanelAuth(s.paths)
		if err != nil {
			return nil, err
		}
		if auth.SubToken == "" {
			return nil, errors.New("subscription unavailable")
		}
		return map[string]string{
			"sub_url":       config.SubscriptionURL(st.Settings, auth.SubToken),
			"clash_sub_url": config.ClashSubscriptionURL(st.Settings, auth.SubToken),
		}, nil

	case "add_node":
		s.modeMu.RLock()
		defer s.modeMu.RUnlock()
		port := ""
		if len(args.Port) > 0 {
			var number json.Number
			if bytes.Equal(args.Port, []byte("null")) || json.Unmarshal(args.Port, &number) != nil {
				return nil, errors.New("invalid port")
			}
			n, err := number.Int64()
			if err != nil || n < 1 || n > 65535 {
				return nil, errors.New("invalid port")
			}
			port = strconv.FormatInt(n, 10)
		}
		s.stateMu.Lock()
		defer s.stateMu.Unlock()
		st, err := config.LoadState(s.paths)
		if err != nil {
			return nil, err
		}
		if st.CustomActive() || st.CustomDraft != nil || st.ManualConfig {
			return nil, fmt.Errorf("custom mode active")
		}
		inb, err := config.BuildInbound(config.AddInboundInput{Kind: args.Kind, Name: args.Name, Port: port}, st, s.ops.PortIsAvailable)
		if err != nil {
			return nil, err
		}
		st.Inbounds = append(st.Inbounds, inb)
		if err := config.SaveState(s.paths, st); err != nil {
			return nil, err
		}
		return map[string]any{"id": inb.ID, "added": inb.Name, "kind": inb.Kind, "port": inb.Port, "pending": true}, nil

	case "delete_node":
		s.modeMu.RLock()
		defer s.modeMu.RUnlock()
		if strings.TrimSpace(args.Name) == "" {
			return nil, errors.New("node name or id required")
		}
		s.stateMu.Lock()
		defer s.stateMu.Unlock()
		st, err := config.LoadState(s.paths)
		if err != nil {
			return nil, err
		}
		if st.CustomActive() || st.CustomDraft != nil || st.ManualConfig {
			return nil, fmt.Errorf("custom mode active")
		}
		idx := -1
		for i, n := range st.Inbounds {
			if n.Name == args.Name || n.ID == args.Name {
				if idx >= 0 {
					return nil, errors.New("ambiguous node name or id")
				}
				idx = i
			}
		}
		if idx < 0 {
			return nil, fmt.Errorf("node not found")
		}
		clear(s.recentAdds)
		removed := st.Inbounds[idx].Name
		st.Inbounds = append(st.Inbounds[:idx], st.Inbounds[idx+1:]...)
		if err := config.SaveState(s.paths, st); err != nil {
			return nil, err
		}
		return map[string]any{"deleted": removed, "pending": len(config.ComputePending(st)) > 0}, nil

	case "discard_draft":
		s.modeMu.RLock()
		defer s.modeMu.RUnlock()
		s.stateMu.Lock()
		defer s.stateMu.Unlock()
		st, err := config.LoadState(s.paths)
		if err != nil {
			return nil, err
		}
		if st.CustomActive() || st.CustomDraft != nil || st.ManualConfig {
			return nil, fmt.Errorf("custom mode active")
		}
		clear(s.recentAdds)
		st.Inbounds = config.CloneInbounds(st.Live)
		st.Sources = cloneSources(st.LiveSources)
		st.Routing = st.LiveRouting.Clone()
		st.ClientRouting = st.LiveClientRouting.Clone()
		st.PendingSubToken = ""
		if err := config.SaveState(s.paths, st); err != nil {
			return nil, err
		}
		return map[string]any{"discarded": true}, nil

	case "apply_config":
		s.modeMu.RLock()
		err := s.applyManagedDraft(applyMCP)
		s.modeMu.RUnlock()
		if err != nil {
			return nil, err
		}
		return map[string]any{"applied": true, "live_nodes": s.buildClientState("").Status.LiveTotal}, nil

	default:
		return nil, errUnknownMCPTool
	}
}
