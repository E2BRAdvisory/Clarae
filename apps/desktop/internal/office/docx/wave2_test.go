package docx

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Wave 2: tracked changes, comments and notes are modelled; documents that have them are editable.

const wnsDecl = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:w14="http://schemas.microsoft.com/office/word/2010/wordml" xmlns:w15="http://schemas.microsoft.com/office/word/2012/wordml"`

const richStyles = `<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/></w:style><w:style w:type="character" w:styleId="CommentReference"><w:name w:val="annotation reference"/></w:style><w:style w:type="paragraph" w:styleId="CommentText"><w:name w:val="annotation text"/></w:style><w:style w:type="character" w:styleId="FootnoteReference"><w:name w:val="footnote reference"/></w:style><w:style w:type="paragraph" w:styleId="FootnoteText"><w:name w:val="footnote text"/></w:style></w:styles>`

const richNumbering = `<w:numbering xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:abstractNum w:abstractNumId="0"><w:lvl w:ilvl="0"><w:start w:val="1"/><w:numFmt w:val="decimal"/><w:lvlText w:val="%1."/></w:lvl></w:abstractNum><w:num w:numId="1"><w:abstractNumId w:val="0"/></w:num></w:numbering>`

const commentsXML = `<w:comments ` + wnsDecl + `><w:comment w:id="0" w:author="Ann" w:date="2026-01-02T10:00:00Z" w:initials="A"><w:p w14:paraId="1A2B3C01"><w:pPr><w:pStyle w:val="CommentText"/></w:pPr><w:r><w:rPr><w:rStyle w:val="CommentReference"/></w:rPr><w:annotationRef/></w:r><w:r><w:t>Check this</w:t></w:r></w:p></w:comment><w:comment w:id="1" w:author="Bob" w:date="2026-01-03T11:30:00Z" w:initials="B"><w:p w14:paraId="1A2B3C02"><w:pPr><w:pStyle w:val="CommentText"/></w:pPr><w:r><w:rPr><w:rStyle w:val="CommentReference"/></w:rPr><w:annotationRef/></w:r><w:r><w:t>Done, thanks</w:t></w:r></w:p></w:comment></w:comments>`

const commentsExtXML = `<w15:commentsEx ` + wnsDecl + `><w15:commentEx w15:paraId="1A2B3C01" w15:done="1"/><w15:commentEx w15:paraId="1A2B3C02" w15:paraIdParent="1A2B3C01" w15:done="1"/></w15:commentsEx>`

const ctCommentsIDs = "application/vnd.openxmlformats-officedocument.wordprocessingml.commentsIds+xml"

const commentedBody = `<w:p><w:r><w:t xml:space="preserve">Hello </w:t></w:r><w:commentRangeStart w:id="0"/><w:commentRangeStart w:id="1"/><w:r><w:t>world</w:t></w:r><w:commentRangeEnd w:id="0"/><w:r><w:rPr><w:rStyle w:val="CommentReference"/></w:rPr><w:commentReference w:id="0"/></w:r><w:commentRangeEnd w:id="1"/><w:r><w:rPr><w:rStyle w:val="CommentReference"/></w:rPr><w:commentReference w:id="1"/></w:r><w:r><w:t xml:space="preserve"> again</w:t></w:r></w:p>`

func relX(id, typ, target string) string {
	return `<Relationship Id="` + id + `" Type="` + typ + `" Target="` + target + `"/>`
}

// richDocx is a document with the styles and numbering of Word and the parts given (comments, notes,
// settings...), each with its relationship.
func richDocx(t testing.TB, body string, extra ...tpart) []byte {
	t.Helper()
	rels := relsHead + rel("rId1", "styles", "styles.xml", false) + rel("rId2", "numbering", "numbering.xml", false)
	parts := []tpart{
		{name: "word/styles.xml", data: []byte(richStyles), ct: ctStyles},
		{name: "word/numbering.xml", data: []byte(richNumbering), ct: ctNum},
	}
	for i, e := range extra {
		id := "rId" + strconv.Itoa(10+i)
		switch e.name {
		case "word/comments.xml":
			rels += rel(id, "comments", "comments.xml", false)
		case "word/commentsExtended.xml":
			rels += relX(id, "http://schemas.microsoft.com/office/2011/relationships/commentsExtended", "commentsExtended.xml")
		case "word/commentsIds.xml":
			rels += relX(id, "http://schemas.microsoft.com/office/2016/09/relationships/commentsIds", "commentsIds.xml")
		case "word/footnotes.xml":
			rels += rel(id, "footnotes", "footnotes.xml", false)
		case "word/endnotes.xml":
			rels += rel(id, "endnotes", "endnotes.xml", false)
		case "word/settings.xml":
			rels += rel(id, "settings", "settings.xml", false)
		case "word/header1.xml":
			rels += rel(id, "header", "header1.xml", false)
		}
		parts = append(parts, e)
	}
	parts = append(parts, tpart{name: "word/_rels/document.xml.rels", data: []byte(rels + "</Relationships>")})
	return simpleDocx(t, body, parts...)
}

func commentedDocx(t testing.TB) []byte {
	return richDocx(t, commentedBody,
		tpart{name: "word/comments.xml", data: []byte(commentsXML), ct: ctComments},
		tpart{name: "word/commentsExtended.xml", data: []byte(commentsExtXML), ct: ctCommentsExtPart})
}

func saveWith(t testing.TB, s *Session, doc *Node, opt SaveOptions) []byte {
	t.Helper()
	out, err := s.SaveWith(mustJSON(t, doc), opt)
	if err != nil {
		t.Fatalf("SaveWith: %v", err)
	}
	checkPackage(t, out)
	return out
}

func commentMarkIDs(n *Node) []string {
	var ids []string
	for _, m := range n.Marks {
		if m.Type == MarkComment {
			ids = append(ids, m.str("id"))
		}
	}
	return ids
}

func TestCommentsAreModelled(t *testing.T) {
	data := commentedDocx(t)
	s, res := mustOpen(t, data)
	if res.ReadOnly {
		t.Fatalf("a document with comments is editable: %v", res.Reasons)
	}
	if len(res.Comments) != 2 {
		t.Fatalf("comments %+v", res.Comments)
	}
	c0, c1 := res.Comments[0], res.Comments[1]
	if c0.ID != "0" || c0.Author != "Ann" || c0.Initials != "A" || c0.Date != "2026-01-02T10:00:00Z" || c0.Text != "Check this" || !c0.Done || c0.ParentID != "" {
		t.Errorf("first comment %+v", c0)
	}
	if c1.ID != "1" || c1.ParentID != "0" || !c1.Done || c1.Text != "Done, thanks" {
		t.Errorf("reply %+v", c1)
	}
	w := textNode(res.Doc, "world")
	if w == nil || strings.Join(commentMarkIDs(w), ",") != "0,1" {
		t.Fatalf("marks of the commented text: %s", normalized(t, res.Doc))
	}
	if h := textNode(res.Doc, "Hello "); h == nil || len(commentMarkIDs(h)) != 0 {
		t.Errorf("text outside the range is marked")
	}
	if findNode(res.Doc, func(n *Node) bool { return n.Type == NodeOpaqueIn }) != nil {
		t.Errorf("anchors must not be opaque atoms: %s", normalized(t, res.Doc))
	}
	// Untouched: the package is returned as it is, comments included.
	out := mustSave(t, s, res.Doc)
	if !bytes.Equal(out, data) {
		t.Error("an unedited document must come back unchanged")
	}
	// Through the writer: the anchors come back, the comment parts are not touched.
	forceRewrite(s)
	out = mustSave(t, s, res.Doc)
	checkPackage(t, out)
	x := docXML(t, out)
	for _, want := range []string{`<w:commentRangeStart w:id="0"/><w:commentRangeStart w:id="1"/>`, `<w:commentRangeEnd w:id="0"/>`, `<w:commentReference w:id="1"/>`, `<w:rStyle w:val="CommentReference"/>`} {
		if !strings.Contains(x, want) {
			t.Errorf("document.xml lacks %s:\n%s", want, x)
		}
	}
	if !bytes.Equal(partsOf(t, out)["word/comments.xml"], partsOf(t, data)["word/comments.xml"]) {
		t.Error("comments.xml must not change when the comments are not given")
	}
	_, r2 := mustOpen(t, out)
	if normalized(t, r2.Doc) != normalized(t, res.Doc) {
		t.Errorf("round trip:\n%s\n%s", normalized(t, r2.Doc), normalized(t, res.Doc))
	}
}

func TestCommentsAreEdited(t *testing.T) {
	data := commentedDocx(t)
	s, res := mustOpen(t, data)

	// Unchanged list: nothing is written.
	out := saveWith(t, s, res.Doc, SaveOptions{Comments: res.Comments})
	if !bytes.Equal(out, data) {
		t.Error("an unchanged comment list must not change the package")
	}

	// Resolve and unresolve, edit the text of the first comment.
	list := append([]Comment(nil), res.Comments...)
	list[0].Done, list[1].Done = false, false
	list[0].Text = "Checked\nsecond line"
	out = saveWith(t, s, res.Doc, SaveOptions{Comments: list})
	parts := partsOf(t, out)
	cx, ex := string(parts["word/comments.xml"]), string(parts["word/commentsExtended.xml"])
	for _, want := range []string{"Checked", "second line", `<w:annotationRef/>`, `<w:pStyle w:val="CommentText"/>`, `w14:paraId="1A2B3C01"`, `w14:paraId="1A2B3C02"`, "Done, thanks"} {
		if !strings.Contains(cx, want) {
			t.Errorf("comments.xml lacks %q:\n%s", want, cx)
		}
	}
	if strings.Contains(cx, "Check this") {
		t.Errorf("the old text is still there:\n%s", cx)
	}
	if strings.Count(ex, `w15:done="0"`) != 2 || !strings.Contains(ex, `w15:paraIdParent="1A2B3C01"`) {
		t.Errorf("commentsExtended.xml:\n%s", ex)
	}
	if !bytes.Equal(parts["word/document.xml"], partsOf(t, data)["word/document.xml"]) {
		t.Error("the body must not be rewritten for a change of the comments")
	}
	s2, r2 := mustOpen(t, out)
	if len(r2.Comments) != 2 || r2.Comments[0].Text != "Checked\nsecond line" || r2.Comments[0].Done || r2.Comments[1].ParentID != "0" {
		t.Fatalf("reopened %+v", r2.Comments)
	}

	// A reply with no anchor of its own is anchored where its parent is; a new comment gets a free id.
	list = append([]Comment(nil), r2.Comments...)
	list = append(list, Comment{ID: "reply-2", Author: "Cy", Initials: "C", Date: "2026-02-01T08:00:00.000Z", Text: "Second reply", ParentID: "0"})
	list[0].Done = true
	out = saveWith(t, s2, r2.Doc, SaveOptions{Comments: list})
	_, r3 := mustOpen(t, out)
	if len(r3.Comments) != 3 || r3.Comments[2].ID != "2" || r3.Comments[2].ParentID != "0" || r3.Comments[2].Text != "Second reply" || !r3.Comments[0].Done {
		t.Fatalf("with the reply %+v", r3.Comments)
	}
	if got := commentMarkIDs(textNode(r3.Doc, "world")); strings.Join(got, ",") != "0,1,2" {
		t.Errorf("the reply must cover the range of its parent: %v", got)
	}
	ex = string(partsOf(t, out)["word/commentsExtended.xml"])
	if !strings.Contains(ex, `w15:paraIdParent="1A2B3C01"`) || strings.Count(ex, "<w15:commentEx") != 3 {
		t.Errorf("commentsExtended.xml:\n%s", ex)
	}

	// The same session saves again with the id the frontend knows the reply by: no second copy.
	out2 := saveWith(t, s2, r2.Doc, SaveOptions{Comments: list})
	if !bytes.Equal(out, out2) {
		t.Error("saving the same list twice must be a no-op")
	}

	// A new comment on new text.
	_, r4 := mustOpen(t, out)
	again := textNode(r4.Doc, " again")
	again.Marks = append(again.Marks, newMark(MarkComment, "id", "mine"))
	sortMarks(again.Marks)
	s4, _ := mustOpen(t, out)
	list = append(append([]Comment(nil), r4.Comments...), Comment{ID: "mine", Author: "Dee", Text: "new one"})
	out = saveWith(t, s4, r4.Doc, SaveOptions{Comments: list})
	_, r5 := mustOpen(t, out)
	if len(r5.Comments) != 4 || r5.Comments[3].Text != "new one" || r5.Comments[3].ID != "3" {
		t.Fatalf("new comment %+v", r5.Comments)
	}
	if got := commentMarkIDs(textNode(r5.Doc, " again")); strings.Join(got, ",") != "3" {
		t.Errorf("marks of the new comment: %v", got)
	}
}

func TestCommentsAreDeletedWithTheirAnchors(t *testing.T) {
	data := commentedDocx(t)
	s, res := mustOpen(t, data)
	// The reply goes; the frontend leaves the mark of it in the text (the engine drops anchors of comments that do not exist).
	out := saveWith(t, s, res.Doc, SaveOptions{Comments: res.Comments[:1]})
	parts := partsOf(t, out)
	if strings.Contains(string(parts["word/comments.xml"]), "Done, thanks") || strings.Contains(string(parts["word/commentsExtended.xml"]), "1A2B3C02") {
		t.Errorf("the reply is still in the comment parts")
	}
	x := string(parts["word/document.xml"])
	if strings.Contains(x, `w:id="1"`) || !strings.Contains(x, `<w:commentRangeStart w:id="0"/>`) {
		t.Errorf("document.xml:\n%s", x)
	}
	_, r2 := mustOpen(t, out)
	if len(r2.Comments) != 1 || strings.Join(commentMarkIDs(textNode(r2.Doc, "world")), ",") != "0" {
		t.Errorf("reopened %+v %s", r2.Comments, normalized(t, r2.Doc))
	}
	// Every comment goes.
	s3, _ := mustOpen(t, data)
	out = saveWith(t, s3, res.Doc, SaveOptions{Comments: []Comment{}})
	_, r3 := mustOpen(t, out)
	if len(r3.Comments) != 0 || strings.Contains(docXML(t, out), "comment") {
		t.Errorf("empty list: %+v", r3.Comments)
	}
}

func TestCommentErrors(t *testing.T) {
	s, res := mustOpen(t, commentedDocx(t))
	bad := map[string][]Comment{
		"duplicate id":    {{ID: "a", Text: "x"}, {ID: "a", Text: "y"}},
		"missing parent":  {{ID: "a", Text: "x", ParentID: "zz"}},
		"cycle":           {{ID: "a", ParentID: "b"}, {ID: "b", ParentID: "a"}},
		"empty id":        {{ID: "", Text: "x"}},
		"unanchored":      append(append([]Comment(nil), res.Comments...), Comment{ID: "loose", Author: "x", Text: "nowhere"}),
		"control in id":   {{ID: "a\x01"}},
		"author too long": {{ID: "a", Author: strings.Repeat("x", 300)}},
	}
	for name, list := range bad {
		if _, err := s.SaveWith(mustJSON(t, res.Doc), SaveOptions{Comments: list}); err == nil || !hasCode(err) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// A refused save leaves nothing behind.
	out, err := s.SaveWith(mustJSON(t, res.Doc), SaveOptions{})
	if err != nil || !bytes.Equal(out, commentedDocx(t)) {
		t.Errorf("a refused save changed the session: %v", err)
	}
}

func TestCommentAnchoredAtAPoint(t *testing.T) {
	cm := `<w:comments ` + wnsDecl + `><w:comment w:id="5" w:author="Lo" w:initials="L"><w:p><w:r><w:t>point</w:t></w:r></w:p></w:comment></w:comments>`
	data := richDocx(t, `<w:p><w:r><w:t>a</w:t></w:r><w:r><w:commentReference w:id="5"/></w:r><w:r><w:t>b</w:t></w:r></w:p>`,
		tpart{name: "word/comments.xml", data: []byte(cm), ct: ctComments})
	s, res := mustOpen(t, data)
	if res.ReadOnly || len(res.Comments) != 1 {
		t.Fatalf("%v %+v", res.Reasons, res.Comments)
	}
	anchors := findAll(res.Doc, NodeCommentAnchor)
	if len(anchors) != 1 || anchors[0].str("id") != "5" {
		t.Fatalf("anchors: %s", normalized(t, res.Doc))
	}
	forceRewrite(s)
	out := mustSave(t, s, res.Doc)
	checkPackage(t, out)
	x := docXML(t, out)
	if !strings.Contains(x, `<w:commentRangeStart w:id="5"/><w:commentRangeEnd w:id="5"/>`) {
		t.Errorf("a collapsed range is written as a start and an end:\n%s", x)
	}
	_, r2 := mustOpen(t, out)
	if normalized(t, r2.Doc) != normalized(t, res.Doc) {
		t.Errorf("round trip:\n%s\n%s", normalized(t, r2.Doc), normalized(t, res.Doc))
	}
}

func TestCommentRangeAcrossParagraphs(t *testing.T) {
	cm := `<w:comments ` + wnsDecl + `><w:comment w:id="3" w:author="Lo"><w:p><w:r><w:t>span</w:t></w:r></w:p></w:comment></w:comments>`
	body := `<w:p><w:r><w:t xml:space="preserve">one </w:t></w:r><w:commentRangeStart w:id="3"/><w:r><w:t>two</w:t></w:r></w:p><w:p><w:r><w:t>three</w:t></w:r><w:commentRangeEnd w:id="3"/><w:r><w:commentReference w:id="3"/></w:r><w:r><w:t xml:space="preserve"> four</w:t></w:r></w:p>`
	s, res := mustOpen(t, richDocx(t, body, tpart{name: "word/comments.xml", data: []byte(cm), ct: ctComments}))
	if strings.Join(commentMarkIDs(textNode(res.Doc, "two")), ",") != "3" || strings.Join(commentMarkIDs(textNode(res.Doc, "three")), ",") != "3" ||
		len(commentMarkIDs(textNode(res.Doc, "one "))) != 0 || len(commentMarkIDs(textNode(res.Doc, " four"))) != 0 {
		t.Fatalf("marks: %s", normalized(t, res.Doc))
	}
	forceRewrite(s)
	out := mustSave(t, s, res.Doc)
	x := docXML(t, out)
	start, end := strings.Index(x, `<w:commentRangeStart w:id="3"/>`), strings.Index(x, `<w:commentRangeEnd w:id="3"/>`)
	mid := strings.Index(x, "</w:p>")
	if start < 0 || end < 0 || start >= mid || mid >= end || strings.Count(x, "commentRangeStart") != 1 {
		t.Errorf("the range must start in the first paragraph and end in the second:\n%s", x)
	}
}

func TestCommentsInHeadersAndNotesDoNotBlock(t *testing.T) {
	w := `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"`
	fn := `<w:footnotes ` + w + `><w:footnote w:id="1"><w:p><w:commentRangeStart w:id="0"/><w:r><w:t>noted</w:t></w:r><w:commentRangeEnd w:id="0"/><w:r><w:commentReference w:id="0"/></w:r></w:p></w:footnote></w:footnotes>`
	hd := `<w:hdr ` + w + `><w:p><w:commentRangeStart w:id="0"/><w:r><w:t>head</w:t></w:r></w:p></w:hdr>`
	body := `<w:p><w:r><w:t>x</w:t></w:r><w:r><w:footnoteReference w:id="1"/></w:r></w:p><w:sectPr><w:headerReference w:type="default" r:id="rId12"/></w:sectPr>`
	cm := `<w:comments ` + wnsDecl + `><w:comment w:id="0" w:author="Lo"><w:p><w:r><w:t>c</w:t></w:r></w:p></w:comment></w:comments>`
	data := richDocx(t, body, tpart{name: "word/comments.xml", data: []byte(cm), ct: ctComments},
		tpart{name: "word/footnotes.xml", data: []byte(fn), ct: ctFootn}, tpart{name: "word/header1.xml", data: []byte(hd), ct: ctHeader})
	s, res := mustOpen(t, data)
	if res.ReadOnly {
		t.Fatalf("read-only: %v", res.Reasons)
	}
	if h := res.HeaderFooter.Header.Default; h == nil || !h.Locked {
		t.Errorf("a header with comment anchors is kept as it is: %+v", h)
	}
	if len(res.Notes.Footnotes) != 1 || res.Notes.Footnotes[0].Locked {
		t.Fatalf("notes %+v", res.Notes)
	}
	// The anchor in the note is an opaque atom: it stays.
	if findNode(res.Notes.Footnotes[0].Doc, func(n *Node) bool { return n.Type == NodeOpaqueIn }) == nil {
		t.Errorf("note: %s", normalized(t, res.Notes.Footnotes[0].Doc))
	}
	// Deleting the comment removes its anchors from the note too.
	out := saveWith(t, s, res.Doc, SaveOptions{Comments: []Comment{}})
	if f := string(partsOf(t, out)["word/footnotes.xml"]); strings.Contains(f, "comment") || !strings.Contains(f, "noted") {
		t.Errorf("footnotes.xml:\n%s", f)
	}
}

const revBody = `<w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="1"/></w:numPr></w:pPr><w:r><w:t xml:space="preserve">First </w:t></w:r><w:ins w:id="10" w:author="Ann" w:date="2026-01-01T09:00:00Z"><w:r><w:rPr><w:b/></w:rPr><w:t>added</w:t></w:r></w:ins></w:p><w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="1"/></w:numPr></w:pPr><w:del w:id="11" w:author="Bob" w:date="2026-01-02T09:00:00Z"><w:r><w:delText>removed item</w:delText></w:r></w:del></w:p>`

func TestRevisionsAreModelledAndRoundTrip(t *testing.T) {
	data := richDocx(t, revBody)
	s, res := mustOpen(t, data)
	if res.ReadOnly {
		t.Fatalf("tracked changes are modelled: %v", res.Reasons)
	}
	a, d := textNode(res.Doc, "added"), textNode(res.Doc, "removed item")
	ins, ok1 := findMark(a.Marks, MarkInsertion)
	del, ok2 := findMark(d.Marks, MarkDeletion)
	if !ok1 || !ok2 || ins.str("id") != "10" || ins.str("author") != "Ann" || ins.str("date") != "2026-01-01T09:00:00Z" || del.str("id") != "11" || del.str("author") != "Bob" {
		t.Fatalf("marks %v %v", ins, del)
	}
	if !hasMark(a, MarkBold) || len(findAll(res.Doc, NodeOrderedList)) == 0 {
		t.Errorf("the revision sits in an ordered list with its own formatting: %s", normalized(t, res.Doc))
	}
	if out := mustSave(t, s, res.Doc); !bytes.Equal(out, data) {
		t.Error("an unedited document must come back unchanged")
	}
	forceRewrite(s)
	out := mustSave(t, s, res.Doc)
	checkPackage(t, out)
	x := docXML(t, out)
	for _, want := range []string{
		`<w:ins w:id="10" w:author="Ann" w:date="2026-01-01T09:00:00Z"><w:r><w:rPr><w:b/></w:rPr><w:t>added</w:t></w:r></w:ins>`,
		`<w:del w:id="11" w:author="Bob" w:date="2026-01-02T09:00:00Z"><w:r><w:delText>removed item</w:delText></w:r></w:del>`,
	} {
		if !strings.Contains(x, want) {
			t.Errorf("document.xml lacks %s:\n%s", want, x)
		}
	}
	_, r2 := mustOpen(t, out)
	if normalized(t, r2.Doc) != normalized(t, res.Doc) {
		t.Errorf("round trip:\n%s\n%s", normalized(t, r2.Doc), normalized(t, res.Doc))
	}
}

func TestRevisionEditsGetFreshUniqueIds(t *testing.T) {
	s, res := mustOpen(t, richDocx(t, revBody))
	p := findAll(res.Doc, NodeParagraph)[0]
	// New insertions by the editor (no id), another one that repeats an id, and a plain text in between.
	p.Content = append(p.Content,
		&Node{Type: NodeText, Text: " mine", Marks: []Mark{newMark(MarkInsertion, "author", "Me", "date", "2026-03-01T10:00:00.000Z")}},
		&Node{Type: NodeText, Text: " plain"},
		&Node{Type: NodeText, Text: " clash", Marks: []Mark{newMark(MarkInsertion, "id", "10", "author", "Ann", "date", "2026-01-01T09:00:00Z")}},
		&Node{Type: NodeText, Text: " bad", Marks: []Mark{newMark(MarkInsertion, "id", "-5", "author", "", "date", "not a date")}})
	// A tracked deletion of text another author inserted: w:ins around w:del.
	for _, n := range p.Content {
		if n.Text == "added" {
			n.Marks = append(n.Marks, newMark(MarkDeletion, "id", "12", "author", "Cy"))
			sortMarks(n.Marks)
		}
	}
	out := saveWith(t, s, res.Doc, SaveOptions{})
	x := docXML(t, out)
	ids := map[string]int{}
	for _, m := range regexpAll(`<w:(?:ins|del|moveFrom|moveTo) w:id="(-?[0-9]+)"`, x) {
		ids[m]++
	}
	for id, n := range ids {
		if n != 1 {
			t.Errorf("revision id %s is used %d times:\n%s", id, n, x)
		}
	}
	if len(ids) != 6 { // 10, 11 and 12, "mine", "clash", "bad"
		t.Errorf("revision ids %v:\n%s", ids, x)
	}
	if !strings.Contains(x, `<w:ins w:id="10" w:author="Ann" w:date="2026-01-01T09:00:00Z"><w:del w:id="12" w:author="Cy"><w:r><w:rPr><w:b/></w:rPr><w:delText>added</w:delText>`) {
		t.Errorf("a deleted insertion is w:ins around w:del with w:delText:\n%s", x)
	}
	if strings.Contains(x, "not a date") || strings.Contains(x, `w:id="-5"`) || !strings.Contains(x, `w:author="Unknown"`) {
		t.Errorf("a bad id, author or date must not be written:\n%s", x)
	}
	if strings.Contains(x, "<w:ins><") || !strings.Contains(x, "<w:r><w:t xml:space=\"preserve\"> plain</w:t></w:r>") {
		t.Errorf("plain text between revisions stays plain:\n%s", x)
	}
	_, r2 := mustOpen(t, out)
	if r2.ReadOnly || !strings.Contains(plain(r2.Doc), " mine plain clash bad") {
		t.Errorf("reopened: %v %q", r2.Reasons, plain(r2.Doc))
	}
}

func regexpAll(pattern, s string) []string {
	var out []string
	for _, m := range regexp.MustCompile(pattern).FindAllStringSubmatch(s, -1) {
		out = append(out, m[1])
	}
	return out
}

func TestMovedTextIsInsertionAndDeletion(t *testing.T) {
	body := `<w:p><w:moveFromRangeStart w:id="19" w:name="move1"/><w:moveFrom w:id="20" w:author="A" w:date="2026-01-01T00:00:00Z"><w:r><w:delText>moved</w:delText></w:r></w:moveFrom><w:moveFromRangeEnd w:id="19"/></w:p><w:p><w:moveToRangeStart w:id="21" w:name="move1"/><w:moveTo w:id="22" w:author="A" w:date="2026-01-01T00:00:00Z"><w:r><w:t>moved</w:t></w:r></w:moveTo><w:moveToRangeEnd w:id="21"/></w:p>`
	s, res := mustOpen(t, richDocx(t, body))
	if res.ReadOnly {
		t.Fatalf("%v", res.Reasons)
	}
	nodes := findAll(res.Doc, NodeText)
	if len(nodes) != 2 || !hasMark(nodes[0], MarkDeletion) || !hasMark(nodes[1], MarkInsertion) {
		t.Fatalf("%s", normalized(t, res.Doc))
	}
	if m, _ := findMark(nodes[0].Marks, MarkDeletion); m.Attrs["move"] != true {
		t.Errorf("move flag: %v", m)
	}
	forceRewrite(s)
	out := mustSave(t, s, res.Doc)
	x := docXML(t, out)
	for _, want := range []string{`<w:moveFrom w:id="20"`, `<w:moveTo w:id="22"`, `<w:delText>moved</w:delText>`, `<w:moveFromRangeStart w:id="19" w:name="move1"/>`, `<w:moveToRangeEnd w:id="21"/>`} {
		if !strings.Contains(x, want) {
			t.Errorf("document.xml lacks %s:\n%s", want, x)
		}
	}
}

func TestFormatChangesAreModelled(t *testing.T) {
	body := `<w:p><w:pPr><w:jc w:val="center"/><w:spacing w:before="120"/><w:pPrChange w:id="31" w:author="Ann" w:date="2026-01-01T00:00:00Z"><w:pPr><w:pStyle w:val="CommentText"/><w:jc w:val="right"/></w:pPr></w:pPrChange></w:pPr><w:r><w:rPr><w:b/><w:rPrChange w:id="30" w:author="Ann" w:date="2026-01-01T00:00:00Z"><w:rPr><w:i/><w:noProof/></w:rPr></w:rPrChange></w:rPr><w:t>styled</w:t></w:r></w:p>`
	data := richDocx(t, body)
	s, res := mustOpen(t, data)
	if res.ReadOnly {
		t.Fatalf("%v", res.Reasons)
	}
	n := textNode(res.Doc, "styled")
	fc, ok := findMark(n.Marks, MarkFormatChange)
	if !ok || !hasMark(n, MarkBold) || fc.str("id") != "30" || fc.str("author") != "Ann" {
		t.Fatalf("run format change: %v", n.Marks)
	}
	before := anyToMarks(fc.Attrs["before"])
	if len(before) != 2 || before[0].Type != MarkItalic || before[1].Type != MarkOpaque {
		t.Errorf("before: %v", before)
	}
	p := findAll(res.Doc, NodeParagraph)[0]
	pc, _ := p.Attrs["formatChange"].(map[string]any)
	pb, _ := pc["before"].(map[string]any)
	if pc == nil || pc["id"] != "31" || pb["align"] != "right" || pb["style"] != "CommentText" || p.str("align") != "center" {
		t.Fatalf("paragraph format change: %v", p.Attrs)
	}
	if out := mustSave(t, s, res.Doc); !bytes.Equal(out, data) {
		t.Error("an unedited document must come back unchanged")
	}
	forceRewrite(s)
	out := mustSave(t, s, res.Doc)
	x := docXML(t, out)
	for _, want := range []string{
		`<w:rPr><w:b/><w:rPrChange w:id="30" w:author="Ann" w:date="2026-01-01T00:00:00Z"><w:rPr><w:i/><w:noProof/></w:rPr></w:rPrChange></w:rPr>`,
		`<w:pPrChange w:id="31" w:author="Ann" w:date="2026-01-01T00:00:00Z"><w:pPr><w:pStyle w:val="CommentText"/><w:jc w:val="right"/></w:pPr></w:pPrChange>`,
	} {
		if !strings.Contains(x, want) {
			t.Errorf("document.xml lacks %s:\n%s", want, x)
		}
	}
	_, r2 := mustOpen(t, out)
	if normalized(t, r2.Doc) != normalized(t, res.Doc) {
		t.Errorf("round trip:\n%s\n%s", normalized(t, r2.Doc), normalized(t, res.Doc))
	}
	// Rejecting the change: the frontend puts the old marks back and drops the attribute.
	n.Marks = before
	delete(p.Attrs, "formatChange")
	out = saveWith(t, s, res.Doc, SaveOptions{})
	x = docXML(t, out)
	if strings.Contains(x, "Change") || !strings.Contains(x, `<w:rPr><w:i/><w:noProof/></w:rPr>`) {
		t.Errorf("a rejected change leaves no w:rPrChange:\n%s", x)
	}
}

func TestTableRowAndCellRevisions(t *testing.T) {
	body := `<w:tbl><w:tblGrid><w:gridCol w:w="2000"/><w:gridCol w:w="2000"/></w:tblGrid><w:tr><w:trPr><w:cantSplit/><w:ins w:id="40" w:author="Ann" w:date="2026-01-01T00:00:00Z"/></w:trPr><w:tc><w:tcPr><w:tcW w:w="2000" w:type="dxa"/></w:tcPr><w:p><w:r><w:t>new row</w:t></w:r></w:p></w:tc><w:tc><w:tcPr><w:tcW w:w="2000" w:type="dxa"/><w:cellIns w:id="41" w:author="Ann"/></w:tcPr><w:p><w:ins w:id="42" w:author="Ann"><w:r><w:t>new cell</w:t></w:r></w:ins></w:p></w:tc></w:tr><w:tr><w:trPr><w:del w:id="43" w:author="Bob"/></w:trPr><w:tc><w:tcPr><w:tcW w:w="2000" w:type="dxa"/></w:tcPr><w:p><w:del w:id="44" w:author="Bob"><w:r><w:delText>gone row</w:delText></w:r></w:del></w:p></w:tc><w:tc><w:tcPr><w:tcW w:w="2000" w:type="dxa"/><w:cellDel w:id="45" w:author="Bob"/></w:tcPr><w:p/></w:tc></w:tr></w:tbl><w:p/>`
	data := richDocx(t, body)
	s, res := mustOpen(t, data)
	if res.ReadOnly {
		t.Fatalf("%v", res.Reasons)
	}
	rows := findAll(res.Doc, NodeTableRow)
	r0, _ := rows[0].Attrs["revision"].(map[string]any)
	r1, _ := rows[1].Attrs["revision"].(map[string]any)
	if r0["type"] != MarkInsertion || r0["id"] != "40" || r1["type"] != MarkDeletion || r1["author"] != "Bob" {
		t.Fatalf("row revisions: %v %v", rows[0].Attrs, rows[1].Attrs)
	}
	if out := mustSave(t, s, res.Doc); !bytes.Equal(out, data) {
		t.Error("an unedited document must come back unchanged")
	}
	forceRewrite(s)
	out := mustSave(t, s, res.Doc)
	checkPackage(t, out)
	x := docXML(t, out)
	for _, want := range []string{
		`<w:trPr><w:cantSplit/><w:ins w:id="40" w:author="Ann" w:date="2026-01-01T00:00:00Z"/></w:trPr>`,
		`<w:trPr><w:del w:id="43" w:author="Bob"/></w:trPr>`, `<w:cellIns w:id="41" w:author="Ann"/>`, `<w:cellDel w:id="45" w:author="Bob"/>`,
		`<w:delText>gone row</w:delText>`,
	} {
		if !strings.Contains(x, want) {
			t.Errorf("document.xml lacks %s:\n%s", want, x)
		}
	}
	_, r2 := mustOpen(t, out)
	if normalized(t, r2.Doc) != normalized(t, res.Doc) {
		t.Errorf("round trip:\n%s\n%s", normalized(t, r2.Doc), normalized(t, res.Doc))
	}
	// The editor adds a row that is a tracked insertion: its table_row gets the attribute.
	tbl := findAll(res.Doc, NodeTable)[0]
	nr := &Node{Type: NodeTableRow, Attrs: map[string]any{"revision": map[string]any{"type": "insertion", "author": "Me"}}, Content: []*Node{
		{Type: NodeTableCell, Content: []*Node{para("a")}}, {Type: NodeTableCell, Content: []*Node{para("b")}}}}
	tbl.Content = append(tbl.Content, nr)
	out = saveWith(t, s, res.Doc, SaveOptions{})
	if x := docXML(t, out); !strings.Contains(x, `<w:trPr><w:ins w:id="46" w:author="Me"/></w:trPr>`) {
		t.Errorf("new row revision:\n%s", x)
	}
}

func TestUnmodelledRevisionsStayReadOnly(t *testing.T) {
	for name, body := range map[string]string{
		"table properties": `<w:tbl><w:tblPr><w:tblPrChange w:id="1" w:author="a"><w:tblPr/></w:tblPrChange></w:tblPr><w:tblGrid><w:gridCol w:w="2000"/></w:tblGrid><w:tr><w:tc><w:p/></w:tc></w:tr></w:tbl>`,
		"section":          `<w:p/><w:sectPr><w:sectPrChange w:id="1" w:author="a"><w:sectPr/></w:sectPrChange></w:sectPr>`,
		"cell merge":       `<w:tbl><w:tblGrid><w:gridCol w:w="2000"/></w:tblGrid><w:tr><w:tc><w:tcPr><w:cellMerge w:id="1" w:author="a"/></w:tcPr><w:p/></w:tc></w:tr></w:tbl>`,
	} {
		_, res := mustOpen(t, richDocx(t, body))
		if !res.ReadOnly || res.Reason != ReasonRevisions {
			t.Errorf("%s: readOnly=%v %v", name, res.ReadOnly, res.Reasons)
		}
	}
}

func TestTrackChangesFlag(t *testing.T) {
	settings := func(inner string) tpart {
		return tpart{name: "word/settings.xml", ct: ctSettings, data: []byte(`<w:settings xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` + inner + `</w:settings>`)}
	}
	data := richDocx(t, `<w:p><w:r><w:t>x</w:t></w:r></w:p>`, settings(`<w:defaultTabStop w:val="708"/><w:trackRevisions/>`))
	s, res := mustOpen(t, data)
	if res.ReadOnly || !res.TrackChanges {
		t.Fatalf("readOnly=%v trackChanges=%v %v", res.ReadOnly, res.TrackChanges, res.Reasons)
	}
	// nil leaves it as it is; the same value changes nothing.
	on := true
	if out := saveWith(t, s, res.Doc, SaveOptions{TrackChanges: &on}); !bytes.Equal(out, data) {
		t.Error("the flag as it is must not change the package")
	}
	off := false
	out := saveWith(t, s, res.Doc, SaveOptions{TrackChanges: &off})
	st := string(partsOf(t, out)["word/settings.xml"])
	if strings.Contains(st, "trackRevisions") || !strings.Contains(st, "defaultTabStop") {
		t.Errorf("settings.xml: %s", st)
	}
	s2, r2 := mustOpen(t, out)
	if r2.TrackChanges {
		t.Error("the flag is still on")
	}
	out = saveWith(t, s2, r2.Doc, SaveOptions{TrackChanges: &on})
	st = string(partsOf(t, out)["word/settings.xml"])
	if !strings.Contains(st, "trackRevisions") || strings.Index(st, "trackRevisions") > strings.Index(st, "defaultTabStop") {
		t.Errorf("trackRevisions goes before defaultTabStop: %s", st)
	}
	if _, r3 := mustOpen(t, out); !r3.TrackChanges {
		t.Error("the flag is off")
	}
	// A document without settings gets them when the flag is turned on.
	s4, r4 := mustOpen(t, richDocx(t, `<w:p/>`))
	out = saveWith(t, s4, r4.Doc, SaveOptions{TrackChanges: &on})
	if _, r5 := mustOpen(t, out); !r5.TrackChanges {
		t.Error("settings were not created")
	}
	// Both flags in one save.
	hf := &HFInput{EvenAndOdd: true}
	s6, r6 := mustOpen(t, data)
	out = saveWith(t, s6, r6.Doc, SaveOptions{TrackChanges: &off, HeaderFooter: hf})
	st = string(partsOf(t, out)["word/settings.xml"])
	if strings.Contains(st, "trackRevisions") || !strings.Contains(st, "evenAndOddHeaders") {
		t.Errorf("settings.xml: %s", st)
	}
}

const noteW = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`

const footnotesXML = `<w:footnotes ` + noteW + `><w:footnote w:type="separator" w:id="-1"><w:p><w:r><w:separator/></w:r></w:p></w:footnote><w:footnote w:type="continuationSeparator" w:id="0"><w:p><w:r><w:continuationSeparator/></w:r></w:p></w:footnote><w:footnote w:id="1"><w:p><w:pPr><w:pStyle w:val="FootnoteText"/></w:pPr><w:r><w:rPr><w:rStyle w:val="FootnoteReference"/></w:rPr><w:footnoteRef/></w:r><w:r><w:t xml:space="preserve"> A </w:t></w:r><w:r><w:rPr><w:b/></w:rPr><w:t>bold</w:t></w:r><w:r><w:t xml:space="preserve"> note.</w:t></w:r></w:p></w:footnote></w:footnotes>`

const footnoteBody = `<w:p><w:r><w:t>Text</w:t></w:r><w:r><w:rPr><w:rStyle w:val="FootnoteReference"/></w:rPr><w:footnoteReference w:id="1"/></w:r><w:r><w:t xml:space="preserve"> more.</w:t></w:r></w:p>`

func footnoteDocx(t testing.TB) []byte {
	return richDocx(t, footnoteBody, tpart{name: "word/footnotes.xml", data: []byte(footnotesXML), ct: ctFootn})
}

func noteInput(t testing.TB, id string, doc *Node) NoteInput {
	return NoteInput{ID: id, Doc: mustJSON(t, doc)}
}

func TestFootnotesAreModelled(t *testing.T) {
	data := footnoteDocx(t)
	s, res := mustOpen(t, data)
	if res.ReadOnly {
		t.Fatalf("%v", res.Reasons)
	}
	if len(res.Notes.Footnotes) != 1 || len(res.Notes.Endnotes) != 0 {
		t.Fatalf("notes %+v", res.Notes)
	}
	n := res.Notes.Footnotes[0]
	if n.ID != "1" || n.Locked || n.Doc == nil || plain(n.Doc) != " A bold note." {
		t.Fatalf("note %+v %s", n, normalized(t, n.Doc))
	}
	if !hasMark(textNode(n.Doc, "bold"), MarkBold) || findAll(n.Doc, NodeParagraph)[0].str("style") != "FootnoteText" {
		t.Errorf("the note keeps its formatting: %s", normalized(t, n.Doc))
	}
	ref := findAll(res.Doc, NodeFootnoteRef)
	if len(ref) != 1 || ref[0].str("id") != "1" {
		t.Fatalf("references: %s", normalized(t, res.Doc))
	}
	if out := mustSave(t, s, res.Doc); !bytes.Equal(out, data) {
		t.Error("an unedited document must come back unchanged")
	}
	forceRewrite(s)
	out := mustSave(t, s, res.Doc)
	checkPackage(t, out)
	x := docXML(t, out)
	if !strings.Contains(x, `<w:r><w:rPr><w:rStyle w:val="FootnoteReference"/></w:rPr><w:footnoteReference w:id="1"/></w:r>`) {
		t.Errorf("the reference run:\n%s", x)
	}
	if !bytes.Equal(partsOf(t, out)["word/footnotes.xml"], partsOf(t, data)["word/footnotes.xml"]) {
		t.Error("footnotes.xml must not change when the notes are not given")
	}
	_, r2 := mustOpen(t, out)
	if normalized(t, r2.Doc) != normalized(t, res.Doc) {
		t.Errorf("round trip:\n%s\n%s", normalized(t, r2.Doc), normalized(t, res.Doc))
	}
}

func TestFootnotesAreEditedAddedAndRemoved(t *testing.T) {
	data := footnoteDocx(t)
	s, res := mustOpen(t, data)

	// Same note given back: nothing is written.
	same := &NotesInput{Footnotes: []NoteInput{noteInput(t, "1", res.Notes.Footnotes[0].Doc)}}
	if out := saveWith(t, s, res.Doc, SaveOptions{Notes: same}); !bytes.Equal(out, data) {
		t.Error("an unchanged note must not change the package")
	}

	// Edit the text: the part is rewritten with the separators and the number of the note.
	nd := res.Notes.Footnotes[0].Doc
	textNode(nd, " note.").Text = " changed."
	out := saveWith(t, s, res.Doc, SaveOptions{Notes: &NotesInput{Footnotes: []NoteInput{noteInput(t, "1", nd)}}})
	parts := partsOf(t, out)
	f := string(parts["word/footnotes.xml"])
	for _, want := range []string{`w:type="separator" w:id="-1"`, `w:type="continuationSeparator" w:id="0"`, "<w:separator/>", "<w:continuationSeparator/>", " changed.", "<w:footnoteRef/>", `<w:pStyle w:val="FootnoteText"/>`} {
		if !strings.Contains(f, want) {
			t.Errorf("footnotes.xml lacks %q:\n%s", want, f)
		}
	}
	if strings.Contains(f, "note.") && !strings.Contains(f, "changed.") {
		t.Errorf("old text:\n%s", f)
	}
	if !bytes.Equal(parts["word/document.xml"], partsOf(t, data)["word/document.xml"]) {
		t.Error("the body must not be rewritten for a change of a note")
	}
	s2, r2 := mustOpen(t, out)
	if plain(r2.Notes.Footnotes[0].Doc) != " A bold changed." {
		t.Fatalf("reopened %q", plain(r2.Notes.Footnotes[0].Doc))
	}

	// A new footnote: reference node in the text and the note in the list.
	p := findAll(r2.Doc, NodeParagraph)[0]
	p.Content = append(p.Content, &Node{Type: NodeFootnoteRef, Attrs: map[string]any{"id": "fresh"}})
	fresh := &Node{Type: NodeDoc, Content: []*Node{{Type: NodeParagraph, Content: []*Node{
		{Type: NodeText, Text: "Brand new "},
		{Type: NodeText, Text: "link", Marks: []Mark{newMark(MarkLink, "href", "https://example.com/n")}},
		{Type: NodeText, Text: " and a revision", Marks: []Mark{newMark(MarkInsertion, "id", "1", "author", "Me")}}}}}}
	in := &NotesInput{Footnotes: []NoteInput{noteInput(t, "fresh", fresh)}}
	out = saveWith(t, s2, r2.Doc, SaveOptions{Notes: in})
	parts = partsOf(t, out)
	x, f := string(parts["word/document.xml"]), string(parts["word/footnotes.xml"])
	if !strings.Contains(x, `<w:rStyle w:val="FootnoteReference"/></w:rPr><w:footnoteReference w:id="2"/>`) {
		t.Errorf("the new reference:\n%s", x)
	}
	if !strings.Contains(f, `<w:footnote w:id="2">`) || !strings.Contains(f, "Brand new") || !strings.Contains(f, "<w:hyperlink") || !strings.Contains(f, "<w:ins ") {
		t.Errorf("footnotes.xml:\n%s", f)
	}
	if rels := string(parts["word/_rels/footnotes.xml.rels"]); !strings.Contains(rels, "https://example.com/n") {
		t.Errorf("the link of a note belongs to the relationships of the notes part: %s", rels)
	}
	_, r3 := mustOpen(t, out)
	if len(r3.Notes.Footnotes) != 2 || r3.Notes.Footnotes[1].ID != "2" || !strings.HasPrefix(strings.TrimSpace(plain(r3.Notes.Footnotes[1].Doc)), "Brand new link") {
		t.Fatalf("reopened %+v", r3.Notes)
	}
	// Saving again, the editor still calls the note "fresh": it is the same note.
	if out2 := saveWith(t, s2, r2.Doc, SaveOptions{Notes: in}); !bytes.Equal(out, out2) {
		t.Error("saving the same notes twice must be a no-op")
	}

	// Removing the reference removes the note.
	s4, r4 := mustOpen(t, out)
	p4 := findAll(r4.Doc, NodeParagraph)[0]
	kept := p4.Content[:0]
	for _, n := range p4.Content {
		if n.Type != NodeFootnoteRef || n.str("id") != "1" {
			kept = append(kept, n)
		}
	}
	p4.Content = kept
	out = saveWith(t, s4, r4.Doc, SaveOptions{})
	f = string(partsOf(t, out)["word/footnotes.xml"])
	if strings.Contains(f, `<w:footnote w:id="1">`) || !strings.Contains(f, `<w:footnote w:id="2">`) || !strings.Contains(f, `w:id="-1"`) || !strings.Contains(f, `w:id="0"`) {
		t.Errorf("footnotes.xml after removing a reference:\n%s", f)
	}
}

func TestFirstFootnoteCreatesThePart(t *testing.T) {
	data := richDocx(t, `<w:p><w:r><w:t>Text</w:t></w:r></w:p>`)
	s, res := mustOpen(t, data)
	p := findAll(res.Doc, NodeParagraph)[0]
	p.Content = append(p.Content, &Node{Type: NodeFootnoteRef, Attrs: map[string]any{"id": "7"}}, &Node{Type: NodeEndnoteRef, Attrs: map[string]any{"id": "e"}})
	in := &NotesInput{
		Footnotes: []NoteInput{noteInput(t, "7", &Node{Type: NodeDoc, Content: []*Node{para("The footnote")}})},
		Endnotes:  []NoteInput{noteInput(t, "e", &Node{Type: NodeDoc, Content: []*Node{para("The endnote")}})},
	}
	out := saveWith(t, s, res.Doc, SaveOptions{Notes: in})
	parts := partsOf(t, out)
	f, e := string(parts["word/footnotes.xml"]), string(parts["word/endnotes.xml"])
	if !strings.Contains(f, `w:type="separator" w:id="-1"`) || !strings.Contains(f, `<w:footnote w:id="7">`) || !strings.Contains(f, `<w:pStyle w:val="FootnoteText"/>`) || !strings.Contains(f, "The footnote") {
		t.Errorf("footnotes.xml:\n%s", f)
	}
	if !strings.Contains(e, `<w:endnote w:id="1">`) || !strings.Contains(e, "<w:endnoteRef/>") || !strings.Contains(e, "The endnote") {
		t.Errorf("endnotes.xml:\n%s", e)
	}
	_, r2 := mustOpen(t, out)
	if r2.ReadOnly || len(r2.Notes.Footnotes) != 1 || len(r2.Notes.Endnotes) != 1 || plain(r2.Notes.Endnotes[0].Doc) != " The endnote" && plain(r2.Notes.Endnotes[0].Doc) != "The endnote" {
		t.Fatalf("reopened %+v", r2.Notes)
	}
	if len(findAll(r2.Doc, NodeFootnoteRef)) != 1 || len(findAll(r2.Doc, NodeEndnoteRef)) != 1 {
		t.Errorf("references: %s", normalized(t, r2.Doc))
	}
}

func TestNoteErrors(t *testing.T) {
	data := richDocx(t, `<w:p><w:r><w:t>Text</w:t></w:r><w:r><w:footnoteReference w:id="1"/></w:r></w:p>`,
		tpart{name: "word/footnotes.xml", ct: ctFootn, data: []byte(`<w:footnotes ` + noteW + `><w:footnote w:id="1"><w:p><w:r><mc:AlternateContent xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"><mc:Choice><w:txbxContent><w:p><w:r><w:t>box</w:t></w:r></w:p></w:txbxContent></mc:Choice></mc:AlternateContent></w:r></w:p></w:footnote></w:footnotes>`)})
	s, res := mustOpen(t, data)
	if len(res.Notes.Footnotes) != 1 || !res.Notes.Footnotes[0].Locked || res.Notes.Footnotes[0].Doc != nil {
		t.Fatalf("a note with a text box is locked: %+v", res.Notes)
	}
	// The reference is still a node; saving without touching the note works, and writing the note fails.
	if findAll(res.Doc, NodeFootnoteRef) == nil {
		t.Fatalf("%s", normalized(t, res.Doc))
	}
	good := &Node{Type: NodeDoc, Content: []*Node{para("x")}}
	for name, in := range map[string]*NotesInput{
		"locked note": {Footnotes: []NoteInput{noteInput(t, "1", good)}},
		"empty id":    {Footnotes: []NoteInput{noteInput(t, "", good)}},
		"duplicate":   {Footnotes: []NoteInput{noteInput(t, "a", good), noteInput(t, "a", good)}},
		"bad json":    {Footnotes: []NoteInput{{ID: "a", Doc: []byte("{")}}},
	} {
		if _, err := s.SaveWith(mustJSON(t, res.Doc), SaveOptions{Notes: in}); err == nil || !hasCode(err) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// A reference to a note that does not exist.
	p := findAll(res.Doc, NodeParagraph)[0]
	p.Content = append(p.Content, &Node{Type: NodeFootnoteRef, Attrs: map[string]any{"id": "nowhere"}})
	if _, err := s.SaveWith(mustJSON(t, res.Doc), SaveOptions{}); err == nil || !hasCode(err) {
		t.Errorf("dangling reference: %v", err)
	}
	p.Content = p.Content[:len(p.Content)-1]
	if out, err := s.SaveWith(mustJSON(t, res.Doc), SaveOptions{}); err != nil || !bytes.Equal(out, data) {
		t.Errorf("a refused save changed the session: %v", err)
	}
}

func TestRevisionInANoteIsModelled(t *testing.T) {
	fn := `<w:footnotes ` + noteW + `><w:footnote w:id="1"><w:p><w:ins w:id="5" w:author="Ann"><w:r><w:t>new</w:t></w:r></w:ins><w:del w:id="6" w:author="Ann"><w:r><w:delText>old</w:delText></w:r></w:del></w:p></w:footnote></w:footnotes>`
	data := richDocx(t, `<w:p><w:r><w:footnoteReference w:id="1"/></w:r></w:p>`, tpart{name: "word/footnotes.xml", data: []byte(fn), ct: ctFootn})
	s, res := mustOpen(t, data)
	if res.ReadOnly || res.Notes.Footnotes[0].Locked {
		t.Fatalf("%v %+v", res.Reasons, res.Notes)
	}
	nd := res.Notes.Footnotes[0].Doc
	if !hasMark(textNode(nd, "new"), MarkInsertion) || !hasMark(textNode(nd, "old"), MarkDeletion) {
		t.Fatalf("%s", normalized(t, nd))
	}
	textNode(nd, "new").Text = "newer"
	out := saveWith(t, s, res.Doc, SaveOptions{Notes: &NotesInput{Footnotes: []NoteInput{noteInput(t, "1", nd)}}})
	f := string(partsOf(t, out)["word/footnotes.xml"])
	if !strings.Contains(f, `<w:ins w:id="5" w:author="Ann"><w:r><w:t>newer</w:t></w:r></w:ins>`) || !strings.Contains(f, `<w:del w:id="6" w:author="Ann"><w:r><w:delText>old</w:delText></w:r></w:del>`) {
		t.Errorf("footnotes.xml:\n%s", f)
	}
}

func TestEditableCopyKeepsWhatIsModelled(t *testing.T) {
	// Read-only for a text box; the comment and the revisions are modelled and stay.
	body := `<w:p><w:commentRangeStart w:id="0"/><w:r><w:t>kept</w:t></w:r><w:commentRangeEnd w:id="0"/><w:r><w:commentReference w:id="0"/></w:r><w:ins w:id="3" w:author="a"><w:r><w:t> inserted</w:t></w:r></w:ins><w:del w:id="4" w:author="a"><w:r><w:delText> deleted</w:delText></w:r></w:del></w:p>` +
		`<w:p><w:r><mc:AlternateContent xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"><mc:Choice Requires="wps"><w:drawing><wps:wsp xmlns:wps="http://schemas.microsoft.com/office/word/2010/wordprocessingShape"><wps:txbx><w:txbxContent><w:p><w:r><w:t>boxed</w:t></w:r></w:p></w:txbxContent></wps:txbx></wps:wsp></w:drawing></mc:Choice></mc:AlternateContent></w:r></w:p>`
	cm := `<w:comments ` + wnsDecl + `><w:comment w:id="0" w:author="Lo"><w:p><w:r><w:t>c</w:t></w:r></w:p></w:comment></w:comments>`
	data := richDocx(t, body, tpart{name: "word/comments.xml", data: []byte(cm), ct: ctComments})
	s, res := mustOpen(t, data)
	if !res.ReadOnly || strings.Join(res.Reasons, ",") != ReasonTextBox {
		t.Fatalf("reasons %v", res.Reasons)
	}
	cp, lost, err := s.EditableCopy()
	if err != nil || strings.Join(lost, ",") != LostTextBox {
		t.Fatalf("lost %v %v", lost, err)
	}
	_, r2 := mustOpen(t, cp)
	if r2.ReadOnly || len(r2.Comments) != 1 || !hasMark(textNode(r2.Doc, " inserted"), MarkInsertion) || !hasMark(textNode(r2.Doc, " deleted"), MarkDeletion) {
		t.Fatalf("the copy must keep the comment and the tracked changes: %v %+v %s", r2.Reasons, r2.Comments, normalized(t, r2.Doc))
	}
	// An unmodelled revision makes the copy accept all of them.
	body2 := `<w:p><w:ins w:id="3" w:author="a"><w:r><w:t>inserted</w:t></w:r></w:ins><w:del w:id="4" w:author="a"><w:r><w:delText> deleted</w:delText></w:r></w:del></w:p><w:p/><w:sectPr><w:sectPrChange w:id="9" w:author="a"><w:sectPr/></w:sectPrChange></w:sectPr>`
	s3, res3 := mustOpen(t, richDocx(t, body2))
	if !res3.ReadOnly || res3.Reason != ReasonRevisions {
		t.Fatalf("%v", res3.Reasons)
	}
	cp, lost, err = s3.EditableCopy()
	if err != nil || strings.Join(lost, ",") != LostRevisions {
		t.Fatalf("%v %v", lost, err)
	}
	if _, r4 := mustOpen(t, cp); r4.ReadOnly || plain(r4.Doc) != "inserted" {
		t.Errorf("accepted copy: %v %q", r4.Reasons, plain(r4.Doc))
	}
}

func TestCommentsPartThatCannotBeModelledIsReadOnly(t *testing.T) {
	dup := `<w:comments ` + wnsDecl + `><w:comment w:id="0" w:author="a"><w:p/></w:comment><w:comment w:id="0" w:author="b"><w:p/></w:comment></w:comments>`
	for name, cm := range map[string]string{"duplicate ids": dup, "not XML": "<w:comments"} {
		s, res := mustOpen(t, richDocx(t, `<w:p><w:r><w:t>x</w:t></w:r></w:p>`, tpart{name: "word/comments.xml", data: []byte(cm), ct: ctComments}))
		if !res.ReadOnly || res.Reason != ReasonComments {
			t.Errorf("%s: %v", name, res.Reasons)
			continue
		}
		cp, lost, err := s.EditableCopy()
		if err != nil || len(lost) != 1 || lost[0] != LostComments {
			t.Errorf("%s: %v %v", name, lost, err)
			continue
		}
		if _, r2 := mustOpen(t, cp); r2.ReadOnly {
			t.Errorf("%s: the copy is read-only", name)
		}
	}
}

func TestRichSaveKeepsTheOtherParts(t *testing.T) {
	// A document with all three: an edit of the text keeps the comment parts, the notes and the revisions.
	body := `<w:p><w:r><w:t xml:space="preserve">Hello </w:t></w:r><w:commentRangeStart w:id="0"/><w:r><w:t>world</w:t></w:r><w:commentRangeEnd w:id="0"/><w:r><w:commentReference w:id="0"/></w:r><w:ins w:id="7" w:author="a"><w:r><w:t> new</w:t></w:r></w:ins><w:r><w:footnoteReference w:id="1"/></w:r></w:p>`
	cm := `<w:comments ` + wnsDecl + `><w:comment w:id="0" w:author="Lo"><w:p w14:paraId="1A2B3C01"><w:r><w:t>c</w:t></w:r></w:p></w:comment></w:comments>`
	data := richDocx(t, body, tpart{name: "word/comments.xml", data: []byte(cm), ct: ctComments}, tpart{name: "word/footnotes.xml", data: []byte(footnotesXML), ct: ctFootn})
	s, res := mustOpen(t, data)
	if res.ReadOnly {
		t.Fatal(res.Reasons)
	}
	textNode(res.Doc, "Hello ").Text = "Goodbye "
	out := saveWith(t, s, res.Doc, SaveOptions{Comments: res.Comments, Notes: &NotesInput{Footnotes: []NoteInput{noteInput(t, "1", res.Notes.Footnotes[0].Doc)}}})
	parts, before := partsOf(t, out), partsOf(t, data)
	for _, name := range []string{"word/comments.xml", "word/footnotes.xml"} {
		if !bytes.Equal(parts[name], before[name]) {
			t.Errorf("%s changed", name)
		}
	}
	x := string(parts["word/document.xml"])
	for _, want := range []string{"Goodbye ", `<w:commentRangeStart w:id="0"/>`, `<w:ins w:id="7" w:author="a">`, `<w:footnoteReference w:id="1"/>`} {
		if !strings.Contains(x, want) {
			t.Errorf("document.xml lacks %s:\n%s", want, x)
		}
	}
	_, r2 := mustOpen(t, out)
	if r2.ReadOnly || len(r2.Comments) != 1 || len(r2.Notes.Footnotes) != 1 {
		t.Errorf("reopened: %v", r2.Reasons)
	}
	j, _ := json.Marshal(r2.Doc)
	if !strings.Contains(string(j), "Goodbye") {
		t.Error("the edit is lost")
	}
}

func TestParagraphMarkRevisionsAreKept(t *testing.T) {
	body := `<w:p><w:pPr><w:rPr><w:ins w:id="7" w:author="Ann" w:date="2026-01-01T00:00:00Z"/></w:rPr></w:pPr><w:ins w:id="8" w:author="Ann"><w:r><w:t>first</w:t></w:r></w:ins></w:p><w:p><w:pPr><w:rPr><w:del w:id="9" w:author="Bob"/></w:rPr></w:pPr><w:del w:id="10" w:author="Bob"><w:r><w:delText>second</w:delText></w:r></w:del></w:p>`
	s, res := mustOpen(t, richDocx(t, body))
	if res.ReadOnly {
		t.Fatal(res.Reasons)
	}
	forceRewrite(s)
	out := mustSave(t, s, res.Doc)
	x := docXML(t, out)
	for _, want := range []string{`<w:rPr><w:ins w:id="7" w:author="Ann" w:date="2026-01-01T00:00:00Z"/></w:rPr>`, `<w:rPr><w:del w:id="9" w:author="Bob"/></w:rPr>`} {
		if !strings.Contains(x, want) {
			t.Errorf("document.xml lacks %s:\n%s", want, x)
		}
	}
	// A paragraph split by the editor: the copy does not repeat the revision of the paragraph mark.
	p := findAll(res.Doc, NodeParagraph)[0]
	dup := &Node{Type: NodeParagraph, Attrs: map[string]any{"opaque": p.str("opaque")}, Content: []*Node{{Type: NodeText, Text: "split"}}}
	res.Doc.Content = append([]*Node{res.Doc.Content[0], dup}, res.Doc.Content[1:]...)
	out = saveWith(t, s, res.Doc, SaveOptions{})
	if x := docXML(t, out); strings.Count(x, `<w:ins w:id="7"`) != 1 {
		t.Errorf("the revision of the paragraph mark is written once:\n%s", x)
	}
}

func TestCommentsIdsPartIsKeptInStep(t *testing.T) {
	cm := `<w:comments ` + wnsDecl + `><w:comment w:id="0" w:author="Ann"><w:p w14:paraId="1A2B3C01"><w:r><w:t>one</w:t></w:r></w:p></w:comment></w:comments>`
	ids := `<w16cid:commentsIds xmlns:w16cid="http://schemas.microsoft.com/office/word/2016/wordml/cid"><w16cid:commentId w16cid:paraId="1A2B3C01" w16cid:durableId="2B000001"/></w16cid:commentsIds>`
	body := `<w:p><w:commentRangeStart w:id="0"/><w:r><w:t>a</w:t></w:r><w:commentRangeEnd w:id="0"/><w:r><w:commentReference w:id="0"/></w:r><w:r><w:t>b</w:t></w:r></w:p>`
	s, res := mustOpen(t, richDocx(t, body, tpart{name: "word/comments.xml", data: []byte(cm), ct: ctComments},
		tpart{name: "word/commentsIds.xml", data: []byte(ids), ct: ctCommentsIDs}))
	list := append([]Comment(nil), res.Comments...)
	for _, id := range []string{"x", "y"} {
		n := textNode(res.Doc, map[string]string{"x": "a", "y": "b"}[id])
		n.Marks = append(n.Marks, newMark(MarkComment, "id", id))
		sortMarks(n.Marks)
		list = append(list, Comment{ID: id, Author: "Bo", Text: "t" + id})
		// One save per new comment: the generated ids must not repeat across saves.
		out := saveWith(t, s, res.Doc, SaveOptions{Comments: list})
		s, res = mustOpen(t, out)
		list = append([]Comment(nil), res.Comments...)
	}
	out := saveWith(t, s, res.Doc, SaveOptions{Comments: res.Comments[:1]})
	got := string(partsOf(t, out)["word/commentsIds.xml"])
	if strings.Count(got, "<w16cid:commentId ") != 1 || !strings.Contains(got, "2B000001") {
		t.Errorf("after removing the new comments:\n%s", got)
	}
	// Two new comments: two different durable ids and paragraph ids.
	s2, r2 := mustOpen(t, richDocx(t, body, tpart{name: "word/comments.xml", data: []byte(cm), ct: ctComments},
		tpart{name: "word/commentsIds.xml", data: []byte(ids), ct: ctCommentsIDs}))
	l2 := append([]Comment(nil), r2.Comments...)
	n := textNode(r2.Doc, "a")
	n.Marks = append(n.Marks, newMark(MarkComment, "id", "p"), newMark(MarkComment, "id", "q"))
	sortMarks(n.Marks)
	l2 = append(l2, Comment{ID: "p", Author: "x", Text: "p"}, Comment{ID: "q", Author: "x", Text: "q"})
	out = saveWith(t, s2, r2.Doc, SaveOptions{Comments: l2})
	parts := partsOf(t, out)
	ix := string(parts["word/commentsIds.xml"])
	dur := regexpAll(`durableId="([0-9A-F]+)"`, ix)
	pid := regexpAll(`paraId="([0-9A-F]+)"`, string(parts["word/comments.xml"]))
	if len(dur) != 3 || dur[0] == dur[1] || dur[1] == dur[2] || len(pid) != 3 || pid[0] == pid[1] || pid[1] == pid[2] {
		t.Errorf("ids: %v %v\n%s", dur, pid, ix)
	}
}
