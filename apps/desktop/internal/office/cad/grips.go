package cad

import (
	"fmt"
	"math"

	"clarae/apps/desktop/internal/office/cad/dxf"
	"clarae/apps/desktop/internal/office/cad/geom"
)

// Grips returns the grips of the entities (see Grip). An id that does not exist is left out.
func (d *Drawing) Grips(ids []string) ([]GripSet, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return nil, ErrClosed
	}
	if len(ids) > 1000 {
		ids = ids[:1000]
	}
	out := make([]GripSet, 0, len(ids))
	for _, id := range ids {
		e := d.ents[id]
		if e == nil || e.paper {
			continue
		}
		gs := d.gripsOf(e)
		if gs == nil {
			gs = []Grip{}
		}
		out = append(out, GripSet{ID: id, Type: e.obj.Type(), Editable: e.editable() && !d.readOnly && !d.lockedLayer(e.layer), Grips: gs})
	}
	return out, nil
}

func grip(i int, kind string, p geom.Pt) Grip { return Grip{Index: i, Kind: kind, X: p.X, Y: p.Y} }

// worldArc is the arc of an ARC entity in the world.
func worldArc(e *ent) geom.Arc {
	o := e.obj
	return wcsArc(geom.Arc{C: pt(o, 10, 20), R: o.Float(40, 0), A0: geom.Rad(o.Float(50, 0)), A1: geom.Rad(o.Float(51, 360))}, e.ocs())
}

// worldEllipse is the ellipse of an ELLIPSE entity as it is drawn.
func worldEllipse(e *ent) (geom.Ellipse, bool) {
	el := ellipseOf(e.obj)
	return el, el.Ratio > 0 && el.Major.Len() > 0
}

// anchorOf is the point a point-like entity is placed at, in the world.
func anchorOf(e *ent) geom.Pt {
	o := e.obj
	switch e.kind {
	case kText:
		return e.ocs().Apply(textAnchor(o))
	case kPoint, kXLine, kRay, kMText, kInsert:
		return e.ocs().Apply(pt(o, 10, 20))
	}
	return pt(o, 10, 20)
}

// maxGripsPerEntity bounds the grips of one entity: a polyline of a million vertices does not send two
// million handles to the canvas (the first ones are listed).
const maxGripsPerEntity = 10_000

func (d *Drawing) gripsOf(e *ent) []Grip {
	o := e.obj
	switch e.kind {
	case kLine:
		a, b := pt(o, 10, 20), pt(o, 11, 21)
		return []Grip{grip(0, GripEndpoint, a), grip(1, GripEndpoint, b), grip(2, GripMidpoint, a.Mid(b))}
	case kCircle:
		a := wcsArc(geom.Circle(pt(o, 10, 20), o.Float(40, 0)), e.ocs())
		out := []Grip{grip(0, GripCenter, a.C)}
		for k := 0; k < 4; k++ {
			out = append(out, grip(k+1, GripQuadrant, geom.Polar(a.C, a.R, float64(k)*math.Pi/2)))
		}
		return out
	case kArc:
		a := worldArc(e)
		return []Grip{grip(0, GripCenter, a.C), grip(1, GripEndpoint, a.Start()), grip(2, GripEndpoint, a.End()), grip(3, GripMidpoint, a.Mid())}
	case kLWPoly, kPoly2D:
		vs := e.wcsVertices()
		closed := isClosed(o)
		var out []Grip
		for i, v := range vs {
			if i >= maxGripsPerEntity {
				break
			}
			out = append(out, grip(i, GripVertex, v.P))
		}
		for j := 0; j < polySegs(len(vs), closed) && j < maxGripsPerEntity; j++ {
			a, b := vs[j].P, vs[(j+1)%len(vs)].P
			mid := a.Mid(b)
			if arc, _, ok := geom.BulgeArc(a, b, vs[j].Bulge); ok {
				mid = arc.Mid()
			}
			out = append(out, grip(len(vs)+j, GripMidpoint, mid))
		}
		return out
	case kEllipse:
		el, ok := worldEllipse(e)
		if !ok {
			return nil
		}
		mn := el.Minor()
		out := []Grip{grip(0, GripCenter, el.C), grip(1, GripQuadrant, el.C.Add(el.Major)), grip(2, GripQuadrant, el.C.Add(mn)),
			grip(3, GripQuadrant, el.C.Sub(el.Major)), grip(4, GripQuadrant, el.C.Sub(mn))}
		if el.Sweep() < 2*math.Pi-1e-9 {
			out = append(out, grip(5, GripEndpoint, el.At(el.T0)), grip(6, GripEndpoint, el.At(el.T0+el.Sweep())))
		}
		return out
	case kPoint:
		return []Grip{grip(0, GripNode, pt(o, 10, 20))}
	case kText, kMText, kInsert:
		return []Grip{grip(0, GripInsertion, anchorOf(e))}
	case kXLine, kRay:
		return []Grip{grip(0, GripNode, pt(o, 10, 20))}
	case kDimension:
		return dimGrips(o)
	case kSpline:
		s, fit := splineOf(o)
		if fitGrips(fit) {
			out := make([]Grip, 0, min(len(fit), maxGripsPerEntity))
			for i, p := range fit {
				if i >= maxGripsPerEntity {
					break
				}
				out = append(out, grip(i, GripVertex, p))
			}
			return out
		}
		if s == nil {
			return nil
		}
		out := make([]Grip, 0, min(len(s.Ctrl), maxGripsPerEntity))
		for i, p := range s.Ctrl {
			if i >= maxGripsPerEntity {
				break
			}
			out = append(out, grip(i, GripVertex, p))
		}
		return out
	}
	return nil
}

func polySegs(n int, closed bool) int {
	if n < 2 {
		return 0
	}
	if closed {
		return n
	}
	return n - 1
}

// ---- setGeometry ----

func (d *Drawing) opSetGeometry(op *Op, acc *applyAcc) error {
	if len(op.IDs) != 1 {
		return fmt.Errorf("invalid: setGeometry takes one entity")
	}
	if len(op.Pts) < 2 || !finiteAll(op.Pts[:2]...) {
		return fmt.Errorf("invalid: setGeometry needs a point")
	}
	e := d.target(op.IDs[0], acc, true)
	if e == nil {
		return nil
	}
	o := e.obj.Clone()
	if err := d.moveGrip(e, &o, op.Index, geom.Pt{X: op.Pts[0], Y: op.Pts[1]}); err != nil {
		return err
	}
	d.setEnt(e.handle, d.modified(e, &o))
	return nil
}

func gripErr(e *ent, idx int) error {
	return fmt.Errorf("invalid: %s has no grip %d", e.obj.Type(), idx)
}

// toOCS maps a world point to the OCS of the entity (a flip is its own inverse).
func toOCS(m geom.Affine, p geom.Pt) geom.Pt {
	if m.IsIdentity() {
		return p
	}
	return m.Apply(p)
}

// translateObj moves the whole entity by (dx, dy) in the world.
func translateObj(e *ent, o *dxf.Object, dx, dy float64) error {
	xf := geom.Translate(dx, dy)
	if m := e.ocs(); !m.IsIdentity() {
		xf = m.Then(xf).Then(m)
	}
	if !transformObj(o, e.kind, xf) {
		return fmt.Errorf("invalid: the entity cannot be moved")
	}
	return nil
}

func writeArc(o *dxf.Object, e *ent, wa geom.Arc) error {
	t := wa
	if m := e.ocs(); !m.IsIdentity() {
		var ok bool
		if t, ok = wa.Transform(m); !ok {
			return fmt.Errorf("invalid: the arc cannot be written")
		}
	}
	o.SetFloat(10, t.C.X)
	o.SetFloat(20, t.C.Y)
	o.SetFloat(40, t.R)
	o.SetFloat(50, geom.Deg(geom.NormAngle(t.A0)))
	o.SetFloat(51, geom.Deg(geom.NormAngle(t.A0+t.Sweep())))
	return nil
}

func (d *Drawing) moveGrip(e *ent, o *dxf.Object, idx int, p geom.Pt) error {
	m := e.ocs()
	switch e.kind {
	case kLine:
		a, b := pt(o, 10, 20), pt(o, 11, 21)
		switch idx {
		case 0:
			a = p
		case 1:
			b = p
		case 2:
			dl := p.Sub(a.Mid(b))
			a, b = a.Add(dl), b.Add(dl)
		default:
			return gripErr(e, idx)
		}
		if a.Dist(b) < geom.Eps {
			return fmt.Errorf("invalid: the line would have no length")
		}
		o.SetFloat(10, a.X)
		o.SetFloat(20, a.Y)
		o.SetFloat(11, b.X)
		o.SetFloat(21, b.Y)
	case kCircle:
		c := m.Apply(pt(o, 10, 20))
		switch {
		case idx == 0:
			np := toOCS(m, p)
			o.SetFloat(10, np.X)
			o.SetFloat(20, np.Y)
		case idx >= 1 && idx <= 4:
			r := p.Dist(c)
			if !(r > geom.Eps) {
				return fmt.Errorf("invalid: the radius would be zero")
			}
			o.SetFloat(40, r)
		default:
			return gripErr(e, idx)
		}
	case kArc:
		wa := worldArc(e)
		switch idx {
		case 0:
			wa.C = p
		case 1:
			end := wa.A0 + wa.Sweep()
			wa.A0, wa.A1 = p.Sub(wa.C).Angle(), end
		case 2:
			wa.A1 = p.Sub(wa.C).Angle()
		case 3:
			na, ok := geom.ArcThrough3(wa.Start(), p, wa.End())
			if !ok {
				return fmt.Errorf("invalid: the three points are collinear")
			}
			wa = na
		default:
			return gripErr(e, idx)
		}
		if idx == 1 || idx == 2 {
			if sw := geom.NormAngle(wa.A1 - wa.A0); sw < 1e-9 || sw > 2*math.Pi-1e-9 {
				return fmt.Errorf("invalid: the arc would have no extent")
			}
		}
		if err := writeArc(o, e, wa); err != nil {
			return err
		}
	case kLWPoly, kPoly2D:
		return d.movePolyGrip(e, o, idx, p)
	case kEllipse:
		return moveEllipseGrip(e, o, idx, p)
	case kPoint, kText, kMText, kInsert, kXLine, kRay:
		if idx != 0 {
			return gripErr(e, idx)
		}
		a := anchorOf(e)
		return translateObj(e, o, p.X-a.X, p.Y-a.Y)
	case kSpline:
		return moveSplineGrip(e, o, idx, p)
	case kDimension:
		return d.moveDimGrip(e, o, idx, p)
	default:
		return fmt.Errorf("invalid: %s has no grips", o.Type())
	}
	return nil
}

func (d *Drawing) movePolyGrip(e *ent, o *dxf.Object, idx int, p geom.Pt) error {
	vs := append([]geom.Vertex(nil), e.wcsVertices()...)
	closed := isClosed(o)
	n := len(vs)
	switch {
	case idx >= 0 && idx < n:
		vs[idx].P = p
	case idx >= n && idx < n+polySegs(n, closed):
		j := idx - n
		a, b := vs[j].P, vs[(j+1)%n].P
		if vs[j].Bulge == 0 {
			dl := p.Sub(a.Mid(b))
			vs[j].P, vs[(j+1)%n].P = a.Add(dl), b.Add(dl)
		} else {
			arc, ok := geom.ArcThrough3(a, p, b)
			if !ok {
				return fmt.Errorf("invalid: the three points are collinear")
			}
			bl := math.Tan(arc.Sweep() / 4)
			if p.Sub(a).Cross(b.Sub(p)) < 0 {
				bl = -bl
			}
			vs[j].Bulge = bl
		}
	default:
		return gripErr(e, idx)
	}
	// back to the OCS of the entity
	m := e.ocs()
	for i := range vs {
		vs[i].P = toOCS(m, vs[i].P)
		if m.Det() < 0 {
			vs[i].Bulge = -vs[i].Bulge
		}
	}
	old := e.vertices()
	if e.kind == kLWPoly {
		for i := range vs {
			if i < len(old) && vs[i] != old[i] {
				setLWVertex(o, i, vs[i])
			}
		}
		return nil
	}
	k := 0
	for i := range o.Sub {
		v := &o.Sub[i]
		if v.Type() != "VERTEX" || v.Int(70, 0)&16 != 0 {
			continue
		}
		if k < len(vs) && vs[k] != old[k] {
			v.SetFloat(10, vs[k].P.X)
			v.SetFloat(20, vs[k].P.Y)
			if vs[k].Bulge != 0 {
				v.SetFloat(42, vs[k].Bulge)
			} else {
				v.Remove(42)
			}
		}
		k++
	}
	return nil
}

// setLWVertex writes vertex k of a LWPOLYLINE object in place (its other groups stay).
func setLWVertex(o *dxf.Object, k int, v geom.Vertex) {
	i := o.Index(10, k)
	if i < 0 || i+1 >= len(o.Pairs) {
		return
	}
	o.Pairs[i].Value = dxf.FormatFloat(v.P.X)
	if o.Pairs[i+1].Code == 20 {
		o.Pairs[i+1].Value = dxf.FormatFloat(v.P.Y)
	}
	end := len(o.Pairs)
	if j := o.Index(10, k+1); j >= 0 {
		end = j
	}
	for q := i + 1; q < end; q++ {
		if o.Pairs[q].Code == 42 {
			if v.Bulge == 0 {
				o.Pairs = append(o.Pairs[:q], o.Pairs[q+1:]...)
			} else {
				o.Pairs[q].Value = dxf.FormatFloat(v.Bulge)
			}
			return
		}
		if o.Pairs[q].Code >= 1000 || o.Pairs[q].Code == 102 {
			break
		}
	}
	if v.Bulge != 0 {
		o.Pairs = append(o.Pairs, dxf.Pair{})
		copy(o.Pairs[i+3:], o.Pairs[i+2:])
		o.Pairs[i+2] = dxf.Pair{Code: 42, Value: dxf.FormatFloat(v.Bulge)}
	}
}

func moveEllipseGrip(e *ent, o *dxf.Object, idx int, p geom.Pt) error {
	el, ok := worldEllipse(e)
	if !ok {
		return fmt.Errorf("invalid: degenerate ellipse")
	}
	partial := el.Sweep() < 2*math.Pi-1e-9
	if partial && normalClass(o) != ocsWorld {
		return fmt.Errorf("invalid: this elliptical arc has a mirrored extrusion")
	}
	switch idx {
	case 0:
		el.C = p
	case 1, 3:
		mj := p.Sub(el.C)
		if idx == 3 {
			mj = el.C.Sub(p)
		}
		if !(mj.Len() > geom.Eps) {
			return fmt.Errorf("invalid: the major axis would be zero")
		}
		el.Major = mj
	case 2, 4:
		r := p.Dist(el.C) / el.Major.Len()
		if !(r > 1e-6) {
			return fmt.Errorf("invalid: the minor axis would be zero")
		}
		el.Ratio = math.Min(r, 1)
	case 5, 6:
		if !partial {
			return gripErr(e, idx)
		}
		mn := el.Minor()
		v := p.Sub(el.C)
		t := math.Atan2(v.Dot(mn)/mn.Dot(mn), v.Dot(el.Major)/el.Major.Dot(el.Major))
		if idx == 5 {
			el.T0 = geom.NormAngle(t)
		} else {
			el.T1 = geom.NormAngle(t)
		}
		if math.Abs(geom.NormAngle(el.T1-el.T0)) < 1e-9 {
			return fmt.Errorf("invalid: the elliptical arc would have no extent")
		}
	default:
		return gripErr(e, idx)
	}
	o.SetFloat(10, el.C.X)
	o.SetFloat(20, el.C.Y)
	o.SetFloat(11, el.Major.X)
	o.SetFloat(21, el.Major.Y)
	o.SetFloat(40, el.Ratio)
	if partial {
		o.SetFloat(41, el.T0)
		o.SetFloat(42, el.T1)
	}
	return nil
}

func moveSplineGrip(e *ent, o *dxf.Object, idx int, p geom.Pt) error {
	if len(o.Floats(41)) > 0 {
		return fmt.Errorf("invalid: a rational spline is not edited with grips")
	}
	s, fit := splineOf(e.obj)
	if fitGrips(fit) {
		if idx < 0 || idx >= len(fit) {
			return gripErr(e, idx)
		}
		pts := append([]geom.Pt(nil), fit...)
		pts[idx] = p
		ns, ok := geom.FitSpline(pts, e.obj.Int(71, 3))
		if !ok {
			return fmt.Errorf("invalid: the fit points do not define a curve")
		}
		setSplineData(o, ns, pts)
		return nil
	}
	if s == nil {
		return fmt.Errorf("invalid: the spline is not valid")
	}
	if idx < 0 || idx >= len(s.Ctrl) {
		return gripErr(e, idx)
	}
	ns := *s
	ns.Ctrl = append([]geom.Pt(nil), s.Ctrl...)
	ns.Ctrl[idx] = p
	// a spline with more fit points than the editor refits (maxFitPoints) is edited by its control
	// points, and the fit points, which no longer describe it, are dropped
	setSplineData(o, ns, nil)
	return nil
}

// fitGrips reports whether the grips of a spline are its fit points: it has some, and few enough to be
// refitted on every drag (beyond maxFitPoints the control points are the grips).
func fitGrips(fit []geom.Pt) bool { return len(fit) >= 2 && len(fit) <= maxFitPoints }

// setSplineData rewrites the counts, knots, control points and fit points of a SPLINE object.
func setSplineData(o *dxf.Object, s geom.Spline, fit []geom.Pt) {
	out := o.Pairs[:0]
	for _, p := range o.Pairs {
		switch p.Code {
		case 72, 73, 74, 40, 41, 10, 20, 30, 11, 21, 31:
			continue
		}
		out = append(out, p)
	}
	o.Pairs = out
	at := o.TailIndex()
	ins := []dxf.Pair{{Code: 72, Value: fmt.Sprint(len(s.Knots))}, {Code: 73, Value: fmt.Sprint(len(s.Ctrl))}, {Code: 74, Value: fmt.Sprint(len(fit))}}
	for _, k := range s.Knots {
		ins = append(ins, fp(40, k))
	}
	for _, c := range s.Ctrl {
		ins = append(ins, fp(10, c.X), fp(20, c.Y), fp(30, 0))
	}
	for _, c := range fit {
		ins = append(ins, fp(11, c.X), fp(21, c.Y), fp(31, 0))
	}
	rest := append([]dxf.Pair(nil), o.Pairs[at:]...)
	o.Pairs = append(append(o.Pairs[:at], ins...), rest...)
}
