package panel

import (
	"net/http"
	"testing"
)

func TestRunningDeploymentRejectsSecondHost(t *testing.T) {
	srv, _, pw, _ := setupTestServer(t)
	cookie, csrf := loginTestUser(t, srv, pw)
	srv.deployTask = deployTaskState{running: true, host: "first.example"}
	code, result := postJSON(t, srv, cookie, csrf, "/api/cluster/deploy", map[string]any{
		"host": "second.example", "auth_mode": "key", "private_key": "placeholder", "cert_mode": "ip",
	})
	if code != http.StatusConflict || result["ok"] != false || result["running"] != true {
		t.Fatalf("unexpected response %d %v", code, result)
	}
	code, task := getJSON(t, srv, cookie, "/api/cluster/deploy-task")
	if code != http.StatusOK || task["host"] != "first.example" || task["running"] != true {
		t.Fatalf("running task changed: %d %v", code, task)
	}
}
