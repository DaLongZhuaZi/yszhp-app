//go:build windows

package library

// freeDiskSpace is unavailable on Windows (no syscall.Statfs): callers
// treat -1 as "unknown" and never refuse a download on that basis.
func freeDiskSpace(dir string) int64 { return -1 }
