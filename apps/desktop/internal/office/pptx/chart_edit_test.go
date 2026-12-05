package pptx

import (
	"strings"
	"testing"

	"clarae/apps/desktop/internal/office/opc"
)

func fp(v float64) *float64 { return &v }

func newChartShape(id int, kind string, tbl *ChartTable) Shape {
	return Shape{ID: id, Kind: KindChart, Xfrm: &Transform{X: 100, Y: 200, Cx: 4000, Cy: 3000},
		Chart: &Chart{Kind: kind, Title: "Sales", CatTitle: "Quarter", ValTitle: "EUR", Legend: "r", Table: tbl}}
}

func colTable() *ChartTable {
	return &ChartTable{Categories: []string{"Q1", "Q2", "Q3"}, Series: []TableSeries{
		{Name: "North", Values: []*float64{fp(1), fp(2), fp(3)}},
		{Name: "South", Values: []*float64{fp(4), nil, fp(6)}}}}
}

// sheetOf returns the first worksheet XML of the embedded workbook of a chart part.
func sheetOf(t testing.TB, files *pkgFiles, wbPart string) string {
	t.Helper()
	pkg, err := opc.Open([]byte(files.str(wbPart)), opc.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	b, err := pkg.ReadPart("xl/worksheets/sheet1.xml")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

const wbPart1 = "ppt/embeddings/Microsoft_Excel_Sheet1.xlsx"

func TestNewChartWritesPartsAndReopens(t *testing.T) {
	doc := mustOpen(t, blankFiles(t).zip(t))
	files, saved := saveEdited(t, doc, func(d *Deck) {
		d.Slides[0].Shapes = append(d.Slides[0].Shapes, newChartShape(10, "column", colTable()))
	})
	if files.parts["ppt/charts/chart1.xml"] == nil || files.parts[wbPart1] == nil {
		t.Fatalf("parts: %v", files.names)
	}
	ctypes := files.str("[Content_Types].xml")
	for _, w := range []string{ctChart, ctXlsx} {
		if !strings.Contains(ctypes, w) {
			t.Fatalf("content type %s missing", w)
		}
	}
	if !strings.Contains(files.str("ppt/slides/_rels/slide1.xml.rels"), "/relationships/chart") || !strings.Contains(files.str("ppt/charts/_rels/chart1.xml.rels"), "/relationships/package") {
		t.Fatal("relationships")
	}
	if !strings.Contains(files.str("ppt/charts/chart1.xml"), "c:externalData") || !strings.Contains(files.str("ppt/slides/slide1.xml"), nsChart) {
		t.Fatal("the chart is not wired")
	}
	c := findShape(t, saved.Slides[0], 10).Chart
	if c == nil || c.Kind != "column" || c.Title != "Sales" || c.CatTitle != "Quarter" || c.ValTitle != "EUR" || c.Legend != "r" || !c.Workbook || !c.Editable || !c.Drawn {
		t.Fatalf("chart: %+v", c)
	}
	if !same(c.Table, colTable()) {
		t.Fatalf("table: %+v", c.Table)
	}
	if s := c.Model.Plots[0].Series[1]; s.Val.F != "Sheet1!$C$2:$C$4" || s.NameRef != "Sheet1!$C$1" || s.Cat.F != "Sheet1!$A$2:$A$4" {
		t.Fatalf("refs: %+v", s)
	}
	x := sheetOf(t, files, wbPart1)
	for _, w := range []string{"inlineStr", "North", "Q3", "<v>6</v>", `ref="A1:C4"`} {
		if !strings.Contains(x, w) {
			t.Fatalf("%s missing in the workbook sheet:\n%s", w, x)
		}
	}
	// reopens, and a save without edits keeps the parts
	out, _, err := doc.SaveDeck(doc.Deck())
	if err != nil {
		t.Fatal(err)
	}
	if a := unzip(t, out); a.str("ppt/charts/chart1.xml") != files.str("ppt/charts/chart1.xml") || a.str(wbPart1) != files.str(wbPart1) {
		t.Fatal("a save without edits rewrote the chart")
	}
}

func TestEditChartTypeTitlesLegendAndTable(t *testing.T) {
	doc := mustOpen(t, blankFiles(t).zip(t))
	saveEdited(t, doc, func(d *Deck) {
		d.Slides[0].Shapes = append(d.Slides[0].Shapes, newChartShape(10, "column", colTable()))
	})
	files, saved := saveEdited(t, doc, func(d *Deck) {
		c := findShape(t, d.Slides[0], 10).Chart
		c.Kind, c.Title, c.Legend, c.CatTitle = "lineMarkers", "Revenue", "b", ""
		c.Table = &ChartTable{Categories: []string{"Q1", "Q2", "Q3", "Q4"}, Series: []TableSeries{
			{Name: "Nord", Values: []*float64{fp(1), fp(2), fp(3), fp(10)}},
			{Name: "South", Values: []*float64{fp(4), fp(5), fp(6), fp(7)}},
			{Name: "East", Values: []*float64{fp(7), fp(8), fp(9), fp(10)}}}}
	})
	c := findShape(t, saved.Slides[0], 10).Chart
	if c.Kind != "lineMarkers" || c.Title != "Revenue" || c.Legend != "b" || c.CatTitle != "" || c.ValTitle != "EUR" {
		t.Fatalf("chart: %+v", c)
	}
	if len(c.Table.Series) != 3 || len(c.Table.Categories) != 4 || c.Table.Series[0].Name != "Nord" || *c.Table.Series[2].Values[3] != 10 || c.Table.Categories[3] != "Q4" {
		t.Fatalf("table: %+v", c.Table)
	}
	if s := c.Model.Plots[0].Series[2]; s.Val.F != "Sheet1!$D$2:$D$5" || s.Cat.F != "Sheet1!$A$2:$A$5" {
		t.Fatalf("refs: %+v", s)
	}
	x := sheetOf(t, files, wbPart1)
	for _, w := range []string{"Nord", "East", "Q4", "<v>10</v>", `r="D5"`} {
		if !strings.Contains(x, w) {
			t.Fatalf("%s missing:\n%s", w, x)
		}
	}
	// shrink: the cells past the end are cleared
	files, saved = saveEdited(t, doc, func(d *Deck) {
		c := findShape(t, d.Slides[0], 10).Chart
		c.Table = &ChartTable{Categories: []string{"Q1", "Q2"}, Series: c.Table.Series[:1]}
		c.Table.Series[0].Values = c.Table.Series[0].Values[:2]
	})
	c = findShape(t, saved.Slides[0], 10).Chart
	if len(c.Table.Series) != 1 || len(c.Table.Categories) != 2 || len(c.Table.Series[0].Values) != 2 {
		t.Fatalf("table: %+v", c.Table)
	}
	if x := sheetOf(t, files, wbPart1); strings.Contains(x, "<v>10</v>") || strings.Contains(x, "Q3") {
		t.Fatalf("old cells stay:\n%s", x)
	}
	if err := checkParse(files.str("ppt/charts/chart1.xml")); err != nil {
		t.Fatal(err)
	}
}

func checkParse(x string) error { _, err := parseXML([]byte(x)); return err }

func TestScatterAndPieCharts(t *testing.T) {
	doc := mustOpen(t, blankFiles(t).zip(t))
	scatter := &ChartTable{Series: []TableSeries{{Name: "A", X: []*float64{fp(1), fp(2)}, Values: []*float64{fp(3), fp(4)}}}}
	_, saved := saveEdited(t, doc, func(d *Deck) {
		d.Slides[0].Shapes = append(d.Slides[0].Shapes, newChartShape(10, "scatter", scatter),
			newChartShape(11, "pie", &ChartTable{Categories: []string{"a", "b"}, Series: []TableSeries{{Name: "S", Values: []*float64{fp(1), fp(2)}}}}))
	})
	sc := findShape(t, saved.Slides[0], 10).Chart
	if sc.Kind != "scatter" || !same(sc.Table, scatter) {
		t.Fatalf("scatter: %+v %+v", sc.Kind, sc.Table)
	}
	_, saved = saveEdited(t, doc, func(d *Deck) {
		c := findShape(t, d.Slides[0], 10).Chart
		c.Table.Series[0].X = append(c.Table.Series[0].X, fp(9))
		c.Table.Series[0].Values = append(c.Table.Series[0].Values, fp(8))
		c.Table.Series = append(c.Table.Series, TableSeries{Name: "B", X: []*float64{fp(5)}, Values: []*float64{fp(6)}})
	})
	sc = findShape(t, saved.Slides[0], 10).Chart
	if len(sc.Table.Series) != 2 || len(sc.Table.Series[0].X) != 3 || *sc.Table.Series[1].X[0] != 5 {
		t.Fatalf("scatter after edit: %+v", sc.Table)
	}
	if pie := findShape(t, saved.Slides[0], 11).Chart; pie.Kind != "pie" {
		t.Fatalf("pie: %+v", pie.Kind)
	}
}

func TestChartRefusals(t *testing.T) {
	good := func() Shape { return newChartShape(10, "column", colTable()) }
	cases := map[string]func(s *Shape){
		"unknown type":   func(s *Shape) { s.Chart.Kind = "radar3d" },
		"bad legend":     func(s *Shape) { s.Chart.Legend = "x" },
		"no series":      func(s *Shape) { s.Chart.Table.Series = nil },
		"no points":      func(s *Shape) { s.Chart.Table = &ChartTable{Series: []TableSeries{{Name: "a"}}} },
		"x on a column":  func(s *Shape) { s.Chart.Table.Series[0].X = []*float64{fp(1)} },
		"too many cells": func(s *Shape) { s.Chart.Table.Series[0].Values = make([]*float64, maxTablePoints+1) },
		"pie two series": func(s *Shape) { s.Chart.Kind = "pie" },
		"no table":       func(s *Shape) { s.Chart.Table = nil },
		"no chart":       func(s *Shape) { s.Chart = nil },
	}
	for name, mut := range cases {
		t.Run(name, func(t *testing.T) {
			doc := mustOpen(t, blankFiles(t).zip(t))
			dk := cloneDeck(t, doc.Deck())
			sh := good()
			mut(&sh)
			dk.Slides[0].Shapes = append(dk.Slides[0].Shapes, sh)
			if _, _, err := doc.SaveDeck(dk); err == nil {
				t.Fatal("expected an error")
			}
			if _, _, err := doc.SaveDeck(doc.Deck()); err != nil {
				t.Fatal(err)
			}
		})
	}
	// a chart without data references cannot have its table edited, a title still can
	doc := mustOpen(t, richFiles(t).zip(t))
	dk := cloneDeck(t, doc.Deck())
	c := findShape(t, dk.Slides[1], 9).Chart
	if c.Table != nil {
		c.Table.Series[0].Values = append(c.Table.Series[0].Values, fp(3))
		if _, _, err := doc.SaveDeck(dk); err == nil {
			t.Fatal("a literal chart's table was edited")
		}
	}
	dk = cloneDeck(t, doc.Deck())
	findShape(t, dk.Slides[1], 9).Chart.Title = "Hi"
	if _, saved, err := doc.SaveDeck(dk); err != nil || findShape(t, saved.Slides[1], 9).Chart.Title != "Hi" {
		t.Fatalf("title: %v", err)
	}
}

func TestDeleteChartAndUndo(t *testing.T) {
	doc := mustOpen(t, blankFiles(t).zip(t))
	_, saved := saveEdited(t, doc, func(d *Deck) {
		d.Slides[0].Shapes = append(d.Slides[0].Shapes, newChartShape(10, "column", colTable()))
	})
	withChart := cloneDeck(t, saved)
	files, _ := saveEdited(t, doc, func(d *Deck) { d.Slides[0].Shapes = d.Slides[0].Shapes[:2] })
	if strings.Contains(files.str("ppt/slides/slide1.xml"), "c:chart") {
		t.Fatal("the frame stays")
	}
	files, saved = saveEdited(t, doc, func(d *Deck) { *d = withChart })
	c := findShape(t, saved.Slides[0], 10).Chart
	if c == nil || !same(c.Table, colTable()) {
		t.Fatalf("after undo: %+v", c)
	}
	n := 0
	for _, name := range files.names {
		if strings.HasPrefix(name, "ppt/charts/chart") && strings.HasSuffix(name, ".xml") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("the undo must take over the chart part, not add one: %v", files.names)
	}
}

func TestPasteAndDuplicateCharts(t *testing.T) {
	doc := mustOpen(t, blankFiles(t).zip(t))
	saveEdited(t, doc, func(d *Deck) { d.Slides[0].Shapes = append(d.Slides[0].Shapes, newChartShape(10, "bar", colTable())) })
	files, saved := saveEdited(t, doc, func(d *Deck) {
		cp := cloneShapes(t, []Shape{*findShape(t, d.Slides[0], 10)})[0]
		d.Slides = append(d.Slides, Slide{LayoutID: d.Slides[0].LayoutID, Shapes: []Shape{cp}},
			Slide{DuplicateOf: d.Slides[0].ID, LayoutID: d.Slides[0].LayoutID, Shapes: cloneShapes(t, d.Slides[0].Shapes)})
	})
	for i := 1; i <= 2; i++ {
		if c := findShape(t, saved.Slides[i], 10).Chart; c == nil || !same(c.Table, colTable()) {
			t.Fatalf("slide %d: %+v", i, c)
		}
	}
	n := 0
	for _, name := range files.names {
		if strings.HasSuffix(name, ".xlsx") {
			n++
		}
	}
	if n != 3 {
		t.Fatalf("each chart has its own workbook, got %d: %v", n, files.names)
	}
	// editing one does not touch the others
	_, saved = saveEdited(t, doc, func(d *Deck) { findShape(t, d.Slides[1], 10).Chart.Title = "Only here" })
	if findShape(t, saved.Slides[0], 10).Chart.Title != "Sales" || findShape(t, saved.Slides[2], 10).Chart.Title != "Sales" {
		t.Fatal("a title leaked to another chart")
	}
}

func TestSetWorkbookCellsKeepsTheRest(t *testing.T) {
	doc := mustOpen(t, blankFiles(t).zip(t))
	files, _ := saveEdited(t, doc, func(d *Deck) {
		d.Slides[0].Shapes = append(d.Slides[0].Shapes, newChartShape(10, "column", colTable()))
	})
	wb := []byte(files.str(wbPart1))
	out, err := setWorkbookCells(wb, "Sheet1", map[cellKey]cellVal{{row: 2, col: 1}: {num: fp(99)}, {row: 40, col: 30}: {str: " pad ", isStr: true}})
	if err != nil {
		t.Fatal(err)
	}
	pkg, _ := opc.Open(out, opc.DefaultLimits())
	b, _ := pkg.ReadPart("xl/worksheets/sheet1.xml")
	x := string(b)
	if !strings.Contains(x, "<v>99</v>") || !strings.Contains(x, `xml:space="preserve"`) || !strings.Contains(x, `r="AE40"`) || !strings.Contains(x, "North") {
		t.Fatalf("sheet:\n%s", x)
	}
	if _, err := setWorkbookCells(wb, "Nope", nil); err == nil {
		t.Fatal("unknown sheet")
	}
	if _, err := setWorkbookCells([]byte("PK-not-a-zip"), "Sheet1", nil); err == nil {
		t.Fatal("garbage workbook")
	}
}

func TestParseRef(t *testing.T) {
	for in, want := range map[string]cellRef{
		"Sheet1!$B$2:$B$4":  {sheet: "Sheet1", col: 1, r1: 2, r2: 4, single: true},
		"'My ''S'!A1":       {sheet: "My 'S", col: 0, r1: 1, r2: 1, single: true},
		"Sheet1!$A$1:$C$3":  {sheet: "Sheet1", col: 0, r1: 1, r2: 3, single: false},
		"Sheet1!XFD1048576": {sheet: "Sheet1", col: 16383, r1: 1048576, r2: 1048576, single: true},
	} {
		got, ok := parseRef(in)
		if !ok || got != want {
			t.Errorf("%s: %+v %v", in, got, ok)
		}
	}
	for _, in := range []string{"", "A1", "Sheet1!A0", "Sheet1!B5:B2", "Sheet1!XFE1", "Sheet1!A1048577", "Sheet1!1:3", "(Sheet1!A1,Sheet1!B1)"} {
		if _, ok := parseRef(in); ok {
			t.Errorf("%q must not parse", in)
		}
	}
	if mkRef("My 'S", 1, 2, 4) != "'My ''S'!$B$2:$B$4" {
		t.Error("mkRef")
	}
}

func FuzzParseRef(f *testing.F) {
	f.Add("Sheet1!$B$2:$B$4")
	f.Add("'a''b'!A1")
	f.Fuzz(func(t *testing.T, s string) {
		if r, ok := parseRef(s); ok {
			if r.r1 < 1 || r.r2 < r.r1 || r.col < 0 || r.col > 16383 {
				t.Fatalf("%q: %+v", s, r)
			}
			if _, ok2 := parseRef(mkRef(r.sheet, r.col, r.r1, r.r2)); !ok2 {
				t.Fatalf("%q does not round trip", s)
			}
		}
	})
}
