package config

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// CoreRuntimeStatus represents the live status of singgate-core.service.
type CoreRuntimeStatus struct {
	Active         string       `json:"active"` // active, inactive, failed, unknown
	Version        string       `json:"version"`
	UptimeS        *int64       `json:"uptime_s"`
	MainPID        int          `json:"main_pid"`
	ListeningPorts map[int]bool `json:"-"`
}

// SupportsIPv6Bind reports whether the host kernel allows binding an IPv6 wildcard socket.
func SupportsIPv6Bind() bool {
	ln, err := net.Listen("tcp6", "[::]:0")
	if err != nil {
		return false
	}
	_ = ln.Close()
	return true
}

// PortIsAvailable probes real TCP/UDP bind() availability on the host.
func PortIsAvailable(port int, protos []string) bool {
	if port < 1 || port > 65535 {
		return false
	}
	hasV6 := SupportsIPv6Bind()
	for _, proto := range protos {
		switch proto {
		case "udp":
			pc, err := net.ListenPacket("udp4", fmt.Sprintf("0.0.0.0:%d", port))
			if err != nil {
				if !(hasV6 && (errors.Is(err, syscall.EAFNOSUPPORT) || errors.Is(err, syscall.EADDRNOTAVAIL))) {
					return false
				}
			} else {
				_ = pc.Close()
			}
			if hasV6 {
				pc, err = net.ListenPacket("udp6", fmt.Sprintf("[::]:%d", port))
				if err != nil {
					return false
				}
				_ = pc.Close()
			}
		default:
			ln, err := net.Listen("tcp4", fmt.Sprintf("0.0.0.0:%d", port))
			if err != nil {
				if !(hasV6 && (errors.Is(err, syscall.EAFNOSUPPORT) || errors.Is(err, syscall.EADDRNOTAVAIL))) {
					return false
				}
			} else {
				_ = ln.Close()
			}
			if hasV6 {
				ln, err = net.Listen("tcp6", fmt.Sprintf("[::]:%d", port))
				if err != nil {
					return false
				}
				_ = ln.Close()
			}
		}
	}
	return true
}

// ValidateConfigFile runs `sing-box check -c <configPath>`.
func ValidateConfigFile(p Paths, configPath string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, p.CoreBin, "check", "-c", configPath)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

var singBoxVerRe = regexp.MustCompile(`sing-box version\s+([0-9]+\.[0-9]+(?:\.[0-9]+)?[^\s]*)`)

// CoreVersion queries the installed sing-box binary version.
func CoreVersion(p Paths) string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, p.CoreBin, "version").CombinedOutput()
	if err != nil {
		return ""
	}
	if m := singBoxVerRe.FindStringSubmatch(string(out)); len(m) == 2 {
		return m[1]
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) > 0 {
		return strings.TrimSpace(lines[0])
	}
	return ""
}

// QueryCoreStatus inspects systemd and core listening sockets.
func QueryCoreStatus(p Paths) CoreRuntimeStatus {
	st := CoreRuntimeStatus{
		Active:         "unknown",
		Version:        CoreVersion(p),
		ListeningPorts: map[int]bool{},
	}
	if runtime.GOOS != "linux" {
		return st
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, _ := exec.CommandContext(ctx, "systemctl", "is-active", CoreService).CombinedOutput()
	act := strings.TrimSpace(string(out))
	if act != "" {
		st.Active = act
	}

	if st.Active == "active" {
		showOut, err := exec.CommandContext(ctx, "systemctl", "show", CoreService,
			"-p", "MainPID", "-p", "ActiveEnterTimestamp", "--value").CombinedOutput()
		if err == nil {
			lines := strings.Split(strings.TrimSpace(string(showOut)), "\n")
			if len(lines) >= 1 {
				if pid, err := strconv.Atoi(strings.TrimSpace(lines[0])); err == nil && pid > 0 {
					st.MainPID = pid
				}
			}
			if len(lines) >= 2 {
				ts := strings.TrimSpace(lines[1])
				if sec, ok := parseSystemdTimestampUptime(ts); ok {
					st.UptimeS = &sec
				}
			}
		}
		st.ListeningPorts = CoreListeningPorts(st.MainPID)
	}
	return st
}

func parseSystemdTimestampUptime(ts string) (int64, bool) {
	if ts == "" || ts == "n/a" {
		return 0, false
	}
	layouts := []string{
		"Mon 2006-01-02 15:04:05 MST",
		"Mon 2006-01-02 15:04:05 -0700",
		time.RFC3339,
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, ts); err == nil {
			sec := int64(time.Since(t).Seconds())
			if sec < 0 {
				sec = 0
			}
			return sec, true
		}
	}
	return 0, false
}

// CoreListeningPorts returns listening ports owned by the core process.
// An empty result means ownership could not be established, not that another
// process listening on the same port proves that the core is healthy.
func CoreListeningPorts(mainPID int) map[int]bool {
	if runtime.GOOS != "linux" || mainPID <= 0 {
		return map[int]bool{}
	}
	return linuxCoreListeningPorts(mainPID)
}

// ReloadOrRestartCore sends SIGHUP via systemctl reload and verifies listening sockets
// actually cycled and remain active. Falls back to systemctl restart otherwise.
func ReloadOrRestartCore(p Paths, expectedPorts []int) (string, error) {
	if runtime.GOOS != "linux" {
		return "", nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	activeOut, _ := exec.CommandContext(ctx, "systemctl", "is-active", CoreService).CombinedOutput()
	wasActive := strings.TrimSpace(string(activeOut)) == "active"

	if wasActive && len(expectedPorts) > 0 {
		before := QueryCoreStatus(p)
		beforeInodes := linuxCorePortInodes(before.MainPID)
		if before.MainPID > 0 && len(beforeInodes) > 0 {
			out, err := exec.CommandContext(ctx, "systemctl", "reload", CoreService).CombinedOutput()
			if err == nil && waitForCoreReload(p, expectedPorts, before.MainPID, beforeInodes, 4*time.Second) {
				time.Sleep(250 * time.Millisecond)
				if waitForCorePorts(p, expectedPorts, 2*time.Second) {
					return strings.TrimSpace(string(out)), nil
				}
			}
		}
	}

	out, err := exec.CommandContext(ctx, "systemctl", "restart", CoreService).CombinedOutput()
	if err != nil {
		return strings.TrimSpace(string(out)), err
	}
	if !waitForCorePorts(p, expectedPorts, 12*time.Second) {
		return "core restarted but expected ports are not listening", fmt.Errorf("expected ports not listening")
	}
	return strings.TrimSpace(string(out)), nil
}

func waitForCoreReload(p Paths, expected []int, oldPID int, oldInodes map[int]string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		st := QueryCoreStatus(p)
		if st.Active == "active" {
			allUp := true
			for _, port := range expected {
				if !st.ListeningPorts[port] {
					allUp = false
					break
				}
			}
			if allUp {
				if st.MainPID != oldPID {
					return true
				}
				curInodes := linuxCorePortInodes(st.MainPID)
				for _, port := range expected {
					if curInodes[port] != "" && curInodes[port] != oldInodes[port] {
						return true
					}
				}
			}
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// RestartCore explicitly restarts singgate-core.service.
func RestartCore() (string, error) {
	if runtime.GOOS != "linux" {
		return "", nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "systemctl", "restart", CoreService).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// EnsureCoreReadCapability adds CAP_DAC_READ_SEARCH to singgate-core.service on existing installs
// so sing-box can read external TLS certificates directly without running as root.
func EnsureCoreReadCapability() {
	if runtime.GOOS != "linux" {
		return
	}
	const unitPath = "/etc/systemd/system/" + CoreService + ".service"
	raw, err := os.ReadFile(unitPath)
	if err != nil {
		return
	}
	text := string(raw)
	if strings.Contains(text, "CAP_DAC_READ_SEARCH") {
		return
	}
	updated := strings.ReplaceAll(text,
		"CapabilityBoundingSet=CAP_NET_ADMIN CAP_NET_BIND_SERVICE",
		"CapabilityBoundingSet=CAP_NET_ADMIN CAP_NET_BIND_SERVICE CAP_DAC_READ_SEARCH",
	)
	updated = strings.ReplaceAll(updated,
		"AmbientCapabilities=CAP_NET_ADMIN CAP_NET_BIND_SERVICE",
		"AmbientCapabilities=CAP_NET_ADMIN CAP_NET_BIND_SERVICE CAP_DAC_READ_SEARCH",
	)
	if updated == text {
		return
	}
	if err := AtomicWrite(unitPath, []byte(updated), 0o644); err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_ = exec.CommandContext(ctx, "systemctl", "daemon-reload").Run()
	_ = exec.CommandContext(ctx, "systemctl", "restart", CoreService).Run()
}

func waitForCorePorts(p Paths, expected []int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		st := QueryCoreStatus(p)
		if st.Active == "active" {
			allUp := true
			for _, port := range expected {
				if !st.ListeningPorts[port] {
					allUp = false
					break
				}
			}
			if allUp {
				return true
			}
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(350 * time.Millisecond)
	}
}

func ufwAllows(statusText, spec string) bool {
	for _, raw := range strings.Split(statusText, "\n") {
		fields := strings.Fields(raw)
		if len(fields) < 2 {
			continue
		}
		if fields[0] == spec && strings.Contains(raw, "ALLOW") {
			return true
		}
	}
	return false
}

// OpenFirewall opens ports on ufw or firewalld when active.
// Rule: firewall is strictly open-only; never closes ports on delete or uninstall.
func OpenFirewall(specs []string) {
	if runtime.GOOS != "linux" || len(specs) == 0 {
		return
	}
	runTimed := func(name string, args ...string) ([]byte, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, name, args...)
		cmd.Env = append(os.Environ(), "LC_ALL=C")
		return cmd.CombinedOutput()
	}
	if ufwPath, err := exec.LookPath("ufw"); err == nil {
		if out, err := runTimed(ufwPath, "status"); err == nil && strings.Contains(string(out), "Status: active") {
			statusText := string(out)
			for _, spec := range specs {
				if ufwAllows(statusText, spec) {
					continue
				}
				_, _ = runTimed(ufwPath, "allow", spec)
			}
			return
		}
	}
	if fwPath, err := exec.LookPath("firewall-cmd"); err == nil {
		if _, err := runTimed(fwPath, "--state"); err == nil {
			changed := false
			for _, spec := range specs {
				if _, err := runTimed(fwPath, "--permanent", "--query-port="+spec); err == nil {
					continue
				}
				if _, err := runTimed(fwPath, "--permanent", "--add-port="+spec); err == nil {
					changed = true
				}
			}
			if changed {
				_, _ = runTimed(fwPath, "--reload")
			}
		}
	}
}

type clashConnectionsResp struct {
	DownloadTotal uint64            `json:"downloadTotal"`
	UploadTotal   uint64            `json:"uploadTotal"`
	Connections   []clashConnection `json:"connections"`
}

type clashConnection struct {
	ID       string `json:"id"`
	Upload   uint64 `json:"upload"`
	Download uint64 `json:"download"`
	Metadata struct {
		Type        string `json:"type"`
		Inbound     string `json:"inbound"`
		InboundName string `json:"inboundName"`
	} `json:"metadata"`
}

func clashConnectionInboundTag(c clashConnection) string {
	if tag := strings.TrimSpace(c.Metadata.InboundName); tag != "" {
		return tag
	}
	if tag := strings.TrimSpace(c.Metadata.Inbound); tag != "" {
		return tag
	}
	// sing-box Clash API /connections encodes inbound as "<inboundType>/<inboundTag>" in metadata.type.
	if _, after, ok := strings.Cut(strings.TrimSpace(c.Metadata.Type), "/"); ok {
		return strings.TrimSpace(after)
	}
	return ""
}

// TrafficTracker polls sing-box's Clash API and persists cumulative totals across SIGHUP reloads.
type TrafficTracker struct {
	paths     Paths
	client    *http.Client
	mu        sync.Mutex
	store     TrafficStore
	connState map[string]NodeTraffic
	dirty     bool
	lastSaved time.Time
	downloads downloadWindow
}

// NewTrafficTracker initializes a tracker backed by traffic.json.
func NewTrafficTracker(p Paths) *TrafficTracker {
	return &TrafficTracker{
		paths:     p,
		client:    NewCoreClient(3 * time.Second),
		store:     LoadTraffic(p),
		connState: map[string]NodeTraffic{},
	}
}

// Snapshot returns the latest persisted traffic totals without performing network I/O.
func (t *TrafficTracker) Snapshot() TrafficStore {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.snapshotLocked()
}

// Poll queries the local Clash API and persists cumulative totals immediately when changed.
func (t *TrafficTracker) Poll(settings Settings) TrafficStore {
	return t.PollWithSaveInterval(settings, 0)
}

// PollWithSaveInterval queries the local Clash API and updates cumulative totals (safe when counters reset on SIGHUP).
// Disk persistence is throttled to at most once per minSaveInterval when minSaveInterval > 0.
// Network I/O happens outside the mutex.
func (t *TrafficTracker) PollWithSaveInterval(settings Settings, minSaveInterval time.Duration) TrafficStore {
	if settings.ClashAPIPort <= 0 || settings.ClashAPISecret == "" {
		return t.Snapshot()
	}
	url := fmt.Sprintf("http://127.0.0.1:%d/connections", settings.ClashAPIPort)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return t.Snapshot()
	}
	req.Header.Set("Authorization", "Bearer "+settings.ClashAPISecret)
	resp, err := t.client.Do(req)
	if err != nil {
		return t.Snapshot()
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return t.Snapshot()
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return t.Snapshot()
	}
	var snap clashConnectionsResp
	if err := json.Unmarshal(body, &snap); err != nil {
		return t.Snapshot()
	}

	t.mu.Lock()
	t.downloads.record(time.Now(), snap.DownloadTotal)
	changed := false
	if snap.UploadTotal >= t.store.LastCoreUp {
		delta := snap.UploadTotal - t.store.LastCoreUp
		if delta > 0 {
			t.store.TotalUp += delta
			changed = true
		}
	} else {
		// Core reloaded / restarted: counters reset to 0.
		t.store.TotalUp += snap.UploadTotal
		t.connState = map[string]NodeTraffic{}
		changed = true
	}
	if snap.DownloadTotal >= t.store.LastCoreDown {
		delta := snap.DownloadTotal - t.store.LastCoreDown
		if delta > 0 {
			t.store.TotalDown += delta
			changed = true
		}
	} else {
		t.store.TotalDown += snap.DownloadTotal
		t.connState = map[string]NodeTraffic{}
		changed = true
	}
	t.store.LastCoreUp = snap.UploadTotal
	t.store.LastCoreDown = snap.DownloadTotal

	activeIDs := make(map[string]bool, len(snap.Connections))
	for _, c := range snap.Connections {
		if c.ID == "" {
			continue
		}
		activeIDs[c.ID] = true
		tag := clashConnectionInboundTag(c)
		if tag == "" {
			continue
		}
		prev := t.connState[c.ID]
		var du, dd uint64
		if c.Upload >= prev.Up {
			du = c.Upload - prev.Up
		} else {
			du = c.Upload
		}
		if c.Download >= prev.Down {
			dd = c.Download - prev.Down
		} else {
			dd = c.Download
		}
		t.connState[c.ID] = NodeTraffic{Up: c.Upload, Down: c.Download}
		if du > 0 || dd > 0 {
			nt := t.store.ByNode[tag]
			nt.Up += du
			nt.Down += dd
			t.store.ByNode[tag] = nt
			changed = true
		}
	}
	for id := range t.connState {
		if !activeIDs[id] {
			delete(t.connState, id)
		}
	}
	if changed {
		t.dirty = true
	}
	shouldSave := t.dirty && (minSaveInterval <= 0 || time.Since(t.lastSaved) >= minSaveInterval)
	if shouldSave {
		t.dirty = false
		t.lastSaved = time.Now()
	}

	out := t.snapshotLocked()
	t.mu.Unlock()

	if shouldSave {
		_ = SaveTraffic(t.paths, out)
	}
	return out
}

func (t *TrafficTracker) snapshotLocked() TrafficStore {
	cp := t.store
	cp.ByNode = make(map[string]NodeTraffic, len(t.store.ByNode))
	for k, v := range t.store.ByNode {
		cp.ByNode[k] = v
	}
	return cp
}

// GetHostInfo gathers local OS, hostname, uptime, and public IPv4/IPv6 summary.
func GetHostInfo(settings Settings) HostInfo {
	hi := HostInfo{}
	if h, err := os.Hostname(); err == nil {
		hi.Hostname = h
	}
	hi.OSName = readOSPrettyName()
	hi.SysUptimeS = readSysUptime()

	if ip := net.ParseIP(strings.TrimSpace(settings.ServerIP)); ip != nil {
		if ip.To4() != nil {
			hi.IPv4 = ip.String()
		} else {
			hi.IPv6 = ip.String()
		}
	}
	if ifaces, err := net.InterfaceAddrs(); err == nil {
		for _, a := range ifaces {
			ipNet, ok := a.(*net.IPNet)
			if !ok || ipNet.IP == nil {
				continue
			}
			addr, ok := netip.AddrFromSlice(ipNet.IP)
			if !ok {
				continue
			}
			addr = addr.Unmap()
			if !IsPublicIP(addr) {
				continue
			}
			if addr.Is4() {
				if hi.IPv4 == "" {
					hi.IPv4 = addr.String()
				}
			} else if hi.IPv6 == "" {
				hi.IPv6 = addr.String()
			}
		}
	}

	switch {
	case hi.IPv4 != "" && hi.IPv6 != "":
		hi.IPStack = "dual"
	case hi.IPv6 != "":
		hi.IPStack = "ipv6"
	case hi.IPv4 != "":
		hi.IPStack = "ipv4"
	}
	return hi
}

func readOSPrettyName() string {
	data, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return runtime.GOOS + "/" + runtime.GOARCH
	}
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "PRETTY_NAME=") {
			val := strings.TrimPrefix(line, "PRETTY_NAME=")
			return strings.Trim(val, `"'`)
		}
	}
	return runtime.GOOS + "/" + runtime.GOARCH
}

func readSysUptime() int64 {
	data, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return -1
	}
	fields := strings.Fields(string(data))
	if len(fields) == 0 {
		return -1
	}
	f, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return -1
	}
	return int64(f)
}

// FormatBytes formats a byte count using 1024-based units matching ClashGate.
func FormatBytes(b uint64) string {
	const (
		KB = 1024.0
		MB = KB * 1024
		GB = MB * 1024
		TB = GB * 1024
	)
	f := float64(b)
	switch {
	case f >= TB:
		return fmt.Sprintf("%.2f TB", f/TB)
	case f >= GB:
		return fmt.Sprintf("%.2f GB", f/GB)
	case f >= MB:
		return fmt.Sprintf("%.1f MB", f/MB)
	case f >= KB:
		return fmt.Sprintf("%.0f KB", f/KB)
	default:
		return fmt.Sprintf("%d B", b)
	}
}
