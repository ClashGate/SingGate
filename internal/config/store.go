package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
)

// AtomicWrite writes data to a temporary file in the same directory and renames it atomically.
func AtomicWrite(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	preserveCoreGroup(tmpName, path, perm)
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// CloneInbounds returns a deep copy of an Inbound slice.
func CloneInbounds(src []Inbound) []Inbound {
	if len(src) == 0 {
		return []Inbound{}
	}
	out := make([]Inbound, len(src))
	for i, inb := range src {
		cp := inb
		if len(inb.PaddingScheme) > 0 {
			cp.PaddingScheme = append([]string(nil), inb.PaddingScheme...)
		}
		if inb.ClashCompatible != nil {
			v := *inb.ClashCompatible
			cp.ClashCompatible = &v
		}
		out[i] = cp
	}
	return out
}

// CloneState returns a deep copy of State.
func CloneState(s State) State {
	s.DefaultConfig = append([]byte(nil), s.DefaultConfig...)
	s.Inbounds = CloneInbounds(s.Inbounds)
	s.Live = CloneInbounds(s.Live)
	NormalizeClientRouting(&s)
	s.Routing = s.Routing.Clone()
	s.LiveRouting = s.LiveRouting.Clone()
	s.Sources = cloneSources(s.Sources)
	s.LiveSources = cloneSources(s.LiveSources)
	if len(s.Settings.Tailscale.AdvertiseRoutes) > 0 {
		s.Settings.Tailscale.AdvertiseRoutes = append([]string(nil), s.Settings.Tailscale.AdvertiseRoutes...)
	}
	return s
}

// LoadState reads state.json from disk.
func LoadState(p Paths) (State, error) {
	var st State
	data, err := os.ReadFile(p.StateJSON)
	if err != nil {
		return st, err
	}
	if err := json.Unmarshal(data, &st); err != nil {
		return st, fmt.Errorf("parse state.json: %w", err)
	}
	if st.Inbounds == nil {
		st.Inbounds = []Inbound{}
	}
	if st.Live == nil {
		st.Live = []Inbound{}
	}
	if st.SchemaVersion == 0 {
		st.SchemaVersion = 1
	}
	NormalizeClientRouting(&st)
	// Older builds kept a second template in default_config and could write it
	// back over config.json. Keep the file that is already on disk, drop the
	// snapshot, and leave editing open so the panel does not treat the file as
	// its own again until the user leaves and applies.
	if len(st.DefaultConfig) > 0 {
		st.DefaultConfig = nil
		st.Settings.CustomServerEnabled = true
		st.ManualConfig = true
		if err := SaveState(p, st); err != nil {
			return State{}, err
		}
	}
	return st, nil
}

// SaveState writes state.json atomically with 0600 permissions.
// A leftover default_config snapshot is the old custom-mode marker. Drop it
// here, as LoadState does, and leave direct editing open so a later apply
// refuses to replace config.json.
func SaveState(p Paths, st State) error {
	if len(st.DefaultConfig) > 0 {
		st.Settings.CustomServerEnabled = true
		st.ManualConfig = true
	}
	st.DefaultConfig = nil
	if st.SchemaVersion == 0 {
		st.SchemaVersion = 1
	}
	if st.Inbounds == nil {
		st.Inbounds = []Inbound{}
	}
	if st.Live == nil {
		st.Live = []Inbound{}
	}
	NormalizeClientRouting(&st)
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return AtomicWrite(p.StateJSON, raw, 0o600)
}

// LoadPanelAuth reads panel.json from disk.
func LoadPanelAuth(p Paths) (PanelAuth, error) {
	var auth PanelAuth
	data, err := os.ReadFile(p.PanelJSON)
	if err != nil {
		return auth, err
	}
	if err := json.Unmarshal(data, &auth); err != nil {
		return auth, fmt.Errorf("parse panel.json: %w", err)
	}
	return auth, nil
}

// SavePanelAuth writes panel.json atomically with 0600 permissions.
func SavePanelAuth(p Paths, auth PanelAuth) error {
	raw, err := json.MarshalIndent(auth, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return AtomicWrite(p.PanelJSON, raw, 0o600)
}

// LoadTraffic reads traffic.json or returns an initialized empty store if missing.
func LoadTraffic(p Paths) TrafficStore {
	ts := TrafficStore{ByNode: map[string]NodeTraffic{}}
	data, err := os.ReadFile(p.TrafficJSON)
	if err != nil {
		return ts
	}
	_ = json.Unmarshal(data, &ts)
	if ts.ByNode == nil {
		ts.ByNode = map[string]NodeTraffic{}
	}
	return ts
}

// SaveTraffic writes traffic.json atomically with 0600 permissions.
func SaveTraffic(p Paths, ts TrafficStore) error {
	if ts.ByNode == nil {
		ts.ByNode = map[string]NodeTraffic{}
	}
	raw, err := json.MarshalIndent(ts, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return AtomicWrite(p.TrafficJSON, raw, 0o600)
}

// InboundEqual returns true when two Inbound entries are identical (including credentials).
func InboundEqual(a, b Inbound) bool {
	return a.ID == b.ID &&
		a.Kind == b.Kind &&
		a.Name == b.Name &&
		a.Port == b.Port &&
		a.Password == b.Password &&
		a.Username == b.Username &&
		a.UUID == b.UUID &&
		a.PSK == b.PSK &&
		a.SNI == b.SNI &&
		a.InnerPassword == b.InnerPassword &&
		a.WSHost == b.WSHost &&
		a.WSPath == b.WSPath &&
		a.CongestionControl == b.CongestionControl &&
		a.Obfs == b.Obfs &&
		a.ObfsPassword == b.ObfsPassword &&
		a.BBRProfile == b.BBRProfile &&
		a.Masquerade == b.Masquerade &&
		a.ClientFingerprint == b.ClientFingerprint &&
		a.PrivateKey == b.PrivateKey &&
		a.PublicKey == b.PublicKey &&
		a.ClientPrivateKey == b.ClientPrivateKey &&
		a.ClientPublicKey == b.ClientPublicKey &&
		a.TLSCertPEM == b.TLSCertPEM &&
		a.TLSKeyPEM == b.TLSKeyPEM &&
		a.Network == b.Network &&
		a.TunnelToken == b.TunnelToken &&
		a.TunnelProtocol == b.TunnelProtocol &&
		a.PostQuantum == b.PostQuantum &&
		a.TSAuthMode == b.TSAuthMode &&
		a.TSAuthKey == b.TSAuthKey &&
		a.SubnetIdx == b.SubnetIdx &&
		reflect.DeepEqual(a.PaddingScheme, b.PaddingScheme)
}

// ComputePending compares draft inbounds and sources to their live snapshots by ID, plus pending subscription token rotation.
func ComputePending(st State) []PendingItem {
	liveByID := make(map[string]Inbound, len(st.Live))
	for _, n := range st.Live {
		liveByID[n.ID] = n
	}
	draftByID := make(map[string]Inbound, len(st.Inbounds))
	items := make([]PendingItem, 0)

	for _, n := range st.Inbounds {
		draftByID[n.ID] = n
		old, exists := liveByID[n.ID]
		if !exists {
			items = append(items, PendingItem{
				Op:   "add",
				Kind: string(n.Kind),
				Name: n.Name,
				Port: n.Port,
			})
			continue
		}
		if !InboundEqual(old, n) {
			op := "edit"
			if old.Password != n.Password || old.UUID != n.UUID || old.PSK != n.PSK || old.InnerPassword != n.InnerPassword || old.Username != n.Username || old.ClientPrivateKey != n.ClientPrivateKey || old.TunnelToken != n.TunnelToken {
				op = "reset-password"
			}
			items = append(items, PendingItem{
				Op:   op,
				Kind: string(n.Kind),
				Name: n.Name,
				Port: n.Port,
			})
		}
	}

	for _, old := range st.Live {
		if _, exists := draftByID[old.ID]; !exists {
			items = append(items, PendingItem{
				Op:   "delete",
				Kind: string(old.Kind),
				Name: old.Name,
				Port: old.Port,
			})
		}
	}

	liveSources := make(map[string]Source, len(st.LiveSources))
	for _, src := range st.LiveSources {
		liveSources[src.ID] = src
	}
	for _, src := range st.Sources {
		old, ok := liveSources[src.ID]
		delete(liveSources, src.ID)
		if !ok {
			items = append(items, PendingItem{Op: "add", Kind: "outbound", Name: src.Name})
		} else if !reflect.DeepEqual(src, old) {
			items = append(items, PendingItem{Op: "refresh", Kind: "outbound", Name: src.Name})
		}
	}
	for _, src := range st.LiveSources {
		if _, ok := liveSources[src.ID]; ok {
			items = append(items, PendingItem{Op: "delete", Kind: "outbound", Name: src.Name})
		}
	}
	if !reflect.DeepEqual(st.Routing, st.LiveRouting) {
		items = append(items, PendingItem{Op: "routing", Kind: "routing", Name: "server"})
	}
	if st.PendingSubToken != "" {
		items = append(items, PendingItem{
			Op:   "reset-sub",
			Kind: "sub",
			Name: "sub",
		})
	}
	return items
}

// PendingInboundIDs returns the set of draft inbound IDs that are added or modified relative to Live.
func PendingInboundIDs(st State) map[string]bool {
	liveByID := make(map[string]Inbound, len(st.Live))
	for _, n := range st.Live {
		liveByID[n.ID] = n
	}
	out := make(map[string]bool)
	for _, n := range st.Inbounds {
		old, exists := liveByID[n.ID]
		if !exists || !InboundEqual(old, n) {
			out[n.ID] = true
		}
	}
	return out
}

// PendingDeletedInbounds returns Live nodes that have been removed from the draft but are still served.
func PendingDeletedInbounds(st State) []Inbound {
	draftByID := make(map[string]bool, len(st.Inbounds))
	for _, n := range st.Inbounds {
		draftByID[n.ID] = true
	}
	var out []Inbound
	for _, old := range st.Live {
		if !draftByID[old.ID] {
			out = append(out, old)
		}
	}
	return out
}

// IsInstalled reports whether state.json and panel.json both exist.
func IsInstalled(p Paths) bool {
	if _, err := os.Stat(p.StateJSON); errors.Is(err, os.ErrNotExist) {
		return false
	}
	if _, err := os.Stat(p.PanelJSON); errors.Is(err, os.ErrNotExist) {
		return false
	}
	return true
}

func cloneSources(src []Source) []Source {
	if len(src) == 0 {
		return nil
	}
	b, _ := json.Marshal(src)
	var dst []Source
	_ = json.Unmarshal(b, &dst)
	return dst
}
