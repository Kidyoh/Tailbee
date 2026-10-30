package vercel

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/kidyoh/tailbee/internal/ingest"
	"github.com/kidyoh/tailbee/internal/model"
	"github.com/kidyoh/tailbee/internal/storage"
)

// Sink is where projects, lines and events go (the hub's pipeline; same as the Docker
// watcher's).
type Sink interface {
	Register(ctx context.Context, c model.Container) (int64, error)
	Update(sourceID int64, fn func(*model.Container))
	Checkpoint(ctx context.Context, sourceID int64) (time.Time, error)
	Submit(ctx context.Context, l ingest.RawLine) error
	RecordEvent(ctx context.Context, ev storage.Event)
}

// Host is the host name Vercel projects appear under.
const Host = "vercel"

// Collector follows the production deployment of each selected project: every line its
// functions, middleware and requests log, and a deploy event when a new one goes live.
type Collector struct {
	Client   *Client
	Sink     Sink
	Projects []string      // names or IDs; empty: all
	Poll     time.Duration // how often to look for new projects and deployments (default 30 s)
	Log      *slog.Logger

	mu      sync.Mutex
	follows map[string]*follow // project ID → its live deployment
	missing map[string]bool    // configured names already reported as not found
}

type follow struct {
	project  Project
	dep      Deployment
	sourceID int64
	cancel   context.CancelFunc
	done     chan struct{}
}

// Run follows until ctx ends.
func (c *Collector) Run(ctx context.Context) {
	if c.Log == nil {
		c.Log = slog.Default()
	}
	if c.Poll <= 0 {
		c.Poll = 30 * time.Second
	}
	c.mu.Lock()
	c.follows, c.missing = map[string]*follow{}, map[string]bool{}
	c.mu.Unlock()
	if u, err := c.Client.Me(ctx); err != nil {
		c.Log.Error("vercel: the token was refused; check TAILBEE_VERCEL_TOKEN (vercel.com/account/tokens)", "err", err)
	} else {
		c.Log.Info("vercel: connected", "user", u.Username, "team", c.Client.Team)
	}
	t := time.NewTicker(c.Poll)
	defer t.Stop()
	for {
		c.sync(ctx)
		select {
		case <-ctx.Done():
			c.mu.Lock()
			fs := c.follows
			c.mu.Unlock()
			for _, f := range fs {
				f.cancel()
				<-f.done
			}
			return
		case <-t.C:
		}
	}
}

func (c *Collector) wanted(p Project) bool {
	if len(c.Projects) == 0 {
		return true
	}
	for _, w := range c.Projects {
		if strings.EqualFold(w, p.Name) || w == p.ID {
			return true
		}
	}
	return false
}

func (c *Collector) sync(ctx context.Context) {
	projects, err := c.Client.Projects(ctx)
	if err != nil {
		if ctx.Err() == nil {
			c.Log.Warn("vercel: cannot list projects", "err", err)
		}
		return
	}
	seen := map[string]bool{}
	for _, p := range projects {
		if !c.wanted(p) {
			continue
		}
		seen[p.ID] = true
		seen[strings.ToLower(p.Name)] = true
		dep, ok, err := c.Client.Production(ctx, p.ID)
		if err != nil {
			if ctx.Err() == nil {
				c.Log.Warn("vercel: cannot read deployments", "project", p.Name, "err", err)
			}
			continue
		}
		if !ok {
			continue // nothing in production yet
		}
		c.mu.Lock()
		f := c.follows[p.ID]
		c.mu.Unlock()
		switch {
		case f == nil:
			c.start(ctx, p, dep, 0)
		case f.dep.UID != dep.UID:
			f.cancel()
			<-f.done
			c.Sink.RecordEvent(ctx, storage.Event{TS: dep.CreatedAt(), SourceID: f.sourceID, Kind: storage.EventDeploy,
				Message: "deploy " + describe(dep), Attrs: map[string]string{"image": dep.URL, "deployment": dep.UID, "previous": f.dep.UID, "commit": dep.Meta["githubCommitSha"]}})
			c.start(ctx, p, dep, f.sourceID)
		}
	}
	for _, w := range c.Projects {
		if !seen[w] && !seen[strings.ToLower(w)] && !c.missing[w] {
			c.missing[w] = true
			c.Log.Warn("vercel: project not found with this token (check the name, and TAILBEE_VERCEL_TEAM for team projects)", "project", w)
		}
	}
	// Projects deleted on Vercel, or no longer selected.
	c.mu.Lock()
	for id, f := range c.follows {
		if !seen[id] {
			f.cancel()
			delete(c.follows, id)
			c.Sink.Update(f.sourceID, func(m *model.Container) { m.State = model.StateRemoved })
		}
	}
	c.mu.Unlock()
}

func describe(d Deployment) string {
	s := d.URL
	if sha := d.Meta["githubCommitSha"]; len(sha) >= 7 {
		s += " (" + sha[:7]
		if msg := firstLine(d.Meta["githubCommitMessage"]); msg != "" {
			s += " " + msg
		}
		s += ")"
	}
	return s
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(s, "\n")
	if len(s) > 80 {
		s = s[:80] + "…"
	}
	return strings.TrimSpace(s)
}

func (c *Collector) container(p Project, d Deployment) model.Container {
	labels := map[string]string{"vercel.project": p.Name, "vercel.project_id": p.ID, "vercel.deployment": d.UID, "vercel.url": d.URL}
	if p.Framework != "" {
		labels["vercel.framework"] = p.Framework
	}
	for k, l := range map[string]string{"githubCommitSha": "git.commit", "githubCommitRef": "git.ref", "githubCommitMessage": "git.message", "githubRepo": "git.repo"} {
		if v := d.Meta[k]; v != "" {
			if k == "githubCommitMessage" {
				v = firstLine(v)
			}
			labels[l] = v
		}
	}
	return model.Container{ID: "vercel:" + p.ID, Name: p.Name, Image: d.URL, Host: Host, Project: Host, Service: p.Name,
		State: model.StateRunning, Labels: labels, CreatedAt: d.CreatedAt(), StartedAt: d.CreatedAt()}
}

// start registers (or updates) the project's source and follows the deployment's logs.
func (c *Collector) start(ctx context.Context, p Project, d Deployment, sourceID int64) {
	m := c.container(p, d)
	if sourceID == 0 {
		id, err := c.Sink.Register(ctx, m)
		if err != nil {
			c.Log.Warn("vercel: cannot register project", "project", p.Name, "err", err)
			return
		}
		sourceID = id
	} else {
		c.Sink.Update(sourceID, func(x *model.Container) { *x = m; x.SourceID = sourceID })
	}
	since, _ := c.Sink.Checkpoint(ctx, sourceID)
	fctx, cancel := context.WithCancel(ctx)
	f := &follow{project: p, dep: d, sourceID: sourceID, cancel: cancel, done: make(chan struct{})}
	c.mu.Lock()
	c.follows[p.ID] = f
	c.mu.Unlock()
	c.Log.Info("vercel: following", "project", p.Name, "deployment", d.URL)
	go func() {
		defer close(f.done)
		c.stream(fctx, f, since)
	}()
}

// stream keeps the deployment's log stream open, reconnecting when it ends, and drops
// rows already delivered (reconnects can replay recent ones).
func (c *Collector) stream(ctx context.Context, f *follow, since time.Time) {
	seen := newRecent(20000)
	delay := time.Second
	for ctx.Err() == nil {
		rows := 0
		err := c.Client.RuntimeLogs(ctx, f.project.ID, f.dep.UID, func(r Row) {
			if r.Source == "delimiter" || (r.RowID != "" && !seen.add(r.RowID)) {
				return
			}
			ts := r.TS()
			if r.TimestampInMs == 0 {
				ts = time.Now()
			}
			if !since.IsZero() && !ts.After(since) {
				return
			}
			rows++
			for _, l := range lines(r) {
				l.SourceID, l.TS = f.sourceID, ts
				if err := c.Sink.Submit(ctx, l); err != nil {
					return
				}
			}
		})
		if ctx.Err() != nil {
			return
		}
		var ae *APIError
		switch {
		case errors.As(err, &ae) && (ae.Status == http.StatusNotFound || ae.Status == http.StatusGone):
			// The deployment is gone; the next sync follows the current one.
			c.Log.Debug("vercel: deployment no longer available", "project", f.project.Name, "deployment", f.dep.URL)
			return
		case Unauthorized(err):
			c.Log.Warn("vercel: the token cannot read runtime logs", "project", f.project.Name, "err", err)
			delay = 5 * time.Minute
		case err != nil:
			c.Log.Debug("vercel: log stream ended", "project", f.project.Name, "err", err)
		}
		if rows > 0 && delay < 5*time.Minute {
			delay = time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		if rows == 0 && delay < time.Minute {
			delay *= 2
		}
	}
}

// lines turns a row into log lines: its message (one per line, for stack traces), or, for a
// request with nothing logged, an access-log line.
func lines(r Row) []ingest.RawLine {
	level, _ := model.ParseLevel(r.Level)
	msg := strings.TrimRight(r.Message, "\n")
	if msg == "" && r.Source == "request" && r.RequestPath != "" {
		status := int(r.ResponseStatusCode)
		msg = fmt.Sprintf("%s %s %d", r.RequestMethod, r.RequestPath, status)
		switch {
		case status >= 500:
			level = model.LevelError
		case status >= 400:
			level = model.LevelWarn
		default:
			level = model.LevelInfo
		}
	}
	if msg == "" {
		return nil
	}
	if r.MessageTruncated {
		msg += " …(truncated by Vercel)"
	}
	stream := model.StreamStdout
	if level >= model.LevelWarn {
		stream = model.StreamStderr
	}
	var out []ingest.RawLine
	for _, s := range strings.Split(msg, "\n") {
		if s = strings.TrimRight(s, "\r"); strings.TrimSpace(s) != "" {
			out = append(out, ingest.RawLine{Stream: stream, Line: s, Level: level})
		}
	}
	return out
}

// recent remembers the last n row IDs.
type recent struct {
	n    int
	set  map[string]struct{}
	ring []string
	next int
}

func newRecent(n int) *recent { return &recent{n: n, set: make(map[string]struct{}, n)} }

// add reports whether id is new.
func (r *recent) add(id string) bool {
	if _, ok := r.set[id]; ok {
		return false
	}
	if len(r.ring) < r.n {
		r.ring = append(r.ring, id)
	} else {
		delete(r.set, r.ring[r.next])
		r.ring[r.next] = id
		r.next = (r.next + 1) % r.n
	}
	r.set[id] = struct{}{}
	return true
}
