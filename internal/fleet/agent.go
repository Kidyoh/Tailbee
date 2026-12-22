package fleet

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kidyoh/tailbee/internal/ingest"
	"github.com/kidyoh/tailbee/internal/model"
	"github.com/kidyoh/tailbee/internal/storage"
)

// AgentConfig configures an agent.
type AgentConfig struct {
	Hub         string // e.g. https://logs.example.com
	Token       string // join token; needed to enroll (first start, or lost credentials)
	StateFile   string // where the agent keeps its credentials; empty keeps them in memory
	Insecure    bool   // allow plain http:// (labs only)
	Fingerprint string // "sha256:<hex>" pins the hub's certificate (self-signed or private CA)
	Version     string
	Kind        string // docker or kubernetes
	// UpdateDir enables self-updates: when the hub runs another build, the agent downloads
	// it here and Run returns *UpdatedError. Empty for images (they update by pulling).
	UpdateDir string

	HTTP       *http.Client  // optional, for tests
	QueueSize  int           // lines buffered before log readers pause (default 20,000)
	BatchBytes int           // flush when a batch reaches this size (default 1 MiB)
	FlushEvery time.Duration // flush at least this often (default 250 ms)
	Retry      time.Duration // first retry delay (default 1 s; doubles up to RetryMax)
	RetryMax   time.Duration // longest retry delay (default 30 s)
}

// ErrRevoked means the hub refuses this host for good.
var ErrRevoked = errors.New("this host was revoked on the hub")

type agentState struct {
	Hub       string `json:"hub"`
	AgentID   int64  `json:"agentId"`
	Name      string `json:"name"`
	MachineID string `json:"machineId"`
	Secret    string `json:"secret"`
}

type pendingLine struct {
	local int64
	ts    time.Time
	at    time.Time // when it was queued, for the lag figure
	line  ingest.RawLine
}

// Agent ships one host's containers to a hub. It implements the Docker watcher's Sink, so
// the watcher feeds it exactly as it feeds the hub's own pipeline.
type Agent struct {
	cfg  AgentConfig
	log  *slog.Logger
	http *http.Client
	base string

	enrollMu    sync.Mutex // one re-enrollment at a time (each one rotates the secret)
	mu          sync.Mutex
	st          agentState
	osName      string
	nextLocal   int64
	byExt       map[string]int64          // container ID → local ID
	containers  map[int64]model.Container // local ID → container
	hubID       map[int64]int64           // local ID → hub source ID (0: not registered)
	toLocal     map[int64]int64           // hub source ID → local ID
	checkpoints map[int64]time.Time       // local ID → newest line stored or queued
	events      []storage.Event           // local source IDs
	updates     map[int64]bool
	lastErr     string
	session     string
	seq         uint64
	oldest      time.Time

	lines chan pendingLine

	usage     map[int64]model.Stats // local source ID → latest sample, not sent yet
	capacity  *model.Capacity
	statsGone bool // the hub doesn't take stats (older version)

	selfSum     string // SHA-256 of the running build (self-updates only)
	updating    atomic.Bool
	triedUpdate map[string]int

	// Readers and Runtime feed the heartbeat (set by the caller).
	Readers func() int
	Runtime string
}

// NewAgent validates the configuration and loads saved credentials. It makes no requests.
func NewAgent(cfg AgentConfig, log *slog.Logger) (*Agent, error) {
	if log == nil {
		log = slog.Default()
	}
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(cfg.Hub), "/"))
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, fmt.Errorf("hub address %q: want https://host[:port]", cfg.Hub)
	}
	if u.Scheme == "http" && !cfg.Insecure {
		return nil, fmt.Errorf("hub address %s is plain HTTP: the join token and logs would cross the network unencrypted; use https:// (tailbee setup can get a certificate) or pass --insecure-http for a lab", u.Redacted())
	}
	if cfg.Kind == "" {
		cfg.Kind = KindDocker
	}
	if cfg.QueueSize <= 0 {
		cfg.QueueSize = 20_000
	}
	if cfg.BatchBytes <= 0 {
		cfg.BatchBytes = 1 << 20
	}
	if cfg.FlushEvery <= 0 {
		cfg.FlushEvery = 250 * time.Millisecond
	}
	if cfg.Retry <= 0 {
		cfg.Retry = time.Second
	}
	if cfg.RetryMax <= 0 {
		cfg.RetryMax = 30 * time.Second
	}
	client := cfg.HTTP
	if client == nil {
		tr := http.DefaultTransport.(*http.Transport).Clone()
		if cfg.Fingerprint != "" {
			want, err := parseFingerprint(cfg.Fingerprint)
			if err != nil {
				return nil, err
			}
			tr.TLSClientConfig = &tls.Config{
				// The pin replaces CA validation, as with kubeadm's CA hash.
				InsecureSkipVerify: true, //nolint:gosec // the certificate is checked against the pinned fingerprint below
				VerifyPeerCertificate: func(raw [][]byte, _ [][]*x509.Certificate) error {
					if len(raw) == 0 {
						return errors.New("hub sent no certificate")
					}
					got := sha256.Sum256(raw[0])
					if !bytes.Equal(got[:], want) {
						return fmt.Errorf("hub certificate fingerprint sha256:%s does not match the pinned one", hex.EncodeToString(got[:]))
					}
					return nil
				},
			}
		}
		client = &http.Client{Transport: tr, Timeout: 60 * time.Second}
	}
	a := &Agent{cfg: cfg, log: log, http: client, base: u.String() + strings.TrimSuffix(basePath, "/"),
		osName: runtime.GOOS + "/" + runtime.GOARCH, byExt: map[string]int64{}, containers: map[int64]model.Container{},
		hubID: map[int64]int64{}, toLocal: map[int64]int64{}, checkpoints: map[int64]time.Time{}, updates: map[int64]bool{},
		session: randomID(), lines: make(chan pendingLine, cfg.QueueSize), triedUpdate: map[string]int{}}
	if cfg.UpdateDir != "" {
		if self, err := os.Executable(); err == nil {
			a.selfSum, _ = FileSHA256(self)
		}
	}
	a.cfg.Hub = u.String()
	if cfg.StateFile != "" {
		if b, err := os.ReadFile(cfg.StateFile); err == nil {
			if err := json.Unmarshal(b, &a.st); err != nil {
				log.Warn("agent: ignoring unreadable state file", "file", cfg.StateFile, "err", err)
				a.st = agentState{}
			}
		}
	}
	return a, nil
}

// Fingerprint formats a certificate's pin, as the hub shows it in join commands.
func Fingerprint(der []byte) string {
	sum := sha256.Sum256(der)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func parseFingerprint(s string) ([]byte, error) {
	h := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s)), "sha256:")
	b, err := hex.DecodeString(strings.ReplaceAll(h, ":", ""))
	if err != nil || len(b) != sha256.Size {
		return nil, fmt.Errorf("fingerprint %q: want sha256:<64 hex digits>", s)
	}
	return b, nil
}

func randomID() string {
	n, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 63))
	return n.Text(36)
}

// Name is the host name the hub knows this agent by (after Enroll).
func (a *Agent) Name() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.st.Name
}

// Enroll makes sure the agent has credentials for this hub and machine: saved ones are
// reused, otherwise the join token is exchanged for new ones.
func (a *Agent) Enroll(ctx context.Context, name, machineID string) error {
	a.mu.Lock()
	// Agents enrolled before the machine ID gained its "/<machine-id>" part keep their
	// credentials.
	reuse := a.st.Secret != "" && a.st.Hub == a.cfg.Hub && (a.st.MachineID == machineID || strings.HasPrefix(machineID, a.st.MachineID+"/"))
	a.mu.Unlock()
	if reuse {
		return nil
	}
	return a.enroll(ctx, name, machineID)
}

func (a *Agent) enroll(ctx context.Context, name, machineID string) error {
	if a.cfg.Token == "" {
		return errors.New("this host has no credentials for the hub yet: pass a join token (--token, from Hosts → Add a host)")
	}
	var resp EnrollResponse
	req := EnrollRequest{Protocol: ProtocolVersion, Token: a.cfg.Token, Name: name, MachineID: machineID, Kind: a.cfg.Kind, Version: a.cfg.Version, OS: a.osName}
	if err := a.call(ctx, "/enroll", "", req, &resp); err != nil {
		return fmt.Errorf("enroll with %s: %w", a.cfg.Hub, err)
	}
	a.mu.Lock()
	a.st = agentState{Hub: a.cfg.Hub, AgentID: resp.AgentID, Name: resp.Name, MachineID: machineID, Secret: resp.Secret}
	st := a.st
	a.mu.Unlock()
	a.log.Info("agent: enrolled", "hub", a.cfg.Hub, "host", resp.Name, "agent", resp.AgentID)
	if a.cfg.StateFile != "" {
		b, _ := json.MarshalIndent(st, "", "  ")
		if err := os.MkdirAll(filepath.Dir(a.cfg.StateFile), 0o700); err == nil {
			err = os.WriteFile(a.cfg.StateFile, b, 0o600)
			if err != nil {
				a.log.Warn("agent: cannot save credentials; the join token will be used again next start", "file", a.cfg.StateFile, "err", err)
			}
		}
	}
	return nil
}

type statusError struct {
	status int
	detail string
}

func (e *statusError) Error() string {
	return fmt.Sprintf("%d %s: %s", e.status, http.StatusText(e.status), e.detail)
}

// call POSTs JSON (gzip'd when large) and decodes the answer.
func (a *Agent) call(ctx context.Context, path, secret string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	var rd io.Reader = bytes.NewReader(body)
	gz := len(body) > 8<<10
	if gz {
		var buf bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&buf, gzip.BestSpeed)
		_, _ = zw.Write(body)
		_ = zw.Close()
		rd = &buf
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.base+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "tailbee-agent/"+a.cfg.Version)
	if gz {
		req.Header.Set("Content-Encoding", "gzip")
	}
	if secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	res, err := a.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		var p struct {
			Detail string `json:"detail"`
		}
		b, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
		if json.Unmarshal(b, &p) != nil || p.Detail == "" {
			p.Detail = strings.TrimSpace(string(b))
		}
		return &statusError{res.StatusCode, p.Detail}
	}
	if out == nil {
		_, _ = io.Copy(io.Discard, res.Body)
		return nil
	}
	return json.NewDecoder(res.Body).Decode(out)
}

// authCall is call with the agent's secret, enrolling again once if the hub no longer
// knows it (the hub was reset, or the host was removed there).
func (a *Agent) authCall(ctx context.Context, path string, in, out any) error {
	a.mu.Lock()
	secret, name, machine := a.st.Secret, a.st.Name, a.st.MachineID
	a.mu.Unlock()
	err := a.call(ctx, path, secret, in, out)
	var se *statusError
	if errors.As(err, &se) {
		switch se.status {
		case http.StatusForbidden:
			return fmt.Errorf("%w: %s", ErrRevoked, se.detail)
		case http.StatusUnauthorized:
			// Requests run concurrently (lines, registrations, heartbeats): several can be
			// rejected at once. Only the first enrolls; the others retry with its secret, as
			// enrolling again would rotate the secret the first one just got.
			a.enrollMu.Lock()
			a.mu.Lock()
			stale := a.st.Secret == secret
			a.mu.Unlock()
			if stale {
				a.log.Warn("agent: the hub rejected this host's credentials; enrolling again", "detail", se.detail)
				if err := a.enroll(ctx, name, machine); err != nil {
					a.enrollMu.Unlock()
					return err
				}
				a.mu.Lock()
				for id := range a.hubID { // a new identity: register everything again
					a.hubID[id] = 0
				}
				a.toLocal = map[int64]int64{}
				a.mu.Unlock()
			}
			a.enrollMu.Unlock()
			a.mu.Lock()
			secret = a.st.Secret
			a.mu.Unlock()
			return a.call(ctx, path, secret, in, out)
		}
	}
	return err
}

// ---- docker.Sink ----

// Register records a container locally and with the hub. It returns a local source ID,
// stable for this process; the hub's own ID is looked up when sending.
func (a *Agent) Register(ctx context.Context, c model.Container) (int64, error) {
	a.mu.Lock()
	local, ok := a.byExt[c.ID]
	if !ok {
		a.nextLocal++
		local = a.nextLocal
		a.byExt[c.ID] = local
	}
	c.SourceID = 0
	a.containers[local] = c
	a.mu.Unlock()
	if err := a.registerWithRetry(ctx, []int64{local}); err != nil {
		return 0, err
	}
	return local, nil
}

func (a *Agent) registerWithRetry(ctx context.Context, locals []int64) error {
	delay := a.cfg.Retry
	for {
		err := a.register(ctx, locals)
		if err == nil || errors.Is(err, ErrRevoked) || ctx.Err() != nil {
			return err
		}
		a.setErr(err)
		a.log.Warn("agent: cannot register containers with the hub, retrying", "err", err, "in", delay)
		if !sleep(ctx, jitter(delay)) {
			return ctx.Err()
		}
		delay = min(delay*2, a.cfg.RetryMax)
	}
}

func (a *Agent) register(ctx context.Context, locals []int64) error {
	req := SourcesRequest{}
	a.mu.Lock()
	for _, l := range locals {
		req.Containers = append(req.Containers, a.containers[l])
	}
	a.mu.Unlock()
	if len(req.Containers) == 0 {
		return nil
	}
	var resp SourcesResponse
	if err := a.authCall(ctx, "/sources", req, &resp); err != nil {
		return err
	}
	if len(resp.Sources) != len(locals) {
		return fmt.Errorf("hub answered %d sources for %d", len(resp.Sources), len(locals))
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for i, ack := range resp.Sources {
		l := locals[i]
		if old := a.hubID[l]; old != 0 && old != ack.SourceID {
			delete(a.toLocal, old)
		}
		a.hubID[l] = ack.SourceID
		a.toLocal[ack.SourceID] = l
		if ack.Checkpoint.After(a.checkpoints[l]) {
			a.checkpoints[l] = ack.Checkpoint
		}
	}
	a.lastErr = ""
	return nil
}

// Update applies a state change and sends it with the next batch.
func (a *Agent) Update(local int64, fn func(*model.Container)) {
	a.mu.Lock()
	defer a.mu.Unlock()
	c, ok := a.containers[local]
	if !ok {
		return
	}
	fn(&c)
	a.containers[local] = c
	a.updates[local] = true
}

// Checkpoint is the newest line the hub has stored or this agent has queued.
func (a *Agent) Checkpoint(_ context.Context, local int64) (time.Time, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.checkpoints[local], nil
}

// Submit queues a line; it blocks while the queue is full, which pauses the log reader.
func (a *Agent) Submit(ctx context.Context, l ingest.RawLine) error {
	a.mu.Lock()
	if l.TS.After(a.checkpoints[l.SourceID]) {
		a.checkpoints[l.SourceID] = l.TS
	}
	a.mu.Unlock()
	select {
	case a.lines <- pendingLine{local: l.SourceID, ts: l.TS, at: time.Now(), line: l}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// RecordEvent queues a lifecycle event.
func (a *Agent) RecordEvent(_ context.Context, ev storage.Event) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.events) >= 10_000 {
		a.events = a.events[1:]
	}
	a.events = append(a.events, ev)
}

// Stats keeps a container's latest resource sample for the next stats report.
func (a *Agent) Stats(localID int64, s model.Stats) {
	a.mu.Lock()
	if a.usage == nil {
		a.usage = map[int64]model.Stats{}
	}
	a.usage[localID] = s
	a.mu.Unlock()
}

// Capacity records the host's CPUs and memory for the next stats report.
func (a *Agent) Capacity(c model.Capacity) {
	a.mu.Lock()
	a.capacity = &c
	a.mu.Unlock()
}

// sendStats reports the latest samples of registered containers every StatsInterval.
func (a *Agent) sendStats(ctx context.Context) {
	t := time.NewTicker(StatsInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		a.mu.Lock()
		if a.statsGone {
			a.mu.Unlock()
			return
		}
		req := StatsRequest{Capacity: a.capacity}
		for local, s := range a.usage {
			if id := a.hubID[local]; id != 0 {
				req.Samples = append(req.Samples, SourceStats{Source: id, Stats: s})
			}
		}
		a.usage = map[int64]model.Stats{}
		a.mu.Unlock()
		if len(req.Samples) == 0 && req.Capacity == nil {
			continue
		}
		err := a.authCall(ctx, "/stats", req, nil)
		var se *statusError
		if errors.As(err, &se) && (se.status == http.StatusNotFound || se.status == http.StatusMethodNotAllowed) {
			a.mu.Lock()
			a.statsGone = true
			a.mu.Unlock()
			a.log.Info("agent: the hub is older and doesn't take resource usage; upgrade it to see CPU and memory")
			return
		}
	}
}

// ---- sending ----

// Run sends batches and heartbeats until ctx ends (then flushes once more). It returns
// ErrRevoked if the hub refuses this host, and *UpdatedError after a self-update.
func (a *Agent) Run(ctx context.Context) error {
	hbCtx, stopHB := context.WithCancel(ctx)
	defer stopHB()
	revoked := make(chan error, 1)
	go a.heartbeats(hbCtx, revoked)
	go a.sendStats(hbCtx)

	// A push under way when ctx ends still gets a few seconds: cancelling it would lose its
	// lines, and some sources (tailbee run) can't be read again.
	sendCtx, stopSend := context.WithCancel(context.WithoutCancel(ctx))
	defer stopSend()
	defer context.AfterFunc(ctx, func() { time.AfterFunc(5*time.Second, stopSend) })()

	var batch []pendingLine
	size := 0
	tick := time.NewTicker(a.cfg.FlushEvery)
	defer tick.Stop()
	flush := func(ctx context.Context) error {
		err := a.flush(ctx, batch)
		batch, size = batch[:0], 0
		return err
	}
	for {
		select {
		case pl := <-a.lines:
			if len(batch) == 0 {
				a.mu.Lock()
				a.oldest = pl.at
				a.mu.Unlock()
			}
			batch = append(batch, pl)
			size += len(pl.line.Line) + 32
			if size >= a.cfg.BatchBytes {
				if err := flush(sendCtx); errors.Is(err, ErrRevoked) {
					return err
				}
			}
		case <-tick.C:
			if err := flush(sendCtx); errors.Is(err, ErrRevoked) {
				return err
			}
		case err := <-revoked:
			var up *UpdatedError
			if errors.As(err, &up) {
				a.finalFlush(sendCtx, &batch, flush)
			}
			return err
		case <-ctx.Done():
			a.finalFlush(sendCtx, &batch, flush)
			return nil
		}
	}
}

// finalFlush is the last chance for what is queued; whatever does not make it is read again
// from Docker next start, since the hub's checkpoint only covers stored lines.
func (a *Agent) finalFlush(ctx context.Context, batch *[]pendingLine, flush func(context.Context) error) {
	final, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	for {
		select {
		case pl := <-a.lines:
			*batch = append(*batch, pl)
		default:
			_ = flush(final)
			return
		}
	}
}

// flush sends one batch (plus queued events and updates), retrying until the hub accepts
// it. Parts the hub did not recognise are re-registered and sent again.
func (a *Agent) flush(ctx context.Context, batch []pendingLine) error {
	a.mu.Lock()
	events := a.events
	a.events = nil
	var updates []int64
	for l := range a.updates {
		updates = append(updates, l)
	}
	a.updates = map[int64]bool{}
	a.mu.Unlock()
	if len(batch) == 0 && len(events) == 0 && len(updates) == 0 {
		return nil
	}
	lines := append([]pendingLine(nil), batch...)
	delay := a.cfg.Retry
	for attempt := 0; ; attempt++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// Make sure every source in the batch has a hub ID.
		var missing []int64
		seen := map[int64]bool{}
		need := func(l int64) {
			if !seen[l] {
				seen[l] = true
				a.mu.Lock()
				unreg := a.hubID[l] == 0
				_, known := a.containers[l]
				a.mu.Unlock()
				if unreg && known {
					missing = append(missing, l)
				}
			}
		}
		for _, pl := range lines {
			need(pl.local)
		}
		for _, ev := range events {
			need(ev.SourceID)
		}
		for _, u := range updates {
			need(u)
		}
		if len(missing) > 0 {
			if err := a.register(ctx, missing); err != nil {
				if errors.Is(err, ErrRevoked) {
					return err
				}
				a.retryWait(ctx, err, &delay)
				continue
			}
		}

		req := PushRequest{Session: a.session}
		a.mu.Lock()
		a.seq++
		req.Seq = a.seq
		for _, pl := range lines {
			if id := a.hubID[pl.local]; id != 0 {
				req.Lines = append(req.Lines, Line{Source: id, TS: pl.ts.UnixNano(), Stream: uint8(pl.line.Stream), Text: pl.line.Line})
			}
		}
		for _, ev := range events {
			if id := a.hubID[ev.SourceID]; id != 0 {
				ev.SourceID = id
				req.Events = append(req.Events, ev)
			}
		}
		for _, l := range updates {
			if id := a.hubID[l]; id != 0 {
				c := a.containers[l]
				c.SourceID = id
				req.Updates = append(req.Updates, c)
			}
		}
		a.mu.Unlock()

		var resp PushResponse
		err := a.authCall(ctx, "/push", req, &resp)
		if err != nil {
			if errors.Is(err, ErrRevoked) {
				return err
			}
			a.mu.Lock()
			a.seq-- // resend under the same sequence number
			a.mu.Unlock()
			a.retryWait(ctx, err, &delay)
			continue
		}
		a.mu.Lock()
		a.lastErr = ""
		a.oldest = time.Time{}
		a.mu.Unlock()
		if len(resp.Unknown) == 0 {
			return nil
		}
		// Keep only what the hub did not recognise, and register those sources again.
		unknown := map[int64]bool{}
		a.mu.Lock()
		for _, hid := range resp.Unknown {
			if l, ok := a.toLocal[hid]; ok {
				unknown[l] = true
				a.hubID[l] = 0
				delete(a.toLocal, hid)
			}
		}
		a.mu.Unlock()
		lines = keep(lines, func(pl pendingLine) bool { return unknown[pl.local] })
		events = keep(events, func(ev storage.Event) bool { return unknown[ev.SourceID] })
		updates = keep(updates, func(l int64) bool { return unknown[l] })
		if len(lines) == 0 && len(events) == 0 && len(updates) == 0 {
			return nil
		}
		a.log.Info("agent: the hub asked to register containers again", "containers", len(unknown))
	}
}

func keep[T any](in []T, f func(T) bool) []T {
	out := in[:0]
	for _, x := range in {
		if f(x) {
			out = append(out, x)
		}
	}
	return out
}

func (a *Agent) setErr(err error) {
	a.mu.Lock()
	a.lastErr = err.Error()
	a.mu.Unlock()
}

func (a *Agent) retryWait(ctx context.Context, err error, delay *time.Duration) {
	a.setErr(err)
	a.log.Warn("agent: cannot reach the hub, retrying (log readers pause meanwhile)", "err", err, "in", *delay)
	sleep(ctx, jitter(*delay))
	*delay = min(*delay*2, a.cfg.RetryMax)
}

func (a *Agent) heartbeats(ctx context.Context, revoked chan<- error) {
	beat := func() {
		a.mu.Lock()
		hb := Heartbeat{Version: a.cfg.Version, Containers: len(a.containers), Queue: len(a.lines), Runtime: a.Runtime, Error: a.lastErr,
			Platform: a.osName, SHA256: a.selfSum, AutoUpdate: a.cfg.UpdateDir != "" && a.selfSum != ""}
		if !a.oldest.IsZero() {
			hb.LagSeconds = time.Since(a.oldest).Seconds()
		}
		a.mu.Unlock()
		if a.Readers != nil {
			hb.Readers = a.Readers()
		}
		var resp HeartbeatResponse
		err := a.authCall(ctx, "/heartbeat", hb, &resp)
		if errors.Is(err, ErrRevoked) {
			select {
			case revoked <- err:
			default:
			}
			return
		}
		if err != nil {
			a.setErr(err)
			return
		}
		if resp.Update != nil && hb.AutoUpdate {
			go a.selfUpdate(ctx, *resp.Update, revoked)
		}
		if resp.Resync {
			a.mu.Lock()
			var all []int64
			for l := range a.containers {
				all = append(all, l)
				a.hubID[l] = 0
			}
			a.toLocal = map[int64]int64{}
			a.mu.Unlock()
			if err := a.register(ctx, all); err != nil {
				a.setErr(err)
			} else {
				a.log.Info("agent: registered containers again after the hub restarted", "containers", len(all))
			}
		}
	}
	beat()
	t := time.NewTicker(HeartbeatEvery)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			beat()
		case <-ctx.Done():
			return
		}
	}
}

func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}

func jitter(d time.Duration) time.Duration {
	n, _ := rand.Int(rand.Reader, big.NewInt(int64(d/4)+1))
	return d + time.Duration(n.Int64())
}
