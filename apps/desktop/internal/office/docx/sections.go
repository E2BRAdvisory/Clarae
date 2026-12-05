package docx

import (
	"strconv"
	"strings"
	"unicode/utf16"

	"clarae/apps/desktop/internal/office/opc"
)

// Section limits (ADR-0083 decision 9). A value read from a file outside them falls back to the
// default with a warning; a value an edit carries outside them is refused.
const (
	// MaxSections is the largest number of sections the engine lists and edits.
	MaxSections = 1000
	// MaxSectionColumns is the largest number of columns of a section.
	MaxSectionColumns = 12
	minPageTwips      = 567    // 1 cm
	maxPageTwips      = 113386 // 2 m
	maxRenderedHints  = 50_000
	maxHFExtraParts   = 200 // distinct header and footer parts of the sections other than the last that are read
)

// Warning codes of SectionInfo.Warnings.
const (
	WarnPageSize = "page-size" // a page dimension outside 1 cm to 2 m
	WarnMargin   = "margin"    // a margin, header or footer distance, or gutter above half the page
	WarnColumns  = "columns"   // more than 12 columns
	WarnValue    = "value"     // an attribute that is not a number in range
)

// Break types of a section (w:type): how the section starts.
var sectionTypes = map[string]bool{"nextPage": true, "continuous": true, "evenPage": true, "oddPage": true, "nextColumn": true}

// ColSpec is one column of a section with columns of different widths, in twips: the width and the
// space that follows it.
type ColSpec struct {
	W     int `json:"w"`
	Space int `json:"space"`
}

// HFRef names the header or footer a section shows for a slot: Rid is the key in Result.HFParts.
// Inherited: the section has none of its own and shows the one of a previous section.
type HFRef struct {
	Rid       string `json:"rid"`
	Inherited bool   `json:"inherited,omitempty"`
}

// HFRefSlots are the default, first-page and even-page references of a kind; nil when there is none.
type HFRefSlots struct {
	Default *HFRef `json:"default,omitempty"`
	First   *HFRef `json:"first,omitempty"`
	Even    *HFRef `json:"even,omitempty"`
}

func (s *HFRefSlots) slot(typ string) **HFRef {
	switch typ {
	case "first":
		return &s.First
	case "even":
		return &s.Even
	}
	return &s.Default
}

// SectionInfo is one section of the document (one w:sectPr), in document order. ID is "s1", "s2"...;
// the paragraph that ends the section carries it in its "sect" attribute, the last section has no
// paragraph (Final). Everything is in twips.
type SectionInfo struct {
	ID string `json:"id"`
	// Type is how the section starts: nextPage, continuous, evenPage, oddPage or nextColumn.
	Type string `json:"type"`
	Section
	// ColSpace, ColSep and EqualWidth describe the columns; Cols lists them when EqualWidth is false.
	ColSpace   int       `json:"colSpace"`
	ColSep     bool      `json:"colSep"`
	EqualWidth bool      `json:"equalWidth"`
	Cols       []ColSpec `json:"cols,omitempty"`
	// TitlePg: the section has a different first page (not inherited).
	TitlePg bool `json:"titlePg"`
	// PageNumStart is the number the section's first page restarts at (w:pgNumType w:start), PageNumFmt
	// its format (decimal, lowerRoman...); absent when the numbering continues.
	PageNumStart *int   `json:"pageNumStart,omitempty"`
	PageNumFmt   string `json:"pageNumFmt,omitempty"`
	// HeaderRefs and FooterRefs are the parts the section shows, inheritance resolved; see Result.HFParts.
	HeaderRefs HFRefSlots `json:"headerRefs"`
	FooterRefs HFRefSlots `json:"footerRefs"`
	// Final: the last section (its sectPr is the child of w:body). Anchored: a paragraph of Doc ends it.
	Final    bool     `json:"final"`
	Anchored bool     `json:"anchored"`
	Warnings []string `json:"warnings,omitempty"`
}

// RenderedBreak is where Word's last pagination broke a page (w:lastRenderedPageBreak): the
// ordinal of the paragraph or heading among all of Doc (depth first, 0 based) and the UTF-16 length of the
// text of that paragraph before the break (text only: tabs, images and other atoms are not counted).
// A calibration hint: it changes nothing and is not saved.
type RenderedBreak struct {
	Para   int `json:"para"`
	Offset int `json:"offset"`
}

// ColumnsEdit sets the columns of a section: Num columns (1 to 12), Space twips between them, a
// separator line when Sep. With Widths (Num entries) the columns have those widths, else they are equal.
type ColumnsEdit struct {
	Num    int       `json:"num"`
	Space  *int      `json:"space,omitempty"`
	Sep    bool      `json:"sep,omitempty"`
	Widths []ColSpec `json:"widths,omitempty"`
}

// PageNumEdit sets the page numbering of a section: Start restarts at that number (nil: the numbering
// continues), Fmt is the number format ("" keeps the current one).
type PageNumEdit struct {
	Start *int   `json:"start,omitempty"`
	Fmt   string `json:"fmt,omitempty"`
}

// SectionEdit changes one section in SaveOptions.Sections: only the fields present are written, every
// other child and attribute of the w:sectPr is kept. ID is a section of Result.Sections; an ID that is
// not (a "new" one) is a section the paragraph carrying that "sect" attribute ends: its w:sectPr starts as a
// copy of the one of the section it splits (the next one in the document), then the edit applies.
// Remove deletes the section break (the text before it joins the next section): it needs an anchored
// section and is not allowed for the last one.
type SectionEdit struct {
	ID           string       `json:"id"`
	Remove       bool         `json:"remove,omitempty"`
	Type         string       `json:"type,omitempty"`
	PageW        *int         `json:"pageW,omitempty"`
	PageH        *int         `json:"pageH,omitempty"`
	Landscape    *bool        `json:"landscape,omitempty"`
	MarginTop    *int         `json:"marginTop,omitempty"`
	MarginRight  *int         `json:"marginRight,omitempty"`
	MarginBottom *int         `json:"marginBottom,omitempty"`
	MarginLeft   *int         `json:"marginLeft,omitempty"`
	Header       *int         `json:"header,omitempty"`
	Footer       *int         `json:"footer,omitempty"`
	Gutter       *int         `json:"gutter,omitempty"`
	Columns      *ColumnsEdit `json:"columns,omitempty"`
	TitlePg      *bool        `json:"titlePg,omitempty"`
	PageNum      *PageNumEdit `json:"pageNum,omitempty"`
}

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n += len(utf16.Encode([]rune{r}))
	}
	return n
}

// readSection reads the page setup of a w:sectPr (nil: the defaults) and the warnings for what it
// had to replace.
func readSection(sp *xnode) (Section, []string) {
	sec := Section{PageW: 12240, PageH: 15840, MarginTop: 1440, MarginRight: 1440, MarginBottom: 1440, MarginLeft: 1440, Header: 720, Footer: 720, Columns: 1}
	var warns []string
	warn := func(c string) {
		for _, w := range warns {
			if w == c {
				return
			}
		}
		warns = append(warns, c)
	}
	if sp == nil {
		return sec, nil
	}
	num := func(n *xnode, name string, dst *int) {
		if n == nil {
			return
		}
		if v, ok := n.wattr(name); ok {
			if i, ok := atoiStrict(v); ok && i >= 0 && i < 1_000_000 {
				*dst = i
			} else {
				warn(WarnValue)
			}
		}
	}
	if sz := sp.child(nsW, "pgSz"); sz != nil {
		num(sz, "w", &sec.PageW)
		num(sz, "h", &sec.PageH)
		if o, _ := sz.wattr("orient"); o == "landscape" {
			sec.Landscape = true
		}
	}
	if mar := sp.child(nsW, "pgMar"); mar != nil {
		num(mar, "top", &sec.MarginTop)
		num(mar, "right", &sec.MarginRight)
		num(mar, "bottom", &sec.MarginBottom)
		num(mar, "left", &sec.MarginLeft)
		num(mar, "header", &sec.Header)
		num(mar, "footer", &sec.Footer)
		num(mar, "gutter", &sec.Gutter)
	}
	if c := sp.child(nsW, "cols"); c != nil {
		num(c, "num", &sec.Columns)
		if sec.Columns < 1 {
			sec.Columns = 1
		}
		if _, has := c.wattr("num"); !has {
			if k := len(colElems(c)); k > 1 {
				sec.Columns = k
			}
		}
	}
	if sec.PageW < minPageTwips || sec.PageW > maxPageTwips {
		sec.PageW = 12240
		warn(WarnPageSize)
	}
	if sec.PageH < minPageTwips || sec.PageH > maxPageTwips {
		sec.PageH = 15840
		warn(WarnPageSize)
	}
	for _, m := range []struct {
		v    *int
		def  int
		half int
	}{{&sec.MarginTop, 1440, sec.PageH / 2}, {&sec.MarginBottom, 1440, sec.PageH / 2}, {&sec.Header, 720, sec.PageH / 2},
		{&sec.Footer, 720, sec.PageH / 2}, {&sec.MarginLeft, 1440, sec.PageW / 2}, {&sec.MarginRight, 1440, sec.PageW / 2},
		{&sec.Gutter, 0, sec.PageW / 2}} {
		if *m.v > m.half {
			*m.v = min(m.def, m.half)
			warn(WarnMargin)
		}
	}
	if sec.Columns > MaxSectionColumns {
		sec.Columns = 1
		warn(WarnColumns)
	}
	return sec, warns
}

func colElems(c *xnode) []*xnode {
	var out []*xnode
	for _, k := range c.elems() {
		if k.is(nsW, "col") {
			out = append(out, k)
		}
	}
	return out
}

func boolAttr(n *xnode, local string, def bool) bool {
	if v, ok := n.wattr(local); ok {
		return isTrue(v)
	}
	return def
}

// readSectionInfo reads one w:sectPr (nil for a document without one) without the header and footer
// references.
func readSectionInfo(id string, sp *xnode) SectionInfo {
	info := SectionInfo{ID: id, Type: "nextPage", EqualWidth: true, ColSpace: 720}
	info.Section, info.Warnings = readSection(sp)
	if sp == nil {
		return info
	}
	if t := sp.child(nsW, "type"); t != nil && sectionTypes[t.wval()] {
		info.Type = t.wval()
	}
	if c := sp.child(nsW, "cols"); c != nil {
		if v, ok := c.wattr("space"); ok {
			if i, ok := atoiStrict(v); ok && i >= 0 && i < 1_000_000 {
				info.ColSpace = i
			}
		}
		info.ColSep = boolAttr(c, "sep", false)
		info.EqualWidth = boolAttr(c, "equalWidth", true)
		if !info.EqualWidth {
			kids := colElems(c)
			if len(kids) <= MaxSectionColumns {
				for _, k := range kids {
					cs := ColSpec{Space: info.ColSpace}
					if v, ok := atoiStrict(attrOf(k, "w")); ok && v >= 0 && v < 1_000_000 {
						cs.W = v
					}
					if v, ok := atoiStrict(attrOf(k, "space")); ok && v >= 0 && v < 1_000_000 {
						cs.Space = v
					}
					info.Cols = append(info.Cols, cs)
				}
			}
			if len(info.Cols) != info.Columns {
				info.Cols = nil
				info.EqualWidth = true // widths that do not match the count are not used
			}
		}
	}
	info.TitlePg = flagOn(sp.child(nsW, "titlePg"))
	if p := sp.child(nsW, "pgNumType"); p != nil {
		if v, ok := atoiStrict(attrOf(p, "start")); ok && v > -1_000_000 && v < 1_000_000 {
			info.PageNumStart = &v
		}
		if f := attrOf(p, "fmt"); f != "" && len(f) <= 32 && !strings.ContainsAny(f, " <>&\"'") {
			info.PageNumFmt = f
		}
	}
	return info
}

// initSections lists the sections of the body: "s1"... in document order, the last one being the
// w:sectPr child of w:body (absent: the last section has the defaults and no node).
func (s *Session) initSections() {
	sects, own := s.sections()
	s.secNodes = map[string]*xnode{}
	s.secNodeID = map[*xnode]string{}
	s.secGone = map[string]bool{}
	s.secIDs = s.secIDs[:0]
	for i, sp := range sects {
		id := "s" + strconv.Itoa(i+1)
		s.secIDs = append(s.secIDs, id)
		s.secNodes[id] = sp
		s.secNodeID[sp] = id
	}
	if own < 0 {
		id := "s" + strconv.Itoa(len(sects)+1)
		s.secIDs = append(s.secIDs, id)
	}
	s.secFinal = s.secIDs[len(s.secIDs)-1]
}

// readSections builds Result.Sections and Result.HFParts. anchored is the set of sections a paragraph of
// the document carries; hf is the result of readHF (its parts are reused for the last section).
func (s *Session) readSections(anchored map[string]bool, hf *HeaderFooter) ([]SectionInfo, map[string]HFPart) {
	rels := map[string]opc.Relationship{}
	if rs, err := s.pkg.Rels(s.docPt); err == nil {
		for _, r := range rs {
			rels[r.ID] = r
		}
	}
	parts := map[string]HFPart{}
	// The parts of the last section were read by readHF.
	for key, slot := range s.hf.slots {
		if slot.rid == "" {
			continue
		}
		kind, typ, _ := strings.Cut(key, ".")
		var p *HFPart
		src := &hf.Header
		if kind == "footer" {
			src = &hf.Footer
		}
		p = *src.slot(typ)
		if p != nil {
			parts[slot.rid] = HFPart{Doc: p.Doc, Locked: p.Locked}
		}
	}
	var infos []SectionInfo
	prev := [2]HFRefSlots{}
	extra := 0
	for i, id := range s.secIDs {
		sp := s.secNodes[id]
		final := id == s.secFinal
		if final {
			sp = s.sect
		}
		info := readSectionInfo(id, sp)
		info.Final = final
		info.Anchored = anchored[id]
		for k, kind := range hfKinds {
			cur := prev[k]
			if sp != nil {
				for _, typ := range hfTypes {
					ref := sectRef(sp, kind, typ)
					if ref == nil {
						if r := *cur.slot(typ); r != nil {
							*cur.slot(typ) = &HFRef{Rid: r.Rid, Inherited: true}
						}
						continue
					}
					rid, _ := ref.attr(nsR, "id")
					if rid == "" {
						continue
					}
					*cur.slot(typ) = &HFRef{Rid: rid}
					if _, ok := parts[rid]; !ok {
						part := HFPart{Locked: true}
						if extra < maxHFExtraParts {
							extra++
							part = s.readExtraPart(rels, rid, kind)
						}
						parts[rid] = part
					}
				}
			} else {
				for _, typ := range hfTypes {
					if r := *cur.slot(typ); r != nil {
						*cur.slot(typ) = &HFRef{Rid: r.Rid, Inherited: true}
					}
				}
			}
			prev[k] = cur
			if kind == "header" {
				info.HeaderRefs = copyRefSlots(cur)
			} else {
				info.FooterRefs = copyRefSlots(cur)
			}
		}
		// A document with more sections than the cap lists the first ones and the last (the one the headers
		// and footers and the page setup of the document come from).
		if i < MaxSections-1 || final {
			infos = append(infos, info)
		}
	}
	return infos, parts
}

func copyRefSlots(s HFRefSlots) HFRefSlots {
	var out HFRefSlots
	for _, typ := range hfTypes {
		if r := *s.slot(typ); r != nil {
			c := *r
			*out.slot(typ) = &c
		}
	}
	return out
}

// readExtraPart reads the header or footer part a section other than the last refers to.
func (s *Session) readExtraPart(rels map[string]opc.Relationship, rid, kind string) HFPart {
	slot := &hfSlot{rid: rid}
	part := &HFPart{}
	rel, ok := rels[rid]
	target, resolved := opc.ResolveTarget(s.docPt, rel)
	if ok && resolved && strings.HasSuffix(rel.Type, "/"+kind) && s.pkg.Has(target) {
		slot.part = target
		s.readHFPart(slot, part, kind)
	} else {
		slot.locked = true
	}
	part.Locked = slot.locked
	return HFPart{Doc: part.Doc, Locked: part.Locked}
}

// pageCount reads the page count Word saved (docProps/app.xml).
func (s *Session) pageCount() int {
	const name = "docProps/app.xml"
	if !s.pkg.Has(name) {
		return 0
	}
	b, err := s.pkg.ReadPart(name)
	if err != nil {
		return 0
	}
	root, err := parseXML(b, 20_000)
	if err != nil {
		return 0
	}
	for _, k := range root.elems() {
		if k.Local == "Pages" {
			if v, ok := atoiStrict(strings.TrimSpace(textKids(k))); ok && v > 0 && v <= 1_000_000 {
				return v
			}
		}
	}
	return 0
}

// secPlan is what the section edits of a save change, computed before anything is committed.
type secPlan struct {
	edited    map[string]*xnode // sectPr to write for a section of a paragraph (edited or new)
	isNew     map[string]bool
	remove    map[string]bool
	final     *xnode       // the last section's w:sectPr with the edit applied (for the page width only)
	finalEdit *SectionEdit // the edit of the last section when it changes something; nil otherwise
	refs      []string     // header and footer relationships the copies of new sections add references to
	touch     bool         // the body has to be written again
}

// sectionFor is the w:sectPr a paragraph writes: sid is its "sect" attribute, own the sectPr it
// carried when read; again: the same paragraph properties were already written for another paragraph.
func (w *writer) sectionFor(sid string, own *xnode, again bool) *xnode {
	s := w.s
	id := sid
	if id == "" && own != nil {
		id = s.secNodeID[own]
	}
	if id == "" {
		if own != nil && !again {
			return own.clone()
		}
		return nil
	}
	// A removed break stays removed for a paragraph that only carries the old node; a paragraph that
	// carries the id itself (an undo in the frontend) brings the section back.
	if (s.secGone[id] && sid == "") || id == s.secFinal || w.secUsed[id] {
		return nil
	}
	var node *xnode
	if w.sec != nil {
		if w.sec.remove[id] {
			w.secUsed[id] = true
			return nil
		}
		node = w.sec.edited[id]
	}
	if node == nil {
		node = s.secNodes[id]
	}
	if node == nil {
		if own != nil && !again && sid == "" {
			return own.clone()
		}
		return nil // an unknown id without an edit: not a section of this document
	}
	w.secUsed[id] = true
	if w.sec != nil && w.sec.edited[id] != nil {
		w.secOut[id] = node
	}
	if s.secGone[id] {
		w.secBack[id] = true
	}
	return node.clone()
}

// sectCarriers lists the "sect" attributes of the document in order, without duplicates.
func sectCarriers(doc *Node) []string {
	var ids []string
	seen := map[string]bool{}
	walkDoc(doc, func(n *Node) {
		if id := n.str("sect"); id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	})
	return ids
}

func (s *Session) planSections(doc *Node, edits []SectionEdit, b builder) (*secPlan, error) {
	p := &secPlan{edited: map[string]*xnode{}, isNew: map[string]bool{}, remove: map[string]bool{}}
	if len(edits) == 0 {
		return p, nil
	}
	if len(edits) > MaxSections {
		return nil, tooLarge("%d section edits (the most is %d)", len(edits), MaxSections)
	}
	carriers := sectCarriers(doc)
	seen := map[string]bool{}
	for i := range edits {
		e := &edits[i]
		if e.ID == "" {
			return nil, invalid("a section edit has no id")
		}
		if seen[e.ID] {
			return nil, invalid("two edits of the section %q", e.ID)
		}
		seen[e.ID] = true
		switch {
		case e.ID == s.secFinal:
			if e.Remove {
				return nil, invalid("the last section cannot be removed")
			}
			var base *xnode
			if s.sect != nil {
				base = s.sect.clone()
			} else {
				base = b.el("sectPr")
			}
			if err := applySectionEdit(base, e, b); err != nil {
				return nil, err
			}
			if s.sect == nil && len(base.Kids) > 0 || s.sect != nil && string(serialize(base)) != string(serialize(s.sect)) {
				p.finalEdit, p.final = e, base
			}
		case s.secNodes[e.ID] != nil:
			if s.secGone[e.ID] && !slicesHas(carriers, e.ID) {
				continue
			}
			if e.Remove {
				p.remove[e.ID] = true
				p.touch = true
				continue
			}
			cur := s.secNodes[e.ID]
			base := cur.clone()
			if err := applySectionEdit(base, e, b); err != nil {
				return nil, err
			}
			if string(serialize(base)) != string(serialize(cur)) {
				p.edited[e.ID] = base
				p.touch = true
			}
		default:
			at := -1
			for j, id := range carriers {
				if id == e.ID {
					at = j
				}
			}
			if at < 0 || e.Remove {
				continue // no paragraph carries it: nothing to write
			}
			var follow *xnode
			for _, id := range carriers[at+1:] {
				if n := s.secNodes[id]; n != nil && !s.secGone[id] && id != s.secFinal {
					follow = n
					break
				}
			}
			if follow == nil {
				follow = s.sect
			}
			base := b.el("sectPr")
			if follow != nil {
				base = follow.clone()
			}
			for _, k := range base.elems() {
				if k.is(nsW, "sectPrChange") {
					base.Kids = removeNode(base.Kids, k)
				}
				if k.is(nsW, "headerReference") || k.is(nsW, "footerReference") {
					if rid, ok := k.attr(nsR, "id"); ok {
						p.refs = append(p.refs, rid)
					}
				}
			}
			if err := applySectionEdit(base, e, b); err != nil {
				return nil, err
			}
			p.edited[e.ID] = base
			p.isNew[e.ID] = true
			p.touch = true
		}
	}
	return p, nil
}

// commit records the sections the save wrote.
func slicesHas(l []string, v string) bool { return containsStr(l, v) }

func (s *Session) commitSections(p *secPlan, written map[string]*xnode, back map[string]bool, final *xnode) {
	if p == nil {
		return
	}
	for id, n := range written {
		s.secNodes[id] = n
		s.secNodeID[n] = id
		if !containsStr(s.secIDs, id) {
			s.secIDs = append(s.secIDs, id)
		}
	}
	for id := range back {
		delete(s.secGone, id)
	}
	for id := range p.remove {
		s.secGone[id] = true
	}
	if final != nil {
		s.secNodeID[final] = s.secFinal
	}
}

func containsStr(l []string, v string) bool {
	for _, x := range l {
		if x == v {
			return true
		}
	}
	return false
}

func delWAttr(n *xnode, local string) {
	out := n.Attr[:0:0]
	for _, a := range n.Attr {
		if a.Local == local && a.NS == nsW && a.Prefix != "xmlns" {
			continue
		}
		out = append(out, a)
	}
	n.Attr = out
}

func checkTwips(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return invalid("%s is %d twips, want %d to %d", name, v, lo, hi)
	}
	return nil
}

// applySectionEdit writes the fields of e into the w:sectPr sc (a copy), validating them.
func applySectionEdit(sc *xnode, e *SectionEdit, b builder) error {
	cur, _ := readSection(sc)
	setInt := func(n *xnode, local string, v int) { setAttr(n, nsW, b.apfx, local, strconv.Itoa(v)) }
	ensure := func(local string) *xnode {
		if n := sc.child(nsW, local); n != nil {
			return n
		}
		n := b.el(local)
		insertRanked(sc, n, sectRank)
		return n
	}
	pw, ph := cur.PageW, cur.PageH
	if e.PageW != nil {
		pw = *e.PageW
	}
	if e.PageH != nil {
		ph = *e.PageH
	}
	if e.PageW != nil || e.PageH != nil || e.Landscape != nil {
		if err := checkTwips("the page width", pw, minPageTwips, maxPageTwips); err != nil {
			return err
		}
		if err := checkTwips("the page height", ph, minPageTwips, maxPageTwips); err != nil {
			return err
		}
		sz := ensure("pgSz")
		setInt(sz, "w", pw)
		setInt(sz, "h", ph)
		land := cur.Landscape
		if e.Landscape != nil {
			land = *e.Landscape
		}
		if land {
			setAttr(sz, nsW, b.apfx, "orient", "landscape")
		} else {
			delWAttr(sz, "orient")
		}
	}
	margins := []struct {
		local string
		in    *int
		cur   int
		half  int
	}{{"top", e.MarginTop, cur.MarginTop, ph / 2}, {"right", e.MarginRight, cur.MarginRight, pw / 2},
		{"bottom", e.MarginBottom, cur.MarginBottom, ph / 2}, {"left", e.MarginLeft, cur.MarginLeft, pw / 2},
		{"header", e.Header, cur.Header, ph / 2}, {"footer", e.Footer, cur.Footer, ph / 2}, {"gutter", e.Gutter, cur.Gutter, pw / 2}}
	anyMargin := false
	for _, m := range margins {
		if m.in != nil {
			anyMargin = true
			if err := checkTwips("the margin "+m.local, *m.in, 0, m.half); err != nil {
				return err
			}
		}
	}
	if anyMargin {
		mar := ensure("pgMar")
		for _, m := range margins {
			v := m.cur
			if m.in != nil {
				v = *m.in
			}
			if m.in != nil {
				setInt(mar, m.local, v)
			} else if _, has := mar.wattr(m.local); !has {
				setInt(mar, m.local, v) // all seven attributes are required by the schema
			}
		}
	}
	if c := e.Columns; c != nil {
		if c.Num < 1 || c.Num > MaxSectionColumns {
			return invalid("%d columns, want 1 to %d", c.Num, MaxSectionColumns)
		}
		if len(c.Widths) != 0 && len(c.Widths) != c.Num {
			return invalid("%d column widths for %d columns", len(c.Widths), c.Num)
		}
		cols := ensure("cols")
		setInt(cols, "num", c.Num)
		if c.Space != nil {
			if err := checkTwips("the column space", *c.Space, 0, maxPageTwips); err != nil {
				return err
			}
			setInt(cols, "space", *c.Space)
		}
		delWAttr(cols, "sep")
		if c.Sep {
			setAttr(cols, nsW, b.apfx, "sep", "1")
		}
		for _, k := range colElems(cols) {
			cols.Kids = removeNode(cols.Kids, k)
		}
		delWAttr(cols, "equalWidth")
		if len(c.Widths) > 0 {
			setAttr(cols, nsW, b.apfx, "equalWidth", "0")
			for _, w := range c.Widths {
				if err := checkTwips("a column width", w.W, 1, maxPageTwips); err != nil {
					return err
				}
				if err := checkTwips("a column space", w.Space, 0, maxPageTwips); err != nil {
					return err
				}
				cols.Kids = append(cols.Kids, b.el("col", "w", strconv.Itoa(w.W), "space", strconv.Itoa(w.Space)))
			}
		}
	}
	if e.Type != "" {
		if !sectionTypes[e.Type] {
			return invalid("the section type %q is not one of nextPage, continuous, evenPage, oddPage, nextColumn", e.Type)
		}
		for _, k := range sc.elems() {
			if k.is(nsW, "type") {
				sc.Kids = removeNode(sc.Kids, k)
			}
		}
		if e.Type != "nextPage" {
			insertRanked(sc, b.el("type", "val", e.Type), sectRank)
		}
	}
	if e.PageNum != nil {
		pn := ensure("pgNumType")
		delWAttr(pn, "start")
		if e.PageNum.Start != nil {
			if *e.PageNum.Start <= -1_000_000 || *e.PageNum.Start >= 1_000_000 {
				return invalid("the page number %d is out of range", *e.PageNum.Start)
			}
			setInt(pn, "start", *e.PageNum.Start)
		}
		if f := e.PageNum.Fmt; f != "" {
			if len(f) > 32 || strings.ContainsAny(f, " <>&\"'") {
				return invalid("the page number format %q", f)
			}
			setAttr(pn, nsW, b.apfx, "fmt", f)
		}
		if len(pn.Attr) == 0 && len(pn.Kids) == 0 {
			sc.Kids = removeNode(sc.Kids, pn)
		}
	}
	if e.TitlePg != nil {
		for _, k := range sc.elems() {
			if k.is(nsW, "titlePg") {
				sc.Kids = removeNode(sc.Kids, k)
			}
		}
		if *e.TitlePg {
			insertRanked(sc, b.el("titlePg"), sectRank)
		}
	}
	return nil
}
