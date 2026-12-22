package fleet

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/kidyoh/tailbee/internal/ingest"
	"github.com/kidyoh/tailbee/internal/kube"
	"github.com/kidyoh/tailbee/internal/model"
	"github.com/kidyoh/tailbee/internal/registry"
	"github.com/kidyoh/tailbee/internal/storage"
)

// Store is what the hub needs from storage.
type Store interface {
	EnrollAgent(ctx context.Context, a *storage.Agent) error
	AgentBySecret(ctx context.Context, hash []byte) (*storage.Agent, error)
	Agents(ctx context.Context) ([]storage.Agent, error)
	TouchAgent(ctx context.Context, id int64, at time.Time, ip, version string) error
	RevokeAgent(ctx context.Context, id int64) error
	DeleteAgent(ctx context.Context, id int64) error
	CreateJoinToken(ctx context.Context, t *storage.JoinToken) error
	UseJoinToken(ctx context.Context, hash []byte, now time.Time) (*storage.JoinToken, error)
	JoinTokens(ctx context.Context) ([]storage.JoinToken, error)
	DeleteJoinToken(ctx context.Context, id int64) error
	UpsertSource(ctx context.Context, c *model.Container) (int64, error)
	Checkpoint(ctx context.Context, sourceID int64) (time.Time, error)
}

// Submitter takes raw lines (the ingest pipeline). Submit blocks when it is behind, which
// slows the agent's push down: backpressure all the way to the agent's log readers.
type Submitter interface {
	Submit(ctx context.Context, l ingest.RawLine) error
}

// EventRecorder receives container lifecycle events (the anomaly engine).
type EventRecorder interface {
	RecordEvent(ctx context.Context, ev storage.Event)
}

// live is what the hub knows about a connected agent, beyond the stored row.
type live struct {
	agent     storage.Agent
	lastSeen  time.Time
	heartbeat Heartbeat
	session   string
	lastSeq   uint64
	sources   map[int64]bool
	resync    bool
}

// Hub accepts agents.
type Hub struct {
	store  Store
	reg    *registry.Registry
	pipe   Submitter
	events EventRecorder
	log    *slog.Logger
	now    func() time.Time

	// For the Kubernetes manifest: the address agents dial, the image, and the
	// self-signed certificate pin if any.
	PublicURL   string
	Image       string
	Fingerprint string
	// Pin is the same certificate's public-key pin for curl (the one-line install).
	Pin string
	// Dist serves agent binaries (install and updates); Updates offers agents that run a
	// different build the hub's own.
	Dist    *Dist
	Updates bool
	// Usage receives agents' resource samples (the hub's stats.Store); nil drops them.
	Usage UsageRecorder
	// Local answers the owner of the computer a local hub runs on; nil for other hubs.
	Local func(LocalRequest) (LocalResponse, error)

	mu      sync.Mutex
	agents  map[int64]*live
	secrets map[string]int64 // hash → agent ID (cache)
	owners  map[int64]int64  // source ID → agent ID
}

// UsageRecorder keeps resource samples.
type UsageRecorder interface {
	Add(sourceID int64, s model.Stats)
	SetCapacity(c model.Capacity)
}

// NewHub returns a hub; mount Handler under /api/v1/agent/.
func NewHub(store Store, reg *registry.Registry, pipe Submitter, events EventRecorder, log *slog.Logger) *Hub {
	if log == nil {
		log = slog.Default()
	}
	return &Hub{store: store, reg: reg, pipe: pipe, events: events, log: log, now: time.Now,
		agents: map[int64]*live{}, secrets: map[string]int64{}, owners: map[int64]int64{}}
}

// ---- join tokens and hosts (used by the API and the CLI) ----

// CreateJoinToken returns a new token (shown once). uses < 0 means unlimited; ttl 0 never
// expires.
func (h *Hub) CreateJoinToken(ctx context.Context, name string, uses int, ttl time.Duration) (string, *storage.JoinToken, error) {
	if uses == 0 {
		uses = -1
	}
	secret, hash := NewSecret(JoinPrefix)
	t := &storage.JoinToken{Name: strings.TrimSpace(name), Prefix: secret[:len(JoinPrefix)+6], Hash: hash, CreatedAt: h.now(), UsesLeft: uses}
	if t.Name == "" {
		t.Name = "join token"
	}
	if ttl > 0 {
		t.ExpiresAt = h.now().Add(ttl)
	}
	if err := h.store.CreateJoinToken(ctx, t); err != nil {
		return "", nil, err
	}
	return secret, t, nil
}

// JoinTokens lists join tokens (without secrets).
func (h *Hub) JoinTokens(ctx context.Context) ([]storage.JoinToken, error) {
	return h.store.JoinTokens(ctx)
}

// DeleteJoinToken stops a token from enrolling more hosts.
func (h *Hub) DeleteJoinToken(ctx context.Context, id int64) error {
	return h.store.DeleteJoinToken(ctx, id)
}

// Host is an agent as shown to users.
type Host struct {
	storage.Agent
	Status     string    `json:"status" enum:"online,offline,revoked"`
	Containers int       `json:"containers"`
	Readers    int       `json:"readers"`
	Queue      int       `json:"queue"`
	LagSeconds float64   `json:"lagSeconds"`
	Runtime    string    `json:"runtime"`
	Error      string    `json:"error,omitempty"`
	LastSeen   time.Time `json:"lastSeen"`
}

// Hosts lists every enrolled agent with its live status.
func (h *Hub) Hosts(ctx context.Context) ([]Host, error) {
	agents, err := h.store.Agents(ctx)
	if err != nil {
		return nil, err
	}
	now := h.now()
	h.mu.Lock()
	defer h.mu.Unlock()
	counts := map[int64]int{}
	for _, a := range h.owners {
		counts[a]++
	}
	out := make([]Host, 0, len(agents))
	for _, a := range agents {
		host := Host{Agent: a, LastSeen: a.LastSeen, Containers: counts[a.ID]}
		if l := h.agents[a.ID]; l != nil {
			host.LastSeen = l.lastSeen
			host.Readers, host.Queue, host.LagSeconds = l.heartbeat.Readers, l.heartbeat.Queue, l.heartbeat.LagSeconds
			host.Runtime, host.Error = l.heartbeat.Runtime, l.heartbeat.Error
			if l.heartbeat.Containers > host.Containers {
				host.Containers = l.heartbeat.Containers
			}
		}
		switch {
		case a.Revoked:
			host.Status = "revoked"
		case host.Kind == KindLocal, now.Sub(host.LastSeen) < OfflineAfter: // local: this very computer
			host.Status = "online"
		default:
			host.Status = "offline"
		}
		out = append(out, host)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Revoke stops an agent at once: its secret no longer works and its sources stop accepting
// lines. With forget, the host is deleted and may enroll again.
func (h *Hub) Revoke(ctx context.Context, id int64, forget bool) error {
	var err error
	if forget {
		err = h.store.DeleteAgent(ctx, id)
	} else {
		err = h.store.RevokeAgent(ctx, id)
	}
	if err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.agents, id)
	for k, v := range h.secrets {
		if v == id {
			delete(h.secrets, k)
		}
	}
	for src, a := range h.owners {
		if a == id {
			delete(h.owners, src)
		}
	}
	return nil
}

// Owner returns the agent that reports a source (false for the hub's own containers).
func (h *Hub) Owner(sourceID int64) (agentID int64, ok bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	agentID, ok = h.owners[sourceID]
	return
}

// ---- HTTP ----

// Handler serves the agent protocol. Mount it at /api/v1/agent/.
func (h *Hub) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+basePath+"enroll", h.enroll)
	mux.HandleFunc("POST "+basePath+"sources", h.authed(h.sources))
	mux.HandleFunc("POST "+basePath+"push", h.authed(h.push))
	mux.HandleFunc("POST "+basePath+"heartbeat", h.authed(h.heartbeatHandler))
	mux.HandleFunc("POST "+basePath+"stats", h.authed(h.statsHandler))
	mux.HandleFunc("GET "+basePath+"kubernetes.yaml", h.kubernetesManifest)
	mux.HandleFunc("GET "+basePath+"install.sh", h.Join)
	mux.HandleFunc("GET "+basePath+"download", h.download)
	mux.HandleFunc("POST "+basePath+"local", h.authed(h.localHandler))
	return mux
}

type httpError struct {
	status int
	msg    string
}

func (e *httpError) Error() string { return e.msg }

func fail(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"title": http.StatusText(status), "status": status, "detail": msg})
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// maxBody bounds a request (after decompression).
const maxBody = 32 << 20

func decode(r *http.Request, v any) error {
	var body io.Reader = r.Body
	if strings.EqualFold(r.Header.Get("Content-Encoding"), "gzip") {
		zr, err := gzip.NewReader(r.Body)
		if err != nil {
			return &httpError{http.StatusBadRequest, "bad gzip body"}
		}
		defer zr.Close()
		body = zr
	}
	if err := json.NewDecoder(io.LimitReader(body, maxBody)).Decode(v); err != nil {
		return &httpError{http.StatusBadRequest, "bad JSON body: " + err.Error()}
	}
	return nil
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// kubernetesManifest serves a DaemonSet for kubectl apply, with the join token in it. The
// token must exist and not be used up or expired (it is not consumed here).
func (h *Hub) kubernetesManifest(w http.ResponseWriter, r *http.Request) {
	tok := r.URL.Query().Get("token")
	if !h.joinTokenValid(r.Context(), tok) {
		fail(w, http.StatusNotFound, "unknown, used-up or expired join token: create one under Hosts → Add a host (choose \"many\" for a cluster)")
		return
	}
	hub := h.hubURL(r)
	w.Header().Set("Content-Type", "application/yaml")
	_, _ = io.WriteString(w, kube.AgentManifest(kube.ManifestOptions{Hub: hub, Token: tok, Fingerprint: h.Fingerprint,
		Insecure: strings.HasPrefix(hub, "http://"), Image: h.Image, Cluster: r.URL.Query().Get("cluster")}))
}

func (h *Hub) enroll(w http.ResponseWriter, r *http.Request) {
	var req EnrollRequest
	if err := decode(r, &req); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Protocol != ProtocolVersion {
		fail(w, http.StatusUpgradeRequired, fmt.Sprintf("this hub speaks agent protocol %d, the agent %d: run the same Tailbee version on both", ProtocolVersion, req.Protocol))
		return
	}
	req.Name, req.MachineID = strings.TrimSpace(req.Name), strings.TrimSpace(req.MachineID)
	if req.Name == "" || req.MachineID == "" || (req.Kind != KindDocker && req.Kind != KindKubernetes) {
		fail(w, http.StatusBadRequest, "name, machineId and kind (docker or kubernetes) are required")
		return
	}
	ctx := r.Context()
	tok, err := h.store.UseJoinToken(ctx, HashSecret(req.Token), h.now())
	if errors.Is(err, storage.ErrNotFound) {
		fail(w, http.StatusUnauthorized, "the join token is unknown, expired or used up; create a new one under Hosts → Add a host")
		return
	}
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	secret, hash := NewSecret(AgentPrefix)
	a := &storage.Agent{Name: req.Name, MachineID: req.MachineID, Kind: req.Kind, Version: req.Version, OS: req.OS,
		SecretHash: hash, TokenID: tok.ID, CreatedAt: h.now(), LastSeen: h.now(), LastIP: clientIP(r)}
	if err := h.store.EnrollAgent(ctx, a); err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	if a.Revoked {
		fail(w, http.StatusForbidden, "this host was revoked; remove it under Hosts before it can join again")
		return
	}
	h.mu.Lock()
	for k, v := range h.secrets { // a re-enrolled host gets a new secret; forget the old one
		if v == a.ID {
			delete(h.secrets, k)
		}
	}
	h.agents[a.ID] = &live{agent: *a, lastSeen: h.now(), sources: map[int64]bool{}}
	h.mu.Unlock()
	h.log.Info("fleet: host enrolled", "host", a.Name, "kind", a.Kind, "agent", a.ID, "token", tok.Name)
	reply(w, EnrollResponse{AgentID: a.ID, Name: a.Name, Secret: secret})
}

// authed resolves the agent from its secret.
func (h *Hub) authed(next func(http.ResponseWriter, *http.Request, *live)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		secret, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || !strings.HasPrefix(secret, AgentPrefix) {
			fail(w, http.StatusUnauthorized, "agent credentials required")
			return
		}
		hash := HashSecret(secret)
		key := string(hash)
		h.mu.Lock()
		id, cached := h.secrets[key]
		l := h.agents[id]
		h.mu.Unlock()
		if !cached || l == nil {
			a, err := h.store.AgentBySecret(r.Context(), hash)
			if errors.Is(err, storage.ErrNotFound) {
				fail(w, http.StatusUnauthorized, "unknown agent credentials; the agent will enroll again")
				return
			}
			if err != nil {
				fail(w, http.StatusInternalServerError, err.Error())
				return
			}
			if a.Revoked {
				fail(w, http.StatusForbidden, "this host was revoked")
				return
			}
			h.mu.Lock()
			h.secrets[key] = a.ID
			if l = h.agents[a.ID]; l == nil {
				// The hub restarted: the agent must register its containers again.
				l = &live{agent: *a, sources: map[int64]bool{}, resync: true}
				h.agents[a.ID] = l
			}
			h.mu.Unlock()
		}
		now := h.now()
		h.mu.Lock()
		touch := now.Sub(l.lastSeen) > 10*time.Second
		l.lastSeen = now
		h.mu.Unlock()
		if touch {
			_ = h.store.TouchAgent(r.Context(), l.agent.ID, now, clientIP(r), "")
		}
		next(w, r, l)
	}
}

// own fills in what the hub decides about a remote container: its host name.
func own(c *model.Container, l *live) {
	c.Host = l.agent.Name
	c.Demo = false
	c.SourceID = 0
}

func (h *Hub) sources(w http.ResponseWriter, r *http.Request, l *live) {
	var req SourcesRequest
	if err := decode(r, &req); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx := r.Context()
	resp := SourcesResponse{Sources: make([]SourceAck, 0, len(req.Containers))}
	for _, c := range req.Containers {
		if c.ID == "" {
			fail(w, http.StatusBadRequest, "container without id")
			return
		}
		own(&c, l)
		id, err := h.store.UpsertSource(ctx, &c)
		if err != nil {
			fail(w, http.StatusInternalServerError, err.Error())
			return
		}
		h.mu.Lock()
		if other, taken := h.owners[id]; taken && other != l.agent.ID {
			h.mu.Unlock()
			fail(w, http.StatusConflict, fmt.Sprintf("container %s is already reported by another host", c.Name))
			return
		}
		h.owners[id] = l.agent.ID
		l.sources[id] = true
		h.mu.Unlock()
		c.SourceID = id
		h.reg.Upsert(c)
		cp, err := h.store.Checkpoint(ctx, id)
		if err != nil {
			fail(w, http.StatusInternalServerError, err.Error())
			return
		}
		resp.Sources = append(resp.Sources, SourceAck{ID: c.ID, SourceID: id, Checkpoint: cp})
	}
	h.mu.Lock()
	l.resync = false
	h.mu.Unlock()
	reply(w, resp)
}

func (h *Hub) push(w http.ResponseWriter, r *http.Request, l *live) {
	var req PushRequest
	if err := decode(r, &req); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	h.mu.Lock()
	if req.Session != "" && req.Session == l.session && req.Seq <= l.lastSeq {
		h.mu.Unlock()
		reply(w, PushResponse{Accepted: 0}) // a resend of a batch already taken
		return
	}
	mine := func(id int64) bool { return l.sources[id] }
	h.mu.Unlock()

	ctx := r.Context()
	var resp PushResponse
	unknown := map[int64]bool{}
	for _, c := range req.Updates {
		h.mu.Lock()
		ok := mine(c.SourceID)
		h.mu.Unlock()
		if !ok {
			unknown[c.SourceID] = true
			continue
		}
		id := c.SourceID
		own(&c, l)
		c.SourceID = id
		h.reg.Upsert(c)
	}
	for _, ln := range req.Lines {
		h.mu.Lock()
		ok := mine(ln.Source)
		h.mu.Unlock()
		if !ok {
			unknown[ln.Source] = true
			continue
		}
		stream := model.StreamStdout
		if ln.Stream == uint8(model.StreamStderr) {
			stream = model.StreamStderr
		}
		if err := h.pipe.Submit(ctx, ingest.RawLine{SourceID: ln.Source, TS: time.Unix(0, ln.TS), Stream: stream, Line: ln.Text}); err != nil {
			fail(w, http.StatusServiceUnavailable, "hub is shutting down")
			return
		}
		resp.Accepted++
	}
	for _, ev := range req.Events {
		h.mu.Lock()
		ok := mine(ev.SourceID)
		h.mu.Unlock()
		if !ok {
			unknown[ev.SourceID] = true
			continue
		}
		if h.events != nil {
			h.events.RecordEvent(ctx, ev)
		}
	}
	for id := range unknown {
		resp.Unknown = append(resp.Unknown, id)
	}
	// Remember the batch even when part of it was unknown: the agent resends only that part,
	// under a new sequence number, so a resend of this one must not be ingested twice.
	h.mu.Lock()
	l.session, l.lastSeq = req.Session, req.Seq
	h.mu.Unlock()
	reply(w, resp)
}

func (h *Hub) heartbeatHandler(w http.ResponseWriter, r *http.Request, l *live) {
	var hb Heartbeat
	if err := decode(r, &hb); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	h.mu.Lock()
	l.heartbeat = hb
	resync := l.resync
	h.mu.Unlock()
	_ = h.store.TouchAgent(r.Context(), l.agent.ID, h.now(), clientIP(r), hb.Version)
	resp := HeartbeatResponse{Resync: resync}
	if h.Updates && hb.AutoUpdate && hb.SHA256 != "" {
		goos, arch, _ := strings.Cut(hb.Platform, "/")
		if b, ok := h.Dist.Find(goos, arch); ok && b.SHA256 != hb.SHA256 {
			resp.Update = &Update{Version: h.Dist.version(), SHA256: b.SHA256}
		}
	}
	reply(w, resp)
}

func (h *Hub) statsHandler(w http.ResponseWriter, r *http.Request, l *live) {
	var req StatsRequest
	if err := decode(r, &req); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	if h.Usage == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if req.Capacity != nil {
		c := *req.Capacity
		c.Host = l.agent.Name // containers carry the agent's name as their host
		h.Usage.SetCapacity(c)
	}
	h.mu.Lock()
	owned := make([]bool, len(req.Samples))
	for i, s := range req.Samples {
		owned[i] = h.owners[s.Source] == l.agent.ID
	}
	h.mu.Unlock()
	for i, s := range req.Samples {
		if owned[i] {
			h.Usage.Add(s.Source, s.Stats)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}
