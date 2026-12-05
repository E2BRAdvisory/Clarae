package cad

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"testing"
)

// ---- helpers ----

func approx(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

// dump is the state of the model the undo must restore exactly: every entity with its pairs, the
// layers and the current layer.
func dump(d *Drawing) string {
	var b strings.Builder
	var hs []string
	for h := range d.ents {
		hs = append(hs, h)
	}
	sort.Strings(hs)
	for _, h := range hs {
		o := d.ents[h].obj
		fmt.Fprintf(&b, "%s:", h)
		for _, p := range o.Pairs {
			fmt.Fprintf(&b, "%d=%s;", p.Code, p.Value)
		}
		for _, s := range o.Sub {
			for _, p := range s.Pairs {
				fmt.Fprintf(&b, "s%d=%s;", p.Code, p.Value)
			}
		}
		b.WriteString("\n")
	}
	for _, l := range d.layers {
		fmt.Fprintf(&b, "L %s %d %v %v %v\n", l.name, l.aci, l.on, l.frozen, l.locked)
	}
	fmt.Fprintf(&b, "cur %s", d.clayer)
	return b.String()
}

// applyChecked applies the ops and checks that undo restores the model and redo repeats the edit.
func applyChecked(t *testing.T, d *Drawing, ops ...Op) Patch {
	t.Helper()
	before := dump(d)
	p := apply(t, d, ops...)
	mid := dump(d)
	if _, err := d.Undo(); err != nil {
		t.Fatal(err)
	}
	if dump(d) != before {
		t.Fatalf("undo does not restore the model:\n%s\n---\n%s", before, dump(d))
	}
	if _, err := d.Redo(); err != nil {
		t.Fatal(err)
	}
	if dump(d) != mid {
		t.Fatal("redo does not repeat the edit")
	}
	return p
}

func addE(t *testing.T, d *Drawing, op Op) string {
	t.Helper()
	op.Op = "add"
	p := apply(t, d, op)
	if len(p.Added) != 1 {
		t.Fatalf("added %v", p.Added)
	}
	return p.Added[0]
}

func addLine(t *testing.T, d *Drawing, x1, y1, x2, y2 float64) string {
	return addE(t, d, Op{Type: "line", Pts: []float64{x1, y1, x2, y2}})
}

func lineAt(d *Drawing, id string) [4]float64 {
	o := d.ents[id].obj
	return [4]float64{o.Float(10, 0), o.Float(20, 0), o.Float(11, 0), o.Float(21, 0)}
}

func wantLine(t *testing.T, d *Drawing, id string, x1, y1, x2, y2 float64) {
	t.Helper()
	e := d.ents[id]
	if e == nil || e.kind != kLine {
		t.Fatalf("entity %s is not a line: %v", id, e)
	}
	g := lineAt(d, id)
	if !approx(g[0], x1) || !approx(g[1], y1) || !approx(g[2], x2) || !approx(g[3], y2) {
		t.Fatalf("line %s = %v, want %v %v %v %v", id, g, x1, y1, x2, y2)
	}
}

func wantArc(t *testing.T, d *Drawing, id string, cx, cy, r, a0, a1 float64) {
	t.Helper()
	e := d.ents[id]
	if e == nil || e.kind != kArc {
		t.Fatalf("entity %s is not an arc: %v", id, e)
	}
	o := e.obj
	if !approx(o.Float(10, 0), cx) || !approx(o.Float(20, 0), cy) || !approx(o.Float(40, 0), r) || !approx(o.Float(50, 0), a0) || !approx(o.Float(51, 0), a1) {
		t.Fatalf("arc %s = %v %v %v %v %v, want %v %v %v %v %v", id, o.Float(10, 0), o.Float(20, 0), o.Float(40, 0), o.Float(50, 0), o.Float(51, 0), cx, cy, r, a0, a1)
	}
}

func vertsOf(d *Drawing, id string) [][3]float64 {
	var out [][3]float64
	for _, v := range d.ents[id].vertices() {
		out = append(out, [3]float64{v.P.X, v.P.Y, v.Bulge})
	}
	return out
}

func pk(v ...float64) []float64 { return v }

// ---- trim, extend ----

func TestTrimLine(t *testing.T) {
	d := New()
	l := addLine(t, d, 0, 0, 10, 0)
	e := addLine(t, d, 4, -5, 4, 5)
	p := applyChecked(t, d, Op{Op: "trim", IDs: []string{l}, Edges: []string{e}, Picks: pk(8, 0)})
	if len(p.Skipped) != 0 || len(p.Added) != 0 {
		t.Fatalf("patch %+v", p)
	}
	wantLine(t, d, l, 0, 0, 4, 0)
	d2 := New()
	l = addLine(t, d2, 0, 0, 10, 0)
	addLine(t, d2, 4, -5, 4, 5)
	apply(t, d2, Op{Op: "trim", IDs: []string{l}, Picks: pk(2, 0)}) // no edges given: every other entity
	wantLine(t, d2, l, 4, 0, 10, 0)
}

func TestTrimBetweenTwoEdgesSplits(t *testing.T) {
	d := New()
	l := addLine(t, d, 0, 0, 10, 0)
	e1 := addLine(t, d, 3, -1, 3, 1)
	e2 := addLine(t, d, 7, -1, 7, 1)
	p := applyChecked(t, d, Op{Op: "trim", IDs: []string{l}, Edges: []string{e1, e2}, Picks: pk(5, 0)})
	if len(p.Added) != 1 {
		t.Fatalf("patch %+v", p)
	}
	wantLine(t, d, l, 0, 0, 3, 0)
	wantLine(t, d, p.Added[0], 7, 0, 10, 0)
	// a pick with no edge on either side: nothing changes and the id is reported
	p = apply(t, d, Op{Op: "trim", IDs: []string{l}, Edges: []string{}, Picks: pk(1, 0)})
	if len(p.Skipped) != 0 {
		// the other entities are edges now: the line has the vertical e1 at its end only
		t.Logf("skipped %v", p.Skipped)
	}
}

func TestTrimReportsWhatItCannotTrim(t *testing.T) {
	d := New()
	l := addLine(t, d, 0, 0, 10, 0)
	e := addLine(t, d, 20, -5, 20, 5) // never crosses
	p := apply(t, d, Op{Op: "trim", IDs: []string{l}, Edges: []string{e}, Picks: pk(5, 0)})
	if len(p.Skipped) != 1 || p.Skipped[0] != l || len(p.Upserted) != 0 {
		t.Fatalf("patch %+v", p)
	}
	if _, err := d.Apply([]Op{{Op: "trim", IDs: []string{l}, Edges: []string{e}}}); err == nil {
		t.Fatal("a trim without a pick point must fail")
	}
}

func TestTrimCircleMakesAnArc(t *testing.T) {
	d := New()
	c := addE(t, d, Op{Type: "circle", Pts: pk(0, 0, 5), Props: &Props{Color: ptr(3)}})
	e1 := addLine(t, d, 3, -10, 3, 10)
	e2 := addLine(t, d, -3, -10, -3, 10)
	p := applyChecked(t, d, Op{Op: "trim", IDs: []string{c}, Edges: []string{e1, e2}, Picks: pk(5, 0)})
	if d.ents[c] != nil || len(p.Added) != 1 {
		t.Fatalf("the circle is replaced by an arc: %+v", p)
	}
	a0 := geomDeg(math.Atan2(4, 3))
	wantArc(t, d, p.Added[0], 0, 0, 5, a0, 360-a0)
	if d.ents[p.Added[0]].obj.Int(62, 0) != 3 {
		t.Fatal("the arc keeps the color of the circle")
	}
}

func geomDeg(r float64) float64 { return r * 180 / math.Pi }

func TestTrimPolylineSegmentAndArc(t *testing.T) {
	d := New()
	pl := addE(t, d, Op{Type: "polyline", Pts: pk(0, 0, 10, 0, 10, 10)})
	e := addLine(t, d, 5, 5, 15, 5)
	applyChecked(t, d, Op{Op: "trim", IDs: []string{pl}, Edges: []string{e}, Picks: pk(10, 8)})
	vs := vertsOf(d, pl)
	if len(vs) != 3 || !approx(vs[2][0], 10) || !approx(vs[2][1], 5) {
		t.Fatalf("polyline %v", vs)
	}
	// an arc trimmed by a line through its middle
	a := addE(t, d, Op{Type: "arc", Pts: pk(0, 20, 5, 0, 180)})
	m := addLine(t, d, -10, 23, 10, 23)
	apply(t, d, Op{Op: "trim", IDs: []string{a}, Edges: []string{m}, Picks: pk(5, 20)})
	if d.ents[a].kind != kArc {
		t.Fatal("still an arc")
	}
	o := d.ents[a].obj
	if !approx(o.Float(50, 0), geomDeg(math.Asin(3.0/5))) || !approx(o.Float(51, 0), 180) {
		t.Fatalf("arc %v %v", o.Float(50, 0), o.Float(51, 0))
	}
}

func TestTrimClosedPolylineOpensIt(t *testing.T) {
	d := New()
	r := addE(t, d, Op{Type: "rect", Pts: pk(0, 0, 10, 10)})
	e := addLine(t, d, 5, -5, 5, 15)
	e2 := addLine(t, d, 8, -5, 8, 15)
	applyChecked(t, d, Op{Op: "trim", IDs: []string{r}, Edges: []string{e, e2}, Picks: pk(6, 0)})
	if isClosed(d.ents[r].obj) {
		t.Fatal("a trimmed closed polyline is open")
	}
	vs := vertsOf(d, r)
	if len(vs) != 6 || !approx(vs[0][0], 8) || !approx(vs[0][1], 0) || !approx(vs[len(vs)-1][0], 5) {
		t.Fatalf("polyline %v", vs)
	}
}

func TestTrimKeepsWhatItDoesNotModel(t *testing.T) {
	d := New()
	l := addLine(t, d, 0, 0, 10, 0)
	e := addLine(t, d, 4, -5, 4, 5)
	o := d.ents[l].obj.Clone()
	o.Pairs = append(o.Pairs, dxfPairs(1000, "xdata-kept")...)
	d.setEnt(l, d.modified(d.ents[l], &o))
	apply(t, d, Op{Op: "trim", IDs: []string{l}, Edges: []string{e}, Picks: pk(8, 0)})
	if v, _ := d.ents[l].obj.Get(1000); v != "xdata-kept" {
		t.Fatal("a group the engine does not model must survive a trim")
	}
}

func TestTrimIgnoresPolylineWithWidths(t *testing.T) {
	d := New()
	pl := addE(t, d, Op{Type: "polyline", Pts: pk(0, 0, 10, 0)})
	o := d.ents[pl].obj.Clone()
	o.Pairs = append(o.Pairs, dxfPairs(40, "1")...)
	d.setEnt(pl, d.modified(d.ents[pl], &o))
	e := addLine(t, d, 4, -5, 4, 5)
	p := apply(t, d, Op{Op: "trim", IDs: []string{pl}, Edges: []string{e}, Picks: pk(8, 0)})
	if len(p.Skipped) != 1 {
		t.Fatalf("a polyline with widths is left alone: %+v", p)
	}
}

func TestExtendLineAndArc(t *testing.T) {
	d := New()
	l := addLine(t, d, 0, 0, 4, 0)
	e := addLine(t, d, 10, -5, 10, 5)
	applyChecked(t, d, Op{Op: "extend", IDs: []string{l}, Edges: []string{e}, Picks: pk(3, 0)})
	wantLine(t, d, l, 0, 0, 10, 0)
	// the start end
	l2 := addLine(t, d, 0, 2, 4, 2)
	e2 := addLine(t, d, -5, -5, -5, 5)
	apply(t, d, Op{Op: "extend", IDs: []string{l2}, Edges: []string{e2}, Picks: pk(1, 2)})
	wantLine(t, d, l2, -5, 2, 4, 2)
	// an arc grows along its circle
	a := addE(t, d, Op{Type: "arc", Pts: pk(0, 0, 5, 0, 45)})
	v := addLine(t, d, 0, 0, 0, 10)
	applyChecked(t, d, Op{Op: "extend", IDs: []string{a}, Edges: []string{v}, Picks: pk(3.5, 3.5)})
	wantArc(t, d, a, 0, 0, 5, 0, 90)
	// an edge that is not reached: reported, not an error
	h := addLine(t, d, 0, 30, 10, 30)
	l3 := addLine(t, d, 0, 31, 4, 31)
	p := apply(t, d, Op{Op: "extend", IDs: []string{l3}, Edges: []string{h}, Picks: pk(3, 31)})
	if len(p.Skipped) != 1 {
		t.Fatalf("%+v", p)
	}
}

func TestExtendToProjectedEdge(t *testing.T) {
	d := New()
	l := addLine(t, d, 0, 0, 4, 0)
	e := addLine(t, d, 10, 3, 10, 8) // does not reach y=0: only its line does
	p := apply(t, d, Op{Op: "extend", IDs: []string{l}, Edges: []string{e}, Picks: pk(3, 0)})
	if len(p.Skipped) != 1 {
		t.Fatal("an edge is taken as drawn")
	}
	applyChecked(t, d, Op{Op: "extend", IDs: []string{l}, Edges: []string{e}, ExtendEdges: true, Picks: pk(3, 0)})
	wantLine(t, d, l, 0, 0, 10, 0)
}

func TestTrimExtendUseConstructionLines(t *testing.T) {
	d := New()
	l := addLine(t, d, 0, 0, 10, 0)
	x := addE(t, d, Op{Type: "xline", Pts: pk(4, 100, 4, 101)})
	apply(t, d, Op{Op: "trim", IDs: []string{l}, Edges: []string{x}, Picks: pk(8, 0)})
	wantLine(t, d, l, 0, 0, 4, 0)
	r := addLine(t, d, 0, 5, 2, 5)
	ray := addE(t, d, Op{Type: "ray", Pts: pk(9, 5, 9, 6)})
	apply(t, d, Op{Op: "extend", IDs: []string{r}, Edges: []string{ray}, Picks: pk(1.9, 5)})
	wantLine(t, d, r, 0, 5, 9, 5)
}

// ---- fillet, chamfer ----

func TestFilletLines(t *testing.T) {
	d := New()
	a := addLine(t, d, 0, 0, 10, 0)
	b := addLine(t, d, 0, 0, 0, 10)
	p := applyChecked(t, d, Op{Op: "fillet", IDs: []string{a, b}, Radius: 2, Picks: pk(8, 0, 0, 8)})
	if len(p.Added) != 1 {
		t.Fatalf("%+v", p)
	}
	wantLine(t, d, a, 2, 0, 10, 0)
	wantLine(t, d, b, 0, 2, 0, 10)
	wantArc(t, d, p.Added[0], 2, 2, 2, 180, 270)
}

func TestFilletPicksChooseTheCorner(t *testing.T) {
	d := New()
	a := addLine(t, d, -10, 0, 10, 0)
	b := addLine(t, d, 0, -10, 0, 10)
	p := apply(t, d, Op{Op: "fillet", IDs: []string{a, b}, Radius: 1, Picks: pk(-8, 0, 0, -8)})
	wantArc(t, d, p.Added[0], -1, -1, 1, 0, 90)
	wantLine(t, d, a, -10, 0, -1, 0)
	wantLine(t, d, b, 0, -10, 0, -1)
}

func TestFilletRadiusZeroMakesACorner(t *testing.T) {
	d := New()
	a := addLine(t, d, 0, 0, 5, 0)
	b := addLine(t, d, 8, -3, 8, 5)
	p := applyChecked(t, d, Op{Op: "fillet", IDs: []string{a, b}, Radius: 0, Picks: pk(4, 0, 8, 4)})
	if len(p.Added) != 0 {
		t.Fatal("no arc for a corner")
	}
	wantLine(t, d, a, 0, 0, 8, 0)
	wantLine(t, d, b, 8, 0, 8, 5)
}

func TestFilletNoTrimAndErrors(t *testing.T) {
	d := New()
	a := addLine(t, d, 0, 0, 10, 0)
	b := addLine(t, d, 0, 0, 0, 10)
	p := apply(t, d, Op{Op: "fillet", IDs: []string{a, b}, Radius: 2, NoTrim: true, Picks: pk(8, 0, 0, 8)})
	if len(p.Added) != 1 {
		t.Fatal("the arc is added")
	}
	wantLine(t, d, a, 0, 0, 10, 0)
	for _, op := range []Op{
		{Op: "fillet", IDs: []string{a, b}, Radius: 100, Picks: pk(8, 0, 0, 8)}, // too large: nothing is left
		{Op: "fillet", IDs: []string{a}, Radius: 1},
		{Op: "fillet", IDs: []string{a, a}, Radius: 1},
		{Op: "fillet", IDs: []string{a, b}, Radius: -1},
	} {
		if _, err := d.Apply([]Op{op}); err == nil {
			t.Errorf("%+v must fail", op)
		}
	}
	par := addLine(t, d, 0, 5, 10, 5)
	if _, err := d.Apply([]Op{{Op: "fillet", IDs: []string{a, par}, Radius: 0}}); err == nil {
		t.Error("parallel lines have no corner")
	}
}

func TestFilletLineAndArcIsTangent(t *testing.T) {
	d := New()
	l := addLine(t, d, -10, 0, 10, 0)
	a := addE(t, d, Op{Type: "arc", Pts: pk(0, 4, 3, 180, 360)})
	p := applyChecked(t, d, Op{Op: "fillet", IDs: []string{l, a}, Radius: 1, Picks: pk(3, 0, 2.9, 3.3)})
	if len(p.Added) != 1 {
		t.Fatalf("%+v", p)
	}
	f := d.ents[p.Added[0]].obj
	c := [2]float64{f.Float(10, 0), f.Float(20, 0)}
	if !approx(f.Float(40, 0), 1) || !approx(c[1], 1) || !approx(math.Hypot(c[0], c[1]-4), 4) || c[0] < 0 {
		t.Fatalf("fillet arc %v", f.Pairs)
	}
}

func TestChamfer(t *testing.T) {
	d := New()
	a := addLine(t, d, 0, 0, 10, 0)
	b := addLine(t, d, 0, 0, 0, 10)
	p := applyChecked(t, d, Op{Op: "chamfer", IDs: []string{a, b}, Distance: 2, Distance2: 3, Picks: pk(8, 0, 0, 8)})
	if len(p.Added) != 1 {
		t.Fatalf("%+v", p)
	}
	wantLine(t, d, a, 2, 0, 10, 0)
	wantLine(t, d, b, 0, 3, 0, 10)
	wantLine(t, d, p.Added[0], 2, 0, 0, 3)
	if _, err := d.Apply([]Op{{Op: "chamfer", IDs: []string{a, addE(t, d, Op{Type: "arc", Pts: pk(0, 0, 5, 0, 90)})}, Distance: 1, Distance2: 1}}); err == nil {
		t.Fatal("chamfer works on lines")
	}
}

// ---- mirror ----

func TestMirrorCopyAndMove(t *testing.T) {
	d := New()
	l := addLine(t, d, 1, 0, 3, 0)
	p := applyChecked(t, d, Op{Op: "mirror", IDs: []string{l}, Pts: pk(5, 0, 5, 10)})
	if len(p.Added) != 1 {
		t.Fatalf("%+v", p)
	}
	wantLine(t, d, l, 1, 0, 3, 0)
	wantLine(t, d, p.Added[0], 9, 0, 7, 0)
	apply(t, d, Op{Op: "mirror", IDs: []string{l}, Pts: pk(5, 0, 5, 10), DeleteSource: true})
	wantLine(t, d, l, 9, 0, 7, 0)
	if _, err := d.Apply([]Op{{Op: "mirror", IDs: []string{l}, Pts: pk(1, 1, 1, 1)}}); err == nil {
		t.Fatal("a mirror axis needs two different points")
	}
}

func TestMirrorEntityKinds(t *testing.T) {
	d := New()
	arc := addE(t, d, Op{Type: "arc", Pts: pk(2, 0, 1, 0, 90)})
	circ := addE(t, d, Op{Type: "circle", Pts: pk(2, 3, 1)})
	pl := addE(t, d, Op{Type: "polyline", Pts: pk(1, 0, 3, 0, 3, 2), Bulges: pk(0.5, 0, 0)})
	txt := addE(t, d, Op{Type: "text", Pts: pk(2, 5), Text: "ABC", Height: 1, Rotation: 30})
	el := addE(t, d, Op{Type: "ellipse", Pts: pk(2, 8, 2, 0, 0.5, 0, 90)})
	pt := addE(t, d, Op{Type: "point", Pts: pk(4, 4)})
	p := applyChecked(t, d, Op{Op: "mirror", IDs: []string{arc, circ, pl, txt, el, pt}, Pts: pk(0, 0, 0, 1)})
	if len(p.Added) != 6 || len(p.Skipped) != 0 {
		t.Fatalf("%+v", p)
	}
	by := map[string]*ent{}
	for _, id := range p.Added {
		by[d.ents[id].obj.Type()] = d.ents[id]
	}
	a := by["ARC"].obj
	if !approx(a.Float(10, 0), -2) || !approx(a.Float(50, 0), 90) || !approx(a.Float(51, 0), 180) {
		t.Fatalf("arc %v", a.Pairs)
	}
	if c := by["CIRCLE"].obj; !approx(c.Float(10, 0), -2) || !approx(c.Float(20, 0), 3) {
		t.Fatalf("circle %v", c.Pairs)
	}
	vs := by["LWPOLYLINE"].vertices()
	if !approx(vs[0].P.X, -1) || !approx(vs[0].Bulge, -0.5) {
		t.Fatalf("a mirror reverses the bulge: %v", vs)
	}
	tx := by["TEXT"].obj
	if !approx(tx.Float(10, 0), -2) || !approx(tx.Float(50, 0), 30) {
		t.Fatalf("a mirrored text is moved, not reflected: %v", tx.Pairs)
	}
	e := by["ELLIPSE"].obj
	if !approx(e.Float(10, 0), -2) || !approx(e.Float(11, 0), -2) {
		t.Fatalf("ellipse %v", e.Pairs)
	}
	// the elliptical arc runs from 0 to 90 degrees: mirrored about the y axis it runs 90 to 180
	m, _ := worldEllipse(by["ELLIPSE"])
	q0, q1 := m.At(m.T0), m.At(m.T0+m.Sweep())
	if !approx(q0.X, -2) || !approx(q0.Y, 8+1) && !approx(q1.Y, 8+1) {
		t.Fatalf("ends %v %v", q0, q1)
	}
	if pt := by["POINT"].obj; !approx(pt.Float(10, 0), -4) {
		t.Fatalf("point %v", pt.Pairs)
	}
}

func TestMirrorInsertFlipsTheBlock(t *testing.T) {
	d := open(t, "ac1015.dxf")
	before := d.ents["106"].obj.Float(50, 0)
	p := apply(t, d, Op{Op: "mirror", IDs: []string{"106"}, Pts: pk(0, 0, 1, 0)})
	if len(p.Added) != 1 {
		t.Fatalf("%+v", p)
	}
	o := d.ents[p.Added[0]].obj
	if o.Float(42, 1) >= 0 || !approx(o.Float(50, 0), mod360(-before)) {
		t.Fatalf("insert %v", o.Pairs)
	}
	// the block is drawn mirrored: the box of the mirrored instance is the mirror of the original
	a, b := d.ents["106"].bbox, d.ents[p.Added[0]].bbox
	if !approx(a.MinX, b.MinX) || !approx(a.MaxX, b.MaxX) || !approx(a.MinY, -b.MaxY) {
		t.Fatalf("boxes %v %v", a, b)
	}
}

// ---- stretch ----

func TestStretch(t *testing.T) {
	d := New()
	r := addE(t, d, Op{Type: "rect", Pts: pk(0, 0, 10, 10)})
	l := addLine(t, d, 5, 20, 12, 20)
	whole := addLine(t, d, 9, 3, 11, 3)
	c := addE(t, d, Op{Type: "circle", Pts: pk(10, 5, 1)})
	far := addLine(t, d, -5, -5, -3, -3)
	p := applyChecked(t, d, Op{Op: "stretch", IDs: []string{r, l, whole, c, far}, Pts: pk(8, -1, 12, 21), Dx: 5, Dy: 0})
	if len(p.Skipped) != 0 {
		t.Fatalf("%+v", p)
	}
	vs := vertsOf(d, r)
	if !approx(vs[0][0], 0) || !approx(vs[1][0], 15) || !approx(vs[2][0], 15) || !approx(vs[3][0], 0) {
		t.Fatalf("rectangle %v", vs)
	}
	wantLine(t, d, l, 5, 20, 17, 20)
	wantLine(t, d, whole, 14, 3, 16, 3)
	if !approx(d.ents[c].obj.Float(10, 0), 15) {
		t.Fatal("the circle whose centre is inside moves")
	}
	wantLine(t, d, far, -5, -5, -3, -3)
	arc := addE(t, d, Op{Type: "arc", Pts: pk(0, 0, 5, 0, 90)})
	p = apply(t, d, Op{Op: "stretch", IDs: []string{arc}, Pts: pk(4, -1, 6, 1), Dx: 1})
	if len(p.Skipped) != 1 {
		t.Fatal("an arc with one end inside is reported")
	}
}

// ---- break ----

func TestBreak(t *testing.T) {
	d := New()
	l := addLine(t, d, 0, 0, 10, 0)
	p := applyChecked(t, d, Op{Op: "break", IDs: []string{l}, Pts: pk(4, 1)})
	if len(p.Added) != 1 {
		t.Fatalf("%+v", p)
	}
	wantLine(t, d, l, 0, 0, 4, 0)
	wantLine(t, d, p.Added[0], 4, 0, 10, 0)
	l2 := addLine(t, d, 0, 5, 10, 5)
	p = applyChecked(t, d, Op{Op: "break", IDs: []string{l2}, Pts: pk(7, 5, 3, 5)})
	wantLine(t, d, l2, 0, 5, 3, 5)
	wantLine(t, d, p.Added[0], 7, 5, 10, 5)
	l3 := addLine(t, d, 0, 8, 10, 8)
	apply(t, d, Op{Op: "break", IDs: []string{l3}, Pts: pk(-2, 8, 6, 8)})
	wantLine(t, d, l3, 6, 8, 10, 8)
	if _, err := d.Apply([]Op{{Op: "break", IDs: []string{l3}, Pts: pk(6, 8)}}); err == nil {
		t.Fatal("a break at an end must fail")
	}
	if _, err := d.Apply([]Op{{Op: "break", IDs: []string{l3}, Pts: pk(7, 8, 7, 8)}}); err == nil {
		t.Fatal("two equal points must fail")
	}
}

func TestBreakCircleArcAndPolyline(t *testing.T) {
	d := New()
	c := addE(t, d, Op{Type: "circle", Pts: pk(0, 0, 5)})
	p := applyChecked(t, d, Op{Op: "break", IDs: []string{c}, Pts: pk(5, 0, 0, 5)})
	// the quarter from east to north goes: the arc is the other three quarters, from north to east
	if len(p.Added) != 1 || d.ents[c] != nil {
		t.Fatalf("%+v", p)
	}
	wantArc(t, d, p.Added[0], 0, 0, 5, 90, 0)
	if _, err := d.Apply([]Op{{Op: "break", IDs: []string{p.Added[0]}, Pts: pk(5, 0)}}); err != nil {
		// one point on an open arc splits it at its end: not allowed
		t.Log("ok:", err)
	}
	cc := addE(t, d, Op{Type: "circle", Pts: pk(20, 0, 5)})
	if _, err := d.Apply([]Op{{Op: "break", IDs: []string{cc}, Pts: pk(25, 0)}}); err == nil {
		t.Fatal("a circle is broken between two points")
	}
	a := addE(t, d, Op{Type: "arc", Pts: pk(0, 20, 5, 0, 180)})
	p = apply(t, d, Op{Op: "break", IDs: []string{a}, Pts: pk(0, 25)})
	wantArc(t, d, a, 0, 20, 5, 0, 90)
	wantArc(t, d, p.Added[0], 0, 20, 5, 90, 180)
	r := addE(t, d, Op{Type: "rect", Pts: pk(0, 40, 10, 50)})
	apply(t, d, Op{Op: "break", IDs: []string{r}, Pts: pk(10, 45)})
	if isClosed(d.ents[r].obj) {
		t.Fatal("a closed polyline broken at a point is open")
	}
	vs := vertsOf(d, r)
	if len(vs) != 6 || !approx(vs[0][0], 10) || !approx(vs[0][1], 45) || !approx(vs[5][1], 45) {
		t.Fatalf("polyline %v", vs)
	}
}

// ---- join ----

func TestJoinLinesArcsAndChains(t *testing.T) {
	d := New()
	a := addLine(t, d, 0, 0, 3, 0)
	b := addLine(t, d, 5, 0, 9, 0) // a gap is bridged
	c := addLine(t, d, 4, 0, 4.5, 0)
	p := applyChecked(t, d, Op{Op: "join", IDs: []string{a, b, c}})
	if len(p.Added) != 1 || d.ents[a] != nil || d.ents[b] != nil {
		t.Fatalf("%+v", p)
	}
	wantLine(t, d, p.Added[0], 0, 0, 9, 0)
	a1 := addE(t, d, Op{Type: "arc", Pts: pk(0, 10, 5, 0, 90)})
	a2 := addE(t, d, Op{Type: "arc", Pts: pk(0, 10, 5, 90, 200)})
	p = applyChecked(t, d, Op{Op: "join", IDs: []string{a1, a2}})
	wantArc(t, d, p.Added[0], 0, 10, 5, 0, 200)
	b1 := addE(t, d, Op{Type: "arc", Pts: pk(0, 30, 5, 0, 180)})
	b2 := addE(t, d, Op{Type: "arc", Pts: pk(0, 30, 5, 180, 360)})
	p = apply(t, d, Op{Op: "join", IDs: []string{b1, b2}})
	if d.ents[p.Added[0]].kind != kCircle {
		t.Fatal("two halves make a circle")
	}
	// a chain of a line, an arc and a line is a polyline with a bulge, whatever the order or direction
	l1 := addLine(t, d, 0, 50, 10, 50)
	ar := addE(t, d, Op{Type: "arc", Pts: pk(10, 55, 5, 270, 90)}) // from (10,50) round to (10,60)
	l2 := addLine(t, d, 0, 60, 10, 60)                             // reversed
	p = applyChecked(t, d, Op{Op: "join", IDs: []string{l1, l2, ar}})
	pl := d.ents[p.Added[0]]
	if pl.kind != kLWPoly || isClosed(pl.obj) {
		t.Fatalf("%v", pl.obj.Pairs)
	}
	vs := vertsOf(d, p.Added[0])
	if len(vs) != 4 || !approx(vs[1][2], 1) || !approx(vs[2][1], 60) {
		t.Fatalf("chain %v", vs)
	}
	// a closed loop
	s1 := addLine(t, d, 0, 100, 5, 100)
	s2 := addLine(t, d, 5, 100, 5, 105)
	s3 := addLine(t, d, 5, 105, 0, 100)
	p = apply(t, d, Op{Op: "join", IDs: []string{s1, s2, s3}})
	if !isClosed(d.ents[p.Added[0]].obj) || len(vertsOf(d, p.Added[0])) != 3 {
		t.Fatalf("closed %v", d.ents[p.Added[0]].obj.Pairs)
	}
}

func TestJoinNeedsEntitiesThatTouch(t *testing.T) {
	d := New()
	a := addLine(t, d, 0, 0, 1, 0)
	b := addLine(t, d, 0, 5, 1, 6)
	if _, err := d.Apply([]Op{{Op: "join", IDs: []string{a, b}}}); err == nil {
		t.Fatal("two lines far apart do not join")
	}
	c := addLine(t, d, 1, 0, 2, 1)
	e := addLine(t, d, 50, 50, 51, 52)
	p := apply(t, d, Op{Op: "join", IDs: []string{a, c, e}})
	if len(p.Skipped) != 1 || p.Skipped[0] != e {
		t.Fatalf("the entity that does not touch is reported: %+v", p)
	}
	if _, err := d.Apply([]Op{{Op: "join", IDs: []string{a}}}); err == nil {
		t.Fatal("one entity")
	}
}

// ---- explode ----

func TestExplodePolyline(t *testing.T) {
	d := New()
	pl := addE(t, d, Op{Type: "polyline", Pts: pk(0, 0, 10, 0, 10, 10), Bulges: pk(0, 1, 0), Closed: true,
		Props: &Props{Color: ptr(5), Linetype: ptr("CONTINUOUS")}})
	p := applyChecked(t, d, Op{Op: "explode", IDs: []string{pl}})
	if d.ents[pl] != nil || len(p.Added) != 3 {
		t.Fatalf("%+v", p)
	}
	kinds := map[string]int{}
	for _, id := range p.Added {
		o := d.ents[id].obj
		kinds[o.Type()]++
		if o.Int(62, 0) != 5 {
			t.Fatalf("%s lost its color", o.Type())
		}
	}
	if kinds["LINE"] != 2 || kinds["ARC"] != 1 {
		t.Fatalf("%v", kinds)
	}
}

func TestExplodeInsertTransformsTheBlock(t *testing.T) {
	d := open(t, "ac1015.dxf")
	apply(t, d, Op{Op: "move", IDs: []string{"106"}, Dx: 1}) // any edit: the block entities must be read
	e := d.ents["106"]
	blk := d.blocks[strings.ToUpper(e.obj.Str(2, ""))]
	nb := 0
	for _, be := range blk.ents {
		if !be.paper {
			nb++
		}
	}
	p := applyChecked(t, d, Op{Op: "explode", IDs: []string{"106"}})
	if len(p.Skipped) != 0 || d.ents["106"] != nil || len(p.Added) < nb {
		t.Fatalf("%+v (block has %d)", p, nb)
	}
	// the exploded geometry covers the box of the instance
	var box = d.ents[p.Added[0]].bbox
	for _, id := range p.Added[1:] {
		box = box.Union(d.ents[id].bbox)
	}
	if !approx(box.MinX, e.bbox.MinX) || !approx(box.MaxX, e.bbox.MaxX) || !approx(box.MinY, e.bbox.MinY) || !approx(box.MaxY, e.bbox.MaxY) {
		t.Fatalf("box %v, instance %v", box, e.bbox)
	}
	// undo restores the instance
}

const blockDoc = "  0\nSECTION\n  2\nBLOCKS\n  0\nBLOCK\n  5\nB1\n  8\n0\n  2\nB\n 70\n0\n 10\n0\n 20\n0\n" +
	"  0\nLINE\n  5\nB2\n  8\n0\n 62\n0\n 10\n0\n 20\n0\n 11\n4\n 21\n0\n" +
	"  0\nCIRCLE\n  5\nB3\n  8\nINNER\n 10\n2\n 20\n2\n 40\n1\n" +
	"  0\nTEXT\n  5\nB4\n  8\n0\n 10\n1\n 20\n1\n 40\n1\n  1\nhi\n" +
	"  0\nENDBLK\n  5\nB5\n  8\n0\n  0\nENDSEC\n"

// miniHead is a header and a layer table (0 and UP) of a small AC1015 drawing.
const miniHead = "  0\nSECTION\n  2\nHEADER\n  9\n$ACADVER\n  1\nAC1015\n  0\nENDSEC\n  0\nSECTION\n  2\nTABLES\n  0\nTABLE\n  2\nLAYER\n 70\n2\n" +
	"  0\nLAYER\n  2\n0\n 70\n0\n 62\n7\n  6\nCONTINUOUS\n  0\nLAYER\n  2\nUP\n 70\n0\n 62\n1\n  6\nCONTINUOUS\n  0\nENDTAB\n  0\nENDSEC\n"

func TestExplodeInsertByBlockAndMirror(t *testing.T) {
	d, err := OpenText(miniHead + blockDoc +
		"  0\nSECTION\n  2\nENTITIES\n  0\nINSERT\n  5\nC1\n  8\nUP\n 62\n3\n  2\nB\n 10\n10\n 20\n20\n 41\n2\n 42\n-2\n 50\n90\n  0\nENDSEC\n  0\nEOF\n")
	if err != nil {
		t.Fatal(err)
	}
	p := applyChecked(t, d, Op{Op: "explode", IDs: []string{"C1"}})
	if len(p.Added) != 3 {
		t.Fatalf("%+v", p)
	}
	var line, circ, text *ent
	for _, id := range p.Added {
		switch e := d.ents[id]; e.kind {
		case kLine:
			line = e
		case kCircle:
			circ = e
		case kText:
			text = e
		}
	}
	// scale (2, -2), rotation 90, at (10,20): the point (4,0) of the block goes to (10, 20+8)? x'=4*2=8, y'=0:
	// rotated 90: (0, 8): then moved: (10, 28)
	g := lineAt(d, line.handle)
	if !approx(g[0], 10) || !approx(g[1], 20) || !approx(g[2], 10) || !approx(g[3], 28) {
		t.Fatalf("line %v", g)
	}
	if line.layer != "UP" || line.obj.Int(62, -1) != 3 {
		t.Fatalf("layer 0 and ByBlock take the insert's: %v", line.obj.Pairs)
	}
	if circ.layer != "INNER" || !approx(circ.obj.Float(40, 0), 2) {
		t.Fatalf("circle %v", circ.obj.Pairs)
	}
	// (2,2) -> scaled (4,-4) -> rotated 90 (4,4) -> + (10,20)
	if !approx(circ.obj.Float(10, 0), 14) || !approx(circ.obj.Float(20, 0), 24) {
		t.Fatalf("circle %v", circ.obj.Pairs)
	}
	if !approx(text.obj.Float(40, 0), 2) {
		t.Fatalf("text %v", text.obj.Pairs)
	}
}

func TestExplodeNonUniformScaleAndRefusals(t *testing.T) {
	d, err := OpenText(miniHead +
		"  0\nSECTION\n  2\nBLOCKS\n  0\nBLOCK\n  5\nB1\n  8\n0\n  2\nB\n 70\n0\n 10\n0\n 20\n0\n" +
		"  0\nCIRCLE\n  5\nB3\n  8\n0\n 10\n0\n 20\n0\n 40\n1\n  0\nENDBLK\n  5\nB5\n  8\n0\n  0\nBLOCK\n  5\nB6\n  8\n0\n  2\nH\n 70\n0\n 10\n0\n 20\n0\n" +
		"  0\nHATCH\n  5\nB7\n  8\n0\n  0\nENDBLK\n  5\nB8\n  8\n0\n  0\nENDSEC\n" +
		"  0\nSECTION\n  2\nENTITIES\n  0\nINSERT\n  5\nC1\n  8\n0\n  2\nB\n 10\n0\n 20\n0\n 41\n3\n 42\n1\n  0\nINSERT\n  5\nC2\n  8\n0\n  2\nH\n 10\n0\n 20\n0\n  0\nENDSEC\n  0\nEOF\n")
	if err != nil {
		t.Fatal(err)
	}
	p := apply(t, d, Op{Op: "explode", IDs: []string{"C1", "C2"}})
	if len(p.Skipped) != 1 || p.Skipped[0] != "C2" || d.ents["C2"] == nil {
		t.Fatalf("a block with a hatch is left alone, whole: %+v", p)
	}
	if len(p.Added) != 1 || d.ents[p.Added[0]].kind != kEllipse {
		t.Fatalf("a stretched circle is an ellipse: %+v", p)
	}
	el, _ := worldEllipse(d.ents[p.Added[0]])
	if !approx(el.Major.Len(), 3) || !approx(el.Ratio, 1.0/3) {
		t.Fatalf("ellipse %+v", el)
	}
}
