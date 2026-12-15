package report

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/melisakumral/csvscope/internal/profile"
	"github.com/melisakumral/csvscope/internal/rules"
)

const csvData = "id,joined,note\n1,2024-01-05,a|b\n2,2024-02-06,\n2,2024-02-06,\n3,05/03/2024,x\n"

func sampleReport(t *testing.T) *profile.Report {
	t.Helper()
	r, err := profile.Run(context.Background(), profile.ReaderSource("demo.csv", strings.NewReader(csvData)), profile.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestParseFormat(t *testing.T) {
	for in, want := range map[string]Format{"": Table, "TEXT": Table, "json": JSON, "md": Markdown, "markdown": Markdown} {
		if got, err := ParseFormat(in); err != nil || got != want {
			t.Errorf("ParseFormat(%q) = %v, %v", in, got, err)
		}
	}
	if _, err := ParseFormat("xml"); err == nil {
		t.Error("xml accepted")
	}
}

func TestHelpers(t *testing.T) {
	counts := map[int64]string{0: "0", 999: "999", 1000: "1,000", 1234567: "1,234,567", -4500: "-4,500"}
	for n, want := range counts {
		if got := Count(n); got != want {
			t.Errorf("Count(%d) = %q", n, got)
		}
	}
	if Percent(1, 3) != "33.3%" || Percent(0, 0) != "0%" || Percent(1, 10000) != "<0.1%" {
		t.Error("Percent")
	}
	if Bytes(512) != "512 B" || Bytes(2048) != "2.0 KB" || Bytes(5<<20) != "5.0 MB" || Bytes(3<<30) != "3.0 GB" {
		t.Errorf("Bytes: %s %s %s", Bytes(2048), Bytes(5<<20), Bytes(3<<30))
	}
	if Value(19787, "date") != "2024-03-05" || Value(3.14159, "float") != "3.14" || Value(2e7, "int") != "2e+07" {
		t.Errorf("Value: %s %s %s", Value(19787, "date"), Value(3.14159, "float"), Value(2e7, "int"))
	}
	if cell("a  b\nc", 10) != "a b c" || cell("abcdefgh", 5) != "abcd~" {
		t.Error("cell")
	}
}

func TestWriteProfileFormats(t *testing.T) {
	r := sampleReport(t)
	var b bytes.Buffer
	if err := WriteProfile(&b, r, Table); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{"quality score", "COLUMN", "joined", "date YYYY-MM-DD", "malformed", "duplicate rows", "about"} {
		if !strings.Contains(out, want) {
			t.Errorf("table lacks %q:\n%s", want, out)
		}
	}
	b.Reset()
	if err := WriteProfile(&b, r, Markdown); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "# Data quality: demo.csv") || !strings.Contains(b.String(), "| joined |") {
		t.Errorf("markdown:\n%s", b.String())
	}
	b.Reset()
	if err := WriteProfile(&b, r, JSON); err != nil {
		t.Fatal(err)
	}
	var back profile.Report
	if err := json.Unmarshal(b.Bytes(), &back); err != nil || back.Rows != 4 {
		t.Fatalf("json: %v rows %d", err, back.Rows)
	}
}

func TestMarkdownEscapesPipes(t *testing.T) {
	if mdEscape("a|b\nc") != `a\|b c` {
		t.Fatal(mdEscape("a|b\nc"))
	}
}

func TestWriteValidation(t *testing.T) {
	set, err := rules.Parse(strings.NewReader(`{"rules":[
		{"column":"id","type":"unique"},
		{"column":"note","type":"not_null","severity":"warn"},
		{"column":"joined","type":"date_format","format":"YYYY-MM-DD"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	res, err := rules.Validate(context.Background(), strings.NewReader(csvData), set, rules.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := WriteValidation(&b, res, Table); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{"FAIL", "warn", "id unique", "repeats row 2", "3 rules, 2 failed, 1 warnings"} {
		if !strings.Contains(out, want) {
			t.Errorf("table lacks %q:\n%s", want, out)
		}
	}
	b.Reset()
	if err := WriteValidation(&b, res, Markdown); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "## id unique") {
		t.Errorf("markdown:\n%s", b.String())
	}
	b.Reset()
	if err := WriteValidation(&b, res, JSON); err != nil {
		t.Fatal(err)
	}
	var back rules.Result
	if err := json.Unmarshal(b.Bytes(), &back); err != nil || !back.Failed {
		t.Fatalf("json: %v failed %v", err, back.Failed)
	}
}
