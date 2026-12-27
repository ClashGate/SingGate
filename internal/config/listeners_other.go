//go:build !linux

package config

func linuxCoreListeningPorts(_ int) map[int]bool {
	return map[int]bool{}
}

func linuxCorePortInodes(_ int) map[int]string {
	return map[int]string{}
}
