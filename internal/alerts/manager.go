package alerts

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/kidyoh/tailbee/internal/anomaly"
	"github.com/kidyoh/tailbee/internal/storage"
	"github.com/kidyoh/tailbee/internal/storage/query"
)

// Store is the persistence the manager needs.
type Store interface {
	Rules(ctx context.Context) ([]storage.AlertRule, error)
	SaveRule(ctx context.Context, r *storage.AlertRule) error
	Channels(ctx context.Context) ([]storage.Channel, error)
	AddAlertEvent(ctx context.Context, ev *storage.AlertEvent) error
	Histogram(ctx context.Context, req storage.HistogramRequest) (*storage.Histogram, error)
}

// Manager evaluates rules and dispatches alerts.
type Manager struct {
	store   Store
	sender  *Sender
	log     *slog.Logger
	baseURL string
	now     func() time.Time
	// GroupWindow batches alerts for the same channel that fire close together.
	GroupWindow time.Duration

	mu     sync.Mutex
	firing map[int64]bool            // query rule -> currently above threshold
	sent   map[string]time.Time      // dedupe key -> last notification
	queue  map[int64][]queued        // channel -> pending messages
	timers map[int64]*time.Timer     // channel -> flush timer
	chans  map[int64]storage.Channel // cache for flushes
	wg     sync.WaitGroup
	// histMu serializes history writes: an event routed to several channels is flushed once
	// per channel, and each flush adds its delivery to the same history entry.
	histMu sync.Mutex
}

type queued struct {
	msg    Message
	ruleID int64
	event  *storage.AlertEvent
}

// NewManager creates a manager. baseURL is used for links in notifications.
func NewManager(store Store, sender *Sender, baseURL string, log *slog.Logger) *Manager {
	if log == nil {
		log = slog.Default()
	}
	if sender == nil {
		sender = NewSender()
	}
	return &Manager{
		store: store, sender: sender, log: log, baseURL: strings.TrimRight(baseURL, "/"), now: time.Now,
		GroupWindow: 5 * time.Second,
		firing:      map[int64]bool{}, sent: map[string]time.Time{}, queue: map[int64][]queued{},
		timers: map[int64]*time.Timer{}, chans: map[int64]storage.Channel{},
	}
}

// Start evaluates query rules every 30 seconds until ctx is done.
func (m *Manager) Start(ctx context.Context) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			m.wg.Wait()
			return
		case <-t.C:
			m.EvaluateRules(ctx)
		}
	}
}

// RuleValue is the evaluated count of a query rule over its window ending at `at`.
func (m *Manager) RuleValue(ctx context.Context, r storage.AlertRule, at time.Time) (float64, error) {
	q, err := query.Parse(r.Query, at)
	if err != nil {
		return 0, err
	}
	window := time.Duration(max(60, r.WindowSec)) * time.Second
	h, err := m.store.Histogram(ctx, storage.HistogramRequest{Query: q, From: at.Add(-window), To: at, Buckets: 1})
	if err != nil {
		return 0, err
	}
	var sum int64
	for _, v := range h.Total {
		sum += v
	}
	return float64(sum), nil
}

// Compare applies a rule comparator.
func Compare(cmp string, v, threshold float64) bool {
	switch cmp {
	case ">=":
		return v >= threshold
	case "<":
		return v < threshold
	case "<=":
		return v <= threshold
	default:
		return v > threshold
	}
}

// EvaluateRules checks every enabled query rule once.
func (m *Manager) EvaluateRules(ctx context.Context) {
	rules, err := m.store.Rules(ctx)
	if err != nil {
		m.log.Warn("alerts: load rules", "err", err)
		return
	}
	now := m.now()
	for _, r := range rules {
		if !r.Enabled || r.Kind != "query" {
			continue
		}
		v, err := m.RuleValue(ctx, r, now)
		if err != nil {
			m.log.Warn("alerts: evaluate", "rule", r.Name, "err", err)
			continue
		}
		hit := Compare(r.Comparator, v, r.Threshold)
		m.mu.Lock()
		was := m.firing[r.ID]
		m.firing[r.ID] = hit
		m.mu.Unlock()
		window := time.Duration(max(60, r.WindowSec)) * time.Second
		link := m.baseURL + "/explore?q=" + url.QueryEscape(r.Query)
		switch {
		case hit:
			sev := r.Severity
			if sev == "" {
				sev = storage.SeverityMedium
			}
			m.notify(ctx, r, fmt.Sprintf("rule:%d", r.ID), Message{
				Title: r.Name, Severity: sev, Status: storage.AlertFiring, URL: link, Value: v, TS: now, Rule: r.Name,
				Body: fmt.Sprintf("%.0f matching lines in the last %s (threshold %s %.0f).\nQuery: %s", v, fmtWindow(window), r.Comparator, r.Threshold, r.Query),
			})
		case was:
			m.notify(ctx, r, fmt.Sprintf("rule:%d:resolved", r.ID), Message{
				Title: r.Name + " recovered", Severity: r.Severity, Status: storage.AlertResolved, URL: link, Value: v, TS: now, Rule: r.Name,
				Body: fmt.Sprintf("Back to %.0f matching lines in the last %s.", v, fmtWindow(window)),
			})
		}
	}
}

func fmtWindow(d time.Duration) string {
	if d%time.Hour == 0 {
		return fmt.Sprintf("%dh", d/time.Hour)
	}
	return fmt.Sprintf("%dm", d/time.Minute)
}

// OnAnomaly handles engine notifications for anomaly rules: incidents that open (or
// escalate) at or above a rule's minimum severity.
func (m *Manager) OnAnomaly(n anomaly.Notification) {
	if n.Type != "incident" || n.Incident == nil || (n.Action != "opened" && n.Action != "updated") {
		return
	}
	// Incidents open before their first anomaly is attached; wait until it has a title.
	in := *n.Incident
	if in.Title == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	rules, err := m.store.Rules(ctx)
	if err != nil {
		return
	}
	for _, r := range rules {
		if !r.Enabled || r.Kind != "anomaly" {
			continue
		}
		min := r.MinSeverity
		if min == "" {
			min = storage.SeverityHigh
		}
		if in.Severity.Rank() < min.Rank() {
			continue
		}
		m.notify(ctx, r, fmt.Sprintf("rule:%d:incident:%d:%s", r.ID, in.ID, in.Severity), Message{
			Title: in.Title, Severity: in.Severity, Status: storage.AlertFiring, TS: m.now(), Rule: r.Name, IncidentID: in.ID,
			URL:  fmt.Sprintf("%s/incidents/%d", m.baseURL, in.ID),
			Body: in.Summary,
		})
	}
}

// notify applies dedupe, cooldown and quiet hours, records history, and queues delivery.
func (m *Manager) notify(ctx context.Context, r storage.AlertRule, key string, msg Message) {
	now := m.now()
	cooldown := time.Duration(r.CooldownSec) * time.Second
	if cooldown <= 0 {
		cooldown = 15 * time.Minute
	}
	m.mu.Lock()
	last, seen := m.sent[key]
	if msg.Status == storage.AlertFiring && seen && now.Sub(last) < cooldown {
		m.mu.Unlock()
		return // deduplicated: still firing within the cooldown
	}
	m.sent[key] = now
	m.mu.Unlock()

	ev := &storage.AlertEvent{RuleID: r.ID, TS: now, Status: msg.Status, Severity: msg.Severity, Title: msg.Title, Body: msg.Body, Value: msg.Value, IncidentID: msg.IncidentID}
	if msg.Status == storage.AlertFiring && msg.Severity != storage.SeverityCritical && InQuietHours(r, now) {
		ev.Status = storage.AlertSuppressed
		ev.Body = "Suppressed during quiet hours.\n" + ev.Body
		_ = m.store.AddAlertEvent(ctx, ev)
		return
	}
	if msg.Status == storage.AlertFiring {
		r.LastFired = now
		_ = m.store.SaveRule(ctx, &r)
	}
	channels, err := m.store.Channels(ctx)
	if err != nil {
		return
	}
	targets := map[int64]bool{}
	for _, id := range r.ChannelIDs {
		targets[id] = true
	}
	var chosen []storage.Channel
	for _, c := range channels {
		if targets[c.ID] && c.Enabled {
			chosen = append(chosen, c)
		}
	}
	if len(chosen) == 0 {
		_ = m.store.AddAlertEvent(ctx, ev)
		return
	}
	m.mu.Lock()
	for _, c := range chosen {
		m.chans[c.ID] = c
		m.queue[c.ID] = append(m.queue[c.ID], queued{msg: msg, ruleID: r.ID, event: ev})
		if m.timers[c.ID] == nil {
			id := c.ID
			m.wg.Add(1)
			m.timers[id] = time.AfterFunc(m.GroupWindow, func() { defer m.wg.Done(); m.flushChannel(id) })
		}
	}
	m.mu.Unlock()
}

// flushChannel sends queued messages for a channel, grouping several into one.
func (m *Manager) flushChannel(id int64) {
	m.mu.Lock()
	items := m.queue[id]
	ch := m.chans[id]
	delete(m.queue, id)
	delete(m.timers, id)
	m.mu.Unlock()
	if len(items) == 0 {
		return
	}
	msg := items[0].msg
	if len(items) > 1 {
		worst := msg.Severity
		var lines []string
		for _, it := range items {
			if it.msg.Severity.Rank() > worst.Rank() {
				worst = it.msg.Severity
			}
			lines = append(lines, "• "+it.msg.Title)
		}
		msg = Message{Title: fmt.Sprintf("%d alerts", len(items)), Severity: worst, Status: storage.AlertFiring, TS: m.now(), URL: m.baseURL + "/alerts",
			Body: strings.Join(lines, "\n")}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	err := m.sender.Send(ctx, ch, msg)
	d := storage.Delivery{ChannelID: id, OK: err == nil}
	if err != nil {
		d.Error = err.Error()
		m.log.Warn("alerts: delivery failed", "channel", ch.Name, "err", err)
	}
	m.histMu.Lock()
	defer m.histMu.Unlock()
	for _, it := range items {
		it.event.Deliveries = append(it.event.Deliveries, d)
		_ = m.store.AddAlertEvent(ctx, it.event)
	}
}

// SendTest delivers a test message to a channel immediately.
func (m *Manager) SendTest(ctx context.Context, c storage.Channel) error {
	return m.sender.Send(ctx, c, Message{
		Title: "Test notification from Tailbee", Status: "test", Severity: storage.SeverityLow, TS: m.now(), URL: m.baseURL,
		Body: fmt.Sprintf("If you can read this, the %s channel “%s” works.", c.Type, c.Name),
	})
}

// Flush waits for queued deliveries (used in tests and on shutdown).
func (m *Manager) Flush() {
	m.mu.Lock()
	ids := make([]int64, 0, len(m.timers))
	for id, t := range m.timers {
		if t.Stop() {
			m.wg.Done()
			ids = append(ids, id)
		}
	}
	m.mu.Unlock()
	for _, id := range ids {
		m.flushChannel(id)
	}
	m.wg.Wait()
}

// InQuietHours reports whether t falls in the rule's quiet window (which may wrap midnight).
func InQuietHours(r storage.AlertRule, t time.Time) bool {
	if r.QuietStart == "" || r.QuietEnd == "" {
		return false
	}
	loc := time.UTC
	if r.QuietTZ != "" {
		if l, err := time.LoadLocation(r.QuietTZ); err == nil {
			loc = l
		}
	}
	parse := func(s string) (int, bool) {
		var h, mm int
		if _, err := fmt.Sscanf(s, "%d:%d", &h, &mm); err != nil || h < 0 || h > 23 || mm < 0 || mm > 59 {
			return 0, false
		}
		return h*60 + mm, true
	}
	start, ok1 := parse(r.QuietStart)
	end, ok2 := parse(r.QuietEnd)
	if !ok1 || !ok2 || start == end {
		return false
	}
	lt := t.In(loc)
	cur := lt.Hour()*60 + lt.Minute()
	if start < end {
		return cur >= start && cur < end
	}
	return cur >= start || cur < end
}

// Preview replays a query rule over history: counts per window and when it would have fired.
type Preview struct {
	From      time.Time   `json:"from"`
	StepMs    int64       `json:"stepMs"`
	Counts    []int64     `json:"counts"`
	Threshold float64     `json:"threshold"`
	Fires     []time.Time `json:"fires"`
	Sampled   bool        `json:"sampled"`
}

// PreviewRule evaluates r over [from, to) in buckets close to the rule window.
func (m *Manager) PreviewRule(ctx context.Context, r storage.AlertRule, from, to time.Time) (*Preview, error) {
	q, err := query.Parse(r.Query, to)
	if err != nil {
		return nil, err
	}
	window := time.Duration(max(60, r.WindowSec)) * time.Second
	buckets := int(to.Sub(from) / window)
	if buckets > 2000 {
		buckets = 2000
	}
	h, err := m.store.Histogram(ctx, storage.HistogramRequest{Query: q, From: from, To: to, Buckets: max(1, buckets)})
	if err != nil {
		return nil, err
	}
	p := &Preview{From: h.From, StepMs: h.Step.Milliseconds(), Counts: h.Total, Threshold: r.Threshold, Fires: []time.Time{}, Sampled: h.SampleRate > 1}
	cooldown := time.Duration(r.CooldownSec) * time.Second
	if cooldown <= 0 {
		cooldown = 15 * time.Minute
	}
	var last time.Time
	firing := false
	for i, c := range h.Total {
		t := h.From.Add(time.Duration(i+1) * h.Step)
		hit := Compare(r.Comparator, float64(c), r.Threshold)
		if hit && (!firing || t.Sub(last) >= cooldown) && (last.IsZero() || t.Sub(last) >= cooldown) {
			p.Fires = append(p.Fires, t)
			last = t
		}
		firing = hit
	}
	return p, nil
}
