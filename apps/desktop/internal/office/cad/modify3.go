package cad

import (
	"fmt"
	"math"
	"strings"

	"clarae/apps/desktop/internal/office/cad/dxf"
	"clarae/apps/desktop/internal/office/cad/geom"
)

// ---- join ----

type joinMember struct {
	e  *ent
	vs []geom.Vertex // an open chain
}

func (d *Drawing) opJoin(op *Op, acc *applyAcc) error {
	if len(op.IDs) < 2 {
		return fmt.Errorf("invalid: join needs at least two entities")
	}
	var ms []joinMember
	for _, id := range op.IDs {
		e := d.target(id, acc, true)
		if e == nil {
			continue
		}
		path, ok := entPath(e)
		if !ok || path.Closed {
			acc.skipped = append(acc.skipped, id)
			continue
		}
		if len(ms) > 0 {
			// the result has one elevation and one thickness: a member that differs would lose its own
			z0, t0, _ := elevThick(ms[0].e)
			if z, t, ok := elevThick(e); !ok || math.Abs(z-z0) > 1e-9 || math.Abs(t-t0) > 1e-9 {
				acc.skipped = append(acc.skipped, id)
				continue
			}
		} else if _, _, ok := elevThick(e); !ok {
			acc.skipped = append(acc.skipped, id)
			continue
		}
		ms = append(ms, joinMember{e, path.V})
	}
	if len(ms) < 2 {
		return fmt.Errorf("invalid: there is nothing to join")
	}
	if err := acc.spend(len(ms) * len(ms)); err != nil {
		return err
	}
	common := commonOf(ms[0].e.obj)
	z, th, _ := elevThick(ms[0].e)
	// collinear lines make a line, concentric arcs of the same radius an arc (or a circle)
	if res, ok := joinLines(ms); ok {
		o, h := d.newObject("LINE", "AcDbLine", common, thickPairs(th, fp(10, res[0].X), fp(20, res[0].Y), fp(30, z), fp(11, res[1].X), fp(21, res[1].Y), fp(31, z))...)
		d.eraseMembers(ms)
		d.addObject(o, h, acc)
		return nil
	}
	if arc, full, ok := joinArcs(ms); ok {
		d.eraseMembers(ms)
		if full {
			o, h := d.newObject("CIRCLE", "AcDbCircle", common, thickPairs(th, fp(10, arc.C.X), fp(20, arc.C.Y), fp(30, z), fp(40, arc.R))...)
			d.addObject(o, h, acc)
			return nil
		}
		o, h := d.newObject("ARC", "AcDbCircle", common, thickPairs(th, fp(10, arc.C.X), fp(20, arc.C.Y), fp(30, z), fp(40, arc.R),
			dxf.Pair{Code: 100, Value: "AcDbArc"}, fp(50, geom.Deg(geom.NormAngle(arc.A0))), fp(51, geom.Deg(geom.NormAngle(arc.A1))))...)
		d.addObject(o, h, acc)
		return nil
	}
	chain := ms[0].vs
	used := map[int]bool{0: true}
	for progress := true; progress; {
		progress = false
		for i, m := range ms {
			if used[i] {
				continue
			}
			first, last := m.vs[0].P, m.vs[len(m.vs)-1].P
			cs, ce := chain[0].P, chain[len(chain)-1].P
			switch {
			case ce.Dist(first) <= joinTol:
				chain = appendChain(chain, m.vs)
			case ce.Dist(last) <= joinTol:
				chain = appendChain(chain, geom.ReverseVertices(m.vs, false))
			case cs.Dist(last) <= joinTol:
				chain = appendChain(m.vs, chain)
			case cs.Dist(first) <= joinTol:
				chain = appendChain(geom.ReverseVertices(m.vs, false), chain)
			default:
				continue
			}
			used[i] = true
			progress = true
		}
	}
	if len(used) < 2 {
		return fmt.Errorf("invalid: the entities do not touch")
	}
	closed := false
	if len(chain) > 2 && chain[0].P.Dist(chain[len(chain)-1].P) <= joinTol {
		chain = chain[:len(chain)-1]
		closed = true
	}
	var joined []joinMember
	for i, m := range ms {
		if used[i] {
			joined = append(joined, m)
		} else {
			acc.skipped = append(acc.skipped, m.e.handle)
		}
	}
	d.eraseMembers(joined)
	var extra []dxf.Pair
	if z != 0 {
		extra = append(extra, fp(38, z))
	}
	if th != 0 {
		extra = append(extra, fp(39, th))
	}
	return d.addPoly(chain, closed, common, acc, extra...)
}

// elevThick are the elevation (the z of a line's ends, group 30 of an arc or circle, 38 of a polyline)
// and the thickness (39) of an entity; ok is false for a line whose ends are at different heights.
func elevThick(e *ent) (z, th float64, ok bool) {
	o := e.obj
	th = o.Float(39, 0)
	switch e.kind {
	case kLine:
		z = o.Float(30, 0)
		return z, th, math.Abs(z-o.Float(31, 0)) < 1e-9
	case kArc, kCircle:
		return o.Float(30, 0), th, true
	case kLWPoly:
		return o.Float(38, 0), th, true
	}
	return 0, th, true
}

// thickPairs puts the thickness (group 39, when there is one) in front of the geometry of an entity.
func thickPairs(th float64, body ...dxf.Pair) []dxf.Pair {
	if th == 0 {
		return body
	}
	return append([]dxf.Pair{fp(39, th)}, body...)
}

// appendChain joins b to the end of a (they share the point: the last of a is the first of b).
func appendChain(a, b []geom.Vertex) []geom.Vertex {
	out := append([]geom.Vertex(nil), a...)
	out[len(out)-1].Bulge = b[0].Bulge
	return append(out, b[1:]...)
}

func (d *Drawing) eraseMembers(ms []joinMember) {
	for _, m := range ms {
		d.setEnt(m.e.handle, nil)
	}
}

// joinLines returns the ends of the line that covers collinear lines (a gap between them is
// bridged, as the JOIN command does).
func joinLines(ms []joinMember) ([2]geom.Pt, bool) {
	var zero [2]geom.Pt
	base := ms[0]
	if base.e.kind != kLine {
		return zero, false
	}
	a, b := base.vs[0].P, base.vs[1].P
	dir := b.Sub(a).Unit()
	lo, hi := 0.0, a.Dist(b)
	for _, m := range ms[1:] {
		if m.e.kind != kLine {
			return zero, false
		}
		for _, p := range []geom.Pt{m.vs[0].P, m.vs[1].P} {
			if math.Abs(p.Sub(a).Cross(dir)) > joinTol {
				return zero, false
			}
			t := p.Sub(a).Dot(dir)
			lo, hi = math.Min(lo, t), math.Max(hi, t)
		}
	}
	return [2]geom.Pt{a.Add(dir.Mul(lo)), a.Add(dir.Mul(hi))}, true
}

// joinArcs merges arcs of the same circle. full is true when they close the circle.
func joinArcs(ms []joinMember) (geom.Arc, bool, bool) {
	arcs := make([]geom.Arc, len(ms))
	for i, m := range ms {
		if m.e.kind != kArc {
			return geom.Arc{}, false, false
		}
		a := geom.Arc{C: pt(m.e.obj, 10, 20), R: m.e.obj.Float(40, 0), A0: geom.Rad(m.e.obj.Float(50, 0)), A1: geom.Rad(m.e.obj.Float(51, 360))}
		arcs[i] = a
		if a.C.Dist(arcs[0].C) > joinTol || math.Abs(a.R-arcs[0].R) > joinTol {
			return geom.Arc{}, false, false
		}
	}
	cur := arcs[0]
	for _, b := range arcs[1:] {
		best, bestSw := geom.Arc{}, math.Inf(1)
		for _, start := range []float64{cur.A0, b.A0} {
			o1 := offsetAngle(cur.A0 - start)
			o2 := offsetAngle(b.A0 - start)
			sw := math.Max(o1+cur.Sweep(), o2+b.Sweep())
			if sw < bestSw {
				bestSw, best = sw, geom.Arc{C: cur.C, R: cur.R, A0: start, A1: start + sw}
			}
		}
		if bestSw >= 2*math.Pi-1e-9 {
			return geom.Arc{C: cur.C, R: cur.R}, true, true
		}
		cur = best
	}
	return cur, false, true
}

// offsetAngle is a counter-clockwise offset in [0, 2pi), with an offset a hair under 2pi taken as 0.
func offsetAngle(a float64) float64 {
	o := geom.NormAngle(a)
	if o > 2*math.Pi-1e-9 {
		return 0
	}
	return o
}

// ---- explode ----

const maxExplodeEntities = 100_000

func (d *Drawing) opExplode(op *Op, acc *applyAcc) error {
	if len(op.IDs) == 0 {
		return fmt.Errorf("invalid: no entity")
	}
	budget := maxExplodeEntities
	for _, id := range op.IDs {
		e := d.target(id, acc, true)
		if e == nil {
			continue
		}
		var ok bool
		switch e.kind {
		case kLWPoly, kPoly2D:
			ok = d.explodePoly(e, acc, &budget)
		case kInsert:
			ok = d.explodeInsert(e, acc, &budget)
		}
		if budget < 0 {
			return codedf("too-large", "the explosion makes too many entities")
		}
		if !ok {
			acc.skipped = append(acc.skipped, id)
			continue
		}
		d.setEnt(id, nil)
	}
	return nil
}

// explodeCommon are the display properties an exploded piece keeps.
func explodeCommon(o *dxf.Object) []dxf.Pair {
	out := commonOf(o)
	if v, ok := o.Get(48); ok {
		out = append(out, dxf.Pair{Code: 48, Value: v})
	}
	return out
}

func (d *Drawing) explodePoly(e *ent, acc *applyAcc, budget *int) bool {
	vs := e.wcsVertices()
	if len(vs) < 2 {
		return false
	}
	closed := isClosed(e.obj)
	common := explodeCommon(e.obj)
	z, th := e.obj.Float(38, 0), e.obj.Float(39, 0)
	if e.kind == kPoly2D {
		z = e.obj.Float(30, 0)
	}
	n := len(vs)
	if n > *budget {
		*budget = -1
		return false
	}
	for i := 0; i < n; i++ {
		if i+1 >= n && !closed {
			break
		}
		a, b := vs[i].P, vs[(i+1)%n].P
		*budget--
		if arc, _, ok := geom.BulgeArc(a, b, vs[i].Bulge); ok {
			o, h := d.newObject("ARC", "AcDbCircle", common, thickPairs(th, fp(10, arc.C.X), fp(20, arc.C.Y), fp(30, z), fp(40, arc.R),
				dxf.Pair{Code: 100, Value: "AcDbArc"}, fp(50, geom.Deg(geom.NormAngle(arc.A0))), fp(51, geom.Deg(geom.NormAngle(arc.A1))))...)
			d.addObject(o, h, acc)
		} else if a.Dist(b) > 0 {
			o, h := d.newObject("LINE", "AcDbLine", common, thickPairs(th, fp(10, a.X), fp(20, a.Y), fp(30, z), fp(11, b.X), fp(21, b.Y), fp(31, z))...)
			d.addObject(o, h, acc)
		}
	}
	return true
}

// inheritByBlock resolves what an entity of a block takes from its INSERT: layer 0, ByBlock color,
// linetype and lineweight.
func inheritByBlock(o *dxf.Object, ins *dxf.Object) {
	if o.Str(8, "0") == "0" {
		setEntityProp(o, 8, ins.Str(8, "0"))
	}
	if v := o.Int(62, 256); v == 0 {
		if iv, ok := ins.Get(62); ok {
			setEntityProp(o, 62, iv)
		} else {
			o.Remove(62)
		}
		if tc, ok := ins.Get(420); ok && o.Int(62, 256) == 0 {
			setEntityProp(o, 420, tc)
		}
	}
	if strings.EqualFold(o.Str(6, ""), "BYBLOCK") {
		if iv, ok := ins.Get(6); ok {
			setEntityProp(o, 6, iv)
		} else {
			o.Remove(6)
		}
	}
	if o.Int(370, -1) == -2 {
		if iv, ok := ins.Get(370); ok {
			setEntityProp(o, 370, iv)
		} else {
			o.Remove(370)
		}
	}
}

// explodable reports whether the entity of a block can be mapped by an insert with the given scales.
func explodable(be *ent, uniform bool) bool {
	if be.obj.Type() == "ATTDEF" {
		return true // replaced by the values of the attributes
	}
	if !be.editable() && be.kind != kSpline && be.kind != kSolid {
		return false
	}
	switch be.kind {
	case kLine, kPoint, kLWPoly, kPoly2D:
		return true
	case kCircle:
		return uniform || be.ocs().IsIdentity()
	case kArc, kEllipse, kText, kMText, kInsert, kSpline, kXLine, kRay, kSolid:
		return uniform
	}
	return false
}

func (d *Drawing) explodeInsert(e *ent, acc *applyAcc, budget *int) bool {
	o := e.obj
	blk := d.blocks[strings.ToUpper(o.Str(2, ""))]
	if blk == nil || normalClass(o) != ocsWorld {
		return false
	}
	sx, sy := o.Float(41, 1), o.Float(42, 1)
	if sx == 0 {
		sx = 1
	}
	if sy == 0 {
		sy = 1
	}
	uniform := math.Abs(math.Abs(sx)-math.Abs(sy)) <= 1e-9*math.Max(math.Abs(sx), math.Abs(sy))
	cols, rows := arrayDims(o)
	ents := make([]*ent, 0, len(blk.ents))
	for _, be := range blk.ents {
		if be.paper {
			continue
		}
		if !explodable(be, uniform) {
			return false
		}
		if be.obj.Type() != "ATTDEF" {
			ents = append(ents, be)
		}
	}
	if cols*rows*len(ents) > *budget {
		*budget = -1
		return false
	}
	// non-uniform scale: a circle becomes an ellipse, a polyline must be made of straight segments
	for _, be := range ents {
		if uniform {
			break
		}
		if be.kind == kLWPoly || be.kind == kPoly2D {
			for _, v := range be.vertices() {
				if v.Bulge != 0 {
					return false
				}
			}
		}
	}
	// everything is built first and put in the drawing at the end: an entity the engine cannot map
	// (found halfway) refuses the whole insert and leaves nothing behind
	var queue []pendingEnt
	for c := 0; c < cols; c++ {
		for r := 0; r < rows; r++ {
			xf := insertXf(o, blk.base, c, r)
			for _, be := range ents {
				no := be.obj.Clone()
				xfo := xf
				if m := be.ocs(); !m.IsIdentity() {
					xfo = m.Then(xf).Then(m)
				}
				kind := be.kind
				if !uniform && !d.mapNonUniform(&no, be, xfo, &kind) {
					return false
				}
				if uniform && !mapObj(&no, be.kind, xfo, false) {
					return false
				}
				h := d.newHandle()
				d.rehandle(&no, h)
				// the owner is model space now, not the block
				if i := no.Index(330, 0); i >= 0 {
					if d.modelBR != "" {
						no.Pairs[i].Value = d.modelBR
					} else {
						no.Remove(330)
					}
				}
				inheritByBlock(&no, o)
				stripXData(&no)
				queue = append(queue, pendingEnt{h, &ent{handle: h, rid: -1, obj: &no, kind: kind, layer: no.Str(8, "0"), bbox: geom.EmptyBox()}})
				*budget--
			}
		}
	}
	// the attributes become texts
	for i := range o.Sub {
		sub := &o.Sub[i]
		if sub.Type() != "ATTRIB" {
			continue
		}
		body := []dxf.Pair{fp(10, sub.Float(10, 0)), fp(20, sub.Float(20, 0)), fp(30, sub.Float(30, 0)), fp(40, sub.Float(40, 2.5)), {Code: 1, Value: sub.Str(1, "")}, fp(50, sub.Float(50, 0))}
		if v, ok := sub.Get(41); ok {
			body = append(body, dxf.Pair{Code: 41, Value: v})
		}
		if v, ok := sub.Get(7); ok {
			body = append(body, dxf.Pair{Code: 7, Value: v})
		}
		if sub.Int(72, 0) != 0 || sub.Int(74, 0) != 0 {
			body = append(body, dxf.Pair{Code: 72, Value: fmt.Sprint(sub.Int(72, 0))}, fp(11, sub.Float(11, 0)), fp(21, sub.Float(21, 0)), fp(31, 0))
		}
		body = append(body, dxf.Pair{Code: 100, Value: "AcDbText"})
		if v := sub.Int(74, 0); v != 0 {
			body = append(body, dxf.Pair{Code: 73, Value: fmt.Sprint(v)})
		}
		t, h := d.newObject("TEXT", "AcDbText", commonOf(sub), body...)
		queue = append(queue, pendingEnt{h, &ent{handle: h, rid: -1, obj: &t, kind: kindOfObject(&t), layer: t.Str(8, "0"), bbox: geom.EmptyBox()}})
		*budget--
	}
	for _, p := range queue {
		d.setEnt(p.h, p.e)
		acc.added = append(acc.added, p.h)
	}
	return true
}

// pendingEnt is an entity built but not yet in the drawing.
type pendingEnt struct {
	h string
	e *ent
}

// mapNonUniform maps an entity of a block through an insert whose x and y scales differ. Lines, points
// and straight polylines keep their kind; a circle becomes an ellipse.
func (d *Drawing) mapNonUniform(o *dxf.Object, be *ent, xf geom.Affine, kind *kind) bool {
	switch be.kind {
	case kLine:
		mapPts(o, 10, 20, false, xf.Apply)
		mapPts(o, 11, 21, false, xf.Apply)
	case kPoint:
		mapPts(o, 10, 20, false, xf.Apply)
	case kLWPoly:
		mapPts(o, 10, 20, true, xf.Apply)
		for _, c := range []int{40, 41, 43} {
			o.Remove(c) // widths cannot follow a non-uniform scale
		}
	case kPoly2D:
		for i := range o.Sub {
			if o.Sub[i].Type() == "VERTEX" {
				mapPts(&o.Sub[i], 10, 20, false, xf.Apply)
			}
		}
	case kCircle:
		c, r := xf.Apply(pt(o, 10, 20)), o.Float(40, 0)
		major := xf.ApplyVec(geom.Pt{X: r})
		minor := xf.ApplyVec(geom.Pt{Y: r})
		// the images of the axes are conjugate diameters: find the true axes (principal directions)
		a, b, cc := major.Dot(major), major.Dot(minor), minor.Dot(minor)
		th := 0.5 * math.Atan2(2*b, a-cc)
		u := geom.Pt{X: math.Cos(th), Y: math.Sin(th)}
		w := geom.Pt{X: -u.Y, Y: u.X}
		// the extent of the image along the two principal directions
		ext := func(v geom.Pt) float64 { return math.Hypot(major.Dot(v), minor.Dot(v)) }
		l1, l2 := ext(u), ext(w)
		if l1 < l2 {
			u, l1, l2 = w, l2, l1
		}
		if !(l1 > geom.Eps) || !(l2 > geom.Eps) {
			return false
		}
		no, _ := d.newObject("ELLIPSE", "AcDbEllipse", commonOf(o), fp(10, c.X), fp(20, c.Y), fp(30, 0),
			fp(11, u.X*l1), fp(21, u.Y*l1), fp(31, 0), fp(210, 0), fp(220, 0), fp(230, 1), fp(40, l2/l1), fp(41, 0), fp(42, 2*math.Pi))
		*o = no
		*kind = kEllipse
	default:
		return false
	}
	return true
}
