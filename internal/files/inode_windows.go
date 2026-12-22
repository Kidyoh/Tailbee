package files

import "os"

// inode is the same for every file on Windows: rotation is then noticed by size alone.
func inode(os.FileInfo) uint64 { return 1 }
