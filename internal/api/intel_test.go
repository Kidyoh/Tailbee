package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/kidyoh/tailbee/internal/alerts"
	"github.com/kidyoh/tailbee/internal/anomaly"
	"github.com/kidyoh/tailbee/internal/api"
	"github.com/kidyoh/tailbee/internal/ingest"
	"github.com/kidyoh/tailbee/internal/model"
	"github.com/kidyoh/tailbee/internal/registry"
	"github.com/kidyoh/tailbee/internal/server"
	"github.com/kidyoh/tailbee/internal/storage"
	"github.com/kidyoh/tailbee/internal/storage/sqlite"
	"github.com/kidyoh/tailbee/internal/templates"
)

type intelEnv struct {
	srv   *httptest.Server
	store *sqlite.Store
	eng   *anomaly.Engine
	api   int64
	now   time.Time
}

func setupIntel(t *testing.T) *intelEnv {
	t.Helper()
	ctx := context.Background()
	st, err := sqlite.Open(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	reg := registry.New()
	c := model.Container{ID: "abc", Name: "api", State: model.StateRunning}
	src, _ := st.UpsertSource(ctx, &c)
	reg.Upsert(c)
	tmpl, _ := templates.NewService(ctx, st, templates.Config{})
	eng := anomaly.New(anomaly.Config{}, st, anomaly.Lookups{Container: reg.Lookup}, nil)
	mgr := alerts.NewManager(st, nil, "http://tailbee", nil)

	now := time.Now().UTC().Truncate(time.Minute)
	var batch []model.Entry
	for i := 0; i < 40; i++ {
		raw := fmt.Sprintf("user %d logged in", i)
		ts := now.Add(-50 * time.Minute).Add(time.Duration(i) * time.Minute)
		if i >= 30 {
			raw = fmt.Sprintf("ERROR payment %d declined", i) // only in the last 10 minutes
		}
		p := ingest.Parse(raw)
		e := model.Entry{ID: st.AllocIDs(1), TS: ts, SourceID: src, Level: p.Level, Message: raw, Plain: p.Plain}
		tmpl.Assign(&e)
		batch = append(batch, e)
	}
	if err := st.Write(ctx, batch); err != nil {
		t.Fatal(err)
	}
	_ = tmpl.Persist(ctx)
	h := server.New(api.Deps{Version: "test", Store: st, Registry: reg, Hub: ingest.NewHub(), Meter: ingest.NewMeter(),
		Intel: st, Templates: tmpl, Engine: eng, Alerts: mgr})
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &intelEnv{srv: srv, store: st, eng: eng, api: src, now: now}
}

func (e *intelEnv) do(t *testing.T, method, path string, body any, out any) int {
	t.Helper()
	var rdr *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	} else {
		rdr = bytes.NewReader(nil)
	}
	req, _ := http.NewRequest(method, e.srv.URL+path, rdr)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil && resp.StatusCode < 300 {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
	}
	return resp.StatusCode
}

func ts(t time.Time) string { return url.QueryEscape(t.Format(time.RFC3339)) }

func TestTemplatesEndpoints(t *testing.T) {
	e := setupIntel(t)
	var list struct {
		Templates []api.Template
		StepMs    int64
	}
	e.do(t, "GET", fmt.Sprintf("/api/v1/templates?from=%s&to=%s&buckets=6", ts(e.now.Add(-time.Hour)), ts(e.now)), nil, &list)
	if len(list.Templates) != 2 || list.Templates[0].Text != "user <NUM> logged in" || list.Templates[0].Count != 30 || len(list.Templates[0].Trend) < 6 {
		t.Fatalf("templates = %+v", list.Templates)
	}
	if list.Templates[1].Level != "error" || list.Templates[1].Container != "api" {
		t.Fatalf("error template = %+v", list.Templates[1])
	}
	loginID := list.Templates[0].ID
	e.do(t, "GET", "/api/v1/templates?minLevel=error&q=container:api", nil, &list)
	if len(list.Templates) != 1 {
		t.Fatalf("minLevel filter = %+v", list.Templates)
	}
	e.do(t, "GET", "/api/v1/templates?q=container:nope", nil, &list)
	if len(list.Templates) != 0 {
		t.Fatalf("unknown container = %+v", list.Templates)
	}

	var cmp struct{ Items []api.CompareItem }
	path := fmt.Sprintf("/api/v1/templates/compare?aFrom=%s&aTo=%s&bFrom=%s&bTo=%s",
		ts(e.now.Add(-50*time.Minute)), ts(e.now.Add(-20*time.Minute)), ts(e.now.Add(-20*time.Minute)), ts(e.now))
	if code := e.do(t, "GET", path, nil, &cmp); code != 200 {
		t.Fatalf("compare status %d", code)
	}
	if len(cmp.Items) != 2 || cmp.Items[0].Change != "appeared" || cmp.Items[0].CountB != 10 {
		t.Fatalf("compare = %+v", cmp.Items)
	}

	var one struct{ Template api.Template }
	if code := e.do(t, "GET", fmt.Sprintf("/api/v1/templates/%d?from=%s&to=%s", loginID, ts(e.now.Add(-time.Hour)), ts(e.now)), nil, &one); code != 200 || one.Template.Count != 30 {
		t.Fatalf("template detail status %d: %+v", code, one.Template)
	}
	if code := e.do(t, "GET", "/api/v1/templates/99999", nil, nil); code != 404 {
		t.Fatalf("missing template status %d", code)
	}

	// template:<id> search returns the lines of a pattern
	var res struct{ Entries []api.Entry }
	e.do(t, "GET", fmt.Sprintf("/api/v1/logs/search?q=template:%d", cmp.Items[0].ID), nil, &res)
	if len(res.Entries) != 10 {
		t.Fatalf("template search = %d", len(res.Entries))
	}
}

func TestAnomalyEndpoints(t *testing.T) {
	e := setupIntel(t)
	ctx := context.Background()
	in := &storage.Incident{Title: "api: Error spike", Status: storage.StatusOpen, Start: e.now.Add(-5 * time.Minute), Severity: storage.SeverityHigh, SourceIDs: []int64{e.api}}
	_ = e.store.SaveIncident(ctx, in)
	a := &storage.Anomaly{Key: "error_spike:1", Kind: "error_spike", Status: storage.StatusOpen, Severity: storage.SeverityHigh, SourceIDs: []int64{e.api},
		Start: e.now.Add(-5 * time.Minute), LastSeen: e.now, IncidentID: in.ID, Title: "Error spike in api"}
	_ = e.store.SaveAnomaly(ctx, a)
	_, _ = e.store.RecordEvent(ctx, storage.Event{TS: e.now.Add(-8 * time.Minute), SourceID: e.api, Kind: storage.EventDeploy, Message: "deployed"})

	var list []api.Anomaly
	e.do(t, "GET", "/api/v1/anomalies", nil, &list)
	if len(list) != 1 || list[0].Containers[0] != "api" || !list[0].Ongoing {
		t.Fatalf("anomalies = %+v", list)
	}
	var detail struct {
		Incident  api.Incident
		Anomalies []api.Anomaly
		Events    []api.Event
	}
	e.do(t, "GET", fmt.Sprintf("/api/v1/incidents/%d", in.ID), nil, &detail)
	if detail.Incident.Title != in.Title || len(detail.Anomalies) != 1 || len(detail.Events) != 1 || detail.Events[0].Container != "api" {
		t.Fatalf("detail = %+v", detail)
	}
	var marked api.Anomaly
	if code := e.do(t, "POST", fmt.Sprintf("/api/v1/anomalies/%d/expected", a.ID), map[string]string{"for": "24h", "note": "load test"}, &marked); code != 200 {
		t.Fatalf("expected status %d", code)
	}
	if marked.Status != storage.StatusExpected {
		t.Fatalf("marked = %+v", marked)
	}
	if sp, _ := e.store.Suppressions(ctx, time.Now()); len(sp) != 1 || sp[0].Key != "error_spike:1" {
		t.Fatalf("suppressions = %+v", sp)
	}
	if code := e.do(t, "POST", "/api/v1/anomalies/999/resolve", nil, nil); code != 404 {
		t.Fatalf("missing anomaly status %d", code)
	}
	var resolved api.Incident
	e.do(t, "POST", fmt.Sprintf("/api/v1/incidents/%d/resolve", in.ID), nil, &resolved)
	if resolved.Status != storage.StatusResolved || resolved.Ongoing {
		t.Fatalf("resolved = %+v", resolved)
	}
	var evs []api.Event
	e.do(t, "GET", "/api/v1/events?q=container:api", nil, &evs)
	if len(evs) != 1 {
		t.Fatalf("events = %+v", evs)
	}
}

func TestAlertEndpoints(t *testing.T) {
	e := setupIntel(t)
	var ch storage.Channel
	if code := e.do(t, "POST", "/api/v1/alerts/channels", map[string]any{"name": "ops", "type": "telegram", "config": map[string]string{"bot_token": "secret-token"}, "enabled": true}, nil); code != 400 {
		t.Fatalf("invalid channel status %d", code)
	}
	if code := e.do(t, "POST", "/api/v1/alerts/channels", map[string]any{"name": "ops", "type": "telegram", "config": map[string]string{"bot_token": "secret-token", "chat_id": "1"}, "enabled": true}, &ch); code != 201 {
		t.Fatalf("create channel status %d", code)
	}
	if ch.Config["bot_token"] != alerts.MaskSecret {
		t.Fatalf("secret not masked: %+v", ch.Config)
	}
	// updating with the mask keeps the stored secret
	e.do(t, "PUT", fmt.Sprintf("/api/v1/alerts/channels/%d", ch.ID), map[string]any{"name": "ops-2", "type": "telegram", "config": map[string]string{"bot_token": alerts.MaskSecret, "chat_id": "2"}, "enabled": true}, &ch)
	stored, _ := e.store.Channels(context.Background())
	if stored[0].Config["bot_token"] != "secret-token" || stored[0].Config["chat_id"] != "2" || stored[0].Name != "ops-2" {
		t.Fatalf("stored = %+v", stored[0])
	}

	var rule storage.AlertRule
	if code := e.do(t, "POST", "/api/v1/alerts/rules", map[string]any{"name": "bad", "kind": "query", "query": "level:nope"}, nil); code != 400 {
		t.Fatalf("invalid rule query status %d", code)
	}
	if code := e.do(t, "POST", "/api/v1/alerts/rules", map[string]any{"name": "Errors", "kind": "query", "query": "level:error", "threshold": 3, "windowSec": 600, "channelIds": []int64{ch.ID}, "enabled": true, "quietStart": "22:00", "quietEnd": "06:00", "quietTz": "Europe/Berlin"}, &rule); code != 201 {
		t.Fatalf("create rule status %d", code)
	}
	if rule.Comparator != ">" || rule.CooldownSec != 900 || rule.Severity != storage.SeverityMedium {
		t.Fatalf("rule defaults = %+v", rule)
	}
	if code := e.do(t, "POST", "/api/v1/alerts/rules", map[string]any{"name": "x", "kind": "query", "query": "level:error", "quietTz": "Mars/Base"}, nil); code != 400 {
		t.Fatalf("bad tz status %d", code)
	}
	var p alerts.Preview
	if code := e.do(t, "POST", fmt.Sprintf("/api/v1/alerts/preview?from=%s&to=%s", ts(e.now.Add(-time.Hour)), ts(e.now)), map[string]any{"name": "Errors", "kind": "query", "query": "level:error", "threshold": 3, "windowSec": 600}, &p); code != 200 {
		t.Fatalf("preview status %d", code)
	}
	if len(p.Fires) != 1 || p.StepMs != 600_000 {
		t.Fatalf("preview = %+v", p)
	}
	var rules []storage.AlertRule
	e.do(t, "GET", "/api/v1/alerts/rules", nil, &rules)
	if len(rules) != 1 {
		t.Fatalf("rules = %+v", rules)
	}
	if code := e.do(t, "DELETE", fmt.Sprintf("/api/v1/alerts/rules/%d", rule.ID), nil, nil); code != 204 {
		t.Fatalf("delete rule status %d", code)
	}
	var types []alerts.ChannelSpec
	e.do(t, "GET", "/api/v1/alerts/channel-types", nil, &types)
	if len(types) != len(alerts.Specs) {
		t.Fatalf("types = %+v", types)
	}
}
