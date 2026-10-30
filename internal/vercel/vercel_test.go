package vercel

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kidyoh/tailbee/internal/ingest"
	"github.com/kidyoh/tailbee/internal/model"
	"github.com/kidyoh/tailbee/internal/storage"
)

type sink struct {
	mu         sync.Mutex
	containers map[int64]model.Container
	lines      []ingest.RawLine
	events     []storage.Event
}

func newSink() *sink { return &sink{containers: map[int64]model.Container{}} }

func (s *sink) Register(_ context.Context, c model.Container) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := int64(len(s.containers) + 1)
	c.SourceID = id
	s.containers[id] = c
	return id, nil
}
func (s *sink) Update(id int64, fn func(*model.Container)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.containers[id]
	fn(&c)
	s.containers[id] = c
}
func (s *sink) Checkpoint(context.Context, int64) (time.Time, error) { return time.Time{}, nil }
func (s *sink) Submit(_ context.Context, l ingest.RawLine) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lines = append(s.lines, l)
	return nil
}
func (s *sink) RecordEvent(_ context.Context, ev storage.Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, ev)
}
func (s *sink) snapshot() ([]ingest.RawLine, []storage.Event, map[int64]model.Container) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cs := map[int64]model.Container{}
	for k, v := range s.containers {
		cs[k] = v
	}
	return append([]ingest.RawLine(nil), s.lines...), append([]storage.Event(nil), s.events...), cs
}

// fakeVercel serves the four endpoints the collector uses. Each runtime-logs request
// replays the deployment's rows so far and then ends, the way a reconnect sees them.
type fakeVercel struct {
	mu       sync.Mutex
	token    string
	team     string
	current  map[string]Deployment // project ID → production deployment
	rows     map[string][]string   // deployment ID → JSON rows
	requests map[string]int        // path → count
}

func (f *fakeVercel) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests[r.URL.Path]++
	if r.Header.Get("Authorization") != "Bearer "+f.token {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":{"code":"forbidden","message":"Not authorized"}}`))
		return
	}
	if f.team != "" && r.URL.Query().Get("teamId") != f.team {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	switch {
	case r.URL.Path == "/v2/user":
		_, _ = w.Write([]byte(`{"user":{"username":"kid"}}`))
	case r.URL.Path == "/v9/projects":
		_ = json.NewEncoder(w).Encode(map[string]any{"projects": []Project{{ID: "prj_web", Name: "web", Framework: "nextjs"}, {ID: "prj_docs", Name: "docs"}},
			"pagination": map[string]any{"next": nil}})
	case r.URL.Path == "/v6/deployments":
		q := r.URL.Query()
		if q.Get("target") != "production" || q.Get("state") != "READY" {
			http.Error(w, "bad query", http.StatusBadRequest)
			return
		}
		var out []Deployment
		if d, ok := f.current[q.Get("projectId")]; ok {
			out = append(out, d)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"deployments": out})
	case strings.HasSuffix(r.URL.Path, "/runtime-logs"):
		parts := strings.Split(r.URL.Path, "/") // /v1/projects/{p}/deployments/{d}/runtime-logs
		w.Header().Set("Content-Type", "application/stream+json")
		for _, row := range f.rows[parts[5]] {
			_, _ = w.Write([]byte(row + "\n"))
		}
	default:
		http.NotFound(w, r)
	}
}

func row(id, level, source, msg string, ts int64) string {
	b, _ := json.Marshal(map[string]any{"rowId": id, "level": level, "source": source, "message": msg, "timestampInMs": ts,
		"messageTruncated": false, "domain": "web.vercel.app", "requestMethod": "", "requestPath": "", "responseStatusCode": 0})
	return string(b)
}

func eventually(t *testing.T, what string, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !fn() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestCollectorFollowsProductionAndDeploys(t *testing.T) {
	base := time.Now().Add(-time.Minute).UnixMilli()
	fv := &fakeVercel{token: "tok", team: "team_1", requests: map[string]int{},
		current: map[string]Deployment{
			"prj_web":  {UID: "dpl_1", URL: "web-abc.vercel.app", Created: base, Meta: map[string]string{"githubCommitSha": "1234567890", "githubCommitMessage": "first\n\nbody", "githubCommitRef": "main"}},
			"prj_docs": {UID: "dpl_docs", URL: "docs.vercel.app", Created: base},
		},
		rows: map[string][]string{
			"dpl_1": {
				row("r1", "info", "serverless", "GET /api/cart handled", base+1),
				row("r2", "error", "serverless", "TypeError: x is undefined\n    at handler (/var/task/api/cart.js:3:9)", base+2),
				`{"rowId":"r3","level":"info","source":"request","message":"","timestampInMs":"` + fmt.Sprint(base+3) + `","messageTruncated":"false","domain":"web.vercel.app","requestMethod":"POST","requestPath":"/api/pay","responseStatusCode":"502"}`,
				row("r4", "info", "delimiter", "", base+4),
			},
			"dpl_docs": {row("d1", "info", "serverless", "docs line", base+1)},
		}}
	api := httptest.NewServer(fv)
	defer api.Close()

	s := newSink()
	ctx, cancel := context.WithCancel(context.Background())
	c := &Collector{Client: &Client{Token: "tok", Team: "team_1", Base: api.URL}, Sink: s, Projects: []string{"WEB"}, Poll: 50 * time.Millisecond}
	done := make(chan struct{})
	go func() { c.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()

	eventually(t, "the first deployment's lines", func() bool { l, _, _ := s.snapshot(); return len(l) >= 4 })
	// Let the stream reconnect a few times: replayed rows must not come back.
	eventually(t, "reconnects", func() bool {
		fv.mu.Lock()
		defer fv.mu.Unlock()
		return fv.requests["/v1/projects/prj_web/deployments/dpl_1/runtime-logs"] >= 3
	})
	lines, _, cs := s.snapshot()
	if len(lines) != 4 {
		t.Fatalf("lines after reconnects: %d %+v", len(lines), lines)
	}
	want := []struct {
		text  string
		level model.Level
	}{
		{"GET /api/cart handled", model.LevelInfo},
		{"TypeError: x is undefined", model.LevelError},
		{"    at handler (/var/task/api/cart.js:3:9)", model.LevelError},
		{"POST /api/pay 502", model.LevelError},
	}
	for i, w := range want {
		if lines[i].Line != w.text || lines[i].Level != w.level || lines[i].SourceID != 1 {
			t.Fatalf("line %d: %+v, want %q %v", i, lines[i], w.text, w.level)
		}
	}
	if lines[0].TS.UnixMilli() != base+1 || lines[3].TS.UnixMilli() != base+3 || lines[1].Stream != model.StreamStderr {
		t.Fatalf("timestamps/streams: %+v", lines)
	}
	if len(cs) != 1 {
		t.Fatalf("only the selected project is followed: %+v", cs)
	}
	m := cs[1]
	if m.ID != "vercel:prj_web" || m.Name != "web" || m.Host != "vercel" || m.Image != "web-abc.vercel.app" || m.Labels["git.commit"] != "1234567890" ||
		m.Labels["git.message"] != "first" || m.Labels["vercel.framework"] != "nextjs" || m.State != model.StateRunning {
		t.Fatalf("container: %+v", m)
	}

	// A new production deployment: a deploy event, and its lines on the same source.
	fv.mu.Lock()
	fv.current["prj_web"] = Deployment{UID: "dpl_2", URL: "web-def.vercel.app", Created: base + 10, Meta: map[string]string{"githubCommitSha": "abcdef1234"}}
	fv.rows["dpl_2"] = []string{row("r9", "warning", "edge-middleware", "slow upstream", base+11)}
	fv.mu.Unlock()
	eventually(t, "the deploy", func() bool { l, ev, _ := s.snapshot(); return len(ev) == 1 && len(l) == 5 })
	lines, evs, cs := s.snapshot()
	if ev := evs[0]; ev.Kind != storage.EventDeploy || ev.SourceID != 1 || ev.Attrs["previous"] != "dpl_1" || !strings.Contains(ev.Message, "web-def.vercel.app (abcdef1)") {
		t.Fatalf("deploy event: %+v", ev)
	}
	if l := lines[4]; l.Line != "slow upstream" || l.Level != model.LevelWarn || l.SourceID != 1 {
		t.Fatalf("new deployment's line: %+v", l)
	}
	if cs[1].Image != "web-def.vercel.app" || cs[1].Labels["vercel.deployment"] != "dpl_2" {
		t.Fatalf("container after deploy: %+v", cs[1])
	}
}

func TestCollectorWithARefusedToken(t *testing.T) {
	fv := &fakeVercel{token: "right", requests: map[string]int{}}
	api := httptest.NewServer(fv)
	defer api.Close()
	s := newSink()
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	(&Collector{Client: &Client{Token: "wrong", Base: api.URL}, Sink: s, Poll: 20 * time.Millisecond}).Run(ctx)
	if _, _, cs := s.snapshot(); len(cs) != 0 {
		t.Fatalf("registered with a refused token: %+v", cs)
	}
	_, err := (&Client{Token: "wrong", Base: api.URL}).Projects(context.Background())
	if !Unauthorized(err) || !strings.Contains(err.Error(), "Not authorized") {
		t.Fatalf("error: %v", err)
	}
}

func TestLines(t *testing.T) {
	var r Row
	if err := json.Unmarshal([]byte(`{"level":"info","source":"request","message":"","requestMethod":"GET","requestPath":"/missing","responseStatusCode":404,"timestampInMs":1700000000000}`), &r); err != nil {
		t.Fatal(err)
	}
	if ls := lines(r); len(ls) != 1 || ls[0].Line != "GET /missing 404" || ls[0].Level != model.LevelWarn {
		t.Fatalf("request row: %+v", ls)
	}
	if !r.TS().Equal(time.UnixMilli(1700000000000)) {
		t.Fatalf("ts: %v", r.TS())
	}
	r = Row{Level: "info", Source: "serverless", Message: "a long line", MessageTruncated: true}
	if ls := lines(r); len(ls) != 1 || !strings.HasSuffix(ls[0].Line, "(truncated by Vercel)") {
		t.Fatalf("truncated: %+v", ls)
	}
	if ls := lines(Row{Source: "serverless", Level: "info", Message: "\n"}); len(ls) != 0 {
		t.Fatalf("blank: %+v", ls)
	}
}

func TestRecent(t *testing.T) {
	r := newRecent(2)
	if !r.add("a") || !r.add("b") || r.add("a") || !r.add("c") || !r.add("a") || r.add("c") {
		t.Fatal("recent window")
	}
}
