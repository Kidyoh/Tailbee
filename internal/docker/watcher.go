// Package docker discovers containers through the Docker Engine API and follows their logs.
package docker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/events"
	"github.com/moby/moby/client"

	"github.com/kidyoh/tailbee/internal/ingest"
	"github.com/kidyoh/tailbee/internal/metrics"
	"github.com/kidyoh/tailbee/internal/model"
	"github.com/kidyoh/tailbee/internal/registry"
	"github.com/kidyoh/tailbee/internal/storage"
)

// Options configure the watcher.
type Options struct {
	Host string // DOCKER_HOST style endpoint; empty uses the environment / default socket
	// Backfill is how many lines to read from a container's existing log the first time it is seen.
	Backfill int
	// IgnoreLabel excludes containers carrying this label (set to "false" to keep them).
	IgnoreLabel string
	// SelfID, when set, is the ID prefix of the container Tailbee itself runs in; its logs are
	// skipped to avoid a feedback loop. Docker sets the hostname to the short container ID.
	SelfID string
	// StatsEvery is how often each running container's resource usage is sampled; zero
	// turns sampling off. (A sink that implements StatsSink receives the samples.)
	StatsEvery time.Duration
}

// Sink is where a watcher sends what it finds: the hub's own pipeline (LocalSink), or an
// agent's connection to a remote hub.
type Sink interface {
	// Register records a container (new or changed) and returns its source ID.
	Register(ctx context.Context, c model.Container) (int64, error)
	// Update applies a state change (health, removal) to a registered container.
	Update(sourceID int64, fn func(*model.Container))
	// Checkpoint is the timestamp of the newest line already stored for a source.
	Checkpoint(ctx context.Context, sourceID int64) (time.Time, error)
	// Submit queues one raw line; it blocks when the receiver is behind (backpressure).
	Submit(ctx context.Context, l ingest.RawLine) error
	RecordEvent(ctx context.Context, ev storage.Event)
}

// StatsSink is implemented by sinks that want resource samples (docker stats) and the
// host's capacity.
type StatsSink interface {
	Stats(sourceID int64, s model.Stats)
	Capacity(c model.Capacity)
}

// StatsRecorder keeps samples (the hub's stats.Store).
type StatsRecorder interface {
	Add(sourceID int64, s model.Stats)
	SetCapacity(c model.Capacity)
}

// EventRecorder receives container lifecycle events.
type EventRecorder interface {
	RecordEvent(ctx context.Context, ev storage.Event)
}

// LocalSink feeds the hub's registry, store and pipeline directly.
type LocalSink struct {
	Registry *registry.Registry
	Store    storage.Store
	Pipe     *ingest.Pipeline
	Events   EventRecorder // may be nil
	Usage    StatsRecorder // may be nil
}

func (s *LocalSink) Stats(sourceID int64, st model.Stats) {
	if s.Usage != nil {
		s.Usage.Add(sourceID, st)
	}
}

func (s *LocalSink) Capacity(c model.Capacity) {
	if s.Usage != nil {
		s.Usage.SetCapacity(c)
	}
}

func (s *LocalSink) Register(ctx context.Context, c model.Container) (int64, error) {
	id, err := s.Store.UpsertSource(ctx, &c)
	if err != nil {
		return 0, err
	}
	c.SourceID = id
	s.Registry.Upsert(c)
	return id, nil
}

func (s *LocalSink) Update(sourceID int64, fn func(*model.Container)) {
	s.Registry.Update(sourceID, fn)
}

func (s *LocalSink) Checkpoint(ctx context.Context, sourceID int64) (time.Time, error) {
	return s.Store.Checkpoint(ctx, sourceID)
}

func (s *LocalSink) Submit(ctx context.Context, l ingest.RawLine) error { return s.Pipe.Submit(ctx, l) }

func (s *LocalSink) RecordEvent(ctx context.Context, ev storage.Event) {
	if s.Events != nil {
		s.Events.RecordEvent(ctx, ev)
	}
}

// Watcher keeps a sink in sync with the Docker daemon and runs one log reader per running
// container.
type Watcher struct {
	opts Options
	cli  *client.Client
	sink Sink
	log  *slog.Logger

	hostName string
	engineID string

	mu        sync.Mutex
	connected bool
	lastErr   string
	readers   map[string]context.CancelFunc // docker ID -> cancel
	sources   map[string]int64              // docker ID -> source ID
	images    map[string]image              // service key -> image it last ran, for deploy detection
}

type image struct{ name, id string }

// New connects to the Docker daemon. It does not start watching.
func New(opts Options, sink Sink, log *slog.Logger) (*Watcher, error) {
	clientOpts := []client.Opt{client.FromEnv}
	if opts.Host != "" {
		clientOpts = append(clientOpts, client.WithHost(opts.Host))
	}
	cli, err := client.New(clientOpts...)
	if err != nil {
		return nil, err
	}
	if opts.Backfill < 0 {
		opts.Backfill = 0
	}
	return &Watcher{
		opts: opts, cli: cli, sink: sink, log: log,
		readers: map[string]context.CancelFunc{}, sources: map[string]int64{}, images: map[string]image{},
	}, nil
}

// Ping checks connectivity and returns the daemon's host name.
func (w *Watcher) Ping(ctx context.Context) (string, error) {
	if _, err := w.cli.Ping(ctx, client.PingOptions{}); err != nil {
		return "", err
	}
	info, err := w.cli.Info(ctx, client.InfoOptions{})
	if err != nil {
		return "", err
	}
	w.mu.Lock()
	w.engineID = info.Info.ID
	w.mu.Unlock()
	if ss, ok := w.sink.(StatsSink); ok && w.opts.StatsEvery > 0 {
		ss.Capacity(model.Capacity{Host: info.Info.Name, CPUs: info.Info.NCPU, Mem: uint64(info.Info.MemTotal)})
	}
	return info.Info.Name, nil
}

// Identity returns the daemon's host name and engine ID (stable per Docker installation),
// once connected.
func (w *Watcher) Identity() (host, engineID string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.hostName, w.engineID
}

// Status describes the daemon connection.
type Status struct {
	Connected bool   `json:"connected"`
	Host      string `json:"host,omitempty"`
	Error     string `json:"error,omitempty"`
	Readers   int    `json:"readers"`
}

// Status returns the current connection state.
func (w *Watcher) Status() Status {
	w.mu.Lock()
	defer w.mu.Unlock()
	return Status{Connected: w.connected, Host: w.hostName, Error: w.lastErr, Readers: len(w.readers)}
}

func (w *Watcher) setStatus(connected bool, err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.connected = connected
	w.lastErr = ""
	if err != nil {
		w.lastErr = err.Error()
	}
}

// Run syncs containers and follows events until ctx is cancelled, reconnecting on errors.
func (w *Watcher) Run(ctx context.Context) {
	backoff := time.Second
	for ctx.Err() == nil {
		err := w.runOnce(ctx)
		if ctx.Err() != nil {
			break
		}
		w.setStatus(false, err)
		w.log.Warn("docker: connection lost, retrying", "err", err, "in", backoff)
		select {
		case <-time.After(backoff):
		case <-ctx.Done():
		}
		backoff = min(backoff*2, 30*time.Second)
	}
	w.mu.Lock()
	for _, cancel := range w.readers {
		cancel()
	}
	w.mu.Unlock()
}

func (w *Watcher) runOnce(ctx context.Context) error {
	host, err := w.Ping(ctx)
	if err != nil {
		return err
	}
	w.mu.Lock()
	w.hostName = host
	w.mu.Unlock()
	w.setStatus(true, nil)

	// Subscribe before listing so nothing that happens in between is missed.
	evCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	ev := w.cli.Events(evCtx, client.EventsListOptions{Filters: make(client.Filters).Add("type", string(events.ContainerEventType))})

	list, err := w.cli.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		return err
	}
	for _, s := range list.Items {
		if w.ignored(s.Labels) || w.isSelf(s.ID) {
			continue
		}
		if c, img, ok := w.sync(ctx, s.ID); ok {
			w.noteImage(ctx, c, img, time.Time{})
		}
	}
	w.log.Info("docker: watching", "host", host, "containers", len(list.Items))

	for {
		select {
		case m := <-ev.Messages:
			w.handleEvent(ctx, m)
		case err := <-ev.Err:
			if err == nil {
				err = errors.New("event stream closed")
			}
			return err
		case <-ctx.Done():
			return nil
		}
	}
}

func (w *Watcher) ignored(labels map[string]string) bool {
	if w.opts.IgnoreLabel == "" {
		return false
	}
	v, ok := labels[w.opts.IgnoreLabel]
	return ok && v != "false"
}

func (w *Watcher) isSelf(id string) bool {
	return len(w.opts.SelfID) >= 12 && strings.HasPrefix(id, w.opts.SelfID)
}

func (w *Watcher) handleEvent(ctx context.Context, m events.Message) {
	id := m.Actor.ID
	action := string(m.Action)
	if w.ignored(m.Actor.Attributes) || w.isSelf(id) {
		return
	}
	ts := time.Unix(0, m.TimeNano)
	if m.TimeNano == 0 {
		ts = time.Unix(m.Time, 0)
	}
	switch {
	case strings.HasPrefix(action, "health_status"):
		status := strings.TrimSpace(strings.TrimPrefix(action, "health_status:"))
		w.updateState(id, func(c *model.Container) { c.Health = model.Health(status) })
		w.record(ctx, id, ts, storage.EventHealth, "health: "+status, 0, map[string]string{"status": status})
	case m.Action == events.ActionDestroy:
		w.updateState(id, func(c *model.Container) { c.State = model.StateRemoved })
		w.stopReader(id)
		w.record(ctx, id, ts, storage.EventDestroy, "container removed", 0, nil)
	case m.Action == events.ActionStart, m.Action == events.ActionDie, m.Action == events.ActionStop,
		m.Action == events.ActionRestart, m.Action == events.ActionRename, m.Action == events.ActionPause,
		m.Action == events.ActionUnPause, m.Action == events.ActionCreate, m.Action == events.ActionOOM:
		c, img, synced := w.sync(ctx, id)
		exit, _ := strconv.Atoi(m.Actor.Attributes["exitCode"])
		switch m.Action {
		case events.ActionStart:
			w.record(ctx, id, ts, storage.EventStart, "started", 0, map[string]string{"image": m.Actor.Attributes["image"]})
			if synced {
				w.noteImage(ctx, c, img, ts)
			}
		case events.ActionDie:
			w.record(ctx, id, ts, storage.EventDie, fmt.Sprintf("exited with code %d", exit), exit, nil)
		case events.ActionStop:
			w.record(ctx, id, ts, storage.EventStop, "stopped", 0, nil)
		case events.ActionRestart:
			w.record(ctx, id, ts, storage.EventRestart, "restarted", 0, nil)
		case events.ActionOOM:
			w.record(ctx, id, ts, storage.EventOOM, "out of memory", 137, nil)
		case events.ActionCreate:
			w.record(ctx, id, ts, storage.EventCreate, "created from "+m.Actor.Attributes["image"], 0, map[string]string{"image": m.Actor.Attributes["image"]})
		}
	}
}

func (w *Watcher) record(ctx context.Context, dockerID string, ts time.Time, kind, msg string, exit int, attrs map[string]string) {
	w.mu.Lock()
	src, ok := w.sources[dockerID]
	w.mu.Unlock()
	if !ok {
		return
	}
	w.sink.RecordEvent(ctx, storage.Event{TS: ts, SourceID: src, Kind: kind, Message: msg, ExitCode: exit, Attrs: attrs})
}

func (w *Watcher) updateState(dockerID string, fn func(*model.Container)) {
	w.mu.Lock()
	src, ok := w.sources[dockerID]
	w.mu.Unlock()
	if ok {
		w.sink.Update(src, fn)
	}
}

// serviceKey identifies "the same service" across container re-creations: the Compose
// project and service, else the container name.
func serviceKey(c model.Container) string {
	if c.Service != "" {
		return c.Project + "/" + c.Service
	}
	return "name:" + c.Name
}

// noteImage remembers which image a service runs and records a deploy event when a started
// container runs a different image than the service did before (a new tag, or the same tag
// pulled again with new contents). at is zero during the initial sync, which only learns.
func (w *Watcher) noteImage(ctx context.Context, c model.Container, img image, at time.Time) {
	key := serviceKey(c)
	w.mu.Lock()
	prev, seen := w.images[key]
	w.images[key] = img
	w.mu.Unlock()
	if at.IsZero() || !seen || prev.id == "" || prev.id == img.id {
		return
	}
	from := prev.name
	if from == img.name {
		from = img.name + " (" + shortImageID(prev.id) + ")"
	}
	w.record(ctx, c.ID, at, storage.EventDeploy, fmt.Sprintf("deploy %s (was %s)", img.name, from), 0,
		map[string]string{"image": img.name, "imageId": img.id, "previous": prev.name, "previousId": prev.id})
}

func shortImageID(id string) string {
	id = strings.TrimPrefix(id, "sha256:")
	if len(id) > 12 {
		return id[:12]
	}
	return id
}

// sync inspects a container, registers it and starts or stops its reader as needed.
func (w *Watcher) sync(ctx context.Context, dockerID string) (model.Container, image, bool) {
	res, err := w.cli.ContainerInspect(ctx, dockerID, client.ContainerInspectOptions{})
	if err != nil {
		w.log.Debug("docker: inspect failed", "id", short(dockerID), "err", err)
		return model.Container{}, image{}, false
	}
	w.mu.Lock()
	host := w.hostName
	w.mu.Unlock()
	c := toContainer(res.Container, host)
	src, err := w.sink.Register(ctx, c)
	if err != nil {
		w.log.Error("docker: register container", "name", c.Name, "err", err)
		return model.Container{}, image{}, false
	}
	c.SourceID = src
	w.mu.Lock()
	w.sources[dockerID] = src
	w.mu.Unlock()

	if c.State == model.StateRunning || c.State == model.StateRestarting {
		w.startReader(ctx, c)
	}
	return c, image{name: c.Image, id: res.Container.Image}, true
}

func (w *Watcher) startReader(ctx context.Context, c model.Container) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if _, running := w.readers[c.ID]; running {
		return
	}
	rctx, cancel := context.WithCancel(ctx)
	w.readers[c.ID] = cancel
	metrics.DockerReaders.Set(float64(len(w.readers)))
	go func() {
		defer func() {
			w.mu.Lock()
			delete(w.readers, c.ID)
			metrics.DockerReaders.Set(float64(len(w.readers)))
			w.mu.Unlock()
			cancel()
		}()
		if ss, ok := w.sink.(StatsSink); ok && w.opts.StatsEvery > 0 {
			go w.sample(rctx, c, ss)
		}
		w.follow(rctx, c)
	}()
}

func (w *Watcher) stopReader(dockerID string) {
	w.mu.Lock()
	cancel := w.readers[dockerID]
	w.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// follow streams a container's logs into the pipeline, resuming after the stored checkpoint.
func (w *Watcher) follow(ctx context.Context, c model.Container) {
	since, err := w.sink.Checkpoint(ctx, c.SourceID)
	if err != nil {
		w.log.Warn("docker: read checkpoint", "name", c.Name, "err", err)
	}
	opts := client.ContainerLogsOptions{ShowStdout: true, ShowStderr: true, Follow: true, Timestamps: true}
	if since.IsZero() {
		opts.Tail = strconv.Itoa(w.opts.Backfill)
	} else {
		opts.Since = fmt.Sprintf("%d.%09d", since.Unix(), since.Nanosecond())
	}
	rc, err := w.cli.ContainerLogs(ctx, c.ID, opts)
	if err != nil {
		if ctx.Err() == nil {
			w.log.Warn("docker: cannot read logs", "name", c.Name, "err", err)
		}
		return
	}
	defer rc.Close()
	w.log.Debug("docker: following", "name", c.Name, "since", since)

	emit := func(stream model.Stream, line []byte) error {
		ts, msg, ok := SplitTimestamp(line)
		if !ok {
			ts = time.Now()
		}
		if !since.IsZero() && !ts.After(since) {
			return nil // already stored before a restart
		}
		return w.sink.Submit(ctx, ingest.RawLine{SourceID: c.SourceID, TS: ts, Stream: stream, Line: string(msg)})
	}
	paced := &PacedReader{R: rc, Interval: 25 * time.Millisecond}
	if c.Tty {
		err = ReadRaw(paced, emit)
	} else {
		err = ReadMultiplexed(paced, emit)
	}
	if err != nil && ctx.Err() == nil {
		w.log.Debug("docker: log stream ended", "name", c.Name, "err", err)
	}
}

func toContainer(in container.InspectResponse, host string) model.Container {
	c := model.Container{
		ID:   in.ID,
		Name: strings.TrimPrefix(in.Name, "/"),
		Host: host,
	}
	if in.Config != nil {
		c.Image = in.Config.Image
		c.Labels = in.Config.Labels
		c.Tty = in.Config.Tty
		c.Project = c.Labels["com.docker.compose.project"]
		c.Service = c.Labels["com.docker.compose.service"]
	}
	if t, err := time.Parse(time.RFC3339Nano, in.Created); err == nil {
		c.CreatedAt = t
	}
	c.RestartCount = in.RestartCount
	if s := in.State; s != nil {
		c.State = model.ContainerState(s.Status)
		c.ExitCode = s.ExitCode
		if t, err := time.Parse(time.RFC3339Nano, s.StartedAt); err == nil && t.Year() > 1 {
			c.StartedAt = t
		}
		if t, err := time.Parse(time.RFC3339Nano, s.FinishedAt); err == nil && t.Year() > 1 {
			c.FinishedAt = t
		}
		if s.OOMKilled {
			c.ExitCode = 137
		}
		if s.Health != nil {
			c.Health = model.Health(s.Health.Status)
			if c.Health == "none" {
				c.Health = model.HealthNone
			}
		}
	}
	return c
}

func short(id string) string {
	if len(id) > 12 {
		return id[:12]
	}
	return id
}
