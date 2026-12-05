package officeapi

import (
	"encoding/json"
	"strings"
	"testing"

	"clarae/apps/desktop/internal/office/sheet"
)

// The chart commands and queries travel as JSON like every other command (ADR-0081).
func TestSheetAPICharts(t *testing.T) {
	o := NewOffice()
	defer func() { _ = o.Close() }()
	blank, err := NewOfficeAPI(o).Blank("sheet")
	if err != nil {
		t.Fatal(err)
	}
	opened, err := sheetCall[SheetOpened](t, o, "Open", blank.Data, "new.xlsx")
	if err != nil {
		t.Fatal(err)
	}
	id := opened.SessionID
	win := &sheet.Window{Range: sheet.Range{R2: 20, C2: 10}}
	patch, err := sheetCall[sheet.Patch](t, o, "Apply", id, []json.RawMessage{
		json.RawMessage(`{"op":"setCell","row":0,"col":1,"value":"Sales"}`),
		json.RawMessage(`{"op":"setCell","row":1,"col":0,"value":"Q1"}`),
		json.RawMessage(`{"op":"setCell","row":2,"col":0,"value":"Q2"}`),
		json.RawMessage(`{"op":"setCell","row":1,"col":1,"value":"10"}`),
		json.RawMessage(`{"op":"setCell","row":2,"col":1,"value":"20"}`),
		json.RawMessage(`{"op":"addChart","range":{"r1":0,"c1":0,"r2":2,"c2":1},"chart":{"type":"column","title":"Sales by quarter","anchor":{"kind":"twoCell","from":{"col":3,"row":1},"to":{"col":9,"row":14}}}}`),
	}, win)
	if err != nil {
		t.Fatal(err)
	}
	if !patch.ChartsChanged {
		t.Fatal("chartsChanged must tell the UI to read the charts again")
	}
	charts, err := sheetCall[[]sheet.ChartInfo](t, o, "Charts", id)
	if err != nil || len(charts) != 1 {
		t.Fatalf("%v %v", charts, err)
	}
	raw, _ := json.Marshal(charts[0])
	for _, want := range []string{`"id":"xl/charts/chart1.xml"`, `"sheet":"Sheet1"`, `"anchor":{"kind":"twoCell","from":{"col":3,"row":1},"to":{"col":9,"row":14}`, `"kind":"column"`, `"title":"Sales by quarter"`, `"f":"Sheet1!$B$2:$B$3"`, `"num":[10,20]`, `"editable":true`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("the JSON lacks %s:\n%s", want, raw)
		}
	}
	if _, err := sheetCall[sheet.Patch](t, o, "Apply", id, []json.RawMessage{
		json.RawMessage(`{"op":"setCell","row":1,"col":1,"value":"15"}`),
		json.RawMessage(`{"op":"setChart","chartId":"xl/charts/chart1.xml","chart":{"type":"line","legend":"b","series":[{"from":0,"color":"#ff0000"}]}}`),
	}, win); err != nil {
		t.Fatal(err)
	}
	data, err := sheetCall[sheet.ChartInfo](t, o, "ChartData", id, "xl/charts/chart1.xml")
	if err != nil || data.Chart.Kind != "line" || *data.Chart.Plots[0].Series[0].Val.Num[0] != 15 || data.Chart.Legend.Pos != "b" || data.Chart.Plots[0].Series[0].Color != "#ff0000" {
		t.Fatalf("%v %+v", err, data.Chart)
	}
	if _, err := sheetCall[sheet.ChartInfo](t, o, "ChartData", id, "xl/charts/none.xml"); err == nil {
		t.Fatal("unknown chart")
	}
	spark, err := sheetCall[sheet.SparklineSet](t, o, "Sparklines", id, "")
	if err != nil || spark.Groups == nil || len(spark.Groups) != 0 {
		t.Fatalf("%v %+v", err, spark)
	}
	if raw, _ := json.Marshal(spark); string(raw) != `{"groups":[]}` {
		t.Fatalf("an empty answer is [], not null: %s", raw)
	}
	if _, err := sheetCall[string](t, o, "Serialize", id); err != nil {
		t.Fatal(err)
	}
}
func TestSheetAPIPivots(t *testing.T) {
	o := NewOffice()
	defer func() { _ = o.Close() }()
	blank, err := NewOfficeAPI(o).Blank("sheet")
	if err != nil {
		t.Fatal(err)
	}
	opened, err := sheetCall[SheetOpened](t, o, "Open", blank.Data, "new.xlsx")
	if err != nil {
		t.Fatal(err)
	}
	id := opened.SessionID
	win := &sheet.Window{Range: sheet.Range{R2: 20, C2: 10}}
	if ps, err := sheetCall[[]sheet.PivotInfo](t, o, "Pivots", id, ""); err != nil || ps == nil || len(ps) != 0 {
		t.Fatalf("an empty answer is [], not null: %v %v", ps, err)
	}
	patch, err := sheetCall[sheet.Patch](t, o, "Apply", id, []json.RawMessage{
		json.RawMessage(`{"op":"setCell","row":0,"col":0,"value":"Region"}`), json.RawMessage(`{"op":"setCell","row":0,"col":1,"value":"Amount"}`),
		json.RawMessage(`{"op":"setCell","row":1,"col":0,"value":"N"}`), json.RawMessage(`{"op":"setCell","row":1,"col":1,"value":"4"}`),
		json.RawMessage(`{"op":"setCell","row":2,"col":0,"value":"S"}`), json.RawMessage(`{"op":"setCell","row":2,"col":1,"value":"6"}`),
		json.RawMessage(`{"op":"setCell","row":3,"col":0,"value":"N"}`), json.RawMessage(`{"op":"setCell","row":3,"col":1,"value":"1"}`),
		json.RawMessage(`{"op":"addSheet","newName":"Pivots"}`),
		json.RawMessage(`{"op":"addPivot","sheet":"Pivots","row":0,"col":0,"pivot":{"source":"Sheet1!A1:B4","rows":[0],"data":[{"field":1,"fn":"sum","numFmt":"0.0"}]}}`),
	}, win)
	if err != nil || !patch.PivotsChanged {
		t.Fatalf("%v %+v", err, patch)
	}
	ps, err := sheetCall[[]sheet.PivotInfo](t, o, "Pivots", id, "Pivots")
	if err != nil || len(ps) != 1 {
		t.Fatalf("%v %v", ps, err)
	}
	raw, _ := json.Marshal(ps[0])
	for _, want := range []string{`"id":"xl/pivotTables/pivotTable1.xml"`, `"name":"PivotTable1"`, `"sheet":"Pivots"`, `"location":{"r1":0,"c1":0,"r2":3,"c2":1}`, `"source":{"sheet":"Sheet1","ref":"A1:B4"}`, `"rows":[0]`, `"cols":[]`, `"data":[{"field":1,"fn":"sum","name":"Sum of Amount","numFmt":"0.0"}]`, `"items":["N","S"]`, `"rowGrandTotals":true`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("the JSON lacks %s:\n%s", want, raw)
		}
	}
	cells, err := sheetCall[[]sheet.RenderCell](t, o, "Query", id, "Pivots", 0, 0, 3, 1)
	if err != nil || len(cells) != 8 {
		t.Fatalf("%v %v", cells, err)
	}
	if cells[3].Text != "5.0" || cells[7].Text != "11.0" {
		t.Fatalf("the data cells use the number format of the value field: %+v", cells)
	}
	if _, err := sheetCall[sheet.Patch](t, o, "Apply", id, []json.RawMessage{json.RawMessage(`{"op":"setPivot","pivotId":"xl/pivotTables/pivotTable1.xml","pivot":{"cols":[],"data":[{"field":1,"fn":"count","name":"N"}],"fields":[{"field":0,"sort":"desc"}]}}`)}, win); err != nil {
		t.Fatal(err)
	}
	if got, _ := sheetCall[[]sheet.RenderCell](t, o, "Query", id, "Pivots", 1, 0, 1, 1); len(got) != 2 || got[0].Text != "S" || got[1].Text != "1" {
		t.Fatalf("%+v", got)
	}
	if _, err := sheetCall[string](t, o, "Serialize", id); err != nil {
		t.Fatal(err)
	}
}
