// Package anomaly detects deviations in log behaviour (error spikes, new patterns, silent
// containers, crash loops, OOM kills) and groups them into incidents.
package anomaly

import "math"

// EWMA tracks an exponentially weighted mean and variance of a per-minute rate.
type EWMA struct {
	Mean    float64
	Var     float64
	Samples int
}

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

// UpdateRobust is Update with outliers capped (winsorized) at max(3×mean+5, mean+3σ), so a
// spike — especially one during warm-up, before it can be flagged — cannot inflate the
// baseline and hide the next one.
func (e *EWMA) UpdateRobust(x, alpha float64) {
	if e.Samples >= 3 {
		if cap := math.Max(3*e.Mean+5, e.Mean+3*e.Std()); x > cap {
			x = cap
		}
	}
	e.Update(x, alpha)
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
