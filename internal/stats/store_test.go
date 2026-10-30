package stats

import (
	"testing"
	"time"

	"github.com/kidyoh/tailbee/internal/model"
)

func TestStore(t *testing.T) {
	now := time.Unix(1000, 0)
	s := New()
	s.now = func() time.Time { return now }
	for i := 0; i < Keep+5; i++ {
		s.Add(1, model.Stats{TS: now.Add(time.Duration(i-Keep-4) * 5 * time.Second), CPU: float64(i), Mem: uint64(i), NetRx: uint64(i * 1000), BlkWrite: uint64(i * 10)})
	}
	s.Add(1, model.Stats{TS: now.Add(-time.Hour), CPU: 999})  // out of order: ignored
	s.Add(2, model.Stats{TS: now.Add(-time.Minute), CPU: 50}) // stale
	cur := s.Current()
	v, ok := cur[1]
	if !ok || len(cur) != 1 {
		t.Fatalf("current: %+v", cur)
	}
	if len(v.CPUHistory) != Keep || v.CPU != float64(Keep+4) || v.CPUHistory[0] != 5 {
		t.Fatalf("history: %v (cpu %v)", v.CPUHistory, v.CPU)
	}
	if v.NetRxRate != 200 || v.BlkWriteRate != 2 {
		t.Fatalf("rates: %v %v", v.NetRxRate, v.BlkWriteRate)
	}
	// A restart resets counters: no negative rate.
	s.Add(1, model.Stats{TS: now.Add(time.Second), NetRx: 5})
	if r := s.Current()[1].NetRxRate; r != 0 {
		t.Fatalf("rate after reset: %v", r)
	}
	s.SetCapacity(model.Capacity{Host: "web-1", CPUs: 4, Mem: 8 << 30})
	if c := s.Capacities()["web-1"]; c.CPUs != 4 {
		t.Fatalf("capacity: %+v", c)
	}
}
