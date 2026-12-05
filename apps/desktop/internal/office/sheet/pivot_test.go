package sheet

import (
	"archive/zip"
	"bytes"
	"math/rand"
	"strings"
	"testing"

	"clarae/apps/desktop/internal/office/blank"
)

const pivotSrcRows = `<sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>Region</t></is></c><c r="B1" t="inlineStr"><is><t>Product</t></is></c><c r="C1" t="inlineStr"><is><t>Amount</t></is></c></row>` +
	`<row r="2"><c r="A2" t="inlineStr"><is><t>North</t></is></c><c r="B2" t="inlineStr"><is><t>A</t></is></c><c r="C2"><v>10</v></c></row>` +
	`<row r="3"><c r="A3" t="inlineStr"><is><t>North</t></is></c><c r="B3" t="inlineStr"><is><t>B</t></is></c><c r="C3"><v>20</v></c></row>` +
	`<row r="4"><c r="A4" t="inlineStr"><is><t>South</t></is></c><c r="B4" t="inlineStr"><is><t>A</t></is></c><c r="C4"><v>5</v></c></row>` +
	`<row r="5"><c r="A5" t="inlineStr"><is><t>South</t></is></c><c r="B5" t="inlineStr"><is><t>B</t></is></c><c r="C5"><v>7</v></c></row>` +
	`<row r="6"><c r="A6" t="inlineStr"><is><t>East</t></is></c><c r="B6" t="inlineStr"><is><t>A</t></is></c><c r="C6"><v>3</v></c></row>` +
	`<row r="7"><c r="A7" t="inlineStr"><is><t>North</t></is></c><c r="B7" t="inlineStr"><is><t>A</t></is></c><c r="C7"><v>2</v></c></row></sheetData>`

const pivotHostRows = `<sheetData><row r="3"><c r="A3" t="inlineStr"><is><t>Row Labels</t></is></c><c r="B3" t="inlineStr"><is><t>Sum of Amount</t></is></c></row>` +
	`<row r="4"><c r="A4" t="inlineStr"><is><t>East</t></is></c><c r="B4"><v>3</v></c></row>` +
	`<row r="5"><c r="A5" t="inlineStr"><is><t>North</t></is></c><c r="B5"><v>32</v></c></row>` +
	`<row r="6"><c r="A6" t="inlineStr"><is><t>South</t></is></c><c r="B6"><v>12</v></c></row>` +
	`<row r="7"><c r="A7" t="inlineStr"><is><t>Grand Total</t></is></c><c r="B7"><v>47</v></c></row></sheetData>`

const pivotDefXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<pivotTableDefinition xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" name="PivotTable1" cacheId="1" applyNumberFormats="0" applyBorderFormats="0" applyFontFormats="0" applyPatternFormats="0" applyAlignmentFormats="0" applyWidthHeightFormats="1" dataCaption="Values" updatedVersion="6" minRefreshableVersion="3" useAutoFormatting="1" itemPrintTitles="1" createdVersion="6" indent="0" outline="1" outlineData="1" multipleFieldFilters="0"><location ref="A3:B7" firstHeaderRow="1" firstDataRow="1" firstDataCol="1"/><pivotFields count="3"><pivotField axis="axisRow" showAll="0"><items count="4"><item x="2"/><item x="0"/><item x="1"/><item t="default"/></items></pivotField><pivotField showAll="0"/><pivotField dataField="1" showAll="0"/></pivotFields><rowFields count="1"><field x="0"/></rowFields><rowItems count="4"><i><x/></i><i><x v="1"/></i><i><x v="2"/></i><i t="grand"><x/></i></rowItems><colItems count="1"><i/></colItems><dataFields count="1"><dataField name="Sum of Amount" fld="2" baseField="0" baseItem="0"/></dataFields><pivotTableStyleInfo name="PivotStyleLight16" showRowHeaders="1" showColHeaders="1" showRowStripes="0" showColStripes="0" showLastColumn="1"/></pivotTableDefinition>`

const pivotCacheXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<pivotCacheDefinition xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" r:id="rId1" refreshedBy="Ann" refreshedDate="45000" createdVersion="6" refreshedVersion="6" minRefreshableVersion="3" recordCount="6"><cacheSource type="worksheet"><worksheetSource ref="A1:C7" sheet="Sheet1"/></cacheSource><cacheFields count="3"><cacheField name="Region" numFmtId="0"><sharedItems count="3"><s v="North"/><s v="South"/><s v="East"/></sharedItems></cacheField><cacheField name="Product" numFmtId="0"><sharedItems count="2"><s v="A"/><s v="B"/></sharedItems></cacheField><cacheField name="Amount" numFmtId="0"><sharedItems containsSemiMixedTypes="0" containsString="0" containsNumber="1" containsInteger="1" minValue="2" maxValue="20"/></cacheField></cacheFields></pivotCacheDefinition>`

const pivotRecsXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<pivotCacheRecords xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" count="6"><r><x v="0"/><x v="0"/><n v="10"/></r><r><x v="0"/><x v="1"/><n v="20"/></r><r><x v="1"/><x v="0"/><n v="5"/></r><r><x v="1"/><x v="1"/><n v="7"/></r><r><x v="2"/><x v="0"/><n v="3"/></r><r><x v="0"/><x v="0"/><n v="2"/></r></pivotCacheRecords>`

type pivotBook struct {
	def, cache, recs string
	noPivot          bool
	second           bool // a second pivot on the same cache
}

func buildPivotBook(t testing.TB, o pivotBook) []byte {
	t.Helper()
	data, _, err := blank.Blank("sheet")
	if err != nil {
		t.Fatal(err)
	}
	names, parts := zipParts(t, data)
	sheet := strings.Replace(string(parts["xl/worksheets/sheet1.xml"]), "<sheetData/>", pivotSrcRows, 1)
	parts["xl/worksheets/sheet1.xml"] = []byte(sheet)
	if o.noPivot {
		return zipOf(names, parts)
	}
	if o.def == "" {
		o.def = pivotDefXML
	}
	if o.cache == "" {
		o.cache = pivotCacheXML
	}
	if o.recs == "" {
		o.recs = pivotRecsXML
	}
	host := strings.Replace(strings.Replace(string(parts["xl/worksheets/sheet1.xml"]), pivotSrcRows, pivotHostRows, 1), "<dimension ref=\"A1\"/>", "<dimension ref=\"A3:B7\"/>", 1)
	parts["xl/worksheets/sheet2.xml"] = []byte(host)
	parts["xl/worksheets/_rels/sheet2.xml.rels"] = []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/pivotTable" Target="../pivotTables/pivotTable1.xml"/></Relationships>`)
	parts["xl/pivotTables/pivotTable1.xml"] = []byte(o.def)
	parts["xl/pivotTables/_rels/pivotTable1.xml.rels"] = []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/pivotCacheDefinition" Target="../pivotCache/pivotCacheDefinition1.xml"/></Relationships>`)
	parts["xl/pivotCache/pivotCacheDefinition1.xml"] = []byte(o.cache)
	parts["xl/pivotCache/_rels/pivotCacheDefinition1.xml.rels"] = []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/pivotCacheRecords" Target="pivotCacheRecords1.xml"/></Relationships>`)
	parts["xl/pivotCache/pivotCacheRecords1.xml"] = []byte(o.recs)
	ct := strings.Replace(string(parts["[Content_Types].xml"]), "</Types>", `<Override PartName="/xl/worksheets/sheet2.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/><Override PartName="/xl/pivotTables/pivotTable1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.pivotTable+xml"/><Override PartName="/xl/pivotCache/pivotCacheDefinition1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.pivotCacheDefinition+xml"/><Override PartName="/xl/pivotCache/pivotCacheRecords1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.pivotCacheRecords+xml"/></Types>`, 1)
	parts["[Content_Types].xml"] = []byte(ct)
	wbx := string(parts["xl/workbook.xml"])
	wbx = strings.Replace(wbx, "</sheets>", `<sheet name="Pivot" sheetId="2" r:id="rId10"/></sheets><pivotCaches><pivotCache cacheId="1" r:id="rId11"/></pivotCaches>`, 1)
	if !strings.Contains(wbx, "xmlns:r=") {
		wbx = strings.Replace(wbx, "<workbook ", `<workbook xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" `, 1)
	}
	parts["xl/workbook.xml"] = []byte(wbx)
	rels := strings.Replace(string(parts["xl/_rels/workbook.xml.rels"]), "</Relationships>", `<Relationship Id="rId10" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet2.xml"/><Relationship Id="rId11" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/pivotCacheDefinition" Target="pivotCache/pivotCacheDefinition1.xml"/></Relationships>`, 1)
	parts["xl/_rels/workbook.xml.rels"] = []byte(rels)
	if o.second {
		parts["xl/pivotTables/pivotTable2.xml"] = []byte(strings.Replace(strings.Replace(o.def, "PivotTable1", "PivotTable2", 1), "ref=\"A3:B7\"", "ref=\"E3:F7\"", 1))
		parts["xl/pivotTables/_rels/pivotTable2.xml.rels"] = parts["xl/pivotTables/_rels/pivotTable1.xml.rels"]
		parts["xl/worksheets/_rels/sheet2.xml.rels"] = []byte(strings.Replace(string(parts["xl/worksheets/_rels/sheet2.xml.rels"]), "</Relationships>", `<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/pivotTable" Target="../pivotTables/pivotTable2.xml"/></Relationships>`, 1))
		parts["[Content_Types].xml"] = []byte(strings.Replace(string(parts["[Content_Types].xml"]), "</Types>", `<Override PartName="/xl/pivotTables/pivotTable2.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.pivotTable+xml"/></Types>`, 1))
		names = append(names, "xl/pivotTables/pivotTable2.xml", "xl/pivotTables/_rels/pivotTable2.xml.rels")
	}
	names = append(names, "xl/worksheets/sheet2.xml", "xl/worksheets/_rels/sheet2.xml.rels", "xl/pivotTables/pivotTable1.xml", "xl/pivotTables/_rels/pivotTable1.xml.rels", "xl/pivotCache/pivotCacheDefinition1.xml", "xl/pivotCache/_rels/pivotCacheDefinition1.xml.rels", "xl/pivotCache/pivotCacheRecords1.xml")
	return zipOf(names, parts)
}

func zipOf(names []string, parts map[string][]byte) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, n := range names {
		w, _ := zw.Create(n)
		_, _ = w.Write(parts[n])
	}
	_ = zw.Close()
	return buf.Bytes()
}

// grid reads the text of a block of a sheet.
func grid(t testing.TB, s *Session, sheet string, r1, c1, r2, c2 int) [][]string {
	t.Helper()
	var out [][]string
	for r := r1; r <= r2; r++ {
		var row []string
		for c := c1; c <= c2; c++ {
			row = append(row, text(t, s, sheet, r, c))
		}
		out = append(out, row)
	}
	return out
}

func eqGrid(t testing.TB, got, want [][]string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("rows: got %v want %v", got, want)
	}
	for i := range got {
		if strings.Join(got[i], "|") != strings.Join(want[i], "|") {
			t.Fatalf("row %d: got %v want %v\nall: %v", i, got[i], want[i], got)
		}
	}
}

func onePivot(t testing.TB, s *Session) PivotInfo {
	t.Helper()
	ps, err := s.Pivots("")
	if err != nil || len(ps) != 1 {
		t.Fatalf("pivots: %v %v", ps, err)
	}
	return ps[0]
}

var pivotTable1 = [][]string{{"Row Labels", "Sum of Amount"}, {"East", "3"}, {"North", "32"}, {"South", "12"}, {"Grand Total", "47"}}

func TestPivotReadAndRefreshReproducesTheFile(t *testing.T) {
	s := openBook(t, buildPivotBook(t, pivotBook{}))
	pi := onePivot(t, s)
	if pi.ReadOnlyReason != "" || pi.Name != "PivotTable1" || pi.Sheet != "Pivot" || pi.Source.Sheet != "Sheet1" || pi.Source.Ref != "A1:C7" || pi.Location != (Range{2, 0, 6, 1}) || pi.Stale {
		t.Fatalf("%+v", pi)
	}
	if len(pi.Rows) != 1 || pi.Rows[0] != 0 || len(pi.Data) != 1 || pi.Data[0].Fn != "sum" || pi.Data[0].Name != "Sum of Amount" || pi.Fields[0].Axis != "row" || strings.Join(pi.Fields[0].Items, ",") != "East,North,South" || !pi.RowGrandTotals {
		t.Fatalf("%+v", pi)
	}
	before := grid(t, s, "Pivot", 2, 0, 6, 1)
	eqGrid(t, before, pivotTable1)
	mustApply(t, s, Op{Op: "refreshPivot", PivotID: pi.ID})
	eqGrid(t, grid(t, s, "Pivot", 2, 0, 6, 1), pivotTable1)
	// the file is rewritten and reads back the same
	out, err := s.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	s2 := openBook(t, out)
	pi2 := onePivot(t, s2)
	if pi2.ReadOnlyReason != "" || pi2.Stale || pi2.Location != pi.Location || strings.Join(pi2.Fields[0].Items, ",") != "East,North,South" {
		t.Fatalf("%+v", pi2)
	}
	eqGrid(t, grid(t, s2, "Pivot", 2, 0, 6, 1), pivotTable1)
	_, parts := zipParts(t, out)
	if !strings.Contains(string(parts["xl/pivotCache/pivotCacheDefinition1.xml"]), "refreshOnLoad=\"1\"") || !strings.Contains(string(parts["xl/pivotCache/pivotCacheDefinition1.xml"]), "recordCount=\"6\"") {
		t.Fatalf("cache definition: %s", parts["xl/pivotCache/pivotCacheDefinition1.xml"])
	}
	if !strings.Contains(string(parts["xl/pivotTables/pivotTable1.xml"]), "PivotStyleLight16") {
		t.Fatal("the table style of the file must be kept")
	}
	if !strings.Contains(string(parts["xl/workbook.xml"]), "<pivotCaches") {
		t.Fatal("pivotCaches lost")
	}
}

func TestUntouchedPivotPartsAreKeptByteForByte(t *testing.T) {
	src := buildPivotBook(t, pivotBook{})
	s := openBook(t, src)
	mustApply(t, s, set(20, 5, "x"))
	out, _ := s.Serialize()
	_, a := zipParts(t, src)
	_, b := zipParts(t, out)
	for _, n := range []string{"xl/pivotTables/pivotTable1.xml", "xl/pivotCache/pivotCacheDefinition1.xml", "xl/pivotCache/pivotCacheRecords1.xml", "xl/pivotTables/_rels/pivotTable1.xml.rels"} {
		if !bytes.Equal(a[n], b[n]) {
			t.Errorf("%s changed", n)
		}
	}
}

func TestPivotStaleRefreshAndUndo(t *testing.T) {
	s := openBook(t, buildPivotBook(t, pivotBook{}))
	mustApply(t, s, Op{Op: "setCell", Sheet: "Sheet1", Row: 1, Col: 2, Value: "100"}, Op{Op: "setCell", Sheet: "Sheet1", Row: 7, Col: 0, Value: "West"}, Op{Op: "setCell", Sheet: "Sheet1", Row: 7, Col: 1, Value: "C"}, Op{Op: "setCell", Sheet: "Sheet1", Row: 7, Col: 2, Value: "9"})
	pi := onePivot(t, s)
	if !pi.Stale {
		t.Fatal("the source changed: stale")
	}
	eqGrid(t, grid(t, s, "Pivot", 2, 0, 6, 1), pivotTable1) // not refreshed on its own
	// the source range is A1:C7: a row added below is outside it, the changed amount is inside
	p := mustApply(t, s, Op{Op: "refreshPivot", PivotID: pi.ID})
	if !p.PivotsChanged {
		t.Fatal("pivotsChanged")
	}
	eqGrid(t, grid(t, s, "Pivot", 2, 0, 6, 1), [][]string{{"Row Labels", "Sum of Amount"}, {"East", "3"}, {"North", "122"}, {"South", "12"}, {"Grand Total", "137"}})
	if onePivot(t, s).Stale {
		t.Fatal("refreshed: not stale")
	}
	if _, err := s.Undo(nil); err != nil {
		t.Fatal(err)
	}
	eqGrid(t, grid(t, s, "Pivot", 2, 0, 6, 1), pivotTable1)
	if !onePivot(t, s).Stale {
		t.Fatal("after undo the cache is the old one again")
	}
	if _, err := s.Redo(nil); err != nil {
		t.Fatal(err)
	}
	if grid(t, s, "Pivot", 4, 1, 4, 1)[0][0] != "122" {
		t.Fatal("redo")
	}
	out, _ := s.Serialize()
	if got := onePivot(t, openBook(t, out)); got.Stale {
		t.Fatalf("saved after refresh: %+v", got)
	}
}

func TestSetPivotColumnsDataFiltersPages(t *testing.T) {
	s := openBook(t, buildPivotBook(t, pivotBook{}))
	id := onePivot(t, s).ID
	cols := []int{1}
	data := []PivotDataSpec{{Field: 2, Fn: "sum"}, {Field: 2, Fn: "count", Name: "N", NumFmt: ""}}
	mustApply(t, s, Op{Op: "setPivot", PivotID: id, Pivot: &PivotOp{Cols: &cols, Data: &data}})
	pi := onePivot(t, s)
	if len(pi.Cols) != 1 || len(pi.Data) != 2 || pi.Data[0].Name != "Sum of Amount" {
		t.Fatalf("%+v", pi)
	}
	eqGrid(t, grid(t, s, "Pivot", 2, 0, 8, 7), [][]string{
		{"", "Column Labels", "", "", "", "", "", ""},
		{"", "A", "", "B", "", "Grand Total", "", ""},
		{"Row Labels", "Sum of Amount", "N", "Sum of Amount", "N", "Total Sum of Amount", "Total N", ""},
		{"East", "3", "1", "", "", "3", "1", ""},
		{"North", "12", "2", "20", "1", "32", "3", ""},
		{"South", "5", "1", "7", "1", "12", "2", ""},
		{"Grand Total", "20", "4", "27", "2", "47", "6", ""},
	})
	// one value, grand totals off, an item hidden
	one := []PivotDataSpec{{Field: 2, Fn: "average", Name: "Avg", NumFmt: "0.00"}}
	hidden := []string{"South"}
	no := false
	mustApply(t, s, Op{Op: "setPivot", PivotID: id, Pivot: &PivotOp{Data: &one, ColGrandTotals: &no, RowGrandTotals: &no, Fields: &[]PivotFieldPatch{{Field: 0, Hidden: &hidden}}}})
	eqGrid(t, grid(t, s, "Pivot", 2, 0, 6, 3), [][]string{
		{"Avg", "Column Labels", "", ""},
		{"Row Labels", "A", "B", ""},
		{"East", "3.00", "", ""},
		{"North", "6.00", "20.00", ""},
		{"", "", "", ""},
	})
	if got := grid(t, s, "Pivot", 6, 0, 6, 0)[0][0]; got != "" {
		t.Fatalf("the old area must be cleared: %q", got)
	}
	// a page filter moves the table down and keeps the area owned
	pages := []PivotPageInfo{{Field: 0}}
	rows := []int{1}
	cols2 := []int{}
	yes := true
	mustApply(t, s, Op{Op: "setPivot", PivotID: id, Pivot: &PivotOp{Rows: &rows, Cols: &cols2, Pages: &pages, Data: &data, ColGrandTotals: &yes}})
	pi = onePivot(t, s)
	if len(pi.Pages) != 1 || pi.Fields[0].Axis != "page" || pi.Fields[1].Axis != "row" {
		t.Fatalf("%+v", pi)
	}
	// the cells of the pivot cannot be written by hand
	if _, err := s.Apply([]Op{{Op: "setCell", Sheet: "Pivot", Row: pi.Location.R1 + 1, Col: 0, Value: "x"}}, nil); err == nil || !strings.Contains(err.Error(), "pivot table") {
		t.Fatalf("%v", err)
	}
	if _, err := s.Apply([]Op{{Op: "clear", Sheet: "Pivot", Range: &Range{0, 0, 30, 5}}}, nil); err == nil {
		t.Fatal("clear over a pivot")
	}
	// save and reopen: the model reads back
	out, err := s.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	pi2 := onePivot(t, openBook(t, out))
	if pi2.ReadOnlyReason != "" || len(pi2.Pages) != 1 || pi2.Rows[0] != 1 || len(pi2.Data) != 2 || pi2.Data[1].Name != "N" || pi2.Location != pi.Location {
		t.Fatalf("%+v", pi2)
	}
}

func TestAddPivotAndDelete(t *testing.T) {
	s := openBook(t, buildChartBook(t, bookOpts{}))
	mustApply(t, s, Op{Op: "addSheet", NewName: "Pivots"})
	p := mustApply(t, s, Op{Op: "addPivot", Sheet: "Pivots", Row: 1, Col: 1, Pivot: &PivotOp{Source: "Sheet1!A1:C4", Rows: &[]int{0}, Data: &[]PivotDataSpec{{Field: 1}, {Field: 2, Fn: "max"}}}})
	if !p.PivotsChanged {
		t.Fatal("pivotsChanged")
	}
	pi := onePivot(t, s)
	if pi.Name != "PivotTable1" || pi.Location != (Range{1, 1, 5, 3}) || pi.Fields[0].Sort != "asc" || strings.Join(pi.Fields[0].Items, ",") != "Q1,Q2,Q3" {
		t.Fatalf("%+v", pi)
	}
	want := [][]string{{"Row Labels", "Sum of North", "Max of South"}, {"Q1", "10", "1"}, {"Q2", "20", "2"}, {"Q3", "30", "3"}, {"Grand Total", "60", "3"}}
	eqGrid(t, grid(t, s, "Pivots", 1, 1, 5, 3), want)
	out, err := s.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	names, parts := zipParts(t, out)
	for _, n := range []string{"xl/pivotTables/pivotTable1.xml", "xl/pivotTables/_rels/pivotTable1.xml.rels", "xl/pivotCache/pivotCacheDefinition1.xml", "xl/pivotCache/pivotCacheRecords1.xml", "xl/pivotCache/_rels/pivotCacheDefinition1.xml.rels", "xl/worksheets/_rels/sheet2.xml.rels"} {
		if parts[n] == nil {
			t.Fatalf("missing %s in %v", n, names)
		}
	}
	ct := string(parts["[Content_Types].xml"])
	for _, w := range []string{"pivotTable+xml", "pivotCacheDefinition+xml", "pivotCacheRecords+xml"} {
		if !strings.Contains(ct, w) {
			t.Fatalf("content type %s: %s", w, ct)
		}
	}
	if !strings.Contains(string(parts["xl/workbook.xml"]), "<pivotCaches") || !strings.Contains(string(parts["xl/_rels/workbook.xml.rels"]), "pivotCacheDefinition1.xml") {
		t.Fatalf("workbook: %s %s", parts["xl/workbook.xml"], parts["xl/_rels/workbook.xml.rels"])
	}
	// reopen: a read model that matches, and a refresh that reproduces the same cells
	s2 := openBook(t, out)
	pi2 := onePivot(t, s2)
	if pi2.ReadOnlyReason != "" || pi2.Stale || pi2.Location != pi.Location || pi2.Data[1].Fn != "max" {
		t.Fatalf("%+v", pi2)
	}
	mustApply(t, s2, Op{Op: "refreshPivot", PivotID: pi2.ID})
	eqGrid(t, grid(t, s2, "Pivots", 1, 1, 5, 3), want)
	// the pivot cannot overwrite what is there, nor can the source move under it
	if _, err := s.Apply([]Op{{Op: "addPivot", Sheet: "Pivots", Row: 3, Col: 3, Pivot: &PivotOp{Source: "Sheet1!A1:C4", Rows: &[]int{0}, Data: &[]PivotDataSpec{{Field: 2}}}}}, nil); err == nil {
		t.Fatal("overlap with the other pivot")
	}
	mustApply(t, s, Op{Op: "setCell", Sheet: "Pivots", Row: 30, Col: 0, Value: "keep"})
	if _, err := s.Apply([]Op{{Op: "addPivot", Sheet: "Pivots", Row: 29, Col: 0, Pivot: &PivotOp{Source: "Sheet1!A1:C4", Rows: &[]int{0}, Data: &[]PivotDataSpec{{Field: 2}}}}}, nil); err == nil || !strings.Contains(err.Error(), "overwrite") {
		t.Fatalf("a pivot over a filled cell: %v", err)
	}
	if _, err := s.Apply([]Op{{Op: "addPivot", Sheet: "Pivots", Row: 40, Col: 0, Pivot: &PivotOp{Source: "Sheet1!A1:C4", Rows: &[]int{0}, Data: &[]PivotDataSpec{{Field: 2}}}}}, nil); err != nil {
		t.Fatalf("a second pivot on the same cache source: %v", err)
	}
	if ps, _ := s.Pivots("Pivots"); len(ps) != 2 || ps[1].Name != "PivotTable2" {
		t.Fatalf("%+v", ps)
	}
	if _, err := s.Undo(nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Apply([]Op{{Op: "insertRows", Sheet: "Sheet1", Row: 1, Count: 1}}, nil); err == nil {
		t.Error("insertRows on the source sheet")
	}
	if _, err := s.Apply([]Op{{Op: "renameSheet", Sheet: "Sheet1", NewName: "Data"}}, nil); err == nil {
		t.Error("renaming the source sheet")
	}
	if _, err := s.Apply([]Op{{Op: "deleteSheet", Sheet: "Pivots"}}, nil); err == nil {
		t.Error("deleting the sheet that holds a pivot")
	}
	// delete: the cells, the parts and the relationships go; undo brings them back
	s3 := openBook(t, out)
	mustApply(t, s3, Op{Op: "deletePivot", PivotID: pi2.ID})
	if ps, _ := s3.Pivots(""); len(ps) != 0 || grid(t, s3, "Pivots", 1, 1, 1, 1)[0][0] != "" {
		t.Fatal("pivot or cells left")
	}
	out3, _ := s3.Serialize()
	_, p3 := zipParts(t, out3)
	for n := range p3 {
		if strings.Contains(n, "pivot") {
			t.Fatalf("part left: %s", n)
		}
	}
	if strings.Contains(string(p3["xl/workbook.xml"]), "pivotCaches") || strings.Contains(string(p3["[Content_Types].xml"]), "pivot") || strings.Contains(string(p3["xl/worksheets/_rels/sheet2.xml.rels"]), "pivot") {
		t.Fatal("references left")
	}
	if _, err := s3.Undo(nil); err != nil {
		t.Fatal(err)
	}
	eqGrid(t, grid(t, s3, "Pivots", 1, 1, 5, 3), want)
	out3, _ = s3.Serialize()
	if _, p3 = zipParts(t, out3); p3["xl/pivotTables/pivotTable1.xml"] == nil {
		t.Fatal("undo of the delete must bring the parts back")
	}
	// the cache is shared: deleting one of two pivots keeps it
}

func TestReadOnlyPivotsAreKept(t *testing.T) {
	cases := map[string]pivotBook{
		"calculated items": {def: strings.Replace(pivotDefXML, "<pivotTableStyleInfo", "<calculatedItems count=\"0\"/><pivotTableStyleInfo", 1)},
		"tabular":          {def: strings.Replace(pivotDefXML, "outline=\"1\"", "compact=\"0\" outline=\"0\"", 1)},
		"count of fns":     {def: strings.Replace(pivotDefXML, "baseField=\"0\"", "subtotal=\"stdDev\" baseField=\"0\"", 1)},
		"show as":          {def: strings.Replace(pivotDefXML, "baseField=\"0\"", "showDataAs=\"percentOfTotal\" baseField=\"0\"", 1)},
		"external source":  {cache: strings.Replace(pivotCacheXML, "type=\"worksheet\"", "type=\"external\" connectionId=\"1\"", 1)},
		"grouped field":    {cache: strings.Replace(pivotCacheXML, "</sharedItems></cacheField><cacheField name=\"Amount\"", "</sharedItems><fieldGroup base=\"0\"/></cacheField><cacheField name=\"Amount\"", 1)},
		"bad item":         {def: strings.Replace(pivotDefXML, "<item x=\"2\"/>", "<item x=\"77\"/>", 1)},
		"sort by value":    {def: strings.Replace(pivotDefXML, "<items count=\"4\">", "<autoSortScope><pivotArea/></autoSortScope><items count=\"4\">", 1)},
		"nested columns":   {def: strings.Replace(pivotDefXML, "<rowItems", "<colFields count=\"2\"><field x=\"1\"/><field x=\"0\"/></colFields><rowItems", 1)},
	}
	for name, o := range cases {
		src := buildPivotBook(t, o)
		s := openBook(t, src)
		ps, err := s.Pivots("")
		if err != nil || len(ps) != 1 || ps[0].ReadOnlyReason == "" {
			t.Errorf("%s: %v %+v", name, err, ps)
			continue
		}
		if _, err := s.Apply([]Op{{Op: "refreshPivot", PivotID: ps[0].ID}}, nil); err == nil || !strings.Contains(err.Error(), "unsupported") {
			t.Errorf("%s: refresh must be refused: %v", name, err)
		}
		if _, err := s.Apply([]Op{{Op: "deletePivot", PivotID: ps[0].ID}}, nil); err == nil {
			t.Errorf("%s: delete must be refused", name)
		}
		// "refresh all" leaves them alone and the file is untouched
		mustApply(t, s, Op{Op: "refreshPivot"}, set(20, 5, "x"))
		out, _ := s.Serialize()
		_, a := zipParts(t, src)
		_, b := zipParts(t, out)
		for _, n := range []string{"xl/pivotTables/pivotTable1.xml", "xl/pivotCache/pivotCacheDefinition1.xml", "xl/pivotCache/pivotCacheRecords1.xml"} {
			if !bytes.Equal(a[n], b[n]) {
				t.Errorf("%s: %s changed", name, n)
			}
		}
	}
}

func TestPivotErrorsAndErrorValues(t *testing.T) {
	s := openBook(t, buildPivotBook(t, pivotBook{}))
	id := onePivot(t, s).ID
	bad := []Op{
		{Op: "setPivot", PivotID: "nope", Pivot: &PivotOp{}},
		{Op: "setPivot", PivotID: id},
		{Op: "setPivot", PivotID: id, Pivot: &PivotOp{Rows: &[]int{9}}},
		{Op: "setPivot", PivotID: id, Pivot: &PivotOp{Rows: &[]int{0}, Cols: &[]int{0}}},
		{Op: "setPivot", PivotID: id, Pivot: &PivotOp{Cols: &[]int{0, 1}}},
		{Op: "setPivot", PivotID: id, Pivot: &PivotOp{Data: &[]PivotDataSpec{{Field: 2, Fn: "median"}}}},
		{Op: "setPivot", PivotID: id, Pivot: &PivotOp{Data: &[]PivotDataSpec{}}},
		{Op: "setPivot", PivotID: id, Pivot: &PivotOp{Name: strp(" ")}},
		{Op: "setPivot", PivotID: id, Pivot: &PivotOp{Fields: &[]PivotFieldPatch{{Field: 0, Sort: strp("sideways")}}}},
		{Op: "addPivot", Sheet: "Pivot", Row: 20, Col: 0},
		{Op: "addPivot", Sheet: "Pivot", Row: 20, Col: 0, Pivot: &PivotOp{Source: "Nope!A1:B3"}},
		{Op: "addPivot", Sheet: "Pivot", Row: 20, Col: 0, Pivot: &PivotOp{Source: "A1:B3"}},
		{Op: "addPivot", Sheet: "Pivot", Row: 20, Col: 0, Pivot: &PivotOp{Source: "Sheet1!A1:C1"}},
		{Op: "addPivot", Sheet: "Pivot", Row: 20, Col: 0, Pivot: &PivotOp{Source: "[1]Sheet1!A1:C3"}},
		{Op: "refreshPivot", PivotID: "nope"},
		{Op: "deletePivot", PivotID: "nope"},
	}
	for i, op := range bad {
		if _, err := s.Apply([]Op{op}, nil); err == nil {
			t.Errorf("op %d (%s) should fail", i, op.Op)
		}
	}
	eqGrid(t, grid(t, s, "Pivot", 2, 0, 6, 1), pivotTable1)
	// an error in the source reaches the result; text is ignored by sum, counted by count
	mustApply(t, s, Op{Op: "setCell", Sheet: "Sheet1", Row: 4, Col: 2, Value: "=1/0"}, Op{Op: "setCell", Sheet: "Sheet1", Row: 5, Col: 2, Value: "n/a"})
	cnt := []PivotDataSpec{{Field: 2, Fn: "sum"}, {Field: 2, Fn: "count", Name: "C"}}
	mustApply(t, s, Op{Op: "setPivot", PivotID: id, Pivot: &PivotOp{Data: &cnt}})
	g := grid(t, s, "Pivot", 3, 0, 6, 2)
	if g[2][1] != "#DIV/0!" || g[0][1] != "3" && g[0][2] != "1" || g[1][2] != "3" {
		t.Fatalf("%v", g)
	}
	if _, err := s.Apply([]Op{{Op: "addPivot", Sheet: "Pivot", Row: 20, Col: 0, Pivot: &PivotOp{Source: "Sheet1!A1:C3", Data: &[]PivotDataSpec{{Field: 7}}}}}, nil); err == nil {
		t.Fatal("a value field that does not exist")
	}
}

func TestPivotOverwriteGuard(t *testing.T) {
	s := openBook(t, buildPivotBook(t, pivotBook{}))
	id := onePivot(t, s).ID
	// something sits where a taller pivot would grow
	mustApply(t, s, Op{Op: "setCell", Sheet: "Pivot", Row: 8, Col: 0, Value: "blocker"})
	cols := []int{1}
	if _, err := s.Apply([]Op{{Op: "setPivot", PivotID: id, Pivot: &PivotOp{Cols: &cols, Data: &[]PivotDataSpec{{Field: 2, Fn: "sum"}, {Field: 2, Fn: "count", Name: "N"}}}}}, nil); err == nil || !strings.Contains(err.Error(), "overwrite") {
		t.Fatalf("%v", err)
	}
	eqGrid(t, grid(t, s, "Pivot", 2, 0, 6, 1), pivotTable1)
	if text(t, s, "Pivot", 8, 0) != "blocker" {
		t.Fatal("the blocker was changed")
	}
}

func FuzzPivot(f *testing.F) {
	f.Add(uint8(0), []byte(pivotDefXML))
	f.Add(uint8(1), []byte(pivotCacheXML))
	f.Add(uint8(2), []byte(pivotRecsXML))
	f.Fuzz(func(t *testing.T, which uint8, data []byte) {
		o := pivotBook{}
		switch which % 3 {
		case 0:
			o.def = string(data)
		case 1:
			o.cache = string(data)
		default:
			o.recs = string(data)
		}
		src := buildPivotBook(t, o)
		s, err := Open(src, "x.xlsx", Options{})
		if err != nil {
			return
		}
		ps, err := s.Pivots("")
		if err != nil {
			return
		}
		for _, p := range ps {
			_, _ = s.Apply([]Op{{Op: "refreshPivot", PivotID: p.ID}}, nil)
			_, _ = s.Apply([]Op{{Op: "setPivot", PivotID: p.ID, Pivot: &PivotOp{Rows: &[]int{1}, Cols: &[]int{0}}}}, nil)
		}
		if out, err := s.Serialize(); err == nil {
			if _, err := Open(out, "x.xlsx", Options{}); err != nil {
				t.Fatalf("a saved workbook does not open: %v", err)
			}
		}
	})
}
func TestPivotsSharingACache(t *testing.T) {
	s := openBook(t, buildPivotBook(t, pivotBook{second: true}))
	ps, _ := s.Pivots("")
	if len(ps) != 2 || ps[0].ReadOnlyReason != "" || ps[1].ReadOnlyReason != "" {
		t.Fatalf("%+v", ps)
	}
	// a new region in the source: refreshing the first appends the item to the shared cache
	mustApply(t, s, Op{Op: "setCell", Sheet: "Sheet1", Row: 6, Col: 0, Value: "West"})
	mustApply(t, s, Op{Op: "refreshPivot", PivotID: ps[0].ID})
	out, err := s.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	_, parts := zipParts(t, out)
	cache := string(parts["xl/pivotCache/pivotCacheDefinition1.xml"])
	if !strings.Contains(cache, "<s v=\"North\"/><s v=\"South\"/><s v=\"East\"/><s v=\"West\"/>") {
		t.Fatalf("shared items must keep their indexes and grow at the end: %s", cache)
	}
	if string(parts["xl/pivotTables/pivotTable2.xml"]) != strings.Replace(strings.Replace(pivotDefXML, "PivotTable1", "PivotTable2", 1), "ref=\"A3:B7\"", "ref=\"E3:F7\"", 1) {
		t.Fatal("the other pivot must not be rewritten")
	}
	s2 := openBook(t, out)
	ps2, _ := s2.Pivots("")
	if len(ps2) != 2 || ps2[0].ReadOnlyReason != "" || ps2[1].ReadOnlyReason != "" || strings.Join(ps2[0].Fields[0].Items, ",") != "East,North,South,West" {
		t.Fatalf("%+v", ps2)
	}
	// deleting one keeps the cache for the other, deleting both removes it
	mustApply(t, s2, Op{Op: "deletePivot", PivotID: ps2[0].ID})
	out2, _ := s2.Serialize()
	_, p2 := zipParts(t, out2)
	if p2["xl/pivotCache/pivotCacheDefinition1.xml"] == nil || p2["xl/pivotTables/pivotTable1.xml"] != nil || p2["xl/pivotTables/pivotTable2.xml"] == nil {
		t.Fatal("the cache must stay while a pivot reads it")
	}
	mustApply(t, s2, Op{Op: "deletePivot", PivotID: ps2[1].ID})
	out3, _ := s2.Serialize()
	_, p3 := zipParts(t, out3)
	if p3["xl/pivotCache/pivotCacheDefinition1.xml"] != nil || p3["xl/pivotCache/pivotCacheRecords1.xml"] != nil {
		t.Fatal("the cache goes with the last pivot")
	}
}

// TestPivotMutations feeds the engine parts damaged at random: it must never panic, hang or write a
// workbook it cannot read back (the fuzz target does the same open-ended).
func TestPivotMutations(t *testing.T) {
	rng := rand.New(rand.NewSource(11)) //nolint:gosec // a fixed seed: the test must repeat
	mut := func(s string) string {
		b := []byte(s)
		for k := 0; k < 1+rng.Intn(3); k++ {
			i := rng.Intn(len(b))
			switch rng.Intn(3) {
			case 0:
				b = append(b[:i], b[i+1:]...)
			case 1:
				alphabet := "<>/=\" abcxyz019"
				b[i] = alphabet[rng.Intn(len(alphabet))]
			default:
				j := min(len(b), i+rng.Intn(40))
				b = append(b[:j], append(append([]byte(nil), b[i:j]...), b[j:]...)...)
			}
		}
		return string(b)
	}
	for n := 0; n < 400; n++ {
		o := pivotBook{}
		switch rng.Intn(3) {
		case 0:
			o.def = mut(pivotDefXML)
		case 1:
			o.cache = mut(pivotCacheXML)
		default:
			o.recs = mut(pivotRecsXML)
		}
		s, err := Open(buildPivotBook(t, o), "x.xlsx", Options{})
		if err != nil {
			continue
		}
		ps, _ := s.Pivots("")
		for _, p := range ps {
			_, _ = s.Apply([]Op{{Op: "refreshPivot", PivotID: p.ID}}, nil)
			_, _ = s.Apply([]Op{{Op: "setPivot", PivotID: p.ID, Pivot: &PivotOp{Rows: &[]int{1}, Cols: &[]int{0}}}}, nil)
		}
		if out, err := s.Serialize(); err == nil {
			if _, err := Open(out, "x.xlsx", Options{}); err != nil {
				t.Fatalf("a saved workbook does not open: %v", err)
			}
		}
	}
}

func TestAddRefreshDeleteWithoutReopening(t *testing.T) {
	s := openBook(t, buildChartBook(t, bookOpts{}))
	mustApply(t, s, Op{Op: "addSheet", NewName: "P"})
	mustApply(t, s, Op{Op: "addPivot", Sheet: "P", Row: 0, Col: 0, Pivot: &PivotOp{Source: "Sheet1!A1:C4", Rows: &[]int{0}, Data: &[]PivotDataSpec{{Field: 1}}}})
	id := onePivot(t, s).ID
	mustApply(t, s, Op{Op: "setCell", Sheet: "Sheet1", Row: 1, Col: 1, Value: "1000"})
	mustApply(t, s, Op{Op: "refreshPivot", PivotID: id})
	if ps, _ := s.Pivots(""); len(ps) != 1 || ps[0].ID != id || grid(t, s, "P", 1, 1, 1, 1)[0][0] != "1000" {
		t.Fatalf("the refresh of a pivot that was never saved must update it in place: %+v", ps)
	}
	out, _ := s.Serialize()
	names, parts := zipParts(t, out)
	n := 0
	for _, nm := range names {
		if strings.Contains(nm, "pivotTables/pivotTable") && !strings.Contains(nm, "_rels") {
			n++
		}
	}
	if n != 1 || !strings.Contains(string(parts["xl/pivotTables/pivotTable1.xml"]), "PivotTable1") {
		t.Fatalf("%v", names)
	}
	mustApply(t, s, Op{Op: "deletePivot", PivotID: id})
	out, _ = s.Serialize()
	_, parts = zipParts(t, out)
	for nm := range parts {
		if strings.Contains(nm, "pivot") {
			t.Fatalf("part left: %s", nm)
		}
	}
	if strings.Contains(string(parts["xl/workbook.xml"]), "pivotCaches") {
		t.Fatal("pivotCaches left")
	}
}

func TestPagePivotWithSeveralItemsIsReadOnly(t *testing.T) {
	def := strings.Replace(strings.Replace(pivotDefXML, "<pivotField showAll=\"0\"/><pivotField dataField", "<pivotField axis=\"axisPage\" showAll=\"0\"><items count=\"3\"><item h=\"1\" x=\"0\"/><item x=\"1\"/><item t=\"default\"/></items></pivotField><pivotField dataField", 1), "<rowItems", "<pageFields count=\"1\"><pageField fld=\"1\" hier=\"-1\"/></pageFields><rowItems", 1)
	s := openBook(t, buildPivotBook(t, pivotBook{def: def}))
	if ps, _ := s.Pivots(""); len(ps) != 1 || !strings.Contains(ps[0].ReadOnlyReason, "several items") {
		t.Fatalf("%+v", ps)
	}
}
