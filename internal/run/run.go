// Package run is what tailbee run does around someone's own command: pass its output
// through untouched, and hand each line to a sink on the side. The command always comes
// first: it never waits for Tailbee, whatever state the hub is in.
package run

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kidyoh/tailbee/internal/ingest"
	"github.com/kidyoh/tailbee/internal/model"
)

const maxLine = 64 << 10

// Tee copies everything written to it to Out at once, and queues complete lines.
type Tee struct {
	Out    io.Writer
	Stream model.Stream
	Queue  *Queue

	mu   sync.Mutex
	part []byte
}

func (t *Tee) Write(b []byte) (int, error) {
	n, err := t.Out.Write(b)
	t.mu.Lock()
	defer t.mu.Unlock()
	t.part = append(t.part, b...)
	for {
		i := bytes.IndexByte(t.part, '\n')
		if i < 0 {
			break
		}
		t.emit(t.part[:i])
		t.part = t.part[i+1:]
	}
	if len(t.part) > maxLine {
		t.emit(t.part)
		t.part = nil
	}
	return n, err
}

// Close queues what is left without a line ending.
func (t *Tee) Close() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.emit(t.part)
	t.part = nil
}

func (t *Tee) emit(b []byte) {
	b = bytes.TrimRight(b, "\r")
	if i := bytes.LastIndexByte(b, '\r'); i >= 0 {
		b = b[i+1:] // a progress bar redrawn in place: keep its last state
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return
	}
	t.Queue.Add(ingest.RawLine{TS: time.Now(), Stream: t.Stream, Line: string(b)})
}

// Queue holds lines until the hub takes them. A full queue drops lines instead of slowing
// the command down.
type Queue struct {
	ch      chan ingest.RawLine
	Dropped atomic.Int64
	Total   atomic.Int64
}

// NewQueue returns a queue for size lines.
func NewQueue(size int) *Queue { return &Queue{ch: make(chan ingest.RawLine, size)} }

// Add queues a line, or drops it when the queue is full.
func (q *Queue) Add(l ingest.RawLine) {
	q.Total.Add(1)
	select {
	case q.ch <- l:
	default:
		q.Dropped.Add(1)
	}
}

// Drain hands lines to submit until Close is called and the queue is empty, or ctx ends.
func (q *Queue) Drain(ctx context.Context, submit func(ingest.RawLine) error) {
	for {
		select {
		case l, ok := <-q.ch:
			if !ok || submit(l) != nil {
				return
			}
		case <-ctx.Done():
			return
		}
	}
}

// Close ends the queue; nothing may be added afterwards.
func (q *Queue) Close() { close(q.ch) }

var scriptRunners = map[string]bool{"npm": true, "pnpm": true, "yarn": true, "bun": true, "deno": true, "make": true, "just": true, "task": true, "composer": true, "poetry": true, "uv": true, "mvn": true, "gradle": true, "gradlew": true}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// Project is the name of the project dir is in: its package.json name, else the folder of
// the enclosing git repository, else dir itself.
func Project(dir string) string {
	if b, err := os.ReadFile(filepath.Join(dir, "package.json")); err == nil {
		var p struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(b, &p) == nil && p.Name != "" {
			return clean(p.Name[strings.LastIndex(p.Name, "/")+1:]) // @scope/name → name
		}
	}
	for d := dir; ; {
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil {
			return clean(filepath.Base(d))
		}
		up := filepath.Dir(d)
		if up == d {
			return clean(filepath.Base(dir))
		}
		d = up
	}
}

func clean(s string) string {
	s = strings.Trim(unsafeName.ReplaceAllString(s, "-"), "-.")
	if s == "" {
		return "app"
	}
	return s
}

// Name is a short, stable name for a command in a project: "npm run dev" in shop is
// shop-dev, "python worker.py" is shop-worker, "go run ./cmd/api" is shop-api.
func Name(project string, argv []string) string {
	if len(argv) == 0 {
		return project
	}
	cmd := strings.TrimSuffix(filepath.Base(argv[0]), ".exe")
	what := ""
	for _, a := range argv[1:] {
		if strings.HasPrefix(a, "-") || a == "run" || a == "exec" || (strings.Contains(a, "=") && !strings.ContainsAny(a, `/\`)) {
			continue
		}
		what = a
		break
	}
	if what == "." || what == "./..." || what == "" {
		what = cmd
	} else if !scriptRunners[cmd] {
		what = filepath.Base(what)
		if ext := filepath.Ext(what); ext != "" && ext != what {
			what = strings.TrimSuffix(what, ext)
		}
	}
	what = clean(what)
	if what == project || strings.HasPrefix(what, project+"-") {
		return what
	}
	return project + "-" + what
}
