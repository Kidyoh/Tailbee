// Package model holds the core domain types shared by ingest, storage and the API.
package model

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Level is a normalized log severity. The zero value means the level could not be detected.
type Level uint8

const (
	LevelUnknown Level = iota
	LevelTrace
	LevelDebug
	LevelInfo
	LevelWarn
	LevelError
	LevelFatal
)

var levelNames = [...]string{"unknown", "trace", "debug", "info", "warn", "error", "fatal"}

// Levels lists every level in ascending severity order.
var Levels = []Level{LevelUnknown, LevelTrace, LevelDebug, LevelInfo, LevelWarn, LevelError, LevelFatal}

func (l Level) String() string {
	if int(l) < len(levelNames) {
		return levelNames[l]
	}
	return "unknown"
}

// ParseLevel maps common spellings (case-insensitive) onto a Level.
func ParseLevel(s string) (Level, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "trace", "trc", "verbose":
		return LevelTrace, true
	case "debug", "dbg", "d":
		return LevelDebug, true
	case "info", "inf", "information", "notice", "i", "log":
		return LevelInfo, true
	case "warn", "warning", "wrn", "w":
		return LevelWarn, true
	case "error", "err", "e", "crit", "critical", "alert", "severe":
		return LevelError, true
	case "fatal", "panic", "emerg", "emergency", "ftl", "f":
		return LevelFatal, true
	case "unknown", "none", "":
		return LevelUnknown, true
	}
	return LevelUnknown, false
}

func (l Level) MarshalText() ([]byte, error) { return []byte(l.String()), nil }

func (l *Level) UnmarshalText(b []byte) error {
	v, ok := ParseLevel(string(b))
	if !ok {
		return fmt.Errorf("unknown level %q", b)
	}
	*l = v
	return nil
}

// Stream identifies which output stream of a container a line came from.
type Stream uint8

const (
	StreamStdout Stream = 1
	StreamStderr Stream = 2
)

func (s Stream) String() string {
	if s == StreamStderr {
		return "stderr"
	}
	return "stdout"
}

func (s Stream) MarshalText() ([]byte, error) { return []byte(s.String()), nil }

func (s *Stream) UnmarshalText(b []byte) error {
	if string(b) == "stderr" {
		*s = StreamStderr
	} else {
		*s = StreamStdout
	}
	return nil
}

// Entry is a single parsed log line.
type Entry struct {
	ID        int64             `json:"id"`
	TS        time.Time         `json:"ts"`
	SourceID  int64             `json:"sourceId"`
	Stream    Stream            `json:"stream"`
	Level     Level             `json:"level"`
	Message   string            `json:"message"` // raw line, ANSI escapes preserved
	Fields    map[string]string `json:"fields,omitempty"`
	RequestID string            `json:"requestId,omitempty"`

	// Plain is the ANSI-stripped message used for indexing and matching. Not serialized.
	Plain string `json:"-"`
}

// FieldsJSON encodes Fields for storage; returns "" when there are none.
func (e *Entry) FieldsJSON() string {
	if len(e.Fields) == 0 {
		return ""
	}
	b, _ := json.Marshal(e.Fields)
	return string(b)
}

// ContainerState mirrors Docker's container states.
type ContainerState string

const (
	StateCreated    ContainerState = "created"
	StateRunning    ContainerState = "running"
	StatePaused     ContainerState = "paused"
	StateRestarting ContainerState = "restarting"
	StateExited     ContainerState = "exited"
	StateDead       ContainerState = "dead"
	StateRemoved    ContainerState = "removed"
)

// Health is the container healthcheck status.
type Health string

const (
	HealthNone      Health = ""
	HealthStarting  Health = "starting"
	HealthHealthy   Health = "healthy"
	HealthUnhealthy Health = "unhealthy"
)

// Container is a log source: a Docker container or a simulated demo service.
// SourceID is the compact internal identifier stored with every log row.
type Container struct {
	SourceID     int64             `json:"sourceId"`
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Image        string            `json:"image"`
	Host         string            `json:"host"`
	Project      string            `json:"project,omitempty"`
	Service      string            `json:"service,omitempty"`
	State        ContainerState    `json:"state"`
	Health       Health            `json:"health,omitempty"`
	Labels       map[string]string `json:"labels,omitempty"`
	CreatedAt    time.Time         `json:"createdAt"`
	StartedAt    time.Time         `json:"startedAt"`
	FinishedAt   time.Time         `json:"finishedAt"`
	RestartCount int               `json:"restartCount"`
	ExitCode     int               `json:"exitCode"`
	Tty          bool              `json:"tty"`
	Demo         bool              `json:"demo,omitempty"`
}

// Healthy reports whether the container is running and not failing healthchecks.
func (c *Container) Healthy() bool {
	return c.State == StateRunning && c.Health != HealthUnhealthy
}
