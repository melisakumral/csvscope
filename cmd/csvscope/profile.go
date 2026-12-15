package main

import (
	"context"
	"flag"
	"io"
	"strings"

	"github.com/melisakumral/csvscope/internal/profile"
	"github.com/melisakumral/csvscope/internal/report"
)

func init() {
	register(command{
		name:    "profile",
		usage:   "profile [flags] file.csv",
		summary: "types, missing, malformed and outlying values, duplicates",
		run:     runProfile,
	})
}

// profileFlags are the profiling options shared by profile and serve.
type profileFlags struct {
	outliers   string
	iqr        float64
	z          float64
	onePass    bool
	maxDupKeys int
	problems   int
	seed       uint64
}

func (p *profileFlags) bind(fs *flag.FlagSet) {
	fs.StringVar(&p.outliers, "outliers", "iqr", "outlier method: iqr (Tukey fences) or zscore")
	fs.Float64Var(&p.iqr, "iqr-k", 1.5, "fence distance in interquartile ranges for -outliers iqr")
	fs.Float64Var(&p.z, "z", 3, "absolute z-score above which a value is an outlier for -outliers zscore")
	fs.BoolVar(&p.onePass, "one-pass", false, "read the input once; outliers are then estimated from samples")
	fs.IntVar(&p.maxDupKeys, "max-dup-keys", 2_000_000, "row hashes kept for duplicate detection before it turns approximate")
	fs.IntVar(&p.problems, "problems", 50, "example rows kept per problem kind")
	fs.Uint64Var(&p.seed, "seed", 1, "seed for the value samples")
}

func (p *profileFlags) options(in *input) (profile.Options, error) {
	d, err := in.delim()
	if err != nil {
		return profile.Options{}, err
	}
	if err := profile.CheckOutlierMethod(p.outliers); err != nil {
		return profile.Options{}, err
	}
	return profile.Options{
		Delimiter:     d,
		NoHeader:      in.noHeader,
		Nulls:         in.nullSet(),
		OutlierMethod: strings.ToLower(p.outliers),
		IQRFactor:     p.iqr,
		ZThreshold:    p.z,
		OnePass:       p.onePass,
		MaxDupKeys:    p.maxDupKeys,
		ProblemLimit:  p.problems,
		Seed:          p.seed,
	}, nil
}

func runProfile(args []string, stdout, stderr io.Writer) error {
	var in input
	var pf profileFlags
	fs := newFlagSet("profile", stderr)
	in.bind(fs, "table, json or markdown")
	pf.bind(fs)
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if err := in.resolve(pos); err != nil {
		return err
	}
	format, err := in.outFormat()
	if err != nil {
		return err
	}
	opt, err := pf.options(&in)
	if err != nil {
		return err
	}
	src, err := in.source()
	if err != nil {
		return err
	}
	rep, err := profile.Run(context.Background(), src, opt)
	if err != nil {
		return err
	}
	return report.WriteProfile(stdout, rep, format)
}
