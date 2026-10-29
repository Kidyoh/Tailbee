package api

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/sse"

	"github.com/kidyoh/tailbee/internal/ingest"
	"github.com/kidyoh/tailbee/internal/model"
	"github.com/kidyoh/tailbee/internal/storage"
)

// LogsEvent carries a batch of log entries in chronological order.
type LogsEvent struct {
	Entries  []Entry `json:"entries"`
	Backfill bool    `json:"backfill" doc:"True for the initial history batch"`
}

// DroppedEvent reports lines skipped because the client fell behind.
type DroppedEvent struct {
	Count int64 `json:"count"`
}

// PingEvent keeps idle connections alive.
type PingEvent struct {
	TS time.Time `json:"ts"`
}

// MetricsEvent is a one-second snapshot of ingest activity.
type MetricsEvent struct {
	TS        time.Time          `json:"ts"`
	Rate      float64            `json:"rate" doc:"Lines/sec, last 10s"`
	ErrorRate float64            `json:"errorRate"`
	Point     ingest.RatePoint   `json:"point" doc:"The last complete second"`
	PerSource map[string]float64 `json:"perSource" doc:"Lines/sec by source ID, last 10s"`
	// PerSourceErrors counts error+fatal lines per source in the last 10 seconds.
	PerSourceErrors map[string]int64 `json:"perSourceErrors"`
}

// AnomalyEvent announces an anomaly opening, escalating or resolving.
type AnomalyEvent struct {
	Action  string  `json:"action" enum:"opened,updated,resolved"`
	Anomaly Anomaly `json:"anomaly"`
}

// IncidentEvent announces an incident opening, escalating or resolving.
type IncidentEvent struct {
	Action   string   `json:"action" enum:"opened,updated,resolved"`
	Incident Incident `json:"incident"`
}

// ContainersEvent is the full container list, sent on connect and on every change.
type ContainersEvent struct {
	Containers []Container `json:"containers"`
}

const pingInterval = 15 * time.Second

func (s *Server) registerStreams(api huma.API) {
	sse.Register(api, huma.Operation{
		OperationID: "streamLogs", Method: http.MethodGet, Path: "/api/v1/stream/logs", Tags: []string{"stream"},
		Summary:     "Live tail",
		Description: "Sends recent history first (backfill), then new entries matching q as they arrive. since/until in q only affect the backfill.",
	}, map[string]any{
		"logs":    LogsEvent{},
		"dropped": DroppedEvent{},
		"ping":    PingEvent{},
	}, func(ctx context.Context, in *struct {
		Q        string `query:"q"`
		Backfill int    `query:"backfill" default:"200" minimum:"0" maximum:"5000"`
	}, send sse.Sender) {
		q, err := s.parseQuery(in.Q)
		if err != nil {
			_ = send(sse.Message{Data: map[string]string{"error": err.Error()}})
			return
		}
		live := *q
		live.Since, live.Until = time.Time{}, time.Time{}
		sub := s.Hub.Subscribe(live.Matcher(s.Registry.Lookup), 256)
		defer sub.Close()

		var lastBackfill int64
		if in.Backfill > 0 {
			res, err := s.Store.Search(ctx, storage.SearchRequest{Query: q, Limit: in.Backfill, MaxScan: 50_000})
			if err == nil {
				slices.Reverse(res.Entries)
				for _, e := range res.Entries {
					lastBackfill = max(lastBackfill, e.ID)
				}
				if send.Data(LogsEvent{Entries: s.entryViews(res.Entries), Backfill: true}) != nil {
					return
				}
			}
		} else if send.Data(LogsEvent{Entries: []Entry{}, Backfill: true}) != nil {
			return
		}

		ping := time.NewTicker(pingInterval)
		defer ping.Stop()
		dropTick := time.NewTicker(time.Second)
		defer dropTick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case batch := <-sub.C:
				if lastBackfill > 0 {
					// Entries can be both in the store (backfill) and the hub; skip duplicates.
					batch = slices.DeleteFunc(slices.Clone(batch), func(e model.Entry) bool { return e.ID <= lastBackfill })
					if len(batch) == 0 {
						continue
					}
				}
				if send.Data(LogsEvent{Entries: s.entryViews(batch)}) != nil {
					return
				}
			case <-dropTick.C:
				if n := sub.TakeDropped(); n > 0 {
					if send.Data(DroppedEvent{Count: n}) != nil {
						return
					}
				}
			case t := <-ping.C:
				if send.Data(PingEvent{TS: t}) != nil {
					return
				}
			}
		}
	})

	sse.Register(api, huma.Operation{
		OperationID: "streamLive", Method: http.MethodGet, Path: "/api/v1/stream/live", Tags: []string{"stream"},
		Summary: "Live metrics (every second) and container changes",
	}, map[string]any{
		"metrics":    MetricsEvent{},
		"containers": ContainersEvent{},
		"anomaly":    AnomalyEvent{},
		"incident":   IncidentEvent{},
		"ping":       PingEvent{},
	}, func(ctx context.Context, _ *struct{}, send sse.Sender) {
		changes, unsubscribe := s.Registry.Subscribe()
		defer unsubscribe()
		notes, unsubNotes := s.notify.subscribe()
		defer unsubNotes()
		if send.Data(ContainersEvent{Containers: s.containers()}) != nil {
			return
		}
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		var pendingChange bool
		for {
			select {
			case <-ctx.Done():
				return
			case <-changes:
				pendingChange = true
			case n := <-notes:
				var err error
				switch {
				case n.Type == "anomaly" && n.Anomaly != nil:
					err = send.Data(AnomalyEvent{Action: n.Action, Anomaly: s.anomalyView(*n.Anomaly)})
				case n.Type == "incident" && n.Incident != nil && n.Incident.Title != "":
					err = send.Data(IncidentEvent{Action: n.Action, Incident: s.incidentView(*n.Incident)})
				}
				if err != nil {
					return
				}
			case t := <-tick.C:
				if pendingChange {
					pendingChange = false
					if send.Data(ContainersEvent{Containers: s.containers()}) != nil {
						return
					}
				}
				rate, errRate, per := s.Meter.Rates(10)
				ev := MetricsEvent{TS: t, Rate: rate, ErrorRate: errRate, PerSource: make(map[string]float64, len(per)), PerSourceErrors: map[string]int64{}}
				for id, n := range s.Meter.SourceErrors(10) {
					ev.PerSourceErrors[strconv.FormatInt(id, 10)] = n
				}
				if pts := s.Meter.Series(1); len(pts) == 1 {
					ev.Point = pts[0]
				}
				for id, r := range per {
					ev.PerSource[strconv.FormatInt(id, 10)] = r
				}
				if send.Data(ev) != nil {
					return
				}
			}
		}
	})
}
