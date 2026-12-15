package infer

import (
	"math"
	"math/bits"
	"strings"
	"time"
)

// Layouts are the date and timestamp layouts recognised, in Go reference
// time notation. Day-first and month-first forms are both listed; the
// column tally decides between them by which one parses more values.
var Layouts = []string{
	"2006-01-02",
	"2006/01/02",
	"02/01/2006",
	"01/02/2006",
	"02.01.2006",
	"02-01-2006",
	"2006-01-02 15:04:05",
	"2006-01-02 15:04",
	time.RFC3339,
	"2006-01-02T15:04:05",
	"02 Jan 2006",
	"Jan 2, 2006",
	"2 January 2006",
}

// layoutDigit marks the layouts that start with a digit, so a value is
// only tried against layouts that can match its first character.
var layoutDigit = func() []bool {
	out := make([]bool, len(Layouts))
	for i, l := range Layouts {
		out[i] = l[0] >= '0' && l[0] <= '9'
	}
	return out
}()

// layoutFixed marks numeric layouts whose leading characters sit at fixed
// positions, so a cheap shape check can rule them out before time.Parse
// (which allocates an error on every failure).
var layoutFixed = func() []bool {
	out := make([]bool, len(Layouts))
	for i, l := range Layouts {
		named := strings.IndexFunc(l, func(r rune) bool {
			return (r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') && r != 'T' && r != 'Z'
		}) >= 0
		out[i] = !named && (strings.HasPrefix(l, "2006") || strings.HasPrefix(l, "02") || strings.HasPrefix(l, "01"))
	}
	return out
}()

// shapeFits compares the first characters of v with a fixed layout: digits
// where the layout has digits, the same separator where it has one.
func shapeFits(layout, v string) bool {
	n := min(len(layout), len(v), 19)
	for i := 0; i < n; i++ {
		lc, vc := layout[i], v[i]
		switch {
		case lc >= '0' && lc <= '9':
			if vc < '0' || vc > '9' {
				return false
			}
		case lc == 'Z':
			return true
		default:
			if vc != lc {
				return false
			}
		}
	}
	return true
}

// lengthFits: fixed layouts need the exact length, RFC 3339 at least the
// length of its shortest form (with a Z zone).
func lengthFits(layout, v string) bool {
	if layout == time.RFC3339 {
		return len(v) >= 20
	}
	return len(v) == len(layout)
}

// DateMask returns the set of layouts v parses with; 0 when none.
func DateMask(v string) uint32 {
	if len(v) < 8 || len(v) > 35 {
		return 0
	}
	digit := v[0] >= '0' && v[0] <= '9'
	var m uint32
	for i, l := range Layouts {
		if layoutDigit[i] != digit {
			continue
		}
		if layoutFixed[i] && (!shapeFits(l, v) || !lengthFits(l, v)) {
			continue
		}
		if !layoutFixed[i] && strings.IndexByte(v, ' ') < 0 {
			continue // the month-name layouts all contain a space
		}
		if _, err := time.Parse(l, v); err == nil {
			m |= 1 << i
		}
	}
	return m
}

// ParseDate parses v with Layouts[i].
func ParseDate(v string, i int) (time.Time, bool) {
	if i < 0 || i >= len(Layouts) {
		return time.Time{}, false
	}
	t, err := time.Parse(Layouts[i], strings.TrimSpace(v))
	return t, err == nil
}

// Each calls fn with the index of every layout set in mask.
func Each(mask uint32, fn func(i int)) {
	for mask != 0 {
		i := bits.TrailingZeros32(mask)
		fn(i)
		mask &= mask - 1
	}
}

// DayNumber converts t to fractional days since 1970-01-01 UTC, the scale
// used for date statistics.
func DayNumber(t time.Time) float64 { return float64(t.Unix()) / 86400 }

// FromDayNumber is the inverse of DayNumber, rounded to the second.
func FromDayNumber(d float64) time.Time {
	return time.Unix(int64(math.Round(d*86400)), 0).UTC()
}

var toHuman = strings.NewReplacer(
	"January", "Month", "Jan", "Mon", "2006", "YYYY", "Z07:00", "TZ",
	"15", "hh", "01", "MM", "02", "DD", "04", "mm", "05", "ss", "2", "D",
)

// HumanLayout writes a Go layout with YYYY-MM-DD style tokens.
func HumanLayout(layout string) string { return toHuman.Replace(layout) }

var toGo = strings.NewReplacer(
	"YYYY", "2006", "MM", "01", "DD", "02", "HH", "15", "hh", "15", "mm", "04", "ss", "05",
)

// GoLayout converts a YYYY-MM-DD style pattern to a Go layout. A pattern
// without any of those tokens is taken to be a Go layout already.
func GoLayout(pattern string) string {
	for _, tok := range []string{"YYYY", "MM", "DD", "HH", "hh", "mm", "ss"} {
		if strings.Contains(pattern, tok) {
			return toGo.Replace(pattern)
		}
	}
	return pattern
}
