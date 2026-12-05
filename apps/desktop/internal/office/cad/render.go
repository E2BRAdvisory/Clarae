package cad

import (
	"math"
	"math/bits"
	"sort"
	"strings"

	"clarae/apps/desktop/internal/office/cad/dxf"
	"clarae/apps/desktop/internal/office/cad/geom"
	"clarae/apps/desktop/internal/office/cad/rtree"
)

// lodPixels is the size under which an entity is drawn as a point (ADR-0078 §3).
const lodPixels = 1.5

// maxPrimitives caps the primitives of one query: a block that nests blocks can multiply.
const maxPrimitives = 1_000_000

const maxInstances = 10_000

// maxVisits caps the entities one query walks, whether or not they draw anything: the arrays of
// an INSERT (up to maxInstances instances each) nest up to maxBlockDepth deep, so a few kilobytes
// of file can ask for 10^8 visits of entities that are hidden or off screen. A query that runs
// out stops and reports Truncated (ADR-0074 §12: hostile input).
const maxVisits = 2_000_000

type styleKey struct {
	rgb     uint32
	aci     int16
	lt      string
	ltscale float32
	lw      int16
}

// resolved is the style of an entity with ByLayer and ByBlock applied.
type resolved struct {
	rgb   uint32
	aci   int
	lt    string
	lscl  float64
	lw    int
	layer *layer
}

func (d *Drawing) resolve(e *ent, parent *resolved) resolved {
	p := e.props()
	lay := d.layerFor(e.layer)
	if parent != nil && e.layer == "0" {
		lay = parent.layer
	}
	r := resolved{layer: lay, lscl: d.ltscale * p.lscl, lt: "CONTINUOUS", rgb: 0xFFFFFF, aci: 7, lw: -3}
	layRGB, layACI, layLT, layLW := uint32(0xFFFFFF), 7, "CONTINUOUS", -3
	if lay != nil {
		layRGB, layACI, layLT, layLW = lay.rgb(), lay.aci, lay.ltU, lay.lw
		if lay.tc >= 0 {
			layACI = 0
		}
	}
	switch {
	case p.tc >= 0:
		r.rgb, r.aci = uint32(p.tc&0xFFFFFF), 0
	case p.aci == 256 || p.aci < 0 || p.aci > 256:
		r.rgb, r.aci = layRGB, layACI
	case p.aci == 0:
		if parent != nil {
			r.rgb, r.aci = parent.rgb, parent.aci
		} else {
			r.rgb, r.aci = layRGB, layACI
		}
	default:
		r.rgb, r.aci = ACIColor(p.aci), p.aci
	}
	switch p.lt {
	case "BYLAYER":
		r.lt = layLT
	case "BYBLOCK":
		if parent != nil {
			r.lt, r.lscl = parent.lt, parent.lscl*p.lscl
		} else {
			r.lt = layLT
		}
	default:
		r.lt = p.lt
	}
	switch p.lw {
	case -1:
		r.lw = layLW
	case -2:
		if parent != nil {
			r.lw = parent.lw
		} else {
			r.lw = layLW
		}
	default:
		r.lw = p.lw
	}
	return r
}

func (d *Drawing) styleIndex(r resolved) int {
	lt := r.lt // upper case
	if lt == "CONTINUOUS" || lt == "" {
		lt = ""
	}
	w := r.lw
	if w < 0 {
		w = -3
	}
	k := styleKey{rgb: r.rgb, aci: int16(r.aci), lt: lt, ltscale: float32(r.lscl), lw: int16(w)} //nolint:gosec // aci <= 256 and w <= 211 or -3
	if i, ok := d.styleIdx[k]; ok {
		return i
	}
	s := Style{Color: r.rgb, ACI: r.aci}
	if w >= 0 {
		s.Weight = float64(w) / 100
	}
	if lt != "" {
		if def := d.ltypes[lt]; def != nil && len(def.dash) > 0 {
			for _, e := range def.dash {
				l := math.Abs(e) * r.lscl
				if e == 0 {
					l = 0.0001 * r.lscl
				}
				s.Dash = append(s.Dash, l)
			}
			var total float64
			for _, v := range s.Dash {
				total += v
			}
			if !(total > 0) || total-total != 0 {
				s.Dash = nil
			}
		}
	}
	d.styles = append(d.styles, s)
	d.styleLW = append(d.styleLW, int16(w))
	d.styleIdx[k] = len(d.styles) - 1
	return len(d.styles) - 1
}

// ---- bounding boxes ----

func (d *Drawing) computeBBox(e *ent) { e.bbox = d.entBox(e.obj, e.kind, 0) }

func insertXf(o *dxf.Object, base geom.Pt, col, row int) geom.Affine {
	sx, sy := o.Float(41, 1), o.Float(42, 1)
	if sx == 0 {
		sx = 1
	}
	if sy == 0 {
		sy = 1
	}
	rot := geom.Rad(o.Float(50, 0))
	cs, rs := o.Float(44, 0), o.Float(45, 0)
	pos := pt(o, 10, 20)
	off := geom.Rotate(rot, geom.Pt{}).ApplyVec(geom.Pt{X: float64(col) * cs, Y: float64(row) * rs})
	return geom.Translate(-base.X, -base.Y).Then(geom.ScaleAbout(sx, sy, geom.Pt{})).Then(geom.Rotate(rot, geom.Pt{})).Then(geom.Translate(pos.X+off.X, pos.Y+off.Y))
}

func (d *Drawing) blockBox(b *block, depth int) geom.BBox {
	if b == nil || depth > maxBlockDepth {
		return geom.EmptyBox()
	}
	if b.state == 2 {
		return b.bbox
	}
	if b.state == 1 {
		return geom.EmptyBox() // a block that contains itself
	}
	b.state = 1
	box := geom.EmptyBox()
	for _, e := range b.ents {
		e.bbox = d.entBox(e.obj, e.kind, depth)
		if !e.paper && (e.obj.Type() != "ATTDEF" || e.obj.Int(70, 0)&2 != 0) { // an attribute definition is not drawn
			box = box.Union(e.bbox)
		}
	}
	b.bbox = box
	b.state = 2
	return box
}

func (d *Drawing) blockHash(b *block, depth int) uint32 {
	if b == nil || depth > maxBlockDepth {
		return 0
	}
	if b.hs == 2 {
		return b.hash
	}
	if b.hs == 1 {
		return 0
	}
	b.hs = 1
	h := uint32(7)
	for _, e := range b.ents {
		h = mix(h, e.contentHash())
		switch e.kind {
		case kInsert:
			h = mix(h, d.blockHash(d.blocks[strings.ToUpper(e.obj.Str(2, ""))], depth+1))
		case kDimension:
			h = mix(h, d.blockHash(d.blocks[strings.ToUpper(e.obj.Str(2, ""))], depth+1))
		}
	}
	b.hash, b.hs = h, 2
	return h
}

func finiteBox(b geom.BBox) geom.BBox {
	if !b.Finite() || abs(b.MinX) > 1e15 || abs(b.MaxX) > 1e15 || abs(b.MinY) > 1e15 || abs(b.MaxY) > 1e15 {
		return geom.EmptyBox()
	}
	return b
}

func (d *Drawing) entBox(o *dxf.Object, k kind, depth int) geom.BBox {
	b := geom.EmptyBox()
	switch k {
	case kLine:
		b = geom.BoxOf(pt(o, 10, 20), pt(o, 11, 21))
	case kCircle:
		c, r := pt(o, 10, 20), o.Float(40, 0)
		b = geom.BBox{MinX: c.X - r, MinY: c.Y - r, MaxX: c.X + r, MaxY: c.Y + r}
	case kArc:
		b = geom.Arc{C: pt(o, 10, 20), R: o.Float(40, 0), A0: geom.Rad(o.Float(50, 0)), A1: geom.Rad(o.Float(51, 360))}.BBox()
	case kLWPoly:
		b = polylineBox(lwVertices(o), isClosed(o))
	case kPoly2D:
		b = polylineBox(polyVertices(o), isClosed(o))
	case kPoly3D:
		for i := range o.Sub {
			if o.Sub[i].Type() == "VERTEX" {
				b.Add(pt(&o.Sub[i], 10, 20))
			}
		}
	case kEllipse:
		e := ellipseOf(o)
		if e.Ratio > 0 {
			b = e.BBox()
		}
	case kPoint, kXLine, kRay:
		b = geom.BoxOf(pt(o, 10, 20)) // a construction line is infinite: its box is its base point
	case kText, kMText:
		b = textBox(o, textRotation(o))
	case kInsert:
		blk := d.blocks[strings.ToUpper(o.Str(2, ""))]
		bb := d.blockBox(blk, depth+1)
		if !bb.Empty() {
			cols, rows := arrayDims(o)
			for _, c := range []int{0, cols - 1} {
				for _, r := range []int{0, rows - 1} {
					b = b.Union(insertXf(o, blk.base, c, r).BoxOfBox(bb))
				}
			}
		}
		b = mapBox(ocsMatrix(o, k), b) // the instances are in the OCS of the INSERT, the attributes in their own
		for i := range o.Sub {
			if o.Sub[i].Type() == "ATTRIB" {
				b = b.Union(mapBox(ocsMatrix(&o.Sub[i], kText), textBox(&o.Sub[i], textRotation(&o.Sub[i]))))
			}
		}
	case kSpline:
		s, fit := splineOf(o)
		if s != nil {
			b = geom.BoxOf(s.Ctrl...)
		} else {
			b = geom.BoxOf(fit...)
		}
	case kHatch:
		for _, r := range hatchRings(o, 1e-3) {
			for _, p := range r {
				b.Add(p)
			}
		}
	case kDimension:
		b = d.blockBox(d.blocks[strings.ToUpper(o.Str(2, ""))], depth+1)
	case kLeader:
		var pts []geom.Pt
		xs, ys := o.Floats(10), o.Floats(20)
		for i := 0; i < len(xs) && i < len(ys); i++ {
			pts = append(pts, geom.Pt{X: xs[i], Y: ys[i]})
		}
		b = geom.BoxOf(pts...)
	case kSolid, kFace3D:
		b = geom.BoxOf(pt(o, 10, 20), pt(o, 11, 21), pt(o, 12, 22), pt(o, 13, 23))
	}
	if k != kInsert {
		b = mapBox(ocsMatrix(o, k), b)
	}
	return finiteBox(b)
}

func arrayDims(o *dxf.Object) (int, int) {
	c, r := o.Int(70, 1), o.Int(71, 1)
	if c < 1 {
		c = 1
	}
	if r < 1 {
		r = 1
	}
	for c*r > maxInstances {
		if c > r {
			c /= 2
		} else {
			r /= 2
		}
	}
	return c, r
}

// ---- rendering ----

type rctx struct {
	d      *Drawing
	ppu    float64
	tol    float64 // sagitta in drawing units
	view   geom.BBox
	noView bool
	noLOD  bool
	id     string
	hash   uint32
	out    []RenderPrimitive
	budget int
	visits int  // entities and instances the query may still walk
	cut    bool // the query stopped short: a budget ran out
	arena  []float64
	hatch  bool // hatches draw patterns (ExportSVG too)
	// paperOK lets renderEnt draw paper-space entities (the sheet of a layout); frozen is the set of
	// upper-case layer names frozen in the viewport being drawn (ADR-0084).
	paperOK bool
	frozen  map[string]bool
}

func (rc *rctx) alloc(n int) []float64 {
	if len(rc.arena) < n {
		sz := 1 << 16
		if n > sz {
			sz = n
		}
		rc.arena = make([]float64, sz)
	}
	s := rc.arena[:n:n]
	rc.arena = rc.arena[n:]
	return s
}

// visit counts one walked entity or block instance; false when the budget of the query is spent.
func (rc *rctx) visit() bool {
	if rc.visits <= 0 {
		rc.cut = true
		return false
	}
	rc.visits--
	return true
}

func (rc *rctx) primitive(kind string, pts []float64, st int) *RenderPrimitive {
	if rc.budget <= 0 {
		rc.cut = true
		return nil
	}
	for _, v := range pts {
		if v-v != 0 { // NaN or Inf: JSON cannot carry it, and nothing can draw it
			return nil
		}
	}
	rc.budget--
	rc.out = append(rc.out, RenderPrimitive{ID: rc.id, Hash: rc.hash, Kind: kind, Pts: pts, Style: st})
	return &rc.out[len(rc.out)-1]
}

func (rc *rctx) line(a, b geom.Pt, st int) {
	p := rc.alloc(4)
	p[0], p[1], p[2], p[3] = a.X, a.Y, b.X, b.Y
	rc.primitive(KindLine, p, st)
}

func (rc *rctx) poly(pts []geom.Pt, closed bool, st int) {
	if len(pts) < 2 {
		return
	}
	p := rc.alloc(2 * len(pts))
	for i, q := range pts {
		p[2*i], p[2*i+1] = q.X, q.Y
	}
	if pr := rc.primitive(KindPolyline, p, st); pr != nil {
		pr.Closed = closed
	}
}

// chain draws vertices with bulges (in object space) under xf.
func (rc *rctx) chain(vs []geom.Vertex, closed bool, xf geom.Affine, st int) {
	n := len(vs)
	if n == 0 {
		return
	}
	if n == 1 {
		return
	}
	tol := rc.tol
	if sf := xf.ScaleFactor(); sf > 0 {
		tol /= sf
	}
	bulgy := false
	for _, v := range vs {
		if v.Bulge != 0 {
			bulgy = true
			break
		}
	}
	var pts []geom.Pt
	if bulgy {
		pts = tessChain(vs, closed, tol)
	} else {
		pts = make([]geom.Pt, n)
		for i, v := range vs {
			pts[i] = v.P
		}
	}
	if !xf.IsIdentity() {
		for i := range pts {
			pts[i] = xf.Apply(pts[i])
		}
	}
	if n == 2 && !bulgy && !closed {
		rc.line(pts[0], pts[1], st)
		return
	}
	rc.poly(pts, closed, st)
}

func (rc *rctx) visibleLayer(e *ent, parent *resolved) bool {
	if rc.frozen != nil {
		if rc.frozen[strings.ToUpper(e.layer)] {
			return false
		}
		if parent != nil && parent.layer != nil && rc.frozen[strings.ToUpper(parent.layer.name)] {
			return false
		}
	}
	l := rc.d.layerFor(e.layer)
	if l != nil && !l.visible() {
		return false
	}
	if parent != nil && parent.layer != nil && !parent.layer.visible() {
		return false
	}
	return true
}

// renderEnt draws one entity under xf. parent is the resolved style of the INSERT it is in.
func (rc *rctx) renderEnt(e *ent, xf geom.Affine, parent *resolved, depth int) {
	if rc.budget <= 0 || (e.paper && !rc.paperOK) || !rc.visit() {
		return
	}
	d := rc.d
	o := e.obj
	if !rc.visibleLayer(e, parent) {
		return
	}
	r := d.resolve(e, parent)
	// LOD: a box under 1.5 px is a point.
	if !rc.noLOD && e.kind != kUnknown && e.kind != kPoint && !e.infinite() && e.bbox.Finite() {
		bb := e.bbox
		if !xf.IsIdentity() {
			bb = xf.BoxOfBox(bb)
		}
		if math.Max(bb.Width(), bb.Height())*rc.ppu < lodPixels {
			c := bb.Center()
			p := rc.alloc(2)
			p[0], p[1] = c.X, c.Y
			rc.primitive(KindLODPoint, p, d.styleIndex(r))
			return
		}
	}
	// The points of the entity are in its OCS: map them to the world (the box above is in the world).
	outer := xf
	if m := e.ocs(); !m.IsIdentity() {
		xf = m.Then(xf)
	}
	st := 0
	style := func() int {
		st = d.styleIndex(r)
		return st
	}
	sim := xf.IsSimilarity()
	switch e.kind {
	case kLine:
		g := e.geo()
		rc.line(xf.Apply(geom.Pt{X: g[0], Y: g[1]}), xf.Apply(geom.Pt{X: g[2], Y: g[3]}), style())
	case kCircle:
		g := e.geo()
		c, rad := geom.Pt{X: g[0], Y: g[1]}, g[2]
		if !(rad > 0) {
			return
		}
		if sim {
			cc := xf.Apply(c)
			p := rc.alloc(3)
			p[0], p[1], p[2] = cc.X, cc.Y, rad*xf.ScaleFactor()
			rc.primitive(KindCircle, p, style())
		} else {
			rc.chainPts(geom.Circle(c, rad).Tessellate(rc.tol/scaleOr1(xf.ScaleFactor())), true, xf, style())
		}
	case kArc:
		g := e.geo()
		rad := g[2]
		if !(rad > 0) {
			return
		}
		arc := geom.Arc{C: geom.Pt{X: g[0], Y: g[1]}, R: rad, A0: g[3], A1: g[4]}
		if ta, ok := arc.Transform(xf); ok {
			p := rc.alloc(5)
			p[0], p[1], p[2], p[3], p[4] = ta.C.X, ta.C.Y, ta.R, ta.A0, ta.A0+ta.Sweep()
			rc.primitive(KindArc, p, style())
		} else {
			rc.chainPts(arc.Tessellate(rc.tol/scaleOr1(xf.ScaleFactor())), false, xf, style())
		}
	case kLWPoly, kPoly2D:
		rc.chain(e.vertices(), isClosed(o), xf, style())
	case kPoly3D:
		var vs []geom.Vertex
		for i := range o.Sub {
			if o.Sub[i].Type() == "VERTEX" {
				vs = append(vs, geom.Vertex{P: pt(&o.Sub[i], 10, 20)})
			}
		}
		rc.chain(vs, isClosed(o), xf, style())
	case kEllipse:
		el := ellipseOf(o)
		if !(el.Ratio > 0) || el.Major.Len() == 0 {
			return
		}
		if te, ok := el.Transform(xf); ok {
			p := rc.alloc(7)
			rx := te.Major.Len()
			p[0], p[1], p[2], p[3], p[4], p[5], p[6] = te.C.X, te.C.Y, rx, rx*te.Ratio, te.Major.Angle(), te.T0, te.T0+te.Sweep()
			rc.primitive(KindEllipse, p, style())
		} else {
			rc.chainPts(el.Tessellate(rc.tol/scaleOr1(xf.ScaleFactor())), el.Sweep() >= 2*math.Pi-1e-9, xf, style())
		}
	case kXLine, kRay:
		if a, b, ok := clipInfinite(pt(o, 10, 20), pt(o, 11, 21), e.kind == kRay, xf, rc.view); ok {
			rc.line(a, b, style())
		}
	case kPoint:
		p := rc.alloc(2)
		g := e.geo()
		q := xf.Apply(geom.Pt{X: g[0], Y: g[1]})
		p[0], p[1] = q.X, q.Y
		rc.primitive(KindPoint, p, style())
	case kText, kMText:
		rc.text(e, xf, style())
	case kInsert:
		rc.insert(e, outer, xf, &r, depth)
	case kSpline:
		rc.spline(o, xf, style())
	case kHatch:
		rc.hatchPrim(o, xf, style())
	case kDimension:
		if blk := d.blocks[strings.ToUpper(o.Str(2, ""))]; blk != nil && depth < maxBlockDepth {
			d.blockBox(blk, 0)
			rc.blockEnts(blk, xf, &r, depth+1)
		}
	case kLeader:
		xs, ys := o.Floats(10), o.Floats(20)
		var pts []geom.Pt
		for i := 0; i < len(xs) && i < len(ys); i++ {
			pts = append(pts, geom.Pt{X: xs[i], Y: ys[i]})
		}
		rc.chainPts(pts, false, xf, style())
	case kSolid:
		p0, p1, p2 := xf.Apply(pt(o, 10, 20)), xf.Apply(pt(o, 11, 21)), xf.Apply(pt(o, 12, 22))
		p3 := p2
		if _, ok := o.Get(13); ok {
			p3 = xf.Apply(pt(o, 13, 23))
		}
		ring := []geom.Pt{p0, p1, p3, p2}
		if p3 == p2 {
			ring = []geom.Pt{p0, p1, p2}
		}
		pts := rc.alloc(2 * len(ring))
		for i, q := range ring {
			pts[2*i], pts[2*i+1] = q.X, q.Y
		}
		if pr := rc.primitive(KindFill, pts, style()); pr != nil {
			pr.Rings = []int{len(ring)}
		}
	case kFace3D:
		var p [4]geom.Pt
		p[0], p[1], p[2] = xf.Apply(pt(o, 10, 20)), xf.Apply(pt(o, 11, 21)), xf.Apply(pt(o, 12, 22))
		p[3] = p[2]
		if _, ok := o.Get(13); ok {
			p[3] = xf.Apply(pt(o, 13, 23))
		}
		fl := o.Int(70, 0)
		s := style()
		for i := 0; i < 4; i++ {
			if fl&(1<<i) == 0 && p[i] != p[(i+1)%4] {
				rc.line(p[i], p[(i+1)%4], s)
			}
		}
	}
}

// scaleOr1 is the scale factor of a transform, floored so a division by it stays finite.
func scaleOr1(sf float64) float64 {
	if sf > 1e-12 {
		return sf
	}
	return 1e-12
}

// chainPts draws points already in object space under xf.
func (rc *rctx) chainPts(pts []geom.Pt, closed bool, xf geom.Affine, st int) {
	if !xf.IsIdentity() {
		out := make([]geom.Pt, len(pts))
		for i, p := range pts {
			out[i] = xf.Apply(p)
		}
		pts = out
	}
	if closed && len(pts) > 1 && pts[0] == pts[len(pts)-1] {
		pts = pts[:len(pts)-1]
	}
	rc.poly(pts, closed, st)
}

func (rc *rctx) text(e *ent, xf geom.Affine, st int) {
	txt := e.plainText()
	if txt == "" {
		return
	}
	g := e.geo()
	a := xf.Apply(geom.Pt{X: g[0], Y: g[1]})
	al := int(g[5])
	p := rc.alloc(7)
	p[0], p[1] = a.X, a.Y
	p[2] = g[2] * xf.ScaleFactor()
	p[3] = g[3] + xf.Angle()
	if xf.Det() < 0 { // a mirror: the baseline direction is what is mapped
		p[3] = xf.ApplyVec(geom.Pt{X: math.Cos(g[3]), Y: math.Sin(g[3])}).Angle()
	}
	p[4], p[5], p[6] = g[4], float64(al/10), float64(al%10)
	if pr := rc.primitive(KindText, p, st); pr != nil {
		pr.Text = txt
	}
}

func (rc *rctx) spline(o *dxf.Object, xf geom.Affine, st int) {
	s, fit := splineOf(o)
	var pts []geom.Pt
	if s != nil {
		poly := 0.0
		for i := 1; i < len(s.Ctrl); i++ {
			poly += s.Ctrl[i].Dist(s.Ctrl[i-1])
		}
		n := int(poly * xf.ScaleFactor() * rc.ppu / 4)
		if n < len(s.Ctrl)*2 {
			n = len(s.Ctrl) * 2
		}
		if n < 16 {
			n = 16
		}
		pts = s.Tessellate(n)
	} else {
		pts = fit
	}
	rc.chainPts(pts, false, xf, st)
}

func (rc *rctx) hatchPrim(o *dxf.Object, xf geom.Affine, st int) {
	tol := rc.tol / scaleOr1(xf.ScaleFactor())
	rings := hatchRings(o, tol)
	if len(rings) == 0 {
		return
	}
	if !xf.IsIdentity() {
		for _, r := range rings {
			for i := range r {
				r[i] = xf.Apply(r[i])
			}
		}
	}
	lines, solid := hatchPattern(o)
	if !solid && len(lines) > 0 && rc.hatch && xf.IsSimilarity() {
		sf, ang := xf.ScaleFactor(), xf.Angle()
		tl := make([]patLine, len(lines))
		for i, l := range lines {
			tl[i] = patLine{angle: l.angle + ang, base: xf.Apply(l.base), dx: l.dx * sf, dy: l.dy * sf}
			for _, v := range l.dashes {
				tl[i].dashes = append(tl[i].dashes, v*sf)
			}
			if xf.Det() < 0 { // a mirror turns the lines the other way and flips the row offset
				tl[i].angle = xf.ApplyVec(geom.Pt{X: math.Cos(l.angle), Y: math.Sin(l.angle)}).Angle()
				tl[i].dy = -l.dy * sf
			}
		}
		if segs, ok := patternSegments(rings, tl, 3/rc.ppu); ok {
			for i := 0; i+1 < len(segs); i += 2 {
				rc.line(segs[i], segs[i+1], st)
			}
			return
		}
	} else if !solid && len(lines) == 0 {
		// A pattern with no definition: draw the outline.
		for _, r := range rings {
			rc.poly(r, true, st)
		}
		return
	}
	n := 0
	for _, r := range rings {
		n += len(r)
	}
	pts := rc.alloc(2 * n)
	counts := make([]int, len(rings))
	k := 0
	for i, r := range rings {
		counts[i] = len(r)
		for _, p := range r {
			pts[k], pts[k+1] = p.X, p.Y
			k += 2
		}
	}
	if pr := rc.primitive(KindFill, pts, st); pr != nil {
		pr.Rings = counts
	}
}

// insert draws the instances of a block. outer is the transform of the context; xf is outer with
// the OCS of the INSERT, which the instances (not the attributes: they have their own OCS) use.
func (rc *rctx) insert(e *ent, outer, xf geom.Affine, r *resolved, depth int) {
	d := rc.d
	o := e.obj
	blk := d.blocks[strings.ToUpper(o.Str(2, ""))]
	if blk != nil && depth < maxBlockDepth {
		d.blockBox(blk, 0)
		cols, rows := arrayDims(o)
		for c := 0; c < cols; c++ {
			for rw := 0; rw < rows; rw++ {
				if !rc.visit() {
					return
				}
				ixf := insertXf(o, blk.base, c, rw).Then(xf)
				if !rc.noView {
					if bb := ixf.BoxOfBox(blk.bbox); !bb.Intersects(rc.view) {
						continue
					}
				}
				rc.blockEnts(blk, ixf, r, depth+1)
			}
		}
	}
	for i := range o.Sub {
		if o.Sub[i].Type() != "ATTRIB" {
			continue
		}
		ae := &ent{obj: &o.Sub[i], kind: kText, layer: o.Sub[i].Str(8, "0"), handle: e.handle}
		if o.Sub[i].Int(70, 0)&1 != 0 { // invisible attribute
			continue
		}
		ar := d.resolve(ae, nil)
		axf := outer
		if m := ae.ocs(); !m.IsIdentity() {
			axf = m.Then(outer)
		}
		rc.text(ae, axf, d.styleIndex(ar))
	}
}

func (rc *rctx) blockEnts(blk *block, xf geom.Affine, parent *resolved, depth int) {
	for _, be := range blk.ents {
		if be.paper {
			continue
		}
		if !rc.visit() {
			return
		}
		if be.obj.Type() == "ATTDEF" && be.obj.Int(70, 0)&2 == 0 {
			continue // an attribute definition is not drawn: the ATTRIB of the insert is (a constant one is text of the block)
		}
		if !rc.noView && be.bbox.Finite() && !xf.BoxOfBox(be.bbox).Intersects(rc.view) {
			continue
		}
		rc.renderEnt(be, xf, parent, depth)
	}
}

// entHash is the hash the client compares: the content, what the layer adds, and the way the
// entity is drawn at this zoom.
func (d *Drawing) entHash(e *ent, lod bool, ppu float64) uint32 {
	h := e.contentHash()
	if l := d.layerFor(e.layer); l != nil {
		h = mix(h, l.sig)
	}
	switch e.kind {
	case kInsert, kDimension:
		h = mix(h, d.blockHash(d.blocks[strings.ToUpper(e.obj.Str(2, ""))], 0))
		h = mix(h, d.epoch)
	case kXLine, kRay:
		// what is drawn is the part inside the view
		q := d.view.q
		for _, v := range []float64{q.MinX, q.MinY, q.MaxX, q.MaxY} {
			h = mix(h, uint32(math.Float64bits(v)>>32))
			h = mix(h, uint32(math.Float64bits(v))) //nolint:gosec // a hash input: the low bits are what matters
		}
		return h
	}
	if lod {
		return mix(h, 1)
	}
	switch e.kind {
	case kLine, kPoint, kText, kMText, kSolid, kCircle, kArc, kEllipse:
	default:
		h = mix(h, uint32(int(math.Floor(math.Log2(ppu)))+1000)) //nolint:gosec // a hash input; ppu is positive and finite
	}
	return h
}

// QueryViewport returns what is visible in the box at the given scale. bounds should already
// include the guard band the client wants (ADR-0078 uses 25%).
func (d *Drawing) QueryViewport(q ViewportQuery) (ViewportResult, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return ViewportResult{}, ErrClosed
	}
	if !(q.PixelsPerUnit > 0) || math.IsInf(q.PixelsPerUnit, 0) {
		q.PixelsPerUnit = 1
	}
	view := geom.BBox{MinX: q.MinX, MinY: q.MinY, MaxX: q.MaxX, MaxY: q.MaxY}
	if !view.Finite() {
		return ViewportResult{}, &dxf.Error{Msg: "invalid viewport"}
	}
	d.view.q, d.view.valid = q, true
	d.view.q.Known = nil
	rc := &rctx{d: d, ppu: q.PixelsPerUnit, tol: 0.35 / q.PixelsPerUnit, view: view, budget: maxPrimitives, visits: maxVisits, hatch: true}
	rids := d.visibleRids(view)
	res := ViewportResult{Visible: make([]string, 0, len(rids))}
	rc.out = make([]RenderPrimitive, 0, len(rids)+len(rids)/8)
	for _, rid := range rids {
		e := d.byRid[rid]
		l := d.layerFor(e.layer)
		if l != nil && !l.visible() {
			continue
		}
		res.Visible = append(res.Visible, e.handle)
		lod := !e.infinite() && math.Max(e.bbox.Width(), e.bbox.Height())*rc.ppu < lodPixels
		h := d.entHash(e, lod, rc.ppu)
		if q.Known != nil && q.Known[e.handle] == h {
			continue
		}
		rc.id, rc.hash = e.handle, h
		rc.renderEnt(e, geom.Identity, nil, 0)
	}
	res.Truncated = rc.cut
	res.Primitives = rc.out
	if res.Primitives == nil {
		res.Primitives = []RenderPrimitive{}
	}
	res.Styles = append([]Style{}, d.styles...)
	res.Extents = extentsOf(d.extents())
	return res, nil
}

// visibleRids returns the rids of the model-space entities that touch the box, in draw order.
type rtreeRect = rtree.Rect

func bitsTrailingZeros(v uint64) int { return bits.TrailingZeros64(v) }

func (d *Drawing) visibleRids(view geom.BBox) []int {
	rids := d.withInfinite(d.treeRids(view), view)
	d.byDrawOrder(rids)
	return rids
}

func (d *Drawing) treeRids(view geom.BBox) []int {
	var rids []int
	// Few hits: sort them. Many: mark them in a bitmap and read it back in order (rid is the draw
	// order), which is linear.
	var bits []uint64
	n := 0
	d.tree.Search(toRect(view), func(id int, _ rtreeRect) bool {
		if id >= len(d.byRid) || d.byRid[id] == nil {
			return true
		}
		if n < 2048 {
			rids = append(rids, id)
		} else {
			if bits == nil {
				bits = make([]uint64, (len(d.byRid)+63)/64)
				for _, r := range rids {
					bits[r>>6] |= 1 << (r & 63)
				}
			}
			bits[id>>6] |= 1 << (id & 63)
		}
		n++
		return true
	})
	if bits == nil {
		sort.Ints(rids)
		return rids
	}
	rids = rids[:0]
	for w, v := range bits {
		for v != 0 {
			bit := bitsTrailingZeros(v)
			rids = append(rids, w*64+bit)
			v &= v - 1
		}
	}
	return rids
}
