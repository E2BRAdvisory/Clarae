package docx

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"clarae/apps/desktop/internal/office/opc"
)

// Comments (ADR-0076, schema.md). word/comments.xml is read into a list of Comment; commentsExtended
// gives the replies (parentId) and the resolved flag (done). The anchors in the text are the mark
// "comment" and the node comment_anchor. SaveWith writes the list back: a comment whose text did not
// change keeps its XML as it was, and the parts commentsIds and commentsExtensible, when the document
// has them, are kept in step.

const (
	nsW14    = "http://schemas.microsoft.com/office/word/2010/wordml"
	nsW15    = "http://schemas.microsoft.com/office/word/2012/wordml"
	nsW16cid = "http://schemas.microsoft.com/office/word/2016/wordml/cid"
	nsW16cex = "http://schemas.microsoft.com/office/word/2018/wordml/cex"

	relCommentsExt        = "http://schemas.microsoft.com/office/2011/relationships/commentsExtended"
	ctCommentsPart        = "application/vnd.openxmlformats-officedocument.wordprocessingml.comments+xml"
	ctCommentsExtPart     = "application/vnd.openxmlformats-officedocument.wordprocessingml.commentsExtended+xml"
	maxComments           = 20000
	maxCommentTextBytes   = 256 << 10
	firstGeneratedParaID  = 0x1A000000
	firstGeneratedDurable = 0x2B000000
)

// Comment is a comment of the margin. ID is the one the frontend uses in the "comment" marks: the
// w:id of the file for the comments it has, any unique string for a new one. Text is plain text, a
// newline between paragraphs; ParentID names the comment this one replies to.
type Comment struct {
	ID       string `json:"id"`
	Author   string `json:"author"`
	Initials string `json:"initials,omitempty"`
	Date     string `json:"date,omitempty"`
	Text     string `json:"text"`
	ParentID string `json:"parentId,omitempty"`
	Done     bool   `json:"done,omitempty"`
}

type commentItem struct {
	el     *xnode // the w:comment
	wid    string // its w:id
	paraID string // w14:paraId of its last paragraph, "" when it has none
	c      Comment
}

type extFile struct {
	name string
	root *xnode
}

type commentState struct {
	part     string
	root     *xnode
	items    map[string]*commentItem // by the id of the frontend
	order    []string
	list     []Comment
	baseline string
	ext      *extFile // commentsExtended
	ids      *extFile // commentsIds
	exe      *extFile // commentsExtensible
}

func lastPara(el *xnode) *xnode {
	var p *xnode
	for _, k := range el.Kids {
		if k.is(nsW, "p") {
			p = k
		}
	}
	return p
}

func paraIDOf(p *xnode) string {
	if p == nil {
		return ""
	}
	for _, a := range p.Attr {
		if a.Local == "paraId" && a.Prefix != "xmlns" {
			return strings.ToUpper(a.Value)
		}
	}
	return ""
}

func commentText(el *xnode) string {
	var lines []string
	for _, k := range el.Kids {
		if k.is(nsW, "p") {
			lines = append(lines, textOf(k, false))
		}
	}
	return strings.Join(lines, "\n")
}

// readExt reads an optional part the comments come with. ok is false when the part exists but cannot
// be read (then the comments are not edited).
func (s *Session) readExt(typ, rootName string) (f *extFile, ok bool) {
	r, found := findRel(s.pkg, s.docPt, typ)
	if !found {
		return nil, true
	}
	t, resolved := opc.ResolveTarget(s.docPt, r)
	if !resolved || !s.pkg.Has(t) {
		return nil, true
	}
	b, err := s.pkg.ReadPart(t)
	if err != nil {
		return nil, false
	}
	root, err := parseXML(b, maxDocXMLNode)
	if err != nil || root.Local != rootName {
		return nil, false
	}
	return &extFile{name: t, root: root}, true
}

// readComments reads the comments part. A part the engine cannot read leaves the document read-only
// (cmtBad, ReasonComments).
func (s *Session) readComments() {
	st := &commentState{items: map[string]*commentItem{}, list: []Comment{}, baseline: "[]"}
	s.cmt = st
	r, ok := findRel(s.pkg, s.docPt, "/comments")
	if !ok {
		return
	}
	t, ok := opc.ResolveTarget(s.docPt, r)
	if !ok || !s.pkg.Has(t) {
		return
	}
	b, err := s.pkg.ReadPart(t)
	var root *xnode
	if err == nil {
		root, err = parseXML(b, maxDocXMLNode)
	}
	if err != nil || !root.is(nsW, "comments") {
		s.cmtBad = true
		return
	}
	var okExt, okIDs, okExe bool
	st.ext, okExt = s.readExt("/commentsExtended", "commentsEx")
	st.ids, okIDs = s.readExt("/commentsIds", "commentsIds")
	st.exe, okExe = s.readExt("/commentsExtensible", "commentsExtensible")
	if !okExt || !okIDs || !okExe {
		s.cmtBad = true
		return
	}
	st.part, st.root = t, root
	type exInfo struct {
		parent string
		done   bool
	}
	ex := map[string]exInfo{}
	if st.ext != nil {
		for _, e := range st.ext.root.elems() {
			if e.Local == "commentEx" {
				ex[strings.ToUpper(attrOf(e, "paraId"))] = exInfo{strings.ToUpper(attrOf(e, "paraIdParent")), isTrue(attrOf(e, "done"))}
			}
		}
	}
	byPara := map[string]string{}
	for _, el := range root.elems() {
		if !el.is(nsW, "comment") {
			continue
		}
		id, has := el.wattr("id")
		if !has || id == "" || len(id) > 64 || st.items[id] != nil || len(st.items) >= maxComments {
			s.cmtBad = true
			return
		}
		it := &commentItem{el: el, wid: id, paraID: paraIDOf(lastPara(el))}
		it.c = Comment{ID: id, Text: commentText(el)}
		it.c.Author, _ = el.wattr("author")
		it.c.Initials, _ = el.wattr("initials")
		it.c.Date, _ = el.wattr("date")
		st.items[id] = it
		st.order = append(st.order, id)
		if it.paraID != "" {
			byPara[it.paraID] = id
		}
	}
	for _, id := range st.order {
		it := st.items[id]
		if e, ok := ex[it.paraID]; ok && it.paraID != "" {
			it.c.Done = e.done
			if p := byPara[e.parent]; p != "" && p != id {
				it.c.ParentID = p
			}
		}
		st.list = append(st.list, it.c)
	}
	if j, err := json.Marshal(st.list); err == nil {
		st.baseline = string(j)
	}
}

// checkComments validates the list SaveWith is given and returns the w:id of each comment (by the id
// of the frontend): the one it has, or a new one for a comment the document does not have yet.
func (s *Session) checkComments(in []Comment) (map[string]string, error) {
	st := s.cmt
	if len(in) > maxComments {
		return nil, tooLarge("%d comments", len(in))
	}
	seen := map[string]bool{}
	for _, c := range in {
		switch {
		case c.ID == "" || len(c.ID) > 64 || hasControl(c.ID):
			return nil, invalid("a comment has an empty, too long or malformed id")
		case seen[c.ID]:
			return nil, invalid("two comments have the id %q", c.ID)
		case len(c.Author) > 255 || hasControl(c.Author) || len(c.Initials) > 32 || hasControl(c.Initials):
			return nil, invalid("the author or initials of comment %q are too long or malformed", c.ID)
		case len(c.Text) > maxCommentTextBytes:
			return nil, tooLarge("the text of comment %q is %d bytes", c.ID, len(c.Text))
		case !utf8.ValidString(c.Text):
			return nil, invalid("the text of comment %q is not valid UTF-8", c.ID)
		}
		seen[c.ID] = true
	}
	parent := make(map[string]string, len(in))
	for _, c := range in {
		parent[c.ID] = c.ParentID
	}
	for _, c := range in {
		steps := 0
		for p := c.ParentID; p != ""; p = parent[p] {
			steps++
			if !seen[p] || p == c.ID || steps > len(in) {
				return nil, invalid("comment %q replies to a comment that does not exist, to itself or in a loop", c.ID)
			}
		}
	}
	// The w:id of each comment.
	ids := map[string]string{}
	used := map[int]bool{}
	for _, it := range st.items {
		if v, ok := atoiStrict(it.wid); ok {
			used[v] = true
		}
	}
	next := 0
	for _, it := range st.items {
		if v, ok := atoiStrict(it.wid); ok && v >= next {
			next = v + 1
		}
	}
	for _, c := range in {
		if it := st.items[c.ID]; it != nil {
			ids[c.ID] = it.wid
		}
	}
	for _, c := range in {
		if ids[c.ID] != "" {
			continue
		}
		if v, ok := atoiStrict(c.ID); ok && v >= 0 && v <= maxAnnoID && strconv.Itoa(v) == c.ID && !used[v] {
			used[v] = true
			ids[c.ID] = c.ID
			continue
		}
		for used[next] {
			next++
		}
		used[next] = true
		ids[c.ID] = strconv.Itoa(next)
	}
	return ids, nil
}

// commentIDsChanged tells whether the list has other comments than the session: the body then has to
// be written again (anchors of the new replies, anchors of the removed comments).
func (s *Session) commentIDsChanged(in []Comment) bool {
	if len(in) != len(s.cmt.items) {
		return true
	}
	for _, c := range in {
		if s.cmt.items[c.ID] == nil {
			return true
		}
	}
	return false
}

// planAnchors finds the first and the last node of the document that carry each comment and
// prepares the range markers the writer puts there. A new reply that has no anchor of its own is
// anchored where its parent is. It fails for a new comment that is anchored nowhere.
func (w *writer) planAnchors(doc *Node, in []Comment, ids map[string]string) error {
	first, last := map[string]*Node{}, map[string]*Node{}
	var order []string
	visit := func(n *Node) {
		see := func(id string) {
			if ids[id] == "" {
				return
			}
			if first[id] == nil {
				first[id] = n
				order = append(order, id)
			}
			last[id] = n
		}
		for _, m := range n.Marks {
			if m.Type == MarkComment {
				see(m.str("id"))
			}
		}
		if n.Type == NodeCommentAnchor {
			see(n.str("id"))
		}
	}
	walkDoc(doc, visit)
	parent := make(map[string]string, len(in))
	for _, c := range in {
		parent[c.ID] = c.ParentID
	}
	w.cStart, w.cEnd = map[*Node][]string{}, map[*Node][]string{}
	for _, id := range order {
		w.cStart[first[id]] = append(w.cStart[first[id]], ids[id])
		w.cEnd[last[id]] = append(w.cEnd[last[id]], ids[id])
	}
	for _, c := range in {
		if first[c.ID] != nil {
			continue
		}
		if c.ParentID != "" {
			// The nearest ancestor that is anchored (the thread was checked: no loops).
			p := c.ParentID
			for p != "" && first[p] == nil {
				p = parent[p]
			}
			if f := first[p]; p != "" && f != nil {
				w.cStart[f] = append(w.cStart[f], ids[c.ID])
				w.cEnd[last[p]] = append(w.cEnd[last[p]], ids[c.ID])
				continue
			}
		}
		if w.s.cmt.items[c.ID] == nil && c.ParentID == "" {
			return invalid("comment %q is not anchored in the document", c.ID)
		}
	}
	return nil
}

// walkDoc visits nodes in document order.
func walkDoc(n *Node, f func(*Node)) {
	if n == nil {
		return
	}
	f(n)
	for _, c := range n.Content {
		walkDoc(c, f)
	}
}

func (w *writer) commentRefRun(id string) *xnode {
	r := w.b.el("r")
	if w.s.styles.byID["CommentReference"] != nil {
		r.Kids = append(r.Kids, w.b.with(w.b.el("rPr"), w.b.el("rStyle", "val", "CommentReference")))
	}
	r.Kids = append(r.Kids, w.b.el("commentReference", "id", id))
	return r
}

// commentEdges are the range markers (and the reference runs) to write before and after a node.
func (w *writer) commentEdges(x *Node) (starts, ends []*xnode) {
	for _, id := range w.cStart[x] {
		starts = append(starts, w.b.el("commentRangeStart", "id", id))
	}
	for _, id := range w.cEnd[x] {
		ends = append(ends, w.b.el("commentRangeEnd", "id", id), w.commentRefRun(id))
	}
	return starts, ends
}

// paraIDs are the w14:paraId of the paragraphs the session knows of.
func (s *Session) paraIDs() map[string]bool {
	used := map[string]bool{}
	add := func(root *xnode) {
		root.walk(func(e *xnode) {
			if e.NS == nsW && e.Local == "p" {
				if id := paraIDOf(e); id != "" {
					used[id] = true
				}
			}
		})
	}
	add(s.root)
	if s.cmt != nil {
		add(s.cmt.root)
	}
	for _, np := range s.notes {
		add(np.root)
	}
	return used
}

type cmtOut struct {
	parts  []hfWrite
	commit []func()
}

type outComment struct {
	c    Comment
	el   *xnode
	wid  string
	para string
	it   *commentItem
}

func setAttrOrDrop(el *xnode, b builder, local, v string) {
	for i, a := range el.Attr {
		if a.Local == local && a.Prefix != "xmlns" {
			if v == "" {
				el.Attr = append(el.Attr[:i:i], el.Attr[i+1:]...)
			} else {
				el.Attr[i].Value = v
			}
			return
		}
	}
	if v != "" {
		el.Attr = append(el.Attr, xattr{Prefix: b.apfx, Local: local, NS: nsW, Value: v})
	}
}

func (s *Session) freePartName(dir, base, ext string) string {
	for i := 0; ; i++ {
		n := dir + base + ext
		if i > 0 {
			n = dir + base + strconv.Itoa(i) + ext
		}
		if !s.pkg.Has(n) && !s.stashHasPart(n) {
			return n
		}
	}
}

// commentContent writes the paragraphs of a comment from its text. The first paragraph keeps the
// properties and the annotation reference of the comment as it was (or gets the ones Word writes).
func (s *Session) commentContent(b builder, old *xnode, text, lastParaID string, paraAttr func(string) xattr) []*xnode {
	var pPr, annot *xnode
	if old != nil {
		if p := func() *xnode {
			for _, k := range old.Kids {
				if k.is(nsW, "p") {
					return k
				}
			}
			return nil
		}(); p != nil {
			if pp := p.child(nsW, "pPr"); pp != nil {
				pPr = pp.clone()
			}
			for _, k := range p.Kids {
				if k.is(nsW, "r") && k.child(nsW, "annotationRef") != nil {
					annot = k.clone()
					break
				}
			}
		}
	} else {
		if s.styles.byID["CommentText"] != nil {
			pPr = b.with(b.el("pPr"), b.el("pStyle", "val", "CommentText"))
		}
		annot = b.el("r")
		if s.styles.byID["CommentReference"] != nil {
			annot.Kids = append(annot.Kids, b.with(b.el("rPr"), b.el("rStyle", "val", "CommentReference")))
		}
		annot.Kids = append(annot.Kids, b.el("annotationRef"))
	}
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(text)
	lines := strings.Split(text, "\n")
	var out []*xnode
	for i, line := range lines {
		p := b.el("p")
		if i == len(lines)-1 && lastParaID != "" {
			p.Attr = append(p.Attr, paraAttr(lastParaID))
		}
		if pPr != nil {
			p.Kids = append(p.Kids, pPr.clone())
		}
		if i == 0 && annot != nil {
			p.Kids = append(p.Kids, annot.clone())
		}
		if line != "" {
			var kids []*xnode
			var cur strings.Builder
			flush := func() {
				if cur.Len() > 0 {
					kids = append(kids, b.text("t", cur.String()))
					cur.Reset()
				}
			}
			for _, r := range line {
				switch {
				case r == '\t':
					flush()
					kids = append(kids, b.el("tab"))
				case validXMLRune(r):
					cur.WriteRune(r)
				}
			}
			flush()
			p.Kids = append(p.Kids, b.with(b.el("r"), kids...))
		}
		out = append(out, p)
	}
	return out
}

// planComments computes the writes for the comments parts. It changes nothing of the session: the
// functions in the result's commit do, once the package has been written.
func (s *Session) planComments(in []Comment, ids map[string]string, w *writer) (*cmtOut, error) {
	st := s.cmt
	out := &cmtOut{}
	jb, err := json.Marshal(in)
	if err != nil {
		return nil, invalid("the comments cannot be encoded: %v", err)
	}
	canon := string(jb)
	if canon == st.baseline {
		return out, nil
	}
	isNew := st.root == nil
	var root *xnode
	if isNew {
		root = &xnode{Prefix: "w", Local: "comments", NS: nsW, Attr: []xattr{{Prefix: "xmlns", Local: "w", Value: nsW}}}
	} else {
		root = st.root.clone()
	}
	b := rootPrefixes(root)
	w14 := ""
	paraAttr := func(v string) xattr {
		if w14 == "" {
			w14 = declarePrefix(root, nsW14, "w14")
		}
		return xattr{Prefix: w14, Local: "paraId", NS: nsW14, Value: v}
	}
	used := s.paraIDs()
	nextPara := uint32(firstGeneratedParaID)
	genPara := func() string {
		for {
			nextPara++
			id := fmt.Sprintf("%08X", nextPara)
			if !used[id] {
				used[id] = true
				return id
			}
		}
	}
	usedDur := map[string]bool{}
	for _, f := range []*extFile{st.ids, st.exe} {
		if f != nil {
			f.root.walk(func(e *xnode) {
				if v := attrOf(e, "durableId"); v != "" {
					usedDur[strings.ToUpper(v)] = true
				}
			})
		}
	}
	nextDur := uint32(firstGeneratedDurable)
	genDur := func() string {
		for {
			nextDur++
			id := fmt.Sprintf("%08X", nextDur)
			if !usedDur[id] {
				usedDur[id] = true
				return id
			}
		}
	}
	isParent := map[string]bool{}
	for _, c := range in {
		if c.ParentID != "" {
			isParent[c.ParentID] = true
		}
	}
	listed := map[string]bool{}
	for _, c := range in {
		listed[c.ID] = true
	}
	var items []*outComment
	byPara := map[string]*outComment{}
	byID := map[string]*outComment{}
	for _, c := range in {
		it := st.items[c.ID]
		oc := &outComment{c: c, wid: ids[c.ID], it: it}
		if it != nil {
			oc.el = it.el.clone()
			oc.para = it.paraID
			if c.Author != it.c.Author {
				a := c.Author
				if a == "" {
					a = "Unknown"
				}
				setAttrOrDrop(oc.el, b, "author", a)
			}
			if c.Initials != it.c.Initials {
				setAttrOrDrop(oc.el, b, "initials", c.Initials)
			}
			if c.Date != it.c.Date {
				d := c.Date
				if !validDate(d) {
					d = ""
				}
				setAttrOrDrop(oc.el, b, "date", d)
			}
			if c.Text != it.c.Text {
				oc.el.Kids = s.commentContent(b, it.el, c.Text, it.paraID, paraAttr)
			}
		} else {
			author := c.Author
			if author == "" {
				author = "Unknown"
			}
			oc.el = b.el("comment", "id", oc.wid, "author", author)
			if c.Initials != "" {
				oc.el.Attr = append(oc.el.Attr, xattr{Prefix: b.apfx, Local: "initials", NS: nsW, Value: c.Initials})
			}
			if validDate(c.Date) {
				oc.el.Attr = append(oc.el.Attr, xattr{Prefix: b.apfx, Local: "date", NS: nsW, Value: c.Date})
			}
			needs := c.ParentID != "" || c.Done || isParent[c.ID] || st.ids != nil
			if needs {
				oc.para = genPara()
			}
			oc.el.Kids = s.commentContent(b, nil, c.Text, oc.para, paraAttr)
		}
		if oc.para == "" && (c.ParentID != "" || c.Done || isParent[c.ID]) {
			// An old comment that now takes part in a thread: its last paragraph gets an id.
			oc.para = genPara()
			p := lastPara(oc.el)
			if p == nil {
				p = b.el("p")
				oc.el.Kids = append(oc.el.Kids, p)
			}
			p.Attr = append(p.Attr, paraAttr(oc.para))
		}
		items = append(items, oc)
		byID[c.ID] = oc
		if oc.para != "" {
			byPara[oc.para] = oc
		}
	}
	deletedPara := map[string]bool{}
	for _, id := range st.order {
		if !listed[id] {
			if p := st.items[id].paraID; p != "" {
				deletedPara[p] = true
			}
		}
	}
	// What the part holds besides the comments (extensions) stays, before the comments.
	var other []*xnode
	for _, k := range root.Kids {
		if k.isText() || !k.is(nsW, "comment") {
			other = append(other, k)
		}
	}
	root.Kids = other
	for _, oc := range items {
		root.Kids = append(root.Kids, oc.el)
	}
	// Parts that are created need a relationship from the document.
	addRel := func(typ, name string) {
		w.rels = append(w.rels, opc.Relationship{ID: w.newRelID(), Type: typ, Target: relTarget(s.docPt, name)})
		w.relsDirty = true
	}
	name := st.part
	ct := ""
	if isNew {
		name = s.freePartName("word/", "comments", ".xml")
		ct = ctCommentsPart
		addRel(relComments, name)
	}
	out.parts = append(out.parts, hfWrite{name: name, ct: ct, data: serialize(root)})

	// commentsExtended: replies and the resolved flag.
	wantExt := false
	for _, oc := range items {
		if oc.c.ParentID != "" || oc.c.Done {
			wantExt = true
		}
	}
	var extRoot *xnode
	switch {
	case st.ext != nil:
		extRoot = st.ext.root.clone()
	case wantExt:
		extRoot = &xnode{Prefix: "w15", Local: "commentsEx", NS: nsW15, Attr: []xattr{{Prefix: "xmlns", Local: "w15", Value: nsW15}}}
	}
	extName := ""
	if extRoot != nil {
		p15 := declarePrefix(extRoot, nsW15, "w15")
		ea := func(local, v string) xattr { return xattr{Prefix: p15, Local: local, NS: nsW15, Value: v} }
		handled := map[string]bool{}
		var kids []*xnode
		for _, e := range extRoot.Kids {
			if e.isText() || e.Local != "commentEx" {
				kids = append(kids, e)
				continue
			}
			pid := strings.ToUpper(attrOf(e, "paraId"))
			if deletedPara[pid] {
				continue
			}
			if oc := byPara[pid]; oc != nil {
				handled[pid] = true
				if oc.it == nil || oc.c.Done != oc.it.c.Done {
					setExtAttr(e, p15, "done", map[bool]string{true: "1", false: "0"}[oc.c.Done])
				}
				if oc.it == nil || oc.c.ParentID != oc.it.c.ParentID {
					pp := ""
					if p := byID[oc.c.ParentID]; p != nil {
						pp = p.para
					}
					setExtAttr(e, p15, "paraIdParent", pp)
				}
			}
			kids = append(kids, e)
		}
		for _, oc := range items {
			if oc.para == "" || handled[oc.para] || (oc.c.ParentID == "" && !oc.c.Done) {
				continue
			}
			e := &xnode{Prefix: p15, Local: "commentEx", NS: nsW15, Attr: []xattr{ea("paraId", oc.para)}}
			if p := byID[oc.c.ParentID]; p != nil && p.para != "" {
				e.Attr = append(e.Attr, ea("paraIdParent", p.para))
			}
			e.Attr = append(e.Attr, ea("done", map[bool]string{true: "1", false: "0"}[oc.c.Done]))
			kids = append(kids, e)
		}
		extRoot.Kids = kids
		if st.ext != nil {
			extName = st.ext.name
			out.parts = append(out.parts, hfWrite{name: extName, data: serialize(extRoot)})
		} else {
			extName = s.freePartName("word/", "commentsExtended", ".xml")
			addRel(relCommentsExt, extName)
			out.parts = append(out.parts, hfWrite{name: extName, ct: ctCommentsExtPart, data: serialize(extRoot)})
		}
	}

	// commentsIds and commentsExtensible, when the document has them.
	var idsRoot, exeRoot *xnode
	removedDur := map[string]bool{}
	if st.ids != nil {
		idsRoot = st.ids.root.clone()
		p16 := declarePrefix(idsRoot, nsW16cid, "w16cid")
		var kids []*xnode
		for _, e := range idsRoot.Kids {
			if !e.isText() && e.Local == "commentId" && deletedPara[strings.ToUpper(attrOf(e, "paraId"))] {
				removedDur[strings.ToUpper(attrOf(e, "durableId"))] = true
				continue
			}
			kids = append(kids, e)
		}
		for _, oc := range items {
			if oc.it == nil && oc.para != "" {
				dur := genDur()
				kids = append(kids, &xnode{Prefix: p16, Local: "commentId", NS: nsW16cid, Attr: []xattr{
					{Prefix: p16, Local: "paraId", NS: nsW16cid, Value: oc.para},
					{Prefix: p16, Local: "durableId", NS: nsW16cid, Value: dur}}})
				if st.exe != nil {
					if exeRoot == nil {
						exeRoot = st.exe.root.clone()
					}
					p := declarePrefix(exeRoot, nsW16cex, "w16cex")
					e := &xnode{Prefix: p, Local: "commentExtensible", NS: nsW16cex, Attr: []xattr{{Prefix: p, Local: "durableId", NS: nsW16cex, Value: dur}}}
					if strings.HasSuffix(oc.c.Date, "Z") && validDate(oc.c.Date) {
						e.Attr = append(e.Attr, xattr{Prefix: p, Local: "dateUtc", NS: nsW16cex, Value: oc.c.Date})
					}
					exeRoot.Kids = append(exeRoot.Kids, e)
				}
			}
		}
		idsRoot.Kids = kids
		out.parts = append(out.parts, hfWrite{name: st.ids.name, data: serialize(idsRoot)})
	}
	if st.exe != nil && (len(removedDur) > 0 || exeRoot != nil) {
		if exeRoot == nil {
			exeRoot = st.exe.root.clone()
		}
		var kids []*xnode
		for _, e := range exeRoot.Kids {
			if !e.isText() && e.Local == "commentExtensible" && removedDur[strings.ToUpper(attrOf(e, "durableId"))] {
				continue
			}
			kids = append(kids, e)
		}
		exeRoot.Kids = kids
		out.parts = append(out.parts, hfWrite{name: st.exe.name, data: serialize(exeRoot)})
	}
	out.commit = append(out.commit, func() {
		st.part, st.root = name, root
		st.items = map[string]*commentItem{}
		st.order = st.order[:0:0]
		for _, oc := range items {
			st.items[oc.c.ID] = &commentItem{el: oc.el, wid: oc.wid, paraID: oc.para, c: oc.c}
			st.order = append(st.order, oc.c.ID)
		}
		st.list = append([]Comment{}, in...)
		st.baseline = canon
		if extRoot != nil {
			st.ext = &extFile{name: extName, root: extRoot}
		}
		if idsRoot != nil {
			st.ids = &extFile{name: st.ids.name, root: idsRoot}
		}
		if exeRoot != nil {
			st.exe = &extFile{name: st.exe.name, root: exeRoot}
		}
	})
	return out, nil
}

func setExtAttr(e *xnode, prefix, local, v string) {
	for i, a := range e.Attr {
		if a.Local == local && a.Prefix != "xmlns" {
			if v == "" {
				e.Attr = append(e.Attr[:i:i], e.Attr[i+1:]...)
			} else {
				e.Attr[i].Value = v
			}
			return
		}
	}
	if v != "" {
		e.Attr = append(e.Attr, xattr{Prefix: prefix, Local: local, NS: nsW15, Value: v})
	}
}
