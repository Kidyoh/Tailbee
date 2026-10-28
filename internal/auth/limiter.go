package auth

import (
	"sync"
	"time"
)

// limiter slows down password guessing per client: after a few failures each further
// attempt must wait an exponentially growing delay (capped), reset by a success.
type limiter struct {
	mu      sync.Mutex
	entries map[string]*limitEntry
	free    int           // failures allowed before delays start
	max     time.Duration // longest delay
	now     func() time.Time
}

type limitEntry struct {
	fails int
	until time.Time
	seen  time.Time
}

func newLimiter() *limiter {
	return &limiter{entries: map[string]*limitEntry{}, free: 5, max: 15 * time.Minute, now: time.Now}
}

// Allow reports whether key may attempt now, and if not how long to wait.
func (l *limiter) Allow(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	e := l.entries[key]
	if e == nil {
		return true, 0
	}
	if wait := e.until.Sub(l.now()); wait > 0 {
		return false, wait
	}
	return true, 0
}

// Fail records a failed attempt.
func (l *limiter) Fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	e := l.entries[key]
	if e == nil {
		e = &limitEntry{}
		l.entries[key] = e
	}
	// forget old failures
	if now.Sub(e.seen) > l.max {
		e.fails = 0
	}
	e.fails++
	e.seen = now
	if over := e.fails - l.free; over > 0 {
		d := time.Second << min(over-1, 20)
		e.until = now.Add(min(d, l.max))
	}
	if len(l.entries) > 10_000 {
		for k, v := range l.entries {
			if now.Sub(v.seen) > l.max {
				delete(l.entries, k)
			}
		}
	}
}

// Success clears the key.
func (l *limiter) Success(key string) {
	l.mu.Lock()
	delete(l.entries, key)
	l.mu.Unlock()
}
