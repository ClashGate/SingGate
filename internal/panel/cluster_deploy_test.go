package panel

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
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

func TestDeploymentResult(t *testing.T) {
	const password = "ab_CD-0123456789"
	for _, output := range []string{
		"SG_PANEL_RESULT https://node.example.org:23456 " + password + "\n",
		"管理面板： \x1b[1;36mhttps://node.example.org:23456\x1b[0m\n用户名： admin\n密码： " + password + "（仅显示一次）\n订阅链接： secret",
		"Panel URL: https://node.example.org:23456\r\nUsername: admin\r\nPassword: " + password + " (shown once)\r\nSubscription: secret",
	} {
		origin, pwd, log := deploymentResult("ready\n" + output)
		if origin != "https://node.example.org:23456" || pwd != password || log != "ready\n" {
			t.Fatal("invalid deployment summary or unsanitized log")
		}
	}
	origin, pwd, log := deploymentResult("SG_PANEL_RESULT http://localhost " + password)
	if origin != "" || pwd != "" || strings.Contains(log, password) {
		t.Fatal("accepted invalid panel URL")
	}
}

func TestDeploymentAddsMemberAndProtectsCredentials(t *testing.T) {
	peers := localPeers{}
	setup := func(host string) (*Server, string) {
		s, p, password, _ := setupTestServer(t)
		st, err := config.LoadState(p)
		if err != nil {
			t.Fatal(err)
		}
		st.Settings.Domain, st.Settings.PanelPort = host, 443
		if err := config.SaveState(p, st); err != nil {
			t.Fatal(err)
		}
		s.httpsMode = true
		s.cluster.transport = peers
		peers[host] = s
		return s, password
	}
	a, pw := setup("local.example.org")
	b, remotePW := setup("remote.example.org")
	cookie, csrf := loginTestUser(t, a, pw)
	a.deployTask = deployTaskState{running: true, owner: csrf, startedAt: time.Now()}
	a.completeDeployment("server.example.org", "port", "remote.example.org", "https://remote.example.org", remotePW, "ready")
	for _, srv := range []*Server{a, b} {
		v, err := srv.clusterStatus()
		if err != nil || len(v.Members) != 1 {
			t.Fatalf("missing reciprocal membership: %v", err)
		}
	}
	_, result := getJSON(t, a, cookie, "/api/cluster/deploy-task")
	if result["ok"] != true || result["panel_url"] != "https://remote.example.org" || result["panel_password"] != remotePW {
		t.Fatal("missing deployment result")
	}
	other, _ := loginTestUser(t, a, pw)
	_, result = getJSON(t, a, other, "/api/cluster/deploy-task")
	if result["panel_password"] != "" || result["log"] != "" {
		t.Fatal("deployment secrets visible to a second session")
	}
	a.completeDeployment("server.example.org", "port", "different.example.org", "https://remote.example.org", remotePW, "ready")
	if a.deployTask.errMsg != "deploy_join_failed" || a.deployTask.ok || a.deployTask.password != remotePW {
		t.Fatal("failed join should preserve installation result")
	}
}
