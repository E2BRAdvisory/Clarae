package cad

import (
	"math"
	"sort"
	"strings"

	"clarae/apps/desktop/internal/office/cad/dxf"
	"clarae/apps/desktop/internal/office/cad/geom"
)

// Bits of the viewport status flags (group 90).
const (
	vpPerspective = 0x1
	vpLocked      = 0x4000
	vpClipped     = 0x10000
	vpOffFlag     = 0x20000
)

// ViewportInfo describes a VIEWPORT entity of a layout (ADR-0084). Rect is the frame on the sheet
// (x1 y1 x2 y2, millimetres), Center and Height the part of the model it shows (the model point in the
// middle of the frame, the height of the view in model units), Twist the rotation of the view in degrees,
// Scale the paper units per model unit. Frame is set when the viewport is shown as a frame only (a 3D or
// perspective view, values out of range, over the 64 live viewports); Warnings say why. Frozen are the
// layers frozen in this viewport; Clip is the polygon of a clipped viewport (x y pairs on the sheet).
type ViewportInfo struct {
	ID       string     `json:"id"`
	Number   int        `json:"number"`
	System   bool       `json:"system,omitempty"` // the viewport of the sheet itself (number 1): never drawn
	Layer    string     `json:"layer"`
	Rect     [4]float64 `json:"rect"`
	Center   [2]float64 `json:"center"`
	Height   float64    `json:"height"`
	Twist    float64    `json:"twist"`
	Scale    float64    `json:"scale"`
	On       bool       `json:"on"`
	Locked   bool       `json:"locked,omitempty"`
	Frame    bool       `json:"frame,omitempty"`
	Frozen   []string   `json:"frozen,omitempty"`
	Clip     []float64  `json:"clip,omitempty"`
	Warnings []string   `json:"warnings,omitempty"`
}

type vport struct {
	pe     paperEnt
	info   ViewportInfo
	frozen map[string]bool // upper-case layer names
	m      geom.Affine     // model to paper
	clip   convex
	target geom.Pt
}

func vpSection(o *dxf.Object) secView {
	if s := sectionOf(o, "AcDbViewport"); s.valid() {
		return s
	}
	return secView{o, 0, len(o.Pairs)}
}

func okDim(v float64) bool { return v >= minDim && v <= maxDim }

const (
	minDim = 1e-6
	maxDim = 1e6
)

func (d *Drawing) layerHandles() map[string]string {
	m := map[string]string{}
	for _, l := range d.layers {
		if h := l.obj.Handle(); h != "" {
			m[h] = l.name
		}
	}
	return m
}

// invert is the inverse of an affine map (ok false when it is singular).
func invert(a geom.Affine) (geom.Affine, bool) {
	det := a.A*a.D - a.B*a.C
	if !(math.Abs(det) > 1e-300) || det-det != 0 {
		return geom.Affine{}, false
	}
	n := geom.Affine{A: a.D / det, B: -a.B / det, C: -a.C / det, D: a.A / det}
	n.E = -(n.A*a.E + n.C*a.F)
	n.F = -(n.B*a.E + n.D*a.F)
	return n, true
}

func (d *Drawing) parseViewport(pe paperEnt, lh map[string]string, lay *layoutRec) *vport {
	o := pe.e.obj
	s := vpSection(o)
	v := &vport{pe: pe}
	in := &v.info
	in.ID, in.Layer = pe.e.handle, pe.e.layer
	in.Number = s.int(69, 0)
	in.System = in.Number == 1
	flags := s.int(90, 0)
	status := s.int(68, 1)
	in.On = status != 0 && flags&vpOffFlag == 0
	in.Locked = flags&vpLocked != 0
	pc := geom.Pt{X: s.float(10, 0), Y: s.float(20, 0)}
	w, h := s.float(40, 0), s.float(41, 0)
	vc := geom.Pt{X: s.float(12, 0), Y: s.float(22, 0)}
	v.target = geom.Pt{X: s.float(17, 0), Y: s.float(27, 0)}
	vh := s.float(45, 0)
	in.Twist = s.float(51, 0)
	warn := func(m string) { in.Warnings = append(in.Warnings, m); in.Frame = true }
	if !finiteAll(pc.X, pc.Y, vc.X, vc.Y, v.target.X, v.target.Y, in.Twist) {
		warn("values-out-of-range")
		return v
	}
	in.Rect = [4]float64{pc.X - w/2, pc.Y - h/2, pc.X + w/2, pc.Y + h/2}
	if !okDim(w) || !okDim(h) || !okDim(vh) {
		warn("values-out-of-range")
		return v
	}
	in.Center = [2]float64{vc.X + v.target.X, vc.Y + v.target.Y}
	in.Height = vh
	in.Scale = h / vh
	if !okDim(in.Scale) {
		warn("scale-out-of-range")
		return v
	}
	dx, dy, dz := s.float(16, 0), s.float(26, 0), s.float(36, 1)
	if _, ok := s.get(16); !ok {
		dz = 1
	}
	if flags&vpPerspective != 0 {
		warn("perspective")
	} else if math.Abs(dx) > 1e-6 || math.Abs(dy) > 1e-6 || dz < 1-1e-6 {
		warn("3d-view")
	}
	for _, hnd := range o.All(331) {
		name, ok := lh[hnd]
		if !ok {
			continue
		}
		if v.frozen == nil {
			v.frozen = map[string]bool{}
		}
		if len(v.frozen) >= maxFrozenPerViewport {
			in.Warnings = append(in.Warnings, "too-many-frozen-layers")
			break
		}
		if !v.frozen[strings.ToUpper(name)] {
			v.frozen[strings.ToUpper(name)] = true
			in.Frozen = append(in.Frozen, name)
		}
	}
	sort.Strings(in.Frozen)
	rect := []geom.Pt{{X: in.Rect[0], Y: in.Rect[1]}, {X: in.Rect[2], Y: in.Rect[1]}, {X: in.Rect[2], Y: in.Rect[3]}, {X: in.Rect[0], Y: in.Rect[3]}}
	v.clip, _ = newConvex(rect)
	if ch := o.Str(340, ""); ch != "" {
		if poly, ok := d.clipPolygon(ch, lay); ok {
			if c, ok := newConvex(poly); ok {
				v.clip = c
				for _, p := range poly {
					in.Clip = append(in.Clip, p.X, p.Y)
				}
			} else {
				in.Warnings = append(in.Warnings, "clip-not-convex")
			}
		} else {
			in.Warnings = append(in.Warnings, "clip-not-polygonal")
		}
	} else if flags&vpClipped != 0 {
		in.Warnings = append(in.Warnings, "clip-not-polygonal")
	}
	tw := geom.Rad(in.Twist)
	v.m = geom.Translate(-in.Center[0], -in.Center[1]).Then(geom.Rotate(-tw, geom.Pt{})).Then(geom.ScaleAbout(in.Scale, in.Scale, geom.Pt{})).Then(geom.Translate(pc.X, pc.Y))
	return v
}

// clipPolygon reads the clip boundary a viewport points to: a closed LWPOLYLINE without bulges.
func (d *Drawing) clipPolygon(h string, lay *layoutRec) ([]geom.Pt, bool) {
	var e *ent
	for _, pe := range d.layoutEnts(lay) {
		if pe.e.handle == h {
			e = pe.e
			break
		}
	}
	if e == nil || e.kind != kLWPoly || !isClosed(e.obj) || normalClass(e.obj) != ocsWorld {
		return nil, false
	}
	vs := lwVertices(e.obj)
	if len(vs) < 3 || len(vs) > maxClipVertices {
		return nil, false
	}
	pts := make([]geom.Pt, len(vs))
	for i, v := range vs {
		if v.Bulge != 0 || !finiteAll(v.P.X, v.P.Y) {
			return nil, false
		}
		pts[i] = v.P
	}
	return pts, true
}

// viewportsOf lists the viewports of a layout in file order. At most 512 are read and at most 64 live
// ones are drawn: the others are kept in the file and shown as frames.
func (d *Drawing) viewportsOf(r *layoutRec) []*vport {
	var out []*vport
	var lh map[string]string
	live := 0
	for _, pe := range d.layoutEnts(r) {
		if pe.e.obj.Type() != "VIEWPORT" {
			continue
		}
		if len(out) >= maxLayoutViewports {
			break
		}
		if lh == nil {
			lh = d.layerHandles()
		}
		v := d.parseViewport(pe, lh, r)
		if v.info.On && !v.info.System && !v.info.Frame {
			if live++; live > maxActiveViewports {
				v.info.Frame = true
				v.info.Warnings = append(v.info.Warnings, "too-many-viewports")
			}
		}
		out = append(out, v)
	}
	return out
}

// clipRefs are the handles of the clip boundaries the viewports point to: they are the viewport's
// edge, not entities of the sheet.
func clipRefs(vs []*vport) map[string]bool {
	m := map[string]bool{}
	for _, v := range vs {
		if h := v.pe.e.obj.Str(340, ""); h != "" {
			m[h] = true
		}
	}
	return m
}

// ---- convex clipping ----

// convex is a convex polygon, counter-clockwise, that primitives are clipped to.
type convex struct {
	pts  []geom.Pt
	box  geom.BBox
	rect bool
}

func newConvex(poly []geom.Pt) (convex, bool) {
	n := len(poly)
	if n < 3 {
		return convex{}, false
	}
	area := 0.0
	for i := range poly {
		area += poly[i].Cross(poly[(i+1)%n])
	}
	if !(math.Abs(area) > 1e-12) || area-area != 0 {
		return convex{}, false
	}
	pts := append([]geom.Pt(nil), poly...)
	if area < 0 {
		for i, j := 0, n-1; i < j; i, j = i+1, j-1 {
			pts[i], pts[j] = pts[j], pts[i]
		}
	}
	for i := range pts {
		a, b, c := pts[i], pts[(i+1)%n], pts[(i+2)%n]
		if b.Sub(a).Cross(c.Sub(b)) < -1e-9*math.Max(1, b.Sub(a).Len()*c.Sub(b).Len()) {
			return convex{}, false
		}
	}
	c := convex{pts: pts, box: geom.BoxOf(pts...)}
	c.rect = n == 4 && axisAligned(pts)
	return c, true
}

func axisAligned(p []geom.Pt) bool {
	for i := range p {
		a, b := p[i], p[(i+1)%4]
		if math.Abs(a.X-b.X) > 1e-12 && math.Abs(a.Y-b.Y) > 1e-12 {
			return false
		}
	}
	return true
}

func (c convex) contains(p geom.Pt) bool {
	if p.X < c.box.MinX-1e-9 || p.X > c.box.MaxX+1e-9 || p.Y < c.box.MinY-1e-9 || p.Y > c.box.MaxY+1e-9 {
		return false
	}
	if c.rect {
		return true
	}
	n := len(c.pts)
	for i := range c.pts {
		e := c.pts[(i+1)%n].Sub(c.pts[i])
		if e.Cross(p.Sub(c.pts[i])) < -1e-9*math.Max(1, e.Len()) {
			return false
		}
	}
	return true
}

// segment clips a segment to the polygon (Cyrus-Beck).
func (c convex) segment(a, b geom.Pt) (geom.Pt, geom.Pt, bool) {
	t0, t1 := 0.0, 1.0
	d := b.Sub(a)
	n := len(c.pts)
	for i := range c.pts {
		e := c.pts[(i+1)%n].Sub(c.pts[i])
		f := e.Cross(a.Sub(c.pts[i]))
		g := e.Cross(d)
		if g == 0 {
			if f < 0 {
				return a, b, false
			}
			continue
		}
		t := -f / g
		if g > 0 { // entering
			if t > t0 {
				t0 = t
			}
		} else if t < t1 {
			t1 = t
		}
		if t0 > t1 {
			return a, b, false
		}
	}
	return a.Add(d.Mul(t0)), a.Add(d.Mul(t1)), true
}

// ring clips a polygon to the convex region (Sutherland-Hodgman).
func (c convex) ring(in []geom.Pt) []geom.Pt {
	out := in
	n := len(c.pts)
	for i := range c.pts {
		if len(out) == 0 {
			return nil
		}
		a := c.pts[i]
		e := c.pts[(i+1)%n].Sub(a)
		inside := func(p geom.Pt) bool { return e.Cross(p.Sub(a)) >= 0 }
		var res []geom.Pt
		prev := out[len(out)-1]
		for _, cur := range out {
			ci, pi := inside(cur), inside(prev)
			if ci != pi {
				dd := cur.Sub(prev)
				if g := e.Cross(dd); g != 0 {
					t := -e.Cross(prev.Sub(a)) / g
					res = append(res, prev.Add(dd.Mul(t)))
				}
			}
			if ci {
				res = append(res, cur)
			}
			prev = cur
		}
		out = res
	}
	return out
}

// clipPrims clips primitives (in sheet coordinates) to the polygon. tol is the sagitta of the
// tessellation of the curves that cross the edge.
func clipPrims(ps []RenderPrimitive, c convex, tol float64) []RenderPrimitive {
	out := ps[:0:0]
	push := func(p RenderPrimitive, kind string, pts []geom.Pt, closed bool) {
		q := p
		q.Kind, q.Closed, q.Rings, q.Text = kind, closed, nil, ""
		q.Pts = make([]float64, 0, 2*len(pts))
		for _, v := range pts {
			q.Pts = append(q.Pts, v.X, v.Y)
		}
		if kind == KindLine {
			q.Closed = false
		}
		out = append(out, q)
	}
	chain := func(p RenderPrimitive, pts []geom.Pt, closed bool) {
		n := len(pts)
		if n < 2 {
			return
		}
		inside := true
		for _, v := range pts {
			if !c.contains(v) {
				inside = false
				break
			}
		}
		if inside {
			if n == 2 && !closed {
				push(p, KindLine, pts, false)
			} else {
				push(p, KindPolyline, pts, closed)
			}
			return
		}
		segs := n - 1
		if closed {
			segs = n
		}
		var run []geom.Pt
		flush := func() {
			if len(run) == 2 {
				push(p, KindLine, run, false)
			} else if len(run) > 2 {
				push(p, KindPolyline, run, false)
			}
			run = nil
		}
		for i := 0; i < segs; i++ {
			a, b := pts[i], pts[(i+1)%n]
			ca, cb, ok := c.segment(a, b)
			if !ok {
				flush()
				continue
			}
			if len(run) > 0 && run[len(run)-1].Dist(ca) > 1e-9 {
				flush()
			}
			if len(run) == 0 {
				run = append(run, ca)
			}
			run = append(run, cb)
			if cb.Dist(b) > 1e-9 {
				flush()
			}
		}
		flush()
	}
	for _, p := range ps {
		v := p.Pts
		switch p.Kind {
		case KindLine:
			if a, b, ok := c.segment(geom.Pt{X: v[0], Y: v[1]}, geom.Pt{X: v[2], Y: v[3]}); ok {
				push(p, KindLine, []geom.Pt{a, b}, false)
			}
		case KindPolyline:
			pts := make([]geom.Pt, len(v)/2)
			for i := range pts {
				pts[i] = geom.Pt{X: v[2*i], Y: v[2*i+1]}
			}
			chain(p, pts, p.Closed)
		case KindCircle, KindArc, KindEllipse:
			var pts []geom.Pt
			closed := false
			var bb geom.BBox
			switch p.Kind {
			case KindCircle:
				cc := geom.Pt{X: v[0], Y: v[1]}
				bb = geom.BBox{MinX: cc.X - v[2], MinY: cc.Y - v[2], MaxX: cc.X + v[2], MaxY: cc.Y + v[2]}
				if !c.box.Intersects(bb) {
					continue
				}
				if !c.rect || !c.box.ContainsBox(bb) {
					pts, closed = geom.Circle(cc, v[2]).Tessellate(tol), true
				}
			case KindArc:
				a := geom.Arc{C: geom.Pt{X: v[0], Y: v[1]}, R: v[2], A0: v[3], A1: v[4]}
				bb = a.BBox()
				if !c.box.Intersects(bb) {
					continue
				}
				if !c.rect || !c.box.ContainsBox(bb) {
					pts = a.Tessellate(tol)
				}
			default:
				el := geom.Ellipse{C: geom.Pt{X: v[0], Y: v[1]}, Major: geom.Polar(geom.Pt{}, v[2], v[4]), Ratio: v[3] / v[2], T0: v[5], T1: v[6]}
				bb = el.BBox()
				if !c.box.Intersects(bb) {
					continue
				}
				if !c.rect || !c.box.ContainsBox(bb) {
					pts, closed = el.Tessellate(tol), el.Sweep() >= 2*math.Pi-1e-9
				}
			}
			if pts == nil {
				out = append(out, p)
				continue
			}
			chain(p, pts, closed)
		case KindText, KindPoint, KindLODPoint:
			if c.contains(geom.Pt{X: v[0], Y: v[1]}) {
				out = append(out, p)
			}
		case KindFill:
			var np []float64
			var rings []int
			off := 0
			for _, cnt := range p.Rings {
				if off+cnt > len(v)/2 {
					break
				}
				ring := make([]geom.Pt, cnt)
				for i := range ring {
					ring[i] = geom.Pt{X: v[2*(off+i)], Y: v[2*(off+i)+1]}
				}
				off += cnt
				if cl := c.ring(ring); len(cl) >= 3 {
					rings = append(rings, len(cl))
					for _, q := range cl {
						np = append(np, q.X, q.Y)
					}
				}
			}
			if len(rings) > 0 {
				q := p
				q.Pts, q.Rings = np, rings
				out = append(out, q)
			}
		default:
			out = append(out, p)
		}
	}
	return out
}

// ---- QueryLayout ----

// LayoutQuery asks for the sheet of a layout: its own entities and, for each live viewport, the model
// already placed on the sheet. The box is in millimetres of paper (all zero: the whole sheet); the
// pixels per unit are pixels per millimetre of paper.
type LayoutQuery struct {
	Layout        string            `json:"layout"`
	MinX          float64           `json:"minX"`
	MinY          float64           `json:"minY"`
	MaxX          float64           `json:"maxX"`
	MaxY          float64           `json:"maxY"`
	PixelsPerUnit float64           `json:"pixelsPerUnit"`
	Known         map[string]uint32 `json:"known,omitempty"` // paper entity id -> hash the client holds
}

// LayoutViewport is a viewport with the primitives of the model it shows, in sheet coordinates,
// clipped to its frame and without the layers frozen in it. The ids are those of the model entities.
type LayoutViewport struct {
	ViewportInfo
	Primitives []RenderPrimitive `json:"primitives"`
}

// LayoutResult is the answer of QueryLayout. Primitives are the entities of the sheet (those whose
// hash the client does not hold) and the frames of the viewports (id: the viewport); Visible is every
// id on the sheet. Draw the viewports first and Primitives over them.
type LayoutResult struct {
	Layout     LayoutInfo        `json:"layout"`
	Primitives []RenderPrimitive `json:"primitives"`
	Visible    []string          `json:"visible"`
	Viewports  []LayoutViewport  `json:"viewports"`
	Styles     []Style           `json:"styles"`
	Truncated  bool              `json:"truncated,omitempty"`
}

func (d *Drawing) layoutNamed(name string) (*layoutRec, error) {
	if name == "" {
		if r := d.lay.defaultPaper(); r != nil {
			return r, nil
		}
		return nil, codedf("layout-not-found", "the drawing has no layout")
	}
	r := d.lay.byName(name)
	if r == nil || r.model {
		return nil, codedf("layout-not-found", "no layout named %q", name)
	}
	return r, nil
}

// QueryLayout returns the sheet of a layout (ADR-0084).
func (d *Drawing) QueryLayout(q LayoutQuery) (LayoutResult, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return LayoutResult{}, ErrClosed
	}
	r, err := d.layoutNamed(q.Layout)
	if err != nil {
		return LayoutResult{}, err
	}
	ppu := q.PixelsPerUnit
	if !(ppu > 0) || math.IsInf(ppu, 0) {
		ppu = 1
	}
	li := d.layoutInfo(r)
	box := geom.BBox{MinX: q.MinX, MinY: q.MinY, MaxX: q.MaxX, MaxY: q.MaxY}
	if !box.Finite() || box.Empty() || box.Width() == 0 || box.Height() == 0 {
		box = geom.BBox{MinX: -1, MinY: -1, MaxX: li.Paper.W + 1, MaxY: li.Paper.H + 1}
	}
	rc := &rctx{d: d, ppu: ppu, tol: 0.35 / ppu, view: box, budget: maxPrimitives, visits: maxVisits, hatch: true, paperOK: true}
	res := LayoutResult{Layout: li, Visible: []string{}, Viewports: []LayoutViewport{}}
	vps := d.viewportsOf(r)
	clips := clipRefs(vps)
	for _, pe := range d.layoutEnts(r) {
		e := pe.e
		if clips[e.handle] {
			continue
		}
		if l := d.layerFor(e.layer); l != nil && !l.visible() {
			continue
		}
		if e.obj.Type() == "VIEWPORT" {
			continue
		}
		if bb := d.entBox(e.obj, e.kind, 0); bb.Finite() && !bb.Intersects(box) {
			continue
		}
		res.Visible = append(res.Visible, e.handle)
		h := d.entHash(e, false, ppu)
		if q.Known != nil && q.Known[e.handle] == h {
			continue
		}
		rc.id, rc.hash = e.handle, h
		rc.renderEnt(e, geom.Identity, nil, 0)
	}
	for _, v := range vps {
		if v.info.System {
			continue
		}
		res.Visible = append(res.Visible, v.info.ID)
		if l := d.layerFor(v.pe.e.layer); l != nil && !l.visible() {
			continue
		}
		rc.id, rc.hash = v.info.ID, contentHash(v.pe.e.obj)
		rc.polyAt(v.border(), true, d.styleIndex(d.resolve(v.pe.e, nil)))
	}
	res.Primitives = rc.out
	for _, v := range vps {
		lv := LayoutViewport{ViewportInfo: v.info, Primitives: []RenderPrimitive{}}
		if !v.info.System && v.info.On && !v.info.Frame {
			rc.out = nil
			rc.paperOK = false
			d.renderViewport(rc, v, box)
			lv.Primitives = clipPrims(rc.out, v.clip, rc.tol)
			if lv.Primitives == nil {
				lv.Primitives = []RenderPrimitive{}
			}
		}
		res.Viewports = append(res.Viewports, lv)
	}
	res.Truncated = rc.cut
	if res.Primitives == nil {
		res.Primitives = []RenderPrimitive{}
	}
	res.Styles = append([]Style{}, d.styles...)
	return res, nil
}

// border is the frame of the viewport on the sheet: its clip polygon or its rectangle.
func (v *vport) border() []geom.Pt { return v.clip.pts }

// polyAt adds a closed or open polyline from points (a frame of a viewport).
func (rc *rctx) polyAt(pts []geom.Pt, closed bool, st int) { rc.poly(pts, closed, st) }

// renderViewport draws the model of a viewport into rc.out, in sheet coordinates (not clipped to
// the frame: the caller does that or leaves it to the SVG). box limits the sheet region of interest.
func (d *Drawing) renderViewport(rc *rctx, v *vport, box geom.BBox) {
	vb := v.clip.box
	if !vb.Intersects(box) {
		return
	}
	inv, ok := invert(v.m)
	if !ok {
		return
	}
	vis := geom.BBox{MinX: math.Max(vb.MinX, box.MinX), MinY: math.Max(vb.MinY, box.MinY), MaxX: math.Min(vb.MaxX, box.MaxX), MaxY: math.Min(vb.MaxY, box.MaxY)}
	prevView, prevFrozen := rc.view, rc.frozen
	rc.view, rc.frozen = vis, v.frozen
	defer func() { rc.view, rc.frozen = prevView, prevFrozen }()
	mbox := inv.BoxOfBox(vis).Expand(1e-6)
	sig := mix(uint32(math.Float64bits(in64(v.info.Scale))>>32), uint32(math.Float64bits(v.info.Twist)>>32))
	for _, rid := range d.visibleRids(mbox) {
		e := d.byRid[rid]
		if l := d.layerFor(e.layer); l != nil && !l.visible() {
			continue
		}
		if v.frozen[strings.ToUpper(e.layer)] {
			continue
		}
		lod := false
		if !e.infinite() && e.bbox.Finite() {
			lod = math.Max(e.bbox.Width(), e.bbox.Height())*v.info.Scale*rc.ppu < lodPixels
		}
		rc.id, rc.hash = e.handle, mix(d.entHash(e, lod, rc.ppu), sig)
		rc.renderEnt(e, v.m, nil, 0)
		if rc.budget <= 0 {
			return
		}
	}
}

func in64(v float64) float64 { return v }
