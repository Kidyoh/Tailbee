package api

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/kidyoh/tailbee/internal/alerts"
	"github.com/kidyoh/tailbee/internal/anomaly"
	"github.com/kidyoh/tailbee/internal/model"
	"github.com/kidyoh/tailbee/internal/storage"
	"github.com/kidyoh/tailbee/internal/storage/query"
)

// IntelStore is the persistence behind patterns, anomalies, incidents and alerting.
type IntelStore interface {
	TemplateCounts(ctx context.Context, req storage.TemplateCountsRequest) (*storage.TemplateCounts, error)
	Events(ctx context.Context, q storage.EventQuery) ([]storage.Event, error)
	Anomalies(ctx context.Context, q storage.AnomalyQuery) ([]storage.Anomaly, error)
	Incidents(ctx context.Context, q storage.IncidentQuery) ([]storage.Incident, error)
	GetIncident(ctx context.Context, id int64) (*storage.Incident, error)
	Channels(ctx context.Context) ([]storage.Channel, error)
	SaveChannel(ctx context.Context, c *storage.Channel) error
	DeleteChannel(ctx context.Context, id int64) error
	Rules(ctx context.Context) ([]storage.AlertRule, error)
	SaveRule(ctx context.Context, r *storage.AlertRule) error
	DeleteRule(ctx context.Context, id int64) error
	AlertEvents(ctx context.Context, from, to time.Time, ruleID int64, limit int) ([]storage.AlertEvent, error)
}

// ---- live notifications for SSE ----

type notifier struct {
	mu   sync.Mutex
	subs map[chan anomaly.Notification]struct{}
}

func newNotifier() *notifier { return &notifier{subs: map[chan anomaly.Notification]struct{}{}} }

func (n *notifier) publish(x anomaly.Notification) {
	n.mu.Lock()
	defer n.mu.Unlock()
	for ch := range n.subs {
		select {
		case ch <- x:
		default:
		}
	}
}

func (n *notifier) subscribe() (chan anomaly.Notification, func()) {
	ch := make(chan anomaly.Notification, 32)
	n.mu.Lock()
	n.subs[ch] = struct{}{}
	n.mu.Unlock()
	return ch, func() {
		n.mu.Lock()
		delete(n.subs, ch)
		n.mu.Unlock()
	}
}

// ---- views ----

// Template is a mined log pattern with counts for the requested range.
type Template struct {
	ID        int64     `json:"id"`
	SourceID  int64     `json:"sourceId"`
	Container string    `json:"container"`
	Text      string    `json:"text"`
	Level     string    `json:"level" enum:"unknown,trace,debug,info,warn,error,fatal"`
	Count     int64     `json:"count" doc:"Lines in the requested range"`
	Total     int64     `json:"total" doc:"Lines since first seen"`
	FirstSeen time.Time `json:"firstSeen"`
	LastSeen  time.Time `json:"lastSeen"`
	Example   string    `json:"example"`
	IsNew     bool      `json:"isNew" doc:"First seen inside the requested range"`
	Trend     []int64   `json:"trend" doc:"Counts per bucket over the range"`
}

// Anomaly enriches a stored anomaly with names.
type Anomaly struct {
	storage.Anomaly
	Containers   []string `json:"containers"`
	TemplateText string   `json:"templateText,omitempty"`
	Ongoing      bool     `json:"ongoing"`
}

// Incident enriches a stored incident with names.
type Incident struct {
	storage.Incident
	Containers []string `json:"containers"`
	Ongoing    bool     `json:"ongoing"`
}

// Event enriches a container event with its name.
type Event struct {
	storage.Event
	Container string `json:"container"`
}

func (s *Server) names(ids []int64) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, s.containerName(id))
	}
	return out
}

func (s *Server) anomalyView(a storage.Anomaly) Anomaly {
	v := Anomaly{Anomaly: a, Containers: s.names(a.SourceIDs), Ongoing: a.End.IsZero()}
	if v.SourceIDs == nil {
		v.SourceIDs = []int64{}
	}
	if v.Samples == nil {
		v.Samples = []int64{}
	}
	if a.TemplateID != 0 && s.Templates != nil {
		if t, ok := s.Templates.Miner.Get(a.TemplateID); ok {
			v.TemplateText = t.Text()
		}
	}
	return v
}

func (s *Server) incidentView(in storage.Incident) Incident {
	v := Incident{Incident: in, Containers: s.names(in.SourceIDs), Ongoing: in.End.IsZero()}
	if v.SourceIDs == nil {
		v.SourceIDs = []int64{}
	}
	return v
}

// sourceFilter resolves the container/project/service/image/host filters of q to IDs.
// Returns nil (no filter) when q has none; an empty non-nil slice when nothing matches.
func (s *Server) sourceFilter(q string) ([]int64, error) {
	pq, err := s.parseQuery(q)
	if err != nil {
		return nil, err
	}
	var filters []query.Filter
	for _, f := range pq.Filters {
		if query.IsSourceFilter(f.Key) {
			filters = append(filters, f)
		}
	}
	if len(filters) == 0 {
		return nil, nil
	}
	ids := []int64{}
	seen := map[int64]bool{}
	all := append(s.Registry.List(), s.Store.Sources()...)
	for i := range all {
		c := &all[i]
		if seen[c.SourceID] {
			continue
		}
		ok := true
		for j := range filters {
			if query.MatchContainer(&filters[j], c) == filters[j].Negate {
				ok = false
				break
			}
		}
		if ok {
			seen[c.SourceID] = true
			ids = append(ids, c.SourceID)
		}
	}
	return ids, nil
}

func requireIntel(s *Server) error {
	if s.Intel == nil || s.Templates == nil {
		return huma.Error503ServiceUnavailable("intelligence features are not enabled")
	}
	return nil
}

// ---- patterns ----

type TemplatesOutput struct {
	Body struct {
		From      time.Time  `json:"from"`
		StepMs    int64      `json:"stepMs"`
		Templates []Template `json:"templates"`
		Total     int64      `json:"total" doc:"Lines in range across all returned templates"`
	}
}

type CompareItem struct {
	Template
	CountA int64   `json:"countA"`
	CountB int64   `json:"countB"`
	RateA  float64 `json:"rateA" doc:"Lines per minute in window A"`
	RateB  float64 `json:"rateB" doc:"Lines per minute in window B"`
	Change string  `json:"change" enum:"appeared,disappeared,grew,shrank,steady"`
}

type CompareOutput struct {
	Body struct {
		Items []CompareItem `json:"items"`
	}
}

type TemplateOutput struct {
	Body struct {
		Template Template  `json:"template"`
		From     time.Time `json:"from"`
		StepMs   int64     `json:"stepMs"`
	}
}

func (s *Server) templateView(id int64, counts *storage.TemplateCounts, from, to time.Time) (Template, bool) {
	t, ok := s.Templates.Miner.Get(id)
	if !ok {
		return Template{}, false
	}
	v := Template{
		ID: t.ID, SourceID: t.SourceID, Container: s.containerName(t.SourceID), Text: t.Text(), Level: t.Level.String(),
		Total: t.Count, FirstSeen: t.FirstSeen, LastSeen: t.LastSeen, Example: t.Example,
		IsNew: !t.FirstSeen.Before(from) && t.FirstSeen.Before(to), Trend: []int64{},
	}
	if counts != nil {
		v.Count = counts.Totals[id]
		if tr := counts.Series[id]; tr != nil {
			v.Trend = tr
		} else {
			v.Trend = make([]int64, counts.Buckets)
		}
	}
	return v, true
}

func (s *Server) registerPatterns(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "listTemplates", Method: http.MethodGet, Path: "/api/v1/templates", Tags: []string{"patterns"},
		Summary: "Log templates (patterns) with counts and trends over a range", Description: "Defaults to the last hour. q may contain container/project/service/image/host filters.",
	}, func(ctx context.Context, in *struct {
		Q        string    `query:"q"`
		From     time.Time `query:"from"`
		To       time.Time `query:"to"`
		Buckets  int       `query:"buckets" default:"24" minimum:"1" maximum:"200"`
		Limit    int       `query:"limit" default:"200" minimum:"1" maximum:"2000"`
		MinLevel string    `query:"minLevel" default:"unknown" enum:"unknown,trace,debug,info,warn,error,fatal"`
	}) (*TemplatesOutput, error) {
		if err := requireIntel(s); err != nil {
			return nil, err
		}
		from, to := s.defaultRange(in.From, in.To, time.Hour)
		srcs, err := s.sourceFilter(in.Q)
		if err != nil {
			return nil, err
		}
		out := &TemplatesOutput{}
		out.Body.Templates = []Template{}
		if srcs != nil && len(srcs) == 0 {
			out.Body.From = from
			return out, nil
		}
		counts, err := s.Intel.TemplateCounts(ctx, storage.TemplateCountsRequest{From: from, To: to, Buckets: in.Buckets, SourceIDs: srcs})
		if err != nil {
			return nil, huma.Error400BadRequest(err.Error())
		}
		minLevel, _ := model.ParseLevel(in.MinLevel)
		for id := range counts.Totals {
			v, ok := s.templateView(id, counts, from, to)
			if !ok {
				continue
			}
			if lvl, _ := model.ParseLevel(v.Level); lvl < minLevel {
				continue
			}
			out.Body.Templates = append(out.Body.Templates, v)
			out.Body.Total += v.Count
		}
		sort.Slice(out.Body.Templates, func(i, j int) bool {
			a, b := out.Body.Templates[i], out.Body.Templates[j]
			if a.Count != b.Count {
				return a.Count > b.Count
			}
			return a.ID < b.ID
		})
		if len(out.Body.Templates) > in.Limit {
			out.Body.Templates = out.Body.Templates[:in.Limit]
		}
		out.Body.From = counts.From
		out.Body.StepMs = counts.Step.Milliseconds()
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "getTemplate", Method: http.MethodGet, Path: "/api/v1/templates/{id}", Tags: []string{"patterns"},
		Summary: "One template with its trend",
	}, func(ctx context.Context, in *struct {
		ID      int64     `path:"id"`
		From    time.Time `query:"from"`
		To      time.Time `query:"to"`
		Buckets int       `query:"buckets" default:"60" minimum:"1" maximum:"500"`
	}) (*TemplateOutput, error) {
		if err := requireIntel(s); err != nil {
			return nil, err
		}
		from, to := s.defaultRange(in.From, in.To, time.Hour)
		counts, err := s.Intel.TemplateCounts(ctx, storage.TemplateCountsRequest{From: from, To: to, Buckets: in.Buckets, TemplateIDs: []int64{in.ID}})
		if err != nil {
			return nil, huma.Error400BadRequest(err.Error())
		}
		v, ok := s.templateView(in.ID, counts, from, to)
		if !ok {
			return nil, huma.Error404NotFound("template not found")
		}
		out := &TemplateOutput{}
		out.Body.Template, out.Body.From, out.Body.StepMs = v, counts.From, counts.Step.Milliseconds()
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "compareTemplates", Method: http.MethodGet, Path: "/api/v1/templates/compare", Tags: []string{"patterns"},
		Summary: "Compare template frequencies between two windows", Description: "Rates are per minute so windows of different length compare fairly.",
	}, func(ctx context.Context, in *struct {
		Q     string    `query:"q"`
		AFrom time.Time `query:"aFrom" required:"true"`
		ATo   time.Time `query:"aTo" required:"true"`
		BFrom time.Time `query:"bFrom" required:"true"`
		BTo   time.Time `query:"bTo" required:"true"`
		Limit int       `query:"limit" default:"200" minimum:"1" maximum:"2000"`
	}) (*CompareOutput, error) {
		if err := requireIntel(s); err != nil {
			return nil, err
		}
		if !in.ATo.After(in.AFrom) || !in.BTo.After(in.BFrom) {
			return nil, huma.Error400BadRequest("each window needs from < to")
		}
		srcs, err := s.sourceFilter(in.Q)
		if err != nil {
			return nil, err
		}
		out := &CompareOutput{}
		out.Body.Items = []CompareItem{}
		if srcs != nil && len(srcs) == 0 {
			return out, nil
		}
		a, err := s.Intel.TemplateCounts(ctx, storage.TemplateCountsRequest{From: in.AFrom, To: in.ATo, Buckets: 1, SourceIDs: srcs})
		if err != nil {
			return nil, huma.Error400BadRequest(err.Error())
		}
		b, err := s.Intel.TemplateCounts(ctx, storage.TemplateCountsRequest{From: in.BFrom, To: in.BTo, Buckets: 24, SourceIDs: srcs})
		if err != nil {
			return nil, huma.Error400BadRequest(err.Error())
		}
		minsA, minsB := in.ATo.Sub(in.AFrom).Minutes(), in.BTo.Sub(in.BFrom).Minutes()
		ids := map[int64]bool{}
		for id := range a.Totals {
			ids[id] = true
		}
		for id := range b.Totals {
			ids[id] = true
		}
		for id := range ids {
			v, ok := s.templateView(id, b, in.BFrom, in.BTo)
			if !ok {
				continue
			}
			it := CompareItem{Template: v, CountA: a.Totals[id], CountB: b.Totals[id]}
			it.RateA, it.RateB = float64(it.CountA)/minsA, float64(it.CountB)/minsB
			switch {
			case it.CountA == 0 && it.CountB > 0:
				it.Change = "appeared"
			case it.CountB == 0 && it.CountA > 0:
				it.Change = "disappeared"
			case it.RateB > it.RateA*1.5 && it.CountB-it.CountA >= 3:
				it.Change = "grew"
			case it.RateB < it.RateA/1.5 && it.CountA-it.CountB >= 3:
				it.Change = "shrank"
			default:
				it.Change = "steady"
			}
			out.Body.Items = append(out.Body.Items, it)
		}
		rank := map[string]int{"appeared": 0, "grew": 1, "disappeared": 2, "shrank": 3, "steady": 4}
		sort.Slice(out.Body.Items, func(i, j int) bool {
			x, y := out.Body.Items[i], out.Body.Items[j]
			if rank[x.Change] != rank[y.Change] {
				return rank[x.Change] < rank[y.Change]
			}
			dx, dy := x.RateB-x.RateA, y.RateB-y.RateA
			if dx < 0 {
				dx = -dx
			}
			if dy < 0 {
				dy = -dy
			}
			return dx > dy
		})
		if len(out.Body.Items) > in.Limit {
			out.Body.Items = out.Body.Items[:in.Limit]
		}
		return out, nil
	})
}

// ---- anomalies & incidents ----

type AnomaliesOutput struct{ Body []Anomaly }
type AnomalyOutput struct{ Body Anomaly }
type IncidentsOutput struct{ Body []Incident }
type IncidentOutput struct{ Body Incident }
type EventsOutput struct{ Body []Event }

type IncidentDetailOutput struct {
	Body struct {
		Incident  Incident  `json:"incident"`
		Anomalies []Anomaly `json:"anomalies"`
		Events    []Event   `json:"events" doc:"Container events from 15 minutes before the incident until it ended"`
		From      time.Time `json:"from" doc:"Suggested chart range start"`
		To        time.Time `json:"to" doc:"Suggested chart range end"`
	}
}

func splitStatus(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, ",")
}

func (s *Server) eventViews(evs []storage.Event) []Event {
	out := make([]Event, len(evs))
	for i, e := range evs {
		out[i] = Event{Event: e, Container: s.containerName(e.SourceID)}
	}
	return out
}

func (s *Server) registerAnomalies(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "listAnomalies", Method: http.MethodGet, Path: "/api/v1/anomalies", Tags: []string{"anomalies"},
		Summary: "Anomalies overlapping a range (default last 24h)",
	}, func(ctx context.Context, in *struct {
		From   time.Time `query:"from"`
		To     time.Time `query:"to"`
		Status string    `query:"status" doc:"Comma-separated: open,resolved,expected"`
		Limit  int       `query:"limit" default:"500" minimum:"1" maximum:"5000"`
	}) (*AnomaliesOutput, error) {
		if s.Intel == nil {
			return &AnomaliesOutput{Body: []Anomaly{}}, nil
		}
		from, to := s.defaultRange(in.From, in.To, 24*time.Hour)
		list, err := s.Intel.Anomalies(ctx, storage.AnomalyQuery{From: from, To: to, Status: splitStatus(in.Status), Limit: in.Limit})
		if err != nil {
			return nil, err
		}
		out := &AnomaliesOutput{Body: make([]Anomaly, len(list))}
		for i, a := range list {
			out.Body[i] = s.anomalyView(a)
		}
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "markAnomalyExpected", Method: http.MethodPost, Path: "/api/v1/anomalies/{id}/expected", Tags: []string{"anomalies"},
		Summary: "Mark an anomaly as expected", Description: "Suppresses this condition (for a duration, or forever) and lets baselines adapt.",
	}, func(ctx context.Context, in *struct {
		ID   int64 `path:"id"`
		Body struct {
			For  string `json:"for,omitempty" doc:"How long to suppress (e.g. 24h, 7d); empty = forever"`
			Note string `json:"note,omitempty" maxLength:"500"`
		}
	}) (*AnomalyOutput, error) {
		if s.Engine == nil {
			return nil, huma.Error503ServiceUnavailable("anomaly detection is not enabled")
		}
		var until time.Time
		if in.Body.For != "" {
			d, err := query.ParseDuration(in.Body.For)
			if err != nil || d <= 0 {
				return nil, huma.Error400BadRequest("invalid duration")
			}
			until = s.Now().Add(d)
		}
		a, err := s.Engine.MarkExpected(ctx, in.ID, until, in.Body.Note)
		if errors.Is(err, storage.ErrNotFound) {
			return nil, huma.Error404NotFound("anomaly not found")
		}
		if err != nil {
			return nil, err
		}
		return &AnomalyOutput{Body: s.anomalyView(*a)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "resolveAnomaly", Method: http.MethodPost, Path: "/api/v1/anomalies/{id}/resolve", Tags: []string{"anomalies"},
		Summary: "Resolve an anomaly",
	}, func(ctx context.Context, in *struct {
		ID int64 `path:"id"`
	}) (*AnomalyOutput, error) {
		if s.Engine == nil {
			return nil, huma.Error503ServiceUnavailable("anomaly detection is not enabled")
		}
		a, err := s.Engine.ResolveAnomaly(ctx, in.ID)
		if errors.Is(err, storage.ErrNotFound) {
			return nil, huma.Error404NotFound("anomaly not found")
		}
		if err != nil {
			return nil, err
		}
		return &AnomalyOutput{Body: s.anomalyView(*a)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "listIncidents", Method: http.MethodGet, Path: "/api/v1/incidents", Tags: []string{"anomalies"},
		Summary: "Incidents overlapping a range (default last 24h)",
	}, func(ctx context.Context, in *struct {
		From   time.Time `query:"from"`
		To     time.Time `query:"to"`
		Status string    `query:"status"`
		Limit  int       `query:"limit" default:"200" minimum:"1" maximum:"2000"`
	}) (*IncidentsOutput, error) {
		if s.Intel == nil {
			return &IncidentsOutput{Body: []Incident{}}, nil
		}
		from, to := s.defaultRange(in.From, in.To, 24*time.Hour)
		list, err := s.Intel.Incidents(ctx, storage.IncidentQuery{From: from, To: to, Status: splitStatus(in.Status), Limit: in.Limit})
		if err != nil {
			return nil, err
		}
		out := &IncidentsOutput{Body: []Incident{}}
		for _, x := range list {
			if x.Title == "" {
				continue // created but not yet populated
			}
			out.Body = append(out.Body, s.incidentView(x))
		}
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "getIncident", Method: http.MethodGet, Path: "/api/v1/incidents/{id}", Tags: []string{"anomalies"},
		Summary: "Incident with its anomalies and the container events around it",
	}, func(ctx context.Context, in *struct {
		ID int64 `path:"id"`
	}) (*IncidentDetailOutput, error) {
		if s.Intel == nil {
			return nil, huma.Error404NotFound("incident not found")
		}
		inc, err := s.Intel.GetIncident(ctx, in.ID)
		if errors.Is(err, storage.ErrNotFound) {
			return nil, huma.Error404NotFound("incident not found")
		}
		if err != nil {
			return nil, err
		}
		anoms, err := s.Intel.Anomalies(ctx, storage.AnomalyQuery{IncidentID: in.ID})
		if err != nil {
			return nil, err
		}
		end := inc.End
		if end.IsZero() {
			end = s.Now()
		}
		from, to := inc.Start.Add(-15*time.Minute), end.Add(5*time.Minute)
		if now := s.Now(); to.After(now) {
			to = now
		}
		evs, err := s.Intel.Events(ctx, storage.EventQuery{From: from, To: to, Limit: 500})
		if err != nil {
			return nil, err
		}
		affected := map[int64]bool{}
		for _, id := range inc.SourceIDs {
			affected[id] = true
		}
		var relevant []storage.Event
		for _, e := range evs {
			// deploys anywhere are relevant ("what changed?"); other events only for affected containers
			if affected[e.SourceID] || e.Kind == storage.EventDeploy {
				relevant = append(relevant, e)
			}
		}
		sort.Slice(relevant, func(i, j int) bool { return relevant[i].TS.Before(relevant[j].TS) })
		sort.Slice(anoms, func(i, j int) bool { return anoms[i].Start.Before(anoms[j].Start) })
		out := &IncidentDetailOutput{}
		out.Body.Incident = s.incidentView(*inc)
		out.Body.Anomalies = make([]Anomaly, len(anoms))
		for i, a := range anoms {
			out.Body.Anomalies[i] = s.anomalyView(a)
		}
		out.Body.Events = s.eventViews(relevant)
		out.Body.From, out.Body.To = from, to
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "resolveIncident", Method: http.MethodPost, Path: "/api/v1/incidents/{id}/resolve", Tags: []string{"anomalies"},
		Summary: "Resolve an incident and its open anomalies",
	}, func(ctx context.Context, in *struct {
		ID int64 `path:"id"`
	}) (*IncidentOutput, error) {
		if s.Engine == nil {
			return nil, huma.Error503ServiceUnavailable("anomaly detection is not enabled")
		}
		inc, err := s.Engine.ResolveIncident(ctx, in.ID)
		if errors.Is(err, storage.ErrNotFound) {
			return nil, huma.Error404NotFound("incident not found")
		}
		if err != nil {
			return nil, err
		}
		return &IncidentOutput{Body: s.incidentView(*inc)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "listEvents", Method: http.MethodGet, Path: "/api/v1/events", Tags: []string{"anomalies"},
		Summary: "Container lifecycle events (starts, exits, restarts, OOM kills, deploys)",
	}, func(ctx context.Context, in *struct {
		Q     string    `query:"q" doc:"Container filters, e.g. container:api"`
		From  time.Time `query:"from"`
		To    time.Time `query:"to"`
		Kind  string    `query:"kind" doc:"Comma-separated kinds"`
		Limit int       `query:"limit" default:"500" minimum:"1" maximum:"5000"`
	}) (*EventsOutput, error) {
		if s.Intel == nil {
			return &EventsOutput{Body: []Event{}}, nil
		}
		from, to := s.defaultRange(in.From, in.To, 24*time.Hour)
		srcs, err := s.sourceFilter(in.Q)
		if err != nil {
			return nil, err
		}
		if srcs != nil && len(srcs) == 0 {
			return &EventsOutput{Body: []Event{}}, nil
		}
		evs, err := s.Intel.Events(ctx, storage.EventQuery{From: from, To: to, SourceIDs: srcs, Kinds: splitStatus(in.Kind), Limit: in.Limit})
		if err != nil {
			return nil, err
		}
		return &EventsOutput{Body: s.eventViews(evs)}, nil
	})
}

// ---- alerting ----

type ChannelInput struct {
	Name    string            `json:"name" minLength:"1" maxLength:"100"`
	Type    string            `json:"type" enum:"slack,teams,discord,telegram,email,webhook"`
	Config  map[string]string `json:"config"`
	Enabled bool              `json:"enabled"`
}

type RuleInput struct {
	Name        string           `json:"name" minLength:"1" maxLength:"120"`
	Kind        string           `json:"kind" enum:"query,anomaly"`
	Query       string           `json:"query,omitempty"`
	Comparator  string           `json:"comparator,omitempty" enum:">,>=,<,<="`
	Threshold   float64          `json:"threshold" required:"false"`
	WindowSec   int              `json:"windowSec,omitempty" minimum:"0" maximum:"86400"`
	MinSeverity storage.Severity `json:"minSeverity,omitempty" enum:"low,medium,high,critical"`
	Severity    storage.Severity `json:"severity,omitempty" enum:"low,medium,high,critical"`
	ChannelIDs  []int64          `json:"channelIds" required:"false"`
	CooldownSec int              `json:"cooldownSec,omitempty" minimum:"0" maximum:"604800"`
	QuietStart  string           `json:"quietStart,omitempty" pattern:"^([01]\\d|2[0-3]):[0-5]\\d$"`
	QuietEnd    string           `json:"quietEnd,omitempty" pattern:"^([01]\\d|2[0-3]):[0-5]\\d$"`
	QuietTZ     string           `json:"quietTz,omitempty"`
	Enabled     bool             `json:"enabled" required:"false"`
}

type ChannelsOutput struct{ Body []storage.Channel }
type ChannelOutput struct{ Body storage.Channel }
type RulesOutput struct{ Body []storage.AlertRule }
type RuleOutput struct{ Body storage.AlertRule }
type HistoryOutput struct{ Body []storage.AlertEvent }
type ChannelTypesOutput struct{ Body []alerts.ChannelSpec }
type PreviewOutput struct{ Body alerts.Preview }
type TestOutput struct {
	Body struct {
		OK    bool   `json:"ok"`
		Error string `json:"error,omitempty"`
	}
}

func (s *Server) ruleFromInput(in RuleInput) (storage.AlertRule, error) {
	r := storage.AlertRule{Name: strings.TrimSpace(in.Name), Kind: in.Kind, Query: in.Query, Comparator: in.Comparator, Threshold: in.Threshold,
		WindowSec: in.WindowSec, MinSeverity: in.MinSeverity, Severity: in.Severity, ChannelIDs: in.ChannelIDs, CooldownSec: in.CooldownSec,
		QuietStart: in.QuietStart, QuietEnd: in.QuietEnd, QuietTZ: in.QuietTZ, Enabled: in.Enabled}
	if r.ChannelIDs == nil {
		r.ChannelIDs = []int64{}
	}
	if r.Kind == "query" {
		if _, err := s.parseQuery(r.Query); err != nil {
			return r, err
		}
		if r.Comparator == "" {
			r.Comparator = ">"
		}
		if r.WindowSec <= 0 {
			r.WindowSec = 300
		}
		if r.Severity == "" {
			r.Severity = storage.SeverityMedium
		}
	} else if r.MinSeverity == "" {
		r.MinSeverity = storage.SeverityHigh
	}
	if r.CooldownSec <= 0 {
		r.CooldownSec = 900
	}
	if r.QuietTZ != "" {
		if _, err := time.LoadLocation(r.QuietTZ); err != nil {
			return r, huma.Error400BadRequest("unknown time zone " + r.QuietTZ)
		}
	}
	return r, nil
}

func (s *Server) registerAlerts(api huma.API) {
	need := func() error {
		if s.Intel == nil || s.Alerts == nil {
			return huma.Error503ServiceUnavailable("alerting is not enabled")
		}
		return nil
	}

	huma.Register(api, huma.Operation{OperationID: "listChannelTypes", Method: http.MethodGet, Path: "/api/v1/alerts/channel-types", Tags: []string{"alerts"},
		Summary: "Supported channel types and their settings"},
		func(ctx context.Context, _ *struct{}) (*ChannelTypesOutput, error) {
			return &ChannelTypesOutput{Body: alerts.Specs}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "listChannels", Method: http.MethodGet, Path: "/api/v1/alerts/channels", Tags: []string{"alerts"},
		Summary: "Alert channels (secrets masked)"},
		func(ctx context.Context, _ *struct{}) (*ChannelsOutput, error) {
			if err := need(); err != nil {
				return nil, err
			}
			list, err := s.Intel.Channels(ctx)
			if err != nil {
				return nil, err
			}
			for i := range list {
				list[i] = alerts.Masked(list[i])
			}
			return &ChannelsOutput{Body: list}, nil
		})

	saveChannel := func(ctx context.Context, id int64, in ChannelInput) (*ChannelOutput, error) {
		if err := need(); err != nil {
			return nil, err
		}
		c := storage.Channel{ID: id, Name: strings.TrimSpace(in.Name), Type: in.Type, Config: in.Config, Enabled: in.Enabled}
		if c.Config == nil {
			c.Config = map[string]string{}
		}
		if id != 0 {
			// keep stored secrets when the client sends back the mask
			list, err := s.Intel.Channels(ctx)
			if err != nil {
				return nil, err
			}
			found := false
			for _, old := range list {
				if old.ID == id {
					found = true
					c.CreatedAt = old.CreatedAt
					for k, v := range c.Config {
						if v == alerts.MaskSecret {
							c.Config[k] = old.Config[k]
						}
					}
				}
			}
			if !found {
				return nil, huma.Error404NotFound("channel not found")
			}
		}
		if err := alerts.Validate(c); err != nil {
			return nil, huma.Error400BadRequest(err.Error())
		}
		if err := s.Intel.SaveChannel(ctx, &c); err != nil {
			return nil, err
		}
		return &ChannelOutput{Body: alerts.Masked(c)}, nil
	}
	huma.Register(api, huma.Operation{OperationID: "createChannel", Method: http.MethodPost, Path: "/api/v1/alerts/channels", Tags: []string{"alerts"},
		Summary: "Create a channel", DefaultStatus: http.StatusCreated},
		func(ctx context.Context, in *struct{ Body ChannelInput }) (*ChannelOutput, error) {
			return saveChannel(ctx, 0, in.Body)
		})
	huma.Register(api, huma.Operation{OperationID: "updateChannel", Method: http.MethodPut, Path: "/api/v1/alerts/channels/{id}", Tags: []string{"alerts"},
		Summary: "Update a channel"},
		func(ctx context.Context, in *struct {
			ID   int64 `path:"id"`
			Body ChannelInput
		}) (*ChannelOutput, error) {
			return saveChannel(ctx, in.ID, in.Body)
		})
	huma.Register(api, huma.Operation{OperationID: "deleteChannel", Method: http.MethodDelete, Path: "/api/v1/alerts/channels/{id}", Tags: []string{"alerts"},
		Summary: "Delete a channel", DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, in *struct {
			ID int64 `path:"id"`
		}) (*struct{}, error) {
			if err := need(); err != nil {
				return nil, err
			}
			if err := s.Intel.DeleteChannel(ctx, in.ID); errors.Is(err, storage.ErrNotFound) {
				return nil, huma.Error404NotFound("channel not found")
			} else if err != nil {
				return nil, err
			}
			return nil, nil
		})
	huma.Register(api, huma.Operation{OperationID: "testChannel", Method: http.MethodPost, Path: "/api/v1/alerts/channels/{id}/test", Tags: []string{"alerts"},
		Summary: "Send a test notification"},
		func(ctx context.Context, in *struct {
			ID int64 `path:"id"`
		}) (*TestOutput, error) {
			if err := need(); err != nil {
				return nil, err
			}
			list, err := s.Intel.Channels(ctx)
			if err != nil {
				return nil, err
			}
			for _, c := range list {
				if c.ID == in.ID {
					out := &TestOutput{}
					if err := s.Alerts.SendTest(ctx, c); err != nil {
						out.Body.Error = err.Error()
					} else {
						out.Body.OK = true
					}
					return out, nil
				}
			}
			return nil, huma.Error404NotFound("channel not found")
		})

	huma.Register(api, huma.Operation{OperationID: "listRules", Method: http.MethodGet, Path: "/api/v1/alerts/rules", Tags: []string{"alerts"},
		Summary: "Alert rules"},
		func(ctx context.Context, _ *struct{}) (*RulesOutput, error) {
			if err := need(); err != nil {
				return nil, err
			}
			list, err := s.Intel.Rules(ctx)
			if err != nil {
				return nil, err
			}
			return &RulesOutput{Body: list}, nil
		})
	saveRule := func(ctx context.Context, id int64, in RuleInput) (*RuleOutput, error) {
		if err := need(); err != nil {
			return nil, err
		}
		r, err := s.ruleFromInput(in)
		if err != nil {
			return nil, err
		}
		r.ID = id
		if id != 0 {
			list, err := s.Intel.Rules(ctx)
			if err != nil {
				return nil, err
			}
			for _, old := range list {
				if old.ID == id {
					r.CreatedAt, r.LastFired = old.CreatedAt, old.LastFired
				}
			}
		}
		if err := s.Intel.SaveRule(ctx, &r); errors.Is(err, storage.ErrNotFound) {
			return nil, huma.Error404NotFound("rule not found")
		} else if err != nil {
			return nil, err
		}
		return &RuleOutput{Body: r}, nil
	}
	huma.Register(api, huma.Operation{OperationID: "createRule", Method: http.MethodPost, Path: "/api/v1/alerts/rules", Tags: []string{"alerts"},
		Summary: "Create an alert rule", DefaultStatus: http.StatusCreated},
		func(ctx context.Context, in *struct{ Body RuleInput }) (*RuleOutput, error) {
			return saveRule(ctx, 0, in.Body)
		})
	huma.Register(api, huma.Operation{OperationID: "updateRule", Method: http.MethodPut, Path: "/api/v1/alerts/rules/{id}", Tags: []string{"alerts"},
		Summary: "Update an alert rule"},
		func(ctx context.Context, in *struct {
			ID   int64 `path:"id"`
			Body RuleInput
		}) (*RuleOutput, error) {
			return saveRule(ctx, in.ID, in.Body)
		})
	huma.Register(api, huma.Operation{OperationID: "deleteRule", Method: http.MethodDelete, Path: "/api/v1/alerts/rules/{id}", Tags: []string{"alerts"},
		Summary: "Delete an alert rule", DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, in *struct {
			ID int64 `path:"id"`
		}) (*struct{}, error) {
			if err := need(); err != nil {
				return nil, err
			}
			if err := s.Intel.DeleteRule(ctx, in.ID); errors.Is(err, storage.ErrNotFound) {
				return nil, huma.Error404NotFound("rule not found")
			} else if err != nil {
				return nil, err
			}
			return nil, nil
		})
	huma.Register(api, huma.Operation{OperationID: "previewRule", Method: http.MethodPost, Path: "/api/v1/alerts/preview", Tags: []string{"alerts"},
		Summary: "Replay a query rule over history", Description: "Defaults to the last 7 days; returns counts per window and when the rule would have fired."},
		func(ctx context.Context, in *struct {
			From time.Time `query:"from"`
			To   time.Time `query:"to"`
			Body RuleInput
		}) (*PreviewOutput, error) {
			if err := need(); err != nil {
				return nil, err
			}
			r, err := s.ruleFromInput(in.Body)
			if err != nil {
				return nil, err
			}
			if r.Kind != "query" {
				return nil, huma.Error400BadRequest("only query rules can be previewed")
			}
			from, to := s.defaultRange(in.From, in.To, 7*24*time.Hour)
			p, err := s.Alerts.PreviewRule(ctx, r, from, to)
			if err != nil {
				return nil, huma.Error400BadRequest(err.Error())
			}
			return &PreviewOutput{Body: *p}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "alertHistory", Method: http.MethodGet, Path: "/api/v1/alerts/history", Tags: []string{"alerts"},
		Summary: "Alert history, newest first (default last 7 days)"},
		func(ctx context.Context, in *struct {
			From   time.Time `query:"from"`
			To     time.Time `query:"to"`
			RuleID int64     `query:"rule"`
			Limit  int       `query:"limit" default:"500" minimum:"1" maximum:"5000"`
		}) (*HistoryOutput, error) {
			if err := need(); err != nil {
				return nil, err
			}
			from, to := s.defaultRange(in.From, in.To, 7*24*time.Hour)
			list, err := s.Intel.AlertEvents(ctx, from, to, in.RuleID, in.Limit)
			if err != nil {
				return nil, err
			}
			return &HistoryOutput{Body: list}, nil
		})
}
