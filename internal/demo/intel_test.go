package demo_test

import (
	"context"
	"testing"
	"time"

	"github.com/kidyoh/tailbee/internal/anomaly"
	"github.com/kidyoh/tailbee/internal/demo"
	"github.com/kidyoh/tailbee/internal/ingest"
	"github.com/kidyoh/tailbee/internal/model"
	"github.com/kidyoh/tailbee/internal/registry"
	"github.com/kidyoh/tailbee/internal/storage"
	"github.com/kidyoh/tailbee/internal/storage/sqlite"
	"github.com/kidyoh/tailbee/internal/templates"
)

// runStack replays an hour of demo history through the full intelligence stack and returns
// the anomalies by kind.
func runStack(t *testing.T, seed uint64) (map[string]int, map[string]int) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	store, err := sqlite.Open(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	reg := registry.New()
	pipe := ingest.NewPipeline(ingest.Config{}, store, ingest.NewHub(), ingest.NewMeter(), nil)
	tmpl, err := templates.NewService(ctx, store, templates.Config{})
	if err != nil {
		t.Fatal(err)
	}
	eng := anomaly.New(anomaly.Config{}, store, anomaly.Lookups{
		Container: reg.Lookup,
		Template: func(id int64) (anomaly.TemplateInfo, bool) {
			tp, ok := tmpl.Miner.Get(id)
			return anomaly.TemplateInfo{Text: tp.Text(), Level: tp.Level}, ok
		},
	}, nil)
	eng.Restore(ctx)
	pipe.SetHooks(ingest.Hooks{Assign: tmpl.Assign, Observe: []func([]model.Entry){eng.Observe}, AfterWrite: func(ctx context.Context) { _ = tmpl.Persist(ctx) }})
	pctx, stopPipe := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { pipe.Run(pctx); close(done) }()
	go eng.Start(ctx)

	d := demo.New(demo.Options{Backfill: time.Hour, Seed: seed}, reg, store, pipe, nil)
	d.SetEventRecorder(eng)
	if err := d.Start(ctx); err != nil {
		t.Fatal(err)
	}
	// Wait until the whole hour of history has been submitted and stop generating live
	// lines, then wait until the pipeline has written it all: the line count must hold
	// still for several polls in a row, since one large batch can take seconds to land on
	// a slow (or -race) runner.
	select {
	case <-d.HistoryDone():
	case <-time.After(3 * time.Minute):
		t.Fatal("demo history was not submitted in time")
	}
	d.Stop()
	deadline := time.Now().Add(2 * time.Minute)
	var prev int64 = -1
	for stable := 0; stable < 3; {
		if time.Now().After(deadline) {
			t.Fatal("pipeline did not settle")
		}
		time.Sleep(time.Second)
		st, _ := store.Stats(ctx)
		if st.Lines == prev && st.Lines > 0 {
			stable++
		} else {
			stable = 0
		}
		prev = st.Lines
	}
	time.Sleep(3 * time.Second)
	stopPipe()
	<-done
	list, _ := store.Anomalies(ctx, storage.AnomalyQuery{Limit: 10000})
	out := map[string]int{}
	for _, a := range list {
		out[a.Kind]++
	}
	incs, _ := store.Incidents(ctx, storage.IncidentQuery{Limit: 1000})
	sev := map[string]int{}
	for _, in := range incs {
		if in.Title != "" {
			sev[string(in.Severity)]++
		}
	}
	return out, sev
}

func TestDemoHistoryProducesConsistentIncidents(t *testing.T) {
	if testing.Short() {
		t.Skip("slow")
	}
	for i := 0; i < 3; i++ {
		got, sev := runStack(t, uint64(11+i))
		t.Logf("run %d: anomalies %v, incidents by severity %v", i, got, sev)
		// six incident cycles in an hour rotate through the four scenarios; the first falls
		// in the warm-up period, so every scenario appears at least once
		incidents := 0
		for _, n := range sev {
			incidents += n
		}
		if incidents < 4 || len(sev) < 2 {
			t.Fatalf("run %d: want ≥4 incidents of ≥2 severities, got %v", i, sev)
		}
		if got[anomaly.KindErrorSpike] < 4 || got[anomaly.KindRestartLoop] < 1 || got[anomaly.KindOOM] < 2 {
			t.Fatalf("run %d: too few anomalies: %v", i, got)
		}
	}
}
