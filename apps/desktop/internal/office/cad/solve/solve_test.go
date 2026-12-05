package solve

import (
	"math"
	"math/rand"
	"testing"
)

func resid(c Constraint, x []float64) []float64 {
	local := map[int]int{}
	xs := make([]float64, len(c.P))
	for i, p := range c.P {
		local[p] = i
		xs[i] = x[p]
	}
	_, rows, _ := arity(c.Kind)
	f := make([]float64, rows)
	// the constraint reads the global indices through local; remap to a compact vector
	cc := c
	cc.P = make([]int, len(c.P))
	for i := range c.P {
		cc.P[i] = i
	}
	l2 := map[int]int{}
	for i := range c.P {
		l2[i] = i
	}
	residuals(cc, xs, l2, f, nil)
	return f
}

func satisfied(t *testing.T, x []float64, cons []Constraint) {
	t.Helper()
	for i, c := range cons {
		for _, v := range resid(c, x) {
			if math.Abs(v) > 1e-8 {
				t.Fatalf("constraint %d (kind %d) off by %g at %v", i, c.Kind, v, x)
			}
		}
	}
}

func TestHorizontalAndDistance(t *testing.T) {
	x := []float64{0, 0, 5, 3}
	cons := []Constraint{{Kind: Horizontal, P: []int{0, 1, 2, 3}}, {Kind: Distance, P: []int{0, 1, 2, 3}, V: 10}}
	r := Solve(x, cons)
	c := r.Components[0]
	if c.Status != Under || c.Rank != 2 || c.DOF != 2 {
		t.Fatalf("%+v", c)
	}
	satisfied(t, r.X, cons)
}

// The 3-4-5 triangle: A held, AB horizontal and 3 long, AC 4, BC 5.
func TestTriangle345(t *testing.T) {
	x := []float64{0.2, -0.1, 2.5, 0.4, 0.5, 3} // A B C
	cons := []Constraint{
		{Kind: Value, P: []int{0}, V: 0}, {Kind: Value, P: []int{1}, V: 0},
		{Kind: Horizontal, P: []int{0, 1, 2, 3}},
		{Kind: Distance, P: []int{0, 1, 2, 3}, V: 3},
		{Kind: Distance, P: []int{0, 1, 4, 5}, V: 4},
		{Kind: Distance, P: []int{2, 3, 4, 5}, V: 5},
	}
	r := Solve(x, cons)
	c := r.Components[0]
	if c.Status != Full || c.DOF != 0 || c.Rank != 6 {
		t.Fatalf("%+v", c)
	}
	satisfied(t, r.X, cons)
	if math.Abs(r.X[4]) > 1e-6 || math.Abs(r.X[5]-4) > 1e-6 { // C above A, at (0, 4): the right angle
		t.Fatalf("%v", r.X)
	}
	// A right angle on top is redundant and consistent: Over, nothing conflicts.
	over := append(append([]Constraint(nil), cons...), Constraint{Kind: Perpendicular, P: []int{0, 1, 2, 3, 0, 1, 4, 5}})
	ro := Solve(x, over)
	if oc := ro.Components[0]; oc.Status != Over || len(oc.Redundant) != 1 || oc.Redundant[0] != 6 || oc.DOF != 0 {
		t.Fatalf("%+v", oc)
	}
	// Solving the answer again changes nothing.
	again := Solve(r.X, cons)
	for i := range again.X {
		if math.Abs(again.X[i]-r.X[i]) > 1e-6 {
			t.Fatalf("not idempotent: %v %v", again.X, r.X)
		}
	}
}

func TestSquareWithDiagonal(t *testing.T) {
	// four corners, sides horizontal/vertical, one side 10, the diagonal perpendicular to nothing: just
	// check that the square closes and the diagonal is 10*sqrt(2)
	x := []float64{0, 0, 9, 1, 11, 9, -1, 10} // A B C D
	cons := []Constraint{
		{Kind: Value, P: []int{0}, V: 0}, {Kind: Value, P: []int{1}, V: 0},
		{Kind: Horizontal, P: []int{0, 1, 2, 3}}, {Kind: Vertical, P: []int{2, 3, 4, 5}},
		{Kind: Horizontal, P: []int{6, 7, 4, 5}}, {Kind: Vertical, P: []int{0, 1, 6, 7}},
		{Kind: Distance, P: []int{0, 1, 2, 3}, V: 10},
		{Kind: EqualLength, P: []int{0, 1, 2, 3, 2, 3, 4, 5}},
	}
	r := Solve(x, cons)
	if r.Components[0].Status != Full {
		t.Fatalf("%+v", r.Components[0])
	}
	satisfied(t, r.X, cons)
	if d := math.Hypot(r.X[4]-r.X[0], r.X[5]-r.X[1]); math.Abs(d-10*math.Sqrt2) > 1e-6 {
		t.Fatalf("diagonal %g", d)
	}
}

func TestTangents(t *testing.T) {
	// circle (cx cy r) tangent to the line y=0 through (0,0)-(10,0), radius 2: centre at y = 2
	x := []float64{0, 0, 10, 0, 5, 3, 2}
	cons := []Constraint{{Kind: Value, P: []int{0}, V: 0}, {Kind: Value, P: []int{1}, V: 0}, {Kind: Value, P: []int{2}, V: 10}, {Kind: Value, P: []int{3}, V: 0},
		{Kind: Value, P: []int{6}, V: 2}, {Kind: TangentLineCircle, P: []int{0, 1, 2, 3, 4, 5, 6}}}
	r := Solve(x, cons)
	if math.Abs(r.X[5]-2) > 1e-6 && math.Abs(r.X[5]+2) > 1e-6 {
		t.Fatalf("centre %v", r.X)
	}
	// two circles tangent outside: radii 3 and 4, the first fixed at the origin
	y := []float64{0, 0, 3, 9, 1, 4}
	tc := []Constraint{{Kind: Value, P: []int{0}, V: 0}, {Kind: Value, P: []int{1}, V: 0}, {Kind: Value, P: []int{2}, V: 3}, {Kind: Value, P: []int{5}, V: 4},
		{Kind: TangentCircles, P: []int{0, 1, 2, 3, 4, 5}, V: 1}}
	r = Solve(y, tc)
	if d := math.Hypot(r.X[3], r.X[4]); math.Abs(d-7) > 1e-6 {
		t.Fatalf("distance of the centres %g", d)
	}
	// inside: distance of the centres = r1 - r2 = 3 - 1
	z := []float64{0, 0, 3, 5, 0, 1}
	ti := []Constraint{{Kind: Value, P: []int{0}, V: 0}, {Kind: Value, P: []int{1}, V: 0}, {Kind: Value, P: []int{2}, V: 3}, {Kind: Value, P: []int{5}, V: 1},
		{Kind: TangentCircles, P: []int{0, 1, 2, 3, 4, 5}, V: -1}}
	r = Solve(z, ti)
	if d := math.Hypot(r.X[3], r.X[4]); math.Abs(d-2) > 1e-6 {
		t.Fatalf("internal tangent: distance of the centres %g", d)
	}
}

func TestAngleParallelDiff(t *testing.T) {
	x := []float64{0, 0, 10, 0, 0, 0, 7, 7}
	cons := []Constraint{{Kind: Value, P: []int{0}, V: 0}, {Kind: Value, P: []int{1}, V: 0}, {Kind: Value, P: []int{2}, V: 10}, {Kind: Value, P: []int{3}, V: 0},
		{Kind: Value, P: []int{4}, V: 0}, {Kind: Value, P: []int{5}, V: 0}, {Kind: Angle, P: []int{0, 1, 2, 3, 4, 5, 6, 7}, V: math.Pi / 3}}
	r := Solve(x, cons)
	if a := math.Atan2(r.X[7], r.X[6]); math.Abs(a-math.Pi/3) > 1e-6 {
		t.Fatalf("angle %g", a)
	}
	p := []float64{0, 0, 10, 0, 1, 5, 9, 7}
	pc := []Constraint{{Kind: Value, P: []int{0}, V: 0}, {Kind: Value, P: []int{1}, V: 0}, {Kind: Value, P: []int{2}, V: 10}, {Kind: Value, P: []int{3}, V: 0},
		{Kind: Parallel, P: []int{0, 1, 2, 3, 4, 5, 6, 7}}}
	r = Solve(p, pc)
	satisfied(t, r.X, pc)
	d := []float64{4, 9}
	r = Solve(d, []Constraint{{Kind: Diff, P: []int{0, 1}}})
	if math.Abs(r.X[0]-r.X[1]) > 1e-8 || math.Abs(r.X[0]-6.5) > 1e-6 { // least movement: they meet in the middle
		t.Fatalf("%v", r.X)
	}
}

func TestConflictLeavesTheGeometryAlone(t *testing.T) {
	x := []float64{0, 0, 10, 1}
	cons := []Constraint{{Kind: Horizontal, P: []int{0, 1, 2, 3}}, {Kind: Vertical, P: []int{0, 1, 2, 3}}, {Kind: Distance, P: []int{0, 1, 2, 3}, V: 10}}
	r := Solve(x, cons)
	c := r.Components[0]
	if c.Status != Conflict || len(c.Conflicting) == 0 {
		t.Fatalf("%+v", c)
	}
	for i := range x {
		if r.X[i] != x[i] {
			t.Fatalf("a conflict must not move anything: %v", r.X)
		}
	}
}

func TestComponentsAreSeparate(t *testing.T) {
	x := []float64{0, 0, 5, 1, 100, 100, 103, 99}
	cons := []Constraint{{Kind: Horizontal, P: []int{0, 1, 2, 3}}, {Kind: Vertical, P: []int{4, 5, 6, 7}}}
	r := Solve(x, cons)
	if len(r.Components) != 2 || r.Components[0].DOF != 3 || r.Components[1].DOF != 3 {
		t.Fatalf("%+v", r.Components)
	}
}

func TestHostileInputs(t *testing.T) {
	nan, inf := math.NaN(), math.Inf(1)
	x := []float64{0, 0, 0, 0, 1e300, -1e300, 5, 5}
	for _, c := range []Constraint{
		{Kind: 0, P: []int{0}}, {Kind: Distance, P: []int{0, 1, 2}}, {Kind: Distance, P: []int{0, 1, 2, 99}, V: 1}, {Kind: Distance, P: []int{0, 1, 2, 3}, V: nan},
		{Kind: Distance, P: []int{0, 1, 2, 3}, V: inf}, {Kind: Distance, P: []int{0, 1, 2, 3}, V: 1e13}, {Kind: Distance, P: []int{-1, 1, 2, 3}, V: 1},
		{Kind: Parallel, P: []int{0, 1, 2, 3, 0, 1, 2, 3}}, // zero-length segments
		{Kind: Angle, P: []int{0, 1, 2, 3, 0, 1, 2, 3}, V: 1}, {Kind: TangentLineCircle, P: []int{0, 1, 2, 3, 4, 5, 6}},
		{Kind: Distance, P: []int{0, 1, 4, 5}, V: 1},
	} {
		r := Solve(x, []Constraint{c})
		for _, v := range r.X {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				t.Fatalf("%+v: not finite", c)
			}
		}
	}
	if r := Solve(nil, nil); len(r.Components) != 0 {
		t.Fatal("empty")
	}
}

func TestRandomSystemsStayFinite(t *testing.T) {
	rng := rand.New(rand.NewSource(7)) //nolint:gosec // a fixed seed for a reproducible test
	kinds := []Kind{Horizontal, Distance, Coincident, Vertical, Parallel, Perpendicular, TangentLineCircle, TangentCircles, EqualLength, Diff, Value, Angle}
	for n := 0; n < 300; n++ {
		np := 2 + rng.Intn(24)
		x := make([]float64, np)
		for i := range x {
			x[i] = rng.NormFloat64() * 20
		}
		var cons []Constraint
		for i := rng.Intn(14); i >= 0; i-- {
			k := kinds[rng.Intn(len(kinds))]
			na, _, _ := arity(k)
			p := make([]int, na)
			for j := range p {
				p[j] = rng.Intn(np)
			}
			cons = append(cons, Constraint{Kind: k, P: p, V: rng.NormFloat64() * 10})
		}
		r := Solve(x, cons)
		for _, v := range r.X {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				t.Fatalf("round %d: not finite", n)
			}
		}
		for _, c := range r.Components {
			if c.Status == Conflict || c.Status == Unsolved {
				continue
			}
			if c.Rank+c.DOF != len(c.Params) || c.Rank < 0 {
				t.Fatalf("round %d: rank %d dof %d of %d", n, c.Rank, c.DOF, len(c.Params))
			}
		}
		for _, c := range r.Components { // a solved component satisfies its constraints
			if c.Status == Conflict || c.Status == Unsolved {
				continue
			}
			for _, ci := range c.Cons {
				for _, v := range resid(cons[ci], r.X) {
					if math.Abs(v) > 1e-5*math.Max(1, sketchSize(r.X)) {
						t.Fatalf("round %d: constraint %d (kind %d) off by %g", n, ci, cons[ci].Kind, v)
					}
				}
			}
		}
	}
}

func FuzzSolve(f *testing.F) {
	f.Add([]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12})
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) < 4 || len(data) > 400 {
			return
		}
		np := 1 + int(data[0])%16
		x := make([]float64, np)
		for i := range x {
			x[i] = float64(int(data[(i+1)%len(data)])-128) * 3
		}
		var cons []Constraint
		for i := 1; i+3 < len(data); i += 4 {
			k := Kind(data[i] % 14)
			na, _, _ := arity(k)
			p := make([]int, na)
			for j := range p {
				p[j] = int(data[(i+1+j)%len(data)]) % (np + 1)
			}
			cons = append(cons, Constraint{Kind: k, P: p, V: float64(int(data[i+2])-128) / 8})
		}
		r := Solve(x, cons)
		for _, v := range r.X {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				t.Fatal("not finite")
			}
		}
	})
}

func TestOversizedJacobianIsUnsolvedAtOnce(t *testing.T) {
	const n = 1000
	x := make([]float64, n)
	var cons []Constraint
	for k := 0; k < 5; k++ { // 5000 rows of 1000 unknowns: over the memory the solver allows itself
		for i := 0; i+1 < n; i++ {
			cons = append(cons, Constraint{Kind: Diff, P: []int{i, i + 1}, V: float64(k)})
		}
	}
	r := Solve(x, cons)
	if len(r.Components) != 1 || r.Components[0].Status != Unsolved {
		t.Fatalf("%+v", r.Components[0].Status)
	}
	for _, v := range r.X {
		if v != 0 {
			t.Fatal("an unsolved component must not move")
		}
	}
}
