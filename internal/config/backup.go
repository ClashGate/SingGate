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
var ErrBackupVersion = errors.New("backup version mismatch")
var ErrBackupNode = errors.New("backup node protocol or port conflict")

// These are portable settings only. Never serialize State, Settings, Source,
// Inbound, a raw server document or the private custom-mode baseline.
type NodeSpec struct {
	Name          string       `json:"name"`
	Kind          ProtocolKind `json:"kind"`
	Port          int          `json:"port"`
	RealityTarget string       `json:"reality_target,omitempty"`
}
type defaultBackup struct {
	Fragment string        `json:"fragment,omitempty"`
	Nodes    []NodeSpec    `json:"nodes"`
	Server   Routing       `json:"server"`
	Client   ClientRouting `json:"client"`
}
type CustomSettings struct {
	Log       customLog         `json:"log"`
	Route     customRoute       `json:"route"`
	Preferred map[string]string `json:"preferred"`
}
type Backup struct {
	Format  string          `json:"format"`
	Version string          `json:"version"`
	Managed *defaultBackup  `json:"managed,omitempty"`
	Custom  *CustomSettings `json:"custom,omitempty"`
}

func ExportBackup(st State, _ []byte) ([]byte, error) {
	b := Backup{Format: backupFormat, Version: version.Version}
	if st.ManualConfig {
		return nil, ErrBackup
	}
	d := &defaultBackup{Fragment: st.Settings.LiveFragment, Server: st.LiveRouting, Client: ClientRouting{}, Nodes: []NodeSpec{}}
	for _, n := range st.Live {
		spec := NodeSpec{Name: n.Name, Kind: n.Kind, Port: n.Port}
		if n.Kind == ProtoReality {
			spec.RealityTarget = n.SNI
		}
		d.Nodes = append(d.Nodes, spec)
	}
	b.Managed = d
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
	if e != nil || !decodeSection(doc, &b) || b.Format != backupFormat || b.Version == "" || (b.Custom == nil) == (b.Managed == nil) {
		return Backup{}, ErrBackup
	}
	if b.Version != version.Version {
		return Backup{}, ErrBackupVersion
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
func (b Backup) Plan(p Paths, st State, available func(int, []string) bool, cluster ...ClusterCompile) (RestorePlan, error) {
	var plan RestorePlan
	if len(ComputePending(st)) != 0 || st.ManualConfig || b.Custom != nil {
		return plan, ErrBackup
	}
	d := b.Managed
	var cc ClusterCompile
	if len(cluster) > 0 {
		cc = cluster[0]
	}
	if d == nil || d.Nodes == nil || len(d.Nodes) > 256 || d.Server.Validate(ServerTargetsForCluster(st.LiveSources, cc)) != nil {
		return plan, ErrBackup
	}
	next := CloneState(st)
	existing := map[string]Inbound{}
	for _, n := range st.Live {
		existing[n.Name] = n
	}
	seen := map[string]bool{}
	for _, spec := range d.Nodes {
		if seen[spec.Name] || !NodeNameRe.MatchString(spec.Name) {
			return plan, ErrBackup
		}
		if !IsSupportedProtocol(spec.Kind) || spec.Kind != ProtoReality && spec.RealityTarget != "" {
			return plan, ErrBackupNode
		}
		seen[spec.Name] = true
		if n, ok := existing[spec.Name]; ok {
			if n.Kind != spec.Kind || n.Port != spec.Port {
				return plan, ErrBackupNode
			}
			continue
		}
		if ((spec.Kind == ProtoCloudflared || spec.Kind == ProtoTailscale) && spec.Port != 0) ||
			(spec.Kind != ProtoCloudflared && spec.Kind != ProtoTailscale && (spec.Port < 1 || spec.Port > 65535)) {
			return plan, ErrBackupNode
		}
		if len(next.Inbounds) >= 256 {
			return plan, ErrBackup
		}
		portStr := ""
		if spec.Kind != ProtoCloudflared && spec.Kind != ProtoTailscale {
			portStr = strconv.Itoa(spec.Port)
		}
		n, e := BuildInbound(AddInboundInput{Kind: string(spec.Kind), Name: spec.Name, Port: portStr, SNI: spec.RealityTarget}, next, available)
		if e != nil {
			var ve *ValidationError
			if errors.As(e, &ve) && (ve.Code == "port_in_use" || ve.Code == "invalid_port" || ve.Code == "invalid_protocol") {
				return plan, ErrBackupNode
			}
			return plan, ErrBackup
		}
		next.Inbounds = append(next.Inbounds, n)
		plan.Added = append(plan.Added, spec)
	}
	next.Live = CloneInbounds(next.Inbounds)
	next.Routing = d.Server.Clone()
	next.LiveRouting = d.Server.Clone()
	NormalizeClientRouting(&next)
	var e error
	next.Settings.LiveFragment, e = ParseFragment(d.Fragment, next.LiveSources, next.LiveRouting)
	if e != nil {
		return plan, ErrBackup
	}
	plan.Server, e = CompileRoutedServer(p, next.Settings, next.Live, next.LiveSources, next.LiveRouting, cc)
	if e != nil || len(plan.Server) > MaxCustom {
		return plan, ErrBackup
	}
	plan.Client, e = CompileRoutedClient(next.Settings, next.Live, next.LiveClientRouting, next.ImportedNodes...)
	if e != nil {
		return plan, ErrBackup
	}
	plan.State = next
	return plan, nil
}
