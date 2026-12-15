package profile

// dedup finds repeated rows by their 64-bit hash. It remembers the first
// row of each distinct hash up to a cap; after that it still recognises
// rows it has seen but stops learning new ones, so the duplicate count
// becomes a lower bound and approx is set.
type dedup struct {
	seen   map[uint64]int64
	max    int
	approx bool
}

func newDedup(max int) *dedup { return &dedup{seen: map[uint64]int64{}, max: max} }

// check records a row and returns the first row with the same hash.
func (d *dedup) check(h uint64, row int64) (first int64, dup bool) {
	if f, ok := d.seen[h]; ok {
		return f, true
	}
	if len(d.seen) < d.max {
		d.seen[h] = row
	} else {
		d.approx = true
	}
	return 0, false
}
