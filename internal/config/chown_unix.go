//go:build !windows

package config

import (
	"os"
	"os/user"
	"strconv"
	"syscall"
)

// preserveCoreGroup sets root:sing-box group ownership on group-readable files (e.g. 0640 config.json)
// so the unprivileged sing-box service user can always read updated configs.
func preserveCoreGroup(tmpPath, targetPath string, perm os.FileMode) {
	if perm&0o040 == 0 {
		return
	}
	uid := os.Getuid()
	gid := -1
	if st, err := os.Stat(targetPath); err == nil {
		if sys, ok := st.Sys().(*syscall.Stat_t); ok {
			uid = int(sys.Uid)
			gid = int(sys.Gid)
		}
	}
	if gid <= 0 {
		if grp, err := user.LookupGroup(CoreGroup); err == nil {
			if parsed, err := strconv.Atoi(grp.Gid); err == nil {
				gid = parsed
			}
		}
	}
	if gid > 0 {
		_ = os.Chown(tmpPath, uid, gid)
	}
}
