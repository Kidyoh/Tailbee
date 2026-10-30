// Package stats keeps recent resource samples (CPU, memory, network, disk) of every
// container in memory, for the live view on the overview page. Nothing is written to disk.
package stats

import (
	"sync"
	"time"

	"github.com/kidyoh/tailbee/internal/model"
)

// Keep is how many samples each container keeps (5 minutes at one per 5 s).
const Keep = 60

// Stale is when a container's samples stop counting (it stopped, or its host went away).
const Stale = 30 * time.Second

// Store holds the samples.
type Store struct {
	mu     sync.Mutex
	series map[int64][]model.Stats // ring, oldest first
	caps   map[string]model.Capacity
	now    func() time.Time
}

// New returns an empty store.
func New() *Store {
	return &Store{series: map[int64][]model.Stats{}, caps: map[string]model.Capacity{}, now: time.Now}
}

// Add records a sample.
func (s *Store) Add(sourceID int64, st model.Stats) {
	if st.TS.IsZero() {
		st.TS = s.now()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	ser := s.series[sourceID]
	if n := len(ser); n > 0 && !st.TS.After(ser[n-1].TS) {
		return // out of order or repeated
	}
	if len(ser) >= Keep {
		ser = append(ser[:0], ser[len(ser)-Keep+1:]...)
	}
	s.series[sourceID] = append(ser, st)
}

// SetCapacity records a host's CPUs and memory.
func (s *Store) SetCapacity(c model.Capacity) {
	if c.Host == "" {
		return
	}
	s.mu.Lock()
	s.caps[c.Host] = c
	s.mu.Unlock()
}

// View is a container's current usage with rates and short histories.
type View struct {
	model.Stats
	NetRxRate    float64   `json:"netRxRate" doc:"Bytes per second"`
	NetTxRate    float64   `json:"netTxRate"`
	BlkReadRate  float64   `json:"blkReadRate"`
	BlkWriteRate float64   `json:"blkWriteRate"`
	CPUHistory   []float64 `json:"cpuHistory"`
	MemHistory   []uint64  `json:"memHistory"`
}

func rate(a, b uint64, d time.Duration) float64 {
	if b < a || d <= 0 {
		return 0 // counter reset (restart)
	}
	return float64(b-a) / d.Seconds()
}

// Current returns each container with a fresh sample, and drops stale ones.
func (s *Store) Current() map[int64]View {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	out := make(map[int64]View, len(s.series))
	for id, ser := range s.series {
		last := ser[len(ser)-1]
		if now.Sub(last.TS) > Stale {
			if now.Sub(last.TS) > 10*time.Minute {
				delete(s.series, id)
			}
			continue
		}
		v := View{Stats: last, CPUHistory: make([]float64, len(ser)), MemHistory: make([]uint64, len(ser))}
		for i, x := range ser {
			v.CPUHistory[i], v.MemHistory[i] = x.CPU, x.Mem
		}
		if len(ser) > 1 {
			prev := ser[len(ser)-2]
			d := last.TS.Sub(prev.TS)
			v.NetRxRate, v.NetTxRate = rate(prev.NetRx, last.NetRx, d), rate(prev.NetTx, last.NetTx, d)
			v.BlkReadRate, v.BlkWriteRate = rate(prev.BlkRead, last.BlkRead, d), rate(prev.BlkWrite, last.BlkWrite, d)
		}
		out[id] = v
	}
	return out
}

// Capacities returns every host's CPUs and memory.
func (s *Store) Capacities() map[string]model.Capacity {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]model.Capacity, len(s.caps))
	for k, v := range s.caps {
		out[k] = v
	}
	return out
}
