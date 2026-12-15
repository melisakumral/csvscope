package sketch

import (
	"math"
	"testing"
)

func TestHistogram(t *testing.T) {
	h := NewHistogram(0, 10, 5)
	for _, x := range []float64{0, 1.9, 2, 9.99, 10, -3, 42, math.NaN()} {
		h.Add(x)
	}
	want := []int64{4, 1, 0, 0, 3}
	for i, c := range want {
		if h.Counts[i] != c {
			t.Fatalf("counts %v, want %v", h.Counts, want)
		}
	}
	if h.Total() != 8 {
		t.Fatalf("total %d", h.Total())
	}
	h.Scale(2.5)
	if h.Counts[0] != 10 || h.Counts[1] != 3 {
		t.Fatalf("scaled %v", h.Counts)
	}
}

func TestHistogramDegenerate(t *testing.T) {
	h := NewHistogram(5, 5, 0)
	h.Add(5)
	h.Add(7)
	if len(h.Counts) != 1 || h.Counts[0] != 2 {
		t.Fatalf("counts %v", h.Counts)
	}
}
