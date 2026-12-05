package geom

import (
	"math"
	"sort"
)

// Path is a chain of straight segments and circular arcs (a polyline with bulges). It is the common
// form the trim, extend, break, join and fillet operations work on: a line is a path of two vertices,
// an arc one segment with a bulge, a circle a closed path of two half circles.
//
// A position on the path is a parameter s: the integer part is the segment and the fraction how far
// along it, by length for a line and by angle for an arc. A closed path has NSeg segments too, the
// last one runs back to the first vertex.
type Path struct {
	V      []Vertex
	Closed bool
}

// NSeg is the number of segments.
func (p Path) NSeg() int {
	n := len(p.V)
	if n < 2 {
		return 0
	}
	if p.Closed {
		return n
	}
	return n - 1
}

// Seg returns segment i (0 <= i < NSeg): the curve and, for an arc, whether the path travels it
// clockwise (an arc is stored counter-clockwise).
func (p Path) Seg(i int) (Curve, bool) {
	n := len(p.V)
	a, b := p.V[i%n].P, p.V[(i+1)%n].P
	if arc, cw, ok := BulgeArc(a, b, p.V[i%n].Bulge); ok {
		return ArcCurve(arc), cw
	}
	return SegCurve(a, b), false
}

// SegLen is the length of a curve.
func SegLen(c Curve) float64 {
	if c.IsArc {
		return c.Arc.R * c.Arc.Sweep()
	}
	return c.A.Dist(c.B)
}

// Length is the length of the path.
func (p Path) Length() float64 {
	var l float64
	for i := 0; i < p.NSeg(); i++ {
		c, _ := p.Seg(i)
		l += SegLen(c)
	}
	return l
}

// SegParam is where on the curve (0 at the start of the direction of travel, 1 at the end) the point
// of the curve nearest to q lies.
func SegParam(c Curve, cw bool, q Pt) float64 {
	if !c.IsArc {
		d := c.B.Sub(c.A)
		l2 := d.Dot(d)
		if l2 == 0 {
			return 0
		}
		return math.Min(1, math.Max(0, q.Sub(c.A).Dot(d)/l2))
	}
	a := c.Arc
	sw := a.Sweep()
	d := NormAngle(q.Sub(a.C).Angle() - a.A0)
	if d > sw {
		if d-sw > 2*math.Pi-d {
			d = 0
		} else {
			d = sw
		}
	}
	t := d / sw
	if cw {
		t = 1 - t
	}
	return t
}

// SegAt is the point of the curve at parameter t.
func SegAt(c Curve, cw bool, t float64) Pt {
	if !c.IsArc {
		return c.A.Add(c.B.Sub(c.A).Mul(t))
	}
	a := c.Arc
	if cw {
		t = 1 - t
	}
	return Polar(a.C, a.R, a.A0+t*a.Sweep())
}

func (p Path) segPoint(k int, t float64) Pt {
	n := len(p.V)
	if t <= 0 {
		return p.V[k%n].P
	}
	if t >= 1 {
		return p.V[(k+1)%n].P
	}
	c, cw := p.Seg(k % n)
	return SegAt(c, cw, t)
}

// At is the point at parameter s (a closed path wraps).
func (p Path) At(s float64) Pt {
	n := p.NSeg()
	if n == 0 {
		return Pt{}
	}
	if p.Closed {
		s = math.Mod(s, float64(n))
		if s < 0 {
			s += float64(n)
		}
	}
	k := int(math.Floor(s))
	if k >= n {
		k = n - 1
	}
	if k < 0 {
		k = 0
	}
	return p.segPoint(k, s-float64(k))
}

// Locate returns the parameter and the distance of the point of the path nearest to q.
func (p Path) Locate(q Pt) (float64, float64) {
	best, bs := math.Inf(1), 0.0
	for i := 0; i < p.NSeg(); i++ {
		c, cw := p.Seg(i)
		d, np := DistPtCurve(q, c)
		if d < best {
			best, bs = d, float64(i)+SegParam(c, cw, np)
		}
	}
	return bs, best
}

// Cuts returns the parameters where the curve crosses the path. With extend the curve is taken as
// its whole line or circle.
func (p Path) Cuts(edge Curve, extend bool) []float64 {
	var out []float64
	for i := 0; i < p.NSeg(); i++ {
		c, cw := p.Seg(i)
		if !c.BBox().Expand(1e-6).Intersects(edge.BBox().Expand(1e-6)) && !extend {
			continue
		}
		for _, q := range Intersect(c, edge, false, extend) {
			out = append(out, float64(i)+SegParam(c, cw, q))
		}
	}
	return out
}

// DedupeParams sorts the parameters and drops those closer than tol; on a closed path of n segments
// a value near n is the same as one near 0 and is folded into it.
func DedupeParams(s []float64, n int, closed bool, tol float64) []float64 {
	if closed {
		for i := range s {
			if s[i] >= float64(n)-tol {
				s[i] = 0
			}
		}
	}
	sort.Float64s(s)
	out := s[:0]
	for _, v := range s {
		if len(out) > 0 && v-out[len(out)-1] <= tol {
			continue
		}
		out = append(out, v)
	}
	return out
}

// Sub returns the vertices of the part of the path from s0 to s1 (s0 < s1). On a closed path s1 may
// go up to s0 plus the number of segments: the part then wraps around. The last vertex carries no
// bulge.
func (p Path) Sub(s0, s1 float64) []Vertex {
	if !(s1 > s0) || p.NSeg() == 0 {
		return nil
	}
	n := len(p.V)
	var out []Vertex
	var last Pt
	for k := int(math.Floor(s0 + 1e-12)); float64(k) < s1-1e-12; k++ {
		ta := math.Max(s0, float64(k)) - float64(k)
		tb := math.Min(s1, float64(k+1)) - float64(k)
		if tb-ta < 1e-12 {
			continue
		}
		c, cw := p.Seg(k % n)
		b := 0.0
		if c.IsArc {
			b = math.Tan((tb - ta) * c.Arc.Sweep() / 4)
			if cw {
				b = -b
			}
		}
		out = append(out, Vertex{P: p.segPoint(k, ta), Bulge: b})
		last = p.segPoint(k, tb)
	}
	if len(out) == 0 {
		return nil
	}
	return append(out, Vertex{P: last})
}

// ReverseVertices returns the chain in the opposite direction (the bulges change sign and move to the
// segment that now leaves each vertex).
func ReverseVertices(v []Vertex, closed bool) []Vertex {
	n := len(v)
	out := make([]Vertex, n)
	for i := 0; i < n; i++ {
		src := n - 1 - i
		out[i].P = v[src].P
		prev := src - 1
		if prev < 0 {
			if !closed {
				continue
			}
			prev = n - 1
		}
		out[i].Bulge = -v[prev].Bulge
	}
	return out
}

// CirclePath is the closed path of two half circles that traces the circle counter-clockwise from angle 0.
func CirclePath(c Pt, r float64) Path {
	return Path{V: []Vertex{{P: Pt{c.X + r, c.Y}, Bulge: 1}, {P: Pt{c.X - r, c.Y}, Bulge: 1}}, Closed: true}
}

// ArcPath is the path of one arc, counter-clockwise from its start to its end.
func ArcPath(a Arc) Path {
	return Path{V: []Vertex{{P: a.Start(), Bulge: a.Bulge(false)}, {P: a.End()}}}
}

// AreaPerimeter returns the unsigned area the closed chain encloses (the segments between chord and
// arc are included) and its perimeter.
func AreaPerimeter(v []Vertex, closed bool) (area, perimeter float64) {
	n := len(v)
	if n < 2 {
		return 0, 0
	}
	var shoe, seg float64
	for i := 0; i < n; i++ {
		if i+1 >= n && !closed {
			break
		}
		a, b := v[i].P, v[(i+1)%n].P
		shoe += a.Cross(b)
		if arc, _, ok := BulgeArc(a, b, v[i].Bulge); ok {
			th := arc.Sweep()
			seg += math.Copysign(arc.R*arc.R/2*(th-math.Sin(th)), v[i].Bulge)
			perimeter += arc.R * th
		} else {
			perimeter += a.Dist(b)
		}
	}
	if !closed {
		return 0, perimeter
	}
	return math.Abs(shoe/2 + seg), perimeter
}
