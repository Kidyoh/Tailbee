package files

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kidyoh/tailbee/internal/ingest"
	"github.com/kidyoh/tailbee/internal/model"
	"github.com/kidyoh/tailbee/internal/storage"
)

type fakeSink struct {
	mu     sync.Mutex
	srcs   map[int64]model.Container
	lines  []ingest.RawLine
	events []storage.Event
}

func (f *fakeSink) Register(_ context.Context, c model.Container) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.srcs == nil {
		f.srcs = map[int64]model.Container{}
	}
	id := int64(len(f.srcs) + 1)
	f.srcs[id] = c
	return id, nil
}
func (f *fakeSink) Update(id int64, fn func(*model.Container)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c := f.srcs[id]
	fn(&c)
	f.srcs[id] = c
}
func (f *fakeSink) Submit(_ context.Context, l ingest.RawLine) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lines = append(f.lines, l)
	return nil
}
func (f *fakeSink) RecordEvent(_ context.Context, e storage.Event) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, e)
}
func (f *fakeSink) text() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, l := range f.lines {
		out = append(out, l.Line)
	}
	return strings.Join(out, ",")
}

func start(t *testing.T, c *Collector) (stop func()) {
	t.Helper()
	c.Poll = 10 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { c.Run(ctx); close(done) }()
	return func() { cancel(); <-done }
}

func wait(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(6 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatal("timed out: " + what)
}

func add(t *testing.T, path, s string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(s); err != nil {
		t.Fatal(err)
	}
}

func TestFollowsThroughRotationTruncationAndRestart(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "app.log")
	add(t, p, "a\nb\npart")
	s := &fakeSink{}
	c := &Collector{Globs: []string{filepath.Join(dir, "*.log")}, StateDir: dir, Sink: s}
	stop := start(t, c)
	wait(t, "existing lines", func() bool { return s.text() == "a,b" })
	add(t, p, "ial\n")
	wait(t, "a line written in two parts", func() bool { return s.text() == "a,b,partial" })

	_ = os.Rename(p, p+".1")
	add(t, p+".1", "late\n") // the app still has the old file open
	add(t, p, "new\n")
	wait(t, "rotation by rename", func() bool { return s.text() == "a,b,partial,late,new" })

	_ = os.Truncate(p, 0)
	wait(t, "noticing the truncation", func() bool { time.Sleep(50 * time.Millisecond); return true })
	add(t, p, "x\n")
	wait(t, "truncation in place", func() bool { return strings.HasSuffix(s.text(), "new,x") })
	stop()

	// While stopped, more is written: the next run continues, without repeats.
	add(t, p, "away\n")
	s2 := &fakeSink{}
	stop = start(t, &Collector{Globs: c.Globs, StateDir: dir, Sink: s2})
	defer stop()
	wait(t, "resume", func() bool { return s2.text() == "away" })
}

func TestPM2AppsAndTheirCrashes(t *testing.T) {
	home := t.TempDir()
	logs := filepath.Join(home, "logs")
	_ = os.Mkdir(logs, 0o755)
	add(t, filepath.Join(logs, "api-out-0.log"), "hello\n")
	add(t, filepath.Join(logs, "api-error-0.log"), "boom\n")
	add(t, filepath.Join(home, "pm2.log"), "2026-01-01T00:00:00: PM2 log: App [api:0] exited with code [1] via signal [SIGINT]\n")
	if got := PM2Apps(home); len(got) != 1 || got[0] != "api" {
		t.Fatalf("apps: %q", got)
	}
	s := &fakeSink{}
	c := &Collector{PM2Home: home, Sink: s}
	defer start(t, c)()
	wait(t, "both files", func() bool { return len(s.text()) == len("hello,boom") })
	if len(s.srcs) != 1 {
		t.Fatalf("one app must be one source, got %d", len(s.srcs))
	}
	for _, l := range s.lines {
		if (l.Line == "boom") != (l.Stream == model.StreamStderr) {
			t.Errorf("%q on stream %v", l.Line, l.Stream)
		}
	}
	if len(s.events) != 0 {
		t.Fatalf("old crashes must not be reported again: %v", s.events)
	}
	add(t, filepath.Join(home, "pm2.log"), "2026-01-01T00:00:01: PM2 log: App [api:0] exited with code [3] via signal [SIGINT]\n2026-01-01T00:00:01: PM2 log: App [api:0] online\n")
	wait(t, "events", func() bool { s.mu.Lock(); defer s.mu.Unlock(); return len(s.events) == 2 })
	if e := s.events[0]; e.Kind != storage.EventDie || e.ExitCode != 3 || s.events[1].Kind != storage.EventStart {
		t.Errorf("events: %+v", s.events)
	}
	if c := s.srcs[1]; c.State != model.StateRunning || c.RestartCount != 1 {
		t.Errorf("state %v restarts %d", c.State, c.RestartCount)
	}
}

func TestFileName(t *testing.T) {
	for p, want := range map[string]string{
		"/var/log/nginx/access.log": "nginx-access", "/var/log/syslog": "syslog", "/srv/shop/logs/app.log": "shop-app", "/srv/api/api.log": "api",
	} {
		if got := FileName(p); got != want {
			t.Errorf("%s: %q, want %q", p, got, want)
		}
	}
}
