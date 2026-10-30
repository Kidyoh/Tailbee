package templates

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/kidyoh/tailbee/internal/model"
)

func TestTokenizeMasks(t *testing.T) {
	cases := map[string]string{
		"Connection to 10.0.0.4:5432 failed after 812ms":                      "Connection to <IP> failed after <NUM>",
		"user 4b1c9e0a-77aa-4f3e-9c1d-0123456789ab logged in":                 "user <UUID> logged in",
		"request_id=8f2c1a9d3e7b0c11 status=200 took 1.5s":                    "request_id=<HEX> status=<NUM> took <NUM>",
		"GET /api/orders/44024 HTTP/1.1":                                      "GET /api/orders/<NUM> HTTP/1.1",
		`10.1.2.3 - - [15/Oct/2026:21:30:43 +0000] "GET /x HTTP/1.1" 200 512`: `<IP> - - [<TS> <NUM>] "GET /x HTTP/1.1" <NUM> <NUM>`,
		"2026-10-15T21:30:38.277Z worker job_000123 done":                     "<TS> worker <ID> done",
		"(attempt 3) retrying in 250ms, backlog=1,204":                        "(attempt <NUM>) retrying in <NUM>, backlog=<NUM>,<NUM>",
		"panic: runtime error: index out of range [3] with length 3":          "panic: runtime error: index out of range [<NUM>] with length <NUM>",
		"main.(*Processor).handle(0xc0001a2000, {0xa1b2c0, 0xc000412000})":    "main.(*Processor).handle(<NUM>, {<NUM>, <NUM>})",
		"no digits here at all":                                               "no digits here at all",
	}
	for in, want := range cases {
		if got := strings.Join(Tokenize(in), " "); got != want {
			t.Errorf("Tokenize(%q)\n got  %q\n want %q", in, got, want)
		}
	}
}

func TestDrainClustersSimilarLines(t *testing.T) {
	m := NewMiner(Config{}, nil, 1)
	ts := time.Unix(1000, 0)
	lines := []string{
		"Connection to 10.0.0.4 failed after 812ms",
		"Connection to 10.0.0.9 failed after 3ms",
		"job send_email finished for user alice",
		"job send_email finished for user bob",
		"job capture_payment finished for user carol",
		"cache miss key=products:1",
		"cache miss key=cart:9",
	}
	ids := map[string]int64{}
	for i, l := range lines {
		tpl, _ := m.Assign(1, l, model.LevelInfo, ts.Add(time.Duration(i)*time.Second))
		ids[l] = tpl.ID
	}
	if ids[lines[0]] != ids[lines[1]] {
		t.Error("IP/duration variants should share a template")
	}
	if ids[lines[2]] != ids[lines[3]] {
		t.Error("job lines should share a template")
	}
	// Drain treats the first tokens as a fixed prefix: a different job name is a different pattern.
	if ids[lines[2]] == ids[lines[4]] {
		t.Error("different job names should be separate templates")
	}
	if ids[lines[0]] == ids[lines[2]] {
		t.Error("different messages should not share a template")
	}
	got, _ := m.Get(ids[lines[2]])
	if got.Text() != "job send_email finished for user <*>" || got.Count != 2 {
		t.Errorf("template = %q count %d", got.Text(), got.Count)
	}
	if c, _ := m.Get(ids[lines[5]]); c.Text() != "cache miss key=<*>" {
		t.Errorf("cache template = %q", c.Text())
	}
}

func TestDrainPerSourceAndLevel(t *testing.T) {
	m := NewMiner(Config{}, nil, 10)
	a, newA := m.Assign(1, "disk usage high", model.LevelInfo, time.Unix(1, 0))
	b, newB := m.Assign(2, "disk usage high", model.LevelInfo, time.Unix(2, 0))
	if a.ID == b.ID || !newA || !newB || a.ID != 10 {
		t.Fatalf("templates must be per source: %d %d", a.ID, b.ID)
	}
	m.Assign(1, "disk usage high", model.LevelInfo, time.Unix(3, 0))
	errT, isNew := m.Assign(1, "disk usage high", model.LevelError, time.Unix(4, 0))
	got, _ := m.Get(a.ID)
	if got.Level != model.LevelInfo || got.Count != 2 || !got.LastSeen.Equal(time.Unix(3, 0)) {
		t.Fatalf("got %+v", got)
	}
	if !isNew || errT.ID == a.ID || errT.Level != model.LevelError {
		t.Fatalf("same text at another level must be its own template: %+v", errT)
	}
}

func TestDrainRestoreAndDirty(t *testing.T) {
	m := NewMiner(Config{}, nil, 1)
	tpl, _ := m.Assign(1, "user 42 logged in", model.LevelInfo, time.Unix(1, 0))
	dirty := m.TakeDirty()
	if len(dirty) != 1 || len(m.TakeDirty()) != 0 {
		t.Fatalf("dirty = %v", dirty)
	}
	// restore from persisted state: a matching line joins the existing template
	m2 := NewMiner(Config{}, dirty, 1)
	again, isNew := m2.Assign(1, "user 77 logged in", model.LevelInfo, time.Unix(2, 0))
	if isNew || again.ID != tpl.ID {
		t.Fatalf("restored miner created a new template %d (want %d)", again.ID, tpl.ID)
	}
	next, _ := m2.Assign(1, "something else entirely", model.LevelInfo, time.Unix(3, 0))
	if next.ID <= tpl.ID {
		t.Fatalf("next id %d must be greater than %d", next.ID, tpl.ID)
	}
}

func TestDrainCapsTemplatesPerSource(t *testing.T) {
	m := NewMiner(Config{MaxPerSource: 5}, nil, 1)
	for i := 0; i < 50; i++ {
		m.Assign(1, fmt.Sprintf("unique%c%c message kind", 'a'+i%26, 'a'+i/26), model.LevelInfo, time.Unix(int64(i), 0))
	}
	if n := len(m.All()); n != 5 {
		t.Fatalf("templates = %d, want cap 5", n)
	}
}

func TestInputPrefersMessageField(t *testing.T) {
	e := &model.Entry{Plain: `{"msg":"request completed","status":200}`, Fields: map[string]string{"msg": "request completed"}}
	if Input(e) != "request completed" {
		t.Fatalf("input = %q", Input(e))
	}
	if Input(&model.Entry{Plain: "plain"}) != "plain" {
		t.Fatal("plain input")
	}
}

func BenchmarkAssign(b *testing.B) {
	m := NewMiner(Config{}, nil, 1)
	lines := []string{
		`10.1.2.3 - - [15/Oct/2026:21:30:43 +0000] "GET /api/orders/44024 HTTP/1.1" 200 512 "-" "Mozilla/5.0" rt=0.012 request_id=8f2c1a9d3e7b0c11`,
		"request completed",
		"2026-10-15 21:28:53.000 UTC [7096] ERROR:  canceling statement due to statement timeout",
		"INFO[21:30:38.277] job completed  job=send_email id=job_000123 duration=124ms",
	}
	ts := time.Unix(0, 0)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.Assign(int64(i%4), lines[i%4], model.LevelInfo, ts)
	}
}
