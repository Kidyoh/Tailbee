//go:build !windows

package main

import (
	"os"
	"syscall"
)

// diskFree is the space available to Tailbee next to dir.
func diskFree(dir string) (int64, bool) {
	var st syscall.Statfs_t
	if syscall.Statfs(dir, &st) != nil {
		return 0, false
	}
	return int64(st.Bavail) * int64(st.Bsize), true
}

// execInto replaces this process with path (same arguments and environment), for an agent
// that updated itself.
func execInto(path string) error {
	return syscall.Exec(path, append([]string{path}, os.Args[1:]...), os.Environ())
}
