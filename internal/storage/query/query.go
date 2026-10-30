// Package query implements the Tailbee search language:
//
//	level:error container:api,worker "connection reset" -healthcheck since:2h duration_ms:>500 /time(d)?out/i
//
// Terms are ANDed. A leading '-' negates a term. Known keys (level, container, project,
// service, image, host, stream, request_id, since, until) filter on metadata; any other
// key filters on an extracted JSON/logfmt field.
package query

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/kidyoh/tailbee/internal/model"
)

// Key identifies the kind of a filter term.
type Key string

const (
	KeyLevel     Key = "level"
	KeyContainer Key = "container"
	KeyProject   Key = "project"
	KeyService   Key = "service"
	KeyImage     Key = "image"
	KeyHost      Key = "host"
	KeyStream    Key = "stream"
	KeyRequestID Key = "request_id"
	KeyTemplate  Key = "template"
	KeyField     Key = "field"
)

var keyAliases = map[string]Key{
	"level": KeyLevel, "lvl": KeyLevel, "severity": KeyLevel,
	"container": KeyContainer, "c": KeyContainer, "name": KeyContainer,
	"project": KeyProject, "compose": KeyProject,
	"service": KeyService, "svc": KeyService,
	"image":    KeyImage,
	"host":     KeyHost,
	"stream":   KeyStream,
	"template": KeyTemplate, "pattern": KeyTemplate,
	"request_id": KeyRequestID, "rid": KeyRequestID, "trace": KeyRequestID, "trace_id": KeyRequestID, "req": KeyRequestID,
}

// KnownKeys lists the canonical metadata keys plus time keys, for autocomplete.
var KnownKeys = []string{"level", "container", "project", "service", "image", "host", "stream", "request_id", "template", "since", "until"}

// Cmp is a comparison operator for field filters.
type Cmp string

const (
	CmpEq  Cmp = "="
	CmpGt  Cmp = ">"
	CmpGte Cmp = ">="
	CmpLt  Cmp = "<"
	CmpLte Cmp = "<="
)

// Filter is a key:value term.
type Filter struct {
	Key    Key
	Field  string   // field name when Key == KeyField
	Values []string // ORed; may contain '*' wildcards for Eq
	Cmp    Cmp
	Negate bool
	// Levels is the resolved set for level filters.
	Levels []model.Level
}

// Text is a free-text word or "quoted phrase".
type Text struct {
	Value  string
	Phrase bool
	Prefix bool // trailing '*'
	Negate bool
}

// Regex is a /pattern/flags term.
type Regex struct {
	Source string
	Re     *regexp.Regexp
	Negate bool
}

// Query is a parsed search.
type Query struct {
	Raw     string
	Filters []Filter
	Text    []Text
	Regex   []Regex
	Since   time.Time // zero = unbounded
	Until   time.Time // zero = unbounded
}

// Error is a parse error with a byte span into the input.
type Error struct {
	Pos, End int
	Msg      string
}

func (e *Error) Error() string { return fmt.Sprintf("%s (at %d)", e.Msg, e.Pos) }

// IsEmpty reports whether the query has no constraints at all.
func (q *Query) IsEmpty() bool {
	return len(q.Filters) == 0 && len(q.Text) == 0 && len(q.Regex) == 0 && q.Since.IsZero() && q.Until.IsZero()
}

// HasContentTerms reports whether the query needs message or field content (as opposed to
// only metadata filters that can be answered from rollups).
func (q *Query) HasContentTerms() bool {
	if len(q.Text) > 0 || len(q.Regex) > 0 {
		return true
	}
	for _, f := range q.Filters {
		if f.Key == KeyField || f.Key == KeyRequestID || f.Key == KeyStream || f.Key == KeyTemplate {
			return true
		}
	}
	return false
}

// Parse parses s. Relative times (since:2h) are resolved against now.
func Parse(s string, now time.Time) (*Query, error) {
	p := &parser{src: s, now: now, q: &Query{Raw: s}}
	if err := p.run(); err != nil {
		return nil, err
	}
	return p.q, nil
}

type parser struct {
	src string
	i   int
	now time.Time
	q   *Query
}

func (p *parser) errf(pos, end int, format string, args ...any) *Error {
	return &Error{Pos: pos, End: end, Msg: fmt.Sprintf(format, args...)}
}

func (p *parser) run() error {
	for {
		for p.i < len(p.src) && isSpace(p.src[p.i]) {
			p.i++
		}
		if p.i >= len(p.src) {
			return nil
		}
		if err := p.term(); err != nil {
			return err
		}
	}
}

func (p *parser) term() error {
	start := p.i
	negate := false
	if p.src[p.i] == '-' && p.i+1 < len(p.src) && !isSpace(p.src[p.i+1]) {
		negate = true
		p.i++
	}
	switch p.src[p.i] {
	case '"':
		v, err := p.quoted()
		if err != nil {
			return err
		}
		if v != "" {
			p.q.Text = append(p.q.Text, Text{Value: v, Phrase: true, Negate: negate})
		}
		return nil
	case '/':
		return p.regex(start, negate)
	}

	// key:value or bare word
	ws := p.i
	for p.i < len(p.src) && !isSpace(p.src[p.i]) && p.src[p.i] != ':' && p.src[p.i] != '"' {
		p.i++
	}
	if p.i < len(p.src) && p.src[p.i] == ':' && p.i > ws && isIdent(p.src[ws:p.i]) {
		key := p.src[ws:p.i]
		// URLs such as http://x are text, not a field named "http".
		if !(p.i+2 < len(p.src) && p.src[p.i+1] == '/' && p.src[p.i+2] == '/') {
			p.i++ // ':'
			return p.filter(start, key, negate)
		}
	}
	for p.i < len(p.src) && !isSpace(p.src[p.i]) {
		p.i++
	}
	word := p.src[ws:p.i]
	t := Text{Value: word, Negate: negate}
	if strings.HasSuffix(word, "*") && len(word) > 1 {
		t.Value = strings.TrimSuffix(word, "*")
		t.Prefix = true
	}
	p.q.Text = append(p.q.Text, t)
	return nil
}

func (p *parser) quoted() (string, error) {
	start := p.i
	p.i++ // opening quote
	var b strings.Builder
	for p.i < len(p.src) {
		c := p.src[p.i]
		if c == '\\' && p.i+1 < len(p.src) {
			b.WriteByte(p.src[p.i+1])
			p.i += 2
			continue
		}
		if c == '"' {
			p.i++
			return b.String(), nil
		}
		b.WriteByte(c)
		p.i++
	}
	return "", p.errf(start, len(p.src), "unterminated quote")
}

func (p *parser) regex(start int, negate bool) error {
	p.i++ // '/'
	var b strings.Builder
	closed := false
	for p.i < len(p.src) {
		c := p.src[p.i]
		if c == '\\' && p.i+1 < len(p.src) && p.src[p.i+1] == '/' {
			b.WriteByte('/')
			p.i += 2
			continue
		}
		if c == '/' {
			closed = true
			p.i++
			break
		}
		b.WriteByte(c)
		p.i++
	}
	if !closed {
		return p.errf(start, len(p.src), "unterminated regex")
	}
	flags := ""
	for p.i < len(p.src) && !isSpace(p.src[p.i]) {
		if p.src[p.i] != 'i' {
			return p.errf(p.i, p.i+1, "unknown regex flag %q", p.src[p.i])
		}
		flags = "(?i)"
		p.i++
	}
	src := b.String()
	re, err := regexp.Compile(flags + src)
	if err != nil {
		return p.errf(start, p.i, "invalid regex: %v", err)
	}
	p.q.Regex = append(p.q.Regex, Regex{Source: src, Re: re, Negate: negate})
	return nil
}

func (p *parser) filter(start int, rawKey string, negate bool) error {
	keyEnd := p.i
	var raw string
	if p.i < len(p.src) && p.src[p.i] == '"' {
		v, err := p.quoted()
		if err != nil {
			return err
		}
		raw = v
	} else {
		vs := p.i
		for p.i < len(p.src) && !isSpace(p.src[p.i]) {
			p.i++
		}
		raw = p.src[vs:p.i]
	}
	if raw == "" {
		return p.errf(start, keyEnd, "missing value for %q", rawKey)
	}

	lower := strings.ToLower(rawKey)
	switch lower {
	case "since", "from", "after":
		t, err := parseTime(raw, p.now)
		if err != nil {
			return p.errf(start, p.i, "%v", err)
		}
		p.q.Since = t
		return nil
	case "until", "to", "before":
		t, err := parseTime(raw, p.now)
		if err != nil {
			return p.errf(start, p.i, "%v", err)
		}
		p.q.Until = t
		return nil
	}

	f := Filter{Negate: negate, Cmp: CmpEq}
	if k, ok := keyAliases[lower]; ok {
		f.Key = k
	} else {
		f.Key = KeyField
		f.Field = strings.TrimPrefix(strings.TrimPrefix(rawKey, "json."), "field.")
	}

	value := raw
	for _, op := range []Cmp{CmpGte, CmpLte, CmpGt, CmpLt} {
		if strings.HasPrefix(value, string(op)) {
			f.Cmp = op
			value = value[len(op):]
			break
		}
	}
	if value == "" {
		return p.errf(start, p.i, "missing value for %q", rawKey)
	}

	if f.Key == KeyLevel {
		levels, err := resolveLevels(f.Cmp, value)
		if err != nil {
			return p.errf(start, p.i, "%v", err)
		}
		f.Levels = levels
		f.Values = []string{value}
	} else if f.Cmp != CmpEq {
		if f.Key != KeyField {
			return p.errf(start, p.i, "comparison not supported for %q", rawKey)
		}
		if _, err := strconv.ParseFloat(value, 64); err != nil {
			return p.errf(start, p.i, "comparison needs a number, got %q", value)
		}
		f.Values = []string{value}
	} else {
		f.Values = splitValues(value)
	}
	if f.Key == KeyTemplate {
		for _, v := range f.Values {
			if _, err := strconv.ParseInt(v, 10, 64); err != nil {
				return p.errf(start, p.i, "template needs a numeric id")
			}
		}
	}
	if f.Key == KeyStream {
		for _, v := range f.Values {
			if v != "stdout" && v != "stderr" {
				return p.errf(start, p.i, "stream must be stdout or stderr")
			}
		}
	}
	p.q.Filters = append(p.q.Filters, f)
	return nil
}

func splitValues(v string) []string {
	parts := strings.Split(v, ",")
	out := parts[:0]
	for _, s := range parts {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func resolveLevels(cmp Cmp, value string) ([]model.Level, error) {
	var named []model.Level
	for _, v := range splitValues(value) {
		l, ok := model.ParseLevel(v)
		if !ok {
			return nil, fmt.Errorf("unknown level %q", v)
		}
		named = append(named, l)
	}
	if cmp == CmpEq {
		return named, nil
	}
	if len(named) != 1 {
		return nil, fmt.Errorf("level comparison needs a single level")
	}
	pivot := named[0]
	var out []model.Level
	for _, l := range model.Levels {
		if l == model.LevelUnknown {
			continue
		}
		switch {
		case cmp == CmpGte && l >= pivot, cmp == CmpGt && l > pivot,
			cmp == CmpLte && l <= pivot, cmp == CmpLt && l < pivot:
			out = append(out, l)
		}
	}
	return out, nil
}

// ParseDuration extends time.ParseDuration with d (days) and w (weeks) units.
func ParseDuration(s string) (time.Duration, error) {
	if s == "" {
		return 0, fmt.Errorf("empty duration")
	}
	unit := s[len(s)-1]
	if unit == 'd' || unit == 'w' {
		n, err := strconv.ParseFloat(s[:len(s)-1], 64)
		if err != nil {
			return 0, fmt.Errorf("invalid duration %q", s)
		}
		mult := 24 * time.Hour
		if unit == 'w' {
			mult *= 7
		}
		return time.Duration(n * float64(mult)), nil
	}
	return time.ParseDuration(s)
}

var timeLayouts = []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04", "2006-01-02"}

func parseTime(v string, now time.Time) (time.Time, error) {
	if v == "now" {
		return now, nil
	}
	if d, err := ParseDuration(v); err == nil {
		return now.Add(-d), nil
	}
	for _, layout := range timeLayouts {
		if t, err := time.ParseInLocation(layout, v, time.UTC); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid time %q (use 2h, 7d, or 2006-01-02T15:04)", v)
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

func isIdent(s string) bool {
	for i, r := range s {
		if unicode.IsLetter(r) || r == '_' || r == '@' || (i > 0 && (unicode.IsDigit(r) || r == '.' || r == '-')) {
			continue
		}
		return false
	}
	return s != ""
}
