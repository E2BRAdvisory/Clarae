package solve

import "math"

// Kind of constraint. The unknowns a kind reads are listed in P in this order; a point is two unknowns
// (x, y), a line the two points of its ends, a circle its centre and its radius.
type Kind uint8

const (
	// Horizontal: P = x1 y1 x2 y2; the two points have the same y.
	Horizontal Kind = iota + 1
	// Distance: P = x1 y1 x2 y2; the points are V apart.
	Distance
	// Coincident: P = x1 y1 x2 y2; the two points are the same (two equations).
	Coincident
	// Vertical: P = x1 y1 x2 y2; the two points have the same x.
	Vertical
	// Parallel: P = line ab, line cd (8 unknowns).
	Parallel
	// Perpendicular: P = line ab, line cd.
	Perpendicular
	// TangentLineCircle: P = ax ay bx by cx cy r; the line ab is at distance r from the centre.
	TangentLineCircle
	// TangentCircles: P = c1x c1y r1 c2x c2y r2; V is +1 for circles outside each other (distance of the
	// centres r1+r2) and -1 for one inside the other (r1-r2 in absolute value).
	TangentCircles
	// EqualLength: P = line ab, line cd; the two segments are as long.
	EqualLength
	// Diff: P = a b; a - b = V (two radii the same: V = 0).
	Diff
	// Value: P = a; a = V (a radius, a coordinate held in place).
	Value
	// Angle: P = line ab, line cd; the angle from ab to cd is V radians.
	Angle
)

// arity is the number of unknowns a kind reads and the number of equations it adds.
func arity(k Kind) (params, rows int, ok bool) {
	switch k {
	case Horizontal, Distance, Vertical:
		return 4, 1, true
	case Coincident:
		return 4, 2, true
	case Parallel, Perpendicular, EqualLength, Angle:
		return 8, 1, true
	case TangentLineCircle:
		return 7, 1, true
	case TangentCircles:
		return 6, 1, true
	case Diff:
		return 2, 1, true
	case Value:
		return 1, 1, true
	}
	return 0, 0, false
}

func seg(p []dual, i int) (dual, dual) { return p[i+2].sub(p[i]), p[i+3].sub(p[i+1]) }

func cross(ax, ay, bx, by dual) dual { return ax.mul(by).sub(ay.mul(bx)) }
func dot(ax, ay, bx, by dual) dual   { return ax.mul(bx).add(ay.mul(by)) }
func length(x, y dual) dual          { return x.mul(x).add(y.mul(y)).sqrt() }

// unit cross or dot of two directions: normalised unless one of them is (nearly) null, when the raw
// product is kept so that a degenerate segment gives no equation instead of a division by zero.
func angular(p []dual, sine bool) dual {
	ax, ay := seg(p, 0)
	bx, by := seg(p, 4)
	var r dual
	if sine {
		r = cross(ax, ay, bx, by)
	} else {
		r = dot(ax, ay, bx, by)
	}
	if l := length(ax, ay).mul(length(bx, by)); l.v > 1e-12 {
		return r.div(l)
	}
	return r
}

// residuals writes the equations of c at x into f and, when jac is not nil, their gradients into the
// rows of jac (indexed by the position of the unknown in the component through local).
func residuals(c Constraint, x []float64, local map[int]int, f []float64, jac [][]float64) {
	var p [maxLocal]dual
	idx := make([]int, len(c.P))
	for i, g := range c.P {
		idx[i] = local[g]
		p[i] = dual{v: x[idx[i]]}
		p[i].d[i] = 1
	}
	var r [2]dual
	switch c.Kind {
	case Horizontal:
		r[0] = p[1].sub(p[3])
	case Vertical:
		r[0] = p[0].sub(p[2])
	case Coincident:
		r[0], r[1] = p[0].sub(p[2]), p[1].sub(p[3])
	case Distance:
		r[0] = length(p[0].sub(p[2]), p[1].sub(p[3])).sub(konst(c.V))
	case Parallel:
		r[0] = angular(p[:], true)
	case Perpendicular:
		r[0] = angular(p[:], false)
	case EqualLength:
		ax, ay := seg(p[:], 0)
		bx, by := seg(p[:], 4)
		r[0] = length(ax, ay).sub(length(bx, by))
	case TangentLineCircle:
		ax, ay := seg(p[:], 0)
		cx, cy := p[4].sub(p[0]), p[5].sub(p[1])
		cr := cross(ax, ay, cx, cy)
		if l2 := dot(ax, ay, ax, ay); l2.v > 1e-24 {
			r[0] = cr.mul(cr).div(l2).sub(p[6].mul(p[6]))
		} else {
			r[0] = konst(0)
		}
	case TangentCircles:
		d := length(p[0].sub(p[3]), p[1].sub(p[4]))
		if c.V < 0 {
			s := p[2].sub(p[5])
			r[0] = d.mul(d).sub(s.mul(s))
		} else {
			s := p[2].add(p[5])
			r[0] = d.mul(d).sub(s.mul(s))
		}
	case Diff:
		r[0] = p[0].sub(p[1]).sub(konst(c.V))
	case Value:
		r[0] = p[0].sub(konst(c.V))
	case Angle:
		ax, ay := seg(p[:], 0)
		bx, by := seg(p[:], 4)
		cr, dt := cross(ax, ay, bx, by), dot(ax, ay, bx, by)
		// sin(phi - V) = sin(phi) cos(V) - cos(phi) sin(V), with the lengths divided out.
		e := cr.scale(math.Cos(c.V)).sub(dt.scale(math.Sin(c.V)))
		if l := length(ax, ay).mul(length(bx, by)); l.v > 1e-12 {
			e = e.div(l)
		}
		r[0] = e
	}
	_, rows, _ := arity(c.Kind)
	for k := 0; k < rows; k++ {
		e := r[k]
		v := e.v
		if math.IsNaN(v) || math.IsInf(v, 0) {
			v = 0
		}
		f[k] = v
		if jac != nil {
			for i := range jac[k] {
				jac[k][i] = 0
			}
			for i, li := range idx {
				if g := e.d[i]; !math.IsNaN(g) && !math.IsInf(g, 0) {
					jac[k][li] += g
				}
			}
		}
	}
}
