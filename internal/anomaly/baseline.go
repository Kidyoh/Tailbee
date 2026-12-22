// Package anomaly detects deviations in log behaviour (error spikes, new patterns, silent
// containers, crash loops, OOM kills) and groups them into incidents.
package anomaly

import (
	"math"
	"slices"
)

// EWMA tracks an exponentially weighted mean and variance of a per-minute rate.
type EWMA struct {
	Mean    float64
	Var     float64
	Samples int

	early []float64 // the first minutes, until there are enough to trust the mean
}

// earlySamples is how many minutes are judged together before the moving average takes over.
const earlySamples = 15

// Update folds x in with smoothing factor alpha.
func (e *EWMA) Update(x, alpha float64) {
	if e.Samples == 0 {
		e.Mean, e.Var = x, 0
		e.Samples = 1
		return
	}
	d := x - e.Mean
	e.Mean += alpha * d
	e.Var = (1 - alpha) * (e.Var + alpha*d*d)
	e.Samples++
}

// UpdateRobust is Update with outliers capped (winsorized), so a spike cannot inflate the
// baseline and hide the next one.
//
// The first minutes are the hard part: Tailbee is often started in the middle of an outage,
// and an average would then learn that broken is normal. They are kept and judged together,
// each capped at 3×median+5, so an outage shorter than half of them leaves no trace. After
// that the cap is max(3×mean+5, mean+3σ).
func (e *EWMA) UpdateRobust(x, alpha float64) {
	if e.Samples == len(e.early) && e.Samples < earlySamples {
		e.early = append(e.early, x)
		e.Samples++
		e.Mean, e.Var = cappedStats(e.early)
		return
	}
	e.early = nil
	if e.Samples >= 3 {
		if cap := math.Max(3*e.Mean+5, e.Mean+3*e.Std()); x > cap {
			x = cap
		}
	}
	e.Update(x, alpha)
}

// cappedStats is the mean and variance of xs with each value capped at 3×median+5.
func cappedStats(xs []float64) (mean, variance float64) {
	sorted := slices.Clone(xs)
	slices.Sort(sorted)
	limit := 3*sorted[(len(sorted)-1)/2] + 5
	n := float64(len(xs))
	for _, x := range xs {
		mean += math.Min(x, limit) / n
	}
	for _, x := range xs {
		d := math.Min(x, limit) - mean
		variance += d * d / n
	}
	return mean, variance
}

// Std is the standard deviation.
func (e *EWMA) Std() float64 { return math.Sqrt(e.Var) }

// Z is the z-score of x against the baseline, with a floor on the deviation so that a
// perfectly flat history does not make every small change infinite.
func (e *EWMA) Z(x, minStd float64) float64 {
	return (x - e.Mean) / math.Max(e.Std(), minStd)
}

// Seasonal holds a typical per-minute value for each hour of the day, learned from history.
type Seasonal struct {
	ByHour [24]float64
	Known  [24]bool
}

// Expected returns the seasonal expectation for an hour, if known.
func (s *Seasonal) Expected(hour int) (float64, bool) {
	if s == nil || hour < 0 || hour > 23 || !s.Known[hour] {
		return 0, false
	}
	return s.ByHour[hour], true
}
