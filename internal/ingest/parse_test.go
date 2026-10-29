package ingest

import (
	"testing"

	"github.com/kidyoh/tailbee/internal/model"
)

func TestStripANSI(t *testing.T) {
	cases := map[string]string{
		"plain":                                    "plain",
		"\x1b[31mred\x1b[0m":                       "red",
		"\x1b[1;38;5;208mbold\x1b[m tail":          "bold tail",
		"\x1b]0;title\x07after":                    "after",
		"\x1b]8;;http://x\x1b\\link\x1b]8;;\x1b\\": "link",
		"trailing\x1b":                             "trailing",
	}
	for in, want := range cases {
		if got := StripANSI(in); got != want {
			t.Errorf("StripANSI(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDetectLevel(t *testing.T) {
	cases := []struct {
		in   string
		want model.Level
	}{
		{"2024-01-01 12:00:00 ERROR something broke", model.LevelError},
		{"[WARN] disk almost full", model.LevelWarn},
		{"INFO  server started", model.LevelInfo},
		{"time=now level=debug msg=hi", model.LevelDebug},
		{"error: could not connect", model.LevelError},
		{"[error] upstream timed out", model.LevelError},
		{"there was no error here", model.LevelUnknown},
		{"2024-10-15 12:00:00.000 UTC [42] FATAL:  too many connections", model.LevelFatal},
		{"2024-10-15 12:00:00.000 UTC [42] LOG:  checkpoint starting", model.LevelInfo},
		{"E1015 12:00:00.000000    1 controller.go:42] failed", model.LevelError},
		{"W1015 12:00:00.000000    1 controller.go:42] slow", model.LevelWarn},
		{"panic: runtime error: index out of range", model.LevelFatal},
		{"GET /health 200 1.2ms", model.LevelUnknown},
		{"ERRO[0042] job failed", model.LevelError},
		{"DEBU[0001] tick", model.LevelDebug},
		{"Information is power", model.LevelUnknown},
	}
	for _, c := range cases {
		if got := DetectLevel(c.in); got != c.want {
			t.Errorf("DetectLevel(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestParseJSON(t *testing.T) {
	p := Parse(`{"level":"warn","msg":"slow query","duration_ms":812,"ctx":{"user":{"id":42}},"tags":["a","b"],"request_id":"req-abc123"}`)
	if p.Level != model.LevelWarn {
		t.Fatalf("level = %v", p.Level)
	}
	want := map[string]string{
		"level": "warn", "msg": "slow query", "duration_ms": "812",
		"ctx.user.id": "42", "tags": `["a","b"]`, "request_id": "req-abc123",
	}
	for k, v := range want {
		if p.Fields[k] != v {
			t.Errorf("field %s = %q, want %q", k, p.Fields[k], v)
		}
	}
	if p.RequestID != "req-abc123" {
		t.Errorf("request id = %q", p.RequestID)
	}
}

func TestParseJSONNumericLevel(t *testing.T) {
	if l := Parse(`{"level":50,"msg":"boom"}`).Level; l != model.LevelError {
		t.Fatalf("pino level 50 = %v", l)
	}
	if l := Parse(`{"severity":"CRITICAL","message":"x"}`).Level; l != model.LevelError {
		t.Fatalf("severity CRITICAL = %v", l)
	}
}

func TestParseLogfmt(t *testing.T) {
	p := Parse(`ts=2024-01-01T00:00:00Z level=error msg="job failed: timeout" job=email-42 trace_id=7f3a9c21e4b0`)
	if p.Level != model.LevelError {
		t.Fatalf("level = %v", p.Level)
	}
	if p.Fields["msg"] != "job failed: timeout" || p.Fields["job"] != "email-42" {
		t.Fatalf("fields = %v", p.Fields)
	}
	if p.RequestID != "7f3a9c21e4b0" {
		t.Fatalf("request id = %q", p.RequestID)
	}
}

func TestParseLogfmtNeedsTwoPairs(t *testing.T) {
	p := Parse(`connecting to db host=localhost`)
	if p.Fields != nil {
		t.Fatalf("expected no fields, got %v", p.Fields)
	}
}

func TestRequestIDFromText(t *testing.T) {
	p := Parse(`10.0.0.1 - - "GET /api/orders HTTP/1.1" 502 x-request-id=4b1c9e0a-77aa`)
	if p.RequestID != "4b1c9e0a-77aa" {
		t.Fatalf("request id = %q", p.RequestID)
	}
	if Parse("valid input").RequestID != "" {
		t.Fatal("unexpected request id")
	}
}

func TestAccessLogLevel(t *testing.T) {
	cases := map[string]model.Level{
		`10.0.0.1 - - [15/Oct/2026:20:14:29 +0000] "GET /api HTTP/1.1" 200 512 "-" "curl"`:  model.LevelInfo,
		`10.0.0.1 - - [15/Oct/2026:20:14:29 +0000] "GET /x HTTP/2.0" 404 0 "-" "curl"`:      model.LevelWarn,
		`10.0.0.1 - - [15/Oct/2026:20:14:29 +0000] "POST /pay HTTP/1.1" 502 157 "-" "curl"`: model.LevelError,
		`client sent HTTP/1.1 upgrade`: model.LevelUnknown,
	}
	for in, want := range cases {
		if got := Parse(in).Level; got != want {
			t.Errorf("Parse(%q).Level = %v, want %v", in, got, want)
		}
	}
}

func TestParseANSILevel(t *testing.T) {
	p := Parse("\x1b[31mERROR\x1b[0m worker crashed")
	if p.Level != model.LevelError || p.Plain != "ERROR worker crashed" {
		t.Fatalf("got %v %q", p.Level, p.Plain)
	}
}

func BenchmarkParseJSON(b *testing.B) {
	line := `{"level":"info","msg":"request completed","route":"/api/orders","status":200,"duration_ms":12.4,"request_id":"req-8f2c1a"}`
	for i := 0; i < b.N; i++ {
		Parse(line)
	}
}

func BenchmarkParsePlain(b *testing.B) {
	line := `2024-10-15 12:00:00.000 UTC [42] LOG:  checkpoint complete: wrote 1532 buffers (9.4%)`
	for i := 0; i < b.N; i++ {
		Parse(line)
	}
}
