package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/kidyoh/tailbee/internal/ingest"
	"github.com/kidyoh/tailbee/internal/model"
	"github.com/kidyoh/tailbee/internal/storage"
)

type ContainerCounts struct {
	Total     int `json:"total"`
	Running   int `json:"running"`
	Healthy   int `json:"healthy"`
	Unhealthy int `json:"unhealthy"`
	Stopped   int `json:"stopped"`
}

type Sparkline struct {
	From   time.Time `json:"from"`
	StepMs int64     `json:"stepMs"`
	Lines  []int64   `json:"lines"`
	Errors []int64   `json:"errors"`
	Warns  []int64   `json:"warns"`
}

type OverviewOutput struct {
	Body struct {
		Containers  ContainerCounts    `json:"containers"`
		LogRate     float64            `json:"logRate" doc:"Lines/sec over the last minute"`
		ErrorRate   float64            `json:"errorRate" doc:"Error+fatal lines/sec over the last minute"`
		RangeLines  int64              `json:"rangeLines"`
		RangeErrors int64              `json:"rangeErrors"`
		Incidents   int                `json:"incidents" doc:"Open incidents right now"`
		Storage     storage.Stats      `json:"storage"`
		Spark       Sparkline          `json:"spark" doc:"Per-bucket counts over the requested range"`
		Live        []ingest.RatePoint `json:"live" doc:"Per-second ingest for the last two minutes"`
		TookMs      float64            `json:"tookMs"`
	}
}

func countContainers(cs []model.Container) ContainerCounts {
	var c ContainerCounts
	for i := range cs {
		if cs[i].State == model.StateRemoved {
			continue
		}
		c.Total++
		switch {
		case cs[i].State == model.StateRunning:
			c.Running++
			if cs[i].Health == model.HealthUnhealthy {
				c.Unhealthy++
			} else {
				c.Healthy++
			}
		case cs[i].State == model.StateRestarting:
			c.Unhealthy++
		default:
			c.Stopped++
		}
	}
	return c
}

func (s *Server) registerOverview(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "getOverview", Method: http.MethodGet, Path: "/api/v1/overview", Tags: []string{"overview"},
		Summary: "KPIs and sparklines for the overview page", Description: "Defaults to the last hour.",
	}, func(ctx context.Context, in *struct {
		From time.Time `query:"from"`
		To   time.Time `query:"to"`
	}) (*OverviewOutput, error) {
		start := time.Now()
		from, to := s.defaultRange(in.From, in.To, time.Hour)
		out := &OverviewOutput{}
		out.Body.Containers = countContainers(s.Registry.List())
		out.Body.LogRate, out.Body.ErrorRate, _ = s.Meter.Rates(60)
		if s.Engine != nil {
			for _, in := range s.Engine.ActiveIncidents() {
				if in.Title != "" {
					out.Body.Incidents++
				}
			}
		}

		h, err := s.Store.Histogram(ctx, storage.HistogramRequest{From: from, To: to, Buckets: 60})
		if err != nil {
			return nil, huma.Error400BadRequest(err.Error())
		}
		sp := Sparkline{From: h.From, StepMs: h.Step.Milliseconds(), Lines: h.Total,
			Errors: make([]int64, len(h.Total)), Warns: make([]int64, len(h.Total))}
		for i := range h.Total {
			if c := h.Counts["error"]; c != nil {
				sp.Errors[i] += c[i]
			}
			if c := h.Counts["fatal"]; c != nil {
				sp.Errors[i] += c[i]
			}
			if c := h.Counts["warn"]; c != nil {
				sp.Warns[i] = c[i]
			}
			out.Body.RangeLines += h.Total[i]
			out.Body.RangeErrors += sp.Errors[i]
		}
		out.Body.Spark = sp
		out.Body.Live = s.Meter.Series(120)
		st, err := s.Store.Stats(ctx)
		if err != nil {
			return nil, err
		}
		out.Body.Storage = st
		out.Body.TookMs = ms(time.Since(start))
		return out, nil
	})
}
