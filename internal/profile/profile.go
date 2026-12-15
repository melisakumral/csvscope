package profile

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/melisakumral/csvscope/internal/csvsource"
	"github.com/melisakumral/csvscope/internal/infer"
	"github.com/melisakumral/csvscope/internal/sketch"
)

// maxRecordFields bounds the fields copied into a problem example.
const maxRecordFields = 64

// maxValueLen bounds a value copied into a problem example.
const maxValueLen = 200

type profiler struct {
	opt   Options
	src   Source
	delim rune
	bom   bool

	names  []string
	cols   []*colAcc
	matrix *sketch.Matrix
	dups   *dedup

	rows, cells, ragged, parseErrs int64
	problems                       []Problem
	kindCount                      map[string]int64
	kindKept                       map[string]int
}

// Run profiles src.
func Run(ctx context.Context, src Source, opt Options) (*Report, error) {
	opt = opt.withDefaults()
	start := time.Now()
	p := &profiler{opt: opt, src: src, kindCount: map[string]int64{}, kindKept: map[string]int{}, dups: newDedup(opt.MaxDupKeys)}
	if err := p.pass(ctx, 1); err != nil {
		return nil, err
	}
	stats := make([]*Stats, len(p.cols))
	for i, c := range p.cols {
		stats[i] = c.decide(&p.opt)
	}
	passes := 1
	if src.Rewind && !opt.OnePass && p.rows > 0 {
		if err := p.pass(ctx, 2); err != nil {
			return nil, err
		}
		passes = 2
	}
	return p.report(stats, passes, start), nil
}

// pass reads the whole source; pass 1 gathers, pass 2 checks values
// against the decided types and fences.
func (p *profiler) pass(ctx context.Context, n int) error {
	rc, err := p.src.Open()
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	delim := p.opt.Delimiter
	if n == 2 {
		delim = p.delim
	}
	r, err := csvsource.Open(rc, csvsource.Options{Delimiter: delim})
	if err != nil {
		return err
	}
	if n == 1 {
		p.delim, p.bom = r.Delimiter, r.BOM
	}
	header := !p.opt.NoHeader
	var row int64
	var hits []int
	first := true
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			var pe *csv.ParseError
			if !errors.As(err, &pe) {
				return err
			}
			if n == 1 {
				p.parseErrs++
				p.add(Problem{Line: pe.StartLine, Kind: KindParse, Detail: pe.Err.Error()})
			}
			continue
		}
		if first {
			first = false
			if n == 1 {
				p.init(rec, header)
			}
			if header {
				continue
			}
		}
		row++
		if n == 1 {
			hits = p.observe(rec, row, r.Line(), hits)
		} else {
			p.check(rec, row, r.Line())
		}
		if row%p.opt.ProgressEvery == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
			if p.opt.Progress != nil {
				p.opt.Progress(n, row, r.BytesRead())
			}
		}
	}
	if p.cols == nil {
		return errors.New("the input is empty")
	}
	if p.opt.Progress != nil {
		p.opt.Progress(n, row, r.BytesRead())
	}
	return ctx.Err()
}

func (p *profiler) init(rec []string, header bool) {
	p.names = make([]string, len(rec))
	for i, v := range rec {
		name := strings.TrimSpace(v)
		if !header || name == "" {
			name = "column_" + strconv.Itoa(i+1)
		}
		p.names[i] = strings.Clone(name)
	}
	p.cols = make([]*colAcc, len(rec))
	for i, name := range p.names {
		p.cols[i] = newColAcc(name, p.opt, p.opt.Seed+uint64(i)*7919)
	}
	p.matrix = sketch.NewMatrix(len(rec), p.opt.MatrixBins)
}

func (p *profiler) observe(rec []string, row int64, line int, hits []int) []int {
	p.rows++
	ncol := len(p.cols)
	p.cells += int64(ncol)
	if len(rec) != ncol {
		p.ragged++
		if p.want(KindRagged) {
			p.add(Problem{Row: row, Line: line, Kind: KindRagged,
				Detail: fmt.Sprintf("%d fields, the header has %d", len(rec), ncol), Record: clip(rec)})
		}
	}
	hits = hits[:0]
	for i, c := range p.cols {
		v := ""
		if i < len(rec) {
			v = rec[i]
		}
		if p.opt.Nulls.IsMissing(v) {
			c.tally.Kinds[infer.Missing]++
			hits = append(hits, i)
			continue
		}
		c.observe(v, &p.opt, p.opt.Seed)
	}
	p.matrix.Add(hits)
	if len(hits) > 0 && p.want(KindMissing) {
		names := make([]string, len(hits))
		for j, i := range hits {
			names[j] = p.names[i]
		}
		p.add(Problem{Row: row, Line: line, Kind: KindMissing, Column: strings.Join(names, ", "),
			Detail: fmt.Sprintf("%d of %d cells empty", len(hits), ncol), Record: clip(rec)})
	} else if len(hits) > 0 {
		p.kindCount[KindMissing]++
	}
	if first, dup := p.dups.check(sketch.HashFields(rec), row); dup {
		if p.want(KindDuplicate) {
			p.add(Problem{Row: row, Line: line, Kind: KindDuplicate,
				Detail: fmt.Sprintf("same as row %d", first), Record: clip(rec)})
		} else {
			p.kindCount[KindDuplicate]++
		}
	}
	return hits
}

// check runs the second-pass checks on one row.
func (p *profiler) check(rec []string, row int64, line int) {
	for i, c := range p.cols {
		if i >= len(rec) || p.opt.Nulls.IsMissing(rec[i]) {
			continue
		}
		v := strings.TrimSpace(rec[i])
		x, numeric, fits := c.read(v)
		if !fits {
			if p.want(KindMalformed) {
				p.add(Problem{Row: row, Line: line, Kind: KindMalformed, Column: c.name, Value: clipValue(v),
					Detail: fmt.Sprintf("expected %s", c.decision.Expect()), Record: clip(rec)})
			}
			continue
		}
		if !numeric || c.hist == nil {
			continue
		}
		c.pass2 = true
		c.hist.Add(x)
		if c.isOutlier(x) {
			c.outliers++
			if p.want(KindOutlier) {
				side := "above the upper"
				if x < c.lo {
					side = "below the lower"
				}
				p.add(Problem{Row: row, Line: line, Kind: KindOutlier, Column: c.name, Value: clipValue(v),
					Detail: fmt.Sprintf("%s fence (%s)", side, p.opt.OutlierMethod), Record: clip(rec)})
			}
		}
	}
}

// want reports whether another example of kind fits under the limit.
func (p *profiler) want(kind string) bool { return p.kindKept[kind] < p.opt.ProblemLimit }

func (p *profiler) add(pr Problem) {
	p.kindCount[pr.Kind]++
	if p.want(pr.Kind) {
		p.kindKept[pr.Kind]++
		p.problems = append(p.problems, pr)
	}
}

func clip(rec []string) []string {
	n := min(len(rec), maxRecordFields)
	out := make([]string, n)
	for i := 0; i < n; i++ {
		out[i] = clipValue(rec[i])
	}
	return out
}

func clipValue(v string) string {
	if len(v) > maxValueLen {
		v = v[:maxValueLen] + "..."
	}
	return strings.Clone(v)
}

func (p *profiler) report(stats []*Stats, passes int, start time.Time) *Report {
	r := &Report{
		File:             p.src.Name,
		Size:             p.src.Size,
		Delimiter:        csvsource.DelimiterName(p.delim),
		BOM:              p.bom,
		Header:           !p.opt.NoHeader,
		Rows:             p.rows,
		Cells:            p.cells,
		DuplicateRows:    p.kindCount[KindDuplicate],
		DuplicatesApprox: p.dups.approx,
		RaggedRows:       p.ragged,
		ParseErrors:      p.parseErrs,
		Passes:           passes,
		OutlierMethod:    p.opt.OutlierMethod,
		Matrix:           Matrix{BinSize: p.matrix.BinSize(), Bins: p.matrix.Bins()},
		ProblemCounts:    map[string]int64{},
		ScannedAt:        time.Now().UTC().Truncate(time.Second),
		DurationMS:       time.Since(start).Milliseconds(),
	}
	if r.Matrix.Bins == nil {
		r.Matrix.Bins = []sketch.MatrixBin{}
	}
	for i, c := range p.cols {
		col := c.column(i, stats[i], &p.opt)
		r.Columns = append(r.Columns, col)
		r.Missing += col.Missing
		r.Malformed += col.Malformed
		r.Outliers += col.Outliers
	}
	for _, k := range ProblemKinds {
		r.ProblemCounts[k] = p.kindCount[k]
	}
	// The cell counts are exact even when examples were capped.
	r.ProblemCounts[KindMalformed] = r.Malformed
	r.ProblemCounts[KindOutlier] = r.Outliers
	r.ProblemCounts[KindRagged] = p.ragged
	r.ProblemCounts[KindParse] = p.parseErrs
	sort.SliceStable(p.problems, func(i, j int) bool { return p.problems[i].Row < p.problems[j].Row })
	r.Problems = p.problems
	if r.Problems == nil {
		r.Problems = []Problem{}
	}
	r.Score = Score(r)
	return r
}
