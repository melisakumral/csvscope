package infer

import "testing"

func TestClassify(t *testing.T) {
	cases := map[string]Kind{
		"":                       Missing,
		"   ":                    Missing,
		"42":                     Int,
		"-7":                     Int,
		"+3":                     Int,
		"00123":                  Int,
		"3.14":                   Float,
		"-0.5e3":                 Float,
		".5":                     Float,
		"1234567890123456789012": Float,
		"inf":                    String,
		"NaN":                    String,
		"0x1p-2":                 String,
		"true":                   Bool,
		"No":                     Bool,
		"YES":                    Bool,
		"2024-03-15":             Date,
		"15/03/2024":             Date,
		"2024-03-15T10:20:30Z":   Date,
		"Mar 5, 2024":            Date,
		"ada@example.com":        Email,
		"  ada@example.com ":     Email,
		"hello world":            String,
		"-":                      String,
		"2024-13-45":             String,
		"12a":                    String,
	}
	for in, want := range cases {
		if got, _ := Classify(in); got != want {
			t.Errorf("Classify(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestIsEmail(t *testing.T) {
	good := []string{"ada@example.com", "first.last+tag@mail.example.com", "x_y@sub-domain.example.org"}
	bad := []string{"", "@example.com", "ada@", "ada", "ada@example", "ada@@example.com", "a da@example.com",
		"ada@example.c", "ada@example.123", ".ada@example.com", "ada.@example.com", "a..da@example.com",
		"ada@-example.com", "ada@example..com", "ada@exa_mple.com", "<ada@example.com>"}
	for _, s := range good {
		if !IsEmail(s) {
			t.Errorf("IsEmail(%q) = false", s)
		}
	}
	for _, s := range bad {
		if IsEmail(s) {
			t.Errorf("IsEmail(%q) = true", s)
		}
	}
}

func TestNumber(t *testing.T) {
	if x, ok := Number(" 12.5 "); !ok || x != 12.5 {
		t.Fatalf("Number = %v, %v", x, ok)
	}
	for _, s := range []string{"", "abc", "inf", "1,5"} {
		if _, ok := Number(s); ok {
			t.Errorf("Number(%q) accepted", s)
		}
	}
}

func TestKindNames(t *testing.T) {
	for k := Missing; k < NumKinds; k++ {
		back, ok := ParseKind(k.String())
		if !ok || back != k {
			t.Errorf("round trip of %v failed", k)
		}
	}
	if Kind(99).String() != "unknown" {
		t.Error("out of range kind should be unknown")
	}
	if _, ok := ParseKind("blob"); ok {
		t.Error("ParseKind accepted an unknown name")
	}
	if !Date.Numeric() || String.Numeric() {
		t.Error("Numeric is wrong")
	}
	b, _ := Email.MarshalText()
	if string(b) != "email" {
		t.Errorf("MarshalText = %s", b)
	}
}

func TestNulls(t *testing.T) {
	n := NewNulls(DefaultNulls)
	for _, v := range []string{"", "  ", "NA", "n/a", "NULL", " None ", "-", "#N/A"} {
		if !n.IsMissing(v) {
			t.Errorf("IsMissing(%q) = false", v)
		}
	}
	for _, v := range []string{"0", "nah", "-1", "national"} {
		if n.IsMissing(v) {
			t.Errorf("IsMissing(%q) = true", v)
		}
	}
	blank := NewNulls(ParseNullList("blank-only"))
	if blank.IsMissing("NA") || !blank.IsMissing(" ") {
		t.Error("blank-only list should only treat blank cells as missing")
	}
	custom := ParseNullList("default, unknown ,")
	if len(custom) != len(DefaultNulls)+1 || custom[len(custom)-1] != "unknown" {
		t.Errorf("ParseNullList = %q", custom)
	}
}
