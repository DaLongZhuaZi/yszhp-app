//go:build !windows

package library

import (
	"path/filepath"
	"syscall"
)

// freeDiskSpace returns the bytes available to unprivileged users on the
// volume containing dir (walking up to the nearest existing ancestor), or
// -1 when it cannot be determined. Android/Linux only; Windows builds use
// disk_free_windows.go, which returns -1.
func freeDiskSpace(dir string) int64 {
	d := dir
	for {
		var st syscall.Statfs_t
		if err := syscall.Statfs(d, &st); err == nil {
			return int64(st.Bavail) * int64(st.Bsize)
		}
		parent := filepath.Dir(d)
		if parent == d {
			return -1
		}
		d = parent
	}
}
