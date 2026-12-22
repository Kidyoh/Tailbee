package anomaly

import "testing"

// Tailbee is often started because something is already broken. The outage it wakes up in
// must not become the baseline that hides the next one.
func TestBaselineLearnedDuringAnOutage(t *testing.T) {
	var b EWMA
	for i := 0; i < 5; i++ {
		b.UpdateRobust(450, 0.05)
	}
	for i := 0; i < 6; i++ {
		b.UpdateRobust(4, 0.05)
	}
	if b.Mean > 20 || b.Std() > 20 {
		t.Fatalf("after a 5-minute outage and 6 normal minutes: mean %.1f, std %.1f", b.Mean, b.Std())
	}
}

func TestBaselineOfASteadyRate(t *testing.T) {
	var b EWMA
	for i := 0; i < 200; i++ {
		b.UpdateRobust(float64(98+i%5), 0.05)
	}
	if b.Mean < 99 || b.Mean > 101 || b.Std() > 3 || b.Samples != 200 {
		t.Fatalf("mean %.1f, std %.1f, samples %d", b.Mean, b.Std(), b.Samples)
	}
	// A rate that really changes is learned in time.
	for i := 0; i < 200; i++ {
		b.UpdateRobust(500, 0.05)
	}
	if b.Mean < 450 {
		t.Fatalf("a lasting new rate was not learned: mean %.1f", b.Mean)
	}
}
