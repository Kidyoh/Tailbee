package fleet

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// UpdatedError is returned by Run after the agent downloaded the hub's build: the caller
// starts Path in place of the running binary (see Handoff).
type UpdatedError struct {
	Path    string
	Version string
}

func (e *UpdatedError) Error() string {
	return "updated to " + e.Version + ": restarting into " + e.Path
}

// UpdatePath is where an agent keeps the build it updated itself to.
func UpdatePath(dir string) string { return filepath.Join(dir, "tailbee") }

// FileSHA256 hashes a file.
func FileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// selfUpdate downloads the offered build, checks it and puts it in place. Only one runs at
// a time; a failure is logged and retried at a later heartbeat.
func (a *Agent) selfUpdate(ctx context.Context, u Update, stop chan<- error) {
	if !a.updating.CompareAndSwap(false, true) {
		return
	}
	defer a.updating.Store(false)
	a.mu.Lock()
	tried := a.triedUpdate[u.SHA256]
	a.mu.Unlock()
	if tried >= 3 {
		return // this build failed three times; wait for another one
	}
	path, err := a.fetchUpdate(ctx, u)
	if err != nil {
		a.mu.Lock()
		a.triedUpdate[u.SHA256]++
		a.mu.Unlock()
		a.log.Warn("agent: update failed; keeping this version", "version", u.Version, "err", err)
		return
	}
	a.log.Info("agent: updated to the hub's version; restarting", "version", u.Version)
	select {
	case stop <- &UpdatedError{Path: path, Version: u.Version}:
	default:
	}
}

func (a *Agent) fetchUpdate(ctx context.Context, u Update) (string, error) {
	dir := a.cfg.UpdateDir
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.base+"/download?os="+runtime.GOOS+"&arch="+runtime.GOARCH, nil)
	if err != nil {
		return "", err
	}
	a.mu.Lock()
	req.Header.Set("Authorization", "Bearer "+a.st.Secret)
	a.mu.Unlock()
	req.Header.Set("User-Agent", "tailbee-agent/"+a.cfg.Version)
	res, err := (&http.Client{Transport: a.http.Transport}).Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 4<<10))
		return "", fmt.Errorf("download: %d %s", res.StatusCode, strings.TrimSpace(string(b)))
	}
	tmp, err := os.CreateTemp(dir, ".tailbee-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(res.Body, 512<<20)); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != u.SHA256 {
		return "", fmt.Errorf("checksum %s, the hub announced %s", got, u.SHA256)
	}
	if err := os.Chmod(tmp.Name(), 0o755); err != nil {
		return "", err
	}
	// It must at least start on this machine before it replaces anything.
	vctx, vcancel := context.WithTimeout(ctx, 20*time.Second)
	defer vcancel()
	if out, err := exec.CommandContext(vctx, tmp.Name(), "version").CombinedOutput(); err != nil {
		return "", fmt.Errorf("the new build does not run here: %v %s", err, strings.TrimSpace(string(out)))
	}
	dst := UpdatePath(dir)
	if err := os.Rename(tmp.Name(), dst); err != nil {
		return "", err
	}
	return dst, nil
}

// ErrNoHandoff means there is nothing to hand over to.
var ErrNoHandoff = errors.New("no updated build")

// HandoffTarget returns the updated build to run instead of this one, if there is one and
// this process isn't already it.
func HandoffTarget(dir string) (string, error) {
	if dir == "" {
		return "", ErrNoHandoff
	}
	target := UpdatePath(dir)
	fi, err := os.Stat(target)
	if err != nil || !fi.Mode().IsRegular() || fi.Mode()&0o111 == 0 {
		return "", ErrNoHandoff
	}
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	if s, err := filepath.EvalSymlinks(self); err == nil {
		self = s
	}
	if t, err := filepath.EvalSymlinks(target); err == nil && t == self {
		return "", ErrNoHandoff
	}
	return target, nil
}
