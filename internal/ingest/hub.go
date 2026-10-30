package ingest

import (
	"sync"
	"sync/atomic"

	"github.com/kidyoh/tailbee/internal/metrics"
	"github.com/kidyoh/tailbee/internal/model"
)

// Hub fans freshly parsed entries out to live-tail subscribers. Publishing never blocks:
// a subscriber whose buffer is full loses that batch and its Dropped counter grows.
type Hub struct {
	mu   sync.RWMutex
	subs map[*Subscription]struct{}
}

// Subscription receives batches of entries accepted by its filter.
type Subscription struct {
	C       chan []model.Entry
	filter  func(*model.Entry) bool
	dropped atomic.Int64
	hub     *Hub
}

func NewHub() *Hub { return &Hub{subs: map[*Subscription]struct{}{}} }

// Subscribe registers a subscriber. filter may be nil to receive everything.
func (h *Hub) Subscribe(filter func(*model.Entry) bool, buffer int) *Subscription {
	if buffer <= 0 {
		buffer = 64
	}
	s := &Subscription{C: make(chan []model.Entry, buffer), filter: filter, hub: h}
	h.mu.Lock()
	h.subs[s] = struct{}{}
	n := len(h.subs)
	h.mu.Unlock()
	metrics.StreamSubscribers.Set(float64(n))
	return s
}

// Close unregisters the subscription.
func (s *Subscription) Close() {
	h := s.hub
	h.mu.Lock()
	delete(h.subs, s)
	n := len(h.subs)
	h.mu.Unlock()
	metrics.StreamSubscribers.Set(float64(n))
}

// TakeDropped returns and resets the number of entries dropped since the last call.
func (s *Subscription) TakeDropped() int64 { return s.dropped.Swap(0) }

// Publish delivers entries to every subscriber whose filter accepts them.
func (h *Hub) Publish(entries []model.Entry) {
	if len(entries) == 0 {
		return
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for s := range h.subs {
		batch := entries
		if s.filter != nil {
			batch = nil
			for i := range entries {
				if s.filter(&entries[i]) {
					batch = append(batch, entries[i])
				}
			}
			if len(batch) == 0 {
				continue
			}
		}
		select {
		case s.C <- batch:
		default:
			s.dropped.Add(int64(len(batch)))
			metrics.StreamDropped.Add(float64(len(batch)))
		}
	}
}
