package panel

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strings"

	"github.com/ClashGate/SingGate/internal/config"
)

// Compare only compiler-owned relays. Custom routes, selector preferences and
// drafts must not cause a reload on each check.
func meshEntries(raw []byte) ([]map[string]any, error) {
	var doc struct {
		Inbounds  []map[string]any
		Outbounds []map[string]any
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	var entries []map[string]any
	for _, in := range doc.Inbounds {
		if in["tag"] == "cluster-in" && in["type"] == "anytls" {
			entries = append(entries, in)
		}
	}
	for _, out := range doc.Outbounds {
		tag, _ := out["tag"].(string)
		if out["type"] == "anytls" && strings.HasSuffix(tag, "|Cluster") {
			entries = append(entries, out)
		}
	}
	return entries, nil
}

// Caller holds the same state, update and peer locks as a join or removal.
func (s *Server) reconcileMeshLocked(st config.State, store peerStore) error {
	keep := make(map[string]bool, len(store.Members))
	for _, m := range store.Members {
		keep[m.Origin] = true
	}
	before := len(st.ImportedNodes)
	st.ImportedNodes = slices.DeleteFunc(st.ImportedNodes, func(n config.ImportedNode) bool { return n.Origin != "" && !keep[n.Origin] })
	cc := store.compileOptions()
	cc.Imported = st.ImportedNodes
	st.LiveRouting = config.SanitizeRouting(st.LiveRouting, config.ServerTargetsForCluster(st.LiveSources, cc))
	expected, err := config.CompileRoutedServer(s.paths, st.Settings, st.Live, st.LiveSources, st.LiveRouting, cc)
	if err != nil {
		return err
	}
	var live []byte
	if st.CustomActive() {
		live = st.DefaultConfig
	} else {
		live, err = os.ReadFile(s.paths.ConfigJSON)
		if err != nil {
			return err
		}
	}
	got, err := meshEntries(live)
	if err != nil {
		return err
	}
	want, err := meshEntries(expected)
	if err != nil {
		return err
	}
	if before == len(st.ImportedNodes) && reflect.DeepEqual(got, want) {
		return nil
	}
	st.Routing = config.SanitizeRouting(st.Routing, config.ServerTargetsForCluster(st.Sources, cc))
	if err := s.reloadClusterLocked(st, cc, true); err != nil {
		return err
	}
	s.pruneInventoryCache(keep)
	s.refreshClientCopies(st)
	return nil
}
