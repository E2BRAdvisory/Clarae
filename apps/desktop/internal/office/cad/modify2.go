package cad

import (
	"fmt"
	"math"

	"clarae/apps/desktop/internal/office/cad/dxf"
	"clarae/apps/desktop/internal/office/cad/geom"
)

// ---- mirror ----

// reflection is the transform that mirrors about the line through a and b.
func reflection(a, b geom.Pt) geom.Affine {
	th := b.Sub(a).Angle()
	return geom.Translate(-a.X, -a.Y).Then(geom.Rotate(-th, geom.Pt{})).Then(geom.Affine{A: 1, D: -1}).Then(geom.Rotate(th, geom.Pt{})).Then(geom.Translate(a.X, a.Y))
}

// mapObj applies a similarity, mirror included, to the pairs of an entity (xf is already in the OCS
// of the entity). Texts keep their reading direction under a mirror: with keepTextRot the rotation is
// left as it is (the mirror command), otherwise the baseline direction is mapped (an exploded
// block). ok is false for what cannot be mapped.
func mapObj(o *dxf.Object, k kind, xf geom.Affine, keepTextRot bool) bool {
	if !xf.IsSimilarity() {
		return false
	}
	if xf.Det() > 0 {
		return transformObj(o, k, xf)
	}
	s := xf.ScaleFactor()
	p := xf.Apply
	switch k {
	case kLine:
		mapPts(o, 10, 20, false, p)
		mapPts(o, 11, 21, false, p)
	case kCircle:
		mapPts(o, 10, 20, false, p)
		scaleCode(o, 40, s)
	case kArc:
		a := geom.Arc{C: pt(o, 10, 20), R: o.Float(40, 0), A0: geom.Rad(o.Float(50, 0)), A1: geom.Rad(o.Float(51, 360))}
		t, ok := a.Transform(xf)
		if !ok {
			return false
		}
		o.SetFloat(10, t.C.X)
		o.SetFloat(20, t.C.Y)
		o.SetFloat(40, t.R)
		o.SetFloat(50, geom.Deg(geom.NormAngle(t.A0)))
		o.SetFloat(51, geom.Deg(geom.NormAngle(t.A0+t.Sweep())))
	case kLWPoly:
		mapPts(o, 10, 20, true, p)
		negateCode(o, 42)
		if s != 1 {
			scaleCode(o, 40, s)
			scaleCode(o, 41, s)
			scaleCode(o, 43, s)
		}
	case kPoly2D:
		for i := range o.Sub {
			if o.Sub[i].Type() == "VERTEX" {
				mapPts(&o.Sub[i], 10, 20, false, p)
				negateCode(&o.Sub[i], 42)
				if s != 1 {
					scaleCode(&o.Sub[i], 40, s)
					scaleCode(&o.Sub[i], 41, s)
				}
			}
		}
		if s != 1 {
			scaleCode(o, 40, s)
			scaleCode(o, 41, s)
		}
	case kEllipse:
		el := ellipseOf(o)
		if el.Sweep() < 2*math.Pi-1e-12 && normalClass(o) != ocsWorld {
			return false
		}
		mapPts(o, 10, 20, false, p)
		mapPts(o, 11, 21, false, xf.ApplyVec)
		if el.Sweep() < 2*math.Pi-1e-12 {
			o.SetFloat(41, geom.NormAngle(-o.Float(42, 2*math.Pi)))
			o.SetFloat(42, geom.NormAngle(-el.T0))
		}
	case kPoint:
		mapPts(o, 10, 20, false, p)
	case kSpline:
		mapPts(o, 10, 20, true, p)
		mapPts(o, 11, 21, true, p)
		mapPts(o, 12, 22, false, xf.ApplyVec)
		mapPts(o, 13, 23, false, xf.ApplyVec)
	case kXLine, kRay:
		mapPts(o, 10, 20, false, p)
		mapPts(o, 11, 21, false, xf.ApplyVec)
	case kSolid:
		for _, c := range []int{10, 11, 12, 13} {
			mapPts(o, c, c+10, false, p)
		}
	case kText, kMText:
		mapTextMirror(o, xf, s, keepTextRot)
	case kInsert:
		if o.Int(70, 1) > 1 || o.Int(71, 1) > 1 {
			return false // an array: its rows and columns would have to be mirrored one by one
		}
		mapPts(o, 10, 20, false, p)
		phi := o.Float(50, 0)
		o.SetFloat(50, mod360(geom.Deg(xf.Angle())-phi))
		o.SetFloat(41, o.Float(41, 1)*s)
		o.SetFloat(42, -o.Float(42, 1)*s)
		o.SetFloat(43, o.Float(43, 1)*s)
		for i := range o.Sub {
			if o.Sub[i].Type() == "ATTRIB" {
				mapTextMirror(&o.Sub[i], xf, s, keepTextRot)
			}
		}
	default:
		return false
	}
	return true
}

func mod360(v float64) float64 {
	v = math.Mod(v, 360)
	if v < 0 {
		v += 360
	}
	return v
}

func negateCode(o *dxf.Object, code int) {
	for i := range o.Pairs {
		if o.Pairs[i].Code == code {
			o.Pairs[i].Value = dxf.FormatFloat(-dxf.ParseFloat(o.Pairs[i].Value, 0))
		}
	}
}

func mapTextMirror(o *dxf.Object, xf geom.Affine, s float64, keepRot bool) {
	mapPts(o, 10, 20, false, xf.Apply)
	if o.Type() == "MTEXT" {
		if _, ok := o.Get(11); ok {
			if !keepRot {
				mapPts(o, 11, 21, false, xf.ApplyVec)
			}
		} else if !keepRot {
			r := geom.Rad(o.Float(50, 0))
			o.SetFloat(50, geom.Deg(xf.ApplyVec(geom.Pt{X: math.Cos(r), Y: math.Sin(r)}).Angle()))
		}
		scaleCode(o, 40, s)
		scaleCode(o, 41, s)
		return
	}
	if _, ok := o.Get(11); ok {
		mapPts(o, 11, 21, false, xf.Apply)
	}
	scaleCode(o, 40, s)
	if !keepRot {
		r := geom.Rad(o.Float(50, 0))
		o.SetFloat(50, mod360(geom.Deg(xf.ApplyVec(geom.Pt{X: math.Cos(r), Y: math.Sin(r)}).Angle())))
	}
}

func (d *Drawing) opMirror(op *Op, acc *applyAcc) error {
	if len(op.IDs) == 0 {
		return fmt.Errorf("invalid: no entity")
	}
	if len(op.Pts) < 4 || !finiteAll(op.Pts[:4]...) {
		return fmt.Errorf("invalid: the mirror axis needs two points")
	}
	a, b := geom.Pt{X: op.Pts[0], Y: op.Pts[1]}, geom.Pt{X: op.Pts[2], Y: op.Pts[3]}
	if a.Dist(b) < geom.Eps {
		return fmt.Errorf("invalid: the two points of the axis coincide")
	}
	xf := reflection(a, b)
	for _, id := range op.IDs {
		e := d.target(id, acc, true)
		if e == nil {
			continue
		}
		o := e.obj.Clone()
		xfo := xf
		if m := e.ocs(); !m.IsIdentity() {
			xfo = m.Then(xf).Then(m)
		}
		if !mapObj(&o, e.kind, xfo, true) {
			acc.skipped = append(acc.skipped, id)
			continue
		}
		if op.DeleteSource {
			d.setEnt(e.handle, d.modified(e, &o))
			continue
		}
		h := d.newHandle()
		d.rehandle(&o, h)
		d.setEnt(h, &ent{handle: h, rid: -1, obj: &o, kind: e.kind, layer: o.Str(8, "0"), bbox: geom.EmptyBox()})
		acc.added = append(acc.added, h)
	}
	return nil
}

// ---- stretch ----

func (d *Drawing) opStretch(op *Op, acc *applyAcc) error {
	if len(op.IDs) == 0 {
		return fmt.Errorf("invalid: no entity")
	}
	if len(op.Pts) < 4 || !finiteAll(op.Pts[:4]...) || !finiteAll(op.Dx, op.Dy) {
		return fmt.Errorf("invalid: stretch needs a window and a displacement")
	}
	win := geom.BoxOf(geom.Pt{X: op.Pts[0], Y: op.Pts[1]}, geom.Pt{X: op.Pts[2], Y: op.Pts[3]})
	if op.Dx == 0 && op.Dy == 0 {
		return nil
	}
	mv := func(p geom.Pt) (geom.Pt, bool) {
		if win.ContainsPt(p) {
			return geom.Pt{X: p.X + op.Dx, Y: p.Y + op.Dy}, true
		}
		return p, false
	}
	for _, id := range op.IDs {
		e := d.target(id, acc, true)
		if e == nil {
			continue
		}
		o := e.obj.Clone()
		ok := true
		changed := false
		switch {
		case win.ContainsBox(e.bbox) && !e.infinite():
			// wholly inside the window: it moves
			xf := geom.Translate(op.Dx, op.Dy)
			if m := e.ocs(); !m.IsIdentity() {
				xf = m.Then(xf).Then(m)
			}
			ok = transformObj(&o, e.kind, xf)
			changed = ok
		case !e.ocs().IsIdentity() && e.kind != kInsert && e.kind != kText:
			ok = false
		default:
			m := e.ocs()
			inv := m // a flip is its own inverse
			switch e.kind {
			case kLine:
				for _, c := range [][2]int{{10, 20}, {11, 21}} {
					mapPts(&o, c[0], c[1], false, func(p geom.Pt) geom.Pt {
						q, in := mv(p)
						changed = changed || in
						return q
					})
				}
			case kLWPoly:
				mapPts(&o, 10, 20, true, func(p geom.Pt) geom.Pt {
					w := p
					if !inv.IsIdentity() {
						w = inv.Apply(p)
					}
					q, in := mv(w)
					if !in {
						return p
					}
					changed = true
					if !inv.IsIdentity() {
						return inv.Apply(q)
					}
					return q
				})
			case kPoly2D:
				for i := range o.Sub {
					if o.Sub[i].Type() == "VERTEX" {
						mapPts(&o.Sub[i], 10, 20, false, func(p geom.Pt) geom.Pt {
							w := p
							if !inv.IsIdentity() {
								w = inv.Apply(p)
							}
							q, in := mv(w)
							if !in {
								return p
							}
							changed = true
							if !inv.IsIdentity() {
								return inv.Apply(q)
							}
							return q
						})
					}
				}
			case kSpline:
				for _, c := range [][2]int{{10, 20}, {11, 21}} {
					mapPts(&o, c[0], c[1], true, func(p geom.Pt) geom.Pt {
						q, in := mv(p)
						changed = changed || in
						return q
					})
				}
			case kXLine, kRay, kPoint, kEllipse, kText, kMText, kInsert, kCircle:
				anchor := pt(&o, 10, 20)
				if !m.IsIdentity() {
					anchor = m.Apply(anchor)
				}
				if win.ContainsPt(anchor) {
					xf := geom.Translate(op.Dx, op.Dy)
					if !m.IsIdentity() {
						xf = m.Then(xf).Then(m)
					}
					ok = transformObj(&o, e.kind, xf)
					changed = ok
				}
			case kArc:
				// an arc is moved when both its ends are inside the window (it may bulge out of it)
				wa := worldArc(e)
				in0, in1 := win.ContainsPt(wa.Start()), win.ContainsPt(wa.End())
				switch {
				case in0 && in1:
					xf := geom.Translate(op.Dx, op.Dy)
					if !m.IsIdentity() {
						xf = m.Then(xf).Then(m)
					}
					ok = transformObj(&o, e.kind, xf)
					changed = ok
				case in0 || in1:
					ok = false // one end inside: the stretch of an arc is not done
				}
			default:
				ok = false
			}
		}
		if !ok {
			acc.skipped = append(acc.skipped, id)
			continue
		}
		if changed {
			d.setEnt(e.handle, d.modified(e, &o))
		}
	}
	return nil
}

// ---- break ----

func (d *Drawing) opBreak(op *Op, acc *applyAcc) error {
	if len(op.IDs) != 1 {
		return fmt.Errorf("invalid: break takes one entity")
	}
	if (len(op.Pts) != 2 && len(op.Pts) != 4) || !finiteAll(op.Pts...) {
		return fmt.Errorf("invalid: break needs one point or two")
	}
	e := d.target(op.IDs[0], acc, true)
	if e == nil {
		return nil
	}
	path, ok := entPath(e)
	if !ok {
		acc.skipped = append(acc.skipped, e.handle)
		return nil
	}
	n := float64(path.NSeg())
	s1, _ := path.Locate(geom.Pt{X: op.Pts[0], Y: op.Pts[1]})
	var pieces [][]geom.Vertex
	if len(op.Pts) == 2 {
		switch {
		case e.kind == kCircle || (e.kind == kArc && path.Closed):
			return fmt.Errorf("invalid: a circle is broken between two points")
		case path.Closed:
			pieces = [][]geom.Vertex{path.Sub(s1, s1+n)}
		case s1 <= pathTol || s1 >= n-pathTol:
			return fmt.Errorf("invalid: the point is at an end of the entity")
		default:
			pieces = [][]geom.Vertex{path.Sub(0, s1), path.Sub(s1, n)}
		}
	} else {
		s2, _ := path.Locate(geom.Pt{X: op.Pts[2], Y: op.Pts[3]})
		if math.Abs(s1-s2) < pathTol {
			return fmt.Errorf("invalid: the two points coincide")
		}
		if path.Closed {
			// the part from the first point to the second, in the direction of the path, goes
			if s1 < s2 {
				pieces = [][]geom.Vertex{path.Sub(s2, s1+n)}
			} else {
				pieces = [][]geom.Vertex{path.Sub(s2, s1)}
			}
		} else {
			lo, hi := math.Min(s1, s2), math.Max(s1, s2)
			if lo > pathTol {
				pieces = append(pieces, path.Sub(0, lo))
			}
			if hi < n-pathTol {
				pieces = append(pieces, path.Sub(hi, n))
			}
		}
	}
	for _, p := range pieces {
		if len(p) < 2 {
			return fmt.Errorf("invalid: nothing is left to keep")
		}
	}
	if len(pieces) == 0 {
		d.setEnt(e.handle, nil)
		return nil
	}
	d.replaceWith(e, pieces, false, acc)
	return nil
}
