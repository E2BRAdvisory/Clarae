package pptx

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// ---- fixtures

const (
	hdrNS = `xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"`
	pml   = "application/vnd.openxmlformats-officedocument.presentationml."
)

func addOverride(t testing.TB, p *pkgFiles, part, ct string) {
	p.replace(t, "[Content_Types].xml", "</Types>", `<Override PartName="/`+part+`" ContentType="`+ct+`"/></Types>`)
}

// legacyCommentFiles is richFiles with legacy comments on slide 2: a comment of Ada with a position
// and a reply of Bob (PowerPoint 2013 threading).
func legacyCommentFiles(t testing.TB) *pkgFiles {
	p := richFiles(t)
	p.set("ppt/commentAuthors.xml", xmlDecl+`<p:cmAuthorLst `+hdrNS+`><p:cmAuthor id="0" name="Ada Lovelace" initials="AL" lastIdx="1" clrIdx="0"/><p:cmAuthor id="1" name="Bob" initials="B" lastIdx="1" clrIdx="1"/></p:cmAuthorLst>`)
	p.set("ppt/comments/comment1.xml", xmlDecl+`<p:cmLst `+hdrNS+`><p:cm authorId="0" dt="2024-03-01T09:30:00.000" idx="1"><p:pos x="1000" y="2000"/><p:text>First line</p:text></p:cm>`+
		`<p:cm authorId="1" dt="2024-03-02T10:00:00.000" idx="1"><p:pos x="10" y="10"/><p:text>Reply here</p:text><p:extLst><p:ext uri="{C676402C-5697-4E1C-873F-D02D1690AC5C}"><p15:threadingInfo xmlns:p15="http://schemas.microsoft.com/office/powerpoint/2012/main" timeZoneBias="0"><p15:parentCm authorId="0" idx="1"/></p15:threadingInfo></p:ext></p:extLst></p:cm></p:cmLst>`)
	addOverride(t, p, "ppt/commentAuthors.xml", pml+"commentAuthors+xml")
	addOverride(t, p, "ppt/comments/comment1.xml", pml+"comments+xml")
	p.replace(t, "ppt/slides/_rels/slide2.xml.rels", "</Relationships>", `<Relationship Id="rId20" Type="`+relBase+`comments" Target="../comments/comment1.xml"/></Relationships>`)
	p.replace(t, "ppt/_rels/presentation.xml.rels", "</Relationships>", `<Relationship Id="rId21" Type="`+relBase+`commentAuthors" Target="commentAuthors.xml"/></Relationships>`)
	return p
}

const (
	cmA1 = "{11111111-1111-4111-8111-111111111111}"
	cmA2 = "{22222222-2222-4222-8222-222222222222}"
	cmR1 = "{33333333-3333-4333-8333-333333333333}"
	auCy = "{AAAAAAAA-AAAA-4AAA-8AAA-AAAAAAAAAAAA}"
	auDi = "{BBBBBBBB-BBBB-4BBB-8BBB-BBBBBBBBBBBB}"
)

// modernCommentFiles is richFiles with modern comments on slide 2: a comment of Cy with a reply of
// Di, and a resolved comment of Di on shape 4, with an extension element that a save must keep.
func modernCommentFiles(t testing.TB) *pkgFiles {
	p := richFiles(t)
	const bd = `<p188:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr lang="en-US"/><a:t>%s</a:t></a:r></a:p></p188:txBody>`
	body := func(s string) string { return strings.Replace(bd, "%s", s, 1) }
	mk := `<pc:sldMkLst xmlns:pc="http://schemas.microsoft.com/office/powerpoint/2013/main/command"><pc:docMk/><pc:sldMk cId="1234" sldId="257"/></pc:sldMkLst>`
	p.set("ppt/authors.xml", xmlDecl+`<p188:authorLst `+hdrNS+` xmlns:p188="http://schemas.microsoft.com/office/powerpoint/2018/8/main"><p188:author id="`+auCy+`" name="Cy Twombly" initials="CT" userId="Cy" providerId="None"/><p188:author id="`+auDi+`" name="Di" initials="D" userId="Di" providerId="None"/></p188:authorLst>`)
	p.set("ppt/comments/modernComment_101_4D2.xml", xmlDecl+`<p188:cmLst `+hdrNS+` xmlns:p188="http://schemas.microsoft.com/office/powerpoint/2018/8/main">`+
		`<p188:cm id="`+cmA1+`" authorId="`+auCy+`" created="2024-05-01T08:00:00.000">`+mk+`<p188:pos x="500000" y="600000"/><p188:replyLst><p188:reply id="`+cmR1+`" authorId="`+auDi+`" created="2024-05-01T09:00:00.000">`+body("Looks good")+`</p188:reply></p188:replyLst>`+body("Please recheck")+`<p188:extLst><p188:ext uri="{AB-CD}"/></p188:extLst></p188:cm>`+
		`<p188:cm id="`+cmA2+`" authorId="`+auDi+`" created="2024-05-02T08:00:00.000" status="resolved"><ac:deMkLst xmlns:ac="http://schemas.microsoft.com/office/drawing/2013/main/command" xmlns:pc="http://schemas.microsoft.com/office/powerpoint/2013/main/command"><pc:docMk/><pc:sldMk cId="1234" sldId="257"/><ac:spMk id="4" creationId="{44444444-4444-4444-8444-444444444444}"/></ac:deMkLst>`+body("Typo")+`</p188:cm></p188:cmLst>`)
	addOverride(t, p, "ppt/authors.xml", "application/vnd.ms-powerpoint.authors+xml")
	addOverride(t, p, "ppt/comments/modernComment_101_4D2.xml", "application/vnd.ms-powerpoint.comments+xml")
	p.replace(t, "ppt/slides/_rels/slide2.xml.rels", "</Relationships>", `<Relationship Id="rId20" Type="http://schemas.microsoft.com/office/2018/10/relationships/comments" Target="../comments/modernComment_101_4D2.xml"/></Relationships>`)
	p.replace(t, "ppt/_rels/presentation.xml.rels", "</Relationships>", `<Relationship Id="rId21" Type="http://schemas.microsoft.com/office/2018/10/relationships/authors" Target="authors.xml"/></Relationships>`)
	return p
}

func commentByID(cs []Comment, id string) *Comment {
	for i := range cs {
		if cs[i].ID == id {
			return &cs[i]
		}
	}
	return nil
}

func commentParts(p *pkgFiles) []string {
	var out []string
	for _, n := range p.names {
		if strings.HasPrefix(n, "ppt/comments/") {
			out = append(out, n)
		}
	}
	return out
}

// ---- comments

func TestReadLegacyComments(t *testing.T) {
	d := mustOpen(t, legacyCommentFiles(t).zip(t)).Deck()
	cs := d.Slides[1].Comments
	if len(cs) != 2 {
		t.Fatalf("comments: %+v", cs)
	}
	a, b := cs[0], cs[1]
	if a.ID != "legacy-0-1" || a.Author != "Ada Lovelace" || a.Date != "2024-03-01T09:30:00.000Z" || a.Text != "First line" || a.ParentID != "" ||
		a.Anchor == nil || a.Anchor.X != 1587500 || a.Anchor.Y != 3175000 || a.Done {
		t.Errorf("first: %+v %+v", a, a.Anchor)
	}
	if b.ID != "legacy-1-1" || b.Author != "Bob" || b.ParentID != "legacy-0-1" || b.Text != "Reply here" || b.Anchor != nil {
		t.Errorf("reply: %+v", b)
	}
	if d.Slides[0].Comments == nil || len(d.Slides[0].Comments) != 0 {
		t.Errorf("a slide without comments reads an empty list, got %#v", d.Slides[0].Comments)
	}
}

func TestReadModernComments(t *testing.T) {
	d := mustOpen(t, modernCommentFiles(t).zip(t)).Deck()
	cs := d.Slides[1].Comments
	if len(cs) != 3 {
		t.Fatalf("comments: %+v", cs)
	}
	if c := cs[0]; c.ID != cmA1 || c.Author != "Cy Twombly" || c.Text != "Please recheck" || c.Date != "2024-05-01T08:00:00.000Z" || c.Done || c.Anchor == nil || c.Anchor.X != 500000 || c.Anchor.ShapeID != 0 {
		t.Errorf("first: %+v %+v", c, c.Anchor)
	}
	if c := cs[1]; c.ID != cmR1 || c.ParentID != cmA1 || c.Author != "Di" || c.Text != "Looks good" {
		t.Errorf("reply: %+v", c)
	}
	if c := cs[2]; c.ID != cmA2 || !c.Done || c.Anchor == nil || c.Anchor.ShapeID != 4 {
		t.Errorf("resolved: %+v %+v", c, c.Anchor)
	}
}

func TestCommentsUntouchedByOtherEdits(t *testing.T) {
	for name, p := range map[string]*pkgFiles{"legacy": legacyCommentFiles(t), "modern": modernCommentFiles(t)} {
		src := p.zip(t)
		// no edit at all: the file is the same
		doc := mustOpen(t, src)
		out, _, err := doc.Save(cloneDeck(t, doc.Deck()))
		if err != nil {
			t.Fatal(err)
		}
		partsEqual(t, src, out)
		// an edit of a shape: the comments parts and the authors stay byte for byte
		out2, _, _ := saveEdit(t, src, func(d *Deck) { findShape(t, d.Slides[1], 4).Xfrm.X++ })
		partsEqual(t, src, out2, "ppt/slides/slide2.xml")
		// a model that does not carry the field keeps the comments, even when the slide changes
		out3, _, _ := saveEdit(t, src, func(d *Deck) {
			findShape(t, d.Slides[1], 4).Xfrm.X++
			d.Slides[1].Comments = nil
		})
		partsEqual(t, src, out3, "ppt/slides/slide2.xml")
		if n := len(mustOpen(t, out3).Deck().Slides[1].Comments); n == 0 {
			t.Errorf("%s: the comments were dropped by a model without the field", name)
		}
	}
}

func TestLegacyCommentsAreConvertedWhenEdited(t *testing.T) {
	src := legacyCommentFiles(t).zip(t)
	out, doc, _ := saveEdit(t, src, func(d *Deck) {
		s := &d.Slides[1]
		s.Comments[0].Done = true
		s.Comments = append(s.Comments,
			Comment{ID: "tmp-reply", ParentID: "legacy-0-1", Author: "Cleo Patra", Text: "Agreed\nsecond line", Date: "2026-12-01T10:00:00Z"},
			Comment{ID: "tmp-shape", Author: "Cleo Patra", Text: "On the box", Anchor: &CommentAnchor{ShapeID: 4}},
			Comment{ID: "", Author: "Bob", Text: "At a point", Anchor: &CommentAnchor{X: 100, Y: 200}},
		)
	})
	f := unzip(t, out)
	parts := commentParts(f)
	if len(parts) != 1 || !strings.Contains(parts[0], "modernComment_101_") {
		t.Fatalf("comment parts: %v", parts)
	}
	if strings.Contains(f.str("ppt/slides/_rels/slide2.xml.rels"), "comment1.xml") {
		t.Error("the legacy comments part is still related to the slide")
	}
	mustContain(t, f.str("[Content_Types].xml"), "application/vnd.ms-powerpoint.comments+xml", "application/vnd.ms-powerpoint.authors+xml")
	mustContain(t, f.str("ppt/_rels/presentation.xml.rels"), "relationships/authors")
	au := f.str("ppt/authors.xml")
	mustContain(t, au, "Cleo Patra", "initials=\"CP\"")
	if strings.Count(au, "<p188:author ") != 3 { // the legacy authors Ada and Bob are carried over, Cleo is new
		t.Errorf("authors: %s", au)
	}
	sl := slideXML(t, out, 2)
	mustContain(t, sl, "p14:creationId", "a16:creationId")

	re := mustOpen(t, out).Deck().Slides[1].Comments
	if len(re) != 5 {
		t.Fatalf("comments after: %+v", re)
	}
	first := re[0]
	if _, ok := normGUID(first.ID); !ok || !first.Done || first.Author != "Ada Lovelace" || first.Text != "First line" || first.Anchor == nil || first.Anchor.X != 1587500 {
		t.Errorf("converted first: %+v %+v", first, first.Anchor)
	}
	var reply, onBox, atPoint *Comment
	for i := range re {
		switch re[i].Text {
		case "Agreed\nsecond line":
			reply = &re[i]
		case "On the box":
			onBox = &re[i]
		case "At a point":
			atPoint = &re[i]
		}
	}
	if reply == nil || reply.ParentID != first.ID || reply.Author != "Cleo Patra" || reply.Date != "2026-12-01T10:00:00.000Z" {
		t.Errorf("new reply: %+v (first %s)", reply, first.ID)
	}
	if onBox == nil || onBox.Anchor == nil || onBox.Anchor.ShapeID != 4 {
		t.Errorf("shape anchor: %+v", onBox)
	}
	if atPoint == nil || atPoint.Anchor == nil || atPoint.Anchor.X != 100 || atPoint.Anchor.Y != 200 || atPoint.Date == "" {
		t.Errorf("position anchor: %+v", atPoint)
	}
	ids := map[string]bool{}
	for _, c := range re {
		if _, ok := normGUID(c.ID); !ok || ids[c.ID] {
			t.Errorf("id %q", c.ID)
		}
		ids[c.ID] = true
	}
	// the session continues from the file written: saving the deck read back changes nothing
	out2, _, err := doc.Save(cloneDeck(t, doc.Deck()))
	if err != nil {
		t.Fatal(err)
	}
	partsEqual(t, out, out2)
	if !same(mustOpen(t, out2).Deck(), doc.Deck()) {
		t.Error("the model changed in a second save")
	}
}

func TestModernCommentsEditInPlace(t *testing.T) {
	src := modernCommentFiles(t).zip(t)
	out, _, _ := saveEdit(t, src, func(d *Deck) {
		s := &d.Slides[1]
		commentByID(s.Comments, cmA2).Text = "Typo fixed"
		commentByID(s.Comments, cmA2).Done = false
		commentByID(s.Comments, cmA1).Done = true
		commentByID(s.Comments, cmR1).Text = "Looks fine"
		commentByID(s.Comments, cmR1).Author = "New Author"
		commentByID(s.Comments, cmA1).Anchor = &CommentAnchor{ShapeID: 5}
	})
	f := unzip(t, out)
	cm := f.str("ppt/comments/modernComment_101_4D2.xml")
	mustContain(t, cm, `<p188:ext uri="{AB-CD}"/>`, "Typo fixed", "Looks fine", `status="resolved"`, `status="active"`, `authorId="`+auCy+`"`)
	if strings.Contains(cm, "Please recheck") == false {
		t.Error("the text of an unchanged comment changed")
	}
	mustContain(t, f.str("ppt/authors.xml"), "New Author")
	re := mustOpen(t, out).Deck().Slides[1].Comments
	if len(re) != 3 || commentByID(re, cmA1).Anchor.ShapeID != 5 || !commentByID(re, cmA1).Done || commentByID(re, cmA2).Done || commentByID(re, cmR1).Author != "New Author" {
		t.Errorf("after: %+v", re)
	}
	// delete the first thread (its reply goes with it): the other comment stays untouched
	out2, _, _ := saveEdit(t, out, func(d *Deck) {
		s := &d.Slides[1]
		var keep []Comment
		for _, c := range s.Comments {
			if c.ID != cmA1 && c.ID != cmR1 {
				keep = append(keep, c)
			}
		}
		s.Comments = keep
	})
	re2 := mustOpen(t, out2).Deck().Slides[1].Comments
	if len(re2) != 1 || re2[0].ID != cmA2 {
		t.Errorf("after delete: %+v", re2)
	}
	// an empty list removes the comments and their part
	out3, _, _ := saveEdit(t, out2, func(d *Deck) { d.Slides[1].Comments = []Comment{} })
	f3 := unzip(t, out3)
	if len(commentParts(f3)) != 0 || strings.Contains(f3.str("ppt/slides/_rels/slide2.xml.rels"), "omments") {
		t.Errorf("comments left: %v", commentParts(f3))
	}
	if len(mustOpen(t, out3).Deck().Slides[1].Comments) != 0 {
		t.Error("comments left in the model")
	}
}

func TestCommentsRefused(t *testing.T) {
	src := modernCommentFiles(t).zip(t)
	long := strings.Repeat("x", maxCommentBytes+1)
	cases := map[string]func(s *Slide){
		"empty text": func(s *Slide) { s.Comments = append(s.Comments, Comment{ID: "n", Author: "A", Text: "  "}) },
		"long text":  func(s *Slide) { s.Comments = append(s.Comments, Comment{ID: "n", Author: "A", Text: long}) },
		"unknown reply": func(s *Slide) {
			s.Comments = append(s.Comments, Comment{ID: "n", Author: "A", Text: "t", ParentID: "nope"})
		},
		"cycle": func(s *Slide) {
			s.Comments = append(s.Comments, Comment{ID: "x", Author: "A", Text: "t", ParentID: "y"}, Comment{ID: "y", Author: "A", Text: "t", ParentID: "x"})
		},
		"duplicate id": func(s *Slide) { s.Comments = append(s.Comments, Comment{ID: cmA1, Author: "A", Text: "t"}) },
		"bad date": func(s *Slide) {
			s.Comments = append(s.Comments, Comment{ID: "n", Author: "A", Text: "t", Date: "yesterday"})
		},
		"no shape": func(s *Slide) {
			s.Comments = append(s.Comments, Comment{ID: "n", Author: "A", Text: "t", Anchor: &CommentAnchor{ShapeID: 999}})
		},
		"long author": func(s *Slide) { s.Comments = append(s.Comments, Comment{ID: "n", Author: long, Text: "t"}) },
	}
	for name, edit := range cases {
		doc := mustOpen(t, src)
		dk := cloneDeck(t, doc.Deck())
		edit(&dk.Slides[1])
		if _, _, err := doc.Save(dk); err == nil {
			t.Errorf("%s accepted", name)
		}
		// a refused save leaves the session as it was
		if n := len(doc.Deck().Slides[1].Comments); n != 3 {
			t.Errorf("%s: session has %d comments", name, n)
		}
	}
}

func TestDuplicatedSlideGetsItsOwnComments(t *testing.T) {
	src := modernCommentFiles(t).zip(t)
	out, _, _ := saveEdit(t, src, func(d *Deck) {
		cp := cloneDeck(t, *d).Slides[1]
		cp.ID, cp.DuplicateOf = "dup", d.Slides[1].ID
		d.Slides = append(d.Slides, cp)
	})
	f := unzip(t, out)
	parts := commentParts(f)
	if len(parts) != 2 {
		t.Fatalf("comment parts: %v", parts)
	}
	re := mustOpen(t, out).Deck()
	last := re.Slides[len(re.Slides)-1]
	if len(last.Comments) != 3 || len(re.Slides[1].Comments) != 3 {
		t.Fatalf("comments: %d / %d", len(last.Comments), len(re.Slides[1].Comments))
	}
	seen := map[string]bool{}
	for _, c := range re.Slides[1].Comments {
		seen[c.ID] = true
	}
	for _, c := range last.Comments {
		if seen[c.ID] {
			t.Errorf("comment id %s is on both slides", c.ID)
		}
	}
	// the markers of the copy name the copy
	newPart := parts[0]
	if strings.Contains(newPart, "101_4D2") {
		newPart = parts[1]
	}
	if strings.Contains(f.str(newPart), `sldId="257"`) {
		t.Error("the copy's comments name the original slide")
	}
	// a copy that does not carry comments starts without
	out2, _, _ := saveEdit(t, src, func(d *Deck) {
		cp := cloneDeck(t, *d).Slides[1]
		cp.ID, cp.DuplicateOf, cp.Comments = "dup", d.Slides[1].ID, nil
		d.Slides = append(d.Slides, cp)
	})
	re2 := mustOpen(t, out2).Deck()
	if n := len(re2.Slides[len(re2.Slides)-1].Comments); n != 0 {
		t.Errorf("copy has %d comments", n)
	}
	if len(commentParts(unzip(t, out2))) != 1 {
		t.Errorf("parts: %v", commentParts(unzip(t, out2)))
	}
}

func TestDeleteSlideKeepsCommentsUndoable(t *testing.T) {
	src := modernCommentFiles(t).zip(t)
	doc := mustOpen(t, src)
	before := doc.Deck()
	dk := cloneDeck(t, before)
	gone := dk.Slides[1]
	dk.Slides = append(dk.Slides[:1:1], dk.Slides[2:]...)
	out, _, err := doc.Save(dk)
	if err != nil {
		t.Fatal(err)
	}
	if len(commentParts(unzip(t, out))) != 0 {
		t.Error("the comments of a deleted slide stay in the file")
	}
	// undo: the slide comes back with its comments
	dk = cloneDeck(t, doc.Deck())
	dk.Slides = append(dk.Slides[:1:1], append([]Slide{gone}, dk.Slides[1:]...)...)
	out2, _, err := doc.Save(dk)
	if err != nil {
		t.Fatal(err)
	}
	re := mustOpen(t, out2).Deck()
	if len(re.Slides) != 3 || len(re.Slides[1].Comments) != 3 {
		t.Errorf("restored: %d slides, %d comments", len(re.Slides), len(re.Slides[1].Comments))
	}
}

func TestNewSlideWithComments(t *testing.T) {
	src := richFiles(t).zip(t)
	out, _, _ := saveEdit(t, src, func(d *Deck) {
		d.Slides = append(d.Slides, Slide{ID: "new", LayoutID: d.Slides[1].LayoutID, Notes: []string{},
			Shapes:   []Shape{{ID: 10, Kind: KindTextbox, Xfrm: &Transform{Cx: 100, Cy: 100}, Text: &TextBody{Paragraphs: []Paragraph{{Runs: []Run{{Text: "hi"}}}}}}},
			Comments: []Comment{{ID: "c1", Author: "Eve", Text: "note on the box", Anchor: &CommentAnchor{ShapeID: 10}}, {ID: "c2", ParentID: "c1", Author: "Eve", Text: "and a reply"}}})
	})
	re := mustOpen(t, out).Deck()
	cs := re.Slides[len(re.Slides)-1].Comments
	if len(cs) != 2 || cs[0].Anchor == nil || cs[0].Anchor.ShapeID != 10 || cs[1].ParentID != cs[0].ID || cs[0].Date == "" {
		t.Fatalf("comments: %+v", cs)
	}
	f := unzip(t, out)
	parts := commentParts(f)
	if len(parts) != 1 {
		t.Fatalf("parts: %v", parts)
	}
	// the marker names the new slide by its sldId (259 here) and its creationId
	mustContain(t, f.str(parts[0]), `sldId="259"`, "p188:replyLst")
}

func TestHugeCommentListIsReadBoundedAndNotRewritten(t *testing.T) {
	p := legacyCommentFiles(t)
	var sb strings.Builder
	sb.WriteString(xmlDecl + "<p:cmLst " + hdrNS + ">")
	for i := 0; i < maxComments+10; i++ {
		sb.WriteString(`<p:cm authorId="0" dt="2024-03-01T09:30:00.000" idx="` + strconv.Itoa(i) + `"><p:text>c</p:text></p:cm>`)
	}
	sb.WriteString("</p:cmLst>")
	p.set("ppt/comments/comment1.xml", sb.String())
	src := p.zip(t)
	doc := mustOpen(t, src)
	if n := len(doc.Deck().Slides[1].Comments); n != maxComments {
		t.Fatalf("read %d comments", n)
	}
	// the shapes can be edited: the comments the model carries are those it read, nothing is written for them
	out, _, _ := saveEdit(t, src, func(d *Deck) { findShape(t, d.Slides[1], 4).Xfrm.X++ })
	partsEqual(t, src, out, "ppt/slides/slide2.xml")
	// a change of the comments would drop the ones it did not read: refused
	doc2 := mustOpen(t, src)
	dk := cloneDeck(t, doc2.Deck())
	dk.Slides[1].Comments = dk.Slides[1].Comments[:10]
	if _, _, err := doc2.Save(dk); err == nil || !strings.HasPrefix(err.Error(), "unsupported:") {
		t.Errorf("err: %v", err)
	}
}

// ---- themes

func TestApplyTheme(t *testing.T) {
	src := richFiles(t).zip(t)
	doc := mustOpen(t, src)
	before := doc.Deck()
	if before.Theme.Name != "Clarae" || before.Theme.Preset != "" {
		t.Errorf("theme before: %+v", before.Theme)
	}
	if got := findShape(t, before.Slides[1], 5).Fill.Color; got.Scheme != "accent1" || got.Hex != "#0F766E" {
		t.Fatalf("setup: %+v", got)
	}
	out, dk, err := doc.ApplyTheme("terra")
	if err != nil {
		t.Fatal(err)
	}
	th := dk.Theme
	if th.Preset != "terra" || th.Name != "Terra" || th.MajorFont != "Palatino Linotype" || th.MinorFont != "Trebuchet MS" || th.Colors["accent1"] != "#B5532A" || th.Colors["dk1"] != "#2B2118" {
		t.Errorf("theme: %+v", th)
	}
	// the slides follow: a scheme color resolves through the new scheme, a placeholder takes the new fonts
	if got := findShape(t, dk.Slides[1], 5).Fill.Color; got.Scheme != "accent1" || got.Hex != "#B5532A" {
		t.Errorf("scheme color after: %+v", got)
	}
	if lv := findShape(t, dk.Slides[1], 2).Derived.Levels[0]; lv.Font != "Palatino Linotype" {
		t.Errorf("title font: %q", lv.Font)
	}
	f := unzip(t, out)
	mustContain(t, f.str("ppt/theme/theme1.xml"), `<a:clrScheme name="Terra">`, `<a:dk1><a:srgbClr val="2B2118"/></a:dk1>`, `<a:latin typeface="Trebuchet MS"/>`, `<a:fmtScheme name="Clarae">`)
	// the notes master keeps its own theme
	if f.str("ppt/theme/theme2.xml") != richFiles(t).str("ppt/theme/theme2.xml") {
		t.Error("the theme of the notes master changed")
	}
	// slide parts are not rewritten; the session goes on from the themed file
	partsEqual(t, src, out, "ppt/theme/theme1.xml")
	out2, _, err := doc.Save(cloneDeck(t, doc.Deck()))
	if err != nil {
		t.Fatal(err)
	}
	partsEqual(t, out, out2)
	// the other presets and the refusals
	for _, p := range ThemePresets() {
		if _, d2, err := doc.ApplyTheme(p.ID); err != nil || d2.Theme.Preset != p.ID {
			t.Errorf("%s: %v %+v", p.ID, err, d2.Theme)
		}
	}
	if _, _, err := doc.ApplyTheme("nope"); err == nil {
		t.Error("unknown theme accepted")
	}
	_ = doc.Close()
	if _, _, err := doc.ApplyTheme("terra"); err == nil {
		t.Error("a closed session accepted a theme")
	}
}

func TestThemePresetsAreSound(t *testing.T) {
	ids := map[string]bool{}
	for _, p := range ThemePresets() {
		if ids[p.ID] || ids[strings.ToLower(p.Name)] && p.ID != strings.ToLower(p.Name) {
			t.Errorf("duplicate %s", p.ID)
		}
		ids[p.ID] = true
		if len(p.Colors) != 12 || p.MajorFont == "" || p.MinorFont == "" {
			t.Errorf("%s incomplete: %+v", p.ID, p)
		}
		for _, n := range themeColorNames {
			if _, ok := hexColor(strings.TrimPrefix(p.Colors[n], "#")); !ok {
				t.Errorf("%s %s: %q", p.ID, n, p.Colors[n])
			}
		}
		// text must stay readable on the background: dark text, light background
		if lum(p.Colors["dk1"]) > 0.2 || lum(p.Colors["lt1"]) < 0.8 {
			t.Errorf("%s: dk1/lt1 do not contrast", p.ID)
		}
	}
	if len(ids) < 3 {
		t.Error("fewer than three themes")
	}
	// the catalog is a copy
	c := ThemePresets()
	c[0].Colors["dk1"] = "#FFFFFF"
	if ThemePresets()[0].Colors["dk1"] == "#FFFFFF" {
		t.Error("ThemePresets shares its colors")
	}
}

func lum(h string) float64 {
	r, g, b := rgbOf(h)
	return 0.2126*r + 0.7152*g + 0.0722*b
}

func TestSetThemeColorsAndFonts(t *testing.T) {
	src := richFiles(t).zip(t)
	doc := mustOpen(t, src)
	out, dk, err := doc.SetThemeColors(map[string]string{"accent1": "#112233", "hlink": "aabbcc"})
	if err != nil {
		t.Fatal(err)
	}
	if dk.Theme.Colors["accent1"] != "#112233" || dk.Theme.Colors["hlink"] != "#AABBCC" || dk.Theme.Colors["accent2"] != "#2563EB" || dk.Theme.Preset != "" {
		t.Errorf("colors: %+v", dk.Theme)
	}
	th := unzip(t, out).str("ppt/theme/theme1.xml")
	// a color that is not changed keeps its element (a system color stays one)
	mustContain(t, th, `<a:dk1><a:sysClr val="windowText" lastClr="000000"/></a:dk1>`, `<a:clrScheme name="Custom">`, `<a:accent1><a:srgbClr val="112233"/></a:accent1>`)
	if got := findShape(t, dk.Slides[1], 5).Fill.Color.Hex; got != "#112233" {
		t.Errorf("slide color: %s", got)
	}
	// a color changed to the value it has keeps its element and is not a change
	if _, _, err := doc.SetThemeColors(map[string]string{"dk1": "#000000"}); err != nil {
		t.Fatal(err)
	}
	// a system color given a new value becomes sRGB
	out2, dk2, err := doc.SetThemeColors(map[string]string{"dk1": "#101010"})
	if err != nil || dk2.Theme.Colors["dk1"] != "#101010" {
		t.Fatalf("%v %+v", err, dk2.Theme)
	}
	mustContain(t, unzip(t, out2).str("ppt/theme/theme1.xml"), `<a:dk1><a:srgbClr val="101010"/></a:dk1>`)

	out3, dk3, err := doc.SetThemeFonts("Garamond", "")
	if err != nil || dk3.Theme.MajorFont != "Garamond" || dk3.Theme.MinorFont != "Calibri" {
		t.Fatalf("%v %+v", err, dk3.Theme)
	}
	mustContain(t, unzip(t, out3).str("ppt/theme/theme1.xml"), `<a:fontScheme name="Custom">`, `<a:latin typeface="Garamond"/>`)
	if lv := findShape(t, dk3.Slides[1], 2).Derived.Levels[0]; lv.Font != "Garamond" {
		t.Errorf("title font: %q", lv.Font)
	}
	for name, c := range map[string]map[string]string{"name": {"accent9": "#000000"}, "value": {"accent1": "red"}, "empty": {}, "short": {"accent1": "#12345"}} {
		if _, _, err := doc.SetThemeColors(c); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	for _, f := range [][2]string{{"", ""}, {"a\x01b", ""}, {strings.Repeat("x", 65), ""}} {
		if _, _, err := doc.SetThemeFonts(f[0], f[1]); err == nil {
			t.Errorf("font %q accepted", f[0])
		}
	}
	// a read-only presentation refuses
	p := richFiles(t)
	p.replace(t, "ppt/presentation.xml", "<p:defaultTextStyle>", "<p:modifyVerifier cryptProviderType=\"rsaAES\"/><p:defaultTextStyle>")
	if ro := mustOpen(t, p.zip(t)); func() bool { _, _, err := ro.ApplyTheme("terra"); return err == nil }() {
		t.Error("read-only presentation accepted a theme")
	}
}

// ---- inherited spacing

func TestDerivedLevelsCarrySpacing(t *testing.T) {
	d := mustOpen(t, richFiles(t).zip(t)).Deck()
	s := d.Slides[1]
	title := findShape(t, s, 2).Derived.Levels[0]
	if title.LineSpacing == nil || *title.LineSpacing.Pct != 90000 || title.SpaceBefore == nil || *title.SpaceBefore.Pct != 0 || title.SpaceAfter != nil {
		t.Errorf("title level: %+v", title)
	}
	body := findShape(t, s, 3).Derived.Levels[0]
	if body.SpaceBefore == nil || *body.SpaceBefore.Pct != 20000 || body.LineSpacing != nil {
		t.Errorf("body level: %+v", body)
	}
	// the list style of the shape is the last layer
	p := richFiles(t)
	p.replace(t, "ppt/slides/slide2.xml", "<a:lstStyle/><a:p>", `<a:lstStyle><a:lvl1pPr><a:lnSpc><a:spcPts val="2400"/></a:lnSpc><a:spcAft><a:spcPct val="50000"/></a:spcAft></a:lvl1pPr></a:lstStyle><a:p>`)
	lv := findShape(t, mustOpen(t, p.zip(t)).Deck().Slides[1], 2).Derived.Levels[0]
	if lv.LineSpacing == nil || *lv.LineSpacing.Pts != 2400 || lv.LineSpacing.Pct != nil || lv.SpaceAfter == nil || *lv.SpaceAfter.Pct != 50000 || *lv.SpaceBefore.Pct != 0 {
		t.Errorf("shape list style: %+v", lv)
	}
	// and the layout placeholders have it too
	for _, l := range d.Masters[0].Layouts {
		for _, ph := range l.Placeholders {
			if ph.Type == "title" && len(ph.Levels) > 0 && (ph.Levels[0].LineSpacing == nil || *ph.Levels[0].LineSpacing.Pct != 90000) {
				t.Errorf("layout %s title: %+v", l.Name, ph.Levels[0])
			}
		}
	}
}

// ---- animations of deleted shapes

var spidRE = regexp.MustCompile(`spid="(\d+)"`)

func timingFiles(t testing.TB, bld string) *pkgFiles {
	p := richFiles(t)
	s := p.str("ppt/slides/slide2.xml")
	i, j := strings.Index(s, "<p:timing>"), strings.Index(s, "</p:timing>")+len("</p:timing>")
	tm := timingXML
	if bld != "" {
		tm = strings.Replace(tm, "</p:tnLst></p:timing>", "</p:tnLst>"+bld+"</p:timing>", 1)
	}
	p.parts["ppt/slides/slide2.xml"] = []byte(s[:i] + tm + s[j:])
	return p
}

const bldXML = `<p:bldLst><p:bldP spid="4" grpId="0"/><p:bldP spid="3" grpId="0" build="p"/><p:bldP spid="5" grpId="0" animBg="1"/></p:bldLst>`

func ids(sh []Shape, out map[int]bool) map[int]bool {
	for _, s := range sh {
		out[s.ID] = true
		ids(s.Children, out)
	}
	return out
}

// deleteShapes saves the deck without the shapes and checks what the timing is left with.
func deleteShapes(t *testing.T, del ...int) (string, []Build) {
	t.Helper()
	src := timingFiles(t, bldXML).zip(t)
	out, doc, _ := saveEdit(t, src, func(d *Deck) {
		var keep []Shape
		for _, sh := range d.Slides[1].Shapes {
			drop := false
			for _, id := range del {
				drop = drop || sh.ID == id
			}
			if !drop {
				keep = append(keep, sh)
			}
		}
		d.Slides[1].Shapes = keep
	})
	re := doc.Deck().Slides[1]
	exist := ids(re.Shapes, map[int]bool{})
	xml := slideXML(t, out, 2)
	for _, m := range spidRE.FindAllStringSubmatch(xml, -1) {
		id, _ := strconv.Atoi(m[1])
		if !exist[id] {
			t.Errorf("deleting %v: spid %d is still in the slide but the shape is gone", del, id)
		}
	}
	if _, err := Open(out); err != nil {
		t.Fatalf("reopen: %v", err)
	}
	var builds []Build
	if re.Info != nil {
		builds = re.Info.Builds
	}
	return xml, builds
}

func buildIDs(b []Build) string {
	var sb strings.Builder
	for _, x := range b {
		sb.WriteString(strconv.Itoa(x.ShapeID) + ":" + x.Trigger + ":" + x.Kind + " ")
	}
	return strings.TrimSpace(sb.String())
}

func TestDeleteShapeDropsItsAnimations(t *testing.T) {
	// the click effect of shape 4 goes: the fade of shape 5 that started with it starts the step
	xml, b := deleteShapes(t, 4)
	if got := buildIDs(b); got != "5:click:entr 3:click:entr 6:after:exit 5:with:emph 7:after:entr" {
		t.Errorf("delete 4: %s", got)
	}
	if strings.Contains(xml, `<p:bldP spid="4"`) || !strings.Contains(xml, `<p:bldP spid="3"`) {
		t.Errorf("bldLst: %s", xml[max(strings.Index(xml, "<p:bldLst>"), 0):])
	}
	if b[0].DelayMs != 250 {
		t.Errorf("the effect keeps its own delay: %+v", b[0])
	}

	// the click effect of the second step (the paragraph of shape 3) goes: the step that waited 500 ms
	// for it starts at once, and its first effect is the click
	xml, b = deleteShapes(t, 3)
	if got := buildIDs(b); got != "4:click:entr 5:with:entr 6:click:exit 5:with:emph 7:after:entr" {
		t.Errorf("delete 3: %s", got)
	}
	mustContain(t, xml, `<p:cTn id="15" fill="hold"><p:stCondLst><p:cond delay="0"/>`)
	if strings.Contains(xml, `<p:bldP spid="3"`) {
		t.Error("the build of the deleted shape stays")
	}

	// an effect in the middle of a step: the others stay and keep their times
	xml, b = deleteShapes(t, 6)
	if got := buildIDs(b); got != "4:click:entr 5:with:entr 3:click:entr 5:with:emph 7:after:entr" {
		t.Errorf("delete 6: %s", got)
	}
	mustContain(t, xml, `<p:cTn id="15" fill="hold"><p:stCondLst><p:cond delay="500"/>`)

	// a shape with two effects loses both
	_, b = deleteShapes(t, 5)
	if got := buildIDs(b); got != "4:click:entr 3:click:entr 6:after:exit 7:after:entr" {
		t.Errorf("delete 5: %s", got)
	}

	// every animated shape goes: no timing is left, not even an empty one
	xml, b = deleteShapes(t, 3, 4, 5, 6, 7)
	if strings.Contains(xml, "<p:timing") || strings.Contains(xml, "bldLst") || len(b) != 0 {
		t.Errorf("timing left: %v", b)
	}
	// ... and the vortex transition next to it stays
	mustContain(t, xml, "p14:vortex")

	// a shape nothing animates: the timing is not touched
	xml, _ = deleteShapes(t, 13)
	mustContain(t, xml, timingXML[:len(timingXML)-len("</p:timing>")])
}

func TestDeleteGroupDropsTheAnimationsOfItsChildren(t *testing.T) {
	// shape 8 is a group; animate its child (id 9? use the first child of the group) and delete the group
	src := timingFiles(t, "").zip(t)
	doc := mustOpen(t, src)
	var child int
	for _, sh := range doc.Deck().Slides[1].Shapes {
		if sh.Kind == KindGroup && len(sh.Children) > 0 {
			child = sh.Children[0].ID
		}
	}
	if child == 0 {
		t.Skip("no group in the fixture")
	}
	p := timingFiles(t, "")
	p.replace(t, "ppt/slides/slide2.xml", `<p:spTgt spid="7"/>`, `<p:spTgt spid="`+strconv.Itoa(child)+`"/>`)
	p.replace(t, "ppt/slides/slide2.xml", `<p:spTgt spid="7"/>`, `<p:spTgt spid="`+strconv.Itoa(child)+`"/>`)
	out, doc2, _ := saveEdit(t, p.zip(t), func(d *Deck) {
		var keep []Shape
		for _, sh := range d.Slides[1].Shapes {
			if sh.Kind != KindGroup {
				keep = append(keep, sh)
			}
		}
		d.Slides[1].Shapes = keep
	})
	if strings.Contains(slideXML(t, out, 2), `spid="`+strconv.Itoa(child)+`"`) {
		t.Error("the animation of a child of a deleted group stays")
	}
	_ = doc2
}

func TestDropTimingInteractiveSequence(t *testing.T) {
	const x = `<p:sld ` + hdrNS + `><p:timing><p:tnLst><p:par><p:cTn id="1" nodeType="tmRoot"><p:childTnLst>` +
		`<p:seq concurrent="1" nextAc="seek"><p:cTn id="2" nodeType="mainSeq"><p:childTnLst/></p:cTn></p:seq>` +
		`<p:seq concurrent="1" nextAc="seek"><p:cTn id="3" nodeType="interactiveSeq"><p:stCondLst><p:cond evt="onClick" delay="0"><p:tgtEl><p:spTgt spid="9"/></p:tgtEl></p:cond></p:stCondLst><p:childTnLst><p:par><p:cTn id="4" fill="hold"><p:stCondLst><p:cond delay="0"/></p:stCondLst><p:childTnLst><p:par><p:cTn id="5" presetID="1" presetClass="entr" nodeType="clickEffect"><p:childTnLst><p:set><p:cBhvr><p:tgtEl><p:spTgt spid="8"/></p:tgtEl></p:cBhvr></p:set></p:childTnLst></p:cTn></p:par></p:childTnLst></p:cTn></p:par></p:childTnLst></p:cTn></p:seq>` +
		`</p:childTnLst></p:cTn></p:par></p:tnLst></p:timing></p:sld>`
	// the trigger goes
	root, _ := parseXML([]byte(x))
	if !dropTimingFor(root, map[int]bool{9: true}) || strings.Contains(string(root.bytes()), "interactiveSeq") || strings.Contains(string(root.bytes()), "<p:timing") {
		t.Errorf("trigger gone: %s", root.bytes())
	}
	// the target goes: the sequence has nothing to run
	root, _ = parseXML([]byte(x))
	if !dropTimingFor(root, map[int]bool{8: true}) || strings.Contains(string(root.bytes()), "interactiveSeq") {
		t.Errorf("target gone: %s", root.bytes())
	}
	// an unrelated id changes nothing
	root, _ = parseXML([]byte(x))
	if dropTimingFor(root, map[int]bool{1: true}) {
		t.Error("changed for an unrelated shape")
	}
}

func TestEmptiedMainSequenceNextToInteractiveIsDropped(t *testing.T) {
	const x = `<p:sld ` + hdrNS + `><p:timing><p:tnLst><p:par><p:cTn id="1" nodeType="tmRoot"><p:childTnLst>` +
		`<p:seq concurrent="1" nextAc="seek"><p:cTn id="2" nodeType="mainSeq"><p:childTnLst><p:par><p:cTn id="10" fill="hold"><p:stCondLst><p:cond delay="indefinite"/></p:stCondLst><p:childTnLst><p:par><p:cTn id="11" presetID="1" presetClass="entr" nodeType="clickEffect"><p:childTnLst><p:set><p:cBhvr><p:tgtEl><p:spTgt spid="8"/></p:tgtEl></p:cBhvr></p:set></p:childTnLst></p:cTn></p:par></p:childTnLst></p:cTn></p:par></p:childTnLst></p:cTn></p:seq>` +
		`<p:seq concurrent="1" nextAc="seek"><p:cTn id="3" nodeType="interactiveSeq"><p:stCondLst><p:cond evt="onClick" delay="0"><p:tgtEl><p:spTgt spid="9"/></p:tgtEl></p:cond></p:stCondLst><p:childTnLst><p:par><p:cTn id="4" fill="hold"><p:childTnLst><p:par><p:cTn id="5" presetID="1" presetClass="entr" nodeType="clickEffect"><p:childTnLst><p:set><p:cBhvr><p:tgtEl><p:spTgt spid="7"/></p:tgtEl></p:cBhvr></p:set></p:childTnLst></p:cTn></p:par></p:childTnLst></p:cTn></p:par></p:childTnLst></p:cTn></p:seq>` +
		`</p:childTnLst></p:cTn></p:par></p:tnLst></p:timing></p:sld>`
	root, _ := parseXML([]byte(x))
	if !dropTimingFor(root, map[int]bool{8: true}) {
		t.Fatal("not changed")
	}
	got := string(root.bytes())
	if strings.Contains(got, "mainSeq") || strings.Contains(got, "<p:childTnLst/>") || strings.Contains(got, `spid="8"`) {
		t.Errorf("main sequence left: %s", got)
	}
	mustContain(t, got, "interactiveSeq", `spid="7"`, `spid="9"`)
}

func TestEditThemeCreatesMissingSchemes(t *testing.T) {
	const bare = `<a:theme xmlns:a="` + nsA + `" name="x"><a:themeElements/></a:theme>`
	out, err := editThemeXML([]byte(bare), themeEdit{colors: map[string]string{"accent1": "#010203"}, major: "Garamond"})
	if err != nil {
		t.Fatal(err)
	}
	th := parseTheme(mustParse(t, out))
	p0 := themePresets[0]
	for _, n := range themeColorNames {
		want := p0.Colors[n]
		if n == "accent1" {
			want = "#010203"
		}
		if th.colors[n] != want {
			t.Errorf("%s = %q, want %q", n, th.colors[n], want)
		}
	}
	if th.major != "Garamond" || th.minor != p0.MinorFont {
		t.Errorf("fonts: %q %q", th.major, th.minor)
	}
	// a scheme that has only some entries is completed, and keeps what it has
	const part = `<a:theme xmlns:a="` + nsA + `"><a:themeElements><a:clrScheme name="p"><a:dk1><a:sysClr val="windowText" lastClr="000000"/></a:dk1></a:clrScheme><a:fontScheme name="p"><a:majorFont><a:latin typeface="Keep"/></a:majorFont></a:fontScheme></a:themeElements></a:theme>`
	out, err = editThemeXML([]byte(part), themeEdit{clrName: "n", fontName: "n"})
	if err != nil {
		t.Fatal(err)
	}
	th = parseTheme(mustParse(t, out))
	if len(th.colors) != 12 || th.colors["dk1"] != "#000000" || th.colors["accent2"] != p0.Colors["accent2"] || th.major != "Keep" || th.minor != p0.MinorFont {
		t.Errorf("completed: %+v %q %q", th.colors, th.major, th.minor)
	}
	mustContain(t, string(out), `<a:sysClr val="windowText" lastClr="000000"/>`)
}

func mustParse(t *testing.T, b []byte) *node {
	t.Helper()
	n, err := parseXML(b)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// ---- text in table cells

func TestTableCellTextWithFormatting(t *testing.T) {
	src := richFiles(t).zip(t)
	one := func(v int) *bool { b := v == 1; return &b }
	out, _, _ := saveEdit(t, src, func(d *Deck) {
		tb := findShape(t, d.Slides[1], 7).Table
		c := &tb.Rows[1].Cells[0]
		c.Text.Paragraphs = []Paragraph{
			{Runs: []Run{{Text: "Hello ", Bold: one(1), Color: &Color{Hex: "#FF0000"}, Size: 1800}, {Text: "world", Italic: one(1), Underline: one(1), Font: "Georgia"}}, Align: "ctr"},
			{Runs: []Run{{Text: "second"}, {Break: true}, {Text: "line"}}, Bullet: &Bullet{Type: "char", Char: "•"}, SpaceBefore: &Spacing{Pts: ip(600)}, Level: 1},
		}
		c.Text.Anchor = "ctr"
	})
	re := findShape(t, mustOpen(t, out).Deck().Slides[1], 7).Table
	cell := re.Rows[1].Cells[0]
	if len(cell.Text.Paragraphs) != 2 {
		t.Fatalf("paragraphs: %+v", cell.Text)
	}
	p0, p1 := cell.Text.Paragraphs[0], cell.Text.Paragraphs[1]
	if p0.Align != "ctr" || len(p0.Runs) != 2 || *p0.Runs[0].Bold != true || p0.Runs[0].Size != 1800 || p0.Runs[0].Color.Hex != "#FF0000" ||
		*p0.Runs[1].Italic != true || *p0.Runs[1].Underline != true || p0.Runs[1].Font != "Georgia" {
		t.Errorf("first paragraph: %+v", p0)
	}
	if p1.Bullet == nil || p1.Bullet.Char != "•" || p1.Level != 1 || p1.SpaceBefore == nil || *p1.SpaceBefore.Pts != 600 || len(p1.Runs) != 3 || !p1.Runs[1].Break {
		t.Errorf("second paragraph: %+v", p1)
	}
	if cell.Text.Anchor != "ctr" {
		t.Errorf("anchor: %q", cell.Text.Anchor)
	}
	// the other cells and the row and column ids of the file stay as they were
	xml := slideXML(t, out, 2)
	mustContain(t, xml, "<a:t>Name</a:t>", "<a:t>Value</a:t>", "<a:t>42</a:t>", `<a16:rowId val="10"/>`, `<a16:rowId val="11"/>`, `<a16:colId val="2"/>`)
	if strings.Contains(xml, "<a:t>Alpha</a:t>") {
		t.Error("the old text stays")
	}
	// editing the text of cells in a table that also grows
	out2, _, _ := saveEdit(t, out, func(d *Deck) {
		tb := findShape(t, d.Slides[1], 7).Table
		nr := TableRow{H: tb.Rows[1].H}
		for range tb.Cols {
			nr.Cells = append(nr.Cells, TableCell{Text: TextBody{Paragraphs: []Paragraph{{Runs: []Run{{Text: "new", Bold: one(1)}}}}}})
		}
		tb.Rows = append(tb.Rows, nr)
		tb.Rows[0].Cells[1].Text.Paragraphs[0].Runs[0].Text = "Total"
	})
	re2 := findShape(t, mustOpen(t, out2).Deck().Slides[1], 7).Table
	if len(re2.Rows) != 3 || re2.Rows[2].Cells[1].Text.Paragraphs[0].Runs[0].Text != "new" || *re2.Rows[2].Cells[0].Text.Paragraphs[0].Runs[0].Bold != true ||
		re2.Rows[0].Cells[1].Text.Paragraphs[0].Runs[0].Text != "Total" {
		t.Errorf("grown table: %+v", re2.Rows)
	}
	// the text of a merged cell and an empty cell
	out3, _, _ := saveEdit(t, out2, func(d *Deck) {
		tb := findShape(t, d.Slides[1], 7).Table
		tb.Rows[2].Cells[0].Text = TextBody{Paragraphs: []Paragraph{{Runs: []Run{}}}}
	})
	if got := findShape(t, mustOpen(t, out3).Deck().Slides[1], 7).Table.Rows[2].Cells[0].Text; len(got.Paragraphs) != 1 || len(got.Paragraphs[0].Runs) != 0 {
		t.Errorf("empty cell: %+v", got)
	}
}

// ---- fuzz

func FuzzComments(f *testing.F) {
	for _, p := range []*pkgFiles{legacyCommentFiles(f), modernCommentFiles(f)} {
		name := "ppt/comments/comment1.xml"
		if p.parts[name] == nil {
			name = "ppt/comments/modernComment_101_4D2.xml"
		}
		f.Add(p.parts[name], p.parts["ppt/authors.xml"])
		f.Add(p.parts[name], p.parts["ppt/commentAuthors.xml"])
	}
	f.Fuzz(func(t *testing.T, cm, au []byte) {
		for _, p := range []*pkgFiles{legacyCommentFiles(t), modernCommentFiles(t)} {
			name, aname := "ppt/comments/comment1.xml", "ppt/commentAuthors.xml"
			if p.parts[name] == nil {
				name, aname = "ppt/comments/modernComment_101_4D2.xml", "ppt/authors.xml"
			}
			p.parts[name], p.parts[aname] = cm, au
			doc, err := Open(p.zip(t))
			if err != nil {
				continue
			}
			dk := cloneDeck(t, doc.Deck())
			if len(dk.Slides[1].Comments) > maxComments {
				t.Fatal("more comments than the bound")
			}
			// the model read must be writable, or refused, never a panic
			dk.Slides[1].Comments = append(dk.Slides[1].Comments, Comment{ID: "z", Author: "Z", Text: "z"})
			if out, _, err := doc.Save(dk); err == nil {
				if _, err := Open(out); err != nil {
					t.Fatalf("reopen: %v", err)
				}
			}
		}
	})
}

func FuzzDropTiming(f *testing.F) {
	f.Add([]byte(timingXMLSlide), uint8(4))
	f.Add([]byte(strings.Replace(timingXMLSlide, "</p:tnLst></p:timing>", "</p:tnLst>"+bldXML+"</p:timing>", 1)), uint8(3))
	f.Fuzz(func(t *testing.T, data []byte, id uint8) {
		root, err := parseXML(data)
		if err != nil {
			return
		}
		dropTimingFor(root, map[int]bool{int(id): true, int(id) + 1: true})
		if _, err := parseXML(root.bytes()); err != nil {
			t.Fatalf("reparse: %v", err)
		}
	})
}

func FuzzEditTheme(f *testing.F) {
	f.Add([]byte(richThemeXML(f)), uint8(1))
	f.Fuzz(func(t *testing.T, data []byte, which uint8) {
		e := themeEdit{name: "N", colors: map[string]string{"accent1": "#010203"}, major: "F", minor: "G", clrName: "C", fontName: "D"}
		if which%2 == 0 {
			e = themeEdit{colors: themePresets[0].Colors, major: "X"}
		}
		out, err := editThemeXML(data, e)
		if err != nil {
			return
		}
		if _, err := parseXML(out); err != nil {
			t.Fatalf("reparse: %v", err)
		}
	})
}

func richThemeXML(t testing.TB) string { return richFiles(t).str("ppt/theme/theme1.xml") }
