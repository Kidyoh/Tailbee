package api

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/kidyoh/tailbee/internal/metrics"
	"github.com/kidyoh/tailbee/internal/storage"
	"github.com/kidyoh/tailbee/internal/storage/query"
)

// QueryErrorValue locates a query syntax error.
type QueryErrorValue struct {
	Pos int `json:"pos"`
	End int `json:"end"`
}

func (s *Server) parseQuery(q string) (*query.Query, error) {
	pq, err := query.Parse(q, s.Now())
	if err != nil {
		var qe *query.Error
		if errors.As(err, &qe) {
			return nil, huma.Error400BadRequest("invalid query", &huma.ErrorDetail{
				Location: "query.q", Message: qe.Msg, Value: QueryErrorValue{Pos: qe.Pos, End: qe.End},
			})
		}
		return nil, huma.Error400BadRequest("invalid query", err)
	}
	return pq, nil
}

type RangeParams struct {
	Q    string    `query:"q" doc:"Search query, e.g. level:error container:api \"timeout\""`
	From time.Time `query:"from" doc:"Range start (RFC 3339). Defaults depend on the endpoint."`
	To   time.Time `query:"to" doc:"Range end (RFC 3339, exclusive)."`
}

// SearchOutput is a page of results.
type SearchOutput struct {
	Body struct {
		Entries   []Entry `json:"entries"`
		Next      string  `json:"next,omitempty" doc:"Cursor for the next (older) page"`
		Scanned   int     `json:"scanned"`
		Truncated bool    `json:"truncated" doc:"Regex scan limit reached before the page was filled"`
		TookMs    float64 `json:"tookMs"`
	}
}

type HistogramSeries struct {
	Key    string  `json:"key" doc:"Level name, or source ID when grouped by source"`
	Label  string  `json:"label"`
	Total  int64   `json:"total"`
	Counts []int64 `json:"counts"`
}

type HistogramOutput struct {
	Body struct {
		From        time.Time         `json:"from"`
		StepMs      int64             `json:"stepMs"`
		Buckets     int               `json:"buckets"`
		Series      []HistogramSeries `json:"series"`
		Total       []int64           `json:"total"`
		FromRollups bool              `json:"fromRollups"`
		SampleRate  int               `json:"sampleRate" doc:">1 when counts are estimated from a 1-in-N sample"`
		Partial     bool              `json:"partial" doc:"Only the newest part of the range was scanned (regex)"`
		TookMs      float64           `json:"tookMs"`
	}
}

type EntryOutput struct {
	Body Entry
}

type ContextOutput struct {
	Body struct {
		Anchor Entry   `json:"anchor"`
		Before []Entry `json:"before" doc:"Chronological"`
		After  []Entry `json:"after" doc:"Chronological"`
	}
}

type FieldsOutput struct {
	Body storage.FieldsResult
}

type ValidateOutput struct {
	Body struct {
		Valid   bool             `json:"valid"`
		Message string           `json:"message,omitempty"`
		Error   *QueryErrorValue `json:"error,omitempty"`
	}
}

func (s *Server) registerLogs(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "searchLogs", Method: http.MethodGet, Path: "/api/v1/logs/search", Tags: []string{"logs"},
		Summary: "Search stored logs, newest first",
	}, func(ctx context.Context, in *struct {
		RangeParams
		Limit  int    `query:"limit" default:"200" minimum:"1" maximum:"5000"`
		Cursor string `query:"cursor"`
	}) (*SearchOutput, error) {
		q, err := s.parseQuery(in.Q)
		if err != nil {
			return nil, err
		}
		cursor, ok := decodeCursor(in.Cursor)
		if !ok {
			return nil, huma.Error400BadRequest("invalid cursor")
		}
		start := time.Now()
		res, err := s.Store.Search(ctx, storage.SearchRequest{Query: q, From: in.From, To: in.To, Limit: in.Limit, Before: cursor})
		if err != nil {
			return nil, err
		}
		took := time.Since(start)
		metrics.SearchSeconds.Observe(took.Seconds())
		out := &SearchOutput{}
		out.Body.Entries = s.entryViews(res.Entries)
		out.Body.Next = encodeCursor(res.Next)
		out.Body.Scanned = res.Scanned
		out.Body.Truncated = res.Truncated
		out.Body.TookMs = ms(took)
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "logHistogram", Method: http.MethodGet, Path: "/api/v1/logs/histogram", Tags: []string{"logs"},
		Summary: "Bucketed log counts for charts", Description: "Defaults to the last hour. Buckets snap to round widths.",
	}, func(ctx context.Context, in *struct {
		RangeParams
		Buckets int    `query:"buckets" default:"120" minimum:"1" maximum:"2000"`
		GroupBy string `query:"groupBy" default:"level" enum:"level,source"`
	}) (*HistogramOutput, error) {
		q, err := s.parseQuery(in.Q)
		if err != nil {
			return nil, err
		}
		from, to := s.defaultRange(in.From, in.To, time.Hour)
		start := time.Now()
		h, err := s.Store.Histogram(ctx, storage.HistogramRequest{Query: q, From: from, To: to, Buckets: in.Buckets, GroupBy: storage.GroupBy(in.GroupBy)})
		if err != nil {
			return nil, huma.Error400BadRequest(err.Error())
		}
		out := &HistogramOutput{}
		out.Body.From = h.From
		out.Body.StepMs = h.Step.Milliseconds()
		out.Body.Buckets = len(h.Total)
		out.Body.Total = h.Total
		out.Body.FromRollups = h.FromRollups
		out.Body.SampleRate = max(1, h.SampleRate)
		out.Body.Partial = h.Partial
		out.Body.Series = s.histogramSeries(h, storage.GroupBy(in.GroupBy))
		out.Body.TookMs = ms(time.Since(start))
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "getLog", Method: http.MethodGet, Path: "/api/v1/logs/{id}", Tags: []string{"logs"},
		Summary: "Get one log entry",
	}, func(ctx context.Context, in *struct {
		ID int64 `path:"id"`
	}) (*EntryOutput, error) {
		e, err := s.Store.Get(ctx, in.ID)
		if errors.Is(err, storage.ErrNotFound) {
			return nil, huma.Error404NotFound("log entry not found")
		}
		if err != nil {
			return nil, err
		}
		return &EntryOutput{Body: s.entryView(e)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "logContext", Method: http.MethodGet, Path: "/api/v1/logs/{id}/context", Tags: []string{"logs"},
		Summary: "Lines before and after an entry", Description: "scope=all returns surrounding lines from every container at that moment.",
	}, func(ctx context.Context, in *struct {
		ID     int64  `path:"id"`
		Before int    `query:"before" default:"25" minimum:"0" maximum:"500"`
		After  int    `query:"after" default:"25" minimum:"0" maximum:"500"`
		Scope  string `query:"scope" default:"all" enum:"all,container"`
	}) (*ContextOutput, error) {
		var source int64
		if in.Scope == "container" {
			e, err := s.Store.Get(ctx, in.ID)
			if errors.Is(err, storage.ErrNotFound) {
				return nil, huma.Error404NotFound("log entry not found")
			} else if err != nil {
				return nil, err
			}
			source = e.SourceID
		}
		anchor, older, newer, err := s.Store.Context(ctx, in.ID, in.Before, in.After, source)
		if errors.Is(err, storage.ErrNotFound) {
			return nil, huma.Error404NotFound("log entry not found")
		}
		if err != nil {
			return nil, err
		}
		out := &ContextOutput{}
		out.Body.Anchor = s.entryView(anchor)
		out.Body.Before = s.entryViews(older)
		out.Body.After = s.entryViews(newer)
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "logFields", Method: http.MethodGet, Path: "/api/v1/logs/fields", Tags: []string{"logs"},
		Summary:     "Extracted fields and value distributions for matching logs",
		Description: "Samples the most recent matching entries.",
	}, func(ctx context.Context, in *struct {
		RangeParams
		Sample int `query:"sample" default:"1000" minimum:"10" maximum:"5000"`
	}) (*FieldsOutput, error) {
		q, err := s.parseQuery(in.Q)
		if err != nil {
			return nil, err
		}
		res, err := s.Store.Fields(ctx, storage.SearchRequest{Query: q, From: in.From, To: in.To, Limit: in.Sample, MaxScan: 50_000})
		if err != nil {
			return nil, err
		}
		return &FieldsOutput{Body: *res}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "validateQuery", Method: http.MethodGet, Path: "/api/v1/query/validate", Tags: []string{"logs"},
		Summary: "Check query syntax without running it",
	}, func(ctx context.Context, in *struct {
		Q string `query:"q"`
	}) (*ValidateOutput, error) {
		out := &ValidateOutput{}
		_, err := query.Parse(in.Q, s.Now())
		var qe *query.Error
		switch {
		case err == nil:
			out.Body.Valid = true
		case errors.As(err, &qe):
			out.Body.Message = qe.Msg
			out.Body.Error = &QueryErrorValue{Pos: qe.Pos, End: qe.End}
		default:
			out.Body.Message = err.Error()
		}
		return out, nil
	})
}

func (s *Server) histogramSeries(h *storage.Histogram, groupBy storage.GroupBy) []HistogramSeries {
	series := make([]HistogramSeries, 0, len(h.Counts))
	for key, counts := range h.Counts {
		hs := HistogramSeries{Key: key, Label: key, Counts: counts}
		for _, c := range counts {
			hs.Total += c
		}
		if groupBy == storage.GroupBySource {
			if id, err := strconv.ParseInt(key, 10, 64); err == nil {
				hs.Label = s.containerName(id)
			}
		}
		series = append(series, hs)
	}
	sort.Slice(series, func(i, j int) bool {
		if groupBy == storage.GroupBySource {
			return series[i].Total > series[j].Total
		}
		return levelRank(series[i].Key) < levelRank(series[j].Key)
	})
	return series
}

func levelRank(name string) int {
	for i, n := range []string{"fatal", "error", "warn", "info", "debug", "trace", "unknown"} {
		if n == name {
			return i
		}
	}
	return 99
}

// defaultRange fills zero bounds: to defaults to now, from to to-span.
func (s *Server) defaultRange(from, to time.Time, span time.Duration) (time.Time, time.Time) {
	if to.IsZero() {
		to = s.Now()
	}
	if from.IsZero() {
		from = to.Add(-span)
	}
	return from, to
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }
