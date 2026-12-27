//go:build linux

package config

import (
	"bufio"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

func linuxCoreListeningPorts(pid int) map[int]bool {
	ports := map[int]bool{}
	if pid <= 0 {
		return ports
	}
	inodes := processSocketInodes(pid)
	if len(inodes) == 0 {
		return ports
	}
	for _, name := range []string{"tcp", "tcp6", "udp", "udp6"} {
		readProcListeners(filepath.Join("/proc", strconv.Itoa(pid), "net", name), name, inodes, ports)
	}
	return ports
}

func linuxCorePortInodes(pid int) map[int]string {
	out := map[int]string{}
	if pid <= 0 {
		return out
	}
	inodes := processSocketInodes(pid)
	if len(inodes) == 0 {
		return out
	}
	grouped := map[int][]string{}
	for _, name := range []string{"tcp", "tcp6", "udp", "udp6"} {
		readProcListenerInodes(filepath.Join("/proc", strconv.Itoa(pid), "net", name), name, inodes, grouped)
	}
	for port, list := range grouped {
		sort.Strings(list)
		out[port] = strings.Join(list, ",")
	}
	return out
}

func processSocketInodes(pid int) map[string]bool {
	inodes := map[string]bool{}
	entries, err := os.ReadDir(filepath.Join("/proc", strconv.Itoa(pid), "fd"))
	if err != nil {
		return inodes
	}
	for _, entry := range entries {
		target, err := os.Readlink(filepath.Join("/proc", strconv.Itoa(pid), "fd", entry.Name()))
		if err != nil {
			continue
		}
		if strings.HasPrefix(target, "socket:[") && strings.HasSuffix(target, "]") {
			inodes[strings.TrimSuffix(strings.TrimPrefix(target, "socket:["), "]")] = true
		}
	}
	return inodes
}

func readProcListeners(path, protocol string, inodes map[string]bool, ports map[int]bool) {
	file, err := os.Open(path)
	if err != nil {
		return
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 10 || (protocol == "tcp" || protocol == "tcp6") && fields[3] != "0A" {
			continue
		}
		if !inodes[fields[9]] {
			continue
		}
		local := strings.Split(fields[1], ":")
		if len(local) != 2 {
			continue
		}
		port, err := strconv.ParseUint(local[1], 16, 16)
		if err == nil && port > 0 {
			ports[int(port)] = true
		}
	}
}

func readProcListenerInodes(path, protocol string, inodes map[string]bool, out map[int][]string) {
	file, err := os.Open(path)
	if err != nil {
		return
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 10 || (protocol == "tcp" || protocol == "tcp6") && fields[3] != "0A" {
			continue
		}
		if !inodes[fields[9]] {
			continue
		}
		local := strings.Split(fields[1], ":")
		if len(local) != 2 {
			continue
		}
		port, err := strconv.ParseUint(local[1], 16, 16)
		if err == nil && port > 0 {
			p := int(port)
			out[p] = append(out[p], protocol+":"+fields[9])
		}
	}
}
