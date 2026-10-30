// Package kube collects container logs on a Kubernetes node: it follows the kubelet's log
// files under /var/log/pods (CRI format, through rotation) and watches the node's pods
// through the Kubernetes API for metadata, restarts, OOM kills and deploys. It feeds the same
// Sink as the Docker watcher, so a node is just another host to the hub.
package kube

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/kidyoh/tailbee/internal/ingest"
	"github.com/kidyoh/tailbee/internal/model"
)

// CRILine is one line of a CRI log file:
//
//	2026-10-29T12:00:00.123456789Z stdout F the message
//
// "P" marks a partial line (the runtime split a long line); "F" ends it.
type CRILine struct {
	TS      time.Time
	Stream  model.Stream
	Partial bool
	Text    string
}

// ParseCRI parses one line; ok is false for malformed lines.
func ParseCRI(b []byte) (CRILine, bool) {
	var l CRILine
	b = bytes.TrimRight(b, "\r\n")
	ts, rest, ok := bytes.Cut(b, []byte(" "))
	if !ok {
		return l, false
	}
	t, err := time.Parse(time.RFC3339Nano, string(ts))
	if err != nil {
		return l, false
	}
	stream, rest, ok := bytes.Cut(rest, []byte(" "))
	if !ok {
		return l, false
	}
	switch string(stream) {
	case "stdout":
		l.Stream = model.StreamStdout
	case "stderr":
		l.Stream = model.StreamStderr
	default:
		return l, false
	}
	tag, text, ok := bytes.Cut(rest, []byte(" "))
	if !ok { // an empty line: "… stdout F"
		tag, text = rest, nil
	}
	if len(tag) == 0 {
		return l, false
	}
	// The tag may carry more flags separated by ':' in the future; P/F comes first.
	l.Partial = tag[0] == 'P'
	l.TS, l.Text = t, string(text)
	return l, true
}

// PodDir describes /var/log/pods/<namespace>_<pod>_<uid>.
type PodDir struct {
	Namespace, Pod, UID string
}

// ParsePodDir splits a pod log directory name. Pod names can't contain '_', namespaces
// neither, so the split is unambiguous.
func ParsePodDir(name string) (PodDir, bool) {
	parts := strings.Split(name, "_")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return PodDir{}, false
	}
	return PodDir{Namespace: parts[0], Pod: parts[1], UID: parts[2]}, true
}

// ContainerKey identifies a container's log directory.
type ContainerKey struct {
	PodDir
	Container string
}

// ExtID is the source's identity on the hub.
func (k ContainerKey) ExtID() string { return "k8s:" + k.UID + "/" + k.Container }

// Name is how the container appears: pod/container.
func (k ContainerKey) Name() string { return k.Pod + "/" + k.Container }

// currentLog returns the active log file of a container directory: the highest restart
// number's "<n>.log" (rotated files are "<n>.log.<timestamp>", maybe gzip'd).
func currentLog(dir string) (string, int, bool) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", 0, false
	}
	best, bestN := "", -1
	for _, e := range entries {
		n, ok := strings.CutSuffix(e.Name(), ".log")
		if !ok {
			continue
		}
		v, err := strconv.Atoi(n)
		if err != nil {
			continue
		}
		if v > bestN {
			best, bestN = filepath.Join(dir, e.Name()), v
		}
	}
	return best, bestN, bestN >= 0
}

func inode(fi os.FileInfo) uint64 {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return st.Ino
	}
	return 0
}

// Emit receives complete lines for a source.
type Emit func(ctx context.Context, l ingest.RawLine) error

// follower tails one container's active log file through rotation and restarts.
type follower struct {
	key      ContainerKey
	dir      string
	sourceID int64
	since    time.Time // skip lines at or before (already stored)
	backfill int64     // bytes to read back on first sight (zero checkpoint)
	emit     Emit
	poll     time.Duration

	f       *os.File
	path    string
	ino     uint64
	off     int64
	partial strings.Builder
	pTS     time.Time
	pStream model.Stream
}

func (fl *follower) open(path string, fromEnd bool) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	if fl.f != nil {
		fl.f.Close()
	}
	fl.f, fl.path, fl.ino, fl.off = f, path, inode(fi), 0
	if fromEnd && fl.since.IsZero() && fi.Size() > fl.backfill {
		// First sight: start near the end, at a line boundary.
		fl.off = fi.Size() - fl.backfill
		if _, err := f.Seek(fl.off, io.SeekStart); err == nil {
			br := bufio.NewReader(f)
			skipped, _ := br.ReadBytes('\n')
			fl.off += int64(len(skipped))
		}
	}
	_, err = f.Seek(fl.off, io.SeekStart)
	return err
}

// drain reads whatever is new in the open file.
func (fl *follower) drain(ctx context.Context) error {
	if fl.f == nil {
		return nil
	}
	br := bufio.NewReaderSize(fl.f, 64<<10)
	for {
		line, err := br.ReadBytes('\n')
		if len(line) > 0 && line[len(line)-1] == '\n' {
			fl.off += int64(len(line))
			if perr := fl.handle(ctx, line); perr != nil {
				return perr
			}
		} else if len(line) > 0 {
			// An incomplete line at EOF: come back for the rest.
			if _, serr := fl.f.Seek(fl.off, io.SeekStart); serr != nil {
				return serr
			}
			return nil
		}
		if errors.Is(err, io.EOF) {
			_, serr := fl.f.Seek(fl.off, io.SeekStart)
			return serr
		}
		if err != nil {
			return err
		}
	}
}

func (fl *follower) handle(ctx context.Context, raw []byte) error {
	l, ok := ParseCRI(raw)
	if !ok {
		return nil
	}
	if l.Partial {
		if fl.partial.Len() == 0 {
			fl.pTS, fl.pStream = l.TS, l.Stream
		}
		if fl.partial.Len() < 1<<20 {
			fl.partial.WriteString(l.Text)
		}
		return nil
	}
	ts, stream, text := l.TS, l.Stream, l.Text
	if fl.partial.Len() > 0 {
		fl.partial.WriteString(l.Text)
		ts, stream, text = fl.pTS, fl.pStream, fl.partial.String()
		fl.partial.Reset()
	}
	if !fl.since.IsZero() && !ts.After(fl.since) {
		return nil
	}
	return fl.emit(ctx, ingest.RawLine{SourceID: fl.sourceID, TS: ts, Stream: stream, Line: text})
}

// run follows until ctx ends or the container's directory disappears.
func (fl *follower) run(ctx context.Context) {
	defer func() {
		if fl.f != nil {
			fl.f.Close()
		}
	}()
	first := true
	t := time.NewTicker(fl.poll)
	defer t.Stop()
	for {
		path, _, ok := currentLog(fl.dir)
		switch {
		case !ok:
			if _, err := os.Stat(fl.dir); errors.Is(err, os.ErrNotExist) {
				_ = fl.drain(ctx)
				return
			}
		case fl.f == nil:
			if fl.open(path, first) == nil {
				first = false
			}
		default:
			// Rotation (the file was renamed and a new one created) or a restart (a higher
			// <n>.log): finish the old file through the open descriptor, then switch.
			fi, err := os.Stat(path)
			if err == nil && (path != fl.path || inode(fi) != fl.ino || fi.Size() < fl.off) {
				_ = fl.drain(ctx)
				if path == fl.path && inode(fi) == fl.ino {
					fl.off = 0 // truncated in place (copytruncate)
					_, _ = fl.f.Seek(0, io.SeekStart)
				} else {
					_ = fl.open(path, false)
				}
			}
		}
		if err := fl.drain(ctx); err != nil && ctx.Err() != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Logs discovers container log directories under root (normally /var/log/pods) and runs a
// follower for each.
type Logs struct {
	Root     string
	Poll     time.Duration // default 250 ms
	Backfill int64         // bytes read back for a container seen for the first time (default 128 KiB)
	// Start is called for each new container directory; it returns the source ID and the
	// checkpoint, or ok=false to ignore it.
	Start func(ctx context.Context, k ContainerKey) (sourceID int64, since time.Time, ok bool)
	Emit  Emit

	mu      sync.Mutex
	running map[string]context.CancelFunc
}

// Run scans every few seconds until ctx ends.
func (l *Logs) Run(ctx context.Context) {
	if l.Poll <= 0 {
		l.Poll = 250 * time.Millisecond
	}
	if l.Backfill <= 0 {
		l.Backfill = 128 << 10
	}
	l.mu.Lock()
	l.running = map[string]context.CancelFunc{}
	l.mu.Unlock()
	var wg sync.WaitGroup
	scan := func() {
		pods, _ := os.ReadDir(l.Root)
		for _, p := range pods {
			pd, ok := ParsePodDir(p.Name())
			if !ok || !p.IsDir() {
				continue
			}
			containers, _ := os.ReadDir(filepath.Join(l.Root, p.Name()))
			for _, c := range containers {
				if !c.IsDir() {
					continue
				}
				dir := filepath.Join(l.Root, p.Name(), c.Name())
				l.mu.Lock()
				_, running := l.running[dir]
				l.mu.Unlock()
				if running {
					continue
				}
				key := ContainerKey{PodDir: pd, Container: c.Name()}
				src, since, ok := l.Start(ctx, key)
				if !ok {
					continue
				}
				fctx, cancel := context.WithCancel(ctx)
				l.mu.Lock()
				l.running[dir] = cancel
				l.mu.Unlock()
				fl := &follower{key: key, dir: dir, sourceID: src, since: since, backfill: l.Backfill, emit: l.Emit, poll: l.Poll}
				wg.Add(1)
				go func() {
					defer wg.Done()
					fl.run(fctx)
					l.mu.Lock()
					delete(l.running, dir)
					l.mu.Unlock()
				}()
			}
		}
	}
	scan()
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			wg.Wait()
			return
		case <-t.C:
			scan()
		}
	}
}

// Running lists the directories being followed (for status and tests).
func (l *Logs) Running() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]string, 0, len(l.running))
	for d := range l.running {
		out = append(out, d)
	}
	sort.Strings(out)
	return out
}
