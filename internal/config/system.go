package config

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// CoreRuntimeStatus represents the live status of singboxgate-core.service.
type CoreRuntimeStatus struct {
	Active         string         `json:"active"` // active, inactive, failed, unknown
	Version        string         `json:"version"`
	UptimeS        *int64         `json:"uptime_s"`
	MainPID        int            `json:"main_pid"`
	ListeningPorts map[int]bool   `json:"-"`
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
	v6 := SupportsIPv6Bind()
	for _, proto := range protos {
		switch proto {
		case "udp":
			network, addr := "udp4", fmt.Sprintf("0.0.0.0:%d", port)
			if v6 {
				network, addr = "udp6", fmt.Sprintf("[::]:%d", port)
			}
			pc, err := net.ListenPacket(network, addr)
			if err != nil {
				return false
			}
			_ = pc.Close()
		default:
			network, addr := "tcp4", fmt.Sprintf("0.0.0.0:%d", port)
			if v6 {
				network, addr = "tcp6", fmt.Sprintf("[::]:%d", port)
			}
			ln, err := net.Listen(network, addr)
			if err != nil {
				return false
			}
			_ = ln.Close()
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

var ssPortRe = regexp.MustCompile(`:(\d+)\s`)

// CoreListeningPorts returns TCP/UDP listening ports owned specifically by the core PID.
func CoreListeningPorts(mainPID int) map[int]bool {
	ports := map[int]bool{}
	if runtime.GOOS != "linux" || mainPID <= 0 {
		return ports
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ss", "-Hltunp").CombinedOutput()
	if err != nil {
		return ports
	}
	pidTag := fmt.Sprintf("pid=%d,", mainPID)
	hasUsers := strings.Contains(string(out), "users:(")
	scanner := bufio.NewScanner(strings.NewReader(string(out)))
	for scanner.Scan() {
		line := scanner.Text()
		if hasUsers && !strings.Contains(line, pidTag) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		local := fields[4]
		if idx := strings.LastIndex(local, ":"); idx >= 0 {
			if p, err := strconv.Atoi(local[idx+1:]); err == nil && p > 0 {
				ports[p] = true
			}
		}
	}
	return ports
}

// ReloadOrRestartCore sends SIGHUP via systemctl reload and waits for expectedPorts to bind.
// Falls back to systemctl restart if reload fails or the core was not running.
func ReloadOrRestartCore(p Paths, expectedPorts []int) (string, error) {
	if runtime.GOOS != "linux" {
		return "", nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	activeOut, _ := exec.CommandContext(ctx, "systemctl", "is-active", CoreService).CombinedOutput()
	wasActive := strings.TrimSpace(string(activeOut)) == "active"

	if wasActive {
		out, err := exec.CommandContext(ctx, "systemctl", "reload", CoreService).CombinedOutput()
		if err == nil && waitForCorePorts(p, expectedPorts, 10*time.Second) {
			return strings.TrimSpace(string(out)), nil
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

// RestartCore explicitly restarts singboxgate-core.service.
func RestartCore() (string, error) {
	if runtime.GOOS != "linux" {
		return "", nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "systemctl", "restart", CoreService).CombinedOutput()
	return strings.TrimSpace(string(out)), err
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

// OpenFirewall opens ports on ufw or firewalld when active.
// Rule: firewall is strictly open-only; never closes ports on delete or uninstall.
func OpenFirewall(specs []string) {
	if runtime.GOOS != "linux" || len(specs) == 0 {
		return
	}
	if ufwPath, err := exec.LookPath("ufw"); err == nil {
		cmd := exec.Command(ufwPath, "status")
		cmd.Env = append(os.Environ(), "LC_ALL=C")
		if out, err := cmd.CombinedOutput(); err == nil && strings.Contains(string(out), "Status: active") {
			statusText := string(out)
			for _, spec := range specs {
				if strings.Contains(statusText, spec+" ") && strings.Contains(statusText, "ALLOW") {
					continue
				}
				_ = exec.Command(ufwPath, "allow", spec).Run()
			}
			return
		}
	}
	if fwPath, err := exec.LookPath("firewall-cmd"); err == nil {
		if err := exec.Command(fwPath, "--state").Run(); err == nil {
			changed := false
			for _, spec := range specs {
				if exec.Command(fwPath, "--permanent", "--query-port="+spec).Run() == nil {
					continue
				}
				if exec.Command(fwPath, "--permanent", "--add-port="+spec).Run() == nil {
					changed = true
				}
			}
			if changed {
				_ = exec.Command(fwPath, "--reload").Run()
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
		Inbound     string `json:"inbound"`
		InboundName string `json:"inboundName"`
	} `json:"metadata"`
}

// TrafficTracker polls sing-box's Clash API and persists cumulative totals across SIGHUP reloads.
type TrafficTracker struct {
	paths     Paths
	client    *http.Client
	mu        sync.Mutex
	store     TrafficStore
	connState map[string]NodeTraffic
}

// NewTrafficTracker initializes a tracker backed by traffic.json.
func NewTrafficTracker(p Paths) *TrafficTracker {
	return &TrafficTracker{
		paths:     p,
		client:    &http.Client{Timeout: 3 * time.Second},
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

// Poll queries the local Clash API and updates cumulative totals (safe when counters reset on SIGHUP).
// Network I/O happens outside the mutex.
func (t *TrafficTracker) Poll(settings Settings) TrafficStore {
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
		tag := c.Metadata.InboundName
		if tag == "" {
			tag = c.Metadata.Inbound
		}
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

	out := t.snapshotLocked()
	t.mu.Unlock()

	if changed {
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
			if !ok || ipNet.IP == nil || !ipNet.IP.IsGlobalUnicast() || ipNet.IP.IsPrivate() {
				continue
			}
			if ipNet.IP.To4() != nil {
				if hi.IPv4 == "" {
					hi.IPv4 = ipNet.IP.String()
				}
			} else if hi.IPv6 == "" {
				hi.IPv6 = ipNet.IP.String()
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
