// Package csvsource prepares delimited text for streaming: it detects the
// field delimiter, tolerates a UTF-8 byte order mark and counts the bytes
// consumed so callers can report progress.
package csvsource

import (
	"bytes"
	"fmt"
	"math"
	"strings"
)

// Candidates are the delimiters DetectDelimiter chooses between, in order of
// preference when the evidence is tied.
var Candidates = []rune{',', ';', '\t', '|'}

// sniffLines is how many records of the sample are inspected.
const sniffLines = 50

// DetectDelimiter guesses the delimiter of a CSV sample. complete reports
// whether the sample holds the whole input; when it does not, a trailing
// line that may have been cut short is ignored. It returns ',' when no
// candidate fits better.
func DetectDelimiter(sample []byte, complete bool) rune {
	lines, tail := splitRecords(sample, sniffLines)
	if !complete && tail && len(lines) > 1 {
		lines = lines[:len(lines)-1]
	}
	best, bestScore := ',', 0.0
	for _, c := range Candidates {
		if s := score(lines, byte(c)); s > bestScore { // #nosec G115 -- the candidates are ASCII
			best, bestScore = c, s
		}
	}
	return best
}

// splitRecords splits up to max non-blank records at newlines outside
// quotes. tail reports whether the last record ran to the end of b without
// a newline.
func splitRecords(b []byte, max int) (lines [][]byte, tail bool) {
	inQuote := false
	start := 0
	for i := 0; i < len(b) && len(lines) < max; i++ {
		switch b[i] {
		case '"':
			inQuote = !inQuote
		case '\n':
			if inQuote {
				continue
			}
			if line := bytes.TrimRight(b[start:i], "\r"); len(bytes.TrimSpace(line)) > 0 {
				lines = append(lines, line)
			}
			start = i + 1
		}
	}
	if len(lines) < max && start < len(b) {
		if line := bytes.TrimRight(b[start:], "\r"); len(bytes.TrimSpace(line)) > 0 {
			lines = append(lines, line)
			tail = true
		}
	}
	return lines, tail
}

// countOutsideQuotes counts d in line, skipping quoted sections.
func countOutsideQuotes(line []byte, d byte) int {
	n, inQuote := 0, false
	for _, c := range line {
		switch {
		case c == '"':
			inQuote = !inQuote
		case c == d && !inQuote:
			n++
		}
	}
	return n
}

// score rates how well d splits the lines: mostly by how many lines share
// the most common non-zero field count, then slightly by that count.
func score(lines [][]byte, d byte) float64 {
	if len(lines) == 0 {
		return 0
	}
	freq := map[int]int{}
	for _, l := range lines {
		freq[countOutsideQuotes(l, d)]++
	}
	mode, modeN := 0, 0
	for k, v := range freq {
		if k > 0 && (v > modeN || (v == modeN && k > mode)) {
			mode, modeN = k, v
		}
	}
	if mode == 0 {
		return 0
	}
	consistency := float64(modeN) / float64(len(lines))
	return consistency*100 + math.Min(float64(mode), 20)/20
}

// DelimiterName returns a readable name for a delimiter.
func DelimiterName(d rune) string {
	switch d {
	case ',':
		return "comma"
	case ';':
		return "semicolon"
	case '\t':
		return "tab"
	case '|':
		return "pipe"
	}
	return fmt.Sprintf("%q", d)
}

// ParseDelimiter reads a -delimiter flag value. "auto" and "" return 0,
// which means detect.
func ParseDelimiter(s string) (rune, error) {
	switch strings.ToLower(s) {
	case "", "auto":
		return 0, nil
	case ",", "comma":
		return ',', nil
	case ";", "semicolon":
		return ';', nil
	case "\t", `\t`, "tab":
		return '\t', nil
	case "|", "pipe":
		return '|', nil
	}
	r := []rune(s)
	if len(r) == 1 && r[0] != '"' && r[0] != '\n' && r[0] != '\r' {
		return r[0], nil
	}
	return 0, fmt.Errorf("unknown delimiter %q (want auto, comma, semicolon, tab, pipe or one character)", s)
}
