package docx

import (
	"encoding/json"
	"strconv"
	"strings"

	"clarae/apps/desktop/internal/office/opc"
)

const (
	relHeader    = relPrefix + "header"
	relFooter    = relPrefix + "footer"
	ctHeaderPart = "application/vnd.openxmlformats-officedocument.wordprocessingml.header+xml"
	ctFooterPart = "application/vnd.openxmlformats-officedocument.wordprocessingml.footer+xml"
)

var (
	hfKinds = []string{"header", "footer"}
	hfTypes = []string{"default", "first", "even"}
)

// HFPart is one header or footer of the last section as the editor shows it: a document of the
// same schema as the body.
type HFPart struct {
	Doc *Node `json:"doc,omitempty"`
	// Inherited: the section has none of its own and shows the one of a previous section. Saving it
	// unchanged writes nothing; changing it gives the last section a part of its own.
	Inherited bool `json:"inherited,omitempty"`
	// Locked: the part has content the editor cannot rewrite (tracked changes, text boxes,
	// equations, comments) or cannot be read. Doc is absent and the part is kept as it is.
	Locked bool `json:"locked,omitempty"`
}

// HFSlots are the three parts of a kind: the default, the one of the first page (with TitlePg) and the
// one of the even pages (with EvenAndOddHeaders). A part the section does not have is nil.
type HFSlots struct {
	Default *HFPart `json:"default,omitempty"`
	First   *HFPart `json:"first,omitempty"`
	Even    *HFPart `json:"even,omitempty"`
}

func (s *HFSlots) slot(typ string) **HFPart {
	switch typ {
	case "first":
		return &s.First
	case "even":
		return &s.Even
	}
	return &s.Default
}

// HeaderFooter is the headers and footers of the last (or only) section. The other sections keep
// theirs untouched.
type HeaderFooter struct {
	TitlePg    bool    `json:"titlePg"`
	EvenAndOdd bool    `json:"evenAndOddHeaders"`
	Header     HFSlots `json:"header"`
	Footer     HFSlots `json:"footer"`
}

// HFDocs are the documents (JSON text of the schema) to write for the parts of a kind; empty means
// that the part is not touched. There is no deletion: a part that has to be empty gets an empty
// paragraph.
type HFDocs struct{ Default, First, Even []byte }

func (d *HFDocs) doc(typ string) []byte {
	switch typ {
	case "first":
		return d.First
	case "even":
		return d.Even
	}
	return d.Default
}

// HFInput is what Save takes to write the headers and footers of the last section.
type HFInput struct {
	TitlePg    bool
	EvenAndOdd bool
	Header     HFDocs
	Footer     HFDocs
}

// SaveOptions are the parts of the package besides the body that SaveWith writes.
type SaveOptions struct {
	// Styles are added or changed (see styleSet.upsert); the styles not listed are kept.
	Styles []StyleInfo
	// HeaderFooter, when not nil, writes the parts of the last section.
	HeaderFooter *HFInput
	// Comments, when not nil, is the whole list of comments the document has now (see Comment): the ones
	// not listed are removed with their anchors. nil leaves the comments as they are.
	Comments []Comment
	// Notes, when not nil, are the footnotes and endnotes to add or change (see NotesInput).
	Notes *NotesInput
	// TrackChanges, when not nil, turns recording of changes (w:trackRevisions) on or off.
	TrackChanges *bool
	// Sections edit the page setup of sections, insert section breaks and remove them (see SectionEdit).
	Sections []SectionEdit
}

type hfSlot struct {
	part      string
	rid       string
	inherited bool
	locked    bool
	root      *xnode
	baseline  string // canonical JSON of the document as read or last written
}

type hfState struct {
	slots      map[string]*hfSlot
	titlePg    bool
	evenAndOdd bool
}

func hfKey(kind, typ string) string { return kind + "." + typ }

const emptyDocJSON = `{"type":"doc","content":[{"type":"paragraph"}]}`

// sections lists the section properties of the body in order: the ones that end in a paragraph and
// the final one. own is the index of the final one (-1 when the body has none).
func (s *Session) sections() (sects []*xnode, own int) {
	for _, k := range s.body.Kids {
		if k.is(nsW, "p") {
			if sp := k.child(nsW, "pPr").child(nsW, "sectPr"); sp != nil {
				sects = append(sects, sp)
			}
		}
	}
	own = -1
	if s.sect != nil {
		sects = append(sects, s.sect)
		own = len(sects) - 1
	}
	return sects, own
}

func sectRef(sect *xnode, kind, typ string) *xnode {
	for _, k := range sect.elems() {
		if k.is(nsW, kind+"Reference") {
			if t, _ := k.wattr("type"); t == typ {
				return k
			}
		}
	}
	return nil
}

func flagOn(n *xnode) bool {
	if n == nil {
		return false
	}
	v, has := n.wattr("val")
	return !has || isTrue(v)
}

// readHF reads the headers and footers of the last section and the settings that govern them.
func (s *Session) readHF() HeaderFooter {
	st := &hfState{slots: map[string]*hfSlot{}}
	s.hf = st
	var res HeaderFooter
	sects, own := s.sections()
	if s.sect != nil {
		st.titlePg = flagOn(s.sect.child(nsW, "titlePg"))
	}
	if r, ok := findRel(s.pkg, s.docPt, "/settings"); ok {
		if t, ok := opc.ResolveTarget(s.docPt, r); ok && s.pkg.Has(t) {
			if b, err := s.pkg.ReadPart(t); err == nil {
				if root, err := parseXML(b, maxDocXMLNode); err == nil && root.is(nsW, "settings") {
					st.evenAndOdd = flagOn(root.child(nsW, "evenAndOddHeaders"))
				}
			}
		}
	}
	res.TitlePg, res.EvenAndOdd = st.titlePg, st.evenAndOdd
	rels := map[string]opc.Relationship{}
	if rs, err := s.pkg.Rels(s.docPt); err == nil {
		for _, r := range rs {
			rels[r.ID] = r
		}
	}
	for _, kind := range hfKinds {
		out := &res.Header
		if kind == "footer" {
			out = &res.Footer
		}
		for _, typ := range hfTypes {
			var ref *xnode
			inherited := false
			for i := len(sects) - 1; i >= 0 && ref == nil; i-- {
				if ref = sectRef(sects[i], kind, typ); ref != nil {
					inherited = i != own
				}
			}
			if ref == nil {
				continue
			}
			rid, _ := ref.attr(nsR, "id")
			slot := &hfSlot{rid: rid, inherited: inherited}
			part := &HFPart{Inherited: inherited}
			rel, ok := rels[rid]
			target, resolved := opc.ResolveTarget(s.docPt, rel)
			if ok && resolved && strings.HasSuffix(rel.Type, "/"+kind) && s.pkg.Has(target) {
				slot.part = target
				s.readHFPart(slot, part, kind)
			} else {
				slot.locked = true
			}
			part.Locked = slot.locked
			st.slots[hfKey(kind, typ)] = slot
			*out.slot(typ) = part
		}
	}
	return res
}

// readHFPart reads the document of one part into slot and part; a part it cannot model safely locks.
func (s *Session) readHFPart(slot *hfSlot, part *HFPart, kind string) {
	b, err := s.pkg.ReadPart(slot.part)
	if err != nil {
		slot.locked = true
		return
	}
	root, err := parseXML(b, maxDocXMLNode)
	want := "hdr"
	if kind == "footer" {
		want = "ftr"
	}
	if err != nil || !root.is(nsW, want) {
		slot.locked = true
		return
	}
	root.walk(func(e *xnode) {
		if e.Local == "docPr" && e.NS == nsWP {
			if v, ok := atoiStrict(attrOf(e, "id")); ok && v >= s.nextDocPr {
				s.nextDocPr = v + 1 // ids of drawings are unique across the parts of the document
			}
		}
	})
	found := map[string]bool{}
	walkReasons(root, found)
	if len(found) > 0 || hasCommentAnchors(root) {
		slot.locked = true
		return
	}
	rmap := map[string]opc.Relationship{}
	if rs, err := s.pkg.Rels(slot.part); err == nil {
		for _, r := range rs {
			rmap[r.ID] = r
		}
	} else {
		slot.locked = true
		return
	}
	rd := &reader{st: s.st, styles: s.styles, num: s.num, pkg: s.pkg, rels: rmap, source: slot.part, seenImg: map[string]bool{}, noImages: true}
	doc := &Node{Type: NodeDoc, Content: rd.blocks(root.Kids)}
	if len(doc.Content) == 0 {
		doc.Content = []*Node{{Type: NodeParagraph}}
	}
	if err := canonicalize(doc, 0); err != nil {
		slot.locked = true
		return
	}
	j, err := json.Marshal(doc)
	if err != nil {
		slot.locked = true
		return
	}
	slot.root, slot.baseline, part.Doc = root, string(j), doc
}

// hfPlan is what writing the headers and footers changes, computed before anything is committed.
type hfPlan struct {
	sect     *xnode // the final sectPr when it changes
	parts    []hfWrite
	settings *hfSettings
	even     *bool // evenAndOddHeaders to write in the settings
	commit   []func()
}

type hfWrite struct {
	name, ct  string
	data      []byte
	rels      []opc.Relationship
	relsDirty bool
}

type hfSettings struct {
	name, ct string
	data     []byte
	create   bool
}

// settingsRank orders the children of w:settings up to evenAndOddHeaders (ECMA-376 CT_Settings);
// every other element ranks after it.
var settingsRank = rankTable("~", "writeProtection", "view", "zoom", "removePersonalInformation", "removeDateAndTime",
	"doNotDisplayPageBoundaries", "displayBackgroundShape", "printPostScriptOverText", "printFractionalCharacterWidth",
	"printFormsData", "embedTrueTypeFonts", "embedSystemFonts", "saveSubsetFonts", "saveFormsData", "mirrorMargins",
	"alignBordersAndEdges", "bordersDoNotSurroundHeader", "bordersDoNotSurroundFooter", "gutterAtTop", "hideSpellingErrors",
	"hideGrammaticalErrors", "activeWritingStyle", "proofState", "formsDesign", "attachedTemplate", "linkStyles",
	"stylePaneFormatFilter", "stylePaneSortMethod", "documentType", "mailMerge", "revisionView", "trackRevisions",
	"doNotTrackMoves", "doNotTrackFormatting", "documentProtection", "autoFormatOverride", "styleLockTheme",
	"styleLockQFSet", "defaultTabStop", "autoHyphenation", "consecutiveHyphenLimit", "hyphenationZone",
	"doNotHyphenateCaps", "showEnvelope", "summaryLength", "clickAndTypeStyle", "defaultTableStyle",
	"evenAndOddHeaders", "~")

// sectRank orders the children of w:sectPr that matter here.
var sectRank = rankTable("~", "headerReference", "footerReference", "footnotePr", "endnotePr", "type", "pgSz", "pgMar",
	"paperSrc", "pgBorders", "lnNumType", "pgNumType", "cols", "formProt", "vAlign", "noEndnote", "titlePg",
	"textDirection", "bidi", "rtlGutter", "docGrid", "printerSettings", "sectPrChange", "~")

// insertRanked puts n among the children of parent by rank: before the first child that ranks after it.
func insertRanked(parent, n *xnode, r ranks) {
	rank := r.of(n)
	at := len(parent.Kids)
	for i, k := range parent.Kids {
		if !k.isText() && r.of(k) > rank {
			at = i
			break
		}
	}
	parent.Kids = append(parent.Kids, nil)
	copy(parent.Kids[at+1:], parent.Kids[at:])
	parent.Kids[at] = n
}

func parseHFDoc(raw []byte) (*Node, string, error) {
	if len(raw) > MaxDocJSON {
		return nil, "", tooLarge("a header or footer JSON is %d bytes", len(raw))
	}
	var doc Node
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, "", &Error{Kind: ErrInvalid, Reason: "the header or footer JSON", Err: err}
	}
	if doc.Type != NodeDoc {
		return nil, "", invalid("the root node of a header or footer is %q, want %q", doc.Type, NodeDoc)
	}
	if err := canonicalize(&doc, 0); err != nil {
		return nil, "", err
	}
	j, err := json.Marshal(&doc)
	if err != nil {
		return nil, "", invalid("the header or footer cannot be encoded: %v", err)
	}
	return &doc, string(j), nil
}

func (s *Session) uniquePart(kind string, taken map[string]bool) string {
	for i := 1; ; i++ {
		name := "word/" + kind + strconv.Itoa(i) + ".xml"
		if !s.pkg.Has(name) && !taken[name] && !s.stashHasPart(name) {
			return name
		}
	}
}

// planHF computes the writes for the headers and footers. It changes no state of the session; the
// functions in plan.commit do, once the package has been written. w supplies the relationship ids of
// the main document and its builder.
func (s *Session) planHF(in *HFInput, w *writer) (*hfPlan, error) {
	p := &hfPlan{}
	if in == nil {
		return p, nil
	}
	st := s.hf
	taken := map[string]bool{}
	total := 0
	for _, docs := range []*HFDocs{&in.Header, &in.Footer} {
		for _, typ := range hfTypes {
			total += len(docs.doc(typ))
		}
	}
	if total > MaxDocJSON {
		return nil, tooLarge("the headers and footers JSON is %d bytes", total)
	}
	// How many references point at each relationship: a part used by more than one is copied, never
	// edited in place.
	uses := map[string]int{}
	if w.sec != nil {
		for _, rid := range w.sec.refs {
			uses[rid]++ // the w:sectPr of a new section is a copy that refers to the same parts
		}
	}
	allSects, _ := s.sections()
	for _, sc := range allSects {
		for _, k := range sc.elems() {
			if k.is(nsW, "headerReference") || k.is(nsW, "footerReference") {
				if rid, ok := k.attr(nsR, "id"); ok {
					uses[rid]++
				}
			}
		}
	}
	var sect *xnode
	ensureSect := func() *xnode {
		if sect == nil {
			if s.sect != nil {
				sect = s.sect.clone()
			} else {
				sect = w.b.el("sectPr")
			}
		}
		return sect
	}
	for _, kind := range hfKinds {
		docs := &in.Header
		if kind == "footer" {
			docs = &in.Footer
		}
		for _, typ := range hfTypes {
			raw := docs.doc(typ)
			if len(raw) == 0 {
				continue
			}
			doc, canon, err := parseHFDoc(raw)
			if err != nil {
				return nil, err
			}
			key := hfKey(kind, typ)
			slot := st.slots[key]
			base := emptyDocJSON
			if slot != nil {
				if slot.locked {
					return nil, invalid("the %s (%s) has content the editor cannot rewrite", kind, typ)
				}
				base = slot.baseline
			}
			if canon == base {
				continue
			}
			var root *xnode
			var rels []opc.Relationship
			copied := false
			update := &hfSlot{baseline: canon}
			ct := ""
			rootName := "hdr"
			if kind == "footer" {
				rootName = "ftr"
			}
			shared := slot != nil && !slot.inherited && uses[slot.rid] > 1
			if slot != nil && !slot.inherited && !shared {
				rc := slot.root.clone()
				root = rc
				update.part, update.rid = slot.part, slot.rid
				var err error
				if rels, err = s.pkg.Rels(slot.part); err != nil {
					return nil, wrapOPC(err)
				}
			} else {
				root = &xnode{Prefix: "w", Local: rootName, NS: nsW, Attr: []xattr{
					{Prefix: "xmlns", Local: "w", Value: nsW}, {Prefix: "xmlns", Local: "r", Value: nsR}}}
				ct = ctHeaderPart
				if kind == "footer" {
					ct = ctFooterPart
				}
				if slot != nil && slot.part != "" {
					// The new part is a copy of one that has its own relationships (pictures, links): the
					// opaque XML copied into it refers to them by id, so the new part gets the same list.
					src, err := s.pkg.Rels(slot.part)
					if err != nil {
						return nil, wrapOPC(err)
					}
					rels = append(rels, src...)
					copied = true
				}
				update.part = s.uniquePart(kind, taken)
				taken[update.part] = true
				update.rid = w.newRelID()
				typRel := relHeader
				if kind == "footer" {
					typRel = relFooter
				}
				w.rels = append(w.rels, opc.Relationship{ID: update.rid, Type: typRel, Target: relTarget(s.docPt, update.part)})
				w.relsDirty = true
				sc := ensureSect()
				if own := sectRef(sc, kind, typ); own != nil {
					// The section already refers to a shared part: it now refers to its own copy.
					setAttr(own, nsR, w.rp(), "id", update.rid)
				} else {
					ref := w.b.el(kind+"Reference", "type", typ)
					ref.Attr = append(ref.Attr, xattr{Prefix: w.rp(), Local: "id", NS: nsR, Value: update.rid})
					insertRanked(sc, ref, sectRank)
				}
			}
			hw := &writer{s: s, root: root, usedOnce: map[string]bool{}, usedRuns: map[string]bool{}, usedImgs: map[string]bool{},
				nextDocPr: w.nextDocPr, rels: rels, usable: w.usable, noImages: true, revUsed: w.revUsed, nextRev: w.nextRev}
			hw.b = rootPrefixes(root)
			kids, err := hw.blocks(doc.Content, 0)
			if err != nil {
				return nil, err
			}
			if len(kids) == 0 || !kids[len(kids)-1].is(nsW, "p") {
				kids = append(kids, hw.emptyP())
			}
			root.Kids = kids
			if copied {
				// Drawings copied from the source part keep their ids: they must stay unique in the document.
				root.walk(func(x *xnode) {
					if x.is(nsWP, "docPr") {
						setAttr(x, "", "", "id", strconv.Itoa(hw.newDocPr()))
					}
				})
			}
			w.nextDocPr = hw.nextDocPr
			w.nextRev = hw.nextRev
			update.root = root
			p.parts = append(p.parts, hfWrite{name: update.part, ct: ct, data: serialize(root), rels: hw.rels, relsDirty: hw.relsDirty || copied})
			up := update
			k := key
			p.commit = append(p.commit, func() { st.slots[k] = up })
		}
	}
	if in.TitlePg != st.titlePg {
		sc := ensureSect()
		for _, k := range sc.elems() {
			if k.is(nsW, "titlePg") {
				sc.Kids = removeNode(sc.Kids, k)
			}
		}
		if in.TitlePg {
			insertRanked(sc, w.b.el("titlePg"), sectRank)
		}
		v := in.TitlePg
		p.commit = append(p.commit, func() { st.titlePg = v })
	}
	p.sect = sect
	if in.EvenAndOdd != st.evenAndOdd {
		v := in.EvenAndOdd
		p.even = &v
		p.commit = append(p.commit, func() { st.evenAndOdd = v })
	}
	return p, nil
}

func removeNode(kids []*xnode, n *xnode) []*xnode {
	out := kids[:0:0]
	for _, k := range kids {
		if k != n {
			out = append(out, k)
		}
	}
	return out
}

// planSettings changes evenAndOddHeaders and trackRevisions in settings.xml (creating the part when it
// is needed); a nil flag is left as it is.
func (s *Session) planSettings(even, track *bool, w *writer) (*hfSettings, error) {
	r, ok := findRel(s.pkg, s.docPt, "/settings")
	if ok {
		if t, ok := opc.ResolveTarget(s.docPt, r); ok && s.pkg.Has(t) {
			b, err := s.pkg.ReadPart(t)
			if err != nil {
				return nil, wrapOPC(err)
			}
			root, err := parseXML(b, maxDocXMLNode)
			if err != nil {
				return nil, err
			}
			if !root.is(nsW, "settings") {
				return nil, invalid("settings.xml has the root %q", root.Local)
			}
			for _, f := range []struct {
				on    *bool
				local string
			}{{even, "evenAndOddHeaders"}, {track, "trackRevisions"}} {
				if f.on == nil {
					continue
				}
				for _, k := range root.elems() {
					if k.is(nsW, f.local) {
						root.Kids = removeNode(root.Kids, k)
					}
				}
				if *f.on {
					insertRanked(root, rootPrefixes(root).el(f.local), settingsRank)
				}
			}
			return &hfSettings{name: t, data: serialize(root)}, nil
		}
	}
	if (even == nil || !*even) && (track == nil || !*track) {
		return nil, nil
	}
	root := &xnode{Prefix: "w", Local: "settings", NS: nsW, Attr: []xattr{{Prefix: "xmlns", Local: "w", Value: nsW}}}
	if even != nil && *even {
		insertRanked(root, rootPrefixes(root).el("evenAndOddHeaders"), settingsRank)
	}
	if track != nil && *track {
		insertRanked(root, rootPrefixes(root).el("trackRevisions"), settingsRank)
	}
	name := "word/settings.xml"
	if s.pkg.Has(name) {
		return nil, invalid("word/settings.xml exists but the document does not refer to it")
	}
	w.rels = append(w.rels, opc.Relationship{ID: w.newRelID(), Type: relSettings, Target: relTarget(s.docPt, name)})
	w.relsDirty = true
	return &hfSettings{name: name, ct: ctSettingsPart, data: serialize(root), create: true}, nil
}

const ctSettingsPart = "application/vnd.openxmlformats-officedocument.wordprocessingml.settings+xml"
