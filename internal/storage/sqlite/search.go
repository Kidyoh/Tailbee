package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kidyoh/tailbee/internal/ingest"
	"github.com/kidyoh/tailbee/internal/model"
	"github.com/kidyoh/tailbee/internal/storage"
	"github.com/kidyoh/tailbee/internal/storage/query"
)

const (
	defaultLimit   = 200
	maxLimit       = 5000
	defaultMaxScan = 200_000
	regexPageSize  = 2000
)

// compiled is a query translated into a SQL WHERE clause for the logs table (alias l).
type compiled struct {
	where []string
	args  []any
	empty bool // a positive source filter matched nothing: no results possible
	regex []query.Regex
	// match is the positive FTS5 expression, kept out of where so searches can drive the
	// query from the full-text index (streaming newest-first) instead of materialising
	// every match.
	match string
}

func (c *compiled) add(cond string, args ...any) {
	c.where = append(c.where, cond)
	c.args = append(c.args, args...)
}

func (c *compiled) clause() string {
	if len(c.where) == 0 {
		return "1"
	}
	return strings.Join(c.where, " AND ")
}

// fullClause is clause plus the full-text condition, for aggregate queries.
func (c *compiled) fullClause() (string, []any) {
	if c.match == "" {
		return c.clause(), c.args
	}
	return c.clause() + " AND l.id IN (SELECT rowid FROM logs_fts WHERE logs_fts MATCH ?)", append(append([]any{}, c.args...), c.match)
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

// effectiveRange intersects the request window with the query's since/until.
func effectiveRange(q *query.Query, from, to time.Time) (time.Time, time.Time) {
	if q != nil {
		if !q.Since.IsZero() && (from.IsZero() || q.Since.After(from)) {
			from = q.Since
		}
		if !q.Until.IsZero() && (to.IsZero() || q.Until.Before(to)) {
			to = q.Until
		}
	}
	return from, to
}

func (s *Store) compile(q *query.Query, from, to time.Time) *compiled {
	c := &compiled{}
	if !from.IsZero() {
		c.add("l.ts >= ?", from.UnixNano())
	}
	if !to.IsZero() {
		c.add("l.ts < ?", to.UnixNano())
	}
	if q == nil {
		return c
	}
	sources := s.Sources()
	var prefilters []string
	for i := range q.Filters {
		f := &q.Filters[i]
		switch {
		case f.Key == query.KeyLevel:
			op := "IN"
			if f.Negate {
				op = "NOT IN"
			}
			args := make([]any, len(f.Levels))
			for j, l := range f.Levels {
				args[j] = int(l)
			}
			if len(args) == 0 {
				if !f.Negate {
					c.empty = true
				}
				continue
			}
			c.add(fmt.Sprintf("l.level %s (%s)", op, placeholders(len(args))), args...)
		case query.IsSourceFilter(f.Key):
			var ids []any
			for j := range sources {
				if query.MatchContainer(f, &sources[j]) {
					ids = append(ids, sources[j].SourceID)
				}
			}
			if len(ids) == 0 {
				if !f.Negate {
					c.empty = true
				}
				continue
			}
			op := "IN"
			if f.Negate {
				op = "NOT IN"
			}
			c.add(fmt.Sprintf("l.source_id %s (%s)", op, placeholders(len(ids))), ids...)
		case f.Key == query.KeyStream:
			args := make([]any, len(f.Values))
			for j, v := range f.Values {
				st := model.StreamStdout
				if v == "stderr" {
					st = model.StreamStderr
				}
				args[j] = int(st)
			}
			op := "IN"
			if f.Negate {
				op = "NOT IN"
			}
			c.add(fmt.Sprintf("l.stream %s (%s)", op, placeholders(len(args))), args...)
		case f.Key == query.KeyTemplate:
			args := make([]any, len(f.Values))
			for j, v := range f.Values {
				args[j], _ = strconv.ParseInt(v, 10, 64)
			}
			op := "IN"
			if f.Negate {
				op = "NOT IN"
			}
			c.add(fmt.Sprintf("coalesce(l.template_id, 0) %s (%s)", op, placeholders(len(args))), args...)
		case f.Key == query.KeyRequestID:
			cond, args := valueCond("l.request_id", f)
			c.addNegatable(cond, f.Negate, args...)
		case f.Key == query.KeyField:
			cond, args := valueCond(fieldExpr(f.Field), f)
			c.addNegatable(cond, f.Negate, args...)
			if !f.Negate {
				if pre := fieldPrefilter(f); pre != "" {
					prefilters = append(prefilters, pre)
				}
			}
		}
	}

	pos := prefilters
	var neg []string
	for _, t := range q.Text {
		term := ftsTerm(t)
		if term == "" {
			continue
		}
		if t.Negate {
			neg = append(neg, term)
		} else {
			pos = append(pos, term)
		}
	}
	if len(pos) > 0 {
		c.match = strings.Join(pos, " AND ")
	}
	if len(neg) > 0 {
		c.add("l.id NOT IN (SELECT rowid FROM logs_fts WHERE logs_fts MATCH ?)", strings.Join(neg, " OR "))
	}
	c.regex = q.Regex
	return c
}

func (c *compiled) addNegatable(cond string, negate bool, args ...any) {
	if negate {
		cond = "NOT coalesce(" + cond + ", 0)"
	}
	c.add(cond, args...)
}

// valueCond builds a comparison for a request_id or JSON field filter.
func valueCond(expr string, f *query.Filter) (string, []any) {
	if f.Cmp != query.CmpEq {
		n, _ := strconv.ParseFloat(f.Values[0], 64)
		return fmt.Sprintf("CAST(%s AS REAL) %s ?", expr, f.Cmp), []any{n}
	}
	parts := make([]string, 0, len(f.Values))
	args := make([]any, 0, len(f.Values))
	for _, v := range f.Values {
		if strings.Contains(v, "*") {
			parts = append(parts, fmt.Sprintf("lower(%s) GLOB ?", expr))
			args = append(args, strings.ToLower(globEscape(v)))
		} else {
			parts = append(parts, fmt.Sprintf("%s = ? COLLATE NOCASE", expr))
			args = append(args, v)
		}
	}
	return "(" + strings.Join(parts, " OR ") + ")", args
}

// fieldExpr is the SQL value of an extracted field. Non-JSON lines keep flattened fields in
// the fields column; JSON lines are read from the message itself (nested keys as a path),
// rendered the way the parser flattens them (booleans and null as words, numbers as text).
func fieldExpr(field string) string {
	sqlq := func(s string) string { return strings.ReplaceAll(s, `'`, `''`) }
	jsq := func(s string) string { return strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `"`, `\"`) }
	flat := fmt.Sprintf(`json_extract(l.fields, '$."%s"')`, sqlq(jsq(field)))
	fromMsg := func(path string) string {
		p := sqlq(path)
		return fmt.Sprintf(`CASE json_type(l.message, '%s') WHEN 'true' THEN 'true' WHEN 'false' THEN 'false' WHEN 'null' THEN 'null' ELSE CAST(json_extract(l.message, '%s') AS TEXT) END`, p, p)
	}
	segs := strings.Split(field, ".")
	for i, s := range segs {
		segs[i] = `"` + jsq(s) + `"`
	}
	msg := fromMsg("$." + strings.Join(segs, "."))
	if len(segs) > 1 {
		// a top-level key may itself contain dots
		msg = fmt.Sprintf("coalesce(%s, %s)", msg, fromMsg(`$."`+jsq(field)+`"`))
	}
	return fmt.Sprintf("(CASE WHEN l.is_json THEN %s ELSE %s END)", msg, flat)
}

var plainValueRe = regexp.MustCompile(`^[A-Za-z0-9._:/-]+$`)

// fieldPrefilter returns an FTS5 expression every line matching an equality field filter
// must satisfy: the value occurs in the raw line. It lets rare field values be found via the
// full-text index instead of a scan. Returns "" when the values can't be expressed safely.
func fieldPrefilter(f *query.Filter) string {
	if f.Cmp != query.CmpEq || len(f.Values) == 0 {
		return ""
	}
	terms := make([]string, 0, len(f.Values))
	for _, v := range f.Values {
		if !plainValueRe.MatchString(v) || !hasWordChar(v) {
			return ""
		}
		terms = append(terms, `"`+v+`"`)
	}
	if len(terms) == 1 {
		return terms[0]
	}
	return "(" + strings.Join(terms, " OR ") + ")"
}

// globEscape escapes GLOB metacharacters except '*'.
func globEscape(v string) string {
	r := strings.NewReplacer("?", "[?]", "[", "[[]")
	return r.Replace(v)
}

// ftsTerm renders a text term as an FTS5 expression: a quoted phrase, optionally prefix.
// Returns "" for terms with no indexable characters.
func ftsTerm(t query.Text) string {
	v := strings.TrimSpace(t.Value)
	if !hasWordChar(v) {
		return ""
	}
	out := `"` + strings.ReplaceAll(v, `"`, `""`) + `"`
	if t.Prefix {
		out += "*"
	}
	return out
}

func hasWordChar(s string) bool {
	for _, r := range s {
		if r > 127 || (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			return true
		}
	}
	return false
}

const selectCols = `l.id, l.ts, l.source_id, l.stream, l.level, l.message, l.fields, l.request_id, l.is_json, l.template_id`

func scanEntry(rows interface{ Scan(...any) error }) (model.Entry, error) {
	var e model.Entry
	var ts int64
	var stream, level int
	var fields, rid sql.NullString
	var isJSON int
	var tmpl sql.NullInt64
	if err := rows.Scan(&e.ID, &ts, &e.SourceID, &stream, &level, &e.Message, &fields, &rid, &isJSON, &tmpl); err != nil {
		return e, err
	}
	e.TemplateID = tmpl.Int64
	if isJSON == 1 {
		e.JSON = true
		e.Fields = ingest.JSONFields(e.Message)
	}
	e.TS = time.Unix(0, ts).UTC()
	e.Stream = model.Stream(stream)
	e.Level = model.Level(level)
	e.RequestID = rid.String
	if fields.Valid && fields.String != "" {
		e.Fields = decodeFields(fields.String)
	}
	return e, nil
}

// ftsJoin drives text queries from the FTS index. CROSS JOIN pins the join order: left to
// itself, SQLite may prefer walking logs_source_ts and probing the FTS MATCH once per row,
// which re-evaluates the phrase query each time and is orders of magnitude slower.
const ftsJoin = "logs_fts CROSS JOIN logs l ON l.id = logs_fts.rowid"

// Search returns matching entries newest first, walking day shards until the page is full.
func (s *Store) Search(ctx context.Context, req storage.SearchRequest) (*storage.SearchResult, error) {
	limit := req.Limit
	if limit <= 0 {
		limit = defaultLimit
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	maxScan := req.MaxScan
	if maxScan <= 0 {
		maxScan = defaultMaxScan
	}
	from, to := effectiveRange(req.Query, req.From, req.To)
	c := s.compile(req.Query, from, to)
	res := &storage.SearchResult{Entries: make([]model.Entry, 0, min(limit, 512))}
	if c.empty || (!from.IsZero() && !to.IsZero() && !to.After(from)) {
		return res, nil
	}

	cursor := req.Before
	// Fetch one extra row to know whether another page exists.
	want := limit + 1
	for _, sh := range s.shardsDesc(from, to) {
		if c.match != "" && cursor != nil {
			// Text search pages by ID within a day shard; IDs are not ordered across shards
			// (backfilled lines get new IDs), so the cursor only applies to its own shard.
			cday := dayStart(time.Unix(0, cursor.TS))
			if sh.day.After(cday) {
				continue
			}
			if sh.day.Before(cday) {
				cursor = nil
			}
		}
		for len(res.Entries) < want {
			pageSize := want - len(res.Entries)
			if len(c.regex) > 0 {
				pageSize = regexPageSize
			}
			where, args := c.clause(), append([]any{}, c.args...)
			var sqlText string
			if c.match != "" {
				// Text search: walk the FTS index by rowid (ingest order, newest first) and stop
				// at the page size. IDs follow ingest order, so this is newest-first in practice.
				if cursor != nil {
					where += " AND l.id < ?"
					args = append(args, cursor.ID)
				}
				args = append([]any{c.match}, append(args, pageSize)...)
				sqlText = "SELECT " + selectCols + " FROM " + ftsJoin + " WHERE logs_fts MATCH ? AND " + where +
					" ORDER BY logs_fts.rowid DESC LIMIT ?"
			} else {
				if cursor != nil {
					where += " AND (l.ts < ? OR (l.ts = ? AND l.id < ?))"
					args = append(args, cursor.TS, cursor.TS, cursor.ID)
				}
				args = append(args, pageSize)
				sqlText = "SELECT " + selectCols + " FROM logs l WHERE " + where + " ORDER BY l.ts DESC, l.id DESC LIMIT ?"
			}
			rows, err := sh.db.QueryContext(ctx, sqlText, args...)
			if err != nil {
				return nil, fmt.Errorf("search: %w", err)
			}
			n := 0
			for rows.Next() {
				e, err := scanEntry(rows)
				if err != nil {
					rows.Close()
					return nil, err
				}
				n++
				res.Scanned++
				cursor = &storage.Cursor{TS: e.TS.UnixNano(), ID: e.ID}
				if matchRegex(c.regex, &e) && len(res.Entries) < want {
					res.Entries = append(res.Entries, e)
				}
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return nil, err
			}
			if n < pageSize {
				break // shard exhausted
			}
			if res.Scanned >= maxScan {
				res.Truncated = true
				break
			}
		}
		if len(res.Entries) >= want || res.Truncated {
			break
		}
	}
	if len(res.Entries) > limit {
		res.Entries = res.Entries[:limit]
		last := res.Entries[limit-1]
		res.Next = &storage.Cursor{TS: last.TS.UnixNano(), ID: last.ID}
	} else if res.Truncated && cursor != nil {
		res.Next = cursor
	}
	return res, nil
}

func matchRegex(rs []query.Regex, e *model.Entry) bool {
	if len(rs) == 0 {
		return true
	}
	plain := ingest.StripANSI(e.Message)
	for _, r := range rs {
		if r.Re.MatchString(plain) == r.Negate {
			return false
		}
	}
	return true
}

// shardsForID orders shards so those whose ID bounds contain id are tried first.
func (s *Store) shardsForID(id int64) []*shard {
	all := s.shardsDesc(time.Time{}, time.Time{})
	var hit, rest []*shard
	for _, sh := range all {
		if id >= sh.minID.Load() && id <= sh.maxID.Load() {
			hit = append(hit, sh)
		} else {
			rest = append(rest, sh)
		}
	}
	return append(hit, rest...)
}

// Get returns one entry by ID.
func (s *Store) Get(ctx context.Context, id int64) (*model.Entry, error) {
	for _, sh := range s.shardsForID(id) {
		row := sh.db.QueryRowContext(ctx, "SELECT "+selectCols+" FROM logs l WHERE l.id = ?", id)
		e, err := scanEntry(row)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		return &e, nil
	}
	return nil, storage.ErrNotFound
}

// Context returns entries around id: older (newest first is reversed to chronological) and newer.
func (s *Store) Context(ctx context.Context, id int64, before, after int, sourceID int64) (*model.Entry, []model.Entry, []model.Entry, error) {
	anchor, err := s.Get(ctx, id)
	if err != nil {
		return nil, nil, nil, err
	}
	ts := anchor.TS.UnixNano()
	srcCond, srcArgs := "", []any{}
	if sourceID != 0 {
		srcCond = " AND l.source_id = ?"
		srcArgs = append(srcArgs, sourceID)
	}

	var older []model.Entry
	for _, sh := range s.shardsDesc(time.Time{}, anchor.TS.Add(time.Nanosecond)) {
		if len(older) >= before {
			break
		}
		args := append([]any{ts, ts, id}, srcArgs...)
		args = append(args, before-len(older))
		got, err := queryEntries(ctx, sh.db, "SELECT "+selectCols+" FROM logs l WHERE (l.ts < ? OR (l.ts = ? AND l.id < ?))"+srcCond+
			" ORDER BY l.ts DESC, l.id DESC LIMIT ?", args...)
		if err != nil {
			return nil, nil, nil, err
		}
		older = append(older, got...)
	}
	// chronological order
	for i, j := 0, len(older)-1; i < j; i, j = i+1, j-1 {
		older[i], older[j] = older[j], older[i]
	}

	var newer []model.Entry
	asc := s.shardsDesc(anchor.TS, time.Time{})
	for i := len(asc) - 1; i >= 0 && len(newer) < after; i-- {
		args := append([]any{ts, ts, id}, srcArgs...)
		args = append(args, after-len(newer))
		got, err := queryEntries(ctx, asc[i].db, "SELECT "+selectCols+" FROM logs l WHERE (l.ts > ? OR (l.ts = ? AND l.id > ?))"+srcCond+
			" ORDER BY l.ts ASC, l.id ASC LIMIT ?", args...)
		if err != nil {
			return nil, nil, nil, err
		}
		newer = append(newer, got...)
	}
	return anchor, older, newer, nil
}

func queryEntries(ctx context.Context, db *sql.DB, q string, args ...any) ([]model.Entry, error) {
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Entry
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// niceSteps are the bucket widths histograms snap to.
var niceSteps = []time.Duration{
	time.Second, 2 * time.Second, 5 * time.Second, 10 * time.Second, 15 * time.Second, 30 * time.Second,
	time.Minute, 2 * time.Minute, 5 * time.Minute, 10 * time.Minute, 15 * time.Minute, 30 * time.Minute,
	time.Hour, 2 * time.Hour, 3 * time.Hour, 6 * time.Hour, 12 * time.Hour, 24 * time.Hour,
}

// PickStep returns the smallest nice step yielding at most buckets buckets over span.
func PickStep(span time.Duration, buckets int) time.Duration {
	if buckets <= 0 {
		buckets = 120
	}
	for _, st := range niceSteps {
		if span/st <= time.Duration(buckets) {
			return st
		}
	}
	return niceSteps[len(niceSteps)-1] * time.Duration((span/time.Duration(buckets))/niceSteps[len(niceSteps)-1]+1)
}

// Histogram returns bucketed counts. Metadata-only queries with minute-or-larger buckets are
// served from rollups; anything else scans the shards.
func (s *Store) Histogram(ctx context.Context, req storage.HistogramRequest) (*storage.Histogram, error) {
	from, to := effectiveRange(req.Query, req.From, req.To)
	if from.IsZero() || to.IsZero() || !to.After(from) {
		return nil, errors.New("histogram needs a bounded time range")
	}
	if req.GroupBy == "" {
		req.GroupBy = storage.GroupByLevel
	}
	step := PickStep(to.Sub(from), req.Buckets)
	// Buckets are aligned to round boundaries, but only data inside [rangeFrom, to) counts,
	// so the first bucket may be partial.
	rangeFrom := from
	from = from.Truncate(step)
	n := int((to.Sub(from) + step - 1) / step)
	h := &storage.Histogram{From: from, Step: step, Counts: map[string][]int64{}, Total: make([]int64, n)}
	add := func(bucket int, key string, count int64) {
		if bucket < 0 || bucket >= n {
			return
		}
		series := h.Counts[key]
		if series == nil {
			series = make([]int64, n)
			h.Counts[key] = series
		}
		series[bucket] += count
		h.Total[bucket] += count
	}
	keyOf := func(level int, source int64) string {
		if req.GroupBy == storage.GroupBySource {
			return strconv.FormatInt(source, 10)
		}
		return model.Level(level).String()
	}

	useRollups := step >= time.Minute && (req.Query == nil || !req.Query.HasContentTerms())
	c := s.compile(req.Query, time.Time{}, time.Time{})
	if c.empty {
		return h, nil
	}
	if useRollups {
		h.FromRollups = true
		where := strings.ReplaceAll(c.clause(), "l.source_id", "source_id")
		where = strings.ReplaceAll(where, "l.level", "level")
		stepSec := int64(step / time.Second)
		// Whole hours come from the hourly rollups (~60x smaller); the ragged edges from the
		// minute rollups, so a range that does not start on the hour is not over-counted.
		type seg struct {
			table  string
			lo, hi int64
		}
		segs := []seg{{"rollups", rangeFrom.Unix(), to.Unix()}}
		if step >= time.Hour && step%time.Hour == 0 {
			hLo := rangeFrom.Truncate(time.Hour)
			if hLo.Before(rangeFrom) {
				hLo = hLo.Add(time.Hour)
			}
			if hHi := to.Truncate(time.Hour); hHi.After(hLo) {
				segs = []seg{{"rollups", rangeFrom.Unix(), hLo.Unix()}, {"rollups_hourly", hLo.Unix(), hHi.Unix()}, {"rollups", hHi.Unix(), to.Unix()}}
			}
		}
		for _, sg := range segs {
			if sg.hi <= sg.lo {
				continue
			}
			args := append([]any{from.Unix(), stepSec, sg.lo, sg.hi}, c.args...)
			rows, err := s.meta.QueryContext(ctx, `SELECT (bucket - ?) / ?, level, source_id, sum(count) FROM `+sg.table+`
				WHERE bucket >= ? AND bucket < ? AND `+where+` GROUP BY 1, 2, 3`, args...)
			if err != nil {
				return nil, fmt.Errorf("histogram rollups: %w", err)
			}
			for rows.Next() {
				var b, src, cnt int64
				var level int
				if err := rows.Scan(&b, &level, &src, &cnt); err != nil {
					rows.Close()
					return nil, err
				}
				add(int(b), keyOf(level, src), cnt)
			}
			err = rows.Err()
			rows.Close()
			if err != nil {
				return nil, err
			}
		}
		return h, nil
	}

	c = s.compile(req.Query, rangeFrom, to)
	if len(c.regex) > 0 {
		return s.histogramScan(ctx, req.Query, rangeFrom, to, h, add, keyOf)
	}

	// Very large ranges are estimated from a deterministic 1-in-N sample of row IDs so that
	// content histograms stay interactive; the UI labels them as approximate.
	h.SampleRate = 1
	if est := s.estimateRows(ctx, c, rangeFrom, to); est > histSampleThreshold {
		h.SampleRate = int((est + histSampleTarget - 1) / histSampleTarget)
	}
	scale := int64(h.SampleRate)
	var where string
	var whereArgs []any
	var fromSQL string
	if c.match != "" {
		// Drive from the full-text index so only matching rows are joined.
		fromSQL = ftsJoin
		where, whereArgs = "logs_fts MATCH ? AND "+c.clause(), append([]any{c.match}, c.args...)
		if scale > 1 {
			where = fmt.Sprintf("logs_fts.rowid %% %d = 0 AND ", scale) + where
		}
	} else {
		fromSQL = "logs l"
		where, whereArgs = c.clause(), c.args
		if scale > 1 {
			where = fmt.Sprintf("l.id %% %d = 0 AND ", scale) + where
		}
	}

	// Day shards are independent databases, so scan them in parallel.
	var (
		mu       sync.Mutex
		wg       sync.WaitGroup
		firstErr error
		sem      = make(chan struct{}, runtime.GOMAXPROCS(0))
	)
	for _, sh := range s.shardsDesc(rangeFrom, to) {
		wg.Add(1)
		sem <- struct{}{}
		go func(sh *shard) {
			defer func() { <-sem; wg.Done() }()
			args := append([]any{from.UnixNano(), int64(step)}, whereArgs...)
			rows, err := sh.db.QueryContext(ctx, `SELECT (l.ts - ?) / ?, l.level, l.source_id, count(*) FROM `+fromSQL+` WHERE `+where+` GROUP BY 1, 2, 3`, args...)
			if err == nil {
				defer rows.Close()
				for rows.Next() {
					var b, src, cnt int64
					var level int
					if err = rows.Scan(&b, &level, &src, &cnt); err != nil {
						break
					}
					mu.Lock()
					add(int(b), keyOf(level, src), cnt*scale)
					mu.Unlock()
				}
				if err == nil {
					err = rows.Err()
				}
			}
			if err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = fmt.Errorf("histogram: %w", err)
				}
				mu.Unlock()
			}
		}(sh)
	}
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	return h, nil
}

// histogramScan counts regex queries by paging through search results (bounded by MaxScan).
func (s *Store) histogramScan(ctx context.Context, q *query.Query, from, to time.Time, h *storage.Histogram,
	add func(int, string, int64), keyOf func(int, int64) string) (*storage.Histogram, error) {
	var cursor *storage.Cursor
	scanned := 0
	for scanned < defaultMaxScan {
		res, err := s.Search(ctx, storage.SearchRequest{Query: q, From: from, To: to, Limit: maxLimit, Before: cursor, MaxScan: defaultMaxScan - scanned})
		if err != nil {
			return nil, err
		}
		for _, e := range res.Entries {
			add(int(e.TS.Sub(h.From)/h.Step), keyOf(int(e.Level), e.SourceID), 1)
		}
		scanned += res.Scanned
		if res.Next == nil {
			break
		}
		cursor = res.Next
	}
	h.Partial = scanned >= defaultMaxScan
	return h, nil
}

var (
	histSampleThreshold int64 = 1_500_000 // rows in range above which content histograms sample
	histSampleTarget    int64 = 400_000   // approximate rows examined when sampling
)

// estimateRows uses rollups to estimate how many rows in [from, to) pass the metadata filters.
func (s *Store) estimateRows(ctx context.Context, c *compiled, from, to time.Time) int64 {
	var meta []string
	var args []any
	argi := 0
	for _, w := range c.where {
		n := strings.Count(w, "?")
		if strings.HasPrefix(w, "l.level ") || strings.HasPrefix(w, "l.source_id ") {
			meta = append(meta, strings.TrimPrefix(w, "l."))
			args = append(args, c.args[argi:argi+n]...)
		}
		argi += n
	}
	cond := "1"
	if len(meta) > 0 {
		cond = strings.Join(meta, " AND ")
	}
	var est int64
	q := `SELECT coalesce(sum(count), 0) FROM rollups_hourly WHERE bucket >= ? AND bucket < ? AND ` + cond
	_ = s.meta.QueryRowContext(ctx, q, append([]any{from.Truncate(time.Hour).Unix(), to.Unix()}, args...)...).Scan(&est)
	return est
}

// Fields samples matching entries and summarises their extracted fields.
func (s *Store) Fields(ctx context.Context, req storage.SearchRequest) (*storage.FieldsResult, error) {
	if req.Limit <= 0 {
		req.Limit = 1000
	}
	res, err := s.Search(ctx, req)
	if err != nil {
		return nil, err
	}
	type acc struct {
		count   int
		values  map[string]int
		numeric bool
	}
	fields := map[string]*acc{}
	for _, e := range res.Entries {
		for k, v := range e.Fields {
			a := fields[k]
			if a == nil {
				a = &acc{values: map[string]int{}, numeric: true}
				fields[k] = a
			}
			a.count++
			if len(a.values) < 500 || a.values[v] > 0 {
				a.values[v]++
			}
			if a.numeric {
				if _, err := strconv.ParseFloat(v, 64); err != nil {
					a.numeric = false
				}
			}
		}
	}
	out := &storage.FieldsResult{Sampled: len(res.Entries), Fields: make([]storage.FieldStat, 0, len(fields))}
	for name, a := range fields {
		fs := storage.FieldStat{Name: name, Count: a.count, Distinct: len(a.values), Numeric: a.numeric}
		for v, n := range a.values {
			fs.Top = append(fs.Top, storage.FieldValue{Value: v, Count: n})
		}
		sort.Slice(fs.Top, func(i, j int) bool {
			if fs.Top[i].Count != fs.Top[j].Count {
				return fs.Top[i].Count > fs.Top[j].Count
			}
			return fs.Top[i].Value < fs.Top[j].Value
		})
		if len(fs.Top) > 8 {
			fs.Top = fs.Top[:8]
		}
		out.Fields = append(out.Fields, fs)
	}
	// Low-cardinality fields (status, route, level) are the useful facets; nearly-unique
	// ones (timestamps, IDs) go last.
	unique := func(f storage.FieldStat) bool { return f.Distinct > 50 && f.Distinct*3 > f.Count }
	sort.Slice(out.Fields, func(i, j int) bool {
		if ui, uj := unique(out.Fields[i]), unique(out.Fields[j]); ui != uj {
			return uj
		}
		if out.Fields[i].Count != out.Fields[j].Count {
			return out.Fields[i].Count > out.Fields[j].Count
		}
		return out.Fields[i].Name < out.Fields[j].Name
	})
	return out, nil
}
