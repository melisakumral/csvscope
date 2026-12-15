package main

import (
	"context"
	"errors"
	"io"
	"os"

	"github.com/melisakumral/csvscope/internal/report"
	"github.com/melisakumral/csvscope/internal/rules"
)

func init() {
	register(command{
		name:    "validate",
		usage:   "validate -rules rules.json [flags] file.csv",
		summary: "check rules; exit 1 when an error-severity rule fails",
		run:     runValidate,
	})
}

func runValidate(args []string, stdout, stderr io.Writer) error {
	var in input
	fs := newFlagSet("validate", stderr)
	in.bind(fs, "table, json or markdown")
	rulesFile := fs.String("rules", "", "JSON rules file (required)")
	examples := fs.Int("examples", 20, "violations kept per rule")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if err := in.resolve(pos); err != nil {
		return err
	}
	if *rulesFile == "" {
		return errors.New("-rules <file> is required")
	}
	format, err := in.outFormat()
	if err != nil {
		return err
	}
	d, err := in.delim()
	if err != nil {
		return err
	}
	set, err := rules.Load(*rulesFile)
	if err != nil {
		return err
	}
	var r io.Reader
	if in.file == "-" {
		r = in.stdin
		if r == nil {
			r = os.Stdin
		}
	} else {
		f, err := os.Open(in.file)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		r = f
	}
	res, err := rules.Validate(context.Background(), r, set, rules.Options{
		Delimiter: d, NoHeader: in.noHeader, Nulls: in.nullSet(), MaxExamples: *examples,
	})
	if err != nil {
		return err
	}
	if err := report.WriteValidation(stdout, res, format); err != nil {
		return err
	}
	if res.Failed {
		return exitError{code: exitViolated}
	}
	return nil
}
