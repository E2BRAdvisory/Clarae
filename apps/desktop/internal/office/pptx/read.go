package pptx

import (
	"bytes"
	"path"
	"strings"
	"sync"

	"clarae/apps/desktop/internal/office/opc"
)

const (
	maxSlides = 5000

	relOfficeDocument = "officeDocument"
	relSlide          = "slide"
	relSlideMaster    = "slideMaster"
	relSlideLayout    = "slideLayout"
	relNotesSlide     = "notesSlide"
	relNotesMaster    = "notesMaster"
	relTheme          = "theme"
)

// Doc is an open presentation: the bytes it was opened from, the model read from them and the
// digest of every slide of that model. It is a session of package session (Kind, Close).
type Doc struct {
	mu     sync.Mutex
	orig   []byte
	pkg    *opc.Package // pristine, for reads
	ld     *loaded
	closed bool
	grave  *grave // what saves dropped, kept for the session (undo of a deletion)
}

type loaded struct {
	deck     Deck
	hashes   map[string]string // slide id -> digest of the normalized slide
	readOnly bool
	reason   string
	parts    map[string]bool // slide, layout and master parts, for ReadMedia
}

// Kind is the session kind.
func (d *Doc) Kind() string { return "pptx" }

// Close drops the model and the bytes.
func (d *Doc) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.closed = true
	d.orig, d.pkg, d.ld = nil, nil, nil
	d.grave = nil
	return nil
}

// Open reads a PPTX. A presentation that cannot be saved safely opens read-only with the reason.
func Open(data []byte) (*Doc, error) {
	if err := sniff(data); err != nil {
		return nil, err
	}
	pkg, ld, err := load(data)
	if err != nil {
		return nil, err
	}
	return &Doc{orig: data, pkg: pkg, ld: ld, grave: newGrave()}, nil
}

// Deck is the model read at open (or at the last save). Do not modify it.
func (d *Doc) Deck() Deck {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.ld == nil {
		return Deck{}
	}
	return d.ld.deck
}

// ReadOnly tells whether Save is refused, and why.
func (d *Doc) ReadOnly() (bool, string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.ld == nil {
		return true, "closed"
	}
	return d.ld.readOnly, d.ld.reason
}

// sniff refuses what is not a PPTX package with a message that names it: the legacy binary
// formats and OpenDocument presentations.
func sniff(data []byte) error {
	if bytes.HasPrefix(data, []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}) {
		return unsupportedf("a legacy .ppt or an encrypted presentation (convert it to .pptx)")
	}
	head := data
	if len(head) > 512 {
		head = head[:512]
	}
	if bytes.Contains(head, []byte("mimetypeapplication/vnd.oasis.opendocument.presentation")) {
		return unsupportedf("an OpenDocument presentation (.odp)")
	}
	return nil
}

func relKind(t string) string {
	if i := strings.LastIndexByte(t, '/'); i >= 0 {
		return t[i+1:]
	}
	return t
}

// relTarget finds the target part of the first relationship of the given kind.
func relTarget(pkg *opc.Package, source string, rels []opc.Relationship, kind string) (string, bool) {
	for _, r := range rels {
		if relKind(r.Type) == kind {
			if t, ok := opc.ResolveTarget(source, r); ok && pkg.Has(t) {
				return t, true
			}
		}
	}
	return "", false
}

type slideRef struct {
	node *node
	id   int64
	rid  string
	part string
}

type presInfo struct {
	main        string
	root        *node
	rels        []opc.Relationship
	slides      []slideRef
	masterParts []string
}

func readPres(pkg *opc.Package) (*presInfo, error) {
	rootRels, err := pkg.Rels("")
	if err != nil {
		return nil, fromOPC(err)
	}
	main, ok := relTarget(pkg, "", rootRels, relOfficeDocument)
	if !ok {
		return nil, invalidf("the package has no presentation part")
	}
	ct := pkg.ContentType(main)
	switch {
	case strings.Contains(ct, "presentationml.presentation.main+xml"),
		strings.Contains(ct, "presentationml.slideshow.main+xml"),
		strings.Contains(ct, "presentationml.template.main+xml"),
		strings.Contains(ct, "presentation.macroEnabled.main+xml"):
	default:
		return nil, invalidf("the main part %s is %q, not a presentation", main, ct)
	}
	data, err := pkg.ReadPart(main)
	if err != nil {
		return nil, fromOPC(err)
	}
	root, err := parseXML(data)
	if err != nil {
		return nil, err
	}
	if !root.is(nsP, "presentation") {
		return nil, invalidf("%s is not a presentation (root %s)", main, root.local)
	}
	rels, err := pkg.Rels(main)
	if err != nil {
		return nil, fromOPC(err)
	}
	pi := &presInfo{main: main, root: root, rels: rels}
	byID := map[string]opc.Relationship{}
	for _, r := range rels {
		byID[r.ID] = r
	}
	for _, m := range root.child(nsP, "sldMasterIdLst").childrenNamed(nsP, "sldMasterId") {
		if r, ok := byID[m.rattr("id")]; ok {
			if t, ok := opc.ResolveTarget(main, r); ok && pkg.Has(t) {
				pi.masterParts = append(pi.masterParts, t)
			}
		}
	}
	seen := map[string]bool{}
	for _, s := range root.child(nsP, "sldIdLst").childrenNamed(nsP, "sldId") {
		r, ok := byID[s.rattr("id")]
		if !ok || relKind(r.Type) != relSlide {
			return nil, invalidf("a slide in the list has no relationship %q", s.rattr("id"))
		}
		t, ok := opc.ResolveTarget(main, r)
		if !ok || !pkg.Has(t) {
			return nil, invalidf("slide %q targets a missing part", r.ID)
		}
		if seen[strings.ToLower(t)] {
			return nil, invalidf("slide part %s is listed twice", t)
		}
		seen[strings.ToLower(t)] = true
		id, _ := intAttr(s, "id")
		pi.slides = append(pi.slides, slideRef{node: s, id: id, rid: r.ID, part: t})
		if len(pi.slides) > maxSlides {
			return nil, tooLargef("more than %d slides", maxSlides)
		}
	}
	return pi, nil
}

func slideID(part string, id int64) string { return part + "#" + itoa(id) }

type masterData struct {
	part   string
	root   *node
	th     *theme
	title  [9]TextLevel
	body   [9]TextLevel
	other  [9]TextLevel
	phs    []*node
	layout []string // layout parts in the order of the list
}

type layoutData struct {
	part   string
	root   *node
	phs    []*node
	master *masterData
}

type reader struct {
	pkg      *opc.Package
	pres     *presInfo
	masters  map[string]*masterData
	layouts  map[string]*layoutData
	defaults [9]TextLevel
	auth     *authorSet // the comment authors, read once
}

func (r *reader) parse(part string) (*node, error) {
	data, err := r.pkg.ReadPart(part)
	if err != nil {
		return nil, fromOPC(err)
	}
	return parseXML(data)
}

func spTreeOf(root *node) *node { return root.path("p:cSld", "p:spTree") }

func phShapes(tree *node) []*node {
	var out []*node
	for _, k := range tree.childrenNamed(nsP, "sp") {
		if phOf(k) != nil {
			out = append(out, k)
		}
	}
	return out
}

func (r *reader) master(part string) (*masterData, error) {
	if m, ok := r.masters[part]; ok {
		return m, nil
	}
	root, err := r.parse(part)
	if err != nil {
		return nil, err
	}
	if !root.is(nsP, "sldMaster") {
		return nil, invalidf("%s is not a slide master", part)
	}
	rels, err := r.pkg.Rels(part)
	if err != nil {
		return nil, fromOPC(err)
	}
	m := &masterData{part: part, root: root}
	var themeRoot *node
	if tp, ok := relTarget(r.pkg, part, rels, relTheme); ok {
		if themeRoot, err = r.parse(tp); err != nil {
			return nil, err
		}
	}
	m.th = parseTheme(themeRoot)
	if cm := root.child(nsP, "clrMap"); cm != nil {
		m.th.clrMap = map[string]string{}
		for _, a := range cm.attrs {
			if a.prefix == "" {
				m.th.clrMap[a.local] = a.value
			}
		}
	}
	if tree := spTreeOf(root); tree != nil {
		m.phs = phShapes(tree)
	}
	if ts := root.child(nsP, "txStyles"); ts != nil {
		m.title = m.th.readLstStyle(ts.child(nsP, "titleStyle"))
		m.body = m.th.readLstStyle(ts.child(nsP, "bodyStyle"))
		m.other = m.th.readLstStyle(ts.child(nsP, "otherStyle"))
	}
	byID := map[string]opc.Relationship{}
	for _, rl := range rels {
		byID[rl.ID] = rl
	}
	for _, l := range root.child(nsP, "sldLayoutIdLst").childrenNamed(nsP, "sldLayoutId") {
		if rl, ok := byID[l.rattr("id")]; ok {
			if t, ok := opc.ResolveTarget(part, rl); ok && r.pkg.Has(t) {
				m.layout = append(m.layout, t)
			}
		}
	}
	r.masters[part] = m
	return m, nil
}

func (r *reader) layout(part string) (*layoutData, error) {
	if l, ok := r.layouts[part]; ok {
		return l, nil
	}
	root, err := r.parse(part)
	if err != nil {
		return nil, err
	}
	if !root.is(nsP, "sldLayout") {
		return nil, invalidf("%s is not a slide layout", part)
	}
	rels, err := r.pkg.Rels(part)
	if err != nil {
		return nil, fromOPC(err)
	}
	mp, ok := relTarget(r.pkg, part, rels, relSlideMaster)
	if !ok {
		return nil, invalidf("layout %s has no master", part)
	}
	m, err := r.master(mp)
	if err != nil {
		return nil, err
	}
	l := &layoutData{part: part, root: root, master: m}
	if tree := spTreeOf(root); tree != nil {
		l.phs = phShapes(tree)
	}
	r.layouts[part] = l
	return l, nil
}

func (r *reader) resCtx(l *layoutData) *resCtx {
	return &resCtx{th: l.master.th, layoutPh: l.phs, masterPh: l.master.phs,
		title: l.master.title, body: l.master.body, other: l.master.other, defaults: r.defaults}
}

// background reads p:bg of a cSld.
func (th *theme) background(cSld *node) *Fill {
	bg := cSld.child(nsP, "bg")
	if bg == nil {
		return nil
	}
	if bp := bg.child(nsP, "bgPr"); bp != nil {
		return th.readFill(bp)
	}
	if ref := bg.child(nsP, "bgRef"); ref != nil {
		return &Fill{Type: "solid", Color: th.readColor(ref)}
	}
	return nil
}

func (r *reader) staticShapes(root *node, th *theme) []Shape {
	tree := spTreeOf(root)
	if tree == nil {
		return []Shape{}
	}
	sr := &shapeReader{th: th, ids: assignIDs(tree), root: root}
	var out []Shape
	for _, sh := range sr.shapes(tree, 0) {
		if sh.Kind != KindPlaceholder {
			out = append(out, sh)
		}
	}
	if out == nil {
		out = []Shape{}
	}
	return out
}

func (r *reader) layoutModel(l *layoutData) Layout {
	m := l.master
	lm := Layout{ID: l.part, Type: l.root.attrOr("type", ""), ShowMasterShapes: true, Placeholders: []Placeholder{}}
	lm.Name = l.root.child(nsP, "cSld").attrOr("name", "")
	if b := boolAttr(l.root, "showMasterSp"); b != nil {
		lm.ShowMasterShapes = *b
	}
	cSld := l.root.child(nsP, "cSld")
	lm.Background = m.th.background(cSld)
	lm.Shapes = r.staticShapes(l.root, m.th)
	lm.Tree = r.partTree(l.root, m.th)
	lm.ReadOnly = capitalReason(partReadOnly(l.root))
	rc := r.resCtx(l)
	for _, sp := range l.phs {
		ph := phOf(sp)
		p := Placeholder{Type: ph.Type, Idx: ph.Idx}
		p.Name = cNvPrOf(sp).attrOr("name", "")
		if x := xfrmNode(sp); x != nil {
			p.Xfrm = readXfrm(x)
		}
		mst := matchPh(m.phs, ph)
		if p.Xfrm == nil && mst != nil {
			if x := xfrmNode(mst); x != nil {
				p.Xfrm = readXfrm(x)
			}
		}
		if tx := sp.child(nsP, "txBody"); tx != nil {
			p.Levels, p.Anchor = rc.levels(ph, sp, mst, tx)
			// The layout shape is its own layer here: levels() applied the master's and this one's.
			var paras []string
			for _, pp := range tx.childrenNamed(nsA, "p") {
				paras = append(paras, plainText(pp))
			}
			p.Prompt = strings.Join(paras, "\n")
		}
		lm.Placeholders = append(lm.Placeholders, p)
	}
	return lm
}

// slideDOM is a slide part read for a model and kept for a patch.
type slideDOM struct {
	part     string
	root     *node
	tree     *node
	ids      map[*node]int
	rels     []opc.Relationship
	layout   *layoutData
	notes    string // notes slide part, "" if none
	notesDOM *node
	// comments are the comments parts the slide points to; commentsTrunc is set when the model holds
	// fewer comments than the file (maxComments), so that they are not rewritten.
	comments      []commentPart
	commentsTrunc bool
}

func (r *reader) slideDOM(part string) (*slideDOM, error) {
	root, err := r.parse(part)
	if err != nil {
		return nil, err
	}
	if !root.is(nsP, "sld") {
		return nil, invalidf("%s is not a slide (root %s)", part, root.local)
	}
	tree := spTreeOf(root)
	if tree == nil {
		return nil, invalidf("%s has no shape tree", part)
	}
	rels, err := r.pkg.Rels(part)
	if err != nil {
		return nil, fromOPC(err)
	}
	lp, ok := relTarget(r.pkg, part, rels, relSlideLayout)
	if !ok {
		return nil, invalidf("slide %s has no layout", part)
	}
	l, err := r.layout(lp)
	if err != nil {
		return nil, err
	}
	sd := &slideDOM{part: part, root: root, tree: tree, ids: assignIDs(tree), rels: rels, layout: l}
	r.loadComments(part, rels, sd)
	if np, ok := relTarget(r.pkg, part, rels, relNotesSlide); ok {
		sd.notes = np
		if sd.notesDOM, err = r.parse(np); err != nil {
			return nil, err
		}
	}
	return sd, nil
}

// notesBody returns the body placeholder of a notes slide.
func notesBody(root *node) *node {
	tree := spTreeOf(root)
	if tree == nil {
		return nil
	}
	for _, sp := range tree.childrenNamed(nsP, "sp") {
		if ph := phOf(sp); ph != nil && ph.Type == "body" {
			return sp
		}
	}
	return nil
}

func (r *reader) slideModel(sd *slideDOM, id string) Slide {
	th := sd.layout.master.th
	s := Slide{ID: id, LayoutID: sd.layout.part, Shapes: []Shape{}, Notes: []string{}}
	s.Comments = r.slideComments(sd)
	if sh, ok := sd.root.attr("show"); ok && (sh == "0" || sh == "false") {
		s.Hidden = true
	}
	s.Background = th.background(sd.root.child(nsP, "cSld"))
	sr := &shapeReader{rc: r.resCtx(sd.layout), th: th, ids: sd.ids, root: sd.root,
		med: &mediaEnv{pkg: r.pkg, part: sd.part, rels: sd.rels, tm: sd.root.child(nsP, "timing")}}
	s.Shapes = sr.shapes(sd.tree, 0)
	if sd.notesDOM != nil {
		if body := notesBody(sd.notesDOM); body != nil {
			for _, p := range body.path("p:txBody").childrenNamed(nsA, "p") {
				s.Notes = append(s.Notes, plainText(p))
			}
		}
	}
	info := &SlideInfo{Transition: readTransition(sd.root), Animations: sd.root.child(nsP, "timing") != nil}
	if info.Animations {
		info.Builds = readBuilds(sd.root)
	}
	if info.Transition != nil || info.Animations {
		s.Info = info
	}
	return s
}

func load(data []byte) (*opc.Package, *loaded, error) {
	pkg, err := opc.Open(data, opc.DefaultLimits())
	if err != nil {
		return nil, nil, fromOPC(err)
	}
	pres, err := readPres(pkg)
	if err != nil {
		return nil, nil, err
	}
	r := &reader{pkg: pkg, pres: pres, masters: map[string]*masterData{}, layouts: map[string]*layoutData{}}
	ld := &loaded{hashes: map[string]string{}, parts: map[string]bool{}}
	deck := Deck{SlideW: 12192000, SlideH: 6858000, Masters: []Master{}, Slides: []Slide{}}
	if sz := pres.root.child(nsP, "sldSz"); sz != nil {
		if v, ok := intAttr(sz, "cx"); ok && v > 0 {
			deck.SlideW = v
		}
		if v, ok := intAttr(sz, "cy"); ok && v > 0 {
			deck.SlideH = v
		}
	}
	if len(pres.masterParts) == 0 {
		return nil, nil, invalidf("the presentation has no slide master")
	}
	for i, mp := range pres.masterParts {
		m, err := r.master(mp)
		if err != nil {
			return nil, nil, err
		}
		if i == 0 {
			r.defaults = m.th.readLstStyle(pres.root.child(nsP, "defaultTextStyle"))
			deck.Theme = Theme{Name: m.th.name, MajorFont: m.th.major, MinorFont: m.th.minor, Colors: m.th.colors}
			deck.Theme.Preset = presetOf(deck.Theme)
		}
	}
	if len(pres.masterParts) > maxMasters {
		return nil, nil, tooLargef("more than %d slide masters", maxMasters)
	}
	// every p:sldMasterId and p:sldLayoutId of the file: they must be unique unsigned 32-bit values
	idCount := map[int64]int{}
	for _, e := range pres.root.child(nsP, "sldMasterIdLst").childrenNamed(nsP, "sldMasterId") {
		if id, ok := intAttr(e, "id"); ok {
			idCount[id]++
		}
	}
	layoutIDs := map[string][]int64{}
	nLayouts := 0
	for _, mp := range pres.masterParts {
		m := r.masters[mp]
		for _, e := range m.root.child(nsP, "sldLayoutIdLst").childrenNamed(nsP, "sldLayoutId") {
			nLayouts++
			id, ok := intAttr(e, "id")
			if !ok {
				id = -1
			}
			layoutIDs[mp] = append(layoutIDs[mp], id)
			idCount[id]++
		}
	}
	if nLayouts > maxLayoutsDeck {
		return nil, nil, tooLargef("more than %d slide layouts", maxLayoutsDeck)
	}
	masterIDs := map[string]int64{}
	for i, e := range pres.root.child(nsP, "sldMasterIdLst").childrenNamed(nsP, "sldMasterId") {
		if i < len(pres.masterParts) {
			masterIDs[pres.masterParts[i]], _ = intAttr(e, "id")
		}
	}
	for _, mp := range pres.masterParts {
		m := r.masters[mp]
		mm := Master{ID: mp, Layouts: []Layout{}}
		mm.Background = m.th.background(m.root.child(nsP, "cSld"))
		mm.Shapes = r.staticShapes(m.root, m.th)
		mm.Tree = r.partTree(m.root, m.th)
		mm.TextStyles = &TextStyles{Title: m.title, Body: m.body, Other: m.other}
		reason := partReadOnly(m.root)
		if reason == "" {
			reason = masterIDProblem(append([]int64{masterIDs[mp]}, layoutIDs[mp]...), idCount)
		}
		mm.ReadOnly = capitalReason(reason)
		ld.parts[mp] = true
		for _, lp := range m.layout {
			l, err := r.layout(lp)
			if err != nil {
				return nil, nil, err
			}
			lm := r.layoutModel(l)
			if mm.ReadOnly != "" && lm.ReadOnly == "" {
				lm.ReadOnly = mm.ReadOnly
			}
			mm.Layouts = append(mm.Layouts, lm)
			ld.parts[lp] = true
		}
		deck.Masters = append(deck.Masters, mm)
	}
	for _, ref := range pres.slides {
		sd, err := r.slideDOM(ref.part)
		if err != nil {
			return nil, nil, err
		}
		id := slideID(ref.part, ref.id)
		s := r.slideModel(sd, id)
		deck.Slides = append(deck.Slides, s)
		ld.hashes[id] = s.hash()
		ld.parts[ref.part] = true
		// a layout used by a slide but missing from the list of its master
		if !ld.parts[sd.layout.part] {
			ld.parts[sd.layout.part] = true
		}
	}
	ld.deck = deck
	ld.readOnly, ld.reason = protection(pkg, pres)
	return pkg, ld, nil
}

// capitalReason turns the reason of partReadOnly into a sentence ("" stays "").
func capitalReason(r string) string {
	if r == "" {
		return ""
	}
	return strings.ToUpper(r[:1]) + r[1:]
}

// protection tells why a presentation must not be saved by this engine: a modify password
// (p:modifyVerifier) or a digital signature that an edit would break.
func protection(pkg *opc.Package, pres *presInfo) (bool, string) {
	if pres.root.child(nsP, "modifyVerifier") != nil {
		return true, "the presentation is protected against modification (modify password)"
	}
	for _, n := range pkg.Names() {
		if strings.HasPrefix(strings.ToLower(n), "_xmlsignatures/") {
			return true, "the presentation is digitally signed: an edit would invalidate the signature"
		}
	}
	if rels, err := pkg.Rels(""); err == nil {
		for _, rl := range rels {
			if strings.Contains(rl.Type, "digital-signature") {
				return true, "the presentation is digitally signed: an edit would invalidate the signature"
			}
		}
	}
	return false, ""
}

// ReadMedia returns the bytes and content type of an image of a slide, layout or master (partID is
// a slide id or the part name of a layout or master) by its relationship id, or of the file of a
// video or audio of a slide (the rId of a Media: RID, EmbedRID; ADR-0086).
func (d *Doc) ReadMedia(partID, rID string) ([]byte, string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.ld == nil {
		return nil, "", invalidf("the presentation is closed")
	}
	part := partID
	if i := strings.IndexByte(part, '#'); i >= 0 {
		part = part[:i]
	}
	if !d.ld.parts[part] {
		return nil, "", invalidf("no slide, layout or master %q", partID)
	}
	rels, err := d.pkg.Rels(part)
	if err != nil {
		return nil, "", fromOPC(err)
	}
	for _, rl := range rels {
		if rl.ID != rID {
			continue
		}
		t, ok := opc.ResolveTarget(part, rl)
		if !ok || !d.pkg.Has(t) {
			return nil, "", invalidf("relationship %s of %s has no target part", rID, part)
		}
		ct := d.pkg.ContentType(t)
		switch relKind(rl.Type) {
		case "video", "audio", "media":
			// the file of an embedded video or audio (ADR-0086), up to the size a presentation may have
			if sz, ok := d.pkg.PartSize(t); ok && sz > maxDeckBytes {
				return nil, "", tooLargef("%s is %d bytes (limit %d)", t, sz, maxDeckBytes)
			}
			if !strings.HasPrefix(ct, "video/") && !strings.HasPrefix(ct, "audio/") {
				if mi, ok := mediaTypes[strings.ToLower(strings.TrimPrefix(path.Ext(t), "."))]; ok {
					ct = mi.ct
				}
			}
		default:
			if !strings.HasPrefix(ct, "image/") {
				return nil, "", unsupportedf("%s is %q, not an image or a media file", t, ct)
			}
		}
		b, err := d.pkg.ReadPart(t)
		if err != nil {
			return nil, "", fromOPC(err)
		}
		return b, ct, nil
	}
	return nil, "", invalidf("no relationship %s in %s", rID, path.Base(part))
}
