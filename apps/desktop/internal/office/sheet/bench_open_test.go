package sheet

import (
	"fmt"
	"strings"
	"testing"
)

// bigWorkbook returns the XLSX bytes of a sheet of 100,000 cells: 3,400 rows of 30 numbers, or, with
// formulas, 50,000 numbers and 50,000 formulas that depend on them.
func bigWorkbook(b testing.TB, formulas bool) []byte {
	b.Helper()
	s := newBlank(b)
	var ops []Op
	if formulas {
		var sb strings.Builder
		for r := 0; r < 50000; r++ {
			fmt.Fprintf(&sb, "%d\n", r)
		}
		ops = append(ops, Op{Op: "paste", Row: 0, Col: 0, TSV: sb.String()})
		for r := 0; r < 50000; r++ {
			ops = append(ops, set(r, 1, fmt.Sprintf("=A%d*2+1", r+1)))
		}
	} else {
		var sb strings.Builder
		for r := 0; r < 3400; r++ {
			for c := 0; c < 30; c++ {
				if c > 0 {
					sb.WriteByte('\t')
				}
				fmt.Fprint(&sb, r*30+c)
			}
			sb.WriteByte('\n')
		}
		ops = append(ops, Op{Op: "paste", Row: 0, Col: 0, TSV: sb.String()})
	}
	if _, err := s.Apply(ops, nil); err != nil {
		b.Fatal(err)
	}
	data, err := s.Serialize()
	if err != nil {
		b.Fatal(err)
	}
	return data
}

// BenchmarkOpen100kCells is the opening of a workbook of 100,000 numbers (ADR-0075 §6).
func BenchmarkOpen100kCells(b *testing.B) {
	data := bigWorkbook(b, false)
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s, err := Open(data, "big.xlsx", Options{})
		if err != nil {
			b.Fatal(err)
		}
		_ = s.Close()
	}
}

// BenchmarkOpen100kCellsHalfFormulas is the opening of 50,000 numbers and 50,000 formulas: the
// dependency graph is built too.
func BenchmarkOpen100kCellsHalfFormulas(b *testing.B) {
	data := bigWorkbook(b, true)
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s, err := Open(data, "big.xlsx", Options{})
		if err != nil {
			b.Fatal(err)
		}
		_ = s.Close()
	}
}

// BenchmarkSerialize100kCells is the save of the workbook after one edit.
func BenchmarkSerialize100kCells(b *testing.B) {
	s, err := Open(bigWorkbook(b, false), "big.xlsx", Options{})
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := s.Apply([]Op{set(0, 0, fmt.Sprint(i))}, nil); err != nil {
			b.Fatal(err)
		}
		if _, err := s.Serialize(); err != nil {
			b.Fatal(err)
		}
	}
}

// TestBig100kWorkbookRoundTrip keeps the benchmarks honest: the workbook they build opens with all
// its cells and its formulas.
func TestBig100kWorkbookRoundTrip(t *testing.T) {
	for _, formulas := range []bool{false, true} {
		s, err := Open(bigWorkbook(t, formulas), "big.xlsx", Options{})
		if err != nil {
			t.Fatal(err)
		}
		info, err := s.Info()
		if err != nil {
			t.Fatal(err)
		}
		if formulas {
			if info.Sheets[0].Rows != 50000 || info.Sheets[0].Cols != 2 {
				t.Errorf("formulas: %d rows x %d cols", info.Sheets[0].Rows, info.Sheets[0].Cols)
			}
			cells, _ := s.Query("", Range{R1: 49999, C1: 1, R2: 49999, C2: 1})
			if len(cells) != 1 || cells[0].Text != "99,999" && cells[0].Text != "99999" || !cells[0].Formula {
				t.Errorf("last formula cell: %+v", cells)
			}
		} else if info.Sheets[0].Rows != 3400 || info.Sheets[0].Cols != 30 {
			t.Errorf("values: %d rows x %d cols", info.Sheets[0].Rows, info.Sheets[0].Cols)
		}
		_ = s.Close()
	}
}
