package docx

import (
	"bytes"
	"strings"

	"clarae/apps/desktop/internal/office/opc"
)

// What EditableCopy can report as lost: the codes of Result.Reasons it removes the cause of. The
// frontend translates them (a stable code each).
const (
	LostRevisions  = ReasonRevisions  // tracked changes accepted: insertions kept, deletions removed
	LostComments   = ReasonComments   // comments and their anchors removed
	LostProtected  = ReasonProtected  // document protection removed
	LostSigned     = ReasonSigned     // digital signatures removed
	LostTextBox    = ReasonTextBox    // text boxes and shapes replaced by their text
	LostEquation   = ReasonEquation   // equations replaced by their linear text
	LostColumns    = ReasonColumns    // sections set to one column
	LostUnreadable = ReasonUnreadable // settings.xml replaced by the defaults
)

// editor is the state of one EditableCopy pass over a cloned document.
type editor struct {
	lost map[string]bool
	b    builder
	// acceptRev: the document is read-only for tracked changes the engine does not model, so the copy
	// accepts all of them. dropComm: the comments part could not be modelled, so the copy drops it.
	// Revisions and comments the engine models are kept.
	acceptRev, dropComm bool
	// light: a part other than the body (header, footer, notes): only revisions and comments are
	// handled, text boxes, equations and columns there do not stop an edit and are kept.
	light       bool
	deletedMark map[*xnode]bool
}

var revisionChanges = map[string]bool{
	"rPrChange": true, "pPrChange": true, "sectPrChange": true, "tblPrChange": true, "tcPrChange": true,
	"trPrChange": true, "tblGridChange": true, "numberingChange": true, "tblPrExChange": true,
	"cellIns": true, "cellDel": true, "cellMerge": true,
	"moveFromRangeStart": true, "moveFromRangeEnd": true, "moveToRangeStart": true, "moveToRangeEnd": true,
}

// EditableCopy returns a copy of the document that opens for editing, and the codes of what the copy
// does not keep (a stable list, in the order of the read-only reasons). The original package of the
// session is not touched. A document that is not read-only comes back as it is, with nothing lost.
// The copy is opened again before it is returned: if it is still read-only that is an error, never a
// copy that cannot be edited.
func (s *Session) EditableCopy() ([]byte, []string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, nil, invalid("the document is closed")
	}
	orig, err := s.pkg.Bytes()
	if err != nil {
		return nil, nil, wrapOPC(err)
	}
	if !s.readOnly {
		return orig, []string{}, nil
	}
	pkg, err := opc.Open(orig, DefaultLimits())
	if err != nil {
		return nil, nil, wrapOPC(err)
	}
	e := &editor{lost: map[string]bool{}}
	for _, r := range s.reasons {
		e.acceptRev = e.acceptRev || r == ReasonRevisions
		e.dropComm = e.dropComm || r == ReasonComments
	}
	root := s.root.clone()
	e.b = rootPrefixes(root)
	e.rewrite(root)
	if err := e.dropRelated(pkg, s.docPt); err != nil {
		return nil, nil, err
	}
	if err := pkg.SetPart(s.docPt, "", serialize(root)); err != nil {
		return nil, nil, wrapOPC(err)
	}
	if e.acceptRev || e.dropComm {
		if err := e.otherParts(pkg, s.docPt); err != nil {
			return nil, nil, err
		}
	}
	unreadable := false
	for _, r := range s.reasons {
		unreadable = unreadable || r == ReasonUnreadable
	}
	if err := e.fixSettings(pkg, s.docPt, unreadable); err != nil {
		return nil, nil, err
	}
	e.dropSignatures(pkg)
	out, err := pkg.Bytes()
	if err != nil {
		return nil, nil, wrapOPC(err)
	}
	if err := pkg.Check(); err != nil {
		return nil, nil, wrapOPC(err)
	}
	// The proof: the copy has to open for editing.
	ns, res, err := Open(out, DefaultLimits())
	if err != nil {
		return nil, nil, err
	}
	_ = ns.Close()
	if res.ReadOnly {
		return nil, nil, unsupported("the copy would still be read-only (%s)", strings.Join(res.Reasons, ", "))
	}
	var lost []string
	for _, c := range []string{LostRevisions, LostComments, LostProtected, LostSigned, LostTextBox, LostEquation, LostColumns, LostUnreadable} {
		if e.lost[c] {
			lost = append(lost, c)
		}
	}
	if lost == nil {
		lost = []string{}
	}
	return out, lost, nil
}

// rewrite applies the changes to the subtree of n.
func (e *editor) rewrite(n *xnode) {
	var kids []*xnode
	var carry []*xnode // content of a paragraph whose mark was deleted, for the next paragraph
	for i, k := range n.Kids {
		if k.isText() {
			kids = append(kids, k)
			continue
		}
		if e.acceptRev && e.dropped(k) {
			e.lost[LostRevisions] = true
			continue
		}
		repl, keep := e.node(k, n)
		if !keep {
			continue
		}
		if repl != nil {
			kids = append(kids, repl...)
			continue
		}
		before, tcBefore := len(k.Kids), countElems(k, "tc")
		e.rewrite(k)
		switch {
		case k.NS == nsW && k.Local == "r" && len(k.Kids) < before && onlyRPr(k):
			continue // the run held only what was removed (a comment reference)
		case k.NS == nsW && k.Local == "tr" && tcBefore > 0 && countElems(k, "tc") == 0:
			continue // every cell of the row was deleted
		case k.NS == nsW && k.Local == "tbl" && countElems(k, "tr") == 0:
			continue
		case k.is(nsW, "p"):
			if len(carry) > 0 {
				k.Kids = insertAfterPPr(k.Kids, carry)
				carry = nil
			}
			if e.deletedMark[k] && nextIsP(n.Kids[i+1:]) {
				carry = contentOf(k)
				continue
			}
		}
		kids = append(kids, k)
	}
	if len(carry) > 0 { // no paragraph follows: keep the content
		kids = append(kids, e.b.with(e.b.el("p"), carry...))
	}
	n.Kids = kids
}

func countElems(n *xnode, local string) int {
	c := 0
	for _, k := range n.Kids {
		if k.is(nsW, local) {
			c++
		}
	}
	return c
}

func nextIsP(rest []*xnode) bool {
	for _, k := range rest {
		if !k.isText() {
			return k.is(nsW, "p")
		}
	}
	return false
}

func contentOf(p *xnode) []*xnode {
	var out []*xnode
	for _, k := range p.Kids {
		if !k.is(nsW, "pPr") {
			out = append(out, k)
		}
	}
	return out
}

func insertAfterPPr(kids, add []*xnode) []*xnode {
	at := 0
	if len(kids) > 0 && kids[0].is(nsW, "pPr") {
		at = 1
	}
	out := append([]*xnode(nil), kids[:at]...)
	out = append(out, add...)
	return append(out, kids[at:]...)
}

// dropped tells whether an element goes away whole with its content: a row marked deleted, a cell
// marked deleted. It also notes a paragraph whose mark is deleted: its content joins the next one.
func (e *editor) dropped(k *xnode) bool {
	switch {
	case k.is(nsW, "tr"):
		return k.child(nsW, "trPr").child(nsW, "del") != nil
	case k.is(nsW, "tc"):
		return k.child(nsW, "tcPr").child(nsW, "cellDel") != nil
	case k.is(nsW, "p"):
		rpr := k.child(nsW, "pPr").child(nsW, "rPr")
		if rpr.child(nsW, "del") != nil || rpr.child(nsW, "moveFrom") != nil {
			if e.deletedMark == nil {
				e.deletedMark = map[*xnode]bool{}
			}
			e.deletedMark[k] = true
		}
	}
	return false
}

// onlyRPr tells whether a run is left with nothing but its properties.
func onlyRPr(r *xnode) bool {
	for _, c := range r.Kids {
		if !c.isText() && !c.is(nsW, "rPr") {
			return false
		}
	}
	return true
}

// node decides what happens to the element k, a child of parent: keep=false drops it, repl replaces
// it by other nodes (already final), and (nil, true) keeps it for the walk to go into.
func (e *editor) node(k, parent *xnode) (repl []*xnode, keep bool) {
	switch k.NS {
	case nsW:
		switch {
		case (k.Local == "ins" || k.Local == "moveTo" || k.Local == "del" || k.Local == "moveFrom" || revisionChanges[k.Local]) && !e.acceptRev:
			// A revision the engine models: kept.
		case (k.Local == "commentRangeStart" || k.Local == "commentRangeEnd" || k.Local == "commentReference") && !e.dropComm:
		case k.Local == "ins" || k.Local == "moveTo":
			e.lost[LostRevisions] = true
			if parent.Local == "rPr" || parent.Local == "trPr" {
				return nil, false
			}
			// An accepted insertion is its content.
			inner := &xnode{Kids: k.Kids}
			e.rewrite(inner)
			if inner.Kids == nil {
				inner.Kids = []*xnode{}
			}
			return inner.Kids, true
		case k.Local == "del" || k.Local == "moveFrom":
			e.lost[LostRevisions] = true
			return nil, false
		case revisionChanges[k.Local]:
			e.lost[LostRevisions] = true
			return nil, false
		case k.Local == "commentRangeStart" || k.Local == "commentRangeEnd":
			e.lost[LostComments] = true
			return nil, false
		case k.Local == "commentReference":
			e.lost[LostComments] = true
			return nil, false
		case k.Local == "r" && !e.light && hasTextBox(k):
			return e.textBoxRuns(k), true
		case k.Local == "txbxContent" && !e.light:
			e.lost[LostTextBox] = true
			return nil, false
		}
	case nsM:
		if !e.light && (k.Local == "oMath" || k.Local == "oMathPara") {
			e.lost[LostEquation] = true
			run := e.textRun(mathText(k))
			if parent.is(nsW, "p") || parent.is(nsW, "hyperlink") || parent.is(nsW, "ins") || parent.is(nsW, "sdtContent") {
				return []*xnode{run}, true
			}
			return []*xnode{e.b.with(e.b.el("p"), run)}, true
		}
	}
	if !e.light && isTextBoxMarker(k) {
		// A text box outside any run: dropped (its text is kept by the run case above when it is in one).
		e.lost[LostTextBox] = true
		return nil, false
	}
	return nil, true
}

func isTextBoxMarker(k *xnode) bool {
	return (k.NS == nsWPS && k.Local == "txbx") || (k.NS == nsV && k.Local == "textbox") || (k.NS == nsW && k.Local == "txbxContent")
}

func hasTextBox(n *xnode) bool {
	found := false
	n.walk(func(e *xnode) {
		if isTextBoxMarker(e) {
			found = true
		}
	})
	return found
}

// textBoxRuns replaces a run that holds a text box (or a shape with text) by plain runs with the
// text of the box: the paragraphs of its first content (not of the fallback copy of it), separated
// by line breaks.
func (e *editor) textBoxRuns(run *xnode) []*xnode {
	e.lost[LostTextBox] = true
	var paras []string
	var visit func(n *xnode)
	visit = func(n *xnode) {
		for _, k := range n.Kids {
			switch {
			case k.isText():
			case k.Local == "Fallback":
				// the same box drawn for older readers
			case k.is(nsW, "txbxContent"):
				for _, p := range k.Kids {
					if !p.isText() {
						paras = append(paras, textOf(p, false))
					}
				}
			default:
				visit(k)
			}
		}
	}
	visit(run)
	var kids []*xnode
	for i, p := range paras {
		if p == "" {
			continue
		}
		if i > 0 && len(kids) > 0 {
			kids = append(kids, e.b.el("br"))
		}
		kids = append(kids, e.b.text("t", p))
	}
	if len(kids) == 0 {
		return []*xnode{}
	}
	return []*xnode{e.b.with(e.b.el("r"), kids...)}
}

func (e *editor) textRun(text string) *xnode {
	return e.b.with(e.b.el("r"), e.b.text("t", text))
}

func mathText(n *xnode) string {
	var sb strings.Builder
	n.walk(func(x *xnode) {
		if x.NS == nsM && x.Local == "t" {
			sb.WriteString(textKids(x))
		}
	})
	return sb.String()
}

// otherParts accepts the revisions and drops the comment anchors of the headers, footers and notes.
func (e *editor) otherParts(pkg *opc.Package, docPt string) error {
	rels, err := pkg.Rels(docPt)
	if err != nil {
		return wrapOPC(err)
	}
	e.light = true
	defer func() { e.light = false }()
	seen := map[string]bool{}
	for _, r := range rels {
		seg := r.Type[strings.LastIndex(r.Type, "/")+1:]
		switch seg {
		case "header", "footer", "footnotes", "endnotes":
		default:
			continue
		}
		t, ok := opc.ResolveTarget(docPt, r)
		if !ok || seen[t] || !pkg.Has(t) {
			continue
		}
		seen[t] = true
		b, err := pkg.ReadPart(t)
		if err != nil {
			continue
		}
		root, err := parseXML(b, maxDocXMLNode)
		if err != nil {
			continue
		}
		e.b = rootPrefixes(root)
		orig := serialize(root)
		e.rewrite(root)
		if out := serialize(root); !bytes.Equal(out, orig) {
			if err := pkg.SetPart(t, "", out); err != nil {
				return wrapOPC(err)
			}
		}
	}
	return nil
}

// dropRelated removes the comment parts (and their relationships) of the document.
func (e *editor) dropRelated(pkg *opc.Package, docPt string) error {
	rels, err := pkg.Rels(docPt)
	if err != nil {
		return wrapOPC(err)
	}
	kept := rels[:0:0]
	changed := false
	for _, r := range rels {
		seg := r.Type
		if i := strings.LastIndex(seg, "/"); i >= 0 {
			seg = seg[i+1:]
		}
		if e.dropComm && strings.HasPrefix(strings.ToLower(seg), "comments") {
			if t, ok := opc.ResolveTarget(docPt, r); ok {
				pkg.DeletePart(t)
			}
			e.lost[LostComments] = true
			changed = true
			continue
		}
		kept = append(kept, r)
	}
	if changed {
		return wrapOPC(pkg.SetRels(docPt, kept))
	}
	return nil
}

// fixSettings lifts what settings.xml enforces: track changes, protection; an unreadable one is
// replaced by an empty settings part.
func (e *editor) fixSettings(pkg *opc.Package, docPt string, reset bool) error {
	r, ok := findRel(pkg, docPt, "/settings")
	if !ok {
		return nil
	}
	t, ok := opc.ResolveTarget(docPt, r)
	if !ok || !pkg.Has(t) {
		return nil
	}
	b, err := pkg.ReadPart(t)
	var root *xnode
	if err == nil {
		root, err = parseXML(b, maxDocXMLNode)
	}
	if reset || err != nil || root == nil || !root.is(nsW, "settings") {
		e.lost[LostUnreadable] = true
		fresh := &xnode{Prefix: "w", Local: "settings", NS: nsW, Attr: []xattr{{Prefix: "xmlns", Local: "w", Value: nsW}}}
		return wrapOPC(pkg.SetPart(t, "", serialize(fresh)))
	}
	changed := false
	kids := root.Kids[:0:0]
	for _, k := range root.Kids {
		switch {
		case k.is(nsW, "trackRevisions") && flagOn(k) && e.acceptRev:
			e.lost[LostRevisions] = true
			changed = true
			continue
		case k.is(nsW, "documentProtection"):
			if v, has := k.wattr("enforcement"); has && isTrue(v) && v != "" {
				e.lost[LostProtected] = true
				changed = true
				continue
			}
		}
		kids = append(kids, k)
	}
	if !changed {
		return nil
	}
	root.Kids = kids
	return wrapOPC(pkg.SetPart(t, "", serialize(root)))
}

// dropSignatures removes the digital signature parts and the relationships to them.
func (e *editor) dropSignatures(pkg *opc.Package) {
	for _, n := range pkg.Names() {
		if strings.HasPrefix(strings.ToLower(n), "_xmlsignatures/") {
			pkg.DeletePart(n)
			e.lost[LostSigned] = true
		}
	}
	if rels, err := pkg.Rels(""); err == nil {
		kept := rels[:0:0]
		for _, r := range rels {
			if strings.Contains(r.Type, "/digital-signature/") {
				e.lost[LostSigned] = true
				continue
			}
			kept = append(kept, r)
		}
		if len(kept) != len(rels) {
			_ = pkg.SetRels("", kept)
		}
	}
}
