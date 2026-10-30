package demo

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/kidyoh/tailbee/internal/model"
)

// UsageRecorder receives simulated resource samples (the hub's stats.Store).
type UsageRecorder interface {
	Add(sourceID int64, s model.Stats)
	SetCapacity(c model.Capacity)
}

// SetUsageRecorder sets where simulated CPU and memory go; call before Start.
func (d *Demo) SetUsageRecorder(r UsageRecorder) { d.usage = r }

const mib = 1 << 20

// Baseline CPU (% of one core at average traffic), memory and limit per service.
var usageBase = map[string]struct {
	cpu      float64
	mem, lim uint64
	netKB    float64 // KB/s each way at average traffic
	diskKB   float64 // KB/s written
}{
	SvcGateway: {4, 38 * mib, 256 * mib, 420, 0},
	SvcAPI:     {18, 310 * mib, 1024 * mib, 260, 2},
	SvcWorker:  {26, 420 * mib, 768 * mib, 60, 8},
	SvcDB:      {22, 940 * mib, 2048 * mib, 180, 140},
	SvcCache:   {6, 190 * mib, 512 * mib, 120, 0},
}

// usageSim turns the incident script into resource usage, with cumulative network and
// disk counters like Docker's.
type usageSim struct {
	rng      *rand.Rand
	counters map[string]*[4]float64 // rx, tx, read, write bytes
}

func (u *usageSim) sample(svc string, t time.Time, period time.Duration, dt time.Duration) model.Stats {
	b := usageBase[svc]
	traffic := diurnal(t)
	sc := ScenarioAt(t, period)
	phase, inPhase := PhaseAt(t, period)
	cpu := b.cpu * traffic
	mem := float64(b.mem) * (0.97 + 0.06*u.rng.Float64())
	netK, diskK := b.netKB*traffic, b.diskKB*traffic
	switch sc {
	case ScenarioCascade:
		switch {
		case svc == SvcDB && phase == PhaseLatency:
			cpu, diskK = 95+40*u.rng.Float64(), diskK*3
		case svc == SvcDB && phase == PhaseErrors:
			cpu = 170 + 30*u.rng.Float64()
		case svc == SvcAPI && (phase == PhaseLatency || phase == PhaseErrors):
			cpu, mem = cpu*2.6, mem*1.35
		case svc == SvcWorker && phase == PhaseRestartLoop:
			cpu, mem = 60*u.rng.Float64(), float64(120*mib)+float64(200*mib)*u.rng.Float64()
		}
	case ScenarioBadDeploy:
		if svc == SvcAPI && phase != PhaseNormal {
			cpu *= 1.7
		}
	case ScenarioMemoryLeak:
		if svc == SvcWorker {
			// The heap grows through the cycle until the OOM kill resets it.
			frac := float64(t.UnixNano()%int64(period)) / float64(period)
			if phase == PhaseRestartLoop && inPhase > 5*time.Second {
				mem = float64(260 * mib)
			} else {
				mem = float64(b.mem) + frac*float64(b.lim-b.mem)*0.98
				cpu *= 1 + frac
			}
		}
	case ScenarioCacheStorm:
		switch {
		case svc == SvcCache && phase != PhaseNormal:
			cpu, mem = 35+15*u.rng.Float64(), float64(b.lim)*0.985
		case svc == SvcDB && phase == PhaseErrors:
			cpu, diskK = cpu*2.8, diskK*2
		}
	}
	cpu *= 0.85 + 0.3*u.rng.Float64()
	c := u.counters[svc]
	if c == nil {
		c = &[4]float64{}
		u.counters[svc] = c
	}
	s := dt.Seconds()
	c[0] += netK * 1024 * s * (0.9 + 0.2*u.rng.Float64())
	c[1] += netK * 1024 * s * (0.9 + 0.2*u.rng.Float64()) * 1.3
	c[2] += diskK * 1024 * s * 0.2
	c[3] += diskK * 1024 * s * (0.8 + 0.4*u.rng.Float64())
	return model.Stats{TS: t, CPU: math.Round(cpu*10) / 10, Mem: uint64(mem), MemLimit: b.lim,
		NetRx: uint64(c[0]), NetTx: uint64(c[1]), BlkRead: uint64(c[2]), BlkWrite: uint64(c[3]), PIDs: uint64(4 + u.rng.IntN(20))}
}
