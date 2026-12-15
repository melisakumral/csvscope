// Package server hosts the csvscope dashboard: the embedded UI, a JSON
// API with the latest profile and validation result, and a server-sent
// event stream with scan progress, behind a token guard.
package server

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/melisakumral/csvscope/internal/profile"
	"github.com/melisakumral/csvscope/internal/rules"
)

// TokenHeader carries the access token on API requests.
const TokenHeader = "X-Csvscope-Token" // #nosec G101 -- a header name, not a secret

// Scan states.
const (
	StatusScanning = "scanning"
	StatusReady    = "ready"
	StatusError    = "error"
)

// Config configures a Server.
type Config struct {
	Addr        string
	Token       string // random when empty
	AllowRemote bool
	File        string // CSV file to profile; watched for changes
	Rules       string // optional rules file; watched too
	Profile     profile.Options
	Validate    rules.Options
	Poll        time.Duration // change poll interval (default 2s)
	Logger      *slog.Logger
}

// Progress reports how far the running scan is.
type Progress struct {
	Phase string `json:"phase"` // profile, check or validate
	Rows  int64  `json:"rows"`
	Bytes int64  `json:"bytes"`
	Total int64  `json:"total"`
}

// State is what the dashboard shows.
type State struct {
	Version    int             `json:"version"`
	Status     string          `json:"status"`
	Error      string          `json:"error,omitempty"`
	File       string          `json:"file"`
	RulesFile  string          `json:"rules_file,omitempty"`
	RulesError string          `json:"rules_error,omitempty"`
	Progress   Progress        `json:"progress"`
	Report     *profile.Report `json:"report"`
	Validation *rules.Result   `json:"validation"`
	Rules      []rules.Rule    `json:"rules"`
}

// Server is the dashboard server.
type Server struct {
	cfg Config

	mu     sync.RWMutex
	state  State
	cancel context.CancelFunc
	subs   map[chan string]struct{}
	wg     sync.WaitGroup
}

// New validates the configuration.
func New(cfg Config) (*Server, error) {
	if cfg.File == "" {
		return nil, errors.New("server: no CSV file")
	}
	if err := CheckBind(cfg.Addr, cfg.AllowRemote); err != nil {
		return nil, err
	}
	if cfg.Token == "" {
		t, err := NewToken()
		if err != nil {
			return nil, err
		}
		cfg.Token = t
	}
	if cfg.Poll <= 0 {
		cfg.Poll = 2 * time.Second
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.New(slog.NewTextHandler(os.Stderr, nil))
	}
	s := &Server{cfg: cfg, subs: map[chan string]struct{}{}}
	s.state = State{Status: StatusScanning, File: cfg.File, RulesFile: cfg.Rules, Rules: []rules.Rule{}}
	return s, nil
}

// Token returns the access token.
func (s *Server) Token() string { return s.cfg.Token }

// NewToken returns a random 128-bit hex token.
func NewToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// CheckBind refuses non-loopback listen addresses unless allowRemote is set.
func CheckBind(addr string, allowRemote bool) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("listen address %q: %w", addr, err)
	}
	if allowRemote || host == "localhost" {
		return nil
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("refusing to listen on %q: the dashboard binds to loopback only; pass -allow-remote to expose it", addr)
	}
	return nil
}

// Scan starts a new profile (and validation) in the background, cancelling
// one that is still running.
func (s *Server) Scan(ctx context.Context) {
	sctx, cancel := context.WithCancel(ctx)
	s.mu.Lock()
	if s.cancel != nil {
		s.cancel()
	}
	s.cancel = cancel
	s.state.Version++
	s.state.Status, s.state.Error = StatusScanning, ""
	s.state.Progress = Progress{Phase: "profile"}
	v := s.state.Version
	s.mu.Unlock()
	s.broadcastState()
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		s.scan(sctx, v)
	}()
}

// Wait blocks until running scans have finished.
func (s *Server) Wait() { s.wg.Wait() }

func (s *Server) scan(ctx context.Context, v int) {
	start := time.Now()
	src, err := profile.FileSource(s.cfg.File)
	if err != nil {
		s.finish(v, nil, nil, nil, "", err)
		return
	}
	popt := s.cfg.Profile
	popt.Progress = func(pass int, rows, bytes int64) {
		phase := "profile"
		if pass == 2 {
			phase = "check"
		}
		s.progress(v, Progress{Phase: phase, Rows: rows, Bytes: bytes, Total: src.Size})
	}
	rep, err := profile.Run(ctx, src, popt)
	if err != nil {
		s.finish(v, nil, nil, nil, "", err)
		return
	}
	var (
		res     *rules.Result
		set     []rules.Rule
		ruleErr string
	)
	if s.cfg.Rules != "" {
		res, set, err = s.validate(ctx, v, src.Size)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			ruleErr = err.Error()
		}
	}
	s.finish(v, rep, res, set, ruleErr, nil)
	s.cfg.Logger.Info("scan finished", "rows", rep.Rows, "columns", len(rep.Columns), "score", rep.Score,
		"took", time.Since(start).Round(time.Millisecond).String())
}

func (s *Server) validate(ctx context.Context, v int, size int64) (*rules.Result, []rules.Rule, error) {
	set, err := rules.Load(s.cfg.Rules)
	if err != nil {
		return nil, nil, err
	}
	f, err := os.Open(s.cfg.File)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = f.Close() }()
	vopt := s.cfg.Validate
	vopt.Progress = func(rows, bytes int64) {
		s.progress(v, Progress{Phase: "validate", Rows: rows, Bytes: bytes, Total: size})
	}
	res, err := rules.Validate(ctx, f, set, vopt)
	return res, set.Rules, err
}

func (s *Server) progress(v int, p Progress) {
	s.mu.Lock()
	if s.state.Version != v {
		s.mu.Unlock()
		return
	}
	s.state.Progress = p
	s.mu.Unlock()
	b, _ := json.Marshal(p)
	s.broadcast(fmt.Sprintf("event: progress\ndata: %s\n\n", b))
}

func (s *Server) finish(v int, rep *profile.Report, res *rules.Result, set []rules.Rule, ruleErr string, err error) {
	if errors.Is(err, context.Canceled) {
		return
	}
	s.mu.Lock()
	if s.state.Version != v {
		s.mu.Unlock()
		return
	}
	if err != nil {
		s.state.Status, s.state.Error = StatusError, err.Error()
		s.cfg.Logger.Warn("scan failed", "err", err)
	} else {
		s.state.Status = StatusReady
		s.state.Report, s.state.Validation, s.state.RulesError = rep, res, ruleErr
		if set == nil {
			set = []rules.Rule{}
		}
		s.state.Rules = set
	}
	s.mu.Unlock()
	s.broadcastState()
}

func (s *Server) broadcastState() {
	s.mu.RLock()
	msg := fmt.Sprintf("event: state\ndata: {\"version\":%d,\"status\":%q}\n\n", s.state.Version, s.state.Status)
	s.mu.RUnlock()
	s.broadcast(msg)
}

func (s *Server) broadcast(msg string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for ch := range s.subs {
		select {
		case ch <- msg:
		default: // a slow client misses an event and catches up on the next
		}
	}
}

// State returns a copy of the current state.
func (s *Server) State() State {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state
}

// Handler returns the HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	sub, err := fs.Sub(uiFS, "ui")
	if err != nil {
		panic(err) // the embedded tree is fixed at build time
	}
	mux.Handle("GET /", http.FileServer(http.FS(sub)))
	mux.Handle("GET /api/state", s.guard(http.HandlerFunc(s.handleState)))
	mux.Handle("GET /api/events", s.guard(http.HandlerFunc(s.handleEvents)))
	mux.Handle("POST /api/rescan", s.guard(http.HandlerFunc(s.handleRescan)))
	return headers(mux)
}

func headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-cache")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

// guard accepts the token from the header, a bearer token or, for
// EventSource which cannot set headers, the token query parameter.
func (s *Server) guard(next http.Handler) http.Handler {
	want := []byte(s.cfg.Token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get(TokenHeader)
		if got == "" {
			got = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		}
		if got == "" {
			got = r.URL.Query().Get("token")
		}
		if subtle.ConstantTimeCompare([]byte(got), want) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "missing or wrong token"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) handleState(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.State())
}

func (s *Server) handleRescan(w http.ResponseWriter, r *http.Request) {
	s.Scan(context.WithoutCancel(r.Context()))
	writeJSON(w, http.StatusAccepted, map[string]int{"version": s.State().Version})
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Connection", "keep-alive")
	ch := make(chan string, 16)
	s.mu.Lock()
	s.subs[ch] = struct{}{}
	v, st := s.state.Version, s.state.Status
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.subs, ch)
		s.mu.Unlock()
	}()
	_, _ = fmt.Fprintf(w, "retry: 3000\nevent: state\ndata: {\"version\":%d,\"status\":%q}\n\n", v, st)
	fl.Flush()
	ping := time.NewTicker(20 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case msg := <-ch:
			_, _ = fmt.Fprint(w, msg)
		case <-ping.C:
			_, _ = fmt.Fprint(w, ": ping\n\n")
		}
		fl.Flush()
	}
}

// stamp identifies a file version by modification time and size.
func stamp(path string) string {
	if path == "" {
		return ""
	}
	fi, err := os.Stat(path)
	if err != nil {
		return "missing"
	}
	return fmt.Sprint(fi.ModTime().UnixNano(), fi.Size())
}

// Watch polls the CSV and rules files and rescans when either changes. It
// returns when ctx is done.
func (s *Server) Watch(ctx context.Context) {
	last := stamp(s.cfg.File) + "|" + stamp(s.cfg.Rules)
	t := time.NewTicker(s.cfg.Poll)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if cur := stamp(s.cfg.File) + "|" + stamp(s.cfg.Rules); cur != last {
				last = cur
				s.cfg.Logger.Info("input changed, rescanning")
				s.Scan(ctx)
			}
		}
	}
}

// Serve scans once, then serves on ln until ctx is cancelled.
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	s.Scan(ctx)
	go s.Watch(ctx)
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		shut, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(shut)
		s.Wait()
		return nil
	}
}
