package kube

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/kidyoh/tailbee/internal/ingest"
	"github.com/kidyoh/tailbee/internal/model"
	"github.com/kidyoh/tailbee/internal/storage"
)

// Sink is where containers, lines and events go (the agent; same as the Docker watcher's).
type Sink interface {
	Register(ctx context.Context, c model.Container) (int64, error)
	Update(sourceID int64, fn func(*model.Container))
	Checkpoint(ctx context.Context, sourceID int64) (time.Time, error)
	Submit(ctx context.Context, l ingest.RawLine) error
	RecordEvent(ctx context.Context, ev storage.Event)
}

// Node collects one Kubernetes node.
type Node struct {
	Name    string // node name (the host shown on the hub)
	LogRoot string // /var/log/pods
	API     *API   // nil: log files only, metadata from paths
	Sink    Sink
	Log     *slog.Logger
	Poll    time.Duration

	mu      sync.Mutex
	pods    map[string]*Pod            // by UID
	sources map[string]int64           // ext ID → source ID
	last    map[string]ContainerStatus // ext ID → last status seen
	images  map[string]imageSeen       // namespace/workload/container → newest pod's image (deploys)
	pending map[string]storage.Event   // ext ID → deploy seen before the log file appeared
	logs    *Logs
}

type imageSeen struct {
	id      string
	created time.Time
}

// Run follows log files and, with API access, pod changes, until ctx ends.
func (n *Node) Run(ctx context.Context) {
	if n.Log == nil {
		n.Log = slog.Default()
	}
	n.mu.Lock()
	n.pods, n.sources, n.last, n.images = map[string]*Pod{}, map[string]int64{}, map[string]ContainerStatus{}, map[string]imageSeen{}
	n.pending = map[string]storage.Event{}
	n.mu.Unlock()
	var wg sync.WaitGroup
	if n.API != nil {
		// Know the pods before reading files, so the first registration has full metadata.
		if pods, _, err := n.API.ListPods(ctx, n.Name); err == nil {
			for i := range pods {
				n.observe(ctx, &pods[i], true)
			}
		}
		wg.Add(1)
		go func() { defer wg.Done(); n.watch(ctx) }()
	}
	n.logs = &Logs{Root: n.LogRoot, Poll: n.Poll, Start: n.start, Emit: n.Sink.Submit}
	n.logs.Run(ctx)
	wg.Wait()
}

// Readers is the number of log files being followed.
func (n *Node) Readers() int {
	if n.logs == nil {
		return 0
	}
	return len(n.logs.Running())
}

func (n *Node) watch(ctx context.Context) {
	rv := ""
	delay := time.Second
	for ctx.Err() == nil {
		if rv == "" {
			pods, v, err := n.API.ListPods(ctx, n.Name)
			if err != nil {
				n.Log.Warn("kubernetes: cannot list pods (metadata and restarts need get/list/watch on pods)", "err", err, "in", delay)
				if !sleep(ctx, delay) {
					return
				}
				delay = min(delay*2, time.Minute)
				continue
			}
			for i := range pods {
				n.observe(ctx, &pods[i], false)
			}
			rv = v
		}
		var err error
		rv, err = n.API.WatchPods(ctx, n.Name, rv, func(kind string, p Pod) {
			if kind == "DELETED" {
				n.forget(p.Metadata.UID)
				return
			}
			n.observe(ctx, &p, false)
		})
		if errors.Is(err, errGone) {
			rv = ""
		} else if err != nil && ctx.Err() == nil {
			n.Log.Debug("kubernetes: watch ended", "err", err)
			if !sleep(ctx, delay) {
				return
			}
			delay = min(delay*2, time.Minute)
			continue
		}
		delay = time.Second
	}
}

func sleep(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

func (n *Node) forget(uid string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if p := n.pods[uid]; p != nil {
		for _, c := range p.Spec.Containers {
			ext := ContainerKey{PodDir: PodDir{UID: uid}, Container: c.Name}.ExtID()
			if id, ok := n.sources[ext]; ok {
				n.Sink.Update(id, func(m *model.Container) { m.State = model.StateRemoved })
			}
		}
	}
	delete(n.pods, uid)
}

// container builds the hub's view of a container from its log directory and, when known,
// its pod.
func (n *Node) container(k ContainerKey, p *Pod) model.Container {
	c := model.Container{ID: k.ExtID(), Name: k.Name(), Host: n.Name, Project: k.Namespace, Service: k.Pod,
		Labels: map[string]string{"k8s.namespace": k.Namespace, "k8s.pod": k.Pod, "k8s.node": n.Name, "k8s.container": k.Container}}
	if p == nil {
		c.State = model.StateRunning
		return c
	}
	for key, v := range p.Metadata.Labels {
		c.Labels[key] = v
	}
	c.Service = p.Workload()
	c.Labels["k8s.workload"] = c.Service
	c.CreatedAt = p.Metadata.CreationTimestamp
	for _, sc := range p.Spec.Containers {
		if sc.Name == k.Container {
			c.Image = sc.Image
		}
	}
	st, ok := p.StatusOf(k.Container)
	if !ok {
		c.State = model.StateCreated
		return c
	}
	if st.Image != "" {
		c.Image = st.Image
	}
	c.RestartCount = st.RestartCount
	switch {
	case st.State.Running != nil:
		c.State, c.StartedAt = model.StateRunning, st.State.Running.StartedAt
		c.Health = model.HealthHealthy
		if !st.Ready {
			c.Health = model.HealthUnhealthy
		}
	case st.State.Terminated != nil:
		c.State, c.ExitCode, c.FinishedAt = model.StateExited, st.State.Terminated.ExitCode, st.State.Terminated.FinishedAt
	case st.State.Waiting != nil:
		c.State = model.StateCreated
		if st.State.Waiting.Reason == "CrashLoopBackOff" {
			c.State = model.StateRestarting
		}
	}
	return c
}

// start is called by Logs for a new container directory: register it and resume.
func (n *Node) start(ctx context.Context, k ContainerKey) (int64, time.Time, bool) {
	n.mu.Lock()
	p := n.pods[k.UID]
	n.mu.Unlock()
	id, err := n.Sink.Register(ctx, n.container(k, p))
	if err != nil {
		n.Log.Warn("kubernetes: cannot register container", "container", k.Name(), "err", err)
		return 0, time.Time{}, false
	}
	n.mu.Lock()
	n.sources[k.ExtID()] = id
	ev, deploy := n.pending[k.ExtID()]
	delete(n.pending, k.ExtID())
	n.mu.Unlock()
	if deploy {
		ev.SourceID = id
		n.Sink.RecordEvent(ctx, ev)
	}
	cp, _ := n.Sink.Checkpoint(ctx, id)
	return id, cp, true
}

// observe records a pod's state and turns status changes into events: restarts with their
// exit code, OOM kills, and deploys (a workload's container running a new image).
func (n *Node) observe(ctx context.Context, p *Pod, initial bool) {
	if p.Spec.NodeName != "" && n.Name != "" && p.Spec.NodeName != n.Name {
		return
	}
	n.mu.Lock()
	n.pods[p.Metadata.UID] = p
	n.mu.Unlock()
	for _, sc := range p.Spec.Containers {
		k := ContainerKey{PodDir: PodDir{Namespace: p.Metadata.Namespace, Pod: p.Metadata.Name, UID: p.Metadata.UID}, Container: sc.Name}
		ext := k.ExtID()
		st, _ := p.StatusOf(sc.Name)
		n.mu.Lock()
		id, registered := n.sources[ext]
		prev, seen := n.last[ext]
		n.last[ext] = st
		// During a rollout old and new pods coexist; only a newer pod than the newest seen can
		// change the workload's image, so the old ones don't flip it back.
		wkey := p.Metadata.Namespace + "/" + p.Workload() + "/" + sc.Name
		prevImage, knownImage := n.images[wkey]
		deployed := false
		if st.ImageID != "" && !p.Metadata.CreationTimestamp.Before(prevImage.created) {
			deployed = knownImage && prevImage.id != st.ImageID
			n.images[wkey] = imageSeen{st.ImageID, p.Metadata.CreationTimestamp}
		}
		n.mu.Unlock()
		if deployed && !initial {
			ev := storage.Event{TS: time.Now(), SourceID: id, Kind: storage.EventDeploy, Message: "deploy " + st.Image,
				Attrs: map[string]string{"image": st.Image, "imageId": st.ImageID, "previousId": prevImage.id, "workload": p.Workload()}}
			if registered {
				n.Sink.RecordEvent(ctx, ev)
			} else {
				n.mu.Lock()
				n.pending[ext] = ev // recorded once the container's log file is picked up
				n.mu.Unlock()
			}
		}
		if !registered {
			continue // the log file isn't there yet; start() registers it with this metadata
		}
		c := n.container(k, p)
		n.Sink.Update(id, func(m *model.Container) { *m = c; m.SourceID = id })
		if initial || !seen {
			continue // learn first, report changes only
		}
		now := time.Now()
		if st.RestartCount > prev.RestartCount {
			if t := st.LastState.Terminated; t != nil {
				at := t.FinishedAt
				if at.IsZero() {
					at = now
				}
				n.Sink.RecordEvent(ctx, storage.Event{TS: at, SourceID: id, Kind: storage.EventDie, ExitCode: t.ExitCode,
					Message: fmt.Sprintf("exited with code %d (%s), restart %d", t.ExitCode, t.Reason, st.RestartCount), Attrs: map[string]string{"reason": t.Reason}})
				if t.Reason == "OOMKilled" {
					n.Sink.RecordEvent(ctx, storage.Event{TS: at, SourceID: id, Kind: storage.EventOOM, ExitCode: 137, Message: "out of memory (OOMKilled)"})
				}
			} else {
				n.Sink.RecordEvent(ctx, storage.Event{TS: now, SourceID: id, Kind: storage.EventRestart, Message: fmt.Sprintf("restarted (%d)", st.RestartCount)})
			}
		} else if t := st.State.Terminated; t != nil && prev.State.Terminated == nil {
			n.Sink.RecordEvent(ctx, storage.Event{TS: t.FinishedAt, SourceID: id, Kind: storage.EventDie, ExitCode: t.ExitCode,
				Message: fmt.Sprintf("exited with code %d (%s)", t.ExitCode, t.Reason), Attrs: map[string]string{"reason": t.Reason}})
			if t.Reason == "OOMKilled" {
				n.Sink.RecordEvent(ctx, storage.Event{TS: t.FinishedAt, SourceID: id, Kind: storage.EventOOM, ExitCode: 137, Message: "out of memory (OOMKilled)"})
			}
		}
		if r := st.State.Running; r != nil && (prev.State.Running == nil || !r.StartedAt.Equal(prev.State.Running.StartedAt)) {
			n.Sink.RecordEvent(ctx, storage.Event{TS: r.StartedAt, SourceID: id, Kind: storage.EventStart, Message: "started", Attrs: map[string]string{"image": st.Image}})
		}
	}
}
