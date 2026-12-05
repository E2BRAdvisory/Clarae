package pptx

import (
	"strings"
	"time"

	"clarae/apps/desktop/internal/office/opc"
)

// Comments (ADR-0080, M45). The file keeps them in one of two formats: the legacy one
// (ppt/commentAuthors.xml and ppt/comments/commentN.xml, ECMA-376 PresentationML, root p:cmLst) and
// the modern one (ppt/authors.xml and ppt/comments/modernComment_*.xml, root p188:cmLst, with replies,
// a resolved status and an anchor on a slide position or on a shape). Both are read into the same
// model (Slide.Comments). A save writes the modern format; see comments_write.go.

const (
	ns188 = "http://schemas.microsoft.com/office/powerpoint/2018/8/main"
	nsPC  = "http://schemas.microsoft.com/office/powerpoint/2013/main/command"
	nsAC  = "http://schemas.microsoft.com/office/drawing/2013/main/command"
	nsP14 = "http://schemas.microsoft.com/office/powerpoint/2010/main"
	nsA16 = "http://schemas.microsoft.com/office/drawing/2014/main"

	relModernComments = "http://schemas.microsoft.com/office/2018/10/relationships/comments"
	relModernAuthors  = "http://schemas.microsoft.com/office/2018/10/relationships/authors"
	ctModernComments  = "application/vnd.ms-powerpoint.comments+xml"
	ctModernAuthors   = "application/vnd.ms-powerpoint.authors+xml"

	// Bounds on what a slide's comments may hold (hostile input and the size of the model).
	maxComments     = 5000
	maxCommentBytes = 32 << 10
	maxAuthorBytes  = 256

	// A legacy comment position is in 1/576 inch (master units): 914400 / 576 = 1587.5 EMU.
	legacyPosNum, legacyPosDen = 3175, 2
)

// Comment is one comment or reply of a slide. ID is a GUID in braces for the comments of the modern
// format; the comments of a legacy file read as "legacy-<authorId>-<idx>" and take a GUID when they are
// written (a save returns the deck read back, so the frontend adopts the new ids). A new comment may
// carry any id that is not used in the slide (or none): it is replaced by a GUID, and a ParentID that
// names it follows.
type Comment struct {
	ID     string `json:"id"`
	Author string `json:"author"`
	// Date is an RFC 3339 UTC time ("2026-12-05T10:00:00.000Z"); empty on a new comment means now.
	Date string `json:"date,omitempty"`
	Text string `json:"text"` // plain text, paragraphs separated by a newline
	// ParentID is the id of the comment this one replies to; empty for the first comment of a thread.
	// Threads have one level: a reply to a reply is attached to the first comment.
	ParentID string `json:"parentId,omitempty"`
	// Done is the resolved status of a thread (on its first comment; a reply never has it).
	Done   bool           `json:"done,omitempty"`
	Anchor *CommentAnchor `json:"anchor,omitempty"` // nil: no anchor (the pin is not shown)
}

// CommentAnchor says what a comment is attached to: a shape (ShapeID, the cNvPr id of the slide) or a
// position on the slide (X, Y in EMU, slide space). A reply has no anchor of its own.
type CommentAnchor struct {
	ShapeID int   `json:"shapeId,omitempty"`
	X       int64 `json:"x,omitempty"`
	Y       int64 `json:"y,omitempty"`
}

// commentPart is a comments part a slide points to, as read.
type commentPart struct {
	part   string
	rid    string
	root   *node
	modern bool
}

type authorInfo struct{ name, initials string }

type authorSet struct {
	legacy map[string]authorInfo // cmAuthor id -> author
	modern map[string]authorInfo // author id (GUID) -> author
}

// authors reads the author lists of the presentation (once per reader).
func (r *reader) authors() *authorSet {
	if r.auth != nil {
		return r.auth
	}
	a := &authorSet{legacy: map[string]authorInfo{}, modern: map[string]authorInfo{}}
	r.auth = a
	for _, rl := range r.pres.rels {
		kind := relKind(rl.Type)
		if kind != "commentAuthors" && kind != "authors" {
			continue
		}
		t, ok := opc.ResolveTarget(r.pres.main, rl)
		if !ok || !r.pkg.Has(t) {
			continue
		}
		root, err := r.parse(t)
		if err != nil {
			continue
		}
		switch {
		case kind == "commentAuthors" && root.is(nsP, "cmAuthorLst"):
			for _, c := range root.childrenNamed(nsP, "cmAuthor") {
				a.legacy[c.attrOr("id", "")] = authorInfo{c.attrOr("name", ""), c.attrOr("initials", "")}
			}
		case kind == "authors" && root.is(ns188, "authorLst"):
			for _, c := range root.childrenNamed(ns188, "author") {
				a.modern[c.attrOr("id", "")] = authorInfo{c.attrOr("name", ""), c.attrOr("initials", "")}
			}
		}
	}
	return a
}

// loadComments finds the comments parts of a slide: the ones that parse and have a known root. An
// unreadable or unknown part is ignored (and never touched by a save).
func (r *reader) loadComments(part string, rels []opc.Relationship, sd *slideDOM) {
	for _, rl := range rels {
		if relKind(rl.Type) != "comments" {
			continue
		}
		t, ok := opc.ResolveTarget(part, rl)
		if !ok || !r.pkg.Has(t) {
			continue
		}
		root, err := r.parse(t)
		if err != nil {
			continue
		}
		switch {
		case root.is(ns188, "cmLst"):
			sd.comments = append(sd.comments, commentPart{part: t, rid: rl.ID, root: root, modern: true})
		case root.is(nsP, "cmLst"):
			sd.comments = append(sd.comments, commentPart{part: t, rid: rl.ID, root: root})
		}
	}
}

// slideComments reads the comments of a slide: the modern ones first, then the legacy ones.
func (r *reader) slideComments(sd *slideDOM) []Comment {
	out := []Comment{}
	au := r.authors()
	for _, modern := range []bool{true, false} {
		for _, cp := range sd.comments {
			if cp.modern != modern {
				continue
			}
			if modern {
				out = readModernComments(out, cp.root, au.modern)
			} else {
				out = readLegacyComments(out, cp.root, au.legacy)
			}
		}
	}
	if len(out) > maxComments {
		out = out[:maxComments]
		sd.commentsTrunc = true
	}
	return out
}

// commentTimeLayouts are the forms of xsd:dateTime the files use (with or without a zone).
var commentTimeLayouts = []string{"2006-01-02T15:04:05.999999999Z07:00", "2006-01-02T15:04:05.999999999"}

func parseCommentTime(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	for _, l := range commentTimeLayouts {
		if t, err := time.Parse(l, s); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

func formatCommentTime(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

func readCommentDate(s string) string {
	if t, ok := parseCommentTime(s); ok {
		return formatCommentTime(t)
	}
	return ""
}

// bodyText is the text of a txBody, paragraphs separated by a newline.
func bodyText(tx *node) string {
	var paras []string
	for _, p := range tx.childrenNamed(nsA, "p") {
		paras = append(paras, plainText(p))
	}
	return strings.Join(paras, "\n")
}

func readModernComments(out []Comment, root *node, au map[string]authorInfo) []Comment {
	for _, cm := range root.childrenNamed(ns188, "cm") {
		if len(out) > maxComments {
			return out
		}
		c := Comment{ID: cm.attrOr("id", ""), Author: au[cm.attrOr("authorId", "")].name, Date: readCommentDate(cm.attrOr("created", "")),
			Text: bodyText(cm.child(ns188, "txBody")), Anchor: modernAnchor(cm)}
		switch cm.attrOr("status", "") {
		case "resolved", "closed":
			c.Done = true
		}
		out = append(out, c)
		for _, rp := range cm.child(ns188, "replyLst").childrenNamed(ns188, "reply") {
			out = append(out, Comment{ID: rp.attrOr("id", ""), Author: au[rp.attrOr("authorId", "")].name, Date: readCommentDate(rp.attrOr("created", "")),
				Text: bodyText(rp.child(ns188, "txBody")), ParentID: c.ID})
		}
	}
	return out
}

// modernAnchor reads the anchor of a modern comment: the shape of the marker list (ac:spMk) and the
// position (p188:pos). A comment on the slide without a position has no anchor.
func modernAnchor(cm *node) *CommentAnchor {
	var a CommentAnchor
	found := false
	for _, k := range cm.elems() {
		if k.space != nsAC && k.space != nsPC {
			continue
		}
		for _, m := range k.elems() {
			if m.is(nsAC, "spMk") {
				if id, ok := attrInt(m, "id"); ok && id > 0 {
					a.ShapeID, found = id, true
				}
			}
		}
	}
	if p := cm.child(ns188, "pos"); p != nil {
		x, okx := intAttr(p, "x")
		y, oky := intAttr(p, "y")
		if okx && oky {
			a.X, a.Y, found = x, y, true
		}
	}
	if !found {
		return nil
	}
	return &a
}

func legacyCommentID(authorID, idx string) string { return "legacy-" + authorID + "-" + idx }

func readLegacyComments(out []Comment, root *node, au map[string]authorInfo) []Comment {
	for _, cm := range root.childrenNamed(nsP, "cm") {
		if len(out) > maxComments {
			return out
		}
		aid, idx := cm.attrOr("authorId", ""), cm.attrOr("idx", "")
		c := Comment{ID: legacyCommentID(aid, idx), Author: au[aid].name, Date: readCommentDate(cm.attrOr("dt", "")), Text: cm.child(nsP, "text").textContent()}
		if p := cm.child(nsP, "pos"); p != nil {
			x, okx := intAttr(p, "x")
			y, oky := intAttr(p, "y")
			if okx && oky {
				c.Anchor = &CommentAnchor{X: x * legacyPosNum / legacyPosDen, Y: y * legacyPosNum / legacyPosDen}
			}
		}
		// PowerPoint 2013 threads: p15:threadingInfo/p15:parentCm in the extension list
		for _, ext := range cm.child(nsP, "extLst").childrenNamed(nsP, "ext") {
			for _, ti := range ext.elems() {
				if ti.local != "threadingInfo" {
					continue
				}
				for _, pcm := range ti.elems() {
					if pcm.local == "parentCm" {
						c.ParentID = legacyCommentID(pcm.attrOr("authorId", ""), pcm.attrOr("idx", ""))
					}
				}
			}
		}
		if c.ParentID != "" {
			c.Anchor = nil
		}
		out = append(out, c)
	}
	return out
}
