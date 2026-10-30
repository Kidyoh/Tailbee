package query

import (
	"strconv"
	"strings"

	"github.com/kidyoh/tailbee/internal/model"
)

// IsSourceFilter reports whether the filter is answered from container metadata.
func IsSourceFilter(k Key) bool {
	switch k {
	case KeyContainer, KeyProject, KeyService, KeyImage, KeyHost:
		return true
	}
	return false
}

// MatchContainer reports whether c satisfies a source filter, ignoring Negate.
func MatchContainer(f *Filter, c *model.Container) bool {
	var subject string
	switch f.Key {
	case KeyContainer:
		for _, v := range f.Values {
			if Wildcard(v, c.Name) || (len(v) >= 6 && strings.HasPrefix(c.ID, v)) {
				return true
			}
		}
		return false
	case KeyProject:
		subject = c.Project
	case KeyService:
		subject = c.Service
	case KeyImage:
		subject = c.Image
	case KeyHost:
		subject = c.Host
	default:
		return true
	}
	for _, v := range f.Values {
		if Wildcard(v, subject) {
			return true
		}
	}
	return false
}

// Wildcard matches s against a case-insensitive pattern where '*' matches any run of characters.
func Wildcard(pattern, s string) bool {
	if !strings.Contains(pattern, "*") {
		return strings.EqualFold(pattern, s)
	}
	pattern, s = strings.ToLower(pattern), strings.ToLower(s)
	parts := strings.Split(pattern, "*")
	if !strings.HasPrefix(s, parts[0]) {
		return false
	}
	s = s[len(parts[0]):]
	last := parts[len(parts)-1]
	for _, part := range parts[1 : len(parts)-1] {
		idx := strings.Index(s, part)
		if idx < 0 {
			return false
		}
		s = s[idx+len(part):]
	}
	return strings.HasSuffix(s, last)
}

// CompareField evaluates a field filter against a value (Negate is ignored).
func CompareField(f *Filter, value string, present bool) bool {
	if !present {
		return false
	}
	if f.Cmp == CmpEq {
		for _, v := range f.Values {
			if Wildcard(v, value) {
				return true
			}
		}
		return false
	}
	a, err1 := strconv.ParseFloat(value, 64)
	b, err2 := strconv.ParseFloat(f.Values[0], 64)
	if err1 != nil || err2 != nil {
		return false
	}
	switch f.Cmp {
	case CmpGt:
		return a > b
	case CmpGte:
		return a >= b
	case CmpLt:
		return a < b
	case CmpLte:
		return a <= b
	}
	return false
}

// Matcher compiles the query into an in-memory predicate, used for live tails.
// lookup resolves a source ID to its container (may return nil).
func (q *Query) Matcher(lookup func(int64) *model.Container) func(*model.Entry) bool {
	texts := make([]Text, len(q.Text))
	for i, t := range q.Text {
		t.Value = strings.ToLower(t.Value)
		texts[i] = t
	}
	return func(e *model.Entry) bool {
		if !q.Since.IsZero() && e.TS.Before(q.Since) {
			return false
		}
		if !q.Until.IsZero() && e.TS.After(q.Until) {
			return false
		}
		var c *model.Container
		for i := range q.Filters {
			f := &q.Filters[i]
			var ok bool
			switch {
			case f.Key == KeyLevel:
				ok = containsLevel(f.Levels, e.Level)
			case f.Key == KeyStream:
				ok = f.Values[0] == e.Stream.String() || (len(f.Values) > 1 && f.Values[1] == e.Stream.String())
			case f.Key == KeyRequestID:
				ok = CompareField(f, e.RequestID, e.RequestID != "")
			case f.Key == KeyTemplate:
				ok = e.TemplateID != 0 && CompareField(f, strconv.FormatInt(e.TemplateID, 10), true)
			case f.Key == KeyField:
				v, present := e.Fields[f.Field]
				ok = CompareField(f, v, present)
			case IsSourceFilter(f.Key):
				if c == nil && lookup != nil {
					c = lookup(e.SourceID)
				}
				ok = c != nil && MatchContainer(f, c)
			}
			if ok == f.Negate {
				return false
			}
		}
		if len(texts) > 0 {
			plain := e.Plain
			if plain == "" {
				plain = e.Message
			}
			lower := strings.ToLower(plain)
			for _, t := range texts {
				if strings.Contains(lower, t.Value) == t.Negate {
					return false
				}
			}
		}
		for _, r := range q.Regex {
			plain := e.Plain
			if plain == "" {
				plain = e.Message
			}
			if r.Re.MatchString(plain) == r.Negate {
				return false
			}
		}
		return true
	}
}

func containsLevel(ls []model.Level, l model.Level) bool {
	for _, x := range ls {
		if x == l {
			return true
		}
	}
	return false
}
