package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"time"

	"github.com/kidyoh/tailbee/internal/model"
	"github.com/kidyoh/tailbee/internal/storage"
)

func (s *Store) loadSources() error {
	rows, err := s.meta.Query(`SELECT id, ext_id, name, image, host, project, service, labels, demo FROM sources`)
	if err != nil {
		return err
	}
	defer rows.Close()
	s.srcMu.Lock()
	defer s.srcMu.Unlock()
	for rows.Next() {
		var c model.Container
		var labels string
		var demo int
		if err := rows.Scan(&c.SourceID, &c.ID, &c.Name, &c.Image, &c.Host, &c.Project, &c.Service, &labels, &demo); err != nil {
			return err
		}
		_ = json.Unmarshal([]byte(labels), &c.Labels)
		c.Demo = demo == 1
		c.State = model.StateRemoved
		s.sources[c.SourceID] = c
		s.byExt[c.ID] = c.SourceID
	}
	return rows.Err()
}

// UpsertSource registers a container by its external ID and returns the stable source ID.
func (s *Store) UpsertSource(ctx context.Context, c *model.Container) (int64, error) {
	labels, _ := json.Marshal(c.Labels)
	if c.Labels == nil {
		labels = []byte("{}")
	}
	now := time.Now().UnixNano()
	var id int64
	err := s.meta.QueryRowContext(ctx, `INSERT INTO sources(ext_id, name, image, host, project, service, labels, demo, first_seen, last_seen)
		VALUES(?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(ext_id) DO UPDATE SET name=excluded.name, image=excluded.image, host=excluded.host,
		  project=excluded.project, service=excluded.service, labels=excluded.labels, demo=excluded.demo, last_seen=excluded.last_seen
		RETURNING id`,
		c.ID, c.Name, c.Image, c.Host, c.Project, c.Service, string(labels), boolInt(c.Demo), now, now).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("upsert source: %w", err)
	}
	c.SourceID = id
	s.srcMu.Lock()
	s.sources[id] = *c
	s.byExt[c.ID] = id
	s.srcMu.Unlock()
	return id, nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Sources returns every known source, including removed containers.
func (s *Store) Sources() []model.Container {
	s.srcMu.RLock()
	defer s.srcMu.RUnlock()
	out := make([]model.Container, 0, len(s.sources))
	for _, c := range s.sources {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SourceID < out[j].SourceID })
	return out
}

// Source returns one source by ID.
func (s *Store) Source(id int64) (model.Container, bool) {
	s.srcMu.RLock()
	defer s.srcMu.RUnlock()
	c, ok := s.sources[id]
	return c, ok
}

// Checkpoint returns the timestamp of the newest stored line for a source.
func (s *Store) Checkpoint(ctx context.Context, sourceID int64) (time.Time, error) {
	var ns int64
	err := s.meta.QueryRowContext(ctx, `SELECT ts FROM checkpoints WHERE source_id = ?`, sourceID).Scan(&ns)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	return time.Unix(0, ns).UTC(), nil
}

func (s *Store) SavedSearches(ctx context.Context) ([]storage.SavedSearch, error) {
	rows, err := s.meta.QueryContext(ctx, `SELECT id, name, query, created_at FROM saved_searches ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []storage.SavedSearch{}
	for rows.Next() {
		var ss storage.SavedSearch
		var created int64
		if err := rows.Scan(&ss.ID, &ss.Name, &ss.Query, &created); err != nil {
			return nil, err
		}
		ss.CreatedAt = time.Unix(0, created).UTC()
		out = append(out, ss)
	}
	return out, rows.Err()
}

func (s *Store) CreateSavedSearch(ctx context.Context, ss storage.SavedSearch) (storage.SavedSearch, error) {
	ss.CreatedAt = time.Now().UTC()
	err := s.meta.QueryRowContext(ctx, `INSERT INTO saved_searches(name, query, created_at) VALUES(?,?,?) RETURNING id`,
		ss.Name, ss.Query, ss.CreatedAt.UnixNano()).Scan(&ss.ID)
	return ss, err
}

func (s *Store) DeleteSavedSearch(ctx context.Context, id int64) error {
	res, err := s.meta.ExecContext(ctx, `DELETE FROM saved_searches WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return storage.ErrNotFound
	}
	return nil
}

// Stats reports disk usage (including WAL files), shard count and stored line count.
func (s *Store) Stats(ctx context.Context) (storage.Stats, error) {
	var st storage.Stats
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return st, err
	}
	for _, e := range entries {
		if info, err := e.Info(); err == nil && !e.IsDir() {
			st.Bytes += info.Size()
		}
	}
	shards := s.shardsDesc(time.Time{}, time.Time{})
	st.Shards = len(shards)
	var oldest sql.NullInt64
	if err := s.meta.QueryRowContext(ctx, `SELECT coalesce(sum(count),0), min(bucket) FROM rollups_hourly`).Scan(&st.Lines, &oldest); err != nil {
		return st, err
	}
	if oldest.Valid {
		st.OldestTime = time.Unix(oldest.Int64, 0).UTC()
	}
	return st, nil
}

func shardBytes(path string) int64 {
	var total int64
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if info, err := os.Stat(path + suffix); err == nil {
			total += info.Size()
		}
	}
	return total
}

func removeShardFiles(path string) error {
	var firstErr error
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if err := os.Remove(path + suffix); err != nil && !os.IsNotExist(err) && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func decodeFields(s string) map[string]string {
	var m map[string]string
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		return nil
	}
	return m
}
