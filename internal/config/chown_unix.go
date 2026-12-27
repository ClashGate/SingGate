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
	if grp, err := user.LookupGroup(CoreGroup); err == nil {
		if parsed, err := strconv.Atoi(grp.Gid); err == nil && parsed > 0 {
			gid = parsed
		}
	}
	if st, err := os.Stat(targetPath); err == nil {
		if sys, ok := st.Sys().(*syscall.Stat_t); ok {
			uid = int(sys.Uid)
			if gid <= 0 && int(sys.Gid) > 0 {
				gid = int(sys.Gid)
			}
		}
	}
	if gid > 0 {
		_ = os.Chown(tmpPath, uid, gid)
	}
}

// EnsureCoreDir creates a directory writable by the unprivileged core service user.
func EnsureCoreDir(path string, perm os.FileMode) error {
	if err := os.MkdirAll(path, perm); err != nil {
		return err
	}
	_ = os.Chmod(path, perm)
	if acct, err := user.Lookup(CoreUser); err == nil {
		uid, uerr := strconv.Atoi(acct.Uid)
		gid, gerr := strconv.Atoi(acct.Gid)
		if uerr == nil && gerr == nil && uid > 0 {
			_ = os.Chown(path, uid, gid)
		}
	}
	return nil
}
