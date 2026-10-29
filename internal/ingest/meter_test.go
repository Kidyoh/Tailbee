package ingest

import (
	"testing"
	"time"

	"github.com/kidyoh/tailbee/internal/model"
)

func TestMeter(t *testing.T) {
	clock := time.Unix(1_000_000, 0)
	m := NewMeter()
	m.nowFunc = func() time.Time { return clock }
	for s := 0; s < 10; s++ {
		batch := []model.Entry{{SourceID: 1, Level: model.LevelInfo, TS: clock}, {SourceID: 2, Level: model.LevelError}}
		m.Observe(batch)
		clock = clock.Add(time.Second)
	}
	total, errs, per := m.Rates(10)
	if total != 2 || errs != 1 || per[1] != 1 || per[2] != 1 {
		t.Fatalf("rates total=%v errs=%v per=%v", total, errs, per)
	}
	series := m.Series(12)
	if len(series) != 12 || series[0].Total != 0 || series[11].Total != 2 || series[11].Errors != 1 {
		t.Fatalf("series = %+v", series)
	}
	// slots older than the ring are not reported
	clock = clock.Add(meterSeconds * time.Second)
	if total, _, _ := m.Rates(10); total != 0 {
		t.Fatalf("stale rate = %v", total)
	}
}

func TestMeterBucketsByEntryTime(t *testing.T) {
	clock := time.Unix(2_000_000, 0)
	m := NewMeter()
	m.nowFunc = func() time.Time { return clock }
	m.Observe([]model.Entry{{TS: clock.Add(-30 * time.Second)}, {TS: clock.Add(-30 * time.Second)}, {TS: clock}})
	series := m.Series(40)
	if series[10].Total != 2 { // now-30s
		t.Fatalf("series = %+v", series[8:12])
	}
}
