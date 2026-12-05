package docx

import (
	"strconv"

	"clarae/apps/desktop/internal/office/opc"
)

// Footnotes and endnotes (ADR-0076, schema.md). word/footnotes.xml and word/endnotes.xml are read as
// stories: each note is a document of the same schema, and the body refers to it by the inline nodes
// footnote_ref and endnote_ref. The separator notes (w:type separator, continuationSeparator,
// continuationNotice) and the section settings that number them are never touched.

const (
	relFootnotes   = relPrefix + "footnotes"
	relEndnotes    = relPrefix + "endnotes"
	ctFootnotePart = "application/vnd.openxmlformats-officedocument.wordprocessingml.footnotes+xml"
	ctEndnotePart  = "application/vnd.openxmlformats-officedocument.wordprocessingml.endnotes+xml"
)

var noteKinds = []string{"footnote", "endnote"}

// Note is a footnote or an endnote as the editor shows it: ID is the w:id of the file (or the id the
// frontend gave a new note), Doc the content. Locked: the note has content the editor cannot rewrite
// (text boxes, equations, tracked changes of a kind that is not modelled); Doc is absent and the note
// is kept as it is.
type Note struct {
	ID     string `json:"id"`
	Doc    *Node  `json:"doc,omitempty"`
	Locked bool   `json:"locked,omitempty"`
}

// Notes are the notes of a document.
type Notes struct {
	Footnotes []Note `json:"footnotes"`
	Endnotes  []Note `json:"endnotes"`
}

func (n *Notes) of(kind string) *[]Note {
	if kind == "endnote" {
		return &n.Endnotes
	}
	return &n.Footnotes
}

// NoteInput is a note to write: the JSON text of its document.
type NoteInput struct {
	ID  string
	Doc []byte
}

// NotesInput are the notes SaveWith writes: the ones listed are added or changed; a note whose
// reference is no longer in the body is removed, listed or not.
type NotesInput struct {
	Footnotes []NoteInput
	Endnotes  []NoteInput
}

func (n *NotesInput) of(kind string) []NoteInput {
	if n == nil {
		return nil
	}
	if kind == "endnote" {
		return n.Endnotes
	}
	return n.Footnotes
}

type noteSlot struct {
	id       string
	el       *xnode // the w:footnote or w:endnote
	baseline string // canonical JSON of the document as read or last written
	locked   bool
	hadRef   bool // the body had a reference node to it when read or last written
}

type notePart struct {
	kind  string
	part  string
	root  *xnode
	slots map[string]*noteSlot
	order []string
	alias map[string]string // id of the frontend -> w:id, for the notes it made up
}

// parseNotes reads the notes parts and returns, for each kind, the ids of the notes the body may
// refer to (the reader models only references to those).
func (s *Session) parseNotes() map[string]map[string]bool {
	s.notes = map[string]*notePart{}
	known := map[string]map[string]bool{}
	for _, kind := range noteKinds {
		r, ok := findRel(s.pkg, s.docPt, "/"+kind+"s")
		if !ok {
			continue
		}
		t, ok := opc.ResolveTarget(s.docPt, r)
		if !ok || !s.pkg.Has(t) {
			continue
		}
		b, err := s.pkg.ReadPart(t)
		if err != nil {
			continue
		}
		root, err := parseXML(b, maxDocXMLNode)
		if err != nil || !root.is(nsW, kind+"s") {
			continue
		}
		np := &notePart{kind: kind, part: t, root: root, slots: map[string]*noteSlot{}, alias: map[string]string{}}
		ids := map[string]bool{}
		for _, el := range root.elems() {
			if !el.is(nsW, kind) {
				continue
			}
			id, has := el.wattr("id")
			if typ, _ := el.wattr("type"); !has || id == "" || np.slots[id] != nil || (typ != "" && typ != "normal") {
				continue
			}
			np.slots[id] = &noteSlot{id: id, el: el}
			np.order = append(np.order, id)
			ids[id] = true
		}
		s.notes[kind] = np
		known[kind] = ids
	}
	return known
}

// withoutNoteRef is a paragraph without the run of the note's own number (w:footnoteRef), nil when
// the paragraph does not start with one.
func withoutNoteRef(p *xnode) *xnode {
	for i, k := range p.Kids {
		if k.isText() || k.is(nsW, "pPr") {
			continue
		}
		if !k.is(nsW, "r") {
			return nil
		}
		refs := 0
		for _, c := range k.Kids {
			switch {
			case c.isText() || c.is(nsW, "rPr"):
			case (c.is(nsW, "footnoteRef") || c.is(nsW, "endnoteRef")) && len(c.Kids) == 0:
				refs++
			default:
				return nil
			}
		}
		if refs != 1 {
			return nil
		}
		c := *p
		c.Kids = append(append([]*xnode(nil), p.Kids[:i]...), p.Kids[i+1:]...)
		return &c
	}
	return nil
}

// noteBlocks are the blocks of a note, the run of its own number taken out of the first paragraph.
func noteBlocks(el *xnode) []*xnode {
	for i, k := range el.Kids {
		if k.isText() {
			continue
		}
		if k.is(nsW, "p") {
			if np := withoutNoteRef(k); np != nil {
				out := append([]*xnode(nil), el.Kids...)
				out[i] = np
				return out
			}
		}
		break
	}
	return el.Kids
}

// readNoteDocs reads the content of the notes. refs are the references the body has.
func (s *Session) readNoteDocs(refs map[string]map[string]bool) Notes {
	res := Notes{Footnotes: []Note{}, Endnotes: []Note{}}
	for _, kind := range noteKinds {
		np := s.notes[kind]
		if np == nil {
			continue
		}
		rmap := map[string]opc.Relationship{}
		relsOK := true
		if rs, err := s.pkg.Rels(np.part); err == nil {
			for _, r := range rs {
				rmap[r.ID] = r
			}
		} else {
			relsOK = false
		}
		out := res.of(kind)
		for _, id := range np.order {
			slot := np.slots[id]
			slot.hadRef = refs[kind][id]
			note := Note{ID: id}
			found := map[string]bool{}
			walkReasons(slot.el, found)
			if !relsOK || len(found) > 0 {
				slot.locked = true
			} else {
				rd := &reader{st: s.st, styles: s.styles, num: s.num, pkg: s.pkg, rels: rmap, source: np.part, seenImg: map[string]bool{}, noImages: true}
				doc := &Node{Type: NodeDoc, Content: rd.blocks(noteBlocks(slot.el))}
				if len(doc.Content) == 0 {
					doc.Content = []*Node{{Type: NodeParagraph}}
				}
				if canonicalize(doc, 0) != nil {
					slot.locked = true
				} else if j, err := jsonText(doc); err != nil {
					slot.locked = true
				} else {
					slot.baseline = j
					note.Doc = doc
				}
			}
			note.Locked = slot.locked
			*out = append(*out, note)
		}
	}
	return res
}

type parsedNote struct {
	wid   string
	doc   *Node
	canon string
	isNew bool
}

type notesCheck struct {
	ids   map[string]map[string]string // kind -> id of the frontend -> w:id
	notes map[string][]parsedNote
	isNew map[string]map[string]bool // kind -> w:id of the notes the editor made (in this save or an earlier one)
}

// checkNotes validates the notes SaveWith is given and assigns the w:id of the new ones.
func (s *Session) checkNotes(in *NotesInput) (*notesCheck, error) {
	chk := &notesCheck{ids: map[string]map[string]string{}, notes: map[string][]parsedNote{}, isNew: map[string]map[string]bool{}}
	total := 0
	for _, kind := range noteKinds {
		np := s.notes[kind]
		ids := map[string]string{}
		chk.ids[kind] = ids
		chk.isNew[kind] = map[string]bool{}
		if np != nil {
			for _, wid := range np.alias {
				chk.isNew[kind][wid] = true
			}
		}
		used := map[int]bool{-1: true, 0: true}
		next := 1
		if np != nil {
			for id := range np.slots {
				ids[id] = id
			}
			for _, k := range np.root.elems() {
				if v, ok := atoiStrict(attrOf(k, "id")); ok {
					used[v] = true
					if v >= next {
						next = v + 1
					}
				}
			}
		}
		seen := map[string]bool{}
		list := in.of(kind)
		if len(list) > maxComments {
			return nil, tooLarge("%d notes", len(list))
		}
		for _, n := range list {
			if n.ID == "" || len(n.ID) > 64 || hasControl(n.ID) {
				return nil, invalid("a %s has an empty, too long or malformed id", kind)
			}
			if seen[n.ID] {
				return nil, invalid("two %ss have the id %q", kind, n.ID)
			}
			seen[n.ID] = true
			total += len(n.Doc)
			if total > MaxDocJSON {
				return nil, tooLarge("the notes JSON is %d bytes", total)
			}
			doc, canon, err := parseHFDoc(n.Doc)
			if err != nil {
				return nil, err
			}
			pn := parsedNote{doc: doc, canon: canon}
			wid := n.ID
			if np != nil {
				if a := np.alias[n.ID]; a != "" {
					wid = a
				}
			}
			if np != nil && np.slots[wid] != nil {
				if np.slots[wid].locked {
					return nil, invalid("the %s %q has content the editor cannot rewrite", kind, n.ID)
				}
				pn.wid = wid
				ids[n.ID] = wid
			} else {
				pn.isNew = true
				if v, ok := atoiStrict(n.ID); ok && v >= 1 && v <= maxAnnoID && strconv.Itoa(v) == n.ID && !used[v] {
					used[v] = true
					pn.wid = n.ID
				} else {
					for used[next] {
						next++
					}
					used[next] = true
					pn.wid = strconv.Itoa(next)
				}
				ids[n.ID] = pn.wid
				chk.isNew[kind][pn.wid] = true
			}
			chk.notes[kind] = append(chk.notes[kind], pn)
		}
		if np != nil {
			for a, wid := range np.alias {
				if _, ok := ids[a]; !ok {
					ids[a] = wid
				}
			}
		}
	}
	return chk, nil
}

// noteID is the w:id a reference node of the frontend stands for.
func (w *writer) noteID(kind string, n *Node) (string, error) {
	id, ok := w.noteMap[kind][n.str("id")]
	if !ok || id == "" {
		return "", invalid("a %s_ref names the note %q, which does not exist", kind, n.str("id"))
	}
	if w.noteSeen == nil {
		w.noteSeen = map[string]map[string]bool{}
	}
	if w.noteSeen[kind] == nil {
		w.noteSeen[kind] = map[string]bool{}
	}
	w.noteSeen[kind][id] = true
	return id, nil
}

// noteRefRun writes a footnote_ref or endnote_ref node.
func (w *writer) noteRefRun(n *Node) ([]*xnode, error) {
	kind := "footnote"
	if n.Type == NodeEndnoteRef {
		kind = "endnote"
	}
	id, err := w.noteID(kind, n)
	if err != nil {
		return nil, err
	}
	ref := w.b.el(kind+"Reference", "id", id)
	if w.noteNew[kind][id] {
		// A note the editor made: its reference gets the style Word gives it.
		return []*xnode{w.noteStyledRun(n.Marks, kind, ref)}, nil
	}
	return []*xnode{w.run(n.Marks, ref)}, nil
}

// noteStyledRun is a run for a note's mark (the reference in the text, the number in the note): it
// gets the character style Word uses for it, or a superscript when the document has no such style.
func (w *writer) noteStyledRun(marks []Mark, kind string, kids ...*xnode) *xnode {
	style := map[string]string{"footnote": "FootnoteReference", "endnote": "EndnoteReference"}[kind]
	if w.s.styles.byID[style] == nil {
		return w.run(append(append([]Mark(nil), marks...), newMark(MarkSup)), kids...)
	}
	r := w.run(marks, kids...)
	st := w.b.el("rStyle", "val", style)
	if len(r.Kids) > 0 && r.Kids[0].is(nsW, "rPr") {
		r.Kids[0].Kids = append([]*xnode{st}, r.Kids[0].Kids...)
	} else {
		r.Kids = append([]*xnode{w.b.with(w.b.el("rPr"), st)}, r.Kids...)
	}
	return r
}

// noteBody writes the blocks of a note, with the run of its own number at the start.
func (w *writer) noteBody(doc *Node, kind string, isNew bool) ([]*xnode, error) {
	if isNew && len(doc.Content) > 0 {
		if f := doc.Content[0]; f != nil && f.Type == NodeParagraph && f.str("style") == "" && w.s.styles.byID["FootnoteText"] != nil && kind == "footnote" {
			f.set("style", "FootnoteText")
		}
		if f := doc.Content[0]; f != nil && f.Type == NodeParagraph && f.str("style") == "" && w.s.styles.byID["EndnoteText"] != nil && kind == "endnote" {
			f.set("style", "EndnoteText")
		}
	}
	kids, err := w.blocks(doc.Content, 0)
	if err != nil {
		return nil, err
	}
	if len(kids) == 0 || !kids[len(kids)-1].is(nsW, "p") {
		kids = append(kids, w.emptyP())
	}
	ref := w.noteStyledRun(nil, kind, w.b.el(kind+"Ref"))
	add := []*xnode{ref}
	if isNew {
		add = append(add, w.b.with(w.b.el("r"), w.b.text("t", " ")))
	}
	if kids[0].is(nsW, "p") {
		kids[0].Kids = insertAfterPPr(kids[0].Kids, add)
	} else {
		kids = append([]*xnode{w.b.with(w.b.el("p"), add...)}, kids...)
	}
	return kids, nil
}

// stripCommentAnchors removes the anchors of the comments in dead from a part (the notes keep the
// anchors of their comments as they were), and tells whether it removed any.
func stripCommentAnchors(n *xnode, dead map[string]bool) bool {
	changed := false
	var kids []*xnode
	for _, k := range n.Kids {
		if k.isText() {
			kids = append(kids, k)
			continue
		}
		if k.NS == nsW && (k.Local == "commentRangeStart" || k.Local == "commentRangeEnd") && dead[attrOf(k, "id")] {
			changed = true
			continue
		}
		if k.is(nsW, "r") {
			if c := k.child(nsW, "commentReference"); c != nil && dead[attrOf(c, "id")] && onlyRPrAnd(k, "commentReference") {
				changed = true
				continue
			}
		}
		if stripCommentAnchors(k, dead) {
			changed = true
		}
		kids = append(kids, k)
	}
	n.Kids = kids
	return changed
}

func onlyRPrAnd(r *xnode, local string) bool {
	for _, c := range r.Kids {
		if !c.isText() && !c.is(nsW, "rPr") && !c.is(nsW, local) {
			return false
		}
	}
	return true
}

func newNotesRoot(kind string, b func(*xnode) builder) *xnode {
	root := &xnode{Prefix: "w", Local: kind + "s", NS: nsW, Attr: []xattr{
		{Prefix: "xmlns", Local: "w", Value: nsW}, {Prefix: "xmlns", Local: "r", Value: nsR}}}
	bb := b(root)
	for _, sp := range []struct{ typ, id, el string }{{"separator", "-1", "separator"}, {"continuationSeparator", "0", "continuationSeparator"}} {
		p := bb.with(bb.el("p"),
			bb.with(bb.el("pPr"), bb.el("spacing", "after", "0", "line", "240", "lineRule", "auto")),
			bb.with(bb.el("r"), bb.el(sp.el)))
		root.Kids = append(root.Kids, bb.with(bb.el(kind, "type", sp.typ, "id", sp.id), p))
	}
	return root
}

// planNotes computes the writes for the notes parts and the functions that update the session once
// they are written. bodyWritten: the body was written again, so w.noteSeen tells which references
// it has; otherwise the references are the ones it had.
func (s *Session) planNotes(chk *notesCheck, bodyWritten bool, dead map[string]bool, w *writer, out *cmtOut) error {
	for _, kind := range noteKinds {
		np := s.notes[kind]
		seen := w.noteSeen[kind]
		var removed []string
		if np != nil && bodyWritten {
			for _, id := range np.order {
				if np.slots[id].hadRef && !seen[id] {
					removed = append(removed, id)
				}
			}
		}
		gone := map[string]bool{}
		for _, id := range removed {
			gone[id] = true
		}
		var writes []parsedNote
		for _, pn := range chk.notes[kind] {
			switch {
			case pn.isNew:
				if bodyWritten && seen[pn.wid] {
					writes = append(writes, pn)
				}
			case np != nil && !gone[pn.wid] && np.slots[pn.wid].baseline != pn.canon:
				writes = append(writes, pn)
			}
		}
		var root *xnode
		if np != nil {
			root = np.root.clone()
		}
		stripped := false
		if root != nil && len(dead) > 0 {
			stripped = stripCommentAnchors(root, dead)
		}
		if len(removed) == 0 && len(writes) == 0 && !stripped {
			continue
		}
		isNewPart := np == nil
		if isNewPart {
			root = newNotesRoot(kind, rootPrefixes)
		}
		var rels []opc.Relationship
		part := ""
		if !isNewPart {
			part = np.part
			var err error
			if rels, err = s.pkg.Rels(part); err != nil {
				return wrapOPC(err)
			}
		} else {
			part = s.freePartName("word/", kind+"s", ".xml")
		}
		nw := &writer{s: s, root: root, usedOnce: map[string]bool{}, usedRuns: map[string]bool{}, usedImgs: map[string]bool{},
			nextDocPr: w.nextDocPr, rels: rels, usable: w.usable, noImages: true, revUsed: w.revUsed, nextRev: w.nextRev}
		nw.b = rootPrefixes(root)
		newEls := map[string]*xnode{}
		for _, pn := range writes {
			kids, err := nw.noteBody(pn.doc, kind, pn.isNew)
			if err != nil {
				return err
			}
			var el *xnode
			if np != nil && np.slots[pn.wid] != nil {
				el = np.slots[pn.wid].el.clone()
				el.Kids = kids
			} else {
				el = nw.b.el(kind, "id", pn.wid)
				el.Kids = kids
			}
			newEls[pn.wid] = el
		}
		var kids []*xnode
		for _, k := range root.Kids {
			if !k.isText() && k.is(nsW, kind) {
				id, _ := k.wattr("id")
				if typ, _ := k.wattr("type"); typ == "" || typ == "normal" {
					if gone[id] {
						continue
					}
					if el := newEls[id]; el != nil && np != nil && np.slots[id] != nil && np.slots[id].el != nil {
						k = el
						delete(newEls, id)
					}
				}
			}
			kids = append(kids, k)
		}
		for _, pn := range writes {
			if el := newEls[pn.wid]; el != nil {
				kids = append(kids, el)
				delete(newEls, pn.wid)
			}
		}
		root.Kids = kids
		w.nextDocPr, w.nextRev = nw.nextDocPr, nw.nextRev
		hw := hfWrite{name: part, data: serialize(root), rels: nw.rels, relsDirty: nw.relsDirty}
		if isNewPart {
			hw.ct = ctFootnotePart
			typ := relFootnotes
			if kind == "endnote" {
				hw.ct, typ = ctEndnotePart, relEndnotes
			}
			w.rels = append(w.rels, opc.Relationship{ID: w.newRelID(), Type: typ, Target: relTarget(s.docPt, part)})
			w.relsDirty = true
		}
		out.parts = append(out.parts, hw)
		k := kind
		out.commit = append(out.commit, func() {
			cur := s.notes[k]
			if cur == nil {
				cur = &notePart{kind: k, part: part, slots: map[string]*noteSlot{}, alias: map[string]string{}}
				s.notes[k] = cur
			}
			cur.root = root
			for _, el := range root.elems() {
				if !el.is(nsW, k) {
					continue
				}
				id, _ := el.wattr("id")
				if sl := cur.slots[id]; sl != nil {
					sl.el = el
				}
			}
			var order []string
			for _, id := range cur.order {
				if gone[id] {
					delete(cur.slots, id)
					continue
				}
				order = append(order, id)
			}
			cur.order = order
			for _, pn := range writes {
				sl := cur.slots[pn.wid]
				if sl == nil {
					sl = &noteSlot{id: pn.wid}
					cur.slots[pn.wid] = sl
					cur.order = append(cur.order, pn.wid)
				}
				sl.baseline = pn.canon
			}
			for _, el := range root.elems() {
				if id, _ := el.wattr("id"); el.is(nsW, k) && cur.slots[id] != nil {
					cur.slots[id].el = el
				}
			}
		})
	}
	// Aliases of the new notes, and which notes the body refers to now.
	out.commit = append(out.commit, func() {
		for _, kind := range noteKinds {
			np := s.notes[kind]
			if np == nil {
				continue
			}
			for a, wid := range chk.ids[kind] {
				if a != wid && chk.isNew[kind][wid] && np.slots[wid] != nil {
					np.alias[a] = wid
				}
			}
			if bodyWritten {
				for id, sl := range np.slots {
					sl.hadRef = w.noteSeen[kind][id]
				}
			}
		}
	})
	return nil
}
