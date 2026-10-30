package fleet_test

import (
	"context"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kidyoh/tailbee/internal/fleet"
	"github.com/kidyoh/tailbee/internal/ingest"
	"github.com/kidyoh/tailbee/internal/registry"
	"github.com/kidyoh/tailbee/internal/storage"
	"github.com/kidyoh/tailbee/internal/storage/query"
	"github.com/kidyoh/tailbee/internal/storage/sqlite"
)

type events struct {
	mu  sync.Mutex
	all []storage.Event
}

func (e *events) RecordEvent(_ context.Context, ev storage.Event) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.all = append(e.all, ev)
}

func (e *events) find(src int64, kind string) *storage.Event {
	e.mu.Lock()
	defer e.mu.Unlock()
	for i := range e.all {
		if e.all[i].SourceID == src && e.all[i].Kind == kind {
			ev := e.all[i]
			return &ev
		}
	}
	return nil
}

type hubEnv struct {
	store *sqlite.Store
	reg   *registry.Registry
	hub   *fleet.Hub
	evs   *events
	srv   *httptest.Server
	fp    string
}

func startHub(t *testing.T) *hubEnv {
	t.Helper()
	store, err := sqlite.Open(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	reg := registry.New()
	pipe := ingest.NewPipeline(ingest.Config{FlushInterval: 20 * time.Millisecond}, store, ingest.NewHub(), ingest.NewMeter(), slog.Default())
	pctx, stopPipe := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { pipe.Run(pctx); close(done) }()
	evs := &events{}
	hub := fleet.NewHub(store, reg, pipe, evs, slog.Default())
	srv := httptest.NewTLSServer(hub.Handler())
	t.Cleanup(func() { srv.Close(); stopPipe(); <-done; store.Close() })
	return &hubEnv{store: store, reg: reg, hub: hub, evs: evs, srv: srv, fp: fleet.Fingerprint(srv.Certificate().Raw)}
}

// linesOf returns the stored messages of one container, oldest first.
func linesOf(t *testing.T, h *hubEnv, name, host string) []string {
	t.Helper()
	q, err := query.Parse(fmt.Sprintf("container:%s host:%s", name, host), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	res, err := h.store.Search(context.Background(), storage.SearchRequest{Query: q, Limit: 10000})
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(res.Entries))
	for i := len(res.Entries) - 1; i >= 0; i-- {
		out = append(out, res.Entries[i].Message)
	}
	return out
}

func sourceID(h *hubEnv, name, host string) int64 {
	for _, c := range h.reg.List() {
		if c.Name == name && c.Host == host {
			return c.SourceID
		}
	}
	return 0
}

func eventually(t *testing.T, what string, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out after %s waiting for %s", timeout, what)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// numbered checks that lines are "n=1".."n=N" exactly once each, in order.
func numbered(t *testing.T, lines []string, n int) {
	t.Helper()
	got := make([]int, 0, len(lines))
	for _, l := range lines {
		v, err := strconv.Atoi(strings.TrimPrefix(l, "n="))
		if err != nil {
			t.Fatalf("unexpected line %q", l)
		}
		got = append(got, v)
	}
	if !sort.IntsAreSorted(got) {
		t.Fatalf("lines out of order")
	}
	if len(got) != n {
		seen := map[int]int{}
		for _, v := range got {
			seen[v]++
		}
		var dup, missing []int
		for i := 1; i <= n; i++ {
			if seen[i] == 0 {
				missing = append(missing, i)
			} else if seen[i] > 1 {
				dup = append(dup, i)
			}
		}
		t.Fatalf("got %d lines, want %d (missing %v, duplicated %v)", len(got), n, head(missing), head(dup))
	}
}

func head(v []int) []int {
	if len(v) > 10 {
		return v[:10]
	}
	return v
}
