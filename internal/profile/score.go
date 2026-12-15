package profile

import "math"

// Score rates a report from 0 to 100. Cell problems (missing, malformed
// and, at half weight, outlying values) take up to 70 points and row
// problems (duplicate, ragged and unparsable rows) up to 30. Each share is
// tripled before it is capped, so a file with a third of its cells empty
// loses all 70 points.
func Score(r *Report) float64 {
	if r.Rows == 0 || r.Cells == 0 {
		return 100
	}
	cellBad := float64(r.Missing) + 1.5*float64(r.Malformed) + 0.5*float64(r.Outliers)
	rowBad := float64(r.DuplicateRows + r.RaggedRows + r.ParseErrors)
	cell := math.Min(1, 3*cellBad/float64(r.Cells))
	row := math.Min(1, 3*rowBad/float64(r.Rows))
	s := 100 - 70*cell - 30*row
	return math.Round(math.Max(0, s)*10) / 10
}
