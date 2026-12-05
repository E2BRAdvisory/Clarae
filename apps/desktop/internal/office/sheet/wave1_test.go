package sheet

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"clarae/apps/desktop/internal/office/sheet/calc"
	"clarae/apps/desktop/internal/office/sheet/numfmt"
	"clarae/apps/desktop/internal/office/sheet/xlsx"
)

type xlsxBorder = xlsx.BorderPatch

// table builds A1:C8: a header and seven rows.
//
//	Name Qty City
//	a    1   Rome
//	b    5   Milan
//	c    10  Rome
//	d        Turin      (Qty empty)
//	A    5   milan      (repeats b's name case-insensitively? no: repeats a's)
//	e    20
//	f    =B2+B3 Rome
func table(t testing.TB) *Session {
	t.Helper()
	s := newBlank(t)
	rows := [][]string{
		{"Name", "Qty", "City"},
		{"a", "1", "Rome"},
		{"b", "5", "Milan"},
		{"c", "10", "Rome"},
		{"d", "", "Turin"},
		{"A", "5", "milan"},
		{"e", "20", ""},
		{"f", "=B2+B3", "Rome"},
	}
	var ops []Op
	for r, row := range rows {
		for c, v := range row {
			if v != "" {
				ops = append(ops, set(r, c, v))
			}
		}
	}
	mustApply(t, s, ops...)
	return s
}

func hiddenRows(t testing.TB, s *Session) []int {
	t.Helper()
	l, err := s.Layout("")
	if err != nil {
		t.Fatal(err)
	}
	var out []int
	for _, r := range l.Rows {
		if r.Hidden {
			out = append(out, r.Index)
		}
	}
	return out
}

func eqInts(a, b []int) bool { return slices.Equal(a, b) }

func column(t testing.TB, s *Session, col, rows int) string {
	t.Helper()
	var out []string
	for r := 0; r < rows; r++ {
		out = append(out, text(t, s, "", r, col))
	}
	return strings.Join(out, ",")
}

func reopen(t testing.TB, s *Session) *Session {
	t.Helper()
	data, err := s.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	n, err := Open(data, "x.xlsx", Options{Locale: numfmt.EN, Now: fixedNow})
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestFindOrderAndOptions(t *testing.T) {
	s := table(t)
	mustApply(t, s, Op{Op: "addSheet", NewName: "Two", Index: 9}, Op{Op: "setCell", Sheet: "Two", Row: 0, Col: 0, Value: "rome two"})
	refs, err := s.Find(FindQuery{Text: "rome", All: true})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range refs {
		got = append(got, fmt.Sprintf("%s!%d,%d", r.Sheet, r.Row, r.Col))
	}
	if strings.Join(got, " ") != "Sheet1!1,2 Sheet1!3,2 Sheet1!7,2 Two!0,0" {
		t.Fatalf("reading order across sheets: %v", got)
	}
	if refs, _ := s.Find(FindQuery{Text: "rome", MatchCase: true}); len(refs) != 0 {
		t.Fatalf("match case: %v", refs)
	}
	if refs, _ := s.Find(FindQuery{Text: "Rome", MatchCase: true}); len(refs) != 3 {
		t.Fatalf("match case: %v", refs)
	}
	// whole cell
	if refs, _ := s.Find(FindQuery{Text: "rom", WholeWord: true}); len(refs) != 0 {
		t.Fatalf("whole: %v", refs)
	}
	if refs, _ := s.Find(FindQuery{Text: "ROME", WholeWord: true}); len(refs) != 3 {
		t.Fatalf("whole: %v", refs)
	}
	// regex
	if refs, _ := s.Find(FindQuery{Text: "^(Rome|Turin)$", Regex: true}); len(refs) != 4 {
		t.Fatalf("regex: %v", refs)
	}
	if _, err := s.Find(FindQuery{Text: "(", Regex: true}); err == nil {
		t.Fatal("a bad regular expression must be an error")
	}
	if _, err := s.Find(FindQuery{Text: ""}); err == nil {
		t.Fatal("an empty query must be an error")
	}
	// formulas: found by their text with inFormulas, by their result otherwise
	refs, _ = s.Find(FindQuery{Text: "B2", InFormulas: true})
	if len(refs) != 1 || refs[0].Row != 7 || !refs[0].Formula || refs[0].Text != "6" {
		t.Fatalf("in formulas: %+v", refs)
	}
	if refs, _ := s.Find(FindQuery{Text: "B2"}); len(refs) != 0 {
		t.Fatalf("a formula is searched by its result: %v", refs)
	}
	if refs, _ := s.Find(FindQuery{Text: "6"}); len(refs) != 1 || !refs[0].Formula {
		t.Fatalf("result: %v", refs)
	}
	// a range limits the search, the limit caps the answer
	if refs, _ := s.Find(FindQuery{Text: "rome", Range: &Range{R1: 2, C1: 0, R2: 5, C2: 2}}); len(refs) != 1 {
		t.Fatalf("range: %v", refs)
	}
	if refs, _ := s.Find(FindQuery{Text: "rome", All: true, Limit: 2}); len(refs) != 2 {
		t.Fatalf("limit: %v", refs)
	}
	// a hidden sheet is not in "all"
	mustApply(t, s, Op{Op: "hideSheet", Sheet: "Two"})
	if refs, _ := s.Find(FindQuery{Text: "two", All: true}); len(refs) != 0 {
		t.Fatalf("hidden sheet searched: %v", refs)
	}
	if refs, _ := s.Find(FindQuery{Text: "two", Sheet: "Two"}); len(refs) != 1 {
		t.Fatalf("named hidden sheet: %v", refs)
	}
}

func TestReplace(t *testing.T) {
	s := table(t)
	mustApply(t, s, set(10, 0, "007"), Op{Op: "setCell", Row: 10, Col: 0, Value: "007", Text: true})
	p := mustApply(t, s, Op{Op: "replace", Find: &FindQuery{Text: "rome"}, With: "Roma"})
	if p.Count != 3 || text(t, s, "", 1, 2) != "Roma" || text(t, s, "", 3, 2) != "Roma" || text(t, s, "", 7, 2) != "Roma" {
		t.Fatalf("replace: %d %s", p.Count, column(t, s, 2, 8))
	}
	// the formula cell (shown as 6 by its result) is left alone without inFormulas
	if d, _ := s.Cell("", 7, 1); d.Formula != "=B2+B3" {
		t.Fatalf("formula changed: %s", d.Formula)
	}
	// a text stays a text: "007" -> "008" is not the number 8
	mustApply(t, s, Op{Op: "replace", Find: &FindQuery{Text: "7"}, With: "8", Range: &Range{R1: 10, C1: 0, R2: 10, C2: 0}})
	if cells, _ := s.Query("", Range{10, 0, 10, 0}); len(cells) != 1 || cells[0].Text != "008" || cells[0].Kind != "s" {
		t.Fatalf("text kept as text: %+v", cells)
	}
	// a number is read again: 10 -> 15, and the formula that depends on it follows
	mustApply(t, s, Op{Op: "replace", Find: &FindQuery{Text: "10", WholeWord: true}, With: "15"})
	if text(t, s, "", 3, 1) != "15" {
		t.Fatalf("number: %s", text(t, s, "", 3, 1))
	}
	// in formulas: only formulas change, and they are recalculated
	p = mustApply(t, s, Op{Op: "replace", Find: &FindQuery{Text: "B3", InFormulas: true}, With: "B4"})
	if d, _ := s.Cell("", 7, 1); p.Count != 1 || d.Formula != "=B2+B4" || text(t, s, "", 7, 1) != "16" {
		t.Fatalf("formula replace: %+v %s %s", p, d.Formula, text(t, s, "", 7, 1))
	}
	// with inFormulas the constants are replaced too
	mustApply(t, s, set(12, 0, "B3 and B3"))
	p = mustApply(t, s, Op{Op: "replace", Find: &FindQuery{Text: "B3", InFormulas: true}, With: "B5"})
	if p.Count != 1 || text(t, s, "", 12, 0) != "B5 and B5" {
		t.Fatalf("constants with inFormulas: %+v %s", p, text(t, s, "", 12, 0))
	}
	// a replacement that is not a formula is skipped and counted, not applied
	p = mustApply(t, s, Op{Op: "replace", Find: &FindQuery{Text: "B2+", InFormulas: true}, With: "B2+*"})
	if d, _ := s.Cell("", 7, 1); p.Count != 0 || p.Skipped != 1 || d.Formula != "=B2+B4" {
		t.Fatalf("invalid formula: %+v %s", p, d.Formula)
	}
	// regex with a group
	mustApply(t, s, Op{Op: "replace", Find: &FindQuery{Text: "^(M)ilan$", Regex: true}, With: "${1}ilano", Range: &Range{R1: 2, C1: 2, R2: 2, C2: 2}})
	if text(t, s, "", 2, 2) != "Milano" {
		t.Fatalf("regex: %s", text(t, s, "", 2, 2))
	}
	// one undo step per batch
	before := column(t, s, 2, 8)
	mustApply(t, s, Op{Op: "replace", Find: &FindQuery{Text: "a", All: true}, With: "#"})
	if column(t, s, 2, 8) == before {
		t.Fatal("nothing replaced")
	}
	if _, err := s.Undo(&Window{Range: Range{0, 0, 20, 5}}); err != nil {
		t.Fatal(err)
	}
	if column(t, s, 2, 8) != before {
		t.Fatalf("undo of a replace: %s", column(t, s, 2, 8))
	}
	if _, err := s.Redo(nil); err != nil {
		t.Fatal(err)
	}
}

func TestReplaceSkipsArraysAndRefusesReadOnly(t *testing.T) {
	s := newBlank(t)
	mustApply(t, s, set(0, 0, "=SEQUENCE(3)"), set(0, 2, "1"))
	p := mustApply(t, s, Op{Op: "replace", Find: &FindQuery{Text: "2"}, With: "9"})
	if p.Count != 0 || p.Skipped != 1 || text(t, s, "", 1, 0) != "2" {
		t.Fatalf("a spilled value must not be replaced: %+v", p)
	}
	s.mu.Lock()
	s.wb.ReadOnly, s.wb.ReadOnlyReason = true, "protected: test"
	s.mu.Unlock()
	if _, err := s.Apply([]Op{{Op: "replace", Find: &FindQuery{Text: "1"}, With: "2"}}, nil); err == nil || !strings.HasPrefix(err.Error(), "read-only:") {
		t.Fatalf("%v", err)
	}
	if _, err := s.Find(FindQuery{Text: "1"}); err != nil {
		t.Fatal("a read-only workbook can be searched")
	}
}

func TestFunctionsCatalog(t *testing.T) {
	fs := Functions()
	if len(fs) < 150 {
		t.Fatalf("%d functions", len(fs))
	}
	for _, f := range fs {
		if f.Name == "VLOOKUP" && f.Signature != "VLOOKUP(lookup_value, table_array, col_index_num, [range_lookup])" {
			t.Fatal(f.Signature)
		}
	}
}

func TestHideUnhide(t *testing.T) {
	s := table(t)
	mustApply(t, s, Op{Op: "hide", Axis: "row", Index: 2, Count: 2}, Op{Op: "hide", Axis: "col", Index: 1})
	l, _ := s.Layout("")
	if !eqInts(hiddenRows(t, s), []int{2, 3}) || len(l.Cols) != 1 || !l.Cols[0].Hidden || l.Cols[0].Index != 1 {
		t.Fatalf("%+v", l)
	}
	// it survives a round trip
	n := reopen(t, s)
	l2, _ := n.Layout("")
	if !eqInts(hiddenRows(t, n), []int{2, 3}) || len(l2.Cols) != 1 || !l2.Cols[0].Hidden {
		t.Fatalf("reopened %+v", l2)
	}
	mustApply(t, s, Op{Op: "unhide", Axis: "row", Index: 2, Count: 2}, Op{Op: "unhide", Axis: "col", Index: 1})
	l, _ = s.Layout("")
	if len(hiddenRows(t, s)) != 0 || len(l.Cols) != 0 {
		t.Fatalf("after unhide: %+v", l)
	}
	if _, err := s.Undo(nil); err != nil {
		t.Fatal(err)
	}
	if !eqInts(hiddenRows(t, s), []int{2, 3}) {
		t.Fatal("undo of unhide")
	}
	for _, bad := range []Op{{Op: "hide", Axis: "diag", Index: 0}, {Op: "hide", Axis: "row", Index: -1}, {Op: "hide", Axis: "col", Index: 16383, Count: 5}} {
		if _, err := s.Apply([]Op{bad}, nil); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
}

func TestFilterValuesConditionsAndRows(t *testing.T) {
	s := table(t)
	// A filter over a single cell takes the whole block.
	mustApply(t, s, Op{Op: "filter", Range: &Range{R1: 2, C1: 1, R2: 2, C2: 1}, Criteria: []FilterCriterion{{Col: 2, Values: []string{"rome"}}}})
	info, _ := s.Info()
	f := info.Sheets[0].Filter
	if f == nil || f.Range != (Range{0, 0, 7, 2}) || len(f.Columns) != 1 || f.Columns[0].Col != 2 || !f.Columns[0].Active {
		t.Fatalf("%+v", f)
	}
	// values compare ignoring case: rows with Rome (1,3,7) stay
	if !eqInts(hiddenRows(t, s), []int{2, 4, 5, 6}) {
		t.Fatalf("hidden: %v", hiddenRows(t, s))
	}
	// the drop-down of another column counts only the rows the other columns let through
	vals, err := s.FilterValues("", 1)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, v := range vals.Values {
		got = append(got, fmt.Sprintf("%s:%d:%v", v.Text, v.Count, v.Checked))
	}
	if strings.Join(got, " ") != "1:1:true 6:1:true 10:1:true" {
		t.Fatalf("values: %v", got)
	}
	// the column's own values count every row the others let through, checked or not
	vals, _ = s.FilterValues("", 2)
	got = nil
	for _, v := range vals.Values {
		got = append(got, fmt.Sprintf("%s:%d:%v", v.Text, v.Count, v.Checked))
	}
	if strings.Join(got, " ") != "Milan:2:false Rome:3:true Turin:1:false :1:false" {
		t.Fatalf("own values: %v", got)
	}
	if !vals.Values[3].Blank {
		t.Fatal("the empty cells have their own entry")
	}
	// conditions on another column, and both together
	mustApply(t, s, Op{Op: "filter", Criteria: []FilterCriterion{{Col: 1, Conds: []CondDTO{{Op: CondGreater, Val: "1"}}}}})
	if !eqInts(hiddenRows(t, s), []int{1, 2, 4, 5, 6}) {
		t.Fatalf("gt: %v", hiddenRows(t, s))
	}
	mustApply(t, s, Op{Op: "clearFilter", Cols: []int{2}})
	if !eqInts(hiddenRows(t, s), []int{1, 4}) { // Qty > 1 hides the 1 and the empty cell
		t.Fatalf("cleared one column: %v", hiddenRows(t, s))
	}
	cases := []struct {
		name string
		c    FilterCriterion
		want []int // rows that stay (1-based data rows 1..7)
	}{
		{"equal", FilterCriterion{Col: 1, Conds: []CondDTO{{Op: CondEqual, Val: "5"}}}, []int{2, 5}},
		{"notEqual", FilterCriterion{Col: 1, Conds: []CondDTO{{Op: CondNotEqual, Val: "5"}}}, []int{1, 3, 4, 6, 7}},
		{"less", FilterCriterion{Col: 1, Conds: []CondDTO{{Op: CondLess, Val: "6"}}}, []int{1, 2, 5}},
		{"between and", FilterCriterion{Col: 1, And: true, Conds: []CondDTO{{Op: CondGreaterOrEqual, Val: "5"}, {Op: CondLessOrEqual, Val: "10"}}}, []int{2, 3, 5, 7}}, // 7 holds =B2+B3, which is 6
		{"or", FilterCriterion{Col: 1, Conds: []CondDTO{{Op: CondEqual, Val: "1"}, {Op: CondEqual, Val: "20"}}}, []int{1, 6}},
		{"contains", FilterCriterion{Col: 2, Conds: []CondDTO{{Op: CondContains, Val: "il"}}}, []int{2, 5}},
		{"notContains", FilterCriterion{Col: 2, Conds: []CondDTO{{Op: CondNotContains, Val: "il"}}}, []int{1, 3, 4, 6, 7}},
		{"beginsWith", FilterCriterion{Col: 2, Conds: []CondDTO{{Op: CondBeginsWith, Val: "r"}}}, []int{1, 3, 7}},
		{"endsWith", FilterCriterion{Col: 2, Conds: []CondDTO{{Op: CondEndsWith, Val: "in"}}}, []int{4}},
		{"blank", FilterCriterion{Col: 1, Conds: []CondDTO{{Op: CondBlank}}}, []int{4}},
		{"notBlank", FilterCriterion{Col: 1, Conds: []CondDTO{{Op: CondNotBlank}}}, []int{1, 2, 3, 5, 6, 7}},
		{"values and blank", FilterCriterion{Col: 2, Values: []string{"Turin"}, Blank: true}, []int{4, 6}},
		{"text compare", FilterCriterion{Col: 0, Conds: []CondDTO{{Op: CondGreater, Val: "c"}}}, []int{4, 6, 7}},
	}
	for _, tc := range cases {
		mustApply(t, s, Op{Op: "clearFilter"}, Op{Op: "filter", Criteria: []FilterCriterion{tc.c}})
		var stay []int
		hidden := map[int]bool{}
		for _, r := range hiddenRows(t, s) {
			hidden[r] = true
		}
		for r := 1; r <= 7; r++ {
			if !hidden[r] {
				stay = append(stay, r)
			}
		}
		if !eqInts(stay, tc.want) {
			t.Errorf("%s: rows that stay %v, want %v", tc.name, stay, tc.want)
		}
	}
}

func TestFilterRoundTripUndoAndStructure(t *testing.T) {
	s := table(t)
	mustApply(t, s, Op{Op: "filter", Range: &Range{R1: 0, C1: 0, R2: 7, C2: 2}, Criteria: []FilterCriterion{
		{Col: 2, Values: []string{"Rome", "Turin"}},
		{Col: 1, Conds: []CondDTO{{Op: CondContains, Val: "*"}}},
	}})
	n := reopen(t, s)
	info, _ := n.Info()
	f := info.Sheets[0].Filter
	if f == nil || len(f.Columns) != 2 || f.Columns[0].Col != 1 || f.Columns[0].Conds[0] != (CondDTO{CondContains, "*"}) || f.Columns[1].ValueCount != 2 || f.Columns[1].Values != nil {
		t.Fatalf("reopened filter: %+v", f)
	}
	if !eqInts(hiddenRows(t, n), hiddenRows(t, s)) {
		t.Fatalf("reopened hidden rows: %v vs %v", hiddenRows(t, n), hiddenRows(t, s))
	}
	data, _ := s.Serialize()
	xml := string(unzip(t, data, "xl/worksheets/sheet1.xml"))
	if !strings.Contains(xml, "<autoFilter ref=\"A1:C8\">") || !strings.Contains(xml, "val=\"*~**\"") {
		t.Fatalf("autoFilter xml: %s", xml)
	}
	if !strings.Contains(string(unzip(t, data, "xl/workbook.xml")), "_xlnm._FilterDatabase") {
		t.Fatal("the hidden name of the filter is missing")
	}
	// the filter follows structural changes: a column inserted before it shifts the criteria
	mustApply(t, s, Op{Op: "insertCols", Col: 0})
	info, _ = s.Info()
	f = info.Sheets[0].Filter
	if f.Range != (Range{0, 1, 7, 3}) || f.Columns[0].Col != 2 || f.Columns[1].Col != 3 {
		t.Fatalf("after insertCols: %+v", f)
	}
	// deleting a filtered column drops its criterion
	mustApply(t, s, Op{Op: "deleteCols", Col: 2})
	info, _ = s.Info()
	f = info.Sheets[0].Filter
	if f.Range != (Range{0, 1, 7, 2}) || len(f.Columns) != 1 || f.Columns[0].Col != 2 || f.Columns[0].ValueCount != 2 {
		t.Fatalf("after deleteCols: %+v", f)
	}
	// undo everything: the filter, its hidden name and the hidden rows come back
	for i := 0; i < 2; i++ {
		if _, err := s.Undo(nil); err != nil {
			t.Fatal(err)
		}
	}
	info, _ = s.Info()
	f = info.Sheets[0].Filter
	if f == nil || f.Range != (Range{0, 0, 7, 2}) {
		t.Fatalf("after undo: %+v", f)
	}
	if _, err := s.Undo(nil); err != nil {
		t.Fatal(err)
	}
	info, _ = s.Info()
	if info.Sheets[0].Filter != nil || len(hiddenRows(t, s)) != 0 {
		t.Fatalf("undo of the filter must remove it and show the rows: %+v %v", info.Sheets[0].Filter, hiddenRows(t, s))
	}
	data, _ = s.Serialize()
	if strings.Contains(string(unzip(t, data, "xl/workbook.xml")), "_FilterDatabase") {
		t.Fatal("the hidden name must be undone with the filter")
	}
	if _, err := s.Redo(nil); err != nil {
		t.Fatal(err)
	}
	if len(hiddenRows(t, s)) == 0 {
		t.Fatal("redo")
	}
	// remove: the buttons and the criteria go, the rows come back
	mustApply(t, s, Op{Op: "clearFilter", Mode: "remove"})
	info, _ = s.Info()
	if info.Sheets[0].Filter != nil || len(hiddenRows(t, s)) != 0 {
		t.Fatalf("remove: %+v", info.Sheets[0].Filter)
	}
}

func TestFilterWithAFilterOfAnotherApplication(t *testing.T) {
	// A top 10 and a color filter are kept byte for byte, cannot be evaluated and make a change of
	// the other columns refuse rather than show rows the file hides.
	s := table(t)
	mustApply(t, s, Op{Op: "filter", Range: &Range{R1: 0, C1: 0, R2: 7, C2: 2}})
	sh, _ := s.sheetNamed("")
	af, _ := sh.AutoFilter()
	_ = af
	raw := "<autoFilter ref=\"A1:C8\"><filterColumn colId=\"1\"><top10 top=\"1\" val=\"3\"/></filterColumn></autoFilter>"
	s.mu.Lock()
	sh.SetRawChild("autoFilter", []byte(raw))
	s.mu.Unlock()
	info, _ := s.Info()
	f := info.Sheets[0].Filter
	if f == nil || len(f.Columns) != 1 || !f.Columns[0].Unsupported || !f.Columns[0].Active {
		t.Fatalf("%+v", f)
	}
	_, err := s.Apply([]Op{{Op: "filter", Criteria: []FilterCriterion{{Col: 2, Values: []string{"Rome"}}}}}, nil)
	if err == nil || !strings.HasPrefix(strings.TrimPrefix(err.Error(), "command 1 (filter): "), "unsupported:") {
		t.Fatalf("%v", err)
	}
	// it is kept when something else is written
	mustApply(t, s, set(20, 0, "x"))
	data, _ := s.Serialize()
	if !strings.Contains(string(unzip(t, data, "xl/worksheets/sheet1.xml")), "<top10 top=\"1\" val=\"3\"/>") {
		t.Fatal("the unsupported criterion was not kept")
	}
	// the column's own criterion can be replaced
	mustApply(t, s, Op{Op: "filter", Criteria: []FilterCriterion{{Col: 1, Conds: []CondDTO{{Op: CondGreater, Val: "5"}}}}})
	info, _ = s.Info()
	if info.Sheets[0].Filter.Columns[0].Unsupported {
		t.Fatal("replaced")
	}
}

func TestFilterBareAndShrinkingRange(t *testing.T) {
	s := table(t)
	mustApply(t, s, Op{Op: "hide", Axis: "row", Index: 3})
	// creating the buttons does not show a row hidden by hand
	mustApply(t, s, Op{Op: "filter", Range: &Range{0, 0, 7, 2}})
	if !eqInts(hiddenRows(t, s), []int{3}) {
		t.Fatalf("%v", hiddenRows(t, s))
	}
	mustApply(t, s, Op{Op: "filter", Criteria: []FilterCriterion{{Col: 2, Values: []string{"Rome"}}}})
	// a shorter range: the rows it no longer covers come back
	mustApply(t, s, Op{Op: "filter", Range: &Range{0, 0, 3, 2}})
	for _, r := range hiddenRows(t, s) {
		if r > 3 {
			t.Fatalf("row %d is hidden by a filter that no longer covers it", r)
		}
	}
}

func TestDeleteLastVisibleSheet(t *testing.T) {
	s := newBlank(t)
	mustApply(t, s, Op{Op: "addSheet", NewName: "Two", Index: 9}, Op{Op: "hideSheet", Sheet: "Two"})
	if _, err := s.Apply([]Op{{Op: "deleteSheet", Sheet: "Sheet1"}}, nil); err == nil {
		t.Fatal("deleting the only visible sheet leaves nothing to show")
	}
}

func TestFilterRefusals(t *testing.T) {
	s := table(t)
	for name, op := range map[string]Op{
		"no range":    {Op: "filter"},
		"bad column":  {Op: "filter", Range: &Range{0, 0, 7, 2}, Criteria: []FilterCriterion{{Col: 9, Values: []string{"x"}}}},
		"both":        {Op: "filter", Range: &Range{0, 0, 7, 2}, Criteria: []FilterCriterion{{Col: 1, Values: []string{"x"}, Conds: []CondDTO{{Op: CondBlank}}}}},
		"bad op":      {Op: "filter", Range: &Range{0, 0, 7, 2}, Criteria: []FilterCriterion{{Col: 1, Conds: []CondDTO{{Op: "nope", Val: "x"}}}}},
		"three":       {Op: "filter", Range: &Range{0, 0, 7, 2}, Criteria: []FilterCriterion{{Col: 1, Conds: []CondDTO{{Op: CondEqual}, {Op: CondEqual}, {Op: CondEqual}}}}},
		"blank pair":  {Op: "filter", Range: &Range{0, 0, 7, 2}, Criteria: []FilterCriterion{{Col: 1, Conds: []CondDTO{{Op: CondBlank}, {Op: CondEqual, Val: "1"}}}}},
		"empty block": {Op: "filter", Range: &Range{30, 30, 30, 30}},
		"long value":  {Op: "filter", Range: &Range{0, 0, 7, 2}, Criteria: []FilterCriterion{{Col: 1, Values: []string{strings.Repeat("x", 2000)}}}},
		"bad mode":    {Op: "clearFilter", Mode: "zap"},
	} {
		if _, err := s.Apply([]Op{op}, nil); err == nil && name != "bad mode" {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := s.FilterValues("", 1); err == nil {
		t.Fatal("no filter: FilterValues must fail")
	}
}

func TestSortMultiKeyHeaderAndColumns(t *testing.T) {
	s := newBlank(t)
	rows := [][]string{{"k", "n"}, {"b", "2"}, {"a", "2"}, {"b", "1"}, {"a", "1"}}
	var ops []Op
	for r, row := range rows {
		for c, v := range row {
			ops = append(ops, set(r, c, v))
		}
	}
	mustApply(t, s, ops...)
	mustApply(t, s, Op{Op: "sort", Range: &Range{0, 0, 4, 1}, HasHeader: true, Keys: []SortKey{{Col: 0}, {Col: 1, Desc: true}}})
	if column(t, s, 0, 5) != "k,a,a,b,b" || column(t, s, 1, 5) != "n,2,1,2,1" {
		t.Fatalf("two keys: %s / %s", column(t, s, 0, 5), column(t, s, 1, 5))
	}
	// without a header the first row sorts too
	mustApply(t, s, Op{Op: "sort", Range: &Range{0, 0, 4, 1}, Keys: []SortKey{{Col: 0, Desc: true}}})
	if column(t, s, 0, 5) != "k,b,b,a,a" {
		t.Fatalf("no header: %s", column(t, s, 0, 5))
	}
	// left to right: the columns are reordered by the values of a row
	s2 := newBlank(t)
	mustApply(t, s2, set(0, 0, "name"), set(0, 1, "c"), set(0, 2, "a"), set(0, 3, "b"), set(1, 0, "v"), set(1, 1, "3"), set(1, 2, "1"), set(1, 3, "2"), set(2, 1, "=B2*2"), set(2, 2, "=C2*2"), set(2, 3, "=D2*2"))
	mustApply(t, s2, Op{Op: "sort", Orientation: "columns", Range: &Range{0, 0, 2, 3}, HasHeader: true, Keys: []SortKey{{Row: 0}}})
	if text(t, s2, "", 0, 1) != "a" || text(t, s2, "", 0, 3) != "c" || text(t, s2, "", 1, 1) != "1" || text(t, s2, "", 2, 3) != "6" || text(t, s2, "", 0, 0) != "name" {
		t.Fatalf("columns: %v", []string{text(t, s2, "", 0, 1), text(t, s2, "", 0, 3), text(t, s2, "", 1, 1), text(t, s2, "", 2, 3)})
	}
	if d, _ := s2.Cell("", 2, 1); d.Formula != "=B2*2" {
		t.Fatalf("a formula moved to another column is rebased: %s", d.Formula)
	}
	if _, err := s2.Undo(nil); err != nil {
		t.Fatal(err)
	}
	if text(t, s2, "", 0, 1) != "c" {
		t.Fatal("undo")
	}
	if _, err := s2.Apply([]Op{{Op: "sort", Orientation: "columns", Range: &Range{0, 0, 2, 3}, Keys: []SortKey{{Row: 9}}}}, nil); err == nil {
		t.Fatal("a key row outside the range")
	}
	if _, err := s2.Apply([]Op{{Op: "sort", Orientation: "sideways", Range: &Range{0, 0, 2, 3}}}, nil); err == nil {
		t.Fatal("a bad orientation")
	}
}

func TestSortLeavesHiddenRowsWhereTheyAre(t *testing.T) {
	s := newBlank(t)
	for r, v := range []string{"3", "1", "9", "2"} {
		mustApply(t, s, set(r, 0, v))
	}
	mustApply(t, s, Op{Op: "hide", Axis: "row", Index: 2})
	mustApply(t, s, Op{Op: "sort", Range: &Range{0, 0, 3, 0}})
	if column(t, s, 0, 4) != "1,2,9,3" {
		t.Fatalf("the hidden row must stay: %s", column(t, s, 0, 4))
	}
}

func TestRemoveDuplicates(t *testing.T) {
	s := table(t)
	// all columns: no two rows are equal
	p := mustApply(t, s, Op{Op: "removeDuplicates", Range: &Range{0, 0, 7, 2}, HasHeader: true})
	if p.Count != 0 {
		t.Fatalf("%d", p.Count)
	}
	// by name, ignoring case: "A" repeats "a"
	p = mustApply(t, s, Op{Op: "removeDuplicates", Range: &Range{0, 0, 7, 2}, HasHeader: true, Cols: []int{0}})
	if p.Count != 1 || column(t, s, 0, 8) != "Name,a,b,c,d,e,f," || text(t, s, "", 5, 1) != "20" || text(t, s, "", 7, 1) != "" {
		t.Fatalf("by name: %d %s %s", p.Count, column(t, s, 0, 8), column(t, s, 1, 8))
	}
	// the formula moved up with its row and still points at the same cells (B2, B3 did not move)
	if d, _ := s.Cell("", 6, 1); d.Formula != "=B2+B3" || text(t, s, "", 6, 1) != "6" {
		t.Fatalf("formula: %s", d.Formula)
	}
	if _, err := s.Undo(nil); err != nil {
		t.Fatal(err)
	}
	if column(t, s, 0, 8) != "Name,a,b,c,d,A,e,f" {
		t.Fatalf("undo: %s", column(t, s, 0, 8))
	}
	// a key on the display: 5 and 5 repeat, ignoring the other columns
	p = mustApply(t, s, Op{Op: "removeDuplicates", Range: &Range{0, 0, 7, 2}, HasHeader: true, Cols: []int{1}})
	if p.Count != 1 || text(t, s, "", 5, 1) != "20" {
		t.Fatalf("by qty: %d", p.Count)
	}
	// a hidden row does not take part and stays
	s = newBlank(t)
	mustApply(t, s, set(0, 0, "x"), set(1, 0, "x"), set(2, 0, "y"), set(3, 0, "x"))
	mustApply(t, s, Op{Op: "hide", Axis: "row", Index: 1})
	p = mustApply(t, s, Op{Op: "removeDuplicates", Range: &Range{0, 0, 3, 0}})
	if p.Count != 1 || column(t, s, 0, 4) != "x,x,y," {
		t.Fatalf("hidden: %d %s", p.Count, column(t, s, 0, 4))
	}
	if _, err := s.Apply([]Op{{Op: "removeDuplicates", Range: &Range{0, 0, 3, 0}, Cols: []int{4}}}, nil); err == nil {
		t.Fatal("a key column outside the range")
	}
	mustApply(t, s, Op{Op: "merge", Range: &Range{R1: 2, C1: 0, R2: 2, C2: 1}})
	if _, err := s.Apply([]Op{{Op: "removeDuplicates", Range: &Range{0, 0, 3, 1}}}, nil); err == nil {
		t.Fatal("merged cells")
	}
}

func TestRemoveDuplicatesStopsAtTheUsedRange(t *testing.T) {
	s := newBlank(t)
	mustApply(t, s, set(0, 0, "x"), set(1, 0, "x"), set(2, 0, "y"))
	p := mustApply(t, s, Op{Op: "removeDuplicates", Range: &Range{0, 0, formulaMaxRow, 0}})
	if p.Count != 1 || column(t, s, 0, 3) != "x,y," {
		t.Fatalf("%d %s", p.Count, column(t, s, 0, 3))
	}
}

func TestTabColorAndSheetVisibility(t *testing.T) {
	s := newBlank(t)
	mustApply(t, s, Op{Op: "addSheet", NewName: "Two", Index: 9})
	mustApply(t, s, Op{Op: "tabColor", Sheet: "Two", Color: "#ff8800"})
	info, _ := s.Info()
	if info.Sheets[1].TabColor != "FF8800" || info.Sheets[0].TabColor != "" {
		t.Fatalf("%+v", info.Sheets)
	}
	n := reopen(t, s)
	if i, _ := n.Info(); i.Sheets[1].TabColor != "FF8800" {
		t.Fatal("tab color lost in the file")
	}
	if _, err := s.Apply([]Op{{Op: "tabColor", Sheet: "Two", Color: "orange"}}, nil); err == nil {
		t.Fatal("bad color")
	}
	mustApply(t, s, Op{Op: "tabColor", Sheet: "Two"})
	if i, _ := s.Info(); i.Sheets[1].TabColor != "" {
		t.Fatal("removed")
	}
	if _, err := s.Undo(nil); err != nil {
		t.Fatal(err)
	}
	if i, _ := s.Info(); i.Sheets[1].TabColor != "FF8800" {
		t.Fatal("undo of the removal")
	}
	// visibility
	mustApply(t, s, Op{Op: "hideSheet", Sheet: "Sheet1"})
	if _, err := s.Apply([]Op{{Op: "hideSheet", Sheet: "Two"}}, nil); err == nil {
		t.Fatal("the last visible sheet cannot be hidden")
	}
	if _, err := s.Apply([]Op{{Op: "hideSheet"}}, nil); err == nil {
		t.Fatal("a sheet name is required")
	}
	n = reopen(t, s)
	if i, _ := n.Info(); !i.Sheets[0].Hidden || i.Sheets[1].Hidden {
		t.Fatalf("hidden state lost in the file: %+v", i.Sheets)
	}
	if sh, _ := n.sheetNamed(""); sh.Name != "Two" {
		t.Fatal("the default sheet is the first visible one")
	}
	mustApply(t, s, Op{Op: "unhideSheet", Sheet: "Sheet1"})
	if i, _ := s.Info(); i.Sheets[0].Hidden {
		t.Fatal("unhide")
	}
	if _, err := s.Undo(nil); err != nil {
		t.Fatal(err)
	}
	if i, _ := s.Info(); !i.Sheets[0].Hidden {
		t.Fatal("undo of unhide")
	}
	// a very hidden sheet is left alone
	s.mu.Lock()
	s.wb.Sheets[0].State = "veryHidden"
	s.mu.Unlock()
	if i, _ := s.Info(); !i.Sheets[0].VeryHidden {
		t.Fatal("veryHidden is reported")
	}
	if _, err := s.Apply([]Op{{Op: "unhideSheet", Sheet: "Sheet1"}}, nil); err == nil {
		t.Fatal("very hidden")
	}
}

func TestHiddenSheetIsNeverTheActiveOne(t *testing.T) {
	s := newBlank(t)
	mustApply(t, s, Op{Op: "addSheet", NewName: "Two", Index: 9}, Op{Op: "hideSheet", Sheet: "Sheet1"})
	data, _ := s.Serialize()
	wb := string(unzip(t, data, "xl/workbook.xml"))
	if strings.Contains(wb, "activeTab=\"0\"") {
		t.Fatalf("activeTab points at a hidden sheet: %s", wb)
	}
	if strings.Contains(string(unzip(t, data, "xl/worksheets/sheet1.xml")), "tabSelected=\"1\"") {
		t.Fatal("a hidden sheet must not stay selected")
	}
}

func TestSetStyleCoversTheFormatDialog(t *testing.T) {
	s := newBlank(t)
	tr, fs, sz, name, red, blue, fill := true, false, 14.0, "Arial", "#ff0000", "#0000ff", "#ffff00"
	ind, left, mid, code := 2, "left", "center", "#,##0.00"
	mustApply(t, s, set(0, 0, "x"),
		Op{Op: "setStyle", Range: &Range{0, 0, 0, 0}, Style: &StylePatch{Bold: &tr, Italic: &tr, Underline: &tr, Strike: &tr, FontName: &name, FontSize: &sz, FontColor: &red, Fill: &fill, HAlign: &left, VAlign: &mid, Wrap: &tr, Indent: &ind, NumFmt: &code}},
		Op{Op: "setStyle", Range: &Range{0, 0, 0, 0}, Style: &StylePatch{Border: &xlsxBorder{Edges: []string{"left", "top"}, Style: "thick", Color: red}}},
		Op{Op: "setStyle", Range: &Range{0, 0, 0, 0}, Style: &StylePatch{Border: &xlsxBorder{Edges: []string{"bottom"}, Style: "dashed", Color: blue}}},
	)
	cells, _ := s.Query("", Range{0, 0, 0, 0})
	dto, _ := s.Styles(int(cells[0].Style))
	d := dto[0]
	if !d.Bold || !d.Italic || !d.Underline || !d.Strike || d.FontName != "Arial" || d.FontSize != 14 || d.FontColor != "#ff0000" || d.Fill != "#ffff00" ||
		d.HAlign != "left" || d.VAlign != "center" || !d.Wrap || d.Indent != 2 || d.NumFmt != "#,##0.00" {
		t.Fatalf("%+v", d)
	}
	if d.BorderL != "thick" || d.BorderLCol != "#ff0000" || d.BorderT != "thick" || d.BorderB != "dashed" || d.BorderBCol != "#0000ff" || d.BorderR != "" {
		t.Fatalf("a border per side with its own style and color: %+v", d)
	}
	// turning one off leaves the rest
	mustApply(t, s, Op{Op: "setStyle", Range: &Range{0, 0, 0, 0}, Style: &StylePatch{Bold: &fs, Border: &xlsxBorder{Edges: []string{"none"}}}})
	cells, _ = s.Query("", Range{0, 0, 0, 0})
	dto, _ = s.Styles(int(cells[0].Style))
	if d = dto[0]; d.Bold || !d.Italic || d.BorderL != "" || d.BorderB != "" {
		t.Fatalf("%+v", d)
	}
	n := reopen(t, s)
	cells, _ = n.Query("", Range{0, 0, 0, 0})
	dto, _ = n.Styles(int(cells[0].Style))
	if d = dto[0]; d.FontName != "Arial" || !d.Wrap || d.HAlign != "left" {
		t.Fatalf("reopened: %+v", d)
	}
}

func FuzzApplyWave1(f *testing.F) {
	f.Add("filter", 0, 0, 4, "a", "b", 1)
	f.Add("replace", 0, 0, 2, "1", "x", 0)
	f.Add("removeDuplicates", 0, 0, 3, "", "", 0)
	f.Add("hide", 1, 0, 2, "", "", 0)
	f.Add("clearFilter", 0, 0, 0, "", "", 0)
	f.Add("sort", 0, 0, 3, "", "", 1)
	f.Add("tabColor", 0, 0, 0, "#abcdef", "", 0)
	f.Add("hideSheet", 0, 0, 0, "Sheet1", "", 0)
	f.Fuzz(func(t *testing.T, op string, row, col, count int, a, b string, which int) {
		s := newBlank(t)
		_, _ = s.Apply([]Op{set(0, 0, "h"), set(1, 0, "1"), set(2, 0, "1"), set(3, 0, "=A2+1"), set(1, 1, "x"), set(2, 1, "y")}, nil)
		o := Op{Op: op, Sheet: a, Row: row, Col: col, Count: count, Color: a, With: b, Axis: []string{"row", "col"}[which&1], Index: row, Mode: b,
			Range: &Range{row, col, row + count, col + count}, HasHeader: which&2 != 0, Orientation: b, Cols: []int{col},
			Keys: []SortKey{{Col: col, Row: row}}, Find: &FindQuery{Text: a, Regex: which&4 != 0, WholeWord: which&8 != 0, InFormulas: which&16 != 0, All: which&32 != 0},
			Criteria: []FilterCriterion{{Col: col, Values: []string{a, b}, Blank: which&64 != 0, Conds: []CondDTO{{Op: b, Val: a}}[:which&1]}}}
		_, _ = s.Apply([]Op{o}, &Window{Range: Range{0, 0, 10, 10}})
		_, _ = s.Find(*o.Find)
		_, _ = s.FilterValues("", col)
		_, _ = s.Undo(nil)
		_, _ = s.Redo(nil)
		_, _ = s.Info()
		_, _ = s.Layout("")
		_, _ = s.Serialize()
	})
}

func TestReplaceWorksOnTheStoredNumber(t *testing.T) {
	s := newBlank(t)
	f2, f3, f4 := "0.00", "#,##0.00", `0" kg"`
	mustApply(t, s, set(0, 0, "3.14159"), set(1, 0, "1234.5"), set(2, 0, "5"), set(3, 0, "2024-03-05"))
	mustApply(t, s,
		Op{Op: "setStyle", Range: &Range{0, 0, 0, 0}, Style: &StylePatch{NumFmt: &f2}},
		Op{Op: "setStyle", Range: &Range{1, 0, 1, 0}, Style: &StylePatch{NumFmt: &f3}},
		Op{Op: "setStyle", Range: &Range{2, 0, 2, 0}, Style: &StylePatch{NumFmt: &f4}})
	if text(t, s, "", 0, 0) != "3.14" || text(t, s, "", 1, 0) != "1,234.50" || text(t, s, "", 2, 0) != "5 kg" {
		t.Fatalf("setup: %s %s %s", text(t, s, "", 0, 0), text(t, s, "", 1, 0), text(t, s, "", 2, 0))
	}
	p := mustApply(t, s, Op{Op: "replace", Find: &FindQuery{Text: "3"}, With: "4", Range: &Range{0, 0, 0, 0}})
	if d, _ := s.Cell("", 0, 0); p.Count != 1 || d.Input != "4.14159" || text(t, s, "", 0, 0) != "4.14" {
		t.Fatalf("0.00: %+v %s %s", p, d.Input, text(t, s, "", 0, 0))
	}
	p = mustApply(t, s, Op{Op: "replace", Find: &FindQuery{Text: "4"}, With: "9", Range: &Range{1, 0, 1, 0}})
	if cells, _ := s.Query("", Range{1, 0, 1, 0}); p.Count != 1 || cells[0].Kind != "n" || cells[0].Text != "1,239.50" {
		t.Fatalf("#,##0.00 stays a number: %+v %+v", p, cells)
	}
	p = mustApply(t, s, Op{Op: "replace", Find: &FindQuery{Text: "5"}, With: "6", Range: &Range{2, 0, 2, 0}})
	if cells, _ := s.Query("", Range{2, 0, 2, 0}); p.Count != 1 || cells[0].Kind != "n" || cells[0].Text != "6 kg" {
		t.Fatalf("literal format stays a number: %+v %+v", p, cells)
	}
	// text that is only in the number format cannot be replaced: left alone and counted
	p = mustApply(t, s, Op{Op: "replace", Find: &FindQuery{Text: "kg"}, With: "lb", Range: &Range{2, 0, 2, 0}})
	if p.Count != 0 || p.Skipped != 1 || text(t, s, "", 2, 0) != "6 kg" {
		t.Fatalf("format literal: %+v", p)
	}
	// ... but Find still shows it
	if refs, _ := s.Find(FindQuery{Text: "kg"}); len(refs) != 1 {
		t.Fatalf("find: %v", refs)
	}
	// a result that is not a number leaves the number alone
	p = mustApply(t, s, Op{Op: "replace", Find: &FindQuery{Text: "9"}, With: "x", Range: &Range{1, 0, 1, 0}})
	if cells, _ := s.Query("", Range{1, 0, 1, 0}); p.Count != 0 || p.Skipped != 1 || cells[0].Kind != "n" {
		t.Fatalf("number kept: %+v %+v", p, cells)
	}
	// dates are replaced in the displayed date and stay dates
	p = mustApply(t, s, Op{Op: "replace", Find: &FindQuery{Text: "2024"}, With: "2025", Range: &Range{3, 0, 3, 0}})
	if cells, _ := s.Query("", Range{3, 0, 3, 0}); p.Count != 1 || cells[0].Kind != "n" || !strings.Contains(cells[0].Text, "2025") {
		t.Fatalf("date: %+v %+v", p, cells)
	}
}

func TestCurrentRegionIsLinear(t *testing.T) {
	s := newBlank(t)
	sh, _ := s.sheetNamed("")
	const rows = 100_000
	for r := 0; r < rows; r++ {
		for c := 0; c < 3; c++ {
			sh.Cells[xlsx.Key(r, c)] = xlsx.Cell{V: calc.Number(float64(r))}
		}
	}
	s.invalidateUsed()
	start := time.Now()
	reg, ok := s.currentRegion(sh, rows/2, 1)
	if !ok || reg != (xlsx.Rect{R1: 0, C1: 0, R2: rows - 1, C2: 2}) {
		t.Fatalf("%+v %v", reg, ok)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("100k rows took %v", d)
	}
}

func TestRemoveDuplicatesMovesReferencesLikeACut(t *testing.T) {
	s := newBlank(t)
	mustApply(t, s,
		set(0, 0, "x"), set(1, 0, "x"), set(2, 0, "y"), set(3, 0, "z"),
		set(0, 1, "10"), set(1, 1, "20"), set(2, 1, "30"), set(3, 1, "40"),
		set(2, 2, "=B3+F9"),      // inside the range, on the row that moves up
		set(0, 4, "=B3"),         // outside, to a row that moves
		set(1, 4, "=B2"),         // outside, to the row that is removed
		set(2, 4, "=SUM(B1:B4)")) // a range of several rows
	p := mustApply(t, s, Op{Op: "removeDuplicates", Range: &Range{0, 0, 3, 2}, Cols: []int{0}})
	if p.Count != 1 || column(t, s, 0, 4) != "x,y,z," || column(t, s, 1, 4) != "10,30,40," {
		t.Fatalf("%d %s %s", p.Count, column(t, s, 0, 4), column(t, s, 1, 4))
	}
	// a moved formula keeps pointing at its own row (which moved) and at what it never moved from
	if d, _ := s.Cell("", 1, 2); d.Formula != "=B2+F9" {
		t.Fatalf("moved formula: %s", d.Formula)
	}
	if d, _ := s.Cell("", 0, 4); d.Formula != "=B2" || text(t, s, "", 0, 4) != "30" {
		t.Fatalf("reference to a moved row follows it: %s %s", d.Formula, text(t, s, "", 0, 4))
	}
	if d, _ := s.Cell("", 1, 4); d.Formula != "=#REF!" || text(t, s, "", 1, 4) != "#REF!" {
		t.Fatalf("reference to a removed row: %s %s", d.Formula, text(t, s, "", 1, 4))
	}
	if d, _ := s.Cell("", 2, 4); d.Formula != "=SUM(B1:B4)" {
		t.Fatalf("a range keeps its addresses: %s", d.Formula)
	}
	if _, err := s.Undo(nil); err != nil {
		t.Fatal(err)
	}
	if d, _ := s.Cell("", 0, 4); d.Formula != "=B3" || text(t, s, "", 1, 4) != "20" {
		t.Fatalf("undo: %s", d.Formula)
	}
}

func TestFilterInfoHasNoValueListAndIsCached(t *testing.T) {
	s := table(t)
	mustApply(t, s, Op{Op: "filter", Range: &Range{0, 0, 7, 2}, Criteria: []FilterCriterion{{Col: 2, Values: []string{"Rome", "Turin"}}}})
	p := mustApply(t, s, set(30, 0, "x"))
	f := p.Sheets[0].Filter
	if f == nil || f.Columns[0].Values != nil || f.Columns[0].ValueCount != 2 || !f.Columns[0].Active {
		t.Fatalf("%+v", f)
	}
	p2 := mustApply(t, s, set(31, 0, "y"))
	if p2.Sheets[0].Filter != f {
		t.Fatal("the parsed filter must be reused while the filter does not change")
	}
	mustApply(t, s, Op{Op: "clearFilter"})
	info, _ := s.Info()
	if info.Sheets[0].Filter == f || info.Sheets[0].Filter.Columns != nil {
		t.Fatal("the cache must follow the filter")
	}
}
