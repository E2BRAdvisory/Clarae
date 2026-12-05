package cad

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"clarae/apps/desktop/internal/office/cad/dxf"
	"clarae/apps/desktop/internal/office/cad/geom"
)

// The modify operations (trim, extend, fillet, chamfer, mirror, stretch, break, join, explode,
// setGeometry) all work the same way: read the geometry of an entity in world coordinates, compute the
// result, and write it back by editing the pairs of the entity (so every group the engine does not
// know stays) or by adding new entities with the same display properties. Everything goes through
// setEnt, so undo and redo are complete.
//
// Entities these operations rewrite from their geometry (trim, extend, break, join, fillet,
// chamfer) are LINE, ARC, CIRCLE and LWPOLYLINE in a world OCS; a polyline with per-vertex widths
// is left alone (it would lose them) and so is anything else: the id goes to Patch.Skipped.

const (
	pathTol  = 1e-9 // tolerance on path parameters
	joinTol  = 1e-6 // distance under which two ends are the same point
	maxEdges = 50_000
)

// edgeCurve is a boundary curve with whether it is taken as its whole line or circle.
type edgeCurve struct {
	c   geom.Curve
	ext bool
}

// hasVertexWidths reports whether a LWPOLYLINE has a start or end width on some vertex.
func hasVertexWidths(o *dxf.Object) bool {
	for _, p := range o.Pairs {
		if (p.Code == 40 || p.Code == 41) && dxf.ParseFloat(p.Value, 0) != 0 {
			return true
		}
	}
	return false
}

// entPath returns the path of a line, arc, circle or LWPOLYLINE whose points are in the world.
func entPath(e *ent) (geom.Path, bool) {
	if !e.ocs().IsIdentity() {
		return geom.Path{}, false
	}
	o := e.obj
	switch e.kind {
	case kLine:
		a, b := pt(o, 10, 20), pt(o, 11, 21)
		if a.Dist(b) < geom.Eps {
			return geom.Path{}, false
		}
		return geom.Path{V: []geom.Vertex{{P: a}, {P: b}}}, true
	case kCircle:
		if r := o.Float(40, 0); r > geom.Eps {
			return geom.CirclePath(pt(o, 10, 20), r), true
		}
	case kArc:
		r := o.Float(40, 0)
		if !(r > geom.Eps) {
			return geom.Path{}, false
		}
		a := geom.Arc{C: pt(o, 10, 20), R: r, A0: geom.Rad(o.Float(50, 0)), A1: geom.Rad(o.Float(51, 360))}
		if a.Sweep() > 2*math.Pi-1e-6 {
			return geom.CirclePath(a.C, r), true
		}
		return geom.ArcPath(a), true
	case kLWPoly:
		if hasVertexWidths(o) {
			return geom.Path{}, false
		}
		vs := e.vertices()
		if len(vs) < 2 {
			return geom.Path{}, false
		}
		return geom.Path{V: append([]geom.Vertex(nil), vs...), Closed: isClosed(o)}, true
	}
	return geom.Path{}, false
}

// entCurve is the single curve of a line or an arc (a circle is a full arc), in the world.
func entCurve(e *ent) (geom.Curve, bool) {
	if !e.ocs().IsIdentity() {
		return geom.Curve{}, false
	}
	switch e.kind {
	case kLine, kCircle, kArc:
		if cs := curvesOf(e); len(cs) == 1 {
			return cs[0], true
		}
	}
	return geom.Curve{}, false
}

// boundaryCurves are the curves an entity offers as a trim or extend edge.
func boundaryCurves(e *ent, extend bool) []edgeCurve {
	switch e.kind {
	case kLine, kArc, kCircle:
		var out []edgeCurve
		for _, c := range curvesOf(e) {
			out = append(out, edgeCurve{c, extend})
		}
		return out
	case kLWPoly, kPoly2D, kEllipse:
		var out []edgeCurve
		for _, c := range curvesOf(e) {
			out = append(out, edgeCurve{c, false})
		}
		return out
	case kSpline:
		s, fit := splineOf(e.obj)
		var pts []geom.Pt
		if s != nil {
			pts = s.Tessellate(min(256, 8*len(s.Ctrl)))
		} else {
			pts = fit
		}
		var out []edgeCurve
		for i := 0; i+1 < len(pts); i++ {
			out = append(out, edgeCurve{geom.SegCurve(pts[i], pts[i+1]), false})
		}
		return out
	case kXLine, kRay:
		if c, ok := infiniteCurve(e); ok {
			return []edgeCurve{{c, false}}
		}
	}
	return nil
}

// edgesFor collects the boundary curves of a trim or extend. The target itself is never its own
// boundary. region limits the search when no edges are given (nil: the whole drawing).
func (d *Drawing) edgesFor(op *Op, target string, region *geom.BBox) ([]edgeCurve, error) {
	var out []edgeCurve
	add := func(e *ent) {
		if e == nil || e.paper || e.handle == target {
			return
		}
		if l := d.layerFor(e.layer); l != nil && !l.visible() {
			return
		}
		out = append(out, boundaryCurves(e, op.ExtendEdges)...)
	}
	if len(op.Edges) > 0 {
		if len(op.Edges) > maxEdges {
			return nil, codedf("too-large", "too many boundary entities")
		}
		for _, id := range op.Edges {
			add(d.ents[id])
		}
		return out, nil
	}
	box := d.extents()
	if region != nil {
		box = *region
	}
	if !box.Finite() {
		box = geom.BBox{MinX: -1, MinY: -1, MaxX: 1, MaxY: 1}
	}
	rids := d.withInfinite(d.treeRids(box), box)
	if len(rids) > maxEdges {
		return nil, codedf("too-large", "the drawing has too many entities to use all of them as boundaries: select the edges")
	}
	for _, rid := range rids {
		add(d.byRid[rid])
	}
	return out, nil
}

// ---- writing results ----

// setLWVertices replaces the vertices of a LWPOLYLINE object (and its closed flag); the groups that
// are not vertex data stay where they are.
func setLWVertices(o *dxf.Object, vs []geom.Vertex, closed bool) {
	out := o.Pairs[:0]
	for _, p := range o.Pairs {
		switch p.Code {
		case 90, 10, 20, 40, 41, 42, 91:
			continue
		}
		out = append(out, p)
	}
	o.Pairs = out
	fl := o.Int(70, 0)
	if closed {
		fl |= 1
	} else {
		fl &^= 1
	}
	o.Set(70, fmt.Sprint(fl))
	at70 := o.Index(70, 0)
	o.Pairs = append(o.Pairs, dxf.Pair{})
	copy(o.Pairs[at70+1:], o.Pairs[at70:])
	o.Pairs[at70] = dxf.Pair{Code: 90, Value: fmt.Sprint(len(vs))}
	last := 0
	for i, p := range o.Pairs {
		switch p.Code {
		case 90, 70, 43, 38, 39:
			last = i
		}
	}
	ins := make([]dxf.Pair, 0, 3*len(vs))
	for _, v := range vs {
		ins = append(ins, fp(10, v.P.X), fp(20, v.P.Y))
		if v.Bulge != 0 {
			ins = append(ins, fp(42, v.Bulge))
		}
	}
	rest := append([]dxf.Pair(nil), o.Pairs[last+1:]...)
	o.Pairs = append(append(o.Pairs[:last+1], ins...), rest...)
}

// pieceFrom builds the object of a piece of e (the vertices vs, already in the world) with every
// other property of e. The returned kind is the one of the new object: a circle gives an arc.
func (d *Drawing) pieceFrom(e *ent, vs []geom.Vertex, closed bool) (dxf.Object, kind) {
	o := e.obj.Clone()
	switch e.kind {
	case kLine:
		o.SetFloat(10, vs[0].P.X)
		o.SetFloat(20, vs[0].P.Y)
		o.SetFloat(11, vs[len(vs)-1].P.X)
		o.SetFloat(21, vs[len(vs)-1].P.Y)
		return o, kLine
	case kArc, kCircle:
		c := pt(e.obj, 10, 20)
		a0 := geom.NormAngle(vs[0].P.Sub(c).Angle())
		a1 := geom.NormAngle(vs[len(vs)-1].P.Sub(c).Angle())
		if e.kind == kArc {
			o.SetFloat(50, geom.Deg(a0))
			o.SetFloat(51, geom.Deg(a1))
			return o, kArc
		}
		z, th, _ := elevThick(e)
		no, _ := d.newObject("ARC", "AcDbCircle", commonOf(e.obj), thickPairs(th, fp(10, c.X), fp(20, c.Y), fp(30, z), fp(40, e.obj.Float(40, 0)),
			dxf.Pair{Code: 100, Value: "AcDbArc"}, fp(50, geom.Deg(a0)), fp(51, geom.Deg(a1)))...)
		return no, kArc
	}
	setLWVertices(&o, vs, closed)
	return o, kLWPoly
}

// replaceWith puts the pieces in place of e: the first keeps the handle when it is of the same kind.
func (d *Drawing) replaceWith(e *ent, pieces [][]geom.Vertex, closed bool, acc *applyAcc) {
	kept := false
	for i, vs := range pieces {
		o, k := d.pieceFrom(e, vs, closed)
		if i == 0 && k == e.kind {
			d.setEnt(e.handle, d.modified(e, &o))
			kept = true
			continue
		}
		h := d.newHandle()
		d.rehandle(&o, h)
		ne := &ent{handle: h, rid: -1, obj: &o, kind: k, layer: o.Str(8, "0"), bbox: geom.EmptyBox()}
		d.setEnt(h, ne)
		acc.added = append(acc.added, h)
	}
	if !kept {
		d.setEnt(e.handle, nil)
	}
}

func sameVertices(a []geom.Vertex, b []geom.Vertex) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// ---- trim, extend ----

func (d *Drawing) opTrimExtend(op *Op, acc *applyAcc, extend bool) error {
	if len(op.IDs) == 0 {
		return fmt.Errorf("invalid: no entity")
	}
	if len(op.Picks) < 2*len(op.IDs) || !finiteAll(op.Picks...) {
		return fmt.Errorf("invalid: a pick point is needed for each entity")
	}
	for i, id := range op.IDs {
		e := d.target(id, acc, true)
		if e == nil {
			continue
		}
		path, ok := entPath(e)
		if !ok {
			acc.skipped = append(acc.skipped, id)
			continue
		}
		pick := geom.Pt{X: op.Picks[2*i], Y: op.Picks[2*i+1]}
		var region *geom.BBox
		if !extend {
			b := e.bbox.Expand(1e-6)
			region = &b
		}
		edges, err := d.edgesFor(op, id, region)
		if err != nil {
			return err
		}
		if err := acc.spend(len(edges) * max(1, path.NSeg())); err != nil {
			return err
		}
		var done bool
		if extend {
			done = d.extendOne(e, path, pick, edges, acc)
		} else {
			done = d.trimOne(e, path, pick, edges, acc)
		}
		if !done {
			acc.skipped = append(acc.skipped, id)
		}
	}
	return nil
}

func (d *Drawing) trimOne(e *ent, path geom.Path, pick geom.Pt, edges []edgeCurve, acc *applyAcc) bool {
	n := path.NSeg()
	var cuts []float64
	for _, ed := range edges {
		cuts = append(cuts, path.Cuts(ed.c, ed.ext)...)
	}
	cuts = geom.DedupeParams(cuts, n, path.Closed, pathTol)
	sp, _ := path.Locate(pick)
	var pieces [][]geom.Vertex
	if path.Closed {
		if len(cuts) < 2 {
			return false
		}
		c0, c1 := cuts[len(cuts)-1], cuts[0] // the cuts around the pick, wrapping
		for _, v := range cuts {
			if v < sp-pathTol {
				c0 = v
			}
		}
		for i := len(cuts) - 1; i >= 0; i-- {
			if cuts[i] > sp+pathTol {
				c1 = cuts[i]
			}
		}
		s0, s1 := c1, c0+float64(n)
		if c1 <= c0 {
			s1 = c0
		}
		if vs := path.Sub(s0, s1); len(vs) >= 2 {
			pieces = append(pieces, vs)
		}
	} else {
		c0, c1 := -1.0, -1.0
		for _, v := range cuts {
			if v < sp-pathTol {
				c0 = v
			}
		}
		for i := len(cuts) - 1; i >= 0; i-- {
			if cuts[i] > sp+pathTol {
				c1 = cuts[i]
			}
		}
		if c0 < 0 && c1 < 0 {
			return false
		}
		if c0 > pathTol {
			pieces = append(pieces, path.Sub(0, c0))
		}
		if c1 >= 0 && c1 < float64(n)-pathTol {
			pieces = append(pieces, path.Sub(c1, float64(n)))
		}
	}
	if len(pieces) == 0 {
		d.setEnt(e.handle, nil) // nothing is left of it
		return true
	}
	d.replaceWith(e, pieces, false, acc)
	return true
}

// extendOne prolongs the end of the open path nearest to the pick to the nearest edge.
func (d *Drawing) extendOne(e *ent, path geom.Path, pick geom.Pt, edges []edgeCurve, acc *applyAcc) bool {
	if path.Closed || e.kind == kCircle {
		return false
	}
	n := path.NSeg()
	sp, _ := path.Locate(pick)
	atEnd := sp > float64(n)/2
	k := 0
	if atEnd {
		k = n - 1
	}
	c, cw := path.Seg(k)
	best := math.Inf(1)
	var bestPt geom.Pt
	var bestExt float64 // arc: the angle added
	for _, ed := range edges {
		for _, q := range geom.Intersect(c, ed.c, true, ed.ext) {
			if !c.IsArc {
				dir := c.B.Sub(c.A)
				l := dir.Len()
				t := q.Sub(c.A).Dot(dir) / (l * l)
				var ext float64
				if atEnd {
					ext = (t - 1) * l
				} else {
					ext = -t * l
				}
				if ext > joinTol && ext < best {
					best, bestPt = ext, q
				}
				continue
			}
			a := c.Arc
			ang := q.Sub(a.C).Angle()
			var ext float64
			if atEnd != cw { // the counter-clockwise end grows
				ext = geom.NormAngle(ang - a.A0 - a.Sweep())
			} else {
				ext = geom.NormAngle(a.A0 - ang)
			}
			if ext > 1e-9 && ext < 2*math.Pi-a.Sweep()-1e-9 && ext*a.R < best {
				best, bestPt, bestExt = ext*a.R, q, ext
			}
		}
	}
	if math.IsInf(best, 1) {
		return false
	}
	vs := append([]geom.Vertex(nil), path.V...)
	if !c.IsArc {
		if atEnd {
			vs[len(vs)-1].P = bestPt
		} else {
			vs[0].P = bestPt
		}
	} else {
		a := c.Arc
		sw := a.Sweep() + bestExt
		b := math.Tan(sw / 4)
		if cw {
			b = -b
		}
		if atEnd != cw {
			a.A1 = a.A0 + sw
		} else {
			a.A0 -= bestExt
			a.A1 = a.A0 + sw
		}
		start, end := a.Start(), a.End()
		if cw {
			start, end = end, start
		}
		vs[k].Bulge = b
		if atEnd {
			vs[len(vs)-1].P = end
		} else {
			vs[0].P = start
		}
	}
	if sameVertices(vs, path.V) {
		return false
	}
	d.replaceWith(e, [][]geom.Vertex{vs}, false, acc)
	return true
}

// ---- fillet, chamfer ----

// trimToPoint cuts the line or arc c at t (a point of its line or circle) and keeps the part that runs
// away from the corner (the point where the two entities of a fillet meet; with none, away from the
// pick point's side). ok is false when nothing is left of it on that side.
func trimToPoint(c geom.Curve, t, pick geom.Pt, corner *geom.Pt) (geom.Curve, bool) {
	if !c.IsArc {
		d := c.B.Sub(c.A)
		fwd := pick.Sub(t).Dot(d) >= 0
		if corner != nil && corner.Dist(t) > geom.Eps {
			fwd = t.Sub(*corner).Dot(d) >= 0
		}
		if fwd {
			return geom.SegCurve(t, c.B), c.B.Sub(t).Dot(d) > geom.Eps*d.Len()
		}
		return geom.SegCurve(c.A, t), t.Sub(c.A).Dot(d) > geom.Eps*d.Len()
	}
	a := c.Arc
	tau := t.Sub(a.C).Angle()
	ccw := geom.NormAngle(pick.Sub(a.C).Angle()-tau) <= math.Pi
	if corner != nil && corner.Dist(t) > geom.Eps {
		ccw = geom.NormAngle(tau-corner.Sub(a.C).Angle()) <= math.Pi
	}
	inside := a.Contains(tau)
	if ccw { // the clockwise end is cut: the arc runs from t to its counter-clockwise end
		if !inside && geom.NormAngle(a.A0+a.Sweep()-tau) < geom.NormAngle(a.A0-tau) {
			return c, false
		}
		out := geom.Arc{C: a.C, R: a.R, A0: tau, A1: a.A0 + a.Sweep()}
		sw := geom.NormAngle(out.A1 - out.A0)
		return geom.ArcCurve(out), sw > 1e-9 && sw < 2*math.Pi-1e-9
	}
	if !inside && geom.NormAngle(a.A0-tau) < geom.NormAngle(tau-a.A0-a.Sweep()) {
		return c, false
	}
	out := geom.Arc{C: a.C, R: a.R, A0: a.A0, A1: tau}
	sw := geom.NormAngle(out.A1 - out.A0)
	return geom.ArcCurve(out), sw > 1e-9 && sw < 2*math.Pi-1e-9
}

// setCurve writes a line or arc curve into the object of e.
func (d *Drawing) setCurve(e *ent, c geom.Curve) {
	o := e.obj.Clone()
	if e.kind == kLine {
		o.SetFloat(10, c.A.X)
		o.SetFloat(20, c.A.Y)
		o.SetFloat(11, c.B.X)
		o.SetFloat(21, c.B.Y)
	} else {
		o.SetFloat(50, geom.Deg(geom.NormAngle(c.Arc.A0)))
		o.SetFloat(51, geom.Deg(geom.NormAngle(c.Arc.A0+c.Arc.Sweep())))
	}
	d.setEnt(e.handle, d.modified(e, &o))
}

func (d *Drawing) opFillet(op *Op, acc *applyAcc, chamfer bool) error {
	name := "fillet"
	if chamfer {
		name = "chamfer"
	}
	if len(op.IDs) != 2 || op.IDs[0] == op.IDs[1] {
		return fmt.Errorf("invalid: %s needs two different entities", name)
	}
	if !finiteAll(op.Radius, op.Distance, op.Distance2) || op.Radius < 0 || op.Distance < 0 || op.Distance2 < 0 {
		return fmt.Errorf("invalid: %s size", name)
	}
	var es [2]*ent
	var cs [2]geom.Curve
	for i, id := range op.IDs {
		es[i] = d.target(id, acc, true)
		if es[i] == nil {
			return fmt.Errorf("invalid: %s cannot change %s", name, id)
		}
		c, ok := entCurve(es[i])
		if !ok || es[i].kind == kCircle {
			return fmt.Errorf("invalid: %s works on lines and arcs", name)
		}
		cs[i] = c
	}
	if chamfer && (cs[0].IsArc || cs[1].IsArc) {
		return fmt.Errorf("invalid: chamfer works on lines")
	}
	var pk [2]geom.Pt
	for i := range pk {
		if len(op.Picks) >= 2*i+2 && finiteAll(op.Picks[2*i], op.Picks[2*i+1]) {
			pk[i] = geom.Pt{X: op.Picks[2*i], Y: op.Picks[2*i+1]}
		} else {
			pk[i] = cs[i].BBox().Center()
		}
	}
	if err := acc.spend(64); err != nil {
		return err
	}
	var t1, t2 geom.Pt
	var fil *geom.Arc
	switch {
	case chamfer:
		pts := geom.Intersect(cs[0], cs[1], true, true)
		if len(pts) == 0 {
			return fmt.Errorf("invalid: the lines are parallel")
		}
		p := pts[0]
		dir := func(c geom.Curve, pick geom.Pt) geom.Pt {
			u := c.B.Sub(c.A).Unit()
			if pick.Sub(p).Dot(u) < 0 {
				u = u.Mul(-1)
			}
			return u
		}
		t1 = p.Add(dir(cs[0], pk[0]).Mul(op.Distance))
		t2 = p.Add(dir(cs[1], pk[1]).Mul(op.Distance2))
	case op.Radius == 0:
		pts := geom.Intersect(cs[0], cs[1], true, true)
		if len(pts) == 0 {
			return fmt.Errorf("invalid: the entities do not meet")
		}
		sort.Slice(pts, func(i, j int) bool {
			return pts[i].Dist(pk[0])+pts[i].Dist(pk[1]) < pts[j].Dist(pk[0])+pts[j].Dist(pk[1])
		})
		t1, t2 = pts[0], pts[0]
	default:
		sols := geom.TangentCircles(cs[0], cs[1], op.Radius)
		if len(sols) == 0 {
			return fmt.Errorf("invalid: no fillet of this radius touches both entities")
		}
		sort.Slice(sols, func(i, j int) bool {
			return sols[i].T1.Dist(pk[0])+sols[i].T2.Dist(pk[1]) < sols[j].T1.Dist(pk[0])+sols[j].T2.Dist(pk[1])
		})
		s := sols[0]
		t1, t2 = s.T1, s.T2
		a1, a2 := geom.NormAngle(t1.Sub(s.C).Angle()), geom.NormAngle(t2.Sub(s.C).Angle())
		if geom.NormAngle(a2-a1) <= math.Pi {
			fil = &geom.Arc{C: s.C, R: op.Radius, A0: a1, A1: a2}
		} else {
			fil = &geom.Arc{C: s.C, R: op.Radius, A0: a2, A1: a1}
		}
	}
	// the corner: where the carriers of the two entities cross, the crossing nearest to the result
	var corner *geom.Pt
	if pts := geom.Intersect(cs[0], cs[1], true, true); len(pts) > 0 {
		sort.Slice(pts, func(i, j int) bool { return pts[i].Dist(t1)+pts[i].Dist(t2) < pts[j].Dist(t1)+pts[j].Dist(t2) })
		corner = &pts[0]
	}
	if !op.NoTrim {
		n0, ok0 := trimToPoint(cs[0], t1, pk[0], corner)
		n1, ok1 := trimToPoint(cs[1], t2, pk[1], corner)
		if !ok0 || !ok1 {
			return fmt.Errorf("invalid: the %s is too large for the entities", name)
		}
		d.setCurve(es[0], n0)
		d.setCurve(es[1], n1)
	} else if op.Radius == 0 && !chamfer {
		return fmt.Errorf("invalid: a corner with no trimming changes nothing")
	}
	common := commonOf(es[0].obj)
	z0, th0, _ := elevThick(es[0]) // the new entity lies where the first one does
	switch {
	case fil != nil:
		o, h := d.newObject("ARC", "AcDbCircle", common, thickPairs(th0, fp(10, fil.C.X), fp(20, fil.C.Y), fp(30, z0), fp(40, fil.R),
			dxf.Pair{Code: 100, Value: "AcDbArc"}, fp(50, geom.Deg(fil.A0)), fp(51, geom.Deg(fil.A1)))...)
		d.addObject(o, h, acc)
	case chamfer && t1.Dist(t2) > geom.Eps:
		o, h := d.newObject("LINE", "AcDbLine", common, thickPairs(th0, fp(10, t1.X), fp(20, t1.Y), fp(30, z0), fp(11, t2.X), fp(21, t2.Y), fp(31, z0))...)
		d.addObject(o, h, acc)
	}
	return nil
}

var _ = strings.ToUpper
