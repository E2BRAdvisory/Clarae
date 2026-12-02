package bases

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"clarae/apps/desktop/internal/store"
)

func TestFileFieldsHeadingFullnameBacklinksEmbeds(t *testing.T) {
	n := mkNote("Work/Plan.md", nil)
	n.Heading = "The plan"
	n.Backlinks = []string{"a.md", "b.md"}
	n.Embeds = []string{"img.png"}
	if got := evalOn(t, n, "file.heading"); got != "The plan" {
		t.Errorf("heading: %v", got)
	}
	if got := evalOn(t, n, "file.fullname"); got != "Plan.md" {
		t.Errorf("fullname: %v", got)
	}
	if got := evalOn(t, n, "file.backlinks.length"); got != 2.0 {
		t.Errorf("backlinks: %v", got)
	}
	if got := evalOn(t, n, "file.embeds.length"); got != 1.0 {
		t.Errorf("embeds: %v", got)
	}
	n.Heading = ""
	if got := evalOn(t, n, "file.heading"); got != "Plan" {
		t.Errorf("heading falls back to the basename: %v", got)
	}
	for _, p := range []string{"heading", "fullname", "backlinks", "embeds"} {
		if !isFileProp(p) || fileKinds[p] == "" {
			t.Errorf("file.%s is not listed", p)
		}
	}
	// As columns of a run.
	b, _ := Parse([]byte("views:\n  - type: table\n    name: T\n    order: [file.heading, file.fullname, file.backlinks, file.embeds]\n"))
	res, err := b.Run([]*Note{n}, 0, RunOptions{Now: testNow})
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range res.Columns {
		if c.Kind == "" || res.Rows[0].Cells[i].K == KindError {
			t.Errorf("column %+v cell %+v", c, res.Rows[0].Cells[i])
		}
	}
}

func TestListViewIsSupported(t *testing.T) {
	b, err := Parse([]byte("views:\n  - type: list\n    name: L\n"))
	if err != nil || !b.Views[0].Supported || len(b.Notices) != 0 {
		t.Fatalf("%+v %v", b, err)
	}
	res, err := b.Run([]*Note{mkNote("a.md", nil)}, 0, RunOptions{Now: testNow})
	if err != nil || res.Type != "list" || len(res.Rows) != 1 {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestLoadNotesNewFields(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "index.db"), store.KindIndex)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	mustExec := func(q string, a ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, q, a...); err != nil {
			t.Fatal(err)
		}
	}
	mustExec(`INSERT INTO files (path, kind, mtime_ns, ctime_ns, size, hash, title, indexed_at) VALUES
		('a.md','md',2000000000,1000000000,5,'h1','a','now'),
		('b.md','md',3000000000,NULL,5,'h2','b','now'),
		('c.md','md',3000000000,0,5,'h3','c','now')`)
	mustExec(`INSERT INTO headings (path, level, text, line) VALUES ('a.md',2,'Sub',1),('a.md',1,'  Second  ',9),('a.md',1,'First H1',3),('b.md',2,'only h2',1)`)
	mustExec(`INSERT INTO links (path,line,kind,target_raw,target_resolved,embed) VALUES
		('a.md',1,'wikilink','b','b.md',0),
		('a.md',2,'wikilink','b','b.md',0),
		('c.md',1,'wikilink','b','b.md',0),
		('b.md',1,'wikilink','b','b.md',0),
		('a.md',3,'wikilink','pic.png','pic.png',1),
		('a.md',4,'wikilink','ghost',NULL,1),
		('a.md',5,'external','http://x',NULL,0)`)
	notes, err := LoadNotes(ctx, db)
	if err != nil || len(notes) != 3 {
		t.Fatalf("%v %d", err, len(notes))
	}
	a, bb, c := notes[0], notes[1], notes[2]
	if a.Heading != "First H1" || bb.Heading != "" {
		t.Errorf("headings: %q %q", a.Heading, bb.Heading)
	}
	if !reflect.DeepEqual(bb.Backlinks, []string{"a.md", "c.md"}) {
		t.Errorf("backlinks (distinct, without itself): %v", bb.Backlinks)
	}
	if !reflect.DeepEqual(a.Embeds, []string{"pic.png", "ghost"}) {
		t.Errorf("embeds: %v", a.Embeds)
	}
	if !a.CTime.Equal(time.Unix(0, 1000000000)) {
		t.Errorf("ctime: %v", a.CTime)
	}
	if !bb.CTime.Equal(bb.MTime) || !c.CTime.Equal(c.MTime) {
		t.Errorf("a missing ctime falls back to mtime: %v %v", bb.CTime, c.CTime)
	}
}

func TestKanbanProgressOption(t *testing.T) {
	if DefaultKanban().Progress != "progress" {
		t.Error("default progress property")
	}
	b, _ := Parse([]byte("views:\n  - type: kanban\n    name: K\n    kanban:\n      progress: pct\n"))
	if b.Views[0].Kanban.Progress != "pct" {
		t.Errorf("%+v", b.Views[0].Kanban)
	}
	n := mkNote("a.md", map[string]any{"status": "Todo", "pct": 40.0})
	n.Heading = "Title A"
	res, err := b.Run([]*Note{n}, 0, RunOptions{Now: testNow})
	if err != nil {
		t.Fatal(err)
	}
	cell := map[string]Cell{}
	for i, c := range res.Columns {
		cell[c.ID] = res.Rows[0].Cells[i]
	}
	if cell["file.heading"].V != "Title A" || cell["pct"].V != 40.0 {
		t.Errorf("a kanban run always returns the heading and the progress: %+v", cell)
	}
	// The patch writes the option.
	opts := DefaultKanban()
	opts.Progress = "done_pct"
	out, err := ApplyViewPatch([]byte(kanbanBase), 0, ViewPatch{Kanban: &opts})
	if err != nil || !strings.Contains(string(out), "progress: done_pct") {
		t.Errorf("%v\n%s", err, out)
	}
}

func TestNewTaskContent(t *testing.T) {
	b, _ := Parse(NewKanban("Tasks"))
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	got, err := NewTaskContent(b.Views[0], 4.5, true, now, "  Buy\nmilk ")
	if err != nil {
		t.Fatal(err)
	}
	want := "---\nstatus: Todo\npriority: medium\nprogress: 0\ndue:\norder: 5\nstatus_changed: 2026-12-02\n---\n\n# Buy milk\n"
	if got != want {
		t.Errorf("got %q want %q", got, want)
	}
	if got, _ := NewTaskContent(b.Views[0], 0, false, now, ""); !strings.Contains(got, "order: 1\n") || !strings.HasSuffix(got, "# New task\n") {
		t.Errorf("empty column / title: %q", got)
	}
	// The first column and the configured properties are used; the note parses back.
	kb, _ := Parse([]byte("views:\n  - type: kanban\n    name: K\n    groupBy: {property: note.stage}\n    kanban: {columns: [Backlog, Doing], due: deadline}\n"))
	got, err = NewTaskContent(kb.Views[0], 0, false, now, "x")
	if err != nil || !strings.Contains(got, "stage: Backlog\n") || !strings.Contains(got, "deadline:\n") {
		t.Errorf("%q %v", got, err)
	}
	// A group property that is not a note property (file.*, formula.*) or no group at all: the key is left out.
	kb2, _ := Parse([]byte("views:\n  - type: kanban\n    name: K\n    groupBy: {property: file.folder}\n    kanban: {due: formula.d, order: file.mtime}\n"))
	got, err = NewTaskContent(kb2.Views[0], 0, false, now, "x")
	if err != nil || strings.Contains(got, "file.") || strings.Contains(got, "formula.") || strings.Contains(got, "status: Todo") ||
		!strings.Contains(got, "priority: medium\n") || !strings.HasSuffix(got, "# x\n") {
		t.Errorf("file/formula keys: %q %v", got, err)
	}
	v := kb.Views[0]
	v.GroupBy = nil
	got, err = NewTaskContent(v, 0, false, now, "x")
	if err != nil || strings.Contains(got, "stage:") || !strings.Contains(got, "progress: 0\n") {
		t.Errorf("no group-by: %q %v", got, err)
	}
	// A view that is not a kanban: the title only.
	tb, _ := Parse([]byte("views:\n  - type: table\n    name: T\n"))
	if got, err := NewTaskContent(tb.Views[0], 0, false, now, "x"); err != nil || got != "# x\n" {
		t.Errorf("table view: %q %v", got, err)
	}
}

func TestMaxOrder(t *testing.T) {
	b, _ := Parse([]byte(kanbanBase))
	notes := []*Note{
		mkNote("a.md", map[string]any{"status": "Todo", "order": 3.0}),
		mkNote("b.md", map[string]any{"status": "Doing", "order": 7.0}),
		mkNote("c.md", map[string]any{"status": "Todo"}),
	}
	res, _ := b.Run(notes, 0, RunOptions{Now: testNow})
	if m, ok := MaxOrder(res, "order"); !ok || m != 7 {
		t.Errorf("%v %v", m, ok)
	}
	if _, ok := MaxOrder(res, "nope"); ok {
		t.Error("unknown column")
	}
	res2, _ := b.Run(notes[2:], 0, RunOptions{Now: testNow})
	if _, ok := MaxOrder(res2, "order"); ok {
		t.Error("no number")
	}
}

const multiViews = `# top comment
filters: file.ext == "md"
views:
  - type: table
    name: One
    order: [file.name]
  - type: cards
    name: Two
`

func TestViewPatchSetTypeAndFilters(t *testing.T) {
	out, err := ApplyViewPatch([]byte(multiViews), 1, ViewPatch{SetType: "list"})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Parse(out)
	if b.Views[1].Type != "list" || b.Views[0].Type != "table" || !strings.Contains(string(out), "# top comment") {
		t.Errorf("set type:\n%s", out)
	}
	if _, err := ApplyViewPatch([]byte(multiViews), 0, ViewPatch{SetType: "gantt"}); err == nil {
		t.Error("an unsupported type is refused")
	}

	// A tree, in the Obsidian form, with nested groups.
	var p ViewPatch
	if err := jsonUnmarshal(`{"setFilters":{"op":"and","children":["status == \"x\"",{"op":"or","children":["a > 1","b > 2"]},{"op":"not","children":["c == 3"]}]}}`, &p); err != nil {
		t.Fatal(err)
	}
	out, err = ApplyViewPatch([]byte(multiViews), 0, p)
	if err != nil {
		t.Fatal(err)
	}
	b, _ = Parse(out)
	if b.Views[0].Filters == nil || b.Views[0].Filters.Describe() != `and(status == "x"; or(a > 1; b > 2); not(c == 3))` || len(b.Notices) != 0 {
		t.Errorf("tree: %v\n%s", b.Views[0].Filters.Describe(), out)
	}
	if !strings.Contains(string(out), "- or:\n") && !strings.Contains(string(out), "or:") {
		t.Errorf("lists in the Obsidian form:\n%s", out)
	}
	// A string.
	if err := jsonUnmarshal(`{"setFilters":"a == 1"}`, &p); err != nil {
		t.Fatal(err)
	}
	out, err = ApplyViewPatch([]byte(multiViews), 1, p)
	b, _ = Parse(out)
	if err != nil || b.Views[1].Filters == nil || b.Views[1].Filters.Src != "a == 1" {
		t.Errorf("string: %v\n%s", err, out)
	}
	// Empty removes the filters of the view; the global ones stay.
	for _, js := range []string{`{"setFilters":""}`, `{"setFilters":{"op":"and","children":[]}}`} {
		p = ViewPatch{}
		if err := jsonUnmarshal(js, &p); err != nil {
			t.Fatal(err)
		}
		base, _ := ApplyViewPatch([]byte(multiViews), 0, ViewPatch{AddFilter: "z == 1"})
		out, err = ApplyViewPatch(base, 0, p)
		b, _ = Parse(out)
		if err != nil || b.Views[0].Filters != nil || b.Filters == nil {
			t.Errorf("%s: %v\n%s", js, err, out)
		}
	}
	// Invalid input.
	for _, js := range []string{
		`{"setFilters":"a =="}`,
		`{"setFilters":{"op":"xor","children":["a == 1"]}}`,
		`{"setFilters":{"op":"and","children":["a == 1","(("]}}`,
		`{"setFilters":{"op":"and","children":[1]}}`,
	} {
		p = ViewPatch{}
		if err := jsonUnmarshal(js, &p); err != nil {
			continue // refused while decoding
		}
		if _, err := ApplyViewPatch([]byte(multiViews), 0, p); err == nil {
			t.Errorf("%s must be refused", js)
		}
	}
	// Hostile: too deep, too many.
	deep := FilterSpec{Expr: "a == 1"}
	for i := 0; i < maxFilterDepth+2; i++ {
		deep = FilterSpec{Op: "not", Children: []*FilterSpec{&deep}}
	}
	if _, err := ApplyViewPatch([]byte(multiViews), 0, ViewPatch{SetFilters: &deep}); err == nil {
		t.Error("a tree nested too deep is refused")
	}
	wide := FilterSpec{Op: "and"}
	for i := 0; i < maxFilterNodes+1; i++ {
		wide.Children = append(wide.Children, &FilterSpec{Expr: "a == 1"})
	}
	if _, err := ApplyViewPatch([]byte(multiViews), 0, ViewPatch{SetFilters: &wide}); err == nil {
		t.Error("a tree with too many conditions is refused")
	}
}

func TestBasePatchViews(t *testing.T) {
	names := func(src []byte) []string {
		b, err := Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, v := range b.Views {
			out = append(out, v.Type+":"+v.Name)
		}
		return out
	}
	one := 1
	out, err := ApplyBasePatch([]byte(multiViews), "x.base", BasePatch{AddView: &NewView{Type: "kanban", Name: "Board"}})
	if err != nil || !reflect.DeepEqual(names(out), []string{"table:One", "cards:Two", "kanban:Board"}) {
		t.Fatalf("add: %v %v\n%s", names(out), err, out)
	}
	if b, _ := Parse(out); b.Views[2].Kanban == nil || len(b.Views[2].Kanban.Columns) != 3 || len(b.Notices) != 0 || !strings.Contains(string(out), "# top comment") {
		t.Errorf("a new kanban view is seeded:\n%s", out)
	}
	out, _ = ApplyBasePatch(out, "x.base", BasePatch{AddView: &NewView{Type: "kanban", Name: "Board"}})
	if n := names(out); n[3] != "kanban:Board 2" {
		t.Errorf("unique name: %v", n)
	}
	if out, err = ApplyBasePatch([]byte(multiViews), "x.base", BasePatch{AddView: &NewView{Type: "list"}}); err != nil || names(out)[2] != "list:List" {
		t.Errorf("default name: %v %v", names(out), err)
	}
	if _, err := ApplyBasePatch([]byte(multiViews), "x.base", BasePatch{AddView: &NewView{Type: "gantt"}}); err == nil {
		t.Error("unsupported type")
	}
	out, err = ApplyBasePatch([]byte(multiViews), "x.base", BasePatch{DuplicateView: &one})
	if err != nil || !reflect.DeepEqual(names(out), []string{"table:One", "cards:Two", "cards:Two copy"}) {
		t.Errorf("duplicate: %v %v", names(out), err)
	}
	zero := 0
	out, err = ApplyBasePatch([]byte(multiViews), "x.base", BasePatch{DuplicateView: &zero})
	b, _ := Parse(out)
	if err != nil || !reflect.DeepEqual(names(out), []string{"table:One", "table:One copy", "cards:Two"}) || !reflect.DeepEqual(b.Views[1].Order, []string{"file.name"}) {
		t.Errorf("duplicate inserts after the source and copies its keys: %v %v\n%s", names(out), err, out)
	}
	out, err = ApplyBasePatch([]byte(multiViews), "x.base", BasePatch{RemoveView: &zero})
	if err != nil || !reflect.DeepEqual(names(out), []string{"cards:Two"}) {
		t.Errorf("remove: %v %v", names(out), err)
	}
	if _, err := ApplyBasePatch(out, "x.base", BasePatch{RemoveView: &zero}); err == nil {
		t.Error("the last view is not removed")
	}
	nine := 9
	if _, err := ApplyBasePatch([]byte(multiViews), "x.base", BasePatch{RemoveView: &nine}); err == nil {
		t.Error("out of range")
	}
	if _, err := ApplyBasePatch([]byte(multiViews), "x.base", BasePatch{RemoveView: &zero, DuplicateView: &one}); err == nil {
		t.Error("one structural change per patch")
	}
}

func TestBasePatchSetBaseFilters(t *testing.T) {
	var p BasePatch
	if err := jsonUnmarshal(`{"setBaseFilters":{"op":"and","children":["a == 1",{"op":"or","children":["b == 2","c == 3"]}]}}`, &p); err != nil {
		t.Fatal(err)
	}
	out, err := ApplyBasePatch([]byte(multiViews), "x.base", p)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Parse(out)
	if b.Filters.Describe() != "and(a == 1; or(b == 2; c == 3))" || !strings.Contains(string(out), "# top comment") || len(b.Views) != 2 {
		t.Errorf("unmanaged:\n%s", out)
	}
	// Empty removes them.
	if err := jsonUnmarshal(`{"setBaseFilters":""}`, &p); err != nil {
		t.Fatal(err)
	}
	if out, err = ApplyBasePatch([]byte(multiViews), "x.base", p); err != nil || strings.Contains(string(out), "filters:") {
		t.Errorf("clear: %v\n%s", err, out)
	}

	// Managed: the system filters stay first; copies of them in the new filters are dropped.
	src := NewKanban("Work")
	if err := jsonUnmarshal(`{"setBaseFilters":{"op":"and","children":["file.ext == 'md'","a == 1","file.path.contains(\"Work\")"]}}`, &p); err != nil {
		t.Fatal(err)
	}
	out, err = ApplyBasePatch(src, "Work/Kanban.base", p)
	if err != nil {
		t.Fatal(err)
	}
	if got := systemPrefix(out); !reflect.DeepEqual(got, SystemFilters("Work/Kanban.base")) || !Managed(out) {
		t.Errorf("system prefix: %q\n%s", got, out)
	}
	b, _ = Parse(out)
	if d := b.Filters.Describe(); d != `and(file.ext == 'md'; file.path.contains("Work"); a == 1)` {
		t.Errorf("managed filters: %s", d)
	}
	// A single expression or an "or" is one user filter.
	if err := jsonUnmarshal(`{"setBaseFilters":{"op":"or","children":["a == 1","b == 2"]}}`, &p); err != nil {
		t.Fatal(err)
	}
	out, err = ApplyBasePatch(src, "Work/Kanban.base", p)
	b, _ = Parse(out)
	if err != nil || b.Filters.Describe() != `and(file.ext == 'md'; file.path.contains("Work"); or(a == 1; b == 2))` {
		t.Errorf("or: %v %v", err, b.Filters.Describe())
	}
	// Clearing the user's filters keeps the system ones.
	if err := jsonUnmarshal(`{"setBaseFilters":{"op":"and","children":[]}}`, &p); err != nil {
		t.Fatal(err)
	}
	out, err = ApplyBasePatch(out, "Work/Kanban.base", p)
	b, _ = Parse(out)
	if err != nil || b.Filters.Describe() != `and(file.ext == 'md'; file.path.contains("Work"))` {
		t.Errorf("clear managed: %v %v", err, b.Filters.Describe())
	}
	// A kanban moved from outside is aligned to its path first.
	if err := jsonUnmarshal(`{"setBaseFilters":"a == 1"}`, &p); err != nil {
		t.Fatal(err)
	}
	if out, err = ApplyBasePatch(src, "Moved/Kanban.base", p); err != nil || systemPrefix(out)[1] != `file.path.contains("Moved")` {
		t.Errorf("aligned: %v %q", err, systemPrefix(out))
	}
	// Views of a managed kanban can be added; invalid expressions are refused with a clear error.
	if out, err = ApplyBasePatch(src, "Work/Kanban.base", BasePatch{AddView: &NewView{Type: "table"}}); err != nil || !Managed(out) || !systemUnchanged(src, out) {
		t.Errorf("add view: %v", err)
	}
	if err := jsonUnmarshal(`{"setBaseFilters":"a =="}`, &p); err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyBasePatch(src, "Work/Kanban.base", p); err == nil || !strings.Contains(err.Error(), "invalid filter") {
		t.Errorf("invalid expression: %v", err)
	}
}
