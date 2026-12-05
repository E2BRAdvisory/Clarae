package sheet

import (
	"archive/zip"
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"testing"
	"time"

	"clarae/apps/desktop/internal/office/blank"
	"clarae/apps/desktop/internal/office/sheet/numfmt"
)

//go:embed all:testdata
var testdata embed.FS

var fixedNow = func() time.Time { return time.Date(2024, 3, 5, 12, 0, 0, 0, time.UTC) }

func buildZip(t testing.TB) []byte {
	t.Helper()
	root := "testdata/excel"
	var names []string
	_ = fs.WalkDir(testdata, root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			names = append(names, strings.TrimPrefix(p, root+"/"))
		}
		return err
	})
	sort.SliceStable(names, func(i, j int) bool {
		a, b := names[i] == "[Content_Types].xml", names[j] == "[Content_Types].xml"
		if a != b {
			return a
		}
		return names[i] < names[j]
	})
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, n := range names {
		data, _ := testdata.ReadFile(root + "/" + n)
		w, _ := zw.Create(n)
		_, _ = w.Write(data)
	}
	_ = zw.Close()
	return buf.Bytes()
}

func newBlank(t testing.TB) *Session {
	t.Helper()
	data, _, err := blank.Blank("sheet")
	if err != nil {
		t.Fatal(err)
	}
	s, err := Open(data, "blank.xlsx", Options{Locale: numfmt.EN, Now: fixedNow})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func set(row, col int, v string) Op { return Op{Op: "setCell", Row: row, Col: col, Value: v} }

func mustApply(t testing.TB, s *Session, ops ...Op) Patch {
	t.Helper()
	p, err := s.Apply(ops, &Window{Range: Range{0, 0, 50, 20}})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func text(t testing.TB, s *Session, sheet string, row, col int) string {
	t.Helper()
	cells, err := s.Query(sheet, Range{row, col, row, col})
	if err != nil {
		t.Fatal(err)
	}
	if len(cells) == 0 {
		return ""
	}
	return cells[0].Text
}

func TestRecalcAndUndo(t *testing.T) {
	s := newBlank(t)
	p := mustApply(t, s, set(0, 0, "1"), set(1, 0, "2"), set(2, 0, "=SUM(A1:A2)"), set(3, 0, "=A3*10"))
	if text(t, s, "", 2, 0) != "3" || text(t, s, "", 3, 0) != "30" {
		t.Fatal("initial values")
	}
	if len(p.Cells) != 4 || !p.CanUndo || p.CanRedo {
		t.Fatalf("patch %+v", p)
	}
	p = mustApply(t, s, set(0, 0, "10"))
	if text(t, s, "", 3, 0) != "120" {
		t.Fatalf("incremental recalculation: %s", text(t, s, "", 3, 0))
	}
	changed := map[int]bool{}
	for _, c := range p.Cells {
		changed[c.R] = true
	}
	if !changed[0] || !changed[2] || !changed[3] || changed[1] {
		t.Fatalf("patch cells %+v", p.Cells)
	}
	if p.Recalculated != 2 {
		t.Fatalf("only the descendants must be recalculated, got %d", p.Recalculated)
	}
	if _, err := s.Undo(nil); err != nil {
		t.Fatal(err)
	}
	if text(t, s, "", 3, 0) != "30" || text(t, s, "", 0, 0) != "1" {
		t.Fatal("undo")
	}
	if _, err := s.Redo(nil); err != nil {
		t.Fatal(err)
	}
	if text(t, s, "", 3, 0) != "120" {
		t.Fatal("redo")
	}
	// A new command drops the redo history.
	_, _ = s.Undo(nil)
	mustApply(t, s, set(0, 0, "5"))
	if info, _ := s.Info(); info.CanRedo {
		t.Fatal("redo kept")
	}
}

func TestCycleAndErrors(t *testing.T) {
	s := newBlank(t)
	mustApply(t, s, set(0, 0, "=B1"), set(0, 1, "=A1+1"), set(1, 0, "=1/0"), set(2, 0, "=NOPE(1)"), set(3, 0, "=A1+5"))
	for _, c := range []struct {
		r    int
		want string
	}{{0, "#CYCLE!"}, {1, "#DIV/0!"}, {2, "#NAME?"}, {3, "#CYCLE!"}} {
		if got := text(t, s, "", c.r, 0); got != c.want {
			t.Errorf("row %d: %s want %s", c.r, got, c.want)
		}
	}
	cells, _ := s.Query("", Range{0, 0, 0, 0})
	if cells[0].Warn != "cycle" {
		t.Fatal("cycle warn")
	}
	mustApply(t, s, set(0, 1, "7"))
	if text(t, s, "", 0, 0) != "7" || text(t, s, "", 3, 0) != "12" {
		t.Fatal("cycle not resolved")
	}
	if _, err := s.Apply([]Op{set(0, 0, "=1+")}, nil); err == nil || !strings.HasPrefix(err.Error(), "command 1 (setCell): invalid-document: formula") {
		t.Fatalf("syntax error: %v", err)
	}
}

func TestBatchIsAtomic(t *testing.T) {
	s := newBlank(t)
	mustApply(t, s, set(0, 0, "keep"))
	_, err := s.Apply([]Op{set(0, 0, "changed"), set(1, 0, "x"), {Op: "bogus"}}, nil)
	if err == nil {
		t.Fatal("bogus accepted")
	}
	if text(t, s, "", 0, 0) != "keep" || text(t, s, "", 1, 0) != "" {
		t.Fatal("partial batch applied")
	}
	if info, _ := s.Info(); len(info.Sheets) != 1 {
		t.Fatal("sheets")
	}
}

func TestTypedInput(t *testing.T) {
	s := newBlank(t)
	mustApply(t, s, set(0, 0, "12.5"), set(1, 0, "50%"), set(2, 0, "2024-03-15"), set(3, 0, "TRUE"), set(4, 0, "'123"), set(5, 0, "hello"), set(6, 0, "#N/A"), set(7, 0, "=TODAY()"))
	for _, c := range []struct {
		r    int
		want string
		kind string
	}{{0, "12.5", "n"}, {1, "50%", "n"}, {2, "2024-03-15", "n"}, {3, "TRUE", "b"}, {4, "123", "s"}, {5, "hello", "s"}, {6, "#N/A", "e"}, {7, "45356", "n"}} {
		cells, _ := s.Query("", Range{c.r, 0, c.r, 0})
		if cells[0].Text != c.want || cells[0].Kind != c.kind {
			t.Errorf("row %d: %+v", c.r, cells[0])
		}
	}
	d, _ := s.Cell("", 4, 0)
	if d.Input != "'123" {
		t.Fatalf("text that looks like a number must be re-entered with a quote: %q", d.Input)
	}
	d, _ = s.Cell("", 7, 0)
	if d.Formula != "=TODAY()" {
		t.Fatal(d)
	}
	s.SetLocale("it")
	mustApply(t, s, set(8, 0, "1,5"))
	if got := text(t, s, "", 8, 0); got != "1,5" {
		t.Fatalf("italian: %q", got)
	}
}

func TestInsertDeleteRows(t *testing.T) {
	s := newBlank(t)
	mustApply(t, s, set(0, 0, "1"), set(1, 0, "2"), set(2, 0, "3"), set(0, 1, "=SUM(A1:A3)"), set(1, 1, "=A3*2"), set(5, 5, "=A1+A3"))
	mustApply(t, s, Op{Op: "insertRows", Row: 1, Count: 2})
	if d, _ := s.Cell("", 0, 1); d.Formula != "=SUM(A1:A5)" {
		t.Fatalf("range must grow: %s", d.Formula)
	}
	if d, _ := s.Cell("", 3, 1); d.Formula != "=A5*2" {
		t.Fatalf("moved formula: %s", d.Formula)
	}
	if text(t, s, "", 4, 0) != "3" || text(t, s, "", 1, 0) != "" || text(t, s, "", 0, 1) != "6" {
		t.Fatal("values after insert")
	}
	mustApply(t, s, Op{Op: "deleteRows", Row: 4, Count: 1})
	if text(t, s, "", 3, 1) != "#REF!" {
		t.Fatalf("deleted precedent: %s", text(t, s, "", 3, 1))
	}
	if d, _ := s.Cell("", 0, 1); d.Formula != "=SUM(A1:A4)" {
		t.Fatalf("range must shrink: %s", d.Formula)
	}
	if _, err := s.Undo(nil); err != nil {
		t.Fatal(err)
	}
	if text(t, s, "", 4, 0) != "3" || text(t, s, "", 3, 1) != "6" {
		t.Fatal("undo of delete")
	}
	_, _ = s.Undo(nil)
	if d, _ := s.Cell("", 0, 1); d.Formula != "=SUM(A1:A3)" || text(t, s, "", 2, 0) != "3" {
		t.Fatal("undo of insert")
	}
	mustApply(t, s, Op{Op: "insertCols", Col: 0, Count: 1})
	if d, _ := s.Cell("", 0, 2); d.Formula != "=SUM(B1:B3)" {
		t.Fatalf("insert column: %s", d.Formula)
	}
}

func TestSortFillPasteMerge(t *testing.T) {
	s := newBlank(t)
	mustApply(t, s, set(0, 0, "name"), set(1, 0, "b"), set(2, 0, "c"), set(3, 0, "a"), set(0, 1, "n"), set(1, 1, "2"), set(2, 1, "3"), set(3, 1, "1"), set(1, 2, "=B2*10"), set(2, 2, "=B3*10"), set(3, 2, "=B4*10"))
	mustApply(t, s, Op{Op: "sort", Range: &Range{0, 0, 3, 2}, HasHeader: true, Keys: []SortKey{{Col: 1}}})
	if text(t, s, "", 1, 0) != "a" || text(t, s, "", 3, 0) != "c" || text(t, s, "", 1, 2) != "10" || text(t, s, "", 3, 2) != "30" {
		t.Fatal("sort with formulas")
	}
	if d, _ := s.Cell("", 1, 2); d.Formula != "=B2*10" {
		t.Fatalf("sorted formula must stay on its row: %s", d.Formula)
	}
	mustApply(t, s, Op{Op: "sort", Range: &Range{0, 0, 3, 2}, HasHeader: true, Keys: []SortKey{{Col: 0, Desc: true}}})
	if text(t, s, "", 1, 0) != "c" {
		t.Fatal("descending")
	}
	// fill a series down and a text series
	mustApply(t, s, set(6, 0, "1"), set(7, 0, "2"), set(6, 1, "Item 1"), set(6, 2, "=A7+1"))
	mustApply(t, s, Op{Op: "fill", Source: &Range{6, 0, 7, 0}, Range: &Range{6, 0, 10, 0}})
	if text(t, s, "", 10, 0) != "5" {
		t.Fatalf("series: %s", text(t, s, "", 10, 0))
	}
	mustApply(t, s, Op{Op: "fill", Source: &Range{6, 1, 6, 2}, Range: &Range{6, 1, 9, 2}})
	if text(t, s, "", 9, 1) != "Item 4" {
		t.Fatalf("text series: %s", text(t, s, "", 9, 1))
	}
	if d, _ := s.Cell("", 8, 2); d.Formula != "=A9+1" || text(t, s, "", 8, 2) != "4" {
		t.Fatalf("fill formula: %s %s", d.Formula, text(t, s, "", 8, 2))
	}
	mustApply(t, s, Op{Op: "fill", Source: &Range{6, 0, 6, 0}, Range: &Range{6, 0, 6, 3}, Mode: "copy"})
	if text(t, s, "", 6, 3) != "1" {
		t.Fatal("copy right")
	}
	// paste TSV and internal copy with relative references
	mustApply(t, s, Op{Op: "paste", Row: 20, Col: 0, TSV: "1\t2\t=A21+B21\n\"multi\nline\"\tx\n"})
	if text(t, s, "", 20, 2) != "3" || text(t, s, "", 21, 0) != "multi\nline" {
		t.Fatalf("tsv: %q", text(t, s, "", 21, 0))
	}
	mustApply(t, s, Op{Op: "paste", Row: 25, Col: 0, Source: &Range{20, 0, 20, 2}})
	if d, _ := s.Cell("", 25, 2); d.Formula != "=A26+B26" || text(t, s, "", 25, 2) != "3" {
		t.Fatalf("internal paste: %s", d.Formula)
	}
	// cut moves the cells and the references to them
	mustApply(t, s, set(30, 0, "7"), set(31, 0, "=A31*2"), set(32, 0, "=A31+A32"))
	mustApply(t, s, Op{Op: "paste", Row: 30, Col: 4, Source: &Range{30, 0, 30, 0}, Cut: true})
	if text(t, s, "", 30, 0) != "" || text(t, s, "", 30, 4) != "7" || text(t, s, "", 31, 0) != "14" {
		t.Fatalf("cut: %q %q", text(t, s, "", 30, 4), text(t, s, "", 31, 0))
	}
	if d, _ := s.Cell("", 31, 0); d.Formula != "=E31*2" {
		t.Fatalf("references to cut cells: %s", d.Formula)
	}
	// merge
	if _, err := s.Apply([]Op{{Op: "merge", Range: &Range{0, 0, 1, 1}}}, nil); err == nil || !strings.Contains(err.Error(), "discard") {
		t.Fatalf("merge must refuse to lose data: %v", err)
	}
	mustApply(t, s, Op{Op: "merge", Range: &Range{0, 0, 1, 1}, Force: true})
	if text(t, s, "", 1, 0) != "" {
		t.Fatal("merged content kept")
	}
	if _, err := s.Undo(nil); err != nil {
		t.Fatal(err)
	}
	if text(t, s, "", 1, 0) != "c" {
		t.Fatal("undo of a forced merge must bring the discarded cells back")
	}
	mustApply(t, s, Op{Op: "freeze", Row: 1, Col: 1}, Op{Op: "resize", Axis: "col", Index: 0, Size: 30}, Op{Op: "resize", Axis: "row", Index: 2, Size: 40})
	l, _ := s.Layout("")
	if l.FrozenRows != 1 || l.FrozenCols != 1 || len(l.Cols) != 1 || l.Cols[0].Size != 30 || l.Rows[0].Size != 40 {
		t.Fatalf("layout %+v", l)
	}
}

func TestSpill(t *testing.T) {
	s := newBlank(t)
	mustApply(t, s, set(0, 0, "=SEQUENCE(4)"), set(9, 2, "=SUM(A1:A4)"))
	if text(t, s, "", 3, 0) != "4" || text(t, s, "", 9, 2) != "10" {
		t.Fatal("spill")
	}
	cells, _ := s.Query("", Range{3, 0, 3, 0})
	if !cells[0].Spill {
		t.Fatal("spill flag")
	}
	mustApply(t, s, set(0, 0, "=SEQUENCE(2)"))
	if text(t, s, "", 3, 0) != "" || text(t, s, "", 9, 2) != "3" {
		t.Fatal("spill must shrink and its dependents follow")
	}
	if _, err := s.Apply([]Op{set(1, 0, "x")}, nil); err == nil {
		t.Fatal("editing a spilled cell must be refused")
	}
	mustApply(t, s, set(0, 1, "block"))
	mustApply(t, s, set(0, 0, "=SEQUENCE(1,3)"))
	if text(t, s, "", 0, 0) != "#SPILL!" {
		t.Fatalf("obstructed spill: %s", text(t, s, "", 0, 0))
	}
	mustApply(t, s, Op{Op: "clear", Range: &Range{0, 1, 0, 1}})
	if text(t, s, "", 0, 2) != "3" || text(t, s, "", 0, 1) != "2" || text(t, s, "", 9, 2) != "1" {
		t.Fatalf("spill after unblocking: %q %q", text(t, s, "", 0, 1), text(t, s, "", 0, 2))
	}
	_, _ = s.Undo(nil)
	_, _ = s.Undo(nil)
	_, _ = s.Undo(nil)
}

func TestSheets(t *testing.T) {
	s := newBlank(t)
	mustApply(t, s, set(0, 0, "5"), Op{Op: "addSheet", NewName: "Data", Index: 1})
	mustApply(t, s, Op{Op: "setCell", Sheet: "Data", Row: 0, Col: 0, Value: "=Sheet1!A1*2"}, Op{Op: "setCell", Sheet: "Data", Row: 1, Col: 0, Value: "='Sheet1'!A1+1"})
	if text(t, s, "Data", 0, 0) != "10" {
		t.Fatal("cross-sheet formula")
	}
	mustApply(t, s, set(0, 0, "6"))
	if text(t, s, "Data", 0, 0) != "12" {
		t.Fatal("cross-sheet recalc")
	}
	mustApply(t, s, Op{Op: "renameSheet", Sheet: "Sheet1", NewName: "My Data"})
	d, _ := s.Cell("Data", 1, 0)
	if d.Formula != "='My Data'!A1+1" || text(t, s, "Data", 0, 0) != "12" {
		t.Fatalf("rename must update formulas: %s", d.Formula)
	}
	if _, err := s.Apply([]Op{{Op: "renameSheet", Sheet: "Data", NewName: "my data"}}, nil); err == nil {
		t.Fatal("duplicate name")
	}
	mustApply(t, s, Op{Op: "moveSheet", Sheet: "Data", Index: 0})
	if info, _ := s.Info(); info.Sheets[0].Name != "Data" {
		t.Fatal("move")
	}
	mustApply(t, s, Op{Op: "deleteSheet", Sheet: "My Data"})
	if text(t, s, "Data", 0, 0) != "#REF!" {
		t.Fatalf("deleted sheet reference: %s", text(t, s, "Data", 0, 0))
	}
	if _, err := s.Apply([]Op{{Op: "deleteSheet", Sheet: "Data"}}, nil); err == nil {
		t.Fatal("last sheet deleted")
	}
	for i := 0; i < 6; i++ {
		if _, err := s.Undo(nil); err != nil {
			break
		}
	}
	if info, _ := s.Info(); len(info.Sheets) != 1 {
		t.Fatalf("undo of everything: %d sheets", len(info.Sheets))
	}
}

func TestExcelFixture(t *testing.T) {
	data := buildZip(t)
	s, err := Open(data, "sales.xlsx", Options{Now: fixedNow})
	if err != nil {
		t.Fatal(err)
	}
	info, _ := s.Info()
	if info.ReadOnly || len(info.Sheets) != 2 || info.Sheets[0].FrozenRows != 1 || !info.Sheets[1].Hidden {
		t.Fatalf("info %+v", info)
	}
	if text(t, s, "Sales", 1, 2) != "$12.00" || text(t, s, "Sales", 4, 3) != "15/03/2023" || text(t, s, "Sales", 4, 1) != "60" {
		t.Fatalf("formats: %q %q", text(t, s, "Sales", 1, 2), text(t, s, "Sales", 4, 3))
	}
	cells, _ := s.Query("Sales", Range{5, 0, 5, 2})
	for _, c := range cells {
		switch c.C {
		case 0:
			if c.Warn != "unsupported" || c.Text != "7" {
				t.Fatalf("unsupported function must keep the cached value: %+v", c)
			}
		case 2:
			if c.Warn != "external" || c.Text != "cached" {
				t.Fatalf("WEBSERVICE must keep the cached value: %+v", c)
			}
		}
	}
	// Editing a precedent recalculates, in the other sheet too, and unsupported cells keep their cache.
	mustApply(t, s, Op{Op: "setCell", Sheet: "Sales", Row: 1, Col: 1, Value: "100"})
	if text(t, s, "Sales", 1, 2) != "$120.00" || text(t, s, "Other Data", 0, 0) != "101" || text(t, s, "Sales", 0, 0) != "Item" {
		t.Fatalf("recalc: %q %q", text(t, s, "Sales", 1, 2), text(t, s, "Other Data", 0, 0))
	}
	if text(t, s, "Sales", 5, 0) != "7" {
		t.Fatal("cache lost")
	}
	out, err := s.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	s2, err := Open(out, "sales.xlsx", Options{Now: fixedNow})
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range [][3]any{{"Sales", 1, 2}, {"Sales", 5, 0}, {"Sales", 5, 2}, {"Other Data", 0, 0}, {"Sales", 3, 3}} {
		a, b := text(t, s, ref[0].(string), ref[1].(int), ref[2].(int)), text(t, s2, ref[0].(string), ref[1].(int), ref[2].(int))
		if a != b {
			t.Errorf("%v: %q became %q", ref, a, b)
		}
	}
	if d, _ := s2.Cell("Sales", 5, 0); d.Formula != "=_XLFN.CUBEVALUE(1)" {
		t.Fatalf("formula text: %s", d.Formula)
	}
	// Structural edits on a sheet with conditional formatting keep it up to date.
	mustApply(t, s2, Op{Op: "insertRows", Sheet: "Sales", Row: 1, Count: 1})
	out2, err := s2.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(unzip(t, out2, "xl/worksheets/sheet1.xml"), []byte(`sqref="B3:B5"`)) {
		t.Fatal("conditional formatting range not shifted")
	}
	if !bytes.Contains(unzip(t, out2, "xl/worksheets/sheet1.xml"), []byte(`sqref="D3:D5"`)) {
		t.Fatal("data validation range not shifted")
	}
	if !bytes.Contains(unzip(t, out2, "xl/workbook.xml"), []byte("Sales!$A$1:$D$11")) {
		t.Fatalf("print area not extended: %s", unzip(t, out2, "xl/workbook.xml"))
	}
}

func unzip(t testing.TB, data []byte, name string) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if f.Name == name {
			rc, _ := f.Open()
			var b bytes.Buffer
			_, _ = b.ReadFrom(rc)
			return b.Bytes()
		}
	}
	t.Fatalf("no part %s", name)
	return nil
}

func TestReadOnlyRefusesEdits(t *testing.T) {
	data := buildZip(t)
	s, _ := Open(data, "x.xlsx", Options{})
	s.mu.Lock()
	s.wb.ReadOnly, s.wb.ReadOnlyReason = true, "protected: test"
	s.mu.Unlock()
	if _, err := s.Apply([]Op{set(0, 0, "x")}, nil); err == nil || !strings.HasPrefix(err.Error(), "read-only:") {
		t.Fatalf("%v", err)
	}
	if _, err := s.Serialize(); err == nil || !strings.HasPrefix(err.Error(), "read-only:") {
		t.Fatalf("%v", err)
	}
	if _, err := s.Query("Sales", Range{0, 0, 5, 5}); err != nil {
		t.Fatal(err)
	}
}

func TestCSV(t *testing.T) {
	s, err := OpenCSV([]byte("\xef\xbb\xbfname;qty\r\n\"a;b\";3\r\nc;4,5\r\n"), ';', "x.csv", Options{Locale: numfmt.IT})
	if err != nil {
		t.Fatal(err)
	}
	if text(t, s, "", 1, 0) != "a;b" || text(t, s, "", 1, 1) != "3" || text(t, s, "", 2, 1) != "4,5" {
		t.Fatalf("import: %q", text(t, s, "", 2, 1))
	}
	out, err := s.ExportCSV("", ',')
	if err != nil {
		t.Fatal(err)
	}
	if out != "name,qty\r\na;b,3\r\nc,\"4,5\"\r\n" {
		t.Fatalf("export %q", out)
	}
	if _, err := s.Serialize(); err != nil {
		t.Fatal(err)
	}
}

func TestClose(t *testing.T) {
	s := newBlank(t)
	_ = s.Close()
	if _, err := s.Query("", Range{}); err == nil || !strings.HasPrefix(err.Error(), "no-session:") {
		t.Fatal(err)
	}
}

func TestStyles(t *testing.T) {
	s := newBlank(t)
	bold, red, f := true, "#ff0000", "0.00"
	mustApply(t, s, set(0, 0, "1.5"), Op{Op: "setStyle", Range: &Range{0, 0, 0, 1}, Style: &StylePatch{Bold: &bold, FontColor: &red, NumFmt: &f}})
	cells, _ := s.Query("", Range{0, 0, 0, 1})
	if len(cells) != 2 || cells[0].Text != "1.50" || cells[0].Style == 0 {
		t.Fatalf("%+v", cells)
	}
	dto, _ := s.Styles(int(cells[0].Style))
	if len(dto) == 0 || !dto[0].Bold || dto[0].FontColor != "#ff0000" || dto[0].NumFmt != "0.00" {
		t.Fatalf("%+v", dto)
	}
	mustApply(t, s, Op{Op: "setStyle", Range: &Range{0, 0, formulaMaxRow, 2}, Style: &StylePatch{Italic: &bold}})
	l, _ := s.Layout("")
	_ = l
	if _, err := s.Apply([]Op{{Op: "setStyle", Range: &Range{0, 0, 0, 0}, Style: &StylePatch{FontColor: strp("red")}}}, nil); err == nil {
		t.Fatal("bad color accepted")
	}
}

const formulaMaxRow = 1048575

func strp(s string) *string { return &s }

func FuzzApply(f *testing.F) {
	f.Add("setCell", 0, 0, 1, "=A1+1", "")
	f.Add("insertRows", 3, 0, 2, "", "")
	f.Add("deleteCols", 0, 1, 1, "", "")
	f.Add("sort", 0, 0, 3, "", "")
	f.Add("paste", 2, 2, 0, "", "a\tb\n1\t2")
	f.Add("fill", 0, 0, 5, "", "")
	f.Add("renameSheet", 0, 0, 0, "X", "")
	f.Fuzz(func(t *testing.T, op string, row, col, count int, val, tsv string) {
		s := newBlank(t)
		_, _ = s.Apply([]Op{set(0, 0, "1"), set(1, 0, "=A1*2"), set(2, 0, "3"), set(0, 1, "=SUM(A1:A3)")}, nil)
		rg := &Range{row, col, row + count, col + count}
		_, _ = s.Apply([]Op{{Op: op, Sheet: "", Row: row, Col: col, Count: count, Value: val, NewName: val, TSV: tsv, Range: rg, Source: &Range{0, 0, 1, 0}, Axis: "row", Index: row, Size: float64(count)}}, &Window{Range: Range{0, 0, 10, 10}})
		_, _ = s.Undo(nil)
		_, _ = s.Redo(nil)
		_, _ = s.Serialize()
	})
}

// Benchmarks of the targets of ADR-0075 §6.

func BenchmarkRecalc50kDependents(b *testing.B) {
	s := newBlank(b)
	sh := s.wb.Sheets[0]
	ops := make([]Op, 0, 50001)
	_ = sh
	ops = append(ops, set(0, 0, "1"))
	for i := 0; i < 50000; i++ {
		ops = append(ops, set(i, 1, fmt.Sprintf("=A1*%d+SUM(A1:A1)", i%7+1)))
	}
	if _, err := s.Apply(ops, nil); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p, err := s.Apply([]Op{set(0, 0, fmt.Sprint(i+2))}, nil)
		if err != nil {
			b.Fatal(err)
		}
		if p.Recalculated != 50000 {
			b.Fatalf("recalculated %d", p.Recalculated)
		}
		b.ReportMetric(float64(p.Micros)/1000, "ms/recalc")
	}
}

func BenchmarkRecalc50kChain(b *testing.B) {
	s := newBlank(b)
	ops := []Op{set(0, 0, "1")}
	for i := 1; i < 50000; i++ {
		ops = append(ops, set(i, 0, fmt.Sprintf("=A%d+1", i)))
	}
	if _, err := s.Apply(ops, nil); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p, err := s.Apply([]Op{set(0, 0, fmt.Sprint(i+2))}, nil)
		if err != nil {
			b.Fatal(err)
		}
		b.ReportMetric(float64(p.Micros)/1000, "ms/recalc")
	}
}

func BenchmarkQuery100x30On100kCells(b *testing.B) {
	s := newBlank(b)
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
	if _, err := s.Apply([]Op{{Op: "paste", Row: 0, Col: 0, TSV: sb.String()}}, nil); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		cells, err := s.Query("", Range{1000, 0, 1099, 29})
		if err != nil || len(cells) != 3000 {
			b.Fatal(err, len(cells))
		}
	}
}
