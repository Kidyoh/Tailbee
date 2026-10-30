package kube

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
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

func TestParseCRI(t *testing.T) {
	cases := []struct {
		in      string
		ok      bool
		partial bool
		stream  model.Stream
		text    string
	}{
		{"2026-10-29T12:00:00.123456789Z stdout F hello world\n", true, false, model.StreamStdout, "hello world"},
		{"2026-10-29T12:00:00Z stderr P part one ", true, true, model.StreamStderr, "part one "},
		{"2026-10-29T12:00:00Z stdout F", true, false, model.StreamStdout, ""},
		{"2026-10-29T12:00:00Z stdout F:x keeps flags", true, false, model.StreamStdout, "keeps flags"},
		{"not a cri line", false, false, 0, ""},
		{"2026-10-29T12:00:00Z weird F x", false, false, 0, ""},
	}
	for _, c := range cases {
		l, ok := ParseCRI([]byte(c.in))
		if ok != c.ok || (ok && (l.Partial != c.partial || l.Stream != c.stream || l.Text != c.text)) {
			t.Errorf("%q → %+v %v", c.in, l, ok)
		}
	}
	if pd, ok := ParsePodDir("shop_api-7d9f8b6c4-x2k8l_6f1c2a90-1d2e-4c3b-9f00-1234567890ab"); !ok || pd.Namespace != "shop" || pd.Pod != "api-7d9f8b6c4-x2k8l" {
		t.Fatalf("pod dir: %+v", pd)
	}
}

type lines struct {
	mu  sync.Mutex
	got []ingest.RawLine
}

func (l *lines) emit(_ context.Context, r ingest.RawLine) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.got = append(l.got, r)
	return nil
}

func (l *lines) texts() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]string, len(l.got))
	for i, r := range l.got {
		out[i] = r.Line
	}
	return out
}

func appendLog(t *testing.T, path string, ts time.Time, text string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintf(f, "%s stdout F %s\n", ts.UTC().Format(time.RFC3339Nano), text)
	f.Close()
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestLogsFollowRotationRestartsAndPartials(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "shop_api-abc12-xyz98_uid-1", "api")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 10, 29, 12, 0, 0, 0, time.UTC)
	log0 := filepath.Join(dir, "0.log")
	appendLog(t, log0, base, "before start")

	got := &lines{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var keys []ContainerKey
	var mu sync.Mutex
	l := &Logs{Root: root, Poll: 20 * time.Millisecond, Emit: got.emit, Start: func(_ context.Context, k ContainerKey) (int64, time.Time, bool) {
		mu.Lock()
		keys = append(keys, k)
		mu.Unlock()
		return 7, time.Time{}, true
	}}
	go l.Run(ctx)
	eventually(t, "backfill", func() bool { return len(got.texts()) == 1 })

	appendLog(t, log0, base.Add(time.Second), "one")
	// A long line split by the runtime.
	f, _ := os.OpenFile(log0, os.O_APPEND|os.O_WRONLY, 0)
	fmt.Fprintf(f, "%s stdout P first half, \n%s stdout F second half\n", base.Add(2*time.Second).Format(time.RFC3339Nano), base.Add(2*time.Second).Format(time.RFC3339Nano))
	f.Close()
	eventually(t, "partial join", func() bool { return len(got.texts()) == 3 })

	// kubelet rotation: rename, then a fresh 0.log. A line written just before the rename
	// must not be lost.
	appendLog(t, log0, base.Add(3*time.Second), "just before rotation")
	if err := os.Rename(log0, log0+".20261029-120003"); err != nil {
		t.Fatal(err)
	}
	appendLog(t, log0, base.Add(4*time.Second), "after rotation")
	eventually(t, "rotation", func() bool { return len(got.texts()) == 5 })

	// A restart: 1.log appears.
	appendLog(t, filepath.Join(dir, "1.log"), base.Add(5*time.Second), "after restart")
	eventually(t, "restart", func() bool { return len(got.texts()) == 6 })

	want := []string{"before start", "one", "first half, second half", "just before rotation", "after rotation", "after restart"}
	if g := got.texts(); strings.Join(g, "|") != strings.Join(want, "|") {
		t.Fatalf("lines:\n%q\nwant\n%q", g, want)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(keys) != 1 || keys[0].Namespace != "shop" || keys[0].Container != "api" || keys[0].ExtID() != "k8s:uid-1/api" {
		t.Fatalf("keys: %+v", keys)
	}
}

func TestLogsResumeAfterCheckpoint(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "ns_p_u", "c")
	_ = os.MkdirAll(dir, 0o755)
	base := time.Date(2026, 10, 29, 12, 0, 0, 0, time.UTC)
	for i := 0; i < 5; i++ {
		appendLog(t, filepath.Join(dir, "0.log"), base.Add(time.Duration(i)*time.Second), fmt.Sprint(i))
	}
	got := &lines{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	l := &Logs{Root: root, Poll: 20 * time.Millisecond, Emit: got.emit, Start: func(context.Context, ContainerKey) (int64, time.Time, bool) {
		return 1, base.Add(2 * time.Second), true // lines up to second 2 are stored
	}}
	go l.Run(ctx)
	eventually(t, "lines after the checkpoint", func() bool { return len(got.texts()) == 2 })
	time.Sleep(100 * time.Millisecond)
	if g := got.texts(); strings.Join(g, ",") != "3,4" {
		t.Fatalf("got %v", g)
	}
}

type sink struct {
	mu   sync.Mutex
	regs map[int64]model.Container
	evs  []storage.Event
	next int64
}

func (s *sink) Register(_ context.Context, c model.Container) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.next++
	s.regs[s.next] = c
	return s.next, nil
}
func (s *sink) Update(id int64, fn func(*model.Container)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.regs[id]
	fn(&c)
	s.regs[id] = c
}
func (s *sink) Checkpoint(context.Context, int64) (time.Time, error) { return time.Time{}, nil }
func (s *sink) Submit(context.Context, ingest.RawLine) error         { return nil }
func (s *sink) RecordEvent(_ context.Context, ev storage.Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.evs = append(s.evs, ev)
}
func (s *sink) kinds() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, e := range s.evs {
		out = append(out, e.Kind)
	}
	return out
}

func pod(name, uid, rs, image, imageID string, created time.Time, restarts int, last *State, running bool) map[string]any {
	st := map[string]any{"name": "api", "image": image, "imageID": imageID, "ready": running, "restartCount": restarts, "state": map[string]any{}}
	if running {
		st["state"] = map[string]any{"running": map[string]any{"startedAt": created.Add(time.Duration(restarts) * time.Minute).Format(time.RFC3339)}}
	} else {
		st["state"] = map[string]any{"waiting": map[string]any{"reason": "CrashLoopBackOff"}}
	}
	if last != nil {
		st["lastState"] = last
	}
	return map[string]any{
		"metadata": map[string]any{"name": name, "namespace": "shop", "uid": uid, "resourceVersion": "1", "creationTimestamp": created.Format(time.RFC3339),
			"labels":          map[string]string{"app": "api", "pod-template-hash": strings.TrimPrefix(rs, "api-")},
			"ownerReferences": []map[string]string{{"kind": "ReplicaSet", "name": rs}}},
		"spec":   map[string]any{"nodeName": "node-1", "containers": []map[string]string{{"name": "api", "image": image}}},
		"status": map[string]any{"phase": "Running", "containerStatuses": []any{st}},
	}
}

func TestNodeTurnsPodChangesIntoEvents(t *testing.T) {
	root := t.TempDir()
	t0 := time.Date(2026, 10, 29, 12, 0, 0, 0, time.UTC)
	for _, d := range []string{"shop_api-6b7f9c5d8-aaaaa_uid-a/api", "shop_api-7c8d9e6f1-bbbbb_uid-b/api"} {
		_ = os.MkdirAll(filepath.Join(root, d), 0o755)
		appendLog(t, filepath.Join(root, d, "0.log"), t0, "hello")
	}
	oom := &State{}
	_ = json.Unmarshal([]byte(`{"terminated":{"exitCode":137,"reason":"OOMKilled","finishedAt":"2026-10-29T12:05:00Z"}}`), oom)
	crash := &State{}
	_ = json.Unmarshal([]byte(`{"terminated":{"exitCode":2,"reason":"Error","finishedAt":"2026-10-29T12:07:00Z"}}`), crash)

	podA := pod("api-6b7f9c5d8-aaaaa", "uid-a", "api-6b7f9c5d8", "shop/api:1.0", "sha256:aaa", t0, 0, nil, true)
	events := make(chan map[string]any, 10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("fieldSelector") != "spec.nodeName=node-1" || r.Header.Get("Authorization") != "Bearer tok" {
			http.Error(w, `{"message":"forbidden"}`, http.StatusForbidden)
			return
		}
		if r.URL.Query().Get("watch") == "" {
			_ = json.NewEncoder(w).Encode(map[string]any{"metadata": map[string]any{"resourceVersion": "10"}, "items": []any{podA}})
			return
		}
		fl := w.(http.Flusher)
		for {
			select {
			case ev := <-events:
				b, _ := json.Marshal(ev)
				_, _ = w.Write(append(b, '\n'))
				fl.Flush()
			case <-r.Context().Done():
				return
			}
		}
	}))
	defer srv.Close()

	s := &sink{regs: map[int64]model.Container{}}
	n := &Node{Name: "node-1", LogRoot: root, API: &API{Base: srv.URL, Token: "tok"}, Sink: s, Poll: 20 * time.Millisecond}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go n.Run(ctx)
	eventually(t, "both containers registered", func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return len(s.regs) == 2
	})
	s.mu.Lock()
	var a model.Container
	for _, c := range s.regs {
		if c.ID == "k8s:uid-a/api" {
			a = c
		}
	}
	s.mu.Unlock()
	if a.Service != "api" || a.Project != "shop" || a.Host != "node-1" || a.Image != "shop/api:1.0" || a.State != model.StateRunning || a.Labels["app"] != "api" {
		t.Fatalf("container from pod: %+v", a)
	}

	// The container is OOM-killed and restarted.
	events <- map[string]any{"type": "MODIFIED", "object": pod("api-6b7f9c5d8-aaaaa", "uid-a", "api-6b7f9c5d8", "shop/api:1.0", "sha256:aaa", t0, 1, oom, true)}
	eventually(t, "die + OOM", func() bool { k := s.kinds(); return strings.Contains(strings.Join(k, ","), "die,oom") })

	// A rollout: a newer pod with a new image, while the old pod is still updated.
	events <- map[string]any{"type": "ADDED", "object": pod("api-7c8d9e6f1-bbbbb", "uid-b", "api-7c8d9e6f1", "shop/api:1.1", "sha256:bbb", t0.Add(10*time.Minute), 0, nil, true)}
	events <- map[string]any{"type": "MODIFIED", "object": pod("api-6b7f9c5d8-aaaaa", "uid-a", "api-6b7f9c5d8", "shop/api:1.0", "sha256:aaa", t0, 1, oom, true)}
	eventually(t, "deploy", func() bool { return strings.Contains(strings.Join(s.kinds(), ","), "deploy") })

	// The new pod crash-loops.
	events <- map[string]any{"type": "MODIFIED", "object": pod("api-7c8d9e6f1-bbbbb", "uid-b", "api-7c8d9e6f1", "shop/api:1.1", "sha256:bbb", t0.Add(10*time.Minute), 1, crash, false)}
	eventually(t, "crash", func() bool { return strings.Count(strings.Join(s.kinds(), ","), "die") == 2 })
	time.Sleep(100 * time.Millisecond)

	deploys := 0
	s.mu.Lock()
	for _, e := range s.evs {
		if e.Kind == storage.EventDeploy {
			deploys++
			if e.Attrs["image"] != "shop/api:1.1" || e.Attrs["previousId"] != "sha256:aaa" {
				t.Errorf("deploy attrs: %v", e.Attrs)
			}
		}
		if e.Kind == storage.EventDie && e.ExitCode == 137 && e.Attrs["reason"] != "OOMKilled" {
			t.Errorf("die reason: %v", e.Attrs)
		}
	}
	var b model.Container
	for _, c := range s.regs {
		if c.ID == "k8s:uid-b/api" {
			b = c
		}
	}
	s.mu.Unlock()
	if deploys != 1 {
		t.Fatalf("%d deploy events, want exactly 1 (the old pod must not flip it back)", deploys)
	}
	if b.State != model.StateRestarting || b.RestartCount != 1 {
		t.Fatalf("crash-looping container: %+v", b)
	}

	// Deleting a pod marks its container removed.
	events <- map[string]any{"type": "DELETED", "object": pod("api-6b7f9c5d8-aaaaa", "uid-a", "api-6b7f9c5d8", "shop/api:1.0", "sha256:aaa", t0, 1, oom, true)}
	eventually(t, "removed", func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		for _, c := range s.regs {
			if c.ID == "k8s:uid-a/api" {
				return c.State == model.StateRemoved
			}
		}
		return false
	})
}
