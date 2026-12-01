package kube

import "os"

// inode is unknown on Windows (Kubernetes nodes run Linux); rotation is then noticed by
// the file name and size alone.
func inode(os.FileInfo) uint64 { return 0 }
