package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const demo = "../../testdata/customers.csv"
const demoRules = "../../testdata/rules.json"

func runCLI(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := run(args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestHelpAndVersion(t *testing.T) {
	code, out, _ := runCLI()
	if code != 0 || !strings.Contains(out, "profile") || !strings.Contains(out, "validate") || !strings.Contains(out, "sample") || !strings.Contains(out, "serve") {
		t.Fatalf("usage (%d): %s", code, out)
	}
	if code, out, _ := runCLI("version"); code != 0 || !strings.HasPrefix(out, "csvscope ") {
		t.Fatalf("version: %d %q", code, out)
	}
	if code, _, errs := runCLI("frobnicate"); code != exitUsage || !strings.Contains(errs, "unknown command") {
		t.Fatalf("unknown command: %d %q", code, errs)
	}
	if code, _, _ := runCLI("profile", "-h"); code != 0 {
		t.Fatalf("-h exits %d", code)
	}
}

func TestProfileCommand(t *testing.T) {
	code, out, errs := runCLI("profile", demo)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	for _, want := range []string{"rows             647", "last_login", "date YYYY-MM-DD", "duplicate rows"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	code, out, _ = runCLI("profile", "-format", "json", "-outliers", "zscore", demo)
	var rep struct {
		Rows          int64  `json:"rows"`
		OutlierMethod string `json:"outlier_method"`
		Passes        int    `json:"passes"`
	}
	if code != 0 || json.Unmarshal([]byte(out), &rep) != nil || rep.Rows != 647 || rep.OutlierMethod != "zscore" || rep.Passes != 2 {
		t.Fatalf("json (%d): %+v", code, rep)
	}
	code, out, _ = runCLI("profile", demo, "-format", "markdown", "-one-pass")
	if code != 0 || !strings.Contains(out, "# Data quality") || !strings.Contains(out, "about ") {
		t.Fatalf("markdown (%d):\n%s", code, out)
	}
}

func TestProfileStdinAndErrors(t *testing.T) {
	f, err := os.Open(demo)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	var out, errb bytes.Buffer
	c := commands["profile"]
	// The command reads os.Stdin for "-"; swap it for the demo file.
	old := os.Stdin
	os.Stdin = f
	err = c.run([]string{"-format", "json", "-"}, &out, &errb)
	os.Stdin = old
	if err != nil || !strings.Contains(out.String(), `"file": "stdin"`) {
		t.Fatalf("stdin: %v %s", err, errb.String())
	}
	cases := [][]string{
		{"profile"},
		{"profile", "a.csv", "b.csv"},
		{"profile", "-format", "xml", demo},
		{"profile", "-delimiter", "ab", demo},
		{"profile", "-outliers", "mad", demo},
		{"profile", "missing.csv"},
		{"profile", "-nope", demo},
	}
	for _, args := range cases {
		if code, _, _ := runCLI(args...); code != exitUsage {
			t.Errorf("%v exited %d, want %d", args, code, exitUsage)
		}
	}
}

func TestValidateCommand(t *testing.T) {
	code, out, _ := runCLI("validate", "-rules", demoRules, demo)
	if code != exitViolated || !strings.Contains(out, "FAIL") || !strings.Contains(out, "customer_id unique") {
		t.Fatalf("validate exit %d:\n%s", code, out)
	}
	dir := t.TempDir()
	ok := filepath.Join(dir, "ok.json")
	if err := os.WriteFile(ok, []byte(`{"rules":[{"column":"customer_id","type":"not_null"},{"column":"plan","type":"enum","values":["free"],"severity":"warn"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, _ = runCLI("validate", "-rules", ok, "-format", "json", demo)
	if code != 0 || !strings.Contains(out, `"failed": false`) {
		t.Fatalf("warn-only rules exit %d:\n%s", code, out)
	}
	for _, args := range [][]string{
		{"validate", demo},
		{"validate", "-rules", filepath.Join(dir, "none.json"), demo},
		{"validate", "-rules", ok, filepath.Join(dir, "none.csv")},
		{"validate", "-rules", ok, "-format", "yaml", demo},
	} {
		if code, _, _ := runCLI(args...); code != exitUsage {
			t.Errorf("%v exited %d", args, code)
		}
	}
}

func TestSampleCommand(t *testing.T) {
	code, out, _ := runCLI("sample", "-n", "5", "-seed", "7", demo)
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if code != 0 || len(lines) != 6 || !strings.HasPrefix(lines[0], "customer_id,") {
		t.Fatalf("csv sample (%d):\n%s", code, out)
	}
	_, again, _ := runCLI("sample", "-n", "5", "-seed", "7", demo)
	if again != out {
		t.Fatal("same seed should give the same rows")
	}
	code, out, _ = runCLI("sample", "-n", "3", "-format", "json", "-row-numbers", demo)
	var rows []map[string]string
	if code != 0 || json.Unmarshal([]byte(out), &rows) != nil || len(rows) != 3 || rows[0]["row"] == "" {
		t.Fatalf("json sample (%d): %s", code, out)
	}
	for _, f := range []string{"table", "markdown"} {
		if code, out, _ := runCLI("sample", "-n", "2", "-format", f, demo); code != 0 || !strings.Contains(out, "email") {
			t.Fatalf("%s sample (%d): %s", f, code, out)
		}
	}
	for _, args := range [][]string{{"sample", "-n", "0", demo}, {"sample", "-format", "xml", demo}, {"sample"}} {
		if code, _, _ := runCLI(args...); code != exitUsage {
			t.Errorf("%v exited %d", args, code)
		}
	}
}

func TestServeLifecycle(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	oldCtx, oldListen := serveCtx, serveListening
	defer func() { serveCtx, serveListening = oldCtx, oldListen }()
	serveCtx = func() (context.Context, context.CancelFunc) { return ctx, cancel }
	addr := make(chan string, 1)
	serveListening = func(a string) { addr <- a }

	var out bytes.Buffer
	done := make(chan error, 1)
	go func() {
		done <- commands["serve"].run([]string{"-addr", "127.0.0.1:0", "-token", "t0k", "-rules", demoRules, "-log-level", "error", demo}, &out, io.Discard)
	}()
	var base string
	select {
	case a := <-addr:
		base = "http://" + a
	case err := <-done:
		t.Fatalf("serve exited: %v", err)
	}
	var state struct {
		Status string `json:"status"`
		Report *struct {
			Rows int64 `json:"rows"`
		} `json:"report"`
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		req, _ := http.NewRequest(http.MethodGet, base+"/api/state", nil)
		req.Header.Set("X-Csvscope-Token", "t0k")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = json.NewDecoder(res.Body).Decode(&state)
		_ = res.Body.Close()
		if state.Status == "ready" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if state.Report == nil || state.Report.Rows != 647 {
		t.Fatalf("state %+v", state)
	}
	if !strings.Contains(out.String(), "token=t0k") {
		t.Fatalf("dashboard address not printed: %q", out.String())
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestServeRefusals(t *testing.T) {
	for _, args := range [][]string{
		{"serve", "-addr", "0.0.0.0:7880", demo},
		{"serve", "-"},
		{"serve"},
		{"serve", "-rules", "missing.json", demo},
	} {
		if code, _, _ := runCLI(args...); code != exitUsage {
			t.Errorf("%v exited %d", args, code)
		}
	}
}
