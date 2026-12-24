package config

// ExpectedCorePorts includes public listeners and the loopback control planes
// whose absence makes a newly applied server configuration incomplete.
func ExpectedCorePorts(st State, clusterPort int) []int {
	ports := make([]int, 0, len(st.Live)+3)
	seen := map[int]bool{}
	add := func(port int) {
		if port > 0 && port <= 65535 && !seen[port] {
			ports = append(ports, port)
			seen[port] = true
		}
	}
	for _, inbound := range st.Live {
		add(inbound.Port)
	}
	if st.Settings.Tailscale.DERPEnabled {
		add(st.Settings.Tailscale.DERPPort)
		add(st.Settings.Tailscale.DERPSTUNPort)
	}
	add(clusterPort)
	add(st.Settings.SingBoxAPIPort)
	add(st.Settings.ClashAPIPort)
	return ports
}
