// Package registry tracks the live state of every log source (Docker containers and demo
// services) and notifies subscribers when it changes.
package registry

import (
	"sort"
	"sync"

	"github.com/kidyoh/tailbee/internal/model"
)

// Registry is a concurrency-safe set of containers keyed by source ID.
type Registry struct {
	mu   sync.RWMutex
	byID map[int64]model.Container
	subs map[chan struct{}]struct{}
}

func New() *Registry {
	return &Registry{byID: map[int64]model.Container{}, subs: map[chan struct{}]struct{}{}}
}

// Upsert stores c (which must have a SourceID) and notifies subscribers.
func (r *Registry) Upsert(c model.Container) {
	r.mu.Lock()
	r.byID[c.SourceID] = c
	r.mu.Unlock()
	r.notify()
}

// Update applies fn to the container with id, if present, and notifies subscribers.
func (r *Registry) Update(id int64, fn func(*model.Container)) bool {
	r.mu.Lock()
	c, ok := r.byID[id]
	if ok {
		fn(&c)
		r.byID[id] = c
	}
	r.mu.Unlock()
	if ok {
		r.notify()
	}
	return ok
}

// Get returns the container with the given source ID.
func (r *Registry) Get(id int64) (model.Container, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	c, ok := r.byID[id]
	return c, ok
}

// Lookup is like Get but returns a pointer copy (nil when unknown), for query matchers.
func (r *Registry) Lookup(id int64) *model.Container {
	if c, ok := r.Get(id); ok {
		return &c
	}
	return nil
}

// List returns all containers sorted by name.
func (r *Registry) List() []model.Container {
	r.mu.RLock()
	out := make([]model.Container, 0, len(r.byID))
	for _, c := range r.byID {
		out = append(out, c)
	}
	r.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].SourceID < out[j].SourceID
	})
	return out
}

// Subscribe returns a channel that receives a signal (coalesced) after every change.
func (r *Registry) Subscribe() (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	r.mu.Lock()
	r.subs[ch] = struct{}{}
	r.mu.Unlock()
	return ch, func() {
		r.mu.Lock()
		delete(r.subs, ch)
		r.mu.Unlock()
	}
}

func (r *Registry) notify() {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for ch := range r.subs {
		select {
		case ch <- struct{}{}:
		default: // a signal is already pending
		}
	}
}
