package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/melisakumral/csvscope/internal/logging"
	"github.com/melisakumral/csvscope/internal/rules"
	"github.com/melisakumral/csvscope/internal/server"
)

func init() {
	register(command{
		name:    "serve",
		usage:   "serve [flags] file.csv",
		summary: "open the dashboard on 127.0.0.1; rescans when the file changes",
		run:     runServe,
	})
}

// serveCtx lets tests stop the server; it is a signal context otherwise.
var serveCtx = func() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

// serveListening is called with the listener address once serving starts.
var serveListening = func(string) {}

func runServe(args []string, stdout, stderr io.Writer) error {
	var in input
	var pf profileFlags
	fs := newFlagSet("serve", stderr)
	in.bind(fs, "")
	pf.bind(fs)
	rulesFile := fs.String("rules", "", "optional JSON rules file, shown on the Rules page")
	addr := fs.String("addr", "127.0.0.1:7880", "listen address")
	token := fs.String("token", os.Getenv("CSVSCOPE_TOKEN"), "access token (default: $CSVSCOPE_TOKEN, else random and printed at start)")
	allowRemote := fs.Bool("allow-remote", false, "allow listening on a non-loopback address")
	level := fs.String("log-level", "info", "log level: debug, info, warn, error")
	asJSON := fs.Bool("log-json", false, "write logs as JSON")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if err := in.resolve(pos); err != nil {
		return err
	}
	if in.file == "-" {
		return errors.New("serve needs a file; standard input cannot be watched or rescanned")
	}
	opt, err := pf.options(&in)
	if err != nil {
		return err
	}
	if *rulesFile != "" {
		if _, err := rules.Load(*rulesFile); err != nil {
			return err
		}
	}
	log, err := logging.New(stderr, *level, *asJSON)
	if err != nil {
		return err
	}
	srv, err := server.New(server.Config{
		Addr:        *addr,
		Token:       *token,
		AllowRemote: *allowRemote,
		File:        in.file,
		Rules:       *rulesFile,
		Profile:     opt,
		Validate:    rules.Options{Delimiter: opt.Delimiter, NoHeader: opt.NoHeader, Nulls: opt.Nulls},
		Logger:      log,
	})
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	url := fmt.Sprintf("http://%s/?token=%s#/overview", ln.Addr(), srv.Token())
	_, _ = fmt.Fprintf(stdout, "csvscope dashboard: %s\n", url)
	log.Info("serving", "addr", ln.Addr().String(), "file", in.file, "rules", *rulesFile)
	serveListening(ln.Addr().String())
	ctx, stop := serveCtx()
	defer stop()
	return srv.Serve(ctx, ln)
}
