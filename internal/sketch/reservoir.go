package sketch

import "math/rand/v2"

// Reservoir keeps a uniform random sample of at most k items from a stream
// of unknown length (Vitter's algorithm R). A fixed seed makes the sample
// reproducible.
type Reservoir[T any] struct {
	k     int
	seen  int64
	items []T
	rng   *rand.Rand
}

// NewReservoir returns a reservoir of size k seeded with seed.
func NewReservoir[T any](k int, seed uint64) *Reservoir[T] {
	if k < 1 {
		k = 1
	}
	// #nosec G404 -- sampling needs reproducibility, not unpredictability
	return &Reservoir[T]{k: k, rng: rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))}
}

// Offer reports whether the next item would be kept, without storing it.
// Call Put with the item when it returns a slot of 0 or more; this lets the
// caller skip copying items that are dropped anyway.
func (r *Reservoir[T]) Offer() int {
	r.seen++
	if len(r.items) < r.k {
		return len(r.items)
	}
	if j := r.rng.Int64N(r.seen); j < int64(r.k) {
		return int(j)
	}
	return -1
}

// Put stores x in a slot returned by Offer.
func (r *Reservoir[T]) Put(slot int, x T) {
	if slot == len(r.items) {
		r.items = append(r.items, x)
		return
	}
	r.items[slot] = x
}

// Add offers x and keeps it if chosen.
func (r *Reservoir[T]) Add(x T) {
	if slot := r.Offer(); slot >= 0 {
		r.Put(slot, x)
	}
}

// Items returns the sample. The slice is shared with the reservoir.
func (r *Reservoir[T]) Items() []T { return r.items }

// Seen is the number of items offered.
func (r *Reservoir[T]) Seen() int64 { return r.seen }
