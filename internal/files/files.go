// Package files collects plain log files: any path or glob (nginx, an app's own logs) and
// the files PM2 writes for its apps. It follows them through rotation and feeds the same
// Sink as the Docker watcher, so a file is just another source to the hub.
package files

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kidyoh/tailbee/internal/ingest"
	"github.com/kidyoh/tailbee/internal/model"
	"github.com/kidyoh/tailbee/internal/storage"
)

// Sink is where sources, lines and events go (same as the Docker watcher's).
type Sink interface {
	Register(ctx context.Context, c model.Container) (int64, error)
	Update(sourceID int64, fn func(*model.Container))
	Submit(ctx context.Context, l ingest.RawLine) error
	RecordEvent(ctx context.Context, ev storage.Event)
}

const (
	backfillBytes = 16 << 10 // read back from a file seen for the first time
	maxLine       = 256 << 10
)

// Collector follows log files.
type Collector struct {
	Globs    []string // paths or globs
	Name     string   // names the source when following a single thing (tailbee follow --name)
	PM2Home  string   // PM2's directory; empty: don't follow PM2
	Host     string
	StateDir string // where read positions are kept across restarts; empty: in memory only
	Sink     Sink
	Log      *slog.Logger
	Poll     time.Duration // default 500 ms
	// OnLine, when set, also receives every new line (tailbee follow prints them).
	OnLine func(name string, line []byte)

	mu      sync.Mutex
	tails   map[string]*tail  // path → tail
	sources map[string]int64  // ext ID → source ID
	apps    map[string]int64  // PM2 app name → source ID
	seen    map[string]offset // positions from the previous run
	pm2log  *tail             // PM2's own log: starts, exits, restarts
}

type offset struct {
	Inode uint64 `json:"inode"`
	Off   int64  `json:"off"`
}

type tail struct {
	path   string
	name   string
	source int64
	stream model.Stream
	f      *os.File
	inode  uint64
	off    int64
	part   []byte
}

// DefaultPM2Home is PM2's directory for the current user ("" when PM2 isn't used here).
func DefaultPM2Home() string {
	home := os.Getenv("PM2_HOME")
	if home == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		home = filepath.Join(h, ".pm2")
	}
	if fi, err := os.Stat(filepath.Join(home, "logs")); err != nil || !fi.IsDir() {
		return ""
	}
	return home
}

// pm2File matches PM2's log names: api-out.log, api-error.log, and api-out-3.log for one
// instance in cluster mode.
var pm2File = regexp.MustCompile(`^(.+)-(out|error)(?:-\d+)?\.log$`)

// PM2Apps lists the apps with log files under a PM2 home.
func PM2Apps(home string) []string {
	set := map[string]bool{}
	entries, _ := os.ReadDir(filepath.Join(home, "logs"))
	for _, e := range entries {
		if m := pm2File.FindStringSubmatch(e.Name()); m != nil {
			set[m[1]] = true
		}
	}
	out := make([]string, 0, len(set))
	for a := range set {
		out = append(out, a)
	}
	sort.Strings(out)
	return out
}

// Counts reports the PM2 apps and other files being followed.
func (c *Collector) Counts() (apps, files int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.apps), len(c.sources) - len(c.apps)
}

// Run follows until ctx ends.
func (c *Collector) Run(ctx context.Context) {
	if c.Log == nil {
		c.Log = slog.Default()
	}
	if c.Poll <= 0 {
		c.Poll = 500 * time.Millisecond
	}
	c.mu.Lock()
	c.tails, c.sources, c.apps = map[string]*tail{}, map[string]int64{}, map[string]int64{}
	c.mu.Unlock()
	c.loadState()
	defer func() {
		c.saveState()
		for _, t := range c.tails {
			if t.f != nil {
				t.f.Close()
			}
		}
		if c.pm2log != nil && c.pm2log.f != nil {
			c.pm2log.f.Close()
		}
	}()
	poll := time.NewTicker(c.Poll)
	defer poll.Stop()
	var lastScan, lastSave time.Time
	for {
		if time.Since(lastScan) >= 2*time.Second {
			c.scan(ctx)
			lastScan = time.Now()
		}
		for _, t := range c.tails {
			c.read(ctx, t)
		}
		if c.pm2log != nil {
			c.read(ctx, c.pm2log)
		}
		if time.Since(lastSave) >= 5*time.Second {
			c.saveState()
			lastSave = time.Now()
		}
		select {
		case <-ctx.Done():
			return
		case <-poll.C:
		}
	}
}

// scan finds new files.
func (c *Collector) scan(ctx context.Context) {
	if c.PM2Home != "" {
		dir := filepath.Join(c.PM2Home, "logs")
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			m := pm2File.FindStringSubmatch(e.Name())
			if m == nil || c.tails[filepath.Join(dir, e.Name())] != nil {
				continue
			}
			stream := model.StreamStdout
			if m[2] == "error" {
				stream = model.StreamStderr
			}
			id, ok := c.source(ctx, model.Container{ID: "pm2:" + c.Host + "/" + m[1], Name: m[1], Image: "pm2", Project: "pm2", Service: m[1]})
			if !ok {
				continue
			}
			c.mu.Lock()
			c.apps[m[1]] = id
			c.mu.Unlock()
			c.tails[filepath.Join(dir, e.Name())] = &tail{path: filepath.Join(dir, e.Name()), name: m[1], source: id, stream: stream}
		}
		if c.pm2log == nil {
			c.pm2log = &tail{path: filepath.Join(c.PM2Home, "pm2.log")}
		}
	}
	for _, g := range c.Globs {
		paths, err := filepath.Glob(g)
		if err != nil {
			continue
		}
		for _, p := range paths {
			if abs, err := filepath.Abs(p); err == nil {
				p = abs
			}
			if c.tails[p] != nil || strings.HasSuffix(p, ".gz") || strings.HasSuffix(p, ".zst") {
				continue
			}
			if fi, err := os.Stat(p); err != nil || !fi.Mode().IsRegular() {
				continue
			}
			name := c.Name
			if name == "" {
				name = FileName(p)
			}
			stream := model.StreamStdout
			if strings.Contains(strings.ToLower(filepath.Base(p)), "err") {
				stream = model.StreamStderr
			}
			id, ok := c.source(ctx, model.Container{ID: "file:" + c.Host + ":" + p, Name: name, Image: p, Project: "files", Service: name})
			if !ok {
				continue
			}
			c.tails[p] = &tail{path: p, name: name, source: id, stream: stream}
		}
	}
}

// FileName is a readable source name for a log file: /var/log/nginx/access.log →
// nginx-access; generic names get their folder too.
func FileName(p string) string {
	base := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
	dir := filepath.Base(filepath.Dir(p))
	if dir == "logs" || dir == "log" || dir == "tmp" {
		dir = filepath.Base(filepath.Dir(filepath.Dir(p)))
	}
	if dir == "" || dir == "." || dir == "/" || dir == "var" || strings.HasPrefix(base, dir) {
		return base
	}
	return dir + "-" + base
}

func (c *Collector) source(ctx context.Context, m model.Container) (int64, bool) {
	c.mu.Lock()
	id, ok := c.sources[m.ID]
	c.mu.Unlock()
	if ok {
		return id, true
	}
	m.Host, m.State, m.StartedAt = c.Host, model.StateRunning, time.Now()
	id, err := c.Sink.Register(ctx, m)
	if err != nil {
		c.Log.Warn("files: cannot register", "name", m.Name, "err", err)
		return 0, false
	}
	c.mu.Lock()
	c.sources[m.ID] = id
	c.mu.Unlock()
	return id, true
}

// open opens a tail's file and decides where to start: where the last run stopped, else
// near the end.
func (c *Collector) open(t *tail) error {
	f, err := os.Open(t.path)
	if err != nil {
		return err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	first := t.f == nil && t.inode == 0
	if t.f != nil {
		t.f.Close()
	}
	t.f, t.inode, t.off, t.part = f, inode(fi), 0, nil
	if !first {
		return nil // a rotated-in file: all of it is new
	}
	c.mu.Lock()
	prev, known := c.seen[t.path]
	c.mu.Unlock()
	switch {
	case known && prev.Inode == t.inode && prev.Off <= fi.Size():
		t.off = prev.Off
	case known && prev.Inode != t.inode:
		// Rotated while we were away: the new file is all unread.
	case t.source == 0:
		t.off = fi.Size() // PM2's own log: only what happens from now on
	case fi.Size() > backfillBytes:
		t.off = fi.Size() - backfillBytes
		if _, err := f.Seek(t.off, io.SeekStart); err == nil {
			skipped, _ := bufio.NewReader(f).ReadBytes('\n') // start at a whole line
			t.off += int64(len(skipped))
		}
	}
	return nil
}

func (c *Collector) read(ctx context.Context, t *tail) {
	if t.f == nil {
		if c.open(t) != nil {
			return // not there yet, or gone
		}
	}
	c.drain(ctx, t)
	fi, err := os.Stat(t.path)
	if err != nil {
		return
	}
	switch {
	case inode(fi) != t.inode: // rotated by rename: the old file is drained, move on
		if c.open(t) == nil {
			c.drain(ctx, t)
		}
	case fi.Size() < t.off: // truncated in place (copytruncate, pm2 flush)
		t.off, t.part = 0, nil
		c.drain(ctx, t)
	}
}

func (c *Collector) drain(ctx context.Context, t *tail) {
	if _, err := t.f.Seek(t.off, io.SeekStart); err != nil {
		return
	}
	buf := make([]byte, 64<<10)
	for ctx.Err() == nil {
		n, err := t.f.Read(buf)
		if n > 0 {
			t.off += int64(n)
			t.part = append(t.part, buf[:n]...)
			for {
				i := bytes.IndexByte(t.part, '\n')
				if i < 0 {
					break
				}
				c.line(ctx, t, bytes.TrimRight(t.part[:i], "\r"))
				t.part = t.part[i+1:]
			}
			if len(t.part) > maxLine {
				c.line(ctx, t, t.part)
				t.part = nil
			}
		}
		if err != nil || n == 0 {
			return
		}
	}
}

func (c *Collector) line(ctx context.Context, t *tail, b []byte) {
	if t.source == 0 {
		c.pm2Event(ctx, string(b))
		return
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return
	}
	if c.OnLine != nil {
		c.OnLine(t.name, b)
	}
	_ = c.Sink.Submit(ctx, ingest.RawLine{SourceID: t.source, TS: time.Now(), Stream: t.stream, Line: string(b)})
}

var (
	pm2Exit   = regexp.MustCompile(`App \[([^\]:]+)(?::\d+)?\] exited with code \[(\d+)\](?: via signal \[(\w+)\])?`)
	pm2Online = regexp.MustCompile(`App \[([^\]:]+)(?::\d+)?\] online`)
	pm2Stop   = regexp.MustCompile(`Stopping app:(\S+)`)
)

// pm2Event turns PM2's own log into the events Docker gives us for containers.
func (c *Collector) pm2Event(ctx context.Context, s string) {
	app := func(name string) (int64, bool) {
		c.mu.Lock()
		defer c.mu.Unlock()
		// PM2 writes log files with the name's special characters replaced.
		id, ok := c.apps[name]
		if !ok {
			id, ok = c.apps[strings.ReplaceAll(name, " ", "-")]
		}
		return id, ok
	}
	now := time.Now()
	if m := pm2Stop.FindStringSubmatch(s); m != nil {
		if id, ok := app(m[1]); ok {
			c.Sink.RecordEvent(ctx, storage.Event{TS: now, SourceID: id, Kind: storage.EventStop, Message: "stopped by pm2"})
			c.Sink.Update(id, func(x *model.Container) { x.State = model.StateExited })
		}
	} else if m := pm2Exit.FindStringSubmatch(s); m != nil {
		if id, ok := app(m[1]); ok {
			code, _ := strconv.Atoi(m[2])
			c.Sink.RecordEvent(ctx, storage.Event{TS: now, SourceID: id, Kind: storage.EventDie, ExitCode: code, Message: "exited with code " + m[2]})
			c.Sink.Update(id, func(x *model.Container) { x.State, x.ExitCode, x.FinishedAt = model.StateExited, code, now })
		}
	} else if m := pm2Online.FindStringSubmatch(s); m != nil {
		if id, ok := app(m[1]); ok {
			c.Sink.RecordEvent(ctx, storage.Event{TS: now, SourceID: id, Kind: storage.EventStart, Message: "started"})
			c.Sink.Update(id, func(x *model.Container) {
				if !x.FinishedAt.IsZero() {
					x.RestartCount++
				}
				x.State, x.StartedAt = model.StateRunning, now
			})
		}
	}
}

func (c *Collector) statePath() string { return filepath.Join(c.StateDir, "files.json") }

func (c *Collector) loadState() {
	c.seen = map[string]offset{}
	if c.StateDir == "" {
		return
	}
	if b, err := os.ReadFile(c.statePath()); err == nil {
		_ = json.Unmarshal(b, &c.seen)
	}
}

func (c *Collector) saveState() {
	if c.StateDir == "" {
		return
	}
	for p, t := range c.tails {
		if t.f != nil {
			c.seen[p] = offset{Inode: t.inode, Off: t.off - int64(len(t.part))}
		}
	}
	for p := range c.seen { // forget files that are gone
		if _, err := os.Stat(p); errors.Is(err, os.ErrNotExist) {
			delete(c.seen, p)
		}
	}
	if len(c.seen) == 0 {
		return
	}
	b, _ := json.Marshal(c.seen)
	tmp := c.statePath() + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		_ = os.Rename(tmp, c.statePath())
	}
}
