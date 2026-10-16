package anomaly

import (
	"context"
	"testing"
	"time"

	"github.com/kidyoh/koozle/internal/model"
	"github.com/kidyoh/koozle/internal/storage"
	"github.com/kidyoh/koozle/internal/storage/sqlite"
)

type harness struct {
	t      *testing.T
	e      *Engine
	store  *sqlite.Store
	clock  time.Time
	nextID int64
	notes  []Notification
	cs     map[int64]*model.Container
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	st, err := sqlite.Open(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	h := &harness{t: t, store: st, clock: time.Date(2026, 10, 16, 9, 0, 0, 0, time.UTC), cs: map[int64]*model.Container{
		1: {SourceID: 1, Name: "api", State: model.StateRunning},
		2: {SourceID: 2, Name: "worker", State: model.StateRunning},
	}}
	h.e = New(Config{Grace: time.Nanosecond, LiveLag: time.Nanosecond}, st, Lookups{
		Container: func(id int64) *model.Container { return h.cs[id] },
		Template: func(id int64) (TemplateInfo, bool) {
			return TemplateInfo{Text: "boom <*>", Level: model.LevelError}, true
		},
	}, nil)
	h.e.now = func() time.Time { return h.clock }
	h.e.Subscribe(func(n Notification) { h.notes = append(h.notes, n) })
	return h
}

// minute feeds one minute of traffic: n lines per source, errs of which are errors.
func (h *harness) minute(lines map[int64][2]int, extra ...model.Entry) {
	var batch []model.Entry
	for src, v := range lines {
		for i := 0; i < v[0]; i++ {
			lvl := model.LevelInfo
			if i < v[1] {
				lvl = model.LevelError
			}
			h.nextID++
			batch = append(batch, model.Entry{ID: h.nextID, SourceID: src, Level: lvl, TS: h.clock.Add(time.Duration(i) * time.Second / time.Duration(v[0]+1))})
		}
	}
	for _, x := range extra {
		h.nextID++
		x.ID = h.nextID
		if x.TS.IsZero() {
			x.TS = h.clock.Add(30 * time.Second)
		}
		batch = append(batch, x)
	}
	h.e.Observe(batch)
	h.clock = h.clock.Add(time.Minute)
	// evaluate just after the minute closes, like the 2s ticker would
	h.clock = h.clock.Add(time.Second)
	h.e.Evaluate(context.Background())
	h.clock = h.clock.Add(-time.Second)
}

func (h *harness) anomalies(kind string) []storage.Anomaly {
	list, err := h.store.Anomalies(context.Background(), storage.AnomalyQuery{})
	if err != nil {
		h.t.Fatal(err)
	}
	var out []storage.Anomaly
	for _, a := range list {
		if kind == "" || a.Kind == kind {
			out = append(out, a)
		}
	}
	return out
}

func TestErrorSpikeOpensAndResolvesIncident(t *testing.T) {
	h := newHarness(t)
	for i := 0; i < 20; i++ {
		h.minute(map[int64][2]int{1: {60, i % 2}, 2: {30, 0}})
	}
	if n := len(h.anomalies("")); n != 0 {
		t.Fatalf("anomalies during steady state: %d", n)
	}
	h.minute(map[int64][2]int{1: {120, 80}, 2: {30, 0}})
	h.minute(map[int64][2]int{1: {120, 90}, 2: {30, 0}})
	spikes := h.anomalies(KindErrorSpike)
	if len(spikes) != 1 || spikes[0].Status != storage.StatusOpen || spikes[0].Value != 90 || spikes[0].Severity != storage.SeverityCritical {
		t.Fatalf("spikes = %+v", spikes)
	}
	if len(spikes[0].Samples) == 0 || spikes[0].IncidentID == 0 {
		t.Fatalf("missing samples/incident: %+v", spikes[0])
	}
	inc, _ := h.store.GetIncident(context.Background(), spikes[0].IncidentID)
	if inc.Status != storage.StatusOpen || inc.Title != "Error spike in api" || inc.Severity != storage.SeverityCritical {
		t.Fatalf("incident = %+v", inc)
	}
	for i := 0; i < 16; i++ {
		h.minute(map[int64][2]int{1: {60, 0}, 2: {30, 0}})
	}
	spikes = h.anomalies(KindErrorSpike)
	inc, _ = h.store.GetIncident(context.Background(), spikes[0].IncidentID)
	if spikes[0].Status != storage.StatusResolved || spikes[0].End.IsZero() || inc.Status != storage.StatusResolved {
		t.Fatalf("not resolved: anomaly %+v incident %+v", spikes[0], inc)
	}
	var opened, resolved int
	for _, n := range h.notes {
		if n.Type == "incident" && n.Action == "opened" {
			opened++
		}
		if n.Type == "incident" && n.Action == "resolved" {
			resolved++
		}
	}
	if opened != 1 || resolved != 1 {
		t.Fatalf("incident notifications opened=%d resolved=%d", opened, resolved)
	}
}

func TestNewTemplateRestartLoopAndGrouping(t *testing.T) {
	h := newHarness(t)
	for i := 0; i < 12; i++ {
		h.minute(map[int64][2]int{1: {40, 0}, 2: {20, 0}})
	}
	// a new error pattern appears in worker, then worker crash-loops
	h.minute(map[int64][2]int{1: {40, 0}, 2: {20, 0}}, model.Entry{SourceID: 2, Level: model.LevelError, TemplateID: 77, NewTemplate: true})
	ctx := context.Background()
	for i := 0; i < 3; i++ {
		h.e.RecordEvent(ctx, storage.Event{TS: h.clock.Add(time.Duration(i) * 20 * time.Second), SourceID: 2, Kind: storage.EventDie, ExitCode: 2})
	}
	h.minute(map[int64][2]int{1: {40, 0}, 2: {20, 0}})
	nt := h.anomalies(KindNewTemplate)
	loop := h.anomalies(KindRestartLoop)
	if len(nt) != 1 || nt[0].TemplateID != 77 || nt[0].Severity != storage.SeverityMedium {
		t.Fatalf("new template = %+v", nt)
	}
	if len(loop) != 1 || loop[0].Severity != storage.SeverityHigh || loop[0].Value != 3 {
		t.Fatalf("restart loop = %+v", loop)
	}
	// the two exits before the loop fall in the same minute and merge into one crash
	if crashes := h.anomalies(KindCrash); len(crashes) != 1 {
		t.Fatalf("crashes before the loop = %d", len(crashes))
	}
	if loop[0].IncidentID != nt[0].IncidentID {
		t.Fatal("related anomalies should share an incident")
	}
	inc, _ := h.store.GetIncident(ctx, loop[0].IncidentID)
	if inc.Anomalies != 3 || inc.Severity != storage.SeverityHigh {
		t.Fatalf("incident = %+v", inc)
	}

	// user stop: die after stop is not a crash
	h.e.RecordEvent(ctx, storage.Event{TS: h.clock, SourceID: 1, Kind: storage.EventStop})
	h.e.RecordEvent(ctx, storage.Event{TS: h.clock.Add(2 * time.Second), SourceID: 1, Kind: storage.EventDie, ExitCode: 143})
	h.minute(map[int64][2]int{1: {40, 0}, 2: {20, 0}})
	for _, c := range h.anomalies(KindCrash) {
		if c.SourceIDs[0] == 1 {
			t.Fatal("user stop reported as a crash")
		}
	}
	if evs, _ := h.store.Events(ctx, storage.EventQuery{}); len(evs) != 5 {
		t.Fatalf("events persisted = %d", len(evs))
	}
}

func TestSilenceAndOOM(t *testing.T) {
	h := newHarness(t)
	for i := 0; i < 12; i++ {
		h.minute(map[int64][2]int{1: {30, 0}, 2: {30, 0}})
	}
	for i := 0; i < 4; i++ {
		h.minute(map[int64][2]int{1: {30, 0}}) // worker stops logging
	}
	silent := h.anomalies(KindSilent)
	if len(silent) != 1 || silent[0].SourceIDs[0] != 2 {
		t.Fatalf("silent = %+v", silent)
	}
	// a stopped container is not "silent"
	h.cs[1].State = model.StateExited
	for i := 0; i < 4; i++ {
		h.minute(nil)
	}
	for _, a := range h.anomalies(KindSilent) {
		if a.SourceIDs[0] == 1 {
			t.Fatal("stopped container reported silent")
		}
	}
	h.e.RecordEvent(context.Background(), storage.Event{TS: h.clock, SourceID: 1, Kind: storage.EventOOM})
	h.minute(nil)
	if oom := h.anomalies(KindOOM); len(oom) != 1 || oom[0].Severity != storage.SeverityCritical {
		t.Fatalf("oom = %+v", oom)
	}
}

func TestMarkExpectedSuppressesAndAdapts(t *testing.T) {
	h := newHarness(t)
	for i := 0; i < 15; i++ {
		h.minute(map[int64][2]int{1: {60, 1}})
	}
	h.minute(map[int64][2]int{1: {60, 40}})
	spikes := h.anomalies(KindErrorSpike)
	if len(spikes) != 1 {
		t.Fatalf("spikes = %d", len(spikes))
	}
	if _, err := h.e.MarkExpected(context.Background(), spikes[0].ID, time.Time{}, "batch job"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 10; i++ {
		h.minute(map[int64][2]int{1: {60, 40}})
	}
	spikes = h.anomalies(KindErrorSpike)
	if len(spikes) != 1 || spikes[0].Status != storage.StatusExpected {
		t.Fatalf("after expected: %+v", spikes)
	}
	if b := h.e.srcErr[1]; b.Mean < 30 {
		t.Fatalf("baseline did not adapt: %.1f", b.Mean)
	}
}

func TestBackfillIsEvaluatedInEventTime(t *testing.T) {
	h := newHarness(t)
	// An hour of history arrives at once (demo backfill / docker tail), ending in a spike.
	start := h.clock.Add(-time.Hour)
	var batch []model.Entry
	id := int64(0)
	for m := 0; m < 60; m++ {
		errs := 1
		if m >= 40 && m < 43 {
			errs = 60
		}
		for i := 0; i < 50; i++ {
			lvl := model.LevelInfo
			if i < errs {
				lvl = model.LevelError
			}
			id++
			batch = append(batch, model.Entry{ID: id, SourceID: 1, Level: lvl, TS: start.Add(time.Duration(m)*time.Minute + time.Duration(i)*time.Second)})
		}
	}
	h.e.Observe(batch)
	h.e.Evaluate(context.Background())
	spikes := h.anomalies(KindErrorSpike)
	if len(spikes) != 1 || !spikes[0].Start.Equal(start.Add(40*time.Minute)) || spikes[0].Status != storage.StatusResolved {
		t.Fatalf("spikes = %+v", spikes)
	}
}

// Spikes during warm-up must not hide later spikes (robust baseline).
func TestWarmupSpikeDoesNotMaskLaterSpikes(t *testing.T) {
	h := newHarness(t)
	for cycle := 0; cycle < 6; cycle++ {
		for i := 0; i < 4; i++ {
			h.minute(map[int64][2]int{1: {60, 2}})
		}
		h.minute(map[int64][2]int{1: {300, 240}})
	}
	if n := len(h.anomalies(KindErrorSpike)); n < 3 {
		t.Fatalf("spikes detected = %d, want every cycle after warm-up", n)
	}
}
