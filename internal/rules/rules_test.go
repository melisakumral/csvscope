package rules

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseValid(t *testing.T) {
	s, err := Parse(strings.NewReader(`{"rules":[
		{"column":"id","type":"unique"},
		{"column":"email","type":"regex","pattern":"@example\\.com$"},
		{"column":"age","type":"range","min":0},
		{"column":"plan","type":"enum","values":["Free","Pro"],"case_insensitive":true},
		{"column":"day","type":"date_format","format":"DD.MM.YYYY","severity":"warn"},
		{"name":"has id","column":"id","type":"not_null"}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Rules) != 6 || s.Rules[0].Severity != SeverityError || s.Rules[4].Severity != SeverityWarn {
		t.Fatalf("%+v", s.Rules)
	}
	if s.Rules[4].layout != "02.01.2006" {
		t.Fatalf("layout %q", s.Rules[4].layout)
	}
	if _, ok := s.Rules[3].enum["free"]; !ok {
		t.Fatal("case-insensitive enum values are folded")
	}
	labels := map[string]string{
		s.Rules[0].Label(): "values must not repeat",
		s.Rules[2].Label(): "at least 0",
		s.Rules[4].Label(): "a date like DD.MM.YYYY",
		s.Rules[5].Label(): "must not be empty",
	}
	for i := range s.Rules {
		r := &s.Rules[i]
		if want, ok := labels[r.Label()]; ok && r.Describe() != want {
			t.Errorf("%s: Describe = %q, want %q", r.Label(), r.Describe(), want)
		}
	}
	if s.Rules[5].Label() != "has id" || s.Rules[0].Label() != "id unique" {
		t.Fatal("labels")
	}
}

func TestParseRejects(t *testing.T) {
	bad := map[string]string{
		"empty":          `{"rules":[]}`,
		"unknown field":  `{"rules":[{"column":"a","type":"not_null","colour":"red"}]}`,
		"no column":      `{"rules":[{"type":"not_null"}]}`,
		"no type":        `{"rules":[{"column":"a"}]}`,
		"unknown type":   `{"rules":[{"column":"a","type":"positive"}]}`,
		"bad severity":   `{"rules":[{"column":"a","type":"not_null","severity":"fatal"}]}`,
		"bad regex":      `{"rules":[{"column":"a","type":"regex","pattern":"("}]}`,
		"no pattern":     `{"rules":[{"column":"a","type":"regex"}]}`,
		"empty range":    `{"rules":[{"column":"a","type":"range"}]}`,
		"inverted range": `{"rules":[{"column":"a","type":"range","min":5,"max":1}]}`,
		"empty enum":     `{"rules":[{"column":"a","type":"enum"}]}`,
		"no date format": `{"rules":[{"column":"a","type":"date_format"}]}`,
		"not json":       `rules:`,
	}
	for name, in := range bad {
		if _, err := Parse(strings.NewReader(in)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "r.json")
	if err := os.WriteFile(p, []byte(`{"rules":[{"column":"a","type":"not_null"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(p); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(filepath.Join(dir, "missing.json")); err == nil {
		t.Fatal("missing file accepted")
	}
	if err := os.WriteFile(p, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(p); err == nil || !strings.Contains(err.Error(), "r.json") {
		t.Fatalf("error should name the file: %v", err)
	}
}

func TestDescribeRanges(t *testing.T) {
	lo, hi := 1.0, 9.0
	cases := map[string]Rule{
		"between 1 and 9": {Type: Range, Min: &lo, Max: &hi},
		"at most 9":       {Type: Range, Max: &hi},
		"one of a, b":     {Type: Enum, Values: []string{"a", "b"}},
		"must match /x/":  {Type: Regex, Pattern: "x"},
	}
	for want, r := range cases {
		if got := r.Describe(); got != want {
			t.Errorf("Describe = %q, want %q", got, want)
		}
	}
}
