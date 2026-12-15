package report

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/melisakumral/csvscope/internal/rules"
)

// WriteValidation writes a validation result.
func WriteValidation(w io.Writer, res *rules.Result, f Format) error {
	switch f {
	case JSON:
		return writeJSON(w, res)
	case Markdown:
		return validationMarkdown(w, res)
	}
	return validationTable(w, res)
}

func status(r rules.RuleResult) string {
	switch {
	case r.Passed():
		return "pass"
	case r.Severity == rules.SeverityWarn:
		return "warn"
	}
	return "FAIL"
}

func verdict(res *rules.Result) string {
	failed, warned := 0, 0
	for _, r := range res.Rules {
		switch status(r) {
		case "FAIL":
			failed++
		case "warn":
			warned++
		}
	}
	return fmt.Sprintf("%d rules, %d failed, %d warnings, %s rows checked", len(res.Rules), failed, warned, Count(res.Rows))
}

func validationTable(w io.Writer, res *rules.Result) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "STATUS\tRULE\tREQUIRES\tCHECKED\tVIOLATIONS")
	for _, r := range res.Rules {
		v := Count(r.Violations)
		if r.Approximate {
			v = "at least " + v
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", status(r), cell(r.Label, 30), cell(r.Description, 40), Count(r.Checked), v)
	}
	_, _ = fmt.Fprintln(tw)
	for _, r := range res.Rules {
		if r.Passed() {
			continue
		}
		for i, e := range r.Examples {
			if i == 5 {
				_, _ = fmt.Fprintf(tw, "%s\t... %s more\n", cell(r.Label, 30), Count(r.Violations-5))
				break
			}
			_, _ = fmt.Fprintf(tw, "%s\trow %d\t%q\t%s\n", cell(r.Label, 30), e.Row, cell(e.Value, 30), e.Detail)
		}
	}
	_, _ = fmt.Fprintln(tw, verdict(res))
	return tw.Flush()
}

func validationMarkdown(w io.Writer, res *rules.Result) error {
	var b strings.Builder
	b.WriteString("# Validation\n\n")
	b.WriteString(verdict(res) + "\n\n")
	b.WriteString("| Status | Rule | Requires | Checked | Violations |\n|---|---|---|--:|--:|\n")
	for _, r := range res.Rules {
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n", status(r), mdEscape(r.Label), mdEscape(r.Description), Count(r.Checked), Count(r.Violations))
	}
	for _, r := range res.Rules {
		if r.Passed() {
			continue
		}
		fmt.Fprintf(&b, "\n## %s\n\n| Row | Value | Detail |\n|--:|---|---|\n", mdEscape(r.Label))
		for _, e := range r.Examples {
			fmt.Fprintf(&b, "| %d | `%s` | %s |\n", e.Row, strings.ReplaceAll(mdEscape(e.Value), "`", "'"), mdEscape(e.Detail))
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}
