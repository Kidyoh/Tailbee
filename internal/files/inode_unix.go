//go:build !windows

package files

import (
	"os"
	"syscall"
)

// inode identifies a file across renames (rotation detection).
func inode(fi os.FileInfo) uint64 {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return st.Ino
	}
	return 1
}
