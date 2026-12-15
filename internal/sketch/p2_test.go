package sketch

import (
	"math/rand/v2"
	"sort"
	"testing"
)

func TestP2SmallIsExact(t *testing.T) {
	e := NewP2(0.5)
	if e.Value() != 0 {
		t.Fatal("empty estimator should report 0")
	}
	for _, x := range []float64{9, 1, 5} {
		e.Add(x)
	}
	if e.Value() != 5 || e.Count() != 3 {
		t.Fatalf("median of 3 = %v", e.Value())
	}
}

func TestP2Accuracy(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	ests := map[float64]*P2{0.25: NewP2(0.25), 0.5: NewP2(0.5), 0.75: NewP2(0.75), 0.95: NewP2(0.95)}
	vals := make([]float64, 0, 50000)
	for i := 0; i < 50000; i++ {
		x := rng.NormFloat64()*10 + 100
		vals = append(vals, x)
		for _, e := range ests {
			e.Add(x)
		}
	}
	sort.Float64s(vals)
	for p, e := range ests {
		want := Quantile(vals, p)
		if !near(e.Value(), want, 0.3) {
			t.Errorf("p%.2f estimate %.3f, exact %.3f", p, e.Value(), want)
		}
	}
}

func TestP2SortedInput(t *testing.T) {
	e := NewP2(0.5)
	for i := 1; i <= 1001; i++ {
		e.Add(float64(i))
	}
	if !near(e.Value(), 501, 5) {
		t.Fatalf("median of 1..1001 estimated %v", e.Value())
	}
}

func TestQuantile(t *testing.T) {
	v := []float64{1, 2, 3, 4}
	if Quantile(nil, 0.5) != 0 || Quantile(v, 0) != 1 || Quantile(v, 1) != 4 || Quantile(v, 0.5) != 2.5 {
		t.Fatal("Quantile interpolation is wrong")
	}
}
