package storage

import (
	"time"

	"github.com/kidyoh/tailbee/internal/model"
)

// TemplateRecord is a persisted log template (pattern).
type TemplateRecord struct {
	ID        int64       `json:"id"`
	SourceID  int64       `json:"sourceId"`
	Text      string      `json:"text"`
	Level     model.Level `json:"-"`
	Count     int64       `json:"count"`
	FirstSeen time.Time   `json:"firstSeen"`
	LastSeen  time.Time   `json:"lastSeen"`
	Example   string      `json:"example"`
}

// TemplateCountsRequest asks for per-template counts bucketed over [From, To).
type TemplateCountsRequest struct {
	From, To    time.Time
	Buckets     int
	TemplateIDs []int64 // optional filter
	SourceIDs   []int64 // optional filter
}

// TemplateCounts holds bucketed counts per template.
type TemplateCounts struct {
	From    time.Time
	Step    time.Duration
	Buckets int
	Series  map[int64][]int64
	Totals  map[int64]int64
}

// Event kinds recorded for containers.
const (
	EventStart   = "start"
	EventStop    = "stop"
	EventDie     = "die"
	EventRestart = "restart"
	EventOOM     = "oom"
	EventHealth  = "health"
	EventDeploy  = "deploy"
	EventCreate  = "create"
	EventDestroy = "destroy"
)

// Event is a container lifecycle event (start, die, OOM, deploy, ...).
type Event struct {
	ID       int64             `json:"id"`
	TS       time.Time         `json:"ts"`
	SourceID int64             `json:"sourceId"`
	Kind     string            `json:"kind"`
	Message  string            `json:"message"`
	ExitCode int               `json:"exitCode,omitempty"`
	Attrs    map[string]string `json:"attrs,omitempty"`
}

// EventQuery filters events.
type EventQuery struct {
	From, To  time.Time
	SourceIDs []int64
	Kinds     []string
	Limit     int
}

// Severity ranks anomalies, incidents and alerts.
type Severity string

const (
	SeverityLow      Severity = "low"
	SeverityMedium   Severity = "medium"
	SeverityHigh     Severity = "high"
	SeverityCritical Severity = "critical"
)

// Rank orders severities (0 = unknown).
func (s Severity) Rank() int {
	switch s {
	case SeverityLow:
		return 1
	case SeverityMedium:
		return 2
	case SeverityHigh:
		return 3
	case SeverityCritical:
		return 4
	}
	return 0
}

// Anomaly statuses.
const (
	StatusOpen     = "open"
	StatusResolved = "resolved"
	StatusExpected = "expected"
)

// Anomaly is a detected deviation from normal behaviour.
type Anomaly struct {
	ID          int64     `json:"id"`
	Key         string    `json:"key" doc:"Identity of the condition; the same key is one ongoing anomaly"`
	Kind        string    `json:"kind"`
	Severity    Severity  `json:"severity"`
	Status      string    `json:"status"`
	SourceIDs   []int64   `json:"sourceIds"`
	TemplateID  int64     `json:"templateId,omitempty"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Start       time.Time `json:"start"`
	End         time.Time `json:"end"` // zero while ongoing
	LastSeen    time.Time `json:"lastSeen"`
	Value       float64   `json:"value"`
	Baseline    float64   `json:"baseline"`
	Samples     []int64   `json:"samples" doc:"Log entry IDs as evidence"`
	IncidentID  int64     `json:"incidentId,omitempty"`
}

// AnomalyQuery filters anomalies by time overlap and attributes.
type AnomalyQuery struct {
	From, To   time.Time
	Status     []string
	SourceID   int64
	IncidentID int64
	Limit      int
}

// Incident groups related anomalies within a time window.
type Incident struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	Summary   string    `json:"summary"`
	Severity  Severity  `json:"severity"`
	Status    string    `json:"status"`
	Start     time.Time `json:"start"`
	End       time.Time `json:"end"` // zero while open
	LastSeen  time.Time `json:"lastSeen"`
	SourceIDs []int64   `json:"sourceIds"`
	Anomalies int       `json:"anomalies"`
}

// IncidentQuery filters incidents by time overlap.
type IncidentQuery struct {
	From, To time.Time
	Status   []string
	Limit    int
}

// Suppression marks an anomaly key as expected until a time (zero = forever).
type Suppression struct {
	ID        int64     `json:"id"`
	Key       string    `json:"key"`
	Until     time.Time `json:"until"`
	Note      string    `json:"note"`
	CreatedAt time.Time `json:"createdAt"`
}

// Channel is an alert destination.
type Channel struct {
	ID        int64             `json:"id"`
	Name      string            `json:"name"`
	Type      string            `json:"type" enum:"slack,discord,telegram,email,webhook"`
	Config    map[string]string `json:"config"`
	Enabled   bool              `json:"enabled"`
	CreatedAt time.Time         `json:"createdAt"`
}

// AlertRule decides when to notify.
type AlertRule struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Kind        string    `json:"kind" enum:"query,anomaly"`
	Query       string    `json:"query"`
	Comparator  string    `json:"comparator" enum:">,>=,<,<="`
	Threshold   float64   `json:"threshold"`
	WindowSec   int       `json:"windowSec"`
	MinSeverity Severity  `json:"minSeverity" doc:"For anomaly rules: notify at or above this severity"`
	Severity    Severity  `json:"severity" doc:"Severity of alerts fired by a query rule"`
	ChannelIDs  []int64   `json:"channelIds"`
	CooldownSec int       `json:"cooldownSec"`
	QuietStart  string    `json:"quietStart" doc:"HH:MM, empty = no quiet hours"`
	QuietEnd    string    `json:"quietEnd"`
	QuietTZ     string    `json:"quietTz" doc:"IANA time zone for quiet hours (default UTC)"`
	Enabled     bool      `json:"enabled"`
	CreatedAt   time.Time `json:"createdAt"`
	LastFired   time.Time `json:"lastFired"`
}

// Delivery is the result of sending an alert to one channel.
type Delivery struct {
	ChannelID int64  `json:"channelId"`
	OK        bool   `json:"ok"`
	Error     string `json:"error,omitempty"`
}

// Alert statuses in the history.
const (
	AlertFiring     = "firing"
	AlertResolved   = "resolved"
	AlertSuppressed = "suppressed"
)

// AlertEvent is one entry in the alert history.
type AlertEvent struct {
	ID         int64      `json:"id"`
	RuleID     int64      `json:"ruleId"`
	TS         time.Time  `json:"ts"`
	Status     string     `json:"status"`
	Severity   Severity   `json:"severity"`
	Title      string     `json:"title"`
	Body       string     `json:"body"`
	Value      float64    `json:"value"`
	IncidentID int64      `json:"incidentId,omitempty"`
	Deliveries []Delivery `json:"deliveries"`
}
