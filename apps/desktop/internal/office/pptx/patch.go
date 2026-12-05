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

	// the shapes of the slide as the file has them, by id at any depth: a shape that changes container
	// (grouping, ungrouping) keeps its element, and with it everything the model does not carry
	ids       map[*node]int
	allEl     map[int]*node
	allOrig   map[int]Shape
	parentOf  map[int]int // id of the group a shape is in, 0 for the top level
	placed    map[int]bool
	replaced  []string // image relationships a picture no longer uses
	s         *saver   // the save this edit belongs to (the grave), nil in tests of the patch alone
	mediaNew  int      // media shapes this edit creates (the limit per slide)
	chartsNew int      // charts this edit creates
}

// indexShapes records the shape elements under parent and the shapes of the model that were read from them.
func (pc *patchCtx) indexShapes(parent *node, ids map[*node]int, orig []Shape, parentID int) {
	pc.ids = ids
	if pc.allEl == nil {
		pc.allEl, pc.allOrig, pc.parentOf, pc.placed = map[int]*node{}, map[int]Shape{}, map[int]int{}, map[int]bool{}
	}
	for _, k := range parent.kids {
		if isShapeElem(k) {
			id := ids[k]
			pc.allEl[id] = k
			pc.parentOf[id] = parentID
			if k.is(nsP, "grpSp") {
				pc.indexShapes(k, ids, nil, id)
			}
		}
	}
	var walk func(list []Shape)
	walk = func(list []Shape) {
		for _, o := range list {
			pc.allOrig[o.ID] = o
			walk(o.Children)
		}
	}
	walk(orig)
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

// patchShapes brings the shape elements under parent (a spTree or a grpSp, parentID its id or 0) in
// line with nw. Shapes the model omits are dropped, new ones are built, the order is nw's, a shape that
// came from another container keeps its element, and what is not a shape (nvGrpSpPr, grpSpPr, extLst)
// stays.
func (pc *patchCtx) patchShapes(parent *node, parentID int, nw []Shape) error {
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
		el, err := pc.placeShape(n, parentID)
		if err != nil {
			return err
		}
		kids = append(kids, el)
	}
	parent.kids = append(append([]*node{}, kids...), trail...)
	return nil
}

// placeShape returns the element of a shape of the model: the one of the file, patched, or a new one.
func (pc *patchCtx) placeShape(n Shape, parentID int) (*node, error) {
	el, ok := pc.allEl[n.ID]
	o, hadOrig := pc.allOrig[n.ID]
	if ok && hadOrig && o.Kind == n.Kind && !pc.placed[n.ID] {
		pc.placed[n.ID] = true
		if old := pc.parentOf[n.ID]; old != parentID {
			n = pc.reparent(n, o, old, parentID)
		}
		if err := pc.patchShape(el, o, n); err != nil {
			return nil, err
		}
		return el, nil
	}
	return pc.createShape(n)
}

func (pc *patchCtx) patchShape(el *node, o, n Shape) error {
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
	case KindChart:
		if o.Chart != nil && n.Chart != nil {
			return pc.patchChart(n.ID, o.Chart, n.Chart)
		}
		return nil
	case KindMedia:
		if o.Media != nil && n.Media != nil {
			return pc.patchMedia(el, n.ID, o.Media, n.Media)
		}
		return nil
	case KindGroup:
		return pc.patchShapes(el, n.ID, n.Children)
	case KindTable:
		if o.Table != nil && n.Table != nil && !same(o.Table, n.Table) {
			return pc.patchTable(el, *o.Table, *n.Table)
		}
		return nil
	case KindPicture:
		if o.Picture != nil && n.Picture != nil {
			if err := pc.patchPicture(el, n.ID, o.Picture, n.Picture); err != nil {
				return err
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
	if o.Kind == KindPlaceholder && n.Ph != nil && !same(o.Ph, n.Ph) {
		if ph := el.path("p:nvSpPr", "p:nvPr", "p:ph"); ph != nil {
			if n.Ph.Type != "" {
				ph.setAttr("type", cleanText(n.Ph.Type))
			} else {
				ph.delAttr("type")
			}
			if n.Ph.Idx != nil {
				if *n.Ph.Idx < 0 || *n.Ph.Idx >= 1<<20 {
					return invalidf("shape %d: placeholder index %d out of range", n.ID, *n.Ph.Idx)
				}
				ph.setAttr("idx", strconv.Itoa(*n.Ph.Idx))
			} else {
				ph.delAttr("idx")
			}
		}
	}
	spPr := el.child(nsP, "spPr")
	if spPr == nil {
		spPr = newElem("p", "spPr")
		el.insertOrdered(spPr, orderShape)
	}
	geomChanged := n.Geom != o.Geom && n.Geom != ""
	adjChanged := !same(o.Adj, n.Adj)
	if geomChanged || adjChanged {
		g := spPr.child(nsA, "prstGeom")
		if geomChanged {
			if !supportedPresets[n.Geom] {
				return invalidf("shape %d: unsupported preset geometry %q", n.ID, n.Geom)
			}
			if g == nil {
				g = newElem("a", "prstGeom")
				g.add(newElem("a", "avLst"))
				spPr.setChild(nil, []string{"custGeom"}, orderSpPr)
				spPr.insertOrdered(g, orderSpPr)
			}
			g.setAttr("prst", n.Geom)
			if !adjChanged { // the adjust values belong to the old preset
				g.setChild(newElem("a", "avLst"), []string{"avLst"}, []string{"avLst"})
			}
		}
		if adjChanged {
			if g == nil {
				return invalidf("shape %d: adjust values need a preset geometry", n.ID)
			}
			av, err := avListNode(n.ID, n.Adj)
			if err != nil {
				return err
			}
			g.setChild(av, []string{"avLst"}, []string{"avLst"})
		}
	}
	if !same(o.Fill, n.Fill) {
		if err := pc.setFillIn(spPr, orderSpPr, o.Fill, n.Fill); err != nil {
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

func validAdjName(s string) bool {
	if s == "" || len(s) > 64 {
		return false
	}
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '_' {
			return false
		}
	}
	return true
}

// avListNode builds a:avLst from the adjust values of the model.
func avListNode(id int, adj []Adjust) (*node, error) {
	if len(adj) > maxAdjust {
		return nil, invalidf("shape %d: more than %d adjust values", id, maxAdjust)
	}
	av := newElem("a", "avLst")
	seen := map[string]bool{}
	for _, a := range adj {
		if !validAdjName(a.Name) {
			return nil, invalidf("shape %d: invalid adjust name %q", id, a.Name)
		}
		if seen[a.Name] {
			return nil, invalidf("shape %d: adjust %q is listed twice", id, a.Name)
		}
		seen[a.Name] = true
		var f string
		switch {
		case a.Val != nil:
			f = "val " + strconv.FormatInt(*a.Val, 10)
		case a.Fmla != "" && len(a.Fmla) <= maxAdjFmla:
			f = cleanText(a.Fmla)
		default:
			return nil, invalidf("shape %d: adjust %q has no value", id, a.Name)
		}
		av.add(newElem("a", "gd", "name", a.Name, "fmla", f))
	}
	return av, nil
}

const maxCropAbs = 1_000_000

func setCrop(blipFill *node, c *Crop) error {
	if c != nil {
		for _, v := range []int{c.L, c.T, c.R, c.B} {
			if v < -maxCropAbs || v > maxCropAbs {
				return invalidf("picture crop %d out of range", v)
			}
		}
		if c.L+c.R >= 100000 || c.T+c.B >= 100000 {
			return invalidf("picture crop leaves nothing of the image")
		}
	}
	if c == nil || (c.L == 0 && c.T == 0 && c.R == 0 && c.B == 0) {
		blipFill.setChild(nil, []string{"srcRect"}, orderBlipFill)
		return nil
	}
	sr := blipFill.child(nsA, "srcRect")
	if sr == nil {
		sr = newElem("a", "srcRect")
		blipFill.insertOrdered(sr, orderBlipFill)
	}
	for _, f := range []struct {
		name string
		v    int
	}{{"l", c.L}, {"t", c.T}, {"r", c.R}, {"b", c.B}} {
		if f.v != 0 {
			sr.setAttr(f.name, strconv.Itoa(f.v))
		} else {
			sr.delAttr(f.name)
		}
	}
	return nil
}

var orderBlipFill = []string{"blip", "srcRect", "tile", "stretch", "extLst"}

// patchPicture writes the alt text, the crop and the image of a picture the file has.
func (pc *patchCtx) patchPicture(el *node, id int, o, n *Picture) error {
	if n.Alt != o.Alt {
		if c := cNvPrOf(el); c != nil {
			c.setAttr("descr", cleanText(n.Alt))
		}
	}
	bf := el.child(nsP, "blipFill")
	if bf != nil && !same(o.Crop, n.Crop) {
		if err := setCrop(bf, n.Crop); err != nil {
			return err
		}
	}
	rid := ""
	switch {
	case n.Media != nil:
		var err error
		if rid, err = pc.addMedia(n.Media); err != nil {
			return err
		}
	case n.RID != "" && n.RID != o.RID:
		var err error
		if rid, err = pc.imageRel(id, n.RID); err != nil {
			return err
		}
	}
	if rid == "" {
		return nil
	}
	blip := bf.child(nsA, "blip")
	if blip == nil {
		return invalidf("picture %d has no image to replace", id)
	}
	old := blip.rattr("embed")
	replaced := false
	for i, a := range blip.attrs {
		if a.local == "embed" && a.prefix != "" && a.prefix != "xmlns" {
			blip.attrs[i].value = rid
			replaced = true
		}
	}
	if !replaced {
		blip.attrs = append(blip.attrs, attr{prefix: "r", local: "embed", value: rid})
	}
	if old != "" && old != rid {
		pc.replaced = append(pc.replaced, old)
	}
	return nil
}

// imageRel returns the id of an image relationship of the slide for rid: the slide's own, or one that a
// change of picture removed earlier in the session (the frontend's undo), restored with its image
// part from the grave.
func (pc *patchCtx) imageRel(id int, rid string) (string, error) {
	if nid, ok, err := pc.restoreRel(rid, false, "image"); err != nil || ok {
		return nid, err
	}
	return "", invalidf("picture %d: the slide has no image relationship %q", id, rid)
}

// restoreRel returns the id of a relationship of the slide for rid whose kind is one of kinds: the
// slide's own, or one that a save removed earlier in the session (a deleted media, chart or picture, or
// a changed picture), restored with its part from the grave (the frontend's undo). With sameID the
// restored relationship must have the id it had (an opaque shape's XML names it).
func (pc *patchCtx) restoreRel(rid string, sameID bool, kinds ...string) (string, bool, error) {
	isKind := func(t string) bool {
		for _, k := range kinds {
			if relKind(t) == k {
				return true
			}
		}
		return false
	}
	for _, r := range pc.rels {
		if r.ID == rid && isKind(r.Type) && !strings.EqualFold(r.TargetMode, "External") {
			return rid, true, nil
		}
	}
	if pc.s == nil {
		return "", false, nil
	}
	old, ok := pc.s.d.grave.rels[strings.ToLower(pc.part)][rid]
	if !ok || !isKind(old.Type) || pc.s.stageHasRel(pc.part, rid) {
		return "", false, nil
	}
	abs, ok := opc.ResolveTarget(pc.part, old)
	if !ok {
		return "", false, nil
	}
	taken := false
	for _, r := range pc.rels {
		if r.ID == rid {
			taken = true
		}
	}
	if taken && sameID {
		return "", false, nil
	}
	name, err := pc.s.restorePart(abs)
	if err != nil {
		return "", false, err
	}
	if !pc.pkg.Has(name) {
		return "", false, nil
	}
	newID := rid
	if taken {
		newID = pc.addRel(old.Type, relPath(pc.part, name))
	} else {
		pc.rels = append(pc.rels, opc.Relationship{ID: rid, Type: old.Type, Target: relPath(pc.part, name)})
		pc.relsDirty = true
	}
	pc.s.stage.relsBack = append(pc.s.stage.relsBack, leftRel{part: pc.part, rel: old})
	return newID, true, nil
}

// orphanKinds are the relationship kinds of embedded files (media, pictures, charts and their
// workbooks) that a save removes from a slide when its last shape went; the parts go with them, into
// the grave of the session for the frontend's undo.
var orphanKinds = map[string]bool{"image": true, "video": true, "audio": true, "media": true, "chart": true, "package": true}

// dropNewOrphans removes the relationships of embedded files that no element of the slide uses any more
// because of this save (before was the set of unused ones the file already had: they stay as they are).
func (pc *patchCtx) dropNewOrphans(before map[string]bool) {
	ns := map[string]string{"r": nsR}
	for _, a := range pc.root.attrs {
		if a.prefix == "xmlns" {
			ns[a.local] = a.value
		}
	}
	used := map[string]bool{}
	for _, id := range relIDs(pc.root, ns, nil) {
		used[id] = true
	}
	kept := pc.rels[:0:0]
	for _, r := range pc.rels {
		if orphanKinds[relKind(r.Type)] && !used[r.ID] && !before[r.ID] && !strings.EqualFold(r.TargetMode, "External") {
			if pc.s != nil {
				pc.s.stage.relsLeft = append(pc.s.stage.relsLeft, leftRel{part: pc.part, rel: r})
			}
			pc.relsDirty = true
			continue
		}
		kept = append(kept, r)
	}
	pc.rels = kept
}

// dropReplacedImages removes the image relationships that a changed picture left and no element
// uses any more, so that the old image does not stay in the file.
func (pc *patchCtx) dropReplacedImages() {
	if len(pc.replaced) == 0 {
		return
	}
	ns := map[string]string{"r": nsR}
	for _, a := range pc.root.attrs {
		if a.prefix == "xmlns" {
			ns[a.local] = a.value
		}
	}
	used := map[string]bool{}
	for _, id := range relIDs(pc.root, ns, nil) {
		used[id] = true
	}
	for _, rid := range pc.replaced {
		if used[rid] {
			continue
		}
		for i, r := range pc.rels {
			if r.ID == rid && relKind(r.Type) == "image" {
				if pc.s != nil {
					pc.s.stage.relsLeft = append(pc.s.stage.relsLeft, leftRel{part: pc.part, rel: r})
				}
				pc.rels = append(pc.rels[:i:i], pc.rels[i+1:]...)
				pc.relsDirty = true
				break
			}
		}
	}
	pc.replaced = nil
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
