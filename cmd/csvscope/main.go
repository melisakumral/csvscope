// Command csvscope profiles CSV files for data quality: column types,
// missing, malformed and outlying values, duplicate rows and rule
// violations, streamed in constant memory.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

// Exit statuses.
const (
	exitOK       = 0
	exitViolated = 1 // validate found a rule violation with severity error
	exitUsage    = 2 // bad flags, unreadable input or rules
)

type command struct {
	name    string
	usage   string
	summary string
	run     func(args []string, stdout, stderr io.Writer) error
}

var commands = map[string]command{}

func register(c command) { commands[c.name] = c }

// exitError carries a specific exit status out of a command.
type exitError struct{ code int }

func (e exitError) Error() string { return fmt.Sprintf("exit status %d", e.code) }

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "-help" || args[0] == "--help" || args[0] == "help" {
		usage(stdout)
		return exitOK
	}
	if args[0] == "version" || args[0] == "-version" || args[0] == "--version" {
		_, _ = fmt.Fprintln(stdout, "csvscope", version)
		return exitOK
	}
	c, ok := commands[args[0]]
	if !ok {
		_, _ = fmt.Fprintf(stderr, "csvscope: unknown command %q\n\n", args[0])
		usage(stderr)
		return exitUsage
	}
	err := c.run(args[1:], stdout, stderr)
	var ee exitError
	switch {
	case err == nil:
		return exitOK
	case errors.Is(err, flag.ErrHelp):
		return exitOK
	case errors.As(err, &ee):
		return ee.code
	}
	_, _ = fmt.Fprintf(stderr, "csvscope %s: %v\n", c.name, err)
	return exitUsage
}

func usage(w io.Writer) {
	_, _ = fmt.Fprintln(w, "csvscope - stream a CSV file and report its data quality")
	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintln(w, "Usage:")
	names := make([]string, 0, len(commands))
	for n := range commands {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		_, _ = fmt.Fprintf(w, "  csvscope %-38s %s\n", commands[n].usage, commands[n].summary)
	}
	_, _ = fmt.Fprintf(w, "  csvscope %-38s %s\n", "version", "print the version")
	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintln(w, "Exit status: 0 clean, 1 validate found an error-severity violation, 2 usage or input error.")
	_, _ = fmt.Fprintln(w, "Run 'csvscope <command> -h' for the flags of a command.")
}
