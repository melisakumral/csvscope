package sketch

import (
	"math"
	"math/bits"
)

// hllP is the HyperLogLog precision: 2^14 registers, about 0.8% standard
// error, 16 KiB per column.
const hllP = 14

// HLL estimates the number of distinct hashed values (HyperLogLog with
// linear counting for small cardinalities).
type HLL struct {
	reg [1 << hllP]uint8
}

// NewHLL returns an empty estimator.
func NewHLL() *HLL { return &HLL{} }

// Add records one 64-bit hash.
func (h *HLL) Add(x uint64) {
	idx := x >> (64 - hllP)
	w := x<<hllP | 1<<(hllP-1)
	if r := uint8(bits.LeadingZeros64(w) + 1); r > h.reg[idx] { // #nosec G115 -- at most 65
		h.reg[idx] = r
	}
}

// Estimate returns the approximate number of distinct values added.
func (h *HLL) Estimate() int64 {
	const m = float64(1 << hllP)
	sum, zeros := 0.0, 0
	for _, r := range h.reg {
		sum += math.Ldexp(1, -int(r))
		if r == 0 {
			zeros++
		}
	}
	e := 0.7213 / (1 + 1.079/m) * m * m / sum
	if e <= 2.5*m && zeros > 0 {
		e = m * math.Log(m/float64(zeros))
	}
	return int64(math.Round(e))
}

// mix is the splitmix64 finaliser; it spreads FNV output over all bits.
func mix(x uint64) uint64 {
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	x ^= x >> 31
	return x
}

// FNV-1a parameters.
const (
	fnvOffset = 14695981039346656037
	fnvPrime  = 1099511628211
)

// Hash returns a well-mixed 64-bit hash of s (FNV-1a, then mixed).
func Hash(s string) uint64 {
	h := uint64(fnvOffset)
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= fnvPrime
	}
	return mix(h)
}

// HashFields hashes a record; field boundaries are part of the hash, so
// "a,bc" and "ab,c" differ.
func HashFields(fields []string) uint64 {
	h := uint64(fnvOffset)
	for _, f := range fields {
		for i := 0; i < len(f); i++ {
			h ^= uint64(f[i])
			h *= fnvPrime
		}
		h ^= 0x1f
		h *= fnvPrime
	}
	return mix(h)
}
