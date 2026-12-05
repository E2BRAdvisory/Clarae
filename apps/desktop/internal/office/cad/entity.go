package cad

import (
	"math"
	"strings"

	"clarae/apps/desktop/internal/office/cad/dxf"
	"clarae/apps/desktop/internal/office/cad/geom"
)

type kind uint8

const (
	kUnknown kind = iota
	kLine
	kCircle
	kArc
	kLWPoly
	kPoly2D
	kPoly3D
	kEllipse
	kPoint
	kText
	kMText
	kInsert
	kSpline
	kHatch
	kDimension
	kLeader
	kSolid
	kFace3D
	kXLine
	kRay
)

var kindByType = map[string]kind{
	"LINE": kLine, "CIRCLE": kCircle, "ARC": kArc, "LWPOLYLINE": kLWPoly, "ELLIPSE": kEllipse,
	"POINT": kPoint, "TEXT": kText, "MTEXT": kMText, "INSERT": kInsert, "SPLINE": kSpline,
	"HATCH": kHatch, "DIMENSION": kDimension, "LEADER": kLeader, "SOLID": kSolid, "TRACE": kSolid,
	"3DFACE": kFace3D, "ATTRIB": kText, "ATTDEF": kText, "XLINE": kXLine, "RAY": kRay,
}

// maxBlockDepth is the nesting limit of blocks (ADR-0078 §6).
const maxBlockDepth = 16

// ent is an entity of the drawing. It is immutable once published: an edit builds a new ent for the
// same handle, which is what makes undo a matter of swapping pointers.
type ent struct {
	handle string
	rid    int // R-tree id and draw order: stable for a handle, growing with creation
	obj    *dxf.Object
	kind   kind
	layer  string
	bbox   geom.BBox // model-space box; empty when unknown
	paper  bool      // paper space: kept, never drawn
	hash   uint32    // content hash, 0 until computed
	c      entCache  // what the renderer parses from the pairs, once
}

// entProps are the display properties of an entity as stored (the entity is immutable, so they
// are parsed once).
type entProps struct {
	aci  int
	tc   int
	lt   string // upper case
	lw   int
	lscl float64
}

// entCache holds parsed forms of an entity; the zero value means nothing is parsed yet.
type entCache struct {
	geoOK   bool
	g       [6]float64
	vsOK    bool
	vs      []geom.Vertex
	propsOK bool
	p       entProps
	textOK  bool
	text    string
	ocsOK   bool
	ocsM    geom.Affine
}

func (e *ent) props() *entProps {
	if !e.c.propsOK {
		o := e.obj
		e.c.p = entProps{aci: o.Int(62, 256), tc: -1, lt: strings.ToUpper(o.Str(6, "BYLAYER")), lw: o.Int(370, -1), lscl: o.Float(48, 1)}
		if v, ok := o.Get(420); ok {
			e.c.p.tc = dxf.ParseInt(v, -1)
		}
		e.c.propsOK = true
	}
	return &e.c.p
}

// geo returns the defining numbers of a LINE (x1 y1 x2 y2), CIRCLE (cx cy r), ARC (cx cy r a0 a1,
// radians) or POINT (x y).
func (e *ent) geo() *[6]float64 {
	if !e.c.geoOK {
		o := e.obj
		switch e.kind {
		case kLine:
			e.c.g = [6]float64{o.Float(10, 0), o.Float(20, 0), o.Float(11, 0), o.Float(21, 0)}
		case kCircle:
			e.c.g = [6]float64{o.Float(10, 0), o.Float(20, 0), o.Float(40, 0)}
		case kArc:
			e.c.g = [6]float64{o.Float(10, 0), o.Float(20, 0), o.Float(40, 0), geom.Rad(o.Float(50, 0)), geom.Rad(o.Float(51, 360))}
		case kPoint:
			e.c.g = [6]float64{o.Float(10, 0), o.Float(20, 0)}
		case kText, kMText:
			a := textAnchor(o)
			wf := 1.0
			if o.Type() != "MTEXT" {
				if w := o.Float(41, 1); w > 0 {
					wf = w
				}
			}
			ha, va := textAlign(o)
			e.c.g = [6]float64{a.X, a.Y, textHeight(o), textRotation(o), wf, float64(ha*10 + va)}
		}
		e.c.geoOK = true
	}
	return &e.c.g
}

// vertices returns the vertices of a LWPOLYLINE or POLYLINE.
func (e *ent) vertices() []geom.Vertex {
	if !e.c.vsOK {
		if e.kind == kLWPoly {
			e.c.vs = lwVertices(e.obj)
		} else {
			e.c.vs = polyVertices(e.obj)
		}
		e.c.vsOK = true
	}
	return e.c.vs
}

func (e *ent) plainText() string {
	if !e.c.textOK {
		e.c.text = entityText(e.obj)
		e.c.textOK = true
	}
	return e.c.text
}

// infinite reports whether the entity is a construction line with no end (an XLINE or a RAY): it has
// no box, lives outside the R-tree and is clipped to the view when it is drawn.
func (e *ent) infinite() bool { return e.kind == kXLine || e.kind == kRay }

func (e *ent) editable() bool {
	switch e.kind {
	case kLine, kCircle, kArc, kLWPoly, kPoly2D, kEllipse, kPoint, kText, kMText, kInsert, kSpline, kXLine, kRay, kDimension, kHatch:
		return !e.paper && e.obj.Type() != "ATTRIB" && e.obj.Type() != "ATTDEF" && e.extrusionEditable()
	}
	return false
}

// ReasonExtrusion is EntityInfo.Reason of an entity the editor does not change because its
// extrusion direction (group codes 210, 220, 230) is not the world Z axis or its opposite.
const ReasonExtrusion = "extrusion"

// ---- object coordinate systems (OCS) ----
//
// Many entities store their points in an OCS given by the extrusion direction (210/220/230): the
// "arbitrary axis algorithm". The engine maps the two cases drawings use, (0,0,1) (the world,
// nothing to do) and (0,0,-1) (a mirrored view: x is flipped), exactly in the reading, the drawing,
// the boxes, the snaps and the edits. Any other direction is drawn as well as a plan view allows
// (the axes projected on the XY plane) but the entity is not editable: its coordinates cannot be
// written back without a 3D transform the editor does not have.

// Classes of an extrusion direction.
const (
	ocsWorld uint8 = iota // (0,0,1) or no direction
	ocsFlip               // (0,0,-1)
	ocsOther              // anything else
)

// normalClass classifies the extrusion direction of an object.
func normalClass(o *dxf.Object) uint8 {
	if o.Index(210, 0) < 0 && o.Index(220, 0) < 0 && o.Index(230, 0) < 0 {
		return ocsWorld
	}
	nx, ny, nz := o.Float(210, 0), o.Float(220, 0), o.Float(230, 1)
	l := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if !(l > 1e-12) || l-l != 0 {
		return ocsWorld
	}
	nx, ny, nz = nx/l, ny/l, nz/l
	if math.Abs(nx) < 1e-9 && math.Abs(ny) < 1e-9 {
		if nz > 0 {
			return ocsWorld
		}
		return ocsFlip
	}
	return ocsOther
}

// ocsApplies reports whether the points of an entity of this kind are in its OCS. LINE, POINT,
// ELLIPSE, SPLINE, MTEXT, DIMENSION, LEADER and 3DFACE keep world coordinates (their 210 only
// orients a thickness or a parametrization).
func ocsApplies(k kind) bool {
	switch k {
	case kCircle, kArc, kLWPoly, kPoly2D, kText, kInsert, kSolid, kHatch:
		return true
	}
	return false
}

// ocsMatrix is the map of the XY plane of the OCS onto the world XY plane (the elevation is
// dropped). It is the identity for an entity whose points are not in an OCS.
func ocsMatrix(o *dxf.Object, k kind) geom.Affine {
	if !ocsApplies(k) {
		return geom.Identity
	}
	switch normalClass(o) {
	case ocsWorld:
		return geom.Identity
	case ocsFlip:
		return geom.Affine{A: -1, D: 1}
	}
	// Arbitrary axis algorithm: Ax = Wy x N (or Wz x N for a direction near Z), Ay = N x Ax.
	nx, ny, nz := o.Float(210, 0), o.Float(220, 0), o.Float(230, 1)
	l := math.Sqrt(nx*nx + ny*ny + nz*nz)
	nx, ny, nz = nx/l, ny/l, nz/l
	var ax [3]float64
	if math.Abs(nx) < 1.0/64 && math.Abs(ny) < 1.0/64 {
		ax = [3]float64{nz, 0, -nx} // Wy x N
	} else {
		ax = [3]float64{-ny, nx, 0} // Wz x N
	}
	al := math.Sqrt(ax[0]*ax[0] + ax[1]*ax[1] + ax[2]*ax[2])
	ax = [3]float64{ax[0] / al, ax[1] / al, ax[2] / al}
	ay := [3]float64{ny*ax[2] - nz*ax[1], nz*ax[0] - nx*ax[2], nx*ax[1] - ny*ax[0]}
	return geom.Affine{A: ax[0], B: ax[1], C: ay[0], D: ay[1]}
}

// ocs is the OCS map of the entity (the identity when its points are in world coordinates).
func (e *ent) ocs() geom.Affine {
	if !e.c.ocsOK {
		e.c.ocsM = ocsMatrix(e.obj, e.kind)
		e.c.ocsOK = true
	}
	return e.c.ocsM
}

// extrusionEditable reports whether the editor can write the entity's coordinates back.
func (e *ent) extrusionEditable() bool {
	cls := normalClass(e.obj)
	switch e.kind {
	case kMText:
		return cls == ocsWorld // its direction vector and rotation are not in a plain OCS
	case kEllipse, kCircle, kArc, kLWPoly, kPoly2D, kText:
		return cls != ocsOther
	case kInsert:
		if cls == ocsOther {
			return false
		}
		for i := range e.obj.Sub {
			if e.obj.Sub[i].Type() == "ATTRIB" && normalClass(&e.obj.Sub[i]) != cls {
				return false
			}
		}
	}
	return true
}

// mapBox is the box of b under m (b itself for the identity).
func mapBox(m geom.Affine, b geom.BBox) geom.BBox {
	if m.IsIdentity() {
		return b
	}
	return m.BoxOfBox(b)
}

// wcsVertices are the vertices of a polyline in world coordinates (a mirrored OCS reverses the
// sense of the bulges).
func (e *ent) wcsVertices() []geom.Vertex {
	vs := e.vertices()
	m := e.ocs()
	if m.IsIdentity() {
		return vs
	}
	out := make([]geom.Vertex, len(vs))
	for i, v := range vs {
		out[i] = geom.Vertex{P: m.Apply(v.P), Bulge: v.Bulge}
		if m.Det() < 0 {
			out[i].Bulge = -v.Bulge
		}
	}
	return out
}

func kindOfObject(o *dxf.Object) kind {
	t := o.Type()
	if t == "POLYLINE" {
		fl := o.Int(70, 0)
		switch {
		case fl&(16|64) != 0:
			return kUnknown // polygon mesh, polyface mesh
		case fl&8 != 0:
			return kPoly3D
		}
		return kPoly2D
	}
	return kindByType[t]
}

// contentHash is an FNV-1a hash of the pairs (and of the sub-objects) of the entity.
func contentHash(o *dxf.Object) uint32 {
	h := uint32(2166136261)
	var visit func(o *dxf.Object)
	visit = func(o *dxf.Object) {
		for i := range o.Pairs {
			p := &o.Pairs[i]
			c := uint32(p.Code) //nolint:gosec // a hash input: the bits are what matters
			h = (h ^ c) * 16777619
			h = (h ^ (c >> 8)) * 16777619
			s := p.Value
			for j := 0; j < len(s); j++ {
				h = (h ^ uint32(s[j])) * 16777619
			}
			h = (h ^ 0xff) * 16777619
		}
		for i := range o.Sub {
			visit(&o.Sub[i])
		}
	}
	visit(o)
	if h == 0 {
		h = 1
	}
	return h
}

func (e *ent) contentHash() uint32 {
	if e.hash == 0 {
		e.hash = contentHash(e.obj)
	}
	return e.hash
}

func mix(a, b uint32) uint32 {
	h := (a ^ b) * 16777619
	h ^= h >> 15
	return h
}

// ---- readers of the geometry of the supported entities ----

func pt(o *dxf.Object, cx, cy int) geom.Pt {
	return geom.Pt{X: o.Float(cx, 0), Y: o.Float(cy, 0)}
}

func lwVertices(o *dxf.Object) []geom.Vertex {
	var vs []geom.Vertex
	for i := range o.Pairs {
		p := &o.Pairs[i]
		switch p.Code {
		case 10:
			vs = append(vs, geom.Vertex{P: geom.Pt{X: dxf.ParseFloat(p.Value, 0)}})
		case 20:
			if len(vs) > 0 {
				vs[len(vs)-1].P.Y = dxf.ParseFloat(p.Value, 0)
			}
		case 42:
			if len(vs) > 0 {
				vs[len(vs)-1].Bulge = dxf.ParseFloat(p.Value, 0)
			}
		}
	}
	return vs
}

func polyVertices(o *dxf.Object) []geom.Vertex {
	var vs []geom.Vertex
	for i := range o.Sub {
		v := &o.Sub[i]
		if v.Type() != "VERTEX" {
			continue
		}
		if v.Int(70, 0)&16 != 0 { // spline frame control point
			continue
		}
		vs = append(vs, geom.Vertex{P: pt(v, 10, 20), Bulge: v.Float(42, 0)})
	}
	return vs
}

func isClosed(o *dxf.Object) bool { return o.Int(70, 0)&1 != 0 }

// ellipseOf reads an ELLIPSE (world coordinates). An ellipse whose extrusion is (0,0,-1) runs
// clockwise seen from above: its parameters are mirrored so the result is a counter-clockwise
// ellipse in the XY plane.
func ellipseOf(o *dxf.Object) geom.Ellipse {
	el := geom.Ellipse{C: pt(o, 10, 20), Major: pt(o, 11, 21), Ratio: o.Float(40, 1), T0: o.Float(41, 0), T1: o.Float(42, 2*math.Pi)}
	if normalClass(o) == ocsFlip && el.Sweep() < 2*math.Pi-1e-12 {
		el.T0, el.T1 = geom.NormAngle(-el.T1), geom.NormAngle(-el.T0)
	}
	return el
}

func splineOf(o *dxf.Object) (*geom.Spline, []geom.Pt) {
	var ctrl, fit []geom.Pt
	for i := 0; i < len(o.Pairs); i++ {
		p := &o.Pairs[i]
		switch p.Code {
		case 10:
			ctrl = append(ctrl, geom.Pt{X: dxf.ParseFloat(p.Value, 0)})
		case 20:
			if len(ctrl) > 0 {
				ctrl[len(ctrl)-1].Y = dxf.ParseFloat(p.Value, 0)
			}
		case 11:
			fit = append(fit, geom.Pt{X: dxf.ParseFloat(p.Value, 0)})
		case 21:
			if len(fit) > 0 {
				fit[len(fit)-1].Y = dxf.ParseFloat(p.Value, 0)
			}
		}
	}
	s := &geom.Spline{Degree: o.Int(71, 3), Knots: o.Floats(40), Ctrl: ctrl}
	if w := o.Floats(41); len(w) == len(ctrl) && len(w) > 0 {
		s.Weights = w
	}
	if s.Valid() {
		return s, fit
	}
	return nil, fit
}

// textAnchor is the point a TEXT is placed at: the alignment point when the text is aligned.
func textAnchor(o *dxf.Object) geom.Pt {
	h, v := o.Int(72, 0), o.Int(73, 0)
	if _, ok := o.Get(11); ok && (h != 0 || v != 0) && o.Type() != "MTEXT" {
		return pt(o, 11, 21)
	}
	return pt(o, 10, 20)
}

// textHeight is the character height; for an MTEXT with no usable height, 2.5.
func textHeight(o *dxf.Object) float64 {
	h := o.Float(40, 2.5)
	if !(h > 0) {
		h = 2.5
	}
	return h
}

// mtextPlain returns the text of an MTEXT without its formatting codes.
func mtextFull(o *dxf.Object) string {
	var b strings.Builder
	for i := range o.Pairs {
		switch o.Pairs[i].Code {
		case 3:
			b.WriteString(o.Pairs[i].Value)
		case 1:
			b.WriteString(o.Pairs[i].Value)
		}
	}
	return b.String()
}

func entityText(o *dxf.Object) string {
	if o.Type() == "MTEXT" {
		return mtextPlainText(mtextFull(o))
	}
	return dxf.DecodeText(o.Str(1, ""))
}

// textExtent approximates the box of a text: no font metrics are available in the engine, so the
// width is 0.6 of the height per character.
func textBox(o *dxf.Object, rot float64) geom.BBox {
	txt := entityText(o)
	h := textHeight(o)
	lines := strings.Split(txt, "\n")
	maxc := 0
	for _, l := range lines {
		if n := len([]rune(l)); n > maxc {
			maxc = n
		}
	}
	wf := 1.0
	if o.Type() != "MTEXT" {
		if w := o.Float(41, 1); w > 0 {
			wf = w
		}
	}
	w := float64(maxc) * h * 0.6 * wf
	hh := h * float64(len(lines)) * 1.2
	if o.Type() == "MTEXT" {
		if rw := o.Float(41, 0); rw > 0 && w > rw {
			w = rw
		}
	}
	a := textAnchor(o)
	h1, v1 := textAlign(o)
	x0 := -float64(h1) * w / 2
	y0 := 0.0
	switch v1 {
	case 0, 1:
		y0 = 0
	case 2:
		y0 = -hh / 2
	case 3:
		y0 = -hh
	}
	if o.Type() == "MTEXT" {
		y0 = -hh // MTEXT grows downward from the anchor; the attachment shifts it
		switch (o.Int(71, 1) - 1) / 3 {
		case 1:
			y0 = -hh / 2
		case 2:
			y0 = 0
		}
	}
	m := geom.Rotate(rot, geom.Pt{})
	b := geom.EmptyBox()
	for _, c := range []geom.Pt{{X: x0, Y: y0}, {X: x0 + w, Y: y0}, {X: x0 + w, Y: y0 + hh}, {X: x0, Y: y0 + hh}} {
		b.Add(a.Add(m.Apply(c)))
	}
	return b
}

// textAlign gives the horizontal (0 left, 1 center, 2 right) and vertical (0 baseline, 1 bottom,
// 2 middle, 3 top) alignment of a text.
func textAlign(o *dxf.Object) (int, int) {
	if o.Type() == "MTEXT" {
		ap := o.Int(71, 1)
		if ap < 1 || ap > 9 {
			ap = 1
		}
		h := (ap - 1) % 3
		v := 3 - (ap-1)/3 // top 3, middle 2, bottom 1
		return h, v
	}
	h, v := o.Int(72, 0), o.Int(73, 0)
	switch h {
	case 1, 4:
		h = 1
	case 2:
		h = 2
	default:
		h = 0
	}
	if o.Int(72, 0) == 4 {
		return 1, 2
	}
	if v < 0 || v > 3 {
		v = 0
	}
	return h, v
}

// textRotation is the rotation of a text, radians.
func textRotation(o *dxf.Object) float64 {
	if o.Type() == "MTEXT" {
		if _, ok := o.Get(11); ok {
			d := pt(o, 11, 21)
			if d.Len() > 0 {
				return d.Angle()
			}
		}
	}
	return geom.Rad(o.Float(50, 0))
}

// polylineBox is the exact box of a chain of segments and bulges.
func polylineBox(vs []geom.Vertex, closed bool) geom.BBox {
	b := geom.EmptyBox()
	n := len(vs)
	for i := 0; i < n; i++ {
		b.Add(vs[i].P)
		if i+1 < n || closed {
			if arc, _, ok := geom.BulgeArc(vs[i].P, vs[(i+1)%n].P, vs[i].Bulge); ok {
				b = b.Union(arc.BBox())
			}
		}
	}
	return b
}
