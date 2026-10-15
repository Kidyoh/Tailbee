package demo

import (
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/kidyoh/koozle/internal/ingest"
	"github.com/kidyoh/koozle/internal/model"
)

func TestPhaseAt(t *testing.T) {
	period := 5 * time.Minute
	base := time.Unix(0, 0).Add(100 * period) // cycle start
	cases := map[time.Duration]Phase{
		0:                 PhaseNormal,
		129 * time.Second: PhaseNormal,
		131 * time.Second: PhaseLatency,
		195 * time.Second: PhaseErrors,
		245 * time.Second: PhaseRestartLoop,
		299 * time.Second: PhaseRestartLoop,
		300 * time.Second: PhaseNormal,
	}
	for off, want := range cases {
		if got, _ := PhaseAt(base.Add(off), period); got != want {
			t.Errorf("PhaseAt(+%v) = %v, want %v", off, got, want)
		}
	}
}

func TestTicks(t *testing.T) {
	t0 := time.Unix(100, 0)
	got := ticks(t0, 25*time.Second, 10*time.Second, 3*time.Second)
	if len(got) != 3 || got[0].Unix() != 103 || got[2].Unix() != 123 {
		t.Fatalf("ticks = %v", got)
	}
	if len(ticks(t0, 200*time.Millisecond, 10*time.Second, 0)) != 1 {
		t.Fatal("expected tick at window start")
	}
}

// TestScenario runs one full incident cycle and checks every phase produces its signature.
func TestScenario(t *testing.T) {
	period := 5 * time.Minute
	sources := map[string]int64{SvcGateway: 1, SvcAPI: 2, SvcWorker: 3, SvcDB: 4, SvcCache: 5}
	s := newSim(Options{Period: period, Rate: 9}, sources, rand.New(rand.NewPCG(1, 2)))
	start := time.Unix(0, 0).Add(1000 * period)

	type stats struct {
		lines, errors int
		levels        map[model.Level]int
	}
	byPhase := map[Phase]*stats{}
	rids := map[string]map[int64]bool{}
	var prev time.Time
	for ts := start; ts.Before(start.Add(period)); ts = ts.Add(time.Second) {
		phase, _ := PhaseAt(ts, period)
		st := byPhase[phase]
		if st == nil {
			st = &stats{levels: map[model.Level]int{}}
			byPhase[phase] = st
		}
		s.window(ts, time.Second, func(l ingest.RawLine) bool {
			if l.TS.Before(prev) {
				t.Fatalf("lines out of order")
			}
			prev = l.TS
			p := ingest.Parse(l.Line)
			st.lines++
			st.levels[p.Level]++
			if p.Level >= model.LevelError {
				st.errors++
			}
			if p.RequestID != "" {
				if rids[p.RequestID] == nil {
					rids[p.RequestID] = map[int64]bool{}
				}
				rids[p.RequestID][l.SourceID] = true
			}
			return true
		})
	}

	normal := byPhase[PhaseNormal]
	perSec := float64(normal.lines) / 130
	if perSec < 25 || perSec > 120 {
		t.Errorf("normal rate = %.1f lines/s", perSec)
	}
	if ratio := float64(normal.errors) / float64(normal.lines); ratio > 0.02 {
		t.Errorf("normal error ratio = %.3f", ratio)
	}
	if byPhase[PhaseLatency].levels[model.LevelWarn] < 10 {
		t.Errorf("latency phase warns = %d", byPhase[PhaseLatency].levels[model.LevelWarn])
	}
	if errs := byPhase[PhaseErrors]; float64(errs.errors)/float64(errs.lines) < 0.15 {
		t.Errorf("error phase ratio = %d/%d", errs.errors, errs.lines)
	}
	if byPhase[PhaseRestartLoop].levels[model.LevelFatal] < 3 {
		t.Errorf("restart loop fatals = %d", byPhase[PhaseRestartLoop].levels[model.LevelFatal])
	}
	if s.takeRestarts() != 4 {
		t.Errorf("restarts != 4")
	}
	// request IDs must flow across services
	multi := 0
	for _, srcs := range rids {
		if len(srcs) >= 3 {
			multi++
		}
	}
	if multi < 100 {
		t.Errorf("only %d request ids span 3+ services", multi)
	}
}

func TestLevelsDetectedForEveryFormat(t *testing.T) {
	sources := map[string]int64{SvcGateway: 1, SvcAPI: 2, SvcWorker: 3, SvcDB: 4, SvcCache: 5}
	s := newSim(Options{Period: 5 * time.Minute, Rate: 9}, sources, rand.New(rand.NewPCG(3, 4)))
	unknown := map[int64][]string{}
	s.window(time.Unix(0, 0), 60*time.Second, func(l ingest.RawLine) bool {
		if p := ingest.Parse(l.Line); p.Level == model.LevelUnknown && l.SourceID != 1 {
			unknown[l.SourceID] = append(unknown[l.SourceID], l.Line)
		}
		return true
	})
	for src, lines := range unknown {
		t.Errorf("source %d has %d lines with unknown level, e.g. %q", src, len(lines), strings.Join(lines[:1], ""))
	}
}
