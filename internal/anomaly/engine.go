package anomaly

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/kidyoh/tailbee/internal/model"
	"github.com/kidyoh/tailbee/internal/storage"
	"github.com/kidyoh/tailbee/internal/storage/query"
)

// Anomaly kinds.
const (
	KindErrorSpike    = "error_spike"
	KindTemplateSpike = "template_spike"
	KindNewTemplate   = "new_template"
	KindSilent        = "silent"
	KindRestartLoop   = "restart_loop"
	KindOOM           = "oom"
	KindCrash         = "crash"
)

// Store is the persistence the engine needs.
type Store interface {
	SaveAnomaly(ctx context.Context, a *storage.Anomaly) error
	Anomalies(ctx context.Context, q storage.AnomalyQuery) ([]storage.Anomaly, error)
	GetAnomaly(ctx context.Context, id int64) (*storage.Anomaly, error)
	SaveIncident(ctx context.Context, in *storage.Incident) error
	Incidents(ctx context.Context, q storage.IncidentQuery) ([]storage.Incident, error)
	GetIncident(ctx context.Context, id int64) (*storage.Incident, error)
	Suppressions(ctx context.Context, now time.Time) ([]storage.Suppression, error)
	AddSuppression(ctx context.Context, sp *storage.Suppression) error
	RecordEvent(ctx context.Context, e storage.Event) (int64, error)
	Histogram(ctx context.Context, req storage.HistogramRequest) (*storage.Histogram, error)
}

// TemplateInfo describes a template for anomaly text.
type TemplateInfo struct {
	Text  string
	Level model.Level
}

// Lookups resolve names and state for messages and silence detection.
type Lookups struct {
	Container func(sourceID int64) *model.Container
	Template  func(id int64) (TemplateInfo, bool)
}

// Config tunes detection. Zero values take defaults.
type Config struct {
	WarmupMinutes      int           // minutes of history before a source can alert (10)
	MinErrors          float64       // minimum errors/min for a spike (5)
	SpikeZ             float64       // z-score threshold for spikes (4)
	SpikeRatio         float64       // value must also exceed ratio × expected (3)
	TemplateSpikeMin   float64       // minimum lines/min for a template spike (20)
	SilenceMinutes     int           // consecutive empty minutes to call a source silent (3)
	SilenceMinRate     float64       // only sources normally logging ≥ this per minute (2)
	RestartWindow      time.Duration // window for counting restarts (10m)
	RestartCount       int           // restarts within the window for a loop (3)
	EndAfter           time.Duration // an anomaly ends after this long without recurring (3m)
	GroupWindow        time.Duration // anomalies this close join an open incident (5m)
	IncidentCloseAfter time.Duration // quiet time before an incident resolves (5m)
	Grace              time.Duration // wait for late lines before closing a minute (10s)
	LiveLag            time.Duration // extra wait in live mode for slow readers (10s)
}

func (c *Config) defaults() {
	set := func(v *float64, d float64) {
		if *v <= 0 {
			*v = d
		}
	}
	setD := func(v *time.Duration, d time.Duration) {
		if *v <= 0 {
			*v = d
		}
	}
	if c.WarmupMinutes <= 0 {
		c.WarmupMinutes = 10
	}
	if c.SilenceMinutes <= 0 {
		c.SilenceMinutes = 3
	}
	if c.RestartCount <= 0 {
		c.RestartCount = 3
	}
	set(&c.MinErrors, 5)
	set(&c.SpikeZ, 4)
	set(&c.SpikeRatio, 3)
	set(&c.TemplateSpikeMin, 20)
	set(&c.SilenceMinRate, 2)
	setD(&c.RestartWindow, 10*time.Minute)
	setD(&c.EndAfter, 3*time.Minute)
	setD(&c.GroupWindow, 5*time.Minute)
	setD(&c.IncidentCloseAfter, 5*time.Minute)
	setD(&c.Grace, 10*time.Second)
	setD(&c.LiveLag, 10*time.Second)
}

// Notification is published when anomalies or incidents open, change severity or resolve.
type Notification struct {
	Type     string // "anomaly" | "incident"
	Action   string // "opened" | "updated" | "resolved"
	Anomaly  *storage.Anomaly
	Incident *storage.Incident
}

type srcMinute struct {
	total, errors int64
	samples       []int64
}

type tplMinute struct {
	count   int64
	source  int64
	samples []int64
}

type newTpl struct {
	source int64
	level  model.Level
	sample int64
}

type minuteAgg struct {
	sources   map[int64]*srcMinute
	templates map[int64]*tplMinute
	newTpls   map[int64]newTpl
	events    []storage.Event // container events, analysed with their minute
}

func newMinuteAgg() *minuteAgg {
	return &minuteAgg{sources: map[int64]*srcMinute{}, templates: map[int64]*tplMinute{}, newTpls: map[int64]newTpl{}}
}

const maxSamples = 5

func addSample(s []int64, id int64) []int64 {
	if len(s) < maxSamples && id != 0 {
		return append(s, id)
	}
	return s
}

// Engine is the anomaly detector. Feed it entries (Observe) and container events
// (RecordEvent); it evaluates closed minutes in event time on a ticker.
type Engine struct {
	cfg    Config
	store  Store
	lookup Lookups
	log    *slog.Logger
	now    func() time.Time

	mu            sync.Mutex
	aggs          map[int64]*minuteAgg // minute (unix s) -> aggregation
	lastProcessed int64
	watermark     time.Time
	lastObserve   time.Time

	srcErr    map[int64]*EWMA
	srcTotal  map[int64]*EWMA
	srcActive map[int64]*EWMA // share of minutes with any output
	tpl       map[int64]*EWMA
	seasonal  map[int64]*Seasonal
	firstSeen map[int64]int64 // source -> first minute observed
	zeroRun   map[int64]int
	restarts  map[int64][]time.Time
	lastStop  map[int64]time.Time

	active      map[string]*storage.Anomaly
	incidents   map[int64]*storage.Incident // open incidents
	incAnoms    map[int64][]*storage.Anomaly
	suppressed  map[string]bool
	subscribers []func(Notification)
	pending     []Notification
}

// New creates an engine.
func New(cfg Config, store Store, lookup Lookups, log *slog.Logger) *Engine {
	cfg.defaults()
	if log == nil {
		log = slog.Default()
	}
	return &Engine{
		cfg: cfg, store: store, lookup: lookup, log: log, now: time.Now,
		aggs: map[int64]*minuteAgg{}, srcErr: map[int64]*EWMA{}, srcTotal: map[int64]*EWMA{}, srcActive: map[int64]*EWMA{},
		tpl: map[int64]*EWMA{}, seasonal: map[int64]*Seasonal{}, firstSeen: map[int64]int64{},
		zeroRun: map[int64]int{}, restarts: map[int64][]time.Time{}, lastStop: map[int64]time.Time{},
		active: map[string]*storage.Anomaly{}, incidents: map[int64]*storage.Incident{},
		incAnoms: map[int64][]*storage.Anomaly{}, suppressed: map[string]bool{},
	}
}

// Subscribe registers a callback for notifications (called outside the engine lock).
func (e *Engine) Subscribe(fn func(Notification)) {
	e.mu.Lock()
	e.subscribers = append(e.subscribers, fn)
	e.mu.Unlock()
}

func (e *Engine) flush() {
	e.mu.Lock()
	pending, subs := e.pending, e.subscribers
	e.pending = nil
	e.mu.Unlock()
	for _, n := range pending {
		for _, fn := range subs {
			fn(n)
		}
	}
}

// Start runs the evaluation loop until ctx is done. Call Restore first.
func (e *Engine) Start(ctx context.Context) {
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	seasonalTick := time.NewTicker(time.Hour)
	defer seasonalTick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			e.Evaluate(ctx)
		case <-seasonalTick.C:
			e.learnSeasonal(ctx)
		}
	}
}

// Restore loads open anomalies/incidents and warms baselines from stored rollups. Call it
// before lines start flowing.
func (e *Engine) Restore(ctx context.Context) {
	now := e.now()
	open, err := e.store.Anomalies(ctx, storage.AnomalyQuery{Status: []string{storage.StatusOpen}})
	if err != nil {
		e.log.Warn("anomaly: restore", "err", err)
	}
	incs, _ := e.store.Incidents(ctx, storage.IncidentQuery{Status: []string{storage.StatusOpen}})
	e.mu.Lock()
	for i := range incs {
		in := incs[i]
		e.incidents[in.ID] = &in
	}
	for i := range open {
		a := open[i]
		e.active[a.Key] = &a
		if a.IncidentID != 0 {
			e.incAnoms[a.IncidentID] = append(e.incAnoms[a.IncidentID], &a)
		}
	}
	e.mu.Unlock()

	// Warm per-source baselines from the last hour of minute rollups.
	from := now.Truncate(time.Minute).Add(-time.Hour)
	to := now.Truncate(time.Minute)
	errQ, _ := query.Parse("level:>=error", now)
	errs, err1 := e.store.Histogram(ctx, storage.HistogramRequest{Query: errQ, From: from, To: to, Buckets: 60, GroupBy: storage.GroupBySource})
	tot, err2 := e.store.Histogram(ctx, storage.HistogramRequest{Query: &query.Query{}, From: from, To: to, Buckets: 60, GroupBy: storage.GroupBySource})
	if err1 == nil && err2 == nil && len(tot.Total) > 0 {
		e.mu.Lock()
		any := false
		for key, series := range tot.Counts {
			var src int64
			fmt.Sscan(key, &src)
			first := -1
			for i, v := range series {
				if v > 0 && first < 0 {
					first = i
				}
				if first < 0 {
					continue
				}
				e.baseline(e.srcTotal, src).UpdateRobust(float64(v), 0.05)
				var ev int64
				if es := errs.Counts[key]; es != nil {
					ev = es[i]
				}
				e.baseline(e.srcErr, src).UpdateRobust(float64(ev), 0.05)
			}
			if first >= 0 {
				any = true
				e.firstSeen[src] = tot.From.Add(time.Duration(first) * tot.Step).Unix()
			}
		}
		if any {
			e.lastProcessed = to.Unix() - 60
		}
		e.mu.Unlock()
	}
	e.learnSeasonal(ctx)
	e.refreshSuppressions(ctx)
}

// learnSeasonal estimates errors per minute for each hour of day from the last 7 days.
func (e *Engine) learnSeasonal(ctx context.Context) {
	now := e.now().Truncate(time.Hour)
	errQ, _ := query.Parse("level:>=error", now)
	h, err := e.store.Histogram(ctx, storage.HistogramRequest{Query: errQ, From: now.Add(-7 * 24 * time.Hour), To: now, Buckets: 7 * 24, GroupBy: storage.GroupBySource})
	if err != nil || h.Step != time.Hour {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	for key, series := range h.Counts {
		var src int64
		fmt.Sscan(key, &src)
		byHour := map[int][]float64{}
		for i, v := range series {
			t := h.From.Add(time.Duration(i) * h.Step)
			byHour[t.Hour()] = append(byHour[t.Hour()], float64(v)/60)
		}
		s := &Seasonal{}
		for hr, vals := range byHour {
			if len(vals) < 2 {
				continue
			}
			sort.Float64s(vals)
			s.ByHour[hr] = vals[len(vals)/2]
			s.Known[hr] = true
		}
		e.seasonal[src] = s
	}
}

func (e *Engine) refreshSuppressions(ctx context.Context) {
	sps, err := e.store.Suppressions(ctx, e.now())
	if err != nil {
		return
	}
	m := map[string]bool{}
	for _, sp := range sps {
		m[sp.Key] = true
	}
	e.mu.Lock()
	e.suppressed = m
	e.mu.Unlock()
}

func (e *Engine) baseline(m map[int64]*EWMA, id int64) *EWMA {
	b := m[id]
	if b == nil {
		b = &EWMA{}
		m[id] = b
	}
	return b
}

// Observe aggregates entries per minute of their own timestamp. Safe to call from the
// ingest pipeline.
func (e *Engine) Observe(entries []model.Entry) {
	if len(entries) == 0 {
		return
	}
	now := e.now()
	e.mu.Lock()
	defer e.mu.Unlock()
	var maxTS time.Time
	for i := range entries {
		en := &entries[i]
		ts := en.TS
		if ts.After(now) {
			ts = now
		}
		if ts.After(maxTS) {
			maxTS = ts
		}
		m := ts.Unix() / 60 * 60
		if e.lastProcessed != 0 && m <= e.lastProcessed {
			continue // minute already evaluated (late line)
		}
		agg := e.aggs[m]
		if agg == nil {
			agg = newMinuteAgg()
			e.aggs[m] = agg
		}
		sm := agg.sources[en.SourceID]
		if sm == nil {
			sm = &srcMinute{}
			agg.sources[en.SourceID] = sm
		}
		sm.total++
		if en.Level >= model.LevelError {
			sm.errors++
			sm.samples = addSample(sm.samples, en.ID)
		}
		if f, ok := e.firstSeen[en.SourceID]; !ok || m < f {
			e.firstSeen[en.SourceID] = m
		}
		if en.TemplateID != 0 {
			tm := agg.templates[en.TemplateID]
			if tm == nil {
				tm = &tplMinute{source: en.SourceID}
				agg.templates[en.TemplateID] = tm
			}
			tm.count++
			tm.samples = addSample(tm.samples, en.ID)
			if en.NewTemplate {
				agg.newTpls[en.TemplateID] = newTpl{source: en.SourceID, level: en.Level, sample: en.ID}
			}
		}
	}
	if maxTS.After(e.watermark) {
		e.watermark = maxTS
	}
	e.lastObserve = now
}

// Evaluate processes every minute that can no longer receive lines.
func (e *Engine) Evaluate(ctx context.Context) {
	now := e.now()
	e.mu.Lock()
	bound := e.watermark.Add(-e.cfg.Grace)
	// Live when the newest observed line is recent, or when nothing has arrived for a while
	// (so silence can still be detected). While history is replaying, only the watermark
	// closes minutes — even if the pipeline stalls for a bit.
	live := now.Sub(e.watermark) < 2*time.Minute || now.Sub(e.lastObserve) > 2*time.Minute
	if live {
		if b := now.Add(-e.cfg.Grace - e.cfg.LiveLag); b.After(bound) {
			bound = b
		}
	}
	next := e.lastProcessed + 60
	if e.lastProcessed == 0 {
		next = 0
		for m := range e.aggs {
			if next == 0 || m < next {
				next = m
			}
		}
		if next == 0 {
			e.mu.Unlock()
			return
		}
	}
	if floor := bound.Add(-7*24*time.Hour).Unix() / 60 * 60; next < floor {
		next = floor
	}
	processed := 0
	for next+60 <= bound.Unix() && processed < 20000 {
		agg := e.aggs[next]
		delete(e.aggs, next)
		if agg == nil {
			agg = newMinuteAgg()
		}
		e.processMinute(ctx, next, agg, now)
		e.lastProcessed = next
		next += 60
		processed++
	}
	// drop aggregations for minutes already processed (late lines)
	for m := range e.aggs {
		if m <= e.lastProcessed {
			delete(e.aggs, m)
		}
	}
	e.mu.Unlock()
	if processed > 0 {
		e.refreshSuppressions(ctx)
	}
	e.flush()
}

// expected errors/min for a source at minute m: the larger of the moving baseline and the
// typical value for this hour of day.
func (e *Engine) expectedErrors(src int64, b *EWMA, m int64) float64 {
	exp := b.Mean
	if s, ok := e.seasonal[src].Expected(time.Unix(m, 0).UTC().Hour()); ok && s > exp {
		exp = s
	}
	return exp
}

func (e *Engine) warm(src int64, m int64) bool {
	f, ok := e.firstSeen[src]
	return ok && m-f >= int64(e.cfg.WarmupMinutes*60) && e.srcErr[src] != nil && e.srcErr[src].Samples >= e.cfg.WarmupMinutes
}

func (e *Engine) name(src int64) string {
	if e.lookup.Container != nil {
		if c := e.lookup.Container(src); c != nil {
			return c.Name
		}
	}
	return fmt.Sprintf("source %d", src)
}

func (e *Engine) processMinute(ctx context.Context, m int64, agg *minuteAgg, now time.Time) {
	at := time.Unix(m, 0).UTC()
	recent := now.Sub(at) < 15*time.Minute

	sources := map[int64]bool{}
	for src := range agg.sources {
		sources[src] = true
	}
	for src := range e.srcTotal {
		sources[src] = true
	}
	for src := range sources {
		sm := agg.sources[src]
		if sm == nil {
			sm = &srcMinute{}
		}
		b := e.baseline(e.srcErr, src)
		errs := float64(sm.errors)
		key := KindErrorSpike + ":" + fmt.Sprint(src)
		alpha := 0.05
		if e.warm(src, m) && !e.suppressed[key] {
			exp := e.expectedErrors(src, b, m)
			z := (errs - exp) / math.Max(b.Std(), math.Max(1, math.Sqrt(exp)))
			if errs >= e.cfg.MinErrors && errs >= e.cfg.SpikeRatio*exp+2 && z >= e.cfg.SpikeZ {
				ratio := errs / math.Max(exp, 0.5)
				sev := storage.SeverityMedium
				if ratio >= 8 {
					sev = storage.SeverityHigh
				}
				if ratio >= 25 && errs >= 50 {
					sev = storage.SeverityCritical
				}
				name := e.name(src)
				e.fire(ctx, key, KindErrorSpike, sev, []int64{src}, 0, at,
					fmt.Sprintf("Error spike in %s", name),
					fmt.Sprintf("%s logged %.0f errors in a minute; it normally logs about %.1f.", name, errs, exp),
					errs, exp, sm.samples)
				alpha = 0.005 // keep the spike out of the baseline
			}
		} else if e.suppressed[key] {
			alpha = 0.2 // marked expected: learn the new normal quickly
		}
		if alpha >= 0.2 {
			b.Update(errs, alpha) // expected: adopt the new level as-is
		} else {
			b.UpdateRobust(errs, alpha)
		}

		tb := e.baseline(e.srcTotal, src)
		total := float64(sm.total)
		silentKey := KindSilent + ":" + fmt.Sprint(src)
		act := e.baseline(e.srcActive, src)
		steady := act.Samples >= e.cfg.WarmupMinutes && act.Mean >= 0.9
		if recent && steady && tb.Samples >= e.cfg.WarmupMinutes && tb.Mean >= e.cfg.SilenceMinRate && !e.suppressed[silentKey] {
			if total == 0 {
				e.zeroRun[src]++
			} else {
				e.zeroRun[src] = 0
			}
			running := true
			if e.lookup.Container != nil {
				c := e.lookup.Container(src)
				running = c != nil && (c.State == model.StateRunning || c.State == model.StateRestarting)
			}
			if running && e.zeroRun[src] >= e.cfg.SilenceMinutes {
				name := e.name(src)
				sev := storage.SeverityMedium
				if tb.Mean >= 20 {
					sev = storage.SeverityHigh
				}
				e.fire(ctx, silentKey, KindSilent, sev, []int64{src}, 0, at,
					fmt.Sprintf("%s went silent", name),
					fmt.Sprintf("%s is running but has logged nothing for %d minutes; it normally logs about %.0f lines per minute.", name, e.zeroRun[src], tb.Mean),
					0, tb.Mean, nil)
			}
		}
		if total > 0 || e.zeroRun[src] == 0 {
			tb.UpdateRobust(total, 0.05)
			if total > 0 {
				act.Update(1, 0.05)
			} else {
				act.Update(0, 0.05)
			}
		}
	}

	// Template frequency spikes. Every known template's baseline sees this minute's count,
	// including zero, so rare patterns keep a low baseline.
	for tid := range agg.templates {
		if e.tpl[tid] == nil {
			e.tpl[tid] = &EWMA{}
		}
	}
	for tid, b := range e.tpl {
		tm := agg.templates[tid]
		var cnt float64
		if tm != nil {
			cnt = float64(tm.count)
		}
		key := KindTemplateSpike + ":" + fmt.Sprint(tid)
		alpha := 0.05
		if tm != nil && b.Samples >= e.cfg.WarmupMinutes && !e.suppressed[key] {
			z := b.Z(cnt, math.Max(1, math.Sqrt(b.Mean)))
			if cnt >= e.cfg.TemplateSpikeMin && cnt >= 5*b.Mean+5 && z >= 5 {
				info, _ := e.templateInfo(tid)
				sev := storage.SeverityLow
				switch {
				case info.Level >= model.LevelError:
					sev = storage.SeverityHigh
				case info.Level == model.LevelWarn:
					sev = storage.SeverityMedium
				}
				name := e.name(tm.source)
				e.fire(ctx, key, KindTemplateSpike, sev, []int64{tm.source}, tid, at,
					fmt.Sprintf("Pattern surge in %s", name),
					fmt.Sprintf("“%s” occurred %.0f times in a minute (normally %.1f).", info.Text, cnt, b.Mean),
					cnt, b.Mean, tm.samples)
				alpha = 0.005
			}
		}
		b.UpdateRobust(cnt, alpha)
		if b.Samples > 120 && b.Mean < 0.001 {
			delete(e.tpl, tid) // long-dead template
		}
	}

	// New warning/error patterns once a source has a history.
	for tid, nt := range agg.newTpls {
		if nt.level < model.LevelWarn || !e.warm(nt.source, m) {
			continue
		}
		key := KindNewTemplate + ":" + fmt.Sprint(tid)
		if e.suppressed[key] {
			continue
		}
		info, _ := e.templateInfo(tid)
		sev := storage.SeverityLow
		switch {
		case nt.level >= model.LevelFatal:
			sev = storage.SeverityHigh
		case nt.level >= model.LevelError:
			sev = storage.SeverityMedium
		}
		name := e.name(nt.source)
		cnt := float64(0)
		if tm := agg.templates[tid]; tm != nil {
			cnt = float64(tm.count)
		}
		e.fire(ctx, key, KindNewTemplate, sev, []int64{nt.source}, tid, at,
			fmt.Sprintf("New %s pattern in %s", nt.level, name),
			fmt.Sprintf("First time seen: “%s”", info.Text),
			cnt, 0, []int64{nt.sample})
	}
	// keep new-template anomalies alive while the pattern keeps appearing
	for _, a := range e.active {
		if a.Kind == KindNewTemplate && agg.templates[a.TemplateID] != nil && a.LastSeen.Before(at) {
			a.LastSeen = at
			a.Value += float64(agg.templates[a.TemplateID].count)
			e.save(ctx, a)
		}
	}

	sort.SliceStable(agg.events, func(i, j int) bool { return agg.events[i].TS.Before(agg.events[j].TS) })
	for _, ev := range agg.events {
		e.analyzeEvent(ctx, ev)
	}

	e.endStale(ctx, at)
}

func (e *Engine) templateInfo(id int64) (TemplateInfo, bool) {
	if e.lookup.Template == nil {
		return TemplateInfo{Text: fmt.Sprintf("pattern %d", id)}, false
	}
	return e.lookup.Template(id)
}

func (e *Engine) save(ctx context.Context, a *storage.Anomaly) {
	if err := e.store.SaveAnomaly(ctx, a); err != nil {
		e.log.Warn("anomaly: save", "err", err)
	}
}

func (e *Engine) saveIncident(ctx context.Context, in *storage.Incident) {
	if err := e.store.SaveIncident(ctx, in); err != nil {
		e.log.Warn("anomaly: save incident", "err", err)
	}
}

// fire opens a new anomaly or extends the active one with the same key.
func (e *Engine) fire(ctx context.Context, key, kind string, sev storage.Severity, sources []int64, tid int64, at time.Time,
	title, desc string, value, baseline float64, samples []int64) {
	if a := e.active[key]; a != nil {
		escalated := sev.Rank() > a.Severity.Rank()
		if at.After(a.LastSeen) {
			a.LastSeen = at
		}
		if value > a.Value {
			a.Value, a.Description = value, desc
		}
		if escalated {
			a.Severity = sev
		}
		for _, s := range samples {
			a.Samples = addSample(a.Samples, s)
		}
		e.save(ctx, a)
		if escalated {
			e.pending = append(e.pending, Notification{Type: "anomaly", Action: "updated", Anomaly: copyAnomaly(a)})
			e.touchIncident(ctx, a, at, true)
		}
		return
	}
	a := &storage.Anomaly{
		Key: key, Kind: kind, Severity: sev, Status: storage.StatusOpen, SourceIDs: sources, TemplateID: tid,
		Title: title, Description: desc, Start: at, LastSeen: at, Value: value, Baseline: baseline,
		Samples: append([]int64(nil), samples...),
	}
	e.attachIncident(ctx, a)
	e.save(ctx, a)
	e.active[key] = a
	e.incAnoms[a.IncidentID] = append(e.incAnoms[a.IncidentID], a)
	e.refreshIncident(ctx, e.incidents[a.IncidentID])
	e.pending = append(e.pending, Notification{Type: "anomaly", Action: "opened", Anomaly: copyAnomaly(a)})
}

func copyAnomaly(a *storage.Anomaly) *storage.Anomaly {
	c := *a
	c.SourceIDs = append([]int64(nil), a.SourceIDs...)
	c.Samples = append([]int64(nil), a.Samples...)
	return &c
}

func copyIncident(in *storage.Incident) *storage.Incident {
	c := *in
	c.SourceIDs = append([]int64(nil), in.SourceIDs...)
	return &c
}

// attachIncident joins a recently active open incident or opens a new one.
func (e *Engine) attachIncident(ctx context.Context, a *storage.Anomaly) {
	var best *storage.Incident
	for _, in := range e.incidents {
		if !a.Start.Before(in.Start.Add(-e.cfg.GroupWindow)) && !a.Start.After(in.LastSeen.Add(e.cfg.GroupWindow)) {
			if best == nil || in.LastSeen.After(best.LastSeen) {
				best = in
			}
		}
	}
	if best == nil {
		best = &storage.Incident{Status: storage.StatusOpen, Start: a.Start, LastSeen: a.Start, Severity: a.Severity}
		e.saveIncident(ctx, best)
		e.incidents[best.ID] = best
		e.pending = append(e.pending, Notification{Type: "incident", Action: "opened", Incident: best})
	}
	a.IncidentID = best.ID
}

func (e *Engine) touchIncident(ctx context.Context, a *storage.Anomaly, at time.Time, notify bool) {
	in := e.incidents[a.IncidentID]
	if in == nil {
		return
	}
	before := in.Severity
	if at.After(in.LastSeen) {
		in.LastSeen = at
	}
	e.refreshIncident(ctx, in)
	if notify && in.Severity != before {
		e.pending = append(e.pending, Notification{Type: "incident", Action: "updated", Incident: copyIncident(in)})
	}
}

// refreshIncident recomputes an incident's title, summary, severity and sources.
func (e *Engine) refreshIncident(ctx context.Context, in *storage.Incident) {
	if in == nil {
		return
	}
	list := e.incAnoms[in.ID]
	if len(list) == 0 {
		return
	}
	sorted := append([]*storage.Anomaly(nil), list...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Severity.Rank() != sorted[j].Severity.Rank() {
			return sorted[i].Severity.Rank() > sorted[j].Severity.Rank()
		}
		return sorted[i].Start.Before(sorted[j].Start)
	})
	in.Severity = sorted[0].Severity
	srcs := map[int64]bool{}
	in.SourceIDs = in.SourceIDs[:0]
	for _, a := range list {
		if a.Start.Before(in.Start) {
			in.Start = a.Start
		}
		if a.LastSeen.After(in.LastSeen) {
			in.LastSeen = a.LastSeen
		}
		for _, s := range a.SourceIDs {
			if !srcs[s] {
				srcs[s] = true
				in.SourceIDs = append(in.SourceIDs, s)
			}
		}
	}
	in.Anomalies = len(list)
	in.Title = sorted[0].Title
	if n := len(in.SourceIDs); n > 1 {
		in.Title = fmt.Sprintf("%s · %d services affected", sorted[0].Title, n)
	}
	chrono := append([]*storage.Anomaly(nil), list...)
	sort.SliceStable(chrono, func(i, j int) bool { return chrono[i].Start.Before(chrono[j].Start) })
	var lines []string
	for i, a := range chrono {
		if i == 6 {
			lines = append(lines, fmt.Sprintf("…and %d more signals.", len(chrono)-6))
			break
		}
		lines = append(lines, fmt.Sprintf("%s — %s", a.Start.Format("15:04"), a.Title))
	}
	in.Summary = strings.Join(lines, "\n")
	e.saveIncident(ctx, in)
}

// endStale resolves anomalies that stopped recurring and incidents that went quiet.
func (e *Engine) endStale(ctx context.Context, at time.Time) {
	for key, a := range e.active {
		if at.Sub(a.LastSeen) >= e.cfg.EndAfter {
			a.End = a.LastSeen.Add(time.Minute)
			if a.Status == storage.StatusOpen {
				a.Status = storage.StatusResolved
			}
			e.save(ctx, a)
			delete(e.active, key)
			e.pending = append(e.pending, Notification{Type: "anomaly", Action: "resolved", Anomaly: copyAnomaly(a)})
		}
	}
	for id, in := range e.incidents {
		stillActive := false
		var end time.Time
		for _, a := range e.incAnoms[id] {
			if a.End.IsZero() {
				stillActive = true
			}
			if a.End.After(end) {
				end = a.End
			}
		}
		if !stillActive && at.Sub(in.LastSeen) >= e.cfg.IncidentCloseAfter {
			in.Status = storage.StatusResolved
			in.End = end
			e.saveIncident(ctx, in)
			delete(e.incidents, id)
			delete(e.incAnoms, id)
			e.pending = append(e.pending, Notification{Type: "incident", Action: "resolved", Incident: copyIncident(in)})
		}
	}
}

// RecordEvent persists a container event and queues it for analysis with its minute, so
// crash loops and OOM kills line up with log-based signals (also when replaying history).
func (e *Engine) RecordEvent(ctx context.Context, ev storage.Event) {
	if ev.TS.IsZero() {
		ev.TS = e.now()
	}
	if _, err := e.store.RecordEvent(ctx, ev); err != nil {
		e.log.Warn("anomaly: record event", "err", err)
	}
	e.mu.Lock()
	m := ev.TS.Unix() / 60 * 60
	if e.lastProcessed != 0 && m <= e.lastProcessed {
		e.analyzeEvent(ctx, ev) // its minute is already evaluated
		e.mu.Unlock()
		e.flush()
		return
	}
	agg := e.aggs[m]
	if agg == nil {
		agg = newMinuteAgg()
		e.aggs[m] = agg
	}
	// Events never advance the watermark: their log lines may still be queued in the
	// pipeline, and closing the minute early would drop them.
	agg.events = append(agg.events, ev)
	e.mu.Unlock()
}

// analyzeEvent checks one event for crash loops, OOM kills and crashes. Caller holds e.mu.
func (e *Engine) analyzeEvent(ctx context.Context, ev storage.Event) {
	at := ev.TS.UTC().Truncate(time.Minute)
	name := e.name(ev.SourceID)
	src := []int64{ev.SourceID}
	switch ev.Kind {
	case storage.EventStop:
		e.lastStop[ev.SourceID] = ev.TS
	case storage.EventOOM:
		// One OOM kill that the container recovers from is high; repeated kills escalate the
		// incident through the restart-loop detector.
		e.fire(ctx, fmt.Sprintf("%s:%d:%d", KindOOM, ev.SourceID, at.Unix()), KindOOM, storage.SeverityHigh, src, 0, at,
			fmt.Sprintf("%s was OOM-killed", name), fmt.Sprintf("The kernel killed %s for exceeding its memory limit.", name), 1, 0, nil)
	case storage.EventRestart, storage.EventDie:
		userStop := ev.Kind == storage.EventDie && ev.TS.Sub(e.lastStop[ev.SourceID]) < 30*time.Second
		if ev.Kind == storage.EventDie && (ev.ExitCode == 0 || userStop) {
			return
		}
		list := append(e.restarts[ev.SourceID], ev.TS)
		cut := ev.TS.Add(-e.cfg.RestartWindow)
		kept := list[:0]
		for _, t := range list {
			if t.After(cut) {
				kept = append(kept, t)
			}
		}
		e.restarts[ev.SourceID] = kept
		loopKey := KindRestartLoop + ":" + fmt.Sprint(ev.SourceID)
		switch {
		case len(kept) >= e.cfg.RestartCount && !e.suppressed[loopKey]:
			sev := storage.SeverityHigh
			if len(kept) >= 2*e.cfg.RestartCount {
				sev = storage.SeverityCritical
			}
			e.fire(ctx, loopKey, KindRestartLoop, sev, src, 0, at,
				fmt.Sprintf("%s is crash-looping", name),
				fmt.Sprintf("%s restarted %d times in %s (last exit code %d).", name, len(kept), e.cfg.RestartWindow, ev.ExitCode),
				float64(len(kept)), 0, nil)
		case ev.Kind == storage.EventDie && e.active[loopKey] == nil:
			sev := storage.SeverityMedium
			if ev.ExitCode == 137 {
				sev = storage.SeverityHigh
			}
			key := fmt.Sprintf("%s:%d:%d", KindCrash, ev.SourceID, at.Unix())
			if !e.suppressed[KindCrash+":"+fmt.Sprint(ev.SourceID)] {
				e.fire(ctx, key, KindCrash, sev, src, 0, at,
					fmt.Sprintf("%s exited unexpectedly", name),
					fmt.Sprintf("%s exited with code %d.", name, ev.ExitCode), float64(ev.ExitCode), 0, nil)
			}
		}
	}
}

// MarkExpected marks an anomaly as expected and suppresses its condition until `until`
// (zero = forever). Spike baselines then adapt to the new level.
func (e *Engine) MarkExpected(ctx context.Context, id int64, until time.Time, note string) (*storage.Anomaly, error) {
	a, err := e.store.GetAnomaly(ctx, id)
	if err != nil {
		return nil, err
	}
	key := suppressionKey(a)
	if err := e.store.AddSuppression(ctx, &storage.Suppression{Key: key, Until: until, Note: note}); err != nil {
		return nil, err
	}
	e.mu.Lock()
	e.suppressed[key] = true
	if act := e.active[a.Key]; act != nil {
		a = act
		delete(e.active, a.Key)
	}
	a.Status = storage.StatusExpected
	if a.End.IsZero() {
		a.End = a.LastSeen.Add(time.Minute)
	}
	e.save(ctx, a)
	e.pending = append(e.pending, Notification{Type: "anomaly", Action: "resolved", Anomaly: copyAnomaly(a)})
	e.mu.Unlock()
	e.flush()
	return a, nil
}

// suppressionKey generalises point-in-time keys (OOM, crash) to the source.
func suppressionKey(a *storage.Anomaly) string {
	if a.Kind == KindOOM || a.Kind == KindCrash {
		if len(a.SourceIDs) > 0 {
			return fmt.Sprintf("%s:%d", a.Kind, a.SourceIDs[0])
		}
	}
	return a.Key
}

// ResolveAnomaly closes an anomaly manually.
func (e *Engine) ResolveAnomaly(ctx context.Context, id int64) (*storage.Anomaly, error) {
	a, err := e.store.GetAnomaly(ctx, id)
	if err != nil {
		return nil, err
	}
	e.mu.Lock()
	if act := e.active[a.Key]; act != nil && act.ID == id {
		a = act
		delete(e.active, a.Key)
	}
	a.Status = storage.StatusResolved
	if a.End.IsZero() {
		a.End = e.now().UTC()
	}
	e.save(ctx, a)
	e.pending = append(e.pending, Notification{Type: "anomaly", Action: "resolved", Anomaly: copyAnomaly(a)})
	e.mu.Unlock()
	e.flush()
	return a, nil
}

// ResolveIncident closes an incident and its open anomalies.
func (e *Engine) ResolveIncident(ctx context.Context, id int64) (*storage.Incident, error) {
	in, err := e.store.GetIncident(ctx, id)
	if err != nil {
		return nil, err
	}
	now := e.now().UTC()
	e.mu.Lock()
	if open := e.incidents[id]; open != nil {
		in = open
	}
	for _, a := range e.incAnoms[id] {
		if a.End.IsZero() {
			a.End = now
			a.Status = storage.StatusResolved
			e.save(ctx, a)
			delete(e.active, a.Key)
		}
	}
	in.Status = storage.StatusResolved
	if in.End.IsZero() {
		in.End = now
	}
	e.saveIncident(ctx, in)
	delete(e.incidents, id)
	delete(e.incAnoms, id)
	e.pending = append(e.pending, Notification{Type: "incident", Action: "resolved", Incident: copyIncident(in)})
	e.mu.Unlock()
	e.flush()
	return in, nil
}

// ActiveIncidents returns copies of open incidents.
func (e *Engine) ActiveIncidents() []storage.Incident {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]storage.Incident, 0, len(e.incidents))
	for _, in := range e.incidents {
		out = append(out, *copyIncident(in))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Start.After(out[j].Start) })
	return out
}
