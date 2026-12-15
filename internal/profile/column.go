package profile

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/melisakumral/csvscope/internal/infer"
	"github.com/melisakumral/csvscope/internal/sketch"
)

// exampleCap is how many example values are kept per kind and column.
const exampleCap = 5

// topCap bounds the values counted for the most-common list.
const topCap = 1000

// numAcc summarises numbers seen in one interpretation of a column.
type numAcc struct {
	w        sketch.Welford
	min, max float64
	q        [3]*sketch.P2 // p25, p50, p75
	sample   *sketch.Reservoir[float64]
}

func newNumAcc(sampleSize int, seed uint64) *numAcc {
	return &numAcc{
		min:    math.Inf(1),
		max:    math.Inf(-1),
		q:      [3]*sketch.P2{sketch.NewP2(0.25), sketch.NewP2(0.5), sketch.NewP2(0.75)},
		sample: sketch.NewReservoir[float64](sampleSize, seed),
	}
}

func (a *numAcc) add(x float64) {
	a.w.Add(x)
	a.min = math.Min(a.min, x)
	a.max = math.Max(a.max, x)
	for _, q := range a.q {
		q.Add(x)
	}
	a.sample.Add(x)
}

// colAcc accumulates one column during the first pass.
type colAcc struct {
	name     string
	tally    infer.Tally
	examples [infer.NumKinds][]string

	num   *numAcc
	dates []*numAcc // per layout, created on first use

	exact     map[uint64]struct{}
	exactOver bool
	hll       *sketch.HLL

	top     map[string]int64
	topFull bool

	minLen, maxLen int

	// filled in after the first pass
	decision infer.Decision
	lo, hi   float64 // outlier fences
	hist     *sketch.Histogram
	outliers int64
	pass2    bool
}

func newColAcc(name string, opt Options, seed uint64) *colAcc {
	return &colAcc{
		name:   name,
		num:    newNumAcc(opt.SampleSize, seed),
		dates:  make([]*numAcc, len(infer.Layouts)),
		exact:  map[uint64]struct{}{},
		hll:    sketch.NewHLL(),
		top:    map[string]int64{},
		minLen: math.MaxInt,
	}
}

// observe records one non-missing value.
func (c *colAcc) observe(v string, opt *Options, seed uint64) {
	t := strings.TrimSpace(v)
	k, mask := infer.Classify(t)
	c.tally.Add(k, mask)
	if len(c.examples[k]) < exampleCap {
		c.examples[k] = append(c.examples[k], strings.Clone(t))
	}
	switch k {
	case infer.Int, infer.Float:
		if x, err := strconv.ParseFloat(t, 64); err == nil {
			c.num.add(x)
		}
	case infer.Date:
		infer.Each(mask, func(i int) {
			d, ok := infer.ParseDate(t, i)
			if !ok {
				return
			}
			if c.dates[i] == nil {
				c.dates[i] = newNumAcc(opt.SampleSize, seed+uint64(i)+1) // #nosec G115 -- i is a small layout index
			}
			c.dates[i].add(infer.DayNumber(d))
		})
	}
	h := sketch.Hash(t)
	c.hll.Add(h)
	if !c.exactOver {
		if len(c.exact) >= opt.MaxExact {
			c.exactOver, c.exact = true, nil
		} else {
			c.exact[h] = struct{}{}
		}
	}
	if n, ok := c.top[t]; ok {
		c.top[t] = n + 1
	} else if len(c.top) < topCap {
		c.top[strings.Clone(t)] = 1
	} else {
		c.topFull = true
	}
	n := utf8.RuneCountInString(t)
	c.minLen = min(c.minLen, n)
	c.maxLen = max(c.maxLen, n)
}

// numbers returns the accumulator matching the decided type, or nil.
func (c *colAcc) numbers() *numAcc {
	switch c.decision.Kind {
	case infer.Int, infer.Float:
		return c.num
	case infer.Date:
		if c.decision.Layout >= 0 {
			return c.dates[c.decision.Layout]
		}
	}
	return nil
}

// decide fixes the column type, statistics and outlier fences after the
// first pass.
func (c *colAcc) decide(opt *Options) *Stats {
	c.decision = c.tally.Decide()
	a := c.numbers()
	if a == nil || a.w.Count() == 0 {
		return nil
	}
	s := &Stats{
		Min: a.min, Max: a.max, Mean: a.w.Mean(), StdDev: a.w.StdDev(),
		P25: a.q[0].Value(), P50: a.q[1].Value(), P75: a.q[2].Value(),
	}
	if opt.OutlierMethod == OutlierZScore {
		s.LowerFence = s.Mean - opt.ZThreshold*s.StdDev
		s.UpperFence = s.Mean + opt.ZThreshold*s.StdDev
	} else {
		iqr := s.P75 - s.P25
		s.LowerFence = s.P25 - opt.IQRFactor*iqr
		s.UpperFence = s.P75 + opt.IQRFactor*iqr
	}
	c.lo, c.hi = s.LowerFence, s.UpperFence
	c.hist = sketch.NewHistogram(s.Min, s.Max, opt.HistBins)
	return s
}

// isOutlier applies the fences. A column whose values barely vary (zero
// spread) has no outliers by this definition.
func (c *colAcc) isOutlier(x float64) bool {
	if c.hi <= c.lo {
		return false
	}
	return x < c.lo || x > c.hi
}

// read checks v against the decided type and, for numeric and date
// columns, returns its value. Dates are parsed once for both.
func (c *colAcc) read(v string) (x float64, numeric, fits bool) {
	switch c.decision.Kind {
	case infer.Date:
		d, ok := infer.ParseDate(v, c.decision.Layout)
		if !ok {
			return 0, false, false
		}
		return infer.DayNumber(d), true, true
	case infer.Int, infer.Float:
		if !c.decision.Matches(v) {
			return 0, false, false
		}
		x, ok := infer.Number(v)
		return x, ok, true
	}
	return 0, false, c.decision.Matches(v)
}

// column builds the report entry.
func (c *colAcc) column(idx int, stats *Stats, opt *Options) Column {
	d := c.decision
	col := Column{
		Index:   idx,
		Name:    c.name,
		Type:    d.Kind.String(),
		Filled:  c.tally.NonMissing(),
		Missing: c.tally.Kinds[infer.Missing],
		Kinds:   map[string]int64{},
		Stats:   stats,
	}
	if d.Kind == infer.Date && d.Layout >= 0 {
		col.Layout = infer.HumanLayout(infer.Layouts[d.Layout])
	}
	if d.Kind != infer.String {
		col.Malformed = col.Filled - d.Valid
	}
	for k := infer.Bool; k < infer.NumKinds; k++ {
		if n := c.tally.Kinds[k]; n > 0 {
			col.Kinds[k.String()] = n
		}
	}
	if c.exactOver {
		col.Distinct, col.DistinctApprox = c.hll.Estimate(), true
	} else {
		col.Distinct = int64(len(c.exact))
	}
	col.Unique = !c.exactOver && col.Filled > 0 && col.Distinct == col.Filled
	if col.Filled > 0 {
		col.MinLen, col.MaxLen = c.minLen, c.maxLen
	}
	col.Top, col.TopApprox = c.topValues(opt.TopK), c.topFull
	col.Examples = c.malformedExamples()

	a := c.numbers()
	switch {
	case a != nil && a.w.Count() > 0:
		col.Hist = Hist{Kind: "numeric", Lo: c.hist.Lo, Hi: c.hist.Hi}
		if c.pass2 {
			col.Hist.Counts = c.hist.Counts
			col.Outliers = c.outliers
		} else {
			// Estimate from the sample, scaled to the number of values.
			sample := a.sample.Items()
			out := 0
			for _, x := range sample {
				c.hist.Add(x)
				if c.isOutlier(x) {
					out++
				}
			}
			f := float64(a.w.Count()) / float64(max(1, len(sample)))
			c.hist.Scale(f)
			col.Hist.Counts, col.Hist.Estimated = c.hist.Counts, len(sample) < int(a.w.Count())
			col.Outliers = int64(math.Round(float64(out) * f))
			col.OutliersEstimated = col.Hist.Estimated
		}
	default:
		col.Hist = Hist{Kind: "categorical"}
		for _, vc := range col.Top {
			col.Hist.Labels = append(col.Hist.Labels, vc.Value)
			col.Hist.Counts = append(col.Hist.Counts, vc.Count)
		}
	}
	return col
}

func (c *colAcc) topValues(k int) []ValueCount {
	out := make([]ValueCount, 0, len(c.top))
	for v, n := range c.top {
		out = append(out, ValueCount{Value: v, Count: n})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Value < out[j].Value
	})
	// A list of values that each occur once says nothing about the column.
	if len(out) > 0 && out[0].Count == 1 && len(out) > k {
		return out[:min(len(out), 3)]
	}
	return out[:min(len(out), k)]
}

// malformedExamples picks kept examples that do not fit the column type.
func (c *colAcc) malformedExamples() []string {
	if c.decision.Kind == infer.String {
		return nil
	}
	var out []string
	for k := infer.Bool; k < infer.NumKinds && len(out) < exampleCap; k++ {
		for _, v := range c.examples[k] {
			if len(out) < exampleCap && !c.decision.Matches(v) {
				out = append(out, v)
			}
		}
	}
	return out
}
