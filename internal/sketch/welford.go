// Package sketch holds the constant-memory summaries used while streaming:
// running moments, quantile estimates, samples, cardinality estimates,
// histograms and a binned row matrix.
package sketch

import "math"

// Welford keeps a running count, mean and variance with Welford's online
// algorithm, which stays accurate where the naive sum of squares cancels.
type Welford struct {
	n    int64
	mean float64
	m2   float64
}

// Add folds x in.
func (w *Welford) Add(x float64) {
	w.n++
	d := x - w.mean
	w.mean += d / float64(w.n)
	w.m2 += d * (x - w.mean)
}

// Count is the number of values added.
func (w *Welford) Count() int64 { return w.n }

// Mean is the running mean; 0 when empty.
func (w *Welford) Mean() float64 { return w.mean }

// Variance is the sample variance (n-1 denominator); 0 below two values.
func (w *Welford) Variance() float64 {
	if w.n < 2 {
		return 0
	}
	return w.m2 / float64(w.n-1)
}

// StdDev is the sample standard deviation.
func (w *Welford) StdDev() float64 { return math.Sqrt(w.Variance()) }
