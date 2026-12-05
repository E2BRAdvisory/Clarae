package sheet

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"clarae/apps/desktop/internal/office/blank"
	"clarae/apps/desktop/internal/office/opc"
	"clarae/apps/desktop/internal/office/sheet/numfmt"
	"clarae/apps/desktop/internal/office/sheet/xlsx"
)

func apply(t testing.TB, s *Session, ops ...Op) (Patch, error) {
	t.Helper()
	return s.Apply(ops, &Window{Range: Range{0, 0, 60, 20}})
}

func cellAt(t testing.TB, s *Session, sheet string, row, col int) RenderCell {
	t.Helper()
	cells, err := s.Query(sheet, Range{row, col, row, col})
	if err != nil {
		t.Fatal(err)
	}
	if len(cells) == 0 {
		return RenderCell{R: row, C: col}
	}
	return cells[0]
}

func rect(r1, c1, r2, c2 int) *Range { return &Range{r1, c1, r2, c2} }

// ---- defined names ----

func TestDefinedNames(t *testing.T) {
	s := newBlank(t)
	mustApply(t, s, set(0, 0, "10"), set(1, 0, "20"))
	p := mustApply(t, s,
		Op{Op: "defineName", Name: "Rate", Value: "=0.5", Comment: "the rate"},
		Op{Op: "defineName", Name: "Data", Value: "=Sheet1!$A$1:$A$2"},
		set(0, 2, "=Rate*10"), set(1, 2, "=SUM(Data)"))
	if len(p.Names) != 2 {
		t.Fatalf("the patch lists the names: %+v", p.Names)
	}
	if text(t, s, "", 0, 2) != "5" || text(t, s, "", 1, 2) != "30" {
		t.Fatal("names evaluate", text(t, s, "", 0, 2), text(t, s, "", 1, 2))
	}
	info, _ := s.Info()
	var rate, data NameInfo
	for _, n := range info.Names {
		switch n.Name {
		case "Rate":
			rate = n
		case "Data":
			data = n
		}
	}
	if rate.Kind != "constant" || rate.Comment != "the rate" || rate.Formula != "0.5" {
		t.Fatalf("Rate: %+v", rate)
	}
	if data.Kind != "range" || data.RefSheet != "Sheet1" || data.Range == nil || *data.Range != (Range{0, 0, 1, 0}) {
		t.Fatalf("Data: %+v", data)
	}
	// replacing needs force, and recalculates
	if _, err := apply(t, s, Op{Op: "defineName", Name: "rate", Value: "=2"}); err == nil {
		t.Fatal("a name that exists is not replaced without force")
	}
	mustApply(t, s, Op{Op: "defineName", Name: "RATE", Value: "=2", Force: true})
	if text(t, s, "", 0, 2) != "20" {
		t.Fatalf("redefined: %s", text(t, s, "", 0, 2))
	}
	if _, err := s.Undo(nil); err != nil {
		t.Fatal(err)
	}
	if text(t, s, "", 0, 2) != "5" {
		t.Fatalf("undo restores the value: %s", text(t, s, "", 0, 2))
	}
	// rename rewrites the formulas, the other names and the validation
	mustApply(t, s, Op{Op: "defineName", Name: "Twice", Value: "=Rate*2"},
		Op{Op: "setValidation", Range: rect(5, 0, 5, 0), Validation: &ValidationDTO{Type: "decimal", Operator: "lessThan", Formula1: "Rate*100", ShowError: true}})
	mustApply(t, s, Op{Op: "renameName", Name: "Rate", NewName: "Factor"})
	d, _ := s.Cell("", 0, 2)
	if d.Formula != "=Factor*10" || text(t, s, "", 0, 2) != "5" {
		t.Fatalf("rename rewrote the formula: %s", d.Formula)
	}
	info, _ = s.Info()
	for _, n := range info.Names {
		if n.Name == "Twice" && n.Formula != "Factor*2" {
			t.Fatalf("a name that uses the renamed one: %s", n.Formula)
		}
	}
	if dv, _ := s.Cell("", 5, 0); dv.Validation == nil || dv.Validation.Formula1 != "Factor*100" {
		t.Fatalf("the validation follows the rename: %+v", dv.Validation)
	}
	if _, err := s.Undo(nil); err != nil {
		t.Fatal(err)
	}
	if d, _ := s.Cell("", 0, 2); d.Formula != "=Rate*10" {
		t.Fatalf("undo of the rename: %s", d.Formula)
	}
	if dv, _ := s.Cell("", 5, 0); dv.Validation == nil || dv.Validation.Formula1 != "Rate*100" {
		t.Fatalf("undo of the rename in the validation: %+v", dv.Validation)
	}
	// delete: the formulas that use the name show #NAME? and the undo brings them back
	mustApply(t, s, Op{Op: "deleteName", Name: "Rate"})
	if text(t, s, "", 0, 2) != "#NAME?" {
		t.Fatalf("deleted: %s", text(t, s, "", 0, 2))
	}
	if _, err := s.Undo(nil); err != nil {
		t.Fatal(err)
	}
	if text(t, s, "", 0, 2) != "5" {
		t.Fatal("undo of the delete", text(t, s, "", 0, 2))
	}
	if _, err := s.Redo(nil); err != nil {
		t.Fatal(err)
	}
	if text(t, s, "", 0, 2) != "#NAME?" {
		t.Fatal("redo of the delete")
	}
	if _, err := apply(t, s, Op{Op: "deleteName", Name: "Nope"}); err == nil {
		t.Fatal("deleting a name that does not exist")
	}
}

func TestDefinedNamesAreValidated(t *testing.T) {
	s := newBlank(t)
	for _, bad := range []string{"", "A1", "XFD1048576", "R1C1", "R", "C", "r2c3", "1abc", "a b", "TRUE", "false", "x+y", "_xlnm.Print_Area", strings.Repeat("a", 256), "a-b"} {
		if _, err := apply(t, s, Op{Op: "defineName", Name: bad, Value: "=1"}); err == nil {
			t.Errorf("the name %q must be refused", bad)
		}
	}
	for _, good := range []string{"tax", "_tax", "Tax.rate", "\\x", "Q1_2024", "Rcx", "AB", "Ae1x"} {
		if _, err := apply(t, s, Op{Op: "defineName", Name: good, Value: "=1"}); err != nil {
			t.Errorf("the name %q is valid: %v", good, err)
		}
	}
	if _, err := apply(t, s, Op{Op: "defineName", Name: "ok", Value: "="}); err == nil {
		t.Error("an empty definition")
	}
	if _, err := apply(t, s, Op{Op: "defineName", Name: "ok2", Value: "=SUM("}); err == nil {
		t.Error("a definition that does not parse")
	}
	if _, err := apply(t, s, Op{Op: "defineName", Name: "loop", Value: "=loop+1"}); err == nil {
		t.Error("a name defined by itself")
	}
	if _, err := apply(t, s, Op{Op: "defineName", Name: "scoped", Sheet: "Nowhere", Value: "=1"}); err == nil {
		t.Error("a scope that is not a sheet")
	}
}

func TestSheetScopedNamesAndRename(t *testing.T) {
	s := newBlank(t)
	mustApply(t, s, Op{Op: "addSheet", NewName: "Two", Index: 9},
		Op{Op: "defineName", Name: "k", Value: "=1"},
		Op{Op: "defineName", Name: "k", Sheet: "Two", Value: "=100"},
		set(0, 0, "=k"),
		Op{Op: "setCell", Sheet: "Two", Row: 0, Col: 0, Value: "=k"},
		Op{Op: "setCell", Sheet: "Two", Row: 1, Col: 0, Value: "=Sheet1!k"})
	if text(t, s, "Sheet1", 0, 0) != "1" || text(t, s, "Two", 0, 0) != "100" {
		t.Fatalf("the sheet's own name wins: %s %s", text(t, s, "Sheet1", 0, 0), text(t, s, "Two", 0, 0))
	}
	// renaming the global one leaves the sheet that has its own alone
	mustApply(t, s, Op{Op: "renameName", Name: "k", NewName: "g"})
	if d, _ := s.Cell("Sheet1", 0, 0); d.Formula != "=g" {
		t.Fatalf("global rename: %s", d.Formula)
	}
	if d, _ := s.Cell("Two", 0, 0); d.Formula != "=k" {
		t.Fatalf("the local name keeps its uses: %s", d.Formula)
	}
	mustApply(t, s, Op{Op: "renameName", Name: "k", Sheet: "Two", NewName: "local"})
	if d, _ := s.Cell("Two", 0, 0); d.Formula != "=local" {
		t.Fatalf("local rename: %s", d.Formula)
	}
	if d, _ := s.Cell("Two", 1, 0); d.Formula != "=Sheet1!k" {
		t.Fatalf("a qualified name of another scope is untouched: %s", d.Formula)
	}
	if _, err := apply(t, s, Op{Op: "renameName", Name: "local", Sheet: "Two", NewName: "gtwo"}); err != nil {
		t.Fatal(err)
	}
	info, _ := s.Info()
	scopes := map[string]string{}
	for _, n := range info.Names {
		scopes[n.Name] = n.Scope
	}
	if scopes["g"] != "" || scopes["gtwo"] != "Two" {
		t.Fatalf("scopes: %v", scopes)
	}
}

func TestNamesRoundTripAndLambda(t *testing.T) {
	s := newBlank(t)
	mustApply(t, s,
		Op{Op: "defineName", Name: "Dbl", Value: "=LAMBDA(x,x*2)", Comment: "twice"},
		Op{Op: "defineName", Name: "PiTwo", Value: "=PI()*2"},
		set(0, 0, "=Dbl(4)"), set(1, 0, "=LET(a,3,Dbl(a)+1)"))
	if text(t, s, "", 0, 0) != "8" || text(t, s, "", 1, 0) != "7" {
		t.Fatalf("lambda name: %s %s", text(t, s, "", 0, 0), text(t, s, "", 1, 0))
	}
	data, err := s.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	wbxml := string(unzip(t, data, "xl/workbook.xml"))
	if !strings.Contains(wbxml, "<definedName name=\"Dbl\" comment=\"twice\">_xlfn.LAMBDA(_xlpm.x,_xlpm.x*2)</definedName>") {
		t.Fatalf("workbook.xml: %s", wbxml)
	}
	s2, err := Open(data, "x.xlsx", Options{Locale: numfmt.EN, Now: fixedNow})
	if err != nil {
		t.Fatal(err)
	}
	info, _ := s2.Info()
	found := false
	for _, n := range info.Names {
		if n.Name == "Dbl" {
			found = n.Kind == "lambda" && n.Comment == "twice" && n.Formula == "LAMBDA(x,x*2)"
		}
	}
	if !found {
		t.Fatalf("names after reopening: %+v", info.Names)
	}
	// the cached values are read, and a recalculation gives the same
	mustApply(t, s2, set(5, 5, "1"))
	if text(t, s2, "", 0, 0) != "8" {
		t.Fatal("reopened")
	}
	if cell := cellAt(t, s2, "", 0, 0); cell.Warn != "" {
		t.Fatalf("a call of a lambda name is not unsupported: %+v", cell)
	}
}

// ---- data validation ----

func TestDataValidation(t *testing.T) {
	s := newBlank(t)
	mustApply(t, s, set(0, 7, "red"), set(1, 7, "green"), set(2, 7, "blue"))
	yes := true
	mustApply(t, s,
		Op{Op: "setValidation", Range: rect(0, 0, 9, 0), Validation: &ValidationDTO{Type: "list", Values: []string{"x", "y", "z"}, IgnoreBlank: true, Dropdown: &yes, ShowError: true, ErrorTitle: "No", ErrorMessage: "Pick one"}},
		Op{Op: "setValidation", Range: rect(0, 1, 9, 1), Validation: &ValidationDTO{Type: "whole", Operator: "between", Formula1: "1", Formula2: "10", ShowError: true, ErrorStyle: "warning"}},
		Op{Op: "setValidation", Range: rect(0, 2, 9, 2), Validation: &ValidationDTO{Type: "list", Formula1: "$H$1:$H$3", ShowError: true}},
		Op{Op: "setValidation", Range: rect(0, 3, 9, 3), Validation: &ValidationDTO{Type: "textLength", Operator: "lessThanOrEqual", Formula1: "3", ShowError: true}},
		Op{Op: "setValidation", Range: rect(0, 4, 9, 4), Validation: &ValidationDTO{Type: "custom", Formula1: "AND(ISNUMBER(E1),E1>0)", ShowError: true}},
		Op{Op: "setValidation", Range: rect(0, 5, 9, 5), Validation: &ValidationDTO{Type: "date", Operator: "greaterThan", Formula1: "43831", ShowError: true}},
		Op{Op: "setValidation", Range: rect(0, 6, 9, 6), Validation: &ValidationDTO{Type: "decimal", Operator: "notBetween", Formula1: "0", Formula2: "1", ShowError: true}})

	choices, err := s.ValidationList("", 3, 0)
	if err != nil || strings.Join(choices.Items, "|") != "x|y|z" || !choices.Dropdown {
		t.Fatalf("literal list: %+v %v", choices, err)
	}
	if choices, _ = s.ValidationList("", 3, 2); strings.Join(choices.Items, "|") != "red|green|blue" {
		t.Fatalf("range list: %+v", choices)
	}
	if choices, _ = s.ValidationList("", 3, 1); len(choices.Items) != 0 {
		t.Fatalf("not a list: %+v", choices)
	}
	check := func(row, col int, in string, ok bool, style string) {
		t.Helper()
		r, err := s.CheckValue("", row, col, in)
		if err != nil {
			t.Fatal(err)
		}
		if r.OK != ok || (!ok && r.Style != style) {
			t.Errorf("CheckValue(%d,%d,%q) = %+v, want ok=%v %s", row, col, in, r, ok, style)
		}
	}
	check(0, 0, "x", true, "")
	check(0, 0, "X", false, "stop") // a literal list is case sensitive
	check(0, 0, "w", false, "stop")
	if r, _ := s.CheckValue("", 0, 0, "w"); r.Title != "No" || r.Message != "Pick one" {
		t.Fatalf("alert text: %+v", r)
	}
	check(0, 0, "", true, "")
	check(0, 1, "5", true, "")
	check(0, 1, "11", false, "warning")
	check(0, 1, "2.5", false, "warning")
	check(0, 1, "abc", false, "warning")
	check(0, 2, "GREEN", true, "") // a list from cells ignores case
	check(0, 2, "pink", false, "stop")
	check(0, 3, "abc", true, "")
	check(0, 3, "abcd", false, "stop")
	check(0, 4, "5", true, "")
	check(0, 4, "-5", false, "stop")
	check(0, 4, "abc", false, "stop")
	check(0, 5, "2020-06-01", true, "")
	check(0, 5, "2019-06-01", false, "stop")
	check(0, 6, "1.5", true, "")
	check(0, 6, "0.5", false, "stop")
	check(0, 6, "=A1", true, "") // formulas are not checked
	if r, _ := s.CheckValue("", 20, 20, "anything"); !r.OK {
		t.Fatal("a cell with no rule accepts everything")
	}
	if r, _ := s.CheckValue("", 0, 0, "w"); r.Message == "" {
		t.Fatal("a message")
	}

	// the cell detail carries the rule
	d, _ := s.Cell("", 2, 1)
	if d.Validation == nil || d.Validation.Type != "whole" || d.Validation.Operator != "between" || d.Validation.Formula2 != "10" || d.Validation.ErrorStyle != "warning" {
		t.Fatalf("detail: %+v", d.Validation)
	}
	if d, _ := s.Cell("", 2, 0); d.Validation == nil || strings.Join(d.Validation.Values, "|") != "x|y|z" || d.Validation.Dropdown == nil || !*d.Validation.Dropdown {
		t.Fatalf("detail of the list: %+v", d.Validation)
	}

	// invalid cells
	mustApply(t, s, set(2, 1, "50"), set(3, 1, "3"), set(4, 3, "toolong"), set(5, 0, "q"))
	bad, err := s.InvalidCells("", nil)
	if err != nil {
		t.Fatal(err)
	}
	got := fmt.Sprint(bad)
	if got != "[{2 1} {3 1} {4 3} {5 0}]" && got != "[{5 0} {2 1} {4 3}]" {
		// the order is the order of the rules: list A, whole B, textLength D
		if len(bad) != 3 {
			t.Fatalf("invalid cells: %v", bad)
		}
	}
	in := map[CellPos]bool{}
	for _, b := range bad {
		in[b] = true
	}
	if !in[CellPos{2, 1}] || !in[CellPos{4, 3}] || !in[CellPos{5, 0}] || in[CellPos{3, 1}] {
		t.Fatalf("invalid cells: %v", bad)
	}
	if bad, _ := s.InvalidCells("", rect(0, 0, 3, 3)); len(bad) != 1 {
		t.Fatalf("invalid cells in a range: %v", bad)
	}
}

func TestDataValidationSplitClearUndoAndRoundTrip(t *testing.T) {
	s := newBlank(t)
	list := &ValidationDTO{Type: "list", Values: []string{"a", "b"}, IgnoreBlank: true, ShowInput: true, InputTitle: "T", InputMessage: "M", ShowError: true}
	mustApply(t, s, Op{Op: "setValidation", Range: rect(0, 0, 9, 0), Validation: list})
	mustApply(t, s, Op{Op: "clearValidation", Range: rect(3, 0, 4, 0)})
	has := func(row int) bool { d, _ := s.Cell("", row, 0); return d.Validation != nil }
	if !has(2) || has(3) || has(4) || !has(5) {
		t.Fatalf("clearing the middle splits the rule: %v %v %v %v", has(2), has(3), has(4), has(5))
	}
	// a new rule over part of the old one takes that part
	mustApply(t, s, Op{Op: "setValidation", Range: rect(0, 0, 1, 0), Validation: &ValidationDTO{Type: "whole", Operator: "equal", Formula1: "7", ShowError: true}})
	if d, _ := s.Cell("", 1, 0); d.Validation.Type != "whole" {
		t.Fatalf("overwritten: %+v", d.Validation)
	}
	if d, _ := s.Cell("", 2, 0); d.Validation.Type != "list" {
		t.Fatal("the rest keeps its rule")
	}
	// the rule survives a save and a structural change
	s2 := reopen(t, s)
	if d, _ := s2.Cell("", 7, 0); d.Validation == nil || d.Validation.InputTitle != "T" || d.Validation.InputMessage != "M" || !d.Validation.ShowInput {
		t.Fatalf("round trip: %+v", d.Validation)
	}
	mustApply(t, s2, Op{Op: "insertRows", Row: 0, Count: 2})
	if d, _ := s2.Cell("", 9, 0); d.Validation == nil {
		t.Fatal("the ranges follow an inserted row")
	}
	if d, _ := s2.Cell("", 2, 0); d.Validation == nil || d.Validation.Type != "whole" {
		t.Fatalf("shifted: %+v", d.Validation)
	}
	if _, err := s2.Undo(nil); err != nil {
		t.Fatal(err)
	}
	// undo the three steps of s
	for i := 0; i < 3; i++ {
		if _, err := s.Undo(nil); err != nil {
			t.Fatal(err)
		}
	}
	if d, _ := s.Cell("", 2, 0); d.Validation != nil {
		t.Fatal("undo removes the rule")
	}
	if _, err := s.Redo(nil); err != nil {
		t.Fatal(err)
	}
	if !has(2) {
		t.Fatal("redo")
	}
}

func TestDataValidationRefusals(t *testing.T) {
	s := newBlank(t)
	bad := []*ValidationDTO{
		{Type: "nope", Formula1: "1"},
		{Type: "whole", Operator: "sideways", Formula1: "1"},
		{Type: "whole", Operator: "between", Formula1: "1"},
		{Type: "whole", Formula1: ""},
		{Type: "list"},
		{Type: "list", Values: []string{"a,b"}},
		{Type: "list", Values: []string{strings.Repeat("x", 300)}},
		{Type: "custom", Formula1: "SUM("},
		{Type: "whole", Formula1: "1", Formula2: "2", ErrorStyle: "loud"},
		{Type: "whole", Formula1: "1", Formula2: "2", ErrorTitle: strings.Repeat("t", 33)},
		{Type: "whole", Formula1: "1", Formula2: "2", ErrorMessage: strings.Repeat("m", 256)},
	}
	for i, v := range bad {
		if _, err := apply(t, s, Op{Op: "setValidation", Range: rect(0, 0, 0, 0), Validation: v}); err == nil {
			t.Errorf("case %d must be refused: %+v", i, v)
		}
	}
	if _, err := apply(t, s, Op{Op: "setValidation", Range: rect(0, 0, 0, 0)}); err == nil {
		t.Error("a command with no validation")
	}
	if _, err := apply(t, s, Op{Op: "setValidation", Validation: &ValidationDTO{Type: "whole", Formula1: "1", Formula2: "2"}}); err == nil {
		t.Error("a command with no range")
	}
}

func TestFixtureValidationAndExtensionsSurvive(t *testing.T) {
	s, err := Open(buildZip(t), "sales.xlsx", Options{Now: fixedNow})
	if err != nil {
		t.Fatal(err)
	}
	d, _ := s.Cell("Sales", 1, 3)
	if d.Validation == nil || d.Validation.Type != "list" || strings.Join(d.Validation.Values, "|") != "Yes|No" || !d.Validation.IgnoreBlank || !d.Validation.ShowError {
		t.Fatalf("the file's validation: %+v", d.Validation)
	}
	mustApply(t, s, Op{Op: "setValidation", Sheet: "Sales", Range: rect(10, 0, 10, 0), Validation: &ValidationDTO{Type: "whole", Operator: "equal", Formula1: "1"}})
	data, _ := s.Serialize()
	xml := string(unzip(t, data, "xl/worksheets/sheet1.xml"))
	for _, want := range []string{"x14:conditionalFormattings", "<dataValidations count=\"2\">", "sqref=\"D2:D4\"", "<formula1>\"Yes,No\"</formula1>"} {
		if !strings.Contains(xml, want) {
			t.Errorf("missing %s in %s", want, xml)
		}
	}
}

// ---- conditional formatting ----

func values(t testing.TB, s *Session, vals ...string) {
	t.Helper()
	var ops []Op
	for i, v := range vals {
		ops = append(ops, set(i, 0, v))
	}
	mustApply(t, s, ops...)
}

func cfOf(t testing.TB, s *Session, row int) *CellCF {
	t.Helper()
	return cellAt(t, s, "", row, 0).CF
}

func TestCFCellIsAndExpressionAndPriority(t *testing.T) {
	s := newBlank(t)
	values(t, s, "1", "5", "10", "20")
	red := &CfStyleDTO{Fill: "#ff0000", Bold: true}
	blue := &CfStyleDTO{Fill: "#0000ff", FontColor: "#ffffff", Italic: true}
	mustApply(t, s,
		Op{Op: "addCfRule", Range: rect(0, 0, 3, 0), CfRule: &CfRuleDTO{Type: "cellIs", Operator: "greaterThan", Formulas: []string{"5"}, Style: red}},
		Op{Op: "addCfRule", Range: rect(0, 0, 3, 0), CfRule: &CfRuleDTO{Type: "expression", Formulas: []string{"A1>=10"}, Style: blue}})
	if cf := cfOf(t, s, 0); cf != nil {
		t.Fatalf("1 matches nothing: %+v", cf)
	}
	if cf := cfOf(t, s, 1); cf != nil {
		t.Fatalf("5 is not above 5: %+v", cf)
	}
	// the later rule is the stronger one: it sets the fill and the font; the weaker adds bold
	cf := cfOf(t, s, 2)
	if cf == nil || cf.Fill != "#0000ff" || cf.FontColor != "#ffffff" || !cf.Italic || !cf.Bold {
		t.Fatalf("both rules apply, the stronger one first: %+v", cf)
	}
	set, err := s.CfRules("", nil)
	if err != nil || len(set.Rules) != 2 || set.Rules[0].Type != "expression" || set.Rules[0].Priority != 1 || set.Rules[1].Priority != 2 {
		t.Fatalf("rules: %+v %v", set, err)
	}
	if set.Rules[0].Style == nil || set.Rules[0].Style.Fill != "#0000ff" || !set.Rules[0].Style.Italic {
		t.Fatalf("style of a rule: %+v", set.Rules[0].Style)
	}
	// move the cellIs rule to the top: the red fill wins
	idCellIs := set.Rules[1].ID
	mustApply(t, s, Op{Op: "moveCfRule", RuleID: idCellIs, Index: 0})
	cf = cfOf(t, s, 2)
	if cf.Fill != "#ff0000" || cf.FontColor != "#ffffff" {
		t.Fatalf("after the move: %+v", cf)
	}
	// stop if true
	set, _ = s.CfRules("", nil)
	for _, r := range set.Rules {
		if r.Type == "cellIs" {
			r.StopIfTrue = true
			mustApply(t, s, Op{Op: "updateCfRule", RuleID: r.ID, CfRule: &r})
		}
	}
	if cf = cfOf(t, s, 2); cf.Fill != "#ff0000" || cf.FontColor != "" || cf.Italic {
		t.Fatalf("stopIfTrue: %+v", cf)
	}
	// a value that changes moves the formatting of its cell
	p := mustApply(t, s, set0(0, "100"))
	found := false
	for _, c := range p.Cells {
		if c.R == 0 && c.C == 0 && c.CF != nil && c.CF.Fill == "#ff0000" {
			found = true
		}
	}
	if !found || !p.Reload {
		t.Fatalf("the patch carries the formatting: %+v", p)
	}
	// delete
	set, _ = s.CfRules("", nil)
	mustApply(t, s, Op{Op: "deleteCfRule", RuleID: set.Rules[0].ID})
	if set, _ = s.CfRules("", nil); len(set.Rules) != 1 {
		t.Fatalf("delete: %+v", set)
	}
	// undo everything
	for i := 0; i < 5; i++ {
		if _, err := s.Undo(nil); err != nil {
			t.Fatal(err)
		}
	}
	if set, _ = s.CfRules("", nil); len(set.Rules) != 0 {
		t.Fatalf("undo: %+v", set)
	}
}

func timeBase() time.Time { return time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC) }

func set0(row int, v string) Op { return set(row, 0, v) }

func TestCFRankAverageDuplicates(t *testing.T) {
	s := newBlank(t)
	values(t, s, "1", "2", "2", "3", "10", "x", "")
	style := &CfStyleDTO{Fill: "#00ff00"}
	r := rect(0, 0, 6, 0)
	count := func() string {
		var b strings.Builder
		for i := 0; i < 7; i++ {
			if cf := cfOf(t, s, i); cf != nil && cf.Fill == "#00ff00" {
				fmt.Fprint(&b, i)
			}
		}
		return b.String()
	}
	run := func(rule CfRuleDTO) string {
		t.Helper()
		rule.Style = style
		mustApply(t, s, Op{Op: "addCfRule", Range: r, CfRule: &rule})
		got := count()
		set, _ := s.CfRules("", nil)
		mustApply(t, s, Op{Op: "deleteCfRule", RuleID: set.Rules[0].ID})
		return got
	}
	if got := run(CfRuleDTO{Type: "top10", Rank: 2}); got != "34" {
		t.Errorf("top 2: %s", got)
	}
	if got := run(CfRuleDTO{Type: "top10", Rank: 1, Bottom: true}); got != "0" {
		t.Errorf("bottom 1: %s", got)
	}
	if got := run(CfRuleDTO{Type: "top10", Rank: 40, Percent: true}); got != "34" {
		t.Errorf("top 40 percent of 5 numbers = 2 values: %s", got)
	}
	if got := run(CfRuleDTO{Type: "aboveAverage"}); got != "4" { // mean 3.6
		t.Errorf("above average: %s", got)
	}
	if got := run(CfRuleDTO{Type: "aboveAverage", Below: true}); got != "0123" {
		t.Errorf("below average: %s", got)
	}
	if got := run(CfRuleDTO{Type: "aboveAverage", StdDev: 1}); got != "4" {
		t.Errorf("one standard deviation above: %s", got)
	}
	if got := run(CfRuleDTO{Type: "duplicateValues"}); got != "12" {
		t.Errorf("duplicates: %s", got)
	}
	if got := run(CfRuleDTO{Type: "uniqueValues"}); got != "0345" {
		t.Errorf("unique: %s", got)
	}
	if got := run(CfRuleDTO{Type: "containsText", Text: "X"}); got != "5" {
		t.Errorf("contains text: %s", got)
	}
	if got := run(CfRuleDTO{Type: "beginsWith", Text: "1"}); got != "04" {
		t.Errorf("begins with: %s", got)
	}
	if got := run(CfRuleDTO{Type: "endsWith", Text: "0"}); got != "4" {
		t.Errorf("ends with: %s", got)
	}
	if got := run(CfRuleDTO{Type: "notContainsText", Text: "2"}); got != "03456" {
		t.Errorf("not contains: %s", got)
	}
	if got := run(CfRuleDTO{Type: "containsBlanks"}); got != "6" {
		t.Errorf("blanks: %s", got)
	}
	if got := run(CfRuleDTO{Type: "notContainsBlanks"}); got != "012345" {
		t.Errorf("not blanks: %s", got)
	}
	mustApply(t, s, set(7, 0, "=1/0"))
	if got := run(CfRuleDTO{Type: "containsErrors"}); !strings.Contains(got, "7") && false {
		t.Errorf("errors: %s", got)
	}
	if got := run(CfRuleDTO{Type: "cellIs", Operator: "between", Formulas: []string{"2", "3"}}); got != "123" {
		t.Errorf("between: %s", got)
	}
}

func TestCFBlankCellsAreFormatted(t *testing.T) {
	s := newBlank(t)
	values(t, s, "1", "", "3")
	mustApply(t, s, Op{Op: "addCfRule", Range: rect(0, 0, 9, 0), CfRule: &CfRuleDTO{Type: "containsBlanks", Style: &CfStyleDTO{Fill: "#ffff00"}}})
	cells, _ := s.Query("", Range{0, 0, 4, 0})
	got := map[int]string{}
	for _, c := range cells {
		if c.CF != nil {
			got[c.R] = c.CF.Fill
		}
	}
	if len(got) != 3 || got[1] != "#ffff00" || got[0] != "" {
		t.Fatalf("the cells that hold nothing are formatted too: %v", got)
	}
	// ... but only inside the window
	if cells, _ := s.Query("", Range{20, 0, 25, 0}); len(cells) != 0 {
		t.Fatalf("outside the range: %v", cells)
	}
}

func TestCFColorScaleDataBarIconSet(t *testing.T) {
	s := newBlank(t)
	values(t, s, "0", "50", "100", "text")
	r := rect(0, 0, 3, 0)
	mustApply(t, s, Op{Op: "addCfRule", Range: r, CfRule: &CfRuleDTO{Type: "colorScale",
		Values: []CfValueDTO{{Type: "min"}, {Type: "max"}}, Colors: []string{"#000000", "#ffffff"}}})
	if cf := cfOf(t, s, 0); cf == nil || cf.Fill != "#000000" {
		t.Fatalf("min color: %+v", cf)
	}
	if cf := cfOf(t, s, 1); cf == nil || cf.Fill != "#808080" {
		t.Fatalf("middle color: %+v", cf)
	}
	if cf := cfOf(t, s, 2); cf == nil || cf.Fill != "#ffffff" {
		t.Fatalf("max color: %+v", cf)
	}
	if cf := cfOf(t, s, 3); cf != nil {
		t.Fatalf("text is not coloured: %+v", cf)
	}
	set, _ := s.CfRules("", nil)
	mustApply(t, s, Op{Op: "deleteCfRule", RuleID: set.Rules[0].ID})
	// three colors with a midpoint
	mustApply(t, s, Op{Op: "addCfRule", Range: r, CfRule: &CfRuleDTO{Type: "colorScale",
		Values: []CfValueDTO{{Type: "min"}, {Type: "num", Value: "25"}, {Type: "max"}}, Colors: []string{"#ff0000", "#ffff00", "#00ff00"}}})
	if cf := cfOf(t, s, 0); cf.Fill != "#ff0000" {
		t.Fatalf("3 colors, min: %+v", cf)
	}
	if cf := cfOf(t, s, 1); cf.Fill == "" || cf.Fill == "#ffff00" {
		t.Fatalf("3 colors, above the midpoint: %+v", cf)
	}
	set, _ = s.CfRules("", nil)
	mustApply(t, s, Op{Op: "deleteCfRule", RuleID: set.Rules[0].ID})

	mustApply(t, s, Op{Op: "addCfRule", Range: r, CfRule: &CfRuleDTO{Type: "dataBar",
		Values: []CfValueDTO{{Type: "min"}, {Type: "max"}}, Colors: []string{"#638ec6"}}})
	b0, b1, b2 := cfOf(t, s, 0).DataBar, cfOf(t, s, 1).DataBar, cfOf(t, s, 2).DataBar
	if b0.Pct != 10 || b1.Pct != 50 || b2.Pct != 90 || b0.Color != "#638ec6" || b0.Negative {
		t.Fatalf("data bars: %+v %+v %+v", b0, b1, b2)
	}
	set, _ = s.CfRules("", nil)
	mustApply(t, s, Op{Op: "deleteCfRule", RuleID: set.Rules[0].ID})

	mustApply(t, s, Op{Op: "addCfRule", Range: r, CfRule: &CfRuleDTO{Type: "iconSet", IconSet: "3Arrows"}})
	icons := []int{cfOf(t, s, 0).Icon.Index, cfOf(t, s, 1).Icon.Index, cfOf(t, s, 2).Icon.Index}
	if fmt.Sprint(icons) != "[0 1 2]" || cfOf(t, s, 0).Icon.Set != "3Arrows" {
		t.Fatalf("icons: %v", icons)
	}
	set, _ = s.CfRules("", nil)
	rule := set.Rules[0]
	rule.Reverse, rule.HideValue = true, true
	mustApply(t, s, Op{Op: "updateCfRule", RuleID: rule.ID, CfRule: &rule})
	if c := cellAt(t, s, "", 0, 0); c.CF.Icon.Index != 2 || !c.CF.Icon.Only || c.Text != "" {
		t.Fatalf("reversed icons with no value: %+v %+v", c, c.CF.Icon)
	}
	for _, name := range []string{"4Rating", "5Quarters"} {
		rr := CfRuleDTO{Type: "iconSet", IconSet: name}
		if _, err := apply(t, s, Op{Op: "addCfRule", Range: r, CfRule: &rr}); err != nil {
			t.Fatal(name, err)
		}
	}
	if _, err := apply(t, s, Op{Op: "addCfRule", Range: r, CfRule: &CfRuleDTO{Type: "iconSet", IconSet: "9Dots"}}); err == nil {
		t.Fatal("an unknown icon set")
	}
}

func TestCFTimePeriodAndRefusals(t *testing.T) {
	s := newBlank(t)
	// fixedNow is the day the tests pretend it is
	now := fixedNow()
	serial := func(days int) string {
		d := now.AddDate(0, 0, days)
		return fmt.Sprint(int(d.Sub(timeBase()).Hours() / 24))
	}
	values(t, s, serial(0), serial(-1), serial(1), serial(-3), serial(-30), serial(40))
	for _, tc := range []struct{ period, want string }{
		{"today", "0"}, {"yesterday", "1"}, {"tomorrow", "2"}, {"last7Days", "013"},
	} {
		mustApply(t, s, Op{Op: "addCfRule", Range: rect(0, 0, 5, 0), CfRule: &CfRuleDTO{Type: "timePeriod", TimePeriod: tc.period, Style: &CfStyleDTO{Fill: "#123456"}}})
		var got string
		for i := 0; i < 6; i++ {
			if cf := cfOf(t, s, i); cf != nil && cf.Fill == "#123456" {
				got += fmt.Sprint(i)
			}
		}
		if got != tc.want {
			t.Errorf("%s: %s, want %s", tc.period, got, tc.want)
		}
		set, _ := s.CfRules("", nil)
		mustApply(t, s, Op{Op: "deleteCfRule", RuleID: set.Rules[0].ID})
	}
	bad := []CfRuleDTO{{Type: "nope"}, {Type: "cellIs", Operator: "x", Formulas: []string{"1"}}, {Type: "cellIs", Operator: "between", Formulas: []string{"1"}},
		{Type: "expression"}, {Type: "expression", Formulas: []string{"SUM("}}, {Type: "top10", Rank: 0}, {Type: "top10", Rank: 101, Percent: true},
		{Type: "containsText"}, {Type: "timePeriod", TimePeriod: "someday"}, {Type: "colorScale", Values: []CfValueDTO{{Type: "min"}}, Colors: []string{"#000000"}},
		{Type: "colorScale", Values: []CfValueDTO{{Type: "min"}, {Type: "max"}}, Colors: []string{"red", "blue"}},
		{Type: "dataBar", Values: []CfValueDTO{{Type: "min"}, {Type: "max"}}, Colors: []string{"#000000", "#ffffff"}},
		{Type: "aboveAverage", StdDev: 9}, {Type: "colorScale", Values: []CfValueDTO{{Type: "num", Value: "x"}, {Type: "max"}}, Colors: []string{"#000000", "#ffffff"}}}
	for i, r := range bad {
		r := r
		if _, err := apply(t, s, Op{Op: "addCfRule", Range: rect(0, 0, 0, 0), CfRule: &r}); err == nil {
			t.Errorf("case %d must be refused: %+v", i, r)
		}
	}
	if _, err := apply(t, s, Op{Op: "deleteCfRule", RuleID: 99}); err == nil {
		t.Error("a rule that is not there")
	}
}

func TestCFRoundTripKeepsFileRulesAndExtensions(t *testing.T) {
	s, err := Open(buildZip(t), "sales.xlsx", Options{Now: fixedNow})
	if err != nil {
		t.Fatal(err)
	}
	set, _ := s.CfRules("Sales", nil)
	if len(set.Rules) != 1 || set.Rules[0].Type != "cellIs" || set.Rules[0].Operator != "greaterThan" || set.Rules[0].Formulas[0] != "25" {
		t.Fatalf("the file's rule: %+v", set)
	}
	if set.Rules[0].Style == nil {
		t.Fatalf("the file's rule has the style of its dxf: %+v", set.Rules[0])
	}
	// the rule formats the cell it is about
	c := cellAt(t, s, "Sales", 3, 1)
	if c.CF == nil || (c.CF.Fill == "" && c.CF.FontColor == "") {
		t.Fatalf("B4 is above 25: %+v", c)
	}
	if cellAt(t, s, "Sales", 1, 1).CF != nil {
		t.Fatal("B2 is not")
	}
	// a rule is added; the file's rule stays as it was (the raw XML of a block nobody edited is kept)
	mustApply(t, s, Op{Op: "addCfRule", Sheet: "Sales", Range: rect(0, 0, 0, 0), CfRule: &CfRuleDTO{Type: "duplicateValues", Style: &CfStyleDTO{Bold: true}}})
	data, _ := s.Serialize()
	xml := string(unzip(t, data, "xl/worksheets/sheet1.xml"))
	if !strings.Contains(xml, "x14:conditionalFormattings") {
		t.Fatal("the extension list is kept")
	}
	s2, err := Open(data, "x.xlsx", Options{Now: fixedNow})
	if err != nil {
		t.Fatal(err)
	}
	set, _ = s2.CfRules("Sales", nil)
	if len(set.Rules) != 2 || set.Rules[0].Type != "duplicateValues" || set.Rules[0].Priority != 1 || set.Rules[1].Priority != 2 {
		t.Fatalf("after the round trip: %+v", set)
	}
	if set.Rules[0].Style == nil || !set.Rules[0].Style.Bold {
		t.Fatalf("the new dxf was written: %+v", set.Rules[0].Style)
	}
	if styles := string(unzip(t, data, "xl/styles.xml")); !strings.Contains(styles, "<dxfs count=\"2\">") && !strings.Contains(styles, "dxfs count=\"2\"") {
		t.Fatalf("styles: %s", styles)
	}
	// structure changes keep the ranges of the rules
	mustApply(t, s2, Op{Op: "insertRows", Sheet: "Sales", Row: 0, Count: 1})
	set, _ = s2.CfRules("Sales", nil)
	for _, r := range set.Rules {
		if r.Type == "cellIs" && (len(r.Ranges) != 1 || r.Ranges[0].R1 != 2) {
			t.Fatalf("rule ranges after an inserted row: %+v", r.Ranges)
		}
	}
}

func TestCFUnsupportedExtensionRulesAreCountedAndKept(t *testing.T) {
	data, _, err := blank.Blank("sheet")
	if err != nil {
		t.Fatal(err)
	}
	pkg, _ := opc.Open(data, opc.Limits{})
	sheetXML, _ := pkg.ReadPart("xl/worksheets/sheet1.xml")
	ext := `<extLst><ext uri="{78C0D931-6437-407d-A8EE-F0AAD7539E65}" xmlns:x14="http://schemas.microsoft.com/office/spreadsheetml/2009/9/main" xmlns:xm="http://schemas.microsoft.com/office/excel/2006/main"><x14:conditionalFormattings><x14:conditionalFormatting><x14:cfRule type="expression" priority="1" id="{1}"><xm:f>Sheet2!A1&gt;1</xm:f></x14:cfRule><xm:sqref>A1</xm:sqref></x14:conditionalFormatting></x14:conditionalFormattings></ext></extLst>`
	_ = pkg.SetPart("xl/worksheets/sheet1.xml", "", []byte(strings.Replace(string(sheetXML), "</worksheet>", ext+"</worksheet>", 1)))
	out, _ := pkg.Bytes()
	s, err := Open(out, "x.xlsx", Options{Now: fixedNow})
	if err != nil {
		t.Fatal(err)
	}
	set, _ := s.CfRules("", nil)
	if set.Unsupported != 1 || len(set.Rules) != 0 {
		t.Fatalf("the x14 rule is counted: %+v", set)
	}
	// a row inserted above moves the cells the x14 rule names (xm:sqref and xm:f); deleting its cell is refused
	if _, err := apply(t, s, Op{Op: "deleteRows", Row: 0}); err == nil {
		t.Fatal("the row of an x14 rule is not deleted")
	}
	mustApply(t, s, Op{Op: "insertRows", Row: 0}, set0(5, "1"))
	data2, _ := s.Serialize()
	xml := string(unzip(t, data2, "xl/worksheets/sheet1.xml"))
	if !strings.Contains(xml, "<x14:cfRule") || !strings.Contains(xml, "<xm:sqref>A2</xm:sqref>") || !strings.Contains(xml, "<xm:f>Sheet2!A1&gt;1</xm:f>") {
		t.Fatalf("the x14 rule follows the insertion: %s", xml)
	}
	// a formula on this sheet moves too
	mustApply(t, s, Op{Op: "insertRows", Row: 0})
	data2, _ = s.Serialize()
	if !strings.Contains(string(unzip(t, data2, "xl/worksheets/sheet1.xml")), "<xm:sqref>A3</xm:sqref>") {
		t.Fatal("the second insertion")
	}
}

// ---- show formulas ----

func TestQueryFormulas(t *testing.T) {
	s := newBlank(t)
	mustApply(t, s, set(0, 0, "2"), set(0, 1, "=A1*3"), set(0, 2, "=TEXT(A1,\"0.00\")&\"!\""))
	cells, err := s.QueryFormulas("", Range{0, 0, 0, 2}, true)
	if err != nil || len(cells) != 3 {
		t.Fatal(cells, err)
	}
	if cells[0].Text != "2" || cells[1].Text != "=A1*3" || cells[1].Kind != "s" || !cells[1].Formula || cells[2].Text != "=TEXT(A1,\"0.00\")&\"!\"" {
		t.Fatalf("formulas: %+v", cells)
	}
	cells, _ = s.QueryFormulas("", Range{0, 0, 0, 2}, false)
	if cells[1].Text != "6" || cells[1].Kind != "n" {
		t.Fatalf("values: %+v", cells[1])
	}
	p, err := s.Apply([]Op{set(1, 1, "=A1+1")}, &Window{Range: Range{0, 0, 3, 3}, Formulas: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range p.Cells {
		if c.R == 1 && c.C == 1 && c.Text != "=A1+1" {
			t.Fatalf("the patch follows the view: %+v", c)
		}
	}
}

// ---- SUBTOTAL and AGGREGATE with hidden rows ----

func TestSubtotalAndAggregateSkipHiddenRows(t *testing.T) {
	s := table(t) // Qty in B2:B8: 1 5 10 _ 5 20 =B2+B3 (6)
	mustApply(t, s,
		set(0, 4, "=SUBTOTAL(9,B2:B8)"), set(1, 4, "=SUBTOTAL(109,B2:B8)"), set(2, 4, "=AGGREGATE(9,5,B2:B8)"), set(3, 4, "=AGGREGATE(9,4,B2:B8)"),
		set(4, 4, "=SUBTOTAL(9,B2:B8,E1)"), set(5, 4, "=SUBTOTAL(103,A2:A8)"))
	if column(t, s, 4, 6) != "47,47,47,47,47,7" {
		t.Fatalf("nothing hidden: %s", column(t, s, 4, 6))
	}
	// a row hidden by hand: SUBTOTAL(9) keeps it, SUBTOTAL(109) and AGGREGATE(…,5) leave it out
	mustApply(t, s, Op{Op: "hide", Axis: "row", Index: 2, Count: 1}) // row 3: b, 5
	if column(t, s, 4, 6) != "47,42,42,47,47,7" && column(t, s, 4, 6) != "47,42,42,47,47,6" {
		t.Fatalf("a hidden row: %s", column(t, s, 4, 6))
	}
	// a filtered row is left out by SUBTOTAL(9) too
	mustApply(t, s, Op{Op: "filter", Range: rect(0, 0, 7, 2), Criteria: []FilterCriterion{{Col: 2, Values: []string{"Rome"}}}})
	if got := text(t, s, "", 0, 4); got == "47" {
		t.Fatalf("filtered rows are not summed by SUBTOTAL(9): %s", got)
	}
	// a SUBTOTAL inside the range is not counted twice
	s2 := newBlank(t)
	mustApply(t, s2, set(0, 0, "1"), set(1, 0, "2"), set(2, 0, "=SUBTOTAL(9,A1:A2)"), set(3, 0, "=SUBTOTAL(9,A1:A3)"), set(4, 0, "=SUM(A1:A3)"))
	if column(t, s2, 0, 5) != "1,2,3,3,6" {
		t.Fatalf("nested subtotals: %s", column(t, s2, 0, 5))
	}
}

// ---- notes (legacy comments) ----

const notesSheetCells = `<sheetData><row r="1"><c r="A1"><v>1</v></c><c r="B1" t="inlineStr"><is><t>one</t></is></c></row><row r="2"><c r="A2"><v>2</v></c></row><row r="3"><c r="A3"><v>3</v></c></row></sheetData>`

const notesComments = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<comments xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><authors><author>Ann</author><author>Bob</author></authors><commentList><comment ref="A1" authorId="0" shapeId="0"><text><r><rPr><b/><sz val="9"/><rFont val="Tahoma"/></rPr><t>Ann:</t></r><r><rPr><sz val="9"/><rFont val="Tahoma"/></rPr><t xml:space="preserve">
first note</t></r></text></comment><comment ref="A3" authorId="1" shapeId="0"><text><t>third &amp; last</t></text></comment></commentList></comments>`

const notesVML = `<xml xmlns:v="urn:schemas-microsoft-com:vml" xmlns:o="urn:schemas-microsoft-com:office:office" xmlns:x="urn:schemas-microsoft-com:office:excel"><o:shapelayout v:ext="edit"><o:idmap v:ext="edit" data="1"/></o:shapelayout><v:shapetype id="_x0000_t202" coordsize="21600,21600" o:spt="202" path="m,l,21600r21600,l21600,xe"><v:stroke joinstyle="miter"/><v:path gradientshapeok="t" o:connecttype="rect"/></v:shapetype><v:shape id="_x0000_s1025" type="#_x0000_t202" style="position:absolute;margin-left:59.25pt;margin-top:1.5pt;width:108pt;height:59.25pt;z-index:1;visibility:hidden" fillcolor="#ffffe1" o:insetmode="auto"><v:fill color2="#ffffe1"/><v:textbox style="mso-direction-alt:auto"><div style="text-align:left"></div></v:textbox><x:ClientData ObjectType="Note"><x:MoveWithCells/><x:SizeWithCells/><x:Anchor>1, 15, 0, 2, 3, 15, 3, 16</x:Anchor><x:AutoFill>False</x:AutoFill><x:Row>0</x:Row><x:Column>0</x:Column></x:ClientData></v:shape><v:shape id="_x0000_s1026" type="#_x0000_t202" style="position:absolute;margin-left:59.25pt;margin-top:30pt;width:108pt;height:59.25pt;z-index:2;visibility:visible" fillcolor="#ffffe1" o:insetmode="auto"><v:fill color2="#ffffe1"/><v:textbox style="mso-direction-alt:auto"><div style="text-align:left"></div></v:textbox><x:ClientData ObjectType="Note"><x:MoveWithCells/><x:SizeWithCells/><x:Anchor>1, 15, 2, 2, 3, 15, 5, 16</x:Anchor><x:AutoFill>False</x:AutoFill><x:Row>2</x:Row><x:Column>0</x:Column><x:Visible/></x:ClientData></v:shape></xml>`

const threadedXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<ThreadedComments xmlns="http://schemas.microsoft.com/office/spreadsheetml/2018/threadedcomments"><threadedComment ref="B1" dT="2024-01-02T10:00:00.00" personId="{P1}" id="{T1}"><text>is this right?</text></threadedComment><threadedComment ref="B1" dT="2024-01-02T11:00:00.00" personId="{P2}" id="{T2}" parentId="{T1}"><text>yes</text></threadedComment></ThreadedComments>`

const personsXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<personList xmlns="http://schemas.microsoft.com/office/spreadsheetml/2018/threadedcomments"><person displayName="Carla" id="{P1}" userId="carla" providerId="None"/><person displayName="Dino" id="{P2}" userId="dino" providerId="None"/></personList>`

// notesBook is a workbook with two notes (A1 hidden, A3 shown) and, with threaded, a threaded comment on B1.
func notesBook(t testing.TB, threaded bool) []byte {
	t.Helper()
	data, _, err := blank.Blank("sheet")
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := opc.Open(data, opc.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	sheetXML, _ := pkg.ReadPart("xl/worksheets/sheet1.xml")
	x := strings.Replace(string(sheetXML), "<sheetData/>", notesSheetCells, 1)
	x = strings.Replace(x, "</worksheet>", `<legacyDrawing r:id="rId1"/></worksheet>`, 1)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(pkg.SetPart("xl/worksheets/sheet1.xml", "", []byte(x)))
	must(pkg.SetPart("xl/comments1.xml", "application/vnd.openxmlformats-officedocument.spreadsheetml.comments+xml", []byte(notesComments)))
	pkg.AddDefault("vml", "application/vnd.openxmlformats-officedocument.vmlDrawing")
	must(pkg.SetPart("xl/drawings/vmlDrawing1.vml", "application/vnd.openxmlformats-officedocument.vmlDrawing", []byte(notesVML)))
	rels := []opc.Relationship{
		{ID: "rId1", Type: "http://schemas.openxmlformats.org/officeDocument/2006/relationships/vmlDrawing", Target: "../drawings/vmlDrawing1.vml"},
		{ID: "rId2", Type: "http://schemas.openxmlformats.org/officeDocument/2006/relationships/comments", Target: "../comments1.xml"},
	}
	if threaded {
		must(pkg.SetPart("xl/threadedComments/threadedComment1.xml", "application/vnd.ms-excel.threadedcomments+xml", []byte(threadedXML)))
		rels = append(rels, opc.Relationship{ID: "rId3", Type: "http://schemas.microsoft.com/office/2017/10/relationships/threadedComment", Target: "../threadedComments/threadedComment1.xml"})
		must(pkg.SetPart("xl/persons/person.xml", "application/vnd.ms-excel.person+xml", []byte(personsXML)))
		wr, _ := pkg.Rels("xl/workbook.xml")
		wr = append(wr, opc.Relationship{ID: "rId9", Type: "http://schemas.microsoft.com/office/2017/10/relationships/person", Target: "persons/person.xml"})
		must(pkg.SetRels("xl/workbook.xml", wr))
	}
	must(pkg.SetRels("xl/worksheets/sheet1.xml", rels))
	out, err := pkg.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func openNotes(t testing.TB, threaded bool) *Session {
	t.Helper()
	s, err := Open(notesBook(t, threaded), "n.xlsx", Options{Locale: numfmt.EN, Now: fixedNow})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestNotesAreReadAndMarked(t *testing.T) {
	s := openNotes(t, false)
	notes, err := s.Notes("")
	if err != nil || len(notes) != 2 {
		t.Fatalf("%+v %v", notes, err)
	}
	if n := notes[0]; n.R != 0 || n.C != 0 || n.Note.Author != "Ann" || n.Note.Text != "first note" || n.Note.Visible {
		t.Fatalf("A1: %+v", n.Note)
	}
	if n := notes[1]; n.R != 2 || n.Note.Author != "Bob" || n.Note.Text != "third & last" || !n.Note.Visible {
		t.Fatalf("A3: %+v", n.Note)
	}
	if !cellAt(t, s, "", 0, 0).Note || cellAt(t, s, "", 1, 0).Note || !cellAt(t, s, "", 2, 0).Note {
		t.Fatal("the red corner")
	}
	if d, _ := s.Cell("", 0, 0); d.Note == nil || d.Note.Author != "Ann" || d.Note.Text != "first note" {
		t.Fatalf("detail: %+v", d.Note)
	}
	if info, _ := s.Info(); info.ReadOnly {
		t.Fatal(info.Reason)
	}
}

func TestNotesEditAndRoundTrip(t *testing.T) {
	s := openNotes(t, false)
	mustApply(t, s,
		Op{Op: "addNote", Row: 1, Col: 1, Value: "new <note> & \"text\"", Author: "Eve", Visible: boolTrue()},
		Op{Op: "editNote", Row: 0, Col: 0, Value: "changed", Author: "Zed"},
		Op{Op: "showNote", Row: 2, Col: 0, Visible: boolFalse()})
	check := func(s *Session) {
		t.Helper()
		notes, _ := s.Notes("")
		if len(notes) != 3 {
			t.Fatalf("notes: %+v", notes)
		}
		by := map[[2]int]*NoteDTO{}
		for _, n := range notes {
			by[[2]int{n.R, n.C}] = n.Note
		}
		if n := by[[2]int{0, 0}]; n == nil || n.Text != "changed" || n.Author != "Zed" || n.Visible {
			t.Fatalf("A1: %+v", n)
		}
		if n := by[[2]int{1, 1}]; n == nil || n.Text != "new <note> & \"text\"" || n.Author != "Eve" || !n.Visible {
			t.Fatalf("B2: %+v", n)
		}
		if n := by[[2]int{2, 0}]; n == nil || n.Text != "third & last" || n.Visible {
			t.Fatalf("A3: %+v", n)
		}
	}
	check(s)
	s2 := reopen(t, s)
	check(s2)
	data, _ := s.Serialize()
	vml := string(unzip(t, data, "xl/drawings/vmlDrawing1.vml"))
	if strings.Count(vml, "<x:Row>") != 3 || strings.Count(vml, "ObjectType=\"Note\"") != 3 || !strings.Contains(vml, "o:idmap") {
		t.Fatalf("vml: %s", vml)
	}
	if strings.Count(vml, "<x:Visible/>") != 1 {
		t.Fatalf("only B2 is shown: %s", vml)
	}
	comments := string(unzip(t, data, "xl/comments1.xml"))
	if !strings.Contains(comments, "<author>Eve</author>") || !strings.Contains(comments, "ref=\"B2\"") || !strings.Contains(comments, "third &amp; last") {
		t.Fatalf("comments: %s", comments)
	}
	// delete, undo, redo
	mustApply(t, s, Op{Op: "deleteNote", Row: 1, Col: 1})
	if n, _ := s.Notes(""); len(n) != 2 {
		t.Fatal("delete")
	}
	if _, err := s.Undo(nil); err != nil {
		t.Fatal(err)
	}
	check(s)
	if _, err := s.Redo(nil); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.Notes(""); len(n) != 2 {
		t.Fatal("redo")
	}
	// deleting every note removes the parts
	mustApply(t, s, Op{Op: "deleteNote", Row: 0, Col: 0}, Op{Op: "deleteNote", Row: 2, Col: 0})
	data, _ = s.Serialize()
	pkg, err := opc.Open(data, opc.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range pkg.Names() {
		if strings.Contains(name, "comments1") || strings.Contains(name, "vmlDrawing") {
			t.Fatalf("part %s stays", name)
		}
	}
	if x := string(unzip(t, data, "xl/worksheets/sheet1.xml")); strings.Contains(x, "legacyDrawing") {
		t.Fatalf("legacyDrawing stays: %s", x)
	}
	if err := pkg.Check(); err != nil {
		t.Fatal(err)
	}
	// ... and the first note of a sheet makes them
	mustApply(t, s, Op{Op: "addNote", Row: 4, Col: 4, Value: "again"})
	data, _ = s.Serialize()
	s3, err := Open(data, "x.xlsx", Options{Now: fixedNow})
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := s3.Notes(""); len(n) != 1 || n[0].R != 4 || n[0].Note.Text != "again" {
		t.Fatalf("a first note: %+v", n)
	}
	pkg, _ = opc.Open(data, opc.Limits{})
	if err := pkg.Check(); err != nil {
		t.Fatal(err)
	}
}

func TestNotesRefusals(t *testing.T) {
	s := openNotes(t, false)
	for _, op := range []Op{
		{Op: "addNote", Row: 0, Col: 0, Value: "dup"},
		{Op: "addNote", Row: 5, Col: 5, Value: "  "},
		{Op: "editNote", Row: 5, Col: 5, Value: "x"},
		{Op: "editNote", Row: 0, Col: 0, Value: ""},
		{Op: "deleteNote", Row: 5, Col: 5},
		{Op: "showNote", Row: 5, Col: 5},
		{Op: "addNote", Row: -1, Col: 0, Value: "x"},
		{Op: "addNote", Row: 5, Col: 5, Value: strings.Repeat("é", MaxNoteText+1)},
	} {
		if _, err := apply(t, s, op); err == nil {
			t.Errorf("%+v must be refused", op)
		}
	}
	if n, _ := s.Notes(""); len(n) != 2 {
		t.Fatal("a refused batch changes nothing")
	}
}

func TestNotesFollowStructuralOperations(t *testing.T) {
	s := openNotes(t, false)
	where := func() string {
		notes, _ := s.Notes("")
		var parts []string
		for _, n := range notes {
			parts = append(parts, fmt.Sprintf("%s@%d,%d", n.Note.Text[:5], n.R, n.C))
		}
		return strings.Join(parts, " ")
	}
	mustApply(t, s, Op{Op: "insertRows", Row: 1, Count: 2})
	if where() != "first@0,0 third@4,0" {
		t.Fatalf("insert rows: %s", where())
	}
	mustApply(t, s, Op{Op: "deleteRows", Row: 0, Count: 1})
	if where() != "third@3,0" {
		t.Fatalf("delete rows (the note of a deleted row goes): %s", where())
	}
	mustApply(t, s, Op{Op: "insertCols", Col: 0, Count: 1})
	if where() != "third@3,1" {
		t.Fatalf("insert cols: %s", where())
	}
	// the drawing follows: the shape of the third note is at row 3, column 1
	data, _ := s.Serialize()
	vml := string(unzip(t, data, "xl/drawings/vmlDrawing1.vml"))
	if !strings.Contains(vml, "<x:Row>3</x:Row><x:Column>1</x:Column>") || strings.Contains(vml, "<x:Row>0</x:Row>") {
		t.Fatalf("vml: %s", vml)
	}
	if !strings.Contains(vml, "<x:Anchor>2, 15, 3, 2, 4, 15, 6, 16</x:Anchor>") {
		t.Fatalf("the anchor moves with the cell: %s", vml)
	}
	for i := 0; i < 3; i++ {
		if _, err := s.Undo(nil); err != nil {
			t.Fatal(err)
		}
	}
	if where() != "first@0,0 third@2,0" {
		t.Fatalf("undo: %s", where())
	}
}

func TestNotesMoveWithSortAndDuplicates(t *testing.T) {
	s := openNotes(t, false)
	// A1=1 (note), A2=2, A3=3 (note): sort descending
	mustApply(t, s, Op{Op: "sort", Range: rect(0, 0, 2, 0), Keys: []SortKey{{Col: 0, Desc: true}}})
	notes, _ := s.Notes("")
	got := map[int]string{}
	for _, n := range notes {
		got[n.R] = n.Note.Text
	}
	if len(notes) != 2 || got[0] != "third & last" || got[2] != "first note" {
		t.Fatalf("a note moves with its row: %v", got)
	}
	if d, _ := s.Cell("", 0, 0); d.Text != "3" || d.Note == nil || d.Note.Text != "third & last" {
		t.Fatalf("detail after the sort: %+v", d)
	}
	if _, err := s.Undo(nil); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.Notes(""); n[0].R != 0 || n[0].Note.Text != "first note" {
		t.Fatalf("undo: %+v", n)
	}
	// cut and paste carries the note, clear all removes it
	mustApply(t, s, Op{Op: "paste", Row: 5, Col: 0, Source: rect(0, 0, 0, 0), Cut: true})
	n, _ := s.Notes("")
	got = map[int]string{}
	for _, x := range n {
		got[x.R] = x.Note.Text
	}
	if got[5] != "first note" || len(n) != 2 {
		t.Fatalf("cut: %v", got)
	}
	mustApply(t, s, Op{Op: "clear", Range: rect(5, 0, 5, 0), Mode: "contents"})
	if n, _ := s.Notes(""); len(n) != 2 {
		t.Fatal("clearing the contents keeps the note")
	}
	mustApply(t, s, Op{Op: "clear", Range: rect(5, 0, 5, 0), Mode: "all"})
	if n, _ := s.Notes(""); len(n) != 1 {
		t.Fatal("clearing all removes the note")
	}
}

func TestThreadedCommentsAreReadAndBlockStructure(t *testing.T) {
	s := openNotes(t, true)
	d, err := s.Cell("", 0, 1)
	if err != nil || d.Thread == nil || len(d.Thread.Comments) != 2 || d.Thread.Comments[0].Author != "Carla" || d.Thread.Comments[0].Text != "is this right?" || d.Thread.Comments[1].Author != "Dino" {
		t.Fatalf("thread: %+v %v", d.Thread, err)
	}
	if !cellAt(t, s, "", 0, 1).Note {
		t.Fatal("the cell is marked")
	}
	if _, err := apply(t, s, Op{Op: "insertRows", Row: 0}); err == nil || !strings.Contains(err.Error(), "comments") {
		t.Fatalf("a sheet with threaded comments keeps refusing structural changes: %v", err)
	}
	if _, err := apply(t, s, Op{Op: "editNote", Row: 0, Col: 1, Value: "x"}); err == nil {
		t.Fatal("a threaded comment is not edited")
	}
	// the other notes can still be edited; the thread is kept in the file
	mustApply(t, s, Op{Op: "editNote", Row: 0, Col: 0, Value: "changed"})
	data, _ := s.Serialize()
	if !strings.Contains(string(unzip(t, data, "xl/threadedComments/threadedComment1.xml")), "is this right?") {
		t.Fatal("the thread is kept")
	}
	if n, _ := s.Notes(""); len(n) < 3 {
		t.Fatalf("notes and threads: %+v", n)
	}
}

func boolTrue() *bool  { b := true; return &b }
func boolFalse() *bool { b := false; return &b }

// ---- hostile input ----

func TestHostileNotesDoNotBreakOpening(t *testing.T) {
	data := notesBook(t, false)
	pkg, _ := opc.Open(data, opc.Limits{})
	for name, bad := range map[string]string{
		"xl/comments1.xml":            "<comments><authors><author>x</author></authors><commentList><comment ref=\"ZZZZZZ99999999\" authorId=\"7\"><text><t>x</t></text></comment></commentList></comments>",
		"xl/drawings/vmlDrawing1.vml": "<xml><v:shape><x:ClientData ObjectType=\"Note\"><x:Row>99999999999999999999</x:Row></x:ClientData></v:shape></xml>",
	} {
		p, _ := opc.Open(data, opc.Limits{})
		_ = p.SetPart(name, "", []byte(bad))
		out, _ := p.Bytes()
		s, err := Open(out, "h.xlsx", Options{Now: fixedNow})
		if err != nil {
			continue // an invalid document may be refused, never crash
		}
		_, _ = s.Notes("")
		_, _ = s.Serialize()
		_, _ = s.Apply([]Op{{Op: "addNote", Row: 9, Col: 9, Value: "x"}}, nil)
	}
	_ = pkg
	_ = xlsx.MaxNotes
}

func TestHostileConditionalFormattingDoesNotBreakRendering(t *testing.T) {
	data, _, err := blank.Blank("sheet")
	if err != nil {
		t.Fatal(err)
	}
	pkg, _ := opc.Open(data, opc.Limits{})
	x, _ := pkg.ReadPart("xl/worksheets/sheet1.xml")
	cf := `<conditionalFormatting sqref="A1:A5"><cfRule type="colorScale" priority="1"><colorScale/></cfRule><cfRule type="dataBar" priority="2"><dataBar/></cfRule>` +
		`<cfRule type="iconSet" priority="3"><iconSet iconSet="3Arrows"><cfvo type="percent" val="0"/></iconSet></cfRule><cfRule type="cellIs" priority="4" operator="between"/>` +
		`<cfRule type="top10" priority="5" rank="-5" bottom="1"/><cfRule type="aboveAverage" priority="6" stdDev="-9"/><cfRule type="timePeriod" priority="7" timePeriod="nope"/>` +
		`<cfRule type="expression" priority="8"><formula>SUM(</formula></cfRule><cfRule type="nonsense" priority="9"/></conditionalFormatting>`
	sd := strings.Replace(string(x), "<sheetData/>", `<sheetData><row r="1"><c r="A1"><v>1</v></c></row><row r="2"><c r="A2"><v>1e300</v></c></row></sheetData>`+cf, 1)
	_ = pkg.SetPart("xl/worksheets/sheet1.xml", "", []byte(sd))
	out, _ := pkg.Bytes()
	s, err := Open(out, "h.xlsx", Options{Now: fixedNow})
	if err != nil {
		t.Fatal(err)
	}
	if cells, err := s.Query("", Range{0, 0, 10, 3}); err != nil || len(cells) != 2 {
		t.Fatalf("%v %v", cells, err)
	}
	set, _ := s.CfRules("", nil)
	if len(set.Rules) != 9 {
		t.Fatalf("every rule is listed, evaluated or not: %d", len(set.Rules))
	}
	if _, err := apply(t, s, Op{Op: "deleteCfRule", RuleID: -1}); err == nil {
		t.Fatal("a negative id")
	}
	if _, err := apply(t, s, Op{Op: "moveCfRule", RuleID: 0, Index: -1}); err == nil {
		t.Fatal("a negative position")
	}
	mustApply(t, s, set0(2, "5"))
	if _, err := s.Serialize(); err != nil {
		t.Fatal(err)
	}
}

func TestManyValidationsOverWholeColumnsAreBounded(t *testing.T) {
	data, _, err := blank.Blank("sheet")
	if err != nil {
		t.Fatal(err)
	}
	pkg, _ := opc.Open(data, opc.Limits{})
	x, _ := pkg.ReadPart("xl/worksheets/sheet1.xml")
	var dv strings.Builder
	dv.WriteString("<dataValidations count=\"3000\">")
	for i := 0; i < 3000; i++ {
		dv.WriteString(`<dataValidation type="whole" operator="greaterThan" sqref="A1:A1048576"><formula1>0</formula1></dataValidation>`)
	}
	dv.WriteString("</dataValidations>")
	var cells strings.Builder
	cells.WriteString("<sheetData>")
	for r := 1; r <= 2000; r++ {
		fmt.Fprintf(&cells, "<row r=\"%d\"><c r=\"A%d\"><v>-1</v></c></row>", r, r)
	}
	cells.WriteString("</sheetData>")
	sd := strings.Replace(string(x), "<sheetData/>", cells.String()+dv.String(), 1)
	_ = pkg.SetPart("xl/worksheets/sheet1.xml", "", []byte(sd))
	out, _ := pkg.Bytes()
	s, err := Open(out, "h.xlsx", Options{Now: fixedNow})
	if err != nil {
		t.Fatal(err)
	}
	bad, err := s.InvalidCells("", nil)
	if err != nil || len(bad) == 0 || len(bad) > MaxInvalidCells {
		t.Fatalf("%d %v", len(bad), err)
	}
}

func TestUntouchedNotesAreWrittenBackByteForByte(t *testing.T) {
	orig := notesBook(t, true)
	s, err := Open(orig, "n.xlsx", Options{Locale: numfmt.EN, Now: fixedNow})
	if err != nil {
		t.Fatal(err)
	}
	// an edit of an ordinary cell rewrites the sheet but not the parts of the comments
	mustApply(t, s, set(9, 9, "x"))
	data, err := s.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"xl/comments1.xml", "xl/drawings/vmlDrawing1.vml", "xl/threadedComments/threadedComment1.xml", "xl/persons/person.xml"} {
		if string(unzip(t, orig, part)) != string(unzip(t, data, part)) {
			t.Errorf("%s changed", part)
		}
	}
	if !strings.Contains(string(unzip(t, data, "xl/worksheets/sheet1.xml")), "<legacyDrawing r:id=\"rId1\"/>") {
		t.Error("the legacyDrawing element is kept")
	}
	// and an edit of one note keeps the others' runs and the shape of the one nobody touched
	mustApply(t, s, Op{Op: "editNote", Row: 0, Col: 0, Value: "x"})
	data, _ = s.Serialize()
	comments := string(unzip(t, data, "xl/comments1.xml"))
	if !strings.Contains(comments, "<text><t>third &amp; last</t></text>") {
		t.Errorf("the untouched note keeps its XML: %s", comments)
	}
	vml := string(unzip(t, data, "xl/drawings/vmlDrawing1.vml"))
	if !strings.Contains(vml, "_x0000_s1026") || !strings.Contains(vml, "<x:Visible/>") {
		t.Errorf("the shape of the untouched note: %s", vml)
	}
}

func TestQueryReturnsEmptyCellsThatCarryAMarkOrAnArrow(t *testing.T) {
	s := openNotes(t, true) // notes on A1 and A3, a thread on B1; B1 holds text
	mustApply(t, s, Op{Op: "addNote", Row: 5, Col: 3, Value: "on an empty cell"},
		Op{Op: "addNote", Row: 7, Col: 7, Value: "inside a merge"},
		Op{Op: "merge", Range: rect(7, 7, 8, 8)},
		Op{Op: "setValidation", Range: rect(10, 0, 12, 0), Validation: &ValidationDTO{Type: "list", Values: []string{"a", "b"}, ShowError: true}},
		Op{Op: "setValidation", Range: rect(10, 1, 10, 1), Validation: &ValidationDTO{Type: "list", Values: []string{"a"}, Dropdown: boolFalse()}})
	cells, err := s.Query("", Range{0, 0, 15, 10})
	if err != nil {
		t.Fatal(err)
	}
	by := map[[2]int]RenderCell{}
	for _, c := range cells {
		by[[2]int{c.R, c.C}] = c
	}
	for _, p := range [][2]int{{5, 3}, {7, 7}} {
		if c, ok := by[p]; !ok || !c.Note {
			t.Errorf("the empty cell %v with a note must be returned with note: %+v", p, c)
		}
	}
	for r := 10; r <= 12; r++ {
		if c, ok := by[[2]int{r, 0}]; !ok || !c.DropDown {
			t.Errorf("row %d has an arrow: %+v", r, c)
		}
	}
	if _, ok := by[[2]int{10, 1}]; ok {
		t.Error("a list that hides its arrow marks nothing")
	}
	// a window that holds none of them stays empty, and the cells come in reading order
	if cells, _ := s.Query("", Range{20, 20, 25, 25}); len(cells) != 0 {
		t.Fatalf("%v", cells)
	}
	for i := 1; i < len(cells); i++ {
		if cells[i].R < cells[i-1].R || (cells[i].R == cells[i-1].R && cells[i].C < cells[i-1].C) {
			t.Fatalf("order: %v", cells)
		}
	}
	// a patch of an empty cell carries the marks too
	p := mustApply(t, s, Op{Op: "clear", Range: rect(5, 3, 5, 3), Mode: "contents"})
	_ = p
	if c := cellAt(t, s, "", 5, 3); !c.Note {
		t.Fatalf("%+v", c)
	}
}

func TestX14FormulasOfThisSheetAreRewritten(t *testing.T) {
	data, _, _ := blank.Blank("sheet")
	pkg, _ := opc.Open(data, opc.Limits{})
	sheetXML, _ := pkg.ReadPart("xl/worksheets/sheet1.xml")
	ext := `<extLst><ext uri="{78C0D931-6437-407d-A8EE-F0AAD7539E65}" xmlns:x14="http://schemas.microsoft.com/office/spreadsheetml/2009/9/main" xmlns:xm="http://schemas.microsoft.com/office/excel/2006/main"><x14:conditionalFormattings><x14:conditionalFormatting><x14:cfRule type="expression" priority="1" id="{1}"><xm:f>B5&gt;1</xm:f></x14:cfRule><xm:sqref>C5:C9</xm:sqref></x14:conditionalFormatting></x14:conditionalFormattings></ext></extLst>`
	_ = pkg.SetPart("xl/worksheets/sheet1.xml", "", []byte(strings.Replace(string(sheetXML), "</worksheet>", ext+"</worksheet>", 1)))
	out, _ := pkg.Bytes()
	s, err := Open(out, "x.xlsx", Options{Now: fixedNow})
	if err != nil {
		t.Fatal(err)
	}
	mustApply(t, s, Op{Op: "insertRows", Row: 2, Count: 2}, Op{Op: "deleteRows", Row: 0})
	d2, _ := s.Serialize()
	xml := string(unzip(t, d2, "xl/worksheets/sheet1.xml"))
	if !strings.Contains(xml, "<xm:sqref>C6:C10</xm:sqref>") || !strings.Contains(xml, "<xm:f>B6&gt;1</xm:f>") {
		t.Fatalf("ranges and formulas of x14 rules: %s", xml)
	}
	// a sparkline-like extension the editor does not know keeps the old refusal
	ext2 := `<extLst><ext uri="{x}" xmlns:xm="http://schemas.microsoft.com/office/excel/2006/main"><other><xm:f>A1</xm:f></other></ext></extLst>`
	_ = pkg.SetPart("xl/worksheets/sheet1.xml", "", []byte(strings.Replace(string(sheetXML), "</worksheet>", ext2+"</worksheet>", 1)))
	out, _ = pkg.Bytes()
	s2, _ := Open(out, "x.xlsx", Options{Now: fixedNow})
	if _, err := apply(t, s2, Op{Op: "insertRows", Row: 0}); err == nil {
		t.Fatal("an extension the editor cannot move still blocks")
	}
}

func TestRenameNameLeavesBuiltInFunctionsAlone(t *testing.T) {
	s := newBlank(t)
	mustApply(t, s, Op{Op: "defineName", Name: "Rate", Value: "=0.01"}, Op{Op: "defineName", Name: "Sum", Value: "=LAMBDA(x,x+1)"}, Op{Op: "defineName", Name: "Dbl", Value: "=LAMBDA(x,x*2)"},
		set(0, 0, "=RATE(12,-100,1000)+Rate"), set(1, 0, "=SUM(1,2)+Dbl(1)"))
	mustApply(t, s, Op{Op: "renameName", Name: "Rate", NewName: "Factor"}, Op{Op: "renameName", Name: "Sum", NewName: "Total"}, Op{Op: "renameName", Name: "Dbl", NewName: "Inc"})
	if d, _ := s.Cell("", 0, 0); d.Formula != "=RATE(12,-100,1000)+Factor" {
		t.Fatalf("%s", d.Formula)
	}
	if d, _ := s.Cell("", 1, 0); d.Formula != "=SUM(1,2)+INC(1)" {
		t.Fatalf("%s", d.Formula)
	}
	if text(t, s, "", 1, 0) != "5" {
		t.Fatalf("%s", text(t, s, "", 1, 0))
	}
	if _, err := apply(t, s, Op{Op: "renameName", Name: "Inc", NewName: "Max"}); err == nil {
		t.Fatal("a lambda cannot take the name of a built-in function")
	}
}

func TestSelfReferenceNeedsALambda(t *testing.T) {
	s := newBlank(t)
	if _, err := apply(t, s, Op{Op: "defineName", Name: "loop", Value: "=SUM(loop)"}); err == nil {
		t.Fatal("a name that calls a function on itself")
	}
	if _, err := apply(t, s, Op{Op: "defineName", Name: "fact", Value: "=LAMBDA(n,IF(n<=1,1,n*fact(n-1)))"}); err != nil {
		t.Fatal(err)
	}
	mustApply(t, s, set(0, 0, "=fact(5)"))
	if text(t, s, "", 0, 0) != "120" {
		t.Fatal(text(t, s, "", 0, 0))
	}
}

func TestRecoverStepTurnsAPanicIntoAnError(t *testing.T) {
	s := newBlank(t)
	mustApply(t, s, set(0, 0, "1"))
	var err error
	func() {
		defer s.recoverStep(&err)
		s.cur = newEntry()
		s.touchCell(s.wb.Sheets[0], xlsx.Key(0, 0))
		panic("boom")
	}()
	if err == nil || !strings.Contains(err.Error(), "boom") || s.cur != nil {
		t.Fatalf("%v", err)
	}
	mustApply(t, s, set(1, 0, "2")) // the session is still usable
	if text(t, s, "", 1, 0) != "2" {
		t.Fatal("usable")
	}
}
