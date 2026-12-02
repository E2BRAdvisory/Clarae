package app

import (
	"strings"
	"testing"
)

func TestBasesAPIRunWithOptionsSearch(t *testing.T) {
	a, info, _ := newTestApp(t)
	v, b := NewVaultAPI(a), NewBasesAPI(a)
	notes := map[string]string{
		"Tasks/Alpha.md": "---\nstatus: Todo\nowner: zelda\n---\n# Launch plan\n\nbody\n",
		"Tasks/Beta.md":  "---\nstatus: Doing\n---\n# Budget\n\nthe needle is here\n",
		"Tasks/Gamma.md": "---\nstatus: Done\n---\n# Other\n\nnothing\n",
		"Out/Delta.md":   "---\nstatus: Todo\n---\n# Budget outside\n\nneedle\n",
	}
	for p, c := range notes {
		if _, err := v.WriteNote(info.ID, p, c, ""); err != nil {
			t.Fatal(err)
		}
	}
	waitIndexed(t, a, info.ID, len(notes))
	if _, err := v.WriteNote(info.ID, "Tasks/Board.base", b.NewKanbanContent("Tasks"), ""); err != nil {
		t.Fatal(err)
	}
	paths := func(opts string) []string {
		t.Helper()
		r, err := b.RunWithOptions(info.ID, "Tasks/Board.base", 0, "", opts)
		if err != nil {
			t.Fatalf("%s: %v", opts, err)
		}
		var out []string
		for _, row := range r.Rows {
			out = append(out, row.Path)
		}
		return out
	}
	all := paths("")
	if len(all) != 3 {
		t.Fatalf("all: %v", all)
	}
	// An empty query is Run.
	r, _ := b.Run(info.ID, "Tasks/Board.base", 0, "")
	if got := paths(`{"query":""}`); len(got) != len(r.Rows) {
		t.Errorf("empty query: %v", got)
	}
	// Text in the body, in the frontmatter, and in the first H1; the filters of the base still apply.
	if got := paths(`{"query":"needle"}`); len(got) != 1 || got[0] != "Tasks/Beta.md" {
		t.Errorf("body: %v", got)
	}
	if got := paths(`{"query":"zelda"}`); len(got) != 1 || got[0] != "Tasks/Alpha.md" {
		t.Errorf("frontmatter: %v", got)
	}
	if got := paths(`{"query":"LAUNCH"}`); len(got) != 1 || got[0] != "Tasks/Alpha.md" {
		t.Errorf("H1, case-insensitive: %v", got)
	}
	// A query the search syntax rejects (typing an open quote) is a phrase, not an error.
	if got := paths(`{"query":"\"needle"}`); len(got) != 1 || got[0] != "Tasks/Beta.md" {
		t.Errorf("open quote: %v", got)
	}
	if got := paths(`{"query":"nomatchanywhere"}`); len(got) != 0 {
		t.Errorf("no match: %v", got)
	}
	if _, err := b.RunWithOptions(info.ID, "Tasks/Board.base", 0, "", "{"); err == nil {
		t.Error("options must be JSON")
	}
	if _, err := b.RunWithOptions(info.ID, "Tasks/Board.base", 0, "", `{"query":"`+strings.Repeat("x", maxBaseQuery+1)+`"}`); err == nil {
		t.Error("a long query is refused")
	}
	// The kanban run always carries the title and the progress.
	rr, _ := b.RunWithOptions(info.ID, "Tasks/Board.base", 0, "", `{"query":"needle"}`)
	ids := map[string]int{}
	for i, c := range rr.Columns {
		ids[c.ID] = i
	}
	if i, ok := ids["file.heading"]; !ok || rr.Rows[0].Cells[i].V != "Budget" {
		t.Errorf("heading column: %+v", rr.Rows[0].Cells)
	}
	if _, ok := ids["progress"]; !ok {
		t.Error("progress column")
	}
}

func TestBasesAPIUpdateBase(t *testing.T) {
	a, info, _ := newTestApp(t)
	v, b := NewVaultAPI(a), NewBasesAPI(a)
	if _, err := v.WriteNote(info.ID, "Tasks/Board.base", b.NewKanbanContent("Tasks"), ""); err != nil {
		t.Fatal(err)
	}
	cur, _ := b.Load(info.ID, "Tasks/Board.base")
	w, err := b.UpdateBase(info.ID, "Tasks/Board.base", `{"addView":{"type":"list","name":"Plain"}}`, cur.Hash)
	if err != nil {
		t.Fatal(err)
	}
	bi, _ := b.Load(info.ID, "Tasks/Board.base")
	if len(bi.Views) != 2 || bi.Views[1].Type != "list" || !bi.Managed || bi.Hash != w.Hash {
		t.Fatalf("add: %+v", bi)
	}
	// A stale hash is refused.
	if _, err := b.UpdateBase(info.ID, "Tasks/Board.base", `{"removeView":1}`, cur.Hash); err == nil {
		t.Error("stale hash")
	}
	// Base filters keep the system ones.
	if _, err := b.UpdateBase(info.ID, "Tasks/Board.base", `{"setBaseFilters":{"op":"and","children":["status != \"Done\""]}}`, w.Hash); err != nil {
		t.Fatal(err)
	}
	bi, _ = b.Load(info.ID, "Tasks/Board.base")
	if len(bi.Views[0].BaseFilters) != 3 || bi.Views[0].BaseFilters[2].Text != `status != "Done"` || bi.ProtectedLines[1].From == 0 {
		t.Errorf("base filters: %+v", bi.Views[0].BaseFilters)
	}
	if bi.SystemFilters[1] != `file.path.contains("Tasks")` {
		t.Errorf("system: %q", bi.SystemFilters)
	}
	// Errors: invalid JSON, invalid expression, last view.
	for _, p := range []string{"{", `{"setBaseFilters":"a =="}`, `{"addView":{"type":"nope"}}`} {
		if _, err := b.UpdateBase(info.ID, "Tasks/Board.base", p, ""); err == nil {
			t.Errorf("%s must fail", p)
		}
	}
	if _, err := b.UpdateBase(info.ID, "Tasks/Board.base", `{"removeView":1}`, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := b.UpdateBase(info.ID, "Tasks/Board.base", `{"removeView":0}`, ""); err == nil {
		t.Error("the last view is not removed")
	}
	// A view patch can change the type and set the filters of one view.
	if _, err := b.UpdateView(info.ID, "Tasks/Board.base", 0, `{"setType":"table","setFilters":{"op":"or","children":["a == 1","b == 2"]}}`, ""); err != nil {
		t.Fatal(err)
	}
	bi, _ = b.Load(info.ID, "Tasks/Board.base")
	if bi.Views[0].Type != "table" || len(bi.Views[0].Filters) != 1 || bi.Views[0].Filters[0].Text != "or(a == 1; b == 2)" {
		t.Errorf("view patch: %+v", bi.Views[0])
	}
	if !bi.Managed {
		t.Error("still managed")
	}
}

func TestBasesAPINewTaskContent(t *testing.T) {
	a, info, _ := newTestApp(t)
	v, b := NewVaultAPI(a), NewBasesAPI(a)
	if _, err := v.WriteNote(info.ID, "Tasks/Board.base", b.NewKanbanContent("Tasks"), ""); err != nil {
		t.Fatal(err)
	}
	text, err := b.NewTaskContent(info.ID, "Tasks/Board.base", 0, "Nuovo task")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(text, "---\nstatus: Todo\npriority: medium\nprogress: 0\ndue:\norder: 1\nstatus_changed: ") || !strings.HasSuffix(text, "---\n\n# Nuovo task\n") {
		t.Errorf("empty board: %q", text)
	}
	for p, ord := range map[string]string{"Tasks/A.md": "3", "Tasks/B.md": "9", "Elsewhere/C.md": "50"} {
		if _, err := v.WriteNote(info.ID, p, "---\nstatus: Todo\norder: "+ord+"\n---\n# x\n", ""); err != nil {
			t.Fatal(err)
		}
	}
	waitIndexed(t, a, info.ID, 3)
	text, err = b.NewTaskContent(info.ID, "Tasks/Board.base", 0, "")
	if err != nil || !strings.Contains(text, "order: 10\n") || !strings.HasSuffix(text, "# New task\n") {
		t.Errorf("max order + 1 over the notes of the kanban: %q %v", text, err)
	}
	// The result is a note the index reads back.
	if _, err := v.WriteNote(info.ID, "Tasks/New.md", text, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := v.WriteNote(info.ID, "Plain.base", b.NewBaseContent("Tasks"), ""); err != nil {
		t.Fatal(err)
	}
	if text, err := b.NewTaskContent(info.ID, "Plain.base", 0, "x"); err != nil || text != "# x\n" {
		t.Errorf("a view that is not a kanban gets the title only: %q %v", text, err)
	}
}
