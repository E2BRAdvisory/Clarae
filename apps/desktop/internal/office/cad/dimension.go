package cad

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"clarae/apps/desktop/internal/office/cad/dxf"
	"clarae/apps/desktop/internal/office/cad/geom"
)

// Dimensions. A DIMENSION entity keeps its definition points and refers to an anonymous block (*D1,
// *D2...) that holds what is drawn: extension lines, the dimension line, arrowheads (SOLID), the text
// (MTEXT). The editor generates that block from the points and the DIMSTYLE (see dimGen) when a
// dimension is added and when it is edited; a dimension it did not touch keeps the block it came with.

// dimension kinds of the op and of DimInfo.Kind
const (
	dimLinear    = "linear"
	dimAligned   = "aligned"
	dimAngular   = "angular"
	dimAngular3P = "angular3p"
	dimRadius    = "radius"
	dimDiameter  = "diameter"
	dimOrdinate  = "ordinate"
)

var dimTypeCode = map[string]int{dimLinear: 0, dimAligned: 1, dimAngular: 2, dimDiameter: 3, dimRadius: 4, dimAngular3P: 5, dimOrdinate: 6}

var dimKindOfCode = map[int]string{0: dimLinear, 1: dimAligned, 2: dimAngular, 3: dimDiameter, 4: dimRadius, 5: dimAngular3P, 6: dimOrdinate}

// dimDef is the definition of a dimension: what the entity stores, by kind (group codes in brackets):
//
//	linear, aligned  p13, p14: the origins of the extension lines; loc [10]: a point of the dimension line
//	angular          p13, p14: the first line; p15, loc [10]: the second line; p16: a point of the arc
//	angular3p        p15: the vertex; p13, p14: the ends of the sides; loc [10]: a point of the arc
//	radius           loc [10]: the centre; p15: a point of the circle
//	diameter         p15, loc [10]: the two ends of the diameter
//	ordinate         loc [10]: the origin; p13: the feature; p14: the end of the leader
type dimDef struct {
	kind               string
	loc, text          geom.Pt
	p13, p14, p15, p16 geom.Pt
	angle              float64 // degrees: the direction of the dimension line of a linear dimension
	xType              bool    // ordinate: the dimension measures X
	userText           bool    // the text was moved by the user
	override           string  // the replacement text ("" none, " " no text)
	style              string
}

// parseDim reads the definition of a DIMENSION entity.
func parseDim(o *dxf.Object) (dimDef, bool) {
	t := o.Int(70, 0)
	kind, ok := dimKindOfCode[t&7]
	if !ok {
		return dimDef{}, false
	}
	return dimDef{kind: kind, loc: pt(o, 10, 20), text: pt(o, 11, 21), p13: pt(o, 13, 23), p14: pt(o, 14, 24), p15: pt(o, 15, 25), p16: pt(o, 16, 26),
		angle: o.Float(50, 0), xType: t&64 != 0, userText: t&128 != 0, override: o.Str(1, ""), style: o.Str(3, "")}, true
}

// points are the definition points in the order of the grips; the last one is the text.
func (def *dimDef) points() []*geom.Pt {
	switch def.kind {
	case dimLinear, dimAligned:
		return []*geom.Pt{&def.p13, &def.p14, &def.loc, &def.text}
	case dimAngular:
		return []*geom.Pt{&def.p13, &def.p14, &def.p15, &def.loc, &def.p16, &def.text}
	case dimAngular3P:
		return []*geom.Pt{&def.p13, &def.p14, &def.p15, &def.loc, &def.text}
	case dimRadius:
		return []*geom.Pt{&def.loc, &def.p15, &def.text}
	case dimDiameter:
		return []*geom.Pt{&def.p15, &def.loc, &def.text}
	}
	return []*geom.Pt{&def.loc, &def.p13, &def.p14, &def.text}
}

func (def *dimDef) typeCode() int {
	t := dimTypeCode[def.kind] | 32
	if def.kind == dimOrdinate && def.xType {
		t |= 64
	}
	if def.userText {
		t |= 128
	}
	return t
}

func setPt(o *dxf.Object, code int, p geom.Pt) {
	o.SetFloat(code, p.X)
	o.SetFloat(code+10, p.Y)
	if o.Index(code+20, 0) < 0 {
		o.SetFloat(code+20, 0)
	}
}

// writeTo puts the definition in the pairs of the entity, keeping the other groups.
func (def *dimDef) writeTo(o *dxf.Object, block string, meas float64) {
	o.Set(2, block)
	setPt(o, 10, def.loc)
	setPt(o, 11, def.text)
	o.SetInt(70, def.typeCode())
	o.SetFloat(42, meas)
	if def.override != "" || o.Index(1, 0) >= 0 {
		o.Set(1, def.override)
	}
	if def.style != "" {
		o.Set(3, def.style)
	}
	switch def.kind {
	case dimLinear, dimAligned:
		setPt(o, 13, def.p13)
		setPt(o, 14, def.p14)
		if def.kind == dimLinear {
			o.SetFloat(50, def.angle)
		}
	case dimAngular:
		setPt(o, 13, def.p13)
		setPt(o, 14, def.p14)
		setPt(o, 15, def.p15)
		setPt(o, 16, def.p16)
	case dimAngular3P:
		setPt(o, 13, def.p13)
		setPt(o, 14, def.p14)
		setPt(o, 15, def.p15)
	case dimRadius, dimDiameter:
		setPt(o, 15, def.p15)
	case dimOrdinate:
		setPt(o, 13, def.p13)
		setPt(o, 14, def.p14)
	}
}

// ---- the generator of the block ----

type dimGen struct {
	d                          *Drawing
	st                         dimStyle
	br                         string
	out                        []dxf.Object
	h, asz, exo, exe, gap, tsz float64 // style sizes times DIMSCALE
}

func newDimGen(d *Drawing, st dimStyle, br string) *dimGen {
	s := st.scale
	return &dimGen{d: d, st: st, br: br, h: st.txt * s, asz: st.asz * s, exo: st.exo * s, exe: st.exe * s, gap: st.gap * s, tsz: st.tsz * s}
}

func (g *dimGen) obj(typ, sub string, body ...dxf.Pair) {
	ps := []dxf.Pair{{Code: 0, Value: typ}, {Code: 5, Value: g.d.newHandle()}}
	if g.br != "" {
		ps = append(ps, dxf.Pair{Code: 330, Value: g.br})
	}
	ps = append(ps, dxf.Pair{Code: 100, Value: "AcDbEntity"}, dxf.Pair{Code: 8, Value: "0"}, dxf.Pair{Code: 62, Value: "0"})
	if sub != "" {
		ps = append(ps, dxf.Pair{Code: 100, Value: sub})
	}
	g.out = append(g.out, dxf.Object{Pairs: append(ps, body...)})
}

func (g *dimGen) line(a, b geom.Pt) {
	if a.Dist(b) < 1e-12 {
		return
	}
	g.obj("LINE", "AcDbLine", fp(10, a.X), fp(20, a.Y), fp(30, 0), fp(11, b.X), fp(21, b.Y), fp(31, 0))
}

func (g *dimGen) arc(c geom.Pt, r, a0, a1 float64) {
	g.obj("ARC", "AcDbCircle", fp(10, c.X), fp(20, c.Y), fp(30, 0), fp(40, r), dxf.Pair{Code: 100, Value: "AcDbArc"},
		fp(50, geom.Deg(geom.NormAngle(a0))), fp(51, geom.Deg(geom.NormAngle(a1))))
}

// arrow draws the arrowhead whose tip is at tip and whose body lies along dir (a unit vector): a
// closed filled triangle asz long and a third of that wide, or an oblique tick when DIMTSZ is set.
func (g *dimGen) arrow(tip, dir geom.Pt) {
	if g.tsz > 0 {
		v := geom.Pt{X: dir.X - dir.Y, Y: dir.Y + dir.X}.Unit()
		g.line(tip.Sub(v.Mul(g.tsz)), tip.Add(v.Mul(g.tsz)))
		return
	}
	if !(g.asz > 0) {
		return
	}
	base := tip.Add(dir.Mul(g.asz))
	n := geom.Pt{X: -dir.Y, Y: dir.X}.Mul(g.asz / 6)
	b1, b2 := base.Add(n), base.Sub(n)
	g.obj("SOLID", "AcDbTrace", fp(10, tip.X), fp(20, tip.Y), fp(30, 0), fp(11, b1.X), fp(21, b1.Y), fp(31, 0),
		fp(12, b2.X), fp(22, b2.Y), fp(32, 0), fp(13, b2.X), fp(23, b2.Y), fp(33, 0))
}

func (g *dimGen) text(c geom.Pt, rot float64, s string) {
	if s == "" {
		return
	}
	chunks := splitChunks(mtextEscape(s), 250)
	body := []dxf.Pair{fp(10, c.X), fp(20, c.Y), fp(30, 0), fp(40, g.h), fp(41, 0), {Code: 71, Value: "5"}, {Code: 72, Value: "5"}}
	for _, ch := range chunks[:len(chunks)-1] {
		body = append(body, dxf.Pair{Code: 3, Value: ch})
	}
	body = append(body, dxf.Pair{Code: 1, Value: chunks[len(chunks)-1]})
	if rot != 0 {
		body = append(body, fp(11, math.Cos(rot)), fp(21, math.Sin(rot)), fp(31, 0))
	}
	g.obj("MTEXT", "AcDbMText", body...)
}

// readable turns the direction of a text so that it reads from left to right or from the bottom up.
func readable(a float64) float64 {
	a = math.Mod(a, 2*math.Pi)
	if a > math.Pi {
		a -= 2 * math.Pi
	}
	if a <= -math.Pi {
		a += 2 * math.Pi
	}
	if a > math.Pi/2+1e-9 {
		a -= math.Pi
	}
	if a <= -math.Pi/2+1e-9 {
		a += math.Pi
	}
	return a
}

// shown is the text a dimension displays: the measured text, or the replacement text with "<>" standing for it.
func (def *dimDef) shown(measured string) string {
	switch def.override {
	case "", "<>":
		return measured
	case " ":
		return ""
	}
	return strings.ReplaceAll(dxf.DecodeText(def.override), "<>", measured)
}

// along places the text of a dimension line that runs from f1 to f2: where it goes (above the line, or
// on it with the line broken around it) and how it is turned.
func (g *dimGen) along(def *dimDef, f1, f2 geom.Pt) (center geom.Pt, rot float64) {
	u := f2.Sub(f1).Unit()
	mid := f1.Mid(f2)
	rot = readable(u.Angle())
	if g.st.tih == 1 {
		rot = 0
	}
	tn := geom.Pt{X: -math.Sin(rot), Y: math.Cos(rot)}
	switch {
	case def.userText:
		center = def.text
	case g.st.tad == 0:
		center = mid
	default:
		center = mid.Add(tn.Mul(g.gap + g.h/2))
	}
	return center, rot
}

// dimLine draws the dimension line from f1 to f2 with its arrowheads (outside when they do not fit),
// broken around the text when the text sits on the line and fits.
func (g *dimGen) dimLine(def *dimDef, f1, f2 geom.Pt, s string, center geom.Pt) {
	w := f2.Sub(f1)
	l := w.Len()
	if l < 1e-12 {
		return
	}
	u := w.Unit()
	inside := l >= 2.2*g.asz || g.tsz > 0
	a, b := f1, f2
	switch {
	case g.tsz > 0:
		g.arrow(f1, u)
		g.arrow(f2, u.Mul(-1))
		a, b = f1.Sub(u.Mul(g.st.dle*g.st.scale)), f2.Add(u.Mul(g.st.dle*g.st.scale))
	case inside:
		g.arrow(f1, u)
		g.arrow(f2, u.Mul(-1))
	default:
		g.arrow(f1, u.Mul(-1))
		g.arrow(f2, u)
		a, b = f1.Sub(u.Mul(2*g.asz)), f2.Add(u.Mul(2*g.asz))
	}
	tw := textWidth(s, g.h)
	if g.st.tad == 0 && !def.userText && g.st.tih == 0 && s != "" && l > tw+2*g.gap+2*g.asz {
		half := tw/2 + g.gap
		g.line(a, center.Sub(u.Mul(half)))
		g.line(center.Add(u.Mul(half)), b)
		return
	}
	g.line(a, b)
}

// gen builds the entities of the block of a dimension and returns the measurement and the point the
// text is at.
func (g *dimGen) gen(def *dimDef) (meas float64, textPt geom.Pt, err error) {
	switch def.kind {
	case dimLinear, dimAligned:
		return g.linear(def)
	case dimRadius, dimDiameter:
		return g.radial(def)
	case dimAngular, dimAngular3P:
		return g.angular(def)
	case dimOrdinate:
		return g.ordinate(def)
	}
	return 0, geom.Pt{}, fmt.Errorf("invalid: unknown dimension kind %q", def.kind)
}

func (g *dimGen) linear(def *dimDef) (float64, geom.Pt, error) {
	p1, p2, loc := def.p13, def.p14, def.loc
	var u geom.Pt
	if def.kind == dimAligned {
		u = p2.Sub(p1).Unit()
	} else {
		a := geom.Rad(def.angle)
		u = geom.Pt{X: math.Cos(a), Y: math.Sin(a)}
	}
	if u == (geom.Pt{}) {
		return 0, geom.Pt{}, fmt.Errorf("invalid: the extension lines start at the same point")
	}
	n := geom.Pt{X: -u.Y, Y: u.X}
	f1 := p1.Add(n.Mul(loc.Sub(p1).Dot(n)))
	f2 := p2.Add(n.Mul(loc.Sub(p2).Dot(n)))
	meas := math.Abs(p2.Sub(p1).Dot(u))
	if meas < geom.Eps {
		return 0, geom.Pt{}, fmt.Errorf("invalid: the dimension has no length")
	}
	ext := func(p, f geom.Pt, suppress bool) {
		if suppress {
			return
		}
		s := 1.0
		if f.Sub(p).Dot(n) < 0 {
			s = -1
		}
		start, end := p.Add(n.Mul(s*g.exo)), f.Add(n.Mul(s*g.exe))
		if end.Sub(start).Dot(n.Mul(s)) > 0 {
			g.line(start, end)
		}
	}
	ext(p1, f1, g.st.se1 == 1)
	ext(p2, f2, g.st.se2 == 1)
	s := def.shown(g.st.format(meas))
	center, rot := g.along(def, f1, f2)
	g.dimLine(def, f1, f2, s, center)
	g.text(center, rot, s)
	return meas, center, nil
}

func (g *dimGen) radial(def *dimDef) (float64, geom.Pt, error) {
	var a, b geom.Pt
	prefix := ""
	var meas float64
	if def.kind == dimRadius {
		a, b = def.loc, def.p15 // the centre and a point of the circle
		meas = a.Dist(b)
		prefix = "R"
	} else {
		a, b = def.p15, def.loc
		meas = a.Dist(b)
		prefix = "⌀"
	}
	if meas < geom.Eps {
		return 0, geom.Pt{}, fmt.Errorf("invalid: the dimension has no length")
	}
	u := b.Sub(a).Unit()
	s := def.shown(prefix + g.st.format(meas))
	center, rot := g.along(def, a, b)
	if def.kind == dimRadius {
		g.arrow(b, u.Mul(-1))
		tw := textWidth(s, g.h)
		if g.st.tad == 0 && !def.userText && g.st.tih == 0 && s != "" && meas > tw+2*g.gap+g.asz {
			half := tw/2 + g.gap
			g.line(a, center.Sub(u.Mul(half)))
			g.line(center.Add(u.Mul(half)), b)
		} else {
			g.line(a, b)
		}
	} else {
		g.dimLine(def, a, b, s, center)
	}
	g.text(center, rot, s)
	return meas, center, nil
}

// angularArc chooses the arc of an angular dimension: the angles (radians) it goes from and to,
// counter-clockwise, for the vertex v and the point q the arc passes through.
func angularArc(rays []float64, q, v geom.Pt) (a0, a1 float64, ok bool) {
	tq := geom.NormAngle(q.Sub(v).Angle())
	sorted := append([]float64(nil), rays...)
	for i := range sorted {
		sorted[i] = geom.NormAngle(sorted[i])
	}
	sort.Float64s(sorted)
	for i := range sorted {
		a, b := sorted[i], sorted[(i+1)%len(sorted)]
		sweep := geom.NormAngle(b - a)
		if len(sorted) == 2 && i == 1 && sweep < 1e-12 {
			continue
		}
		if sweep < 1e-9 {
			continue
		}
		if geom.NormAngle(tq-a) <= sweep+1e-12 {
			return a, a + sweep, true
		}
	}
	return 0, 0, false
}

func (g *dimGen) angular(def *dimDef) (float64, geom.Pt, error) {
	var v, q geom.Pt
	var rays []float64
	var rinfo func(a float64) (float64, float64)
	if def.kind == dimAngular3P {
		v, q = def.p15, def.loc
		d1, d2 := def.p13.Sub(v), def.p14.Sub(v)
		if d1.Len() < geom.Eps || d2.Len() < geom.Eps {
			return 0, geom.Pt{}, fmt.Errorf("invalid: an angle needs two sides")
		}
		a1, a2 := d1.Angle(), d2.Angle()
		rays = []float64{a1, a2}
		rinfo = func(a float64) (float64, float64) {
			if math.Abs(geom.NormAngle(a-a1)) < 1e-9 || geom.NormAngle(a-a1) > 2*math.Pi-1e-9 {
				return 0, d1.Len()
			}
			return 0, d2.Len()
		}
	} else {
		q = def.p16
		l1a, l1b, l2a, l2b := def.p13, def.p14, def.p15, def.loc
		r, s := l1b.Sub(l1a), l2b.Sub(l2a)
		den := r.Cross(s)
		if math.Abs(den) < 1e-12*r.Len()*s.Len() || r.Len() < geom.Eps || s.Len() < geom.Eps {
			return 0, geom.Pt{}, fmt.Errorf("invalid: the two lines are parallel")
		}
		t := l2a.Sub(l1a).Cross(s) / den
		v = l1a.Add(r.Mul(t))
		d1, d2 := r.Angle(), s.Angle()
		rays = []float64{d1, d1 + math.Pi, d2, d2 + math.Pi}
		rinfo = func(a float64) (float64, float64) {
			lo, hi := math.Inf(1), math.Inf(-1)
			var seg [2]geom.Pt
			dd := geom.Pt{X: math.Cos(a), Y: math.Sin(a)}
			if math.Abs(dd.Cross(r.Unit())) < 1e-9 {
				seg = [2]geom.Pt{l1a, l1b}
			} else {
				seg = [2]geom.Pt{l2a, l2b}
			}
			for _, p := range seg {
				x := p.Sub(v).Dot(dd)
				lo, hi = math.Min(lo, x), math.Max(hi, x)
			}
			return lo, hi
		}
	}
	rad := q.Dist(v)
	if rad < geom.Eps {
		return 0, geom.Pt{}, fmt.Errorf("invalid: the arc passes through the vertex")
	}
	var a0, a1 float64
	if def.kind == dimAngular3P {
		s12 := geom.NormAngle(rays[1] - rays[0])
		tq := geom.NormAngle(q.Sub(v).Angle())
		if geom.NormAngle(tq-rays[0]) <= s12 {
			a0, a1 = rays[0], rays[0]+s12
		} else {
			a0, a1 = rays[1], rays[1]+geom.NormAngle(rays[0]-rays[1])
		}
	} else {
		var ok bool
		if a0, a1, ok = angularArc(rays, q, v); !ok {
			return 0, geom.Pt{}, fmt.Errorf("invalid: no angle found at that point")
		}
	}
	sweep := a1 - a0
	if sweep < 1e-9 || sweep > 2*math.Pi-1e-9 {
		return 0, geom.Pt{}, fmt.Errorf("invalid: the angle is zero")
	}
	// extension lines: from the end of the line to the arc when the arc is not on the line
	for _, a := range []float64{a0, a1} {
		dd := geom.Pt{X: math.Cos(a), Y: math.Sin(a)}
		lo, hi := rinfo(a)
		switch {
		case hi < rad:
			g.line(v.Add(dd.Mul(hi+g.exo)), v.Add(dd.Mul(rad+g.exe)))
		case lo > rad:
			g.line(v.Add(dd.Mul(lo-g.exo)), v.Add(dd.Mul(rad-g.exe)))
		}
	}
	g.arc(v, rad, a0, a1)
	t0 := geom.Pt{X: -math.Sin(a0), Y: math.Cos(a0)}
	t1 := geom.Pt{X: math.Sin(a1), Y: -math.Cos(a1)}
	p0, p1 := geom.Polar(v, rad, a0), geom.Polar(v, rad, a1)
	if rad*sweep < 2.2*g.asz && g.tsz == 0 {
		t0, t1 = t0.Mul(-1), t1.Mul(-1)
	}
	g.arrow(p0, t0)
	g.arrow(p1, t1)
	s := def.shown(g.st.angle(sweep))
	am := a0 + sweep/2
	center := geom.Polar(v, rad+g.gap+g.h/2, am)
	if def.userText {
		center = def.text
	}
	rot := readable(am + math.Pi/2)
	if g.st.tih == 1 {
		rot = 0
	}
	g.text(center, rot, s)
	return sweep, center, nil
}

func (g *dimGen) ordinate(def *dimDef) (float64, geom.Pt, error) {
	o, f, e := def.loc, def.p13, def.p14
	var meas float64
	var dir, end geom.Pt
	rot := 0.0
	if def.xType {
		meas = f.X - o.X
		s := 1.0
		if e.Y < f.Y {
			s = -1
		}
		dir, end = geom.Pt{Y: s}, geom.Pt{X: f.X, Y: e.Y}
		rot = math.Pi / 2
	} else {
		meas = f.Y - o.Y
		s := 1.0
		if e.X < f.X {
			s = -1
		}
		dir, end = geom.Pt{X: s}, geom.Pt{X: e.X, Y: f.Y}
	}
	start := f.Add(dir.Mul(g.exo))
	if end.Sub(start).Dot(dir) > 0 {
		g.line(start, end)
	}
	s := def.shown(g.st.format(meas))
	center := end.Add(dir.Mul(g.gap + textWidth(s, g.h)/2))
	if def.userText {
		center = def.text
	}
	g.text(center, rot, s)
	return meas, center, nil
}

// ---- adding and rebuilding ----

// nextAnonName is the next free name *D<n>: past every one the drawing has had.
func (d *Drawing) nextAnonName() string {
	if d.anonNext == 0 {
		d.anonNext = 1
		for k := range d.blocks {
			if strings.HasPrefix(k, "*D") {
				if v, err := strconv.Atoi(k[2:]); err == nil && v >= d.anonNext {
					d.anonNext = v + 1
				}
			}
		}
	}
	n := d.anonNext
	d.anonNext++
	return "*D" + strconv.Itoa(n)
}

// dimRefs counts the dimensions, other than the entity with the handle, that draw the block.
func (d *Drawing) dimRefs(block, except string) int {
	key := strings.ToUpper(block)
	n := d.dimUseIdx()[key]
	if self := d.ents[except]; self != nil && self.kind == kDimension && strings.ToUpper(self.obj.Str(2, "")) == key {
		n--
	}
	return n
}

// rebuildDim regenerates the block of the dimension whose entity is o (already holding the definition
// of def), makes the entity point at it and updates the text point and the measurement. A dimension
// whose block another dimension shares, and a copy (forceNew), get a block of their own. A rigid
// transform xf of a dimension generated elsewhere moves the entities of its block instead of
// generating them anew, which keeps what AutoCAD drew.
func (d *Drawing) rebuildDim(e *ent, o *dxf.Object, def *dimDef, forceNew bool, xf *geom.Affine) error {
	style := def.style
	if style == "" {
		style = d.dimCur
		def.style = style
	}
	st := d.dimStyleNamed(style)
	cur := d.blocks[strings.ToUpper(o.Str(2, ""))]
	own := !forceNew && cur != nil && strings.HasPrefix(cur.name, "*") && d.dimRefs(cur.name, e.handle) == 0
	var blk *block
	var br string
	if own {
		blk, br = cur, cur.br
	} else {
		var err error
		if blk, err = d.newBlockDef(d.nextAnonName(), geom.Pt{}, 1); err != nil {
			return err
		}
		br = blk.br
	}
	var ents []*ent
	meas := o.Float(42, 0)
	text := def.text
	if xf != nil && cur != nil {
		if moved, ok := d.moveDimBlock(cur, *xf, br); ok {
			ents = moved
		}
	}
	if ents == nil {
		g := newDimGen(d, st, br)
		var err error
		if meas, text, err = g.gen(def); err != nil {
			return err
		}
		for i := range g.out {
			ents = append(ents, d.newEnt(&g.out[i]))
		}
	}
	if len(ents) > 0 && own {
		d.setBlockEnts(blk, ents)
	} else if !own {
		blk.ents = ents
		d.addBlockDef(blk)
	}
	if !def.userText {
		def.text = text
	}
	def.writeTo(o, blk.name, meas)
	return nil
}

// moveDimBlock maps the entities of a dimension block through a rigid transform into new ents owned
// by br; ok is false when one of them cannot be mapped.
func (d *Drawing) moveDimBlock(b *block, xf geom.Affine, br string) ([]*ent, bool) {
	out := make([]*ent, 0, len(b.ents))
	for _, be := range b.ents {
		o := be.obj.Clone()
		x := xf
		if m := be.ocs(); !m.IsIdentity() {
			x = m.Then(xf).Then(m)
		}
		if !transformObj(&o, be.kind, x) {
			return nil, false
		}
		out = append(out, d.blockEntity(o, br))
	}
	return out, len(out) > 0
}

func (d *Drawing) addDimension(op *Op, common []dxf.Pair, acc *applyAcc) error {
	def, err := d.dimDefOf(op)
	if err != nil {
		return err
	}
	def.override = strings.NewReplacer("\r", "", "\n", " ").Replace(op.Text)
	if len(def.override) > 1024 {
		return fmt.Errorf("invalid: dimension text too long")
	}
	def.style = d.dimCur
	// the entity first, with an empty block name, then the block (which needs the entity's handle only to be unique)
	body := []dxf.Pair{{Code: 2, Value: ""}, fp(10, 0), fp(20, 0), fp(30, 0), fp(11, 0), fp(21, 0), fp(31, 0), {Code: 70, Value: "32"}, {Code: 71, Value: "5"}, fp(42, 0)}
	if def.override != "" {
		body = append(body, dxf.Pair{Code: 1, Value: def.override})
	}
	o, h := d.newObject("DIMENSION", "AcDbDimension", common, append(body, dxf.Pair{Code: 3, Value: def.style})...)
	switch def.kind {
	case dimLinear, dimAligned:
		o.Pairs = append(o.Pairs, dxf.Pair{Code: 100, Value: "AcDbAlignedDimension"}, fp(13, 0), fp(23, 0), fp(33, 0), fp(14, 0), fp(24, 0), fp(34, 0))
		if def.kind == dimLinear {
			o.Pairs = append(o.Pairs, fp(50, 0), dxf.Pair{Code: 100, Value: "AcDbRotatedDimension"})
		}
	case dimAngular:
		o.Pairs = append(o.Pairs, dxf.Pair{Code: 100, Value: "AcDb2LineAngularDimension"}, fp(13, 0), fp(23, 0), fp(33, 0), fp(14, 0), fp(24, 0), fp(34, 0),
			fp(15, 0), fp(25, 0), fp(35, 0), fp(16, 0), fp(26, 0), fp(36, 0))
	case dimAngular3P:
		o.Pairs = append(o.Pairs, dxf.Pair{Code: 100, Value: "AcDb3PointAngularDimension"}, fp(13, 0), fp(23, 0), fp(33, 0), fp(14, 0), fp(24, 0), fp(34, 0),
			fp(15, 0), fp(25, 0), fp(35, 0))
	case dimRadius:
		o.Pairs = append(o.Pairs, dxf.Pair{Code: 100, Value: "AcDbRadialDimension"}, fp(15, 0), fp(25, 0), fp(35, 0), fp(40, 0))
	case dimDiameter:
		o.Pairs = append(o.Pairs, dxf.Pair{Code: 100, Value: "AcDbDiametricDimension"}, fp(15, 0), fp(25, 0), fp(35, 0), fp(40, 0))
	case dimOrdinate:
		o.Pairs = append(o.Pairs, dxf.Pair{Code: 100, Value: "AcDbOrdinateDimension"}, fp(13, 0), fp(23, 0), fp(33, 0), fp(14, 0), fp(24, 0), fp(34, 0))
	}
	e := &ent{handle: h, kind: kDimension, obj: &o}
	if err := d.rebuildDim(e, &o, &def, true, nil); err != nil {
		return err
	}
	d.addObject(o, h, acc)
	return nil
}

// dimDefOf reads the definition of a new dimension from the op.
func (d *Drawing) dimDefOf(op *Op) (dimDef, error) {
	def := dimDef{kind: strings.ToLower(op.Kind), angle: op.Angle}
	p := op.Pts
	need := func(n int) error {
		if len(p) < n {
			return fmt.Errorf("invalid: a %s dimension needs %d numbers", def.kind, n)
		}
		return nil
	}
	pt2 := func(i int) geom.Pt { return geom.Pt{X: p[i], Y: p[i+1]} }
	if !finiteAll(op.Angle) {
		return def, fmt.Errorf("invalid: dimension angle")
	}
	switch def.kind {
	case dimLinear, dimAligned:
		if err := need(6); err != nil {
			return def, err
		}
		def.p13, def.p14, def.loc = pt2(0), pt2(2), pt2(4)
		if def.kind == dimAligned {
			def.angle = 0
		}
	case dimAngular:
		if len(op.IDs) == 2 && len(p) >= 2 {
			var seg [2][2]geom.Pt
			for i, id := range op.IDs {
				e := d.ents[id]
				if e == nil || e.kind != kLine || e.paper {
					return def, fmt.Errorf("invalid: an angular dimension of two entities needs two lines")
				}
				seg[i] = [2]geom.Pt{pt(e.obj, 10, 20), pt(e.obj, 11, 21)}
			}
			def.p13, def.p14, def.p15, def.loc, def.p16 = seg[0][0], seg[0][1], seg[1][0], seg[1][1], pt2(0)
			break
		}
		if err := need(10); err != nil {
			return def, err
		}
		def.p13, def.p14, def.p15, def.loc, def.p16 = pt2(0), pt2(2), pt2(4), pt2(6), pt2(8)
	case dimAngular3P:
		if err := need(8); err != nil {
			return def, err
		}
		def.p15, def.p13, def.p14, def.loc = pt2(0), pt2(2), pt2(4), pt2(6)
	case dimRadius, dimDiameter:
		if len(op.IDs) == 1 && len(p) >= 2 {
			e := d.ents[op.IDs[0]]
			if e == nil || e.paper || (e.kind != kCircle && e.kind != kArc) {
				return def, fmt.Errorf("invalid: a radius or diameter dimension needs a circle or an arc")
			}
			var c geom.Pt
			var r float64
			if e.kind == kCircle {
				a := wcsArc(geom.Circle(pt(e.obj, 10, 20), e.obj.Float(40, 0)), e.ocs())
				c, r = a.C, a.R
			} else {
				a := worldArc(e)
				c, r = a.C, a.R
			}
			dir := pt2(0).Sub(c).Unit()
			if dir == (geom.Pt{}) {
				dir = geom.Pt{X: 1}
			}
			q := c.Add(dir.Mul(r))
			if def.kind == dimRadius {
				def.loc, def.p15 = c, q
			} else {
				def.p15, def.loc = q, c.Sub(dir.Mul(r))
			}
			break
		}
		if err := need(4); err != nil {
			return def, err
		}
		if def.kind == dimRadius {
			def.loc, def.p15 = pt2(0), pt2(2)
		} else {
			def.p15, def.loc = pt2(0), pt2(2)
		}
	case dimOrdinate:
		if err := need(6); err != nil {
			return def, err
		}
		def.loc, def.p13, def.p14 = pt2(0), pt2(2), pt2(4)
		switch strings.ToLower(op.Axis) {
		case "x":
			def.xType = true
		case "y":
		case "":
			def.xType = math.Abs(def.p14.X-def.p13.X) < math.Abs(def.p14.Y-def.p13.Y)
		default:
			return def, fmt.Errorf("invalid: ordinate axis %q (x or y)", op.Axis)
		}
	default:
		return def, fmt.Errorf("invalid: unknown dimension kind %q", op.Kind)
	}
	return def, nil
}

// ---- edits ----

func (d *Drawing) opSetDimText(op *Op, acc *applyAcc) error {
	if len(op.IDs) == 0 || len(op.Text) > 1024 {
		return fmt.Errorf("invalid: no entity or text too long")
	}
	text := strings.NewReplacer("\r", "", "\n", " ").Replace(op.Text)
	for _, id := range op.IDs {
		e := d.target(id, acc, true)
		if e == nil {
			continue
		}
		o := e.obj.Clone()
		def, ok := parseDim(&o)
		if e.kind != kDimension || !ok {
			acc.skipped = append(acc.skipped, id)
			continue
		}
		def.override = text
		if err := d.rebuildDim(e, &o, &def, false, nil); err != nil {
			return err
		}
		d.setEnt(id, d.modified(e, &o))
	}
	return nil
}

// opSetDimStyle makes the style the current one, and sets it on the dimensions of IDs.
func (d *Drawing) opSetDimStyle(op *Op, acc *applyAcc) error {
	var name string
	for _, n := range d.dimNames {
		if strings.EqualFold(n, op.Name) {
			name = n
		}
	}
	if name == "" {
		return fmt.Errorf("invalid: unknown dimension style %q", op.Name)
	}
	if d.rec != nil && !d.rec.dimSet {
		d.rec.dim[0], d.rec.dimSet = d.dimCur, true
	}
	d.dimCur = name
	if d.rec != nil {
		d.rec.dim[1] = name
	}
	for _, id := range op.IDs {
		e := d.target(id, acc, true)
		if e == nil {
			continue
		}
		o := e.obj.Clone()
		def, ok := parseDim(&o)
		if e.kind != kDimension || !ok {
			acc.skipped = append(acc.skipped, id)
			continue
		}
		def.style = name
		def.userText = false
		if err := d.rebuildDim(e, &o, &def, false, nil); err != nil {
			return err
		}
		d.setEnt(id, d.modified(e, &o))
	}
	return nil
}

// transformDim moves, rotates, scales or copies a dimension. It reports false when it cannot.
func (d *Drawing) transformDim(e *ent, xf geom.Affine, cp bool, acc *applyAcc) error {
	if !xf.IsSimilarity() || xf.Det() <= 0 {
		acc.skipped = append(acc.skipped, e.handle)
		return nil
	}
	o := e.obj.Clone()
	def, ok := parseDim(&o)
	if !ok {
		acc.skipped = append(acc.skipped, e.handle)
		return nil
	}
	for _, p := range def.points() {
		*p = xf.Apply(*p)
	}
	if def.kind == dimLinear {
		def.angle = math.Mod(def.angle+geom.Deg(xf.Angle()), 360)
	}
	rigid := math.Abs(xf.ScaleFactor()-1) < 1e-9
	var mx *geom.Affine
	if rigid {
		mx = &xf
	}
	handle := e.handle
	if cp {
		handle = d.newHandle()
		d.rehandle(&o, handle)
	}
	ne := &ent{handle: e.handle, kind: kDimension, obj: &o}
	if err := d.rebuildDim(ne, &o, &def, cp, mx); err != nil {
		return err
	}
	if cp {
		d.setEnt(handle, &ent{handle: handle, rid: -1, obj: &o, kind: kDimension, layer: o.Str(8, "0"), bbox: geom.EmptyBox()})
		acc.added = append(acc.added, handle)
	} else {
		d.setEnt(handle, d.modified(e, &o))
	}
	return nil
}

// moveDimGrip moves a grip of a dimension (see dimDef.points).
func (d *Drawing) moveDimGrip(e *ent, o *dxf.Object, idx int, p geom.Pt) error {
	def, ok := parseDim(o)
	if !ok {
		return fmt.Errorf("invalid: this dimension has no grips")
	}
	pts := def.points()
	if idx < 0 || idx >= len(pts) {
		return gripErr(e, idx)
	}
	*pts[idx] = p
	if idx == len(pts)-1 {
		def.userText = true
	}
	return d.rebuildDim(e, o, &def, false, nil)
}

// dimGrips lists the grips of a dimension.
func dimGrips(o *dxf.Object) []Grip {
	def, ok := parseDim(o)
	if !ok {
		return nil
	}
	pts := def.points()
	out := make([]Grip, 0, len(pts))
	for i, p := range pts {
		kind := GripEndpoint
		if i == len(pts)-1 {
			kind = GripInsertion
		}
		out = append(out, grip(i, kind, *p))
	}
	return out
}

// dimInfo describes a dimension.
func dimInfo(o *dxf.Object) *DimInfo {
	def, ok := parseDim(o)
	if !ok {
		return nil
	}
	di := &DimInfo{Kind: def.kind, Measurement: o.Float(42, 0), Text: dxf.DecodeText(def.override), Style: o.Str(3, ""), Block: o.Str(2, ""), Pts: []float64{}}
	for _, p := range def.points() {
		di.Pts = append(di.Pts, p.X, p.Y)
	}
	return di
}
