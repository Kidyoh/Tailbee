// Package demo simulates a small microservice stack (gateway, api, worker, db, cache) that
// produces realistic logs in several formats, request IDs that flow across services, and a
// scripted incident every cycle. Cycles rotate through four scenarios of different shape and
// severity (see Scenario).
package demo

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/kidyoh/tailbee/internal/ingest"
	"github.com/kidyoh/tailbee/internal/model"
	"github.com/kidyoh/tailbee/internal/registry"
	"github.com/kidyoh/tailbee/internal/storage"
)

// Phase is the incident script stage at a point in time.
type Phase int

const (
	PhaseNormal Phase = iota
	PhaseLatency
	PhaseErrors
	PhaseRestartLoop
)

func (p Phase) String() string {
	return [...]string{"normal", "latency", "errors", "restart-loop"}[p]
}

// Scenario is the kind of incident a cycle plays out. Cycles rotate through them so the
// demo shows incidents of different shapes and severities.
type Scenario int

const (
	// ScenarioCascade: an api deploy exhausts the db connection pool; every service fails
	// and the worker crash-loops (OOM, then panics).
	ScenarioCascade Scenario = iota
	// ScenarioBadDeploy: an api release with a bug returns 500s until it is rolled back.
	ScenarioBadDeploy
	// ScenarioMemoryLeak: the worker's heap grows until it is OOM-killed once.
	ScenarioMemoryLeak
	// ScenarioCacheStorm: the cache hits maxmemory; lookups fail and the db slows down.
	ScenarioCacheStorm
)

func (s Scenario) String() string {
	return [...]string{"cascade", "bad-deploy", "memory-leak", "cache-storm"}[s]
}

// ScenarioAt returns the scenario of the cycle containing t (a pure function of time, like
// PhaseAt).
func ScenarioAt(t time.Time, period time.Duration) Scenario {
	return Scenario((t.UnixNano() / int64(period)) % 4)
}

// Options configure the simulator.
type Options struct {
	Period   time.Duration // incident cycle length (default 10m)
	Backfill time.Duration // history generated on start (default 1h)
	Rate     float64       // base requests per second (default 9)
	Seed     uint64
}

func (o *Options) defaults() {
	if o.Period <= 0 {
		o.Period = 10 * time.Minute
	}
	if o.Backfill < 0 {
		o.Backfill = 0
	} else if o.Backfill == 0 {
		o.Backfill = time.Hour
	}
	if o.Rate <= 0 {
		o.Rate = 9
	}
	if o.Seed == 0 {
		o.Seed = uint64(time.Now().UnixNano())
	}
}

// PhaseAt returns the incident phase at t. The script is a pure function of time so that
// backfilled history and live data line up.
func PhaseAt(t time.Time, period time.Duration) (Phase, time.Duration) {
	off := time.Duration(t.UnixNano() % int64(period))
	start, lat, errs, _ := phaseBounds(period)
	switch {
	case off < start:
		return PhaseNormal, off
	case off < start+lat:
		return PhaseLatency, off - start
	case off < start+lat+errs:
		return PhaseErrors, off - start - lat
	default:
		return PhaseRestartLoop, off - start - lat - errs
	}
}

// phaseBounds returns when the incident starts within a cycle and how long each phase lasts.
// The incident occupies the last 170s of each cycle (scaled down for short periods).
func phaseBounds(period time.Duration) (start, lat, errs, loop time.Duration) {
	scale := float64(period) / float64(5*time.Minute)
	if scale > 1 {
		scale = 1
	}
	lat = time.Duration(60 * scale * float64(time.Second))
	errs = time.Duration(50 * scale * float64(time.Second))
	loop = time.Duration(60 * scale * float64(time.Second))
	return period - lat - errs - loop, lat, errs, loop
}

// EventRecorder receives simulated container events (deploys, crashes, OOM kills).
type EventRecorder interface {
	RecordEvent(ctx context.Context, ev storage.Event)
}

// Service names in the simulated stack.
const (
	SvcGateway = "gateway"
	SvcAPI     = "api"
	SvcWorker  = "worker"
	SvcDB      = "db"
	SvcCache   = "cache"
)

var services = []struct {
	name, image string
}{
	{SvcGateway, "nginx:1.27-alpine"},
	{SvcAPI, "tailbee-demo/api:2.4.1"},
	{SvcWorker, "tailbee-demo/worker:1.8.2"},
	{SvcDB, "postgres:16.4"},
	{SvcCache, "tailbee-demo/cache:0.9.0"},
}

// Demo runs the simulator. It is safe to Start and Stop repeatedly.
type Demo struct {
	opts  Options
	reg   *registry.Registry
	store storage.Store
	pipe  *ingest.Pipeline
	log   *slog.Logger

	events EventRecorder
	usage  UsageRecorder

	mu      sync.Mutex
	cancel  context.CancelFunc
	done    chan struct{}
	history chan struct{} // closed once the backfilled history has been submitted
	sources map[string]int64
}

func New(opts Options, reg *registry.Registry, store storage.Store, pipe *ingest.Pipeline, log *slog.Logger) *Demo {
	opts.defaults()
	if log == nil {
		log = slog.Default()
	}
	return &Demo{opts: opts, reg: reg, store: store, pipe: pipe, log: log, sources: map[string]int64{}}
}

// SetEventRecorder sets where simulated container events go; call before Start.
func (d *Demo) SetEventRecorder(r EventRecorder) { d.events = r }

// Running reports whether the simulator is active.
func (d *Demo) Running() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.cancel != nil
}

// Start registers the demo containers and begins generating logs. History is backfilled
// first (in the background) so charts have data immediately.
func (d *Demo) Start(ctx context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.cancel != nil {
		return nil
	}
	now := time.Now()
	for _, s := range services {
		c := model.Container{
			ID: "demo-" + s.name, Name: s.name, Image: s.image, Host: "demo",
			Project: "demo-shop", Service: s.name, State: model.StateRunning, Health: model.HealthHealthy, Demo: true,
			Labels: map[string]string{
				"com.docker.compose.project": "demo-shop", "com.docker.compose.service": s.name, "tailbee.demo": "true",
			},
			CreatedAt: now.Add(-26 * time.Hour), StartedAt: now.Add(-26 * time.Hour),
		}
		if s.name == SvcDB || s.name == SvcCache {
			c.Health = model.HealthHealthy
		}
		id, err := d.store.UpsertSource(ctx, &c)
		if err != nil {
			return err
		}
		c.SourceID = id
		d.sources[s.name] = id
		d.reg.Upsert(c)
	}
	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	d.cancel = cancel
	d.done = make(chan struct{})
	d.history = make(chan struct{})
	go d.run(runCtx, now, d.history)
	d.log.Info("demo: started", "backfill", d.opts.Backfill, "period", d.opts.Period)
	return nil
}

// HistoryDone is closed once the backfilled history of the current run has been handed to
// the pipeline (or the run stopped first). It is nil before Start.
func (d *Demo) HistoryDone() <-chan struct{} {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.history
}

// Stop halts generation and marks demo containers as exited.
func (d *Demo) Stop() {
	d.mu.Lock()
	cancel, done := d.cancel, d.done
	d.cancel = nil
	d.mu.Unlock()
	if cancel == nil {
		return
	}
	cancel()
	<-done
	for _, id := range d.sources {
		d.reg.Update(id, func(c *model.Container) {
			c.State = model.StateExited
			c.FinishedAt = time.Now()
		})
	}
	d.log.Info("demo: stopped")
}

func (d *Demo) run(ctx context.Context, start time.Time, history chan struct{}) {
	defer close(d.done)
	historyDone := false
	finishHistory := func() {
		if !historyDone {
			historyDone = true
			close(history)
		}
	}
	defer finishHistory()
	sim := newSim(d.opts, d.sources, rand.New(rand.NewPCG(d.opts.Seed, 42)))
	sim.onEvent = func(ev storage.Event) {
		if d.events != nil {
			d.events.RecordEvent(ctx, ev)
		}
	}
	emit := func(l ingest.RawLine) bool { return d.pipe.Submit(ctx, l) == nil }

	// History: one-second windows from start-Backfill to start, as fast as the pipeline accepts.
	if d.opts.Backfill > 0 {
		from := start.Add(-d.opts.Backfill)
		// Resume after data generated by a previous run instead of duplicating it.
		for _, id := range d.sources {
			if cp, err := d.store.Checkpoint(ctx, id); err == nil && cp.After(from) {
				from = cp.Truncate(time.Second).Add(time.Second)
			}
		}
		for t := from; t.Before(start); t = t.Add(time.Second) {
			if !sim.window(t, time.Second, emit) {
				return
			}
		}
		sim.takeRestarts() // restarts during history are not live state changes
	}
	finishHistory()

	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	last := start
	lastPhase := PhaseNormal
	usage := &usageSim{rng: rand.New(rand.NewPCG(d.opts.Seed, 7)), counters: map[string]*[4]float64{}}
	var lastUsage time.Time
	if d.usage != nil {
		d.usage.SetCapacity(model.Capacity{Host: "demo", CPUs: 4, Mem: 8 << 30})
	}
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			if !sim.window(last, now.Sub(last), emit) {
				return
			}
			last = now
			phase, _ := PhaseAt(now, d.opts.Period)
			d.updateStates(sim, ScenarioAt(now, d.opts.Period), phase, lastPhase)
			lastPhase = phase
			if d.usage != nil && now.Sub(lastUsage) >= 5*time.Second {
				dt := now.Sub(lastUsage)
				if lastUsage.IsZero() {
					dt = 5 * time.Second
				}
				lastUsage = now
				for _, s := range services {
					d.usage.Add(d.sources[s.name], usage.sample(s.name, now, d.opts.Period, dt))
				}
			}
		}
	}
}

// updateStates reflects the scripted incident in container state (health, restarts).
func (d *Demo) updateStates(sim *sim, sc Scenario, phase, last Phase) {
	if restarts, exit := sim.takeRestarts(); restarts > 0 {
		d.reg.Update(d.sources[SvcWorker], func(c *model.Container) {
			c.RestartCount += restarts
			c.StartedAt = time.Now()
			c.ExitCode = exit
		})
	}
	if phase == last {
		return
	}
	health := func(svc string, bad bool) {
		d.reg.Update(d.sources[svc], func(c *model.Container) {
			if bad {
				c.Health = model.HealthUnhealthy
			} else {
				c.Health = model.HealthHealthy
			}
		})
	}
	d.reg.Update(d.sources[SvcWorker], func(c *model.Container) {
		if sc == ScenarioCascade && phase == PhaseRestartLoop {
			c.State, c.Health = model.StateRestarting, model.HealthUnhealthy
		} else {
			c.State, c.Health = model.StateRunning, model.HealthHealthy
		}
	})
	health(SvcDB, sc == ScenarioCascade && phase == PhaseErrors)
	health(SvcAPI, (sc == ScenarioCascade || sc == ScenarioBadDeploy) && phase == PhaseErrors)
	health(SvcCache, sc == ScenarioCacheStorm && phase == PhaseErrors)
}

// diurnal returns a smooth traffic multiplier in [0.6, 1.4] over a 24h cycle plus a
// faster 20-minute wobble so short ranges don't look flat.
func diurnal(t time.Time) float64 {
	day := float64(t.Unix()%86400) / 86400
	short := float64(t.Unix()%1200) / 1200
	return 1 + 0.3*math.Sin(2*math.Pi*(day-0.3)) + 0.1*math.Sin(2*math.Pi*short)
}

func fmtDur(ms float64) string {
	return fmt.Sprintf("%.1f", ms)
}
