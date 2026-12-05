package chart

import (
	"strings"
	"testing"
)

const excelColumn = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<c:chartSpace xmlns:c="http://schemas.openxmlformats.org/drawingml/2006/chart" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:c16r2="http://schemas.microsoft.com/office/drawing/2015/06/chart"><c:date1904 val="0"/><c:roundedCorners val="0"/><c:chart><c:title><c:tx><c:rich><a:bodyPr/><a:lstStyle/><a:p><a:pPr><a:defRPr b="1"/></a:pPr><a:r><a:rPr lang="en-US" b="1"/><a:t>Sales</a:t></a:r></a:p></c:rich></c:tx><c:overlay val="0"/></c:title><c:autoTitleDeleted val="0"/><c:plotArea><c:layout/><c:barChart><c:barDir val="col"/><c:grouping val="clustered"/><c:varyColors val="0"/><c:ser><c:idx val="0"/><c:order val="0"/><c:tx><c:strRef><c:f>Data!$B$1</c:f><c:strCache><c:ptCount val="1"/><c:pt idx="0"><c:v>North</c:v></c:pt></c:strCache></c:strRef></c:tx><c:spPr><a:solidFill><a:srgbClr val="FF0000"/></a:solidFill></c:spPr><c:invertIfNegative val="0"/><c:dLbls><c:showVal val="1"/></c:dLbls><c:cat><c:strRef><c:f>Data!$A$2:$A$4</c:f><c:strCache><c:ptCount val="3"/><c:pt idx="0"><c:v>Q1</c:v></c:pt><c:pt idx="1"><c:v>Q2</c:v></c:pt><c:pt idx="2"><c:v>Q3</c:v></c:pt></c:strCache></c:strRef></c:cat><c:val><c:numRef><c:f>Data!$B$2:$B$4</c:f><c:numCache><c:formatCode>General</c:formatCode><c:ptCount val="3"/><c:pt idx="0"><c:v>10</c:v></c:pt><c:pt idx="2"><c:v>30.5</c:v></c:pt></c:numCache></c:numRef></c:val><c:extLst><c:ext uri="{C3380CC4-5D6E-409C-BE32-E72D297353CC}" xmlns:c16="http://schemas.microsoft.com/office/drawing/2014/chart"><c16:uniqueId val="{00000000-0001-0000-0000-000000000000}"/></c:ext></c:extLst></c:ser><c:ser><c:idx val="1"/><c:order val="1"/><c:tx><c:strRef><c:f>Data!$C$1</c:f><c:strCache><c:ptCount val="1"/><c:pt idx="0"><c:v>South</c:v></c:pt></c:strCache></c:strRef></c:tx><c:spPr><a:solidFill><a:schemeClr val="accent2"/></a:solidFill></c:spPr><c:invertIfNegative val="0"/><c:cat><c:strRef><c:f>Data!$A$2:$A$4</c:f></c:strRef></c:cat><c:val><c:numRef><c:f>Data!$C$2:$C$4</c:f></c:numRef></c:val></c:ser><c:gapWidth val="219"/><c:axId val="111"/><c:axId val="222"/></c:barChart><c:catAx><c:axId val="111"/><c:scaling><c:orientation val="minMax"/></c:scaling><c:delete val="0"/><c:axPos val="b"/><c:numFmt formatCode="General" sourceLinked="1"/><c:majorTickMark val="none"/><c:minorTickMark val="none"/><c:tickLblPos val="nextTo"/><c:crossAx val="222"/><c:crosses val="autoZero"/><c:auto val="1"/><c:lblAlgn val="ctr"/><c:lblOffset val="100"/><c:noMultiLvlLbl val="0"/></c:catAx><c:valAx><c:axId val="222"/><c:scaling><c:orientation val="minMax"/><c:max val="100"/></c:scaling><c:delete val="0"/><c:axPos val="l"/><c:majorGridlines/><c:numFmt formatCode="General" sourceLinked="1"/><c:majorTickMark val="none"/><c:minorTickMark val="none"/><c:tickLblPos val="nextTo"/><c:crossAx val="111"/><c:crosses val="autoZero"/><c:crossBetween val="between"/></c:valAx><c:spPr><a:noFill/></c:spPr></c:plotArea><c:legend><c:legendPos val="b"/><c:overlay val="0"/></c:legend><c:plotVisOnly val="1"/><c:dispBlanksAs val="gap"/></c:chart><c:spPr><a:solidFill><a:srgbClr val="FFFFFF"/></a:solidFill></c:spPr><c:txPr><a:bodyPr/><a:lstStyle/><a:p><a:pPr><a:defRPr/></a:pPr><a:endParaRPr lang="en-US"/></a:p></c:txPr><c:externalData r:id="rId1"><c:autoUpdate val="0"/></c:externalData><c:userShapes r:id="rId2"/></c:chartSpace>`

func TestParseColumn(t *testing.T) {
	c, err := Parse([]byte(excelColumn))
	if err != nil {
		t.Fatal(err)
	}
	if c.Kind != TypeColumn || !c.Editable || !c.Drawn || c.Title != "Sales" || c.Legend == nil || c.Legend.Pos != "b" {
		t.Fatalf("%+v", c)
	}
	p := c.Plots[0]
	if len(p.Series) != 2 || p.Series[0].Name != "North" || p.Series[0].NameRef != "Data!$B$1" || p.Series[0].Color != "#ff0000" || p.Series[1].Scheme != "accent2" || !p.Series[0].Labels {
		t.Fatalf("%+v", p.Series)
	}
	v := p.Series[0].Val
	if v.F != "Data!$B$2:$B$4" || len(v.Num) != 3 || v.Num[0] == nil || *v.Num[0] != 10 || v.Num[1] != nil || *v.Num[2] != 30.5 {
		t.Fatalf("%+v", v)
	}
	if cat := p.Series[0].Cat; cat.Kind != "str" || len(cat.Str) != 3 || cat.Str[2] != "Q3" {
		t.Fatalf("%+v", cat)
	}
	if len(c.Axes) != 2 || c.Axes[1].Max == nil || *c.Axes[1].Max != 100 || !c.Axes[1].Gridlines {
		t.Fatalf("%+v", c.Axes)
	}
}

func TestApplyKeepsWhatItDoesNotKnow(t *testing.T) {
	title := "Revenue"
	out, err := Apply([]byte(excelColumn), Patch{Title: &title}, nil)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, want := range []string{"c16:uniqueId", "<c:externalData r:id=\"rId1\">", "<c:userShapes r:id=\"rId2\"/>", "<c:txPr>", "xmlns:c16r2=", "<a:t>Revenue</a:t>", "b=\"1\"", "<c:gapWidth val=\"219\"/>"} {
		if !strings.Contains(s, want) {
			t.Errorf("lost %q:\n%s", want, s)
		}
	}
	c, err := Parse(out)
	if err != nil || c.Title != "Revenue" || c.Kind != TypeColumn {
		t.Fatalf("%v %+v", err, c)
	}
}

func TestApplyTypeChanges(t *testing.T) {
	data := []byte(excelColumn)
	for _, typ := range Types() {
		typ := typ
		out, err := Apply(data, Patch{Type: &typ}, nil)
		if err != nil {
			t.Fatalf("%s: %v", typ, err)
		}
		c, err := Parse(out)
		if err != nil {
			t.Fatalf("%s: %v", typ, err)
		}
		if c.Kind != typ || !c.Editable {
			t.Errorf("%s: read back as %s (%s)", typ, c.Kind, c.Reason)
		}
		want := 2
		if typ == TypePie || typ == TypeDoughnut {
			want = 1
		}
		if len(c.Plots[0].Series) != want {
			t.Errorf("%s: %d series", typ, len(c.Plots[0].Series))
		}
		if c.Title != "Sales" || c.Legend == nil {
			t.Errorf("%s: title or legend lost", typ)
		}
		again, err := Apply(out, Patch{Type: &typ}, nil)
		if err != nil {
			t.Fatalf("%s again: %v", typ, err)
		}
		if c2, _ := Parse(again); c2.Kind != typ {
			t.Errorf("%s again: %s", typ, c2.Kind)
		}
		if typ != TypePie && typ != TypeDoughnut && !strings.Contains(string(out), "c16:uniqueId") {
			t.Errorf("%s: the extLst of the series was lost", typ)
		}
	}
}

func TestApplySeriesAndColor(t *testing.T) {
	from := 1
	specs := []SeriesSpec{{From: &from, Color: "#00ff00"}, {Name: "East", Cat: "Data!$A$2:$A$4", Val: "Data!$D$2:$D$4"}}
	res := func(ref string, num bool) (Data, bool) {
		if !num && strings.HasSuffix(ref, "$1") {
			return Data{Kind: "str", Str: []string{"South"}}, true
		}
		if num {
			f := 7.0
			return Data{Kind: "num", Num: []*float64{&f, &f, &f}}, true
		}
		return Data{Kind: "str", Str: []string{"x", "y", "z"}}, true
	}
	out, err := Apply([]byte(excelColumn), Patch{Series: &specs}, res)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := Parse(out)
	s := c.Plots[0].Series
	if len(s) != 2 || s[0].Name != "South" || s[0].Color != "#00ff00" || s[1].Name != "East" || s[1].Val.F != "Data!$D$2:$D$4" || s[1].Val.Num[0] == nil || *s[1].Val.Num[0] != 7 {
		t.Fatalf("%+v", s)
	}
	if s[0].Idx != 0 || s[1].Order != 1 {
		t.Fatalf("%+v", s)
	}
	if s[0].Val.Num[1] == nil {
		t.Fatalf("cache not refreshed: %+v", s[0].Val)
	}
	nine := 9
	bad := []SeriesSpec{{From: &nine}}
	if _, err := Apply([]byte(excelColumn), Patch{Series: &bad}, nil); err == nil {
		t.Fatal("a missing series must fail")
	}
	badc := []SeriesSpec{{From: &from, Color: "red\"/>"}}
	if _, err := Apply([]byte(excelColumn), Patch{Series: &badc}, nil); err == nil {
		t.Fatal("a bad color must fail")
	}
}

func TestApplyLegendAxesFlags(t *testing.T) {
	none, ct, vt, gap := "", "Quarter", "Euro", "zero"
	vis := false
	out, err := Apply([]byte(excelColumn), Patch{Legend: &none, CatTitle: &ct, ValTitle: &vt, PlotVisOnly: &vis, DispBlanksAs: &gap}, nil)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := Parse(out)
	if c.Legend != nil || c.Axes[0].Title != "Quarter" || c.Axes[1].Title != "Euro" || c.PlotVisOnly || c.DispBlanksAs != "zero" {
		t.Fatalf("%+v", c)
	}
	r := "t"
	out, _ = Apply(out, Patch{Legend: &r}, nil)
	if c, _ = Parse(out); c.Legend == nil || c.Legend.Pos != "t" {
		t.Fatalf("%+v", c.Legend)
	}
	bad := "sideways"
	if _, err := Apply([]byte(excelColumn), Patch{DispBlanksAs: &bad}, nil); err == nil {
		t.Fatal("bad dispBlanksAs")
	}
	empty := ""
	out, _ = Apply([]byte(excelColumn), Patch{Title: &empty}, nil)
	if c, _ = Parse(out); c.Title != "" || !c.AutoTitleDel {
		t.Fatalf("%+v", c)
	}
}

func num(v ...float64) *Data {
	d := &Data{Kind: "num"}
	for i := range v {
		d.Num = append(d.Num, &v[i])
	}
	return d
}

func TestNewAllTypes(t *testing.T) {
	for _, typ := range Types() {
		sp := Spec{Type: typ, Title: "T <&> \"q\"", CatTitle: "x", ValTitle: "y", Legend: "r", Series: []Series{
			{Name: "A", NameRef: "S!$B$1", Cat: &Data{F: "S!$A$2:$A$3", Kind: "str", Str: []string{"a", "b"}}, Val: num(1, 2), XVal: num(1, 2), YVal: num(3, 4)},
			{Name: "B", Cat: &Data{Kind: "str", Str: []string{"a", "b"}}, Val: num(5, 6), XVal: num(1, 2), YVal: num(5, 6)},
		}}
		out, err := New(sp)
		if err != nil {
			t.Fatalf("%s: %v", typ, err)
		}
		c, err := Parse(out)
		if err != nil {
			t.Fatalf("%s: %v\n%s", typ, err, out)
		}
		if c.Kind != typ || !c.Editable || c.Title != sp.Title {
			t.Errorf("%s: %s %v %q", typ, c.Kind, c.Editable, c.Title)
		}
	}
	if _, err := New(Spec{Type: "radar", Series: []Series{{Val: num(1)}}}); err == nil {
		t.Fatal("unknown type")
	}
	if _, err := New(Spec{Type: TypeColumn}); err == nil {
		t.Fatal("no series")
	}
}

func TestNotEditableKinds(t *testing.T) {
	radar := strings.Replace(strings.Replace(excelColumn, "barChart", "radarChart", 2), "<c:barDir val=\"col\"/>", "<c:radarStyle val=\"marker\"/>", 1)
	c, err := Parse([]byte(radar))
	if err != nil || c.Drawn || c.Editable || !strings.HasPrefix(c.Reason, "unsupported-type") {
		t.Fatalf("%v %+v", err, c)
	}
	ty := TypeLine
	if _, err := Apply([]byte(radar), Patch{Type: &ty}, nil); err == nil || !strings.HasPrefix(err.Error(), "unsupported:") {
		t.Fatalf("%v", err)
	}
	title := "x"
	out, err := Apply([]byte(radar), Patch{Title: &title}, nil)
	if err != nil || !strings.Contains(string(out), "radarChart") {
		t.Fatalf("%v", err)
	}
	combo := strings.Replace(excelColumn, "</c:barChart>", "</c:barChart><c:lineChart><c:grouping val=\"standard\"/><c:ser><c:idx val=\"5\"/><c:order val=\"5\"/><c:val><c:numLit><c:ptCount val=\"0\"/></c:numLit></c:val></c:ser><c:axId val=\"111\"/><c:axId val=\"222\"/></c:lineChart>", 1)
	c, _ = Parse([]byte(combo))
	if c.Kind != "combo" || !c.Drawn || c.Editable || c.Reason != "combination" {
		t.Fatalf("%+v", c)
	}
	pivot := strings.Replace(excelColumn, "<c:roundedCorners val=\"0\"/>", "<c:roundedCorners val=\"0\"/><c:pivotSource><c:name>[x]P</c:name><c:fmtId val=\"0\"/></c:pivotSource>", 1)
	if c, _ = Parse([]byte(pivot)); c.Editable || c.Reason != "pivot-chart" {
		t.Fatalf("%+v", c)
	}
}

func TestChartex(t *testing.T) {
	cx := `<cx:chartSpace xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:cx="http://schemas.microsoft.com/office/drawing/2014/chartex"><cx:chartData><cx:data id="0"><cx:strDim type="cat"><cx:f>Sheet1!$A$2:$A$3</cx:f><cx:lvl ptCount="2"><cx:pt idx="0">a</cx:pt><cx:pt idx="1">b</cx:pt></cx:lvl></cx:strDim><cx:numDim type="val"><cx:f>Sheet1!$B$2:$B$3</cx:f><cx:lvl ptCount="2" formatCode="General"><cx:pt idx="0">5</cx:pt><cx:pt idx="1">-2</cx:pt></cx:lvl></cx:numDim></cx:data></cx:chartData><cx:chart><cx:title pos="t"><cx:tx><cx:txData><cx:v>Bridge</cx:v></cx:txData></cx:tx></cx:title><cx:plotArea><cx:plotAreaRegion><cx:series layoutId="waterfall" uniqueId="{1}"><cx:tx><cx:txData><cx:f>Sheet1!$B$1</cx:f><cx:v>Amount</cx:v></cx:txData></cx:tx><cx:dataId val="0"/></cx:series></cx:plotAreaRegion></cx:plotArea></cx:chart></cx:chartSpace>`
	c, err := Parse([]byte(cx))
	if err != nil {
		t.Fatal(err)
	}
	if c.Format != "cx" || c.Title != "Bridge" || c.Drawn || c.Editable || len(c.Plots) != 1 || c.Plots[0].Type != "waterfall" {
		t.Fatalf("%+v", c)
	}
	s := c.Plots[0].Series[0]
	if s.Name != "Amount" || s.Val.F != "Sheet1!$B$2:$B$3" || *s.Val.Num[1] != -2 || s.Cat.Str[1] != "b" {
		t.Fatalf("%+v", s)
	}
	if _, err := Apply([]byte(cx), Patch{}, nil); err == nil {
		t.Fatal("chartex is never rewritten")
	}
}

func TestHostile(t *testing.T) {
	deep := "<c:chartSpace xmlns:c=\"" + nsC + "\">" + strings.Repeat("<c:x>", 200) + strings.Repeat("</c:x>", 200) + "</c:chartSpace>"
	cases := map[string]string{
		"dtd":       `<!DOCTYPE x [<!ENTITY e SYSTEM "file:///etc/passwd">]><c:chartSpace xmlns:c="` + nsC + `">&e;</c:chartSpace>`,
		"deep":      deep,
		"prefix":    "<z:chartSpace/>",
		"two roots": "<a/><b/>",
		"notchart":  "<x/>",
		"empty":     "",
		"unclosed":  "<c:chartSpace xmlns:c=\"" + nsC + "\"><c:chart>",
	}
	for name, in := range cases {
		if _, err := Parse([]byte(in)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	huge := strings.Replace(excelColumn, "<c:ptCount val=\"3\"/><c:pt idx=\"0\"><c:v>10</c:v>", "<c:ptCount val=\"2000000000\"/><c:pt idx=\"0\"><c:v>10</c:v>", 1)
	c, err := Parse([]byte(huge))
	if err != nil || len(c.Plots[0].Series[0].Val.Num) > MaxPoints {
		t.Fatalf("%v", err)
	}
	title := "a\x00b<c:x/>\xef\xbf\xbe"
	out, err := Apply([]byte(excelColumn), Patch{Title: &title}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if c, err = Parse(out); err != nil || c.Title != "ab<c:x/>" {
		t.Fatalf("%v %q", err, c.Title)
	}
}

func FuzzChart(f *testing.F) {
	f.Add([]byte(excelColumn))
	f.Add([]byte("<c:chartSpace xmlns:c=\"" + nsC + "\"><c:chart><c:plotArea><c:pieChart><c:ser><c:val><c:numRef><c:f>A1</c:f></c:numRef></c:val></c:ser></c:pieChart></c:plotArea></c:chart></c:chartSpace>"))
	f.Fuzz(func(t *testing.T, data []byte) {
		c, err := Parse(data)
		if err != nil {
			return
		}
		c.Resolve(func(string, bool) (Data, bool) { return Data{}, false })
		ty := TypeLineMarkers
		title := "t"
		if out, err := Apply(data, Patch{Type: &ty, Title: &title}, nil); err == nil {
			if _, err := Parse(out); err != nil {
				t.Fatalf("a patched chart does not parse: %v", err)
			}
		}
	})
}
func TestPointBudgetOfAChart(t *testing.T) {
	var sers strings.Builder
	for i := 0; i < 12; i++ {
		sers.WriteString("<c:ser><c:idx val=\"1\"/><c:order val=\"1\"/><c:val><c:numRef><c:f>A1</c:f><c:numCache><c:ptCount val=\"100000\"/></c:numCache></c:numRef></c:val></c:ser>")
	}
	data := strings.Replace(excelColumn, "<c:gapWidth val=\"219\"/>", sers.String()+"<c:gapWidth val=\"219\"/>", 1)
	c, err := Parse([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	if !c.Truncated || c.Editable || c.Drawn || !strings.HasPrefix(c.Reason, "too-large") || c.Points() != 0 {
		t.Fatalf("%v %v %v %q %d", c.Truncated, c.Editable, c.Drawn, c.Reason, c.Points())
	}
	// a chart within the budget is untouched by it
	if ok, _ := Parse([]byte(excelColumn)); ok.Truncated || ok.Points() == 0 {
		t.Fatalf("%+v", ok)
	}
}
