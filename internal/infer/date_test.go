package infer

import (
	"testing"
	"time"
)

func layoutIndex(t *testing.T, layout string) int {
	t.Helper()
	for i, l := range Layouts {
		if l == layout {
			return i
		}
	}
	t.Fatalf("layout %q not listed", layout)
	return -1
}

func TestDateMaskAmbiguity(t *testing.T) {
	dm, md := layoutIndex(t, "02/01/2006"), layoutIndex(t, "01/02/2006")
	both := DateMask("05/03/2024")
	if both&(1<<dm) == 0 || both&(1<<md) == 0 {
		t.Fatalf("05/03/2024 should parse day-first and month-first, mask %b", both)
	}
	dayOnly := DateMask("25/03/2024")
	if dayOnly&(1<<dm) == 0 || dayOnly&(1<<md) != 0 {
		t.Fatalf("25/03/2024 should parse day-first only, mask %b", dayOnly)
	}
	if DateMask("2024-02-30") != 0 {
		t.Error("February 30 should not parse")
	}
	if DateMask("short") != 0 {
		t.Error("short strings are not dates")
	}
}

func TestParseDateAndDayNumber(t *testing.T) {
	i := layoutIndex(t, "2006-01-02")
	d, ok := ParseDate(" 2024-03-15 ", i)
	if !ok {
		t.Fatal("ParseDate failed")
	}
	n := DayNumber(d)
	if back := FromDayNumber(n); !back.Equal(d) {
		t.Fatalf("round trip %v != %v", back, d)
	}
	if DayNumber(time.Date(1970, 1, 2, 0, 0, 0, 0, time.UTC)) != 1 {
		t.Error("day number of 1970-01-02 should be 1")
	}
	if _, ok := ParseDate("2024-03-15", -1); ok {
		t.Error("negative layout index accepted")
	}
	if _, ok := ParseDate("2024-03-15", len(Layouts)); ok {
		t.Error("out of range layout index accepted")
	}
}

func TestEach(t *testing.T) {
	var got []int
	Each(0b10110, func(i int) { got = append(got, i) })
	if len(got) != 3 || got[0] != 1 || got[1] != 2 || got[2] != 4 {
		t.Fatalf("Each = %v", got)
	}
}

func TestLayoutConversion(t *testing.T) {
	human := map[string]string{
		"2006-01-02":          "YYYY-MM-DD",
		"02/01/2006":          "DD/MM/YYYY",
		"2006-01-02 15:04:05": "YYYY-MM-DD hh:mm:ss",
		"Jan 2, 2006":         "Mon D, YYYY",
		"2 January 2006":      "D Month YYYY",
	}
	for in, want := range human {
		if got := HumanLayout(in); got != want {
			t.Errorf("HumanLayout(%q) = %q, want %q", in, got, want)
		}
	}
	goLayouts := map[string]string{
		"YYYY-MM-DD":          "2006-01-02",
		"DD.MM.YYYY HH:mm:ss": "02.01.2006 15:04:05",
		"2006-01-02":          "2006-01-02",
	}
	for in, want := range goLayouts {
		if got := GoLayout(in); got != want {
			t.Errorf("GoLayout(%q) = %q, want %q", in, got, want)
		}
	}
}
