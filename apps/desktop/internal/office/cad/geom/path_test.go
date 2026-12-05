package geom

import (
	"math"
	"testing"
)

func TestPathLocateSubAndCuts(t *testing.T) {
	p := Path{V: []Vertex{{P: Pt{0, 0}}, {P: Pt{10, 0}, Bulge: 1}, {P: Pt{10, 10}}}}
	if p.NSeg() != 2 || !near(p.Length(), 10+5*math.Pi) {
		t.Fatalf("%d %v", p.NSeg(), p.Length())
	}
	s, d := p.Locate(Pt{4, 1})
	if !near(s, 0.4) || !near(d, 1) {
		t.Fatalf("%v %v", s, d)
	}
	// the arc from (10,0) to (10,10) bulges to the right: its middle is at (15,5)
	if q := p.At(1.5); !near(q.X, 15) || !near(q.Y, 5) {
		t.Fatalf("%v", q)
	}
	sub := p.Sub(0.5, 1.5)
	if len(sub) != 3 || !near(sub[0].P.X, 5) || !near(sub[1].P.X, 10) || !near(sub[2].P.X, 15) || !near(sub[1].Bulge, math.Tan(math.Pi/8)) || sub[2].Bulge != 0 {
		t.Fatalf("%+v", sub)
	}
	cuts := p.Cuts(SegCurve(Pt{5, -1}, Pt{5, 1}), false)
	if len(cuts) != 1 || !near(cuts[0], 0.5) {
		t.Fatalf("%v", cuts)
	}
	cuts = p.Cuts(SegCurve(Pt{12, 5}, Pt{20, 5}), false)
	if len(cuts) != 1 || !near(cuts[0], 1.5) {
		t.Fatalf("a cut on an arc: %v", cuts)
	}
}

func TestPathClosedWrapsAndCircle(t *testing.T) {
	c := CirclePath(Pt{0, 0}, 2)
	if !near(c.Length(), 4*math.Pi) {
		t.Fatalf("%v", c.Length())
	}
	if q := c.At(0.5); !near(q.X, 0) || !near(q.Y, 2) {
		t.Fatalf("%v", q)
	}
	if q := c.At(2.5); !near(q.X, 0) || !near(q.Y, 2) {
		t.Fatalf("wraps: %v", q)
	}
	// the piece from the second half round the start to the first quarter
	sub := c.Sub(1.5, 2.5)
	if len(sub) != 3 || !near(sub[0].P.Y, -2) || !near(sub[2].P.Y, 2) {
		t.Fatalf("%+v", sub)
	}
	got := DedupeParams([]float64{2 - 1e-12, 0.5, 0.5 + 1e-12, 1.2}, 2, true, 1e-9)
	if len(got) != 3 || got[0] != 0 {
		t.Fatalf("%v", got)
	}
}

func TestReverseVertices(t *testing.T) {
	v := []Vertex{{P: Pt{0, 0}, Bulge: 0.5}, {P: Pt{1, 0}, Bulge: 0}, {P: Pt{1, 1}, Bulge: -0.25}, {P: Pt{0, 1}}}
	r := ReverseVertices(v, false)
	if r[0].P != (Pt{0, 1}) || r[0].Bulge != 0.25 || r[1].Bulge != 0 || r[2].Bulge != -0.5 || r[3].Bulge != 0 {
		t.Fatalf("%+v", r)
	}
	if rr := ReverseVertices(r, false); len(rr) != 4 || rr[0] != v[0] || rr[2] != v[2] {
		t.Fatalf("%+v", rr)
	}
}

func TestAreaPerimeter(t *testing.T) {
	sq := []Vertex{{P: Pt{0, 0}}, {P: Pt{4, 0}}, {P: Pt{4, 3}}, {P: Pt{0, 3}}}
	if a, p := AreaPerimeter(sq, true); !near(a, 12) || !near(p, 14) {
		t.Fatalf("%v %v", a, p)
	}
	// clockwise gives the same area
	if a, _ := AreaPerimeter([]Vertex{sq[3], sq[2], sq[1], sq[0]}, true); !near(a, 12) {
		t.Fatalf("%v", a)
	}
	// a half disc: a chord and a counter-clockwise semicircle through the lower side
	half := []Vertex{{P: Pt{-1, 0}, Bulge: 1}, {P: Pt{1, 0}}}
	if a, p := AreaPerimeter(half, true); !near(a, math.Pi/2) || !near(p, 2+math.Pi) {
		t.Fatalf("%v %v", a, p)
	}
	// the bulge towards the inside takes the segment off
	if a, _ := AreaPerimeter([]Vertex{{P: Pt{0, 0}, Bulge: -0.5}, {P: Pt{4, 0}}, {P: Pt{4, 4}}, {P: Pt{0, 4}}}, true); a >= 16 {
		t.Fatalf("%v", a)
	}
}

func TestConstructions(t *testing.T) {
	c, r, ok := CircleThrough3(Pt{0, 0}, Pt{4, 0}, Pt{2, 2})
	if !ok || !near(c.X, 2) || !near(c.Y, 0) || !near(r, 2) {
		t.Fatalf("%v %v %v", c, r, ok)
	}
	if _, _, ok := CircleThrough3(Pt{0, 0}, Pt{1, 1}, Pt{2, 2}); ok {
		t.Fatal("collinear")
	}
	a, ok := ArcThrough3(Pt{2, 0}, Pt{0, 2}, Pt{-2, 0})
	if !ok || !near(a.Sweep(), math.Pi) || !near(a.A0, 0) {
		t.Fatalf("%+v", a)
	}
	pts := TangentPoints(Pt{5, 0}, Pt{0, 0}, 3)
	if len(pts) != 2 || !near(pts[0].X, 9.0/5) || !near(math.Abs(pts[0].Y), 12.0/5) {
		t.Fatalf("%v", pts)
	}
	if TangentPoints(Pt{1, 0}, Pt{0, 0}, 3) != nil {
		t.Fatal("inside")
	}
	feet := PerpendicularFeet(Pt{3, 4}, SegCurve(Pt{0, 0}, Pt{10, 0}), false)
	if len(feet) != 1 || !near(feet[0].X, 3) || !near(feet[0].Y, 0) {
		t.Fatalf("%v", feet)
	}
	if PerpendicularFeet(Pt{13, 4}, SegCurve(Pt{0, 0}, Pt{10, 0}), false) != nil {
		t.Fatal("outside the segment")
	}
	if len(PerpendicularFeet(Pt{13, 4}, SegCurve(Pt{0, 0}, Pt{10, 0}), true)) != 1 {
		t.Fatal("the whole line")
	}
	ts := TangentCircles(SegCurve(Pt{0, 0}, Pt{10, 0}), SegCurve(Pt{0, 0}, Pt{0, 10}), 1)
	if len(ts) != 4 {
		t.Fatalf("%v", ts)
	}
	for _, s := range ts {
		if !near(math.Abs(s.C.X), 1) || !near(math.Abs(s.C.Y), 1) || !near(s.T1.Y, 0) || !near(s.T2.X, 0) {
			t.Fatalf("%+v", s)
		}
	}
	if TangentCircles(SegCurve(Pt{0, 0}, Pt{10, 0}), SegCurve(Pt{0, 1}, Pt{10, 1}), 0.1) != nil {
		t.Fatal("two parallel lines 1 apart have no circle of radius 0.1 between them")
	}
}

func TestFitSplinePassesThroughPoints(t *testing.T) {
	pts := []Pt{{0, 0}, {1, 2}, {3, 3}, {6, 1}, {7, 5}, {9, 0}}
	s, ok := FitSpline(pts, 3)
	if !ok || s.Degree != 3 || len(s.Ctrl) != len(pts) {
		t.Fatalf("%+v %v", s, ok)
	}
	if p := s.Eval(0); !near(p.X, 0) || !near(p.Y, 0) {
		t.Fatalf("%v", p)
	}
	lo, hi := s.Domain()
	if p := s.Eval(hi); !near(p.X, 9) || !near(p.Y, 0) {
		t.Fatalf("%v (%v..%v)", p, lo, hi)
	}
	for _, q := range pts {
		best := math.Inf(1)
		for _, e := range s.Tessellate(4096) {
			best = math.Min(best, e.Dist(q))
		}
		if best > 0.005 {
			t.Fatalf("misses %v by %v", q, best)
		}
	}
	if l, ok := FitSpline([]Pt{{0, 0}, {1, 1}}, 3); !ok || l.Degree != 1 {
		t.Fatalf("two points make a line: %+v %v", l, ok)
	}
	if _, ok := FitSpline([]Pt{{1, 1}, {1, 1}}, 3); ok {
		t.Fatal("one distinct point")
	}
}
