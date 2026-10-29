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
}

// Watcher keeps the registry in sync with the Docker daemon and runs one log reader per
// running container.
type Watcher struct {
	opts  Options
	cli   *client.Client
	reg   *registry.Registry
	store storage.Store
	pipe  *ingest.Pipeline
	log   *slog.Logger

	hostName string
	events   EventRecorder

	mu        sync.Mutex
	connected bool
	lastErr   string
	readers   map[string]context.CancelFunc // docker ID -> cancel
	sources   map[string]int64              // docker ID -> source ID
}

// New connects to the Docker daemon. It does not start watching.
func New(opts Options, reg *registry.Registry, store storage.Store, pipe *ingest.Pipeline, log *slog.Logger) (*Watcher, error) {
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
		opts: opts, cli: cli, reg: reg, store: store, pipe: pipe, log: log,
		readers: map[string]context.CancelFunc{}, sources: map[string]int64{},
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
	return info.Info.Name, nil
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
		w.sync(ctx, s.ID)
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
		w.sync(ctx, id)
		exit, _ := strconv.Atoi(m.Actor.Attributes["exitCode"])
		switch m.Action {
		case events.ActionStart:
			w.record(ctx, id, ts, storage.EventStart, "started", 0, map[string]string{"image": m.Actor.Attributes["image"]})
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

// EventRecorder receives container lifecycle events.
type EventRecorder interface {
	RecordEvent(ctx context.Context, ev storage.Event)
}

// SetEventRecorder sets where container events go; call before Run.
func (w *Watcher) SetEventRecorder(r EventRecorder) { w.events = r }

func (w *Watcher) record(ctx context.Context, dockerID string, ts time.Time, kind, msg string, exit int, attrs map[string]string) {
	if w.events == nil {
		return
	}
	w.mu.Lock()
	src, ok := w.sources[dockerID]
	w.mu.Unlock()
	if !ok {
		return
	}
	w.events.RecordEvent(ctx, storage.Event{TS: ts, SourceID: src, Kind: kind, Message: msg, ExitCode: exit, Attrs: attrs})
}

func (w *Watcher) updateState(dockerID string, fn func(*model.Container)) {
	w.mu.Lock()
	src, ok := w.sources[dockerID]
	w.mu.Unlock()
	if ok {
		w.reg.Update(src, fn)
	}
}

// sync inspects a container, registers it and starts or stops its reader as needed.
func (w *Watcher) sync(ctx context.Context, dockerID string) {
	res, err := w.cli.ContainerInspect(ctx, dockerID, client.ContainerInspectOptions{})
	if err != nil {
		w.log.Debug("docker: inspect failed", "id", short(dockerID), "err", err)
		return
	}
	w.mu.Lock()
	host := w.hostName
	w.mu.Unlock()
	c := toContainer(res.Container, host)
	src, err := w.store.UpsertSource(ctx, &c)
	if err != nil {
		w.log.Error("docker: register container", "name", c.Name, "err", err)
		return
	}
	c.SourceID = src
	w.mu.Lock()
	w.sources[dockerID] = src
	w.mu.Unlock()
	w.reg.Upsert(c)

	if c.State == model.StateRunning || c.State == model.StateRestarting {
		w.startReader(ctx, c)
	}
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
	since, err := w.store.Checkpoint(ctx, c.SourceID)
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
		return w.pipe.Submit(ctx, ingest.RawLine{SourceID: c.SourceID, TS: ts, Stream: stream, Line: string(msg)})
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
