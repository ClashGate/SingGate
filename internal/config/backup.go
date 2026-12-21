package config

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"strconv"

	"github.com/ClashGate/SingGate/internal/version"
)

const (
	MaxArchive   = 512 << 10
	maxPayload   = 1 << 20
	backupFormat = "singgate-1"
)

var ErrBackup = errors.New("incompatible backup")

// These are portable settings only. Never serialize State, Settings, Source,
// Inbound, a raw server document or the private custom-mode baseline.
type NodeSpec struct {
	Name string       `json:"name"`
	Kind ProtocolKind `json:"kind"`
	Port int          `json:"port"`
}
type defaultBackup struct {
	Nodes  []NodeSpec    `json:"nodes"`
	Server Routing       `json:"server"`
	Client ClientRouting `json:"client"`
}
type customBackup struct {
	Log       customLog         `json:"log"`
	Route     customRoute       `json:"route"`
	Preferred map[string]string `json:"preferred"`
}
type Backup struct {
	Format  string         `json:"format"`
	Version string         `json:"version"`
	Managed *defaultBackup `json:"managed,omitempty"`
	Custom  *customBackup  `json:"custom,omitempty"`
}

func ExportBackup(st State, live []byte) ([]byte, error) {
	b := Backup{Format: backupFormat, Version: version.Version}
	if st.CustomActive() {
		doc, e := customObject(live)
		if e != nil {
			return nil, ErrBackup
		}
		c := &customBackup{Preferred: map[string]string{}}
		if !decodeSection(doc["log"], &c.Log) || !decodeSection(doc["route"], &c.Route) {
			return nil, ErrBackup
		}
		exits, _ := doc["outbounds"].([]any)
		for _, out := range exits {
			obj, _ := out.(map[string]any)
			if obj["type"] == "selector" {
				tag, _ := obj["tag"].(string)
				pref, _ := obj["default"].(string)
				c.Preferred[tag] = pref
			}
		}
		b.Custom = c
	} else {
		d := &defaultBackup{Server: st.LiveRouting, Client: st.LiveClientRouting, Nodes: []NodeSpec{}}
		for _, n := range st.Live {
			d.Nodes = append(d.Nodes, NodeSpec{n.Name, n.Kind, n.Port})
		}
		b.Managed = d
	}
	raw, e := json.Marshal(b)
	if e != nil || len(raw) > maxPayload {
		return nil, ErrBackup
	}
	var buf bytes.Buffer
	z := gzip.NewWriter(&buf)
	if _, e = z.Write(raw); e != nil {
		return nil, ErrBackup
	}
	if z.Close() != nil || buf.Len() > MaxArchive {
		return nil, ErrBackup
	}
	return buf.Bytes(), nil
}

// One gzip member, no archive paths, extraction, trailing members or metadata
// interpreted as instructions. Exact schema and release until migrations exist.
func DecodeBackup(data []byte) (Backup, error) {
	var b Backup
	if len(data) > MaxArchive {
		return b, ErrBackup
	}
	src := bytes.NewReader(data)
	z, e := gzip.NewReader(src)
	if e != nil {
		return b, ErrBackup
	}
	defer z.Close()
	z.Multistream(false)
	raw, e := io.ReadAll(io.LimitReader(z, maxPayload+1))
	if e != nil || len(raw) > maxPayload || src.Len() != 0 {
		return b, ErrBackup
	}
	doc, e := customObject(raw)
	if e != nil || !decodeSection(doc, &b) || b.Format != backupFormat || b.Version != version.Version || (b.Custom == nil) == (b.Managed == nil) {
		return Backup{}, ErrBackup
	}
	return b, nil
}

type RestorePlan struct {
	State          State
	Server, Client []byte
	Added          []NodeSpec
}

// Existing nodes and local outbound credentials are never replaced. References
// must resolve locally. New listeners use fresh destination-generated secrets.
func (b Backup) Plan(p Paths, st State, available func(int, []string) bool) (RestorePlan, error) {
	var plan RestorePlan
	if len(ComputePending(st)) != 0 || st.CustomActive() != (b.Custom != nil) {
		return plan, ErrBackup
	}
	if b.Custom != nil {
		doc, e := EditorDocument(st.DefaultConfig)
		if e != nil {
			return plan, ErrBackup
		}
		m, e := customObject(doc)
		if e != nil {
			return plan, ErrBackup
		}
		m["log"] = b.Custom.Log
		m["route"] = b.Custom.Route
		exits, _ := m["outbounds"].([]any)
		count := 0
		for _, out := range exits {
			obj, _ := out.(map[string]any)
			if obj["type"] == "selector" {
				tag, _ := obj["tag"].(string)
				pref, ok := b.Custom.Preferred[tag]
				if !ok {
					return plan, ErrBackup
				}
				obj["default"] = pref
				count++
			}
		}
		if count != len(b.Custom.Preferred) {
			return plan, ErrBackup
		}
		edited, _ := json.Marshal(m)
		plan.Server, e = CustomCandidate(st.DefaultConfig, edited)
		if e != nil {
			return plan, ErrBackup
		}
		plan.State = st
		return plan, nil
	}
	d := b.Managed
	if d == nil || d.Nodes == nil || len(d.Nodes) > 256 || d.Server.Validate(ServerTargets(st.LiveSources)) != nil || d.Client.ValidateClient() != nil {
		return plan, ErrBackup
	}
	next := CloneState(st)
	existing := map[string]Inbound{}
	for _, n := range st.Live {
		existing[n.Name] = n
	}
	seen := map[string]bool{}
	for _, spec := range d.Nodes {
		if seen[spec.Name] || !NodeNameRe.MatchString(spec.Name) || !IsSupportedProtocol(spec.Kind) {
			return plan, ErrBackup
		}
		seen[spec.Name] = true
		if n, ok := existing[spec.Name]; ok {
			if n.Kind != spec.Kind || n.Port != spec.Port {
				return plan, ErrBackup
			}
			continue
		}
		if spec.Port < 1024 || spec.Port > 65535 || len(next.Inbounds) >= 256 {
			return plan, ErrBackup
		}
		n, e := BuildInbound(AddInboundInput{Kind: string(spec.Kind), Name: spec.Name, Port: strconv.Itoa(spec.Port)}, next, available)
		if e != nil {
			return plan, ErrBackup
		}
		next.Inbounds = append(next.Inbounds, n)
		plan.Added = append(plan.Added, spec)
	}
	next.Live = CloneInbounds(next.Inbounds)
	next.Routing = d.Server.Clone()
	next.LiveRouting = d.Server.Clone()
	next.ClientRouting = d.Client.Clone()
	next.LiveClientRouting = d.Client.Clone()
	var e error
	plan.Server, e = CompileRoutedServer(p, next.Settings, next.Live, next.LiveSources, next.LiveRouting)
	if e != nil || len(plan.Server) > MaxCustom {
		return plan, ErrBackup
	}
	plan.Client, e = CompileRoutedClient(next.Settings, next.Live, next.LiveClientRouting)
	if e != nil {
		return plan, ErrBackup
	}
	plan.State = next
	return plan, nil
}
