// Command loadtest drives the ingest pipeline and storage with realistic multi-container
// traffic at a target rate, then reports throughput, CPU, memory and search latency.
//
//	go run ./scripts/loadtest -rate 10000 -duration 30s -procs 2
//
// It runs in-process (no HTTP, no Docker) so it measures Tailbee's own costs.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"os"
	"runtime"
	"runtime/pprof"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/kidyoh/tailbee/internal/anomaly"
	"github.com/kidyoh/tailbee/internal/ingest"
	"github.com/kidyoh/tailbee/internal/model"
	"github.com/kidyoh/tailbee/internal/storage"
	"github.com/kidyoh/tailbee/internal/storage/query"
	"github.com/kidyoh/tailbee/internal/storage/sqlite"
	tmpl "github.com/kidyoh/tailbee/internal/templates"
)

var templates = []func(r *rand.Rand, t time.Time) string{
	func(r *rand.Rand, t time.Time) string {
		return fmt.Sprintf(`{"time":"%s","level":"info","msg":"request completed","method":"GET","route":"/api/products/:id","status":200,"duration_ms":%.1f,"request_id":"%016x","user_id":%d}`,
			t.Format(time.RFC3339Nano), 5+r.Float64()*80, r.Uint64(), 1000+r.IntN(9000))
	},
	func(r *rand.Rand, t time.Time) string {
		return fmt.Sprintf(`%d.%d.%d.%d - - [%s] "GET /api/cart HTTP/1.1" %d %d "-" "Mozilla/5.0" rt=%.3f request_id=%016x`,
			r.IntN(255), r.IntN(255), r.IntN(255), r.IntN(255), t.Format("02/Jan/2006:15:04:05 -0700"), []int{200, 200, 200, 404, 502}[r.IntN(5)], r.IntN(5000), r.Float64()/10, r.Uint64())
	},
	func(r *rand.Rand, t time.Time) string {
		return fmt.Sprintf("time=%s level=%s msg=\"job finished\" job=send_email id=job_%06d duration=%dms", t.Format(time.RFC3339), []string{"info", "info", "warn", "error"}[r.IntN(4)], r.IntN(999999), r.IntN(900))
	},
	func(r *rand.Rand, t time.Time) string {
		return fmt.Sprintf("%s UTC [%d] LOG:  duration: %.3f ms  statement: SELECT * FROM orders WHERE id = $1", t.UTC().Format("2006-01-02 15:04:05.000"), 1000+r.IntN(50), r.Float64()*900)
	},
	func(r *rand.Rand, t time.Time) string {
		return fmt.Sprintf("\x1b[36mINFO\x1b[0m[%s] cache refresh  keys=%d hit_rate=%.2f", t.Format("15:04:05"), r.IntN(50000), r.Float64())
	},
}

func cpuTime() time.Duration {
	var ru syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_SELF, &ru)
	return time.Duration(ru.Utime.Nano() + ru.Stime.Nano())
}

func rssMB() float64 {
	b, err := os.ReadFile("/proc/self/statm")
	if err != nil {
		return 0
	}
	var size, res int64
	fmt.Sscanf(string(b), "%d %d", &size, &res)
	return float64(res*int64(os.Getpagesize())) / (1 << 20)
}

func main() {
	rate := flag.Int("rate", 10_000, "target lines per second")
	duration := flag.Duration("duration", 30*time.Second, "how long to generate load")
	containers := flag.Int("containers", 20, "number of simulated containers")
	procs := flag.Int("procs", 2, "GOMAXPROCS (simulates a small VM)")
	dir := flag.String("dir", "", "data directory (default: temp dir, removed afterwards)")
	history := flag.Duration("history", 0, "instead of real-time load, write -lines lines spread over this much past time as fast as possible")
	lines := flag.Int("lines", 3_000_000, "lines to write in -history mode")
	cpuprofile := flag.String("cpuprofile", "", "write a CPU profile to this file")
	intel := flag.Bool("intel", true, "run template mining and anomaly detection on the ingest path, as the hub does")
	flag.Parse()
	runtime.GOMAXPROCS(*procs)
	if *cpuprofile != "" {
		f, err := os.Create(*cpuprofile)
		if err != nil {
			panic(err)
		}
		_ = pprof.StartCPUProfile(f)
		defer pprof.StopCPUProfile()
	}

	dataDir := *dir
	if dataDir == "" {
		d, err := os.MkdirTemp("", "tailbee-load-*")
		if err != nil {
			panic(err)
		}
		defer os.RemoveAll(d)
		dataDir = d
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	store, err := sqlite.Open(dataDir, log)
	if err != nil {
		panic(err)
	}
	defer store.Close()

	ctx := context.Background()
	sources := make([]int64, *containers)
	for i := range sources {
		id, err := store.UpsertSource(ctx, &model.Container{ID: fmt.Sprintf("load-%03d", i), Name: fmt.Sprintf("svc-%03d", i), Image: "load:1"})
		if err != nil {
			panic(err)
		}
		sources[i] = id
	}

	hub := ingest.NewHub()
	pipe := ingest.NewPipeline(ingest.Config{}, store, hub, ingest.NewMeter(), log)
	if *intel {
		ts, err := tmpl.NewService(ctx, store, tmpl.Config{})
		if err != nil {
			panic(err)
		}
		eng := anomaly.New(anomaly.Config{}, store, anomaly.Lookups{
			Container: func(int64) *model.Container { return nil },
			Template: func(id int64) (anomaly.TemplateInfo, bool) {
				t, ok := ts.Miner.Get(id)
				if !ok {
					return anomaly.TemplateInfo{}, false
				}
				return anomaly.TemplateInfo{Text: t.Text(), Level: t.Level}, true
			},
		}, log)
		go eng.Start(ctx)
		pipe.SetHooks(ingest.Hooks{Assign: ts.Assign, Observe: []func([]model.Entry){eng.Observe}, AfterWrite: func(ctx context.Context) { _ = ts.Persist(ctx) }})
	}
	pipeCtx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { pipe.Run(pipeCtx); close(done) }()

	// One live-tail subscriber, like an open browser tab.
	sub := hub.Subscribe(nil, 256)
	go func() {
		for range sub.C {
		}
	}()

	if *history > 0 {
		runHistory(ctx, pipe, store, sources, *history, *lines, stop, done)
		return
	}

	fmt.Printf("tailbee loadtest: %d lines/s for %s across %d containers, GOMAXPROCS=%d\n", *rate, *duration, *containers, *procs)
	var sent atomic.Int64
	cpu0, wall0 := cpuTime(), time.Now()
	var peakRSS float64

	// Generate in 10ms ticks to keep the rate smooth.
	r := rand.New(rand.NewPCG(1, 2))
	tick := time.NewTicker(10 * time.Millisecond)
	perTick := float64(*rate) / 100
	var carry float64
	deadline := time.Now().Add(*duration)
	lastReport := time.Now()
	var lastSent int64
	for now := range tick.C {
		if now.After(deadline) {
			break
		}
		carry += perTick
		n := int(carry)
		carry -= float64(n)
		for i := 0; i < n; i++ {
			t := now.Add(time.Duration(i) * time.Microsecond)
			line := templates[r.IntN(len(templates))](r, t)
			_ = pipe.Submit(ctx, ingest.RawLine{SourceID: sources[r.IntN(len(sources))], TS: t, Stream: model.StreamStdout, Line: line})
		}
		sent.Add(int64(n))
		if now.Sub(lastReport) >= 5*time.Second {
			s := sent.Load()
			rss := rssMB()
			peakRSS = max(peakRSS, rss)
			fmt.Printf("  %5.0fs  %7.0f lines/s  rss %.0f MB\n", now.Sub(wall0).Seconds(), float64(s-lastSent)/now.Sub(lastReport).Seconds(), rss)
			lastReport, lastSent = now, s
		}
	}
	tick.Stop()
	genElapsed := time.Since(wall0)
	stop()
	<-done
	sub.Close()
	drainElapsed := time.Since(wall0)
	cpu := cpuTime() - cpu0
	peakRSS = max(peakRSS, rssMB())

	total := sent.Load()
	st, _ := store.Stats(ctx)
	fmt.Println()
	fmt.Printf("sent            %d lines in %.1fs (%.0f lines/s)\n", total, genElapsed.Seconds(), float64(total)/genElapsed.Seconds())
	fmt.Printf("persisted       %d lines, all written after %.1fs\n", st.Lines, drainElapsed.Seconds())
	fmt.Printf("cpu             %.1f%% of one core (%.2f cores of %d)\n", 100*cpu.Seconds()/drainElapsed.Seconds(), cpu.Seconds()/drainElapsed.Seconds(), *procs)
	fmt.Printf("memory          peak RSS %.0f MB\n", peakRSS)
	fmt.Printf("disk            %.1f MB (%.0f bytes/line)\n", float64(st.Bytes)/(1<<20), float64(st.Bytes)/float64(max(1, st.Lines)))
	fmt.Printf("live drops      %d\n", sub.TakeDropped())

	searchSuite(ctx, store, wall0.Add(-time.Minute), time.Now())
}

var suite = []string{``, `level:error`, `"request completed"`, `container:svc-007 level:>=warn`, `status:502`, `duration_ms:>70`, `timeout`, `/job_00\d+/`}

func runHistory(ctx context.Context, pipe *ingest.Pipeline, store *sqlite.Store, sources []int64, history time.Duration, lines int, stop context.CancelFunc, done chan struct{}) {
	fmt.Printf("tailbee loadtest: writing %d lines spread over %s\n", lines, history)
	r := rand.New(rand.NewPCG(3, 4))
	end := time.Now()
	start := end.Add(-history)
	step := history / time.Duration(lines)
	wall := time.Now()
	for i := 0; i < lines; i++ {
		t := start.Add(time.Duration(i) * step)
		_ = pipe.Submit(ctx, ingest.RawLine{SourceID: sources[r.IntN(len(sources))], TS: t, Stream: model.StreamStdout, Line: templates[r.IntN(len(templates))](r, t)})
		if i > 0 && i%500_000 == 0 {
			fmt.Printf("  %d lines (%.0f lines/s)\n", i, float64(i)/time.Since(wall).Seconds())
		}
	}
	stop()
	<-done
	st, _ := store.Stats(ctx)
	fmt.Printf("wrote %d lines in %.1fs (%.0f lines/s), %d shards, %.1f GB\n", st.Lines, time.Since(wall).Seconds(), float64(st.Lines)/time.Since(wall).Seconds(), st.Shards, float64(st.Bytes)/(1<<30))
	searchSuite(ctx, store, start, end)
}

func searchSuite(ctx context.Context, store *sqlite.Store, from, to time.Time) {
	fmt.Printf("\nsearch latency over %s (newest 200 matches; histogram 120 buckets):\n", to.Sub(from).Round(time.Second))
	for _, q := range suite {
		pq, err := query.Parse(q, time.Now())
		if err != nil {
			panic(err)
		}
		start := time.Now()
		res, err := store.Search(ctx, storage.SearchRequest{Query: pq, From: from, To: to, Limit: 200})
		if err != nil {
			panic(err)
		}
		hstart := time.Now()
		_, err = store.Histogram(ctx, storage.HistogramRequest{Query: pq, From: from, To: to, Buckets: 120})
		if err != nil {
			panic(err)
		}
		fmt.Printf("  %-34s search %7.1f ms (%3d hits)  histogram %7.1f ms\n", fmtQuery(q), ms(hstart.Sub(start)), len(res.Entries), ms(time.Since(hstart)))
	}
}

func fmtQuery(q string) string {
	if q == "" {
		return "(all)"
	}
	return strings.ReplaceAll(q, "\n", " ")
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }
