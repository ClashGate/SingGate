package panel

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/ClashGate/SingGate/internal/config"
	"github.com/ClashGate/SingGate/internal/rulesets"
)

type ruleTransport func(*http.Request) (*http.Response, error)

func (f ruleTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestExternalRuleDraft(t *testing.T) {
	const endpoint = "/api/routing"
	s, p, post, _ := routingFixture(t, endpoint)
	data, err := rulesets.Read("geoip-cn.srs")
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	s.sourceHTTP = &http.Client{Transport: ruleTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		body := data
		if r.URL.Path != "/Case.srs" {
			body = data[:8]
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(body))}, nil
	})}
	const raw = "https://example.org/Case.srs?version=One"
	const draft = `{"groups":[{"name":"Custom","members":["direct","reject"],"rule_sets":["` + raw + `"]}]}`
	for _, bad := range []string{"http://example.org/a.srs", "https://127.0.0.1/a.srs", "https://user:pass@example.org/a.srs", "https://example.org/a.json"} {
		post(endpoint, strings.ReplaceAll(draft, raw, bad), 400)
	}
	if calls != 0 {
		t.Fatal("invalid URL reached downloader")
	}
	post(endpoint, draft, 200)
	post(endpoint, draft, 200)
	if calls != 1 {
		t.Fatal("local rule set was not reused")
	}
	path, _ := config.ExternalRulePath(p.Root, raw)
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, data) {
		t.Fatal("missing local copy")
	}
	post(endpoint, strings.ReplaceAll(draft, "Case.srs", "bad.srs"), 400)
	st, err := config.LoadState(p)
	if err != nil || len(st.Routing.Groups) != 1 || st.Routing.Groups[0].RuleSets[0] != raw || len(st.LiveRouting.Groups) != 0 {
		t.Fatal("failed download changed draft or live state")
	}
	post("/api/apply", "{}", 200)
	cfg, err := os.ReadFile(p.ConfigJSON)
	if err != nil || !bytes.Contains(cfg, []byte(path)) || bytes.Contains(cfg, []byte(raw)) || !bytes.Contains(cfg, []byte(`"format": "binary"`)) {
		t.Fatalf("expected only a local binary set: %v", err)
	}
}

func TestCustomEditorExternalRuleAtomicity(t *testing.T) {
	s, p, _, _ := customFixture(t)
	if _, err := s.setCustomMode(true); err != nil {
		t.Fatal(err)
	}
	data, err := rulesets.Read("geoip-cn.srs")
	if err != nil {
		t.Fatal(err)
	}
	s.sourceHTTP = &http.Client{Transport: ruleTransport(func(r *http.Request) (*http.Response, error) {
		body := data
		if r.URL.Path == "/bad.srs" {
			body = data[:8]
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(body))}, nil
	})}
	v, err := s.readCustom()
	if err != nil {
		t.Fatal(err)
	}
	draft := strings.Replace(v.Document, `"matches": [`, `"rule_sets":["https://example.org/good.srs"],"matches":[`, 1)
	draft = strings.Replace(draft, "192.0.2.17", "192.0.2.19", 1)
	if err = s.saveCustom(t.Context(), v.Revision, []byte(strings.Replace(draft, "good.srs", "bad.srs", 1))); err == nil {
		t.Fatal("invalid SRS accepted")
	}
	same, err := s.readCustom()
	if err != nil || same != v {
		t.Fatal("failed download changed the draft")
	}
	if err = s.saveCustom(t.Context(), v.Revision, []byte(draft)); err != nil {
		t.Fatal(err)
	}
	st, err := config.LoadState(p)
	path, _ := config.ExternalRulePath(p.Root, "https://example.org/good.srs")
	got, e := os.ReadFile(path)
	if err != nil || e != nil || !bytes.Equal(got, data) || len(st.Routing.Groups[0].RuleSets) != 1 || st.Sources[0].Nodes[0].Server != "192.0.2.19" {
		t.Fatal("missing cached rules or outbound draft")
	}
}
