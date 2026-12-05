package pptx

import (
	"strconv"
	"strings"
)

var (
	orderTcPr = []string{"lnL", "lnR", "lnT", "lnB", "lnTlToBr", "lnBlToTr", "cell3D", "noFill", "solidFill", "gradFill", "blipFill", "pattFill", "grpFill", "headers", "extLst"}
	lineFills = []string{"noFill", "solidFill", "gradFill", "pattFill"}
	lineJoins = []string{"round", "bevel", "miter"}

	capValues   = map[string]bool{"flat": true, "rnd": true, "sq": true}
	joinValues  = map[string]bool{"round": true, "bevel": true, "miter": true}
	endTypes    = map[string]bool{"none": true, "triangle": true, "stealth": true, "diamond": true, "oval": true, "arrow": true}
	endSizes    = map[string]bool{"sm": true, "med": true, "lg": true}
	gradKinds   = map[string]string{GradRadial: "circle", GradRect: "rect", GradShape: "shape"}
	maxAlphaVal = 100000
)

// colorNode builds the color element for c: the theme color if the name is set and Hex is what it
// resolves to (or absent), else an sRGB value. An opacity becomes an a:alpha child.
func (pc *patchCtx) colorNode(c *Color) (*node, error) {
	if c == nil {
		return newElem("a", "srgbClr", "val", "000000"), nil
	}
	var el *node
	if c.Scheme != "" {
		if !validSchemeName(c.Scheme) {
			return nil, invalidf("unknown theme color %q", c.Scheme)
		}
		if res := pc.th.scheme(c.Scheme); c.Hex == "" || strings.EqualFold(c.Hex, res) {
			el = newElem("a", "schemeClr", "val", c.Scheme)
		}
	}
	if el == nil {
		v, ok := hexColor(strings.TrimPrefix(c.Hex, "#"))
		if !ok {
			return nil, invalidf("invalid color %q", c.Hex)
		}
		el = newElem("a", "srgbClr", "val", strings.TrimPrefix(v, "#"))
	}
	if c.Alpha != nil {
		a, err := alphaNode(*c.Alpha)
		if err != nil {
			return nil, err
		}
		el.add(a)
	}
	return el, nil
}

func alphaNode(v int) (*node, error) {
	if v < 0 || v > maxAlphaVal {
		return nil, invalidf("opacity %d out of range (0..100000)", v)
	}
	return newElem("a", "alpha", "val", strconv.Itoa(v)), nil
}

func validSchemeName(s string) bool {
	switch s {
	case "bg1", "tx1", "bg2", "tx2", "accent1", "accent2", "accent3", "accent4", "accent5", "accent6", "hlink", "folHlink", "dk1", "lt1", "dk2", "lt2", "phClr":
		return true
	}
	return false
}

// sameColorIdentity tells whether two colors name the same color and differ at most in opacity: the
// element of the file (with the modifiers the model does not carry) can then stay.
func sameColorIdentity(a, b *Color) bool {
	return a != nil && b != nil && a.Scheme == b.Scheme && strings.EqualFold(a.Hex, b.Hex)
}

// updateAlpha sets the opacity of the color element inside holder (a:solidFill or a gradient stop),
// keeping every other modifier. It reports whether holder had a color element to change.
func updateAlpha(holder *node, alpha *int) (bool, error) {
	var el *node
	for _, k := range holder.elems() {
		if k.space == nsA && (k.local == "srgbClr" || k.local == "schemeClr" || k.local == "sysClr" || k.local == "prstClr" || k.local == "scrgbClr" || k.local == "hslClr") {
			el = k
			break
		}
	}
	if el == nil {
		return false, nil
	}
	kept := el.kids[:0:0]
	for _, k := range el.kids {
		if !k.is(nsA, "alpha") {
			kept = append(kept, k)
		}
	}
	el.kids = kept
	if alpha != nil {
		a, err := alphaNode(*alpha)
		if err != nil {
			return false, err
		}
		el.add(a)
	}
	return true, nil
}

func (pc *patchCtx) solidNode(c *Color) (*node, error) {
	cn, err := pc.colorNode(c)
	if err != nil {
		return nil, err
	}
	return newElem("a", "solidFill").add(cn), nil
}

// gradientNode builds a:gradFill. reuse maps a stop index to the element of the file that stands for
// it unchanged, which is kept as it is.
func (pc *patchCtx) gradientNode(g *Gradient, reuse map[int]*node) (*node, error) {
	if g == nil {
		return nil, invalidf("a gradient fill without a gradient")
	}
	if len(g.Stops) < 2 || len(g.Stops) > maxGradStops {
		return nil, invalidf("a gradient needs between 2 and %d stops", maxGradStops)
	}
	gf := newElem("a", "gradFill")
	if g.RotWithShape != nil {
		gf.setAttr("rotWithShape", onOff(*g.RotWithShape))
	}
	lst := newElem("a", "gsLst")
	for i, s := range g.Stops {
		if s.Pos < 0 || s.Pos > 100000 {
			return nil, invalidf("gradient stop at %d out of range (0..100000)", s.Pos)
		}
		if el, ok := reuse[i]; ok {
			lst.add(el)
			continue
		}
		cn, err := pc.colorNode(s.Color)
		if err != nil {
			return nil, err
		}
		if s.Color == nil {
			return nil, invalidf("a gradient stop without a color")
		}
		lst.add(newElem("a", "gs", "pos", strconv.Itoa(s.Pos)).add(cn))
	}
	gf.add(lst)
	switch g.Kind {
	case GradLinear, "":
		lin := newElem("a", "lin", "ang", strconv.FormatInt(((g.Angle%21600000)+21600000)%21600000, 10))
		if g.Scaled != nil {
			lin.setAttr("scaled", onOff(*g.Scaled))
		}
		gf.add(lin)
	case GradRadial, GradRect, GradShape:
		p := newElem("a", "path", "path", gradKinds[g.Kind])
		f := g.Focus
		if f == nil {
			f = &Crop{L: 50000, T: 50000, R: 50000, B: 50000}
		}
		for _, v := range []int{f.L, f.T, f.R, f.B} {
			if v < -1000000 || v > 1000000 {
				return nil, invalidf("gradient focus %d out of range", v)
			}
		}
		p.add(newElem("a", "fillToRect", "l", strconv.Itoa(f.L), "t", strconv.Itoa(f.T), "r", strconv.Itoa(f.R), "b", strconv.Itoa(f.B)))
		gf.add(p)
	default:
		return nil, invalidf("unknown gradient kind %q", g.Kind)
	}
	return gf, nil
}

// fillNode builds the element of a fill that has none yet (a new shape, a background).
func (pc *patchCtx) fillNode(f *Fill) (*node, error) { return pc.fillNodeFrom(nil, nil, f) }

// fillNodeFrom builds the element of the fill n; o is what the model had and cur the element of the
// file for it, if any: what the model did not change in them (the modifiers of a color, the stops of a
// gradient, the attributes the model does not carry) is kept.
func (pc *patchCtx) fillNodeFrom(o *Fill, cur *node, n *Fill) (*node, error) {
	switch n.Type {
	case "none":
		return newElem("a", "noFill"), nil
	case "solid":
		if o != nil && o.Type == "solid" && cur != nil && cur.is(nsA, "solidFill") && sameColorIdentity(o.Color, n.Color) && n.Color != nil {
			kept := cur.clone()
			if ok, err := updateAlpha(kept, n.Color.Alpha); err != nil {
				return nil, err
			} else if ok {
				return kept, nil
			}
		}
		return pc.solidNode(n.Color)
	case "gradient":
		var reuse map[int]*node
		var old *node
		if o != nil && o.Type == "gradient" && o.Gradient != nil && cur != nil && cur.is(nsA, "gradFill") {
			old = cur
			gs := cur.child(nsA, "gsLst").childrenNamed(nsA, "gs")
			reuse = map[int]*node{}
			for i, s := range n.Gradient.stopsOrNil() {
				if i < len(o.Gradient.Stops) && i < len(gs) && same(s, o.Gradient.Stops[i]) {
					reuse[i] = gs[i].clone()
				}
			}
		}
		gf, err := pc.gradientNode(n.Gradient, reuse)
		if err != nil {
			return nil, err
		}
		if old != nil { // attributes and children the model does not carry (flip, tileRect)
			for _, a := range old.attrs {
				if a.prefix == "" && a.local == "flip" {
					gf.attrs = append(gf.attrs, a)
				}
			}
			if tr := old.child(nsA, "tileRect"); tr != nil {
				gf.add(tr.clone())
			}
			if n.Gradient.RotWithShape == nil {
				if v, ok := old.attr("rotWithShape"); ok {
					gf.setAttr("rotWithShape", v)
				}
			}
		}
		return gf, nil
	}
	return nil, nil
}

func (g *Gradient) stopsOrNil() []GradientStop {
	if g == nil {
		return nil
	}
	return g.Stops
}

// setFill writes a fill into a spPr or a bgPr; a nil fill removes it and "other" leaves it alone.
func (pc *patchCtx) setFill(holder *node, f *Fill) error {
	return pc.setFillIn(holder, orderSpPr, nil, f)
}

// setFillIn is setFill for any holder with the child order of its schema, given what the model had.
func (pc *patchCtx) setFillIn(holder *node, order []string, o, f *Fill) error {
	if f != nil && f.Type == "other" {
		return nil
	}
	if f == nil {
		holder.setChild(nil, fillNames, order)
		return nil
	}
	var cur *node
	for _, k := range holder.elems() {
		for _, nm := range fillNames {
			if k.space == nsA && k.local == nm {
				cur = k
			}
		}
	}
	n, err := pc.fillNodeFrom(o, cur, f)
	if err != nil {
		return err
	}
	if n == nil {
		return invalidf("unknown fill type %q", f.Type)
	}
	holder.setChild(n, fillNames, order)
	return nil
}

func (pc *patchCtx) setLine(spPr *node, o, n *Line) error {
	return pc.setLineIn(spPr, "ln", orderSpPr, o, n)
}

func checkEnd(kind, typ, w, ln string) error {
	if typ != "" && !endTypes[typ] {
		return invalidf("unknown %s end type %q", kind, typ)
	}
	if w != "" && !endSizes[w] {
		return invalidf("unknown %s end width %q", kind, w)
	}
	if ln != "" && !endSizes[ln] {
		return invalidf("unknown %s end length %q", kind, ln)
	}
	return nil
}

// setLineIn writes an outline element called name (ln, or lnL... in a cell) into holder, changing what
// differs from o. A nil n removes the element.
func (pc *patchCtx) setLineIn(holder *node, name string, order []string, o, n *Line) error {
	if n == nil {
		holder.setChild(nil, []string{name}, order)
		return nil
	}
	var old Line
	if o != nil {
		old = *o
	}
	ln := holder.child(nsA, name)
	if ln == nil {
		ln = newElem("a", name)
		holder.insertOrdered(ln, order)
	}
	if n.Width != old.Width {
		if n.Width < 0 || n.Width > 20116800 {
			return invalidf("line width %d out of range", n.Width)
		}
		if n.Width > 0 {
			ln.setAttr("w", strconv.FormatInt(n.Width, 10))
		} else {
			ln.delAttr("w")
		}
	}
	if n.Cap != old.Cap {
		switch {
		case n.Cap == "":
			ln.delAttr("cap")
		case capValues[n.Cap]:
			ln.setAttr("cap", n.Cap)
		default:
			return invalidf("unknown line cap %q", n.Cap)
		}
	}
	if n.None != old.None || !same(n.Color, old.Color) {
		var f *node
		switch {
		case n.None:
			f = newElem("a", "noFill")
		case n.Color != nil:
			if cur := ln.child(nsA, "solidFill"); !old.None && cur != nil && sameColorIdentity(old.Color, n.Color) {
				kept := cur.clone()
				if ok, err := updateAlpha(kept, n.Color.Alpha); err != nil {
					return err
				} else if ok {
					f = kept
					break
				}
			}
			s, err := pc.solidNode(n.Color)
			if err != nil {
				return err
			}
			f = s
		}
		ln.setChild(f, lineFills, orderLn)
	}
	setVal := func(local, attrName, v, ov string) {
		if v == ov {
			return
		}
		var e *node
		if v != "" {
			e = newElem("a", local, attrName, v)
		}
		ln.setChild(e, []string{local}, orderLn)
	}
	setVal("prstDash", "val", n.Dash, old.Dash)
	if n.Join != old.Join {
		var e *node
		switch {
		case n.Join == "":
		case joinValues[n.Join]:
			e = newElem("a", n.Join)
		default:
			return invalidf("unknown line join %q", n.Join)
		}
		ln.setChild(e, lineJoins, orderLn)
	}
	for _, end := range []struct {
		local, kind  string
		typ, w, l    string
		otyp, ow, ol string
	}{
		{"headEnd", "head", n.Head, n.HeadW, n.HeadLen, old.Head, old.HeadW, old.HeadLen},
		{"tailEnd", "tail", n.Tail, n.TailW, n.TailLen, old.Tail, old.TailW, old.TailLen},
	} {
		if end.typ == end.otyp && end.w == end.ow && end.l == end.ol {
			continue
		}
		if err := checkEnd(end.kind, end.typ, end.w, end.l); err != nil {
			return err
		}
		var e *node
		if end.typ != "" || end.w != "" || end.l != "" {
			e = newElem("a", end.local)
			if end.typ != "" {
				e.setAttr("type", end.typ)
			}
			if end.w != "" {
				e.setAttr("w", end.w)
			}
			if end.l != "" {
				e.setAttr("len", end.l)
			}
		}
		ln.setChild(e, []string{end.local}, orderLn)
	}
	return nil
}
