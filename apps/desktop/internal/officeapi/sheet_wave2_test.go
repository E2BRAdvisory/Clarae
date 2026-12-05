package officeapi

import (
	"encoding/json"
	"strings"
	"testing"

	"clarae/apps/desktop/internal/office/sheet"
)

func TestSheetAPISecondWave(t *testing.T) {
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
	// every new command travels as JSON
	patch, err := sheetCall[sheet.Patch](t, o, "Apply", id, []json.RawMessage{
		json.RawMessage(`{"op":"setCell","row":0,"col":0,"value":"5"}`),
		json.RawMessage(`{"op":"setCell","row":1,"col":0,"value":"150"}`),
		json.RawMessage(`{"op":"defineName","name":"Limit","value":"=100","comment":"top"}`),
		json.RawMessage(`{"op":"setValidation","range":{"r1":0,"c1":1,"r2":9,"c2":1},"validation":{"type":"list","values":["Yes","No"],"ignoreBlank":true,"showError":true,"errorMessage":"Pick one"}}`),
		json.RawMessage(`{"op":"addCfRule","range":{"r1":0,"c1":0,"r2":9,"c2":0},"cfRule":{"type":"expression","formulas":["A1>Limit"],"style":{"fill":"#ffc7ce","fontColor":"#9c0006"}}}`),
		json.RawMessage(`{"op":"addNote","row":1,"col":0,"value":"over the limit","author":"Ann"}`),
	}, win)
	if err != nil {
		t.Fatal(err)
	}
	if len(patch.Names) != 1 || patch.Names[0].Name != "Limit" || patch.Names[0].Comment != "top" {
		t.Fatalf("names in the patch: %+v", patch.Names)
	}
	var over sheet.RenderCell
	for _, c := range patch.Cells {
		if c.R == 1 && c.C == 0 {
			over = c
		}
	}
	if over.CF == nil || over.CF.Fill != "#ffc7ce" || over.CF.FontColor != "#9c0006" || !over.Note {
		t.Fatalf("the cell carries its formatting and its note: %+v", over)
	}
	// the JSON the UI reads
	raw, _ := json.Marshal(over)
	if !strings.Contains(string(raw), `"cf":{"fill":"#ffc7ce","fontColor":"#9c0006"}`) || !strings.Contains(string(raw), `"note":true`) {
		t.Fatalf("%s", raw)
	}
	names, err := sheetCall[[]sheet.NameInfo](t, o, "Names", id)
	if err != nil || len(names) != 1 || names[0].Kind != "constant" {
		t.Fatalf("%+v %v", names, err)
	}
	choices, err := sheetCall[sheet.ValidationChoices](t, o, "ValidationList", id, "", 2, 1)
	if err != nil || strings.Join(choices.Items, ",") != "Yes,No" || !choices.Dropdown {
		t.Fatalf("%+v %v", choices, err)
	}
	res, err := sheetCall[sheet.CheckResult](t, o, "CheckValue", id, "", 2, 1, "Maybe")
	if err != nil || res.OK || res.Style != "stop" || res.Message != "Pick one" {
		t.Fatalf("%+v %v", res, err)
	}
	if res, _ = sheetCall[sheet.CheckResult](t, o, "CheckValue", id, "", 2, 1, "Yes"); !res.OK {
		t.Fatal("Yes is in the list")
	}
	if _, err := sheetCall[sheet.Patch](t, o, "Apply", id, []sheet.Op{{Op: "setCell", Row: 3, Col: 1, Value: "Perhaps"}}, win); err != nil {
		t.Fatal(err)
	}
	bad, err := sheetCall[[]sheet.CellPos](t, o, "InvalidCells", id, "", nil)
	if err != nil || len(bad) != 1 || bad[0].R != 3 || bad[0].C != 1 {
		t.Fatalf("%+v %v", bad, err)
	}
	rules, err := sheetCall[sheet.CfRuleSet](t, o, "CfRules", id, "", nil)
	if err != nil || len(rules.Rules) != 1 || rules.Rules[0].Type != "expression" || rules.Rules[0].Style == nil || rules.Rules[0].Priority != 1 {
		t.Fatalf("%+v %v", rules, err)
	}
	notes, err := sheetCall[[]sheet.NoteInfo](t, o, "Notes", id, "")
	if err != nil || len(notes) != 1 || notes[0].Note == nil || notes[0].Note.Text != "over the limit" || notes[0].Note.Author != "Ann" {
		t.Fatalf("%+v %v", notes, err)
	}
	detail, err := sheetCall[sheet.CellDetail](t, o, "Cell", id, "", 1, 0)
	if err != nil || detail.Note == nil || detail.Note.Author != "Ann" {
		t.Fatalf("%+v %v", detail, err)
	}
	// the "show formulas" view, by the method and by the window of the patches
	cells, err := sheetCall[[]sheet.RenderCell](t, o, "QueryFormulas", id, "", 0, 0, 0, 0, true)
	if err != nil || len(cells) != 1 || cells[0].Text != "5" {
		t.Fatalf("%+v %v", cells, err)
	}
	if _, err := sheetCall[sheet.Patch](t, o, "Apply", id, []sheet.Op{{Op: "setCell", Row: 0, Col: 2, Value: "=A1+1"}}, &sheet.Window{Range: sheet.Range{R2: 5, C2: 5}, Formulas: true}); err != nil {
		t.Fatal(err)
	}
	cells, _ = sheetCall[[]sheet.RenderCell](t, o, "QueryFormulas", id, "", 0, 2, 0, 2, true)
	if len(cells) != 1 || cells[0].Text != "=A1+1" || cells[0].Kind != "s" {
		t.Fatalf("%+v", cells)
	}
	// what was saved opens again with all of it
	b64, err := sheetCall[string](t, o, "Serialize", id)
	if err != nil {
		t.Fatal(err)
	}
	again, err := sheetCall[SheetOpened](t, o, "Open", b64, "copy.xlsx")
	if err != nil {
		t.Fatal(err)
	}
	if rules, _ = sheetCall[sheet.CfRuleSet](t, o, "CfRules", again.SessionID, "", nil); len(rules.Rules) != 1 {
		t.Fatalf("%+v", rules)
	}
	if notes, _ = sheetCall[[]sheet.NoteInfo](t, o, "Notes", again.SessionID, ""); len(notes) != 1 {
		t.Fatalf("%+v", notes)
	}
	if names, _ = sheetCall[[]sheet.NameInfo](t, o, "Names", again.SessionID); len(names) != 1 {
		t.Fatalf("%+v", names)
	}
	// empty answers are [], not null
	if raw, err := sheetCall[json.RawMessage](t, o, "Notes", "nope", ""); err == nil {
		t.Fatalf("unknown session: %s", raw)
	}
	if raw, err := sheetCall[json.RawMessage](t, o, "InvalidCells", again.SessionID, "", map[string]int{"r1": 50, "c1": 0, "r2": 60, "c2": 5}); err != nil || string(raw) != "[]" {
		t.Fatalf("%s %v", raw, err)
	}
}
