package geom

import "math"

// CircleThrough3 returns the circle through three points. ok is false when they are collinear
// (or coincide).
func CircleThrough3(a, b, c Pt) (Pt, float64, bool) {
	d := 2 * (a.X*(b.Y-c.Y) + b.X*(c.Y-a.Y) + c.X*(a.Y-b.Y))
	scale := math.Max(math.Max(a.Dist(b), b.Dist(c)), a.Dist(c))
	if scale == 0 || math.Abs(d) <= 1e-12*scale*scale {
		return Pt{}, 0, false
	}
	a2, b2, c2 := a.Dot(a), b.Dot(b), c.Dot(c)
	ux := (a2*(b.Y-c.Y) + b2*(c.Y-a.Y) + c2*(a.Y-b.Y)) / d
	uy := (a2*(c.X-b.X) + b2*(a.X-c.X) + c2*(b.X-a.X)) / d
	ctr := Pt{ux, uy}
	return ctr, ctr.Dist(a), true
}

// ArcThrough3 returns the arc that starts at a, passes through b and ends at c.
func ArcThrough3(a, b, c Pt) (Arc, bool) {
	ctr, r, ok := CircleThrough3(a, b, c)
	if !ok {
		return Arc{}, false
	}
	a0, a1 := a.Sub(ctr).Angle(), c.Sub(ctr).Angle()
	if b.Sub(a).Cross(c.Sub(b)) > 0 { // counter-clockwise a -> b -> c
		return Arc{ctr, r, a0, a1}, true
	}
	return Arc{ctr, r, a1, a0}, true
}

// Tangency is a circle tangent to two curves: its centre and the points where it touches them.
type Tangency struct {
	C      Pt
	T1, T2 Pt
}

// offsetCarriers are the lines and circles at distance r from the whole line or circle of c, on
// both sides.
func offsetCarriers(c Curve, r float64) []Curve {
	if !c.IsArc {
		d := c.B.Sub(c.A)
		l := d.Len()
		if l < Eps {
			return nil
		}
		n := Pt{-d.Y, d.X}.Mul(r / l)
		return []Curve{SegCurve(c.A.Add(n), c.B.Add(n)), SegCurve(c.A.Sub(n), c.B.Sub(n))}
	}
	var out []Curve
	for _, rad := range []float64{c.Arc.R + r, math.Abs(c.Arc.R - r)} {
		if rad > Eps {
			out = append(out, ArcCurve(Circle(c.Arc.C, rad)))
		}
	}
	return out
}

// tangentPoint is where the circle centred at ctr, tangent to the line or circle of c, touches it.
func tangentPoint(c Curve, ctr Pt) (Pt, bool) {
	if !c.IsArc {
		d := c.B.Sub(c.A)
		l2 := d.Dot(d)
		if l2 == 0 {
			return Pt{}, false
		}
		return c.A.Add(d.Mul(ctr.Sub(c.A).Dot(d) / l2)), true
	}
	v := ctr.Sub(c.Arc.C)
	if v.Len() < Eps {
		return Pt{}, false
	}
	return Polar(c.Arc.C, c.Arc.R, v.Angle()), true
}

// TangentCircles returns the circles of radius r tangent to the lines or circles that carry c1 and c2
// (the curves are taken whole, not just the part drawn), with their tangent points. At most 8.
func TangentCircles(c1, c2 Curve, r float64) []Tangency {
	if !(r > 0) || math.IsInf(r, 0) {
		return nil
	}
	var out []Tangency
	for _, o1 := range offsetCarriers(c1, r) {
		for _, o2 := range offsetCarriers(c2, r) {
			for _, ctr := range Intersect(o1, o2, true, true) {
				dup := false
				for _, t := range out {
					if t.C.Dist(ctr) < 1e-9*math.Max(1, r) {
						dup = true
					}
				}
				if dup {
					continue
				}
				t1, ok1 := tangentPoint(c1, ctr)
				t2, ok2 := tangentPoint(c2, ctr)
				if ok1 && ok2 {
					out = append(out, Tangency{ctr, t1, t2})
				}
			}
		}
	}
	return out
}

// TangentPoints returns the points of the circle where the tangent line passes through f (none when f
// is inside the circle, one when it is on it).
func TangentPoints(f, c Pt, r float64) []Pt {
	v := f.Sub(c)
	d := v.Len()
	if d < r-Eps || d == 0 {
		return nil
	}
	if d <= r+Eps {
		return []Pt{f}
	}
	al := math.Acos(r / d)
	phi := v.Angle()
	return []Pt{Polar(c, r, phi+al), Polar(c, r, phi-al)}
}

// PerpendicularFeet returns the points of the curve (taken whole when extend is set) where the normal
// passes through f.
func PerpendicularFeet(f Pt, c Curve, extend bool) []Pt {
	if !c.IsArc {
		d := c.B.Sub(c.A)
		l2 := d.Dot(d)
		if l2 == 0 {
			return nil
		}
		t := f.Sub(c.A).Dot(d) / l2
		if !extend && (t < -Eps/math.Sqrt(l2) || t > 1+Eps/math.Sqrt(l2)) {
			return nil
		}
		return []Pt{c.A.Add(d.Mul(t))}
	}
	v := f.Sub(c.Arc.C)
	if v.Len() < Eps {
		return nil
	}
	var out []Pt
	for _, a := range []float64{v.Angle(), v.Angle() + math.Pi} {
		if extend || c.Arc.Contains(a) {
			out = append(out, Polar(c.Arc.C, c.Arc.R, a))
		}
	}
	return out
}

// FitSpline returns the control points and the clamped knot vector of the B-spline of the given
// degree (at most 3, and at most n-1) that passes through the points, with a chord-length
// parametrization. ok is false for fewer than two distinct points. The collocation matrix is banded
// and totally positive, so it is stored and eliminated inside its band, without pivoting: the time and
// the memory are linear in the number of points.
func FitSpline(pts []Pt, degree int) (Spline, bool) {
	// drop repeated points
	var q []Pt
	for _, p := range pts {
		if len(q) == 0 || q[len(q)-1].Dist(p) > Eps {
			q = append(q, p)
		}
	}
	n := len(q)
	if n < 2 {
		return Spline{}, false
	}
	if degree < 1 {
		degree = 3
	}
	if degree > n-1 {
		degree = n - 1
	}
	if degree > 3 {
		degree = 3
	}
	u := make([]float64, n)
	for i := 1; i < n; i++ {
		u[i] = u[i-1] + q[i].Dist(q[i-1])
	}
	total := u[n-1]
	for i := range u {
		u[i] /= total
	}
	u[n-1] = 1
	m := n + degree + 1
	knots := make([]float64, m)
	for i := 0; i <= degree; i++ {
		knots[m-1-i] = 1
	}
	for j := 1; j <= n-degree-1; j++ {
		var s float64
		for i := j; i < j+degree; i++ {
			s += u[i]
		}
		knots[j+degree] = s / float64(degree)
	}
	s := Spline{Degree: degree, Knots: knots}
	// the first nonzero column of each row, and the band that holds them all
	first := make([]int, n)
	vals := make([][4]float64, n)
	kl, ku := 0, 0
	for i := range first {
		first[i], vals[i] = basisAt(knots, n, degree, u[i])
		kl, ku = max(kl, i-first[i]), max(ku, first[i]+degree-i)
	}
	w := kl + ku + 1
	// row i holds the columns i-kl .. i+ku
	a := make([]float64, n*w)
	bx, by := make([]float64, n), make([]float64, n)
	for i := range first {
		for k := 0; k <= degree; k++ {
			a[i*w+first[i]+k-(i-kl)] = vals[i][k]
		}
		bx[i], by[i] = q[i].X, q[i].Y
	}
	at := func(r, c int) *float64 { return &a[r*w+c-(r-kl)] }
	for c := 0; c < n; c++ {
		piv := *at(c, c)
		if math.Abs(piv) < 1e-14 {
			return Spline{}, false
		}
		for r := c + 1; r < n && r <= c+kl; r++ {
			f := *at(r, c) / piv
			if f == 0 {
				continue
			}
			for k := c; k <= c+ku && k < n; k++ {
				*at(r, k) -= f * *at(c, k)
			}
			bx[r] -= f * bx[c]
			by[r] -= f * by[c]
		}
	}
	ctrl := make([]Pt, n)
	for i := n - 1; i >= 0; i-- {
		x, y := bx[i], by[i]
		for k := i + 1; k <= i+ku && k < n; k++ {
			x -= *at(i, k) * ctrl[k].X
			y -= *at(i, k) * ctrl[k].Y
		}
		ctrl[i] = Pt{x / *at(i, i), y / *at(i, i)}
	}
	s.Ctrl = ctrl
	return s, s.Valid()
}

// basisAt evaluates the degree+1 nonzero basis functions of a clamped knot vector (n control points)
// at u and returns the index of the first one.
func basisAt(knots []float64, n, p int, u float64) (int, [4]float64) {
	// the knot span of u
	span := p
	if u >= knots[n] {
		span = n - 1
	} else if u > knots[p] {
		lo, hi := p, n
		for hi-lo > 1 {
			mid := (lo + hi) / 2
			if u < knots[mid] {
				hi = mid
			} else {
				lo = mid
			}
		}
		span = lo
	}
	var nb, left, right [4]float64
	nb[0] = 1
	for j := 1; j <= p; j++ {
		left[j] = u - knots[span+1-j]
		right[j] = knots[span+j] - u
		saved := 0.0
		for r := 0; r < j; r++ {
			d := right[r+1] + left[j-r] //nolint:gosec // j <= p <= 3 and the arrays have 4 elements
			t := 0.0
			if d != 0 {
				t = nb[r] / d
			}
			nb[r] = saved + right[r+1]*t //nolint:gosec // j <= p <= 3 and the arrays have 4 elements
			saved = left[j-r] * t
		}
		nb[j] = saved
	}
	return span - p, nb
}
