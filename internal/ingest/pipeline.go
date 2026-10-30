package ingest

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/kidyoh/tailbee/internal/metrics"
	"github.com/kidyoh/tailbee/internal/model"
	"github.com/kidyoh/tailbee/internal/storage"
)

// RawLine is an unparsed line read from a source.
type RawLine struct {
	SourceID int64
	TS       time.Time
	Stream   model.Stream
	Line     string
	// Level is the level the source reports, used when the line itself doesn't say
	// (Vercel tells console.error from console.log; Docker can't).
	Level model.Level
}

// Config tunes batching.
type Config struct {
	QueueSize     int           // raw lines buffered before Submit blocks
	BatchSize     int           // max entries per write
	FlushInterval time.Duration // max time before a parsed entry reaches live subscribers
	// WriteInterval is the max time an entry waits before being persisted. Writes are
	// batched separately from live delivery because per-transaction overhead dominates CPU
	// at low ingest rates.
	WriteInterval time.Duration
	// LiveWindow: entries older than this (e.g. backfill) are stored but not broadcast or metered.
	LiveWindow time.Duration
}

func (c *Config) defaults() {
	if c.QueueSize <= 0 {
		c.QueueSize = 16384
	}
	if c.BatchSize <= 0 {
		c.BatchSize = 2000
	}
	if c.FlushInterval <= 0 {
		c.FlushInterval = 100 * time.Millisecond
	}
	if c.WriteInterval <= 0 {
		c.WriteInterval = time.Second
	}
	if c.WriteInterval < c.FlushInterval {
		c.WriteInterval = c.FlushInterval
	}
	if c.LiveWindow <= 0 {
		c.LiveWindow = time.Minute
	}
}

// Pipeline parses raw lines, assigns IDs, broadcasts them to live subscribers and persists
// them in batches. Submit applies backpressure instead of dropping: Docker buffers container
// output in its log driver, so a slow reader only lags, it never blocks the container.
type Pipeline struct {
	cfg   Config
	in    chan RawLine
	store storage.Store
	hub   *Hub
	meter *Meter
	log   *slog.Logger

	// lastLevel remembers each source's previous level so continuation lines (stack traces)
	// inherit it.
	lastLevel map[int64]levelMemo

	hooks Hooks
}

// Hooks extend the pipeline with intelligence stages.
type Hooks struct {
	// Assign runs on every parsed entry (e.g. template mining) before IDs are assigned.
	Assign func(e *model.Entry)
	// Observe receives every batch (including backfilled history) after IDs are assigned.
	Observe []func(entries []model.Entry)
	// AfterWrite runs on the writer goroutine after each persisted batch.
	AfterWrite func(ctx context.Context)
}

// SetHooks installs hooks; call before Run.
func (p *Pipeline) SetHooks(h Hooks) { p.hooks = h }

type levelMemo struct {
	level model.Level
	ts    time.Time
}

func NewPipeline(cfg Config, store storage.Store, hub *Hub, meter *Meter, log *slog.Logger) *Pipeline {
	cfg.defaults()
	if log == nil {
		log = slog.Default()
	}
	return &Pipeline{
		cfg: cfg, in: make(chan RawLine, cfg.QueueSize), store: store, hub: hub, meter: meter, log: log,
		lastLevel: map[int64]levelMemo{},
	}
}

// Submit enqueues a line, blocking while the queue is full.
func (p *Pipeline) Submit(ctx context.Context, l RawLine) error {
	select {
	case p.in <- l:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Run processes lines until ctx is cancelled, then flushes what is pending.
func (p *Pipeline) Run(ctx context.Context) {
	writes := make(chan []model.Entry, 4)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for batch := range writes {
			p.write(batch)
		}
	}()

	ticker := time.NewTicker(p.cfg.FlushInterval)
	defer ticker.Stop()
	batch := make([]model.Entry, 0, 256)                 // parsed, not yet delivered live
	unwritten := make([]model.Entry, 0, p.cfg.BatchSize) // delivered, not yet persisted
	lastWrite := time.Now()

	write := func() {
		if len(unwritten) == 0 {
			return
		}
		writes <- unwritten
		unwritten = make([]model.Entry, 0, p.cfg.BatchSize)
		lastWrite = time.Now()
	}
	flush := func() {
		if len(batch) > 0 {
			first := p.store.AllocIDs(len(batch))
			cutoff := time.Now().Add(-p.cfg.LiveWindow)
			live := 0
			for i := range batch {
				batch[i].ID = first + int64(i)
				if batch[i].TS.After(cutoff) {
					live++
				}
			}
			if live == len(batch) {
				p.publish(batch)
			} else if live > 0 {
				fresh := make([]model.Entry, 0, live)
				for _, e := range batch {
					if e.TS.After(cutoff) {
						fresh = append(fresh, e)
					}
				}
				p.publish(fresh)
			}
			for _, obs := range p.hooks.Observe {
				obs(batch)
			}
			unwritten = append(unwritten, batch...)
			batch = batch[:0:0]
		}
		if len(unwritten) >= p.cfg.BatchSize || time.Since(lastWrite) >= p.cfg.WriteInterval {
			write()
		}
	}

	for {
		select {
		case l := <-p.in:
			batch = append(batch, p.parse(l))
			if len(batch) >= p.cfg.BatchSize {
				flush()
			}
		case <-ticker.C:
			metrics.IngestQueueDepth.Set(float64(len(p.in)))
			flush()
		case <-ctx.Done():
			// drain whatever is already queued
			for {
				select {
				case l := <-p.in:
					batch = append(batch, p.parse(l))
					if len(batch) >= p.cfg.BatchSize {
						flush()
					}
					continue
				default:
				}
				break
			}
			flush()
			write()
			close(writes)
			<-done
			return
		}
	}
}

func (p *Pipeline) publish(entries []model.Entry) {
	p.hub.Publish(entries)
	p.meter.Observe(entries)
}

func (p *Pipeline) write(batch []model.Entry) {
	start := time.Now()
	// Writes must not be lost to a cancelled request context during shutdown.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for attempt := 0; ; attempt++ {
		err := p.store.Write(ctx, batch)
		if err == nil {
			break
		}
		if attempt >= 2 {
			metrics.IngestWriteErrors.Inc()
			p.log.Error("ingest: dropping batch after write failures", "lines", len(batch), "err", err)
			return
		}
		p.log.Warn("ingest: batch write failed, retrying", "err", err)
		time.Sleep(time.Duration(attempt+1) * 200 * time.Millisecond)
	}
	metrics.IngestBatchSeconds.Observe(time.Since(start).Seconds())
	if p.hooks.AfterWrite != nil {
		p.hooks.AfterWrite(ctx)
	}
}

func (p *Pipeline) parse(l RawLine) model.Entry {
	parsed := Parse(l.Line)
	e := model.Entry{
		TS: l.TS, SourceID: l.SourceID, Stream: l.Stream, Level: parsed.Level,
		Message: l.Line, Plain: parsed.Plain, Fields: parsed.Fields, RequestID: parsed.RequestID,
		JSON: parsed.JSON,
	}
	if e.Level == model.LevelUnknown {
		e.Level = l.Level
	}
	if e.Stream == 0 {
		e.Stream = model.StreamStdout
	}
	prev, ok := p.lastLevel[l.SourceID]
	if e.Level == model.LevelUnknown && ok && isContinuation(parsed.Plain) && l.TS.Sub(prev.ts) < 2*time.Second {
		e.Level = prev.level
	}
	p.lastLevel[l.SourceID] = levelMemo{level: e.Level, ts: l.TS}
	if p.hooks.Assign != nil {
		p.hooks.Assign(&e)
	}
	metrics.IngestLines.WithLabelValues(e.Level.String()).Inc()
	metrics.IngestBytes.Add(float64(len(l.Line)))
	return e
}

// isContinuation reports whether a line looks like part of a multi-line record (stack frame).
func isContinuation(plain string) bool {
	if plain == "" {
		return false
	}
	if plain[0] == ' ' || plain[0] == '\t' {
		return true
	}
	return strings.HasPrefix(plain, "goroutine ") || strings.HasPrefix(plain, "Caused by:") ||
		strings.HasPrefix(plain, "Traceback ") || strings.HasPrefix(plain, "created by ") ||
		strings.HasPrefix(plain, "main.") || strings.HasPrefix(plain, "...")
}
