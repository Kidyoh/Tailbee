package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kidyoh/tailbee/internal/model"
	"github.com/kidyoh/tailbee/internal/secrets"
	"github.com/kidyoh/tailbee/internal/storage"
)

// Intelligence data (templates, events, anomalies, incidents, alerting) lives in meta.db.
// Filterable attributes are columns; everything else is a JSON document.
const intelSchema = `
CREATE TABLE IF NOT EXISTS templates (
  id INTEGER PRIMARY KEY,
  source_id INTEGER NOT NULL,
  text TEXT NOT NULL,
  level INTEGER NOT NULL,
  count INTEGER NOT NULL,
  first_seen INTEGER NOT NULL,
  last_seen INTEGER NOT NULL,
  example TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS templates_first_seen ON templates(first_seen);
CREATE TABLE IF NOT EXISTS template_rollups (
  bucket INTEGER NOT NULL,
  template_id INTEGER NOT NULL,
  source_id INTEGER NOT NULL,
  count INTEGER NOT NULL,
  PRIMARY KEY (bucket, template_id)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS template_rollups_hourly (
  bucket INTEGER NOT NULL,
  template_id INTEGER NOT NULL,
  source_id INTEGER NOT NULL,
  count INTEGER NOT NULL,
  PRIMARY KEY (bucket, template_id)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS events (
  id INTEGER PRIMARY KEY,
  ts INTEGER NOT NULL,
  source_id INTEGER NOT NULL,
  kind TEXT NOT NULL,
  data TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS events_ts ON events(ts);
CREATE TABLE IF NOT EXISTS anomalies (
  id INTEGER PRIMARY KEY,
  key TEXT NOT NULL,
  status TEXT NOT NULL,
  start INTEGER NOT NULL,
  end_ts INTEGER NOT NULL,
  incident_id INTEGER NOT NULL DEFAULT 0,
  data TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS anomalies_start ON anomalies(start);
CREATE INDEX IF NOT EXISTS anomalies_status ON anomalies(status);
CREATE INDEX IF NOT EXISTS anomalies_incident ON anomalies(incident_id);
CREATE TABLE IF NOT EXISTS incidents (
  id INTEGER PRIMARY KEY,
  status TEXT NOT NULL,
  start INTEGER NOT NULL,
  end_ts INTEGER NOT NULL,
  data TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS incidents_start ON incidents(start);
CREATE TABLE IF NOT EXISTS suppressions (
  id INTEGER PRIMARY KEY,
  key TEXT NOT NULL,
  until INTEGER NOT NULL,
  data TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS channels (id INTEGER PRIMARY KEY, data TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS alert_rules (id INTEGER PRIMARY KEY, data TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS alert_history (
  id INTEGER PRIMARY KEY,
  ts INTEGER NOT NULL,
  rule_id INTEGER NOT NULL,
  status TEXT NOT NULL,
  data TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS alert_history_ts ON alert_history(ts);
`

func nanos(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixNano()
}

func fromNanos(n int64) time.Time {
	if n == 0 {
		return time.Time{}
	}
	return time.Unix(0, n).UTC()
}

func int64Args(ids []int64) []any {
	out := make([]any, len(ids))
	for i, id := range ids {
		out[i] = id
	}
	return out
}

// ---- templates ----

// LoadTemplates returns every persisted template and the next free template ID.
func (s *Store) LoadTemplates(ctx context.Context) ([]storage.TemplateRecord, int64, error) {
	rows, err := s.meta.QueryContext(ctx, `SELECT id, source_id, text, level, count, first_seen, last_seen, example FROM templates`)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []storage.TemplateRecord
	var maxID int64
	for rows.Next() {
		var t storage.TemplateRecord
		var level int
		var first, last int64
		if err := rows.Scan(&t.ID, &t.SourceID, &t.Text, &level, &t.Count, &first, &last, &t.Example); err != nil {
			return nil, 0, err
		}
		t.Level = model.Level(level)
		t.FirstSeen, t.LastSeen = fromNanos(first), fromNanos(last)
		maxID = max(maxID, t.ID)
		out = append(out, t)
	}
	return out, maxID + 1, rows.Err()
}

// SaveTemplates upserts templates.
func (s *Store) SaveTemplates(ctx context.Context, ts []storage.TemplateRecord) error {
	if len(ts) == 0 {
		return nil
	}
	tx, err := s.meta.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	st, err := tx.PrepareContext(ctx, `INSERT INTO templates(id, source_id, text, level, count, first_seen, last_seen, example) VALUES(?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET text=excluded.text, level=excluded.level, count=excluded.count,
		  first_seen=min(first_seen, excluded.first_seen), last_seen=max(last_seen, excluded.last_seen)`)
	if err != nil {
		return err
	}
	for _, t := range ts {
		if _, err := st.ExecContext(ctx, t.ID, t.SourceID, t.Text, int(t.Level), t.Count, nanos(t.FirstSeen), nanos(t.LastSeen), t.Example); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// writeTemplateRollups adds per-template minute and hour counts for a batch (inside tx).
func writeTemplateRollups(ctx context.Context, tx *sql.Tx, entries []model.Entry) error {
	type key struct{ bucket, tmpl, src int64 }
	minute := map[key]int64{}
	hour := map[key]int64{}
	for i := range entries {
		e := &entries[i]
		if e.TemplateID == 0 {
			continue
		}
		sec := e.TS.Unix()
		minute[key{sec / 60 * 60, e.TemplateID, e.SourceID}]++
		hour[key{sec / 3600 * 3600, e.TemplateID, e.SourceID}]++
	}
	for table, m := range map[string]map[key]int64{"template_rollups": minute, "template_rollups_hourly": hour} {
		if len(m) == 0 {
			continue
		}
		st, err := tx.PrepareContext(ctx, `INSERT INTO `+table+`(bucket, template_id, source_id, count) VALUES(?,?,?,?)
			ON CONFLICT(bucket, template_id) DO UPDATE SET count = count + excluded.count`)
		if err != nil {
			return err
		}
		for k, n := range m {
			if _, err := st.ExecContext(ctx, k.bucket, k.tmpl, k.src, n); err != nil {
				return err
			}
		}
	}
	return nil
}

// TemplateCounts returns per-template counts over [From, To) in round buckets.
func (s *Store) TemplateCounts(ctx context.Context, req storage.TemplateCountsRequest) (*storage.TemplateCounts, error) {
	if !req.To.After(req.From) {
		return nil, errors.New("template counts need a bounded time range")
	}
	step := PickStep(req.To.Sub(req.From), max(1, req.Buckets))
	if step < time.Minute {
		step = time.Minute
	}
	from := req.From.Truncate(step)
	n := int((req.To.Sub(from) + step - 1) / step)
	out := &storage.TemplateCounts{From: from, Step: step, Buckets: n, Series: map[int64][]int64{}, Totals: map[int64]int64{}}
	lo, hi := req.From.Truncate(time.Minute), req.To
	// Whole hours inside the range come from the hourly rollups; the ragged edges (and any
	// range with sub-hour buckets) from the minute rollups, so partial hours are never
	// counted in full.
	if step >= time.Hour && step%time.Hour == 0 {
		hLo := lo.Truncate(time.Hour)
		if hLo.Before(lo) {
			hLo = hLo.Add(time.Hour)
		}
		hHi := hi.Truncate(time.Hour)
		if hHi.After(hLo) {
			if err := s.addTemplateCounts(ctx, out, "template_rollups", req, lo, hLo); err != nil {
				return nil, err
			}
			if err := s.addTemplateCounts(ctx, out, "template_rollups_hourly", req, hLo, hHi); err != nil {
				return nil, err
			}
			return out, s.addTemplateCounts(ctx, out, "template_rollups", req, hHi, hi)
		}
	}
	return out, s.addTemplateCounts(ctx, out, "template_rollups", req, lo, hi)
}

// addTemplateCounts adds the rows of one rollup table in [lo, hi) to out's buckets.
func (s *Store) addTemplateCounts(ctx context.Context, out *storage.TemplateCounts, table string, req storage.TemplateCountsRequest, lo, hi time.Time) error {
	if !hi.After(lo) {
		return nil
	}
	where := "bucket >= ? AND bucket < ?"
	args := []any{out.From.Unix(), int64(out.Step / time.Second), lo.Unix(), hi.Unix()}
	if len(req.TemplateIDs) > 0 {
		where += fmt.Sprintf(" AND template_id IN (%s)", placeholders(len(req.TemplateIDs)))
		args = append(args, int64Args(req.TemplateIDs)...)
	}
	if len(req.SourceIDs) > 0 {
		where += fmt.Sprintf(" AND source_id IN (%s)", placeholders(len(req.SourceIDs)))
		args = append(args, int64Args(req.SourceIDs)...)
	}
	rows, err := s.meta.QueryContext(ctx, `SELECT template_id, (bucket - ?) / ?, sum(count) FROM `+table+` WHERE `+where+` GROUP BY 1, 2`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, b, c int64
		if err := rows.Scan(&id, &b, &c); err != nil {
			return err
		}
		if b < 0 || int(b) >= out.Buckets {
			continue
		}
		series := out.Series[id]
		if series == nil {
			series = make([]int64, out.Buckets)
			out.Series[id] = series
		}
		series[b] += c
		out.Totals[id] += c
	}
	return rows.Err()
}

// ---- events ----

// RecordEvent stores a container event.
func (s *Store) RecordEvent(ctx context.Context, e storage.Event) (int64, error) {
	data, _ := json.Marshal(e)
	var id int64
	err := s.meta.QueryRowContext(ctx, `INSERT INTO events(ts, source_id, kind, data) VALUES(?,?,?,?) RETURNING id`,
		nanos(e.TS), e.SourceID, e.Kind, string(data)).Scan(&id)
	return id, err
}

// Events lists events, newest first.
func (s *Store) Events(ctx context.Context, q storage.EventQuery) ([]storage.Event, error) {
	where, args := []string{"1"}, []any{}
	if !q.From.IsZero() {
		where, args = append(where, "ts >= ?"), append(args, nanos(q.From))
	}
	if !q.To.IsZero() {
		where, args = append(where, "ts < ?"), append(args, nanos(q.To))
	}
	if len(q.SourceIDs) > 0 {
		where, args = append(where, fmt.Sprintf("source_id IN (%s)", placeholders(len(q.SourceIDs)))), append(args, int64Args(q.SourceIDs)...)
	}
	if len(q.Kinds) > 0 {
		where = append(where, fmt.Sprintf("kind IN (%s)", placeholders(len(q.Kinds))))
		for _, k := range q.Kinds {
			args = append(args, k)
		}
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 500
	}
	rows, err := s.meta.QueryContext(ctx, `SELECT id, data FROM events WHERE `+strings.Join(where, " AND ")+` ORDER BY ts DESC LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []storage.Event{}
	for rows.Next() {
		var id int64
		var data string
		if err := rows.Scan(&id, &data); err != nil {
			return nil, err
		}
		var e storage.Event
		if json.Unmarshal([]byte(data), &e) == nil {
			e.ID = id
			out = append(out, e)
		}
	}
	return out, rows.Err()
}

// ---- anomalies & incidents ----

// SaveAnomaly inserts (ID 0) or updates an anomaly and returns its ID.
func (s *Store) SaveAnomaly(ctx context.Context, a *storage.Anomaly) error {
	data, _ := json.Marshal(a)
	if a.ID == 0 {
		err := s.meta.QueryRowContext(ctx, `INSERT INTO anomalies(key, status, start, end_ts, incident_id, data) VALUES(?,?,?,?,?,?) RETURNING id`,
			a.Key, a.Status, nanos(a.Start), nanos(a.End), a.IncidentID, string(data)).Scan(&a.ID)
		return err
	}
	_, err := s.meta.ExecContext(ctx, `UPDATE anomalies SET key=?, status=?, start=?, end_ts=?, incident_id=?, data=? WHERE id=?`,
		a.Key, a.Status, nanos(a.Start), nanos(a.End), a.IncidentID, string(data), a.ID)
	return err
}

func scanDocs[T any](rows *sql.Rows, setID func(*T, int64)) ([]T, error) {
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		var id int64
		var data string
		if err := rows.Scan(&id, &data); err != nil {
			return nil, err
		}
		var v T
		if err := json.Unmarshal([]byte(data), &v); err != nil {
			continue
		}
		setID(&v, id)
		out = append(out, v)
	}
	return out, rows.Err()
}

// overlap builds a "time ranges overlap [from, to)" condition for start/end_ts columns.
func overlap(from, to time.Time) (string, []any) {
	cond, args := []string{}, []any{}
	if !to.IsZero() {
		cond, args = append(cond, "start < ?"), append(args, nanos(to))
	}
	if !from.IsZero() {
		cond, args = append(cond, "(end_ts = 0 OR end_ts >= ?)"), append(args, nanos(from))
	}
	if len(cond) == 0 {
		return "1", nil
	}
	return strings.Join(cond, " AND "), args
}

func statusCond(statuses []string) (string, []any) {
	if len(statuses) == 0 {
		return "1", nil
	}
	args := make([]any, len(statuses))
	for i, s := range statuses {
		args[i] = s
	}
	return fmt.Sprintf("status IN (%s)", placeholders(len(statuses))), args
}

// Anomalies lists anomalies overlapping the range, newest first.
func (s *Store) Anomalies(ctx context.Context, q storage.AnomalyQuery) ([]storage.Anomaly, error) {
	tc, args := overlap(q.From, q.To)
	sc, sargs := statusCond(q.Status)
	where := tc + " AND " + sc
	args = append(args, sargs...)
	if q.IncidentID != 0 {
		where += " AND incident_id = ?"
		args = append(args, q.IncidentID)
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 1000
	}
	rows, err := s.meta.QueryContext(ctx, `SELECT id, data FROM anomalies WHERE `+where+` ORDER BY start DESC LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, err
	}
	list, err := scanDocs(rows, func(a *storage.Anomaly, id int64) { a.ID = id })
	if err != nil || q.SourceID == 0 {
		return list, err
	}
	filtered := list[:0]
	for _, a := range list {
		for _, sid := range a.SourceIDs {
			if sid == q.SourceID {
				filtered = append(filtered, a)
				break
			}
		}
	}
	return filtered, nil
}

// GetAnomaly returns one anomaly.
func (s *Store) GetAnomaly(ctx context.Context, id int64) (*storage.Anomaly, error) {
	rows, err := s.meta.QueryContext(ctx, `SELECT id, data FROM anomalies WHERE id = ?`, id)
	if err != nil {
		return nil, err
	}
	list, err := scanDocs(rows, func(a *storage.Anomaly, id int64) { a.ID = id })
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, storage.ErrNotFound
	}
	return &list[0], nil
}

// SaveIncident inserts (ID 0) or updates an incident.
func (s *Store) SaveIncident(ctx context.Context, in *storage.Incident) error {
	data, _ := json.Marshal(in)
	if in.ID == 0 {
		return s.meta.QueryRowContext(ctx, `INSERT INTO incidents(status, start, end_ts, data) VALUES(?,?,?,?) RETURNING id`,
			in.Status, nanos(in.Start), nanos(in.End), string(data)).Scan(&in.ID)
	}
	_, err := s.meta.ExecContext(ctx, `UPDATE incidents SET status=?, start=?, end_ts=?, data=? WHERE id=?`,
		in.Status, nanos(in.Start), nanos(in.End), string(data), in.ID)
	return err
}

// Incidents lists incidents overlapping the range, newest first.
func (s *Store) Incidents(ctx context.Context, q storage.IncidentQuery) ([]storage.Incident, error) {
	tc, args := overlap(q.From, q.To)
	sc, sargs := statusCond(q.Status)
	limit := q.Limit
	if limit <= 0 {
		limit = 500
	}
	rows, err := s.meta.QueryContext(ctx, `SELECT id, data FROM incidents WHERE `+tc+` AND `+sc+` ORDER BY start DESC LIMIT ?`, append(append(args, sargs...), limit)...)
	if err != nil {
		return nil, err
	}
	return scanDocs(rows, func(in *storage.Incident, id int64) { in.ID = id })
}

// GetIncident returns one incident.
func (s *Store) GetIncident(ctx context.Context, id int64) (*storage.Incident, error) {
	rows, err := s.meta.QueryContext(ctx, `SELECT id, data FROM incidents WHERE id = ?`, id)
	if err != nil {
		return nil, err
	}
	list, err := scanDocs(rows, func(in *storage.Incident, id int64) { in.ID = id })
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, storage.ErrNotFound
	}
	return &list[0], nil
}

// AddSuppression records an "expected" marker for an anomaly key.
func (s *Store) AddSuppression(ctx context.Context, sp *storage.Suppression) error {
	sp.CreatedAt = time.Now().UTC()
	data, _ := json.Marshal(sp)
	return s.meta.QueryRowContext(ctx, `INSERT INTO suppressions(key, until, data) VALUES(?,?,?) RETURNING id`,
		sp.Key, nanos(sp.Until), string(data)).Scan(&sp.ID)
}

// Suppressions returns suppressions active at now.
func (s *Store) Suppressions(ctx context.Context, now time.Time) ([]storage.Suppression, error) {
	rows, err := s.meta.QueryContext(ctx, `SELECT id, data FROM suppressions WHERE until = 0 OR until > ?`, nanos(now))
	if err != nil {
		return nil, err
	}
	return scanDocs(rows, func(sp *storage.Suppression, id int64) { sp.ID = id })
}

// ---- alerting ----

func (s *Store) saveDoc(ctx context.Context, table string, id *int64, v any) error {
	data, _ := json.Marshal(v)
	return s.saveRaw(ctx, table, id, string(data))
}

func (s *Store) saveRaw(ctx context.Context, table string, id *int64, data string) error {
	if *id == 0 {
		return s.meta.QueryRowContext(ctx, `INSERT INTO `+table+`(data) VALUES(?) RETURNING id`, data).Scan(id)
	}
	res, err := s.meta.ExecContext(ctx, `UPDATE `+table+` SET data = ? WHERE id = ?`, data, *id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return storage.ErrNotFound
	}
	return nil
}

func (s *Store) deleteDoc(ctx context.Context, table string, id int64) error {
	res, err := s.meta.ExecContext(ctx, `DELETE FROM `+table+` WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return storage.ErrNotFound
	}
	return nil
}

// SetSecretBox enables encryption of channel configs at rest and re-saves any channel
// still stored in plain text.
func (s *Store) SetSecretBox(ctx context.Context, b *secrets.Box) (migrated int, err error) {
	s.box = b
	rows, err := s.meta.QueryContext(ctx, `SELECT id, data FROM channels`)
	if err != nil {
		return 0, err
	}
	plain := map[int64]string{}
	for rows.Next() {
		var id int64
		var data string
		if err := rows.Scan(&id, &data); err != nil {
			rows.Close()
			return 0, err
		}
		if !secrets.IsSealed(data) {
			plain[id] = data
		}
	}
	rows.Close()
	for id, data := range plain {
		sealed, err := b.Seal([]byte(data))
		if err != nil {
			return migrated, err
		}
		if _, err := s.meta.ExecContext(ctx, `UPDATE channels SET data = ? WHERE id = ?`, sealed, id); err != nil {
			return migrated, err
		}
		migrated++
	}
	return migrated, nil
}

func (s *Store) SaveChannel(ctx context.Context, c *storage.Channel) error {
	if c.CreatedAt.IsZero() {
		c.CreatedAt = time.Now().UTC()
	}
	if s.box == nil {
		return s.saveDoc(ctx, "channels", &c.ID, c)
	}
	data, _ := json.Marshal(c)
	sealed, err := s.box.Seal(data)
	if err != nil {
		return err
	}
	return s.saveRaw(ctx, "channels", &c.ID, sealed)
}

func (s *Store) DeleteChannel(ctx context.Context, id int64) error {
	return s.deleteDoc(ctx, "channels", id)
}

func (s *Store) Channels(ctx context.Context) ([]storage.Channel, error) {
	rows, err := s.meta.QueryContext(ctx, `SELECT id, data FROM channels ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []storage.Channel{}
	for rows.Next() {
		var id int64
		var data string
		if err := rows.Scan(&id, &data); err != nil {
			return nil, err
		}
		raw := []byte(data)
		if secrets.IsSealed(data) {
			if s.box == nil {
				s.log.Warn("alert channel is encrypted but no secret key is configured; skipping", "channel", id)
				continue
			}
			pt, err := s.box.Open(data)
			if err != nil {
				s.log.Warn("cannot decrypt alert channel; skipping", "channel", id, "err", err)
				continue
			}
			raw = pt
		}
		var c storage.Channel
		if err := json.Unmarshal(raw, &c); err != nil {
			continue
		}
		c.ID = id
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) SaveRule(ctx context.Context, r *storage.AlertRule) error {
	if r.CreatedAt.IsZero() {
		r.CreatedAt = time.Now().UTC()
	}
	return s.saveDoc(ctx, "alert_rules", &r.ID, r)
}

func (s *Store) DeleteRule(ctx context.Context, id int64) error {
	return s.deleteDoc(ctx, "alert_rules", id)
}

func (s *Store) Rules(ctx context.Context) ([]storage.AlertRule, error) {
	rows, err := s.meta.QueryContext(ctx, `SELECT id, data FROM alert_rules ORDER BY id`)
	if err != nil {
		return nil, err
	}
	return scanDocs(rows, func(r *storage.AlertRule, id int64) { r.ID = id })
}

// AddAlertEvent appends to the alert history, or updates the entry when ev already has an
// ID (deliveries to further channels are recorded on the same entry).
func (s *Store) AddAlertEvent(ctx context.Context, ev *storage.AlertEvent) error {
	data, _ := json.Marshal(ev)
	if ev.ID != 0 {
		_, err := s.meta.ExecContext(ctx, `UPDATE alert_history SET status = ?, data = ? WHERE id = ?`, ev.Status, string(data), ev.ID)
		return err
	}
	return s.meta.QueryRowContext(ctx, `INSERT INTO alert_history(ts, rule_id, status, data) VALUES(?,?,?,?) RETURNING id`,
		nanos(ev.TS), ev.RuleID, ev.Status, string(data)).Scan(&ev.ID)
}

// AlertEvents lists history newest first.
func (s *Store) AlertEvents(ctx context.Context, from, to time.Time, ruleID int64, limit int) ([]storage.AlertEvent, error) {
	where, args := []string{"1"}, []any{}
	if !from.IsZero() {
		where, args = append(where, "ts >= ?"), append(args, nanos(from))
	}
	if !to.IsZero() {
		where, args = append(where, "ts < ?"), append(args, nanos(to))
	}
	if ruleID != 0 {
		where, args = append(where, "rule_id = ?"), append(args, ruleID)
	}
	if limit <= 0 {
		limit = 500
	}
	rows, err := s.meta.QueryContext(ctx, `SELECT id, data FROM alert_history WHERE `+strings.Join(where, " AND ")+` ORDER BY ts DESC LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, err
	}
	return scanDocs(rows, func(e *storage.AlertEvent, id int64) { e.ID = id })
}

// pruneIntel removes intelligence data older than cutoff.
func (s *Store) pruneIntel(ctx context.Context, cutoff time.Time) error {
	stmts := []struct {
		q   string
		arg any
	}{
		{`DELETE FROM template_rollups WHERE bucket < ?`, cutoff.Unix()},
		{`DELETE FROM template_rollups_hourly WHERE bucket < ?`, cutoff.Unix()},
		{`DELETE FROM templates WHERE last_seen < ?`, nanos(cutoff)},
		{`DELETE FROM events WHERE ts < ?`, nanos(cutoff)},
		{`DELETE FROM anomalies WHERE end_ts != 0 AND end_ts < ?`, nanos(cutoff)},
		{`DELETE FROM incidents WHERE end_ts != 0 AND end_ts < ?`, nanos(cutoff)},
		{`DELETE FROM alert_history WHERE ts < ?`, nanos(cutoff)},
	}
	for _, st := range stmts {
		if _, err := s.meta.ExecContext(ctx, st.q, st.arg); err != nil {
			return err
		}
	}
	return nil
}
