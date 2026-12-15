package csvsource

import "testing"

func TestDetectDelimiter(t *testing.T) {
	cases := []struct {
		name     string
		in       string
		complete bool
		want     rune
	}{
		{"comma", "a,b,c\n1,2,3\n4,5,6\n", true, ','},
		{"semicolon", "a;b;c\n1;2,5;3\n4;5,1;6\n", true, ';'},
		{"tab", "a\tb\tc\n1\t2\t3\n", true, '\t'},
		{"pipe", "a|b|c\n1|2|3\n", true, '|'},
		{"quoted commas do not count", "name;note\n\"Doe, Jane\";\"a, b, c\"\n\"Roe, Rick\";x\n", true, ';'},
		{"quoted newline", "a,b\n\"line one\nline two\",2\n3,4\n", true, ','},
		{"single column", "id\n1\n2\n", true, ','},
		{"empty", "", true, ','},
		{"crlf", "a;b\r\n1;2\r\n", true, ';'},
		{"cut tail ignored", "a|b|c\n1|2|3\n4|5|6\n7,8,9,1,2,3,4", false, '|'},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := DetectDelimiter([]byte(c.in), c.complete); got != c.want {
				t.Fatalf("DetectDelimiter = %q, want %q", got, c.want)
			}
		})
	}
}

func TestParseDelimiter(t *testing.T) {
	good := map[string]rune{"": 0, "auto": 0, "comma": ',', ";": ';', "TAB": '\t', `\t`: '\t', "pipe": '|', ":": ':'}
	for in, want := range good {
		got, err := ParseDelimiter(in)
		if err != nil || got != want {
			t.Errorf("ParseDelimiter(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{`"`, "ab", "\n"} {
		if _, err := ParseDelimiter(in); err == nil {
			t.Errorf("ParseDelimiter(%q) accepted", in)
		}
	}
}

func TestDelimiterName(t *testing.T) {
	for d, want := range map[rune]string{',': "comma", ';': "semicolon", '\t': "tab", '|': "pipe", ':': "':'"} {
		if got := DelimiterName(d); got != want {
			t.Errorf("DelimiterName(%q) = %q, want %q", d, got, want)
		}
	}
}
