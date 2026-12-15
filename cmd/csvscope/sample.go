package main

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/melisakumral/csvscope/internal/csvsource"
	"github.com/melisakumral/csvscope/internal/sketch"
)

func init() {
	register(command{
		name:    "sample",
		usage:   "sample [-n 20] [-seed 1] file.csv",
		summary: "uniform random rows in one pass (reservoir sampling)",
		run:     runSample,
	})
}

type sampledRow struct {
	row    int64
	fields []string
}

func runSample(args []string, stdout, stderr io.Writer) error {
	var in input
	fs := newFlagSet("sample", stderr)
	in.bind(fs, "")
	fs.StringVar(&in.format, "format", "csv", "output format: csv, table, json or markdown")
	n := fs.Int("n", 20, "rows to sample")
	seed := fs.Uint64("seed", 1, "random seed; the same seed gives the same rows")
	withRow := fs.Bool("row-numbers", false, "prefix each row with its data row number")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if err := in.resolve(pos); err != nil {
		return err
	}
	if *n < 1 {
		return errors.New("-n must be at least 1")
	}
	format := strings.ToLower(in.format)
	switch format {
	case "csv", "table", "json", "markdown", "md":
	default:
		return fmt.Errorf("unknown format %q (want csv, table, json or markdown)", in.format)
	}
	d, err := in.delim()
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
	cr, err := csvsource.Open(r, csvsource.Options{Delimiter: d})
	if err != nil {
		return err
	}
	res := sketch.NewReservoir[sampledRow](*n, *seed)
	var header []string
	var row int64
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
			return err
		}
		if header == nil {
			if in.noHeader {
				header = make([]string, len(rec))
				for i := range rec {
					header[i] = "column_" + strconv.Itoa(i+1)
				}
			} else {
				header = append([]string(nil), rec...)
				continue
			}
		}
		row++
		if slot := res.Offer(); slot >= 0 {
			res.Put(slot, sampledRow{row: row, fields: append([]string(nil), rec...)})
		}
	}
	if header == nil {
		return errors.New("the input is empty")
	}
	rows := append([]sampledRow(nil), res.Items()...)
	sort.Slice(rows, func(i, j int) bool { return rows[i].row < rows[j].row })
	if *withRow {
		header = append([]string{"row"}, header...)
		for i := range rows {
			rows[i].fields = append([]string{strconv.FormatInt(rows[i].row, 10)}, rows[i].fields...)
		}
	}
	return writeSample(stdout, format, cr.Delimiter, header, rows)
}

func writeSample(w io.Writer, format string, delim rune, header []string, rows []sampledRow) error {
	switch format {
	case "json":
		out := make([]map[string]string, len(rows))
		for i, r := range rows {
			m := map[string]string{}
			for j, h := range header {
				if j < len(r.fields) {
					m[h] = r.fields[j]
				}
			}
			out[i] = m
		}
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(out)
	case "table":
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		_, _ = fmt.Fprintln(tw, strings.Join(header, "\t"))
		for _, r := range rows {
			_, _ = fmt.Fprintln(tw, strings.Join(clean(r.fields), "\t"))
		}
		return tw.Flush()
	case "markdown", "md":
		var b strings.Builder
		b.WriteString("| " + strings.Join(escapeCells(header), " | ") + " |\n|")
		b.WriteString(strings.Repeat("---|", len(header)) + "\n")
		for _, r := range rows {
			b.WriteString("| " + strings.Join(escapeCells(r.fields), " | ") + " |\n")
		}
		_, err := io.WriteString(w, b.String())
		return err
	}
	cw := csv.NewWriter(w)
	cw.Comma = delim
	_ = cw.Write(header)
	for _, r := range rows {
		_ = cw.Write(r.fields)
	}
	cw.Flush()
	return cw.Error()
}

func clean(fields []string) []string {
	out := make([]string, len(fields))
	for i, f := range fields {
		out[i] = strings.Join(strings.Fields(f), " ")
	}
	return out
}

func escapeCells(fields []string) []string {
	out := clean(fields)
	for i, f := range out {
		out[i] = strings.ReplaceAll(f, "|", `\|`)
	}
	return out
}
