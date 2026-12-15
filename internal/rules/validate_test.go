package rules

import (
	"context"
	"strings"
	"testing"
)

const data = `id,email,age,plan,day
1,a@example.com,30,free,01.02.2024
2,b@example.org,17,pro,2024-02-02
2,,abc,gold,03.02.2024
4,d@example.com,130,PRO,
`

func mustParse(t *testing.T, js string) *Set {
	t.Helper()
	s, err := Parse(strings.NewReader(js))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func byLabel(t *testing.T, r *Result, label string) RuleResult {
	t.Helper()
	for _, x := range r.Rules {
		if x.Label == label {
			return x
		}
	}
	t.Fatalf("no rule %q", label)
	return RuleResult{}
}

func TestValidate(t *testing.T) {
	set := mustParse(t, `{"rules":[
		{"column":"id","type":"unique"},
		{"column":"email","type":"not_null"},
		{"column":"email","type":"regex","pattern":"@example\\.com$"},
		{"column":"age","type":"range","min":18,"max":120},
		{"column":"plan","type":"enum","values":["free","pro"]},
		{"name":"plan any case","column":"plan","type":"enum","values":["free","pro"],"case_insensitive":true},
		{"column":"day","type":"date_format","format":"DD.MM.YYYY","severity":"warn"}
	]}`)
	res, err := Validate(context.Background(), strings.NewReader(data), set, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Rows != 4 || !res.Failed {
		t.Fatalf("rows %d failed %v", res.Rows, res.Failed)
	}
	want := map[string]int64{
		"id unique": 1, "email not_null": 1, "email regex": 1, "age range": 3,
		"plan enum": 2, "plan any case": 1, "day date_format": 1,
	}
	for label, n := range want {
		if got := byLabel(t, res, label); got.Violations != n {
			t.Errorf("%s: %d violations, want %d (%+v)", label, got.Violations, n, got.Examples)
		}
	}
	u := byLabel(t, res, "id unique")
	if u.Examples[0].Row != 3 || u.Examples[0].Detail != "repeats row 2" || u.Examples[0].Line != 4 {
		t.Fatalf("unique example %+v", u.Examples[0])
	}
	age := byLabel(t, res, "age range")
	details := []string{age.Examples[0].Detail, age.Examples[1].Detail, age.Examples[2].Detail}
	if details[0] != "below 18" || details[1] != "not a number" || details[2] != "above 120" {
		t.Fatalf("age details %q", details)
	}
	// Empty values are left to not_null: the regex checked three emails.
	if byLabel(t, res, "email regex").Checked != 3 {
		t.Fatal("regex should skip the empty email")
	}
	if len(u.Strip) == 0 {
		t.Fatal("strip missing")
	}
	if res.Violations != 10 {
		t.Fatalf("total %d", res.Violations)
	}
}

func TestValidateWarnOnlyPasses(t *testing.T) {
	set := mustParse(t, `{"rules":[{"column":"day","type":"date_format","format":"DD.MM.YYYY","severity":"warn"}]}`)
	res, err := Validate(context.Background(), strings.NewReader(data), set, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Failed || res.Violations != 1 {
		t.Fatalf("failed %v violations %d", res.Failed, res.Violations)
	}
}

func TestValidateErrors(t *testing.T) {
	set := mustParse(t, `{"rules":[{"column":"nope","type":"not_null"}]}`)
	if _, err := Validate(context.Background(), strings.NewReader(data), set, Options{}); err == nil || !strings.Contains(err.Error(), "nope") {
		t.Fatalf("missing column: %v", err)
	}
	if _, err := Validate(context.Background(), strings.NewReader(""), set, Options{}); err == nil {
		t.Fatal("empty input accepted")
	}
}

func TestValidateNoHeaderAndLimits(t *testing.T) {
	set := mustParse(t, `{"rules":[{"column":"column_1","type":"range","max":1}]}`)
	var b strings.Builder
	for i := 0; i < 100; i++ {
		b.WriteString("5;x\n")
	}
	var progress int
	res, err := Validate(context.Background(), strings.NewReader(b.String()), set, Options{
		NoHeader: true, MaxExamples: 3, Bins: 4, Progress: func(int64, int64) { progress++ },
	})
	if err != nil {
		t.Fatal(err)
	}
	r := res.Rules[0]
	if r.Violations != 100 || len(r.Examples) != 3 || len(r.Strip) > 4 || progress != 1 {
		t.Fatalf("violations %d examples %d strip %v progress %d", r.Violations, len(r.Examples), r.Strip, progress)
	}
}

func TestValidateUniqueCap(t *testing.T) {
	set := mustParse(t, `{"rules":[{"column":"v","type":"unique"}]}`)
	res, err := Validate(context.Background(), strings.NewReader("v\na\nb\nc\nc\na\n"), set, Options{MaxKeys: 2})
	if err != nil {
		t.Fatal(err)
	}
	r := res.Rules[0]
	// c was never remembered, so only the repeated a is found.
	if r.Violations != 1 || !r.Approximate {
		t.Fatalf("violations %d approximate %v", r.Violations, r.Approximate)
	}
}
