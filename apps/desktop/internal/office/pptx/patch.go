package pptx

import (
	"encoding/base64"
	"strconv"
	"strings"

	"clarae/apps/desktop/internal/office/opc"
)

const relImage = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/image"

// patchCtx is the state of the edit of one slide part.
type patchCtx struct {
	th        *theme
	pkg       *opc.Package
	part      string
	root      *node
	rels      []opc.Relationship
	relsDirty bool
	used      map[int]bool
	nextID    int
	orphans   map[string]bool // relationships of the slide that no element uses (left by a deleted shape)
}

func (pc *patchCtx) freshID() int {
	for {
		pc.nextID++
		if !pc.used[pc.nextID] {
			pc.used[pc.nextID] = true
			return pc.nextID
		}
	}
}

func (pc *patchCtx) addRel(typ, target string) string {
	n := 0
	taken := map[string]bool{}
	for _, r := range pc.rels {
		taken[r.ID] = true
	}
	for {
		n++
		id := "rId" + strconv.Itoa(n)
		if !taken[id] {
			pc.rels = append(pc.rels, opc.Relationship{ID: id, Type: typ, Target: target})
			pc.relsDirty = true
			return id
		}
	}
}

func ptrEq(a, b *bool) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func onOff(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

// colorNode builds the color element for c: the theme color if the name is set and Hex is what it
// resolves to (or absent), else an sRGB value.
func (pc *patchCtx) colorNode(c *Color) (*node, error) {
	if c == nil {
		return newElem("a", "srgbClr", "val", "000000"), nil
	}
	if c.Scheme != "" {
		if !validSchemeName(c.Scheme) {
			return nil, invalidf("unknown theme color %q", c.Scheme)
		}
		if res := pc.th.scheme(c.Scheme); c.Hex == "" || strings.EqualFold(c.Hex, res) {
			return newElem("a", "schemeClr", "val", c.Scheme), nil
		}
	}
	v, ok := hexColor(strings.TrimPrefix(c.Hex, "#"))
	if !ok {
		return nil, invalidf("invalid color %q", c.Hex)
	}
	return newElem("a", "srgbClr", "val", strings.TrimPrefix(v, "#")), nil
}

func validSchemeName(s string) bool {
	switch s {
	case "bg1", "tx1", "bg2", "tx2", "accent1", "accent2", "accent3", "accent4", "accent5", "accent6", "hlink", "folHlink", "dk1", "lt1", "dk2", "lt2", "phClr":
		return true
	}
	return false
}

func (pc *patchCtx) fillNode(f *Fill) (*node, error) {
	switch f.Type {
	case "none":
		return newElem("a", "noFill"), nil
	case "solid":
		c, err := pc.colorNode(f.Color)
		if err != nil {
			return nil, err
		}
		return newElem("a", "solidFill").add(c), nil
	}
	return nil, nil
}

// setFill writes a fill into a spPr (or bgPr); a nil fill removes it and "other" leaves it alone.
func (pc *patchCtx) setFill(holder *node, f *Fill) error {
	if f != nil && f.Type == "other" {
		return nil
	}
	if f == nil {
		holder.setChild(nil, fillNames, orderSpPr)
		return nil
	}
	n, err := pc.fillNode(f)
	if err != nil {
		return err
	}
	if n == nil {
		return invalidf("unknown fill type %q", f.Type)
	}
	holder.setChild(n, fillNames, orderSpPr)
	return nil
}

func (pc *patchCtx) setLine(spPr *node, o, n *Line) error {
	if n == nil {
		spPr.setChild(nil, []string{"ln"}, orderSpPr)
		return nil
	}
	var old Line
	if o != nil {
		old = *o
	}
	ln := spPr.child(nsA, "ln")
	if ln == nil {
		ln = newElem("a", "ln")
		spPr.insertOrdered(ln, orderSpPr)
	}
	if n.Width != old.Width {
		if n.Width > 0 {
			ln.setAttr("w", strconv.FormatInt(n.Width, 10))
		} else {
			ln.delAttr("w")
		}
	}
	if n.None != old.None || !same(n.Color, old.Color) {
		var f *node
		switch {
		case n.None:
			f = newElem("a", "noFill")
		case n.Color != nil:
			c, err := pc.colorNode(n.Color)
			if err != nil {
				return err
			}
			f = newElem("a", "solidFill").add(c)
		}
		ln.setChild(f, []string{"noFill", "solidFill", "gradFill", "pattFill"}, orderLn)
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
	setVal("headEnd", "type", n.Head, old.Head)
	setVal("tailEnd", "type", n.Tail, old.Tail)
	return nil
}

// xfrmTargets are the shape elements whose transform an edit of el sets: the element itself, or the
// shapes inside every branch of an mc:AlternateContent.
func xfrmTargets(el *node) []*node {
	if !el.is(nsMC, "AlternateContent") {
		return []*node{el}
	}
	var out []*node
	for _, br := range el.elems() {
		if br.space != nsMC {
			continue
		}
		for _, k := range br.elems() {
			if isShapeElem(k) {
				out = append(out, xfrmTargets(k)...)
			}
		}
	}
	return out
}

var orderShape = []string{"nvSpPr", "nvPicPr", "nvCxnSpPr", "nvGrpSpPr", "nvGraphicFramePr", "grpSpPr", "xfrm", "blipFill", "spPr", "style", "txBody", "graphic", "extLst"}

func setXfrm(el *node, t *Transform) {
	for _, tg := range xfrmTargets(el) {
		setXfrmOne(tg, t)
	}
}

func setXfrmOne(el *node, t *Transform) {
	x := xfrmNode(el)
	if t == nil {
		if x != nil {
			for _, holder := range []*node{el.child(nsP, "spPr"), el.child(nsP, "grpSpPr"), el} {
				if holder != nil {
					holder.removeKid(x)
				}
			}
		}
		return
	}
	if x == nil {
		isFrame := el.is(nsP, "graphicFrame") || el.is(nsP, "contentPart")
		if isFrame {
			x = newElem("p", "xfrm")
			el.insertOrdered(x, orderShape)
		} else {
			holder := el.child(nsP, "spPr")
			if el.is(nsP, "grpSp") {
				holder = el.child(nsP, "grpSpPr")
			}
			if holder == nil {
				name := "spPr"
				if el.is(nsP, "grpSp") {
					name = "grpSpPr"
				}
				holder = newElem("p", name)
				el.insertOrdered(holder, orderShape)
			}
			x = newElem("a", "xfrm")
			holder.insertOrdered(x, orderSpPr)
		}
	}
	if t.Rot != 0 {
		x.setAttr("rot", strconv.FormatInt(t.Rot, 10))
	} else {
		x.delAttr("rot")
	}
	for _, f := range []struct {
		name string
		v    bool
	}{{"flipH", t.FlipH}, {"flipV", t.FlipV}} {
		if f.v {
			x.setAttr(f.name, "1")
		} else {
			x.delAttr(f.name)
		}
	}
	setPair := func(local, a1, a2 string, v1, v2 int64) {
		e := x.child(nsA, local)
		if e == nil {
			e = newElem("a", local)
			x.insertOrdered(e, []string{"off", "ext", "chOff", "chExt"})
		}
		e.setAttr(a1, strconv.FormatInt(v1, 10))
		e.setAttr(a2, strconv.FormatInt(v2, 10))
	}
	setPair("off", "x", "y", t.X, t.Y)
	setPair("ext", "cx", "cy", t.Cx, t.Cy)
	if t.ChX != nil && t.ChY != nil {
		setPair("chOff", "x", "y", *t.ChX, *t.ChY)
	}
	if t.ChCx != nil && t.ChCy != nil {
		setPair("chExt", "cx", "cy", *t.ChCx, *t.ChCy)
	}
}

// patchShapes brings the shape elements under parent (a spTree or a grpSp) in line with nw, given
// the shapes as they were read (orig). Shapes of orig that nw lacks are dropped, new ones are
// built, the order is nw's, and what is not a shape (nvGrpSpPr, grpSpPr, extLst) stays.
func (pc *patchCtx) patchShapes(parent *node, ids map[*node]int, orig, nw []Shape) error {
	byID := map[int]*node{}
	origByID := map[int]Shape{}
	for _, k := range parent.kids {
		if isShapeElem(k) {
			byID[ids[k]] = k
		}
	}
	for _, o := range orig {
		origByID[o.ID] = o
	}
	var lead, trail []*node
	seenShape := false
	for _, k := range parent.kids {
		switch {
		case isShapeElem(k):
			seenShape = true
		case k.kind == kText && strings.TrimSpace(k.text) == "":
			// layout whitespace is dropped with the rebuild
		case !seenShape:
			lead = append(lead, k)
		default:
			trail = append(trail, k)
		}
	}
	kids := append([]*node(nil), lead...)
	for _, n := range nw {
		el, ok := byID[n.ID]
		o, hadOrig := origByID[n.ID]
		if ok && hadOrig && o.Kind == n.Kind {
			if err := pc.patchShape(el, ids, o, n); err != nil {
				return err
			}
			kids = append(kids, el)
			continue
		}
		el, err := pc.createShape(n)
		if err != nil {
			return err
		}
		kids = append(kids, el)
	}
	parent.kids = append(append([]*node{}, kids...), trail...)
	return nil
}

func (pc *patchCtx) patchShape(el *node, ids map[*node]int, o, n Shape) error {
	o.Derived, n.Derived = nil, nil
	if same(o, n) {
		return nil
	}
	if c := cNvPrOf(el); c != nil && !el.is(nsMC, "AlternateContent") {
		if n.Name != o.Name {
			c.setAttr("name", cleanText(n.Name))
		}
		if n.Hidden != o.Hidden {
			if n.Hidden {
				c.setAttr("hidden", "1")
			} else {
				c.delAttr("hidden")
			}
		}
	}
	if !same(o.Xfrm, n.Xfrm) {
		setXfrm(el, n.Xfrm)
	}
	switch o.Kind {
	case KindOpaque:
		return nil
	case KindGroup:
		return pc.patchShapes(el, ids, o.Children, n.Children)
	case KindTable:
		if o.Table != nil && n.Table != nil && !same(o.Table, n.Table) {
			return pc.patchTable(el, *o.Table, *n.Table)
		}
		return nil
	case KindPicture:
		if o.Picture != nil && n.Picture != nil && n.Picture.Alt != o.Picture.Alt {
			if c := cNvPrOf(el); c != nil {
				c.setAttr("descr", cleanText(n.Picture.Alt))
			}
		}
		if !same(o.Line, n.Line) {
			if spPr := el.child(nsP, "spPr"); spPr != nil {
				return pc.setLine(spPr, o.Line, n.Line)
			}
		}
		return nil
	}
	// textbox, placeholder, shape
	spPr := el.child(nsP, "spPr")
	if spPr == nil {
		spPr = newElem("p", "spPr")
		el.insertOrdered(spPr, orderShape)
	}
	if n.Geom != o.Geom && n.Geom != "" {
		if !supportedPresets[n.Geom] {
			return invalidf("shape %d: unsupported preset geometry %q", n.ID, n.Geom)
		}
		g := spPr.child(nsA, "prstGeom")
		if g == nil {
			g = newElem("a", "prstGeom")
			g.add(newElem("a", "avLst"))
			spPr.setChild(nil, []string{"custGeom"}, orderSpPr)
			spPr.insertOrdered(g, orderSpPr)
		}
		g.setAttr("prst", n.Geom)
	}
	if !same(o.Fill, n.Fill) {
		if err := pc.setFill(spPr, n.Fill); err != nil {
			return err
		}
	}
	if !same(o.Line, n.Line) {
		if err := pc.setLine(spPr, o.Line, n.Line); err != nil {
			return err
		}
	}
	if n.Text != nil && !same(o.Text, n.Text) {
		tx := el.child(nsP, "txBody")
		if tx == nil {
			tx = newTxBody("p")
			el.insertOrdered(tx, orderShape)
		}
		var ot TextBody
		if tb := pc.th.readTextBody(tx); tb != nil {
			ot = *tb
		}
		return pc.patchBody(tx, ot, *n.Text)
	}
	return nil
}

// addMedia stores a new image and returns the relationship id.
func (pc *patchCtx) addMedia(m *NewMedia) (string, error) {
	var ext string
	var magic []byte
	switch m.ContentType {
	case "image/png":
		ext, magic = "png", []byte{0x89, 'P', 'N', 'G'}
	case "image/jpeg":
		ext, magic = "jpeg", []byte{0xFF, 0xD8}
	case "image/gif":
		ext, magic = "gif", []byte("GIF8")
	default:
		return "", unsupportedf("new pictures of type %q (png, jpeg and gif are supported)", m.ContentType)
	}
	data, err := base64.StdEncoding.DecodeString(m.Data)
	if err != nil {
		return "", invalidf("picture data is not base64: %v", err)
	}
	if len(data) < len(magic) || string(data[:len(magic)]) != string(magic) {
		return "", invalidf("picture data is not a %s image", m.ContentType)
	}
	name := ""
	for i := 1; ; i++ {
		name = "ppt/media/image" + strconv.Itoa(i) + "." + ext
		if !pc.pkg.Has(name) {
			break
		}
	}
	pc.pkg.AddDefault(ext, m.ContentType)
	if err := pc.pkg.SetPart(name, m.ContentType, data); err != nil {
		return "", fromOPC(err)
	}
	return pc.addRel(relImage, relPath(pc.part, name)), nil
}

// relPath is the Target that makes a relationship of from point to the part to.
func relPath(from, to string) string {
	f := strings.Split(from, "/")
	f = f[:len(f)-1]
	t := strings.Split(to, "/")
	i := 0
	for i < len(f) && i < len(t)-1 && f[i] == t[i] {
		i++
	}
	return strings.Repeat("../", len(f)-i) + strings.Join(t[i:], "/")
}
