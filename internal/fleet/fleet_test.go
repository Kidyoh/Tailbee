package fleet

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/kidyoh/tailbee/internal/ingest"
	"github.com/kidyoh/tailbee/internal/model"
	"github.com/kidyoh/tailbee/internal/registry"
	"github.com/kidyoh/tailbee/internal/storage"
	"github.com/kidyoh/tailbee/internal/storage/sqlite"
)

type capture struct {
	mu    sync.Mutex
	lines []ingest.RawLine
	evs   []storage.Event
}

func (c *capture) Submit(_ context.Context, l ingest.RawLine) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lines = append(c.lines, l)
	return nil
}

func (c *capture) RecordEvent(_ context.Context, ev storage.Event) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.evs = append(c.evs, ev)
}

func (c *capture) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.lines)
}

type env struct {
	store *sqlite.Store
	reg   *registry.Registry
	cap   *capture
	hub   *Hub
	srv   *httptest.Server
	mu    sync.Mutex
}

// newEnv runs a hub behind a test server whose handler can be swapped (to simulate a
// hub restart with the same database).
func newEnv(t *testing.T) *env {
	t.Helper()
	st, err := sqlite.Open(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	e := &env{store: st, reg: registry.New(), cap: &capture{}}
	e.hub = NewHub(st, e.reg, e.cap, e.cap, nil)
	e.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e.mu.Lock()
		h := e.hub
		e.mu.Unlock()
		h.Handler().ServeHTTP(w, r)
	}))
	t.Cleanup(e.srv.Close)
	return e
}

func (e *env) restartHub() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.hub = NewHub(e.store, registry.New(), e.cap, e.cap, nil)
}

func (e *env) agent(t *testing.T, token, state string) *Agent {
	t.Helper()
	a, err := NewAgent(AgentConfig{Hub: e.srv.URL, Token: token, StateFile: state, Insecure: true, Version: "test",
		FlushEvery: 20 * time.Millisecond, Retry: 20 * time.Millisecond}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestAgentShipsLinesEventsAndUpdates(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	e := newEnv(t)
	tok, _, err := e.hub.CreateJoinToken(ctx, "web-1", 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	a := e.agent(t, tok, filepath.Join(t.TempDir(), "state.json"))
	if err := a.Enroll(ctx, "web-1", "engine-abc"); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()

	local, err := a.Register(ctx, model.Container{ID: "c0ffee", Name: "api", Image: "api:1", Host: "ignored", State: model.StateRunning})
	if err != nil {
		t.Fatal(err)
	}
	base := time.Unix(1_800_000_000, 0)
	for i := 0; i < 500; i++ {
		if err := a.Submit(ctx, ingest.RawLine{SourceID: local, TS: base.Add(time.Duration(i) * time.Millisecond), Stream: model.StreamStderr, Line: fmt.Sprintf("line %d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	a.RecordEvent(ctx, storage.Event{TS: base, SourceID: local, Kind: storage.EventDie, ExitCode: 1})
	a.Update(local, func(c *model.Container) { c.Health = model.HealthUnhealthy })

	waitFor(t, "500 lines", func() bool { return e.cap.count() == 500 })
	e.cap.mu.Lock()
	first, evs := e.cap.lines[0], len(e.cap.evs)
	e.cap.mu.Unlock()
	src, ok := e.store.Source(first.SourceID)
	if !ok || src.Host != "web-1" || src.Name != "api" {
		t.Fatalf("source not registered with the agent's host: %+v", src)
	}
	if first.Stream != model.StreamStderr || first.Line != "line 0" || !first.TS.Equal(base) {
		t.Fatalf("line mangled: %+v", first)
	}
	waitFor(t, "event and update", func() bool {
		c, _ := e.reg.Get(first.SourceID)
		e.cap.mu.Lock()
		defer e.cap.mu.Unlock()
		return len(e.cap.evs) == 1 && c.Health == model.HealthUnhealthy
	})
	_ = evs

	// A single-use token is spent.
	b := e.agent(t, tok, "")
	if err := b.Enroll(ctx, "web-2", "engine-def"); err == nil {
		t.Fatal("a used single-use token enrolled a second host")
	}

	hosts, err := e.hub.Hosts(ctx)
	if err != nil || len(hosts) != 1 || hosts[0].Status != "online" || hosts[0].Containers != 1 {
		t.Fatalf("hosts: %+v %v", hosts, err)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("run: %v", err)
	}
}

func TestAgentSurvivesHubRestartWithoutLosingOrDuplicatingLines(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	e := newEnv(t)
	tok, _, _ := e.hub.CreateJoinToken(ctx, "fleet", -1, 0)
	a := e.agent(t, tok, "")
	if err := a.Enroll(ctx, "db-1", "engine-1"); err != nil {
		t.Fatal(err)
	}
	go func() { _ = a.Run(ctx) }()
	local, err := a.Register(ctx, model.Container{ID: "dbdbdb", Name: "db", State: model.StateRunning})
	if err != nil {
		t.Fatal(err)
	}
	send := func(from, n int) {
		for i := from; i < from+n; i++ {
			_ = a.Submit(ctx, ingest.RawLine{SourceID: local, TS: time.Unix(0, int64(i+1)), Stream: model.StreamStdout, Line: fmt.Sprint(i)})
		}
	}
	send(0, 100)
	waitFor(t, "first 100", func() bool { return e.cap.count() == 100 })

	e.restartHub() // forgets which sources belong to which agent
	send(100, 100)
	waitFor(t, "200 after the restart", func() bool { return e.cap.count() == 200 })
	time.Sleep(100 * time.Millisecond)
	e.cap.mu.Lock()
	defer e.cap.mu.Unlock()
	if len(e.cap.lines) != 200 {
		t.Fatalf("got %d lines, want exactly 200", len(e.cap.lines))
	}
	seen := map[string]bool{}
	for _, l := range e.cap.lines {
		if seen[l.Line] {
			t.Fatalf("duplicate line %q", l.Line)
		}
		seen[l.Line] = true
	}
}

func TestHubDropsAResentBatch(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	tok, _, _ := e.hub.CreateJoinToken(ctx, "", -1, 0)
	a := e.agent(t, tok, "")
	if err := a.Enroll(ctx, "h", "m"); err != nil {
		t.Fatal(err)
	}
	local, _ := a.Register(ctx, model.Container{ID: "x1", Name: "x"})
	hubID := a.hubID[local]
	req := PushRequest{Session: "s1", Seq: 7, Lines: []Line{{Source: hubID, TS: 1, Stream: 1, Text: "once"}}}
	for i := 0; i < 2; i++ {
		var resp PushResponse
		if err := a.authCall(ctx, "/push", req, &resp); err != nil {
			t.Fatal(err)
		}
	}
	if n := e.cap.count(); n != 1 {
		t.Fatalf("resent batch ingested %d times", n)
	}
}

func TestRevokedHostStops(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	e := newEnv(t)
	tok, _, _ := e.hub.CreateJoinToken(ctx, "", -1, 0)
	a := e.agent(t, tok, "")
	if err := a.Enroll(ctx, "gone", "m-gone"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Register(ctx, model.Container{ID: "g1", Name: "g"}); err != nil {
		t.Fatal(err)
	}
	hosts, _ := e.hub.Hosts(ctx)
	if err := e.hub.Revoke(ctx, hosts[0].ID, false); err != nil {
		t.Fatal(err)
	}
	err := a.Run(ctx)
	if !errors.Is(err, ErrRevoked) {
		t.Fatalf("Run after revoke: %v, want ErrRevoked", err)
	}
	// The machine can't come back with the same token while revoked.
	b := e.agent(t, tok, "")
	if err := b.Enroll(ctx, "gone", "m-gone"); err == nil {
		t.Fatal("a revoked machine enrolled again")
	}
}

func TestAgentEnrollsAgainWhenTheHubForgetsIt(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	e := newEnv(t)
	tok, _, _ := e.hub.CreateJoinToken(ctx, "", -1, 0)
	a := e.agent(t, tok, filepath.Join(t.TempDir(), "s.json"))
	if err := a.Enroll(ctx, "n", "m"); err != nil {
		t.Fatal(err)
	}
	hosts, _ := e.hub.Hosts(ctx)
	_ = e.hub.Revoke(ctx, hosts[0].ID, true) // removed on the hub: unknown credentials
	go func() { _ = a.Run(ctx) }()
	local, err := a.Register(ctx, model.Container{ID: "z", Name: "z"})
	if err != nil {
		t.Fatal(err)
	}
	_ = a.Submit(ctx, ingest.RawLine{SourceID: local, TS: time.Unix(5, 0), Line: "hello"})
	waitFor(t, "the line after re-enrolling", func() bool { return e.cap.count() == 1 })
}

func TestPlainHTTPNeedsOptIn(t *testing.T) {
	if _, err := NewAgent(AgentConfig{Hub: "http://hub:7070"}, nil); err == nil {
		t.Fatal("plain HTTP accepted without --insecure-http")
	}
	if _, err := NewAgent(AgentConfig{Hub: "https://hub", Fingerprint: "sha256:abcd"}, nil); err == nil {
		t.Fatal("short fingerprint accepted")
	}
}
