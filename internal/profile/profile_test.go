package profile

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeCSV(t *testing.T, content string) Source {
	t.Helper()
	path := filepath.Join(t.TempDir(), "data.csv")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	src, err := FileSource(path)
	if err != nil {
		t.Fatal(err)
	}
	return src
}

func column(t *testing.T, r *Report, name string) Column {
	t.Helper()
	for _, c := range r.Columns {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("no column %q", name)
	return Column{}
}

const sample = `id,email,age,joined,active
1,a@example.com,30,2024-01-05,yes
2,b@example.com,31,2024-01-06,no
3,not-an-email,32,2024-01-07,yes
4,d@example.com,,2024-01-08,yes
5,e@example.com,33,08/01/2024,no
6,f@example.com,34,2024-01-10,yes
7,g@example.com,35,2024-01-11,NA
8,h@example.com,36,2024-01-12,yes
9,i@example.com,999,2024-01-13,no
9,i@example.com,999,2024-01-13,no
10,j@example.com,37,2024-01-14
`

func TestRunFindsProblems(t *testing.T) {
	r, err := Run(context.Background(), writeCSV(t, sample), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Rows != 11 || len(r.Columns) != 5 || r.Delimiter != "comma" || r.Passes != 2 {
		t.Fatalf("rows %d cols %d delim %s passes %d", r.Rows, len(r.Columns), r.Delimiter, r.Passes)
	}
	if r.DuplicateRows != 1 || r.RaggedRows != 1 {
		t.Fatalf("duplicates %d ragged %d", r.DuplicateRows, r.RaggedRows)
	}
	id := column(t, r, "id")
	if id.Type != "int" || id.Unique || id.Distinct != 10 {
		t.Fatalf("id %+v", id)
	}
	email := column(t, r, "email")
	if email.Type != "email" || email.Malformed != 1 || len(email.Examples) != 1 || email.Examples[0] != "not-an-email" {
		t.Fatalf("email %+v", email)
	}
	age := column(t, r, "age")
	if age.Type != "int" || age.Missing != 1 || age.Outliers != 2 || age.Stats == nil || age.Stats.Max != 999 {
		t.Fatalf("age %+v stats %+v", age, age.Stats)
	}
	joined := column(t, r, "joined")
	if joined.Type != "date" || joined.Layout != "YYYY-MM-DD" || joined.Malformed != 1 {
		t.Fatalf("joined %+v", joined)
	}
	active := column(t, r, "active")
	// NA and the short last row are both missing.
	if active.Type != "bool" || active.Missing != 2 {
		t.Fatalf("active %+v", active)
	}
	if r.Missing != 3 || r.ProblemCounts[KindMissing] != 3 {
		t.Fatalf("missing cells %d, rows %d", r.Missing, r.ProblemCounts[KindMissing])
	}
	kinds := map[string]int{}
	for _, p := range r.Problems {
		kinds[p.Kind]++
		if p.Row < 1 || p.Line < 2 {
			t.Fatalf("bad position %+v", p)
		}
	}
	if kinds[KindMalformed] != 2 || kinds[KindOutlier] != 2 || kinds[KindDuplicate] != 1 || kinds[KindRagged] != 1 {
		t.Fatalf("problem kinds %v", kinds)
	}
	if r.Score <= 0 || r.Score >= 100 {
		t.Fatalf("score %v", r.Score)
	}
}

func TestOnePassEstimates(t *testing.T) {
	r, err := Run(context.Background(), ReaderSource("stdin", strings.NewReader(sample)), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Passes != 1 {
		t.Fatalf("passes %d", r.Passes)
	}
	age := column(t, r, "age")
	// The sample holds every value, so the estimate is exact here.
	if age.Outliers != 2 || age.OutliersEstimated {
		t.Fatalf("age outliers %d estimated %v", age.Outliers, age.OutliersEstimated)
	}
	if column(t, r, "email").Malformed != 1 {
		t.Fatal("malformed counts come from the first pass")
	}
	for _, p := range r.Problems {
		if p.Kind == KindMalformed || p.Kind == KindOutlier {
			t.Fatalf("one-pass mode cannot list %s rows", p.Kind)
		}
	}
}

func TestSemicolonBOMAndNoHeader(t *testing.T) {
	r, err := Run(context.Background(), writeCSV(t, "\xEF\xBB\xBF1;x\n2;y\n3;\n"), Options{NoHeader: true})
	if err != nil {
		t.Fatal(err)
	}
	if !r.BOM || r.Delimiter != "semicolon" || r.Rows != 3 || r.Columns[0].Name != "column_1" {
		t.Fatalf("%+v", r)
	}
	if r.Columns[0].Type != "int" || !r.Columns[0].Unique || r.Columns[1].Missing != 1 {
		t.Fatalf("columns %+v", r.Columns)
	}
}

func TestZScoreAndLimits(t *testing.T) {
	var b strings.Builder
	b.WriteString("v\n")
	for i := 0; i < 200; i++ {
		b.WriteString("10\n11\n")
	}
	b.WriteString("500\n")
	r, err := Run(context.Background(), writeCSV(t, b.String()), Options{OutlierMethod: OutlierZScore, ProblemLimit: 1})
	if err != nil {
		t.Fatal(err)
	}
	v := column(t, r, "v")
	if v.Outliers != 1 || r.OutlierMethod != "zscore" {
		t.Fatalf("outliers %d method %s", v.Outliers, r.OutlierMethod)
	}
	if r.DuplicateRows != 398 || r.ProblemCounts[KindDuplicate] != 398 {
		t.Fatalf("duplicates %d", r.DuplicateRows)
	}
	dups := 0
	for _, p := range r.Problems {
		if p.Kind == KindDuplicate {
			dups++
		}
	}
	if dups != 1 {
		t.Fatalf("kept %d duplicate examples, limit 1", dups)
	}
	if v.Top[0].Count != 200 || len(v.Hist.Counts) != 24 {
		t.Fatalf("top %+v hist %d", v.Top, len(v.Hist.Counts))
	}
}

func TestEmptyAndHeaderOnly(t *testing.T) {
	if _, err := Run(context.Background(), writeCSV(t, ""), Options{}); err == nil {
		t.Fatal("empty input should fail")
	}
	r, err := Run(context.Background(), writeCSV(t, "a,b\n"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Rows != 0 || r.Score != 100 || len(r.Columns) != 2 || r.Passes != 1 {
		t.Fatalf("%+v", r)
	}
}

func TestCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Run(ctx, writeCSV(t, sample), Options{}); err == nil {
		t.Fatal("cancelled run should fail")
	}
}

func TestMatrixBinsBounded(t *testing.T) {
	var b strings.Builder
	b.WriteString("a,b\n")
	for i := 0; i < 5000; i++ {
		if i >= 1000 && i < 2000 {
			b.WriteString("1,\n")
		} else {
			b.WriteString("1,2\n")
		}
	}
	r, err := Run(context.Background(), writeCSV(t, b.String()), Options{MatrixBins: 50})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Matrix.Bins) > 50 || r.Matrix.BinSize < 100 {
		t.Fatalf("%d bins of %d", len(r.Matrix.Bins), r.Matrix.BinSize)
	}
	var hits int64
	for _, bin := range r.Matrix.Bins {
		hits += bin.Hits[1]
	}
	if hits != 1000 {
		t.Fatalf("missing hits %d", hits)
	}
}

func TestOptionsAndSources(t *testing.T) {
	if CheckOutlierMethod("IQR") != nil || CheckOutlierMethod("mad") == nil {
		t.Fatal("CheckOutlierMethod")
	}
	if _, err := FileSource(t.TempDir()); err == nil {
		t.Fatal("a directory is not a source")
	}
	if _, err := FileSource(filepath.Join(t.TempDir(), "missing.csv")); err == nil {
		t.Fatal("missing file accepted")
	}
	src := ReaderSource("pipe", strings.NewReader("a\n"))
	if _, err := src.Open(); err != nil {
		t.Fatal(err)
	}
	if _, err := src.Open(); err == nil {
		t.Fatal("a reader source opens once")
	}
}

func TestProgress(t *testing.T) {
	var calls []int
	_, err := Run(context.Background(), writeCSV(t, sample), Options{
		ProgressEvery: 5,
		Progress:      func(pass int, rows, bytes int64) { calls = append(calls, pass) },
	})
	if err != nil {
		t.Fatal(err)
	}
	// Rows 5 and 10, then the end, for each pass.
	if len(calls) != 6 || calls[0] != 1 || calls[5] != 2 {
		t.Fatalf("progress calls %v", calls)
	}
}

func TestScore(t *testing.T) {
	if Score(&Report{}) != 100 {
		t.Fatal("empty report should score 100")
	}
	clean := &Report{Rows: 100, Cells: 1000}
	if Score(clean) != 100 {
		t.Fatal("clean report should score 100")
	}
	awful := &Report{Rows: 100, Cells: 1000, Missing: 500, DuplicateRows: 50}
	if Score(awful) != 0 {
		t.Fatalf("awful report scored %v", Score(awful))
	}
	some := &Report{Rows: 100, Cells: 1000, Missing: 10}
	if s := Score(some); s != 97.9 {
		t.Fatalf("score %v, want 97.9", s)
	}
}
