//go:build windows

package config

import "os"

func preserveCoreGroup(_, _ string, _ os.FileMode) {}

func EnsureCoreDir(path string, perm os.FileMode) error {
	return os.MkdirAll(path, perm)
}
