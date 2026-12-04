package cad

import (
	"math"
	"sort"
	"strings"

	"clarae/apps/desktop/internal/office/cad/dxf"
	"clarae/apps/desktop/internal/office/cad/geom"
)

type snapCand struct {
	p    geom.Pt
	kind string
	id   string
	prio int
	dist float64
}

var snapPrio = map[string]int{SnapEndpoint: 1, SnapCenter: 2, SnapMidpoint: 3, SnapIntersection: 4, SnapNearest: 9}

// curvesOf returns the segments and arcs of an entity, for the snaps.
func curvesOf(e *ent) []geom.Curve {
	o := e.obj
	m := e.ocs()
	switch e.kind {
	case kLine:
		return []geom.Curve{geom.SegCurve(pt(o, 10, 20), pt(o, 11, 21))}
	case kCircle:
		if r := o.Float(40, 0); r > 0 {
			return []geom.Curve{geom.ArcCurve(wcsArc(geom.Circle(pt(o, 10, 20), r), m))}
		}
	case kArc:
		if r := o.Float(40, 0); r > 0 {
			return []geom.Curve{geom.ArcCurve(wcsArc(geom.Arc{C: pt(o, 10, 20), R: r, A0: geom.Rad(o.Float(50, 0)), A1: geom.Rad(o.Float(51, 360))}, m))}
		}
	case kLWPoly, kPoly2D:
		vs := e.wcsVertices()
		closed := isClosed(o)
		var out []geom.Curve
		for i := range vs {
			if i+1 >= len(vs) && !closed {
				break
			}
			a, b := vs[i].P, vs[(i+1)%len(vs)].P
			if arc, _, ok := geom.BulgeArc(a, b, vs[i].Bulge); ok {
				out = append(out, geom.ArcCurve(arc))
			} else if a != b {
				out = append(out, geom.SegCurve(a, b))
			}
		}
		return out
	case kEllipse:
		el := ellipseOf(o)
		if el.Ratio > 0 && el.Major.Len() > 0 {
			pts := el.Tessellate(el.Major.Len() / 500)
			var out []geom.Curve
			for i := 0; i+1 < len(pts); i++ {
				out = append(out, geom.SegCurve(pts[i], pts[i+1]))
			}
			return out
		}
	}
	return nil
}

// wcsArc maps an arc given in an OCS to the world (a mirror swaps its ends; a map that is not a
// similarity keeps the centre and the radius mapped as well as it can be).
func wcsArc(a geom.Arc, m geom.Affine) geom.Arc {
	if m.IsIdentity() {
		return a
	}
	if t, ok := a.Transform(m); ok {
		return t
	}
	a.C = m.Apply(a.C)
	return a
}

// Snap finds the snap point nearest to (x, y) within the aperture (drawing units) among the modes.
func (d *Drawing) Snap(x, y float64, modes []string, aperture float64) (SnapResult, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return SnapResult{}, ErrClosed
	}
	if !finiteAll(x, y, aperture) || !(aperture > 0) {
		return SnapResult{}, &dxf.Error{Msg: "invalid snap request"}
	}
	want := map[string]bool{}
	for _, m := range modes {
		want[m] = true
	}
	p := geom.Pt{X: x, Y: y}
	box := geom.BBox{MinX: x - aperture, MinY: y - aperture, MaxX: x + aperture, MaxY: y + aperture}
	rids := d.visibleRids(box)
	if len(rids) > 400 {
		rids = rids[:400]
	}
	var cands []snapCand
	add := func(q geom.Pt, kind, id string) {
		if !want[kind] {
			return
		}
		if dd := q.Dist(p); dd <= aperture {
			cands = append(cands, snapCand{q, kind, id, snapPrio[kind], dd})
		}
	}
	type owned struct {
		c  geom.Curve
		id string
	}
	var all []owned
	for _, rid := range rids {
		e := d.byRid[rid]
		if l := d.layerFor(e.layer); l != nil && !l.visible() {
			continue
		}
		o := e.obj
		switch e.kind {
		case kPoint:
			add(pt(o, 10, 20), SnapEndpoint, e.handle)
		case kText, kMText, kInsert:
			add(e.ocs().Apply(pt(o, 10, 20)), SnapEndpoint, e.handle)
		case kEllipse:
			el := ellipseOf(o)
			add(el.C, SnapCenter, e.handle)
			if el.Sweep() < 2*math.Pi-1e-9 {
				add(el.At(el.T0), SnapEndpoint, e.handle)
				add(el.At(el.T0+el.Sweep()), SnapEndpoint, e.handle)
			}
		}
		for _, c := range curvesOf(e) {
			if e.kind == kEllipse {
				all = append(all, owned{c, e.handle})
				continue
			}
			if c.IsArc {
				add(c.Arc.C, SnapCenter, e.handle)
				if !c.Arc.IsFull() {
					add(c.Arc.Start(), SnapEndpoint, e.handle)
					add(c.Arc.End(), SnapEndpoint, e.handle)
					add(c.Arc.Mid(), SnapMidpoint, e.handle)
				}
			} else {
				add(c.A, SnapEndpoint, e.handle)
				add(c.B, SnapEndpoint, e.handle)
				add(c.A.Mid(c.B), SnapMidpoint, e.handle)
			}
			all = append(all, owned{c, e.handle})
		}
	}
	if want[SnapIntersection] && len(all) > 1 {
		if len(all) > 120 {
			sort.Slice(all, func(i, j int) bool {
				di, _ := geom.DistPtCurve(p, all[i].c)
				dj, _ := geom.DistPtCurve(p, all[j].c)
				return di < dj
			})
			all = all[:120]
		}
		for i := 0; i < len(all); i++ {
			for j := i + 1; j < len(all); j++ {
				if !all[i].c.BBox().Expand(aperture).Intersects(all[j].c.BBox().Expand(aperture)) {
					continue
				}
				for _, q := range geom.Intersect(all[i].c, all[j].c, false, false) {
					add(q, SnapIntersection, all[i].id)
				}
			}
		}
	}
	best := pickCand(cands)
	if best == nil && want[SnapNearest] {
		var nearest []snapCand
		for _, oc := range all {
			dd, q := geom.DistPtCurve(p, oc.c)
			if dd <= aperture {
				nearest = append(nearest, snapCand{q, SnapNearest, oc.id, 9, dd})
			}
		}
		best = pickCand(nearest)
	}
	if best == nil {
		return SnapResult{}, nil
	}
	return SnapResult{Found: true, X: best.p.X, Y: best.p.Y, Kind: best.kind, ID: best.id}, nil
}

func pickCand(c []snapCand) *snapCand {
	if len(c) == 0 {
		return nil
	}
	best := &c[0]
	for i := 1; i < len(c); i++ {
		q := &c[i]
		if q.dist < best.dist-1e-12 || (math.Abs(q.dist-best.dist) <= 1e-12 && q.prio < best.prio) {
			best = q
		}
	}
	return best
}

// ---- picking ----

func primDistance(p RenderPrimitive, q geom.Pt) float64 {
	v := p.Pts
	switch p.Kind {
	case KindLine:
		dd, _ := geom.DistPtSeg(q, geom.Pt{X: v[0], Y: v[1]}, geom.Pt{X: v[2], Y: v[3]})
		return dd
	case KindPolyline:
		pts := make([]geom.Pt, len(v)/2)
		for i := range pts {
			pts[i] = geom.Pt{X: v[2*i], Y: v[2*i+1]}
		}
		return geom.DistPtPolyline(q, pts, p.Closed)
	case KindArc:
		dd, _ := geom.DistPtArc(q, geom.Arc{C: geom.Pt{X: v[0], Y: v[1]}, R: v[2], A0: v[3], A1: v[4]})
		return dd
	case KindCircle:
		return math.Abs(q.Dist(geom.Pt{X: v[0], Y: v[1]}) - v[2])
	case KindEllipse:
		el := geom.Ellipse{C: geom.Pt{X: v[0], Y: v[1]}, Major: geom.Polar(geom.Pt{}, v[2], v[4]), Ratio: v[3] / v[2], T0: v[5], T1: v[6]}
		pts := el.Tessellate(v[2] / 400)
		return geom.DistPtPolyline(q, pts, false)
	case KindPoint, KindLODPoint:
		return q.Dist(geom.Pt{X: v[0], Y: v[1]})
	case KindText:
		h := v[2]
		n := float64(len([]rune(p.Text)))
		lines := float64(strings.Count(p.Text, "\n") + 1)
		w := n / lines * h * 0.6 * v[4]
		if lines > 1 {
			w = float64(longest(p.Text)) * h * 0.6
		}
		hh := h * lines
		local := geom.Rotate(-v[3], geom.Pt{X: v[0], Y: v[1]}).Apply(q)
		x0 := v[0] - v[5]*w/2
		y0 := v[1]
		switch int(v[6]) {
		case 2:
			y0 -= hh / 2
		case 3:
			y0 -= hh
		}
		dx := math.Max(math.Max(x0-local.X, local.X-(x0+w)), 0)
		dy := math.Max(math.Max(y0-local.Y, local.Y-(y0+hh)), 0)
		return math.Hypot(dx, dy)
	case KindFill:
		off := 0
		inside := false
		best := math.Inf(1)
		for _, cnt := range p.Rings {
			ring := make([]geom.Pt, cnt)
			for i := range ring {
				ring[i] = geom.Pt{X: v[2*(off+i)], Y: v[2*(off+i)+1]}
			}
			off += cnt
			if geom.PointInRing(q, ring) {
				inside = !inside
			}
			if dd := geom.DistPtPolyline(q, ring, true); dd < best {
				best = dd
			}
		}
		if inside {
			return 0
		}
		return best
	}
	return math.Inf(1)
}

func longest(s string) int {
	m := 0
	for _, l := range strings.Split(s, "\n") {
		if n := len([]rune(l)); n > m {
			m = n
		}
	}
	return m
}

// Pick returns the entities within the aperture of the point, nearest first (at most 50).
func (d *Drawing) Pick(x, y, aperture float64) ([]PickHit, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return nil, ErrClosed
	}
	if !finiteAll(x, y, aperture) || !(aperture > 0) {
		return nil, &dxf.Error{Msg: "invalid pick request"}
	}
	q := geom.Pt{X: x, Y: y}
	box := geom.BBox{MinX: x - aperture, MinY: y - aperture, MaxX: x + aperture, MaxY: y + aperture}
	rids := d.visibleRids(box)
	if len(rids) > 5000 {
		rids = rids[:5000]
	}
	rc := &rctx{d: d, ppu: 1 / aperture, tol: 0.35 * aperture, noView: true, noLOD: true, budget: maxPrimitives, visits: maxVisits}
	var hits []PickHit
	for _, rid := range rids {
		e := d.byRid[rid]
		if l := d.layerFor(e.layer); l != nil && !l.visible() {
			continue
		}
		rc.out = rc.out[:0]
		rc.id = e.handle
		rc.renderEnt(e, geom.Identity, nil, 0)
		best := math.Inf(1)
		for _, p := range rc.out {
			if dd := primDistance(p, q); dd < best {
				best = dd
			}
		}
		if best <= aperture {
			hits = append(hits, PickHit{ID: e.handle, Distance: best})
		}
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].Distance < hits[j].Distance })
	if len(hits) > 50 {
		hits = hits[:50]
	}
	if hits == nil {
		hits = []PickHit{} // a miss answers [] (JSON), never null: the UI indexes it
	}
	return hits, nil
}

// SelectBox returns the ids of the entities inside the box (window) or touching it (crossing).
func (d *Drawing) SelectBox(minX, minY, maxX, maxY float64, crossing bool) ([]string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return nil, ErrClosed
	}
	if !finiteAll(minX, minY, maxX, maxY) {
		return nil, &dxf.Error{Msg: "invalid box"}
	}
	box := geom.BBox{MinX: math.Min(minX, maxX), MinY: math.Min(minY, maxY), MaxX: math.Max(minX, maxX), MaxY: math.Max(minY, maxY)}
	var out []string
	for _, rid := range d.visibleRids(box) {
		e := d.byRid[rid]
		if l := d.layerFor(e.layer); l != nil && !l.visible() {
			continue
		}
		if crossing || box.ContainsBox(e.bbox) {
			out = append(out, e.handle)
			if len(out) >= 100_000 {
				break
			}
		}
	}
	if out == nil {
		out = []string{}
	}
	return out, nil
}

// Describe returns the properties of entities, for the properties panel.
func (d *Drawing) Describe(ids []string) ([]EntityInfo, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return nil, ErrClosed
	}
	if len(ids) > 1000 {
		ids = ids[:1000]
	}
	out := make([]EntityInfo, 0, len(ids))
	for _, id := range ids {
		e := d.ents[id]
		if e == nil {
			continue
		}
		o := e.obj
		info := EntityInfo{ID: id, Type: o.Type(), Layer: e.layer, Color: o.Int(62, 256), TrueColor: o.Int(420, -1), Linetype: o.Str(6, "BYLAYER"),
			Lineweight: o.Int(370, -1), Editable: e.editable() && !d.readOnly && !d.lockedLayer(e.layer), Bounds: extentsOf(e.bbox)}
		if !e.paper && !e.extrusionEditable() {
			info.Reason = ReasonExtrusion
		}
		m := e.ocs() // the points are reported in world coordinates
		switch e.kind {
		case kLine:
			info.Pts = []float64{o.Float(10, 0), o.Float(20, 0), o.Float(11, 0), o.Float(21, 0)}
		case kCircle:
			c := m.Apply(pt(o, 10, 20))
			info.Pts = []float64{c.X, c.Y, o.Float(40, 0)}
		case kArc:
			c := m.Apply(pt(o, 10, 20))
			a0, a1 := o.Float(50, 0), o.Float(51, 0)
			if !m.IsIdentity() {
				if t, ok := (geom.Arc{C: pt(o, 10, 20), R: o.Float(40, 0), A0: geom.Rad(a0), A1: geom.Rad(a1)}).Transform(m); ok {
					a0, a1 = geom.Deg(t.A0), geom.Deg(t.A1)
				}
			}
			info.Pts = []float64{c.X, c.Y, o.Float(40, 0), a0, a1}
		case kLWPoly, kPoly2D:
			vs := e.wcsVertices()
			for _, v := range vs {
				info.Pts = append(info.Pts, v.P.X, v.P.Y)
			}
		case kEllipse:
			el := ellipseOf(o)
			info.Pts = []float64{el.C.X, el.C.Y, el.Major.X, el.Major.Y, el.Ratio, el.T0, el.T1}
		case kPoint:
			info.Pts = []float64{o.Float(10, 0), o.Float(20, 0)}
		case kText, kMText:
			p, rot := m.Apply(pt(o, 10, 20)), textRotation(o)
			if m.Det() < 0 {
				rot = m.ApplyVec(geom.Pt{X: math.Cos(rot), Y: math.Sin(rot)}).Angle()
			}
			info.Pts = []float64{p.X, p.Y, textHeight(o), geom.Deg(rot)}
			info.Text = entityText(o)
		case kInsert:
			p, rot := m.Apply(pt(o, 10, 20)), o.Float(50, 0)
			if m.Det() < 0 {
				rot = geom.Deg(m.ApplyVec(geom.Pt{X: math.Cos(geom.Rad(rot)), Y: math.Sin(geom.Rad(rot))}).Angle())
			}
			info.Pts = []float64{p.X, p.Y, o.Float(41, 1), o.Float(42, 1), rot}
			info.Block = o.Str(2, "")
		}
		out = append(out, info)
	}
	return out, nil
}
