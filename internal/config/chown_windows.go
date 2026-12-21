//go:build windows

package config

import "os"

func preserveCoreGroup(_, _ string, _ os.FileMode) {}
