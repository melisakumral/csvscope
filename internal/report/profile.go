package report

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/melisakumral/csvscope/internal/profile"
)

// WriteProfile writes a profile report.
func WriteProfile(w io.Writer, r *profile.Report, f Format) error {
	switch f {
	case JSON:
		return writeJSON(w, r)
	case Markdown:
		return profileMarkdown(w, r)
	}
	return profileTable(w, r)
}

func summary(r *profile.Report) [][2]string {
	dup := Count(r.DuplicateRows)
	if r.DuplicatesApprox {
		dup = "at least " + dup
	}
	out := Count(r.Outliers)
	if r.Passes < 2 {
		out = "about " + out
	}
	return [][2]string{
		{"file", r.File},
		{"rows", Count(r.Rows)},
		{"columns", Count(int64(len(r.Columns)))},
		{"delimiter", r.Delimiter + map[bool]string{true: ", UTF-8 BOM", false: ""}[r.BOM]},
		{"quality score", fmt.Sprintf("%.1f / 100", r.Score)},
		{"missing cells", Count(r.Missing) + " (" + Percent(r.Missing, r.Cells) + ")"},
		{"malformed cells", Count(r.Malformed)},
		{"outliers (" + r.OutlierMethod + ")", out},
		{"duplicate rows", dup},
		{"ragged rows", Count(r.RaggedRows)},
		{"parse errors", Count(r.ParseErrors)},
	}
}

func statCells(c profile.Column) (lo, mid, hi string) {
	if c.Stats == nil {
		return "-", "-", "-"
	}
	return Value(c.Stats.Min, c.Type), Value(c.Stats.P50, c.Type), Value(c.Stats.Max, c.Type)
}

func typeLabel(c profile.Column) string {
	if c.Layout != "" {
		return c.Type + " " + c.Layout
	}
	return c.Type
}

func distinct(c profile.Column) string {
	d := Count(c.Distinct)
	if c.DistinctApprox {
		d = "~" + d
	}
	if c.Unique {
		d += " unique"
	}
	return d
}

func profileTable(w io.Writer, r *profile.Report) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, kv := range summary(r) {
		_, _ = fmt.Fprintf(tw, "%s\t%s\n", kv[0], kv[1])
	}
	_, _ = fmt.Fprintln(tw)
	_, _ = fmt.Fprintln(tw, "COLUMN\tTYPE\tFILLED\tMISSING\tMALFORMED\tOUTLIERS\tDISTINCT\tMIN\tMEDIAN\tMAX")
	for _, c := range r.Columns {
		lo, mid, hi := statCells(c)
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			cell(c.Name, 28), typeLabel(c), Count(c.Filled), Percent(c.Missing, c.Filled+c.Missing),
			Count(c.Malformed), Count(c.Outliers), distinct(c), cell(lo, 18), cell(mid, 18), cell(hi, 18))
	}
	if len(r.Problems) > 0 {
		_, _ = fmt.Fprintln(tw)
		_, _ = fmt.Fprintln(tw, "ROW\tLINE\tKIND\tCOLUMN\tVALUE\tDETAIL")
		shown := 0
		for _, p := range r.Problems {
			if p.Kind == profile.KindMissing {
				continue // the matrix tells that story better than a list
			}
			if shown == 25 {
				break
			}
			shown++
			_, _ = fmt.Fprintf(tw, "%d\t%d\t%s\t%s\t%s\t%s\n", p.Row, p.Line, p.Kind, cell(p.Column, 20), cell(p.Value, 24), p.Detail)
		}
	}
	return tw.Flush()
}

func profileMarkdown(w io.Writer, r *profile.Report) error {
	var b strings.Builder
	fmt.Fprintf(&b, "# Data quality: %s\n\n", mdEscape(r.File))
	b.WriteString("| Measure | Value |\n|---|---|\n")
	for _, kv := range summary(r)[1:] {
		fmt.Fprintf(&b, "| %s | %s |\n", kv[0], mdEscape(kv[1]))
	}
	b.WriteString("\n## Columns\n\n")
	b.WriteString("| Column | Type | Filled | Missing | Malformed | Outliers | Distinct | Min | Median | Max |\n")
	b.WriteString("|---|---|--:|--:|--:|--:|--:|---|---|---|\n")
	for _, c := range r.Columns {
		lo, mid, hi := statCells(c)
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %s | %s | %s | %s |\n",
			mdEscape(c.Name), typeLabel(c), Count(c.Filled), Percent(c.Missing, c.Filled+c.Missing),
			Count(c.Malformed), Count(c.Outliers), distinct(c), mdEscape(lo), mdEscape(mid), mdEscape(hi))
	}
	var rows []profile.Problem
	for _, p := range r.Problems {
		if p.Kind != profile.KindMissing {
			rows = append(rows, p)
		}
	}
	if len(rows) > 0 {
		b.WriteString("\n## Problem rows\n\n| Row | Kind | Column | Value | Detail |\n|--:|---|---|---|---|\n")
		for _, p := range rows {
			fmt.Fprintf(&b, "| %d | %s | %s | `%s` | %s |\n", p.Row, p.Kind, mdEscape(p.Column),
				strings.ReplaceAll(mdEscape(p.Value), "`", "'"), mdEscape(p.Detail))
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}
