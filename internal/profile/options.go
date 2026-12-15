package profile

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/melisakumral/csvscope/internal/infer"
)

// Outlier methods.
const (
	OutlierIQR    = "iqr"
	OutlierZScore = "zscore"
)

// Options configure Run. The zero value is usable: Run fills defaults.
type Options struct {
	Delimiter rune // 0 detects
	NoHeader  bool
	Nulls     *infer.Nulls // nil means infer.DefaultNulls

	OutlierMethod string  // iqr (default) or zscore
	IQRFactor     float64 // fence distance in IQRs (default 1.5)
	ZThreshold    float64 // |z| above this is an outlier (default 3)

	// OnePass skips the second read even when the source can be reopened;
	// outliers are then estimated from samples.
	OnePass bool
	// MaxDupKeys caps the row hashes kept for duplicate detection; past it
	// new rows are no longer remembered and the count is approximate.
	MaxDupKeys int
	// MaxExact caps the distinct values counted exactly per column before
	// switching to the HyperLogLog estimate.
	MaxExact     int
	MatrixBins   int // default 160
	HistBins     int // default 24
	SampleSize   int // numeric values sampled per column, default 2048
	TopK         int // most common values reported, default 12
	ProblemLimit int // example rows kept per problem kind, default 50
	Seed         uint64

	// Progress, when set, is called every ProgressEvery rows and at the
	// end of each pass with the rows and bytes read so far.
	Progress      func(pass int, rows, bytes int64)
	ProgressEvery int64
}

func (o Options) withDefaults() Options {
	if o.Nulls == nil {
		n := infer.NewNulls(infer.DefaultNulls)
		o.Nulls = &n
	}
	if o.OutlierMethod == "" {
		o.OutlierMethod = OutlierIQR
	}
	if o.IQRFactor <= 0 {
		o.IQRFactor = 1.5
	}
	if o.ZThreshold <= 0 {
		o.ZThreshold = 3
	}
	if o.MaxDupKeys <= 0 {
		o.MaxDupKeys = 2_000_000
	}
	if o.MaxExact <= 0 {
		o.MaxExact = 16384
	}
	if o.MatrixBins <= 0 {
		o.MatrixBins = 160
	}
	if o.HistBins <= 0 {
		o.HistBins = 24
	}
	if o.SampleSize <= 0 {
		o.SampleSize = 2048
	}
	if o.TopK <= 0 {
		o.TopK = 12
	}
	if o.ProblemLimit <= 0 {
		o.ProblemLimit = 50
	}
	if o.ProgressEvery <= 0 {
		o.ProgressEvery = 50_000
	}
	return o
}

// CheckOutlierMethod validates an outlier method name.
func CheckOutlierMethod(m string) error {
	switch strings.ToLower(m) {
	case "", OutlierIQR, OutlierZScore:
		return nil
	}
	return fmt.Errorf("unknown outlier method %q (want iqr or zscore)", m)
}

// Source is the input to profile.
type Source struct {
	Name string
	Size int64 // bytes, 0 when unknown
	// Open returns a fresh reader positioned at the start.
	Open func() (io.ReadCloser, error)
	// Rewind reports whether Open may be called more than once.
	Rewind bool
}

// FileSource reads a file; it can be read twice.
func FileSource(path string) (Source, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return Source{}, err
	}
	if fi.IsDir() {
		return Source{}, fmt.Errorf("%s is a directory", path)
	}
	return Source{
		Name:   path,
		Size:   fi.Size(),
		Open:   func() (io.ReadCloser, error) { return os.Open(path) }, // #nosec G304 -- the user names the file to profile
		Rewind: true,
	}, nil
}

// ReaderSource reads r once, for standard input and pipes.
func ReaderSource(name string, r io.Reader) Source {
	used := false
	return Source{
		Name: name,
		Open: func() (io.ReadCloser, error) {
			if used {
				return nil, fmt.Errorf("%s can only be read once", name)
			}
			used = true
			return io.NopCloser(r), nil
		},
	}
}
