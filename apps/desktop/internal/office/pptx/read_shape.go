package pptx

import (
	"strconv"
	"strings"
)

// supportedPresets are the preset geometries the model edits; any other is an opaque shape.
var supportedPresets = map[string]bool{
	"rect": true, "roundRect": true, "ellipse": true, "triangle": true, "rtTriangle": true, "diamond": true,
	"parallelogram": true, "trapezoid": true, "pentagon": true, "hexagon": true, "octagon": true,
	"line": true, "straightConnector1": true, "rightArrow": true, "leftArrow": true, "upArrow": true,
	"downArrow": true, "leftRightArrow": true, "chevron": true, "homePlate": true, "plus": true, "star5": true,
}

const maxGroupDepth = 24

// resCtx carries what placeholders inherit from: the layout and master placeholder shapes, the
// master text styles and the presentation defaults.
type resCtx struct {
	th       *theme
	layoutPh []*node
	masterPh []*node
	title    [9]TextLevel
	body     [9]TextLevel
	other    [9]TextLevel
	defaults [9]TextLevel
}

type shapeReader struct {
	rc   *resCtx // nil: no inheritance (master and layout shapes)
	th   *theme
	ids  map[*node]int
	root *node // the part's root, whose namespace declarations an opaque shape takes along
}

func isShapeElem(n *node) bool {
	if n.kind != kElem {
		return false
	}
	if n.space == nsP {
		switch n.local {
		case "sp", "pic", "cxnSp", "graphicFrame", "grpSp", "contentPart":
			return true
		}
	}
	return n.is(nsMC, "AlternateContent")
}

// nvOf returns the non-visual properties wrapper (p:nvSpPr...) of a shape element.
func nvOf(n *node) *node {
	for _, k := range n.elems() {
		if k.space == nsP && strings.HasPrefix(k.local, "nv") && strings.HasSuffix(k.local, "Pr") {
			return k
		}
	}
	return nil
}

func cNvPrOf(n *node) *node {
	if n.is(nsMC, "AlternateContent") {
		for _, c := range n.childrenNamed(nsMC, "Choice") {
			for _, k := range c.elems() {
				if isShapeElem(k) {
					return cNvPrOf(k)
				}
			}
		}
		return nil
	}
	return nvOf(n).child(nsP, "cNvPr")
}

// assignIDs gives every shape element of a shape tree its model id: the cNvPr id, or a fresh one
// when it is missing, not positive or repeated. The assignment is deterministic, so the reader and
// the writer agree on it.
func assignIDs(tree *node) map[*node]int {
	ids := map[*node]int{}
	max := 0
	var walk func(parent *node, f func(*node))
	walk = func(parent *node, f func(*node)) {
		for _, k := range parent.kids {
			if !isShapeElem(k) {
				continue
			}
			f(k)
			if k.is(nsP, "grpSp") {
				walk(k, f)
			}
		}
	}
	rawID := func(n *node) int {
		v, ok := intAttr(cNvPrOf(n), "id")
		if !ok || v <= 0 || v > 1<<30 {
			return 0
		}
		return int(v)
	}
	walk(tree, func(n *node) {
		if id := rawID(n); id > max {
			max = id
		}
	})
	used := map[int]bool{}
	walk(tree, func(n *node) {
		id := rawID(n)
		if id == 0 || used[id] {
			max++
			id = max
		}
		used[id] = true
		ids[n] = id
	})
	return ids
}

// writeIDs stores the assigned id of every shape element in its cNvPr, so that a file whose ids were
// missing, not positive or repeated agrees with the model after a patch (the ids the frontend holds
// are the ones the next read gives). Elements that already carry their id are left alone.
func writeIDs(ids map[*node]int) {
	for n, id := range ids {
		for _, tg := range xfrmTargets(n) {
			c := cNvPrOf(tg)
			if c == nil {
				nv := nvOf(tg)
				if nv == nil {
					continue
				}
				c = newElem("p", "cNvPr", "id", strconv.Itoa(id), "name", "")
				nv.kids = append([]*node{c}, nv.kids...)
				continue
			}
			if v, ok := intAttr(c, "id"); !ok || v != int64(id) {
				c.setAttr("id", strconv.Itoa(id))
			}
		}
	}
}

func phOf(sp *node) *PhRef {
	ph := sp.path("p:nvSpPr", "p:nvPr", "p:ph")
	if ph == nil {
		return nil
	}
	r := &PhRef{Type: ph.attrOr("type", "")}
	if v, ok := intAttr(ph, "idx"); ok && v >= 0 && v < 1<<20 {
		i := int(v)
		r.Idx = &i
	}
	return r
}

func phClass(t string) string {
	switch t {
	case "title", "ctrTitle":
		return "title"
	case "dt", "ftr", "sldNum":
		return t
	}
	return "body"
}

func normType(t string) string {
	switch t {
	case "ctrTitle":
		return "title"
	case "":
		return "obj"
	}
	return t
}

// matchPh finds the placeholder of a layout or master that a placeholder inherits from: by index
// when the classes agree, else by type.
func matchPh(cands []*node, ph *PhRef) *node {
	if ph == nil {
		return nil
	}
	if ph.Idx != nil {
		for _, c := range cands {
			cp := phOf(c)
			if cp != nil && cp.Idx != nil && *cp.Idx == *ph.Idx && phClass(cp.Type) == phClass(ph.Type) {
				return c
			}
		}
	}
	for _, c := range cands {
		cp := phOf(c)
		if cp != nil && normType(cp.Type) == normType(ph.Type) {
			return c
		}
	}
	for _, c := range cands { // same class, e.g. subTitle on a body
		cp := phOf(c)
		if cp != nil && phClass(cp.Type) == phClass(ph.Type) && phClass(ph.Type) == "body" {
			return c
		}
	}
	return nil
}

func xfrmNode(n *node) *node {
	switch {
	case n.is(nsP, "grpSp"):
		return n.path("p:grpSpPr", "a:xfrm")
	case n.is(nsP, "graphicFrame"), n.is(nsP, "contentPart"):
		return n.child(nsP, "xfrm")
	case n.is(nsMC, "AlternateContent"):
		for _, c := range n.childrenNamed(nsMC, "Choice") {
			for _, k := range c.elems() {
				if isShapeElem(k) {
					return xfrmNode(k)
				}
			}
		}
		return nil
	}
	return n.path("p:spPr", "a:xfrm")
}

func readXfrm(x *node) *Transform {
	off, ext := x.child(nsA, "off"), x.child(nsA, "ext")
	if off == nil || ext == nil {
		return nil
	}
	t := &Transform{}
	t.X, _ = intAttr(off, "x")
	t.Y, _ = intAttr(off, "y")
	t.Cx, _ = intAttr(ext, "cx")
	t.Cy, _ = intAttr(ext, "cy")
	t.Rot, _ = intAttr(x, "rot")
	if b := boolAttr(x, "flipH"); b != nil {
		t.FlipH = *b
	}
	if b := boolAttr(x, "flipV"); b != nil {
		t.FlipV = *b
	}
	if co := x.child(nsA, "chOff"); co != nil {
		t.ChX = i64p(intAttr(co, "x"))
		t.ChY = i64p(intAttr(co, "y"))
	}
	if ce := x.child(nsA, "chExt"); ce != nil {
		t.ChCx = i64p(intAttr(ce, "cx"))
		t.ChCy = i64p(intAttr(ce, "cy"))
	}
	return t
}

func (t *theme) readFill(parent *node) *Fill {
	for _, k := range parent.elems() {
		if k.space != nsA {
			continue
		}
		switch k.local {
		case "noFill":
			return &Fill{Type: "none"}
		case "solidFill":
			return &Fill{Type: "solid", Color: t.readColor(k)}
		case "gradFill", "blipFill", "pattFill", "grpFill":
			return &Fill{Type: "other"}
		}
	}
	return nil
}

func (t *theme) readLine(ln *node) *Line {
	if ln == nil {
		return nil
	}
	l := &Line{}
	l.Width, _ = intAttr(ln, "w")
	if ln.child(nsA, "noFill") != nil {
		l.None = true
	}
	if f := ln.child(nsA, "solidFill"); f != nil {
		l.Color = t.readColor(f)
	}
	l.Dash = ln.child(nsA, "prstDash").attrOr("val", "")
	l.Head = ln.child(nsA, "headEnd").attrOr("type", "")
	l.Tail = ln.child(nsA, "tailEnd").attrOr("type", "")
	return l
}

// shapes reads the shape elements that are children of parent (a spTree or a grpSp).
func (sr *shapeReader) shapes(parent *node, depth int) []Shape {
	out := []Shape{}
	for _, k := range parent.kids {
		if !isShapeElem(k) {
			continue
		}
		out = append(out, sr.shape(k, depth))
	}
	return out
}

// usedPrefixes collects the namespace prefixes an element tree uses.
func usedPrefixes(n *node, into map[string]bool) {
	if n.kind != kElem {
		return
	}
	if n.prefix != "" {
		into[n.prefix] = true
	}
	for _, a := range n.attrs {
		if a.prefix != "" && a.prefix != "xmlns" {
			into[a.prefix] = true
		}
	}
	for _, k := range n.kids {
		usedPrefixes(k, into)
	}
}

// opaque keeps an element as raw XML that is self-contained: the declarations of the prefixes it
// uses, taken from the root of the part, travel with it.
func (sr *shapeReader) opaque(sh Shape, n *node, label string) Shape {
	sh.Kind = KindOpaque
	c := n.clone()
	if sr.root != nil {
		used := map[string]bool{}
		usedPrefixes(c, used)
		have := map[string]bool{}
		for _, a := range c.attrs {
			if a.prefix == "xmlns" {
				have[a.local] = true
			}
		}
		for _, a := range sr.root.attrs {
			if a.prefix == "xmlns" && used[a.local] && !have[a.local] {
				c.attrs = append(c.attrs, a)
			}
		}
	}
	sh.Opaque = &Opaque{Label: label, Raw: string(c.xmlBytes())}
	return sh
}

func lastSegment(uri string) string {
	if i := strings.LastIndexByte(uri, '/'); i >= 0 {
		return uri[i+1:]
	}
	return uri
}

func (sr *shapeReader) shape(n *node, depth int) Shape {
	sh := Shape{ID: sr.ids[n]}
	if c := cNvPrOf(n); c != nil {
		sh.Name = c.attrOr("name", "")
		if b := boolAttr(c, "hidden"); b != nil {
			sh.Hidden = *b
		}
	}
	if x := xfrmNode(n); x != nil {
		sh.Xfrm = readXfrm(x)
	}
	th := sr.th
	switch {
	case n.is(nsMC, "AlternateContent"):
		return sr.opaque(sh, n, "alternate-content")
	case n.is(nsP, "contentPart"):
		return sr.opaque(sh, n, "content-part")
	case n.is(nsP, "grpSp"):
		if depth >= maxGroupDepth {
			return sr.opaque(sh, n, "group")
		}
		sh.Kind = KindGroup
		sh.Children = sr.shapes(n, depth+1)
		return sh
	case n.is(nsP, "graphicFrame"):
		gd := n.child(nsA, "graphic").child(nsA, "graphicData")
		if tbl := gd.child(nsA, "tbl"); tbl != nil {
			sh.Kind = KindTable
			sh.Table = th.readTable(tbl)
			return sh
		}
		return sr.opaque(sh, n, lastSegment(gd.attrOr("uri", "graphic-frame")))
	case n.is(nsP, "pic"):
		blip := n.path("p:blipFill", "a:blip")
		for _, d := range nvOf(n).child(nsP, "nvPr").elems() {
			switch d.local {
			case "videoFile", "audioFile", "wavAudioFile", "quickTimeFile":
				return sr.opaque(sh, n, "media")
			}
			if d.local == "extLst" {
				for _, e := range d.elems() {
					for _, m := range e.elems() {
						if m.local == "media" {
							return sr.opaque(sh, n, "media")
						}
					}
				}
			}
		}
		embed := blip.rattr("embed")
		if embed == "" {
			return sr.opaque(sh, n, "picture-link")
		}
		sh.Kind = KindPicture
		sh.Picture = &Picture{RID: embed, Alt: cNvPrOf(n).attrOr("descr", "")}
		if sr := n.path("p:blipFill", "a:srcRect"); sr != nil {
			c := &Crop{}
			v := func(l string) int { x, _ := intAttr(sr, l); return int(x) }
			c.L, c.T, c.R, c.B = v("l"), v("t"), v("r"), v("b")
			sh.Picture.Crop = c
		}
		sh.Line = th.readLine(n.path("p:spPr", "a:ln"))
		return sh
	case n.is(nsP, "cxnSp"):
		spPr := n.child(nsP, "spPr")
		prst := spPr.child(nsA, "prstGeom").attrOr("prst", "")
		if spPr.child(nsA, "custGeom") != nil || (prst != "line" && prst != "straightConnector1") {
			return sr.opaque(sh, n, "connector")
		}
		sh.Kind = KindShape
		sh.Geom = prst
		sh.Fill = th.readFill(spPr)
		sh.Line = th.readLine(spPr.child(nsA, "ln"))
		return sh
	}
	// p:sp
	spPr := n.child(nsP, "spPr")
	ph := phOf(n)
	prst := spPr.child(nsA, "prstGeom").attrOr("prst", "")
	custom := spPr.child(nsA, "custGeom") != nil
	switch {
	case ph != nil:
		sh.Kind = KindPlaceholder
		sh.Ph = ph
	case custom:
		return sr.opaque(sh, n, "custom-geometry")
	case prst != "" && !supportedPresets[prst]:
		return sr.opaque(sh, n, "preset:"+prst)
	case boolAttr(nvOf(n).child(nsP, "cNvSpPr"), "txBox") != nil && *boolAttr(nvOf(n).child(nsP, "cNvSpPr"), "txBox"):
		sh.Kind = KindTextbox
	default:
		sh.Kind = KindShape
	}
	sh.Geom = prst
	if spPr != nil {
		sh.Fill = th.readFill(spPr)
		sh.Line = th.readLine(spPr.child(nsA, "ln"))
	}
	tx := n.child(nsP, "txBody")
	sh.Text = th.readTextBody(tx)
	if sr.rc != nil {
		sh.Derived = sr.rc.derive(sh, tx)
	}
	return sh
}

func (th *theme) readTable(tbl *node) *Table {
	t := &Table{Cols: []int64{}, Rows: []TableRow{}}
	for _, gc := range tbl.child(nsA, "tblGrid").childrenNamed(nsA, "gridCol") {
		w, _ := intAttr(gc, "w")
		t.Cols = append(t.Cols, w)
	}
	for _, tr := range tbl.childrenNamed(nsA, "tr") {
		row := TableRow{Cells: []TableCell{}}
		row.H, _ = intAttr(tr, "h")
		for _, tc := range tr.childrenNamed(nsA, "tc") {
			cell := TableCell{}
			if tb := th.readTextBody(tc.child(nsA, "txBody")); tb != nil {
				cell.Text = *tb
			}
			if v, ok := intAttr(tc, "gridSpan"); ok && v > 1 {
				cell.GridSpan = int(v)
			}
			if v, ok := intAttr(tc, "rowSpan"); ok && v > 1 {
				cell.RowSpan = int(v)
			}
			if b := boolAttr(tc, "hMerge"); b != nil {
				cell.HMerge = *b
			}
			if b := boolAttr(tc, "vMerge"); b != nil {
				cell.VMerge = *b
			}
			row.Cells = append(row.Cells, cell)
		}
		t.Rows = append(t.Rows, row)
	}
	return t
}

// derive resolves what a shape inherits. Only shapes with text (and placeholders, for the geometry) get it.
func (rc *resCtx) derive(sh Shape, tx *node) *Derived {
	var d Derived
	var lay, mst *node
	if sh.Ph != nil {
		lay = matchPh(rc.layoutPh, sh.Ph)
		mst = matchPh(rc.masterPh, sh.Ph)
		if lay != nil {
			if lp := phOf(lay); lp != nil {
				if m2 := matchPh(rc.masterPh, lp); m2 != nil {
					mst = m2
				}
			}
		}
		if sh.Xfrm == nil {
			for _, c := range []*node{lay, mst} {
				if c != nil {
					if x := xfrmNode(c); x != nil {
						if t := readXfrm(x); t != nil {
							d.Xfrm = t
							break
						}
					}
				}
			}
		}
	}
	if tx != nil {
		d.Levels, d.Anchor = rc.levels(sh.Ph, lay, mst, tx)
	}
	if d.Xfrm == nil && d.Levels == nil && d.Anchor == "" {
		return nil
	}
	return &d
}

func (rc *resCtx) levels(ph *PhRef, lay, mst, tx *node) ([]TextLevel, string) {
	lv := rc.defaults
	apply := func(src [9]TextLevel) {
		for i := range lv {
			lv[i].overlay(src[i])
		}
	}
	anchor := ""
	if ph != nil {
		switch phClass(ph.Type) {
		case "title":
			apply(rc.title)
		case "body":
			apply(rc.body)
		default:
			apply(rc.other)
		}
		for _, c := range []*node{mst, lay} {
			if c == nil {
				continue
			}
			apply(rc.th.readLstStyle(c.path("p:txBody", "a:lstStyle")))
			if a := c.path("p:txBody", "a:bodyPr").attrOr("anchor", ""); a != "" {
				anchor = a
			}
		}
	}
	apply(rc.th.readLstStyle(tx.child(nsA, "lstStyle")))
	if a := tx.child(nsA, "bodyPr").attrOr("anchor", ""); a != "" {
		anchor = a
	}
	return lv[:], anchor
}
