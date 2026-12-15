package infer

import "testing"

func tally(values ...string) *Tally {
	var t Tally
	for _, v := range values {
		k, m := Classify(v)
		t.Add(k, m)
	}
	return &t
}

func TestDecide(t *testing.T) {
	cases := []struct {
		name   string
		values []string
		kind   Kind
		valid  int64
	}{
		{"ints with a typo", []string{"1", "2", "3", "x"}, Int, 3},
		{"ints and floats widen", []string{"1", "2.5", "3"}, Float, 3},
		{"mostly text", []string{"a", "b", "1"}, String, 3},
		{"booleans", []string{"yes", "no", "true", ""}, Bool, 3},
		{"emails", []string{"a@example.com", "b@example.com", "nope"}, Email, 2},
		{"empty column", []string{"", ""}, String, 0},
		{"exactly half", []string{"1", "a"}, Int, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := tally(c.values...).Decide()
			if d.Kind != c.kind || d.Valid != c.valid {
				t.Fatalf("Decide = %+v, want %v with %d valid", d, c.kind, c.valid)
			}
		})
	}
}

func TestDecideDominantDateLayout(t *testing.T) {
	d := tally("2024-01-05", "2024-02-11", "2024-03-09", "09/03/2024", "2024-13-01").Decide()
	if d.Kind != Date || Layouts[d.Layout] != "2006-01-02" || d.Valid != 3 {
		t.Fatalf("Decide = %+v", d)
	}
	if d.Matches("09/03/2024") || !d.Matches("2024-12-31") {
		t.Fatal("Matches should accept the dominant layout only")
	}
	if got := d.Expect(); got != "a date like YYYY-MM-DD" {
		t.Fatalf("Expect = %q", got)
	}
}

func TestDecideDayFirstWins(t *testing.T) {
	// 05/03 parses both ways; 25/03 and 31/12 only day-first.
	d := tally("05/03/2024", "25/03/2024", "31/12/2023").Decide()
	if d.Kind != Date || Layouts[d.Layout] != "02/01/2006" || d.Valid != 3 {
		t.Fatalf("Decide = %+v", d)
	}
}

func TestMatches(t *testing.T) {
	cases := []struct {
		d    Decision
		v    string
		want bool
	}{
		{Decision{Kind: Int}, " 12 ", true},
		{Decision{Kind: Int}, "1.5", false},
		{Decision{Kind: Float}, "7", true},
		{Decision{Kind: Float}, "seven", false},
		{Decision{Kind: Bool}, "No", true},
		{Decision{Kind: Bool}, "1", false},
		{Decision{Kind: Email}, "a@example.com", true},
		{Decision{Kind: Email}, "a@example", false},
		{Decision{Kind: String}, "anything", true},
		{Decision{Kind: Missing}, "x", false},
	}
	for _, c := range cases {
		if got := c.d.Matches(c.v); got != c.want {
			t.Errorf("%v.Matches(%q) = %v, want %v", c.d.Kind, c.v, got, c.want)
		}
	}
	for _, k := range []Kind{Int, Float, Bool, Email, String} {
		if (Decision{Kind: k}).Expect() == "" {
			t.Errorf("no Expect text for %v", k)
		}
	}
}
