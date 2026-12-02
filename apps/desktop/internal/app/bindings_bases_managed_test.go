package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBasesAPIManagedKanban(t *testing.T) {
	a, info, root := newTestApp(t)
	v, b := NewVaultAPI(a), NewBasesAPI(a)
	if _, err := v.WriteNote(info.ID, "Tasks/One.md", "---\nstatus: Todo\n---\nbody\n", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := v.WriteNote(info.ID, "Other/Two.md", "---\nstatus: Todo\n---\nbody\n", ""); err != nil {
		t.Fatal(err)
	}
	waitIndexed(t, a, info.ID, 2)
	src := b.NewKanbanContent("Tasks")
	w, err := v.WriteNote(info.ID, "Tasks/Board.base", src, "")
	if err != nil {
		t.Fatal(err)
	}

	// Load: managed, nothing to repair, protected lines cover the marker and the two filters.
	bi, err := b.Load(info.ID, "Tasks/Board.base")
	if err != nil || !bi.Managed || bi.Hash != w.Hash || bi.ParseError != "" {
		t.Fatalf("load: %+v %v", bi, err)
	}
	if len(bi.SystemFilters) != 2 || bi.SystemFilters[1] != `file.path.contains("Tasks")` {
		t.Errorf("system filters: %q", bi.SystemFilters)
	}
	if len(bi.ProtectedLines) != 3 || bi.ProtectedLines[0].From != 1 || bi.ProtectedLines[0].To != 2 ||
		bi.ProtectedLines[1].From != 5 || bi.ProtectedLines[2].From != 6 {
		t.Errorf("protected lines: %+v", bi.ProtectedLines)
	}
	if len(bi.Views[0].BaseFilters) != 2 {
		t.Errorf("base filters: %+v", bi.Views[0].BaseFilters)
	}

	// An unmanaged base is not managed.
	if _, err := v.WriteNote(info.ID, "Plain.base", b.NewBaseContent("Tasks"), ""); err != nil {
		t.Fatal(err)
	}
	if pi, err := b.Load(info.ID, "Plain.base"); err != nil || pi.Managed || len(pi.ProtectedLines) != 0 || len(pi.SystemFilters) != 0 {
		t.Errorf("plain: %+v %v", pi, err)
	}

	// Moved from outside the app: Run uses the new folder at once, Load repairs the file.
	if err := os.MkdirAll(filepath.Join(root, "Other"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root, "Tasks", "Board.base"), filepath.Join(root, "Other", "Board.base")); err != nil {
		t.Fatal(err)
	}
	r, err := b.Run(info.ID, "Other/Board.base", 0, "")
	if err != nil || len(r.Rows) != 1 || r.Rows[0].Path != "Other/Two.md" {
		t.Fatalf("run after move: %+v %v", r.Rows, err)
	}
	bi, err = b.Load(info.ID, "Other/Board.base")
	if err != nil || bi.Hash == w.Hash {
		t.Fatalf("load must repair: %+v %v", bi, err)
	}
	got, _ := v.ReadNote(info.ID, "Other/Board.base")
	if !strings.Contains(got.Content, `file.path.contains("Other")`) || strings.Contains(got.Content, "Tasks") || got.Hash != bi.Hash {
		t.Fatalf("repaired file:\n%s", got.Content)
	}

	// UpdateView refuses to touch the system filters.
	if _, err := b.UpdateView(info.ID, "Other/Board.base", 0, `{"removeBaseFilter":0}`, bi.Hash); err == nil || !strings.HasPrefix(err.Error(), "base-system-filter:") {
		t.Fatalf("patch: %v", err)
	}

	// WriteSource puts the system part back, and says so.
	tampered := strings.Replace(got.Content, "clarae:\n  kind: kanban\n", "", 1)
	tampered = strings.Replace(tampered, `    - file.path.contains("Other")\n`, "", 1) + "# note\n"
	if _, err := b.WriteSource(info.ID, "Other/Board.base", tampered, "stale"); err == nil || !strings.HasPrefix(err.Error(), "conflict:") {
		t.Fatalf("stale: %v", err)
	}
	res, err := b.WriteSource(info.ID, "Other/Board.base", tampered, bi.Hash)
	if err != nil || !res.Restored {
		t.Fatalf("write source: %+v %v", res, err)
	}
	got, _ = v.ReadNote(info.ID, "Other/Board.base")
	if !strings.Contains(got.Content, "kind: kanban") || !strings.Contains(got.Content, `file.path.contains("Other")`) || !strings.Contains(got.Content, "# note") || got.Hash != res.Hash {
		t.Fatalf("after write source:\n%s", got.Content)
	}
	// A clean text is written as it is.
	res, err = b.WriteSource(info.ID, "Other/Board.base", got.Content+"# more\n", res.Hash)
	if err != nil || res.Restored {
		t.Fatalf("clean write: %+v %v", res, err)
	}
	// An ordinary base is written verbatim.
	pl, _ := v.ReadNote(info.ID, "Plain.base")
	if res, err := b.WriteSource(info.ID, "Plain.base", "views: []\n", pl.Hash); err != nil || res.Restored {
		t.Fatalf("plain: %+v %v", res, err)
	}
	if _, err := b.WriteSource(info.ID, "Tasks/One.md", "x", ""); err == nil {
		t.Error("only .base files")
	}
}
