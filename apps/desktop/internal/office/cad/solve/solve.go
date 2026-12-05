// Package solve is the geometric constraint solver of the technical-drawing editor (ADR-0085): a system
// of non-linear equations in the coordinates of points, radii and angles, solved by Levenberg-Marquardt
// damped Newton steps on the least squares, with the derivatives of each constraint taken exactly (forward
// mode, see dual.go) and a dense Jacobian eliminated with partial pivoting. It imports nothing outside the
// standard library and is written from the mathematics of non-linear least squares.
//
// The unknowns are a flat vector of numbers; a constraint names the unknowns it reads by index (the layout
// is documented with each Kind). The constraint graph splits into connected components that are solved
// separately. The work is counted, not timed: a solve is bounded by MaxIter iterations and by the number of
// Jacobian entries it may build, so it ends the same way on every machine. Nothing in a Result is ever not
// finite: a solve that does not converge, or whose result is not finite, gives back the starting values.
package solve

import "math"

// Limits (ADR-0085 §8).
const (
	MaxConstraints = 10_000
	MaxRefs        = 8
	MaxParams      = 2_000 // unknowns in one connected component
	MaxIter        = 100
	MaxValue       = 1e12
	maxJacobian    = 4_000_000   // entries of the Jacobian of one component: the memory of a solve is bounded too
	maxWork        = 100_000_000 // updates of the matrices (Jacobian, normal equations, elimination) in one Solve
)

// Status of a component after Solve.
type Status uint8

const (
	// Under: solved with degrees of freedom left (the geometry moves the least from where it was).
	Under Status = iota
	// Full: solved, no degree of freedom left.
	Full
	// Over: solved, with redundant constraints that agree with the rest.
	Over
	// Conflict: constraints that disagree; nothing was changed.
	Conflict
	// Unsolved: no convergence within the limits; nothing was changed.
	Unsolved
)

// Constraint is one condition on the unknowns: its Kind, the indices of the unknowns it reads (P) and its
// value V (a length, an angle in radians, a mode; see Kind).
type Constraint struct {
	Kind Kind
	P    []int
	V    float64
}

// Component is a connected group of constraints and the unknowns they touch.
type Component struct {
	Params []int // indices into X
	Cons   []int // indices into the constraints
	Rank   int
	DOF    int // unknowns minus rank
	Status Status
	// Redundant are the constraints that add nothing to those before them in the component (by index);
	// Conflicting those among them that are not satisfied by the solution.
	Redundant   []int
	Conflicting []int
	Iterations  int
}

// Result of Solve: the new values and the analysis per component.
type Result struct {
	X          []float64
	Components []Component
}

// Solve solves the constraints starting from x (which it does not change). Constraints whose indices are
// out of range or that name the same unknown twice where a kind forbids it are left out (ignored lists
// them in Ignored).
func Solve(x []float64, cons []Constraint) Result {
	res := Result{X: append([]float64(nil), x...)}
	n := len(x)
	work := 0
	for _, comp := range split(n, cons) {
		c := solveComponent(res.X, x, cons, comp, &work)
		res.Components = append(res.Components, c)
	}
	return res
}

// split groups the constraints into connected components (union-find over the unknowns).
func split(n int, cons []Constraint) []Component {
	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	find := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	valid := make([]bool, len(cons))
	for ci, c := range cons {
		if !validCon(c, n) {
			continue
		}
		valid[ci] = true
		r := find(c.P[0])
		for _, p := range c.P[1:] {
			if q := find(p); q != r {
				parent[q] = r
			}
		}
	}
	idx := map[int]int{}
	var out []Component
	for ci, c := range cons {
		if !valid[ci] {
			continue
		}
		r := find(c.P[0])
		k, ok := idx[r]
		if !ok {
			k = len(out)
			idx[r] = k
			out = append(out, Component{})
		}
		out[k].Cons = append(out[k].Cons, ci)
	}
	for i := 0; i < n; i++ {
		if k, ok := idx[find(i)]; ok {
			out[k].Params = append(out[k].Params, i)
		}
	}
	return out
}

func validCon(c Constraint, n int) bool {
	np, _, ok := arity(c.Kind)
	if !ok || len(c.P) != np || math.IsNaN(c.V) || math.IsInf(c.V, 0) || math.Abs(c.V) > MaxValue {
		return false
	}
	for _, p := range c.P {
		if p < 0 || p >= n {
			return false
		}
	}
	return true
}

// solveComponent runs the damped Newton iteration on one component, writing the answer into out.
func solveComponent(out, start []float64, cons []Constraint, comp Component, work *int) Component {
	np := len(comp.Params)
	local := make(map[int]int, np)
	for i, p := range comp.Params {
		local[p] = i
	}
	rows := 0
	rowsOf := make([]int, len(comp.Cons))
	for i, ci := range comp.Cons {
		_, nr, _ := arity(cons[ci].Kind)
		rowsOf[i] = rows
		rows += nr
	}
	comp.Status = Unsolved
	if np > MaxParams || rows == 0 || rows*np > maxJacobian {
		return comp
	}
	x := make([]float64, np)
	x0 := make([]float64, np)
	for i, p := range comp.Params {
		x[i], x0[i] = out[p], start[p]
	}
	f := make([]float64, rows)
	jac := make([][]float64, rows)
	for i := range jac {
		jac[i] = make([]float64, np)
	}
	evaluate := func(x []float64, withJ bool) {
		for i, ci := range comp.Cons {
			c := cons[ci]
			residuals(c, x, local, f[rowsOf[i]:], jacRows(jac, rowsOf[i], withJ))
		}
	}
	norm := func() float64 {
		s := 0.0
		for _, v := range f {
			s += v * v
		}
		return s
	}
	tol := 1e-10 * sketchSize(x)
	mu := 1e-3
	cost := 0.0
	evaluate(x, true)
	cost = norm()
	for it := 0; it < MaxIter; it++ {
		comp.Iterations = it
		if *work += rows*np + np*np; *work > maxWork {
			return comp
		}
		if math.Sqrt(cost) <= tol {
			break
		}
		// (J'J + mu I) d = -J'f, plus a pull towards the starting values so that what is free moves little.
		a := make([][]float64, np)
		b := make([]float64, np)
		for i := 0; i < np; i++ {
			a[i] = make([]float64, np)
		}
		for r := 0; r < rows; r++ {
			for i, ji := range jac[r] {
				if ji == 0 {
					continue
				}
				b[i] -= ji * f[r]
				for k, jk := range jac[r] {
					a[i][k] += ji * jk
				}
			}
		}
		improved := false
		for try := 0; try < 12 && !improved; try++ {
			m := make([][]float64, np)
			for i := range m {
				m[i] = append(append(make([]float64, 0, np+1), a[i]...), b[i]-1e-12*(x[i]-x0[i]))
				m[i][i] += mu
			}
			d, ok := gauss(m, work)
			if *work > maxWork {
				return comp
			}
			if !ok {
				mu *= 10
				continue
			}
			nx := make([]float64, np)
			for i := range nx {
				nx[i] = x[i] + d[i]
			}
			save := append([]float64(nil), f...)
			evaluate(nx, false)
			if nc := norm(); nc < cost && !math.IsNaN(nc) {
				x, cost, improved = nx, nc, true
				mu = math.Max(mu/3, 1e-12)
			} else {
				copy(f, save)
				mu *= 10
			}
		}
		evaluate(x, true)
		if !improved {
			break
		}
	}
	var ok bool
	if comp.Rank, comp.Redundant, ok = analyse(jac, np, comp, cons, rowsOf, work); !ok {
		comp.Status = Unsolved
		return comp
	}
	comp.DOF = np - comp.Rank
	for _, v := range x {
		if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > 1e15 {
			comp.Status = Unsolved
			return comp
		}
	}
	if math.Sqrt(norm()) > math.Max(tol, 1e-7*sketchSize(x)) {
		comp.Status = Conflict
		comp.Conflicting = append(comp.Conflicting, comp.Redundant...)
		if len(comp.Conflicting) == 0 {
			comp.Status = Unsolved
		}
		return comp
	}
	for i, p := range comp.Params {
		out[p] = x[i]
	}
	switch {
	case len(comp.Redundant) > 0:
		comp.Status = Over
	case comp.DOF == 0:
		comp.Status = Full
	default:
		comp.Status = Under
	}
	return comp
}

func jacRows(jac [][]float64, at int, with bool) [][]float64 {
	if !with {
		return nil
	}
	return jac[at:]
}

// sketchSize is the scale of the numbers, to which the tolerance is relative.
func sketchSize(x []float64) float64 {
	m := 1.0
	for _, v := range x {
		if a := math.Abs(v); a > m {
			m = a
		}
	}
	return m
}

// gauss solves the augmented system m (n rows, n+1 columns) by elimination with partial pivoting.
func gauss(m [][]float64, work *int) ([]float64, bool) {
	n := len(m)
	for c := 0; c < n; c++ {
		p := c
		for r := c + 1; r < n; r++ {
			if math.Abs(m[r][c]) > math.Abs(m[p][c]) {
				p = r
			}
		}
		if math.Abs(m[p][c]) < 1e-300 {
			return nil, false
		}
		m[c], m[p] = m[p], m[c]
		for r := c + 1; r < n; r++ {
			k := m[r][c] / m[c][c]
			if k == 0 {
				continue
			}
			if *work += n - c; *work > maxWork {
				return nil, false
			}
			for j := c; j <= n; j++ {
				m[r][j] -= k * m[c][j]
			}
		}
	}
	x := make([]float64, n)
	for r := n - 1; r >= 0; r-- {
		s := m[r][n]
		for j := r + 1; j < n; j++ {
			s -= m[r][j] * x[j]
		}
		x[r] = s / m[r][r]
		if math.IsNaN(x[r]) || math.IsInf(x[r], 0) {
			return nil, false
		}
	}
	return x, true
}

// analyse is the rank of the Jacobian, by elimination with pivoting row by row in the order of the
// constraints: a constraint whose rows reduce to nothing against the earlier ones is redundant. It
// returns the rank and the redundant constraints (by index into the constraints of the problem).
func analyse(jac [][]float64, np int, comp Component, cons []Constraint, rowsOf []int, work *int) (int, []int, bool) {
	basis := make([][]float64, 0, np)
	pivots := make([]int, 0, np)
	scale := 1e-9
	for _, r := range jac {
		for _, v := range r {
			if a := math.Abs(v); a > scale*1e9 {
				scale = a * 1e-9
			}
		}
	}
	var red []int
	for i, ci := range comp.Cons {
		_, nr, _ := arity(cons[ci].Kind)
		dep := false
		for k := 0; k < nr; k++ {
			row := append([]float64(nil), jac[rowsOf[i]+k]...)
			for b, br := range basis {
				if f := row[pivots[b]]; f != 0 {
					if *work += np; *work > maxWork {
						return 0, nil, false
					}
					for j := range row {
						row[j] -= f * br[j]
					}
				}
			}
			pi, pv := -1, 0.0
			for j, v := range row {
				if math.Abs(v) > pv {
					pi, pv = j, math.Abs(v)
				}
			}
			if pi < 0 || pv <= scale*1e3 {
				dep = true
				continue
			}
			d := row[pi]
			for j := range row {
				row[j] /= d
			}
			basis, pivots = append(basis, row), append(pivots, pi)
		}
		if dep {
			red = append(red, ci)
		}
	}
	return len(basis), red, true
}
