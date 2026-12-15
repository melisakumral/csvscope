package sketch

import (
	"math"
	"sort"
)

// P2 estimates one quantile of a stream in constant memory with the P²
// algorithm of Jain and Chlamtac (1985): five markers whose heights are
// adjusted with a piecewise-parabolic formula as values arrive. The first
// five values are kept exactly.
type P2 struct {
	p     float64
	count int
	q     [5]float64 // marker heights
	n     [5]float64 // marker positions
	np    [5]float64 // desired positions
	dn    [5]float64 // desired position increments
}

// NewP2 returns an estimator for the p-quantile, 0 < p < 1.
func NewP2(p float64) *P2 {
	return &P2{p: p, dn: [5]float64{0, p / 2, p, (1 + p) / 2, 1}}
}

// Add folds x in.
func (e *P2) Add(x float64) {
	if e.count < 5 {
		e.q[e.count] = x
		e.count++
		if e.count == 5 {
			sort.Float64s(e.q[:])
			p := e.p
			e.n = [5]float64{0, 1, 2, 3, 4}
			e.np = [5]float64{0, 2 * p, 4 * p, 2 + 2*p, 4}
		}
		return
	}
	var k int
	switch {
	case x < e.q[0]:
		e.q[0] = x
		k = 0
	case x >= e.q[4]:
		e.q[4] = x
		k = 3
	default:
		for k = 0; k < 3; k++ {
			if x < e.q[k+1] {
				break
			}
		}
	}
	for i := k + 1; i < 5; i++ {
		e.n[i]++
	}
	for i := range e.np {
		e.np[i] += e.dn[i]
	}
	for i := 1; i <= 3; i++ {
		d := e.np[i] - e.n[i]
		if (d >= 1 && e.n[i+1]-e.n[i] > 1) || (d <= -1 && e.n[i-1]-e.n[i] < -1) {
			s := math.Copysign(1, d)
			q := e.parabolic(i, s)
			if e.q[i-1] < q && q < e.q[i+1] {
				e.q[i] = q
			} else {
				e.q[i] = e.linear(i, s)
			}
			e.n[i] += s
		}
	}
	e.count++
}

func (e *P2) parabolic(i int, d float64) float64 {
	return e.q[i] + d/(e.n[i+1]-e.n[i-1])*
		((e.n[i]-e.n[i-1]+d)*(e.q[i+1]-e.q[i])/(e.n[i+1]-e.n[i])+
			(e.n[i+1]-e.n[i]-d)*(e.q[i]-e.q[i-1])/(e.n[i]-e.n[i-1]))
}

func (e *P2) linear(i int, d float64) float64 {
	j := i + int(d)
	return e.q[i] + d*(e.q[j]-e.q[i])/(e.n[j]-e.n[i])
}

// Count is the number of values added.
func (e *P2) Count() int { return e.count }

// Value is the current estimate; exact (linear interpolation) for fewer
// than six values and 0 when empty.
func (e *P2) Value() float64 {
	if e.count == 0 {
		return 0
	}
	if e.count <= 5 {
		v := append([]float64(nil), e.q[:e.count]...)
		sort.Float64s(v)
		return Quantile(v, e.p)
	}
	return e.q[2]
}

// Quantile returns the p-quantile of sorted values by linear interpolation
// between closest ranks; 0 for an empty slice.
func Quantile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	pos := p * float64(len(sorted)-1)
	lo := int(math.Floor(pos))
	hi := int(math.Ceil(pos))
	if lo == hi {
		return sorted[lo]
	}
	return sorted[lo] + (pos-float64(lo))*(sorted[hi]-sorted[lo])
}
