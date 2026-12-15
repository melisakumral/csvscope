package infer

import (
	"math/bits"
	"strings"
)

// MinShare is the fraction of non-missing values a type must cover to be
// chosen; below it the column is a string column.
const MinShare = 0.5

// Tally counts the kinds seen in one column.
type Tally struct {
	Kinds   [NumKinds]int64
	Layouts [32]int64
}

// Add counts one classified value.
func (t *Tally) Add(k Kind, mask uint32) {
	t.Kinds[k]++
	for mask != 0 {
		t.Layouts[bits.TrailingZeros32(mask)]++
		mask &= mask - 1
	}
}

// NonMissing is the number of values that are not missing.
func (t *Tally) NonMissing() int64 {
	var n int64
	for k := Bool; k < NumKinds; k++ {
		n += t.Kinds[k]
	}
	return n
}

// Decision is the decided type of a column.
type Decision struct {
	Kind Kind
	// Layout indexes Layouts for date columns and is -1 otherwise.
	Layout int
	// Valid counts the non-missing values that fit the type.
	Valid int64
}

// Decide picks the most specific type that covers at least MinShare of the
// non-missing values. Ints count towards float; for dates the most common
// layout wins and values in other layouts do not fit. A column without any
// value is a string column.
func (t *Tally) Decide() Decision {
	n := t.NonMissing()
	str := Decision{Kind: String, Layout: -1, Valid: n}
	if n == 0 {
		return str
	}
	layout, layoutN := -1, int64(0)
	for i, c := range t.Layouts {
		if c > layoutN {
			layout, layoutN = i, c
		}
	}
	cands := []struct {
		kind  Kind
		cover int64 // decides the type
		valid int64 // values that fit it
	}{
		{Bool, t.Kinds[Bool], t.Kinds[Bool]},
		{Int, t.Kinds[Int], t.Kinds[Int]},
		{Float, t.Kinds[Int] + t.Kinds[Float], t.Kinds[Int] + t.Kinds[Float]},
		{Date, t.Kinds[Date], layoutN},
		{Email, t.Kinds[Email], t.Kinds[Email]},
	}
	best, top := str, int64(0)
	for _, c := range cands {
		if c.cover > top {
			top = c.cover
			best = Decision{Kind: c.kind, Layout: -1, Valid: c.valid}
		}
	}
	if float64(top)/float64(n) < MinShare {
		return str
	}
	if best.Kind == Date {
		best.Layout = layout
	}
	return best
}

// Matches reports whether a non-missing value fits the decided type.
func (d Decision) Matches(v string) bool {
	t := strings.TrimSpace(v)
	switch d.Kind {
	case String:
		return true
	case Date:
		_, ok := ParseDate(t, d.Layout)
		return ok
	case Float:
		return isInt(t) || isFloat(t)
	case Int:
		return isInt(t)
	case Bool:
		return isBool(t)
	case Email:
		return IsEmail(t)
	}
	return false
}

// Expect describes the decided type for messages, e.g. "a date like
// YYYY-MM-DD".
func (d Decision) Expect() string {
	switch d.Kind {
	case Date:
		if d.Layout >= 0 {
			return "a date like " + HumanLayout(Layouts[d.Layout])
		}
		return "a date"
	case Int:
		return "a whole number"
	case Float:
		return "a number"
	case Bool:
		return "true/false or yes/no"
	case Email:
		return "an email address"
	}
	return "text"
}
