package api_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/kidyoh/tailbee/internal/api"
	"github.com/kidyoh/tailbee/internal/ingest"
	"github.com/kidyoh/tailbee/internal/model"
	"github.com/kidyoh/tailbee/internal/registry"
	"github.com/kidyoh/tailbee/internal/server"
	"github.com/kidyoh/tailbee/internal/storage/sqlite"
)

type env struct {
	srv  *httptest.Server
	hub  *ingest.Hub
	api  int64
	base time.Time
}

func setup(t *testing.T) *env {
	t.Helper()
	store, err := sqlite.Open(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	ctx := context.Background()
	reg := registry.New()
	c := model.Container{ID: "abc123456789", Name: "api", State: model.StateRunning, Image: "shop/api:1"}
	src, _ := store.UpsertSource(ctx, &c)
	reg.Upsert(c)
	removed := model.Container{ID: "old000000000", Name: "legacy"}
	store.UpsertSource(ctx, &removed)

	base := time.Now().Add(-10 * time.Minute).Truncate(time.Second)
	var batch []model.Entry
	for i := 0; i < 30; i++ {
		raw := fmt.Sprintf(`{"level":"info","msg":"ok","n":%d}`, i)
		if i%10 == 0 {
			raw = fmt.Sprintf("ERROR upstream timeout n=%d id=x", i)
		}
		p := ingest.Parse(raw)
		batch = append(batch, model.Entry{ID: store.AllocIDs(1), TS: base.Add(time.Duration(i) * time.Second), SourceID: src,
			Level: p.Level, Message: raw, Plain: p.Plain, Fields: p.Fields})
	}
	if err := store.Write(ctx, batch); err != nil {
		t.Fatal(err)
	}
	hub := ingest.NewHub()
	h := server.New(api.Deps{Version: "test", Store: store, Registry: reg, Hub: hub, Meter: ingest.NewMeter()})
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &env{srv: srv, hub: hub, api: src, base: base}
}

func (e *env) get(t *testing.T, path string, out any) int {
	t.Helper()
	resp, err := http.Get(e.srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			t.Fatalf("decode %s: %v", path, err)
		}
	}
	return resp.StatusCode
}

func TestSearchAndPaging(t *testing.T) {
	e := setup(t)
	var page struct {
		Entries []api.Entry
		Next    string
	}
	if code := e.get(t, "/api/v1/logs/search?limit=20&q="+url.QueryEscape("container:api"), &page); code != 200 {
		t.Fatalf("status %d", code)
	}
	if len(page.Entries) != 20 || page.Next == "" || page.Entries[0].Container != "api" {
		t.Fatalf("page1 = %d entries next=%q", len(page.Entries), page.Next)
	}
	var page2 struct {
		Entries []api.Entry
		Next    string
	}
	e.get(t, "/api/v1/logs/search?limit=20&q=container:api&cursor="+page.Next, &page2)
	if len(page2.Entries) != 10 || page2.Next != "" {
		t.Fatalf("page2 = %d entries next=%q", len(page2.Entries), page2.Next)
	}
	e.get(t, "/api/v1/logs/search?q="+url.QueryEscape(`level:error "upstream timeout"`), &page)
	if len(page.Entries) != 3 || page.Entries[0].Level != "error" {
		t.Fatalf("error search = %+v", page.Entries)
	}
	e.get(t, "/api/v1/logs/search?q="+url.QueryEscape("n:>25"), &page)
	if len(page.Entries) != 4 {
		t.Fatalf("field search = %d", len(page.Entries))
	}
}

func TestQueryErrors(t *testing.T) {
	e := setup(t)
	var body struct {
		Errors []struct {
			Message string
			Value   struct{ Pos, End int }
		}
	}
	if code := e.get(t, "/api/v1/logs/search?q="+url.QueryEscape(`foo level:nope`), &body); code != 400 {
		t.Fatalf("status = %d", code)
	}
	if len(body.Errors) != 1 || body.Errors[0].Value.Pos != 4 {
		t.Fatalf("error body = %+v", body)
	}
	var v struct {
		Valid bool
		Error *struct{ Pos int }
	}
	e.get(t, "/api/v1/query/validate?q="+url.QueryEscape(`"open`), &v)
	if v.Valid || v.Error == nil || v.Error.Pos != 0 {
		t.Fatalf("validate = %+v", v)
	}
}

func TestHistogramContextFields(t *testing.T) {
	e := setup(t)
	var h struct {
		StepMs  int64
		Buckets int
		Series  []struct {
			Key   string
			Total int64
		}
	}
	from := e.base.Add(-time.Minute).UTC().Format(time.RFC3339)
	to := e.base.Add(2 * time.Minute).UTC().Format(time.RFC3339)
	e.get(t, "/api/v1/logs/histogram?buckets=30&from="+from+"&to="+to, &h)
	if h.StepMs != 10_000 || len(h.Series) != 2 || h.Series[0].Key != "error" || h.Series[0].Total != 3 {
		t.Fatalf("histogram = %+v", h)
	}

	var search struct{ Entries []api.Entry }
	e.get(t, "/api/v1/logs/search?q=level:error&limit=1", &search)
	var ctx struct {
		Anchor        api.Entry
		Before, After []api.Entry
	}
	if code := e.get(t, fmt.Sprintf("/api/v1/logs/%d/context?before=3&after=3", search.Entries[0].ID), &ctx); code != 200 {
		t.Fatalf("context status %d", code)
	}
	if ctx.Anchor.ID != search.Entries[0].ID || len(ctx.Before) != 3 || len(ctx.After) != 3 || ctx.After[0].TS.Before(ctx.Anchor.TS) {
		t.Fatalf("context before=%d after=%d", len(ctx.Before), len(ctx.After))
	}
	if code := e.get(t, "/api/v1/logs/999999/context", nil); code != 404 {
		t.Fatalf("missing context status %d", code)
	}

	var fields struct {
		Sampled int
		Fields  []struct {
			Name    string
			Numeric bool
		}
	}
	e.get(t, "/api/v1/logs/fields", &fields)
	if fields.Sampled != 30 || len(fields.Fields) < 3 {
		t.Fatalf("fields = %+v", fields)
	}
}

func TestContainersAndSavedSearches(t *testing.T) {
	e := setup(t)
	var cs []api.Container
	e.get(t, "/api/v1/containers", &cs)
	if len(cs) != 2 || cs[0].Name != "api" || cs[0].State != "running" || cs[1].Name != "legacy" || cs[1].State != "removed" {
		t.Fatalf("containers = %+v", cs)
	}

	resp, err := http.Post(e.srv.URL+"/api/v1/searches", "application/json", strings.NewReader(`{"name":"Errors","query":"level:error"}`))
	if err != nil || resp.StatusCode != 201 {
		t.Fatalf("create: %v %d", err, resp.StatusCode)
	}
	resp.Body.Close()
	resp, _ = http.Post(e.srv.URL+"/api/v1/searches", "application/json", strings.NewReader(`{"name":"Bad","query":"level:"}`))
	if resp.StatusCode != 400 {
		t.Fatalf("invalid saved query status %d", resp.StatusCode)
	}
	resp.Body.Close()
	var list []struct {
		ID   int64
		Name string
	}
	e.get(t, "/api/v1/searches", &list)
	if len(list) != 1 || list[0].Name != "Errors" {
		t.Fatalf("list = %+v", list)
	}
	req, _ := http.NewRequest(http.MethodDelete, fmt.Sprintf("%s/api/v1/searches/%d", e.srv.URL, list[0].ID), nil)
	resp, _ = http.DefaultClient.Do(req)
	if resp.StatusCode != 204 {
		t.Fatalf("delete status %d", resp.StatusCode)
	}
}

func TestOverview(t *testing.T) {
	e := setup(t)
	var o struct {
		Containers  struct{ Total, Running int }
		RangeLines  int64
		RangeErrors int64
		Spark       struct{ Lines []int64 }
	}
	e.get(t, "/api/v1/overview", &o)
	if o.Containers.Total != 1 || o.Containers.Running != 1 || o.RangeLines != 30 || o.RangeErrors != 3 || len(o.Spark.Lines) == 0 {
		t.Fatalf("overview = %+v", o)
	}
}

func TestStreamLogs(t *testing.T) {
	e := setup(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, e.srv.URL+"/api/v1/stream/logs?backfill=5&q=level:error", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("content type %q", ct)
	}
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	type logsEvent struct {
		Entries  []api.Entry
		Backfill bool
	}
	next := func() logsEvent {
		var event string
		for sc.Scan() {
			line := sc.Text()
			if strings.HasPrefix(line, "event: ") {
				event = strings.TrimPrefix(line, "event: ")
			}
			if strings.HasPrefix(line, "data: ") && event == "logs" {
				var ev logsEvent
				if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &ev); err != nil {
					t.Fatal(err)
				}
				return ev
			}
		}
		t.Fatal("stream ended")
		return logsEvent{}
	}
	first := next()
	if !first.Backfill || len(first.Entries) != 3 || first.Entries[0].TS.After(first.Entries[2].TS) {
		t.Fatalf("backfill = %+v", first)
	}
	// publish live entries; only the error passes the stream filter
	e.hub.Publish([]model.Entry{
		{ID: 1000, TS: time.Now(), SourceID: e.api, Level: model.LevelInfo, Message: "skip me"},
		{ID: 1001, TS: time.Now(), SourceID: e.api, Level: model.LevelError, Message: "live error"},
	})
	live := next()
	if live.Backfill || len(live.Entries) != 1 || live.Entries[0].Message != "live error" {
		t.Fatalf("live = %+v", live)
	}
}

// TestOpenAPIInSync fails when the committed spec (used to generate the TypeScript client)
// drifts from the handlers. Regenerate with `make openapi`.
func TestOpenAPIInSync(t *testing.T) {
	want, err := os.ReadFile("../../api/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	got, err := json.MarshalIndent(api.Spec(), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(got)) != strings.TrimSpace(string(want)) {
		t.Fatal("api/openapi.json is out of date; run `make openapi`")
	}
}
