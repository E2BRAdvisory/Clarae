package solve

import "math"

// maxLocal is the largest number of unknowns one constraint reads.
const maxLocal = 8

// dual is a number with its gradient with respect to the (at most maxLocal) unknowns of one constraint:
// forward-mode differentiation, which gives the exact derivatives of the residual functions without a
// hand-written Jacobian for each of them.
type dual struct {
	v float64
	d [maxLocal]float64
}

//go:noinline
func (a dual) add(b dual) dual {
	r := dual{v: a.v + b.v}
	for i := range r.d {
		r.d[i] = a.d[i] + b.d[i]
	}
	return r
}

//go:noinline
func (a dual) sub(b dual) dual {
	r := dual{v: a.v - b.v}
	for i := range r.d {
		r.d[i] = a.d[i] - b.d[i]
	}
	return r
}

//go:noinline
func (a dual) mul(b dual) dual {
	r := dual{v: a.v * b.v}
	for i := range r.d {
		r.d[i] = a.d[i]*b.v + a.v*b.d[i]
	}
	return r
}

//go:noinline
func (a dual) div(b dual) dual {
	r := dual{v: a.v / b.v}
	for i := range r.d {
		r.d[i] = (a.d[i] - r.v*b.d[i]) / b.v
	}
	return r
}

//go:noinline
func (a dual) scale(k float64) dual {
	r := dual{v: a.v * k}
	for i := range r.d {
		r.d[i] = a.d[i] * k
	}
	return r
}

//go:noinline
func (a dual) sqrt() dual {
	s := math.Sqrt(a.v)
	r := dual{v: s}
	if s > 0 {
		for i := range r.d {
			r.d[i] = a.d[i] / (2 * s)
		}
	}
	return r
}

func konst(v float64) dual { return dual{v: v} }
