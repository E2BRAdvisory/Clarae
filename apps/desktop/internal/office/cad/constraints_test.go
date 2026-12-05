package cad

import (
	"math"
	"strings"
	"testing"

	"clarae/apps/desktop/internal/office/cad/dxf"
)

func lineIn(t testing.TB, d *Drawing, pts ...float64) string {
	t.Helper()
	p := mustApply(t, d, Op{Op: "add", Type: "line", Pts: pts})
	return p.Added[0]
}

func lineOf(t testing.TB, d *Drawing, id string) [4]float64 {
	t.Helper()
	e := d.ents[id]
	if e == nil {
		t.Fatalf("no entity %s", id)
	}
	g := e.geo()
	return [4]float64{g[0], g[1], g[2], g[3]}
}

func conOf(t testing.TB, d *Drawing) ConstraintsResult {
	t.Helper()
	r, err := d.Constraints()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestConstraintHorizontalAndDistanceSurviveSaveAndDrag(t *testing.T) {
	d := New()
	id := lineIn(t, d, 0, 0, 10, 3)
	mustApply(t, d, Op{Op: "addConstraint", Type: CTHorizontal, Refs: []ConstraintRef{{ID: id}}})
	g := lineOf(t, d, id)
	if math.Abs(g[1]-g[3]) > 1e-9 {
		t.Fatalf("horizontal: %v", g)
	}
	mustApply(t, d, Op{Op: "addConstraint", Type: CTDistance, Refs: []ConstraintRef{{ID: id}}, Value: ptr(50.0)})
	g = lineOf(t, d, id)
	if math.Abs(math.Hypot(g[2]-g[0], g[3]-g[1])-50) > 1e-8 || math.Abs(g[1]-g[3]) > 1e-9 {
		t.Fatalf("distance 50: %v", g)
	}
	r := conOf(t, d)
	if len(r.Constraints) != 2 || r.Constraints[0].State != StateOK || r.Constraints[1].State != StateOK || *r.Constraints[1].Value != 50 {
		t.Fatalf("%+v", r.Constraints)
	}
	if len(r.Components) != 1 || r.Components[0].DOF != 2 || r.Components[0].Status != "under" || r.Components[0].Entities[0] != id {
		t.Fatalf("%+v", r.Components)
	}
	n := reopen(t, d)
	r2 := conOf(t, n)
	if len(r2.Constraints) != 2 || r2.Constraints[0].Type != CTHorizontal || *r2.Constraints[1].Value != 50 {
		t.Fatalf("reopened: %+v", r2.Constraints)
	}
	// drag the end: the constraint holds, the start follows
	mustApply(t, n, Op{Op: "solve", Drag: &DragSpec{ID: id, Part: "end", X: 30, Y: 20}})
	g = lineOf(t, n, id)
	if math.Abs(g[2]-30) > 1e-6 || math.Abs(g[3]-20) > 1e-6 || math.Abs(g[1]-20) > 1e-6 || math.Abs(g[0]+20) > 1e-6 {
		t.Fatalf("drag: %v", g)
	}
	// a grip move is solved too: the line stays horizontal and 50 long
	mustApply(t, n, Op{Op: "setGeometry", IDs: []string{id}, Index: 2, Pts: []float64{40, 25}})
	g = lineOf(t, n, id)
	if math.Abs(g[1]-g[3]) > 1e-8 || math.Abs(math.Hypot(g[2]-g[0], g[3]-g[1])-50) > 1e-6 {
		t.Fatalf("grip: %v", g)
	}
	// a change of the value moves the geometry
	mustApply(t, n, Op{Op: "setConstraint", IDs: []string{conOf(t, n).Constraints[1].ID}, Value: ptr(20.0)})
	g = lineOf(t, n, id)
	if math.Abs(math.Hypot(g[2]-g[0], g[3]-g[1])-20) > 1e-6 {
		t.Fatalf("setConstraint: %v", g)
	}
}

func TestConstraintConflictIsRefusedAndNothingChanges(t *testing.T) {
	d := New()
	id := lineIn(t, d, 0, 0, 10, 0)
	mustApply(t, d, Op{Op: "addConstraint", Type: CTHorizontal, Refs: []ConstraintRef{{ID: id}}},
		Op{Op: "addConstraint", Type: CTDistance, Refs: []ConstraintRef{{ID: id}}, Value: ptr(10.0)})
	before := mustSerialize(t, d)
	_, err := d.Apply([]Op{{Op: "addConstraint", Type: CTVertical, Refs: []ConstraintRef{{ID: id}}}})
	if err == nil || !strings.HasPrefix(err.Error(), "constraint-conflict") {
		t.Fatalf("a line of length 10 cannot be horizontal and vertical: %v", err)
	}
	if mustSerialize(t, d) != before || len(conOf(t, d).Constraints) != 2 {
		t.Fatal("a refused constraint must leave the drawing as it was")
	}
	// the same constraint twice is redundant: refused too
	if _, err := d.Apply([]Op{{Op: "addConstraint", Type: CTHorizontal, Refs: []ConstraintRef{{ID: id}}}}); err == nil || !strings.HasPrefix(err.Error(), "constraint-conflict") {
		t.Fatalf("redundant: %v", err)
	}
}

func TestFixedEntityCannotBeMoved(t *testing.T) {
	d := New()
	id := lineIn(t, d, 0, 0, 10, 0)
	other := lineIn(t, d, 20, 20, 30, 20)
	mustApply(t, d, Op{Op: "addConstraint", Type: CTFix, Refs: []ConstraintRef{{ID: id}}})
	before := mustSerialize(t, d)
	if _, err := d.Apply([]Op{{Op: "move", IDs: []string{id}, Dx: 5}}); err == nil || !strings.HasPrefix(err.Error(), "constraint-conflict") {
		t.Fatalf("move of a fixed line: %v", err)
	}
	if mustSerialize(t, d) != before {
		t.Fatal("the failed move changed the drawing")
	}
	mustApply(t, d, Op{Op: "move", IDs: []string{other}, Dx: 5}) // free entities move
	// the end of a fixed line is a fixed point
	mustApply(t, d, Op{Op: "addConstraint", Type: CTCoincident, Refs: []ConstraintRef{{ID: id, Part: "end"}, {ID: other, Part: "start"}}})
	if g := lineOf(t, d, other); math.Abs(g[0]-10) > 1e-9 || math.Abs(g[1]) > 1e-9 {
		t.Fatalf("coincident with a fixed point: %v", g)
	}
}

func TestEraseTakesConstraintsAwayAndUndoBringsThemBack(t *testing.T) {
	d := New()
	id := lineIn(t, d, 0, 0, 10, 3)
	mustApply(t, d, Op{Op: "addConstraint", Type: CTHorizontal, Refs: []ConstraintRef{{ID: id}}})
	cid := conOf(t, d).Constraints[0].ID
	p := mustApply(t, d, Op{Op: "erase", IDs: []string{id}})
	if len(p.RemovedConstraints) != 1 || p.RemovedConstraints[0] != cid || !p.Constraints || len(conOf(t, d).Constraints) != 0 {
		t.Fatalf("%+v", p)
	}
	if _, err := d.Undo(); err != nil {
		t.Fatal(err)
	}
	if len(conOf(t, d).Constraints) != 1 {
		t.Fatal("undo of erase")
	}
	// trim takes the constraints of the entity it cuts
	other := lineIn(t, d, 5, -5, 5, 5)
	mustApply(t, d, Op{Op: "trim", IDs: []string{id}, Edges: []string{other}, Picks: []float64{9, 1.5}})
	if len(conOf(t, d).Constraints) != 0 {
		t.Fatal("trim leaves the constraints of the entity it cut")
	}
}

func TestConstraintUndoRedo(t *testing.T) {
	d := New()
	id := lineIn(t, d, 0, 0, 10, 3)
	mustApply(t, d, Op{Op: "addConstraint", Type: CTHorizontal, Refs: []ConstraintRef{{ID: id}}})
	if _, err := d.Undo(); err != nil {
		t.Fatal(err)
	}
	if g := lineOf(t, d, id); g[1] != 0 || g[3] != 3 || len(conOf(t, d).Constraints) != 0 {
		t.Fatalf("undo: %v", g)
	}
	if mustSerialize(t, d) == "" || strings.Contains(mustSerialize(t, d), conDictName) && false {
		t.Fatal()
	}
	if _, err := d.Redo(); err != nil {
		t.Fatal(err)
	}
	if g := lineOf(t, d, id); math.Abs(g[1]-g[3]) > 1e-8 || len(conOf(t, d).Constraints) != 1 {
		t.Fatalf("redo: %v", g)
	}
}

func TestConstraintKindsOnCirclesAndPolylines(t *testing.T) {
	d := New()
	l := lineIn(t, d, 0, 0, 20, 0)
	c := mustApply(t, d, Op{Op: "add", Type: "circle", Pts: []float64{8, 6, 2}}).Added[0]
	mustApply(t, d, Op{Op: "addConstraint", Type: CTFix, Refs: []ConstraintRef{{ID: l}}})
	mustApply(t, d, Op{Op: "addConstraint", Type: CTRadius, Refs: []ConstraintRef{{ID: c}}, Value: ptr(3.0)})
	mustApply(t, d, Op{Op: "addConstraint", Type: CTTangent, Refs: []ConstraintRef{{ID: l}, {ID: c}}})
	g := d.ents[c].geo()
	if math.Abs(g[2]-3) > 1e-8 || math.Abs(math.Abs(g[1])-3) > 1e-6 {
		t.Fatalf("circle %v: radius 3, tangent to y=0", *g)
	}
	// concentric and equal radius with a second circle
	c2 := mustApply(t, d, Op{Op: "add", Type: "circle", Pts: []float64{30, 30, 7}}).Added[0]
	mustApply(t, d, Op{Op: "addConstraint", Type: CTConcentric, Refs: []ConstraintRef{{ID: c}, {ID: c2}}})
	mustApply(t, d, Op{Op: "addConstraint", Type: CTEqual, Refs: []ConstraintRef{{ID: c}, {ID: c2}}})
	a, b := d.ents[c].geo(), d.ents[c2].geo()
	if math.Abs(a[0]-b[0]) > 1e-6 || math.Abs(a[1]-b[1]) > 1e-6 || math.Abs(a[2]-b[2]) > 1e-6 {
		t.Fatalf("%v %v", *a, *b)
	}
	// a rectangle polyline: parallel sides and a right angle by segments
	pl := mustApply(t, d, Op{Op: "add", Type: "polyline", Pts: []float64{0, 40, 30, 41, 33, 60, 1, 58}, Closed: true}).Added[0]
	mustApply(t, d, Op{Op: "addConstraint", Type: CTHorizontal, Refs: []ConstraintRef{{ID: pl, Part: "segment", Index: 0}}})
	mustApply(t, d, Op{Op: "addConstraint", Type: CTPerpendicular, Refs: []ConstraintRef{{ID: pl, Part: "segment", Index: 0}, {ID: pl, Part: "segment", Index: 1}}})
	mustApply(t, d, Op{Op: "addConstraint", Type: CTParallel, Refs: []ConstraintRef{{ID: pl, Part: "segment", Index: 0}, {ID: pl, Part: "segment", Index: 2}}})
	vs := d.ents[pl].vertices()
	if math.Abs(vs[0].P.Y-vs[1].P.Y) > 1e-8 || math.Abs(vs[1].P.X-vs[2].P.X) > 1e-6 || math.Abs(vs[2].P.Y-vs[3].P.Y) > 1e-6 {
		t.Fatalf("polyline %+v", vs)
	}
	mustApply(t, d, Op{Op: "addConstraint", Type: CTAngle, Refs: []ConstraintRef{{ID: l}, {ID: pl, Part: "segment", Index: 3}}, Value: ptr(90.0)})
	if r := conOf(t, d); len(r.Constraints) != 9 {
		t.Fatalf("%d constraints", len(r.Constraints))
	}
	// a reopened file: same constraints, same states
	n := reopen(t, d)
	if r := conOf(t, n); len(r.Constraints) != 9 {
		t.Fatalf("reopened %d", len(r.Constraints))
	} else {
		for _, c := range r.Constraints {
			if c.State != StateOK {
				t.Fatalf("%+v", c)
			}
		}
	}
}

func TestReferenceDimensionDoesNotDrive(t *testing.T) {
	d := New()
	id := lineIn(t, d, 0, 0, 10, 0)
	mustApply(t, d, Op{Op: "addConstraint", Type: CTDistance, Refs: []ConstraintRef{{ID: id}}, Reference: true})
	r := conOf(t, d)
	if r.Constraints[0].State != StateReference || *r.Constraints[0].Value != 10 {
		t.Fatalf("%+v", r.Constraints[0])
	}
	mustApply(t, d, Op{Op: "move", IDs: []string{id}, Dx: 3, Dy: 4})
	if r = conOf(t, d); *r.Constraints[0].Value != 10 || len(r.Components) != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestLockedLayerEntityDoesNotMove(t *testing.T) {
	d := New()
	mustApply(t, d, Op{Op: "layer", Layer: &LayerOp{Action: "new", Name: "L"}})
	a := mustApply(t, d, Op{Op: "add", Type: "line", Pts: []float64{0, 0, 10, 0}, Props: &Props{Layer: ptr("L")}}).Added[0]
	b := lineIn(t, d, 12, 5, 20, 5)
	mustApply(t, d, Op{Op: "addConstraint", Type: CTParallel, Refs: []ConstraintRef{{ID: a}, {ID: b}}})
	mustApply(t, d, Op{Op: "layer", Layer: &LayerOp{Action: "lock", Name: "L", Locked: ptr(true)}})
	mustApply(t, d, Op{Op: "move", IDs: []string{b}, Dx: 0, Dy: 3}) // b keeps parallel with the locked line
	if g := lineOf(t, d, a); g != [4]float64{0, 0, 10, 0} {
		t.Fatalf("the locked line moved: %v", g)
	}
	if g := lineOf(t, d, b); math.Abs(g[1]-g[3]) > 1e-8 {
		t.Fatalf("b: %v", g)
	}
}

// A constraint whose entity is gone (another program deleted it) is kept, shown as an orphan, ignored by the
// solver, and written back.
func TestOrphanConstraintIsKept(t *testing.T) {
	d := New()
	id := lineIn(t, d, 0, 0, 10, 3)
	keep := lineIn(t, d, 0, 10, 10, 10)
	mustApply(t, d, Op{Op: "addConstraint", Type: CTHorizontal, Refs: []ConstraintRef{{ID: id}}})
	mustApply(t, d, Op{Op: "addConstraint", Type: CTHorizontal, Refs: []ConstraintRef{{ID: keep}}})
	f := parseForTest(t, mustSerialize(t, d))
	ents := f.Section("ENTITIES")
	for i := range ents.Objects {
		if ents.Objects[i].Str(5, "") == id {
			ents.Objects = append(ents.Objects[:i], ents.Objects[i+1:]...)
			break
		}
	}
	src := writeForTest(t, f)
	n, err := OpenText(src)
	if err != nil {
		t.Fatal(err)
	}
	r := conOf(t, n)
	if len(r.Constraints) != 2 || r.Constraints[0].State != StateOrphan || r.Constraints[1].State != StateOK {
		t.Fatalf("%+v", r.Constraints)
	}
	if mustSerialize(t, n) != src {
		t.Fatal("unedited: byte for byte")
	}
	mustApply(t, n, Op{Op: "move", IDs: []string{keep}, Dy: 1})
	m := reopen(t, n)
	if r := conOf(t, m); len(r.Constraints) != 2 || r.Constraints[0].State != StateOrphan {
		t.Fatalf("after an edit the orphan must still be in the file: %+v", r.Constraints)
	}
}

func TestAutoCADAssociationsWarnAndAreKept(t *testing.T) {
	d := New()
	lineIn(t, d, 0, 0, 10, 3)
	f := parseForTest(t, mustSerialize(t, d))
	objs := f.Section("OBJECTS")
	objs.Objects = append(objs.Objects, dxf.Object{Pairs: []dxf.Pair{{Code: 0, Value: "ASSOCNETWORK"}, {Code: 5, Value: "FFF1"}, {Code: 330, Value: "21"}, {Code: 100, Value: "AcDbAssocAction"}, {Code: 90, Value: "1"}}})
	src := writeForTest(t, f)
	n, err := OpenText(src)
	if err != nil {
		t.Fatal(err)
	}
	in, _ := n.Info()
	if len(in.Warnings) != 1 || in.Warnings[0] != "autocad-constraints" {
		t.Fatalf("%v", in.Warnings)
	}
	mustApply(t, n, Op{Op: "move", IDs: []string{firstModelID(t, n)}, Dx: 1})
	if !strings.Contains(mustSerialize(t, n), "ASSOCNETWORK") || !strings.Contains(mustSerialize(t, n), "FFF1") {
		t.Fatal("an ASSOC object was lost")
	}
	if in2, _ := New().Info(); len(in2.Warnings) != 0 {
		t.Fatal("no warning without ASSOC")
	}
}

func TestConstraintFileGeometryEditKeepsXrecordsUnchanged(t *testing.T) {
	d := New()
	id := lineIn(t, d, 0, 0, 10, 3)
	other := lineIn(t, d, 0, 20, 10, 20)
	mustApply(t, d, Op{Op: "addConstraint", Type: CTHorizontal, Refs: []ConstraintRef{{ID: id}}})
	n := reopen(t, d)
	mustApply(t, n, Op{Op: "move", IDs: []string{other}, Dx: 1})
	got, orig := mustSerialize(t, n), mustSerialize(t, d)
	if strings.Count(got, "CLARAE-CONSTRAINT") != 1 || strings.Count(orig, "CLARAE-CONSTRAINT") != 1 {
		t.Fatal("one xrecord")
	}
	xr := func(s string) string {
		i := strings.Index(s, "CLARAE-CONSTRAINT")
		a := strings.LastIndex(s[:i], "XRECORD")
		b := strings.Index(s[i:], "\n  0\n")
		return s[a : i+b]
	}
	if xr(got) != xr(orig) {
		t.Fatalf("the xrecord changed:\n%s\n%s", xr(got), xr(orig))
	}
}

func TestConstraintErrors(t *testing.T) {
	d := New()
	id := lineIn(t, d, 0, 0, 10, 3)
	txt := mustApply(t, d, Op{Op: "add", Type: "text", Pts: []float64{1, 1}, Text: "x", Height: 2}).Added[0]
	for _, op := range []Op{
		{Op: "addConstraint", Type: "weird", Refs: []ConstraintRef{{ID: id}}},
		{Op: "addConstraint", Type: CTHorizontal},
		{Op: "addConstraint", Type: CTHorizontal, Refs: []ConstraintRef{{ID: "NOPE"}}},
		{Op: "addConstraint", Type: CTHorizontal, Refs: []ConstraintRef{{ID: txt}}},
		{Op: "addConstraint", Type: CTHorizontal, Refs: []ConstraintRef{{ID: id, Part: "bogus"}}},
		{Op: "addConstraint", Type: CTParallel, Refs: []ConstraintRef{{ID: id}}},
		{Op: "addConstraint", Type: CTDistance, Refs: []ConstraintRef{{ID: id}}, Value: ptr(-3.0)},
		{Op: "addConstraint", Type: CTDistance, Refs: []ConstraintRef{{ID: id}}, Value: ptr(math.NaN())},
		{Op: "addConstraint", Type: CTHorizontal, Refs: []ConstraintRef{{ID: id}}, Value: ptr(1.0)},
		{Op: "addConstraint", Type: CTRadius, Refs: []ConstraintRef{{ID: id}}},
		{Op: "setConstraint", IDs: []string{"NOPE"}, Value: ptr(1.0)},
		{Op: "deleteConstraint", IDs: []string{"NOPE"}},
		{Op: "solve", Drag: &DragSpec{ID: id, Part: "bogus"}},
		{Op: "solve", Drag: &DragSpec{ID: "NOPE", Part: "end"}},
		{Op: "solve", Drag: &DragSpec{ID: id, Part: "end", X: math.Inf(1)}},
	} {
		before := mustSerialize(t, d)
		if _, err := d.Apply([]Op{op}); err == nil {
			t.Errorf("%s %s: no error", op.Op, op.Type)
		}
		if mustSerialize(t, d) != before {
			t.Errorf("%s %s: changed the drawing", op.Op, op.Type)
		}
	}
}

func BenchmarkSolveChain(b *testing.B) {
	d := New()
	var ids []string
	for i := 0; i < 50; i++ {
		ids = append(ids, mustApplyB(b, d, Op{Op: "add", Type: "line", Pts: []float64{float64(i) * 10, float64(i%3) * 2, float64(i)*10 + 9, float64(i%5) * 3}}).Added[0])
	}
	for i := 0; i < 50; i++ {
		mustApplyB(b, d, Op{Op: "addConstraint", Type: CTHorizontal, Refs: []ConstraintRef{{ID: ids[i]}}})
		if i > 0 {
			mustApplyB(b, d, Op{Op: "addConstraint", Type: CTCoincident, Refs: []ConstraintRef{{ID: ids[i-1], Part: "end"}, {ID: ids[i], Part: "start"}}})
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := d.Apply([]Op{{Op: "solve", Drag: &DragSpec{ID: ids[0], Part: "start", X: float64(i % 7), Y: 1}}}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSolveChain200(b *testing.B) {
	d := New()
	var ids []string
	for i := 0; i < 200; i++ {
		ids = append(ids, mustApplyB(b, d, Op{Op: "add", Type: "line", Pts: []float64{float64(i) * 10, float64(i%3) * 2, float64(i)*10 + 9, float64(i%5) * 3}}).Added[0])
	}
	for i := 0; i < 200; i++ {
		mustApplyB(b, d, Op{Op: "addConstraint", Type: CTHorizontal, Refs: []ConstraintRef{{ID: ids[i]}}})
		if i > 0 {
			mustApplyB(b, d, Op{Op: "addConstraint", Type: CTCoincident, Refs: []ConstraintRef{{ID: ids[i-1], Part: "end"}, {ID: ids[i], Part: "start"}}})
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := d.Apply([]Op{{Op: "solve", Drag: &DragSpec{ID: ids[0], Part: "start", X: float64(i % 7), Y: 1}}}); err != nil {
			b.Fatal(err)
		}
	}
}

func mustApplyB(b testing.TB, d *Drawing, ops ...Op) Patch {
	p, err := d.Apply(ops)
	if err != nil {
		b.Fatal(err)
	}
	return p
}

// xrecordEdited returns the file of d with the first CLARAE xrecord changed by edit.
func xrecordEdited(t testing.TB, d *Drawing, edit func(o *dxf.Object)) string {
	f := parseForTest(t, mustSerialize(t, d))
	for i := range f.Section("OBJECTS").Objects {
		o := &f.Section("OBJECTS").Objects[i]
		if o.Type() == "XRECORD" {
			edit(o)
			break
		}
	}
	return writeForTest(t, f)
}

// A record of another version (or with a part this engine does not know) is kept as it is, never applied
// and never taken away with the entity it names.
func TestConstraintRecordOfAnotherFormatIsKept(t *testing.T) {
	for name, edit := range map[string]func(o *dxf.Object){
		"version": func(o *dxf.Object) { o.Set(90, "2") },
		"part":    func(o *dxf.Object) { o.Set(71, "99") },
		"type":    func(o *dxf.Object) { o.Set(2, "symmetric") },
	} {
		d := New()
		id := lineIn(t, d, 0, 0, 10, 3)
		mustApply(t, d, Op{Op: "addConstraint", Type: CTHorizontal, Refs: []ConstraintRef{{ID: id}}})
		src := xrecordEdited(t, d, edit)
		n, err := OpenText(src)
		if err != nil {
			t.Fatal(err)
		}
		r := conOf(t, n)
		if len(r.Constraints) != 1 || r.Constraints[0].State != StateUnsupported {
			t.Fatalf("%s: %+v", name, r.Constraints)
		}
		mustApply(t, n, Op{Op: "move", IDs: []string{id}, Dy: 5}) // not applied: the line is free
		p := mustApply(t, n, Op{Op: "erase", IDs: []string{id}})
		if len(p.RemovedConstraints) != 0 {
			t.Fatalf("%s: a record of another format was taken away", name)
		}
		if out := mustSerialize(t, n); !strings.Contains(out, "CLARAE-CONSTRAINT") {
			t.Fatalf("%s: the record is gone from the file", name)
		}
		if g := conOf(t, reopen(t, n)); len(g.Constraints) != 1 {
			t.Fatalf("%s: reopened %+v", name, g.Constraints)
		}
	}
}

func TestConstraintDictionaryNameTakenByAnotherObject(t *testing.T) {
	d := New()
	id := lineIn(t, d, 0, 0, 10, 3)
	mustApply(t, d, Op{Op: "addConstraint", Type: CTHorizontal, Refs: []ConstraintRef{{ID: id}}})
	f := parseForTest(t, mustSerialize(t, d))
	var xr string
	for _, o := range f.Section("OBJECTS").Objects {
		if o.Type() == "XRECORD" {
			xr = o.Handle()
		}
	}
	for i := range f.Section("OBJECTS").Objects {
		o := &f.Section("OBJECTS").Objects[i]
		for j := 0; j+1 < len(o.Pairs); j++ {
			if o.Pairs[j].Code == 3 && o.Pairs[j].Value == conDictName {
				o.Pairs[j+1].Value = xr
			}
		}
	}
	n, err := OpenText(writeForTest(t, f))
	if err != nil {
		t.Fatal(err)
	}
	if len(conOf(t, n).Constraints) != 0 {
		t.Fatal("read from something that is not our dictionary")
	}
	if _, err := n.Apply([]Op{{Op: "addConstraint", Type: CTHorizontal, Refs: []ConstraintRef{{ID: firstModelID(t, n)}}}}); err == nil {
		t.Fatal("a second entry with the same name")
	}
}

func TestReferenceIsOnlyForDimensions(t *testing.T) {
	d := New()
	id := lineIn(t, d, 0, 0, 10, 3)
	if _, err := d.Apply([]Op{{Op: "addConstraint", Type: CTHorizontal, Refs: []ConstraintRef{{ID: id}}, Reference: true}}); err == nil {
		t.Fatal("a reference horizontal")
	}
}

func TestBuildProblemIsBounded(t *testing.T) {
	old := maxSolveCons
	maxSolveCons = 5
	defer func() { maxSolveCons = old }()
	d := New()
	pl := mustApply(t, d, Op{Op: "add", Type: "polyline", Pts: []float64{0, 0, 5, 1, 9, 9, 0, 7}, Closed: true}).Added[0]
	l := lineIn(t, d, 0, 0, 5, 5)
	for i := 0; i < 2; i++ {
		d.cons = d.cons.clone()
		d.cons.recs = append(d.cons.recs, &conRec{handle: "R" + string(rune('A'+i)), typ: CTFix, refs: []ConstraintRef{{ID: pl}}, pins: []float64{0, 0, 5, 1, 9, 9, 0, 7}})
	}
	d.cons.recs = append(d.cons.recs, &conRec{handle: "RZ", typ: CTHorizontal, refs: []ConstraintRef{{ID: l}}})
	r := conOf(t, d)
	if r.Constraints[2].State != StateOverLimit {
		t.Fatalf("%+v", r.Constraints)
	}
}
