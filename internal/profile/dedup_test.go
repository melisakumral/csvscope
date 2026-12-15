package profile

import "testing"

func TestDedupExact(t *testing.T) {
	d := newDedup(10)
	if _, dup := d.check(1, 1); dup {
		t.Fatal("first row is not a duplicate")
	}
	if first, dup := d.check(1, 5); !dup || first != 1 {
		t.Fatalf("first %d dup %v", first, dup)
	}
	if d.approx {
		t.Fatal("below the cap the count is exact")
	}
}

func TestDedupCapTurnsApproximate(t *testing.T) {
	d := newDedup(2)
	d.check(1, 1)
	d.check(2, 2)
	d.check(3, 3) // not remembered
	if !d.approx {
		t.Fatal("cap reached, count should be approximate")
	}
	if _, dup := d.check(3, 4); dup {
		t.Fatal("rows past the cap are not remembered")
	}
	if _, dup := d.check(2, 5); !dup {
		t.Fatal("rows before the cap are still recognised")
	}
}
