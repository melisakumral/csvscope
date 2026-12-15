package infer

import (
	"strconv"
	"strings"
)

// Kind is the type of a value or a column.
type Kind uint8

// The kinds, from missing to the catch-all string.
const (
	Missing Kind = iota
	Bool
	Int
	Float
	Date
	Email
	String
	// NumKinds is the number of kinds.
	NumKinds
)

var kindNames = [NumKinds]string{"missing", "bool", "int", "float", "date", "email", "string"}

func (k Kind) String() string {
	if k < NumKinds {
		return kindNames[k]
	}
	return "unknown"
}

// MarshalText writes the kind name.
func (k Kind) MarshalText() ([]byte, error) { return []byte(k.String()), nil }

// ParseKind reads a kind name.
func ParseKind(s string) (Kind, bool) {
	for i, n := range kindNames {
		if n == s {
			return Kind(i), true
		}
	}
	return 0, false
}

// Numeric reports whether values of k are ordered numbers (dates count as
// day numbers).
func (k Kind) Numeric() bool { return k == Int || k == Float || k == Date }

// Classify returns the most specific kind of a value and, for dates, the
// set of layouts (bit i for Layouts[i]) it parses with. Surrounding space
// is ignored; a blank value is Missing. Null tokens are not recognised
// here, see Nulls.
func Classify(v string) (Kind, uint32) {
	t := strings.TrimSpace(v)
	if t == "" {
		return Missing, 0
	}
	if isBool(t) {
		return Bool, 0
	}
	if c := t[0]; c >= '0' && c <= '9' || c == '-' || c == '+' || c == '.' {
		if isInt(t) {
			return Int, 0
		}
		if isFloat(t) {
			return Float, 0
		}
	}
	if m := DateMask(t); m != 0 {
		return Date, m
	}
	if IsEmail(t) {
		return Email, 0
	}
	return String, 0
}

func isBool(t string) bool {
	if len(t) < 2 || len(t) > 5 {
		return false
	}
	switch strings.ToLower(t) {
	case "true", "false", "yes", "no":
		return true
	}
	return false
}

// isInt accepts an optional sign and up to 18 digits, so every accepted
// value fits an int64.
func isInt(t string) bool {
	if t[0] == '-' || t[0] == '+' {
		t = t[1:]
	}
	if t == "" || len(t) > 18 {
		return false
	}
	for i := 0; i < len(t); i++ {
		if t[i] < '0' || t[i] > '9' {
			return false
		}
	}
	return true
}

// isFloat accepts decimal notation with an optional exponent; it rejects
// the words strconv also understands (inf, nan) and hexadecimal floats.
func isFloat(t string) bool {
	digits := 0
	for i := 0; i < len(t); i++ {
		switch c := t[i]; {
		case c >= '0' && c <= '9':
			digits++
		case c == '-' || c == '+':
			if i > 0 && t[i-1] != 'e' && t[i-1] != 'E' {
				return false
			}
		case c == '.' || c == 'e' || c == 'E':
		default:
			return false
		}
	}
	if digits == 0 {
		return false
	}
	_, err := strconv.ParseFloat(t, 64)
	return err == nil
}

// Number parses an int or float value.
func Number(v string) (float64, bool) {
	t := strings.TrimSpace(v)
	if t == "" || (!isInt(t) && !isFloat(t)) {
		return 0, false
	}
	x, err := strconv.ParseFloat(t, 64)
	return x, err == nil
}

// IsEmail is a pragmatic address check: one @, a local part without
// spaces or leading, trailing or doubled dots, and a dotted domain whose
// last label is at least two letters.
func IsEmail(s string) bool {
	at := strings.IndexByte(s, '@')
	if at <= 0 || at != strings.LastIndexByte(s, '@') || at == len(s)-1 {
		return false
	}
	if strings.ContainsAny(s, " \t,;:<>()[]\\\"") {
		return false
	}
	local, domain := s[:at], s[at+1:]
	if len(local) > 64 || local[0] == '.' || local[len(local)-1] == '.' || strings.Contains(local, "..") {
		return false
	}
	if strings.IndexByte(domain, '.') < 0 || strings.HasSuffix(domain, ".") {
		return false
	}
	rest, tld := domain, ""
	for rest != "" || tld == "" {
		l := rest
		if i := strings.IndexByte(rest, '.'); i >= 0 {
			l, rest = rest[:i], rest[i+1:]
		} else {
			rest = ""
		}
		if l == "" || l[0] == '-' || l[len(l)-1] == '-' {
			return false
		}
		for i := 0; i < len(l); i++ {
			c := l[i]
			if !isLetter(c) && !isDigit(c) && c != '-' {
				return false
			}
		}
		tld = l
	}
	if len(tld) < 2 {
		return false
	}
	for i := 0; i < len(tld); i++ {
		if !isLetter(tld[i]) {
			return false
		}
	}
	return true
}

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

func isDigit(c byte) bool { return c >= '0' && c <= '9' }
