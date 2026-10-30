package alerts

import (
	"bufio"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kidyoh/tailbee/internal/anomaly"
	"github.com/kidyoh/tailbee/internal/model"
	"github.com/kidyoh/tailbee/internal/storage"
	"github.com/kidyoh/tailbee/internal/storage/sqlite"
)

type capture struct {
	mu   sync.Mutex
	reqs []*http.Request
	body []string
}

func (c *capture) server(t *testing.T, status int) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		c.mu.Lock()
		c.reqs = append(c.reqs, r)
		c.body = append(c.body, string(b))
		c.mu.Unlock()
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func (c *capture) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.body)
}

var msg = Message{Title: "API 5xx", Body: "12 errors <b>", Severity: storage.SeverityHigh, Status: "firing", URL: "http://k/x", TS: time.Unix(1700000000, 0)}

func TestHTTPChannels(t *testing.T) {
	s := NewSender()
	ctx := context.Background()
	cases := []struct {
		typ   string
		cfg   func(url string) map[string]string
		check func(t *testing.T, r *http.Request, body string)
	}{
		{"slack", func(u string) map[string]string { return map[string]string{"webhook_url": u} }, func(t *testing.T, r *http.Request, body string) {
			if !strings.Contains(body, `"text":"*🔴 API 5xx*\n12 errors \u003cb\u003e\n\u003chttp://k/x|Open in Tailbee\u003e"`) {
				t.Errorf("slack body %s", body)
			}
		}},
		{"teams", func(u string) map[string]string { return map[string]string{"webhook_url": u} }, func(t *testing.T, r *http.Request, body string) {
			var v struct {
				Type        string
				Attachments []struct {
					ContentType string
					Content     struct {
						Type, Version string
						Body          []map[string]any
						Actions       []map[string]any
					}
				}
			}
			if err := json.Unmarshal([]byte(body), &v); err != nil || v.Type != "message" || len(v.Attachments) != 1 {
				t.Fatalf("teams body %s", body)
			}
			a := v.Attachments[0]
			if a.ContentType != "application/vnd.microsoft.card.adaptive" || a.Content.Type != "AdaptiveCard" || a.Content.Version != "1.4" {
				t.Errorf("teams card %+v", a)
			}
			if b := a.Content.Body; len(b) != 3 || b[0]["text"] != "🔴 API 5xx" || b[0]["color"] != "Attention" || b[1]["text"] != "12 errors <b>" || b[2]["type"] != "FactSet" {
				t.Errorf("teams card body %v", a.Content.Body)
			}
			if len(a.Content.Actions) != 1 || a.Content.Actions[0]["url"] != "http://k/x" || a.Content.Actions[0]["type"] != "Action.OpenUrl" {
				t.Errorf("teams actions %v", a.Content.Actions)
			}
		}},
		{"discord", func(u string) map[string]string { return map[string]string{"webhook_url": u} }, func(t *testing.T, r *http.Request, body string) {
			var v struct{ Embeds []map[string]any }
			_ = json.Unmarshal([]byte(body), &v)
			if len(v.Embeds) != 1 || v.Embeds[0]["color"].(float64) != float64(0xef4444) || v.Embeds[0]["url"] != "http://k/x" {
				t.Errorf("discord body %s", body)
			}
		}},
		{"telegram", func(u string) map[string]string {
			return map[string]string{"bot_token": "T0K", "chat_id": "42", "api_url": u}
		}, func(t *testing.T, r *http.Request, body string) {
			if r.URL.Path != "/botT0K/sendMessage" || !strings.Contains(body, `"chat_id":"42"`) || !strings.Contains(body, "12 errors \\u0026lt;b\\u0026gt;") {
				t.Errorf("telegram %s %s", r.URL.Path, body)
			}
		}},
		{"webhook", func(u string) map[string]string {
			return map[string]string{"url": u, "secret": "s3cret", "header_name": "X-Team", "header_value": "ops"}
		}, func(t *testing.T, r *http.Request, body string) {
			mac := hmac.New(sha256.New, []byte("s3cret"))
			mac.Write([]byte(body))
			if r.Header.Get("X-Tailbee-Signature") != "sha256="+hex.EncodeToString(mac.Sum(nil)) || r.Header.Get("X-Team") != "ops" {
				t.Errorf("webhook headers %v", r.Header)
			}
			var m Message
			if json.Unmarshal([]byte(body), &m) != nil || m.Title != "API 5xx" {
				t.Errorf("webhook body %s", body)
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.typ, func(t *testing.T) {
			var cap capture
			srv := cap.server(t, 200)
			ch := storage.Channel{Type: c.typ, Config: c.cfg(srv.URL)}
			if err := s.Send(ctx, ch, msg); err != nil {
				t.Fatal(err)
			}
			c.check(t, cap.reqs[0], cap.body[0])
		})
	}
	var cap capture
	srv := cap.server(t, 500)
	if err := s.Send(ctx, storage.Channel{Type: "slack", Config: map[string]string{"webhook_url": srv.URL}}, msg); err == nil || !strings.Contains(err.Error(), "500") {
		t.Fatalf("expected status error, got %v", err)
	}
}

func TestValidateAndMask(t *testing.T) {
	if err := Validate(storage.Channel{Type: "telegram", Config: map[string]string{"bot_token": "x"}}); err == nil || !strings.Contains(err.Error(), "chat_id") {
		t.Fatalf("validate = %v", err)
	}
	if err := Validate(storage.Channel{Type: "pager"}); err == nil {
		t.Fatal("unknown type accepted")
	}
	m := Masked(storage.Channel{Type: "email", Config: map[string]string{"host": "smtp", "password": "pw"}})
	if m.Config["password"] != MaskSecret || m.Config["host"] != "smtp" {
		t.Fatalf("masked = %v", m.Config)
	}
}

// fakeSMTP accepts one message and records the DATA payload.
func fakeSMTP(t *testing.T) (addr string, got chan string) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	got = make(chan string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		r := bufio.NewReader(conn)
		w := func(s string) { fmt.Fprintf(conn, "%s\r\n", s) }
		w("220 fake ESMTP")
		var data strings.Builder
		inData := false
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			if inData {
				if line == ".\r\n" {
					inData = false
					w("250 OK")
					got <- data.String()
					continue
				}
				data.WriteString(line)
				continue
			}
			switch cmd := strings.ToUpper(strings.TrimSpace(line)); {
			case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
				w("250 fake")
			case strings.HasPrefix(cmd, "DATA"):
				inData = true
				w("354 go ahead")
			case strings.HasPrefix(cmd, "QUIT"):
				w("221 bye")
				return
			default:
				w("250 OK")
			}
		}
	}()
	return ln.Addr().String(), got
}

func TestEmailChannel(t *testing.T) {
	addr, got := fakeSMTP(t)
	host, port, _ := net.SplitHostPort(addr)
	ch := storage.Channel{Type: "email", Name: "oncall", Config: map[string]string{"host": host, "port": port, "from": "tailbee@example.com", "to": "a@example.com, b@example.com", "tls": "none"}}
	if err := NewSender().Send(context.Background(), ch, msg); err != nil {
		t.Fatal(err)
	}
	data := <-got
	for _, want := range []string{"Subject: [Tailbee] 🔴 API 5xx", "To: a@example.com, b@example.com", "12 errors <b>", "Open in Tailbee: http://k/x"} {
		if !strings.Contains(data, want) {
			t.Errorf("email missing %q:\n%s", want, data)
		}
	}
}

func TestQuietHours(t *testing.T) {
	r := storage.AlertRule{QuietStart: "22:00", QuietEnd: "07:00", QuietTZ: "UTC"}
	cases := map[string]bool{"23:30": true, "03:00": true, "07:00": false, "12:00": false, "22:00": true}
	for hm, want := range cases {
		ts, _ := time.Parse("15:04", hm)
		if got := InQuietHours(r, ts); got != want {
			t.Errorf("%s: %v", hm, got)
		}
	}
	if InQuietHours(storage.AlertRule{}, time.Now()) {
		t.Error("no quiet hours configured")
	}
}

type rig struct {
	store *sqlite.Store
	m     *Manager
	cap   *capture
	src   int64
	clock time.Time
	ch    storage.Channel
}

func newRig(t *testing.T) *rig {
	t.Helper()
	st, err := sqlite.Open(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	src, _ := st.UpsertSource(context.Background(), &model.Container{ID: "a", Name: "api"})
	r := &rig{store: st, cap: &capture{}, src: src, clock: time.Date(2026, 10, 16, 12, 0, 0, 0, time.UTC)}
	srv := r.cap.server(t, 200)
	r.ch = storage.Channel{Name: "hook", Type: "webhook", Enabled: true, Config: map[string]string{"url": srv.URL}}
	if err := st.SaveChannel(context.Background(), &r.ch); err != nil {
		t.Fatal(err)
	}
	r.m = NewManager(st, NewSender(), "http://tailbee", nil)
	r.m.now = func() time.Time { return r.clock }
	r.m.GroupWindow = time.Millisecond
	return r
}

func (r *rig) errors(n int, at time.Time) {
	var batch []model.Entry
	for i := 0; i < n; i++ {
		batch = append(batch, model.Entry{ID: r.store.AllocIDs(1), TS: at.Add(time.Duration(i) * time.Millisecond), SourceID: r.src, Level: model.LevelError, Message: "boom"})
	}
	_ = r.store.Write(context.Background(), batch)
}

func TestQueryRuleFiresDedupesAndResolves(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	rule := &storage.AlertRule{Name: "API errors", Kind: "query", Query: "level:error container:api", Comparator: ">", Threshold: 10, WindowSec: 300,
		ChannelIDs: []int64{r.ch.ID}, CooldownSec: 600, Enabled: true, Severity: storage.SeverityHigh}
	_ = r.store.SaveRule(ctx, rule)

	r.errors(5, r.clock.Add(-time.Minute))
	r.m.EvaluateRules(ctx)
	r.m.Flush()
	if r.cap.count() != 0 {
		t.Fatal("fired below threshold")
	}
	r.errors(20, r.clock.Add(-time.Minute))
	r.m.EvaluateRules(ctx)
	r.m.Flush()
	r.clock = r.clock.Add(time.Minute)
	r.m.EvaluateRules(ctx) // still firing, within cooldown: deduplicated
	r.m.Flush()
	if r.cap.count() != 1 {
		t.Fatalf("deliveries = %d, want 1", r.cap.count())
	}
	var m Message
	_ = json.Unmarshal([]byte(r.cap.body[0]), &m)
	if m.Value != 25 || m.Severity != storage.SeverityHigh || !strings.Contains(m.URL, "/explore?q=") {
		t.Fatalf("message = %+v", m)
	}
	r.clock = r.clock.Add(10 * time.Minute) // errors leave the window
	r.m.EvaluateRules(ctx)
	r.m.Flush()
	if r.cap.count() != 2 || !strings.Contains(r.cap.body[1], `"status":"resolved"`) {
		t.Fatalf("expected resolved notification, got %v", r.cap.body)
	}
	hist, _ := r.store.AlertEvents(ctx, time.Time{}, time.Time{}, rule.ID, 10)
	if len(hist) != 2 || !hist[1].Deliveries[0].OK {
		t.Fatalf("history = %+v", hist)
	}
	rules, _ := r.store.Rules(ctx)
	if rules[0].LastFired.IsZero() {
		t.Fatal("last fired not recorded")
	}
}

func TestQuietHoursSuppressAndAnomalyRules(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	quiet := &storage.AlertRule{Name: "night", Kind: "query", Query: "level:error", Comparator: ">=", Threshold: 1, WindowSec: 300,
		ChannelIDs: []int64{r.ch.ID}, Enabled: true, QuietStart: "11:00", QuietEnd: "13:00", Severity: storage.SeverityMedium}
	_ = r.store.SaveRule(ctx, quiet)
	r.errors(3, r.clock.Add(-time.Minute))
	r.m.EvaluateRules(ctx)
	r.m.Flush()
	if r.cap.count() != 0 {
		t.Fatal("delivered during quiet hours")
	}
	if h, _ := r.store.AlertEvents(ctx, time.Time{}, time.Time{}, quiet.ID, 10); len(h) != 1 || h[0].Status != storage.AlertSuppressed {
		t.Fatalf("history = %+v", h)
	}

	anom := &storage.AlertRule{Name: "incidents", Kind: "anomaly", MinSeverity: storage.SeverityHigh, ChannelIDs: []int64{r.ch.ID}, Enabled: true}
	_ = r.store.SaveRule(ctx, anom)
	in := &storage.Incident{ID: 7, Title: "Error spike in api", Severity: storage.SeverityMedium, Summary: "12:00 — Error spike in api"}
	r.m.OnAnomaly(anomaly.Notification{Type: "incident", Action: "opened", Incident: in})
	r.m.Flush()
	if r.cap.count() != 0 {
		t.Fatal("medium incident should not page a high-severity rule")
	}
	in.Severity = storage.SeverityCritical
	r.m.OnAnomaly(anomaly.Notification{Type: "incident", Action: "updated", Incident: in})
	r.m.OnAnomaly(anomaly.Notification{Type: "incident", Action: "updated", Incident: in}) // duplicate
	r.m.Flush()
	if r.cap.count() != 1 || !strings.Contains(r.cap.body[0], `"url":"http://tailbee/incidents/7"`) {
		t.Fatalf("anomaly deliveries = %v", r.cap.body)
	}
}

func TestGroupingAndPreview(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	r.m.GroupWindow = 200 * time.Millisecond
	for i := 0; i < 3; i++ {
		rule := &storage.AlertRule{Name: fmt.Sprintf("rule %d", i), Kind: "query", Query: "level:error", Comparator: ">", Threshold: 0, WindowSec: 300, ChannelIDs: []int64{r.ch.ID}, Enabled: true}
		_ = r.store.SaveRule(ctx, rule)
	}
	r.errors(2, r.clock.Add(-time.Minute))
	r.m.EvaluateRules(ctx)
	time.Sleep(400 * time.Millisecond)
	r.m.Flush()
	if r.cap.count() != 1 || !strings.Contains(r.cap.body[0], `"title":"3 alerts"`) {
		t.Fatalf("grouped = %v", r.cap.body)
	}

	// preview over 2 hours with bursts at 30m and 90m
	start := r.clock.Add(-2 * time.Hour)
	r.errors(30, start.Add(30*time.Minute))
	r.errors(30, start.Add(90*time.Minute))
	p, err := r.m.PreviewRule(ctx, storage.AlertRule{Query: "level:error", Comparator: ">", Threshold: 10, WindowSec: 600, CooldownSec: 900}, start, r.clock)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Fires) != 2 || p.StepMs != 600_000 || len(p.Counts) != 12 {
		t.Fatalf("preview = %+v", p)
	}
}

// An alert routed to several channels is one history entry carrying every delivery.
func TestMultiChannelHistory(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	second := storage.Channel{Name: "hook2", Type: "webhook", Enabled: true, Config: map[string]string{"url": r.cap.server(t, 500).URL}}
	if err := r.store.SaveChannel(ctx, &second); err != nil {
		t.Fatal(err)
	}
	rule := &storage.AlertRule{Name: "incidents", Kind: "anomaly", MinSeverity: storage.SeverityHigh, ChannelIDs: []int64{r.ch.ID, second.ID}, Enabled: true}
	_ = r.store.SaveRule(ctx, rule)
	r.m.OnAnomaly(anomaly.Notification{Type: "incident", Action: "opened", Incident: &storage.Incident{ID: 3, Title: "worker is crash-looping", Severity: storage.SeverityCritical}})
	r.m.Flush()
	hist, _ := r.store.AlertEvents(ctx, time.Time{}, time.Time{}, rule.ID, 10)
	if len(hist) != 1 || len(hist[0].Deliveries) != 2 {
		t.Fatalf("history = %+v", hist)
	}
	ok := map[bool]int{}
	for _, d := range hist[0].Deliveries {
		ok[d.OK]++
	}
	if ok[true] != 1 || ok[false] != 1 {
		t.Fatalf("deliveries = %+v", hist[0].Deliveries)
	}
}

func TestSendTest(t *testing.T) {
	r := newRig(t)
	if err := r.m.SendTest(context.Background(), r.ch); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(r.cap.body[0], `"status":"test"`) {
		t.Fatalf("body = %s", r.cap.body[0])
	}
}

func TestDisabledSenderSendsNothing(t *testing.T) {
	hit := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { hit = true }))
	defer srv.Close()
	s := NewSender()
	s.Disabled = "deliveries are off"
	err := s.Send(context.Background(), storage.Channel{Name: "w", Type: "webhook", Config: map[string]string{"url": srv.URL}}, Message{Title: "t"})
	if err == nil || err.Error() != "deliveries are off" || hit {
		t.Fatalf("err=%v hit=%v", err, hit)
	}
}
