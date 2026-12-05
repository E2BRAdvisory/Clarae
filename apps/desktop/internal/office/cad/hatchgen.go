package cad

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"clarae/apps/desktop/internal/office/cad/dxf"
	"clarae/apps/desktop/internal/office/cad/geom"
)

// ---- boundaries of a new hatch ----

// Limits of the search of the boundary around a point (hostile input: a drawing of half a million
// entities must not make the op run for minutes).
const (
	maxHatchEntities = 50_000
	maxHatchSegments = 400_000
	maxHatchTests    = 30_000_000
	maxHatchLoops    = 5_000
)

func pathFlags(first bool, poly bool) int {
	f := 0
	if first {
		f |= 1
	}
	if poly {
		f |= 2
	}
	return f
}

// polyPath is a boundary path made of a closed polyline (with bulges).
func polyPath(vs []geom.Vertex, first bool) []dxf.Pair {
	bulge := 0
	for _, v := range vs {
		if v.Bulge != 0 {
			bulge = 1
		}
	}
	ps := []dxf.Pair{{Code: 92, Value: fmt.Sprint(pathFlags(first, true))}, {Code: 72, Value: fmt.Sprint(bulge)}, {Code: 73, Value: "1"}, {Code: 93, Value: fmt.Sprint(len(vs))}}
	for _, v := range vs {
		ps = append(ps, fp(10, v.P.X), fp(20, v.P.Y))
		if bulge == 1 {
			ps = append(ps, fp(42, v.Bulge))
		}
	}
	return append(ps, dxf.Pair{Code: 97, Value: "0"})
}

func edgePath(first bool, edge ...dxf.Pair) []dxf.Pair {
	ps := []dxf.Pair{{Code: 92, Value: fmt.Sprint(pathFlags(first, false))}, {Code: 93, Value: "1"}}
	ps = append(ps, edge...)
	return append(ps, dxf.Pair{Code: 97, Value: "0"})
}

// entityLoop makes the boundary path of a closed entity (circle, closed polyline, full ellipse,
// closed spline). ok is false for anything else.
func (d *Drawing) entityLoop(e *ent, first bool) ([]dxf.Pair, bool) {
	o := e.obj
	if !e.extrusionEditable() || e.paper {
		return nil, false
	}
	m := e.ocs()
	switch e.kind {
	case kCircle:
		a := wcsArc(geom.Circle(pt(o, 10, 20), o.Float(40, 0)), m)
		if !(a.R > geom.Eps) {
			return nil, false
		}
		return edgePath(first, dxf.Pair{Code: 72, Value: "2"}, fp(10, a.C.X), fp(20, a.C.Y), fp(40, a.R), fp(50, 0), fp(51, 360), dxf.Pair{Code: 73, Value: "1"}), true
	case kLWPoly, kPoly2D:
		vs := append([]geom.Vertex(nil), e.wcsVertices()...)
		closed := isClosed(o)
		if n := len(vs); n >= 3 && !closed && vs[0].P.Dist(vs[n-1].P) < geom.Eps && vs[n-1].Bulge == 0 {
			vs = vs[:n-1]
			closed = true
		}
		if !closed || len(vs) < 2 || (len(vs) == 2 && vs[0].Bulge == 0 && vs[1].Bulge == 0) {
			return nil, false
		}
		return polyPath(vs, first), true
	case kEllipse:
		el, ok := worldEllipse(e)
		if !ok || el.Sweep() < 2*math.Pi-1e-9 {
			return nil, false
		}
		return edgePath(first, dxf.Pair{Code: 72, Value: "3"}, fp(10, el.C.X), fp(20, el.C.Y), fp(11, el.Major.X), fp(21, el.Major.Y),
			fp(40, el.Ratio), fp(50, 0), fp(51, 360), dxf.Pair{Code: 73, Value: "1"}), true
	case kSpline:
		s, _ := splineOf(o)
		if s == nil || len(s.Ctrl) < 3 {
			return nil, false
		}
		n := len(s.Ctrl)
		if o.Int(70, 0)&1 == 0 && s.Ctrl[0].Dist(s.Ctrl[n-1]) > geom.Eps {
			return nil, false
		}
		rational := 0
		if len(s.Weights) == n {
			rational = 1
		}
		ps := []dxf.Pair{{Code: 72, Value: "4"}, {Code: 94, Value: fmt.Sprint(s.Degree)}, {Code: 73, Value: fmt.Sprint(rational)}, {Code: 74, Value: "0"},
			{Code: 95, Value: fmt.Sprint(len(s.Knots))}, {Code: 96, Value: fmt.Sprint(n)}}
		for _, k := range s.Knots {
			ps = append(ps, fp(40, k))
		}
		for i, c := range s.Ctrl {
			ps = append(ps, fp(10, c.X), fp(20, c.Y))
			if rational == 1 {
				ps = append(ps, fp(42, s.Weights[i]))
			}
		}
		if dxf.VersionNumber(d.writeVersion()) >= 1024 {
			ps = append(ps, dxf.Pair{Code: 97, Value: "0"}) // no fit data: written from R2010 on
		}
		return edgePath(first, ps...), true
	}
	return nil, false
}

// ---- the area around a point ----

// hseg is a piece of a curve of the drawing: a straight piece, possibly a chord of an arc (arc >= 0
// is the index in the arcs of the search).
type hseg struct {
	a, b geom.Pt
	arc  int
}

type hsearch struct {
	segs []hseg
	arcs []geom.Arc
	tol  float64
}

// collect adds the curves of an entity to the search. It reports false for an entity that is not a
// boundary (ignored) and an error when a limit is passed.
func (s *hsearch) collect(e *ent) error {
	o := e.obj
	if e.paper || !e.extrusionEditable() {
		return nil
	}
	add := func(pts []geom.Pt, arc int) error {
		for i := 0; i+1 < len(pts); i++ {
			if pts[i] == pts[i+1] || !finiteAll(pts[i].X, pts[i].Y, pts[i+1].X, pts[i+1].Y) {
				continue // finiteAll also refuses what would overflow the grid
			}
			s.segs = append(s.segs, hseg{pts[i], pts[i+1], arc})
		}
		if len(s.segs) > maxHatchSegments {
			return codedf("too-large", "the drawing has too many curves to find a boundary")
		}
		return nil
	}
	arcPts := func(a geom.Arc, reverse bool) []geom.Pt {
		pts := a.Tessellate(s.tol)
		if reverse {
			for i, j := 0, len(pts)-1; i < j; i, j = i+1, j-1 {
				pts[i], pts[j] = pts[j], pts[i]
			}
		}
		return pts
	}
	switch e.kind {
	case kLine:
		return add([]geom.Pt{pt(o, 10, 20), pt(o, 11, 21)}, -1)
	case kCircle:
		a := wcsArc(geom.Circle(pt(o, 10, 20), o.Float(40, 0)), e.ocs())
		if !(a.R > geom.Eps) {
			return nil
		}
		s.arcs = append(s.arcs, a)
		return add(arcPts(a, false), len(s.arcs)-1)
	case kArc:
		a := worldArc(e)
		if !(a.R > geom.Eps) {
			return nil
		}
		s.arcs = append(s.arcs, a)
		return add(arcPts(a, false), len(s.arcs)-1)
	case kLWPoly, kPoly2D:
		vs := e.wcsVertices()
		n := len(vs)
		closed := isClosed(o)
		for i := 0; i < n; i++ {
			if i+1 >= n && !closed {
				break
			}
			a, b := vs[i].P, vs[(i+1)%n].P
			if arc, cw, ok := geom.BulgeArc(a, b, vs[i].Bulge); ok {
				s.arcs = append(s.arcs, arc)
				if err := add(arcPts(arc, cw), len(s.arcs)-1); err != nil {
					return err
				}
			} else if err := add([]geom.Pt{a, b}, -1); err != nil {
				return err
			}
		}
	case kEllipse:
		if el, ok := worldEllipse(e); ok {
			pts := el.Tessellate(s.tol)
			if el.Sweep() >= 2*math.Pi-1e-9 && len(pts) > 1 && pts[0] != pts[len(pts)-1] {
				pts = append(pts, pts[0])
			}
			return add(pts, -1)
		}
	case kSpline:
		sp, fit := splineOf(o)
		if sp != nil {
			return add(sp.Tessellate(64), -1)
		}
		return add(fit, -1)
	}
	return nil
}

type hface struct {
	ring []geom.Pt
	half []int // half-edges of the cycle, in order
	area float64
	comp int
}

// findLoops finds the boundary of the area around p: the face of the planar graph of the curves that
// holds p, and the outlines of the other connected pieces inside it (the islands, normal style).
func (s *hsearch) findLoops(p geom.Pt, work *int) ([][]geom.Vertex, error) {
	if len(s.segs) == 0 {
		return nil, codedf("hatch-no-boundary", "there is nothing to find a boundary in")
	}
	box := geom.EmptyBox()
	for _, g := range s.segs {
		box.Add(g.a)
		box.Add(g.b)
	}
	diag := math.Hypot(box.Width(), box.Height())
	eps := math.Max(diag*1e-9, 1e-9)
	g := newNoder(s.segs, eps)
	if err := g.run(work); err != nil {
		return nil, err
	}
	// edges between nodes, without duplicates
	type ekey struct{ u, v int }
	seen := map[ekey]bool{}
	var eu, ev, ea []int
	for _, ps := range g.pieces {
		if ps.u == ps.v {
			continue
		}
		k := ekey{ps.u, ps.v}
		if k.u > k.v {
			k.u, k.v = k.v, k.u
		}
		if seen[k] {
			continue
		}
		seen[k] = true
		eu, ev, ea = append(eu, ps.u), append(ev, ps.v), append(ea, ps.arc)
	}
	nn := len(g.nodes)
	// prune the dangling edges
	deg := make([]int, nn)
	adj := make([][]int, nn)
	for i := range eu {
		deg[eu[i]]++
		deg[ev[i]]++
		adj[eu[i]] = append(adj[eu[i]], i)
		adj[ev[i]] = append(adj[ev[i]], i)
	}
	alive := make([]bool, len(eu))
	for i := range alive {
		alive[i] = true
	}
	var queue []int
	for v := 0; v < nn; v++ {
		if deg[v] == 1 {
			queue = append(queue, v)
		}
	}
	for len(queue) > 0 {
		v := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		if deg[v] != 1 {
			continue
		}
		for _, e := range adj[v] {
			if !alive[e] {
				continue
			}
			alive[e] = false
			deg[eu[e]]--
			deg[ev[e]]--
			other := eu[e]
			if other == v {
				other = ev[e]
			}
			if deg[other] == 1 {
				queue = append(queue, other)
			}
		}
	}
	// half-edges: 2e goes from eu to ev, 2e+1 back
	head := func(h int) int {
		if h&1 == 0 {
			return ev[h>>1]
		}
		return eu[h>>1]
	}
	tail := func(h int) int { return head(h ^ 1) }
	out := make([][]int, nn)
	for e := range eu {
		if alive[e] {
			out[eu[e]] = append(out[eu[e]], 2*e)
			out[ev[e]] = append(out[ev[e]], 2*e+1)
		}
	}
	angleOf := func(h int) float64 {
		a, b := g.nodes[tail(h)], g.nodes[head(h)]
		return math.Atan2(b.Y-a.Y, b.X-a.X)
	}
	posIn := make([]int, 2*len(eu))
	for v := range out {
		hs := out[v]
		sort.Slice(hs, func(i, j int) bool { return angleOf(hs[i]) < angleOf(hs[j]) })
		for i, h := range hs {
			posIn[h] = i
		}
	}
	next := func(h int) int {
		tw := h ^ 1
		l := out[head(h)]
		return l[(posIn[tw]-1+len(l))%len(l)]
	}
	// components
	uf := make([]int, nn)
	for i := range uf {
		uf[i] = i
	}
	find := func(x int) int {
		for uf[x] != x {
			uf[x] = uf[uf[x]]
			x = uf[x]
		}
		return x
	}
	for e := range eu {
		if alive[e] {
			uf[find(eu[e])] = find(ev[e])
		}
	}
	// the faces
	visited := make([]bool, 2*len(eu))
	var faces []hface
	for e := range eu {
		if !alive[e] {
			continue
		}
		for _, h0 := range []int{2 * e, 2*e + 1} {
			if visited[h0] {
				continue
			}
			var f hface
			f.comp = find(tail(h0))
			for h := h0; !visited[h]; h = next(h) {
				visited[h] = true
				f.half = append(f.half, h)
				f.ring = append(f.ring, g.nodes[tail(h)])
				if len(f.half) > 4*len(eu)+4 {
					break
				}
			}
			a := 0.0
			for i, q := range f.ring {
				r := f.ring[(i+1)%len(f.ring)]
				a += q.X*r.Y - r.X*q.Y
			}
			f.area = a / 2
			faces = append(faces, f)
		}
	}
	// the face around p: the smallest one that holds it
	best := -1
	for i, f := range faces {
		if f.area > diag*diag*1e-14 && len(f.ring) >= 3 && geom.PointInRing(p, f.ring) {
			if best < 0 || f.area < faces[best].area {
				best = i
			}
		}
	}
	if best < 0 {
		return nil, codedf("hatch-no-boundary", "the point is not inside a closed area")
	}
	fb := faces[best]
	loops := [][]geom.Vertex{s.cycleVertices(g, fb.half, ea, tail)}
	// the islands: the outline of every other piece that lies inside the face
	for i, f := range faces {
		if i == best || f.area >= 0 || f.comp == fb.comp || len(f.ring) < 3 {
			continue
		}
		if geom.PointInRing(f.ring[0], fb.ring) {
			loops = append(loops, s.cycleVertices(g, f.half, ea, tail))
			if len(loops) > maxHatchLoops {
				return nil, codedf("too-large", "the area has too many islands")
			}
		}
	}
	return loops, nil
}

// cycleVertices makes a closed chain of vertices with bulges from the half-edges of a cycle: the runs
// of pieces that come from one arc become arcs (bulges), the others stay straight.
func (s *hsearch) cycleVertices(g *noder, half []int, ea []int, tail func(int) int) []geom.Vertex {
	n := len(half)
	arcOf := func(k int) int { return ea[half[k]>>1] }
	// start where a run begins
	start := 0
	for k := 0; k < n; k++ {
		if arcOf(k) < 0 || arcOf(k) != arcOf((k+n-1)%n) {
			start = k
			break
		}
	}
	var vs []geom.Vertex
	for i := 0; i < n; {
		k := (start + i) % n
		a := arcOf(k)
		if a < 0 {
			vs = append(vs, geom.Vertex{P: g.nodes[tail(half[k])]})
			i++
			continue
		}
		// a run of pieces of the same arc, cut into chunks of less than 3 radians
		c := s.arcs[a].C
		j := i
		for j < n && arcOf((start+j)%n) == a {
			j++
		}
		for i < j {
			chunkStart := i
			sweep := 0.0
			for i < j {
				kk := (start + i) % n
				p, q := g.nodes[tail(half[kk])], g.nodes[tail(half[(kk+1)%n])]
				da := math.Atan2(p.Sub(c).Cross(q.Sub(c)), p.Sub(c).Dot(q.Sub(c)))
				if i > chunkStart && math.Abs(sweep+da) > 3.0 {
					break
				}
				sweep += da
				i++
			}
			vs = append(vs, geom.Vertex{P: g.nodes[tail(half[(start+chunkStart)%n])], Bulge: math.Tan(sweep / 4)})
		}
	}
	return vs
}

// ---- the planar graph ----

type piece struct{ u, v, arc int }

// noder cuts the segments at their intersections and gives the end points node numbers.
type noder struct {
	segs   []hseg
	eps    float64
	nodes  []geom.Pt
	cells  map[[2]int64][]int
	cut    [][]float64 // per segment: the parameters it is cut at
	cutPt  [][]geom.Pt
	pieces []piece
}

func newNoder(segs []hseg, eps float64) *noder {
	return &noder{segs: segs, eps: eps, cells: map[[2]int64][]int{}}
}

func (g *noder) node(p geom.Pt) int {
	cs := g.eps * 4
	cx, cy := int64(math.Floor(p.X/cs)), int64(math.Floor(p.Y/cs))
	for dx := int64(-1); dx <= 1; dx++ {
		for dy := int64(-1); dy <= 1; dy++ {
			for _, i := range g.cells[[2]int64{cx + dx, cy + dy}] {
				if g.nodes[i].Dist(p) <= g.eps {
					return i
				}
			}
		}
	}
	g.nodes = append(g.nodes, p)
	g.cells[[2]int64{cx, cy}] = append(g.cells[[2]int64{cx, cy}], len(g.nodes)-1)
	return len(g.nodes) - 1
}

func (g *noder) run(work *int) error {
	n := len(g.segs)
	g.cut = make([][]float64, n)
	g.cutPt = make([][]geom.Pt, n)
	// a grid over the boxes of the segments
	box := geom.EmptyBox()
	totalLen := 0.0
	for _, s := range g.segs {
		box.Add(s.a)
		box.Add(s.b)
		totalLen += s.a.Dist(s.b)
	}
	cell := math.Max(totalLen/float64(n)*2, math.Max(box.Width(), box.Height())/512)
	if !(cell > 0) {
		cell = 1
	}
	const maxSpan = 64
	grid := map[[2]int64][]int{}
	var long []int
	cellOf := func(v float64) int64 { return int64(math.Floor(v / cell)) }
	for i, s := range g.segs {
		x0, x1 := cellOf(math.Min(s.a.X, s.b.X)-g.eps), cellOf(math.Max(s.a.X, s.b.X)+g.eps)
		y0, y1 := cellOf(math.Min(s.a.Y, s.b.Y)-g.eps), cellOf(math.Max(s.a.Y, s.b.Y)+g.eps)
		if (x1-x0+1)*(y1-y0+1) > maxSpan*maxSpan {
			long = append(long, i)
			continue
		}
		for x := x0; x <= x1; x++ {
			for y := y0; y <= y1; y++ {
				grid[[2]int64{x, y}] = append(grid[[2]int64{x, y}], i)
			}
		}
	}
	tested := map[int]int{}
	for i, s := range g.segs {
		x0, x1 := cellOf(math.Min(s.a.X, s.b.X)-g.eps), cellOf(math.Max(s.a.X, s.b.X)+g.eps)
		y0, y1 := cellOf(math.Min(s.a.Y, s.b.Y)-g.eps), cellOf(math.Max(s.a.Y, s.b.Y)+g.eps)
		test := func(j int) error {
			if j <= i || tested[j] == i+1 {
				return nil
			}
			tested[j] = i + 1
			if *work += 1; *work > maxHatchTests {
				return codedf("too-large", "the drawing has too many curves to find a boundary")
			}
			g.intersect(i, j)
			return nil
		}
		if (x1-x0+1)*(y1-y0+1) > maxSpan*maxSpan {
			for j := range g.segs {
				if err := test(j); err != nil {
					return err
				}
			}
			continue
		}
		for x := x0; x <= x1; x++ {
			for y := y0; y <= y1; y++ {
				for _, j := range grid[[2]int64{x, y}] {
					if err := test(j); err != nil {
						return err
					}
				}
			}
		}
		for _, j := range long {
			if err := test(j); err != nil {
				return err
			}
		}
	}
	// the pieces
	for i, s := range g.segs {
		type cp struct {
			t float64
			p geom.Pt
		}
		cps := []cp{{0, s.a}, {1, s.b}}
		for k, t := range g.cut[i] {
			cps = append(cps, cp{t, g.cutPt[i][k]})
		}
		sort.Slice(cps, func(a, b int) bool { return cps[a].t < cps[b].t })
		prev := g.node(cps[0].p)
		for k := 1; k < len(cps); k++ {
			cur := g.node(cps[k].p)
			if cur != prev {
				g.pieces = append(g.pieces, piece{prev, cur, s.arc})
			}
			prev = cur
		}
	}
	return nil
}

// intersect cuts segments i and j where they cross or touch. The chords of one arc (or of one
// polyline) that share an end point do not cut each other.
func (g *noder) intersect(i, j int) {
	a, b := g.segs[i], g.segs[j]
	r := a.b.Sub(a.a)
	s := b.b.Sub(b.a)
	la, lb := r.Len(), s.Len()
	if !(la > 0) || !(lb > 0) {
		return
	}
	den := r.Cross(s)
	q := b.a.Sub(a.a)
	if math.Abs(den) > 1e-12*la*lb {
		t := q.Cross(s) / den
		u := q.Cross(r) / den
		et, eu := g.eps/la, g.eps/lb
		if t < -et || t > 1+et || u < -eu || u > 1+eu {
			return
		}
		t, u = math.Max(0, math.Min(1, t)), math.Max(0, math.Min(1, u))
		p := a.a.Add(r.Mul(t))
		// an end point close to the crossing is the node itself
		for _, e := range []geom.Pt{a.a, a.b, b.a, b.b} {
			if e.Dist(p) <= g.eps {
				p = e
				break
			}
		}
		g.cut[i], g.cutPt[i] = append(g.cut[i], t), append(g.cutPt[i], p)
		g.cut[j], g.cutPt[j] = append(g.cut[j], u), append(g.cutPt[j], p)
		return
	}
	// parallel: the end points of one that lie on the other split it
	onSeg := func(p, c, d geom.Pt) (float64, bool) {
		dd, foot := geom.DistPtSeg(p, c, d)
		if dd > g.eps {
			return 0, false
		}
		return foot.Sub(c).Dot(d.Sub(c)) / d.Sub(c).Dot(d.Sub(c)), true
	}
	for _, p := range []geom.Pt{b.a, b.b} {
		if t, ok := onSeg(p, a.a, a.b); ok {
			g.cut[i], g.cutPt[i] = append(g.cut[i], t), append(g.cutPt[i], p)
		}
	}
	for _, p := range []geom.Pt{a.a, a.b} {
		if u, ok := onSeg(p, b.a, b.b); ok {
			g.cut[j], g.cutPt[j] = append(g.cut[j], u), append(g.cutPt[j], p)
		}
	}
}

// ---- the add hatch op ----

func (d *Drawing) addHatch(op *Op, common []dxf.Pair, acc *applyAcc) error {
	name := strings.ToUpper(strings.TrimSpace(op.Pattern))
	if name == "" {
		name = "SOLID"
	}
	scale, angle := 1.0, 0.0
	if op.PatternScale != nil {
		scale = *op.PatternScale
	}
	if op.PatternAngle != nil {
		angle = *op.PatternAngle
	}
	if !finiteAll(scale, angle) || !(scale > 0) || scale > 1e6 {
		return fmt.Errorf("invalid: hatch pattern scale or angle")
	}
	var lines []patDef
	if name != "SOLID" {
		var ok bool
		if lines, ok = patternLines(name, scale, angle); !ok {
			return fmt.Errorf("invalid: unknown hatch pattern %q", op.Pattern)
		}
	}
	var paths [][]dxf.Pair
	var seed *geom.Pt
	if len(op.Pts) >= 2 {
		p := geom.Pt{X: op.Pts[0], Y: op.Pts[1]}
		seed = &p
		loops, err := d.boundaryAround(p, op.IDs)
		if err != nil {
			return err
		}
		for i, vs := range loops {
			paths = append(paths, polyPath(vs, i == 0))
		}
	} else {
		if len(op.IDs) == 0 {
			return fmt.Errorf("invalid: a hatch needs closed entities or a point inside the area")
		}
		first := true
		for _, id := range op.IDs {
			e := d.ents[id]
			if e == nil || e.paper || d.lockedLayer(e.layer) {
				acc.skipped = append(acc.skipped, id)
				continue
			}
			path, ok := d.entityLoop(e, first)
			if !ok {
				acc.skipped = append(acc.skipped, id)
				continue
			}
			first = false
			paths = append(paths, path)
			if len(paths) > maxHatchLoops {
				return codedf("too-large", "too many boundary entities")
			}
		}
		if len(paths) == 0 {
			return codedf("hatch-no-boundary", "none of the entities is a closed curve")
		}
	}
	body := []dxf.Pair{fp(10, 0), fp(20, 0), fp(30, 0), fp(210, 0), fp(220, 0), fp(230, 1),
		{Code: 2, Value: name}, {Code: 70, Value: solidFlag(name)}, {Code: 71, Value: "0"}, {Code: 91, Value: fmt.Sprint(len(paths))}}
	for _, p := range paths {
		body = append(body, p...)
	}
	body = append(body, dxf.Pair{Code: 75, Value: "0"}, dxf.Pair{Code: 76, Value: "1"})
	if name != "SOLID" {
		body = append(body, patternPairs(lines, scale, angle)...)
	}
	if seed != nil {
		body = append(body, dxf.Pair{Code: 98, Value: "1"}, fp(10, seed.X), fp(20, seed.Y))
	} else {
		body = append(body, dxf.Pair{Code: 98, Value: "0"})
	}
	o, h := d.newObject("HATCH", "AcDbHatch", common, body...)
	d.addObject(o, h, acc)
	return nil
}

func solidFlag(name string) string {
	if name == "SOLID" {
		return "1"
	}
	return "0"
}

// boundaryAround finds the loops around p among the candidates (the ids, or the visible entities of
// model space).
func (d *Drawing) boundaryAround(p geom.Pt, ids []string) ([][]geom.Vertex, error) {
	var cands []*ent
	if len(ids) > 0 {
		for _, id := range ids {
			if e := d.ents[id]; e != nil && !e.paper {
				cands = append(cands, e)
			}
		}
	} else {
		for _, e := range d.byRid {
			if e == nil || e.paper {
				continue
			}
			if l := d.layerFor(e.layer); l != nil && !l.visible() {
				continue
			}
			cands = append(cands, e)
		}
	}
	if len(cands) > maxHatchEntities {
		return nil, codedf("too-large", "the drawing has too many entities to find a boundary")
	}
	box := geom.EmptyBox()
	for _, e := range cands {
		if e.bbox.Finite() {
			box = box.Union(e.bbox)
		}
	}
	box.Add(p)
	diag := math.Hypot(box.Width(), box.Height())
	s := &hsearch{tol: math.Max(diag*2e-5, 1e-9)}
	for _, e := range cands {
		if err := s.collect(e); err != nil {
			return nil, err
		}
	}
	work := 0
	return s.findLoops(p, &work)
}

// ---- setHatch ----

// hatchLayout finds where the pattern data of a HATCH are: the pairs [from, to) from 52 to the last
// pattern line (empty for a solid fill). ok is false for a hatch the editor does not understand.
func hatchLayout(o *dxf.Object) (from, to int, ok bool) {
	i91 := o.Index(91, 0)
	if i91 < 0 {
		return 0, 0, false
	}
	i75 := -1
	for i := i91; i < len(o.Pairs); i++ {
		if o.Pairs[i].Code == 75 {
			i75 = i
			break
		}
	}
	if i75 < 0 || i75+1 >= len(o.Pairs) || o.Pairs[i75+1].Code != 76 {
		return 0, 0, false
	}
	pos := i75 + 2
	if pos >= len(o.Pairs) || o.Pairs[pos].Code != 52 {
		return pos, pos, true
	}
	p := o.Pairs
	i := pos
	want := func(code int) (string, bool) {
		if i < len(p) && p[i].Code == code {
			i++
			return p[i-1].Value, true
		}
		return "", false
	}
	for _, c := range []int{52, 41, 77} {
		if _, ok := want(c); !ok {
			return 0, 0, false
		}
	}
	nv, ok := want(78)
	if !ok {
		return 0, 0, false
	}
	n := dxf.ParseInt(nv, -1)
	if n < 0 || n > 1000 {
		return 0, 0, false
	}
	for k := 0; k < n; k++ {
		for _, c := range []int{53, 43, 44, 45, 46} {
			if _, ok := want(c); !ok {
				return 0, 0, false
			}
		}
		dv, ok := want(79)
		if !ok {
			return 0, 0, false
		}
		nd := dxf.ParseInt(dv, -1)
		if nd < 0 || nd > 100 {
			return 0, 0, false
		}
		for m := 0; m < nd; m++ {
			if _, ok := want(49); !ok {
				return 0, 0, false
			}
		}
	}
	return pos, i, true
}

// hatchInfo describes a HATCH.
func hatchInfo(o *dxf.Object) HatchInfo {
	hi := HatchInfo{Pattern: o.Str(2, ""), Solid: o.Int(70, 0) == 1, Scale: 1, Loops: o.Int(91, 0), Gradient: o.Index(450, 0) >= 0}
	if from, to, ok := hatchLayout(o); ok && to > from {
		hi.Angle = dxf.ParseFloat(o.Pairs[from].Value, 0)
		hi.Scale = dxf.ParseFloat(o.Pairs[from+1].Value, 1)
	}
	return hi
}

// stripGradient removes the gradient groups (450 up to 470) of a HATCH.
func stripGradient(o *dxf.Object) {
	i0 := o.Index(450, 0)
	if i0 < 0 {
		return
	}
	end := i0
	for i := i0; i < len(o.Pairs); i++ {
		c := o.Pairs[i].Code
		if c >= 450 && c <= 470 || c == 63 || c == 421 {
			end = i + 1
			continue
		}
		break
	}
	o.Pairs = append(o.Pairs[:i0], o.Pairs[end:]...)
}

func (d *Drawing) opSetHatch(op *Op, acc *applyAcc) error {
	if len(op.IDs) == 0 {
		return fmt.Errorf("invalid: no entity")
	}
	if err := d.checkProps(op.Props); err != nil {
		return err
	}
	scale, angle := 0.0, 0.0
	if op.PatternScale != nil {
		scale = *op.PatternScale
		if !finiteAll(scale) || !(scale > 0) || scale > 1e6 {
			return fmt.Errorf("invalid: hatch pattern scale")
		}
	}
	if op.PatternAngle != nil {
		angle = *op.PatternAngle
		if !finiteAll(angle) {
			return fmt.Errorf("invalid: hatch pattern angle")
		}
	}
	name := strings.ToUpper(strings.TrimSpace(op.Pattern))
	if name != "" && name != "SOLID" {
		if _, ok := hatchLibrary[name]; !ok {
			return fmt.Errorf("invalid: unknown hatch pattern %q", op.Pattern)
		}
	}
	for _, id := range op.IDs {
		e := d.target(id, acc, false)
		if e == nil {
			continue
		}
		if e.kind != kHatch {
			acc.skipped = append(acc.skipped, id)
			continue
		}
		o := e.obj.Clone()
		if name != "" || op.PatternScale != nil || op.PatternAngle != nil {
			if !d.restyleHatch(&o, name, op.PatternScale != nil, scale, op.PatternAngle != nil, angle) {
				acc.skipped = append(acc.skipped, id)
				continue
			}
		}
		if op.Props != nil {
			applyProps(&o, op.Props)
		}
		d.setEnt(id, d.modified(e, &o))
	}
	return nil
}

// restyleHatch gives the HATCH a pattern (name, "" keeps the current one), scale and angle (the flags
// say whether they are given). It reports false when the hatch cannot take it.
func (d *Drawing) restyleHatch(o *dxf.Object, name string, hasScale bool, scale float64, hasAngle bool, angle float64) bool {
	from, to, ok := hatchLayout(o)
	if !ok {
		return false
	}
	cur := strings.ToUpper(o.Str(2, ""))
	curSolid := o.Int(70, 0) == 1
	curScale, curAngle := 1.0, 0.0
	if to > from {
		curAngle, curScale = dxf.ParseFloat(o.Pairs[from].Value, 0), dxf.ParseFloat(o.Pairs[from+1].Value, 1)
	}
	explicit := name != ""
	if !explicit {
		if curSolid {
			return false // a solid fill has no pattern to turn or scale
		}
		name = cur
	}
	if !hasScale {
		scale = curScale
	}
	if !hasAngle {
		angle = curAngle
	}
	var block []dxf.Pair
	flag := "1"
	if name != "SOLID" {
		lines, ok := patternLines(name, scale, angle)
		if !ok {
			return false // a pattern the library does not know cannot be regenerated
		}
		block = patternPairs(lines, scale, angle)
		flag = "0"
	}
	if explicit {
		stripGradient(o) // a pattern or a plain fill replaces the gradient
	}
	ps := append([]dxf.Pair(nil), o.Pairs[:from]...)
	ps = append(ps, block...)
	ps = append(ps, o.Pairs[to:]...)
	o.Pairs = ps
	o.Set(2, name)
	o.Set(70, flag)
	return true
}

// transformHatch applies a similarity (no mirror) to the pairs of a HATCH: the boundary paths, the
// seed points, and the pattern (the angle of the lines turns, their origins move, offsets, dashes and
// scale grow with the transform). It reports false for a hatch whose pairs it does not follow.
func transformHatch(o *dxf.Object, xf geom.Affine) bool {
	if !xf.IsSimilarity() || xf.Det() <= 0 {
		return false
	}
	s := xf.ScaleFactor()
	ang := geom.Deg(xf.Angle())
	p := o.Pairs
	first := true // the elevation (the first group 10) is not a point of the drawing
	poly := false
	edge := 0
	pairAt := func(i, c1, c2 int) bool {
		return i+1 < len(p) && p[i].Code == c1 && p[i+1].Code == c2
	}
	mapPair := func(i int, f func(geom.Pt) geom.Pt) {
		q := f(geom.Pt{X: dxf.ParseFloat(p[i].Value, 0), Y: dxf.ParseFloat(p[i+1].Value, 0)})
		p[i].Value, p[i+1].Value = dxf.FormatFloat(q.X), dxf.FormatFloat(q.Y)
	}
	scaleAt := func(i int, k float64) { p[i].Value = dxf.FormatFloat(dxf.ParseFloat(p[i].Value, 0) * k) }
	turnAt := func(i int) {
		v := math.Mod(dxf.ParseFloat(p[i].Value, 0)+ang, 360)
		if v < 0 {
			v += 360
		}
		p[i].Value = dxf.FormatFloat(v)
	}
	inPaths := false
	var oldStart, newStart float64
	for i := 0; i < len(p); i++ {
		switch p[i].Code {
		case 91:
			inPaths = true
		case 92:
			poly = dxf.ParseInt(p[i].Value, 0)&2 != 0
			edge = 0
		case 75:
			inPaths = false
		case 72:
			if inPaths && !poly {
				edge = dxf.ParseInt(p[i].Value, 0)
			}
		case 10:
			if !pairAt(i, 10, 20) {
				return false
			}
			if first {
				first = false
				continue
			}
			mapPair(i, xf.Apply)
		case 11:
			if pairAt(i, 11, 21) && inPaths {
				if edge == 3 {
					mapPair(i, xf.ApplyVec) // the major axis of an ellipse is a vector
				} else {
					mapPair(i, xf.Apply)
				}
			}
		case 40:
			if inPaths && edge == 2 {
				scaleAt(i, s) // the radius of an arc; the 40 of the other edges are ratios and knots
			}
		case 50:
			if inPaths && edge == 2 {
				oldStart = dxf.ParseFloat(p[i].Value, 0)
				turnAt(i)
				newStart = dxf.ParseFloat(p[i].Value, 0)
			}
		case 51:
			if inPaths && edge == 2 {
				if sweep := dxf.ParseFloat(p[i].Value, 0) - oldStart; sweep > 0 {
					p[i].Value = dxf.FormatFloat(newStart + sweep) // a whole circle stays 360 degrees long
				} else {
					turnAt(i)
				}
			}
		case 52, 53:
			turnAt(i)
		case 41:
			scaleAt(i, s)
		case 43:
			if !pairAt(i, 43, 44) {
				return false
			}
			mapPair(i, xf.Apply)
		case 45:
			if !pairAt(i, 45, 46) {
				return false
			}
			mapPair(i, xf.ApplyVec) // the offset between the lines is a vector in the world
		case 12, 13:
			if inPaths && edge == 4 && pairAt(i, p[i].Code, p[i].Code+10) {
				mapPair(i, xf.ApplyVec) // the tangents of a spline edge
			}
		case 49, 47:
			scaleAt(i, s)
		}
	}
	return true
}
