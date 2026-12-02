package links_test

import (
	"strings"
	"testing"

	"clarae/apps/desktop/internal/links"
)

func kanbanText(dir string) string {
	return "clarae:\n  kind: kanban\nfilters:\n  and:\n    - file.ext == 'md'\n    - file.path.contains(\"" + dir + "\")\nviews:\n  - type: kanban\n    name: K\n"
}

func TestRenameRewritesManagedKanbanFilter(t *testing.T) {
	plainBase := "filters:\n  and:\n    - file.path.contains(\"Work\")\nviews:\n  - type: table\n    name: T\n"
	e := newRenameEnv(t, map[string]string{
		"Work/Board.base":      kanbanText("Work"),
		"Work/Sub/Deep.base":   kanbanText("Work/Sub"),
		"Work/Plain.base":      plainBase,
		"Work/a.md":            "a\n",
		"Elsewhere/Other.base": kanbanText("Elsewhere"),
	})

	// A file moved to another folder.
	plan := e.rename("Work/Board.base", "Done/Board.base")
	if len(plan.Files) != 1 || plan.Files[0].Path != "Work/Board.base" {
		t.Fatalf("plan: %+v", plan.Files)
	}
	if plan.Files[0].Kind != links.KindKanbanSystem {
		t.Errorf("the kanban rewrite is not a link edit: kind %q", plan.Files[0].Kind)
	}
	if err := e.ix.Full(e.ctx); err != nil {
		t.Fatal(err)
	}
	if got := e.read("Done/Board.base"); got != kanbanText("Done") {
		t.Errorf("file move:\n%s", got)
	}

	// A folder holding two kanbans and an ordinary base: only the kanbans change.
	plan = e.rename("Work", "Archive/Work2")
	if len(plan.Files) != 1 || plan.Files[0].Path != "Work/Sub/Deep.base" {
		t.Fatalf("folder plan: %+v", plan.Files)
	}
	if err := e.ix.Full(e.ctx); err != nil {
		t.Fatal(err)
	}
	if got := e.read("Archive/Work2/Sub/Deep.base"); got != kanbanText("Archive/Work2/Sub") {
		t.Errorf("folder move:\n%s", got)
	}
	if got := e.read("Archive/Work2/Plain.base"); got != plainBase {
		t.Errorf("an ordinary base is not touched:\n%s", got)
	}

	// All or nothing: a kanban changed after the plan makes the whole rename fail and restores.
	plan, err := links.PlanRename(e.ctx, e.ix.DB(), e.fsys, "Elsewhere", "Moved")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.fsys.WriteFile("Elsewhere/Other.base", []byte(kanbanText("Elsewhere")+"# edited\n"), "", false); err != nil {
		t.Fatal(err)
	}
	if err := links.ApplyRename(e.fsys, plan); err == nil || !strings.Contains(err.Error(), "changed") {
		t.Fatalf("stale plan: %v", err)
	}
	if !strings.Contains(e.read("Elsewhere/Other.base"), "# edited") {
		t.Error("the edited kanban must stay")
	}
	// Renaming in place (same folder) leaves the filter alone.
	if plan := e.rename("Archive/Work2/Sub/Deep.base", "Archive/Work2/Sub/Deeper.base"); len(plan.Files) != 0 {
		t.Errorf("a rename in the same folder needs no edit: %+v", plan.Files)
	}
}
