package pptx

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"clarae/apps/desktop/internal/office/opc"
)

// Writing comments (ADR-0080, M45).
//
// A save writes comments in the modern format (ppt/comments/modernComment_*.xml, ppt/authors.xml): it
// carries everything the model has (replies, resolved status, anchor on a shape or a position) and
// the legacy one does not. The comments of a slide are rewritten only when the model changes them
// (an unchanged slide keeps its parts byte for byte). Then:
//   - a comment that the modern part of the slide already has is edited in place: only what differs
//     from the model that was read is written, the rest of its element (rich text, mentions, extension
//     lists) stays;
//   - a comment that comes from a legacy part is written as a new modern comment (author, date, text,
//     position and thread are carried over), and the legacy part is dropped from the slide, with its
//     extension elements. Nothing is converted until the comments of that slide are changed;
//   - a new comment gets a GUID id and its author a GUID in ppt/authors.xml (created when the file has
//     none); the slide gets the p14:creationId the modern markers need, and a shape that carries a
//     comment gets its a16:creationId, when they are missing.

const (
	cmLstXML   = xmlDecl + "<p188:cmLst xmlns:a=\"" + nsA + "\" xmlns:r=\"" + nsR + "\" xmlns:p188=\"" + ns188 + "\"/>"
	authorsXML = xmlDecl + "<p188:authorLst xmlns:a=\"" + nsA + "\" xmlns:r=\"" + nsR + "\" xmlns:p188=\"" + ns188 + "\"/>"

	slideCreationURI = "{BB962C8B-B14F-4D97-AF65-F5344CB8AC3E}"
	shapeCreationURI = "{FF2B5EF4-FFF2-40B4-BE49-F238E27FC236}"
)

var (
	orderCm     = []string{"sldMkLst", "deMkLst", "txMkLst", "unknownAnchor", "pos", "replyLst", "txBody", "extLst"}
	cmAnchorSet = map[string]bool{"sldMkLst": true, "deMkLst": true, "txMkLst": true, "unknownAnchor": true, "pos": true}
)

func elemNS(prefix, space, local string, kv ...string) *node {
	n := &node{kind: kElem, space: space, prefix: prefix, local: local}
	for i := 0; i+1 < len(kv); i += 2 {
		n.attrs = append(n.attrs, attr{local: kv[i], value: kv[i+1]})
	}
	return n
}

func declareNS(n *node, prefix, uri string) {
	n.attrs = append(n.attrs, attr{prefix: "xmlns", local: prefix, value: uri})
}

// guidFrom is a GUID in braces derived from a seed: ids that must be stable and unique, with no
// random source in the engine.
func guidFrom(seed string) string {
	h := sha256.Sum256([]byte(seed))
	b := h[:16]
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("{%X-%X-%X-%X-%X}", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// normGUID returns s upper-cased when it is a GUID in braces.
func normGUID(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if len(s) != 38 || s[0] != '{' || s[37] != '}' {
		return "", false
	}
	for i := 1; i < 37; i++ {
		c := s[i]
		switch i {
		case 9, 14, 19, 24:
			if c != '-' {
				return "", false
			}
		default:
			if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
				return "", false
			}
		}
	}
	return strings.ToUpper(s), true
}

func initialsOf(name string) string {
	var sb strings.Builder
	for i, w := range strings.Fields(name) {
		if i >= 2 {
			break
		}
		r, _ := utf8.DecodeRuneInString(w)
		sb.WriteString(strings.ToUpper(string(r)))
	}
	return sb.String()
}

// commentState is what one save knows of the comment authors and ids of the package.
type commentState struct {
	authorsPart string
	authors     *node // root of ppt/authors.xml, nil while the file has none
	dirty       bool
	byName      map[string]string
	ids         map[string]bool // author ids
	used        map[string]bool // comment and reply ids of the package
}

func (s *saver) commentState() (*commentState, error) {
	if s.cmt != nil {
		return s.cmt, nil
	}
	cs := &commentState{byName: map[string]string{}, ids: map[string]bool{}, used: map[string]bool{}}
	for _, rl := range s.pres.rels {
		if rl.Type != relModernAuthors {
			continue
		}
		t, ok := opc.ResolveTarget(s.pres.main, rl)
		if !ok || !s.pkg.Has(t) {
			continue
		}
		data, err := s.pkg.ReadPart(t)
		if err != nil {
			return nil, fromOPC(err)
		}
		root, err := parseXML(data)
		if err != nil || !root.is(ns188, "authorLst") {
			return nil, unsupportedf("the author list %s of the comments cannot be read", t)
		}
		cs.authorsPart, cs.authors = t, root
		for _, a := range root.childrenNamed(ns188, "author") {
			id := a.attrOr("id", "")
			cs.ids[id] = true
			if _, dup := cs.byName[a.attrOr("name", "")]; !dup {
				cs.byName[a.attrOr("name", "")] = id
			}
		}
		break
	}
	for _, ref := range s.pres.slides {
		rels, err := s.pkg.Rels(ref.part)
		if err != nil {
			continue
		}
		for _, rl := range rels {
			if relKind(rl.Type) != "comments" {
				continue
			}
			t, ok := opc.ResolveTarget(ref.part, rl)
			if !ok || !s.pkg.Has(t) {
				continue
			}
			data, err := s.pkg.ReadPart(t)
			if err != nil {
				continue
			}
			root, err := parseXML(data)
			if err != nil || !root.is(ns188, "cmLst") {
				continue
			}
			for _, cm := range root.childrenNamed(ns188, "cm") {
				cs.used[cm.attrOr("id", "")] = true
				for _, rp := range cm.child(ns188, "replyLst").childrenNamed(ns188, "reply") {
					cs.used[rp.attrOr("id", "")] = true
				}
			}
		}
	}
	s.cmt = cs
	return cs, nil
}

// ensureAuthors creates ppt/authors.xml and its relationship when the file has none.
func (s *saver) ensureAuthors(cs *commentState) error {
	if cs.authors != nil {
		return nil
	}
	root, err := parseXML([]byte(authorsXML))
	if err != nil {
		return err
	}
	name := "ppt/authors.xml"
	if s.pkg.Has(name) {
		name = uniqueName(s.pkg, name)
	}
	if err := s.pkg.SetPart(name, ctModernAuthors, root.bytes()); err != nil {
		return fromOPC(err)
	}
	rid := relID(s.pres.rels)
	s.pres.rels = append(s.pres.rels, opc.Relationship{ID: rid, Type: relModernAuthors, Target: relPath(s.pres.main, name)})
	s.relsDirty = true
	cs.authorsPart, cs.authors = name, root
	return nil
}

// authorID returns the id of the author with that name, adding it to the list.
func (s *saver) authorID(cs *commentState, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Author"
	}
	if id, ok := cs.byName[name]; ok {
		return id, nil
	}
	if err := s.ensureAuthors(cs); err != nil {
		return "", err
	}
	id := ""
	for salt := 0; ; salt++ {
		id = guidFrom("author|" + name + "|" + strconv.Itoa(salt))
		if !cs.ids[id] {
			break
		}
	}
	cs.authors.ensureNS("a", nsA)
	cs.authors.add(elemNS(cs.authors.prefix, ns188, "author", "id", id, "name", name, "initials", initialsOf(name), "userId", name, "providerId", "None"))
	cs.ids[id] = true
	cs.byName[name] = id
	cs.dirty = true
	return id, nil
}

// flushComments writes the author list when a save changed it.
func (s *saver) flushComments() error {
	if s.cmt == nil || !s.cmt.dirty {
		return nil
	}
	return fromOPC(s.pkg.SetPart(s.cmt.authorsPart, "", s.cmt.authors.bytes()))
}

// slideCID is the p14:creationId of a slide, added when the slide has none.
func slideCID(root *node, part string) string {
	cSld := root.child(nsP, "cSld")
	lst := cSld.child(nsP, "extLst")
	for _, e := range lst.childrenNamed(nsP, "ext") {
		for _, k := range e.elems() {
			if k.is(nsP14, "creationId") {
				if v, ok := intAttr(k, "val"); ok && v > 0 && v <= 1<<32-1 {
					return strconv.FormatInt(v, 10)
				}
			}
		}
	}
	h := sha256.Sum256([]byte("slide|" + part))
	val := strconv.FormatUint(uint64(binary.BigEndian.Uint32(h[:4])|1), 10)
	cr := elemNS("p14", nsP14, "creationId", "val", val)
	declareNS(cr, "p14", nsP14)
	ext := newElem("p", "ext", "uri", slideCreationURI).add(cr)
	if lst == nil {
		lst = newElem("p", "extLst")
		cSld.insertOrdered(lst, orderCSld)
	}
	lst.add(ext)
	return val
}

func findCNvPr(n *node, id int) *node {
	for _, k := range n.kids {
		if k.kind != kElem {
			continue
		}
		if k.is(nsP, "cNvPr") {
			if v, ok := attrInt(k, "id"); ok && v == id {
				return k
			}
			continue
		}
		if c := findCNvPr(k, id); c != nil {
			return c
		}
	}
	return nil
}

// shapeCID is the a16:creationId of a shape of the slide, added when it has none.
func shapeCID(tree *node, part string, id int) (string, error) {
	c := findCNvPr(tree, id)
	if c == nil {
		return "", invalidf("a comment is anchored to shape %d, which is not on the slide", id)
	}
	for _, e := range c.child(nsA, "extLst").childrenNamed(nsA, "ext") {
		for _, k := range e.elems() {
			if k.is(nsA16, "creationId") {
				if v := k.attrOr("id", ""); v != "" {
					return v, nil
				}
			}
		}
	}
	g := guidFrom("shape|" + part + "|" + strconv.Itoa(id))
	cr := elemNS("a16", nsA16, "creationId", "id", g)
	declareNS(cr, "a16", nsA16)
	lst := c.child(nsA, "extLst")
	if lst == nil {
		lst = newElem("a", "extLst")
		c.add(lst)
	}
	lst.add(newElem("a", "ext", "uri", shapeCreationURI).add(cr))
	return g, nil
}

// cmBuilder builds the elements of the modern format for one slide.
type cmBuilder struct {
	pfx   string // prefix of the part's namespace (p188)
	sldID string
	cid   string
	part  string
	tree  *node
}

func (b *cmBuilder) el(local string, kv ...string) *node { return elemNS(b.pfx, ns188, local, kv...) }

func (b *cmBuilder) txBody(text string) *node {
	tb := b.el("txBody")
	tb.add(newElem("a", "bodyPr"), newElem("a", "lstStyle"))
	for _, line := range strings.Split(text, "\n") {
		p := newElem("a", "p")
		if line == "" {
			p.add(newElem("a", "endParaRPr", "lang", "en-US"))
		} else {
			p.add(newElem("a", "r").add(newElem("a", "rPr", "lang", "en-US"), newElem("a", "t").add(newText(line))))
		}
		tb.add(p)
	}
	return tb
}

// anchor is the marker list of a comment (slide or shape) and, for a position, p188:pos.
func (b *cmBuilder) anchor(a *CommentAnchor) ([]*node, error) {
	doc := elemNS("pc", nsPC, "docMk")
	sld := elemNS("pc", nsPC, "sldMk", "cId", b.cid, "sldId", b.sldID)
	var list *node
	if a != nil && a.ShapeID > 0 {
		cid, err := shapeCID(b.tree, b.part, a.ShapeID)
		if err != nil {
			return nil, err
		}
		list = elemNS("ac", nsAC, "deMkLst")
		declareNS(list, "ac", nsAC)
		declareNS(list, "pc", nsPC)
		list.add(doc, sld, elemNS("ac", nsAC, "spMk", "id", strconv.Itoa(a.ShapeID), "creationId", cid))
	} else {
		list = elemNS("pc", nsPC, "sldMkLst")
		declareNS(list, "pc", nsPC)
		list.add(doc, sld)
	}
	out := []*node{list}
	if a != nil && a.ShapeID == 0 {
		out = append(out, b.el("pos", "x", strconv.FormatInt(a.X, 10), "y", strconv.FormatInt(a.Y, 10)))
	}
	return out, nil
}

func cmTime(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000") }

// setBody replaces the txBody of a comment or reply, in its place.
func (b *cmBuilder) setBody(n *node, text string) {
	tb := b.txBody(text)
	for i, k := range n.kids {
		if k.is(ns188, "txBody") {
			n.kids[i] = tb
			return
		}
	}
	n.insertOrdered(tb, orderCm)
}

type cmItem struct {
	c      Comment
	origID string
	t      time.Time
	hasT   bool
}

func normComments(in []Comment) ([]cmItem, error) {
	seen := map[string]bool{}
	out := make([]cmItem, len(in))
	for i, c := range in {
		c.ID = strings.TrimSpace(c.ID)
		if c.ID != "" {
			if seen[c.ID] {
				return nil, invalidf("comment id %q is used twice in a slide", c.ID)
			}
			seen[c.ID] = true
		}
		c.ParentID = strings.TrimSpace(c.ParentID)
		c.Text = strings.ReplaceAll(strings.ReplaceAll(c.Text, "\r\n", "\n"), "\r", "\n")
		if strings.TrimSpace(c.Text) == "" {
			return nil, invalidf("a comment has no text")
		}
		if len(c.Text) > maxCommentBytes {
			return nil, tooLargef("a comment of %d bytes (limit %d)", len(c.Text), maxCommentBytes)
		}
		if len(c.Author) > maxAuthorBytes {
			return nil, invalidf("a comment author name of %d bytes (limit %d)", len(c.Author), maxAuthorBytes)
		}
		it := cmItem{origID: c.ID}
		if c.Date != "" {
			t, ok := parseCommentTime(c.Date)
			if !ok {
				return nil, invalidf("comment date %q is not an RFC 3339 time", c.Date)
			}
			it.t, it.hasT = t, true
		}
		if c.ParentID != "" { // a reply has neither a status nor an anchor of its own
			c.Done, c.Anchor = false, nil
		}
		if c.Anchor != nil && (c.Anchor.ShapeID < 0 || c.Anchor.X < -1<<40 || c.Anchor.X > 1<<40 || c.Anchor.Y < -1<<40 || c.Anchor.Y > 1<<40) {
			return nil, invalidf("a comment anchor is out of range")
		}
		it.c = c
		out[i] = it
	}
	return out, nil
}

// commentID gives the id a comment has in the file: the one it has when the file knows it, its own
// when it is a free GUID, else one derived from the slide and the id it came with.
func (s *saver) commentID(cs *commentState, part string, c Comment, idx int, known map[string]bool, claimed map[string]bool) string {
	if c.ID != "" && known[c.ID] {
		return c.ID
	}
	if g, ok := normGUID(c.ID); ok && !cs.used[g] && !claimed[g] {
		return g
	}
	for salt := 0; ; salt++ {
		seed := "comment|" + part + "|" + c.ID + "|" + strconv.Itoa(salt)
		if c.ID == "" {
			seed = "comment|" + part + "|#new" + strconv.Itoa(idx) + "|" + strconv.Itoa(salt)
		}
		if g := guidFrom(seed); !cs.used[g] && !claimed[g] {
			return g
		}
	}
}

// dropCommentRels removes the relationships of the slide to the comments parts it read, except keep.
func (s *saver) dropCommentRels(pc *patchCtx, sd *slideDOM, keep string) {
	drop := map[string]bool{}
	for _, cp := range sd.comments {
		if cp.rid != keep {
			drop[cp.rid] = true
		}
	}
	if len(drop) == 0 {
		return
	}
	rels := pc.rels[:0:0]
	for _, rl := range pc.rels {
		if !drop[rl.ID] {
			rels = append(rels, rl)
		}
	}
	pc.rels = rels
	pc.relsDirty = true
}

// editComments writes the comments of a slide: nw replaces orig (the list read from the file).
func (s *saver) editComments(pc *patchCtx, sd *slideDOM, sldID int64, orig, nw []Comment) error {
	if sd.commentsTrunc {
		return unsupportedf("%s has more than %d comments: they are not edited", pc.part, maxComments)
	}
	if len(nw) > maxComments {
		return tooLargef("more than %d comments on a slide", maxComments)
	}
	if len(nw) == 0 {
		s.dropCommentRels(pc, sd, "")
		return nil
	}
	items, err := normComments(nw)
	if err != nil {
		return err
	}
	byID := map[string]int{}
	for i, it := range items {
		if it.c.ID != "" {
			byID[it.c.ID] = i
		}
	}
	rootOf := make([]int, len(items))
	for i := range items {
		j := i
		for steps := 0; items[j].c.ParentID != ""; steps++ {
			p, ok := byID[items[j].c.ParentID]
			if !ok {
				return invalidf("comment %q replies to %q, which is not on the slide", items[j].c.ID, items[j].c.ParentID)
			}
			if steps > len(items) {
				return invalidf("comment replies form a cycle")
			}
			j = p
		}
		rootOf[i] = j
	}
	origByID := map[string]Comment{}
	for _, c := range orig {
		origByID[c.ID] = c
	}
	var modern []commentPart
	for _, cp := range sd.comments {
		if cp.modern {
			modern = append(modern, cp)
		}
	}
	existCm, existRp := map[string]*node{}, map[string]*node{}
	known := map[string]bool{}
	for _, cp := range modern {
		for _, cm := range cp.root.childrenNamed(ns188, "cm") {
			existCm[cm.attrOr("id", "")] = cm
			known[cm.attrOr("id", "")] = true
			for _, rp := range cm.child(ns188, "replyLst").childrenNamed(ns188, "reply") {
				existRp[rp.attrOr("id", "")] = rp
				known[rp.attrOr("id", "")] = true
			}
		}
	}
	cs, err := s.commentState()
	if err != nil {
		return err
	}
	claimed := map[string]bool{}
	finalID := make([]string, len(items))
	for i, it := range items {
		finalID[i] = s.commentID(cs, pc.part, it.c, i, known, claimed)
		claimed[finalID[i]] = true
	}
	for _, id := range finalID {
		cs.used[id] = true
	}

	cid := slideCID(sd.root, pc.part)
	b := &cmBuilder{sldID: strconv.FormatInt(sldID, 10), cid: cid, part: pc.part, tree: sd.tree}
	var target *node
	targetPart, targetRID, newPart := "", "", false
	if len(modern) > 0 {
		target, targetPart, targetRID = modern[0].root, modern[0].part, modern[0].rid
	} else {
		if target, err = parseXML([]byte(cmLstXML)); err != nil {
			return err
		}
		targetPart = fmt.Sprintf("ppt/comments/modernComment_%X_%X.xml", sldID, mustUint(cid))
		if s.pkg.Has(targetPart) {
			targetPart = uniqueName(s.pkg, targetPart)
		}
		newPart = true
	}
	b.pfx = target.prefix
	target.ensureNS("a", nsA)

	now := time.Now().UTC()
	when := func(it cmItem) time.Time {
		if it.hasT {
			return it.t
		}
		return now
	}
	var roots []int
	replies := map[int][]int{}
	for i := range items {
		if rootOf[i] == i {
			roots = append(roots, i)
		} else {
			replies[rootOf[i]] = append(replies[rootOf[i]], i)
		}
	}
	replyNode := func(j int) (*node, error) {
		it := items[j]
		o, hasO := origByID[it.origID]
		if n := existRp[finalID[j]]; n != nil && hasO {
			if it.c.Author != o.Author {
				aid, err := s.authorID(cs, it.c.Author)
				if err != nil {
					return nil, err
				}
				n.setAttr("authorId", aid)
			}
			if it.hasT && it.c.Date != o.Date {
				n.setAttr("created", cmTime(it.t))
			}
			if it.c.Text != o.Text {
				b.setBody(n, it.c.Text)
			}
			return n, nil
		}
		aid, err := s.authorID(cs, it.c.Author)
		if err != nil {
			return nil, err
		}
		n := b.el("reply", "id", finalID[j], "authorId", aid, "created", cmTime(when(it)))
		n.add(b.txBody(it.c.Text))
		return n, nil
	}
	var list []*node
	for _, i := range roots {
		it := items[i]
		o, hasO := origByID[it.origID]
		var rnodes []*node
		for _, j := range replies[i] {
			n, err := replyNode(j)
			if err != nil {
				return err
			}
			rnodes = append(rnodes, n)
		}
		n := existCm[finalID[i]]
		if n != nil && hasO {
			if it.c.Author != o.Author {
				aid, err := s.authorID(cs, it.c.Author)
				if err != nil {
					return err
				}
				n.setAttr("authorId", aid)
			}
			if it.hasT && it.c.Date != o.Date {
				n.setAttr("created", cmTime(it.t))
			}
			if it.c.Done != o.Done {
				if it.c.Done {
					n.setAttr("status", "resolved")
				} else {
					n.setAttr("status", "active")
				}
			}
			if it.c.Text != o.Text {
				b.setBody(n, it.c.Text)
			}
			if !same(it.c.Anchor, o.Anchor) {
				kept := n.kids[:0:0]
				for _, k := range n.kids {
					if k.kind != kElem || !cmAnchorSet[k.local] {
						kept = append(kept, k)
					}
				}
				n.kids = kept
				as, err := b.anchor(it.c.Anchor)
				if err != nil {
					return err
				}
				for _, a := range as {
					n.insertOrdered(a, orderCm)
				}
			}
			if rl := n.child(ns188, "replyLst"); rl != nil {
				if len(rnodes) == 0 {
					n.removeKid(rl)
				} else {
					rl.kids = rnodes
				}
			} else if len(rnodes) > 0 {
				n.insertOrdered(b.el("replyLst").add(rnodes...), orderCm)
			}
		} else {
			aid, err := s.authorID(cs, it.c.Author)
			if err != nil {
				return err
			}
			n = b.el("cm", "id", finalID[i], "authorId", aid, "created", cmTime(when(it)))
			if it.c.Done {
				n.setAttr("status", "resolved")
			}
			as, err := b.anchor(it.c.Anchor)
			if err != nil {
				return err
			}
			n.add(as...)
			if len(rnodes) > 0 {
				n.add(b.el("replyLst").add(rnodes...))
			}
			n.add(b.txBody(it.c.Text))
		}
		list = append(list, n)
	}
	for _, k := range target.kids {
		if k.kind == kElem && !k.is(ns188, "cm") {
			list = append(list, k)
		}
	}
	target.kids = list
	if newPart {
		if err := s.pkg.SetPart(targetPart, ctModernComments, target.bytes()); err != nil {
			return fromOPC(err)
		}
		targetRID = pc.addRel(relModernComments, relPath(pc.part, targetPart))
	} else if err := s.pkg.SetPart(targetPart, "", target.bytes()); err != nil {
		return fromOPC(err)
	}
	s.dropCommentRels(pc, sd, targetRID)
	return nil
}

func mustUint(s string) uint64 {
	v, _ := strconv.ParseUint(s, 10, 64)
	return v
}
