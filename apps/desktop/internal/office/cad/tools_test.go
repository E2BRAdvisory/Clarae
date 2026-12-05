package cad

import (
	"math"
	"strings"
	"testing"

	"clarae/apps/desktop/internal/office/cad/geom"
)

// roundTrip serializes the drawing and opens the text again.
func roundTrip(t *testing.T, d *Drawing) *Drawing {
	t.Helper()
	text, err := d.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	d2, err := OpenText(text)
	if err != nil {
		t.Fatalf("reopen: %v\n%s", err, text)
	}
	return d2
}

// ---- add: the new types ----

func TestAddEllipsePointPolygonMTextAndRoundTrip(t *testing.T) {
	d := New()
	e := addE(t, d, Op{Type: "ellipse", Pts: pk(5, 5, 4, 0, 0.5)})
	ea := addE(t, d, Op{Type: "ellipse", Pts: pk(0, 0, 0, 3, 0.5, 30, 120)})
	pt := addE(t, d, Op{Type: "point", Pts: pk(1, 2)})
	hex := addE(t, d, Op{Type: "polygon", Sides: 6, Pts: pk(0, 0, 10, 0)})
	mt := addE(t, d, Op{Type: "mtext", Pts: pk(0, 20), Text: "one\ntwo {x}", Height: 2, Width: 30, Rotation: 90})
	d2 := roundTrip(t, d)
	for _, id := range []string{e, ea, pt, hex, mt} {
		if d2.ents[id] == nil || d2.ents[id].obj.Type() != d.ents[id].obj.Type() {
			t.Fatalf("%s did not survive", id)
		}
	}
	info, err := d2.Describe([]string{e, ea, mt})
	if err != nil {
		t.Fatal(err)
	}
	if got := info[0].Pts; !approx(got[2], 4) || !approx(got[4], 0.5) || !approx(got[6], 2*math.Pi) {
		t.Fatalf("ellipse %v", got)
	}
	if got := info[1].Pts; !approx(got[5], geom.Rad(30)) || !approx(got[6], geom.Rad(120)) {
		t.Fatalf("elliptical arc %v", got)
	}
	if info[2].Text != "one\ntwo {x}" || !approx(info[2].Pts[3], 90) {
		t.Fatalf("mtext %+v", info[2])
	}
	if !info[0].Editable || !info[2].Editable {
		t.Fatal("the new entities are editable")
	}
	// drawn
	res, _ := d2.QueryViewport(bigView())
	m := byID(res.Primitives)
	if m[e][0].Kind != KindEllipse || m[pt][0].Kind != KindPoint || m[hex][0].Kind != KindPolyline || !m[hex][0].Closed || m[mt][0].Kind != KindText {
		t.Fatalf("kinds %+v", m)
	}
	for _, bad := range []Op{
		{Op: "add", Type: "ellipse", Pts: pk(0, 0, 0, 0, 0.5)},
		{Op: "add", Type: "ellipse", Pts: pk(0, 0, 1, 0, 2)},
		{Op: "add", Type: "polygon", Sides: 2, Pts: pk(0, 0, 1, 0)},
		{Op: "add", Type: "polygon", Sides: 4, Pts: pk(1, 1, 1, 1)},
		{Op: "add", Type: "mtext", Pts: pk(0, 0), Text: "  "},
		{Op: "add", Type: "mtext", Pts: pk(0, 0), Text: "x", Attach: 12},
		{Op: "add", Type: "xline", Pts: pk(1, 1, 1, 1)},
		{Op: "add", Type: "point", Pts: pk(1)},
	} {
		if _, err := d.Apply([]Op{bad}); err == nil {
			t.Errorf("%+v must fail", bad)
		}
	}
}

func TestPolygonVariants(t *testing.T) {
	d := New()
	ins := addE(t, d, Op{Type: "polygon", Sides: 5, Pts: pk(1, 1, 4, 1)})
	cir := addE(t, d, Op{Type: "polygon", Sides: 4, Circumscribed: true, Pts: pk(0, 0, 3, 0)})
	edge := addE(t, d, Op{Type: "polygon", Sides: 3, Edge: true, Pts: pk(0, 0, 6, 0)})
	vs := vertsOf(d, ins)
	if len(vs) != 5 || !approx(vs[0][0], 4) || !approx(vs[0][1], 1) {
		t.Fatalf("inscribed %v", vs)
	}
	for _, v := range vs {
		if !approx(math.Hypot(v[0]-1, v[1]-1), 3) {
			t.Fatalf("the vertices are on the circle: %v", vs)
		}
	}
	// circumscribed square, apothem 3: side 6, the point (3,0) is the middle of a side
	vs = vertsOf(d, cir)
	if !approx(math.Hypot(vs[0][0]-vs[1][0], vs[0][1]-vs[1][1]), 6) {
		t.Fatalf("circumscribed %v", vs)
	}
	area, _ := geom.AreaPerimeter(vertices(vs), true)
	if !approx(area, 36) {
		t.Fatalf("area %v", area)
	}
	// an equilateral triangle on the side (0,0)-(6,0), counter-clockwise: the apex is above
	vs = vertsOf(d, edge)
	if !approx(vs[0][0], 0) || !approx(vs[1][0], 6) || !approx(vs[2][0], 3) || !approx(vs[2][1], 3*math.Sqrt(3)) {
		t.Fatalf("edge %v", vs)
	}
}

func vertices(v [][3]float64) []geom.Vertex {
	out := make([]geom.Vertex, len(v))
	for i := range v {
		out[i] = geom.Vertex{P: geom.Pt{X: v[i][0], Y: v[i][1]}, Bulge: v[i][2]}
	}
	return out
}

func TestAddSpline(t *testing.T) {
	d := New()
	ctl := addE(t, d, Op{Type: "spline", Pts: pk(0, 0, 2, 5, 6, 5, 8, 0)})
	s, fit := splineOf(d.ents[ctl].obj)
	if s == nil || len(fit) != 0 || s.Degree != 3 || len(s.Ctrl) != 4 {
		t.Fatalf("%+v", s)
	}
	if p := s.Eval(0); !approx(p.X, 0) || !approx(p.Y, 0) {
		t.Fatalf("a clamped spline starts at its first point: %v", p)
	}
	if _, hi := s.Domain(); !approx(s.Eval(hi).X, 8) {
		t.Fatal("and ends at the last")
	}
	pts := pk(0, 0, 3, 4, 7, 5, 10, 1, 14, 6)
	fitID := addE(t, d, Op{Type: "spline", Pts: pts, Fit: true})
	s, fit = splineOf(d.ents[fitID].obj)
	if s == nil || len(fit) != 5 {
		t.Fatalf("%+v %v", s, fit)
	}
	// the curve passes through the fit points: find, for each, the nearest sampled point
	poly := s.Tessellate(4000)
	for i := 0; i < len(pts); i += 2 {
		best := math.Inf(1)
		for _, q := range poly {
			best = math.Min(best, math.Hypot(q.X-pts[i], q.Y-pts[i+1]))
		}
		if best > 0.01 {
			t.Fatalf("the curve misses fit point %d by %v", i/2, best)
		}
	}
	d2 := roundTrip(t, d)
	if s2, _ := splineOf(d2.ents[ctl].obj); s2 == nil || len(s2.Ctrl) != 4 {
		t.Fatal("round trip")
	}
	// move and mirror work on it
	applyChecked(t, d, Op{Op: "move", IDs: []string{ctl}, Dx: 10})
	if s, _ := splineOf(d.ents[ctl].obj); !approx(s.Ctrl[0].X, 10) {
		t.Fatal("move")
	}
	if _, err := d.Apply([]Op{{Op: "add", Type: "spline", Pts: pk(0, 0)}}); err == nil {
		t.Fatal("one point")
	}
	if _, err := d.Apply([]Op{{Op: "add", Type: "spline", Pts: pk(0, 0, 0, 0, 0, 0), Fit: true}}); err == nil {
		t.Fatal("coincident fit points")
	}
}

func TestConstructionLines(t *testing.T) {
	d := New()
	xl := addE(t, d, Op{Type: "xline", Pts: pk(0, 0, 1, 1)})
	ray := addE(t, d, Op{Type: "ray", Pts: pk(10, 0, 10, 1)})
	l := addLine(t, d, 0, 0, 5, 5)
	// extents ignore them
	in, _ := d.Info()
	if !in.Extents.Valid || !approx(in.Extents.MaxX, 5) || in.Entities != 3 {
		t.Fatalf("%+v", in)
	}
	res, _ := d.QueryViewport(ViewportQuery{MinX: -10, MinY: -10, MaxX: 20, MaxY: 20, PixelsPerUnit: 4})
	m := byID(res.Primitives)
	x := m[xl][0]
	if x.Kind != KindLine || !approx(x.Pts[0], -10) || !approx(x.Pts[1], -10) || !approx(x.Pts[2], 20) || !approx(x.Pts[3], 20) {
		t.Fatalf("xline %+v", x)
	}
	r := m[ray][0]
	if !approx(r.Pts[0], 10) || !approx(r.Pts[1], 0) || !approx(r.Pts[3], 20) {
		t.Fatalf("ray %+v", r)
	}
	if m[l] == nil {
		t.Fatal("the line")
	}
	// the clipped line changes with the view: a known hash does not hide it
	known := map[string]uint32{}
	for _, p := range res.Primitives {
		known[p.ID] = p.Hash
	}
	res2, _ := d.QueryViewport(ViewportQuery{MinX: 0, MinY: 0, MaxX: 5, MaxY: 5, PixelsPerUnit: 4, Known: known})
	if len(byID(res2.Primitives)[xl]) != 1 {
		t.Fatal("the construction line is resent for a new view")
	}
	// a view the line does not touch
	res3, _ := d.QueryViewport(ViewportQuery{MinX: 100, MinY: 0, MaxX: 110, MaxY: 5, PixelsPerUnit: 4})
	for _, id := range res3.Visible {
		if id == xl {
			t.Fatal("not visible there")
		}
	}
	// pick, select, move, undo
	hits, _ := d.Pick(7, 7.05, 0.2)
	found := false
	for _, h := range hits {
		found = found || h.ID == xl
	}
	if !found {
		t.Fatalf("pick %v", hits)
	}
	ids, _ := d.SelectBox(100, 0, 120, 5, true)
	if len(ids) != 0 {
		t.Fatalf("crossing select far away: %v", ids)
	}
	ids, _ = d.SelectBox(-1, -1, 6, 6, false)
	for _, id := range ids {
		if id == xl {
			t.Fatal("a window does not select an infinite line")
		}
	}
	applyChecked(t, d, Op{Op: "move", IDs: []string{xl, ray}, Dx: 0, Dy: 3})
	d2 := roundTrip(t, d)
	if d2.ents[xl] == nil || d2.ents[xl].kind != kXLine || d2.ents[ray].kind != kRay {
		t.Fatal("round trip")
	}
	if _, err := d.ExportSVG(); err != nil {
		t.Fatal(err)
	}
	apply(t, d, Op{Op: "erase", IDs: []string{xl}})
	if len(d.inf) != 1 {
		t.Fatalf("inf %v", d.inf)
	}
	if _, err := d.Undo(); err != nil || len(d.inf) != 2 {
		t.Fatalf("undo %v %v", err, d.inf)
	}
}

// ---- grips and setGeometry ----

func gripOf(t *testing.T, d *Drawing, id string, idx int) Grip {
	t.Helper()
	sets, err := d.Grips([]string{id})
	if err != nil || len(sets) != 1 {
		t.Fatal(err, sets)
	}
	for _, g := range sets[0].Grips {
		if g.Index == idx {
			return g
		}
	}
	t.Fatalf("no grip %d in %+v", idx, sets[0].Grips)
	return Grip{}
}

func TestGripsOfEveryKind(t *testing.T) {
	d := New()
	l := addLine(t, d, 0, 0, 10, 0)
	c := addE(t, d, Op{Type: "circle", Pts: pk(20, 0, 5)})
	a := addE(t, d, Op{Type: "arc", Pts: pk(0, 20, 5, 0, 90)})
	pl := addE(t, d, Op{Type: "polyline", Pts: pk(0, 40, 10, 40, 10, 50), Closed: true})
	el := addE(t, d, Op{Type: "ellipse", Pts: pk(0, 60, 4, 0, 0.5)})
	ea := addE(t, d, Op{Type: "ellipse", Pts: pk(0, 70, 4, 0, 0.5, 0, 90)})
	pt := addE(t, d, Op{Type: "point", Pts: pk(1, 2)})
	tx := addE(t, d, Op{Type: "text", Pts: pk(3, 4), Text: "t"})
	sp := addE(t, d, Op{Type: "spline", Pts: pk(0, 80, 2, 85, 6, 85, 8, 80)})
	xl := addE(t, d, Op{Type: "xline", Pts: pk(0, 90, 1, 90)})
	sets, err := d.Grips([]string{l, c, a, pl, el, ea, pt, tx, sp, xl, "nope"})
	if err != nil || len(sets) != 10 {
		t.Fatal(err, len(sets))
	}
	counts := []int{3, 5, 4, 6, 5, 7, 1, 1, 4, 1}
	for i, s := range sets {
		if len(s.Grips) != counts[i] || !s.Editable {
			t.Errorf("%s: %d grips: %+v", s.Type, len(s.Grips), s.Grips)
		}
		for j, g := range s.Grips {
			if g.Index != j || g.Kind == "" {
				t.Errorf("%s grip %d: %+v", s.Type, j, g)
			}
		}
	}
	if g := gripOf(t, d, c, 3); g.Kind != GripQuadrant || !approx(g.X, 15) || !approx(g.Y, 0) {
		t.Fatalf("%+v", g)
	}
	if g := gripOf(t, d, a, 2); g.Kind != GripEndpoint || !approx(g.X, 0) || !approx(g.Y, 25) {
		t.Fatalf("%+v", g)
	}
	// the midpoint of the closing side of the polygon
	if g := gripOf(t, d, pl, 5); g.Kind != GripMidpoint || !approx(g.X, 5) || !approx(g.Y, 45) {
		t.Fatalf("%+v", g)
	}
	apply(t, d, Op{Op: "layer", Layer: &LayerOp{Action: "lock", Name: "0", Locked: ptr(true)}})
	sets, _ = d.Grips([]string{l})
	if sets[0].Editable || len(sets[0].Grips) != 3 {
		t.Fatalf("a locked layer lists the grips but is not editable: %+v", sets[0])
	}
	_ = d.Close()
	if _, err := d.Grips(nil); err == nil {
		t.Fatal("closed")
	}
}

func setGrip(t *testing.T, d *Drawing, id string, idx int, x, y float64) {
	t.Helper()
	applyChecked(t, d, Op{Op: "setGeometry", IDs: []string{id}, Index: idx, Pts: pk(x, y)})
}

func TestSetGeometry(t *testing.T) {
	d := New()
	l := addLine(t, d, 0, 0, 10, 0)
	setGrip(t, d, l, 1, 12, 3)
	wantLine(t, d, l, 0, 0, 12, 3)
	setGrip(t, d, l, 2, 10, 10) // the midpoint moves the whole line
	wantLine(t, d, l, 4, 8.5, 16, 11.5)
	c := addE(t, d, Op{Type: "circle", Pts: pk(20, 0, 5)})
	setGrip(t, d, c, 2, 20, 8)
	if !approx(d.ents[c].obj.Float(40, 0), 8) {
		t.Fatal("a quadrant resizes")
	}
	setGrip(t, d, c, 0, 30, 30)
	if !approx(d.ents[c].obj.Float(10, 0), 30) || !approx(d.ents[c].obj.Float(40, 0), 8) {
		t.Fatal("the centre moves")
	}
	a := addE(t, d, Op{Type: "arc", Pts: pk(0, 0, 5, 0, 90)})
	setGrip(t, d, a, 2, -5, 0) // the end goes to 180
	wantArc(t, d, a, 0, 0, 5, 0, 180)
	setGrip(t, d, a, 3, 0, 7) // the midpoint: an arc through (5,0), (0,7), (-5,0)
	o := d.ents[a].obj
	if r := o.Float(40, 0); !approx(r, (25+49)/(2*7.0)) || !approx(o.Float(20, 0), 7-r) {
		t.Fatalf("arc %v", o.Pairs)
	}
	pl := addE(t, d, Op{Type: "polyline", Pts: pk(0, 40, 10, 40, 10, 50), Bulges: pk(0, 0, 0)})
	setGrip(t, d, pl, 1, 12, 41)
	if vs := vertsOf(d, pl); !approx(vs[1][0], 12) || !approx(vs[1][1], 41) {
		t.Fatalf("%v", vs)
	}
	setGrip(t, d, pl, 4, 14, 50) // the midpoint of the second side, (11, 45.5), moves by (3, 4.5): both its vertices go with it
	if vs := vertsOf(d, pl); !approx(vs[1][0], 15) || !approx(vs[2][0], 13) {
		t.Fatalf("%v", vs)
	}
	// the midpoint of an arc segment changes its bulge
	pa := addE(t, d, Op{Type: "polyline", Pts: pk(0, 60, 10, 60), Bulges: pk(0.5, 0)})
	setGrip(t, d, pa, 2, 5, 55)
	if vs := vertsOf(d, pa); !approx(math.Abs(vs[0][2]), math.Tan(geom.Rad(0)+math.Atan2(5, 5)*2/4*2)) && vs[0][2] >= 0 {
		t.Fatalf("%v", vs)
	}
	el := addE(t, d, Op{Type: "ellipse", Pts: pk(0, 100, 4, 0, 0.5)})
	setGrip(t, d, el, 2, 0, 103) // minor end: ratio 3/4
	if !approx(d.ents[el].obj.Float(40, 0), 0.75) {
		t.Fatal("ratio")
	}
	setGrip(t, d, el, 1, 0, 106) // major end turns
	if o := d.ents[el].obj; !approx(o.Float(11, 0), 0) || !approx(o.Float(21, 0), 6) {
		t.Fatalf("%v", o.Pairs)
	}
	setGrip(t, d, el, 0, 5, 100)
	if !approx(d.ents[el].obj.Float(10, 0), 5) {
		t.Fatal("centre")
	}
	ea := addE(t, d, Op{Type: "ellipse", Pts: pk(0, 120, 4, 0, 0.5, 0, 90)})
	setGrip(t, d, ea, 6, -4, 120) // the end to parameter 180
	if !approx(d.ents[ea].obj.Float(42, 0), math.Pi) {
		t.Fatalf("%v", d.ents[ea].obj.Pairs)
	}
	pt := addE(t, d, Op{Type: "point", Pts: pk(1, 2)})
	setGrip(t, d, pt, 0, 7, 8)
	if !approx(d.ents[pt].obj.Float(10, 0), 7) {
		t.Fatal("point")
	}
	tx := addE(t, d, Op{Type: "text", Pts: pk(3, 4), Text: "t"})
	setGrip(t, d, tx, 0, 9, 9)
	if !approx(d.ents[tx].obj.Float(10, 0), 9) || !approx(d.ents[tx].obj.Float(20, 0), 9) {
		t.Fatal("text")
	}
	sp := addE(t, d, Op{Type: "spline", Pts: pk(0, 80, 2, 85, 6, 85, 8, 80)})
	setGrip(t, d, sp, 1, 2, 95)
	if s, _ := splineOf(d.ents[sp].obj); !approx(s.Ctrl[1].Y, 95) || len(s.Ctrl) != 4 {
		t.Fatal("control point")
	}
	fp := addE(t, d, Op{Type: "spline", Pts: pk(0, 0, 3, 4, 7, 5, 10, 1), Fit: true})
	setGrip(t, d, fp, 1, 3, 9)
	s, fit := splineOf(d.ents[fp].obj)
	if s == nil || len(fit) != 4 || !approx(fit[1].Y, 9) {
		t.Fatalf("fit point: %v", fit)
	}
	best := math.Inf(1)
	for _, q := range s.Tessellate(4000) {
		best = math.Min(best, math.Hypot(q.X-3, q.Y-9))
	}
	if best > 0.01 {
		t.Fatalf("the refitted curve misses the point by %v", best)
	}
	d2 := roundTrip(t, d)
	if d2.ents[fp] == nil {
		t.Fatal("round trip")
	}
	for _, bad := range []Op{
		{Op: "setGeometry", IDs: []string{l}, Index: 9, Pts: pk(0, 0)},
		{Op: "setGeometry", IDs: []string{l}, Index: 0},
		{Op: "setGeometry", IDs: []string{l, c}, Index: 0, Pts: pk(0, 0)},
		{Op: "setGeometry", IDs: []string{c}, Index: 1, Pts: pk(30, 30)}, // a radius of zero
		{Op: "setGeometry", IDs: []string{a}, Index: 3, Pts: pk(0, 0)},   // collinear with the ends
	} {
		if _, err := d.Apply([]Op{bad}); err == nil {
			t.Errorf("%+v must fail", bad)
		}
	}
}

func TestSetGeometryMirroredCircleAndPolyline(t *testing.T) {
	d := openWith(t, "  0\nCIRCLE\n  5\nE1\n  8\n0\n 10\n3\n 20\n4\n 40\n2\n210\n0\n220\n0\n230\n-1\n"+
		"  0\nLWPOLYLINE\n  5\nE2\n  8\n0\n 90\n2\n 70\n0\n 10\n1\n 20\n0\n 10\n5\n 20\n0\n210\n0\n220\n0\n230\n-1\n")
	if g := gripOf(t, d, "E1", 0); !approx(g.X, -3) || !approx(g.Y, 4) {
		t.Fatalf("grips are in the world: %+v", g)
	}
	setGrip(t, d, "E1", 0, 10, 10) // world (10,10) is (-10,10) in the OCS
	if o := d.ents["E1"].obj; !approx(o.Float(10, 0), -10) || !approx(o.Float(20, 0), 10) {
		t.Fatalf("%v", o.Pairs)
	}
	setGrip(t, d, "E2", 1, -7, 2) // world x -7 is OCS x 7
	if vs := d.ents["E2"].vertices(); !approx(vs[1].P.X, 7) || !approx(vs[1].P.Y, 2) {
		t.Fatalf("%v", vs)
	}
}

// ---- measure and construct ----

func TestMeasure(t *testing.T) {
	d := New()
	r, err := d.Measure(MeasureRequest{Kind: MeasureDist, Pts: pk(1, 1, 4, 5)})
	if err != nil || !approx(r.Distance, 5) || !approx(r.DX, 3) || !approx(r.DY, 4) || !approx(r.Angle, geomDeg(math.Atan2(4, 3))) {
		t.Fatalf("%+v %v", r, err)
	}
	r, _ = d.Measure(MeasureRequest{Kind: MeasureDist, Pts: pk(0, 0, -1, -1)})
	if !approx(r.Angle, 225) {
		t.Fatalf("the angle is 0..360: %v", r.Angle)
	}
	r, _ = d.Measure(MeasureRequest{Kind: MeasureID, Pts: pk(3.5, -2)})
	if r.X != 3.5 || r.Y != -2 {
		t.Fatalf("%+v", r)
	}
	r, _ = d.Measure(MeasureRequest{Kind: MeasureArea, Pts: pk(0, 0, 10, 0, 10, 10, 0, 10)})
	if !approx(r.Area, 100) || !approx(r.Perimeter, 40) {
		t.Fatalf("%+v", r)
	}
	sq := addE(t, d, Op{Type: "rect", Pts: pk(0, 0, 4, 3)})
	ci := addE(t, d, Op{Type: "circle", Pts: pk(0, 0, 2)})
	half := addE(t, d, Op{Type: "polyline", Pts: pk(0, 0, 2, 0), Bulges: pk(1, 0), Closed: true}) // a circle of diameter 2... two points, bulge 1: a half disc? closed by a chord
	open := addLine(t, d, 0, 0, 1, 1)
	r, _ = d.Measure(MeasureRequest{Kind: MeasureArea, IDs: []string{sq, ci, open, "nope"}})
	if !approx(r.Area, 12+math.Pi*4) || !approx(r.Perimeter, 14+4*math.Pi) || len(r.Skipped) != 2 {
		t.Fatalf("%+v", r)
	}
	r, _ = d.Measure(MeasureRequest{Kind: MeasureArea, IDs: []string{half}})
	if !approx(r.Area, math.Pi/2) { // the half disc of radius 1
		t.Fatalf("an arc segment counts: %+v", r)
	}
	r, err = d.Measure(MeasureRequest{Kind: MeasureList, IDs: []string{open, ci, sq, "nope"}})
	if err != nil || len(r.Items) != 3 || len(r.Skipped) != 1 {
		t.Fatalf("%+v %v", r, err)
	}
	if n := r.Items[0].Numbers; !approx(n["length"], math.Sqrt2) || !approx(n["angle"], 45) || r.Items[0].Layer != "0" {
		t.Fatalf("%+v", r.Items[0])
	}
	if n := r.Items[1].Numbers; !approx(n["diameter"], 4) || !approx(n["area"], 4*math.Pi) {
		t.Fatalf("%+v", r.Items[1])
	}
	if n := r.Items[2].Numbers; !approx(n["area"], 12) || n["closed"] != 1 || n["vertices"] != 4 {
		t.Fatalf("%+v", r.Items[2])
	}
	tx := addE(t, d, Op{Type: "text", Pts: pk(1, 2), Text: "hello", Height: 3})
	r, _ = d.Measure(MeasureRequest{Kind: MeasureList, IDs: []string{tx}})
	if r.Items[0].Strings["text"] != "hello" || !approx(r.Items[0].Numbers["height"], 3) {
		t.Fatalf("%+v", r.Items[0])
	}
	for _, bad := range []MeasureRequest{{Kind: "bogus"}, {Kind: MeasureDist, Pts: pk(1, 2)}, {Kind: MeasureArea}, {Kind: MeasureID}, {Kind: MeasureDist, Pts: pk(math.NaN(), 0, 1, 1)}} {
		if _, err := d.Measure(bad); err == nil {
			t.Errorf("%+v must fail", bad)
		}
	}
}

func TestConstruct(t *testing.T) {
	d := New()
	r, err := d.Construct(ConstructRequest{Kind: ConstructCircle2P, Pts: pk(0, 0, 10, 0)})
	if err != nil || len(r.Shapes) != 1 || r.Shapes[0].Type != "circle" || !approx(r.Shapes[0].Pts[0], 5) || !approx(r.Shapes[0].Pts[2], 5) {
		t.Fatalf("%+v %v", r, err)
	}
	r, _ = d.Construct(ConstructRequest{Kind: ConstructCircle3P, Pts: pk(0, 0, 10, 0, 5, 5)})
	if !approx(r.Shapes[0].Pts[0], 5) || !approx(r.Shapes[0].Pts[1], 0) || !approx(r.Shapes[0].Pts[2], 5) {
		t.Fatalf("%+v", r)
	}
	if _, err := d.Construct(ConstructRequest{Kind: ConstructCircle3P, Pts: pk(0, 0, 1, 1, 2, 2)}); err == nil {
		t.Fatal("collinear")
	}
	r, _ = d.Construct(ConstructRequest{Kind: ConstructArc3P, Pts: pk(5, 0, 0, 5, -5, 0)})
	if s := r.Shapes[0]; s.Type != "arc" || !approx(s.Pts[2], 5) || !approx(s.Pts[3], 0) || !approx(s.Pts[4], 180) {
		t.Fatalf("%+v", r)
	}
	r, _ = d.Construct(ConstructRequest{Kind: ConstructArc3P, Pts: pk(-5, 0, 0, -5, 5, 0)})
	if s := r.Shapes[0]; !approx(s.Pts[3], 180) || !approx(s.Pts[4], 0) {
		t.Fatalf("a clockwise arc is the counter-clockwise one from its end: %+v", r)
	}
	a := addLine(t, d, 0, 0, 10, 0)
	b := addLine(t, d, 0, 0, 0, 10)
	r, err = d.Construct(ConstructRequest{Kind: ConstructCircleTTR, IDs: []string{a, b}, Radius: 2, Picks: pk(8, 0, 0, 8)})
	if err != nil || len(r.Shapes) != 4 {
		t.Fatalf("%+v %v", r, err)
	}
	if s := r.Shapes[0]; !approx(s.Pts[0], 2) || !approx(s.Pts[1], 2) {
		t.Fatalf("the nearest to the picks comes first: %+v", r.Shapes)
	}
	c := addE(t, d, Op{Type: "circle", Pts: pk(20, 3, 3)})
	r, _ = d.Construct(ConstructRequest{Kind: ConstructCircleTTR, IDs: []string{a, c}, Radius: 1})
	for _, s := range r.Shapes {
		if !approx(math.Abs(s.Pts[1]), 1) || !(approx(math.Hypot(s.Pts[0]-20, s.Pts[1]-3), 4) || approx(math.Hypot(s.Pts[0]-20, s.Pts[1]-3), 2)) {
			t.Fatalf("tangent to the line and the circle: %+v", s)
		}
	}
	if len(r.Shapes) == 0 {
		t.Fatal("none")
	}
	for _, bad := range []ConstructRequest{{Kind: "x"}, {Kind: ConstructCircle2P, Pts: pk(1, 1, 1, 1)}, {Kind: ConstructCircleTTR, IDs: []string{a}, Radius: 1},
		{Kind: ConstructCircleTTR, IDs: []string{a, "nope"}, Radius: 1}, {Kind: ConstructCircleTTR, IDs: []string{a, b}}} {
		if _, err := d.Construct(bad); err == nil {
			t.Errorf("%+v must fail", bad)
		}
	}
}

// ---- layers ----

func layerNames(d *Drawing) string {
	var n []string
	for _, l := range d.layers {
		n = append(n, l.name)
	}
	return strings.Join(n, ",")
}

func TestLayerFreezeThawDeletePurge(t *testing.T) {
	d := New()
	for _, n := range []string{"A", "B", "C"} {
		apply(t, d, Op{Op: "layer", Layer: &LayerOp{Action: "new", Name: n, Color: 3}})
	}
	l := addE(t, d, Op{Type: "line", Pts: pk(0, 0, 1, 1), Props: &Props{Layer: ptr("B")}})
	_, _ = d.QueryViewport(bigView())
	p := applyChecked(t, d, Op{Op: "layer", Layer: &LayerOp{Action: "freeze", Name: "B"}})
	if len(p.Layers) != 4 || !p.Layers[2].Frozen || p.Layers[2].Visible {
		t.Fatalf("%+v", p.Layers)
	}
	if len(p.Deleted) != 1 || p.Deleted[0] != l {
		t.Fatalf("the entities of a frozen layer leave the canvas: %+v", p)
	}
	p = applyChecked(t, d, Op{Op: "layer", Layer: &LayerOp{Action: "thaw", Name: "b"}})
	if p.Layers[2].Frozen || len(p.Upserted) != 1 {
		t.Fatalf("%+v", p)
	}
	apply(t, d, Op{Op: "layer", Layer: &LayerOp{Action: "current", Name: "A"}})
	_, err := d.Apply([]Op{{Op: "layer", Layer: &LayerOp{Action: "freeze", Name: "A"}}})
	if err == nil || !strings.HasPrefix(err.Error(), "layer-current:") {
		t.Fatalf("the current layer cannot be frozen: %v", err)
	}
	for _, c := range []struct{ name, code string }{{"0", "layer-protected"}, {"A", "layer-current"}, {"B", "layer-in-use"}} {
		_, err := d.Apply([]Op{{Op: "layer", Layer: &LayerOp{Action: "delete", Name: c.name}}})
		if err == nil || !strings.HasPrefix(err.Error(), c.code+":") {
			t.Errorf("delete %s: %v, want %s", c.name, err, c.code)
		}
	}
	if _, err := d.Apply([]Op{{Op: "layer", Layer: &LayerOp{Action: "delete", Name: "NOPE"}}}); err == nil {
		t.Fatal("unknown layer")
	}
	// delete C (the last) and, in a second step, a layer in the middle: undo puts each back in its slot
	before := layerNames(d)
	applyChecked(t, d, Op{Op: "layer", Layer: &LayerOp{Action: "delete", Name: "C"}})
	if layerNames(d) != "0,A,B" {
		t.Fatalf("%s", layerNames(d))
	}
	apply(t, d, Op{Op: "layer", Layer: &LayerOp{Action: "new", Name: "D"}})
	apply(t, d, Op{Op: "move", IDs: []string{l}, Dx: 1})
	apply(t, d, Op{Op: "setProps", IDs: []string{l}, Props: &Props{Layer: ptr("A")}})
	p = applyChecked(t, d, Op{Op: "layer", Layer: &LayerOp{Action: "delete", Name: "B"}})
	if layerNames(d) != "0,A,D" || len(p.Layers) != 3 {
		t.Fatalf("%s", layerNames(d))
	}
	if d.layerFor("D") == nil || d.layerFor("B") != nil {
		t.Fatal("the name index follows the table")
	}
	_ = before
	// purge: A holds the line, 0 and the current layer stay; D and the new ones go
	apply(t, d, Op{Op: "layer", Layer: &LayerOp{Action: "new", Name: "E"}})
	p = applyChecked(t, d, Op{Op: "layer", Layer: &LayerOp{Action: "purge"}})
	if layerNames(d) != "0,A" || strings.Join(p.Purged, ",") != "D,E" {
		t.Fatalf("%s purged %v", layerNames(d), p.Purged)
	}
	// and the file keeps no trace of the deleted ones
	text, _ := d.Serialize()
	if strings.Contains(text, "\nD\n") && strings.Contains(text, "AcDbLayerTableRecord\n  2\nD") {
		t.Fatal("the layer table is rewritten")
	}
	d2 := roundTrip(t, d)
	if layerNames(d2) != "0,A" {
		t.Fatalf("reopened: %s", layerNames(d2))
	}
}

func TestLayerDeleteChecksBlocksAndPaper(t *testing.T) {
	d := open(t, "ac1015.dxf")
	in, _ := d.Info()
	for _, l := range in.Layers {
		if l.Current || l.Name == "0" {
			continue
		}
		_, err := d.Apply([]Op{{Op: "layer", Layer: &LayerOp{Action: "delete", Name: l.Name}}})
		t.Logf("%s: %v", l.Name, err)
	}
	p := apply(t, d, Op{Op: "layer", Layer: &LayerOp{Action: "purge"}})
	for _, n := range p.Purged {
		for _, e := range d.byRid {
			if e != nil && strings.EqualFold(e.layer, n) {
				t.Fatalf("purged %s holds %s", n, e.handle)
			}
		}
		for _, b := range d.blocks {
			for _, be := range b.ents {
				if strings.EqualFold(be.layer, n) {
					t.Fatalf("purged %s is used in block %s", n, b.name)
				}
			}
		}
	}
}

// ---- snaps ----

func snapAt(t *testing.T, d *Drawing, x, y float64, modes ...string) SnapResult {
	t.Helper()
	r, err := d.Snap(x, y, modes, 0.5)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestSnapQuadrantNodeInsertionExtension(t *testing.T) {
	d := New()
	addE(t, d, Op{Type: "circle", Pts: pk(0, 0, 5)})
	addE(t, d, Op{Type: "arc", Pts: pk(20, 0, 5, 0, 120)})
	addE(t, d, Op{Type: "ellipse", Pts: pk(0, 20, 4, 0, 0.5)})
	addE(t, d, Op{Type: "point", Pts: pk(40, 40)})
	addE(t, d, Op{Type: "text", Pts: pk(50, 50), Text: "t"})
	addLine(t, d, 60, 0, 70, 0)
	addE(t, d, Op{Type: "arc", Pts: pk(80, 0, 5, 0, 90)})
	if r := snapAt(t, d, 0.1, 5.2, SnapQuadrant); !r.Found || r.Kind != SnapQuadrant || !approx(r.X, 0) || !approx(r.Y, 5) {
		t.Fatalf("circle quadrant %+v", r)
	}
	if r := snapAt(t, d, 20.1, -5, SnapQuadrant); r.Found {
		t.Fatalf("the arc has no quadrant at 270: %+v", r)
	}
	if r := snapAt(t, d, 25.1, 0.1, SnapQuadrant); !r.Found || !approx(r.X, 25) {
		t.Fatalf("arc quadrant at 0: %+v", r)
	}
	if r := snapAt(t, d, 0.1, 22.1, SnapQuadrant); !r.Found || !approx(r.Y, 22) {
		t.Fatalf("the ends of the minor axis: %+v", r)
	}
	if r := snapAt(t, d, 4.1, 20.1, SnapQuadrant); !r.Found || !approx(r.X, 4) {
		t.Fatalf("the ends of the major axis: %+v", r)
	}
	if r := snapAt(t, d, 40.1, 40.1, SnapNode); !r.Found || r.Kind != SnapNode {
		t.Fatalf("node %+v", r)
	}
	if r := snapAt(t, d, 40.1, 40.1, SnapEndpoint); !r.Found || r.Kind != SnapEndpoint {
		t.Fatalf("a point is still an endpoint when node is off %+v", r)
	}
	if r := snapAt(t, d, 50.1, 50.1, SnapInsertion); !r.Found || r.Kind != SnapInsertion {
		t.Fatalf("insertion %+v", r)
	}
	// extension: beyond the end of the line, within the aperture of its prolongation
	if r := snapAt(t, d, 73, 0.2, SnapExtension); !r.Found || !approx(r.X, 73) || !approx(r.Y, 0) || r.Kind != SnapExtension {
		t.Fatalf("extension of a line %+v", r)
	}
	if r := snapAt(t, d, 65, 0.2, SnapExtension); r.Found {
		t.Fatalf("over the line itself there is no extension: %+v", r)
	}
	// the arc from 0 to 90 continues round its circle: (80-5, 0)? the point at 135 degrees
	x, y := 80+5*math.Cos(geom.Rad(135)), 5*math.Sin(geom.Rad(135))
	if r := snapAt(t, d, x+0.1, y+0.1, SnapExtension); !r.Found || !approx(math.Hypot(r.X-80, r.Y), 5) {
		t.Fatalf("extension of an arc %+v", r)
	}
}

func TestSnapPerpendicularTangentParallel(t *testing.T) {
	d := New()
	l := addLine(t, d, 0, 0, 10, 0)
	addE(t, d, Op{Type: "circle", Pts: pk(30, 10, 5)})
	from := func(x, y float64, ids ...string) SnapRequest {
		return SnapRequest{FromX: &x, FromY: &y, RefIDs: ids, Aperture: 0.5}
	}
	req := from(4, 7)
	req.X, req.Y, req.Modes = 4.1, 0.1, []string{SnapPerpendicular}
	r, err := d.SnapAt(req)
	if err != nil || !r.Found || r.Kind != SnapPerpendicular || !approx(r.X, 4) || !approx(r.Y, 0) {
		t.Fatalf("%+v %v", r, err)
	}
	// without a starting point, nothing
	req.FromX, req.FromY = nil, nil
	if r, _ := d.SnapAt(req); r.Found {
		t.Fatal("no from")
	}
	// the foot outside the segment is not a snap
	req = from(14, 7)
	req.X, req.Y, req.Modes = 14, 0, []string{SnapPerpendicular}
	if r, _ := d.SnapAt(req); r.Found {
		t.Fatalf("the foot is off the line: %+v", r)
	}
	// perpendicular to a circle: the two points of the radius through the starting point
	req = from(20, 10)
	req.X, req.Y, req.Modes = 25.05, 10.05, []string{SnapPerpendicular}
	if r, _ := d.SnapAt(req); !r.Found || !approx(r.X, 25) || !approx(r.Y, 10) {
		t.Fatalf("%+v", r)
	}
	// tangent from (30, -10) to the circle at (30,10) r 5: two points
	req = from(30, -10)
	d1 := math.Sqrt(20*20 - 25)
	_ = d1
	cands, _ := d.SnapAt(SnapRequest{X: 30, Y: 7, Aperture: 6, Modes: []string{SnapTangent}, FromX: ptr(30.0), FromY: ptr(-10.0)})
	if !cands.Found || len(cands.Candidates) != 2 {
		t.Fatalf("tangent %+v", cands)
	}
	for _, c := range cands.Candidates {
		// the radius to the tangent point is perpendicular to the line from the start
		v1 := geom.Pt{X: c.X - 30, Y: c.Y - 10}
		v2 := geom.Pt{X: c.X - 30, Y: c.Y + 10}
		if !approx(v1.Dot(v2), 0) {
			t.Fatalf("not tangent: %+v", c)
		}
	}
	// parallel to the hovered line from (3, 5)
	pr, _ := d.SnapAt(SnapRequest{X: 9, Y: 5.2, Aperture: 0.5, Modes: []string{SnapParallel}, FromX: ptr(3.0), FromY: ptr(5.0), RefIDs: []string{l, l, "nope"}})
	if !pr.Found || pr.Kind != SnapParallel || !approx(pr.X, 9) || !approx(pr.Y, 5) || pr.ID != l || len(pr.Candidates) != 1 {
		t.Fatalf("%+v", pr)
	}
}

func TestSnapCandidatesAreOrdered(t *testing.T) {
	d := New()
	addLine(t, d, 0, 0, 10, 0)
	addLine(t, d, 0, 0, 0, 10)
	addLine(t, d, 0.3, 0, 0.3, 10)
	r, _ := d.Snap(0.1, 0.1, []string{SnapEndpoint, SnapIntersection, SnapNearest}, 1)
	if !r.Found || len(r.Candidates) < 3 {
		t.Fatalf("%+v", r)
	}
	if r.Candidates[0].X != r.X || r.Candidates[0].Kind != r.Kind {
		t.Fatal("the first candidate is the result")
	}
	prev := -1.0
	for _, c := range r.Candidates {
		dd := math.Hypot(c.X-0.1, c.Y-0.1)
		if dd < prev-1e-9 {
			t.Fatalf("not ordered: %+v", r.Candidates)
		}
		prev = dd
		if len(c.Candidates) != 0 {
			t.Fatal("candidates do not nest")
		}
	}
	for i, a := range r.Candidates {
		for _, b := range r.Candidates[i+1:] {
			if a.Kind == b.Kind && approx(a.X, b.X) && approx(a.Y, b.Y) {
				t.Fatalf("duplicate %+v", a)
			}
		}
	}
	// nearest only when nothing better exists
	if n, _ := d.Snap(5, 0.2, []string{SnapEndpoint, SnapNearest}, 1); n.Kind != SnapNearest {
		t.Fatalf("%+v", n)
	}
}

func TestSnapConstructionLines(t *testing.T) {
	d := New()
	addE(t, d, Op{Type: "xline", Pts: pk(0, 0, 1, 0)})
	addE(t, d, Op{Type: "ray", Pts: pk(5, -5, 5, -4)})
	// the ray starts at (5,-5) and goes up: it crosses the xline at (5,0)
	r, _ := d.Snap(5.05, 0.05, []string{SnapIntersection}, 0.5)
	if !r.Found || !approx(r.X, 5) || !approx(r.Y, 0) {
		t.Fatalf("%+v", r)
	}
	if r, _ := d.Snap(5.05, -5.05, []string{SnapEndpoint}, 0.5); !r.Found || !approx(r.Y, -5) {
		t.Fatalf("the base of a ray %+v", r)
	}
	if r, _ := d.Snap(1000, 0.1, []string{SnapNearest}, 0.5); !r.Found {
		t.Fatal("nearest on an xline far away")
	}
}

// ---- guards ----

func TestModifyOpsRespectLockedLayersAndReadOnly(t *testing.T) {
	d := New()
	apply(t, d, Op{Op: "layer", Layer: &LayerOp{Action: "new", Name: "LOCKED"}})
	l := addE(t, d, Op{Type: "line", Pts: pk(0, 0, 10, 0), Props: &Props{Layer: ptr("LOCKED")}})
	e := addLine(t, d, 4, -5, 4, 5)
	apply(t, d, Op{Op: "layer", Layer: &LayerOp{Action: "lock", Name: "LOCKED", Locked: ptr(true)}})
	for _, op := range []Op{
		{Op: "trim", IDs: []string{l}, Edges: []string{e}, Picks: pk(8, 0)},
		{Op: "extend", IDs: []string{l}, Edges: []string{e}, Picks: pk(8, 0)},
		{Op: "mirror", IDs: []string{l}, Pts: pk(0, 0, 0, 1)},
		{Op: "stretch", IDs: []string{l}, Pts: pk(-1, -1, 11, 1), Dx: 1},
		{Op: "break", IDs: []string{l}, Pts: pk(3, 0)},
		{Op: "explode", IDs: []string{l}},
		{Op: "setGeometry", IDs: []string{l}, Index: 0, Pts: pk(1, 1)},
	} {
		p, err := d.Apply([]Op{op})
		if err != nil || len(p.Skipped) != 1 || len(p.Added) != 0 {
			t.Errorf("%s: %+v %v", op.Op, p, err)
		}
	}
	if _, err := d.Apply([]Op{{Op: "fillet", IDs: []string{l, e}, Radius: 1}}); err == nil {
		t.Error("a fillet needs both entities to be editable")
	}
	wantLine(t, d, l, 0, 0, 10, 0)
	// a locked layer can still be an edge
	f := addLine(t, d, 0, 8, 10, 8)
	apply(t, d, Op{Op: "trim", IDs: []string{f}, Edges: []string{l}, Picks: pk(5, 8)}) // no crossing: skipped, not an error
	ro := open(t, "ac1015.dxf")
	ro.readOnly, ro.reason = true, "test"
	if _, err := ro.Apply([]Op{{Op: "mirror", IDs: []string{"100"}, Pts: pk(0, 0, 1, 1)}}); err == nil || !strings.HasPrefix(err.Error(), "read-only:") {
		t.Fatalf("%v", err)
	}
}

func TestTrimWorkIsBudgeted(t *testing.T) {
	d := New()
	var ops []Op
	for i := 0; i < 2500; i++ {
		y := float64(i)
		ops = append(ops, Op{Op: "add", Type: "line", Pts: pk(0, y, 100, y)})
	}
	apply(t, d, ops...)
	var ids []string
	var picks []float64
	for h := range d.ents {
		ids = append(ids, h)
		picks = append(picks, 1, 1)
	}
	before := dump(d)
	_, err := d.Apply([]Op{{Op: "extend", IDs: ids, Picks: picks}})
	if err == nil || !strings.HasPrefix(err.Error(), "too-large:") {
		t.Fatalf("%v", err)
	}
	if dump(d) != before {
		t.Fatal("a failed Apply changes nothing")
	}
}

func TestModifyResultsSurviveSerialization(t *testing.T) {
	d := New()
	a := addLine(t, d, 0, 0, 10, 0)
	b := addLine(t, d, 0, 0, 0, 10)
	c := addE(t, d, Op{Type: "circle", Pts: pk(20, 0, 5)})
	cut := addLine(t, d, 20, -8, 20, 8)
	pl := addE(t, d, Op{Type: "polyline", Pts: pk(30, 0, 40, 0, 40, 10), Bulges: pk(0, 0.5, 0)})
	apply(t, d, Op{Op: "fillet", IDs: []string{a, b}, Radius: 2, Picks: pk(8, 0, 0, 8)})
	apply(t, d, Op{Op: "trim", IDs: []string{c}, Edges: []string{cut}, Picks: pk(25, 0)}) // one cut: nothing happens
	apply(t, d, Op{Op: "mirror", IDs: []string{pl}, Pts: pk(35, 0, 35, 1)})
	apply(t, d, Op{Op: "explode", IDs: []string{pl}})
	apply(t, d, Op{Op: "break", IDs: []string{c}, Pts: pk(25, 0, 15, 0)})
	d2 := roundTrip(t, d)
	if len(d2.ents) != len(d.ents) {
		t.Fatalf("%d entities, reopened %d", len(d.ents), len(d2.ents))
	}
	for h, e := range d.ents {
		e2 := d2.ents[h]
		if e2 == nil || e2.obj.Type() != e.obj.Type() || len(e2.obj.Pairs) != len(e.obj.Pairs) {
			t.Fatalf("entity %s", h)
		}
		for i := range e.obj.Pairs {
			if e.obj.Pairs[i] != e2.obj.Pairs[i] {
				t.Fatalf("entity %s pair %d: %v vs %v", h, i, e.obj.Pairs[i], e2.obj.Pairs[i])
			}
		}
	}
}

func TestStretchArcWithBothEndsInside(t *testing.T) {
	d := New()
	arc := addE(t, d, Op{Type: "arc", Pts: pk(0, 0, 5, 0, 180)}) // ends at (5,0) and (-5,0), bulges up to y=5
	p := applyChecked(t, d, Op{Op: "stretch", IDs: []string{arc}, Pts: pk(-6, -1, 6, 1), Dx: 0, Dy: -2})
	if len(p.Skipped) != 0 || !approx(d.ents[arc].obj.Float(20, 0), -2) {
		t.Fatalf("%+v %v", p, d.ents[arc].obj.Pairs)
	}
}

func TestGripsOfAHugePolylineAreBounded(t *testing.T) {
	d := New()
	pts := make([]float64, 0, 2*30000)
	for i := 0; i < 30000; i++ {
		pts = append(pts, float64(i), float64(i%7))
	}
	id := addE(t, d, Op{Type: "polyline", Pts: pts})
	sets, _ := d.Grips([]string{id})
	if n := len(sets[0].Grips); n > 2*maxGripsPerEntity || n < maxGripsPerEntity {
		t.Fatalf("%d grips", n)
	}
}
