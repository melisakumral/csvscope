package sketch

import "testing"

func TestReservoirKeepsAllWhenSmall(t *testing.T) {
	r := NewReservoir[int](10, 1)
	for i := 0; i < 4; i++ {
		r.Add(i)
	}
	if len(r.Items()) != 4 || r.Seen() != 4 {
		t.Fatalf("items %v seen %d", r.Items(), r.Seen())
	}
}

func TestReservoirIsUniform(t *testing.T) {
	// Each of 100 values should be kept in roughly k/n = 10% of runs.
	hits := make([]int, 100)
	const runs = 3000
	for s := 0; s < runs; s++ {
		r := NewReservoir[int](10, uint64(s))
		for i := 0; i < 100; i++ {
			r.Add(i)
		}
		if len(r.Items()) != 10 {
			t.Fatalf("sample size %d", len(r.Items()))
		}
		for _, v := range r.Items() {
			hits[v]++
		}
	}
	for v, h := range hits {
		if h < 200 || h > 400 {
			t.Fatalf("value %d kept %d times out of %d runs, want about 300", v, h, runs)
		}
	}
}

func TestReservoirReproducibleAndOffer(t *testing.T) {
	a, b := NewReservoir[int](5, 42), NewReservoir[int](5, 42)
	for i := 0; i < 1000; i++ {
		a.Add(i)
		if slot := b.Offer(); slot >= 0 {
			b.Put(slot, i)
		}
	}
	for i := range a.Items() {
		if a.Items()[i] != b.Items()[i] {
			t.Fatalf("same seed gave %v and %v", a.Items(), b.Items())
		}
	}
	if NewReservoir[int](0, 1).k != 1 {
		t.Fatal("size below one should be raised to one")
	}
}
