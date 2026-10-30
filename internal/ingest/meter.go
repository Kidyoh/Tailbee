package ingest

import (
	"sync"
	"time"

	"github.com/kidyoh/tailbee/internal/model"
)

const meterSeconds = 300

// Meter keeps per-second counters for the last five minutes, for live rates and sparklines.
type Meter struct {
	mu      sync.Mutex
	slots   [meterSeconds]meterSlot
	nowFunc func() time.Time
}

type meterSlot struct {
	sec     int64
	total   int64
	levels  [model.LevelFatal + 1]int64
	sources map[int64]int64
	errors  map[int64]int64
}

// RatePoint is one second of ingest activity.
type RatePoint struct {
	TS     int64 `json:"ts"` // unix seconds
	Total  int64 `json:"total"`
	Errors int64 `json:"errors"`
	Warns  int64 `json:"warns"`
}

func NewMeter() *Meter { return &Meter{nowFunc: time.Now} }

func (m *Meter) slot(sec int64) *meterSlot {
	s := &m.slots[sec%meterSeconds]
	if s.sec != sec {
		*s = meterSlot{sec: sec}
	}
	return s
}

// Observe counts a batch of entries at the current wall-clock second.
func (m *Meter) Observe(entries []model.Entry) {
	if len(entries) == 0 {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	// Count each line in the second it was logged (not when it arrived), so a burst of
	// recent backfill doesn't show up as a spike.
	now := m.nowFunc().Unix()
	for i := range entries {
		sec := entries[i].TS.Unix()
		if sec > now || sec <= now-meterSeconds+1 || entries[i].TS.IsZero() {
			sec = now
		}
		s := m.slot(sec)
		if s.sources == nil {
			s.sources = map[int64]int64{}
		}
		s.total++
		s.levels[entries[i].Level]++
		s.sources[entries[i].SourceID]++
		if entries[i].Level >= model.LevelError {
			if s.errors == nil {
				s.errors = map[int64]int64{}
			}
			s.errors[entries[i].SourceID]++
		}
	}
}

// Series returns the last n complete seconds, oldest first.
func (m *Meter) Series(n int) []RatePoint {
	if n > meterSeconds-1 {
		n = meterSeconds - 1
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.nowFunc().Unix()
	out := make([]RatePoint, n)
	for i := 0; i < n; i++ {
		sec := now - int64(n-i)
		p := RatePoint{TS: sec}
		if s := &m.slots[sec%meterSeconds]; s.sec == sec {
			p.Total = s.total
			p.Errors = s.levels[model.LevelError] + s.levels[model.LevelFatal]
			p.Warns = s.levels[model.LevelWarn]
		}
		out[i] = p
	}
	return out
}

// Rates returns total and error lines/sec averaged over the last window seconds, plus
// per-source lines/sec.
func (m *Meter) Rates(window int) (total, errors float64, perSource map[int64]float64) {
	if window < 1 {
		window = 1
	}
	if window > meterSeconds-1 {
		window = meterSeconds - 1
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.nowFunc().Unix()
	perSource = map[int64]float64{}
	var t, e int64
	for i := 1; i <= window; i++ {
		sec := now - int64(i)
		s := &m.slots[sec%meterSeconds]
		if s.sec != sec {
			continue
		}
		t += s.total
		e += s.levels[model.LevelError] + s.levels[model.LevelFatal]
		for id, n := range s.sources {
			perSource[id] += float64(n)
		}
	}
	w := float64(window)
	for id := range perSource {
		perSource[id] /= w
	}
	return float64(t) / w, float64(e) / w, perSource
}

// SourceErrors returns error+fatal lines per source over the last window seconds.
func (m *Meter) SourceErrors(window int) map[int64]int64 {
	if window < 1 {
		window = 1
	}
	if window > meterSeconds-1 {
		window = meterSeconds - 1
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.nowFunc().Unix()
	out := map[int64]int64{}
	for i := 0; i <= window; i++ {
		sec := now - int64(i)
		s := &m.slots[sec%meterSeconds]
		if s.sec != sec {
			continue
		}
		for id, n := range s.errors {
			out[id] += n
		}
	}
	return out
}
