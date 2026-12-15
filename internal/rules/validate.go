package rules

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/melisakumral/csvscope/internal/csvsource"
	"github.com/melisakumral/csvscope/internal/infer"
	"github.com/melisakumral/csvscope/internal/sketch"
)

// Options configure Validate.
type Options struct {
	Delimiter   rune
	NoHeader    bool
	Nulls       *infer.Nulls // nil means infer.DefaultNulls
	MaxExamples int          // violations kept per rule, default 20
	MaxKeys     int          // values remembered per unique rule, default 2,000,000
	Bins        int          // row bins for the violation strip, default 48
	// Progress, when set, is called every 50,000 rows and at the end.
	Progress func(rows, bytes int64)
}

// Result is the outcome of a validation run.
type Result struct {
	Rows       int64        `json:"rows"`
	Rules      []RuleResult `json:"rules"`
	Violations int64        `json:"violations"`
	// Failed is set when a rule with severity error has a violation.
	Failed     bool  `json:"failed"`
	BinSize    int64 `json:"bin_size"`
	DurationMS int64 `json:"duration_ms"`
}

// RuleResult is the outcome of one rule.
type RuleResult struct {
	Label       string      `json:"label"`
	Column      string      `json:"column"`
	Type        string      `json:"type"`
	Severity    string      `json:"severity"`
	Description string      `json:"description"`
	Checked     int64       `json:"checked"`
	Violations  int64       `json:"violations"`
	Approximate bool        `json:"approximate,omitempty"`
	Examples    []Violation `json:"examples"`
	// Strip holds violations per row bin, for a sparkline.
	Strip []int64 `json:"strip"`
}

// Passed reports whether the rule had no violation.
func (r RuleResult) Passed() bool { return r.Violations == 0 }

// Violation is one failing value.
type Violation struct {
	Row    int64  `json:"row"`
	Line   int    `json:"line"`
	Value  string `json:"value"`
	Detail string `json:"detail"`
}

type checker struct {
	rule  *Rule
	col   int
	res   RuleResult
	seen  map[uint64]int64 // unique
	limit int
}

// Validate streams r and checks every rule. It reads the input once.
func Validate(ctx context.Context, r io.Reader, set *Set, opt Options) (*Result, error) {
	start := time.Now()
	if opt.Nulls == nil {
		n := infer.NewNulls(infer.DefaultNulls)
		opt.Nulls = &n
	}
	if opt.MaxExamples <= 0 {
		opt.MaxExamples = 20
	}
	if opt.MaxKeys <= 0 {
		opt.MaxKeys = 2_000_000
	}
	if opt.Bins <= 0 {
		opt.Bins = 48
	}
	cr, err := csvsource.Open(r, csvsource.Options{Delimiter: opt.Delimiter})
	if err != nil {
		return nil, err
	}
	var (
		checks []*checker
		matrix *sketch.Matrix
		row    int64
		hits   []int
		first  = true
	)
	for {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			var pe *csv.ParseError
			if errors.As(err, &pe) {
				continue
			}
			return nil, err
		}
		if first {
			first = false
			checks, err = bind(set, rec, !opt.NoHeader, opt)
			if err != nil {
				return nil, err
			}
			matrix = sketch.NewMatrix(len(checks), opt.Bins)
			if !opt.NoHeader {
				continue
			}
		}
		row++
		hits = hits[:0]
		for i, c := range checks {
			v := ""
			if c.col < len(rec) {
				v = rec[c.col]
			}
			if c.check(v, row, cr.Line(), opt) {
				hits = append(hits, i)
			}
		}
		matrix.Add(hits)
		if row%50_000 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if opt.Progress != nil {
				opt.Progress(row, cr.BytesRead())
			}
		}
	}
	if first {
		return nil, errors.New("the input is empty")
	}
	if opt.Progress != nil {
		opt.Progress(row, cr.BytesRead())
	}
	res := &Result{Rows: row, BinSize: matrix.BinSize(), DurationMS: time.Since(start).Milliseconds()}
	bins := matrix.Bins()
	for i, c := range checks {
		c.res.Strip = make([]int64, len(bins))
		for b := range bins {
			c.res.Strip[b] = bins[b].Hits[i]
		}
		if c.res.Examples == nil {
			c.res.Examples = []Violation{}
		}
		res.Violations += c.res.Violations
		if c.res.Violations > 0 && c.rule.Severity == SeverityError {
			res.Failed = true
		}
		res.Rules = append(res.Rules, c.res)
	}
	return res, ctx.Err()
}

// bind resolves rule columns against the header (or column_N names).
func bind(set *Set, header []string, named bool, opt Options) ([]*checker, error) {
	index := map[string]int{}
	for i, h := range header {
		name := strings.TrimSpace(h)
		if !named || name == "" {
			name = "column_" + strconv.Itoa(i+1)
		}
		if _, dup := index[name]; !dup {
			index[name] = i
		}
	}
	out := make([]*checker, 0, len(set.Rules))
	for i := range set.Rules {
		r := &set.Rules[i]
		col, ok := index[strings.TrimSpace(r.Column)]
		if !ok {
			return nil, fmt.Errorf("rule %d (%s): no column %q in the header", i+1, r.Label(), r.Column)
		}
		c := &checker{rule: r, col: col, limit: opt.MaxExamples, res: RuleResult{
			Label: r.Label(), Column: r.Column, Type: r.Type, Severity: r.Severity, Description: r.Describe(),
		}}
		if r.Type == Unique {
			c.seen = map[uint64]int64{}
		}
		out = append(out, c)
	}
	return out, nil
}

// check applies the rule to one value and reports a violation.
func (c *checker) check(v string, row int64, line int, opt Options) bool {
	r := c.rule
	missing := opt.Nulls.IsMissing(v)
	t := strings.TrimSpace(v)
	if r.Type == NotNull {
		c.res.Checked++
		if missing {
			c.fail(row, line, v, "empty value")
			return true
		}
		return false
	}
	if missing {
		return false // emptiness is the not_null rule's business
	}
	c.res.Checked++
	var detail string
	switch r.Type {
	case Unique:
		h := sketch.Hash(t)
		if first, ok := c.seen[h]; ok {
			detail = fmt.Sprintf("repeats row %d", first)
		} else if len(c.seen) < opt.MaxKeys {
			c.seen[h] = row
		} else {
			c.res.Approximate = true
		}
	case Regex:
		if !r.re.MatchString(t) {
			detail = "does not match the pattern"
		}
	case Range:
		x, ok := infer.Number(t)
		switch {
		case !ok:
			detail = "not a number"
		case r.Min != nil && x < *r.Min:
			detail = fmt.Sprintf("below %g", *r.Min)
		case r.Max != nil && x > *r.Max:
			detail = fmt.Sprintf("above %g", *r.Max)
		}
	case Enum:
		if _, ok := r.enum[r.fold(t)]; !ok {
			detail = "not an allowed value"
		}
	case DateFormat:
		if _, err := time.Parse(r.layout, t); err != nil {
			detail = "not a date like " + infer.HumanLayout(r.layout)
		}
	}
	if detail == "" {
		return false
	}
	c.fail(row, line, v, detail)
	return true
}

func (c *checker) fail(row int64, line int, v, detail string) {
	c.res.Violations++
	if len(c.res.Examples) < c.limit {
		if len(v) > 200 {
			v = v[:200] + "..."
		}
		c.res.Examples = append(c.res.Examples, Violation{Row: row, Line: line, Value: strings.Clone(v), Detail: detail})
	}
}
