package bases

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

const managedDoc = `clarae:
  kind: kanban
filters:
  and:
    - file.ext == 'md'
    - file.path.contains("Work")
    - 'status != "x"'
views:
  - type: kanban
    name: Kanban
`

func TestManagedAndSystemFilters(t *testing.T) {
	if !Managed([]byte(managedDoc)) || Managed([]byte("views: []\n")) || Managed([]byte("clarae: {kind: other}\n")) || Managed([]byte(":\t:")) {
		t.Error("Managed")
	}
	if got := SystemFilters("Work/Board.base"); !reflect.DeepEqual(got, []string{"file.ext == 'md'", `file.path.contains("Work")`}) {
		t.Errorf("%q", got)
	}
	if got := SystemFilters("Board.base"); got[1] != `file.path.contains("")` {
		t.Errorf("root: %q", got)
	}
	if got := SystemFilters(`A/"q"\b/B.base`); got[1] != `file.path.contains("A/\"q\"\\b")` {
		t.Errorf("escaping: %q", got)
	}
	b, err := Parse([]byte(managedDoc))
	if err != nil || !b.Managed || len(b.Notices) != 0 {
		t.Errorf("parse: %+v %v", b, err)
	}
}

func TestEnforceSystem(t *testing.T) {
	sys := func(src string) []string { return systemPrefix([]byte(src)) }
	want := []string{"file.ext == 'md'", `file.path.contains("Work")`}
	cases := []struct {
		name, src string
		changed   bool
		check     func(t *testing.T, out string)
	}{
		{"aligned", managedDoc, false, nil},
		{"filters removed", "clarae:\n  kind: kanban\nviews:\n  - type: kanban\n", true, nil},
		{"one filter removed", strings.Replace(managedDoc, "    - file.ext == 'md'\n", "", 1), true, nil},
		{"folder edited", strings.Replace(managedDoc, `"Work"`, `"Other"`, 1), true, nil},
		{"reordered", strings.Replace(strings.Replace(managedDoc, "    - file.ext == 'md'\n    - file.path.contains(\"Work\")\n", "    - 'status != \"x\"'\n    - file.path.contains(\"Work\")\n    - file.ext == 'md'\n", 1), "    - 'status != \"x\"'\nviews", "views", 1), true, nil},
		{"duplicates", strings.Replace(managedDoc, "    - 'status", "    - file.ext == 'md'\n    - 'status", 1), true, func(t *testing.T, out string) {
			if strings.Count(out, "file.ext == 'md'") != 1 {
				t.Errorf("duplicate kept:\n%s", out)
			}
		}},
		{"filters not an and", "clarae:\n  kind: kanban\nfilters:\n  or:\n    - a == 1\n    - b == 2\nviews: []\n", true, func(t *testing.T, out string) {
			if !strings.Contains(out, "or:") || !strings.Contains(out, "b == 2") {
				t.Errorf("user filter lost:\n%s", out)
			}
		}},
		{"filters is a string", "clarae:\n  kind: kanban\nfilters: status == 1\nviews: []\n", true, func(t *testing.T, out string) {
			if !strings.Contains(out, "status == 1") {
				t.Errorf("user filter lost:\n%s", out)
			}
		}},
		{"marker removed", strings.Replace(managedDoc, "clarae:\n  kind: kanban\n", "", 1), true, nil},
		{"marker kind changed", strings.Replace(managedDoc, "kind: kanban", "kind: x\n  keep: 1", 1), true, func(t *testing.T, out string) {
			if !strings.Contains(out, "keep: 1") {
				t.Errorf("marker keys lost:\n%s", out)
			}
		}},
		{"user path filter in 2nd/3rd place survives", "clarae:\n  kind: kanban\nfilters:\n  and:\n    - file.path.contains(\"Work/Sprint\")\n    - file.ext == 'md'\n    - file.path.contains(\"Work\")\nviews: []\n", true, func(t *testing.T, out string) {
			if !strings.Contains(out, `file.path.contains("Work/Sprint")`) || strings.Count(out, "file.ext") != 1 {
				t.Errorf("user filter lost or pair kept:\n%s", out)
			}
		}},
		{"stale pair of another folder is replaced, user path kept", "clarae:\n  kind: kanban\nfilters:\n  and:\n    - file.ext == 'md'\n    - file.path.contains(\"Old\")\n    - file.path.contains(\"Work/Sprint\")\nviews: []\n", true, func(t *testing.T, out string) {
			if strings.Contains(out, "Old") || !strings.Contains(out, "Work/Sprint") {
				t.Errorf("%s", out)
			}
		}},
		{"user path filter right after the system pair", "clarae:\n  kind: kanban\nfilters:\n  and:\n    - file.ext == 'md'\n    - file.path.contains(\"Work\")\n    - file.path.contains(\"Work/Sprint\")\nviews: []\n", false, nil},
		{"comments kept", "# mine\n" + managedDoc + "extra: keep # c\n", false, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, changed := EnforceSystem([]byte(c.src), "Work/Board.base")
			if changed != c.changed {
				t.Fatalf("changed = %v\n%s", changed, out)
			}
			if !changed {
				if string(out) != c.src {
					t.Error("unchanged input must be returned as it is")
				}
				return
			}
			if !Managed(out) || !reflect.DeepEqual(sys(string(out)), want) {
				t.Fatalf("not enforced: %v\n%s", sys(string(out)), out)
			}
			if again, ch := EnforceSystem(out, "Work/Board.base"); ch {
				t.Errorf("not idempotent:\n%s\n--\n%s", out, again)
			}
			if _, err := Parse(out); err != nil {
				t.Fatal(err)
			}
			if c.check != nil {
				c.check(t, string(out))
			}
		})
	}
	if out, ch := EnforceSystem([]byte("a: [\n"), "x.base"); ch || string(out) != "a: [\n" {
		t.Error("invalid YAML is left alone")
	}
	if out, ch := EnforceSystem([]byte("- a\n"), "x.base"); ch || string(out) != "- a\n" {
		t.Error("a list is left alone")
	}
}

func TestRewriteSystemPath(t *testing.T) {
	out, ch := RewriteSystemPath([]byte(managedDoc), "New/Place/Board.base")
	if !ch || !strings.Contains(string(out), `file.path.contains("New/Place")`) || !strings.Contains(string(out), "status") {
		t.Fatalf("%v\n%s", ch, out)
	}
	plain := []byte("filters:\n  and:\n    - file.path.contains(\"Work\")\nviews: []\n")
	if out, ch := RewriteSystemPath(plain, "Z/B.base"); ch || string(out) != string(plain) {
		t.Error("an unmanaged base is never rewritten")
	}
}

func TestRunManagedIgnoresSavedFilters(t *testing.T) {
	b, err := Parse([]byte(managedDoc)) // the file says "Work"
	if err != nil {
		t.Fatal(err)
	}
	notes := []*Note{
		mkNote("Work/a.md", map[string]any{"status": "Todo"}),
		mkNote("Moved/b.md", map[string]any{"status": "Todo"}),
		mkNote("Moved/c.md", map[string]any{"status": "x"}),
		mkNote("Moved/img.png", nil),
	}
	paths := func(opts RunOptions) string {
		res, err := b.Run(notes, 0, opts)
		if err != nil {
			t.Fatal(err)
		}
		var ps []string
		for _, r := range res.Rows {
			ps = append(ps, r.Path)
		}
		return strings.Join(ps, ",")
	}
	if got := paths(RunOptions{Now: testNow, BasePath: "Work/Board.base"}); got != "Work/a.md" {
		t.Errorf("in place: %q", got)
	}
	// Moved from outside: the stale copy of the folder is ignored, the user filter still applies.
	if got := paths(RunOptions{Now: testNow, BasePath: "Moved/Board.base"}); got != "Moved/b.md" {
		t.Errorf("moved: %q", got)
	}
	// Tampered copies (the system leaves deleted) filter correctly too.
	b2, _ := Parse([]byte("clarae:\n  kind: kanban\nviews:\n  - type: kanban\n"))
	b = b2
	if got := paths(RunOptions{Now: testNow, BasePath: "Moved/Board.base"}); !strings.Contains(got, "Moved/b.md") || strings.Contains(got, "Work") || strings.Contains(got, "png") {
		t.Errorf("no copies: %q", got)
	}
	// An unmanaged base keeps its own filters.
	b3, _ := Parse([]byte("filters:\n  and:\n    - file.path.contains(\"Work\")\nviews:\n  - type: table\n"))
	b = b3
	if got := paths(RunOptions{Now: testNow, BasePath: "Moved/Board.base"}); got != "Work/a.md" {
		t.Errorf("unmanaged: %q", got)
	}
}

func TestSystemPairUserFilters(t *testing.T) {
	doc := "clarae:\n  kind: kanban\nfilters:\n  and:\n    - file.path.contains(\"Work/Sprint\")\n    - file.ext == 'md'\n    - file.path.contains(\"Work\")\nviews:\n  - type: kanban\n"
	b, err := Parse([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	f := b.GlobalFilters("Work/Board.base")
	if len(f.Children) != 3 || f.Children[2].Src != `file.path.contains("Work/Sprint")` {
		t.Fatalf("effective filters: %+v", f.Children)
	}
	notes := []*Note{mkNote("Work/Sprint/a.md", nil), mkNote("Work/b.md", nil)}
	res, err := b.Run(notes, 0, RunOptions{Now: testNow, BasePath: "Work/Board.base"})
	if err != nil || len(res.Rows) != 1 || res.Rows[0].Path != "Work/Sprint/a.md" {
		t.Errorf("run: %v %+v", err, res)
	}
	// Protected lines are the system pair only (lines 6 and 7), not the user filter above it.
	var want = []LineRange{{From: 1, To: 2}, {From: 6, To: 6}, {From: 7, To: 7}}
	if got := ProtectedLines([]byte(doc)); !reflect.DeepEqual(got, want) {
		t.Errorf("protected: %v want %v", got, want)
	}
	if got := ProtectedLines([]byte(managedDoc)); len(got) != 3 || got[1].From != 5 || got[2].From != 6 {
		t.Errorf("protected head: %v", got)
	}
	// The user filter above the pair does not read as an edit of the system filters.
	if !systemUnchanged([]byte(managedDoc), []byte(doc)) {
		t.Error("systemUnchanged")
	}
}

func TestPatchRefusesSystemFilters(t *testing.T) {
	zero, one, two := 0, 1, 2
	for _, idx := range []*int{&zero, &one} {
		if _, err := ApplyViewPatch([]byte(managedDoc), 0, ViewPatch{RemoveBaseFilter: idx}); !errors.Is(err, ErrSystemFilter) {
			t.Errorf("remove %d: %v", *idx, err)
		}
	}
	out, err := ApplyViewPatch([]byte(managedDoc), 0, ViewPatch{RemoveBaseFilter: &two, AddFilter: "a == 1"})
	if err != nil || !Managed(out) || len(systemPrefix(out)) != 2 || strings.Contains(string(out), "status !=") {
		t.Fatalf("user filter: %v\n%s", err, out)
	}
	// An unmanaged base may drop its first filters.
	plain := "filters:\n  and:\n    - a == 1\n    - b == 2\nviews:\n  - type: table\n    name: T\n"
	if _, err := ApplyViewPatch([]byte(plain), 0, ViewPatch{RemoveBaseFilter: &zero}); err != nil {
		t.Error(err)
	}
	// Ordinary patches keep working.
	if _, err := ApplyViewPatch([]byte(managedDoc), 0, ViewPatch{RenameViewTo: "B"}); err != nil {
		t.Error(err)
	}
}
