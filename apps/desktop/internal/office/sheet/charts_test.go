package sheet

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"

	"clarae/apps/desktop/internal/office/blank"
	"clarae/apps/desktop/internal/office/chart"
	"clarae/apps/desktop/internal/office/sheet/numfmt"
	"clarae/apps/desktop/internal/office/sheet/xlsx"
)

const testChart = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<c:chartSpace xmlns:c="http://schemas.openxmlformats.org/drawingml/2006/chart" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><c:chart><c:title><c:tx><c:rich><a:bodyPr/><a:p><a:r><a:t>Sales</a:t></a:r></a:p></c:rich></c:tx></c:title><c:autoTitleDeleted val="0"/><c:plotArea><c:layout/><c:barChart><c:barDir val="col"/><c:grouping val="clustered"/><c:ser><c:idx val="0"/><c:order val="0"/><c:tx><c:strRef><c:f>Sheet1!$B$1</c:f><c:strCache><c:ptCount val="1"/><c:pt idx="0"><c:v>Old name</c:v></c:pt></c:strCache></c:strRef></c:tx><c:cat><c:strRef><c:f>Sheet1!$A$2:$A$4</c:f></c:strRef></c:cat><c:val><c:numRef><c:f>Sheet1!$B$2:$B$4</c:f><c:numCache><c:ptCount val="3"/><c:pt idx="0"><c:v>999</c:v></c:pt></c:numCache></c:numRef></c:val></c:ser><c:axId val="1"/><c:axId val="2"/></c:barChart><c:catAx><c:axId val="1"/><c:scaling/><c:axPos val="b"/><c:crossAx val="2"/></c:catAx><c:valAx><c:axId val="2"/><c:scaling/><c:axPos val="l"/><c:crossAx val="1"/></c:valAx></c:plotArea><c:plotVisOnly val="1"/></c:chart><c:externalData r:id="rId1"/></c:chartSpace>`

const testDrawing = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<xdr:wsDr xmlns:xdr="http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><xdr:twoCellAnchor editAs="oneCell"><xdr:from><xdr:col>4</xdr:col><xdr:colOff>10</xdr:colOff><xdr:row>1</xdr:row><xdr:rowOff>20</xdr:rowOff></xdr:from><xdr:to><xdr:col>10</xdr:col><xdr:colOff>0</xdr:colOff><xdr:row>15</xdr:row><xdr:rowOff>0</xdr:rowOff></xdr:to><xdr:graphicFrame macro=""><xdr:nvGraphicFramePr><xdr:cNvPr id="2" name="Chart 1"/><xdr:cNvGraphicFramePr/></xdr:nvGraphicFramePr><xdr:xfrm><a:off x="0" y="0"/><a:ext cx="0" cy="0"/></xdr:xfrm><a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/chart"><c:chart xmlns:c="http://schemas.openxmlformats.org/drawingml/2006/chart" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" r:id="rId1"/></a:graphicData></a:graphic></xdr:graphicFrame><xdr:clientData/></xdr:twoCellAnchor><xdr:oneCellAnchor><xdr:from><xdr:col>0</xdr:col><xdr:colOff>0</xdr:colOff><xdr:row>20</xdr:row><xdr:rowOff>0</xdr:rowOff></xdr:from><xdr:ext cx="100" cy="100"/><xdr:sp macro="" textlink=""><xdr:nvSpPr><xdr:cNvPr id="3" name="Box"/><xdr:cNvSpPr/></xdr:nvSpPr><xdr:spPr/></xdr:sp><xdr:clientData/></xdr:oneCellAnchor></xdr:wsDr>`

const testSpark = `<extLst><ext uri="{05C60535-1F16-4fd2-B633-F4F36F0B64E0}" xmlns:x14="http://schemas.microsoft.com/office/spreadsheetml/2009/9/main"><x14:sparklineGroups xmlns:xm="http://schemas.microsoft.com/office/excel/2006/main"><x14:sparklineGroup type="column" displayEmptyCellsAs="gap" high="1" negative="1" lineWeight="1.5" manualMax="9" maxAxisType="custom"><x14:colorSeries rgb="FF376092"/><x14:colorNegative theme="5" tint="0.4"/><x14:sparklines><x14:sparkline><xm:f>Sheet1!B2:B4</xm:f><xm:sqref>E2</xm:sqref></x14:sparkline><x14:sparkline><xm:f>Sheet1!C2:C4</xm:f><xm:sqref>E3</xm:sqref></x14:sparkline></x14:sparklines></x14:sparklineGroup></x14:sparklineGroups></ext></extLst>`

type bookOpts struct {
	drawing, spark bool
	brokenDrawing  bool
}

func zipParts(t testing.TB, data []byte) (names []string, parts map[string][]byte) {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	parts = map[string][]byte{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		names = append(names, f.Name)
		parts[f.Name] = b
	}
	return names, parts
}

func buildChartBook(t testing.TB, o bookOpts) []byte {
	t.Helper()
	data, _, err := blank.Blank("sheet")
	if err != nil {
		t.Fatal(err)
	}
	names, parts := zipParts(t, data)
	sheet := string(parts["xl/worksheets/sheet1.xml"])
	rows := `<sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>Q</t></is></c><c r="B1" t="inlineStr"><is><t>North</t></is></c><c r="C1" t="inlineStr"><is><t>South</t></is></c></row>` +
		`<row r="2"><c r="A2" t="inlineStr"><is><t>Q1</t></is></c><c r="B2"><v>10</v></c><c r="C2"><v>1</v></c></row>` +
		`<row r="3"><c r="A3" t="inlineStr"><is><t>Q2</t></is></c><c r="B3"><v>20</v></c><c r="C3"><v>2</v></c></row>` +
		`<row r="4"><c r="A4" t="inlineStr"><is><t>Q3</t></is></c><c r="B4"><v>30</v></c><c r="C4"><v>3</v></c></row></sheetData>`
	sheet = strings.Replace(sheet, "<sheetData/>", rows, 1)
	if o.drawing {
		sheet = strings.Replace(sheet, "</worksheet>", `<drawing r:id="rId1"/></worksheet>`, 1)
	}
	if o.spark {
		sheet = strings.Replace(sheet, "</worksheet>", testSpark+"</worksheet>", 1)
	}
	parts["xl/worksheets/sheet1.xml"] = []byte(sheet)
	if o.drawing {
		parts["xl/worksheets/_rels/sheet1.xml.rels"] = []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/drawing" Target="../drawings/drawing1.xml"/></Relationships>`)
		d := testDrawing
		if o.brokenDrawing {
			d = strings.Replace(d, "</xdr:wsDr>", "", 1)
		}
		parts["xl/drawings/drawing1.xml"] = []byte(d)
		parts["xl/drawings/_rels/drawing1.xml.rels"] = []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/chart" Target="../charts/chart1.xml"/></Relationships>`)
		parts["xl/charts/chart1.xml"] = []byte(testChart)
		parts["xl/charts/_rels/chart1.xml.rels"] = []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/package" Target="../embeddings/Microsoft_Excel_Sheet1.xlsx"/></Relationships>`)
		parts["xl/embeddings/Microsoft_Excel_Sheet1.xlsx"] = []byte("PK-not-really")
		ct := string(parts["[Content_Types].xml"])
		ct = strings.Replace(ct, "</Types>", `<Default Extension="xlsx" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"/><Override PartName="/xl/drawings/drawing1.xml" ContentType="application/vnd.openxmlformats-officedocument.drawing+xml"/><Override PartName="/xl/charts/chart1.xml" ContentType="application/vnd.openxmlformats-officedocument.drawingml.chart+xml"/></Types>`, 1)
		parts["[Content_Types].xml"] = []byte(ct)
		names = append(names, "xl/worksheets/_rels/sheet1.xml.rels", "xl/drawings/drawing1.xml", "xl/drawings/_rels/drawing1.xml.rels", "xl/charts/chart1.xml", "xl/charts/_rels/chart1.xml.rels", "xl/embeddings/Microsoft_Excel_Sheet1.xlsx")
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, n := range names {
		w, _ := zw.Create(n)
		_, _ = w.Write(parts[n])
	}
	_ = zw.Close()
	return buf.Bytes()
}

func openBook(t testing.TB, data []byte) *Session {
	t.Helper()
	s, err := Open(data, "book.xlsx", Options{Locale: numfmt.EN, Now: fixedNow})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func oneChart(t testing.TB, s *Session) ChartInfo {
	t.Helper()
	cs, err := s.Charts()
	if err != nil || len(cs) != 1 {
		t.Fatalf("charts: %v %v", cs, err)
	}
	return cs[0]
}

func TestChartsReadAndRecalc(t *testing.T) {
	s := openBook(t, buildChartBook(t, bookOpts{drawing: true}))
	ci := oneChart(t, s)
	if ci.ID != "xl/charts/chart1.xml" || ci.Sheet != "Sheet1" || ci.Anchor.Kind != "twoCell" || ci.Anchor.From.Col != 4 || ci.Anchor.From.RowOff != 20 || ci.Anchor.To.Row != 15 {
		t.Fatalf("%+v", ci)
	}
	c := ci.Chart
	if c.Kind != chart.TypeColumn || !c.Editable || c.Title != "Sales" {
		t.Fatalf("%+v", c)
	}
	sr := c.Plots[0].Series[0]
	if sr.Name != "North" || len(sr.Val.Num) != 3 || *sr.Val.Num[0] != 10 || *sr.Val.Num[2] != 30 || sr.Cat.Str[1] != "Q2" {
		t.Fatalf("values must come from the cells, not the cache: %+v", sr)
	}
	mustApply(t, s, set(1, 1, "99"))
	ci, err := s.ChartData("xl/charts/chart1.xml")
	if err != nil || *ci.Chart.Plots[0].Series[0].Val.Num[0] != 99 {
		t.Fatalf("%v %+v", err, ci.Chart)
	}
	if _, err := s.ChartData("nope"); err == nil {
		t.Fatal("unknown id")
	}
	// plotVisOnly: a hidden row leaves the chart
	mustApply(t, s, Op{Op: "hide", Axis: "row", Index: 2, Count: 1})
	ci, _ = s.ChartData("xl/charts/chart1.xml")
	if got := len(ci.Chart.Plots[0].Series[0].Val.Num); got != 2 {
		t.Fatalf("hidden row still plotted: %d", got)
	}
}

func TestSparklinesRead(t *testing.T) {
	s := openBook(t, buildChartBook(t, bookOpts{spark: true}))
	set, err := s.Sparklines("")
	if err != nil || len(set.Groups) != 1 {
		t.Fatalf("%v %+v", err, set)
	}
	g := set.Groups[0]
	if g.Type != "column" || g.EmptyCellsAs != "gap" || !g.High || !g.Negative || g.LineWeight != 1.5 || g.MaxAxis != "custom" || g.ManualMax == nil || *g.ManualMax != 9 {
		t.Fatalf("%+v", g.SparklineGroup)
	}
	if g.ColorSeries.RGB != "#376092" || g.ColorNegative.Theme == nil || *g.ColorNegative.Theme != 5 || g.ColorNegative.Tint != 0.4 {
		t.Fatalf("%+v %+v", g.ColorSeries, g.ColorNegative)
	}
	if len(g.Sparklines) != 2 || g.Sparklines[0].Row != 1 || g.Sparklines[0].Col != 4 || len(g.Sparklines[1].Points) != 3 || *g.Sparklines[1].Points[2] != 3 {
		t.Fatalf("%+v", g.Sparklines)
	}
	if _, err := s.Sparklines("Nope"); err == nil {
		t.Fatal("unknown sheet")
	}
	// sparklines move with the cells (they were kept before and are still)
	mustApply(t, s, Op{Op: "insertRows", Row: 0, Count: 2})
	set, _ = s.Sparklines("")
	if set.Groups[0].Sparklines[0].Row != 3 || set.Groups[0].Sparklines[0].F != "Sheet1!B4:B6" {
		t.Fatalf("%+v", set.Groups[0].Sparklines[0])
	}
}

func TestUntouchedChartPartsAreKeptByteForByte(t *testing.T) {
	src := buildChartBook(t, bookOpts{drawing: true, spark: true})
	s := openBook(t, src)
	mustApply(t, s, set(7, 7, "x"))
	out, err := s.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	_, a := zipParts(t, src)
	_, b := zipParts(t, out)
	for _, n := range []string{"xl/charts/chart1.xml", "xl/drawings/drawing1.xml", "xl/drawings/_rels/drawing1.xml.rels", "xl/charts/_rels/chart1.xml.rels", "xl/embeddings/Microsoft_Excel_Sheet1.xlsx"} {
		if !bytes.Equal(a[n], b[n]) {
			t.Errorf("%s changed", n)
		}
	}
	if !strings.Contains(string(b["xl/worksheets/sheet1.xml"]), "<drawing ") || !strings.Contains(string(b["xl/worksheets/sheet1.xml"]), "sparklineGroup") {
		t.Error("the sheet lost its drawing or sparklines")
	}
}

func chartOp(op, id string, co *ChartOp) Op { return Op{Op: op, ChartID: id, Chart: co} }

func TestAddChartUndoRedoAndRoundTrip(t *testing.T) {
	s := openBook(t, buildChartBook(t, bookOpts{}))
	ty := chart.TypeLineMarkers
	title := "Trend"
	p := mustApply(t, s, Op{Op: "addChart", Range: &Range{0, 0, 3, 2}, Chart: &ChartOp{Patch: chart.Patch{Type: &ty, Title: &title}}})
	if !p.ChartsChanged {
		t.Fatal("chartsChanged")
	}
	ci := oneChart(t, s)
	c := ci.Chart
	if c.Kind != chart.TypeLineMarkers || c.Title != "Trend" || len(c.Plots[0].Series) != 2 || c.Plots[0].Series[1].Name != "South" || c.Plots[0].Series[0].Val.F != "Sheet1!$B$2:$B$4" || c.Plots[0].Series[0].Cat.F != "Sheet1!$A$2:$A$4" || ci.Anchor.From.Col != 4 {
		t.Fatalf("%+v %+v", ci.Anchor, c)
	}
	out, err := s.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	names, parts := zipParts(t, out)
	for _, n := range []string{"xl/charts/chart1.xml", "xl/drawings/drawing1.xml", "xl/drawings/_rels/drawing1.xml.rels", "xl/worksheets/_rels/sheet1.xml.rels"} {
		if _, ok := parts[n]; !ok {
			t.Fatalf("missing %s in %v", n, names)
		}
	}
	ct := string(parts["[Content_Types].xml"])
	if !strings.Contains(ct, "/xl/charts/chart1.xml") || !strings.Contains(ct, "drawingml.chart+xml") || !strings.Contains(ct, "/xl/drawings/drawing1.xml") {
		t.Fatalf("content types: %s", ct)
	}
	if !strings.Contains(string(parts["xl/worksheets/sheet1.xml"]), "<drawing ") {
		t.Fatalf("no <drawing> element: %s", parts["xl/worksheets/sheet1.xml"])
	}
	// reopen
	s2 := openBook(t, out)
	if c2 := oneChart(t, s2).Chart; c2.Kind != chart.TypeLineMarkers || *c2.Plots[0].Series[0].Val.Num[1] != 20 {
		t.Fatalf("%+v", c2)
	}
	// undo removes it from the file, redo brings it back
	if _, err := s.Undo(nil); err != nil {
		t.Fatal(err)
	}
	if cs, _ := s.Charts(); len(cs) != 0 {
		t.Fatalf("%v", cs)
	}
	out, _ = s.Serialize()
	if _, parts = zipParts(t, out); parts["xl/charts/chart1.xml"] != nil || parts["xl/drawings/drawing1.xml"] != nil || strings.Contains(string(parts["xl/worksheets/sheet1.xml"]), "<drawing") {
		t.Fatal("the undone chart is still in the file")
	}
	if _, err := s.Redo(nil); err != nil {
		t.Fatal(err)
	}
	oneChart(t, s)
	// a column over text-only categories with seriesInRows
	s3 := openBook(t, buildChartBook(t, bookOpts{}))
	mustApply(t, s3, Op{Op: "addChart", Range: &Range{0, 0, 3, 2}, Chart: &ChartOp{SeriesInRows: true}})
	c3 := oneChart(t, s3).Chart
	if len(c3.Plots[0].Series) != 3 || c3.Plots[0].Series[0].Name != "Q1" || len(c3.Plots[0].Series[0].Val.Num) != 2 {
		t.Fatalf("%+v", c3.Plots[0].Series)
	}
}

func TestAddChartTypes(t *testing.T) {
	for _, typ := range chart.Types() {
		typ := typ
		s := openBook(t, buildChartBook(t, bookOpts{}))
		mustApply(t, s, Op{Op: "addChart", Range: &Range{0, 0, 3, 2}, Chart: &ChartOp{Patch: chart.Patch{Type: &typ}}})
		ci := oneChart(t, s)
		if ci.Chart.Kind != typ || !ci.Chart.Editable {
			t.Errorf("%s: %s", typ, ci.Chart.Kind)
		}
		out, err := s.Serialize()
		if err != nil {
			t.Fatalf("%s: %v", typ, err)
		}
		if c := oneChart(t, openBook(t, out)).Chart; c.Kind != typ {
			t.Errorf("%s reopened as %s", typ, c.Kind)
		}
	}
	bad := "radar"
	s := openBook(t, buildChartBook(t, bookOpts{}))
	if _, err := s.Apply([]Op{{Op: "addChart", Range: &Range{0, 0, 3, 2}, Chart: &ChartOp{Patch: chart.Patch{Type: &bad}}}}, nil); err == nil {
		t.Fatal("unknown type")
	}
	if _, err := s.Apply([]Op{{Op: "addChart", Range: &Range{0, 0, 0, 0}}}, nil); err == nil {
		t.Fatal("no numbers")
	}
	if _, err := s.Apply([]Op{{Op: "addChart"}}, nil); err == nil {
		t.Fatal("no range")
	}
	if cs, _ := s.Charts(); len(cs) != 0 {
		t.Fatal("a failed command must leave nothing")
	}
}

func TestSetMoveDeleteChart(t *testing.T) {
	src := buildChartBook(t, bookOpts{drawing: true})
	s := openBook(t, src)
	id := "xl/charts/chart1.xml"
	ty, title, ct := chart.TypeBarStacked, "New", "Quarter"
	from := 0
	specs := []chart.SeriesSpec{{From: &from, Color: "#00ff00"}, {NameRef: "Sheet1!$C$1", Cat: "Sheet1!$A$2:$A$4", Val: "Sheet1!$C$2:$C$4"}}
	mustApply(t, s, chartOp("setChart", id, &ChartOp{Patch: chart.Patch{Type: &ty, Title: &title, CatTitle: &ct, Series: &specs}}))
	c := oneChart(t, s).Chart
	if c.Kind != chart.TypeBarStacked || c.Title != "New" || len(c.Plots[0].Series) != 2 || c.Plots[0].Series[0].Color != "#00ff00" || c.Plots[0].Series[1].Name != "South" || c.Axes[0].Title != "Quarter" {
		t.Fatalf("%+v", c)
	}
	// the embedded workbook and the rest of the chart part survive
	out, _ := s.Serialize()
	_, parts := zipParts(t, out)
	if !strings.Contains(string(parts["xl/charts/chart1.xml"]), "<c:externalData r:id=\"rId1\"/>") || parts["xl/embeddings/Microsoft_Excel_Sheet1.xlsx"] == nil {
		t.Fatal("externalData or the embedded workbook lost")
	}
	// move: the picture/shape anchor stays
	mv := xlsxAnchor(2, 3, 8, 12)
	mustApply(t, s, chartOp("moveChart", id, &ChartOp{Anchor: &mv}))
	if a := oneChart(t, s).Anchor; a.From.Col != 2 || a.From.Row != 3 || a.To.Col != 8 || a.To.Row != 12 {
		t.Fatalf("%+v", a)
	}
	out, _ = s.Serialize()
	_, parts = zipParts(t, out)
	if !strings.Contains(string(parts["xl/drawings/drawing1.xml"]), "name=\"Box\"") {
		t.Fatal("the other shape of the drawing was lost")
	}
	// undo of both, then delete
	for i := 0; i < 2; i++ {
		if _, err := s.Undo(nil); err != nil {
			t.Fatal(err)
		}
	}
	if ci := oneChart(t, s); ci.Chart.Kind != chart.TypeColumn || ci.Anchor.From.Col != 4 {
		t.Fatalf("undo: %+v", ci)
	}
	mustApply(t, s, chartOp("deleteChart", id, nil))
	if cs, _ := s.Charts(); len(cs) != 0 {
		t.Fatal("not deleted")
	}
	out, _ = s.Serialize()
	_, parts = zipParts(t, out)
	if parts["xl/charts/chart1.xml"] != nil || parts["xl/embeddings/Microsoft_Excel_Sheet1.xlsx"] != nil || parts["xl/charts/_rels/chart1.xml.rels"] != nil {
		t.Fatal("chart parts left behind")
	}
	if !strings.Contains(string(parts["xl/drawings/drawing1.xml"]), "name=\"Box\"") || strings.Contains(string(parts["xl/drawings/_rels/drawing1.xml.rels"]), "chart1") || strings.Contains(string(parts["[Content_Types].xml"]), "charts/chart1") {
		t.Fatal("the drawing still points to the chart or lost the shape")
	}
	if !strings.Contains(string(parts["xl/worksheets/sheet1.xml"]), "<drawing ") {
		t.Fatal("the drawing with the shape must stay")
	}
	// the chart comes back with undo
	if _, err := s.Undo(nil); err != nil {
		t.Fatal(err)
	}
	out, _ = s.Serialize()
	if _, parts = zipParts(t, out); parts["xl/charts/chart1.xml"] == nil || !bytes.Equal(parts["xl/charts/chart1.xml"], []byte(testChart)) {
		t.Fatal("undo of the delete must restore the part as it was")
	}
}

func xlsxAnchor(c1, r1, c2, r2 int) (a xlsx.Anchor) {
	a.Kind = "twoCell"
	a.From = &xlsx.CellPos{Col: c1, Row: r1}
	a.To = &xlsx.CellPos{Col: c2, Row: r2}
	return a
}

func TestChartErrorsAndGuards(t *testing.T) {
	s := openBook(t, buildChartBook(t, bookOpts{drawing: true}))
	id := "xl/charts/chart1.xml"
	bad := []Op{
		chartOp("setChart", "nope", &ChartOp{}),
		chartOp("setChart", id, nil),
		chartOp("setChart", id, &ChartOp{}),
		chartOp("moveChart", id, &ChartOp{}),
		chartOp("moveChart", id, &ChartOp{Anchor: &xlsx.Anchor{Kind: "oneCell", From: &xlsx.CellPos{Col: 1, Row: 1}, Ext: &xlsx.EMUSize{CX: 1, CY: 1}}}), // kind cannot change
		chartOp("moveChart", id, &ChartOp{Anchor: &xlsx.Anchor{Kind: "twoCell", From: &xlsx.CellPos{Col: -1}, To: &xlsx.CellPos{Col: 3, Row: 3}}}),
		chartOp("moveChart", id, &ChartOp{Anchor: &xlsx.Anchor{Kind: "twoCell", From: &xlsx.CellPos{Col: 5, Row: 5}, To: &xlsx.CellPos{Col: 3, Row: 3}}}),
		chartOp("deleteChart", "", nil),
	}
	for i, op := range bad {
		if _, err := s.Apply([]Op{op}, nil); err == nil {
			t.Errorf("op %d should fail", i)
		}
	}
	badRef := []chart.SeriesSpec{{Val: "Other!$A$1:$A$3"}}
	if _, err := s.Apply([]Op{chartOp("setChart", id, &ChartOp{Patch: chart.Patch{Series: &badRef}})}, nil); err == nil {
		t.Error("a reference to a missing sheet must fail")
	}
	inj := []chart.SeriesSpec{{Val: "Sheet1!$A$1</c:f><x/>"}}
	if _, err := s.Apply([]Op{chartOp("setChart", id, &ChartOp{Patch: chart.Patch{Series: &inj}})}, nil); err == nil {
		t.Error("a reference with markup must fail")
	}
	// the sheet has a chart: rename and row inserts are still refused, as with any drawing
	if _, err := s.Apply([]Op{{Op: "insertRows", Row: 0, Count: 1}}, nil); err == nil {
		t.Error("insertRows on a sheet with a drawing")
	}
	// a chart added by a command names the sheet: it cannot be renamed under it
	s2 := openBook(t, buildChartBook(t, bookOpts{}))
	mustApply(t, s2, Op{Op: "addChart", Range: &Range{0, 0, 3, 2}})
	if _, err := s2.Apply([]Op{{Op: "renameSheet", Sheet: "Sheet1", NewName: "Renamed"}}, nil); err == nil {
		t.Error("renaming a sheet that a new chart refers to")
	}
	// nothing above changed the chart
	if c := oneChart(t, s).Chart; c.Kind != chart.TypeColumn || c.Title != "Sales" {
		t.Fatalf("%+v", c)
	}
}

func TestNotEditableChartOps(t *testing.T) {
	src := buildChartBook(t, bookOpts{drawing: true})
	names, parts := zipParts(t, src)
	parts["xl/charts/chart1.xml"] = []byte(strings.Replace(strings.Replace(testChart, "barChart", "radarChart", 2), "<c:barDir val=\"col\"/>", "<c:radarStyle val=\"marker\"/>", 1))
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, n := range names {
		w, _ := zw.Create(n)
		_, _ = w.Write(parts[n])
	}
	_ = zw.Close()
	s := openBook(t, buf.Bytes())
	ci := oneChart(t, s)
	if ci.Chart.Drawn || ci.Chart.Editable {
		t.Fatalf("%+v", ci.Chart)
	}
	ty := chart.TypeLine
	if _, err := s.Apply([]Op{chartOp("setChart", ci.ID, &ChartOp{Patch: chart.Patch{Type: &ty}})}, nil); err == nil || !strings.Contains(err.Error(), "unsupported") {
		t.Fatalf("%v", err)
	}
	mv := xlsxAnchor(0, 0, 4, 4)
	mustApply(t, s, chartOp("moveChart", ci.ID, &ChartOp{Anchor: &mv}), chartOp("setChart", ci.ID, &ChartOp{Patch: chart.Patch{Title: strp("Still title")}}))
	mustApply(t, s, chartOp("deleteChart", ci.ID, nil))
}

func TestBrokenDrawingIsKept(t *testing.T) {
	src := buildChartBook(t, bookOpts{drawing: true, brokenDrawing: true})
	s := openBook(t, src)
	if cs, _ := s.Charts(); len(cs) != 0 {
		t.Fatalf("%v", cs)
	}
	if _, err := s.Apply([]Op{{Op: "addChart", Range: &Range{0, 0, 3, 2}}}, nil); err == nil {
		t.Fatal("adding a chart to an unreadable drawing must fail")
	}
}

func TestChartLimits(t *testing.T) {
	s := openBook(t, buildChartBook(t, bookOpts{}))
	if _, err := s.Apply([]Op{{Op: "addChart", Range: &Range{0, 0, 1_000_000, 3}}}, nil); err == nil || !strings.Contains(err.Error(), "too-large") {
		t.Fatalf("%v", err)
	}
	// 300 columns of numbers: more series than the limit
	var ops []Op
	for c := 0; c < 300; c++ {
		ops = append(ops, set(0, c, "1"), set(1, c, "2"))
	}
	mustApply(t, s, ops...)
	if _, err := s.Apply([]Op{{Op: "addChart", Range: &Range{0, 0, 1, 299}, Chart: &ChartOp{SeriesInRows: false}}}, nil); err == nil {
		t.Fatal("more than 256 series")
	}
}

func FuzzChartOps(f *testing.F) {
	f.Add("column", "Sheet1!$B$2:$B$4", 4, 1, 10, 15)
	f.Fuzz(func(t *testing.T, typ, ref string, c1, r1, c2, r2 int) {
		s := openBook(t, buildChartBook(t, bookOpts{drawing: true}))
		a := xlsxAnchor(c1, r1, c2, r2)
		_, _ = s.Apply([]Op{{Op: "addChart", Range: &Range{0, 0, 3, 2}, Chart: &ChartOp{Patch: chart.Patch{Type: &typ}, Anchor: &a}}}, nil)
		specs := []chart.SeriesSpec{{Val: ref}}
		_, _ = s.Apply([]Op{chartOp("setChart", "xl/charts/chart1.xml", &ChartOp{Patch: chart.Patch{Series: &specs, Type: &typ}})}, nil)
		_, _ = s.Apply([]Op{chartOp("moveChart", "xl/charts/chart1.xml", &ChartOp{Anchor: &a})}, nil)
		if out, err := s.Serialize(); err == nil {
			if _, err := Open(out, "x.xlsx", Options{}); err != nil {
				t.Fatalf("a saved workbook does not open: %v", err)
			}
		}
	})
}
