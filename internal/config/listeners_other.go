//go:build !linux

package config

func linuxCoreListeningPorts(_ int) map[int]bool {
	return map[int]bool{}
}
