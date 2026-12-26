package panel

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ClashGate/SingGate/internal/config"
)

func TestMCPTransportAndDraftValidation(t *testing.T) {
	s, p, _, _ := setupTestServer(t)
	st, err := config.LoadState(p)
	if err != nil {
		t.Fatal(err)
	}
	st.Settings.MCPEnabled, st.Settings.MCPToken = true, "test-only-token"
	if err := config.SaveState(p, st); err != nil {
		t.Fatal(err)
	}
	run := func(body, origin string, want int) string {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, "https://panel.example.org/mcp", strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+st.Settings.MCPToken)
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("HTTP %d, want %d", w.Code, want)
		}
		return w.Body.String()
	}
	const ping = `{"jsonrpc":"2.0","id":9007199254740993,"method":"ping"}`
	run(ping, "https://wrong.example.org", 403)
	if !strings.Contains(run(ping, "https://panel.example.org", 200), "9007199254740993") {
		t.Fatal("lost request id precision")
	}
	if !strings.Contains(run(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`, "", 200), "2025-06-18") {
		t.Fatal("failed protocol negotiation")
	}
	run(`{"jsonrpc":"2.0","method":"tools/call","params":{"name":"delete_node","arguments":{"name":"Hy2"}}}`, "", 202)
	for _, args := range []string{`{"kind":"anytls","port":false}`, `{"kind":"anytls","port":0}`, `{"kind":"anytls","prot":28300}`} {
		body := `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"add_node","arguments":` + args + `}}`
		if !strings.Contains(run(body, "", 200), `"isError":true`) {
			t.Fatal("invalid input did not report a tool error")
		}
	}
	cur, err := config.LoadState(p)
	if err != nil || len(cur.Inbounds) != 1 || cur.Inbounds[0].ID != st.Inbounds[0].ID {
		t.Fatal("invalid request or notification mutated the draft")
	}
	for _, tool := range []string{"list_cluster", "get_certificate", "get_subscription", "list_pending"} {
		result, err := s.callMCPTool(tool, nil)
		data, _ := json.Marshal(result)
		if err != nil || strings.Contains(string(data), st.Settings.MCPToken) {
			t.Fatalf("unexpected %s response: %v", tool, err)
		}
	}
	for _, port := range []string{"28300", `"28301"`} {
		res, err := s.callMCPTool("add_node", json.RawMessage(`{"kind":"anytls","port":`+port+`}`))
		if err != nil || res.(map[string]any)["id"] == "" {
			t.Fatalf("failed to stage port %s: %v", port, err)
		}
	}
	cur, err = config.LoadState(p)
	if err != nil || len(cur.Live) != 1 || len(cur.Inbounds) != 3 || cur.Inbounds[1].Port != 28300 || cur.Inbounds[2].Port != 28301 {
		t.Fatal("MCP port handling or draft isolation failed")
	}
}
