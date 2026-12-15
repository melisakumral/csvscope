// Package profile streams a CSV file once (twice when the input can be
// read again) and builds a data quality report in constant memory: column
// types, missing, malformed and outlying values, duplicate and ragged rows,
// a binned missing-value matrix and per-column histograms.
package profile

import (
	"time"

	"github.com/melisakumral/csvscope/internal/sketch"
)

// Problem kinds.
const (
	KindMissing   = "missing"
	KindMalformed = "malformed"
	KindOutlier   = "outlier"
	KindDuplicate = "duplicate"
	KindRagged    = "ragged"
	KindParse     = "parse"
)

// ProblemKinds lists the kinds in display order.
var ProblemKinds = []string{KindMalformed, KindOutlier, KindMissing, KindDuplicate, KindRagged, KindParse}

// Report is the result of profiling one file.
type Report struct {
	File      string `json:"file"`
	Size      int64  `json:"size_bytes"`
	Delimiter string `json:"delimiter"`
	BOM       bool   `json:"bom"`
	Header    bool   `json:"header"`

	Rows             int64 `json:"rows"`
	Cells            int64 `json:"cells"`
	Missing          int64 `json:"missing_cells"`
	Malformed        int64 `json:"malformed_cells"`
	Outliers         int64 `json:"outlier_cells"`
	DuplicateRows    int64 `json:"duplicate_rows"`
	DuplicatesApprox bool  `json:"duplicates_approximate"`
	RaggedRows       int64 `json:"ragged_rows"`
	ParseErrors      int64 `json:"parse_errors"`

	// Passes is 2 when outliers and malformed rows were found exactly in
	// a second read, 1 when they were estimated from samples.
	Passes        int    `json:"passes"`
	OutlierMethod string `json:"outlier_method"`
	// Score summarises quality from 0 (unusable) to 100 (clean).
	Score float64 `json:"score"`

	Columns       []Column         `json:"columns"`
	Matrix        Matrix           `json:"matrix"`
	Problems      []Problem        `json:"problems"`
	ProblemCounts map[string]int64 `json:"problem_counts"`

	DurationMS int64     `json:"duration_ms"`
	ScannedAt  time.Time `json:"scanned_at"`
}

// Matrix is the missing-value matrix: rows grouped into bins, each bin
// holding the missing count per column.
type Matrix struct {
	BinSize int64              `json:"bin_size"`
	Bins    []sketch.MatrixBin `json:"bins"`
}

// Column describes one column.
type Column struct {
	Index  int    `json:"index"`
	Name   string `json:"name"`
	Type   string `json:"type"`
	Layout string `json:"date_layout,omitempty"`

	Filled            int64 `json:"filled"`
	Missing           int64 `json:"missing"`
	Malformed         int64 `json:"malformed"`
	Outliers          int64 `json:"outliers"`
	OutliersEstimated bool  `json:"outliers_estimated,omitempty"`

	Distinct       int64 `json:"distinct"`
	DistinctApprox bool  `json:"distinct_approximate,omitempty"`
	// Unique is set when every filled value is different (known exactly).
	Unique bool `json:"unique"`

	Kinds  map[string]int64 `json:"kinds"`
	Stats  *Stats           `json:"stats,omitempty"`
	MinLen int              `json:"min_length"`
	MaxLen int              `json:"max_length"`

	Top       []ValueCount `json:"top"`
	TopApprox bool         `json:"top_approximate,omitempty"`
	Hist      Hist         `json:"histogram"`
	// Examples are a few values that do not fit the column type.
	Examples []string `json:"malformed_examples,omitempty"`
}

// Stats summarise a numeric or date column. Dates are in days since
// 1970-01-01 UTC.
type Stats struct {
	Min        float64 `json:"min"`
	Max        float64 `json:"max"`
	Mean       float64 `json:"mean"`
	StdDev     float64 `json:"stddev"`
	P25        float64 `json:"p25"`
	P50        float64 `json:"p50"`
	P75        float64 `json:"p75"`
	LowerFence float64 `json:"lower_fence"`
	UpperFence float64 `json:"upper_fence"`
}

// ValueCount is a value and how often it occurs.
type ValueCount struct {
	Value string `json:"value"`
	Count int64  `json:"count"`
}

// Hist is a column histogram: equal-width bins over [Lo, Hi] for numeric
// and date columns, the most common values (Labels) for the others.
type Hist struct {
	Kind      string   `json:"kind"` // numeric or categorical
	Lo        float64  `json:"lo"`
	Hi        float64  `json:"hi"`
	Counts    []int64  `json:"counts"`
	Labels    []string `json:"labels,omitempty"`
	Estimated bool     `json:"estimated,omitempty"`
}

// Problem is one row-level finding.
type Problem struct {
	Row    int64    `json:"row"`  // 1-based data row, header excluded
	Line   int      `json:"line"` // input line where the record starts
	Kind   string   `json:"kind"`
	Column string   `json:"column,omitempty"`
	Value  string   `json:"value,omitempty"`
	Detail string   `json:"detail"`
	Record []string `json:"record,omitempty"`
}
