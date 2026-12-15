// Package infer classifies single CSV values and decides the type of a
// column from the tally of its values.
package infer

import "strings"

// DefaultNulls are the tokens read as a missing value, compared without
// case, in addition to empty and blank cells.
var DefaultNulls = []string{"na", "n/a", "#n/a", "null", "none", "nil", "nan", "-", "?"}

// Nulls is a set of missing-value tokens.
type Nulls struct {
	set    map[string]struct{}
	maxLen int
}

// NewNulls builds a set from tokens; case and surrounding space are ignored.
func NewNulls(tokens []string) Nulls {
	n := Nulls{set: map[string]struct{}{}}
	for _, t := range tokens {
		t = strings.ToLower(strings.TrimSpace(t))
		if t == "" {
			continue
		}
		n.set[t] = struct{}{}
		if len(t) > n.maxLen {
			n.maxLen = len(t)
		}
	}
	return n
}

// IsMissing reports whether v is blank or one of the null tokens.
func (n Nulls) IsMissing(v string) bool {
	t := strings.TrimSpace(v)
	if t == "" {
		return true
	}
	if len(t) > n.maxLen {
		return false
	}
	_, ok := n.set[strings.ToLower(t)]
	return ok
}

// ParseNullList splits a comma-separated -null flag value. "default"
// expands to DefaultNulls; "blank-only" adds nothing, so a list of just
// that treats only empty cells as missing.
func ParseNullList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		switch p := strings.TrimSpace(part); strings.ToLower(p) {
		case "":
		case "default":
			out = append(out, DefaultNulls...)
		case "blank-only":
		default:
			out = append(out, p)
		}
	}
	return out
}
