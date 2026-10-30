package ingest_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/kidyoh/tailbee/internal/ingest"
	"github.com/kidyoh/tailbee/internal/model"
	"github.com/kidyoh/tailbee/internal/storage"
	"github.com/kidyoh/tailbee/internal/storage/query"
	"github.com/kidyoh/tailbee/internal/storage/sqlite"
)

func TestPipelineEndToEnd(t *testing.T) {
	store, err := sqlite.Open(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx, cancel := context.WithCancel(context.Background())
	src, _ := store.UpsertSource(ctx, &model.Container{ID: "c1", Name: "api"})

	hub := ingest.NewHub()
	meter := ingest.NewMeter()
	p := ingest.NewPipeline(ingest.Config{BatchSize: 50, FlushInterval: 20 * time.Millisecond}, store, hub, meter, nil)

	q, _ := query.Parse("level:error", time.Now())
	errSub := hub.Subscribe(q.Matcher(nil), 16)
	defer errSub.Close()

	done := make(chan struct{})
	go func() { p.Run(ctx); close(done) }()

	now := time.Now()
	lines := []string{
		"ERROR boom",
		"panic: nil map",
		"goroutine 1 [running]:",
		"\tmain.main()",
		`{"level":"info","msg":"ok"}`,
	}
	for i, l := range lines {
		if err := p.Submit(ctx, ingest.RawLine{SourceID: src, TS: now.Add(time.Duration(i) * time.Millisecond), Line: l}); err != nil {
			t.Fatal(err)
		}
	}
	// an old line (backfill) is stored but not broadcast
	_ = p.Submit(ctx, ingest.RawLine{SourceID: src, TS: now.Add(-time.Hour), Line: "ERROR old"})
	for i := 0; i < 200; i++ {
		_ = p.Submit(ctx, ingest.RawLine{SourceID: src, TS: now.Add(time.Second), Line: fmt.Sprintf("INFO bulk %d", i)})
	}

	var got []model.Entry
	timeout := time.After(2 * time.Second)
	for len(got) < 1 {
		select {
		case b := <-errSub.C:
			got = append(got, b...)
		case <-timeout:
			t.Fatal("no live entries")
		}
	}
	if got[0].Message != "ERROR boom" || got[0].ID == 0 {
		t.Fatalf("first live entry = %+v", got[0])
	}

	cancel()
	<-done

	res, err := store.Search(context.Background(), storage.SearchRequest{Query: &query.Query{}, Limit: 1000})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != len(lines)+201 {
		t.Fatalf("stored %d entries", len(res.Entries))
	}
	levels := map[string]model.Level{}
	for _, e := range res.Entries {
		levels[e.Message] = e.Level
	}
	if levels["goroutine 1 [running]:"] != model.LevelFatal || levels["\tmain.main()"] != model.LevelFatal {
		t.Fatalf("continuation lines did not inherit level: %v", levels)
	}
}

func TestHubDropsForSlowSubscriber(t *testing.T) {
	hub := ingest.NewHub()
	sub := hub.Subscribe(nil, 1)
	defer sub.Close()
	hub.Publish([]model.Entry{{Message: "a"}})
	hub.Publish([]model.Entry{{Message: "b"}, {Message: "c"}})
	if n := sub.TakeDropped(); n != 2 {
		t.Fatalf("dropped = %d", n)
	}
	if b := <-sub.C; b[0].Message != "a" {
		t.Fatalf("got %v", b)
	}
}
