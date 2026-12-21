package config

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompileServerConfigIncludesOfficialDashboardService(t *testing.T) {
	p := NewPaths(t.TempDir())
	settings := Settings{
		CertMode:       CertModeManual,
		Domain:         "vpn.example.com",
		PanelPort:      28443,
		ClashAPIPort:   29090,
		ClashAPISecret: "runtime-api-secret",
		SingBoxAPIPort: 29091,
	}
	raw, err := CompileServerConfig(p, settings, nil)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Services []struct {
			Type       string `json:"type"`
			Tag        string `json:"tag"`
			Listen     string `json:"listen"`
			ListenPort int    `json:"listen_port"`
			Secret     string `json:"secret"`
			Dashboard  struct {
				Enabled bool   `json:"enabled"`
				Path    string `json:"path"`
			} `json:"dashboard"`
		} `json:"services"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Services) != 1 {
		t.Fatalf("services = %+v", doc.Services)
	}
	svc := doc.Services[0]
	if svc.Type != "api" || svc.Tag != "singgate-api" || svc.Listen != "127.0.0.1" ||
		svc.ListenPort != 29091 || svc.Secret != "runtime-api-secret" ||
		!svc.Dashboard.Enabled || svc.Dashboard.Path != filepath.Join(p.Root, "acme", "dashboard") {
		t.Fatalf("unexpected API service: %+v", svc)
	}
	if strings.Contains(string(raw), `"listen": "0.0.0.0"`+"\n      "+`"listen_port": 29091`) {
		t.Fatal("API service must not listen publicly")
	}

	without, err := CompileServerConfig(p, Settings{CertMode: CertModeManual, Domain: "vpn.example.com", PanelPort: 28443}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(without), `"services"`) {
		t.Fatal("incomplete runtime API settings emitted a service")
	}
	client, err := CompileClientSingboxConfig(settings, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(client), `"services"`) {
		t.Fatal("client config must not include server services")
	}
}

func TestEnsureRuntimeAPIAllocatesPersistentLoopbackSettings(t *testing.T) {
	st := State{
		Settings: Settings{
			PanelPort:    28443,
			ClashAPIPort: 29090,
		},
		Inbounds: []Inbound{{Port: 29091}},
		Live:     []Inbound{{Port: 29092}},
	}
	changed, err := EnsureRuntimeAPI(&st, func(int, []string) bool { return true })
	if err != nil || !changed {
		t.Fatalf("EnsureRuntimeAPI = %v, %v", changed, err)
	}
	port := st.Settings.SingBoxAPIPort
	if port < 20000 || port > 39999 || st.Settings.ClashAPISecret == "" {
		t.Fatalf("unexpected runtime API settings: %+v", st.Settings)
	}
	for _, used := range []int{28443, 29090, 29091, 29092} {
		if port == used {
			t.Fatalf("runtime API reused managed port %d", used)
		}
	}
	changed, err = EnsureRuntimeAPI(&st, func(int, []string) bool { return true })
	if err != nil || changed {
		t.Fatalf("second EnsureRuntimeAPI = %v, %v", changed, err)
	}

	st.Settings.SingBoxAPIPort = 30123
	changed, err = EnsureRuntimeAPI(&st, func(int, []string) bool { return true }, 30123)
	if err != nil || !changed || st.Settings.SingBoxAPIPort == 30123 {
		t.Fatalf("cluster reserved port was not avoided: changed=%v port=%d err=%v", changed, st.Settings.SingBoxAPIPort, err)
	}
	if _, err = EnsureRuntimeAPI(&State{}, func(int, []string) bool { return false }); err == nil {
		t.Fatal("expected exhaustion error")
	}
}

func TestUsedPortsIncludesDraftLiveAndRuntimeAPIs(t *testing.T) {
	st := State{
		Settings: Settings{PanelPort: 28443, ClashAPIPort: 29090, SingBoxAPIPort: 29091},
		Inbounds: []Inbound{{Port: 29092}},
		Live:     []Inbound{{Port: 29093}},
	}
	used := UsedPorts(st)
	for _, port := range []int{80, 443, 28443, 29090, 29091, 29092, 29093} {
		if !used[port] {
			t.Fatalf("port %d not reserved", port)
		}
	}
}
