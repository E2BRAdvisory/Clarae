package sheet

import (
	"strings"
	"testing"

	"clarae/apps/desktop/internal/office/chart"
)

func TestRenamingTheSheetOfAPivotKeepsThePivot(t *testing.T) {
	s := openBook(t, buildPivotBook(t, pivotBook{}))
	id := onePivot(t, s).ID
	mustApply(t, s, Op{Op: "renameSheet", Sheet: "Pivot", NewName: "Report"})
	pi := onePivot(t, s)
	if pi.Sheet != "Report" || pi.ID != id || pi.ReadOnlyReason != "" {
		t.Fatalf("the pivot must follow its sheet: %+v", pi)
	}
	if _, err := s.Apply([]Op{{Op: "setCell", Sheet: "Report", Row: 3, Col: 0, Value: "x"}}, nil); err == nil {
		t.Fatal("the cells are still the pivot's")
	}
	mustApply(t, s, Op{Op: "setCell", Sheet: "Sheet1", Row: 1, Col: 2, Value: "100"}, Op{Op: "refreshPivot", PivotID: id})
	eqGrid(t, grid(t, s, "Report", 2, 0, 6, 1), [][]string{{"Row Labels", "Sum of Amount"}, {"East", "3"}, {"North", "122"}, {"South", "12"}, {"Grand Total", "137"}})
	out, err := s.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	if got := onePivot(t, openBook(t, out)); got.Sheet != "Report" || got.ReadOnlyReason != "" || got.Stale {
		t.Fatalf("saved: %+v", got)
	}
	// undo brings the old name back with the pivot on it
	for i := 0; i < 2; i++ {
		if _, err := s.Undo(nil); err != nil {
			t.Fatal(err)
		}
	}
	if got := onePivot(t, s); got.Sheet != "Pivot" {
		t.Fatalf("undo: %+v", got)
	}
	mustApply(t, s, Op{Op: "refreshPivot", PivotID: id})
	if _, err := s.Redo(nil); err == nil {
		// the refresh cleared the redo list: nothing to redo
		t.Fatal("redo after a new command")
	}
}

func TestChartOverBudgetIsReportedWithoutValues(t *testing.T) {
	// 12 series of 100,000 points in the cache: over the 1,000,000 of a chart, from a few hundred bytes
	var sers strings.Builder
	for i := 0; i < 12; i++ {
		sers.WriteString("<c:ser><c:idx val=\"" + string(rune('0'+i%10)) + "\"/><c:order val=\"0\"/><c:val><c:numRef><c:f>Sheet1!$B$2:$B$4</c:f><c:numCache><c:ptCount val=\"100000\"/><c:pt idx=\"0\"><c:v>1</c:v></c:pt></c:numCache></c:numRef></c:val></c:ser>")
	}
	big := strings.Replace(testChart, "<c:axId val=\"1\"/><c:axId val=\"2\"/></c:barChart>", sers.String()+"<c:axId val=\"1\"/><c:axId val=\"2\"/></c:barChart>", 1)
	src := buildChartBook(t, bookOpts{drawing: true})
	names, parts := zipParts(t, src)
	parts["xl/charts/chart1.xml"] = []byte(big)
	s := openBook(t, zipOf(names, parts))
	ci := oneChart(t, s)
	if ci.Chart == nil || ci.Chart.Editable || ci.Chart.Drawn || !strings.HasPrefix(ci.Chart.Reason, "too-large") || ci.Chart.Points() != 0 {
		t.Fatalf("%+v", ci.Chart)
	}
	if ci.Anchor.Kind != "twoCell" {
		t.Fatal("the anchor is still given, to draw a frame")
	}
	ty := chart.TypeLine
	if _, err := s.Apply([]Op{chartOp("setChart", ci.ID, &ChartOp{Patch: chart.Patch{Type: &ty}})}, nil); err == nil {
		t.Fatal("a chart over the budget is not edited")
	}
}

func TestChartsAnswerHasOneBudget(t *testing.T) {
	old := maxResponsePoints
	defer func() { maxResponsePoints = old }()
	s := openBook(t, buildChartBook(t, bookOpts{drawing: true}))
	mustApply(t, s, Op{Op: "addChart", Range: &Range{0, 0, 3, 2}})
	maxResponsePoints = 4
	cs, err := s.Charts()
	if err != nil || len(cs) != 2 {
		t.Fatalf("%v %v", cs, err)
	}
	if cs[0].Chart == nil || strings.HasPrefix(cs[0].Chart.Reason, "too-large") {
		t.Fatalf("the first chart fits: %+v", cs[0].Chart)
	}
	if cs[1].Chart == nil || !strings.HasPrefix(cs[1].Chart.Reason, "too-large") || cs[1].Chart.Points() != 0 || cs[1].Chart.Drawn {
		t.Fatalf("the second does not: %+v", cs[1].Chart)
	}
	// one chart asked alone is not held to the budget of the answer
	one, err := s.ChartData(cs[1].ID)
	if err != nil || one.Chart.Points() == 0 {
		t.Fatalf("%v %+v", err, one.Chart)
	}
}

func TestReferencesAreLimitedToTheUsedArea(t *testing.T) {
	s := openBook(t, buildChartBook(t, bookOpts{drawing: true}))
	id := "xl/charts/chart1.xml"
	specs := []chart.SeriesSpec{{From: func() *int { i := 0; return &i }(), Val: "Sheet1!$B$2:$B$1048576", Cat: "Sheet1!$A:$A"}}
	mustApply(t, s, chartOp("setChart", id, &ChartOp{Patch: chart.Patch{Series: &specs}}))
	ci := oneChart(t, s)
	v := ci.Chart.Plots[0].Series[0].Val
	if len(v.Num) != 3 || v.F != "Sheet1!$B$2:$B$1048576" {
		t.Fatalf("a reference over the whole column reads the used rows only: %d %q", len(v.Num), v.F)
	}
}

func TestPatchOverTheChartBudgetIsRefused(t *testing.T) {
	s := openBook(t, buildChartBook(t, bookOpts{drawing: true}))
	mustApply(t, s, Op{Op: "setCell", Sheet: "Sheet1", Row: 95000, Col: 5, Value: "1"}) // the used area is now tall
	var specs []chart.SeriesSpec
	for i := 0; i < 12; i++ {
		specs = append(specs, chart.SeriesSpec{Val: "Sheet1!$B$1:$B$90000"})
	}
	_, err := s.Apply([]Op{chartOp("setChart", "xl/charts/chart1.xml", &ChartOp{Patch: chart.Patch{Series: &specs}})}, nil)
	if err == nil || !strings.Contains(err.Error(), "too-large") {
		t.Fatalf("%v", err)
	}
	if c := oneChart(t, s).Chart; len(c.Plots[0].Series) != 1 {
		t.Fatalf("a refused patch changes nothing: %+v", c)
	}
}

func TestSharedCacheOtherPivotMergesNewItemsOnItsNextRefresh(t *testing.T) {
	s := openBook(t, buildPivotBook(t, pivotBook{second: true}))
	ps, _ := s.Pivots("")
	mustApply(t, s, Op{Op: "setCell", Sheet: "Sheet1", Row: 6, Col: 0, Value: "West"})
	mustApply(t, s, Op{Op: "refreshPivot", PivotID: ps[0].ID})
	out, _ := s.Serialize()
	_, parts := zipParts(t, out)
	if !strings.Contains(string(parts["xl/pivotCache/pivotCacheDefinition1.xml"]), "refreshOnLoad=\"1\"") {
		t.Fatal("refreshOnLoad is what keeps the other pivots valid in Excel")
	}
	s2 := openBook(t, out)
	ps2, _ := s2.Pivots("")
	if strings.Join(ps2[1].Fields[0].Items, ",") != "East,North,South" {
		t.Fatalf("the other pivot keeps its list until it is refreshed: %v", ps2[1].Fields[0].Items)
	}
	mustApply(t, s2, Op{Op: "refreshPivot", PivotID: ps2[1].ID})
	if ps3, _ := s2.Pivots(""); strings.Join(ps3[1].Fields[0].Items, ",") != "East,North,South,West" {
		t.Fatalf("%v", ps3[1].Fields[0].Items)
	}
}
