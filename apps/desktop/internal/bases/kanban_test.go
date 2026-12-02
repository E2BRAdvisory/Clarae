package bases

import (
	"reflect"
	"strings"
	"testing"
)

const kanbanBase = `views:
  - type: kanban
    name: Board
    kanban:
      columns: [Todo, Doing, Done]
      meta: [effort]
      dueWarnDays: 5
      doneColumns: [Done]
  - type: kanban
    name: Defaults
    groupBy:
      property: stage
`

func TestParseKanban(t *testing.T) {
	b, err := Parse([]byte(kanbanBase))
	if err != nil {
		t.Fatal(err)
	}
	v := b.Views[0]
	if !v.Supported || v.Kanban == nil || v.GroupBy == nil || v.GroupBy.Property != KanbanStatus {
		t.Fatalf("view: %+v", v)
	}
	k := *v.Kanban
	if !reflect.DeepEqual(k.Columns, []string{"Todo", "Doing", "Done"}) || k.DueWarnDays != 5 ||
		k.Priority != "priority" || k.DoneCutoffDays != 3 || !reflect.DeepEqual(k.Meta, []string{"effort"}) {
		t.Errorf("options: %+v", k)
	}
	d := b.Views[1]
	if d.GroupBy.Property != "stage" || !reflect.DeepEqual(*d.Kanban, DefaultKanban()) {
		t.Errorf("defaults: %+v %+v", d.GroupBy, d.Kanban)
	}
	// Wrong types keep the defaults.
	if got := parseKanban(map[string]any{"due": 3, "dueWarnDays": "x", "columns": "Todo"}); !reflect.DeepEqual(got, DefaultKanban()) {
		t.Errorf("tolerant: %+v", got)
	}
}

func TestRunKanban(t *testing.T) {
	b, _ := Parse([]byte(kanbanBase))
	notes := []*Note{
		mkNote("b.md", map[string]any{"status": "Todo", "order": 2.0, "priority": "high", "effort": 3.0}),
		mkNote("a.md", map[string]any{"status": "Todo", "order": 1.0, "due": "2026-03-20"}),
		mkNote("c.md", map[string]any{"status": "Done"}),
		mkNote("d.md", map[string]any{}),
	}
	res, err := b.Run(notes, 0, RunOptions{Now: testNow})
	if err != nil {
		t.Fatal(err)
	}
	if res.Kanban == nil || res.GroupBy != "status" {
		t.Fatalf("result: %+v", res)
	}
	var ids []string
	for _, c := range res.Columns {
		ids = append(ids, c.ID)
	}
	want := []string{"file.name", "file.heading", "status", "priority", "due", "status_changed", "order", "progress", "effort", "file.mtime"}
	if !reflect.DeepEqual(ids, want) {
		t.Errorf("columns: %v", ids)
	}
	var paths []string
	for _, r := range res.Rows {
		paths = append(paths, r.Path)
	}
	// Grouped by status, then by order inside a column.
	if got := strings.Join(paths, ","); !strings.Contains(got, "a.md,b.md") {
		t.Errorf("rows: %v", got)
	}
	if len(res.Groups) != 3 {
		t.Errorf("groups: %+v", res.Groups)
	}
}

func TestKanbanPatchAndNew(t *testing.T) {
	opts := DefaultKanban()
	opts.Columns = []string{"Backlog", "Now"}
	out, err := ApplyViewPatch([]byte(kanbanBase), 0, ViewPatch{Kanban: &opts})
	if err != nil {
		t.Fatal(err)
	}
	b, err := Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	if got := b.Views[0].Kanban.Columns; !reflect.DeepEqual(got, []string{"Backlog", "Now"}) {
		t.Errorf("columns after patch: %v\n%s", got, out)
	}
	if b.Views[0].Name != "Board" {
		t.Error("the patch keeps the rest of the view")
	}

	nb, err := Parse(NewKanban("Work/Projects"))
	if err != nil {
		t.Fatal(err)
	}
	if len(nb.Views) != 1 || nb.Views[0].Type != "kanban" || len(nb.Notices) != 0 ||
		!reflect.DeepEqual(nb.Views[0].Kanban.Columns, []string{"Todo", "Doing", "Done"}) {
		t.Fatalf("new kanban: %+v %v", nb.Views, nb.Notices)
	}
	txt := string(NewKanban("Work/Projects"))
	for _, want := range []string{"clarae:\n  kind: kanban\n", "- file.ext == 'md'\n", `- file.path.contains("Work/Projects")`} {
		if !strings.Contains(txt, want) {
			t.Errorf("the new kanban lacks %q:\n%s", want, txt)
		}
	}
	if !nb.Managed || !Managed([]byte(txt)) {
		t.Error("the new kanban is managed")
	}
	if _, ch := EnforceSystem([]byte(txt), "Work/Projects/Kanban.base"); ch {
		t.Error("a new kanban is already aligned")
	}
	if !strings.Contains(string(NewKanban("")), `file.path.contains("")`) {
		t.Error("root kanban")
	}
}
