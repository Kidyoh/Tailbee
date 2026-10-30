package api

import (
	"strconv"
	"strings"
	"time"

	"github.com/kidyoh/tailbee/internal/model"
	"github.com/kidyoh/tailbee/internal/storage"
)

// Entry is a log line as returned by the API.
type Entry struct {
	ID        int64             `json:"id"`
	TS        time.Time         `json:"ts"`
	SourceID  int64             `json:"sourceId"`
	Container string            `json:"container"`
	Stream    string            `json:"stream" enum:"stdout,stderr"`
	Level     string            `json:"level" enum:"unknown,trace,debug,info,warn,error,fatal"`
	Message   string            `json:"message" doc:"Raw line; may contain ANSI escape sequences"`
	Fields    map[string]string `json:"fields,omitempty" doc:"Flattened JSON/logfmt fields"`
	RequestID string            `json:"requestId,omitempty"`
}

func (s *Server) containerName(id int64) string {
	if c, ok := s.Registry.Get(id); ok {
		return c.Name
	}
	if c, ok := s.Store.Source(id); ok {
		return c.Name
	}
	return "unknown"
}

func (s *Server) entryView(e *model.Entry) Entry {
	return Entry{
		ID: e.ID, TS: e.TS, SourceID: e.SourceID, Container: s.containerName(e.SourceID),
		Stream: e.Stream.String(), Level: e.Level.String(), Message: e.Message,
		Fields: e.Fields, RequestID: e.RequestID,
	}
}

func (s *Server) entryViews(es []model.Entry) []Entry {
	out := make([]Entry, len(es))
	for i := range es {
		out[i] = s.entryView(&es[i])
	}
	return out
}

// Container is a log source with live state.
type Container struct {
	SourceID     int64             `json:"sourceId"`
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Image        string            `json:"image"`
	Host         string            `json:"host"`
	Project      string            `json:"project,omitempty"`
	Service      string            `json:"service,omitempty"`
	State        string            `json:"state" enum:"created,running,paused,restarting,exited,dead,removed"`
	Health       string            `json:"health,omitempty" enum:"starting,healthy,unhealthy"`
	Labels       map[string]string `json:"labels,omitempty"`
	CreatedAt    *time.Time        `json:"createdAt,omitempty"`
	StartedAt    *time.Time        `json:"startedAt,omitempty"`
	FinishedAt   *time.Time        `json:"finishedAt,omitempty"`
	RestartCount int               `json:"restartCount"`
	ExitCode     int               `json:"exitCode"`
	Demo         bool              `json:"demo"`
	LogRate      float64           `json:"logRate" doc:"Lines per second over the last minute"`
}

func timePtr(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

func containerView(c model.Container, rate float64) Container {
	return Container{
		SourceID: c.SourceID, ID: c.ID, Name: c.Name, Image: c.Image, Host: c.Host, Project: c.Project,
		Service: c.Service, State: string(c.State), Health: string(c.Health), Labels: c.Labels,
		CreatedAt: timePtr(c.CreatedAt), StartedAt: timePtr(c.StartedAt), FinishedAt: timePtr(c.FinishedAt),
		RestartCount: c.RestartCount, ExitCode: c.ExitCode, Demo: c.Demo, LogRate: rate,
	}
}

// containers merges live registry state with historical sources from the store.
func (s *Server) containers() []Container {
	_, _, rates := s.Meter.Rates(60)
	live := s.Registry.List()
	seen := make(map[int64]bool, len(live))
	out := make([]Container, 0, len(live))
	for _, c := range live {
		seen[c.SourceID] = true
		out = append(out, containerView(c, rates[c.SourceID]))
	}
	for _, c := range s.Store.Sources() {
		if !seen[c.SourceID] {
			c.State = model.StateRemoved // known only from stored logs
			out = append(out, containerView(c, 0))
		}
	}
	return out
}

func encodeCursor(c *storage.Cursor) string {
	if c == nil {
		return ""
	}
	return strconv.FormatInt(c.TS, 36) + "." + strconv.FormatInt(c.ID, 36)
}

func decodeCursor(s string) (*storage.Cursor, bool) {
	if s == "" {
		return nil, true
	}
	a, b, ok := strings.Cut(s, ".")
	if !ok {
		return nil, false
	}
	ts, err1 := strconv.ParseInt(a, 36, 64)
	id, err2 := strconv.ParseInt(b, 36, 64)
	if err1 != nil || err2 != nil {
		return nil, false
	}
	return &storage.Cursor{TS: ts, ID: id}, true
}
