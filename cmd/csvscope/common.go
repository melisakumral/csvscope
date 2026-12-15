package main

import (
	"errors"
	"flag"
	"io"
	"os"

	"github.com/melisakumral/csvscope/internal/csvsource"
	"github.com/melisakumral/csvscope/internal/infer"
	"github.com/melisakumral/csvscope/internal/profile"
	"github.com/melisakumral/csvscope/internal/report"
)

// input holds the flags shared by commands that read a CSV file.
type input struct {
	file      string
	delimiter string
	noHeader  bool
	nulls     string
	format    string
	stdin     io.Reader
}

func newFlagSet(name string, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	return fs
}

func (in *input) bind(fs *flag.FlagSet, formats string) {
	fs.StringVar(&in.file, "f", "", "CSV file to read (- for standard input); may also be given as an argument")
	fs.StringVar(&in.delimiter, "delimiter", "auto", "field delimiter: auto, comma, semicolon, tab, pipe or one character")
	fs.BoolVar(&in.noHeader, "no-header", false, "the first row is data; columns are named column_1, column_2, ...")
	fs.StringVar(&in.nulls, "null", "default", "comma-separated tokens read as missing; 'default' is NA, N/A, null, none, nil, nan, -, ?; 'blank-only' for none")
	if formats != "" {
		fs.StringVar(&in.format, "format", "table", "output format: "+formats)
	}
}

// resolve takes the file from a positional argument when -f is absent.
func (in *input) resolve(pos []string) error {
	if in.file == "" && len(pos) == 1 {
		in.file = pos[0]
		pos = nil
	}
	if len(pos) > 0 {
		return errors.New("too many arguments")
	}
	if in.file == "" {
		return errors.New("no input: give a CSV file (or - for standard input)")
	}
	return nil
}

func (in *input) delim() (rune, error) { return csvsource.ParseDelimiter(in.delimiter) }

func (in *input) nullSet() *infer.Nulls {
	n := infer.NewNulls(infer.ParseNullList(in.nulls))
	return &n
}

func (in *input) outFormat() (report.Format, error) { return report.ParseFormat(in.format) }

// source opens the input for profiling.
func (in *input) source() (profile.Source, error) {
	if in.file == "-" {
		r := in.stdin
		if r == nil {
			r = os.Stdin
		}
		return profile.ReaderSource("stdin", r), nil
	}
	return profile.FileSource(in.file)
}

// parseArgs parses flags that may appear before, between or after the
// positional arguments, which flag.Parse alone does not allow. A lone "--"
// ends flag parsing.
func parseArgs(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		rest := fs.Args()
		if len(rest) == 0 {
			return pos, nil
		}
		if rest[0] == "--" {
			return append(pos, rest[1:]...), nil
		}
		pos = append(pos, rest[0])
		args = rest[1:]
	}
}
