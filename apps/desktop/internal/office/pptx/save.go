package pptx

import (
	"sort"
	"strconv"
	"strings"

	"clarae/apps/desktop/internal/office/opc"
)

const (
	relNotesMasterType = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/notesMaster"
	relNotesSlideType  = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/notesSlide"
	relSlideType       = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide"
	relLayoutType      = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideLayout"
	relThemeType       = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme"

	ctSlide       = "application/vnd.openxmlformats-officedocument.presentationml.slide+xml"
	ctNotesSlide  = "application/vnd.openxmlformats-officedocument.presentationml.notesSlide+xml"
	ctNotesMaster = "application/vnd.openxmlformats-officedocument.presentationml.notesMaster+xml"
	ctTheme       = "application/vnd.openxmlformats-officedocument.theme+xml"

	maxCloneParts = 400
)

var orderPres = []string{"sldMasterIdLst", "notesMasterIdLst", "handoutMasterIdLst", "sldIdLst", "sldSz", "notesSz"}

// saver is one run of Save: a fresh package opened from the bytes the session was opened from, and
// the edits applied to it.
type saver struct {
	d         *Doc
	pkg       *opc.Package
	r         *reader
	pres      *presInfo
	presDirty bool
	relsDirty bool
	cloned    int
	stage     *graveStage
	cmt       *commentState // comment authors and ids, loaded when a slide's comments change
	added     int64         // bytes of media files this save embeds (the size limit of the presentation)

	newLayouts  map[string]string // model id of a layout this save creates or restores -> its part
	layoutParts map[string]bool   // the parts of those layouts
	sldIDs      map[int64]bool    // the p:sldMasterId and p:sldLayoutId values of the file, loaded when a layout is added
}

// Save writes the presentation described by nw and returns its bytes and the id of each slide in the
// file it wrote (new slides get theirs). Slides whose model did not change are copied byte for byte;
// the others are patched in place, keeping what the model does not carry. The session then
// continues from the file it wrote.
func (d *Doc) Save(nw Deck) ([]byte, []string, error) {
	out, dk, err := d.SaveDeck(nw)
	if err != nil {
		return nil, nil, err
	}
	ids := make([]string, len(dk.Slides))
	for i, sl := range dk.Slides {
		ids[i] = sl.ID
	}
	return out, ids, nil
}

// SaveDeck is Save returning the deck read back from the file it wrote instead of the slide ids:
// the ids of slides and shapes in it (shape ids are written into the file of every patched slide, so
// they are the ones the next save expects) are what the frontend adopts.
func (d *Doc) SaveDeck(nw Deck) ([]byte, Deck, error) {
	out, dk, err := d.save(nw)
	if err != nil {
		return nil, Deck{}, err
	}
	return out, dk, nil
}

func (d *Doc) save(nw Deck) ([]byte, Deck, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.ld == nil || d.closed {
		return nil, Deck{}, invalidf("the presentation is closed")
	}
	if d.ld.readOnly {
		return nil, Deck{}, readOnlyf("%s", d.ld.reason)
	}
	if len(nw.Slides) > maxSlides {
		return nil, Deck{}, tooLargef("more than %d slides", maxSlides)
	}
	seen := map[string]bool{}
	for _, s := range nw.Slides {
		if s.ID != "" {
			if seen[s.ID] {
				return nil, Deck{}, invalidf("slide %q is listed twice", s.ID)
			}
			seen[s.ID] = true
		}
	}
	pkg, err := opc.Open(d.orig, opc.DefaultLimits())
	if err != nil {
		return nil, Deck{}, fromOPC(err)
	}
	pres, err := readPres(pkg)
	if err != nil {
		return nil, Deck{}, err
	}
	r := &reader{pkg: pkg, pres: pres, masters: map[string]*masterData{}, layouts: map[string]*layoutData{}}
	if len(pres.masterParts) == 0 {
		return nil, Deck{}, invalidf("the presentation has no slide master")
	}
	m0, err := r.master(pres.masterParts[0])
	if err != nil {
		return nil, Deck{}, err
	}
	r.defaults = m0.th.readLstStyle(pres.root.child(nsP, "defaultTextStyle"))
	s := &saver{d: d, pkg: pkg, r: r, pres: pres, stage: newStage(), newLayouts: map[string]string{}, layoutParts: map[string]bool{}}
	before := reachable(pkg)
	if err := s.apply(nw); err != nil {
		return nil, Deck{}, err
	}
	if err := s.flushComments(); err != nil {
		return nil, Deck{}, err
	}
	after := reachable(pkg)
	var gone []string
	for n := range before {
		if _, ok := after[n]; !ok {
			gone = append(gone, n)
		}
	}
	sort.Strings(gone)
	s.captureGone(gone, before)
	for _, n := range gone {
		pkg.DeletePart(n)
	}
	if err := pkg.Check(); err != nil {
		return nil, Deck{}, fromOPC(err)
	}
	out, err := pkg.Bytes()
	if err != nil {
		return nil, Deck{}, fromOPC(err)
	}
	pkg2, ld2, err := load(out)
	if err != nil {
		return nil, Deck{}, err // the engine wrote something it cannot read: nothing is returned
	}
	if len(ld2.deck.Slides) != len(nw.Slides) {
		return nil, Deck{}, invalidf("internal: the saved file has %d slides, want %d", len(ld2.deck.Slides), len(nw.Slides))
	}
	d.orig, d.pkg, d.ld = out, pkg2, ld2
	d.grave.commit(s.stage)
	return out, ld2.deck, nil
}

// reachable lists the parts (lower case name -> name)  that the package's relationships lead to.
func reachable(pkg *opc.Package) map[string]string {
	seen := map[string]string{}
	queue := []string{""}
	for len(queue) > 0 {
		src := queue[0]
		queue = queue[1:]
		rels, err := pkg.Rels(src)
		if err != nil {
			continue
		}
		for _, rl := range rels {
			t, ok := opc.ResolveTarget(src, rl)
			if !ok || !pkg.Has(t) {
				continue
			}
			k := strings.ToLower(t)
			if _, ok := seen[k]; !ok {
				seen[k] = t
				queue = append(queue, t)
			}
		}
	}
	return seen
}

type finalSlide struct {
	node  *node // the p:sldId element
	sldID int64
	old   int // index in the original list, -1 for a new slide
	part  string
}

func (s *saver) apply(nw Deck) error {
	if err := s.applyMasters(nw); err != nil {
		return err
	}
	pres := s.pres
	byID := map[string]int{}
	for i, ref := range pres.slides {
		byID[slideID(ref.part, ref.id)] = i
	}
	usedSld := map[int64]bool{}
	maxSld := int64(255)
	for _, ref := range pres.slides {
		usedSld[ref.id] = true
		if ref.id > maxSld {
			maxSld = ref.id
		}
	}
	for _, gs := range s.d.grave.slides {
		if gs.sldID > maxSld {
			maxSld = gs.sldID // a slide that may come back keeps its number
		}
	}
	var final []finalSlide
	kept := map[int]bool{}
	changedList := len(nw.Slides) != len(pres.slides)
	for i, sl := range nw.Slides {
		idx, existing := byID[sl.ID]
		if existing {
			ref := pres.slides[idx]
			kept[idx] = true
			if idx != i {
				changedList = true
			}
			if sl.hash() != s.d.ld.hashes[sl.ID] {
				if err := s.editSlide(ref.part, ref.id, sl); err != nil {
					return err
				}
			}
			final = append(final, finalSlide{node: ref.node, sldID: ref.id, old: idx, part: ref.part})
			continue
		}
		changedList = true
		var part string
		var err error
		sldNo := int64(0)
		if gs, ok := s.d.grave.slides[sl.ID]; ok && sl.DuplicateOf == "" && s.d.grave.parts[strings.ToLower(gs.part)] != nil {
			// a slide deleted earlier in the session returns (undo): its parts come back, then the model is applied
			if part, err = s.restoreSlide(sl.ID); err != nil {
				return err
			}
			if !usedSld[gs.sldID] {
				sldNo = gs.sldID
			}
		} else if part, err = s.newSlide(sl); err != nil {
			return err
		}
		if sldNo == 0 {
			maxSld++
			if maxSld > 2147483647 {
				return tooLargef("slide ids exhausted")
			}
			sldNo = maxSld
			for usedSld[sldNo] {
				sldNo++
			}
		}
		usedSld[sldNo] = true
		rid := relID(pres.rels)
		pres.rels = append(pres.rels, opc.Relationship{ID: rid, Type: relSlideType, Target: relPath(pres.main, part)})
		s.relsDirty = true
		n := newElem("p", "sldId", "id", strconv.FormatInt(sldNo, 10))
		n.attrs = append(n.attrs, attr{prefix: "r", local: "id", value: rid})
		pres.root.ensureNS("r", nsR)
		final = append(final, finalSlide{node: n, sldID: sldNo, old: -1, part: part})
		if err := s.editSlide(part, sldNo, sl); err != nil {
			return err
		}
	}
	if !changedList && !s.presDirty && !s.relsDirty {
		return nil
	}
	removedRID := map[string]bool{}
	removedSld := map[int64]bool{}
	for i, ref := range pres.slides {
		if !kept[i] {
			removedRID[ref.rid] = true
			removedSld[ref.id] = true
			s.stage.dropped = append(s.stage.dropped, slideDrop{id: slideID(ref.part, ref.id), slide: graveSlide{part: ref.part, sldID: ref.id}})
		}
	}
	if changedList {
		lst := pres.root.child(nsP, "sldIdLst")
		if lst == nil {
			lst = newElem("p", "sldIdLst")
			pres.root.insertOrdered(lst, orderPres)
		}
		lst.kids = nil
		for _, f := range final {
			lst.add(f.node)
		}
		if len(removedRID) > 0 {
			gone := map[string]bool{}
			for i, ref := range pres.slides {
				if !kept[i] {
					gone[strings.ToLower(ref.part)] = true
				}
			}
			if err := s.dropSlideLinks(final, gone); err != nil {
				return err
			}
			rels := pres.rels[:0:0]
			for _, rl := range pres.rels {
				if !removedRID[rl.ID] {
					rels = append(rels, rl)
				}
			}
			pres.rels = rels
			s.relsDirty = true
			dropCustShows(pres.root, removedRID)
		}
		fixSections(pres.root, final)
		s.presDirty = true
	}
	if s.presDirty {
		if err := s.pkg.SetPart(pres.main, "", pres.root.bytes()); err != nil {
			return fromOPC(err)
		}
	}
	if s.relsDirty {
		if err := s.pkg.SetRels(pres.main, pres.rels); err != nil {
			return fromOPC(err)
		}
	}
	return nil
}

// dropSlideLinks removes, from the slides that stay, the relationships that lead to a deleted slide
// (slide-jump hyperlinks) and the hyperlink elements that used them, keeping the text they were on,
// as PowerPoint does. Without it the deleted slide would stay reachable through them.
func (s *saver) dropSlideLinks(final []finalSlide, gone map[string]bool) error {
	for _, f := range final {
		rels, err := s.pkg.Rels(f.part)
		if err != nil {
			return fromOPC(err)
		}
		dropped := map[string]bool{}
		keep := make([]opc.Relationship, 0, len(rels))
		for _, rl := range rels {
			if t, ok := opc.ResolveTarget(f.part, rl); ok && relKind(rl.Type) == "slide" && gone[strings.ToLower(t)] {
				dropped[rl.ID] = true
				continue
			}
			keep = append(keep, rl)
		}
		if len(dropped) == 0 {
			continue
		}
		data, err := s.pkg.ReadPart(f.part)
		if err != nil {
			return fromOPC(err)
		}
		root, err := parseXML(data)
		if err != nil {
			return err
		}
		stripLinks(root, dropped)
		if err := s.pkg.SetPart(f.part, "", root.bytes()); err != nil {
			return fromOPC(err)
		}
		if err := s.pkg.SetRels(f.part, keep); err != nil {
			return fromOPC(err)
		}
	}
	return nil
}

// stripLinks removes the hyperlink elements (a:hlinkClick, a:hlinkHover) that use one of the
// relationship ids.
func stripLinks(n *node, rids map[string]bool) {
	if n.kind != kElem {
		return
	}
	kids := n.kids[:0:0]
	for _, k := range n.kids {
		if k.kind == kElem && k.space == nsA && (k.local == "hlinkClick" || k.local == "hlinkHover") && rids[k.rattr("id")] {
			continue
		}
		stripLinks(k, rids)
		kids = append(kids, k)
	}
	n.kids = kids
}

func relID(rels []opc.Relationship) string {
	taken := map[string]bool{}
	for _, r := range rels {
		taken[r.ID] = true
	}
	for n := 1; ; n++ {
		if id := "rId" + strconv.Itoa(n); !taken[id] {
			return id
		}
	}
}

func dropCustShows(root *node, gone map[string]bool) {
	lst := root.child(nsP, "custShowLst")
	if lst == nil {
		return
	}
	var shows []*node
	for _, cs := range lst.childrenNamed(nsP, "custShow") {
		sl := cs.child(nsP, "sldLst")
		if sl != nil {
			var keep []*node
			for _, e := range sl.childrenNamed(nsP, "sld") {
				if !gone[e.rattr("id")] {
					keep = append(keep, e)
				}
			}
			sl.kids = keep
			if len(keep) == 0 {
				continue
			}
		}
		shows = append(shows, cs)
	}
	if len(shows) == 0 {
		root.removeKid(lst)
		return
	}
	lst.kids = shows
}

// fixSections keeps the section list (p14:sectionLst) of the presentation consistent with the new
// slide order: a slide that did not move keeps its section, a moved or new one joins the section of
// the slide before it. Sections stay contiguous, and no slide is left out or listed twice.
func fixSections(root *node, final []finalSlide) {
	var lst *node
	for _, ext := range root.child(nsP, "extLst").childrenNamed(nsP, "ext") {
		for _, k := range ext.elems() {
			if k.local == "sectionLst" {
				lst = k
			}
		}
	}
	if lst == nil {
		return
	}
	secs := lst.childrenNamed(lst.space, "section")
	if len(secs) == 0 {
		return
	}
	secOf := map[string]int{}
	for i, sec := range secs {
		for _, e := range sec.child(sec.space, "sldIdLst").childrenNamed(sec.space, "sldId") {
			if id, ok := e.attr("id"); ok {
				secOf[id] = i
			}
		}
	}
	// the slides that did not move: the longest increasing run of old positions
	var olds []int
	var pos []int
	for i, f := range final {
		if f.old >= 0 {
			olds = append(olds, f.old)
			pos = append(pos, i)
		}
	}
	stable := map[int]bool{}
	for _, k := range lis(olds) {
		stable[pos[k]] = true
	}
	assigned := make([]int, len(final))
	prev := 0
	for i, f := range final {
		sec := prev
		if stable[i] {
			if v, ok := secOf[strconv.FormatInt(f.sldID, 10)]; ok {
				sec = v
			}
		}
		if sec < prev {
			sec = prev
		}
		assigned[i] = sec
		prev = sec
	}
	per := make([][]int64, len(secs))
	for i, f := range final {
		per[assigned[i]] = append(per[assigned[i]], f.sldID)
	}
	for i, sec := range secs {
		l := sec.child(sec.space, "sldIdLst")
		if l == nil {
			if len(per[i]) == 0 {
				continue
			}
			l = &node{kind: kElem, space: sec.space, prefix: sec.prefix, local: "sldIdLst"}
			sec.add(l)
		}
		l.kids = nil
		for _, id := range per[i] {
			l.add(&node{kind: kElem, space: l.space, prefix: l.prefix, local: "sldId", attrs: []attr{{local: "id", value: strconv.FormatInt(id, 10)}}})
		}
	}
}

// lis returns the indexes of a longest strictly increasing subsequence of a.
func lis(a []int) []int {
	if len(a) == 0 {
		return nil
	}
	tails := []int{} // index in a of the smallest tail of an increasing run of each length
	parent := make([]int, len(a))
	for i, v := range a {
		j := sort.Search(len(tails), func(k int) bool { return a[tails[k]] >= v })
		if j > 0 {
			parent[i] = tails[j-1]
		} else {
			parent[i] = -1
		}
		if j == len(tails) {
			tails = append(tails, i)
		} else {
			tails[j] = i
		}
	}
	out := make([]int, len(tails))
	k := tails[len(tails)-1]
	for i := len(tails) - 1; i >= 0; i-- {
		out[i] = k
		k = parent[k]
	}
	return out
}

// freeSlidePart is a slide part name the package does not have and no deleted slide could come back to.
func (s *saver) freeSlidePart() string {
	for n := 1; ; n++ {
		name := "ppt/slides/slide" + strconv.Itoa(n) + ".xml"
		if s.pkg.Has(name) {
			continue
		}
		if s.d.grave.parts[strings.ToLower(name)] != nil {
			continue
		}
		return name
	}
}

func nextPart(pkg *opc.Package, format string) string {
	for n := 1; ; n++ {
		name := strings.Replace(format, "%d", strconv.Itoa(n), 1)
		if !pkg.Has(name) {
			return name
		}
	}
}

// newSlide creates the part of a slide the file does not have: a copy of DuplicateOf, or an empty
// slide on the layout.
func (s *saver) newSlide(sl Slide) (string, error) {
	if sl.DuplicateOf != "" {
		idx := -1
		for i, ref := range s.pres.slides {
			if slideID(ref.part, ref.id) == sl.DuplicateOf {
				idx = i
			}
		}
		if idx < 0 {
			return "", invalidf("slide to duplicate %q is not in the file", sl.DuplicateOf)
		}
		return s.cloneSlide(s.pres.slides[idx].part)
	}
	l, err := s.layout(sl.LayoutID)
	if err != nil {
		return "", err
	}
	part := s.freeSlidePart()
	if err := s.pkg.SetPart(part, ctSlide, []byte(emptySlideXML)); err != nil {
		return "", fromOPC(err)
	}
	if err := s.pkg.SetRels(part, []opc.Relationship{{ID: "rId1", Type: relLayoutType, Target: relPath(part, l.part)}}); err != nil {
		return "", fromOPC(err)
	}
	return part, nil
}

// resolveLayout maps the model id of a layout this save creates to its part.
func (s *saver) resolveLayout(id string) string {
	if p, ok := s.newLayouts[id]; ok {
		return p
	}
	return id
}

func (s *saver) layout(id string) (*layoutData, error) {
	id = s.resolveLayout(id)
	if (!s.d.ld.parts[id] && !s.layoutParts[id]) || !strings.Contains(strings.ToLower(id), "slidelayout") {
		return nil, invalidf("unknown layout %q", id)
	}
	return s.r.layout(id)
}

const emptySlideXML = xmlDecl + `<p:sld xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"><p:cSld><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="0" cy="0"/><a:chOff x="0" y="0"/><a:chExt cx="0" cy="0"/></a:xfrm></p:grpSpPr></p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sld>`

// uniqueName returns an unused part name next to name, with the next free number.
func uniqueName(pkg *opc.Package, name string) string {
	dir, base := "", name
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		dir, base = name[:i+1], name[i+1:]
	}
	ext := ""
	if i := strings.IndexByte(base, '.'); i >= 0 {
		base, ext = base[:i], base[i:]
	}
	stem := strings.TrimRight(base, "0123456789")
	for n := 1; ; n++ {
		c := dir + stem + strconv.Itoa(n) + ext
		if !pkg.Has(c) {
			return c
		}
	}
}

// shared relationship kinds are pointed to by the copy; every other target is copied with it.
func sharedKind(k string) bool {
	switch k {
	case "slide", "slideLayout", "slideMaster", "notesMaster", "handoutMaster", "theme", "image", "hyperlink", "video", "audio", "media", "oleObject", "hdphoto", "font":
		return true
	}
	return false
}

func (s *saver) cloneSlide(src string) (string, error) {
	dst := uniqueName(s.pkg, src)
	memo := map[string]string{strings.ToLower(src): dst}
	if err := s.clonePart(src, dst, memo); err != nil {
		return "", err
	}
	return dst, nil
}

// clonePart copies a part and its relationships to dst, recursively for the targets that are not shared.
func (s *saver) clonePart(src, dst string, memo map[string]string) error {
	s.cloned++
	if s.cloned > maxCloneParts {
		return tooLargef("a slide that refers to more than %d parts cannot be duplicated", maxCloneParts)
	}
	data, err := s.pkg.ReadPart(src)
	if err != nil {
		return fromOPC(err)
	}
	if err := s.pkg.SetPart(dst, s.pkg.ContentType(src), data); err != nil {
		return fromOPC(err)
	}
	rels, err := s.pkg.Rels(src)
	if err != nil {
		return fromOPC(err)
	}
	out := make([]opc.Relationship, 0, len(rels))
	for _, rl := range rels {
		t, ok := opc.ResolveTarget(src, rl)
		if !ok || !s.pkg.Has(t) {
			out = append(out, rl)
			continue
		}
		nt, done := memo[strings.ToLower(t)]
		if !done && relKind(rl.Type) == "comments" {
			continue // a copy starts without comments: their markers name the original slide (see editComments)
		}
		if !done && sharedKind(relKind(rl.Type)) {
			out = append(out, rl)
			continue
		}
		if !done {
			nt = uniqueName(s.pkg, t)
			memo[strings.ToLower(t)] = nt
			if err := s.clonePart(t, nt, memo); err != nil {
				return err
			}
		}
		rl.Target = relPath(dst, nt)
		out = append(out, rl)
	}
	return fromOPC(s.pkg.SetRels(dst, out))
}

// editSlide applies nw to the slide part: layout, visibility, background, shapes, notes.
func (s *saver) editSlide(part string, sldID int64, nw Slide) error {
	sd, err := s.r.slideDOM(part)
	if err != nil {
		return err
	}
	orig := s.r.slideModel(sd, "")
	nw.LayoutID = s.resolveLayout(nw.LayoutID)
	pc := &patchCtx{th: sd.layout.master.th, pkg: s.pkg, part: part, root: sd.root, rels: sd.rels, used: map[int]bool{}, s: s}
	for _, id := range sd.ids {
		pc.used[id] = true
		if id > pc.nextID {
			pc.nextID = id
		}
	}
	pc.orphans = orphanRels(sd.root, sd.rels)
	orphansBefore := map[string]bool{}
	for k, v := range pc.orphans {
		orphansBefore[k] = v
	}
	writeIDs(sd.ids)
	pc.indexShapes(sd.tree, sd.ids, orig.Shapes, 0)
	idsBefore := cNvPrIDs(sd.tree)
	layout := sd.layout
	if len(nw.Shapes) == 0 && len(orig.Shapes) == 0 && nw.DuplicateOf == "" {
		nw.Shapes = placeholdersOf(sd.layout)
	}
	if err := checkIDs(nw.Shapes, pc); err != nil {
		return err
	}
	if nw.LayoutID != "" && nw.LayoutID != orig.LayoutID {
		l, err := s.layout(nw.LayoutID)
		if err != nil {
			return err
		}
		for i, rl := range pc.rels {
			if relKind(rl.Type) == relSlideLayout {
				pc.rels[i].Target = relPath(part, l.part)
				pc.relsDirty = true
				break
			}
		}
		remapPlaceholders(sd.tree, l)
		layout = l
	}
	if nw.Hidden != orig.Hidden {
		if nw.Hidden {
			sd.root.setAttr("show", "0")
		} else {
			sd.root.delAttr("show")
		}
	}
	if err := pc.patchBackground(sd.root.child(nsP, "cSld"), orig.Background, nw.Background); err != nil {
		return err
	}
	if err := pc.patchShapes(sd.tree, 0, nw.Shapes); err != nil {
		return err
	}
	if gone := goneIDs(idsBefore, cNvPrIDs(sd.tree)); len(gone) > 0 {
		dropTimingFor(sd.root, gone) // the animations of the shapes this save deleted
	}
	if nw.Reset {
		resetPlaceholders(sd.tree, layout)
	}
	if nw.Comments != nil && !same(orig.Comments, nw.Comments) {
		if err := s.editComments(pc, sd, sldID, orig.Comments, nw.Comments); err != nil {
			return err
		}
	}
	pc.dropReplacedImages()
	pc.dropNewOrphans(orphansBefore)
	for _, p := range []string{"a", "p", "r"} {
		sd.root.ensureNS(p, prefixSpace[p])
	}
	if err := s.editNotes(pc, sd, orig.Notes, nw.Notes); err != nil {
		return err
	}
	if err := s.pkg.SetPart(part, "", sd.root.bytes()); err != nil {
		return fromOPC(err)
	}
	if pc.relsDirty {
		if err := s.pkg.SetRels(part, pc.rels); err != nil {
			return fromOPC(err)
		}
	}
	return nil
}

// orphanRels are the embedded relationships of a slide no element refers to: what a deleted shape
// (chart, diagram, picture) leaves behind, so that its return can take them over again.
func orphanRels(root *node, rels []opc.Relationship) map[string]bool {
	ns := map[string]string{"r": nsR}
	for _, a := range root.attrs {
		if a.prefix == "xmlns" {
			ns[a.local] = a.value
		}
	}
	used := map[string]bool{}
	for _, id := range relIDs(root, ns, nil) {
		used[id] = true
	}
	out := map[string]bool{}
	for _, rl := range rels {
		switch relKind(rl.Type) {
		case relSlideLayout, "notesSlide", "slide", "hyperlink", "comments":
			continue
		}
		if !used[rl.ID] && !strings.EqualFold(rl.TargetMode, "External") {
			out[rl.ID] = true
		}
	}
	return out
}

func placeholdersOf(l *layoutData) []Shape {
	out := []Shape{}
	id := 1
	for _, sp := range l.phs {
		ph := phOf(sp)
		switch ph.Type {
		case "dt", "ftr", "sldNum":
			continue
		}
		id++
		out = append(out, Shape{ID: id, Kind: KindPlaceholder, Name: cNvPrOf(sp).attrOr("name", ""), Ph: ph,
			Text: &TextBody{Paragraphs: []Paragraph{{Runs: []Run{}}}}})
	}
	return out
}

// checkIDs refuses repeated shape ids and gives a fresh id to a shape that has none. The explicit
// ids are taken first, so a fresh one never collides with a later shape.
func checkIDs(shapes []Shape, pc *patchCtx) error {
	seen := map[int]bool{}
	var collect func(list []Shape, depth int) error
	collect = func(list []Shape, depth int) error {
		if depth > maxGroupDepth+8 {
			return tooLargef("shapes nested deeper than %d groups", maxGroupDepth)
		}
		for i := range list {
			sh := &list[i]
			if sh.ID > 0 {
				if seen[sh.ID] {
					return invalidf("shape id %d is used twice in a slide", sh.ID)
				}
				seen[sh.ID] = true
			}
			if err := collect(sh.Children, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	if err := collect(shapes, 0); err != nil {
		return err
	}
	for id := range seen {
		pc.used[id] = true
	}
	var assign func(list []Shape)
	assign = func(list []Shape) {
		for i := range list {
			if list[i].ID <= 0 {
				list[i].ID = pc.freshID()
			}
			assign(list[i].Children)
		}
	}
	assign(shapes)
	return nil
}

func notesBodyOf(lines []string) TextBody {
	tb := TextBody{Paragraphs: []Paragraph{}}
	for _, l := range lines {
		p := Paragraph{Runs: []Run{}}
		if l != "" {
			p.Runs = append(p.Runs, Run{Text: l})
		}
		tb.Paragraphs = append(tb.Paragraphs, p)
	}
	return tb
}

func (s *saver) editNotes(pc *patchCtx, sd *slideDOM, orig, nw []string) error {
	if same(orig, nw) {
		return nil
	}
	if sd.notesDOM != nil {
		body := notesBody(sd.notesDOM)
		if body == nil {
			if len(trimAll(nw)) == 0 {
				return nil
			}
			return unsupportedf("the notes page of %s has no body placeholder", pc.part)
		}
		tx := body.child(nsP, "txBody")
		if tx == nil {
			tx = newTxBody("p")
			body.insertOrdered(tx, orderShape)
		}
		var ot TextBody
		if tb := pc.th.readTextBody(tx); tb != nil {
			ot = *tb
		}
		if err := pc.patchBody(tx, ot, notesBodyOf(nw)); err != nil {
			return err
		}
		return fromOPC(s.pkg.SetPart(sd.notes, "", sd.notesDOM.bytes()))
	}
	if len(trimAll(nw)) == 0 {
		return nil
	}
	nm, err := s.notesMaster()
	if err != nil {
		return err
	}
	np := nextPart(s.pkg, "ppt/notesSlides/notesSlide%d.xml")
	root, err := parseXML([]byte(emptyNotesXML))
	if err != nil {
		return err
	}
	tx := notesBody(root).child(nsP, "txBody")
	if err := pc.patchBody(tx, TextBody{Paragraphs: []Paragraph{{}}}, notesBodyOf(nw)); err != nil {
		return err
	}
	if err := s.pkg.SetPart(np, ctNotesSlide, root.bytes()); err != nil {
		return fromOPC(err)
	}
	if err := s.pkg.SetRels(np, []opc.Relationship{
		{ID: "rId1", Type: relNotesMasterType, Target: relPath(np, nm)},
		{ID: "rId2", Type: relSlideType, Target: relPath(np, pc.part)},
	}); err != nil {
		return fromOPC(err)
	}
	pc.addRel(relNotesSlideType, relPath(pc.part, np))
	return nil
}

func trimAll(in []string) []string {
	var out []string
	for _, l := range in {
		if strings.TrimSpace(l) != "" {
			out = append(out, l)
		}
	}
	return out
}

const emptyNotesXML = xmlDecl + `<p:notes xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"><p:cSld><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="0" cy="0"/><a:chOff x="0" y="0"/><a:chExt cx="0" cy="0"/></a:xfrm></p:grpSpPr><p:sp><p:nvSpPr><p:cNvPr id="2" name="Slide Image Placeholder 1"/><p:cNvSpPr><a:spLocks noGrp="1" noRot="1" noChangeAspect="1"/></p:cNvSpPr><p:nvPr><p:ph type="sldImg"/></p:nvPr></p:nvSpPr><p:spPr/></p:sp><p:sp><p:nvSpPr><p:cNvPr id="3" name="Notes Placeholder 2"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph type="body" idx="1"/></p:nvPr></p:nvSpPr><p:spPr/><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:endParaRPr lang="en-US"/></a:p></p:txBody></p:sp></p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:notes>`

const notesMasterXML = xmlDecl + `<p:notesMaster xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"><p:cSld><p:bg><p:bgRef idx="1001"><a:schemeClr val="bg1"/></p:bgRef></p:bg><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="0" cy="0"/><a:chOff x="0" y="0"/><a:chExt cx="0" cy="0"/></a:xfrm></p:grpSpPr><p:sp><p:nvSpPr><p:cNvPr id="2" name="Slide Image Placeholder 1"/><p:cNvSpPr><a:spLocks noGrp="1" noRot="1" noChangeAspect="1"/></p:cNvSpPr><p:nvPr><p:ph type="sldImg" idx="2"/></p:nvPr></p:nvSpPr><p:spPr><a:xfrm><a:off x="685800" y="1143000"/><a:ext cx="5486400" cy="3086100"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:noFill/><a:ln w="12700"><a:solidFill><a:prstClr val="black"/></a:solidFill></a:ln></p:spPr></p:sp><p:sp><p:nvSpPr><p:cNvPr id="3" name="Notes Placeholder 2"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph type="body" sz="quarter" idx="3"/></p:nvPr></p:nvSpPr><p:spPr><a:xfrm><a:off x="685800" y="4400550"/><a:ext cx="5486400" cy="3600450"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr><p:txBody><a:bodyPr vert="horz" lIns="91440" tIns="45720" rIns="91440" bIns="45720" rtlCol="0"/><a:lstStyle/><a:p><a:pPr lvl="0"/><a:r><a:rPr lang="en-US"/><a:t>Click to edit Master text styles</a:t></a:r></a:p></p:txBody></p:sp></p:spTree></p:cSld><p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/><p:notesStyle><a:lvl1pPr marL="0" algn="l" defTabSz="914400" rtl="0" eaLnBrk="1" latinLnBrk="0" hangingPunct="1"><a:defRPr sz="1200" kern="1200"><a:solidFill><a:schemeClr val="tx1"/></a:solidFill><a:latin typeface="+mn-lt"/><a:ea typeface="+mn-ea"/><a:cs typeface="+mn-cs"/></a:defRPr></a:lvl1pPr></p:notesStyle></p:notesMaster>`

// notesMaster returns the notes master of the presentation, creating a minimal one (with its own
// copy of the theme) if the file has none.
func (s *saver) notesMaster() (string, error) {
	if t, ok := relTarget(s.pkg, s.pres.main, s.pres.rels, relNotesMaster); ok {
		return t, nil
	}
	nm := nextPart(s.pkg, "ppt/notesMasters/notesMaster%d.xml")
	if err := s.pkg.SetPart(nm, ctNotesMaster, []byte(notesMasterXML)); err != nil {
		return "", fromOPC(err)
	}
	m0 := s.r.masters[s.pres.masterParts[0]]
	mrels, err := s.pkg.Rels(m0.part)
	if err != nil {
		return "", fromOPC(err)
	}
	tp, ok := relTarget(s.pkg, m0.part, mrels, relTheme)
	if !ok {
		return "", invalidf("the slide master has no theme")
	}
	tdata, err := s.pkg.ReadPart(tp)
	if err != nil {
		return "", fromOPC(err)
	}
	nt := nextPart(s.pkg, "ppt/theme/theme%d.xml")
	if err := s.pkg.SetPart(nt, ctTheme, tdata); err != nil {
		return "", fromOPC(err)
	}
	if err := s.pkg.SetRels(nm, []opc.Relationship{{ID: "rId1", Type: relThemeType, Target: relPath(nm, nt)}}); err != nil {
		return "", fromOPC(err)
	}
	rid := relID(s.pres.rels)
	s.pres.rels = append(s.pres.rels, opc.Relationship{ID: rid, Type: relNotesMasterType, Target: relPath(s.pres.main, nm)})
	s.relsDirty = true
	lst := newElem("p", "notesMasterIdLst")
	id := newElem("p", "notesMasterId")
	id.attrs = append(id.attrs, attr{prefix: "r", local: "id", value: rid})
	lst.add(id)
	s.pres.root.ensureNS("r", nsR)
	s.pres.root.insertOrdered(lst, orderPres)
	s.presDirty = true
	return nm, nil
}
