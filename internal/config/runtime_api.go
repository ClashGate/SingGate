package config

// EnsureRuntimeAPI fills the loopback API service settings used by the
// official sing-box dashboard for state files created before the feature.
// extraUsed reserves persistent ports whose listeners may currently be down,
// such as a stored cluster inbound.
func EnsureRuntimeAPI(st *State, available func(int, []string) bool, extraUsed ...int) (bool, error) {
	if st == nil {
		return false, nil
	}
	changed := false
	if st.Settings.ClashAPISecret == "" {
		st.Settings.ClashAPISecret = TokenURLSafe(18)
		changed = true
	}

	port := st.Settings.SingBoxAPIPort
	collision := port <= 0 || port > 65535 ||
		port == st.Settings.PanelPort || port == st.Settings.ClashAPIPort
	for _, used := range extraUsed {
		if port > 0 && port == used {
			collision = true
			break
		}
	}
	for _, n := range st.Inbounds {
		if n.Port == port {
			collision = true
			break
		}
	}
	for _, n := range st.Live {
		if n.Port == port {
			collision = true
			break
		}
	}
	if collision {
		used := UsedPorts(*st)
		for _, reserved := range extraUsed {
			if reserved > 0 {
				used[reserved] = true
			}
		}
		picked, err := PickPort(used, []string{"tcp"}, available)
		if err != nil {
			return false, err
		}
		st.Settings.SingBoxAPIPort = picked
		changed = true
	}
	return changed, nil
}
