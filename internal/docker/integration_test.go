//go:build integration

// Integration tests against a real Docker daemon: go test -tags integration ./internal/docker/
package docker_test

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"

	"github.com/kidyoh/tailbee/internal/docker"
	"github.com/kidyoh/tailbee/internal/ingest"
	"github.com/kidyoh/tailbee/internal/model"
	"github.com/kidyoh/tailbee/internal/registry"
	"github.com/kidyoh/tailbee/internal/storage"
	"github.com/kidyoh/tailbee/internal/storage/query"
	"github.com/kidyoh/tailbee/internal/storage/sqlite"
)

const image = "alpine:3.20"

// noisyScript prints a mix of levels on stdout and stderr, including JSON, then keeps ticking.
const noisyScript = `i=0; while true; do i=$((i+1));
echo "INFO request handled n=$i request_id=req-$i";
echo "{\"level\":\"warn\",\"msg\":\"slow\",\"n\":$i}";
if [ $((i % 3)) -eq 0 ]; then echo "ERROR boom n=$i" >&2; fi;
sleep 0.1; done`

func dockerClient(t *testing.T) *client.Client {
	t.Helper()
	cli, err := client.New(client.FromEnv)
	if err != nil {
		t.Skipf("docker unavailable: %v", err)
	}
	if _, err := cli.Ping(context.Background(), client.PingOptions{}); err != nil {
		t.Skipf("docker unavailable: %v", err)
	}
	return cli
}

func runContainer(t *testing.T, cli *client.Client, name string, labels map[string]string) string {
	t.Helper()
	ctx := context.Background()
	if _, err := cli.ImageInspect(ctx, image); err != nil {
		rc, err := cli.ImagePull(ctx, image, client.ImagePullOptions{})
		if err != nil {
			t.Fatalf("pull: %v", err)
		}
		_ = rc.Wait(ctx)
	}
	res, err := cli.ContainerCreate(ctx, client.ContainerCreateOptions{
		Name:   name,
		Config: &container.Config{Image: image, Cmd: []string{"sh", "-c", noisyScript}, Labels: labels},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	t.Cleanup(func() {
		cli.ContainerRemove(context.Background(), res.ID, client.ContainerRemoveOptions{Force: true})
	})
	if _, err := cli.ContainerStart(ctx, res.ID, client.ContainerStartOptions{}); err != nil {
		t.Fatalf("start: %v", err)
	}
	return res.ID
}

type harness struct {
	store  *sqlite.Store
	reg    *registry.Registry
	cancel context.CancelFunc
	done   chan struct{}
}

func startHub(t *testing.T, dir string) *harness {
	t.Helper()
	store, err := sqlite.Open(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	reg := registry.New()
	pipe := ingest.NewPipeline(ingest.Config{FlushInterval: 20 * time.Millisecond}, store, ingest.NewHub(), ingest.NewMeter(), slog.Default())
	w, err := docker.New(docker.Options{Backfill: 1000}, &docker.LocalSink{Registry: reg, Store: store, Pipe: pipe}, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	pipeCtx, stopPipe := context.WithCancel(context.Background())
	pipeDone := make(chan struct{})
	go func() { pipe.Run(pipeCtx); close(pipeDone) }()
	done := make(chan struct{})
	go func() {
		w.Run(ctx)
		stopPipe()
		<-pipeDone
		close(done)
	}()
	return &harness{store: store, reg: reg, cancel: cancel, done: done}
}

func (h *harness) stop() {
	h.cancel()
	<-h.done
	h.store.Close()
}

func search(t *testing.T, s storage.Store, q string) []model.Entry {
	t.Helper()
	pq, err := query.Parse(q, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	res, err := s.Search(context.Background(), storage.SearchRequest{Query: pq, Limit: 5000})
	if err != nil {
		t.Fatal(err)
	}
	return res.Entries
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestDiscoverAndResume(t *testing.T) {
	cli := dockerClient(t)
	name := fmt.Sprintf("tailbee-it-%d", time.Now().UnixNano())
	dir := t.TempDir()

	h := startHub(t, dir)
	runContainer(t, cli, name, map[string]string{"com.docker.compose.project": "itest", "com.docker.compose.service": "noisy"})

	waitFor(t, "container registered", func() bool {
		for _, c := range h.reg.List() {
			if c.Name == name && c.State == model.StateRunning && c.Project == "itest" {
				return true
			}
		}
		return false
	})
	waitFor(t, "errors ingested", func() bool { return len(search(t, h.store, "container:"+name+" level:error")) >= 3 })

	all := search(t, h.store, "container:"+name)
	var sawStderr, sawJSON bool
	for _, e := range all {
		if e.Stream == model.StreamStderr && e.Level == model.LevelError && strings.HasPrefix(e.Message, "ERROR boom") {
			sawStderr = true
		}
		if e.Level == model.LevelWarn && e.Fields["msg"] == "slow" {
			sawJSON = true
		}
	}
	if !sawStderr || !sawJSON {
		t.Fatalf("stderr=%v json=%v in %d entries", sawStderr, sawJSON, len(all))
	}
	h.stop()

	// Restart: the reader resumes from the checkpoint, so no line is stored twice.
	time.Sleep(500 * time.Millisecond)
	h = startHub(t, dir)
	defer h.stop()
	before := len(all)
	waitFor(t, "new lines after restart", func() bool { return len(search(t, h.store, "container:"+name)) > before+20 })
	seen := map[string]int{}
	for _, e := range search(t, h.store, "container:"+name+" request_id:req-*") {
		seen[e.RequestID]++
	}
	for rid, n := range seen {
		if n > 1 {
			t.Fatalf("%s stored %d times after restart", rid, n)
		}
	}
}

func TestContainerStopUpdatesState(t *testing.T) {
	cli := dockerClient(t)
	name := fmt.Sprintf("tailbee-it-stop-%d", time.Now().UnixNano())
	h := startHub(t, t.TempDir())
	defer h.stop()
	id := runContainer(t, cli, name, nil)
	waitFor(t, "running", func() bool {
		for _, c := range h.reg.List() {
			if c.Name == name && c.State == model.StateRunning {
				return true
			}
		}
		return false
	})
	timeout := 1
	if _, err := cli.ContainerStop(context.Background(), id, client.ContainerStopOptions{Timeout: &timeout}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "exited", func() bool {
		for _, c := range h.reg.List() {
			if c.Name == name && c.State == model.StateExited {
				return true
			}
		}
		return false
	})
}
