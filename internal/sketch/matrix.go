package sketch

// MatrixBin is a run of consecutive rows and, per column, how many of them
// were flagged.
type MatrixBin struct {
	Start int64   `json:"start"`
	Rows  int64   `json:"rows"`
	Hits  []int64 `json:"hits"`
}

// Matrix aggregates per-row column flags (for example missing cells) into
// at most a fixed number of row bins. When the rows outgrow the bins,
// neighbouring bins merge and the bin size doubles, so memory does not
// depend on the number of rows and the summary can be drawn for any file.
type Matrix struct {
	cols int
	max  int
	size int64
	rows int64
	bins []MatrixBin
}

// NewMatrix returns a matrix for cols columns and at most maxBins bins
// (rounded up to an even number, at least 2).
func NewMatrix(cols, maxBins int) *Matrix {
	if maxBins < 2 {
		maxBins = 2
	}
	if maxBins%2 == 1 {
		maxBins++
	}
	return &Matrix{cols: cols, max: maxBins, size: 1}
}

// Add records one row; hits lists the flagged column indexes.
func (m *Matrix) Add(hits []int) {
	idx := m.rows / m.size
	if idx >= int64(m.max) {
		m.compact()
		idx = m.rows / m.size
	}
	for int64(len(m.bins)) <= idx {
		m.bins = append(m.bins, MatrixBin{Start: int64(len(m.bins)) * m.size, Hits: make([]int64, m.cols)})
	}
	b := &m.bins[idx]
	b.Rows++
	for _, c := range hits {
		if c >= 0 && c < m.cols {
			b.Hits[c]++
		}
	}
	m.rows++
}

// compact merges bin pairs and doubles the bin size.
func (m *Matrix) compact() {
	n := (len(m.bins) + 1) / 2
	for i := 0; i < n; i++ {
		a := m.bins[2*i]
		if 2*i+1 < len(m.bins) {
			b := m.bins[2*i+1]
			a.Rows += b.Rows
			for c := range a.Hits {
				a.Hits[c] += b.Hits[c]
			}
		}
		a.Start = int64(i) * m.size * 2
		m.bins[i] = a
	}
	m.bins = m.bins[:n]
	m.size *= 2
}

// Bins returns the bins in row order. The slice is shared.
func (m *Matrix) Bins() []MatrixBin { return m.bins }

// BinSize is the number of rows per bin (the last bin may hold fewer).
func (m *Matrix) BinSize() int64 { return m.size }

// Rows is the number of rows added.
func (m *Matrix) Rows() int64 { return m.rows }

// Totals sums the hits per column.
func (m *Matrix) Totals() []int64 {
	out := make([]int64, m.cols)
	for _, b := range m.bins {
		for c, h := range b.Hits {
			out[c] += h
		}
	}
	return out
}
