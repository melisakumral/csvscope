package csvsource

import (
	"bufio"
	"encoding/csv"
	"errors"
	"io"
	"sync/atomic"
)

// ErrUTF16 is returned for input that starts with a UTF-16 byte order mark.
var ErrUTF16 = errors.New("input is UTF-16; convert it to UTF-8 first")

// sniffSize is how much input is read ahead to detect the delimiter.
const sniffSize = 64 << 10

// Options configure Open.
type Options struct {
	// Delimiter forces the field delimiter; 0 detects it.
	Delimiter rune
	// Comment, when set, skips lines that start with it.
	Comment rune
}

// Reader streams records from delimited text. Quotes are parsed leniently
// and records may have any number of fields; callers decide what a short
// or long record means.
type Reader struct {
	csv       *csv.Reader
	count     *counter
	Delimiter rune
	BOM       bool
}

type counter struct {
	r io.Reader
	n atomic.Int64
}

func (c *counter) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n.Add(int64(n))
	return n, err
}

// Open wraps r. It reads ahead up to 64 KiB to detect the delimiter; the
// sample is not lost, the parser reads it from the same buffer.
func Open(r io.Reader, opt Options) (*Reader, error) {
	c := &counter{r: r}
	br := bufio.NewReaderSize(c, sniffSize)
	head, err := br.Peek(sniffSize)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	complete := err != nil
	out := &Reader{count: c}
	switch {
	case len(head) >= 3 && head[0] == 0xEF && head[1] == 0xBB && head[2] == 0xBF:
		out.BOM = true
		if _, err := br.Discard(3); err != nil {
			return nil, err
		}
		head, _ = br.Peek(br.Buffered())
	case len(head) >= 2 && (head[0] == 0xFF && head[1] == 0xFE || head[0] == 0xFE && head[1] == 0xFF):
		return nil, ErrUTF16
	}
	d := opt.Delimiter
	if d == 0 {
		d = DetectDelimiter(head, complete)
	}
	cr := csv.NewReader(br)
	cr.Comma = d
	cr.Comment = opt.Comment
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true
	cr.ReuseRecord = true
	out.csv, out.Delimiter = cr, d
	return out, nil
}

// Read returns the next record. The slice is reused by the next call and
// the strings of one record share a single allocation, so clone values
// that are kept to avoid pinning whole records in memory.
func (r *Reader) Read() ([]string, error) { return r.csv.Read() }

// Line reports the input line on which the last record read started.
func (r *Reader) Line() int {
	line, _ := r.csv.FieldPos(0)
	return line
}

// BytesRead reports how many bytes have been consumed from the input so
// far, including read-ahead. It is safe to call from another goroutine.
func (r *Reader) BytesRead() int64 { return r.count.n.Load() }
