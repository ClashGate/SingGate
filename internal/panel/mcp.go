package panel

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/ClashGate/SingGate/internal/config"
	"github.com/ClashGate/SingGate/internal/version"
)

// POST /api/mcp/reset-token: rotate the MCP Bearer token for signed-in admins.
func (s *Server) handleMCPResetToken(w http.ResponseWriter, r *http.Request, _ string, sess config.Session) {
	s.stateMu.Lock()
	st, err := config.LoadState(s.paths)
	if err != nil {
		s.stateMu.Unlock()
		s.respondMutation(w, r, false, CodeInternalError, nil, err.Error(), sess.CSRF)
		return
	}
	st.Settings.MCPToken = config.TokenHex(32)
	if err := config.SaveState(s.paths, st); err != nil {
		s.stateMu.Unlock()
		s.respondMutation(w, r, false, CodeInternalError, nil, err.Error(), sess.CSRF)
		return
	}
	s.stateMu.Unlock()
	s.respondMutation(w, r, true, CodeSettingsSaved, nil, "", sess.CSRF)
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"`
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

// POST /mcp: JSON-RPC 2.0 MCP server authenticated with Bearer token (off by default).
func (s *Server) handleMCP(w http.ResponseWriter, r *http.Request) {
	st, err := config.LoadState(s.paths)
	if err != nil || !st.Settings.MCPEnabled || st.Settings.MCPToken == "" {
		http.NotFound(w, r)
		return
	}
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || !config.ConstantTimeEqual(token, st.Settings.MCPToken) {
		s.writeJSON(w, r, http.StatusUnauthorized, mcpError(nil, -32001, "unauthorized"))
		return
	}

	var req rpcRequest
	if status, _ := s.decodeJSONBody(r, &req); status != 0 || req.Method == "" {
		s.writeJSON(w, r, http.StatusBadRequest, mcpError(nil, -32700, "invalid request"))
		return
	}

	switch req.Method {
	case "initialize":
		s.writeJSON(w, r, http.StatusOK, mcpResult(req.ID, map[string]any{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "SingGate", "version": version.Version},
		}))
	case "notifications/initialized":
		w.WriteHeader(http.StatusAccepted)
	case "tools/list":
		s.writeJSON(w, r, http.StatusOK, mcpResult(req.ID, map[string]any{
			"tools": []map[string]any{
				{"name": "get_status", "description": "Get SingGate panel and sing-box core status, traffic, and pending draft count.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
				{"name": "list_nodes", "description": "List inbound proxy nodes with protocol, port, and listening status.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
				{"name": "get_subscription", "description": "Get the current live singbox.json subscription URL.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
				{"name": "add_node", "description": "Stage a new inbound node in the draft.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"kind": map[string]any{"type": "string"}, "name": map[string]any{"type": "string"}, "port": map[string]any{"type": "string"}}, "required": []string{"kind"}}},
				{"name": "delete_node", "description": "Stage deletion of an inbound node by name or id.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"name": map[string]any{"type": "string"}}, "required": []string{"name"}}},
				{"name": "apply_config", "description": "Validate and apply pending drafts to sing-box.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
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
		if toolErr != nil {
			s.writeJSON(w, r, http.StatusOK, mcpError(req.ID, -32000, toolErr.Error()))
			return
		}
		s.writeJSON(w, r, http.StatusOK, mcpResult(req.ID, mcpToolText(res)))
	default:
		s.writeJSON(w, r, http.StatusOK, mcpError(req.ID, -32601, "method not found"))
	}
}

func (s *Server) callMCPTool(name string, rawArgs json.RawMessage) (any, error) {
	switch name {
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
		}
		rows := make([]row, 0, len(cs.Inbounds))
		for _, n := range cs.Inbounds {
			rows = append(rows, row{n.ID, n.Name, n.Kind, n.Port, n.Listening, n.PendingReload || n.PendingDelete})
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
		return map[string]string{"sub_url": config.SubscriptionURL(st.Settings, auth.SubToken)}, nil

	case "add_node":
		var args struct {
			Kind string `json:"kind"`
			Name string `json:"name"`
			Port string `json:"port"`
		}
		_ = json.Unmarshal(rawArgs, &args)
		s.stateMu.Lock()
		defer s.stateMu.Unlock()
		st, err := config.LoadState(s.paths)
		if err != nil {
			return nil, err
		}
		if st.CustomActive() {
			return nil, fmt.Errorf("custom mode active")
		}
		inb, err := config.BuildInbound(config.AddInboundInput{Kind: args.Kind, Name: args.Name, Port: args.Port}, st, s.ops.PortIsAvailable)
		if err != nil {
			return nil, err
		}
		st.Inbounds = append(st.Inbounds, inb)
		if err := config.SaveState(s.paths, st); err != nil {
			return nil, err
		}
		return map[string]any{"added": inb.Name, "kind": inb.Kind, "port": inb.Port, "pending": true}, nil

	case "delete_node":
		var args struct {
			Name string `json:"name"`
		}
		_ = json.Unmarshal(rawArgs, &args)
		s.stateMu.Lock()
		defer s.stateMu.Unlock()
		st, err := config.LoadState(s.paths)
		if err != nil {
			return nil, err
		}
		if st.CustomActive() {
			return nil, fmt.Errorf("custom mode active")
		}
		idx := -1
		for i, n := range st.Inbounds {
			if n.Name == args.Name || n.ID == args.Name {
				idx = i
				break
			}
		}
		if idx < 0 {
			return nil, fmt.Errorf("node not found")
		}
		removed := st.Inbounds[idx].Name
		st.Inbounds = append(st.Inbounds[:idx], st.Inbounds[idx+1:]...)
		if err := config.SaveState(s.paths, st); err != nil {
			return nil, err
		}
		return map[string]any{"deleted": removed, "pending": true}, nil

	case "discard_draft":
		s.stateMu.Lock()
		defer s.stateMu.Unlock()
		st, err := config.LoadState(s.paths)
		if err != nil {
			return nil, err
		}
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
		s.stateMu.Lock()
		defer s.stateMu.Unlock()
		st, err := config.LoadState(s.paths)
		if err != nil {
			return nil, err
		}
		if st.CustomActive() {
			return nil, fmt.Errorf("custom mode active")
		}
		cc := s.clusterCompileOptions()
		newCfg, err := config.CompileRoutedServer(s.paths, st.Settings, st.Inbounds, st.Sources, st.Routing, cc)
		if err != nil {
			return nil, err
		}
		tmpPath := s.paths.ConfigJSON + ".new"
		if err := config.AtomicWrite(tmpPath, newCfg, 0o640); err != nil {
			return nil, err
		}
		defer os.Remove(tmpPath)
		if _, err := s.ops.ValidateConfig(s.paths, tmpPath); err != nil {
			return nil, fmt.Errorf("config validation failed")
		}
		oldCfg, _ := os.ReadFile(s.paths.ConfigJSON)
		if err := config.AtomicWrite(s.paths.ConfigJSON, newCfg, 0o640); err != nil {
			return nil, err
		}
		var fwSpecs []string
		var ports []int
		for _, inb := range st.Inbounds {
			fwSpecs = append(fwSpecs, config.FirewallSpecsForInbound(inb)...)
			ports = append(ports, inb.Port)
		}
		s.ops.OpenFirewall(fwSpecs)
		if _, err := s.ops.ReloadCore(s.paths, ports); err != nil {
			if len(oldCfg) > 0 {
				_ = config.AtomicWrite(s.paths.ConfigJSON, oldCfg, 0o640)
				_, _ = s.ops.RestartCore()
			}
			return nil, fmt.Errorf("reload failed")
		}
		st.Live = config.CloneInbounds(st.Inbounds)
		st.LiveSources = cloneSources(st.Sources)
		st.LiveRouting = st.Routing.Clone()
		st.LiveClientRouting = st.ClientRouting.Clone()
		if err := config.SaveState(s.paths, st); err != nil {
			return nil, err
		}
		return map[string]any{"applied": true, "live_nodes": len(st.Live)}, nil

	default:
		return nil, fmt.Errorf("unknown tool")
	}
}
