package sheet

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"regexp"
	"strings"
	"testing"
	"time"

	"clarae/apps/desktop/internal/office/blank"
	"clarae/apps/desktop/internal/office/sheet/numfmt"
)

// Regression tests of the review of the sheet engine: hostile or edge-case input must never grow the
// workbook without bound nor produce a file that falls off the grid (ADR-0074 §8, §12).

func partOf(t *testing.T, data []byte, name string) string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if f.Name == name {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			b, _ := io.ReadAll(rc)
			_ = rc.Close()
			return string(b)
		}
	}
	t.Fatalf("no part %s", name)
	return ""
}

// withSheetXML returns a blank workbook whose first sheet has the given XML in place of <sheetData/>.
func withSheetXML(t *testing.T, sheetData string) []byte {
	t.Helper()
	data, _, err := blank.Blank("sheet")
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		if f.Name == "xl/worksheets/sheet1.xml" {
			b = []byte(strings.Replace(string(b), "<sheetData/>", sheetData, 1))
		}
		w, _ := zw.Create(f.Name)
		_, _ = w.Write(b)
	}
	_ = zw.Close()
	return buf.Bytes()
}

func openXML(t *testing.T, data []byte) *Session {
	t.Helper()
	s, err := Open(data, "x.xlsx", Options{Locale: numfmt.EN, Now: fixedNow})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	return s
}

func TestInsertColsKeepsColumnsOnTheGrid(t *testing.T) {
	s := newBlank(t)
	mustApply(t, s, set(0, 0, "x"), Op{Op: "resize", Axis: "col", Index: 16380, Count: 4, Size: 20})
	mustApply(t, s, Op{Op: "insertCols", Col: 0, Count: 3})
	data, err := s.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	cols := regexp.MustCompile("<cols>.*</cols>").FindString(partOf(t, data, "xl/worksheets/sheet1.xml"))
	if regexp.MustCompile(`max="1638[5-9]"`).MatchString(cols) {
		t.Fatalf("column beyond XFD written: %s", cols)
	}
	openXML(t, data)
}

func TestInsertRowsKeepsRowsOnTheGrid(t *testing.T) {
	s := newBlank(t)
	mustApply(t, s, set(0, 0, "x"), Op{Op: "resize", Axis: "row", Index: 1048575, Size: 30})
	mustApply(t, s, Op{Op: "insertRows", Row: 0, Count: 2})
	data, err := s.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	if regexp.MustCompile(`r="104857[7-9]"`).MatchString(partOf(t, data, "xl/worksheets/sheet1.xml")) {
		t.Fatal("row beyond the grid written")
	}
	openXML(t, data) // the saved file still opens
}

func TestInsertColsOnWholeSheetColSpan(t *testing.T) {
	data := withSheetXML(t, `<cols><col min="1" max="16384" width="20" customWidth="1"/></cols><sheetData><row r="1"><c r="A1"><v>1</v></c></row></sheetData>`)
	s := openXML(t, data)
	mustApply(t, s, Op{Op: "insertCols", Col: 1, Count: 1})
	out, err := s.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	cols := regexp.MustCompile("<cols>.*</cols>").FindString(partOf(t, out, "xl/worksheets/sheet1.xml"))
	if strings.Contains(cols, "16385") {
		t.Fatalf("span past XFD: %s", cols)
	}
	openXML(t, out)
}

func TestOutOfRangeColSpanIsClippedOnRead(t *testing.T) {
	data := withSheetXML(t, `<cols><col min="16380" max="16390" width="20" customWidth="1"/></cols><sheetData/>`)
	s := openXML(t, data)
	for _, c := range []int{16379, 16380, 16381, 16382, 16383} {
		if _, ok := s.wb.Sheets[0].Cols[c]; !ok {
			t.Errorf("column %d lost: the span must be clipped, not dropped", c)
		}
	}
	if _, ok := s.wb.Sheets[0].Cols[16384]; ok {
		t.Error("column beyond the grid kept")
	}
}

func TestInsertColsClipsMergesAtTheGrid(t *testing.T) {
	s := newBlank(t)
	mustApply(t, s, Op{Op: "merge", Range: &Range{0, 16380, 1, 16383}})
	mustApply(t, s, Op{Op: "insertCols", Col: 0, Count: 2})
	for _, m := range s.wb.Sheets[0].Merges {
		if m.C2 > 16383 {
			t.Fatalf("merge off the grid: %+v", m)
		}
	}
}

func TestFixedArrayAreaIsCapped(t *testing.T) {
	data := withSheetXML(t, `<sheetData><row r="1"><c r="A1"><f t="array" ref="A1:CV30000">{1}</f></c></row></sheetData>`)
	start := time.Now()
	s := openXML(t, data)
	n := 0
	for _, sh := range s.wb.Sheets {
		n += len(sh.Cells)
	}
	if n > 2_000_000 {
		t.Fatalf("a 1-cell file materialised %d cells", n)
	}
	if !s.wb.ReadOnly || !strings.HasPrefix(s.wb.ReadOnlyReason, "too-large") {
		t.Fatalf("not read-only for a huge array: %v %q", s.wb.ReadOnly, s.wb.ReadOnlyReason)
	}
	if time.Since(start) > 10*time.Second {
		t.Fatalf("too slow: %v", time.Since(start))
	}
}

func TestFixedArrayWholeGridDoesNotExhaustMemory(t *testing.T) {
	data := withSheetXML(t, `<sheetData><row r="1"><c r="A1"><f t="array" ref="A1:XFD1048576">{1}</f></c></row></sheetData>`)
	s := openXML(t, data)
	if len(s.wb.Sheets[0].Cells) > 10 {
		t.Fatalf("cells: %d", len(s.wb.Sheets[0].Cells))
	}
	if !s.wb.ReadOnly {
		t.Fatal("expected read-only")
	}
}

func TestArrayBudgetOpensReadOnly(t *testing.T) {
	var b strings.Builder
	b.WriteString("<sheetData>")
	for i := 1; i <= 50; i++ {
		fmt.Fprintf(&b, `<row r="%d"><c r="A%d"><f t="array" ref="A1:XFD60">1</f><v>1</v></c></row>`, i+100, i+100)
	}
	b.WriteString("</sheetData>")
	start := time.Now()
	s := openXML(t, withSheetXML(t, b.String()))
	if !s.wb.ReadOnly {
		t.Fatal("expected read-only when the array areas add up past the budget")
	}
	if time.Since(start) > 10*time.Second {
		t.Fatalf("too slow: %v", time.Since(start))
	}
}

func TestSharedFormulaWithUnparsedAnchorIsNeverRewritten(t *testing.T) {
	data := withSheetXML(t, `<sheetData><row r="1"><c r="B1"><v>1</v></c><c r="C1"><f t="shared" ref="C1:C3" si="0">SUM(Sheet1!B1:Sheet1!B1)</f><v>1</v></c></row><row r="2"><c r="B2"><v>2</v></c><c r="C2"><f t="shared" si="0"/><v>2</v></c></row><row r="3"><c r="B3"><v>3</v></c><c r="C3"><f t="shared" si="0"/><v>3</v></c></row></sheetData>`)
	s := openXML(t, data)
	if !s.wb.ReadOnly || !strings.HasPrefix(s.wb.ReadOnlyReason, "unsupported-feature") {
		t.Fatalf("expected read-only, got %v %q", s.wb.ReadOnly, s.wb.ReadOnlyReason)
	}
	if _, err := s.Serialize(); err == nil {
		t.Fatal("a workbook with an unreadable shared formula must not be saved")
	}
}
