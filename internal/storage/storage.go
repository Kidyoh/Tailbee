// Package storage defines the log store interface shared by the embedded SQLite
// implementation and future backends (ClickHouse).
package storage

import (
	"context"
	"errors"
	"time"

	"github.com/kidyoh/tailbee/internal/model"
	"github.com/kidyoh/tailbee/internal/storage/query"
)

// ErrNotFound is returned when a requested record does not exist.
var ErrNotFound = errors.New("not found")

// Cursor is an opaque keyset position for paging search results (ts DESC, id DESC).
type Cursor struct {
	TS int64 `json:"ts"`
	ID int64 `json:"id"`
}

// SearchRequest asks for log entries matching Query within [From, To).
type SearchRequest struct {
	Query  *query.Query
	From   time.Time // zero = unbounded
	To     time.Time // zero = unbounded
	Limit  int
	Before *Cursor // page strictly older than this position
	// MaxScan caps rows examined by in-process filters (regex). 0 = default.
	MaxScan int
}

// SearchResult is a page of matching entries, newest first.
type SearchResult struct {
	Entries   []model.Entry
	Next      *Cursor // nil when there are no more results
	Scanned   int
	Truncated bool // MaxScan was hit before Limit results were found
}

// GroupBy selects the series dimension for histograms.
type GroupBy string

const (
	GroupByLevel  GroupBy = "level"
	GroupBySource GroupBy = "source"
)

// HistogramRequest asks for pre-bucketed counts over [From, To).
type HistogramRequest struct {
	Query   *query.Query
	From    time.Time
	To      time.Time
	Buckets int
	GroupBy GroupBy
}

// Histogram holds counts per bucket per series key (level name or source ID).
type Histogram struct {
	From   time.Time
	Step   time.Duration
	Counts map[string][]int64 // series key -> counts, len == number of buckets
	Total  []int64
	// FromRollups is set when counts came from minute/hour rollups.
	FromRollups bool
	// SampleRate > 1 means counts were estimated from every Nth matching line (and scaled),
	// used for content queries over very large ranges.
	SampleRate int
	// Partial means only the newest part of the range was scanned (regex scan cap).
	Partial bool
}

// FieldValue is a value and how many sampled entries had it.
type FieldValue struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

// FieldStat summarises an extracted field over a sample of matching entries.
type FieldStat struct {
	Name     string       `json:"name"`
	Count    int          `json:"count"`
	Distinct int          `json:"distinct"`
	Top      []FieldValue `json:"top"`
	Numeric  bool         `json:"numeric"`
}

// FieldsResult describes the fields present in a sample of matching entries.
type FieldsResult struct {
	Sampled int         `json:"sampled"`
	Fields  []FieldStat `json:"fields"`
}

// SavedSearch is a named query.
type SavedSearch struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Query     string    `json:"query"`
	CreatedAt time.Time `json:"createdAt"`
}

// Stats summarises storage usage.
type Stats struct {
	Bytes      int64     `json:"bytes"`
	Shards     int       `json:"shards"`
	Lines      int64     `json:"lines"`
	OldestTime time.Time `json:"oldest"`
}

// RetentionRule limits the age of logs from matching sources.
type RetentionRule struct {
	Container string // wildcard on container name
	Label     string // "key=value" (value may contain wildcards) or "key"
	MaxAge    time.Duration
}

// RetentionPolicy configures what to delete.
type RetentionPolicy struct {
	MaxAge   time.Duration
	MaxBytes int64
	Rules    []RetentionRule
}

// Store persists and queries logs.
type Store interface {
	// AllocIDs reserves n consecutive entry IDs and returns the first.
	AllocIDs(n int) int64
	// Write persists entries (IDs already assigned).
	Write(ctx context.Context, entries []model.Entry) error

	Search(ctx context.Context, req SearchRequest) (*SearchResult, error)
	Histogram(ctx context.Context, req HistogramRequest) (*Histogram, error)
	Get(ctx context.Context, id int64) (*model.Entry, error)
	// Context returns up to before/after entries surrounding id. sourceID 0 means all sources.
	Context(ctx context.Context, id int64, before, after int, sourceID int64) (anchor *model.Entry, older, newer []model.Entry, err error)
	Fields(ctx context.Context, req SearchRequest) (*FieldsResult, error)

	// UpsertSource registers or updates a container and returns its source ID.
	UpsertSource(ctx context.Context, c *model.Container) (int64, error)
	Sources() []model.Container
	Source(id int64) (model.Container, bool)
	Checkpoint(ctx context.Context, sourceID int64) (time.Time, error)

	SavedSearches(ctx context.Context) ([]SavedSearch, error)
	CreateSavedSearch(ctx context.Context, s SavedSearch) (SavedSearch, error)
	DeleteSavedSearch(ctx context.Context, id int64) error

	Stats(ctx context.Context) (Stats, error)
	ApplyRetention(ctx context.Context, p RetentionPolicy, now time.Time) error
	Close() error
}
