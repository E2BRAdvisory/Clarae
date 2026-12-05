package pptx

import (
	"strconv"
	"strings"
	"unicode"

	"clarae/apps/desktop/internal/office/opc"
)

// Slide masters and layouts that can be edited (ADR-0087, M52). The model carries, for a master and
// for each of its layouts, the whole shape tree (placeholders included), the background and, for the
// master, the text styles; the layout list is the list of the model. A save compares each of them with
// what the file has and patches the part tree like a slide's, so that p:transition, p:timing, p:hf,
// p:extLst, p:clrMap, p:clrMapOvr and the vendor extensions stay as they are. A layout that is added,
// duplicated, renamed, deleted or moved is a change of the list: the part, its relationships, the
// p:sldLayoutId entry (with an id no other master or layout of the file has) and the content type are
// written together. The deletion of a layout a slide uses is refused.

const (
	maxMasters          = 64
	maxLayoutsDeck      = 1000
	maxLayoutsPerMaster = 256
	maxPlaceholders     = 256
	maxPartShapes       = 2000
	maxLayoutName       = 255

	// The ids of p:sldMasterId and p:sldLayoutId are unsigned 32-bit values from 2^31 up, unique in
	// the presentation (ECMA-376 19.2.1.34, 19.3.1.39).
	minSldID = int64(1) << 31
	maxSldID = int64(1)<<32 - 1
)

var (
	orderMaster   = []string{"cSld", "clrMap", "sldLayoutIdLst", "transition", "timing", "hf", "txStyles", "extLst"}
	orderTxStyles = []string{"titleStyle", "bodyStyle", "otherStyle", "extLst"}
	orderLstStyle = []string{"defPPr", "lvl1pPr", "lvl2pPr", "lvl3pPr", "lvl4pPr", "lvl5pPr", "lvl6pPr", "lvl7pPr", "lvl8pPr", "lvl9pPr", "extLst"}

	// the placeholder types a layout or a master can be given (ADR-0087 decision 1)
	layoutPhTypes = map[string]bool{"": true, "obj": true, "title": true, "ctrTitle": true, "subTitle": true, "body": true, "pic": true, "tbl": true, "dt": true, "ftr": true, "sldNum": true}
	masterPhTypes = map[string]bool{"title": true, "body": true, "dt": true, "ftr": true, "sldNum": true}
	alignValues   = map[string]bool{"l": true, "ctr": true, "r": true, "just": true, "dist": true, "justLow": true, "thaiDist": true}
)

// ---- reading ----

// partTree reads every shape of a master or layout, placeholders included, with no inheritance.
func (r *reader) partTree(root *node, th *theme) []Shape {
	tree := spTreeOf(root)
	if tree == nil {
		return []Shape{}
	}
	sr := &shapeReader{th: th, ids: assignIDs(tree), root: root}
	return sr.shapes(tree, 0)
}

// partReadOnly says why a master or layout part is not rewritten: a part the patch cannot address.
func partReadOnly(root *node) string {
	tree := spTreeOf(root)
	if tree == nil {
		return "it has no shape tree"
	}
	n := 0
	var walk func(p *node, depth int)
	walk = func(p *node, depth int) {
		for _, k := range p.kids {
			if !isShapeElem(k) || n > maxPartShapes || depth > maxGroupDepth+8 {
				continue
			}
			n++
			if k.is(nsP, "grpSp") {
				walk(k, depth+1)
			}
		}
	}
	walk(tree, 0)
	if n > maxPartShapes {
		return "it has more than " + strconv.Itoa(maxPartShapes) + " shapes"
	}
	return ""
}

// masterIDProblem checks the p:sldMasterId and p:sldLayoutId values of a master against every other
// id of the presentation: unsigned 32-bit, from 2^31, unique.
func masterIDProblem(own []int64, count map[int64]int) string {
	for _, id := range own {
		switch {
		case id < minSldID || id > maxSldID:
			return "an id of the master or of one of its layouts (" + strconv.FormatInt(id, 10) + ") is out of range"
		case count[id] > 1:
			return "the id " + strconv.FormatInt(id, 10) + " is used more than once in the presentation"
		}
	}
	return ""
}

// ---- writing ----

// partPatch is the edit of one master or layout part.
func (s *saver) newPartCtx(part string, root *node, th *theme, rels []opc.Relationship) (*patchCtx, *node, map[*node]int, error) {
	tree := spTreeOf(root)
	if tree == nil {
		return nil, nil, nil, invalidf("%s has no shape tree", part)
	}
	pc := &patchCtx{th: th, pkg: s.pkg, part: part, root: root, rels: rels, used: map[int]bool{}, s: s}
	ids := assignIDs(tree)
	for _, id := range ids {
		pc.used[id] = true
		if id > pc.nextID {
			pc.nextID = id
		}
	}
	pc.orphans = orphanRels(root, rels)
	return pc, tree, ids, nil
}

// patchTree brings the shapes of a master or layout in line with nw.
func (s *saver) patchTree(pc *patchCtx, tree *node, ids map[*node]int, orig, nw []Shape) error {
	writeIDs(ids)
	pc.indexShapes(tree, ids, orig, 0)
	if err := checkIDs(nw, pc); err != nil {
		return err
	}
	if err := pc.patchShapes(tree, 0, nw); err != nil {
		return err
	}
	pc.dropReplacedImages()
	return nil
}

// checkPlaceholders validates the placeholders a tree adds or changes and gives the new ones that need
// one an index no placeholder of the part has. It returns the number of placeholders.
func checkPlaceholders(orig, nw []Shape, master bool) (int, error) {
	om := map[int]Shape{}
	var collect func(list []Shape)
	collect = func(list []Shape) {
		for _, sh := range list {
			om[sh.ID] = sh
			collect(sh.Children)
		}
	}
	collect(orig)
	allowed := layoutPhTypes
	if master {
		allowed = masterPhTypes
	}
	used := map[int]bool{}
	count := 0
	for _, sh := range nw {
		if sh.Kind == KindPlaceholder && sh.Ph != nil && sh.Ph.Idx != nil {
			used[*sh.Ph.Idx] = true
		}
	}
	next := 10
	for i := range nw {
		sh := &nw[i]
		if sh.Kind != KindPlaceholder {
			continue
		}
		count++
		if sh.Ph == nil {
			sh.Ph = &PhRef{}
		}
		o, had := om[sh.ID]
		if had && o.Kind == KindPlaceholder && same(o.Ph, sh.Ph) {
			continue
		}
		if !allowed[sh.Ph.Type] {
			return 0, invalidf("shape %d: %q is not a placeholder type a %s can have", sh.ID, sh.Ph.Type, map[bool]string{true: "master", false: "layout"}[master])
		}
		if sh.Ph.Idx == nil && !master {
			switch sh.Ph.Type {
			case "title", "ctrTitle":
			default:
				for used[next] {
					next++
				}
				v := next
				used[v] = true
				sh.Ph.Idx = &v
			}
		}
		if sh.Ph.Idx != nil && (*sh.Ph.Idx < 0 || *sh.Ph.Idx >= 1<<20) {
			return 0, invalidf("shape %d: placeholder index %d out of range", sh.ID, *sh.Ph.Idx)
		}
	}
	// two placeholders of the part with the same index would be one for the slides that inherit
	seen := map[int]int{}
	for _, sh := range nw {
		if sh.Kind == KindPlaceholder && sh.Ph != nil && sh.Ph.Idx != nil {
			seen[*sh.Ph.Idx]++
			if seen[*sh.Ph.Idx] > 1 {
				if o, had := om[sh.ID]; had && same(o.Ph, sh.Ph) {
					continue
				}
				return 0, invalidf("placeholder index %d is used twice", *sh.Ph.Idx)
			}
		}
	}
	return count, nil
}

func checkLayoutName(name string) error {
	if len([]rune(name)) > maxLayoutName {
		return invalidf("the layout name is longer than %d characters", maxLayoutName)
	}
	for _, r := range name {
		if unicode.IsControl(r) || !validXMLRune(r) {
			return invalidf("the layout name has a control character")
		}
	}
	return nil
}

// layoutUse counts, for every layout part, the slides of the saved deck that use it. A slide that
// does not name a layout keeps its own; a copy starts on the layout of its original.
func (s *saver) layoutUse(nw Deck) map[string]int {
	byID := map[string]Slide{}
	for _, sl := range s.d.ld.deck.Slides {
		byID[sl.ID] = sl
	}
	use := map[string]int{}
	for _, sl := range nw.Slides {
		lid := sl.LayoutID
		if lid == "" {
			if sl.DuplicateOf != "" {
				lid = byID[sl.DuplicateOf].LayoutID
			} else {
				lid = byID[sl.ID].LayoutID
			}
		}
		use[lid]++
	}
	return use
}

// applyMasters writes the changes of the masters and layouts of nw.
func (s *saver) applyMasters(nw Deck) error {
	if len(nw.Masters) == 0 {
		return nil
	}
	orig := map[string]Master{}
	for _, m := range s.d.ld.deck.Masters {
		orig[m.ID] = m
	}
	var use map[string]int
	seen := map[string]bool{}
	for _, nm := range nw.Masters {
		om, ok := orig[nm.ID]
		if !ok {
			return invalidf("unknown master %q", nm.ID)
		}
		if seen[nm.ID] {
			return invalidf("master %q is listed twice", nm.ID)
		}
		seen[nm.ID] = true
		if use == nil {
			use = s.layoutUse(nw)
		}
		if err := s.editMaster(om, nm, use); err != nil {
			return err
		}
	}
	return nil
}

// masterChanged says what of a master the model changes.
type masterChange struct {
	bg, tree, styles, list bool
}

func diffMaster(o, n Master) masterChange {
	var c masterChange
	c.bg = !same(o.Background, n.Background)
	c.tree = n.Tree != nil && !same(normShapes(o.Tree), normShapes(n.Tree))
	c.styles = n.TextStyles != nil && !same(o.TextStyles, n.TextStyles)
	if n.Layouts != nil {
		if len(n.Layouts) != len(o.Layouts) {
			c.list = true
		}
		for i := range n.Layouts {
			if i >= len(o.Layouts) || n.Layouts[i].ID != o.Layouts[i].ID {
				c.list = true
			}
		}
	}
	return c
}

type layoutChange struct {
	name, show, bg, tree bool
}

func (c layoutChange) any() bool { return c.name || c.show || c.bg || c.tree }

func diffLayout(o, n Layout) layoutChange {
	return layoutChange{
		name: n.Name != o.Name,
		show: n.ShowMasterShapes != o.ShowMasterShapes,
		bg:   !same(o.Background, n.Background),
		tree: n.Tree != nil && !same(normShapes(o.Tree), normShapes(n.Tree)),
	}
}

func (s *saver) editMaster(om, nm Master, use map[string]int) error {
	ch := diffMaster(om, nm)
	layoutEdits := false
	origLayouts := map[string]Layout{}
	for _, l := range om.Layouts {
		origLayouts[l.ID] = l
	}
	for _, nl := range nm.Layouts {
		if ol, ok := origLayouts[nl.ID]; ok && diffLayout(ol, nl).any() {
			layoutEdits = true
		}
	}
	if !ch.bg && !ch.tree && !ch.styles && !ch.list && !layoutEdits {
		// a new layout can still be among the entries: diffMaster saw it as a list change
		return nil
	}
	if om.ReadOnly != "" {
		return readOnlyf("master %s: %s", om.ID, om.ReadOnly)
	}
	md, err := s.r.master(om.ID)
	if err != nil {
		return err
	}
	rels, err := s.pkg.Rels(om.ID)
	if err != nil {
		return fromOPC(err)
	}
	relsDirty := false
	masterDirty := false

	// the layout list first: the parts it creates can be edited below
	parts := map[string]string{} // model id of every layout of the list -> part name
	var created []string         // layouts of the list that are new (cloned or restored)
	if nm.Layouts != nil {
		if len(nm.Layouts) == 0 {
			return invalidf("master %s needs at least one layout", om.ID)
		}
		if len(nm.Layouts) > maxLayoutsPerMaster && len(nm.Layouts) > len(om.Layouts) {
			return tooLargef("more than %d layouts in a master", maxLayoutsPerMaster)
		}
		lst := md.root.child(nsP, "sldLayoutIdLst")
		if lst == nil {
			return unsupportedf("master %s has no layout list", om.ID)
		}
		entryOf := map[string]*node{} // part -> p:sldLayoutId
		ridOf := map[string]string{}
		for _, rl := range rels {
			if relKind(rl.Type) == relSlideLayout {
				if t, ok := opc.ResolveTarget(om.ID, rl); ok {
					ridOf[strings.ToLower(t)] = rl.ID
				}
			}
		}
		for _, e := range lst.childrenNamed(nsP, "sldLayoutId") {
			for _, rl := range rels {
				if rl.ID == e.rattr("id") && relKind(rl.Type) == relSlideLayout {
					if t, ok := opc.ResolveTarget(om.ID, rl); ok {
						entryOf[t] = e
					}
				}
			}
		}
		listed := map[string]bool{}
		for _, nl := range nm.Layouts {
			if listed[nl.ID] {
				return invalidf("layout %q is listed twice", nl.ID)
			}
			listed[nl.ID] = true
		}
		// deletions
		for _, ol := range om.Layouts {
			if listed[ol.ID] {
				continue
			}
			if n := use[ol.ID]; n > 0 {
				return invalidf("layout %q (%s) is used by %d slide(s): change their layout first", ol.Name, ol.ID, n)
			}
			if e := entryOf[ol.ID]; e != nil {
				lst.removeKid(e)
				delete(entryOf, ol.ID)
			}
			kept := rels[:0:0]
			for _, rl := range rels {
				if t, ok := opc.ResolveTarget(om.ID, rl); ok && relKind(rl.Type) == relSlideLayout && strings.EqualFold(t, ol.ID) {
					continue
				}
				kept = append(kept, rl)
			}
			rels = kept
			masterDirty, relsDirty = true, true
		}
		var order []*node
		for _, nl := range nm.Layouts {
			if _, ok := origLayouts[nl.ID]; ok {
				if e := entryOf[nl.ID]; e != nil {
					order = append(order, e)
					parts[nl.ID] = nl.ID
					continue
				}
				return invalidf("layout %q is not in the list of master %s", nl.ID, om.ID)
			}
			part, err := s.newLayoutPart(om, nl, origLayouts)
			if err != nil {
				return err
			}
			rid := relID(rels)
			rels = append(rels, opc.Relationship{ID: rid, Type: relLayoutType, Target: relPath(om.ID, part)})
			id, err := s.freeSldID()
			if err != nil {
				return err
			}
			e := newElem("p", "sldLayoutId", "id", strconv.FormatInt(id, 10))
			e.attrs = append(e.attrs, attr{prefix: "r", local: "id", value: rid})
			order = append(order, e)
			parts[nl.ID] = part
			s.newLayouts[nl.ID] = part
			s.layoutParts[part] = true
			created = append(created, nl.ID)
			relsDirty, masterDirty = true, true
		}
		oldOrder := lst.childrenNamed(nsP, "sldLayoutId")
		if !sameNodes(oldOrder, order) {
			masterDirty = true
		}
		lst.kids = nil
		lst.add(order...)
	}

	// the master part itself
	if ch.bg || ch.tree || ch.styles {
		pc, tree, ids, err := s.newPartCtx(om.ID, md.root, md.th, rels)
		if err != nil {
			return err
		}
		if ch.bg {
			if err := pc.patchBackground(md.root.child(nsP, "cSld"), om.Background, nm.Background); err != nil {
				return err
			}
		}
		if ch.tree {
			if len(nm.Tree) > maxPartShapes {
				return tooLargef("more than %d shapes in a master", maxPartShapes)
			}
			if _, err := checkPlaceholders(om.Tree, nm.Tree, true); err != nil {
				return err
			}
			if err := s.patchTree(pc, tree, ids, om.Tree, nm.Tree); err != nil {
				return err
			}
		}
		if ch.styles {
			if err := pc.patchTextStyles(md.root, om.TextStyles, nm.TextStyles); err != nil {
				return err
			}
		}
		if pc.relsDirty {
			rels, relsDirty = pc.rels, true
		}
		md.phs = phShapes(tree)
		masterDirty = true
	}
	if masterDirty {
		for _, p := range []string{"a", "p", "r"} {
			md.root.ensureNS(p, prefixSpace[p])
		}
		if err := s.pkg.SetPart(om.ID, "", md.root.bytes()); err != nil {
			return fromOPC(err)
		}
	}
	if relsDirty {
		if err := s.pkg.SetRels(om.ID, rels); err != nil {
			return fromOPC(err)
		}
	}

	// the layouts
	for _, nl := range nm.Layouts {
		part := parts[nl.ID]
		if part == "" {
			continue
		}
		var ol Layout
		isNew := false
		for _, c := range created {
			if c == nl.ID {
				isNew = true
			}
		}
		if isNew {
			ld, err := s.r.layout(part)
			if err != nil {
				return err
			}
			ol = s.r.layoutModel(ld)
			if nl.Name == "" {
				nl.Name = ol.Name // a copy without a name keeps the one of its source
			}
		} else {
			ol = origLayouts[nl.ID]
		}
		lc := diffLayout(ol, nl)
		if !lc.any() {
			continue
		}
		if ol.ReadOnly != "" {
			return readOnlyf("layout %s: %s", ol.ID, ol.ReadOnly)
		}
		if err := s.editLayout(part, ol, nl, lc); err != nil {
			return err
		}
	}
	return nil
}

func sameNodes(a, b []*node) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// newLayoutPart creates the part of a layout the file does not have: a copy of DuplicateOf, or one
// that an earlier save of the session deleted and that comes back (the frontend's undo).
func (s *saver) newLayoutPart(om Master, nl Layout, origLayouts map[string]Layout) (string, error) {
	if err := checkLayoutName(nl.Name); err != nil {
		return "", err
	}
	if s.d.ld.parts[nl.ID] || (nl.DuplicateOf != "" && s.d.grave.parts[strings.ToLower(nl.ID)] != nil) {
		return "", invalidf("the id %q of the new layout is a part of the file", nl.ID)
	}
	if nl.DuplicateOf == "" {
		key := strings.ToLower(nl.ID)
		if s.d.grave.parts[key] != nil && strings.Contains(key, "slidelayout") && s.stage.memo[key] == "" {
			part, err := s.restorePart(nl.ID)
			if err != nil {
				return "", err
			}
			if ct := s.pkg.ContentType(part); !strings.Contains(ct, "slideLayout") {
				return "", invalidf("%q is not a layout", nl.ID)
			}
			return part, nil
		}
		return "", invalidf("layout %q is new and names no layout to start from (duplicateOf)", nl.ID)
	}
	if _, ok := origLayouts[nl.DuplicateOf]; !ok {
		return "", invalidf("layout %q: %q is not a layout of master %s", nl.ID, nl.DuplicateOf, om.ID)
	}
	dst := s.freeLayoutPart()
	if err := s.clonePart(nl.DuplicateOf, dst, map[string]string{strings.ToLower(nl.DuplicateOf): dst}); err != nil {
		return "", err
	}
	return dst, nil
}

// freeLayoutPart is a layout part name the package does not have and no deleted layout could come back to.
func (s *saver) freeLayoutPart() string {
	for n := 1; ; n++ {
		name := "ppt/slideLayouts/slideLayout" + strconv.Itoa(n) + ".xml"
		if s.pkg.Has(name) || s.d.grave.parts[strings.ToLower(name)] != nil {
			continue
		}
		return name
	}
}

// freeSldID returns an id for a new p:sldLayoutId: from 2^31 up, used by no master or layout of the
// presentation.
func (s *saver) freeSldID() (int64, error) {
	if s.sldIDs == nil {
		s.sldIDs = map[int64]bool{}
		for _, m := range s.pres.root.child(nsP, "sldMasterIdLst").childrenNamed(nsP, "sldMasterId") {
			if id, ok := intAttr(m, "id"); ok {
				s.sldIDs[id] = true
			}
		}
		for _, mp := range s.pres.masterParts {
			md, err := s.r.master(mp)
			if err != nil {
				return 0, err
			}
			for _, e := range md.root.child(nsP, "sldLayoutIdLst").childrenNamed(nsP, "sldLayoutId") {
				if id, ok := intAttr(e, "id"); ok {
					s.sldIDs[id] = true
				}
			}
		}
	}
	max := minSldID - 1
	for id := range s.sldIDs {
		if id > max {
			max = id
		}
	}
	id := max + 1
	for s.sldIDs[id] && id <= maxSldID {
		id++
	}
	if id > maxSldID {
		// the top is taken: look for a gap
		for id = minSldID; s.sldIDs[id]; id++ {
			if id > maxSldID {
				return 0, tooLargef("layout ids exhausted")
			}
		}
	}
	s.sldIDs[id] = true
	return id, nil
}

// editLayout applies the changes of one layout to its part.
func (s *saver) editLayout(part string, ol, nl Layout, lc layoutChange) error {
	ld, err := s.r.layout(part)
	if err != nil {
		return err
	}
	rels, err := s.pkg.Rels(part)
	if err != nil {
		return fromOPC(err)
	}
	pc, tree, ids, err := s.newPartCtx(part, ld.root, ld.master.th, rels)
	if err != nil {
		return err
	}
	cSld := ld.root.child(nsP, "cSld")
	if lc.name {
		if err := checkLayoutName(nl.Name); err != nil {
			return err
		}
		if nl.Name == "" {
			cSld.delAttr("name")
		} else {
			cSld.setAttr("name", nl.Name)
		}
	}
	if lc.show {
		if nl.ShowMasterShapes {
			ld.root.delAttr("showMasterSp")
		} else {
			ld.root.setAttr("showMasterSp", "0")
		}
	}
	if lc.bg {
		if err := pc.patchBackground(cSld, ol.Background, nl.Background); err != nil {
			return err
		}
	}
	if lc.tree {
		if len(nl.Tree) > maxPartShapes {
			return tooLargef("more than %d shapes in a layout", maxPartShapes)
		}
		n, err := checkPlaceholders(ol.Tree, nl.Tree, false)
		if err != nil {
			return err
		}
		if n > maxPlaceholders {
			return tooLargef("more than %d placeholders in a layout", maxPlaceholders)
		}
		if err := s.patchTree(pc, tree, ids, ol.Tree, nl.Tree); err != nil {
			return err
		}
	}
	ld.phs = phShapes(tree)
	for _, p := range []string{"a", "p", "r"} {
		ld.root.ensureNS(p, prefixSpace[p])
	}
	if err := s.pkg.SetPart(part, "", ld.root.bytes()); err != nil {
		return fromOPC(err)
	}
	if pc.relsDirty {
		if err := s.pkg.SetRels(part, pc.rels); err != nil {
			return fromOPC(err)
		}
	}
	return nil
}

// patchBackground writes the background of a cSld: a nil one removes it, "other" leaves it.
func (pc *patchCtx) patchBackground(cSld *node, o, n *Fill) error {
	if same(o, n) {
		return nil
	}
	var bg *node
	if n != nil && n.Type != "other" {
		fn, err := pc.fillNode(n)
		if err != nil {
			return err
		}
		if fn != nil {
			bg = newElem("p", "bg").add(newElem("p", "bgPr").add(fn, newElem("a", "effectLst")))
		}
	}
	if n == nil || bg != nil {
		cSld.setChild(bg, []string{"bg"}, orderCSld)
	}
	return nil
}

// patchTextStyles writes the levels of p:txStyles that changed.
func (pc *patchCtx) patchTextStyles(root *node, o, n *TextStyles) error {
	if o == nil {
		o = &TextStyles{}
	}
	ts := root.child(nsP, "txStyles")
	for _, st := range []struct {
		name string
		o, n [9]TextLevel
	}{{"titleStyle", o.Title, n.Title}, {"bodyStyle", o.Body, n.Body}, {"otherStyle", o.Other, n.Other}} {
		if same(st.o, st.n) {
			continue
		}
		if ts == nil {
			ts = newElem("p", "txStyles")
			root.insertOrdered(ts, orderMaster)
		}
		style := ts.child(nsP, st.name)
		if style == nil {
			style = newElem("p", st.name)
			ts.insertOrdered(style, orderTxStyles)
		}
		for i := 0; i < 9; i++ {
			if same(st.o[i], st.n[i]) {
				continue
			}
			name := "lvl" + strconv.Itoa(i+1) + "pPr"
			lvl := style.child(nsA, name)
			if lvl == nil {
				if same(TextLevel{}, st.n[i]) {
					continue
				}
				lvl = newElem("a", name)
				style.insertOrdered(lvl, orderLstStyle)
			}
			if err := pc.patchLevel(lvl, st.o[i], st.n[i]); err != nil {
				return err
			}
		}
	}
	return nil
}

// patchLevel writes the fields of a text level that changed into a:lvlNpPr and its a:defRPr, keeping
// the attributes and children the model does not carry (tab size, bullet font, east-Asian fonts...).
func (pc *patchCtx) patchLevel(lvl *node, o, n TextLevel) error {
	if n.Align != o.Align {
		switch {
		case n.Align == "":
			lvl.delAttr("algn")
		case alignValues[n.Align]:
			lvl.setAttr("algn", n.Align)
		default:
			return invalidf("unknown alignment %q", n.Align)
		}
	}
	for _, f := range []struct {
		name   string
		n, o   *int64
		lo, hi int64
	}{{"marL", n.MarL, o.MarL, 0, 51206400}, {"indent", n.Indent, o.Indent, -51206400, 51206400}} {
		if (f.n == nil) != (f.o == nil) || (f.n != nil && *f.n != *f.o) {
			switch {
			case f.n == nil:
				lvl.delAttr(f.name)
			case *f.n < f.lo || *f.n > f.hi:
				return invalidf("%s %d out of range", f.name, *f.n)
			default:
				lvl.setAttr(f.name, strconv.FormatInt(*f.n, 10))
			}
		}
	}
	if !same(n.Bullet, o.Bullet) {
		var b *node
		if n.Bullet != nil {
			switch n.Bullet.Type {
			case "none":
				b = newElem("a", "buNone")
			case "char":
				b = newElem("a", "buChar", "char", cleanText(n.Bullet.Char))
			case "auto":
				b = newElem("a", "buAutoNum", "type", cleanText(n.Bullet.Auto))
			default:
				return invalidf("unknown bullet type %q", n.Bullet.Type)
			}
		}
		lvl.setChild(b, bulletKids, orderPPr)
	}
	for _, sp := range []struct {
		name string
		n, o *Spacing
	}{{"lnSpc", n.LineSpacing, o.LineSpacing}, {"spcBef", n.SpaceBefore, o.SpaceBefore}, {"spcAft", n.SpaceAfter, o.SpaceAfter}} {
		if same(sp.n, sp.o) {
			continue
		}
		var e *node
		if sp.n != nil {
			var err error
			if e, err = spacingNode(sp.name, sp.n); err != nil {
				return err
			}
		}
		lvl.setChild(e, []string{sp.name}, orderPPr)
	}
	if n.Size == o.Size && ptrEq(n.Bold, o.Bold) && ptrEq(n.Italic, o.Italic) && same(n.Color, o.Color) && n.Font == o.Font {
		return nil
	}
	d := lvl.child(nsA, "defRPr")
	if d == nil {
		d = newElem("a", "defRPr")
		lvl.insertOrdered(d, orderPPr)
	}
	if n.Size != o.Size {
		switch {
		case n.Size <= 0:
			d.delAttr("sz")
		case n.Size > 400000:
			return invalidf("font size %d out of range", n.Size)
		default:
			d.setAttr("sz", strconv.Itoa(n.Size))
		}
	}
	for _, f := range []struct {
		name string
		n, o *bool
	}{{"b", n.Bold, o.Bold}, {"i", n.Italic, o.Italic}} {
		if !ptrEq(f.n, f.o) {
			if f.n == nil {
				d.delAttr(f.name)
			} else {
				d.setAttr(f.name, onOff(*f.n))
			}
		}
	}
	if !same(n.Color, o.Color) {
		if n.Color == nil {
			d.setChild(nil, fillNames, orderRPr)
		} else {
			c, err := pc.colorNode(n.Color)
			if err != nil {
				return err
			}
			d.setChild(newElem("a", "solidFill").add(c), fillNames, orderRPr)
		}
	}
	if n.Font != o.Font {
		if n.Font == "" {
			d.setChild(nil, []string{"latin"}, orderRPr)
		} else {
			d.setChild(newElem("a", "latin", "typeface", cleanText(n.Font)), []string{"latin"}, orderRPr)
		}
	}
	return nil
}
