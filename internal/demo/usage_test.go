package demo

import (
	"math/rand/v2"
	"testing"
	"time"
)

// The simulated usage tells the same story as the logs.
func TestUsageFollowsTheIncident(t *testing.T) {
	period := 10 * time.Minute
	u := &usageSim{rng: rand.New(rand.NewPCG(1, 2)), counters: map[string]*[4]float64{}}
	cycle := func(sc Scenario) time.Time { // the start of a cycle playing sc
		t := time.Unix(0, 0)
		for ScenarioAt(t, period) != sc {
			t = t.Add(period)
		}
		return t
	}
	at := func(sc Scenario, want Phase) time.Time {
		for t := cycle(sc); ; t = t.Add(time.Second) {
			if p, in := PhaseAt(t, period); p == want && in > 20*time.Second {
				return t
			}
		}
	}
	if normal, storm := u.sample(SvcDB, at(ScenarioCascade, PhaseNormal), period, 5*time.Second), u.sample(SvcDB, at(ScenarioCascade, PhaseErrors), period, 5*time.Second); storm.CPU < 3*normal.CPU || storm.CPU < 150 {
		t.Fatalf("db cpu: normal %v, during the cascade %v", normal.CPU, storm.CPU)
	}
	early := u.sample(SvcWorker, cycle(ScenarioMemoryLeak).Add(time.Minute), period, 5*time.Second)
	late := u.sample(SvcWorker, at(ScenarioMemoryLeak, PhaseErrors), period, 5*time.Second)
	if late.Mem <= early.Mem || late.Mem < late.MemLimit*8/10 || late.Mem > late.MemLimit {
		t.Fatalf("worker memory: %d MiB then %d MiB of %d", early.Mem>>20, late.Mem>>20, late.MemLimit>>20)
	}
	a := u.sample(SvcGateway, time.Unix(1000, 0), period, 5*time.Second)
	b := u.sample(SvcGateway, time.Unix(1005, 0), period, 5*time.Second)
	if b.NetRx <= a.NetRx || b.NetTx <= a.NetTx {
		t.Fatal("network counters must grow")
	}
}
