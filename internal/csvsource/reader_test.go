package csvsource

import (
	"errors"
	"io"
	"strings"
	"testing"
)

func readAll(t *testing.T, r *Reader) [][]string {
	t.Helper()
	var out [][]string
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, append([]string(nil), rec...))
	}
}

func TestOpenStripsBOMAndDetects(t *testing.T) {
	in := "\xEF\xBB\xBFid;name\n1;Ada\n2;Grace\n"
	r, err := Open(strings.NewReader(in), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !r.BOM || r.Delimiter != ';' {
		t.Fatalf("BOM=%v delimiter=%q", r.BOM, r.Delimiter)
	}
	recs := readAll(t, r)
	if len(recs) != 3 || recs[0][0] != "id" || recs[2][1] != "Grace" {
		t.Fatalf("records = %q", recs)
	}
	if r.BytesRead() != int64(len(in)) {
		t.Fatalf("BytesRead = %d, want %d", r.BytesRead(), len(in))
	}
}

func TestOpenForcedDelimiterAndRaggedRows(t *testing.T) {
	r, err := Open(strings.NewReader("a|b\n1|2|3\n4\n"), Options{Delimiter: '|'})
	if err != nil {
		t.Fatal(err)
	}
	recs := readAll(t, r)
	if len(recs) != 3 || len(recs[1]) != 3 || len(recs[2]) != 1 {
		t.Fatalf("records = %q", recs)
	}
}

func TestOpenLineNumbers(t *testing.T) {
	r, err := Open(strings.NewReader("a,b\n\"x\ny\",1\n2,3\n"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	var lines []int
	for {
		if _, err := r.Read(); err != nil {
			break
		}
		lines = append(lines, r.Line())
	}
	if len(lines) != 3 || lines[0] != 1 || lines[1] != 2 || lines[2] != 4 {
		t.Fatalf("lines = %v", lines)
	}
}

func TestOpenRejectsUTF16(t *testing.T) {
	if _, err := Open(strings.NewReader("\xFF\xFEa\x00"), Options{}); !errors.Is(err, ErrUTF16) {
		t.Fatalf("err = %v, want ErrUTF16", err)
	}
}

func TestOpenLargeInputPastSniffWindow(t *testing.T) {
	var b strings.Builder
	b.WriteString("n\tsquare\n")
	for i := 0; i < 20000; i++ {
		b.WriteString("12345\t152399025\n")
	}
	r, err := Open(strings.NewReader(b.String()), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Delimiter != '\t' {
		t.Fatalf("delimiter = %q", r.Delimiter)
	}
	if n := len(readAll(t, r)); n != 20001 {
		t.Fatalf("read %d records", n)
	}
}
