package geom

import "math"

// Arc is a circular arc counter-clockwise from A0 to A1 (radians). A full circle has A1 = A0 + 2*pi.
// An arc whose angles coincide is read as a full circle.
type Arc struct {
	C      Pt
	R      float64
	A0, A1 float64
}

// Circle is the full arc about c.
func Circle(c Pt, r float64) Arc { return Arc{c, r, 0, 2 * math.Pi} }

// Sweep is the angle the arc covers, in (0, 2*pi].
func (a Arc) Sweep() float64 {
	d := math.Mod(a.A1-a.A0, 2*math.Pi)
	if d < 0 {
		d += 2 * math.Pi
	}
	if d <= 1e-12 {
		return 2 * math.Pi
	}
	return d
}

// IsFull reports whether the arc is a whole circle.
func (a Arc) IsFull() bool { return a.Sweep() >= 2*math.Pi-1e-12 }

// Contains reports whether the direction angle (radians) falls within the arc.
func (a Arc) Contains(angle float64) bool {
	if a.IsFull() {
		return true
	}
	d := NormAngle(angle - a.A0)
	s := a.Sweep()
	return d <= s+AngEps || d >= 2*math.Pi-AngEps
}

// At is the point at parameter t in [0, 1] along the arc.
func (a Arc) At(t float64) Pt { return Polar(a.C, a.R, a.A0+t*a.Sweep()) }

// Start is the first end.
func (a Arc) Start() Pt { return Polar(a.C, a.R, a.A0) }

// End is the last end.
func (a Arc) End() Pt { return Polar(a.C, a.R, a.A0+a.Sweep()) }

// Mid is the middle of the arc.
func (a Arc) Mid() Pt { return a.At(0.5) }

// BBox is the exact box of the arc.
func (a Arc) BBox() BBox {
	b := BoxOf(a.Start(), a.End())
	for k := 0; k < 4; k++ {
		ang := float64(k) * math.Pi / 2
		if a.Contains(ang) {
			b.Add(Polar(a.C, a.R, ang))
		}
	}
	return b
}

// Tessellate returns the points of the arc, ends included, with a sagitta below tol.
func (a Arc) Tessellate(tol float64) []Pt {
	n := ArcSegments(a.R, a.Sweep(), tol)
	pts := make([]Pt, n+1)
	s := a.Sweep()
	for i := 0; i <= n; i++ {
		pts[i] = Polar(a.C, a.R, a.A0+s*float64(i)/float64(n))
	}
	return pts
}

// ArcSegments is the number of chords that approximate an arc of radius r and sweep within tol
// (between 2 and 1024).
func ArcSegments(r, sweep, tol float64) int {
	if !(r > 0) || !(tol > 0) || math.IsInf(r, 0) {
		return 2
	}
	if tol >= r {
		tol = r * 0.99
	}
	step := 2 * math.Acos(1-tol/r)
	n := int(math.Ceil(sweep / step))
	if n < 2 {
		n = 2
	}
	if n > 1024 {
		n = 1024
	}
	return n
}

// Transform applies a similarity to the arc. A mirror swaps the ends so the arc stays
// counter-clockwise. ok is false for a transform that is not a similarity.
func (a Arc) Transform(m Affine) (Arc, bool) {
	if !m.IsSimilarity() {
		return a, false
	}
	c := m.Apply(a.C)
	r := a.R * m.ScaleFactor()
	if a.IsFull() {
		return Arc{c, r, 0, 2 * math.Pi}, true
	}
	s, e := m.Apply(a.Start()), m.Apply(a.End())
	if m.Det() < 0 {
		s, e = e, s
	}
	return Arc{c, r, s.Sub(c).Angle(), e.Sub(c).Angle()}, true
}

// BulgeArc converts the segment p0 -> p1 with the given bulge (tan of a quarter of the included
// angle; positive is counter-clockwise) into the arc and the direction of travel. ok is false when
// the bulge is zero or the points coincide (the segment is straight).
func BulgeArc(p0, p1 Pt, bulge float64) (arc Arc, cw bool, ok bool) {
	d := p0.Dist(p1)
	if d < Eps || math.Abs(bulge) < 1e-12 || math.IsNaN(bulge) || math.IsInf(bulge, 0) {
		return Arc{}, false, false
	}
	r := d * (1 + bulge*bulge) / (4 * math.Abs(bulge))
	dir := p1.Sub(p0)
	left := Pt{-dir.Y, dir.X}.Mul(1 / d)
	off := d / 2 * (1 - bulge*bulge) / (2 * bulge)
	c := p0.Mid(p1).Add(left.Mul(off))
	a0 := p0.Sub(c).Angle()
	a1 := p1.Sub(c).Angle()
	if bulge > 0 {
		return Arc{c, r, a0, a1}, false, true
	}
	return Arc{c, r, a1, a0}, true, true
}

// Bulge is the bulge of the arc travelled from its start (counter-clockwise) or from its end (cw).
func (a Arc) Bulge(cw bool) float64 {
	b := math.Tan(a.Sweep() / 4)
	if cw {
		return -b
	}
	return b
}

// Ellipse is an ellipse (or an elliptical arc) as DXF stores it: the centre, the end of the major
// axis relative to the centre, the minor:major ratio and the start and end parameters (radians).
type Ellipse struct {
	C      Pt
	Major  Pt
	Ratio  float64
	T0, T1 float64
}

// Minor is the minor semi-axis vector.
func (e Ellipse) Minor() Pt { return Pt{-e.Major.Y, e.Major.X}.Mul(e.Ratio) }

// Sweep is the parameter range covered, in (0, 2*pi].
func (e Ellipse) Sweep() float64 { return Arc{A0: e.T0, A1: e.T1}.Sweep() }

// At is the point at parameter t.
func (e Ellipse) At(t float64) Pt {
	mn := e.Minor()
	co, si := math.Cos(t), math.Sin(t)
	return Pt{e.C.X + e.Major.X*co + mn.X*si, e.C.Y + e.Major.Y*co + mn.Y*si}
}

// contains reports whether the parameter is inside the range.
func (e Ellipse) contains(t float64) bool { return Arc{A0: e.T0, A1: e.T1}.Contains(t) }

// BBox is the exact box.
func (e Ellipse) BBox() BBox {
	b := BoxOf(e.At(e.T0), e.At(e.T0+e.Sweep()))
	mn := e.Minor()
	for _, t := range []float64{math.Atan2(mn.X, e.Major.X), math.Atan2(mn.Y, e.Major.Y)} {
		for _, tt := range []float64{t, t + math.Pi} {
			if e.contains(tt) {
				b.Add(e.At(tt))
			}
		}
	}
	return b
}

// Tessellate returns points with a sagitta near tol.
func (e Ellipse) Tessellate(tol float64) []Pt {
	rmax := math.Max(e.Major.Len(), e.Minor().Len())
	n := ArcSegments(rmax, e.Sweep(), tol)
	if n < 8 {
		n = 8
	}
	s := e.Sweep()
	pts := make([]Pt, n+1)
	for i := 0; i <= n; i++ {
		pts[i] = e.At(e.T0 + s*float64(i)/float64(n))
	}
	return pts
}

// Transform applies a similarity-or-any affine transform: the image of an ellipse under an affine
// map is an ellipse, with the axes mapped as conjugate diameters. The result is rebuilt with
// orthogonal axes only for similarities; otherwise it returns ok false.
func (e Ellipse) Transform(m Affine) (Ellipse, bool) {
	if !m.IsSimilarity() {
		return e, false
	}
	out := Ellipse{C: m.Apply(e.C), Major: m.ApplyVec(e.Major), Ratio: e.Ratio, T0: e.T0, T1: e.T1}
	if m.Det() < 0 {
		// The mirror reverses the direction of travel: keep the ellipse counter-clockwise by
		// negating the minor axis (through the major vector) and the parameters.
		out.T0, out.T1 = -e.T1, -e.T0
	}
	return out, true
}

// Spline is a NURBS curve.
type Spline struct {
	Degree  int
	Knots   []float64
	Ctrl    []Pt
	Weights []float64 // nil: all 1
}

// Valid reports whether the data describes a curve that Eval can evaluate.
func (s *Spline) Valid() bool {
	n := len(s.Ctrl)
	p := s.Degree
	if p < 1 || p > 25 || n < p+1 || len(s.Knots) != n+p+1 {
		return false
	}
	if s.Weights != nil && len(s.Weights) != n {
		return false
	}
	for i := 1; i < len(s.Knots); i++ {
		if s.Knots[i] < s.Knots[i-1] || math.IsNaN(s.Knots[i]) {
			return false
		}
	}
	return s.Knots[n] > s.Knots[p]
}

// Domain is the parameter range of the curve.
func (s *Spline) Domain() (float64, float64) { return s.Knots[s.Degree], s.Knots[len(s.Ctrl)] }

func (s *Spline) span(u float64) int {
	n := len(s.Ctrl) - 1
	p := s.Degree
	if u >= s.Knots[n+1] {
		return n
	}
	if u <= s.Knots[p] {
		return p
	}
	lo, hi := p, n+1
	mid := (lo + hi) / 2
	for u < s.Knots[mid] || u >= s.Knots[mid+1] {
		if u < s.Knots[mid] {
			hi = mid
		} else {
			lo = mid
		}
		mid = (lo + hi) / 2
	}
	return mid
}

// Eval is the point at parameter u (clamped to the domain). The spline must be Valid.
func (s *Spline) Eval(u float64) Pt {
	p := s.Degree
	u0, u1 := s.Domain()
	if u < u0 {
		u = u0
	}
	if u > u1 {
		u = u1
	}
	span := s.span(u)
	var nb [26]float64
	var left, right [26]float64
	nb[0] = 1
	for j := 1; j <= p; j++ {
		left[j] = u - s.Knots[span+1-j]
		right[j] = s.Knots[span+j] - u
		saved := 0.0
		for r := 0; r < j; r++ {
			d := right[r+1] + left[j-r] //nolint:gosec // j <= p <= 25 and the arrays have 26 elements
			t := 0.0
			if d != 0 {
				t = nb[r] / d
			}
			nb[r] = saved + right[r+1]*t //nolint:gosec // j <= p <= 25 and the arrays have 26 elements
			saved = left[j-r] * t
		}
		nb[j] = saved
	}
	var x, y, w float64
	for i := 0; i <= p; i++ {
		k := span - p + i
		wi := 1.0
		if s.Weights != nil {
			wi = s.Weights[k]
		}
		b := nb[i] * wi
		x += b * s.Ctrl[k].X
		y += b * s.Ctrl[k].Y
		w += b
	}
	if w == 0 {
		return s.Ctrl[span]
	}
	return Pt{x / w, y / w}
}

// Tessellate samples n+1 points over the domain (n between 2 and 4096).
func (s *Spline) Tessellate(n int) []Pt {
	if n < 2 {
		n = 2
	}
	if n > 4096 {
		n = 4096
	}
	u0, u1 := s.Domain()
	pts := make([]Pt, n+1)
	for i := 0; i <= n; i++ {
		pts[i] = s.Eval(u0 + (u1-u0)*float64(i)/float64(n))
	}
	return pts
}
