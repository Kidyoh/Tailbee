package query

import (
	"errors"
	"testing"
	"time"

	"github.com/kidyoh/tailbee/internal/model"
)

var now = time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC)

func mustParse(t *testing.T, s string) *Query {
	t.Helper()
	q, err := Parse(s, now)
	if err != nil {
		t.Fatalf("Parse(%q): %v", s, err)
	}
	return q
}

func TestParseSpecExample(t *testing.T) {
	q := mustParse(t, `level:error container:api "timeout" since:2h`)
	if len(q.Filters) != 2 || len(q.Text) != 1 {
		t.Fatalf("got %+v", q)
	}
	if q.Filters[0].Key != KeyLevel || len(q.Filters[0].Levels) != 1 || q.Filters[0].Levels[0] != model.LevelError {
		t.Errorf("level filter = %+v", q.Filters[0])
	}
	if q.Filters[1].Key != KeyContainer || q.Filters[1].Values[0] != "api" {
		t.Errorf("container filter = %+v", q.Filters[1])
	}
	if q.Text[0] != (Text{Value: "timeout", Phrase: true}) {
		t.Errorf("text = %+v", q.Text[0])
	}
	if !q.Since.Equal(now.Add(-2 * time.Hour)) {
		t.Errorf("since = %v", q.Since)
	}
}

func TestParseTerms(t *testing.T) {
	q := mustParse(t, `-healthcheck conn* -level:debug c:api,worker* user_id:42 json.ctx.user:"Jane Doe" duration_ms:>=500 /time(d)?\/out/i -"GET /health"`)
	if len(q.Text) != 3 {
		t.Fatalf("text = %+v", q.Text)
	}
	if !q.Text[0].Negate || q.Text[0].Value != "healthcheck" {
		t.Errorf("text0 = %+v", q.Text[0])
	}
	if !q.Text[1].Prefix || q.Text[1].Value != "conn" {
		t.Errorf("text1 = %+v", q.Text[1])
	}
	if !q.Text[2].Negate || !q.Text[2].Phrase || q.Text[2].Value != "GET /health" {
		t.Errorf("text2 = %+v", q.Text[2])
	}
	f := q.Filters
	if len(f) != 5 {
		t.Fatalf("filters = %+v", f)
	}
	if !f[0].Negate || f[0].Key != KeyLevel {
		t.Errorf("f0 = %+v", f[0])
	}
	if f[1].Key != KeyContainer || len(f[1].Values) != 2 || f[1].Values[1] != "worker*" {
		t.Errorf("f1 = %+v", f[1])
	}
	if f[2].Key != KeyField || f[2].Field != "user_id" || f[2].Values[0] != "42" {
		t.Errorf("f2 = %+v", f[2])
	}
	if f[3].Field != "ctx.user" || f[3].Values[0] != "Jane Doe" {
		t.Errorf("f3 = %+v", f[3])
	}
	if f[4].Cmp != CmpGte || f[4].Values[0] != "500" {
		t.Errorf("f4 = %+v", f[4])
	}
	if len(q.Regex) != 1 || q.Regex[0].Source != `time(d)?/out` || !q.Regex[0].Re.MatchString("TIMED/OUT") {
		t.Errorf("regex = %+v", q.Regex)
	}
}

func TestLevelComparison(t *testing.T) {
	q := mustParse(t, "level:>=warn")
	want := []model.Level{model.LevelWarn, model.LevelError, model.LevelFatal}
	if got := q.Filters[0].Levels; len(got) != len(want) || got[0] != want[0] || got[2] != want[2] {
		t.Fatalf("levels = %v", got)
	}
}

func TestURLIsText(t *testing.T) {
	q := mustParse(t, "http://example.com/x")
	if len(q.Filters) != 0 || len(q.Text) != 1 {
		t.Fatalf("got %+v", q)
	}
}

func TestAbsoluteTimes(t *testing.T) {
	q := mustParse(t, "since:2026-10-14 until:2026-10-14T18:30")
	if !q.Since.Equal(time.Date(2026, 10, 14, 0, 0, 0, 0, time.UTC)) || !q.Until.Equal(time.Date(2026, 10, 14, 18, 30, 0, 0, time.UTC)) {
		t.Fatalf("since=%v until=%v", q.Since, q.Until)
	}
	if q := mustParse(t, "since:7d"); !q.Since.Equal(now.Add(-7 * 24 * time.Hour)) {
		t.Fatalf("since:7d = %v", q.Since)
	}
}

func TestParseErrors(t *testing.T) {
	cases := map[string]int{
		`"unterminated`:      0,
		`level:loud`:         0,
		`foo /bad(regex/`:    4,
		`since:yesterday`:    0,
		`x:>abc`:             0,
		`stream:both`:        0,
		`/abc/g`:             5,
		`container:`:         0,
		`level:>=warn,error`: 0,
	}
	for in, pos := range cases {
		_, err := Parse(in, now)
		var qe *Error
		if !errors.As(err, &qe) {
			t.Errorf("Parse(%q) error = %v, want *Error", in, err)
			continue
		}
		if qe.Pos != pos {
			t.Errorf("Parse(%q) pos = %d, want %d (%s)", in, qe.Pos, pos, qe.Msg)
		}
	}
}

func TestEmpty(t *testing.T) {
	q := mustParse(t, "   ")
	if !q.IsEmpty() || q.HasContentTerms() {
		t.Fatal("expected empty query")
	}
	if mustParse(t, "level:error container:api").HasContentTerms() {
		t.Fatal("metadata-only query should not need content")
	}
	if !mustParse(t, "level:error user:1").HasContentTerms() {
		t.Fatal("field query needs content")
	}
}

func TestWildcard(t *testing.T) {
	cases := []struct {
		p, s string
		want bool
	}{
		{"api", "API", true},
		{"api*", "api-gateway", true},
		{"*gateway", "api-gateway", true},
		{"a*g*y", "api-gateway", true},
		{"api*", "my-api", false},
		{"*", "", true},
	}
	for _, c := range cases {
		if got := Wildcard(c.p, c.s); got != c.want {
			t.Errorf("Wildcard(%q,%q) = %v", c.p, c.s, got)
		}
	}
}

func TestMatcher(t *testing.T) {
	containers := map[int64]*model.Container{
		1: {SourceID: 1, Name: "api", Project: "shop"},
		2: {SourceID: 2, Name: "worker", Project: "shop"},
	}
	lookup := func(id int64) *model.Container { return containers[id] }
	e := &model.Entry{
		SourceID: 1, Level: model.LevelError, TS: now, Stream: model.StreamStderr,
		Plain:  `{"msg":"Upstream timeout","duration_ms":"812"}`,
		Fields: map[string]string{"msg": "Upstream timeout", "duration_ms": "812"},
	}
	cases := map[string]bool{
		``:                          true,
		`level:error container:api`: true,
		`level:warn`:                false,
		`level:>=warn`:              true,
		`-container:api`:            false,
		`project:shop timeout`:      true,
		`"upstream timeout"`:        true,
		`-timeout`:                  false,
		`duration_ms:>800`:          true,
		`duration_ms:<800`:          false,
		`missing:x`:                 false,
		`-missing:x`:                true,
		`/time.?out/i`:              true,
		`-/time.?out/i`:             false,
		`stream:stderr`:             true,
		`stream:stdout`:             false,
		`since:1h`:                  true,
		`until:2h`:                  false,
		`container:work*`:           false,
	}
	for in, want := range cases {
		q := mustParse(t, in)
		if got := q.Matcher(lookup)(e); got != want {
			t.Errorf("Matcher(%q) = %v, want %v", in, got, want)
		}
	}
}
