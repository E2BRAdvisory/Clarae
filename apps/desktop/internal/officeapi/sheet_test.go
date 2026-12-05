package officeapi

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"clarae/apps/desktop/internal/office/sheet"
)

func sheetCall[T any](t *testing.T, o *Office, method string, args ...any) (T, error) {
	t.Helper()
	d := dispatcherOf(t, []any{NewSheetAPI(o)})
	raw, _ := json.Marshal(args)
	out, err := d.Call("SheetAPI", method, string(raw))
	var v T
	if err != nil {
		return v, err
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("%s: %v (%s)", method, err, out)
	}
	return v, nil
}

func TestSheetAPIThroughTheDispatcher(t *testing.T) {
	o := NewOffice()
	defer func() { _ = o.Close() }()
	blank, err := NewOfficeAPI(o).Blank("sheet")
	if err != nil {
		t.Fatal(err)
	}
	opened, err := sheetCall[SheetOpened](t, o, "Open", blank.Data, "new.xlsx")
	if err != nil || opened.SessionID == "" || opened.ReadOnly || len(opened.Sheets) != 1 {
		t.Fatalf("%+v %v", opened, err)
	}
	id := opened.SessionID
	win := &sheet.Window{Range: sheet.Range{R2: 20, C2: 10}}
	patch, err := sheetCall[sheet.Patch](t, o, "Apply", id, []sheet.Op{
		{Op: "setCell", Row: 0, Col: 0, Value: "21"},
		{Op: "setCell", Row: 0, Col: 1, Value: "=A1*2"},
	}, win)
	if err != nil || len(patch.Cells) != 2 || patch.Cells[1].Text != "42" || !patch.CanUndo {
		t.Fatalf("%+v %v", patch, err)
	}
	// An empty range answers [] (JSON), never null: the UI iterates it.
	if raw, err := sheetCall[json.RawMessage](t, o, "Query", id, "", 100, 100, 105, 105); err != nil || string(raw) != "[]" {
		t.Fatalf("empty query: %s %v", raw, err)
	}
	if raw, err := sheetCall[json.RawMessage](t, o, "Styles", id, 1000); err != nil || string(raw) != "[]" {
		t.Fatalf("no new styles: %s %v", raw, err)
	}
	cells, err := sheetCall[[]sheet.RenderCell](t, o, "Query", id, "", 0, 0, 5, 5)
	if err != nil || len(cells) != 2 {
		t.Fatalf("%v %v", cells, err)
	}
	detail, err := sheetCall[sheet.CellDetail](t, o, "Cell", id, "", 0, 1)
	if err != nil || detail.Formula != "=A1*2" {
		t.Fatalf("%+v %v", detail, err)
	}
	if _, err := sheetCall[sheet.Patch](t, o, "Apply", id, []sheet.Op{{Op: "nope"}}, nil); err == nil || !strings.Contains(err.Error(), "unknown command") {
		t.Fatalf("%v", err)
	}
	if _, err := sheetCall[sheet.Patch](t, o, "Undo", id, nil); err != nil {
		t.Fatal(err)
	}
	csv, err := sheetCall[string](t, o, "ExportCSV", id, "", ";")
	if err != nil || csv != "" {
		t.Fatalf("%q %v", csv, err)
	}
	b64, err := sheetCall[string](t, o, "Serialize", id)
	if err != nil {
		t.Fatal(err)
	}
	// What was saved opens again.
	again, err := sheetCall[SheetOpened](t, o, "Open", b64, "copy.xlsx")
	if err != nil || again.SessionID == id || len(again.Sheets) != 1 {
		t.Fatalf("%+v %v", again, err)
	}
	if err := o.Sessions().Close(again.SessionID); err != nil {
		t.Fatal(err)
	}
	if _, err := sheetCall[any](t, o, "Close", id); err != nil {
		t.Fatal(err)
	}
	if _, err := sheetCall[sheet.Info](t, o, "Info", id); err == nil || !strings.HasPrefix(err.Error(), "no-session:") {
		t.Fatalf("closed session: %v", err)
	}
}

func TestSheetAPIOpenRefusals(t *testing.T) {
	o := NewOffice()
	defer func() { _ = o.Close() }()
	ole := base64.StdEncoding.EncodeToString(append([]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}, make([]byte, 64)...))
	res, err := sheetCall[SheetOpened](t, o, "Open", ole, "old.xls")
	if err != nil || !res.ReadOnly || res.SessionID != "" || !strings.HasPrefix(res.Reason, "unsupported-format:") {
		t.Fatalf("%+v %v", res, err)
	}
	if _, err := sheetCall[SheetOpened](t, o, "Open", base64.StdEncoding.EncodeToString([]byte("garbage")), "x.xlsx"); err == nil || !strings.HasPrefix(err.Error(), "invalid-document:") {
		t.Fatalf("%v", err)
	}
	if _, err := sheetCall[SheetOpened](t, o, "Open", "!!!", "x.xlsx"); err == nil {
		t.Fatal("bad base64")
	}
	csv, err := sheetCall[SheetOpened](t, o, "ImportCSV", "a,b\n1,2\n", ",", "t.csv")
	if err != nil || csv.SessionID == "" {
		t.Fatalf("%+v %v", csv, err)
	}
	out, err := sheetCall[string](t, o, "ExportCSV", csv.SessionID, "", "tab")
	if err != nil || out != "a\tb\r\n1\t2\r\n" {
		t.Fatalf("%q %v", out, err)
	}
}

func TestSheetAPIFindFunctionsAndFilter(t *testing.T) {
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
	if _, err := sheetCall[sheet.Patch](t, o, "Apply", id, []sheet.Op{
		{Op: "setCell", Row: 0, Col: 0, Value: "city"}, {Op: "setCell", Row: 1, Col: 0, Value: "Rome"},
		{Op: "setCell", Row: 2, Col: 0, Value: "Milan"}, {Op: "setCell", Row: 3, Col: 0, Value: "rome"},
	}, win); err != nil {
		t.Fatal(err)
	}
	refs, err := sheetCall[[]sheet.CellRef](t, o, "Find", id, map[string]any{"text": "ROME", "wholeWord": true})
	if err != nil || len(refs) != 2 || refs[0].Row != 1 || refs[1].Row != 3 {
		t.Fatalf("%+v %v", refs, err)
	}
	// the new op names and fields travel as JSON
	patch, err := sheetCall[sheet.Patch](t, o, "Apply", id, []json.RawMessage{
		json.RawMessage(`{"op":"filter","range":{"r1":0,"c1":0,"r2":3,"c2":0},"criteria":[{"col":0,"values":["rome"]}]}`),
		json.RawMessage(`{"op":"replace","find":{"text":"Milan"},"with":"Turin"}`),
	}, win)
	if err != nil || patch.Count != 1 || len(patch.Sheets) != 1 || patch.Sheets[0].Filter == nil || len(patch.Sheets[0].Filter.Columns) != 1 {
		t.Fatalf("%+v %v", patch, err)
	}
	layout, err := sheetCall[sheet.Layout](t, o, "Layout", id, "")
	if err != nil || len(layout.Rows) != 1 || layout.Rows[0].Index != 2 || !layout.Rows[0].Hidden || layout.Filter == nil {
		t.Fatalf("%+v %v", layout, err)
	}
	vals, err := sheetCall[sheet.FilterValueList](t, o, "FilterValues", id, "", 0)
	if err != nil || len(vals.Values) != 2 || vals.Values[0].Text != "Rome" || vals.Values[0].Count != 2 || !vals.Values[0].Checked || vals.Values[1].Checked {
		t.Fatalf("%+v %v", vals, err)
	}
	funcs, err := sheetCall[[]sheet.FuncInfo](t, o, "Functions")
	if err != nil || len(funcs) < 150 {
		t.Fatalf("%d %v", len(funcs), err)
	}
	found := false
	for _, f := range funcs {
		if f.Name == "VLOOKUP" {
			found = f.Signature == "VLOOKUP(lookup_value, table_array, col_index_num, [range_lookup])" && f.MinArgs == 3 && f.MaxArgs == 4
		}
	}
	if !found {
		t.Fatal("VLOOKUP signature")
	}
	if _, err := sheetCall[sheet.FilterValueList](t, o, "FilterValues", "nope", "", 0); err == nil {
		t.Fatal("unknown session")
	}
}
