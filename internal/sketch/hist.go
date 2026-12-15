package sketch

import "math"

// Histogram counts values in equal-width bins over [Lo, Hi]. Values
// outside the range land in the first or last bin.
type Histogram struct {
	Lo     float64 `json:"lo"`
	Hi     float64 `json:"hi"`
	Counts []int64 `json:"counts"`
}

// NewHistogram returns a histogram with the given number of bins.
func NewHistogram(lo, hi float64, bins int) *Histogram {
	if bins < 1 {
		bins = 1
	}
	return &Histogram{Lo: lo, Hi: hi, Counts: make([]int64, bins)}
}

// Bin returns the bin index of x.
func (h *Histogram) Bin(x float64) int {
	n := len(h.Counts)
	if h.Hi <= h.Lo || math.IsNaN(x) {
		return 0
	}
	i := int((x - h.Lo) / (h.Hi - h.Lo) * float64(n))
	if i < 0 {
		return 0
	}
	if i >= n {
		return n - 1
	}
	return i
}

// Add counts x.
func (h *Histogram) Add(x float64) { h.Counts[h.Bin(x)]++ }

// Scale multiplies every count by f, rounding; used when the histogram was
// built from a sample of the values.
func (h *Histogram) Scale(f float64) {
	for i, c := range h.Counts {
		h.Counts[i] = int64(math.Round(float64(c) * f))
	}
}

// Total is the sum of the counts.
func (h *Histogram) Total() int64 {
	var t int64
	for _, c := range h.Counts {
		t += c
	}
	return t
}
