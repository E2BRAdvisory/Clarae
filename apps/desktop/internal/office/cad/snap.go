package cad

import (
	"math"
	"sort"
	"strings"

	"clarae/apps/desktop/internal/office/cad/dxf"
	"clarae/apps/desktop/internal/office/cad/geom"
)

// extensionReach is how many apertures away from the cursor an entity may end and still offer its
// prolongation to the extension snap.
const extensionReach = 60

type snapCand struct {
	p    geom.Pt
	kind string
	id   string
	prio int
	dist float64
}

var snapPrio = map[string]int{SnapEndpoint: 1, SnapNode: 1, SnapInsertion: 1, SnapCenter: 2, SnapQuadrant: 3, SnapMidpoint: 3, SnapIntersection: 4,
	SnapPerpendicular: 5, SnapTangent: 5, SnapParallel: 6, SnapExtension: 7, SnapNearest: 9}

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
// See SnapAt for the modes that need a starting point.
func (d *Drawing) Snap(x, y float64, modes []string, aperture float64) (SnapResult, error) {
	return d.SnapAt(SnapRequest{X: x, Y: y, Aperture: aperture, Modes: modes})
}

// SnapAt is Snap with a request: perpendicular, tangent and parallel snaps need From, parallel the
// lines in RefIDs. The result is the best candidate and, in Candidates, all of them nearest first.
func (d *Drawing) SnapAt(req SnapRequest) (SnapResult, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return SnapResult{}, ErrClosed
	}
	x, y, aperture := req.X, req.Y, req.Aperture
	if !finiteAll(x, y, aperture) || !(aperture > 0) {
		return SnapResult{}, &dxf.Error{Msg: "invalid snap request"}
	}
	var from *geom.Pt
	if req.FromX != nil && req.FromY != nil && finiteAll(*req.FromX, *req.FromY) {
		from = &geom.Pt{X: *req.FromX, Y: *req.FromY}
	}
	want := map[string]bool{}
	for _, m := range req.Modes {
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
	var all, exact []owned // exact: the lines and arcs themselves (an ellipse is a chain of tiny segments)
	for _, rid := range rids {
		e := d.byRid[rid]
		if l := d.layerFor(e.layer); l != nil && !l.visible() {
			continue
		}
		o := e.obj
		switch e.kind {
		case kPoint:
			if want[SnapNode] {
				add(pt(o, 10, 20), SnapNode, e.handle)
			} else {
				add(pt(o, 10, 20), SnapEndpoint, e.handle)
			}
		case kText, kMText, kInsert:
			if want[SnapInsertion] {
				add(e.ocs().Apply(pt(o, 10, 20)), SnapInsertion, e.handle)
			} else {
				add(e.ocs().Apply(pt(o, 10, 20)), SnapEndpoint, e.handle)
			}
		case kEllipse:
			el := ellipseOf(o)
			add(el.C, SnapCenter, e.handle)
			if el.Sweep() < 2*math.Pi-1e-9 {
				add(el.At(el.T0), SnapEndpoint, e.handle)
				add(el.At(el.T0+el.Sweep()), SnapEndpoint, e.handle)
			}
			if want[SnapQuadrant] && el.Ratio > 0 {
				for k := 0; k < 4; k++ {
					if t := float64(k) * math.Pi / 2; (geom.Arc{A0: el.T0, A1: el.T1}).Contains(t) {
						add(el.At(t), SnapQuadrant, e.handle)
					}
				}
			}
		case kXLine, kRay:
			if e.kind == kRay {
				add(pt(o, 10, 20), SnapEndpoint, e.handle)
			}
			if c, ok := infiniteCurve(e); ok {
				all = append(all, owned{c, e.handle})
				exact = append(exact, owned{c, e.handle})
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
				if want[SnapQuadrant] {
					for k := 0; k < 4; k++ {
						if ang := float64(k) * math.Pi / 2; c.Arc.Contains(ang) {
							add(geom.Polar(c.Arc.C, c.Arc.R, ang), SnapQuadrant, e.handle)
						}
					}
				}
			} else {
				add(c.A, SnapEndpoint, e.handle)
				add(c.B, SnapEndpoint, e.handle)
				add(c.A.Mid(c.B), SnapMidpoint, e.handle)
			}
			all = append(all, owned{c, e.handle})
			exact = append(exact, owned{c, e.handle})
		}
	}
	if want[SnapExtension] {
		// the prolongation of a line or an arc is looked for further from the cursor than the aperture:
		// the cursor is beyond the end of the entity
		wide := d.visibleRids(box.Expand(extensionReach * aperture))
		if len(wide) > 400 {
			wide = wide[:400]
		}
		for _, rid := range wide {
			e := d.byRid[rid]
			if l := d.layerFor(e.layer); l != nil && !l.visible() {
				continue
			}
			if e.kind != kLine && e.kind != kArc {
				continue
			}
			for _, c := range curvesOf(e) {
				if c.IsArc {
					if v := p.Sub(c.Arc.C); v.Len() > geom.Eps && !c.Arc.IsFull() && !c.Arc.Contains(v.Angle()) {
						add(geom.Polar(c.Arc.C, c.Arc.R, v.Angle()), SnapExtension, e.handle)
					}
					continue
				}
				dir := c.B.Sub(c.A)
				if l2 := dir.Dot(dir); l2 > 0 {
					if t := p.Sub(c.A).Dot(dir) / l2; t < 0 || t > 1 {
						add(c.A.Add(dir.Mul(t)), SnapExtension, e.handle)
					}
				}
			}
		}
	}
	if from != nil {
		if want[SnapPerpendicular] {
			for _, oc := range exact {
				for _, q := range geom.PerpendicularFeet(*from, oc.c, false) {
					add(q, SnapPerpendicular, oc.id)
				}
			}
		}
		if want[SnapTangent] {
			for _, oc := range exact {
				if !oc.c.IsArc {
					continue
				}
				for _, q := range geom.TangentPoints(*from, oc.c.Arc.C, oc.c.Arc.R) {
					if oc.c.Arc.Contains(q.Sub(oc.c.Arc.C).Angle()) {
						add(q, SnapTangent, oc.id)
					}
				}
			}
		}
		if want[SnapParallel] {
			seen := map[string]bool{}
			for _, id := range req.RefIDs {
				e := d.ents[id]
				if e == nil || e.kind != kLine || seen[id] {
					continue
				}
				seen[id] = true
				dir := pt(e.obj, 11, 21).Sub(pt(e.obj, 10, 20)).Unit()
				if dir == (geom.Pt{}) {
					continue
				}
				t := p.Sub(*from).Dot(dir)
				add(from.Add(dir.Mul(t)), SnapParallel, id)
			}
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
	if len(cands) == 0 && want[SnapNearest] {
		for _, oc := range all {
			dd, q := geom.DistPtCurve(p, oc.c)
			if dd <= aperture {
				cands = append(cands, snapCand{q, SnapNearest, oc.id, snapPrio[SnapNearest], dd})
			}
		}
	}
	if len(cands) == 0 {
		return SnapResult{}, nil
	}
	sort.SliceStable(cands, func(i, j int) bool {
		a, b := cands[i], cands[j]
		if math.Abs(a.dist-b.dist) > 1e-12 {
			return a.dist < b.dist
		}
		return a.prio < b.prio
	})
	var list []SnapResult
	for _, c := range cands {
		dup := false
		for _, r := range list {
			if r.Kind == c.kind && math.Abs(r.X-c.p.X) < 1e-9 && math.Abs(r.Y-c.p.Y) < 1e-9 {
				dup = true
				break
			}
		}
		if !dup && len(list) < 32 {
			list = append(list, SnapResult{Found: true, X: c.p.X, Y: c.p.Y, Kind: c.kind, ID: c.id})
		}
	}
	best := list[0]
	best.Candidates = list
	return best, nil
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
	rc := &rctx{d: d, ppu: 1 / aperture, tol: 0.35 * aperture, noView: true, noLOD: true, budget: maxPrimitives, visits: maxVisits, view: box.Expand(aperture * 4)}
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
		if crossing || (!e.infinite() && box.ContainsBox(e.bbox)) {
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
		case kXLine, kRay:
			info.Pts = []float64{o.Float(10, 0), o.Float(20, 0), o.Float(11, 0), o.Float(21, 0)}
		case kSpline:
			s, fit := splineOf(o)
			pts := fit
			if s != nil {
				pts = s.Ctrl
			}
			for _, p := range pts {
				info.Pts = append(info.Pts, p.X, p.Y)
			}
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
			info.Attributes = attributeInfos(o)
		case kHatch:
			hi := hatchInfo(o)
			info.Hatch = &hi
		case kDimension:
			info.Dim = dimInfo(o)
			if info.Dim != nil {
				info.Pts = info.Dim.Pts
			}
		}
		out = append(out, info)
	}
	return out, nil
}
