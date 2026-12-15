package sketch

import (
	"strconv"
	"testing"
)

func TestHLLEstimate(t *testing.T) {
	for _, n := range []int{0, 10, 1000, 100000} {
		h := NewHLL()
		for i := 0; i < n; i++ {
			h.Add(Hash("value-" + strconv.Itoa(i)))
			h.Add(Hash("value-" + strconv.Itoa(i))) // duplicates do not count
		}
		got := h.Estimate()
		tol := int64(float64(n)*0.03) + 1
		if got < int64(n)-tol || got > int64(n)+tol {
			t.Errorf("n=%d estimated %d", n, got)
		}
	}
}

func TestHashFieldsBoundaries(t *testing.T) {
	if HashFields([]string{"a", "bc"}) == HashFields([]string{"ab", "c"}) {
		t.Fatal("field boundaries must change the hash")
	}
	a, b := HashFields([]string{"x", "y"}), HashFields([]string{"x", "y"})
	if a != b {
		t.Fatal("hash must be deterministic")
	}
	if Hash("a") == Hash("b") {
		t.Fatal("different strings collided")
	}
}
