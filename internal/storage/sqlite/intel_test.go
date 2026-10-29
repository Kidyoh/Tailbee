package sqlite

import (
	"context"

	"github.com/kidyoh/tailbee/internal/storage/query"
	"testing"
	"time"

	"github.com/kidyoh/tailbee/internal/model"
	"github.com/kidyoh/tailbee/internal/secrets"
	"github.com/kidyoh/tailbee/internal/storage"
)

func TestTemplatesPersistAndCount(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	recs := []storage.TemplateRecord{
		{ID: 7, SourceID: f.api, Text: "request <*> completed", Level: model.LevelWarn, Count: 3, FirstSeen: base, LastSeen: base.Add(time.Minute), Example: "request 1 completed"},
		{ID: 9, SourceID: f.other, Text: "job done", Level: model.LevelInfo, Count: 1, FirstSeen: base, LastSeen: base},
	}
	if err := f.s.SaveTemplates(ctx, recs); err != nil {
		t.Fatal(err)
	}
	recs[0].Count = 10
	recs[0].FirstSeen = base.Add(time.Hour) // first_seen never moves forward
	if err := f.s.SaveTemplates(ctx, recs[:1]); err != nil {
		t.Fatal(err)
	}
	got, next, err := f.s.LoadTemplates(ctx)
	if err != nil || len(got) != 2 || next != 10 {
		t.Fatalf("load = %v next %d err %v", got, next, err)
	}
	for _, r := range got {
		if r.ID == 7 && (r.Count != 10 || !r.FirstSeen.Equal(base) || r.Level != model.LevelWarn) {
			t.Fatalf("template 7 = %+v", r)
		}
	}

	var batch []model.Entry
	for i := 0; i < 30; i++ {
		tmpl := int64(7)
		src := f.api
		if i%3 == 0 {
			tmpl, src = 9, f.other
		}
		batch = append(batch, model.Entry{ID: f.s.AllocIDs(1), TS: base.Add(time.Duration(i) * time.Minute), SourceID: src, Message: "x", TemplateID: tmpl})
	}
	if err := f.s.Write(ctx, batch); err != nil {
		t.Fatal(err)
	}
	c, err := f.s.TemplateCounts(ctx, storage.TemplateCountsRequest{From: base, To: base.Add(30 * time.Minute), Buckets: 6})
	if err != nil {
		t.Fatal(err)
	}
	if c.Totals[7] != 20 || c.Totals[9] != 10 || c.Step != 5*time.Minute || len(c.Series[7]) != 6 || c.Series[7][0] != 3 {
		t.Fatalf("counts = %+v", c)
	}
	c, _ = f.s.TemplateCounts(ctx, storage.TemplateCountsRequest{From: base, To: base.Add(30 * time.Minute), Buckets: 1, SourceIDs: []int64{f.other}})
	if len(c.Totals) != 1 || c.Totals[9] != 10 {
		t.Fatalf("source filter = %+v", c.Totals)
	}
	pq := mustQuery(t, "template:9")
	if res, _ := f.s.Search(ctx, storage.SearchRequest{Query: pq}); len(res.Entries) != 10 || res.Entries[0].TemplateID != 9 {
		t.Fatalf("template search = %d", len(res.Entries))
	}
}

func TestEventsAnomaliesIncidents(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	for i, kind := range []string{storage.EventDeploy, storage.EventRestart, storage.EventOOM} {
		if _, err := f.s.RecordEvent(ctx, storage.Event{TS: base.Add(time.Duration(i) * time.Minute), SourceID: f.api, Kind: kind, Message: kind}); err != nil {
			t.Fatal(err)
		}
	}
	evs, err := f.s.Events(ctx, storage.EventQuery{From: base, To: base.Add(time.Hour), Kinds: []string{storage.EventRestart, storage.EventOOM}})
	if err != nil || len(evs) != 2 || evs[0].Kind != storage.EventOOM || evs[0].ID == 0 {
		t.Fatalf("events = %+v %v", evs, err)
	}

	in := &storage.Incident{Title: "api errors", Status: storage.StatusOpen, Start: base, Severity: storage.SeverityHigh}
	if err := f.s.SaveIncident(ctx, in); err != nil || in.ID == 0 {
		t.Fatal(err)
	}
	ongoing := &storage.Anomaly{Key: "spike:api", Kind: "error_spike", Status: storage.StatusOpen, Start: base, SourceIDs: []int64{f.api}, IncidentID: in.ID}
	ended := &storage.Anomaly{Key: "new:1", Kind: "new_template", Status: storage.StatusResolved, Start: base.Add(-3 * time.Hour), End: base.Add(-2 * time.Hour), SourceIDs: []int64{f.other}}
	for _, a := range []*storage.Anomaly{ongoing, ended} {
		if err := f.s.SaveAnomaly(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	ongoing.Value = 42
	if err := f.s.SaveAnomaly(ctx, ongoing); err != nil {
		t.Fatal(err)
	}
	list, _ := f.s.Anomalies(ctx, storage.AnomalyQuery{From: base.Add(-time.Hour), To: base.Add(time.Hour)})
	if len(list) != 1 || list[0].Value != 42 {
		t.Fatalf("overlap query = %+v", list)
	}
	if list, _ := f.s.Anomalies(ctx, storage.AnomalyQuery{SourceID: f.other}); len(list) != 1 || list[0].Key != "new:1" {
		t.Fatalf("source query = %+v", list)
	}
	if list, _ := f.s.Anomalies(ctx, storage.AnomalyQuery{IncidentID: in.ID}); len(list) != 1 {
		t.Fatalf("incident query = %+v", list)
	}
	if got, err := f.s.GetIncident(ctx, in.ID); err != nil || got.Title != "api errors" {
		t.Fatalf("incident = %+v %v", got, err)
	}
	if _, err := f.s.GetAnomaly(ctx, 999); err != storage.ErrNotFound {
		t.Fatalf("missing anomaly err = %v", err)
	}

	if err := f.s.AddSuppression(ctx, &storage.Suppression{Key: "spike:api"}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.AddSuppression(ctx, &storage.Suppression{Key: "old", Until: base.Add(-time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if sp, _ := f.s.Suppressions(ctx, base); len(sp) != 1 || sp[0].Key != "spike:api" {
		t.Fatalf("suppressions = %+v", sp)
	}
}

func TestAlertingDocs(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	ch := &storage.Channel{Name: "ops", Type: "slack", Config: map[string]string{"url": "https://hooks"}, Enabled: true}
	if err := f.s.SaveChannel(ctx, ch); err != nil || ch.ID == 0 {
		t.Fatal(err)
	}
	r := &storage.AlertRule{Name: "5xx", Kind: "query", Query: "status:>=500", Comparator: ">", Threshold: 10, WindowSec: 300, ChannelIDs: []int64{ch.ID}}
	if err := f.s.SaveRule(ctx, r); err != nil {
		t.Fatal(err)
	}
	r.Threshold = 20
	if err := f.s.SaveRule(ctx, r); err != nil {
		t.Fatal(err)
	}
	rules, _ := f.s.Rules(ctx)
	if len(rules) != 1 || rules[0].Threshold != 20 || rules[0].ChannelIDs[0] != ch.ID {
		t.Fatalf("rules = %+v", rules)
	}
	if err := f.s.SaveRule(ctx, &storage.AlertRule{ID: 999}); err != storage.ErrNotFound {
		t.Fatalf("update missing = %v", err)
	}
	ev := &storage.AlertEvent{RuleID: r.ID, TS: base, Status: storage.AlertFiring, Title: "5xx", Deliveries: []storage.Delivery{{ChannelID: ch.ID, OK: true}}}
	if err := f.s.AddAlertEvent(ctx, ev); err != nil {
		t.Fatal(err)
	}
	if h, _ := f.s.AlertEvents(ctx, time.Time{}, time.Time{}, r.ID, 10); len(h) != 1 || !h[0].Deliveries[0].OK {
		t.Fatalf("history = %+v", h)
	}
	if err := f.s.DeleteChannel(ctx, ch.ID); err != nil {
		t.Fatal(err)
	}
	if chs, _ := f.s.Channels(ctx); len(chs) != 0 {
		t.Fatalf("channels = %+v", chs)
	}
}

func mustQuery(t *testing.T, q string) *query.Query {
	t.Helper()
	pq, err := query.Parse(q, base)
	if err != nil {
		t.Fatal(err)
	}
	return pq
}

// Ranges with hour-sized buckets that do not start on the hour must not count the partial
// edge hours in full (they come from the minute rollups).
func TestTemplateCountsUnalignedHours(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	base := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	var batch []model.Entry
	for i := 0; i < 4*60; i++ {
		batch = append(batch, model.Entry{ID: f.s.AllocIDs(1), TS: base.Add(time.Duration(i) * time.Minute), SourceID: f.api, Message: "x", TemplateID: 11})
	}
	if err := f.s.Write(ctx, batch); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		from, to time.Duration
		buckets  int
	}{
		{17 * time.Minute, 77 * time.Minute, 1},
		{25 * time.Minute, 205 * time.Minute, 1},
		{0, 3 * time.Hour, 3},
		{30 * time.Minute, 210 * time.Minute, 3},
	} {
		c, err := f.s.TemplateCounts(ctx, storage.TemplateCountsRequest{From: base.Add(tc.from), To: base.Add(tc.to), Buckets: tc.buckets})
		if err != nil {
			t.Fatal(err)
		}
		if want := int64((tc.to - tc.from) / time.Minute); c.Totals[11] != want {
			t.Errorf("[%v, %v) buckets=%d: total %d, want %d (step %v)", tc.from, tc.to, tc.buckets, c.Totals[11], want, c.Step)
		}
	}
}

func TestChannelsEncryptedAtRest(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	plain := &storage.Channel{Name: "old", Type: "slack", Enabled: true, Config: map[string]string{"webhook_url": "https://hooks.slack.test/SECRET1"}}
	if err := f.s.SaveChannel(ctx, plain); err != nil {
		t.Fatal(err)
	}
	box, _ := secrets.New(secrets.ParseKey("test key"))
	n, err := f.s.SetSecretBox(ctx, box)
	if err != nil || n != 1 {
		t.Fatalf("migrated %d, %v", n, err)
	}
	fresh := &storage.Channel{Name: "new", Type: "webhook", Enabled: true, Config: map[string]string{"url": "https://x.test", "secret": "SECRET2"}}
	if err := f.s.SaveChannel(ctx, fresh); err != nil {
		t.Fatal(err)
	}
	var leaked int
	_ = f.s.meta.QueryRow(`SELECT count(*) FROM channels WHERE data LIKE '%SECRET%' OR data NOT LIKE 'enc:v1:%'`).Scan(&leaked)
	if leaked != 0 {
		t.Fatalf("%d channel rows stored in plain text", leaked)
	}
	got, err := f.s.Channels(ctx)
	if err != nil || len(got) != 2 || got[0].Config["webhook_url"] != "https://hooks.slack.test/SECRET1" || got[1].Config["secret"] != "SECRET2" || got[1].ID != fresh.ID {
		t.Fatalf("channels = %+v, %v", got, err)
	}
	// a wrong key skips the rows instead of failing every alert operation
	wrong, _ := secrets.New(secrets.ParseKey("other"))
	f.s.box = wrong
	if got, err := f.s.Channels(ctx); err != nil || len(got) != 0 {
		t.Fatalf("wrong key: %+v, %v", got, err)
	}
}
