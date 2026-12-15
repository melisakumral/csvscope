package sketch

import (
	"math"
	"testing"
)

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

func TestWelford(t *testing.T) {
	var w Welford
	if w.Mean() != 0 || w.Variance() != 0 {
		t.Fatal("empty Welford should be zero")
	}
	for _, x := range []float64{2, 4, 4, 4, 5, 5, 7, 9} {
		w.Add(x)
	}
	if w.Count() != 8 || w.Mean() != 5 {
		t.Fatalf("count %d mean %v", w.Count(), w.Mean())
	}
	if !near(w.Variance(), 32.0/7, 1e-12) || !near(w.StdDev(), math.Sqrt(32.0/7), 1e-12) {
		t.Fatalf("variance %v", w.Variance())
	}
}

func TestWelfordLargeOffset(t *testing.T) {
	// The naive sum-of-squares formula loses all precision here.
	var w Welford
	for _, x := range []float64{1e9 + 4, 1e9 + 7, 1e9 + 13, 1e9 + 16} {
		w.Add(x)
	}
	if !near(w.Variance(), 30, 1e-6) {
		t.Fatalf("variance %v, want 30", w.Variance())
	}
}
