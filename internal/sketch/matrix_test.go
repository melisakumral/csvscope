package sketch

import "testing"

func TestMatrixCompacts(t *testing.T) {
	m := NewMatrix(2, 4)
	for i := 0; i < 10; i++ {
		var hits []int
		if i%2 == 0 {
			hits = append(hits, 0)
		}
		if i >= 8 {
			hits = append(hits, 1)
		}
		m.Add(hits)
	}
	// 10 rows into at most 4 bins: size 4, bins of 4, 4, 2.
	if m.BinSize() != 4 || len(m.Bins()) != 3 || m.Rows() != 10 {
		t.Fatalf("size %d bins %d rows %d", m.BinSize(), len(m.Bins()), m.Rows())
	}
	b := m.Bins()
	if b[0].Start != 0 || b[1].Start != 4 || b[2].Start != 8 || b[2].Rows != 2 {
		t.Fatalf("bins %+v", b)
	}
	if b[0].Hits[0] != 2 || b[2].Hits[1] != 2 {
		t.Fatalf("hits %+v", b)
	}
	tot := m.Totals()
	if tot[0] != 5 || tot[1] != 2 {
		t.Fatalf("totals %v", tot)
	}
}

func TestMatrixManyRowsBounded(t *testing.T) {
	m := NewMatrix(1, 7) // rounded up to 8
	for i := 0; i < 100000; i++ {
		m.Add([]int{0, 5, -1})
	}
	if len(m.Bins()) > 8 {
		t.Fatalf("%d bins", len(m.Bins()))
	}
	var rows int64
	for _, b := range m.Bins() {
		rows += b.Rows
		if b.Hits[0] != b.Rows {
			t.Fatal("every row was flagged")
		}
	}
	if rows != 100000 {
		t.Fatalf("rows %d", rows)
	}
	if NewMatrix(1, 0).max != 2 {
		t.Fatal("minimum of two bins")
	}
}
