package sqlite

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kidyoh/tailbee/internal/ingest"
	"github.com/kidyoh/tailbee/internal/model"
	"github.com/kidyoh/tailbee/internal/storage"
	"github.com/kidyoh/tailbee/internal/storage/query"
)

var base = time.Date(2026, 10, 15, 10, 0, 0, 0, time.UTC)

type fixture struct {
	t     *testing.T
	s     *Store
	api   int64
	other int64
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	s, err := Open(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	ctx := context.Background()
	api, err := s.UpsertSource(ctx, &model.Container{ID: "aaaaaaaaaaaa1", Name: "api", Project: "shop", Labels: map[string]string{"tier": "web"}})
	if err != nil {
		t.Fatal(err)
	}
	worker, err := s.UpsertSource(ctx, &model.Container{ID: "bbbbbbbbbbbb2", Name: "worker", Project: "shop"})
	if err != nil {
		t.Fatal(err)
	}
	return &fixture{t: t, s: s, api: api, other: worker}
}

func (f *fixture) write(src int64, ts time.Time, raw string) int64 {
	f.t.Helper()
	p := ingest.Parse(raw)
	e := model.Entry{
		ID: f.s.AllocIDs(1), TS: ts, SourceID: src, Stream: model.StreamStdout,
		Level: p.Level, Message: raw, Plain: p.Plain, Fields: p.Fields, RequestID: p.RequestID, JSON: p.JSON,
	}
	if err := f.s.Write(context.Background(), []model.Entry{e}); err != nil {
		f.t.Fatal(err)
	}
	return e.ID
}

func (f *fixture) search(q string, from, to time.Time) *storage.SearchResult {
	f.t.Helper()
	pq, err := query.Parse(q, base.Add(time.Hour))
	if err != nil {
		f.t.Fatal(err)
	}
	res, err := f.s.Search(context.Background(), storage.SearchRequest{Query: pq, From: from, To: to, Limit: 100})
	if err != nil {
		f.t.Fatalf("search %q: %v", q, err)
	}
	return res
}

func messages(r *storage.SearchResult) []string {
	out := make([]string, len(r.Entries))
	for i, e := range r.Entries {
		out[i] = e.Message
	}
	return out
}

func TestSearch(t *testing.T) {
	f := newFixture(t)
	f.write(f.api, base, `{"level":"info","msg":"request ok","status":200,"duration_ms":12,"request_id":"req-111111"}`)
	f.write(f.api, base.Add(time.Second), `{"level":"error","msg":"upstream timeout","status":502,"duration_ms":3012,"request_id":"req-222222"}`)
	f.write(f.other, base.Add(2*time.Second), "\x1b[33mWARN\x1b[0m job retry scheduled attempt=2 job=email")
	f.write(f.other, base.Add(3*time.Second), "ERROR job failed: connection timeout")
	f.write(f.api, base.Add(-26*time.Hour), "INFO yesterday's line about timeout") // previous day shard

	cases := []struct {
		q    string
		want int
	}{
		{``, 5},
		{`timeout`, 3},
		{`"upstream timeout"`, 1},
		{`level:error`, 2},
		{`level:>=warn container:worker`, 2},
		{`-container:api`, 2},
		{`project:shop level:info`, 2},
		{`status:502`, 1},
		{`duration_ms:>1000`, 1},
		{`duration_ms:<=12`, 1},
		{`-status:200`, 4},
		{`request_id:req-222222`, 1},
		{`rid:req-2*`, 1},
		{`timeout -container:worker`, 2},
		{`time* -upstream`, 2},
		{`/conn\w+ion\s+time/`, 1},
		{`/TIMEOUT/i -level:error`, 1},
		{`container:nope`, 0},
		{`stream:stderr`, 0},
		{`retry`, 1}, // matches ANSI-stripped text
		{`since:2h`, 4},
	}
	for _, c := range cases {
		if got := f.search(c.q, time.Time{}, time.Time{}); len(got.Entries) != c.want {
			t.Errorf("search(%q) = %d entries %q, want %d", c.q, len(got.Entries), messages(got), c.want)
		}
	}

	// newest first, across shards
	all := f.search("", time.Time{}, time.Time{})
	for i := 1; i < len(all.Entries); i++ {
		if all.Entries[i].TS.After(all.Entries[i-1].TS) {
			t.Fatalf("results not sorted desc: %v", messages(all))
		}
	}
	// time window
	if got := f.search("", base, base.Add(2*time.Second)); len(got.Entries) != 2 {
		t.Errorf("window search = %v", messages(got))
	}
	if all.Entries[0].Fields != nil {
		t.Errorf("plain text line should have no fields")
	}
	if all.Entries[2].Fields["status"] != "502" {
		t.Errorf("fields = %v", all.Entries[2].Fields)
	}
}

// JSON lines don't store a fields copy; filters and reads use the message itself.
func TestJSONFieldsFromMessage(t *testing.T) {
	f := newFixture(t)
	f.write(f.api, base, `{"level":"info","msg":"ok","ctx":{"user":{"id":42}},"ok":true,"lat":12.5,"tags":["a"],"a.b":"dotted"}`)
	f.write(f.api, base.Add(time.Second), `{"level":"warn","msg":"slow","ctx":{"user":{"id":7}},"ok":false,"lat":900}`)
	f.write(f.other, base.Add(2*time.Second), `level=info msg=plain ok=true lat=3`)
	cases := map[string]int{
		`ctx.user.id:42`: 1, `ok:true`: 2, `ok:false`: 1, `lat:>100`: 1, `lat:<20`: 2,
		`lat:12.5`: 1, `a.b:dotted`: 1, `-ok:true`: 1, `msg:slow`: 1, `missing:x`: 0,
	}
	for q, want := range cases {
		if got := f.search(q, time.Time{}, time.Time{}); len(got.Entries) != want {
			t.Errorf("search(%q) = %d entries %q, want %d", q, len(got.Entries), messages(got), want)
		}
	}
	all := f.search("container:api", time.Time{}, time.Time{})
	if all.Entries[1].Fields["ctx.user.id"] != "42" || !all.Entries[1].JSON {
		t.Fatalf("fields not derived from message: %+v", all.Entries[1])
	}
}

func TestSearchPaging(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	var batch []model.Entry
	for i := 0; i < 250; i++ {
		batch = append(batch, model.Entry{ID: f.s.AllocIDs(1), TS: base.Add(-time.Duration(i) * 10 * time.Minute), SourceID: f.api, Message: fmt.Sprintf("line %d", i), Level: model.LevelInfo})
	}
	if err := f.s.Write(ctx, batch); err != nil {
		t.Fatal(err)
	}
	seen := map[int64]bool{}
	var cursor *storage.Cursor
	pages := 0
	for {
		res, err := f.s.Search(ctx, storage.SearchRequest{Query: &query.Query{}, Limit: 60, Before: cursor})
		if err != nil {
			t.Fatal(err)
		}
		pages++
		for _, e := range res.Entries {
			if seen[e.ID] {
				t.Fatalf("duplicate id %d", e.ID)
			}
			seen[e.ID] = true
		}
		if res.Next == nil {
			break
		}
		cursor = res.Next
	}
	if len(seen) != 250 || pages != 5 {
		t.Fatalf("seen %d entries over %d pages", len(seen), pages)
	}
}

// Text search pages by ID within each day shard; backfilled (older) lines that received
// larger IDs must still be found on later pages.
func TestTextSearchPagingAcrossShards(t *testing.T) {
	f := newFixture(t)
	for i := 0; i < 5; i++ {
		f.write(f.api, base.Add(time.Duration(i)*time.Second), fmt.Sprintf("needle today %d", i))
	}
	for i := 0; i < 5; i++ { // written later, so larger IDs, but a day older
		f.write(f.api, base.Add(-24*time.Hour+time.Duration(i)*time.Second), fmt.Sprintf("needle yesterday %d", i))
	}
	pq, _ := query.Parse("needle", base)
	seen := map[string]bool{}
	var cursor *storage.Cursor
	for page := 0; page < 10; page++ {
		res, err := f.s.Search(context.Background(), storage.SearchRequest{Query: pq, Limit: 3, Before: cursor})
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range res.Entries {
			if seen[e.Message] {
				t.Fatalf("duplicate %q", e.Message)
			}
			seen[e.Message] = true
		}
		if res.Next == nil {
			break
		}
		cursor = res.Next
	}
	if len(seen) != 10 {
		t.Fatalf("saw %d of 10: %v", len(seen), seen)
	}
}

func TestContext(t *testing.T) {
	f := newFixture(t)
	var ids []int64
	for i := 0; i < 10; i++ {
		src := f.api
		if i%2 == 1 {
			src = f.other
		}
		ids = append(ids, f.write(src, base.Add(time.Duration(i)*time.Second), fmt.Sprintf("line %d", i)))
	}
	anchor, older, newer, err := f.s.Context(context.Background(), ids[5], 3, 3, 0)
	if err != nil {
		t.Fatal(err)
	}
	if anchor.Message != "line 5" || len(older) != 3 || len(newer) != 3 {
		t.Fatalf("anchor=%q older=%d newer=%d", anchor.Message, len(older), len(newer))
	}
	if older[0].Message != "line 2" || older[2].Message != "line 4" || newer[0].Message != "line 6" {
		t.Fatalf("older=%v newer=%v", older, newer)
	}
	_, older, newer, err = f.s.Context(context.Background(), ids[5], 10, 10, f.other)
	if err != nil {
		t.Fatal(err)
	}
	if len(older) != 2 || len(newer) != 2 {
		t.Fatalf("source-scoped context older=%d newer=%d", len(older), len(newer))
	}
	if _, err := f.s.Get(context.Background(), 99999); err != storage.ErrNotFound {
		t.Fatalf("Get missing = %v", err)
	}
}

func TestHistogram(t *testing.T) {
	f := newFixture(t)
	for i := 0; i < 60; i++ {
		lvl := "INFO"
		if i%10 == 0 {
			lvl = "ERROR"
		}
		f.write(f.api, base.Add(time.Duration(i)*time.Minute), lvl+" tick")
	}
	ctx := context.Background()
	// rollup path
	h, err := f.s.Histogram(ctx, storage.HistogramRequest{Query: &query.Query{}, From: base, To: base.Add(time.Hour), Buckets: 12})
	if err != nil {
		t.Fatal(err)
	}
	if !h.FromRollups || h.Step != 5*time.Minute || len(h.Total) != 12 {
		t.Fatalf("rollups=%v step=%v buckets=%d", h.FromRollups, h.Step, len(h.Total))
	}
	if h.Total[0] != 5 || h.Counts["error"][0] != 1 || h.Counts["info"][0] != 4 {
		t.Fatalf("bucket0 total=%d counts=%v", h.Total[0], h.Counts)
	}
	// scan path (content term)
	pq, _ := query.Parse("tick level:error", base)
	h2, err := f.s.Histogram(ctx, storage.HistogramRequest{Query: pq, From: base, To: base.Add(time.Hour), Buckets: 12})
	if err != nil {
		t.Fatal(err)
	}
	var sum int64
	for _, v := range h2.Total {
		sum += v
	}
	if h2.FromRollups || sum != 6 {
		t.Fatalf("scan histogram rollups=%v sum=%d", h2.FromRollups, sum)
	}
	// regex path, grouped by source
	pq, _ = query.Parse("/^ERROR/", base)
	h3, err := f.s.Histogram(ctx, storage.HistogramRequest{Query: pq, From: base, To: base.Add(time.Hour), Buckets: 12, GroupBy: storage.GroupBySource})
	if err != nil {
		t.Fatal(err)
	}
	if got := h3.Counts[fmt.Sprint(f.api)]; got == nil || got[0] != 1 {
		t.Fatalf("regex histogram = %v", h3.Counts)
	}
}

// Bucket alignment must not pull in data from before the requested range.
func TestHistogramRespectsRangeStart(t *testing.T) {
	f := newFixture(t)
	for i := 0; i < 90; i++ {
		f.write(f.api, base.Add(time.Duration(i)*time.Minute), "INFO tick")
	}
	ctx := context.Background()
	from, to := base.Add(45*time.Minute), base.Add(90*time.Minute)
	for _, q := range []string{"", "tick", "/tick/"} {
		pq, _ := query.Parse(q, base)
		for _, buckets := range []int{1, 7, 100} {
			h, err := f.s.Histogram(ctx, storage.HistogramRequest{Query: pq, From: from, To: to, Buckets: buckets})
			if err != nil {
				t.Fatal(err)
			}
			var sum int64
			for _, v := range h.Total {
				sum += v
			}
			if sum != 45 {
				t.Errorf("q=%q buckets=%d: sum = %d, want 45", q, buckets, sum)
			}
		}
	}
}

// Hour-sized buckets read the hourly rollups only for whole hours inside the range.
func TestHistogramHourRollupEdges(t *testing.T) {
	f := newFixture(t)
	for i := 0; i < 4*60; i++ {
		f.write(f.api, base.Add(time.Duration(i)*time.Minute), "INFO tick")
	}
	ctx := context.Background()
	pq, _ := query.Parse("", base)
	for _, tc := range []struct {
		from, to time.Duration
		buckets  int
	}{{25 * time.Minute, 205 * time.Minute, 1}, {30 * time.Minute, 210 * time.Minute, 3}, {0, 4 * time.Hour, 4}} {
		h, err := f.s.Histogram(ctx, storage.HistogramRequest{Query: pq, From: base.Add(tc.from), To: base.Add(tc.to), Buckets: tc.buckets})
		if err != nil {
			t.Fatal(err)
		}
		var sum int64
		for _, v := range h.Total {
			sum += v
		}
		if want := int64((tc.to - tc.from) / time.Minute); sum != want || !h.FromRollups {
			t.Errorf("[%v, %v) buckets=%d: sum %d, want %d (rollups %v, step %v)", tc.from, tc.to, tc.buckets, sum, want, h.FromRollups, h.Step)
		}
	}
}

func TestHistogramSampling(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	var batch []model.Entry
	for i := 0; i < 4000; i++ {
		raw := "INFO request ok"
		if i%4 == 0 {
			raw = "ERROR request failed"
		}
		p := ingest.Parse(raw)
		batch = append(batch, model.Entry{ID: f.s.AllocIDs(1), TS: base.Add(time.Duration(i) * time.Second), SourceID: f.api, Level: p.Level, Message: raw, Plain: p.Plain})
	}
	if err := f.s.Write(ctx, batch); err != nil {
		t.Fatal(err)
	}
	oldT, oldS := histSampleThreshold, histSampleTarget
	histSampleThreshold, histSampleTarget = 1000, 400
	defer func() { histSampleThreshold, histSampleTarget = oldT, oldS }()

	for _, q := range []string{"request", "level:error request"} {
		pq, _ := query.Parse(q, base)
		h, err := f.s.Histogram(ctx, storage.HistogramRequest{Query: pq, From: base.Add(-time.Hour), To: base.Add(2 * time.Hour), Buckets: 10})
		if err != nil {
			t.Fatal(err)
		}
		var sum int64
		for _, v := range h.Total {
			sum += v
		}
		want := int64(4000)
		if q != "request" {
			want = 1000
		}
		// The estimate honours metadata filters: level:error leaves 1000 rows, under the threshold.
		if wantSampled := q == "request"; (h.SampleRate > 1) != wantSampled {
			t.Fatalf("%q: sample rate %d, sampled want %v", q, h.SampleRate, wantSampled)
		}
		if diff := float64(sum-want) / float64(want); diff > 0.15 || diff < -0.15 {
			t.Errorf("%q: sampled estimate %d, want ~%d (rate %d)", q, sum, want, h.SampleRate)
		}
	}
}

func TestPickStep(t *testing.T) {
	cases := map[time.Duration]time.Duration{
		time.Minute:        time.Second,
		15 * time.Minute:   10 * time.Second,
		time.Hour:          30 * time.Second,
		24 * time.Hour:     15 * time.Minute,
		7 * 24 * time.Hour: 2 * time.Hour,
	}
	for span, want := range cases {
		if got := PickStep(span, 120); got != want {
			t.Errorf("PickStep(%v) = %v, want %v", span, got, want)
		}
	}
}

func TestFields(t *testing.T) {
	f := newFixture(t)
	for i := 0; i < 20; i++ {
		f.write(f.api, base.Add(time.Duration(i)*time.Second), fmt.Sprintf(`{"level":"info","route":"/r%d","status":%d}`, i%3, 200+i%2))
	}
	res, err := f.s.Fields(context.Background(), storage.SearchRequest{Query: &query.Query{}})
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]storage.FieldStat{}
	for _, fs := range res.Fields {
		byName[fs.Name] = fs
	}
	if res.Sampled != 20 || byName["route"].Distinct != 3 || !byName["status"].Numeric || byName["route"].Numeric {
		t.Fatalf("fields = %+v", res)
	}
	if byName["route"].Top[0].Value != "/r0" || byName["route"].Top[0].Count != 7 {
		t.Fatalf("top = %+v", byName["route"].Top)
	}
}

func TestPersistenceAndCheckpoint(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	s, err := Open(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	src, _ := s.UpsertSource(ctx, &model.Container{ID: "x", Name: "x"})
	id := s.AllocIDs(2)
	if err := s.Write(ctx, []model.Entry{
		{ID: id, TS: base, SourceID: src, Message: "a"},
		{ID: id + 1, TS: base.Add(time.Second), SourceID: src, Message: "b"},
	}); err != nil {
		t.Fatal(err)
	}
	s.Close()

	s, err = Open(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if next := s.AllocIDs(1); next != id+2 {
		t.Fatalf("next id after reopen = %d, want %d", next, id+2)
	}
	cp, err := s.Checkpoint(ctx, src)
	if err != nil || !cp.Equal(base.Add(time.Second)) {
		t.Fatalf("checkpoint = %v %v", cp, err)
	}
	if c, ok := s.Source(src); !ok || c.Name != "x" || c.State != model.StateRemoved {
		t.Fatalf("source after reopen = %+v", c)
	}
	if again, _ := s.UpsertSource(ctx, &model.Container{ID: "x", Name: "x-renamed"}); again != src {
		t.Fatalf("upsert returned new id %d", again)
	}
}

func TestRetention(t *testing.T) {
	f := newFixture(t)
	now := base
	for d := 0; d < 5; d++ {
		f.write(f.api, now.Add(-time.Duration(d)*24*time.Hour), fmt.Sprintf("api day %d", d))
		f.write(f.other, now.Add(-time.Duration(d)*24*time.Hour), fmt.Sprintf("worker day %d", d))
	}
	ctx := context.Background()
	if err := f.s.ApplyRetention(ctx, storage.RetentionPolicy{MaxAge: 3 * 24 * time.Hour}, now); err != nil {
		t.Fatal(err)
	}
	// cutoff is day -3 at 10:00, so the day -3 shard still holds in-window time and is kept.
	if got := f.search("", time.Time{}, time.Time{}); len(got.Entries) != 8 {
		t.Fatalf("after age retention: %v", messages(got))
	}
	files, _ := filepath.Glob(filepath.Join(f.s.dir, "logs-*.db"))
	if len(files) != 4 {
		t.Fatalf("shard files = %v", files)
	}

	// per-container rule: keep api only 1 day
	if err := f.s.ApplyRetention(ctx, storage.RetentionPolicy{Rules: []storage.RetentionRule{{Label: "tier=web", MaxAge: 36 * time.Hour}}}, now); err != nil {
		t.Fatal(err)
	}
	if got := f.search("container:api", time.Time{}, time.Time{}); len(got.Entries) != 2 {
		t.Fatalf("after rule retention api: %v", messages(got))
	}
	if got := f.search("day", time.Time{}, time.Time{}); len(got.Entries) != 6 {
		t.Fatalf("fts after rule retention: %v", messages(got))
	}

	// size: shrink to roughly one shard; today's shard is never dropped
	if err := f.s.ApplyRetention(ctx, storage.RetentionPolicy{MaxBytes: 1}, now); err != nil {
		t.Fatal(err)
	}
	files, _ = filepath.Glob(filepath.Join(f.s.dir, "logs-*.db"))
	if len(files) != 1 {
		t.Fatalf("after size retention: %v", files)
	}
	if _, err := os.Stat(filepath.Join(f.s.dir, shardFile(dayStart(now)))); err != nil {
		t.Fatalf("today's shard removed: %v", err)
	}
}

func BenchmarkWrite(b *testing.B) {
	s, err := Open(b.TempDir(), nil)
	if err != nil {
		b.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	src, _ := s.UpsertSource(ctx, &model.Container{ID: "bench", Name: "bench"})
	const batchSize = 1000
	raw := `{"level":"info","msg":"request completed","route":"/api/orders","status":200,"duration_ms":12.4,"request_id":"req-8f2c1a"}`
	p := ingest.Parse(raw)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		batch := make([]model.Entry, batchSize)
		first := s.AllocIDs(batchSize)
		for j := range batch {
			batch[j] = model.Entry{ID: first + int64(j), TS: base.Add(time.Duration(i*batchSize+j) * time.Millisecond), SourceID: src,
				Message: raw, Plain: p.Plain, Fields: p.Fields, Level: p.Level, RequestID: p.RequestID}
		}
		if err := s.Write(ctx, batch); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportMetric(float64(b.N*batchSize)/b.Elapsed().Seconds(), "lines/s")
}

// Text search must walk the FTS index; probing MATCH per row from a metadata index made a
// one-hour phrase search on a busy shard take tens of seconds.
func TestTextSearchPlanDrivesFromFTS(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	var batch []model.Entry
	for i := 0; i < 500; i++ {
		raw := "INFO request completed"
		p := ingest.Parse(raw)
		batch = append(batch, model.Entry{ID: f.s.AllocIDs(1), TS: base.Add(time.Duration(i) * time.Second), SourceID: f.api, Level: p.Level, Message: raw, Plain: p.Plain})
	}
	if err := f.s.Write(ctx, batch); err != nil {
		t.Fatal(err)
	}
	sh, err := f.s.shardFor(base)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := sh.db.QueryContext(ctx, "EXPLAIN QUERY PLAN SELECT l.id FROM "+ftsJoin+
		" WHERE logs_fts MATCH ? AND l.source_id IN (?) AND l.ts >= ? AND l.ts < ? ORDER BY logs_fts.rowid DESC LIMIT 10",
		`"request completed"`, f.api, base.UnixNano(), base.Add(time.Hour).UnixNano())
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var id, parent, notused int
		var detail string
		if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, detail)
	}
	if len(plan) == 0 || !strings.HasPrefix(plan[0], "SCAN logs_fts") {
		t.Fatalf("text search should start from the FTS index, plan = %q", plan)
	}
}
