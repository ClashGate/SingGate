package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/ClashGate/SingGate/internal/config"
)

// Quality gate mirroring ClashGate's check_shell_i18n.py:
// every Chinese string passed to pr.t / pr.printf / pr.prompt must have an English translation in cliEN.
func TestCLII18nParity(t *testing.T) {
	re := regexp.MustCompile(`(?:pr|newPr)\.(?:t|printf|prompt)\("((?:[^"\\]|\\.)*)"`)
	files := []string{"cli.go", "ops.go"}
	used := map[string]bool{}

	for _, name := range files {
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		for _, m := range re.FindAllStringSubmatch(string(raw), -1) {
			key := strings.ReplaceAll(m[1], `\n`, "\n")
			used[key] = true
			if key == "[1/2]: " {
				continue
			}
			en, ok := cliEN[key]
			if !ok || strings.TrimSpace(en) == "" {
				t.Errorf("%s: missing English translation in cliEN for %q", name, key)
			}
		}
	}

	for key := range cliEN {
		if !used[key] {
			t.Errorf("unused key in cliEN: %q", key)
		}
	}
}

func TestInstallInitCreatesSingleHysteria2Node(t *testing.T) {
	sbBin := os.Getenv("SINGBOX_BIN")
	if sbBin == "" {
		t.Skip("SINGBOX_BIN not set")
	}
	dir := t.TempDir()
	t.Setenv("SINGGATE_ROOT", dir)
	t.Setenv("SINGBOX_BIN", sbBin)

	paths := config.NewPaths(dir)
	secretsOut := filepath.Join(dir, "summary.json")
	err := cmdInstallInit(paths, []string{
		"--cert-mode", "ip",
		"--domain", "203.0.113.10",
		"--server-ip", "203.0.113.10",
		"--tls", "staging",
		"--lang", "zh",
		"--out-secrets", secretsOut,
	})
	if err != nil {
		t.Fatalf("cmdInstallInit failed: %v", err)
	}

	st, err := config.LoadState(paths)
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if len(st.LiveRouting.Groups) == 0 || !reflect.DeepEqual(st.Routing, st.LiveRouting) || !reflect.DeepEqual(st.Routing, config.DefaultServerRouting("zh")) {
		t.Fatal("install must activate the same server routing template as the editor")
	}
	if len(st.Inbounds) != 1 || len(st.Live) != 1 {
		t.Fatalf("expected exactly 1 default node, got draft=%d live=%d", len(st.Inbounds), len(st.Live))
	}
	if st.Settings.SingBoxAPIPort <= 0 || st.Settings.SingBoxAPIPort == st.Settings.PanelPort || st.Settings.SingBoxAPIPort == st.Settings.ClashAPIPort {
		t.Fatalf("invalid runtime API port: %+v", st.Settings)
	}
	if st.Live[0].Kind != config.ProtoHysteria2 {
		t.Fatalf("expected default node to be Hysteria2, got %s", st.Live[0].Kind)
	}
	if st.Live[0].Obfs != "" {
		t.Fatal("default Hysteria2 must not enable obfs")
	}

	rawSum, err := os.ReadFile(secretsOut)
	if err != nil {
		t.Fatalf("read summary: %v", err)
	}
	var sum map[string]any
	if err := json.Unmarshal(rawSum, &sum); err != nil {
		t.Fatalf("parse summary: %v", err)
	}
	if sum["username"] != "admin" || sum["password"] == "" || sum["sub_url"] == "" {
		t.Fatalf("unexpected summary fields: %+v", sum)
	}
}
