package fleet

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"sync"
	"time"
)

// Dist hands out agent binaries: the hub's own executable for its OS and architecture, and
// any others an operator puts in Dir as tailbee-<os>-<arch> (e.g. tailbee-linux-arm64 for
// Raspberry Pis next to an amd64 hub). The one-line install and agent updates download
// from here, so neither needs a published release.
type Dist struct {
	Self    string // the running executable
	Version string
	Dir     string // extra binaries; may be empty

	mu   sync.Mutex
	sums map[string]sumEntry
}

type sumEntry struct {
	size  int64
	mtime time.Time
	sum   string
}

// Binary is one available build.
type Binary struct {
	OS, Arch string
	Path     string
	SHA256   string
}

// Platform names this process's build, e.g. linux/amd64.
func Platform() string { return runtime.GOOS + "/" + runtime.GOARCH }

func (d *Dist) sum(path string) (string, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	d.mu.Lock()
	if d.sums == nil {
		d.sums = map[string]sumEntry{}
	}
	e, ok := d.sums[path]
	d.mu.Unlock()
	if ok && e.size == fi.Size() && e.mtime.Equal(fi.ModTime()) {
		return e.sum, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	s := hex.EncodeToString(h.Sum(nil))
	d.mu.Lock()
	d.sums[path] = sumEntry{fi.Size(), fi.ModTime(), s}
	d.mu.Unlock()
	return s, nil
}

// Find returns the binary for an OS and architecture.
func (d *Dist) Find(goos, arch string) (Binary, bool) {
	if d == nil {
		return Binary{}, false
	}
	path := ""
	if d.Dir != "" {
		p := filepath.Join(d.Dir, fmt.Sprintf("tailbee-%s-%s", goos, arch))
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() {
			path = p
		}
	}
	if path == "" && goos == runtime.GOOS && arch == runtime.GOARCH && d.Self != "" {
		path = d.Self
	}
	if path == "" {
		return Binary{}, false
	}
	s, err := d.sum(path)
	if err != nil {
		return Binary{}, false
	}
	return Binary{OS: goos, Arch: arch, Path: path, SHA256: s}, true
}

// All lists the Linux builds on offer (what the install script can use).
func (d *Dist) All() []Binary {
	var out []Binary
	for _, arch := range []string{"amd64", "arm64", "arm"} {
		if b, ok := d.Find("linux", arch); ok {
			out = append(out, b)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Arch < out[j].Arch })
	return out
}
