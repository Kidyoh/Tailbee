// Package sqlite implements storage.Store on embedded SQLite (pure Go, no CGO).
//
// Layout: one meta.db (sources, rollups, checkpoints, saved searches) plus one shard file
// per UTC day (logs-YYYYMMDD.db) holding a logs table and a contentless FTS5 index over the
// ANSI-stripped message. Day shards make age-based retention a file delete and keep
// indexes small; searches walk shards newest-first and stop once the page is full.
package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	_ "modernc.org/sqlite"

	"github.com/kidyoh/tailbee/internal/model"
	"github.com/kidyoh/tailbee/internal/secrets"
	"github.com/kidyoh/tailbee/internal/storage"
)

const shardPrefix = "logs-"

// Store is the SQLite-backed log store.
type Store struct {
	dir  string
	meta *sql.DB
	log  *slog.Logger

	mu     sync.RWMutex
	shards map[int64]*shard // keyed by day start (unix seconds)

	nextID atomic.Int64

	srcMu   sync.RWMutex
	sources map[int64]model.Container
	byExt   map[string]int64

	// box seals alert channel configs (credentials) at rest; nil stores them as plain JSON.
	box *secrets.Box
}

type shard struct {
	day  time.Time
	path string
	db   *sql.DB

	// ID bounds observed in this shard, used to route Get/Context lookups.
	minID atomic.Int64
	maxID atomic.Int64
}

var _ storage.Store = (*Store)(nil)

// Open opens (or creates) a store in dir.
func Open(dir string, log *slog.Logger) (*Store, error) {
	if log == nil {
		log = slog.Default()
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	meta, err := openDB(filepath.Join(dir, "meta.db"), 4)
	if err != nil {
		return nil, err
	}
	s := &Store{
		dir: dir, meta: meta, log: log,
		shards:  map[int64]*shard{},
		sources: map[int64]model.Container{},
		byExt:   map[string]int64{},
	}
	if _, err := meta.Exec(metaSchema + intelSchema + authSchema + fleetSchema); err != nil {
		meta.Close()
		return nil, fmt.Errorf("meta schema: %w", err)
	}
	if err := s.loadSources(); err != nil {
		meta.Close()
		return nil, err
	}
	if err := s.loadShards(); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

func openDB(path string, maxConns int) (*sql.DB, error) {
	dsn := "file:" + path + "?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)" +
		"&_pragma=busy_timeout(10000)&_pragma=cache_size(-4000)&_pragma=temp_store(MEMORY)&_txlock=immediate"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	db.SetMaxOpenConns(maxConns)
	db.SetMaxIdleConns(1)
	db.SetConnMaxIdleTime(time.Minute)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	return db, nil
}

const metaSchema = `
CREATE TABLE IF NOT EXISTS sources (
  id INTEGER PRIMARY KEY,
  ext_id TEXT NOT NULL UNIQUE,
  name TEXT NOT NULL,
  image TEXT NOT NULL DEFAULT '',
  host TEXT NOT NULL DEFAULT '',
  project TEXT NOT NULL DEFAULT '',
  service TEXT NOT NULL DEFAULT '',
  labels TEXT NOT NULL DEFAULT '{}',
  demo INTEGER NOT NULL DEFAULT 0,
  first_seen INTEGER NOT NULL,
  last_seen INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS checkpoints (
  source_id INTEGER PRIMARY KEY,
  ts INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS rollups (
  bucket INTEGER NOT NULL,
  source_id INTEGER NOT NULL,
  level INTEGER NOT NULL,
  count INTEGER NOT NULL,
  PRIMARY KEY (bucket, source_id, level)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS rollups_hourly (
  bucket INTEGER NOT NULL,
  source_id INTEGER NOT NULL,
  level INTEGER NOT NULL,
  count INTEGER NOT NULL,
  PRIMARY KEY (bucket, source_id, level)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS saved_searches (
  id INTEGER PRIMARY KEY,
  name TEXT NOT NULL,
  query TEXT NOT NULL,
  created_at INTEGER NOT NULL
);
`

const shardSchema = `
CREATE TABLE IF NOT EXISTS logs (
  id INTEGER PRIMARY KEY,
  ts INTEGER NOT NULL,
  source_id INTEGER NOT NULL,
  stream INTEGER NOT NULL,
  level INTEGER NOT NULL,
  message TEXT NOT NULL,
  fields TEXT,
  request_id TEXT,
  is_json INTEGER NOT NULL DEFAULT 0,
  template_id INTEGER
);
`

// shardIndexes run after migrations so they can reference columns added later.
const shardIndexes = `
CREATE INDEX IF NOT EXISTS logs_ts ON logs(ts);
CREATE INDEX IF NOT EXISTS logs_source_ts ON logs(source_id, ts);
CREATE INDEX IF NOT EXISTS logs_request_id ON logs(request_id) WHERE request_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS logs_template_ts ON logs(template_id, ts) WHERE template_id IS NOT NULL;
CREATE VIRTUAL TABLE IF NOT EXISTS logs_fts USING fts5(
  body, content='', contentless_delete=1, tokenize='unicode61 remove_diacritics 2'
);
`

func dayStart(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func shardFile(day time.Time) string { return shardPrefix + day.Format("20060102") + ".db" }

func (s *Store) loadShards() error {
	matches, err := filepath.Glob(filepath.Join(s.dir, shardPrefix+"*.db"))
	if err != nil {
		return err
	}
	var maxID int64
	for _, path := range matches {
		name := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(path), shardPrefix), ".db")
		day, err := time.Parse("20060102", name)
		if err != nil {
			continue
		}
		sh, err := s.openShard(day)
		if err != nil {
			return err
		}
		if sh.maxID.Load() > maxID {
			maxID = sh.maxID.Load()
		}
	}
	s.nextID.Store(maxID + 1)
	return nil
}

// openShard opens or creates the shard for day. Caller must hold s.mu (write) or be in Open.
func (s *Store) openShard(day time.Time) (*shard, error) {
	path := filepath.Join(s.dir, shardFile(day))
	db, err := openDB(path, 4)
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec(shardSchema); err != nil {
		db.Close()
		return nil, fmt.Errorf("shard schema %s: %w", path, err)
	}
	if err := migrateShard(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate %s: %w", path, err)
	}
	if _, err := db.Exec(shardIndexes); err != nil {
		db.Close()
		return nil, fmt.Errorf("shard indexes %s: %w", path, err)
	}
	sh := &shard{day: day, path: path, db: db}
	var minID, maxID sql.NullInt64
	if err := db.QueryRow(`SELECT min(id), max(id) FROM logs`).Scan(&minID, &maxID); err != nil {
		db.Close()
		return nil, err
	}
	sh.minID.Store(minID.Int64)
	sh.maxID.Store(maxID.Int64)
	s.shards[day.Unix()] = sh
	return sh, nil
}

// migrateShard adds columns introduced after a shard file was created.
func migrateShard(db *sql.DB) error {
	rows, err := db.Query(`SELECT name FROM pragma_table_info('logs')`)
	if err != nil {
		return err
	}
	have := map[string]bool{}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			rows.Close()
			return err
		}
		have[n] = true
	}
	rows.Close()
	for _, col := range []struct{ name, def string }{
		{"is_json", "INTEGER NOT NULL DEFAULT 0"},
		{"template_id", "INTEGER"},
	} {
		if !have[col.name] {
			if _, err := db.Exec("ALTER TABLE logs ADD COLUMN " + col.name + " " + col.def); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Store) shardFor(day time.Time) (*shard, error) {
	key := day.Unix()
	s.mu.RLock()
	sh := s.shards[key]
	s.mu.RUnlock()
	if sh != nil {
		return sh, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if sh := s.shards[key]; sh != nil {
		return sh, nil
	}
	return s.openShard(day)
}

// shardsDesc returns shards overlapping [from, to) newest first. Zero bounds are open.
func (s *Store) shardsDesc(from, to time.Time) []*shard {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*shard, 0, len(s.shards))
	for _, sh := range s.shards {
		end := sh.day.Add(24 * time.Hour)
		if !from.IsZero() && !end.After(from) {
			continue
		}
		if !to.IsZero() && !sh.day.Before(to) {
			continue
		}
		out = append(out, sh)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].day.After(out[j].day) })
	return out
}

// AllocIDs reserves n IDs.
func (s *Store) AllocIDs(n int) int64 {
	return s.nextID.Add(int64(n)) - int64(n)
}

// Write persists a batch. Entries may span several days.
func (s *Store) Write(ctx context.Context, entries []model.Entry) error {
	if len(entries) == 0 {
		return nil
	}
	byDay := map[int64][]*model.Entry{}
	type rollupKey struct {
		bucket, source int64
		level          model.Level
	}
	rollups := map[rollupKey]int64{}
	hourly := map[rollupKey]int64{}
	checkpoints := map[int64]int64{}
	for i := range entries {
		e := &entries[i]
		d := dayStart(e.TS).Unix()
		byDay[d] = append(byDay[d], e)
		rollups[rollupKey{e.TS.Unix() / 60 * 60, e.SourceID, e.Level}]++
		hourly[rollupKey{e.TS.Unix() / 3600 * 3600, e.SourceID, e.Level}]++
		if ns := e.TS.UnixNano(); ns > checkpoints[e.SourceID] {
			checkpoints[e.SourceID] = ns
		}
	}

	for d, batch := range byDay {
		sh, err := s.shardFor(time.Unix(d, 0).UTC())
		if err != nil {
			return err
		}
		if err := writeShard(ctx, sh, batch); err != nil {
			return fmt.Errorf("write shard %s: %w", filepath.Base(sh.path), err)
		}
	}

	tx, err := s.meta.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rs, err := tx.PrepareContext(ctx, `INSERT INTO rollups(bucket, source_id, level, count) VALUES(?,?,?,?)
		ON CONFLICT(bucket, source_id, level) DO UPDATE SET count = count + excluded.count`)
	if err != nil {
		return err
	}
	for k, n := range rollups {
		if _, err := rs.ExecContext(ctx, k.bucket, k.source, int(k.level), n); err != nil {
			return err
		}
	}
	hs, err := tx.PrepareContext(ctx, `INSERT INTO rollups_hourly(bucket, source_id, level, count) VALUES(?,?,?,?)
		ON CONFLICT(bucket, source_id, level) DO UPDATE SET count = count + excluded.count`)
	if err != nil {
		return err
	}
	for k, n := range hourly {
		if _, err := hs.ExecContext(ctx, k.bucket, k.source, int(k.level), n); err != nil {
			return err
		}
	}
	if err := writeTemplateRollups(ctx, tx, entries); err != nil {
		return err
	}
	cs, err := tx.PrepareContext(ctx, `INSERT INTO checkpoints(source_id, ts) VALUES(?,?)
		ON CONFLICT(source_id) DO UPDATE SET ts = max(ts, excluded.ts)`)
	if err != nil {
		return err
	}
	for src, ts := range checkpoints {
		if _, err := cs.ExecContext(ctx, src, ts); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func writeShard(ctx context.Context, sh *shard, batch []*model.Entry) error {
	tx, err := sh.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	ls, err := tx.PrepareContext(ctx, `INSERT OR IGNORE INTO logs(id, ts, source_id, stream, level, message, fields, request_id, is_json, template_id) VALUES(?,?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		return err
	}
	fs, err := tx.PrepareContext(ctx, `INSERT INTO logs_fts(rowid, body) VALUES(?,?)`)
	if err != nil {
		return err
	}
	minID, maxID := sh.minID.Load(), sh.maxID.Load()
	for _, e := range batch {
		var fields, rid, tmpl any
		isJSON := 0
		if e.JSON {
			isJSON = 1 // fields are read back from the message itself
		} else if f := e.FieldsJSON(); f != "" {
			fields = f
		}
		if e.RequestID != "" {
			rid = e.RequestID
		}
		if e.TemplateID != 0 {
			tmpl = e.TemplateID
		}
		res, err := ls.ExecContext(ctx, e.ID, e.TS.UnixNano(), e.SourceID, int(e.Stream), int(e.Level), e.Message, fields, rid, isJSON, tmpl)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			continue // duplicate ID
		}
		plain := e.Plain
		if plain == "" {
			plain = e.Message
		}
		if _, err := fs.ExecContext(ctx, e.ID, plain); err != nil {
			return err
		}
		if minID == 0 || e.ID < minID {
			minID = e.ID
		}
		if e.ID > maxID {
			maxID = e.ID
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	sh.minID.Store(minID)
	sh.maxID.Store(maxID)
	return nil
}

// Close closes all databases.
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, sh := range s.shards {
		sh.db.Close()
		delete(s.shards, k)
	}
	return s.meta.Close()
}
