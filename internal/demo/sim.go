package demo

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
	"time"

	"github.com/kidyoh/tailbee/internal/ingest"
	"github.com/kidyoh/tailbee/internal/model"
	"github.com/kidyoh/tailbee/internal/storage"
)

type route struct {
	method, path, pattern string
	weight                float64
	baseMs                float64
	dbQuery               string
	cached                bool
	enqueue               string // worker job type
}

var routes = []route{
	{"GET", "/api/products", "/api/products", 30, 18, "SELECT id, name, price FROM products WHERE active = true ORDER BY rank LIMIT 50", true, ""},
	{"GET", "/api/products/%d", "/api/products/:id", 22, 9, "SELECT * FROM products WHERE id = $1", true, ""},
	{"GET", "/api/orders/%d", "/api/orders/:id", 14, 14, "SELECT o.*, i.* FROM orders o JOIN order_items i ON i.order_id = o.id WHERE o.id = $1", true, ""},
	{"POST", "/api/orders", "/api/orders", 8, 42, "INSERT INTO orders (user_id, total, status) VALUES ($1, $2, 'pending') RETURNING id", false, "send_confirmation"},
	{"GET", "/api/cart", "/api/cart", 12, 11, "SELECT * FROM cart_items WHERE user_id = $1", true, ""},
	{"POST", "/api/cart/items", "/api/cart/items", 7, 24, "INSERT INTO cart_items (user_id, product_id, qty) VALUES ($1, $2, $3)", false, ""},
	{"POST", "/api/payments", "/api/payments", 4, 120, "UPDATE orders SET status = 'paid', paid_at = now() WHERE id = $1", false, "capture_payment"},
	{"GET", "/api/users/me", "/api/users/me", 9, 6, "SELECT id, email, plan FROM users WHERE id = $1", true, ""},
	{"POST", "/api/auth/refresh", "/api/auth/refresh", 3, 15, "", false, ""},
	{"GET", "/api/search", "/api/search", 6, 65, "SELECT id, name FROM products WHERE search_vector @@ plainto_tsquery($1) LIMIT 20", false, "index_query"},
}

var totalWeight = func() float64 {
	var w float64
	for _, r := range routes {
		w += r.weight
	}
	return w
}()

var userAgents = []string{
	"Mozilla/5.0 (Macintosh; Intel Mac OS X 14_6) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Safari/605.1.15",
	"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/129.0 Safari/537.36",
	"shop-ios/4.12.0 (iPhone; iOS 18.0)",
	"shop-android/4.11.3 (Pixel 8; Android 15)",
	"curl/8.9.1",
}

type line struct {
	svc    string
	ts     time.Time
	stream model.Stream
	text   string
	event  *storage.Event // set for container events instead of a log line
}

type sim struct {
	opts     Options
	sources  map[string]int64
	rng      *rand.Rand
	out      []line
	pending  []line // lines generated for a later window (request completions, jobs)
	restarts int
	exitCode int // exit code of the last crash
	pid      int
	jobSeq   int
	onEvent  func(storage.Event)
}

func newSim(opts Options, sources map[string]int64, rng *rand.Rand) *sim {
	return &sim{opts: opts, sources: sources, rng: rng, pid: 1000 + rng.IntN(8000)}
}

func (s *sim) takeRestarts() (int, int) {
	n := s.restarts
	s.restarts = 0
	return n, s.exitCode
}

// effects describe how a scenario phase degrades request handling.
type effects struct {
	dbFactor  float64 // multiplier on query time
	failP     float64 // probability a request fails with 5xx
	queue     bool    // requests wait on locks (large added latency)
	timeouts  bool    // failures are upstream timeouts (db pool exhausted)
	dbFatal   bool    // db refuses new connections
	cacheDown bool    // every cache lookup misses
	bug       bool    // failures come from a bad release
}

func (s *sim) effectsAt(sc Scenario, phase Phase) effects {
	e := effects{dbFactor: 1, failP: 0.004}
	switch sc {
	case ScenarioCascade:
		switch phase {
		case PhaseLatency:
			e.dbFactor, e.queue = 8+s.rng.Float64()*14, true
		case PhaseErrors:
			e.dbFactor, e.failP, e.timeouts, e.dbFatal, e.cacheDown = 25, 0.38, true, true, true
		case PhaseRestartLoop:
			e.dbFactor, e.failP = 1.6, 0.05
		}
	case ScenarioBadDeploy:
		switch phase {
		case PhaseLatency:
			e.failP, e.bug = 0.03, true
		case PhaseErrors:
			e.failP, e.bug = 0.08, true
		case PhaseRestartLoop:
			e.failP, e.bug = 0.05, true
		}
	case ScenarioCacheStorm:
		switch phase {
		case PhaseErrors:
			e.dbFactor, e.cacheDown = 4, true
		case PhaseLatency, PhaseRestartLoop:
			e.dbFactor = 1.5
		}
	}
	return e
}

func (s *sim) add(svc string, ts time.Time, stream model.Stream, text string) {
	s.out = append(s.out, line{svc: svc, ts: ts, stream: stream, text: text})
}

func (s *sim) event(svc string, ts time.Time, kind, msg string, exitCode int, attrs map[string]string) {
	s.out = append(s.out, line{svc: svc, ts: ts, event: &storage.Event{TS: ts, Kind: kind, Message: msg, ExitCode: exitCode, Attrs: attrs}})
}

// window generates lines for events starting in [t0, t0+dt) and emits, in time order, every
// line timestamped before t0+dt. Later lines (slow responses, async jobs) are held back.
func (s *sim) window(t0 time.Time, dt time.Duration, emit func(ingest.RawLine) bool) bool {
	s.out = append(s.out[:0], s.pending...)
	s.pending = s.pending[:0]
	phase, _ := PhaseAt(t0, s.opts.Period)
	sc := ScenarioAt(t0, s.opts.Period)

	n := s.count(s.opts.Rate * diurnal(t0) * dt.Seconds())
	for i := 0; i < n; i++ {
		ts := t0.Add(time.Duration(s.rng.Float64() * float64(dt)))
		s.request(ts, sc, phase)
	}
	s.periodic(t0, dt, sc, phase)

	sort.SliceStable(s.out, func(i, j int) bool { return s.out[i].ts.Before(s.out[j].ts) })
	end := t0.Add(dt)
	cut := sort.Search(len(s.out), func(i int) bool { return !s.out[i].ts.Before(end) })
	s.pending = append(s.pending, s.out[cut:]...)
	for _, l := range s.out[:cut] {
		if l.event != nil {
			if s.onEvent != nil {
				ev := *l.event
				ev.SourceID = s.sources[l.svc]
				s.onEvent(ev)
			}
			continue
		}
		if !emit(ingest.RawLine{SourceID: s.sources[l.svc], TS: l.ts, Stream: l.stream, Line: l.text}) {
			return false
		}
	}
	return true
}

// count draws a Poisson-ish integer with mean m.
func (s *sim) count(m float64) int {
	if m <= 0 {
		return 0
	}
	if m > 30 {
		return int(math.Max(0, math.Round(m+s.rng.NormFloat64()*math.Sqrt(m))))
	}
	l, k, p := math.Exp(-m), 0, 1.0
	for {
		p *= s.rng.Float64()
		if p <= l {
			return k
		}
		k++
	}
}

func (s *sim) pickRoute() route {
	x := s.rng.Float64() * totalWeight
	for _, r := range routes {
		if x < r.weight {
			return r
		}
		x -= r.weight
	}
	return routes[0]
}

func (s *sim) requestID() string {
	return fmt.Sprintf("%08x%08x", s.rng.Uint32(), s.rng.Uint32())
}

func (s *sim) ip() string {
	return fmt.Sprintf("%d.%d.%d.%d", []int{81, 92, 104, 172, 185, 203}[s.rng.IntN(6)], s.rng.IntN(255), s.rng.IntN(255), 1+s.rng.IntN(253))
}

func jsonLine(fields map[string]any) string {
	b, _ := json.Marshal(fields)
	return string(b)
}

func (s *sim) request(ts time.Time, sc Scenario, phase Phase) {
	r := s.pickRoute()
	rid := s.requestID()
	user := 1000 + s.rng.IntN(9000)
	path := r.path
	if r.pattern != r.path {
		path = fmt.Sprintf(r.path, 1000+s.rng.IntN(90000))
	}

	eff := s.effectsAt(sc, phase)
	latency := r.baseMs * (0.6 + s.rng.ExpFloat64()*0.6)
	if eff.queue && s.rng.Float64() < 0.75 {
		latency += 300 + s.rng.Float64()*1800 // requests queue behind lock waits
	}
	dbMs := 0.0
	if r.dbQuery != "" {
		dbMs = (0.4 + s.rng.ExpFloat64()*2.5) * eff.dbFactor
		if r.cached && s.rng.Float64() < 0.82 && !eff.cacheDown {
			dbMs = 0
		}
		latency += dbMs
	}
	status := 200
	if r.method == "POST" {
		status = 201
	}
	failed := s.rng.Float64() < eff.failP
	switch {
	case failed && eff.timeouts:
		status = []int{503, 504, 500}[s.rng.IntN(3)]
		latency = 5000 + s.rng.Float64()*1000
	case failed:
		status = 500
	case s.rng.Float64() < 0.025:
		status = []int{400, 401, 404, 404, 422, 429}[s.rng.IntN(6)]
		latency = 2 + s.rng.Float64()*6
	}
	end := ts.Add(time.Duration(latency * float64(time.Millisecond)))

	// cache lookup
	if r.cached && status < 500 {
		key := fmt.Sprintf("%s:%d", r.pattern[5:], user)
		if sc == ScenarioCacheStorm && eff.cacheDown && s.rng.Float64() < 0.1 {
			s.add(SvcCache, ts.Add(300*time.Microsecond), model.StreamStderr,
				fmt.Sprintf("%s ERROR set failed key=%q error=\"OOM command not allowed when used memory > 'maxmemory'\" request_id=%s", ts.Format("2006-01-02T15:04:05.000Z07:00"), key, rid))
		} else if dbMs == 0 {
			s.add(SvcCache, ts.Add(300*time.Microsecond), model.StreamStdout,
				fmt.Sprintf("%s DEBUG cache hit key=%q ttl=%d request_id=%s", ts.Format("2006-01-02T15:04:05.000Z07:00"), key, 30+s.rng.IntN(270), rid))
		} else {
			s.add(SvcCache, ts.Add(300*time.Microsecond), model.StreamStdout,
				fmt.Sprintf("%s DEBUG cache miss key=%q request_id=%s", ts.Format("2006-01-02T15:04:05.000Z07:00"), key, rid))
		}
	}

	// database
	if dbMs > 0 {
		if eff.dbFatal && s.rng.Float64() < 0.25 {
			s.add(SvcDB, ts.Add(2*time.Millisecond), model.StreamStderr, s.pg(ts, "FATAL", "sorry, too many clients already"))
		} else if dbMs > 250 {
			s.add(SvcDB, end.Add(-time.Millisecond), model.StreamStderr,
				s.pg(end, "LOG", fmt.Sprintf("duration: %.3f ms  statement: %s", dbMs, r.dbQuery)))
		}
	}

	// api
	level := "info"
	msg := "request completed"
	fields := map[string]any{
		"time": end.UTC().Format(time.RFC3339Nano), "logger": "http", "method": r.method, "route": r.pattern,
		"status": status, "duration_ms": math.Round(latency*10) / 10, "request_id": rid, "user_id": user,
	}
	switch {
	case status >= 500 && eff.timeouts:
		level, msg = "error", "upstream timeout"
		fields["error"] = "context deadline exceeded: pq: connection pool exhausted (max_open=20, in_use=20, wait=5s)"
	case status >= 500 && eff.bug:
		level, msg = "error", "unhandled exception"
		fields["error"] = "assignment to entry in nil map"
		fields["caller"] = "pricing/coupon.go:88"
	case status >= 500:
		level, msg = "error", "unhandled exception"
		fields["error"] = []string{"runtime error: index out of range [3] with length 3", "json: cannot unmarshal string into Go struct field Order.total of type float64"}[s.rng.IntN(2)]
	case status == 401:
		level, msg = "warn", "invalid or expired token"
	case status == 429:
		level, msg = "warn", "rate limit exceeded"
		fields["limit"] = "100/min"
	case status >= 400:
		level, msg = "info", "client error"
	case latency > 1000:
		level, msg = "warn", "slow request"
		fields["threshold_ms"] = 1000
	}
	fields["level"], fields["msg"] = level, msg
	stream := model.StreamStdout
	if level == "error" {
		stream = model.StreamStderr
	}
	s.add(SvcAPI, end, stream, jsonLine(fields))

	// gateway access log (+ error log for upstream failures)
	rt := latency/1000 + 0.0004
	s.add(SvcGateway, end.Add(400*time.Microsecond), model.StreamStdout,
		fmt.Sprintf(`%s - - [%s] "%s %s HTTP/1.1" %d %d "-" "%s" rt=%.3f uct=0.000 request_id=%s`,
			s.ip(), end.Format("02/Jan/2006:15:04:05 -0700"), r.method, path, gatewayStatus(status), 120+s.rng.IntN(4800),
			userAgents[s.rng.IntN(len(userAgents))], rt, rid))
	if status >= 503 {
		s.add(SvcGateway, end.Add(300*time.Microsecond), model.StreamStderr,
			fmt.Sprintf(`%s [error] 29#29: *%d upstream timed out (110: Connection timed out) while reading response header from upstream, client: %s, server: shop.local, request: "%s %s HTTP/1.1", upstream: "http://172.20.0.4:8080%s", request_id: %s`,
				end.Format("2006/01/02 15:04:05"), 10000+s.rng.IntN(90000), s.ip(), r.method, path, path, rid))
	}

	// async job
	if r.enqueue != "" && status < 400 {
		s.jobSeq++
		jobTS := end.Add(time.Duration(20+s.rng.IntN(400)) * time.Millisecond)
		s.workerJob(jobTS, r.enqueue, rid, sc, phase)
	}
}

func gatewayStatus(apiStatus int) int {
	if apiStatus == 503 || apiStatus == 504 {
		return []int{502, 504}[apiStatus%2]
	}
	return apiStatus
}

func (s *sim) pg(ts time.Time, level, msg string) string {
	return fmt.Sprintf("%s UTC [%d] %s:  %s", ts.UTC().Format("2006-01-02 15:04:05.000"), s.pid+s.rng.IntN(40), level, msg)
}

// logrus-style colored text, as emitted on a TTY.
func (s *sim) logrus(level string, ts time.Time, msg string, kv ...any) string {
	color := map[string]string{"INFO": "36", "WARN": "33", "ERRO": "31", "DEBU": "37"}[level]
	out := fmt.Sprintf("\x1b[%sm%s\x1b[0m[%s] %-40s", color, level, ts.UTC().Format("15:04:05.000"), msg)
	for i := 0; i+1 < len(kv); i += 2 {
		out += fmt.Sprintf(" \x1b[%sm%s\x1b[0m=%v", color, kv[i], kv[i+1])
	}
	return out
}

func (s *sim) workerJob(ts time.Time, job, rid string, sc Scenario, phase Phase) {
	if sc == ScenarioCascade && phase == PhaseRestartLoop {
		return // worker is crash-looping; jobs pile up
	}
	id := fmt.Sprintf("job_%06d", s.jobSeq%1000000)
	dur := time.Duration(30+s.rng.ExpFloat64()*180) * time.Millisecond
	if sc == ScenarioMemoryLeak && phase != PhaseNormal {
		dur *= 4 // GC thrashing
	}
	if sc == ScenarioCascade && phase == PhaseErrors && s.rng.Float64() < 0.5 {
		attempt := 1 + s.rng.IntN(3)
		s.add(SvcWorker, ts.Add(dur), model.StreamStderr, s.logrus("ERRO", ts.Add(dur), "job failed, will retry",
			"job", job, "id", id, "attempt", attempt, "error", `"dial tcp 172.20.0.5:5432: connect: connection refused"`, "request_id", rid))
		return
	}
	s.add(SvcWorker, ts, model.StreamStdout, s.logrus("INFO", ts, "job started", "job", job, "id", id, "request_id", rid))
	if dur > 400*time.Millisecond {
		s.add(SvcWorker, ts.Add(dur), model.StreamStdout, s.logrus("WARN", ts.Add(dur), "job slow", "job", job, "id", id, "duration", dur.Round(time.Millisecond), "request_id", rid))
	}
	s.add(SvcWorker, ts.Add(dur), model.StreamStdout, s.logrus("INFO", ts.Add(dur), "job completed", "job", job, "id", id, "duration", dur.Round(time.Millisecond), "request_id", rid))
}

// ticks returns the times t = k*every + offset that fall within [t0, t0+dt).
func ticks(t0 time.Time, dt, every, offset time.Duration) []time.Time {
	var out []time.Time
	start := t0.UnixNano()
	end := start + int64(dt)
	k := (start - int64(offset) + int64(every) - 1) / int64(every)
	for t := k*int64(every) + int64(offset); t < end; t += int64(every) {
		if t >= start {
			out = append(out, time.Unix(0, t))
		}
	}
	return out
}

func (s *sim) periodic(t0 time.Time, dt time.Duration, sc Scenario, phase Phase) {
	for _, t := range ticks(t0, dt, 10*time.Second, 0) {
		s.add(SvcGateway, t, model.StreamStdout, fmt.Sprintf(`127.0.0.1 - - [%s] "GET /healthz HTTP/1.1" 200 2 "-" "docker-healthcheck" rt=0.000 uct=0.000`, t.Format("02/Jan/2006:15:04:05 -0700")))
	}
	for _, t := range ticks(t0, dt, 15*time.Second, 3*time.Second) {
		s.add(SvcAPI, t, model.StreamStdout, jsonLine(map[string]any{
			"time": t.UTC().Format(time.RFC3339Nano), "level": "debug", "logger": "db", "msg": "pool stats",
			"open": 8 + s.rng.IntN(6), "in_use": s.rng.IntN(5), "idle": 4 + s.rng.IntN(4), "wait_count": 0,
		}))
	}
	for _, t := range ticks(t0, dt, 30*time.Second, 7*time.Second) {
		s.add(SvcCache, t, model.StreamStdout, fmt.Sprintf("%s INFO stats keys=%d hit_rate=%.2f evictions=%d mem_used=%dMB clients=%d",
			t.Format("2006-01-02T15:04:05.000Z07:00"), 48000+s.rng.IntN(2000), 0.88+s.rng.Float64()*0.08, s.rng.IntN(40), 200+s.rng.IntN(30), 12+s.rng.IntN(6)))
	}
	if sc != ScenarioCascade || phase != PhaseRestartLoop {
		for _, t := range ticks(t0, dt, 20*time.Second, 11*time.Second) {
			s.add(SvcWorker, t, model.StreamStdout, s.logrus("DEBU", t, "scheduler tick", "queued", s.rng.IntN(12), "workers", 8))
		}
	}
	for _, t := range ticks(t0, dt, 5*time.Minute, 90*time.Second) {
		s.add(SvcDB, t, model.StreamStderr, s.pg(t, "LOG", "checkpoint starting: time"))
		done := t.Add(time.Duration(2+s.rng.IntN(20)) * time.Second)
		s.add(SvcDB, done, model.StreamStderr, s.pg(done, "LOG", fmt.Sprintf("checkpoint complete: wrote %d buffers (%.1f%%); 0 WAL file(s) added, 0 removed, 1 recycled; write=%.3f s, sync=0.004 s, total=%.3f s",
			500+s.rng.IntN(3000), 3+s.rng.Float64()*10, 1+s.rng.Float64()*20, 2+s.rng.Float64()*20)))
	}
	for _, t := range ticks(t0, dt, 7*time.Minute, 200*time.Second) {
		s.add(SvcDB, t, model.StreamStderr, s.pg(t, "LOG", fmt.Sprintf("automatic vacuum of table \"shop.public.%s\": index scans: 1", []string{"orders", "cart_items", "sessions"}[s.rng.IntN(3)])))
	}
	for _, t := range ticks(t0, dt, 11*time.Minute, 400*time.Second) {
		s.add(SvcCache, t, model.StreamStdout, fmt.Sprintf("%s WARN eviction pressure high used_memory=%dMB maxmemory=256MB policy=allkeys-lru",
			t.Format("2006-01-02T15:04:05.000Z07:00"), 240+s.rng.IntN(14)))
	}

	// In the deploy-driven scenarios an api deploy lands just before the incident: the
	// "what changed?" clue. A bad release is rolled back at the end of its cycle.
	start, lat, errs, loop := phaseBounds(s.opts.Period)
	for _, t := range ticks(t0, dt, s.opts.Period, start-5*time.Second) {
		tsc := ScenarioAt(t, s.opts.Period)
		if tsc != ScenarioCascade && tsc != ScenarioBadDeploy {
			continue
		}
		version := fmt.Sprintf("2.4.%d", (t.UnixNano()/int64(s.opts.Period))%40)
		if tsc == ScenarioBadDeploy {
			version = fmt.Sprintf("2.5.0-rc.%d", (t.UnixNano()/int64(s.opts.Period))%9+1)
		}
		s.deploy(t, version, "api redeployed with tailbee-demo/api:"+version)
	}
	for _, t := range ticks(t0, dt, s.opts.Period, start+lat+errs+loop-8*time.Second) {
		if ScenarioAt(t, s.opts.Period) == ScenarioBadDeploy {
			s.deploy(t, "2.4.9", "api rolled back to tailbee-demo/api:2.4.9")
		}
	}
	loopStart := start + lat + errs

	switch sc {
	case ScenarioCascade:
		s.cascade(t0, dt, phase, loopStart)
	case ScenarioMemoryLeak:
		s.memoryLeak(t0, dt, phase, loopStart)
	case ScenarioCacheStorm:
		s.cacheStorm(t0, dt, phase)
	}
}

func (s *sim) deploy(t time.Time, version, msg string) {
	s.event(SvcAPI, t, storage.EventDeploy, msg, 0, map[string]string{"image": "tailbee-demo/api:" + version})
	s.add(SvcAPI, t.Add(800*time.Millisecond), model.StreamStdout, jsonLine(map[string]any{
		"time": t.Add(800 * time.Millisecond).UTC().Format(time.RFC3339Nano), "level": "info", "logger": "main", "msg": "starting api", "version": version, "pool_max_open": 20,
	}))
}

// memoryLeak: heap warnings climb, GC pauses get long, then a single OOM kill and restart.
func (s *sim) memoryLeak(t0 time.Time, dt time.Duration, phase Phase, loopStart time.Duration) {
	switch phase {
	case PhaseLatency, PhaseErrors:
		for _, t := range ticks(t0, dt, 10*time.Second, 6*time.Second) {
			off := time.Duration(t.UnixNano() % int64(s.opts.Period))
			heap := 300 + int(float64(off-(loopStart-110*time.Second))/float64(110*time.Second)*200)
			s.add(SvcWorker, t, model.StreamStdout, s.logrus("WARN", t, "heap usage high", "heap_mb", max(300, min(505, heap)), "limit_mb", 512, "goroutines", 900+s.rng.IntN(400)))
		}
		if phase == PhaseErrors {
			for _, t := range ticks(t0, dt, 4*time.Second, time.Second) {
				s.add(SvcWorker, t, model.StreamStderr, s.logrus("ERRO", t, "gc pause exceeded budget", "pause_ms", 400+s.rng.IntN(900), "budget_ms", 100))
			}
		}
	case PhaseRestartLoop:
		for _, t := range ticks(t0, dt, s.opts.Period, loopStart+5*time.Second) {
			s.restarts++
			s.exitCode = 137
			s.add(SvcWorker, t, model.StreamStderr, "fatal error: runtime: out of memory")
			s.event(SvcWorker, t.Add(time.Millisecond), storage.EventOOM, "worker killed: memory limit 512MiB exceeded", 137, nil)
			s.event(SvcWorker, t.Add(2*time.Millisecond), storage.EventDie, "worker exited (137)", 137, nil)
			s.event(SvcWorker, t.Add(3*time.Second), storage.EventRestart, "restarted by policy on-failure", 0, nil)
			t1 := t.Add(3500 * time.Millisecond)
			s.add(SvcWorker, t1, model.StreamStdout, s.logrus("INFO", t1, "starting worker", "version", "1.8.2", "commit", "9f3c2ab", "concurrency", 8))
		}
	}
}

// cacheStorm: eviction pressure, then the cache refuses writes and the api falls back to
// the database.
func (s *sim) cacheStorm(t0 time.Time, dt time.Duration, phase Phase) {
	stamp := func(t time.Time) string { return t.Format("2006-01-02T15:04:05.000Z07:00") }
	switch phase {
	case PhaseLatency:
		for _, t := range ticks(t0, dt, 5*time.Second, 2*time.Second) {
			s.add(SvcCache, t, model.StreamStdout, fmt.Sprintf("%s WARN eviction pressure high used_memory=%dMB maxmemory=256MB policy=allkeys-lru", stamp(t), 250+s.rng.IntN(6)))
		}
	case PhaseErrors:
		for _, t := range ticks(t0, dt, 3*time.Second, time.Second) {
			s.add(SvcAPI, t, model.StreamStdout, jsonLine(map[string]any{
				"time": t.UTC().Format(time.RFC3339Nano), "level": "warn", "logger": "cache", "msg": "cache unavailable, falling back to database", "error": "OOM command not allowed",
			}))
		}
	case PhaseRestartLoop:
		for _, t := range ticks(t0, dt, 20*time.Second, 5*time.Second) {
			s.add(SvcCache, t, model.StreamStdout, fmt.Sprintf("%s INFO memory back under limit used_memory=%dMB evicted_keys=%d", stamp(t), 180+s.rng.IntN(30), 20000+s.rng.IntN(9000)))
		}
	}
}

// cascade: db lock contention, then the pool is exhausted everywhere, then the worker
// crash-loops.
func (s *sim) cascade(t0 time.Time, dt time.Duration, phase Phase, loopStart time.Duration) {
	switch phase {
	case PhaseLatency:
		for _, t := range ticks(t0, dt, 6*time.Second, 2*time.Second) {
			s.add(SvcAPI, t, model.StreamStdout, jsonLine(map[string]any{
				"time": t.UTC().Format(time.RFC3339Nano), "level": "warn", "logger": "db", "msg": "connection pool saturated",
				"open": 20, "in_use": 18 + s.rng.IntN(3), "wait_count": 10 + s.rng.IntN(60), "wait_duration_ms": 200 + s.rng.IntN(900),
			}))
		}
		for _, t := range ticks(t0, dt, 9*time.Second, 4*time.Second) {
			s.add(SvcDB, t, model.StreamStderr, s.pg(t, "LOG", fmt.Sprintf("process %d still waiting for ShareLock on transaction %d after 1000.112 ms", s.pid+s.rng.IntN(40), 880000+s.rng.IntN(10000))))
		}
	case PhaseErrors:
		for _, t := range ticks(t0, dt, 4*time.Second, time.Second) {
			s.add(SvcDB, t, model.StreamStderr, s.pg(t, "ERROR", "canceling statement due to statement timeout"))
		}
		for _, t := range ticks(t0, dt, 10*time.Second, 5*time.Second) {
			s.add(SvcCache, t, model.StreamStdout, fmt.Sprintf("%s ERROR upstream refresh failed key=\"products:list\" error=\"context deadline exceeded\" stale_served=true",
				t.Format("2006-01-02T15:04:05.000Z07:00")))
		}
	case PhaseRestartLoop:
		s.crashLoop(t0, dt, loopStart)
	}
}

// crashLoop emits a worker crash every 15s (panic + stack trace) followed by a restart banner.
func (s *sim) crashLoop(t0 time.Time, dt time.Duration, loopStart time.Duration) {
	for _, t := range ticks(t0, dt, 15*time.Second, 0) {
		s.add(SvcWorker, t, model.StreamStdout, s.logrus("INFO", t, "starting worker", "version", "1.8.2", "commit", "9f3c2ab", "concurrency", 8))
		t1 := t.Add(400 * time.Millisecond)
		s.add(SvcWorker, t1, model.StreamStdout, s.logrus("INFO", t1, "connected to queue", "broker", "redis://cache:6379/2", "backlog", 300+s.rng.IntN(900)))
		t2 := t.Add(1200 * time.Millisecond)
		s.add(SvcWorker, t2, model.StreamStdout, s.logrus("WARN", t2, "replaying unacked jobs", "count", 40+s.rng.IntN(80)))
	}
	for _, t := range ticks(t0, dt, 15*time.Second, 9*time.Second) {
		s.restarts++
		s.exitCode = 2
		// The first crash of each loop is an OOM kill; the rest are panics.
		if time.Duration(t.UnixNano()%int64(s.opts.Period))-loopStart < 15*time.Second {
			s.exitCode = 137
			for i, l := range []string{
				"fatal error: runtime: out of memory",
				"runtime stack:",
				"runtime.throw({0x9a1b20, 0x16})",
				"\t/usr/local/go/src/runtime/panic.go:1077 +0x5c",
			} {
				s.add(SvcWorker, t.Add(time.Duration(i)*time.Microsecond), model.StreamStderr, l)
			}
			s.event(SvcWorker, t.Add(time.Millisecond), storage.EventOOM, "worker killed: memory limit 512MiB exceeded", 137, nil)
			s.event(SvcWorker, t.Add(2*time.Millisecond), storage.EventDie, "worker exited (137)", 137, nil)
			s.event(SvcWorker, t.Add(3*time.Second), storage.EventRestart, "restarted by policy on-failure", 0, nil)
			continue
		}
		s.event(SvcWorker, t.Add(time.Millisecond), storage.EventDie, "worker exited (2)", 2, nil)
		s.event(SvcWorker, t.Add(3*time.Second), storage.EventRestart, "restarted by policy on-failure", 0, nil)
		stack := []string{
			"panic: runtime error: invalid memory address or nil pointer dereference",
			"[signal SIGSEGV: segmentation violation code=0x1 addr=0x18 pc=0x8f2c1a]",
			"",
			fmt.Sprintf("goroutine %d [running]:", 30+s.rng.IntN(40)),
			"main.(*Processor).applyDiscount(0xc0001a2000, 0x0)",
			"\t/app/internal/processor/discount.go:118 +0x1a",
			"main.(*Processor).handle(0xc0001a2000, {0xa1b2c0, 0xc000412000})",
			"\t/app/internal/processor/processor.go:74 +0x2f4",
			"main.(*Pool).run.func1()",
			"\t/app/internal/pool/pool.go:52 +0x8c",
			"created by main.(*Pool).run in goroutine 1",
			"\t/app/internal/pool/pool.go:47 +0x45",
		}
		for i, l := range stack {
			if l == "" {
				continue
			}
			ts := t.Add(time.Duration(i) * time.Microsecond)
			s.add(SvcWorker, ts, model.StreamStderr, l)
		}
	}
}
