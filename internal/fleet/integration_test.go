//go:build integration

// Multi-host integration test against real Docker daemons: a hub plus one agent per daemon,
// over TLS with a pinned certificate. Each daemon stands in for a separate host.
//
//	TAILBEE_TEST_DOCKER_HOSTS=unix:///var/run/docker.sock,unix:///var/run/docker2.sock \
//	TAILBEE_TEST_IMAGE=busybox:1.36 TAILBEE_TEST_IMAGE_NEXT=busybox:1.37 \
//	go test -tags integration -run Fleet -v ./internal/fleet/
package fleet_test

import (
	"context"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"

	"github.com/kidyoh/tailbee/internal/docker"
	"github.com/kidyoh/tailbee/internal/fleet"
	"github.com/kidyoh/tailbee/internal/ingest"
	"github.com/kidyoh/tailbee/internal/model"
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

type agentEnv struct {
	agent  *fleet.Agent
	cancel context.CancelFunc
	done   chan error
}

// startAgent runs an agent against one Docker daemon, as `tailbee agent` does.
func startAgent(t *testing.T, h *hubEnv, dockerHost, name, token, state string) *agentEnv {
	t.Helper()
	ag, err := fleet.NewAgent(fleet.AgentConfig{Hub: h.srv.URL, Token: token, StateFile: state, Fingerprint: h.fp, Version: "test",
		FlushEvery: 50 * time.Millisecond, Retry: 50 * time.Millisecond}, slog.Default().With("agent", name))
	if err != nil {
		t.Fatal(err)
	}
	w, err := docker.New(docker.Options{Host: dockerHost, Backfill: 1000, IgnoreLabel: "tailbee.ignore"}, ag, slog.Default().With("agent", name))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	if _, err := w.Ping(ctx); err != nil {
		t.Fatalf("docker %s: %v", dockerHost, err)
	}
	_, engine := w.Identity()
	if err := ag.Enroll(ctx, name, "docker:"+engine); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	wdone := make(chan struct{})
	go func() { w.Run(ctx); close(wdone) }()
	go func() {
		err := ag.Run(ctx)
		cancel() // as `tailbee agent` does: the watcher stops with the agent
		<-wdone
		done <- err
	}()
	return &agentEnv{agent: ag, cancel: cancel, done: done}
}

func (a *agentEnv) stop() error {
	a.cancel()
	return <-a.done
}

func dockerFor(t *testing.T, host string) *client.Client {
	t.Helper()
	cli, err := client.New(client.WithHost(host))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cli.Ping(context.Background(), client.PingOptions{}); err != nil {
		t.Skipf("docker %s unavailable: %v", host, err)
	}
	return cli
}

func run(t *testing.T, cli *client.Client, name, image, script string) string {
	t.Helper()
	ctx := context.Background()
	res, err := cli.ContainerCreate(ctx, client.ContainerCreateOptions{
		Name:       name,
		Config:     &container.Config{Image: image, Cmd: []string{"sh", "-c", script}},
		HostConfig: &container.HostConfig{NetworkMode: "none"},
	})
	if err != nil {
		t.Fatalf("create %s: %v", name, err)
	}
	t.Cleanup(func() { cli.ContainerRemove(context.Background(), res.ID, client.ContainerRemoveOptions{Force: true}) })
	if _, err := cli.ContainerStart(ctx, res.ID, client.ContainerStartOptions{}); err != nil {
		t.Fatalf("start %s: %v", name, err)
	}
	return res.ID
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

func TestFleetAcrossTwoDockerHosts(t *testing.T) {
	hosts := strings.Split(os.Getenv("TAILBEE_TEST_DOCKER_HOSTS"), ",")
	if len(hosts) < 2 || hosts[0] == "" {
		t.Skip("set TAILBEE_TEST_DOCKER_HOSTS to two Docker endpoints")
	}
	img, next := os.Getenv("TAILBEE_TEST_IMAGE"), os.Getenv("TAILBEE_TEST_IMAGE_NEXT")
	if img == "" || next == "" {
		t.Skip("set TAILBEE_TEST_IMAGE and TAILBEE_TEST_IMAGE_NEXT (two tags present on both daemons)")
	}
	d1, d2 := dockerFor(t, hosts[0]), dockerFor(t, hosts[1])
	h := startHub(t)
	ctx := context.Background()
	token, _, err := h.hub.CreateJoinToken(ctx, "test fleet", -1, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	stateDir := t.TempDir()
	web := startAgent(t, h, hosts[0], "web-1", token, filepath.Join(stateDir, "web.json"))
	db := startAgent(t, h, hosts[1], "db-1", token, filepath.Join(stateDir, "db.json"))
	defer db.stop()

	suffix := strconv.FormatInt(time.Now().UnixNano()%1e6, 36)
	// Same container name on both hosts: they must stay apart.
	run(t, d1, "api-"+suffix, img, `for i in $(seq 1 300); do echo n=$i; done; sleep 2`)
	run(t, d2, "api-"+suffix, img, `for i in $(seq 1 200); do echo n=$i; done; sleep 2`)
	crash := run(t, d2, "worker-"+suffix, img, `echo starting; sleep 1; echo "panic: boom" >&2; exit 3`)
	_ = crash

	t.Run("lines arrive once per host", func(t *testing.T) {
		eventually(t, "300 lines from web-1", 30*time.Second, func() bool { return len(linesOf(t, h, "api-"+suffix, "web-1")) >= 300 })
		eventually(t, "200 lines from db-1", 30*time.Second, func() bool { return len(linesOf(t, h, "api-"+suffix, "db-1")) >= 200 })
		time.Sleep(500 * time.Millisecond)
		numbered(t, linesOf(t, h, "api-"+suffix, "web-1"), 300)
		numbered(t, linesOf(t, h, "api-"+suffix, "db-1"), 200)
	})

	t.Run("crash is recorded with its exit code", func(t *testing.T) {
		eventually(t, "worker registered", 20*time.Second, func() bool { return sourceID(h, "worker-"+suffix, "db-1") != 0 })
		src := sourceID(h, "worker-"+suffix, "db-1")
		eventually(t, "die event", 20*time.Second, func() bool { return h.evs.find(src, storage.EventDie) != nil })
		if ev := h.evs.find(src, storage.EventDie); ev.ExitCode != 3 {
			t.Fatalf("die event exit code %d, want 3", ev.ExitCode)
		}
		eventually(t, "both worker lines", 10*time.Second, func() bool { return len(linesOf(t, h, "worker-"+suffix, "db-1")) == 2 })
		if lines := linesOf(t, h, "worker-"+suffix, "db-1"); lines[1] != "panic: boom" {
			t.Fatalf("worker lines: %q", lines)
		}
		eventually(t, "exited state", 10*time.Second, func() bool {
			c, _ := h.reg.Get(src)
			return c.State == model.StateExited && c.ExitCode == 3
		})
	})

	t.Run("a new image for the same service is a deploy", func(t *testing.T) {
		name := "shop-" + suffix
		first := run(t, d1, name, img, `echo v1; sleep 30`)
		eventually(t, "first version registered", 20*time.Second, func() bool { return len(linesOf(t, h, name, "web-1")) == 1 })
		_, _ = d1.ContainerRemove(ctx, first, client.ContainerRemoveOptions{Force: true})
		run(t, d1, name, next, `echo v2; sleep 30`)
		eventually(t, "second version", 20*time.Second, func() bool { return len(linesOf(t, h, name, "web-1")) == 2 })
		var deploy *storage.Event
		eventually(t, "deploy event", 20*time.Second, func() bool {
			for _, c := range h.reg.List() {
				if c.Name == name && c.Host == "web-1" {
					if ev := h.evs.find(c.SourceID, storage.EventDeploy); ev != nil {
						deploy = ev
						return true
					}
				}
			}
			return false
		})
		if deploy.Attrs["image"] != next || deploy.Attrs["previous"] != img {
			t.Fatalf("deploy attrs: %v", deploy.Attrs)
		}
	})

	t.Run("an agent stopped mid-stream resumes without gaps or duplicates", func(t *testing.T) {
		name := "stream-" + suffix
		run(t, d1, name, img, `for i in $(seq 1 600); do echo n=$i; sleep 0.01; done; sleep 30`)
		eventually(t, "some lines", 20*time.Second, func() bool { return len(linesOf(t, h, name, "web-1")) > 50 })
		if err := web.stop(); err != nil {
			t.Fatalf("stop agent: %v", err)
		}
		time.Sleep(2 * time.Second) // the container keeps logging while no agent runs
		// Same state file: no join token needed this time.
		web = startAgent(t, h, hosts[0], "web-1", "", filepath.Join(stateDir, "web.json"))
		eventually(t, "all 600 lines", 40*time.Second, func() bool { return len(linesOf(t, h, name, "web-1")) >= 600 })
		time.Sleep(500 * time.Millisecond)
		numbered(t, linesOf(t, h, name, "web-1"), 600)
	})

	t.Run("hosts are listed and a revoked one stops", func(t *testing.T) {
		list, err := h.hub.Hosts(ctx)
		if err != nil || len(list) != 2 {
			t.Fatalf("hosts: %+v %v", list, err)
		}
		var webID int64
		for _, x := range list {
			if x.Status != "online" {
				t.Fatalf("host %s is %s", x.Name, x.Status)
			}
			if x.Name == "web-1" {
				webID = x.ID
			}
		}
		if err := h.hub.Revoke(ctx, webID, false); err != nil {
			t.Fatal(err)
		}
		select {
		case err := <-web.done:
			if err == nil || !strings.Contains(err.Error(), "revoked") {
				t.Fatalf("agent ended with %v, want revoked", err)
			}
		case <-time.After(30 * time.Second):
			t.Fatal("revoked agent kept running")
		}
	})
}
