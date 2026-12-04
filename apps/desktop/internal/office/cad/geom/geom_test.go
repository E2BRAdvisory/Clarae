package geom

import (
	"math"
	"math/rand"
	"testing"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func nearPt(a, b Pt) bool { return near(a.X, b.X) && near(a.Y, b.Y) }

func TestBulgeRoundTrip(t *testing.T) {
	// a half circle: p0=(0,0) p1=(2,0) bulge 1, counter-clockwise: the arc runs below the chord
	a, cw, ok := BulgeArc(Pt{0, 0}, Pt{2, 0}, 1)
	if !ok || cw || !near(a.R, 1) || !nearPt(a.C, Pt{1, 0}) || !near(a.Sweep(), math.Pi) {
		t.Fatalf("%+v %v %v", a, cw, ok)
	}
	if !nearPt(a.Mid(), Pt{1, -1}) {
		t.Fatalf("a positive bulge goes to the right of the chord: %+v", a.Mid())
	}
	// negative bulge: the mirror image
	a, cw, _ = BulgeArc(Pt{0, 0}, Pt{2, 0}, -1)
	if !cw || !nearPt(a.Mid(), Pt{1, 1}) {
		t.Fatalf("%+v %v", a, cw)
	}
	for _, b := range []float64{0.1, 0.5, 1, 2.5, -0.3, -4} {
		a, cw, ok := BulgeArc(Pt{1, 2}, Pt{4, 6}, b)
		if !ok {
			t.Fatal(b)
		}
		if got := a.Bulge(cw); !near(got, b) {
			t.Errorf("bulge %v -> %v", b, got)
		}
		s, e := a.Start(), a.End()
		if cw {
			s, e = e, s
		}
		if !nearPt(s, Pt{1, 2}) || !nearPt(e, Pt{4, 6}) {
			t.Errorf("bulge %v ends %v %v", b, s, e)
		}
	}
	if _, _, ok := BulgeArc(Pt{0, 0}, Pt{0, 0}, 1); ok {
		t.Fatal("coincident points")
	}
	if _, _, ok := BulgeArc(Pt{0, 0}, Pt{1, 0}, math.NaN()); ok {
		t.Fatal("NaN bulge")
	}
}

func TestArcBBoxAndContains(t *testing.T) {
	a := Arc{Pt{0, 0}, 2, 0, math.Pi / 2}
	b := a.BBox()
	if !near(b.MinX, 0) || !near(b.MaxX, 2) || !near(b.MinY, 0) || !near(b.MaxY, 2) {
		t.Fatalf("%+v", b)
	}
	a = Arc{Pt{0, 0}, 1, 3 * math.Pi / 2, math.Pi / 2} // wraps through 0
	if !a.Contains(0) || a.Contains(math.Pi) || !near(a.Sweep(), math.Pi) {
		t.Fatal("wrapping arc")
	}
	if !near(a.BBox().MaxX, 1) || !near(a.BBox().MinX, 0) {
		t.Fatalf("%+v", a.BBox())
	}
	if !Circle(Pt{1, 1}, 1).IsFull() || (Arc{Pt{}, 1, 1, 1}).Sweep() != 2*math.Pi {
		t.Fatal("full")
	}
}

func TestTessellateStaysWithinTolerance(t *testing.T) {
	a := Arc{Pt{3, 4}, 50, 0.2, 2.5}
	for _, tol := range []float64{1, 0.1, 0.001} {
		pts := a.Tessellate(tol)
		for i := 0; i+1 < len(pts); i++ {
			mid := pts[i].Mid(pts[i+1])
			if sag := a.R - mid.Dist(a.C); sag > tol*1.0001 {
				t.Fatalf("tol %v: sagitta %v", tol, sag)
			}
		}
		if !nearPt(pts[0], a.Start()) || !nearPt(pts[len(pts)-1], a.End()) {
			t.Fatal("ends")
		}
	}
	if ArcSegments(0, 1, 1) != 2 || ArcSegments(1, 1, 0) != 2 || ArcSegments(1e9, 6, 1e-9) != 1024 {
		t.Fatal("degenerate input must be bounded")
	}
}

func TestEllipse(t *testing.T) {
	e := Ellipse{C: Pt{1, 1}, Major: Pt{4, 0}, Ratio: 0.5, T0: 0, T1: 2 * math.Pi}
	b := e.BBox()
	if !near(b.MinX, -3) || !near(b.MaxX, 5) || !near(b.MinY, -1) || !near(b.MaxY, 3) {
		t.Fatalf("%+v", b)
	}
	if !nearPt(e.At(math.Pi/2), Pt{1, 3}) {
		t.Fatal("At")
	}
	rot := Ellipse{C: Pt{}, Major: Pt{0, 2}, Ratio: 0.5, T0: 0, T1: math.Pi}
	b = rot.BBox()
	if !near(b.MaxY, 2) || !near(b.MinY, -2) || !near(b.MinX, -1) || !near(b.MaxX, 0) {
		t.Fatalf("%+v", b)
	}
	// a similarity keeps the ellipse; a mirror reverses the parameters
	m := Rotate(math.Pi/2, Pt{})
	te, ok := rot.Transform(m)
	if !ok || !nearPt(te.At(0), m.Apply(rot.At(0))) || !nearPt(te.At(1), m.Apply(rot.At(1))) {
		t.Fatal("rotate")
	}
	mir := Affine{-1, 0, 0, 1, 0, 0}
	te, ok = rot.Transform(mir)
	if !ok {
		t.Fatal("mirror")
	}
	for _, p := range rot.Tessellate(0.01) {
		q := mir.Apply(p)
		found := false
		for _, r := range te.Tessellate(0.001) {
			if r.Dist(q) < 0.05 {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("mirrored point %v is not on the transformed ellipse", q)
		}
	}
	if _, ok := rot.Transform(Affine{2, 0, 0, 1, 0, 0}); ok {
		t.Fatal("a non-uniform scale is not a similarity")
	}
}

func TestSpline(t *testing.T) {
	// a quadratic Bezier as NURBS: midpoint is (P0 + 2 P1 + P2) / 4
	s := &Spline{Degree: 2, Knots: []float64{0, 0, 0, 1, 1, 1}, Ctrl: []Pt{{0, 0}, {1, 2}, {2, 0}}}
	if !s.Valid() {
		t.Fatal("valid")
	}
	if !nearPt(s.Eval(0.5), Pt{1, 1}) || !nearPt(s.Eval(0), Pt{0, 0}) || !nearPt(s.Eval(1), Pt{2, 0}) {
		t.Fatalf("%v", s.Eval(0.5))
	}
	// a rational quadratic with weight sqrt(2)/2 is a quarter circle
	w := math.Sqrt2 / 2
	q := &Spline{Degree: 2, Knots: []float64{0, 0, 0, 1, 1, 1}, Ctrl: []Pt{{1, 0}, {1, 1}, {0, 1}}, Weights: []float64{1, w, 1}}
	for _, u := range []float64{0, 0.2, 0.5, 0.9, 1} {
		if p := q.Eval(u); !near(p.Len(), 1) {
			t.Fatalf("u=%v |p|=%v", u, p.Len())
		}
	}
	// clamped outside the domain
	if !nearPt(s.Eval(-5), Pt{0, 0}) || !nearPt(s.Eval(9), Pt{2, 0}) {
		t.Fatal("clamp")
	}
	if len(s.Tessellate(1)) != 3 || len(s.Tessellate(1e9)) != 4097 {
		t.Fatal("sample count bounds")
	}
	// a cubic with a repeated interior knot
	c := &Spline{Degree: 3, Knots: []float64{0, 0, 0, 0, 1, 2, 2, 2, 2}, Ctrl: []Pt{{0, 0}, {1, 1}, {2, 0}, {3, 1}, {4, 0}}}
	if !c.Valid() || !nearPt(c.Eval(2), Pt{4, 0}) {
		t.Fatal("cubic")
	}
	for _, bad := range []*Spline{
		{Degree: 0},
		{Degree: 3, Knots: []float64{0, 1}, Ctrl: []Pt{{}, {}}},
		{Degree: 2, Knots: []float64{0, 0, 0, 1, 0.5, 1}, Ctrl: []Pt{{}, {}, {}}},
		{Degree: 2, Knots: []float64{0, 0, 0, 1, 1, 1}, Ctrl: []Pt{{}, {}, {}}, Weights: []float64{1}},
		{Degree: 2, Knots: []float64{1, 1, 1, 1, 1, 1}, Ctrl: []Pt{{}, {}, {}}},
		{Degree: 99, Knots: make([]float64, 103), Ctrl: make([]Pt, 100)},
	} {
		if bad.Valid() {
			t.Errorf("%+v must be invalid", bad)
		}
	}
}

func TestIntersections(t *testing.T) {
	p := Intersect(SegCurve(Pt{0, 0}, Pt{2, 2}), SegCurve(Pt{0, 2}, Pt{2, 0}), false, false)
	if len(p) != 1 || !nearPt(p[0], Pt{1, 1}) {
		t.Fatal(p)
	}
	if len(Intersect(SegCurve(Pt{0, 0}, Pt{1, 0}), SegCurve(Pt{2, -1}, Pt{2, 1}), false, false)) != 0 {
		t.Fatal("segments that do not reach")
	}
	if p := Intersect(SegCurve(Pt{0, 0}, Pt{1, 0}), SegCurve(Pt{2, -1}, Pt{2, 1}), true, false); len(p) != 1 || !nearPt(p[0], Pt{2, 0}) {
		t.Fatal("extended", p)
	}
	if len(Intersect(SegCurve(Pt{0, 0}, Pt{1, 0}), SegCurve(Pt{0, 1}, Pt{1, 1}), true, true)) != 0 {
		t.Fatal("parallel")
	}
	c := ArcCurve(Circle(Pt{0, 0}, 1))
	if p := Intersect(SegCurve(Pt{-2, 0}, Pt{2, 0}), c, false, false); len(p) != 2 {
		t.Fatal("line through a circle", p)
	}
	if p := Intersect(SegCurve(Pt{-2, 1}, Pt{2, 1}), c, false, false); len(p) != 1 || !nearPt(p[0], Pt{0, 1}) {
		t.Fatal("tangent", p)
	}
	if len(Intersect(SegCurve(Pt{-2, 1.5}, Pt{2, 1.5}), c, false, false)) != 0 {
		t.Fatal("miss")
	}
	half := ArcCurve(Arc{Pt{0, 0}, 1, 0, math.Pi}) // upper half
	if p := Intersect(SegCurve(Pt{-2, 0.5}, Pt{2, 0.5}), half, false, false); len(p) != 2 {
		t.Fatal("upper half", p)
	}
	if p := Intersect(SegCurve(Pt{-2, -0.5}, Pt{2, -0.5}), half, false, false); len(p) != 0 {
		t.Fatal("the arc does not cover the lower half", p)
	}
	if p := Intersect(SegCurve(Pt{-2, -0.5}, Pt{2, -0.5}), half, false, true); len(p) != 2 {
		t.Fatal("extended arc", p)
	}
	if p := Intersect(c, ArcCurve(Circle(Pt{1, 0}, 1)), false, false); len(p) != 2 || !near(p[0].X, 0.5) {
		t.Fatal("two circles", p)
	}
	if len(Intersect(c, ArcCurve(Circle(Pt{5, 0}, 1)), false, false)) != 0 || len(Intersect(c, ArcCurve(Circle(Pt{0, 0}, 2)), false, false)) != 0 {
		t.Fatal("disjoint or concentric")
	}
	if p := Intersect(c, ArcCurve(Circle(Pt{2, 0}, 1)), false, false); len(p) != 1 || !nearPt(p[0], Pt{1, 0}) {
		t.Fatal("tangent circles", p)
	}
}

func TestDistances(t *testing.T) {
	if d, q := DistPtSeg(Pt{1, 1}, Pt{0, 0}, Pt{2, 0}); !near(d, 1) || !nearPt(q, Pt{1, 0}) {
		t.Fatal(d, q)
	}
	if d, _ := DistPtSeg(Pt{5, 0}, Pt{0, 0}, Pt{2, 0}); !near(d, 3) {
		t.Fatal(d)
	}
	if d, _ := DistPtSeg(Pt{1, 1}, Pt{0, 0}, Pt{0, 0}); !near(d, math.Sqrt2) {
		t.Fatal("degenerate segment", d)
	}
	a := Arc{Pt{}, 2, 0, math.Pi / 2}
	if d, q := DistPtArc(Pt{3, 3}, a); !near(d, 3*math.Sqrt2-2) || !nearPt(q, Polar(Pt{}, 2, math.Pi/4)) {
		t.Fatal(d, q)
	}
	if d, q := DistPtArc(Pt{-1, -1}, a); !near(d, math.Sqrt2*0+Pt{-1, -1}.Dist(Pt{2, 0})) && !nearPt(q, Pt{2, 0}) && !nearPt(q, Pt{0, 2}) {
		t.Fatal("outside the sweep", d, q)
	}
	if d, _ := DistPtArc(Pt{}, Circle(Pt{}, 3)); !near(d, 3) {
		t.Fatal("centre of a circle")
	}
	if !near(DistPtPolyline(Pt{1, 1}, []Pt{{0, 0}, {2, 0}, {2, 2}}, false), 1) || !near(DistPtPolyline(Pt{1, 1}, []Pt{{0, 0}, {2, 0}, {2, 2}}, true), 0) {
		t.Fatal("polyline")
	}
}

func TestTransforms(t *testing.T) {
	m := Rotate(math.Pi/2, Pt{1, 1})
	if !nearPt(m.Apply(Pt{2, 1}), Pt{1, 2}) {
		t.Fatal("rotate about a point")
	}
	s := ScaleAbout(2, 2, Pt{1, 1})
	if !nearPt(s.Apply(Pt{2, 2}), Pt{3, 3}) || !s.IsSimilarity() || !near(s.ScaleFactor(), 2) {
		t.Fatal("scale")
	}
	c := Translate(1, 0).Then(Rotate(math.Pi/2, Pt{}))
	if !nearPt(c.Apply(Pt{0, 0}), Pt{0, 1}) {
		t.Fatal("Then applies the receiver first")
	}
	if (Affine{1, 0, 0, 2, 0, 0}).IsSimilarity() || (Affine{}).IsSimilarity() {
		t.Fatal("non-uniform")
	}
	if !(Affine{-1, 0, 0, 1, 0, 0}).IsSimilarity() || (Affine{-1, 0, 0, 1, 0, 0}).Det() >= 0 {
		t.Fatal("mirror")
	}
	arc, ok := (Arc{Pt{0, 0}, 1, 0, math.Pi / 2}).Transform(Affine{-1, 0, 0, 1, 0, 0})
	if !ok || !nearPt(arc.Start(), Pt{0, 1}) || !nearPt(arc.End(), Pt{-1, 0}) {
		t.Fatalf("mirrored arc %+v", arc)
	}
	b := Rotate(math.Pi/4, Pt{}).BoxOfBox(BoxOf(Pt{0, 0}, Pt{1, 1}))
	if !near(b.MaxX, math.Sqrt2/2) {
		t.Fatal(b)
	}
}

func TestBoxes(t *testing.T) {
	e := EmptyBox()
	if !e.Empty() || e.Width() != 0 || e.Intersects(BoxOf(Pt{})) || e.Finite() {
		t.Fatal("empty")
	}
	b := BoxOf(Pt{0, 0}, Pt{2, 2})
	if !b.Intersects(BoxOf(Pt{2, 2}, Pt{3, 3})) || b.Intersects(BoxOf(Pt{3, 3}, Pt{4, 4})) || !b.ContainsBox(BoxOf(Pt{1, 1})) || !b.Union(e).ContainsBox(b) || !e.Union(b).ContainsBox(b) {
		t.Fatal("ops")
	}
	if !b.Expand(1).ContainsPt(Pt{-1, 3}) || !b.Finite() || b.Center() != (Pt{1, 1}) {
		t.Fatal("expand")
	}
	if math.Abs(NormAngle(-1)-(2*math.Pi-1)) > 1e-12 || NormAngle(math.NaN()) != 0 || NormAngle(2*math.Pi) != 0 {
		t.Fatal("NormAngle")
	}
}

func TestOffsetPolyline(t *testing.T) {
	// an open L: offset to the left of travel by 1
	v := []Vertex{{Pt{0, 0}, 0}, {Pt{10, 0}, 0}, {Pt{10, 10}, 0}}
	out, ok := OffsetPolyline(v, false, 1, true)
	if !ok || len(out) != 3 || !nearPt(out[0].P, Pt{0, 1}) || !nearPt(out[1].P, Pt{9, 1}) || !nearPt(out[2].P, Pt{9, 10}) {
		t.Fatalf("%+v", out)
	}
	out, _ = OffsetPolyline(v, false, 1, false) // outside corner: mitre
	if !nearPt(out[0].P, Pt{0, -1}) || !nearPt(out[1].P, Pt{11, -1}) || !nearPt(out[2].P, Pt{11, 10}) {
		t.Fatalf("%+v", out)
	}
	// a closed square, ccw: left is inside
	sq := []Vertex{{Pt{0, 0}, 0}, {Pt{4, 0}, 0}, {Pt{4, 4}, 0}, {Pt{0, 4}, 0}}
	in, ok := OffsetPolyline(sq, true, 1, true)
	if !ok || len(in) != 4 || !nearPt(in[0].P, Pt{1, 1}) || !nearPt(in[2].P, Pt{3, 3}) {
		t.Fatalf("%+v", in)
	}
	// a bulge: a semicircle chord (0,0)-(2,0), bulge 1 (runs below), offset left = towards the centre side
	arc := []Vertex{{Pt{0, 0}, 1}, {Pt{2, 0}, 0}}
	o2, ok := OffsetPolyline(arc, false, 0.5, true)
	if !ok || len(o2) != 2 {
		t.Fatal(o2)
	}
	a, _, ok := BulgeArc(o2[0].P, o2[1].P, o2[0].Bulge)
	if !ok || !near(a.R, 0.5) || !nearPt(a.C, Pt{1, 0}) {
		t.Fatalf("offset arc %+v", a)
	}
	if _, ok := OffsetPolyline(arc, false, 1.5, true); ok {
		t.Fatal("an arc that collapses has no offset")
	}
	// repeated points and degenerate input
	if _, ok := OffsetPolyline([]Vertex{{Pt{0, 0}, 0}, {Pt{0, 0}, 0}}, false, 1, true); ok {
		t.Fatal("no length")
	}
	if _, ok := OffsetPolyline(nil, true, 1, true); ok {
		t.Fatal("empty")
	}
	// collinear vertices
	line, ok := OffsetPolyline([]Vertex{{Pt{0, 0}, 0}, {Pt{1, 0}, 0}, {Pt{2, 0}, 0}}, false, 1, true)
	if !ok || len(line) != 3 || !nearPt(line[1].P, Pt{1, 1}) {
		t.Fatalf("%+v", line)
	}
}

func TestPointInRing(t *testing.T) {
	r := []Pt{{0, 0}, {4, 0}, {4, 4}, {0, 4}}
	if !PointInRing(Pt{2, 2}, r) || PointInRing(Pt{5, 2}, r) {
		t.Fatal("ring")
	}
	if !SideOfLine(Pt{0, 0}, Pt{1, 0}, Pt{0, 1}) || SideOfLine(Pt{0, 0}, Pt{1, 0}, Pt{0, -1}) {
		t.Fatal("side")
	}
}

func TestRandomIntersectionsLieOnBothCurves(t *testing.T) {
	rng := rand.New(rand.NewSource(1)) //nolint:gosec // deterministic test data
	for i := 0; i < 2000; i++ {
		mk := func() Curve {
			c := Pt{rng.Float64()*10 - 5, rng.Float64()*10 - 5}
			if rng.Intn(2) == 0 {
				return SegCurve(c, Pt{rng.Float64()*10 - 5, rng.Float64()*10 - 5})
			}
			a0 := rng.Float64() * 2 * math.Pi
			return ArcCurve(Arc{c, rng.Float64()*4 + 0.1, a0, a0 + rng.Float64()*6})
		}
		a, b := mk(), mk()
		for _, p := range Intersect(a, b, false, false) {
			da, _ := DistPtCurve(p, a)
			db, _ := DistPtCurve(p, b)
			if da > 1e-6 || db > 1e-6 {
				t.Fatalf("%+v %+v: %v is %v/%v away", a, b, p, da, db)
			}
		}
	}
}

func FuzzOffsetPolyline(f *testing.F) {
	f.Add(0.0, 0.0, 1.0, 0.0, 1.0, 1.0, 0.5, 0.3, 1.0, true, true)
	f.Fuzz(func(t *testing.T, x0, y0, x1, y1, x2, y2, b0, b1, d float64, closed, left bool) {
		v := []Vertex{{Pt{x0, y0}, b0}, {Pt{x1, y1}, b1}, {Pt{x2, y2}, 0}}
		out, ok := OffsetPolyline(v, closed, d, left)
		if ok {
			for _, p := range out {
				_ = p
			}
		}
		_ = BoxOf(Pt{x0, y0}).Union(BoxOf(Pt{x1, y1}))
		if a, _, ok := BulgeArc(Pt{x0, y0}, Pt{x1, y1}, b0); ok {
			_ = a.Tessellate(math.Abs(d) + 1e-3)
			_ = a.BBox()
		}
	})
}
