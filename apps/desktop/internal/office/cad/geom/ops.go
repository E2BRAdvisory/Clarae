package geom

import (
	"math"
	"sort"
)

// Curve is a line segment or a circular arc, the pieces the intersection, distance and offset
// functions work on.
type Curve struct {
	IsArc bool
	A, B  Pt  // segment ends
	Arc   Arc // when IsArc
}

// SegCurve is the segment a-b.
func SegCurve(a, b Pt) Curve { return Curve{A: a, B: b} }

// ArcCurve is the arc.
func ArcCurve(a Arc) Curve { return Curve{IsArc: true, Arc: a} }

// Start is the first end of the curve.
func (c Curve) Start() Pt {
	if c.IsArc {
		return c.Arc.Start()
	}
	return c.A
}

// End is the last end of the curve.
func (c Curve) End() Pt {
	if c.IsArc {
		return c.Arc.End()
	}
	return c.B
}

// BBox is the box of the curve.
func (c Curve) BBox() BBox {
	if c.IsArc {
		return c.Arc.BBox()
	}
	return BoxOf(c.A, c.B)
}

// Intersect returns the intersection points of two curves. With extend a curve is taken as its
// whole line or circle: this is what the joins of an offset and the "apparent" snaps need.
func Intersect(c1, c2 Curve, extend1, extend2 bool) []Pt {
	switch {
	case !c1.IsArc && !c2.IsArc:
		if p, ok := intersectSegSeg(c1.A, c1.B, c2.A, c2.B, extend1, extend2); ok {
			return []Pt{p}
		}
		return nil
	case !c1.IsArc && c2.IsArc:
		return intersectSegArc(c1.A, c1.B, c2.Arc, extend1, extend2)
	case c1.IsArc && !c2.IsArc:
		return intersectSegArc(c2.A, c2.B, c1.Arc, extend2, extend1)
	}
	return intersectArcArc(c1.Arc, c2.Arc, extend1, extend2)
}

func intersectSegSeg(a0, a1, b0, b1 Pt, extA, extB bool) (Pt, bool) {
	r := a1.Sub(a0)
	s := b1.Sub(b0)
	den := r.Cross(s)
	scale := r.Len() * s.Len()
	if scale == 0 || math.Abs(den) <= 1e-12*scale {
		return Pt{}, false // parallel or degenerate
	}
	q := b0.Sub(a0)
	t := q.Cross(s) / den
	u := q.Cross(r) / den
	lr, ls := Eps/r.Len(), Eps/s.Len()
	if !extA && (t < -lr || t > 1+lr) {
		return Pt{}, false
	}
	if !extB && (u < -ls || u > 1+ls) {
		return Pt{}, false
	}
	return a0.Add(r.Mul(t)), true
}

func intersectSegArc(s0, s1 Pt, a Arc, extSeg, extArc bool) []Pt {
	d := s1.Sub(s0)
	l2 := d.Dot(d)
	if l2 == 0 || a.R <= 0 {
		return nil
	}
	f := s0.Sub(a.C)
	// |f + t*d|^2 = R^2
	B := f.Dot(d) / l2
	C := (f.Dot(f) - a.R*a.R) / l2
	disc := B*B - C
	if disc < 0 {
		// A tangent line can miss by rounding: accept a near-zero discriminant.
		if disc < -1e-12*math.Max(1, B*B) {
			return nil
		}
		disc = 0
	}
	sq := math.Sqrt(disc)
	ts := []float64{-B - sq, -B + sq}
	if sq == 0 {
		ts = ts[:1]
	}
	lt := Eps / math.Sqrt(l2)
	var out []Pt
	for _, t := range ts {
		if !extSeg && (t < -lt || t > 1+lt) {
			continue
		}
		p := s0.Add(d.Mul(t))
		if !extArc && !a.Contains(p.Sub(a.C).Angle()) {
			continue
		}
		out = append(out, p)
	}
	return out
}

func intersectArcArc(a, b Arc, extA, extB bool) []Pt {
	d := b.C.Sub(a.C)
	dist := d.Len()
	if dist < Eps || a.R <= 0 || b.R <= 0 {
		return nil // concentric: no isolated intersection
	}
	if dist > a.R+b.R+Eps || dist < math.Abs(a.R-b.R)-Eps {
		return nil
	}
	x := (dist*dist + a.R*a.R - b.R*b.R) / (2 * dist)
	h2 := a.R*a.R - x*x
	if h2 < 0 {
		h2 = 0
	}
	h := math.Sqrt(h2)
	u := d.Mul(1 / dist)
	base := a.C.Add(u.Mul(x))
	perp := Pt{-u.Y, u.X}
	cands := []Pt{base.Add(perp.Mul(h))}
	if h > Eps {
		cands = append(cands, base.Sub(perp.Mul(h)))
	}
	var out []Pt
	for _, p := range cands {
		if !extA && !a.Contains(p.Sub(a.C).Angle()) {
			continue
		}
		if !extB && !b.Contains(p.Sub(b.C).Angle()) {
			continue
		}
		out = append(out, p)
	}
	return out
}

// DistPtSeg is the distance from p to the segment a-b and the closest point of it.
func DistPtSeg(p, a, b Pt) (float64, Pt) {
	d := b.Sub(a)
	l2 := d.Dot(d)
	if l2 == 0 {
		return p.Dist(a), a
	}
	t := p.Sub(a).Dot(d) / l2
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	q := a.Add(d.Mul(t))
	return p.Dist(q), q
}

// DistPtArc is the distance from p to the arc and the closest point of it.
func DistPtArc(p Pt, a Arc) (float64, Pt) {
	v := p.Sub(a.C)
	if v.Len() > Eps && a.Contains(v.Angle()) {
		q := Polar(a.C, a.R, v.Angle())
		return p.Dist(q), q
	}
	if v.Len() <= Eps && a.IsFull() {
		q := Polar(a.C, a.R, 0)
		return a.R, q
	}
	s, e := a.Start(), a.End()
	if p.Dist(s) <= p.Dist(e) {
		return p.Dist(s), s
	}
	return p.Dist(e), e
}

// DistPtCurve is the distance from p to the curve and the closest point.
func DistPtCurve(p Pt, c Curve) (float64, Pt) {
	if c.IsArc {
		return DistPtArc(p, c.Arc)
	}
	return DistPtSeg(p, c.A, c.B)
}

// DistPtPolyline is the distance from p to a chain of points.
func DistPtPolyline(p Pt, pts []Pt, closed bool) float64 {
	best := math.Inf(1)
	for i := 0; i+1 < len(pts); i++ {
		if d, _ := DistPtSeg(p, pts[i], pts[i+1]); d < best {
			best = d
		}
	}
	if closed && len(pts) > 2 {
		if d, _ := DistPtSeg(p, pts[len(pts)-1], pts[0]); d < best {
			best = d
		}
	}
	if len(pts) == 1 {
		best = p.Dist(pts[0])
	}
	return best
}

// OffsetSeg shifts the segment to the left of its direction by d (negative: to the right).
func OffsetSeg(a, b Pt, d float64) (Pt, Pt, bool) {
	dir := b.Sub(a)
	l := dir.Len()
	if l < Eps {
		return a, b, false
	}
	n := Pt{-dir.Y, dir.X}.Mul(d / l)
	return a.Add(n), b.Add(n), true
}

// OffsetArc returns the concentric arc whose radius is r+grow. ok is false when it collapses.
func OffsetArc(a Arc, grow float64) (Arc, bool) {
	r := a.R + grow
	if r <= Eps {
		return a, false
	}
	return Arc{a.C, r, a.A0, a.A1}, true
}

// Vertex is a point of a polyline with the bulge of the segment that leaves it.
type Vertex struct {
	P     Pt
	Bulge float64
}

// OffsetPolyline offsets a chain of segments and arcs by dist (> 0) to the left of the direction of
// travel when left is true, to the right otherwise. Corners are joined by extending the two offset
// curves to their intersection (the default of every CAD program); when they do not meet the ends
// are joined by a straight segment. The result is not trimmed: a distance larger than a concave
// feature can leave a self-intersecting loop. ok is false when no segment survives.
func OffsetPolyline(v []Vertex, closed bool, dist float64, left bool) ([]Vertex, bool) {
	// Drop repeated points: a zero-length segment has no direction.
	pts := make([]Vertex, 0, len(v))
	for _, p := range v {
		if len(pts) > 0 && pts[len(pts)-1].P.Dist(p.P) < Eps {
			pts[len(pts)-1].Bulge = p.Bulge
			continue
		}
		pts = append(pts, p)
	}
	if closed && len(pts) > 1 && pts[0].P.Dist(pts[len(pts)-1].P) < Eps {
		pts = pts[:len(pts)-1]
	}
	n := len(pts)
	if n < 2 || (closed && n < 3 && pts[0].Bulge == 0 && pts[1].Bulge == 0) {
		return nil, false
	}
	nseg := n - 1
	if closed {
		nseg = n
	}
	dl := dist
	if !left {
		dl = -dist
	}
	type seg struct {
		c       Curve
		cw      bool
		origEnd Pt
		sweep   float64
	}
	segs := make([]seg, 0, nseg)
	for i := 0; i < nseg; i++ {
		p0, p1 := pts[i].P, pts[(i+1)%n].P
		if arc, cw, ok := BulgeArc(p0, p1, pts[i].Bulge); ok {
			sgn := 1.0
			if cw {
				sgn = -1
			}
			oa, ok2 := OffsetArc(arc, -sgn*dl)
			if !ok2 {
				continue // collapsed
			}
			segs = append(segs, seg{c: ArcCurve(oa), cw: cw, origEnd: p1, sweep: arc.Sweep()})
			continue
		}
		a, b, ok := OffsetSeg(p0, p1, dl)
		if !ok {
			continue
		}
		segs = append(segs, seg{c: SegCurve(a, b), origEnd: p1})
	}
	if len(segs) == 0 {
		return nil, false
	}
	m := len(segs)
	// Joint i is the point shared by segs[i] and segs[i+1].
	starts := make([]Pt, m)
	ends := make([]Pt, m)
	for i := range segs {
		s, e := segs[i].c.Start(), segs[i].c.End()
		if segs[i].cw {
			s, e = e, s // an arc is stored counter-clockwise; travel goes the other way
		}
		starts[i], ends[i] = s, e
	}
	join := func(i, j int) {
		ci, cj := segs[i].c, segs[j].c
		cands := Intersect(ci, cj, true, true)
		if len(cands) == 0 {
			return
		}
		ref := segs[i].origEnd
		sort.Slice(cands, func(x, y int) bool { return cands[x].Dist(ref) < cands[y].Dist(ref) })
		ends[i], starts[j] = cands[0], cands[0]
	}
	for i := 0; i+1 < m; i++ {
		join(i, i+1)
	}
	if closed && m > 1 {
		join(m-1, 0)
	}
	out := make([]Vertex, 0, m+1)
	for i := range segs {
		b := 0.0
		if segs[i].c.IsArc {
			arc := segs[i].c.Arc
			var sw float64
			if segs[i].cw {
				sw = NormAngle(starts[i].Sub(arc.C).Angle() - ends[i].Sub(arc.C).Angle())
			} else {
				sw = NormAngle(ends[i].Sub(arc.C).Angle() - starts[i].Sub(arc.C).Angle())
			}
			if starts[i].Dist(ends[i]) < Eps {
				sw = 0
			}
			if sw > 2*math.Pi-1e-6 {
				sw = 2*math.Pi - 1e-6
			}
			b = math.Tan(sw / 4)
			if segs[i].cw {
				b = -b
			}
		}
		out = append(out, Vertex{starts[i], b})
	}
	if !closed {
		out = append(out, Vertex{ends[m-1], 0})
	}
	return out, true
}

// SideOfLine reports whether p lies to the left of the directed line a->b.
func SideOfLine(a, b, p Pt) bool { return b.Sub(a).Cross(p.Sub(a)) > 0 }

// PointInRing reports whether p is inside the polygon (even-odd rule).
func PointInRing(p Pt, ring []Pt) bool {
	in := false
	for i, j := 0, len(ring)-1; i < len(ring); j, i = i, i+1 {
		a, b := ring[i], ring[j]
		if (a.Y > p.Y) != (b.Y > p.Y) && p.X < (b.X-a.X)*(p.Y-a.Y)/(b.Y-a.Y)+a.X {
			in = !in
		}
	}
	return in
}
