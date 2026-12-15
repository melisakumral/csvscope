// Package rules loads data quality rules from JSON and checks a CSV
// stream against them.
package rules

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	"github.com/melisakumral/csvscope/internal/infer"
)

// Rule types.
const (
	NotNull    = "not_null"
	Unique     = "unique"
	Regex      = "regex"
	Range      = "range"
	Enum       = "enum"
	DateFormat = "date_format"
)

// Severities. A rule with severity warn is reported but does not fail
// validation.
const (
	SeverityError = "error"
	SeverityWarn  = "warn"
)

// Rule is one check on one column.
type Rule struct {
	Name     string `json:"name,omitempty"`
	Column   string `json:"column"`
	Type     string `json:"type"`
	Severity string `json:"severity,omitempty"`

	Pattern         string   `json:"pattern,omitempty"`          // regex
	Min             *float64 `json:"min,omitempty"`              // range
	Max             *float64 `json:"max,omitempty"`              // range
	Values          []string `json:"values,omitempty"`           // enum
	CaseInsensitive bool     `json:"case_insensitive,omitempty"` // enum
	Format          string   `json:"format,omitempty"`           // date_format: YYYY-MM-DD or a Go layout

	re     *regexp.Regexp
	enum   map[string]struct{}
	layout string
}

// Set is a rules file.
type Set struct {
	Rules []Rule `json:"rules"`
}

// Load reads and checks a rules file.
func Load(path string) (*Set, error) {
	f, err := os.Open(path) // #nosec G304 -- the user names the rules file
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	s, err := Parse(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return s, nil
}

// Parse reads and checks rules from JSON. Unknown fields are rejected so
// a typo in a key does not silently disable a check.
func Parse(r io.Reader) (*Set, error) {
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	var s Set
	if err := dec.Decode(&s); err != nil {
		return nil, fmt.Errorf("rules: %w", err)
	}
	if len(s.Rules) == 0 {
		return nil, errors.New("rules: no rules defined")
	}
	for i := range s.Rules {
		if err := s.Rules[i].compile(); err != nil {
			return nil, fmt.Errorf("rule %d (%s): %w", i+1, s.Rules[i].Label(), err)
		}
	}
	return &s, nil
}

func (r *Rule) compile() error {
	if strings.TrimSpace(r.Column) == "" {
		return errors.New("column is required")
	}
	switch r.Severity {
	case "":
		r.Severity = SeverityError
	case SeverityError, SeverityWarn:
	default:
		return fmt.Errorf("severity %q (want error or warn)", r.Severity)
	}
	switch r.Type {
	case NotNull, Unique:
	case Regex:
		if r.Pattern == "" {
			return errors.New("regex needs a pattern")
		}
		re, err := regexp.Compile(r.Pattern)
		if err != nil {
			return err
		}
		r.re = re
	case Range:
		if r.Min == nil && r.Max == nil {
			return errors.New("range needs min, max or both")
		}
		if r.Min != nil && r.Max != nil && *r.Min > *r.Max {
			return errors.New("range min is above max")
		}
	case Enum:
		if len(r.Values) == 0 {
			return errors.New("enum needs values")
		}
		r.enum = map[string]struct{}{}
		for _, v := range r.Values {
			r.enum[r.fold(v)] = struct{}{}
		}
	case DateFormat:
		if r.Format == "" {
			return errors.New("date_format needs a format")
		}
		r.layout = infer.GoLayout(r.Format)
	case "":
		return errors.New("type is required")
	default:
		return fmt.Errorf("unknown type %q (want not_null, unique, regex, range, enum or date_format)", r.Type)
	}
	return nil
}

func (r *Rule) fold(v string) string {
	v = strings.TrimSpace(v)
	if r.CaseInsensitive {
		return strings.ToLower(v)
	}
	return v
}

// Label names the rule: its name, or column and type.
func (r *Rule) Label() string {
	if r.Name != "" {
		return r.Name
	}
	return r.Column + " " + r.Type
}

// Describe explains what the rule requires.
func (r *Rule) Describe() string {
	switch r.Type {
	case NotNull:
		return "must not be empty"
	case Unique:
		return "values must not repeat"
	case Regex:
		return "must match /" + r.Pattern + "/"
	case Range:
		switch {
		case r.Min != nil && r.Max != nil:
			return fmt.Sprintf("between %g and %g", *r.Min, *r.Max)
		case r.Min != nil:
			return fmt.Sprintf("at least %g", *r.Min)
		default:
			return fmt.Sprintf("at most %g", *r.Max)
		}
	case Enum:
		return "one of " + strings.Join(r.Values, ", ")
	case DateFormat:
		return "a date like " + infer.HumanLayout(r.layout)
	}
	return r.Type
}
