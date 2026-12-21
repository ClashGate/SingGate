package panel

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/ClashGate/SingGate/internal/config"
)

func customFixture(t *testing.T) (*Server, config.Paths, customView, []byte) {
	t.Helper()
	s, p, _, _ := setupTestServer(t)
	st, e := config.LoadState(p)
	if e != nil {
		t.Fatal(e)
	}
	st.Settings.CertMode = config.CertModeManual
	st.Settings.ClashAPISecret = config.TokenHex(16)
	st.Settings.ClashAPIPort = 19090
	st.Live = nil
	st.Inbounds = nil
	st.LiveSources = []config.Source{{Name: "sample", ID: "one", Nodes: []config.Exit{{Type: "socks", Tag: "sample", Server: "192.0.2.17", Port: 1080, Username: config.TokenHex(4), Password: config.TokenHex(16)}}}}
	st.Sources = st.LiveSources
	if e = config.SaveState(p, st); e != nil {
		t.Fatal(e)
	}
	raw, e := config.CompileRoutedServer(p, st.Settings, st.Live, st.LiveSources, st.LiveRouting)
	if e != nil {
		t.Fatal(e)
	}
	raw = append(raw, '\n')
	if e = config.AtomicWrite(p.ConfigJSON, raw, 0640); e != nil {
		t.Fatal(e)
	}
	v, _, e := s.customView(st)
	if e != nil || strings.Contains(v.Document, st.Settings.ClashAPISecret) || strings.Contains(v.Document, st.Sources[0].Nodes[0].Password) {
		t.Fatal("editor redaction failed")
	}
	return s, p, v, raw
}

func TestCustomTransaction(t *testing.T) {
	s, p, v, original := customFixture(t)
	edit := []byte(strings.Replace(v.Document, `"final": "direct"`, `"final": "sample"`, 1))
	verify := func(want []byte, active bool) customView {
		t.Helper()
		st, e := config.LoadState(p)
		if e != nil || st.CustomActive() != active || len(config.ComputePending(st)) > 0 || st.Routing.Final != "" {
			t.Fatal("mode isolation")
		}
		view, actual, e := s.customView(st)
		if e != nil || !bytes.Equal(actual, want) {
			t.Fatal("file not preserved")
		}
		return view
	}
	validate := s.ops.ValidateConfig
	s.ops.ValidateConfig = func(config.Paths, string) (string, error) { return "", errors.New("failed") }
	if s.switchCustom(v.Revision, false, edit) == nil {
		t.Fatal("failed validation accepted")
	}
	verify(original, false)
	s.ops.ValidateConfig = validate
	if core := os.Getenv("SINGGATE_TEST_CORE"); core != "" {
		s.ops.ValidateConfig = func(paths config.Paths, file string) (string, error) {
			paths.CoreBin = core
			return config.ValidateConfigFile(paths, file)
		}
	}
	if e := s.switchCustom(v.Revision, false, edit); e != nil {
		t.Fatal(e)
	}
	live, e := os.ReadFile(p.ConfigJSON)
	if e != nil || !bytes.Contains(live, []byte(`"final": "sample"`)) {
		t.Fatal("custom not applied")
	}
	active := verify(live, true)
	if s.switchCustom(v.Revision, false, edit) == nil {
		t.Fatal("stale edit accepted")
	}
	reload := s.ops.ReloadCore
	s.ops.ReloadCore = func(config.Paths, []int) (string, error) { return "", errors.New("failed") }
	if s.switchCustom(active.Revision, true, nil) == nil {
		t.Fatal("reload failure accepted")
	}
	verify(live, true)
	s.ops.ReloadCore = reload
	if e := s.switchCustom(active.Revision, true, nil); e != nil {
		t.Fatal(e)
	}
	verify(original, false)
}

func TestCustomRestrictions(t *testing.T) {
	_, _, v, base := customFixture(t)
	for _, test := range [][2]string{
		{`"level": "warn"`, `"level":"debug"`}, {`"level": "warn"`, `"output":"file"`}, {`"level": "warn"`, `"level":"warn","level":"warn"`},
		{`"type": "local"`, `"type":"https"`}, {`"server_port": 1080`, `"server_port":1081`},
		{`"final": "direct"`, `"final":"unknown"`}, {`"final": "direct"`, `"final":"direct","rule_set":[{"type":"remote","tag":"test"}]`},
		{`"inbounds": []`, `"inbounds":[{"type":"tun"}]`}, {"127.0.0.1", "0.0.0.0"},
	} {
		edit := strings.Replace(v.Document, test[0], test[1], 1)
		if edit == v.Document {
			t.Fatalf("fixture missing %s", test[0])
		}
		if _, err := config.CustomCandidate(base, []byte(edit)); err == nil {
			t.Fatalf("accepted change to %s", test[0])
		}
	}
}
