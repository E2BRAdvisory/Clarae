package pptx

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
)

// The undo of a change of picture: after a save the old image is gone from the file, but a deck that
// points the picture at its old relationship id brings the relationship and the part back.
func TestUndoChangeImageRestoresRelationship(t *testing.T) {
	src := richFiles(t).zip(t)
	doc := mustOpen(t, src)
	before := doc.Deck().Slides[2]
	oldRID := findShape(t, before, 3).Picture.RID
	png := base64.StdEncoding.EncodeToString(append(tinyPNG(), 0))

	dk := cloneDeck(t, doc.Deck())
	findShape(t, dk.Slides[2], 3).Picture.Media = &NewMedia{ContentType: "image/png", Data: png}
	out1, _, err := doc.Save(dk)
	if err != nil {
		t.Fatal(err)
	}
	f1 := unzip(t, out1)
	if strings.Contains(f1.str("ppt/slides/_rels/slide3.xml.rels"), "image1.png") && f1.parts["ppt/media/image1.png"] != nil && !strings.Contains(f1.str("ppt/slides/_rels/slide2.xml.rels"), "image1.png") {
		t.Fatal("setup: the old image should be gone")
	}
	cur := doc.Deck().Slides[2]
	if findShape(t, cur, 3).Picture.RID == oldRID && f1.parts["ppt/media/image2.png"] == nil {
		t.Fatal("setup: not replaced")
	}
	// undo: the old id again
	dk = cloneDeck(t, doc.Deck())
	findShape(t, dk.Slides[2], 3).Picture.RID = oldRID
	out2, _, err := doc.Save(dk)
	if err != nil {
		t.Fatalf("undo: %v", err)
	}
	d2 := mustOpen(t, out2)
	pic := findShape(t, d2.Deck().Slides[2], 3).Picture
	data, ct, err := d2.ReadMedia(d2.Deck().Slides[2].ID, pic.RID)
	if err != nil || ct != "image/png" || !bytes.Equal(data, tinyPNG()) {
		t.Fatalf("restored image: %d bytes %q %v", len(data), ct, err)
	}
	// the change can be redone and undone again
	dk = cloneDeck(t, doc.Deck())
	findShape(t, dk.Slides[2], 3).Picture.Media = &NewMedia{ContentType: "image/png", Data: png}
	if _, _, err := doc.Save(dk); err != nil {
		t.Fatal(err)
	}
	dk = cloneDeck(t, doc.Deck())
	findShape(t, dk.Slides[2], 3).Picture.RID = pic.RID
	if _, _, err := doc.Save(dk); err != nil {
		t.Fatalf("second undo: %v", err)
	}
	// an id that was never there is still refused
	dk = cloneDeck(t, doc.Deck())
	findShape(t, dk.Slides[2], 3).Picture.RID = "rId77"
	if _, _, err := doc.Save(dk); err == nil {
		t.Error("unknown relationship accepted")
	}
}

func TestOneStopGradientIsOther(t *testing.T) {
	p := richFiles(t)
	p.replace(t, "ppt/slides/slide2.xml", `<a:solidFill><a:schemeClr val="accent1"/></a:solidFill><a:ln w="19050">`,
		`<a:gradFill><a:gsLst><a:gs pos="0"><a:srgbClr val="FF0000"/></a:gs></a:gsLst><a:lin ang="0"/></a:gradFill><a:ln w="19050">`)
	src := p.zip(t)
	if f := findShape(t, mustOpen(t, src).Deck().Slides[1], 5).Fill; f.Type != "other" || f.Gradient != nil {
		t.Fatalf("fill %+v", f)
	}
	// untouched by an edit of the shape
	out, _, _ := saveEdit(t, src, func(d *Deck) { findShape(t, d.Slides[1], 5).Xfrm.X++ })
	mustContain(t, slideXML(t, out, 2), `<a:gs pos="0"><a:srgbClr val="FF0000"/></a:gs></a:gsLst>`)
}

func TestParagraphSpacing(t *testing.T) {
	src := richFiles(t).zip(t)
	out, _, _ := saveEdit(t, src, func(d *Deck) {
		s := d.Slides[1]
		p := &findShape(t, s, 3).Text.Paragraphs[1] // has lvl="1"
		p.LineSpacing = &Spacing{Pct: ip(150000)}
		p.SpaceBefore = &Spacing{Pts: ip(600)}
		p.SpaceAfter = &Spacing{Pct: ip(0)}
		q := &findShape(t, s, 4).Text.Paragraphs[0] // has marL, indent, buFont, buChar
		q.LineSpacing = &Spacing{Pts: ip(2400)}
		d.Slides[1] = s
	})
	re := mustOpen(t, out).Deck().Slides[1]
	p := findShape(t, re, 3).Text.Paragraphs[1]
	if p.Level != 1 || p.LineSpacing == nil || *p.LineSpacing.Pct != 150000 || p.LineSpacing.Pts != nil ||
		p.SpaceBefore == nil || *p.SpaceBefore.Pts != 600 || p.SpaceAfter == nil || *p.SpaceAfter.Pct != 0 {
		t.Errorf("paragraph: %+v", p)
	}
	q := findShape(t, re, 4).Text.Paragraphs[0]
	if q.LineSpacing == nil || *q.LineSpacing.Pts != 2400 || q.Bullet == nil || q.Bullet.Char != "•" || q.MarL == nil || *q.MarL != 285750 {
		t.Errorf("textbox paragraph: %+v", q)
	}
	got := slideXML(t, out, 2)
	// the schema order of a:pPr: spacing before the bullets
	mustContain(t, got, `<a:lnSpc><a:spcPts val="2400"/></a:lnSpc><a:buFont typeface="Arial"/><a:buChar`,
		`<a:pPr lvl="1"><a:lnSpc><a:spcPct val="150000"/></a:lnSpc><a:spcBef><a:spcPts val="600"/></a:spcBef><a:spcAft><a:spcPct val="0"/></a:spcAft></a:pPr>`)
	// changing one keeps the others; removing drops the element and creates no empty a:pPr
	out2, _, _ := saveEdit(t, out, func(d *Deck) {
		pp := &findShape(t, d.Slides[1], 3).Text.Paragraphs[1]
		pp.SpaceBefore = &Spacing{Pct: ip(20000)}
		pp.LineSpacing = nil
		findShape(t, d.Slides[1], 3).Text.Paragraphs[0].SpaceAfter = nil // nothing to remove: no pPr appears
	})
	re2 := mustOpen(t, out2).Deck().Slides[1]
	pp := findShape(t, re2, 3).Text.Paragraphs[1]
	if pp.LineSpacing != nil || *pp.SpaceBefore.Pct != 20000 || *pp.SpaceAfter.Pct != 0 {
		t.Errorf("edit: %+v", pp)
	}
	if strings.Contains(slideXML(t, out2, 2), `<a:lnSpc><a:spcPct val="150000"`) {
		t.Error("lnSpc stays")
	}
	// refused
	for name, sp := range map[string]*Spacing{"both": {Pct: ip(1), Pts: ip(1)}, "range": {Pct: ip(-1)}, "pts": {Pts: ip(1 << 30)}} {
		doc := mustOpen(t, src)
		dk := cloneDeck(t, doc.Deck())
		findShape(t, dk.Slides[1], 3).Text.Paragraphs[0].LineSpacing = sp
		if _, _, err := doc.Save(dk); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	// a new paragraph and a new shape carry spacing
	out3, _, _ := saveEdit(t, src, func(d *Deck) {
		d.Slides[2].Shapes = append(d.Slides[2].Shapes, Shape{ID: 70, Kind: KindTextbox, Xfrm: &Transform{Cx: 10, Cy: 10},
			Text: &TextBody{Paragraphs: []Paragraph{{Runs: []Run{{Text: "a"}}, LineSpacing: &Spacing{Pct: ip(90000)}, SpaceAfter: &Spacing{Pts: ip(1200)}}}}})
	})
	np := findShape(t, mustOpen(t, out3).Deck().Slides[2], 70).Text.Paragraphs[0]
	if *np.LineSpacing.Pct != 90000 || *np.SpaceAfter.Pts != 1200 {
		t.Errorf("new: %+v", np)
	}
}
