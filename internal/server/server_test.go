package server

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fixture(t *testing.T, rules bool) Config {
	t.Helper()
	dir := t.TempDir()
	csvPath := filepath.Join(dir, "data.csv")
	if err := os.WriteFile(csvPath, []byte("id,email\n1,a@example.com\n2,\n2,b@example\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := Config{
		Addr: "127.0.0.1:0", Token: "secret", File: csvPath, Poll: 20 * time.Millisecond,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	if rules {
		cfg.Rules = filepath.Join(dir, "rules.json")
		if err := os.WriteFile(cfg.Rules, []byte(`{"rules":[{"column":"id","type":"unique"}]}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return cfg
}

func waitReady(t *testing.T, s *Server, version int) State {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		st := s.State()
		if st.Version >= version && st.Status != StatusScanning {
			return st
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("scan did not finish")
	return State{}
}

func TestCheckBind(t *testing.T) {
	for _, a := range []string{"127.0.0.1:80", "[::1]:80", "localhost:80"} {
		if err := CheckBind(a, false); err != nil {
			t.Errorf("%s refused: %v", a, err)
		}
	}
	for _, a := range []string{"0.0.0.0:80", "192.0.2.10:80", ":80"} {
		if err := CheckBind(a, false); err == nil {
			t.Errorf("%s accepted without -allow-remote", a)
		}
		if err := CheckBind(a, true); err != nil {
			t.Errorf("%s refused with -allow-remote: %v", a, err)
		}
	}
	if err := CheckBind("nonsense", true); err == nil {
		t.Error("malformed address accepted")
	}
}

func TestNewValidates(t *testing.T) {
	if _, err := New(Config{Addr: "127.0.0.1:0"}); err == nil {
		t.Error("no file accepted")
	}
	if _, err := New(Config{Addr: "0.0.0.0:1", File: "x.csv"}); err == nil {
		t.Error("remote bind accepted")
	}
	s, err := New(Config{Addr: "127.0.0.1:0", File: "x.csv"})
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Token()) != 32 {
		t.Errorf("random token %q", s.Token())
	}
}

func TestScanAndAPI(t *testing.T) {
	s, err := New(fixture(t, true))
	if err != nil {
		t.Fatal(err)
	}
	s.Scan(context.Background())
	st := waitReady(t, s, 1)
	if st.Status != StatusReady || st.Report == nil || st.Report.Rows != 3 || st.Validation == nil || !st.Validation.Failed {
		t.Fatalf("state %+v", st)
	}
	if len(st.Rules) != 1 {
		t.Fatalf("rules %+v", st.Rules)
	}
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	res, err := http.Get(ts.URL + "/api/state")
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("no token: %d", res.StatusCode)
	}
	for _, auth := range []func(*http.Request){
		func(r *http.Request) { r.Header.Set(TokenHeader, "secret") },
		func(r *http.Request) { r.Header.Set("Authorization", "Bearer secret") },
		func(r *http.Request) { q := r.URL.Query(); q.Set("token", "secret"); r.URL.RawQuery = q.Encode() },
	} {
		req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/state", nil)
		auth(req)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var got State
		_ = json.NewDecoder(res.Body).Decode(&got)
		_ = res.Body.Close()
		if res.StatusCode != http.StatusOK || got.Report == nil {
			t.Fatalf("authorised request: %d", res.StatusCode)
		}
		if res.Header.Get("Cache-Control") != "no-cache" || res.Header.Get("X-Frame-Options") != "DENY" {
			t.Fatal("security headers missing")
		}
	}
	res, err = http.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if !strings.Contains(string(body), "csvscope") || !strings.Contains(res.Header.Get("Content-Security-Policy"), "default-src 'self'") {
		t.Fatal("index page not served with a policy")
	}
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/rescan", nil)
	req.Header.Set(TokenHeader, "secret")
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusAccepted {
		t.Fatalf("rescan %d", res.StatusCode)
	}
	waitReady(t, s, 2)
	s.Wait()
}

func TestScanErrors(t *testing.T) {
	cfg := fixture(t, false)
	cfg.File = filepath.Join(t.TempDir(), "missing.csv")
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	s.Scan(context.Background())
	if st := waitReady(t, s, 1); st.Status != StatusError || st.Error == "" {
		t.Fatalf("state %+v", st)
	}

	cfg = fixture(t, true)
	if err := os.WriteFile(cfg.Rules, []byte(`{"rules":[{"column":"nope","type":"unique"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s, _ = New(cfg)
	s.Scan(context.Background())
	st := waitReady(t, s, 1)
	if st.Status != StatusReady || !strings.Contains(st.RulesError, "nope") {
		t.Fatalf("rules error %q", st.RulesError)
	}
}

func TestServeStreamsAndRescansOnChange(t *testing.T) {
	cfg := fixture(t, false)
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx, ln) }()
	waitReady(t, s, 1)

	res, err := http.Get("http://" + ln.Addr().String() + "/api/events?token=secret")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if ct := res.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content type %q", ct)
	}
	lines := make(chan string, 64)
	go func() {
		sc := bufio.NewScanner(res.Body)
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()
	expect := func(sub string) {
		t.Helper()
		timeout := time.After(5 * time.Second)
		for {
			select {
			case l, ok := <-lines:
				if !ok {
					t.Fatalf("stream ended before %q", sub)
				}
				if strings.Contains(l, sub) {
					return
				}
			case <-timeout:
				t.Fatalf("no %q event", sub)
			}
		}
	}
	expect(`"status":"ready"`)
	// Grow the file: the watcher notices and rescans.
	time.Sleep(30 * time.Millisecond)
	f, err := os.OpenFile(cfg.File, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("3,c@example.com\n")
	_ = f.Close()
	expect(`"status":"scanning"`)
	expect(`"status":"ready"`)
	if st := s.State(); st.Report.Rows != 4 || st.Version < 2 {
		t.Fatalf("after change: rows %d version %d", st.Report.Rows, st.Version)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
