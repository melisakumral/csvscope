package profile

import (
	"bufio"
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// generate writes a synthetic file with n rows and a few deliberate
// problems: blanks, a malformed email, a date in another layout, outliers
// and repeated rows.
func generate(tb testing.TB, n int) Source {
	tb.Helper()
	path := filepath.Join(tb.TempDir(), "large.csv")
	f, err := os.Create(path)
	if err != nil {
		tb.Fatal(err)
	}
	w := bufio.NewWriterSize(f, 1<<20)
	rng := rand.New(rand.NewPCG(3, 5))
	plans := []string{"free", "basic", "pro", "team"}
	_, _ = w.WriteString("id,email,amount,created,plan,active\n")
	for i := 1; i <= n; i++ {
		email := fmt.Sprintf("user%d@example.com", i)
		if i%997 == 0 {
			email = "broken-address"
		}
		amount := fmt.Sprintf("%.2f", 20+rng.NormFloat64()*5)
		if i%5003 == 0 {
			amount = "9999.99"
		}
		if i%331 == 0 {
			amount = ""
		}
		created := fmt.Sprintf("2024-%02d-%02d", 1+i%12, 1+i%28)
		if i%1009 == 0 {
			created = fmt.Sprintf("%02d/%02d/2024", 1+i%28, 1+i%12)
		}
		_, _ = fmt.Fprintf(w, "%d,%s,%s,%s,%s,%t\n", i, email, amount, created, plans[i%4], i%3 == 0)
		if i%10007 == 0 {
			_, _ = fmt.Fprintf(w, "%d,%s,%s,%s,%s,%t\n", i, email, amount, created, plans[i%4], i%3 == 0)
		}
	}
	if err := w.Flush(); err != nil {
		tb.Fatal(err)
	}
	if err := f.Close(); err != nil {
		tb.Fatal(err)
	}
	src, err := FileSource(path)
	if err != nil {
		tb.Fatal(err)
	}
	return src
}

func TestLargeFileInConstantMemory(t *testing.T) {
	if testing.Short() {
		t.Skip("large file test")
	}
	const n = 200_000
	src := generate(t, n)
	runtime.GC()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)
	r, err := Run(context.Background(), src, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Rows != n+n/10007 {
		t.Fatalf("rows %d", r.Rows)
	}
	if r.DuplicateRows != int64(n/10007) {
		t.Fatalf("duplicates %d", r.DuplicateRows)
	}
	email := column(t, r, "email")
	if email.Type != "email" || email.Malformed != int64(n/997) {
		t.Fatalf("email %+v", email)
	}
	amount := column(t, r, "amount")
	if amount.Type != "float" || amount.Outliers < int64(n/5003) || amount.Missing < int64(n/331) {
		t.Fatalf("amount outliers %d missing %d", amount.Outliers, amount.Missing)
	}
	if len(r.Matrix.Bins) > 160 {
		t.Fatalf("%d matrix bins", len(r.Matrix.Bins))
	}
	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	// The file is about 12 MB; retained heap stays far below it.
	if grown := int64(after.HeapAlloc) - int64(before.HeapAlloc); grown > 40<<20 {
		t.Fatalf("heap grew by %d bytes", grown)
	}
}

func BenchmarkProfile(b *testing.B) {
	src := generate(b, 100_000)
	b.SetBytes(src.Size)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Run(context.Background(), src, Options{}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkProfileOnePass(b *testing.B) {
	src := generate(b, 100_000)
	b.SetBytes(src.Size)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Run(context.Background(), src, Options{OnePass: true}); err != nil {
			b.Fatal(err)
		}
	}
}
