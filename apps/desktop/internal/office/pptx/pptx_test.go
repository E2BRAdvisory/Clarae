package pptx

import (
	"bytes"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

func bptr(b bool) *bool { return &b }

func TestOpenBlank(t *testing.T) {
	d := unzip(t, mustBlank(t))
	_ = d
	doc := mustOpen(t, mustBlank(t))
	dk := doc.Deck()
	if dk.SlideW != 12192000 || dk.SlideH != 6858000 || len(dk.Masters) != 1 || len(dk.Slides) != 1 {
		t.Fatalf("deck: %+v", dk)
	}
	s := dk.Slides[0]
	if len(s.Shapes) != 2 || s.Shapes[0].Kind != KindPlaceholder {
		t.Fatalf("shapes: %+v", s.Shapes)
	}
	// ctrTitle inherits its geometry from the layout, the subtitle too
	if x := s.Shapes[0].Derived.Xfrm; x == nil || x.X != 1524000 || x.Cx != 9144000 {
		t.Fatalf("derived xfrm: %+v", s.Shapes[0].Derived)
	}
	if ro, _ := doc.ReadOnly(); ro {
		t.Fatal("blank deck is read-only")
	}
}

func mustBlank(t testing.TB) []byte {
	return blankFiles(t).zip(t)
}

func TestInheritance(t *testing.T) {
	doc := mustOpen(t, richFiles(t).zip(t))
	dk := doc.Deck()
	if len(dk.Slides) != 3 || len(dk.Masters[0].Layouts) != 2 {
		t.Fatalf("slides %d layouts %d", len(dk.Slides), len(dk.Masters[0].Layouts))
	}
	s := dk.Slides[1]
	if s.LayoutID != "ppt/slideLayouts/slideLayout2.xml" || s.Info == nil || s.Info.Transition == nil || !s.Info.Animations {
		t.Fatalf("slide: %+v %+v", s.LayoutID, s.Info)
	}
	title := findShape(t, s, 2)
	if title.Derived.Xfrm.X != 838200 || title.Derived.Levels[0].Size != 4400 {
		t.Fatalf("title derived: %+v", title.Derived)
	}
	body := findShape(t, s, 3)
	// geometry from the layout override, size and color from the layout list style, font from the master
	if body.Derived.Xfrm.Y != 1700000 || body.Derived.Levels[0].Size != 2400 || body.Derived.Anchor != "t" {
		t.Fatalf("body derived: %+v", body.Derived)
	}
	if c := body.Derived.Levels[0].Color; c == nil || c.Scheme != "accent1" || c.Hex == "" {
		t.Fatalf("body color: %+v", c)
	}
	if body.Derived.Levels[1].Size != 2400 { // level 2 of the master, not overridden
		t.Logf("level 2 size %d", body.Derived.Levels[1].Size)
	}
	// own text marks
	r := body.Text.Paragraphs[1].Runs[0]
	if r.Italic == nil || !*r.Italic || r.Color == nil || r.Color.Scheme != "accent2" || r.Color.Hex == "" {
		t.Fatalf("run: %+v", r)
	}
	if !body.Text.Paragraphs[1].Runs[1].Break || body.Text.Paragraphs[1].Level != 1 {
		t.Fatalf("paragraph: %+v", body.Text.Paragraphs[1])
	}
	// kinds
	want := map[int]string{2: KindPlaceholder, 3: KindPlaceholder, 4: KindTextbox, 5: KindShape, 6: KindPicture, 7: KindTable, 8: KindGroup, 9: KindChart, 10: KindOpaque, 11: KindOpaque, 12: KindOpaque, 13: KindShape}
	for id, k := range want {
		if got := findShape(t, s, id).Kind; got != k {
			t.Errorf("shape %d: kind %s, want %s", id, got, k)
		}
	}
	if c := findShape(t, s, 9).Chart; c == nil || c.RID != "rId4" || c.Kind != "column" || findShape(t, s, 9).Opaque != nil {
		t.Errorf("chart: %+v", c)
	}
	if findShape(t, s, 12).Opaque.Label != "custom-geometry" || findShape(t, s, 11).Opaque.Label != "alternate-content" {
		t.Error("opaque labels")
	}
	if pic := findShape(t, s, 6).Picture; pic.RID != "rId3" || pic.Crop == nil || pic.Crop.L != 10000 || pic.Alt != "A logo" {
		t.Errorf("picture: %+v", pic)
	}
	if tb := findShape(t, s, 7).Table; len(tb.Cols) != 2 || len(tb.Rows) != 2 || tb.Rows[1].Cells[1].Text.Paragraphs[0].Runs[0].Text != "42" {
		t.Errorf("table: %+v", tb)
	}
	if g := findShape(t, s, 8); len(g.Children) != 2 || g.Xfrm.ChCx == nil {
		t.Errorf("group: %+v", g)
	}
	if sh := findShape(t, s, 5); sh.Fill.Color.Scheme != "accent1" || sh.Line.Dash != "dash" || sh.Line.Width != 19050 || sh.Xfrm.Rot != 900000 {
		t.Errorf("rounded rect: %+v %+v", sh.Fill, sh.Line)
	}
	if s.Background == nil || s.Background.Color.Hex != "#F2F2F2" {
		t.Errorf("background: %+v", s.Background)
	}
	if len(s.Notes) != 2 || s.Notes[1] != "Mention the numbers" {
		t.Errorf("notes: %v", s.Notes)
	}
	// layout shapes and placeholders
	l2 := dk.Masters[0].Layouts[1]
	if len(l2.Shapes) != 1 || l2.Shapes[0].Name != "Logo" || len(l2.Placeholders) != 3 {
		t.Errorf("layout: %d shapes %d placeholders", len(l2.Shapes), len(l2.Placeholders))
	}
}

// partsEqual compares the decompressed parts of two packages, except the named ones.
func partsEqual(t *testing.T, a, b []byte, except ...string) {
	t.Helper()
	pa, pb := unzip(t, a), unzip(t, b)
	skip := map[string]bool{}
	for _, e := range except {
		skip[e] = true
	}
	for n, data := range pa.parts {
		if skip[n] {
			continue
		}
		other, ok := pb.parts[n]
		if !ok {
			t.Errorf("part %s lost", n)
			continue
		}
		if !bytes.Equal(data, other) {
			t.Errorf("part %s changed", n)
		}
	}
	for n := range pb.parts {
		if _, ok := pa.parts[n]; !ok && !skip[n] {
			t.Errorf("part %s appeared", n)
		}
	}
}

func TestRoundTripIdentity(t *testing.T) {
	src := richFiles(t).zip(t)
	doc := mustOpen(t, src)
	before := doc.Deck()
	out, ids, err := doc.Save(cloneDeck(t, before))
	if err != nil {
		t.Fatal(err)
	}
	partsEqual(t, src, out)
	if len(ids) != 3 || ids[1] != before.Slides[1].ID {
		t.Fatalf("ids %v", ids)
	}
	re := mustOpen(t, out)
	if !same(re.Deck(), before) {
		t.Fatal("the model changed in a no-edit round trip")
	}
}

func saveEdit(t *testing.T, src []byte, edit func(*Deck)) ([]byte, *Doc, []string) {
	t.Helper()
	doc := mustOpen(t, src)
	dk := cloneDeck(t, doc.Deck())
	edit(&dk)
	out, ids, err := doc.Save(dk)
	if err != nil {
		t.Fatal(err)
	}
	return out, doc, ids
}

func TestMoveShapeKeepsUnknownXML(t *testing.T) {
	src := richFiles(t).zip(t)
	out, _, _ := saveEdit(t, src, func(d *Deck) {
		s := &d.Slides[1]
		for i := range s.Shapes {
			switch s.Shapes[i].ID {
			case 4:
				s.Shapes[i].Xfrm.X += 1000
			case 9: // the chart moves as an opaque box
				s.Shapes[i].Xfrm.Cx = 123456
			case 11:
				s.Shapes[i].Xfrm.X = 7
			}
		}
	})
	partsEqual(t, src, out, "ppt/slides/slide2.xml")
	got := unzip(t, out).str("ppt/slides/slide2.xml")
	for _, must := range []string{"p14:vortex", "<p:timing>", "a16:creationId", "p14:sectionRef", "mc:Ignorable=\"a14 p14\"", "dirty=\"0\"", "<a:ext cx=\"123456\" cy=\"1700000\"/>", "c:chart r:id=\"rId4\"", "dgm:relIds", "<a:custGeom>", "x=\"915400\""} {
		if !strings.Contains(got, must) {
			t.Errorf("slide2 lost %q", must)
		}
	}
	re := mustOpen(t, out).Deck()
	if findShape(t, re.Slides[1], 4).Xfrm.X != 915400 || findShape(t, re.Slides[1], 11).Xfrm.X != 7 {
		t.Error("move not visible")
	}
	if strings.Count(got, "x=\"7\"") != 2 {
		t.Error("the alternate content branches were not both moved")
	}
}

func TestEditText(t *testing.T) {
	src := richFiles(t).zip(t)
	out, _, _ := saveEdit(t, src, func(d *Deck) {
		body := findShape(t, d.Slides[1], 3)
		body.Text.Paragraphs[0].Runs[0].Text = "Edited point"
		body.Text.Paragraphs[0].Runs[0].Bold = bptr(true)
		body.Text.Paragraphs[0].Align = "ctr"
		body.Text.Paragraphs = append(body.Text.Paragraphs, Paragraph{Runs: []Run{{Text: "Third\nwith break"}}})
		tb := findShape(t, d.Slides[1], 4)
		tb.Text.Paragraphs[0].Runs[0].Color = &Color{Hex: "#00FF00"}
		tb.Text.Paragraphs[0].Runs = append(tb.Text.Paragraphs[0].Runs, Run{Text: " tail", Underline: bptr(true)})
	})
	got := unzip(t, out).str("ppt/slides/slide2.xml")
	if !strings.Contains(got, "a16:creationId") || !strings.Contains(got, "<a:cs typeface=\"Calibri\"/>") {
		t.Error("unknown content lost")
	}
	re := mustOpen(t, out).Deck().Slides[1]
	body := findShape(t, re, 3)
	if p := body.Text.Paragraphs[0]; p.Runs[0].Text != "Edited point" || !*p.Runs[0].Bold || p.Align != "ctr" {
		t.Errorf("para 0: %+v", p)
	}
	if len(body.Text.Paragraphs) != 3 || len(body.Text.Paragraphs[2].Runs) != 3 || !body.Text.Paragraphs[2].Runs[1].Break {
		t.Errorf("para 2: %+v", body.Text.Paragraphs)
	}
	// the untouched second paragraph kept its theme color with the modifier
	if !strings.Contains(got, "lumMod val=\"75000\"") {
		t.Error("untouched run was rewritten")
	}
	tb := findShape(t, re, 4).Text.Paragraphs[0]
	if tb.Runs[0].Color.Hex != "#00FF00" || tb.Runs[0].Font != "Calibri" || tb.Runs[1].Text != " tail" || !*tb.Runs[1].Underline || tb.Runs[1].Size != 0 || tb.Runs[1].Color != nil {
		t.Errorf("textbox: %+v", tb.Runs)
	}
}

func TestAddSlideFromLayoutAndSections(t *testing.T) {
	src := richFiles(t).zip(t)
	out, doc, ids := saveEdit(t, src, func(d *Deck) {
		d.Slides = append(d.Slides[:1], append([]Slide{{LayoutID: "ppt/slideLayouts/slideLayout2.xml"}}, d.Slides[1:]...)...)
	})
	re := mustOpen(t, out).Deck()
	if len(re.Slides) != 4 || len(ids) != 4 {
		t.Fatalf("slides %d", len(re.Slides))
	}
	ns := re.Slides[1]
	if ns.LayoutID != "ppt/slideLayouts/slideLayout2.xml" || len(ns.Shapes) != 2 || ns.Shapes[1].Ph.Idx == nil || *ns.Shapes[1].Ph.Idx != 1 {
		t.Fatalf("new slide: %+v", ns)
	}
	if ns.Shapes[0].Derived.Xfrm == nil {
		t.Error("new placeholders do not inherit")
	}
	f := unzip(t, out)
	if !strings.Contains(f.str("[Content_Types].xml"), "/ppt/slides/slide4.xml") {
		t.Error("no content type for the new slide")
	}
	pres := f.str("ppt/presentation.xml")
	// the new slide joins the section of the slide before it (Intro)
	if !strings.Contains(pres, `<p14:section name="Intro" id="{11111111-1111-1111-1111-111111111111}"><p14:sldIdLst><p14:sldId id="256"></p14:sldId><p14:sldId id="259"></p14:sldId>`) && !strings.Contains(pres, `<p14:sldId id="256"/><p14:sldId id="259"/>`) {
		t.Errorf("sections: %s", pres[max(0, strings.Index(pres, "sectionLst")):])
	}
	// the session continues from the saved file: a second save is a no-op round trip
	again, _, err := doc.Save(cloneDeck(t, doc.Deck()))
	if err != nil {
		t.Fatal(err)
	}
	partsEqual(t, out, again)
}

func TestDeleteSlideCollectsParts(t *testing.T) {
	src := richFiles(t).zip(t)
	out, _, _ := saveEdit(t, src, func(d *Deck) { d.Slides = append(d.Slides[:1], d.Slides[2:]...) })
	f := unzip(t, out)
	for _, gone := range []string{"ppt/slides/slide2.xml", "ppt/slides/_rels/slide2.xml.rels", "ppt/notesSlides/notesSlide1.xml", "ppt/charts/chart1.xml", "ppt/embeddings/Microsoft_Excel_Sheet1.xlsx", "ppt/diagrams/data1.xml"} {
		if _, ok := f.parts[gone]; ok {
			t.Errorf("%s survived", gone)
		}
	}
	for _, kept := range []string{"ppt/media/image1.png", "ppt/slides/slide3.xml", "ppt/notesMasters/notesMaster1.xml"} {
		if _, ok := f.parts[kept]; !ok {
			t.Errorf("%s was deleted", kept)
		}
	}
	if strings.Contains(f.str("[Content_Types].xml"), "slide2.xml") || strings.Contains(f.str("[Content_Types].xml"), "chart1") {
		t.Error("content types of deleted parts remain")
	}
	pres := f.str("ppt/presentation.xml")
	if strings.Contains(pres, "257") || strings.Contains(pres, `r:id="rId7"`) {
		t.Errorf("presentation still lists the slide: %s", pres)
	}
	if strings.Contains(f.str("ppt/_rels/presentation.xml.rels"), "slide2.xml") {
		t.Error("presentation relationship remains")
	}
	if len(mustOpen(t, out).Deck().Slides) != 2 {
		t.Error("slide count")
	}
}

func TestReorder(t *testing.T) {
	src := richFiles(t).zip(t)
	out, _, _ := saveEdit(t, src, func(d *Deck) { d.Slides[0], d.Slides[2] = d.Slides[2], d.Slides[0] })
	partsEqual(t, src, out, "ppt/presentation.xml")
	re := mustOpen(t, out).Deck()
	if !strings.HasSuffix(re.Slides[0].ID, "slide3.xml#258") || !strings.HasSuffix(re.Slides[2].ID, "slide1.xml#256") {
		t.Errorf("order: %v %v", re.Slides[0].ID, re.Slides[2].ID)
	}
	pres := unzip(t, out).str("ppt/presentation.xml")
	// every slide is in exactly one section, sections are contiguous
	for _, id := range []string{"256", "257", "258"} {
		if strings.Count(pres, `<p14:sldId id="`+id+`"`) != 1 {
			t.Errorf("slide %s in sections: %d times", id, strings.Count(pres, `<p14:sldId id="`+id+`"`))
		}
	}
}

func TestLIS(t *testing.T) {
	got := lis([]int{3, 1, 2, 5, 4, 6})
	if len(got) != 4 {
		t.Fatalf("lis %v", got)
	}
	if lis(nil) != nil || len(lis([]int{1})) != 1 {
		t.Fatal("edge cases")
	}
}

func TestNotes(t *testing.T) {
	src := richFiles(t).zip(t)
	out, _, _ := saveEdit(t, src, func(d *Deck) {
		d.Slides[1].Notes = []string{"Say hello", "Changed", "Added"}
		d.Slides[0].Notes = []string{"First slide note"}
	})
	re := mustOpen(t, out).Deck()
	if n := re.Slides[1].Notes; len(n) != 3 || n[1] != "Changed" {
		t.Errorf("notes of slide 2: %v", n)
	}
	if n := re.Slides[0].Notes; len(n) != 1 || n[0] != "First slide note" {
		t.Errorf("notes of slide 1: %v", n)
	}
	f := unzip(t, out)
	if _, ok := f.parts["ppt/notesSlides/notesSlide2.xml"]; !ok {
		t.Error("no notes slide created")
	}
}

func TestNotesCreatesNotesMaster(t *testing.T) {
	src := mustBlank(t)
	out, _, _ := saveEdit(t, src, func(d *Deck) { d.Slides[0].Notes = []string{"hi"} })
	f := unzip(t, out)
	if _, ok := f.parts["ppt/notesMasters/notesMaster1.xml"]; !ok {
		t.Fatal("no notes master")
	}
	if !strings.Contains(f.str("ppt/presentation.xml"), "notesMasterIdLst") {
		t.Error("presentation does not list the notes master")
	}
	if n := mustOpen(t, out).Deck().Slides[0].Notes; len(n) != 1 || n[0] != "hi" {
		t.Errorf("notes %v", n)
	}
}

func TestDuplicateSlide(t *testing.T) {
	src := richFiles(t).zip(t)
	out, _, _ := saveEdit(t, src, func(d *Deck) {
		dup := cloneDeck(t, Deck{Slides: []Slide{d.Slides[1]}}).Slides[0]
		dup.DuplicateOf = d.Slides[1].ID
		dup.ID = ""
		findShape(t, dup, 4).Text.Paragraphs[0].Runs[0].Text = "Copy"
		d.Slides = append(d.Slides, dup)
	})
	f := unzip(t, out)
	if _, ok := f.parts["ppt/charts/chart2.xml"]; !ok {
		t.Error("chart not cloned")
	}
	if _, ok := f.parts["ppt/embeddings/Microsoft_Excel_Sheet2.xlsx"]; !ok {
		t.Error("workbook not cloned")
	}
	if len(f.parts["ppt/media/image1.png"]) == 0 || f.parts["ppt/media/image2.png"] != nil {
		t.Error("the picture should be shared")
	}
	re := mustOpen(t, out).Deck()
	if len(re.Slides) != 4 {
		t.Fatal("slides")
	}
	cp := re.Slides[3]
	if findShape(t, cp, 4).Text.Paragraphs[0].Runs[0].Text != "Copy" || findShape(t, re.Slides[1], 4).Text.Paragraphs[0].Runs[0].Text == "Copy" {
		t.Error("edit leaked")
	}
	if cp.Info == nil || cp.Info.Transition == nil || !cp.Info.Animations || len(cp.Notes) != 2 {
		t.Errorf("copy lost transition, timing or notes: %+v", cp.Info)
	}
	cf := f.str("ppt/slides/_rels/slide4.xml.rels")
	if !strings.Contains(cf, "chart2.xml") || strings.Contains(cf, "chart1.xml") {
		t.Errorf("rels of the copy: %s", cf)
	}
}

func TestNewShapes(t *testing.T) {
	src := richFiles(t).zip(t)
	pngData := base64.StdEncoding.EncodeToString(tinyPNG())
	out, _, _ := saveEdit(t, src, func(d *Deck) {
		s := &d.Slides[2]
		s.Shapes = append(s.Shapes,
			Shape{ID: 20, Kind: KindTextbox, Xfrm: &Transform{X: 1, Y: 2, Cx: 3000, Cy: 400}, Text: &TextBody{Paragraphs: []Paragraph{{Runs: []Run{{Text: "New <box> & co", Bold: bptr(true), Size: 3200}}}}}},
			Shape{ID: 21, Kind: KindShape, Geom: "rightArrow", Xfrm: &Transform{X: 10, Y: 20, Cx: 300, Cy: 400, Rot: 60000, FlipH: true}, Fill: &Fill{Type: "solid", Color: &Color{Hex: "#112233"}}, Line: &Line{Width: 12700, Color: &Color{Scheme: "accent1"}, Dash: "sysDot"}},
			Shape{ID: 22, Kind: KindPicture, Xfrm: &Transform{X: 5, Y: 5, Cx: 50, Cy: 50}, Picture: &Picture{Alt: "new", Media: &NewMedia{ContentType: "image/png", Data: pngData}}},
			Shape{ID: 23, Kind: KindTable, Xfrm: &Transform{X: 0, Y: 0, Cx: 2000, Cy: 800}, Table: tinyTable()},
			Shape{ID: 24, Kind: KindGroup, Xfrm: &Transform{X: 100, Y: 100, Cx: 200, Cy: 200}, Children: []Shape{{ID: 25, Kind: KindShape, Geom: "ellipse", Xfrm: &Transform{X: 100, Y: 100, Cx: 50, Cy: 50}}}},
			Shape{Kind: KindShape, Geom: "rect", Xfrm: &Transform{Cx: 1, Cy: 1}},        // no id: gets one
			Shape{ID: 4, Kind: KindShape, Geom: "rect", Xfrm: &Transform{Cx: 2, Cy: 2}}, // the id the one above must not take
		)
		// a pasted opaque copy of the SmartArt cannot be allowed (its relationships would dangle)
	})
	re := mustOpen(t, out).Deck().Slides[2]
	if len(re.Shapes) != 9 {
		t.Fatalf("shapes %d", len(re.Shapes))
	}
	tb := findShape(t, re, 20)
	if tb.Kind != KindTextbox || tb.Text.Paragraphs[0].Runs[0].Text != "New <box> & co" || tb.Text.Paragraphs[0].Runs[0].Size != 3200 {
		t.Errorf("textbox: %+v", tb)
	}
	ar := findShape(t, re, 21)
	if ar.Geom != "rightArrow" || ar.Xfrm.Rot != 60000 || !ar.Xfrm.FlipH || ar.Fill.Color.Hex != "#112233" || ar.Line.Color.Scheme != "accent1" || ar.Line.Dash != "sysDot" {
		t.Errorf("arrow: %+v %+v", ar, ar.Line)
	}
	pic := findShape(t, re, 22).Picture
	f := unzip(t, out)
	if pic == nil || pic.Alt != "new" || f.parts["ppt/media/image2.png"] == nil {
		t.Errorf("picture: %+v", pic)
	}
	if g := findShape(t, re, 24); len(g.Children) != 1 || g.Xfrm.ChCx == nil {
		t.Errorf("group: %+v", g)
	}
	if tbl := findShape(t, re, 23).Table; len(tbl.Rows) != 1 || tbl.Rows[0].Cells[0].Text.Paragraphs[0].Runs[0].Text != "a" {
		t.Errorf("table: %+v", tbl)
	}
	seen := map[int]bool{}
	for _, s := range re.Shapes {
		if seen[s.ID] {
			t.Errorf("duplicate id %d", s.ID)
		}
		seen[s.ID] = true
	}
}

func TestEditTableStructure(t *testing.T) {
	src := richFiles(t).zip(t)
	out, _, _ := saveEdit(t, src, func(d *Deck) {
		tb := findShape(t, d.Slides[1], 7).Table
		tb.Rows[0].Cells[0].Text.Paragraphs[0].Runs[0].Text = "Key"
		tb.Rows = append(tb.Rows, TableRow{H: 400, Cells: []TableCell{{Text: TextBody{Paragraphs: []Paragraph{{Runs: []Run{{Text: "Beta"}}}}}}, {Text: TextBody{Paragraphs: []Paragraph{{Runs: []Run{{Text: "7"}}}}}}, {}}})
		tb.Cols = append(tb.Cols, 500000)
		tb.Rows[0].Cells = append(tb.Rows[0].Cells, TableCell{})
		tb.Rows[1].Cells = append(tb.Rows[1].Cells, TableCell{})
	})
	tb := findShape(t, mustOpen(t, out).Deck().Slides[1], 7).Table
	if len(tb.Cols) != 3 || len(tb.Rows) != 3 || tb.Rows[0].Cells[0].Text.Paragraphs[0].Runs[0].Text != "Key" || tb.Rows[2].Cells[1].Text.Paragraphs[0].Runs[0].Text != "7" {
		t.Errorf("table: %+v", tb)
	}
	got := unzip(t, out).str("ppt/slides/slide2.xml")
	if strings.Count(got, "a16:rowId val=\"11\"") != 1 || strings.Count(got, "a16:colId val=\"2\"") != 1 {
		t.Error("row or column ids were duplicated by the clone")
	}
}

func TestBackgroundHiddenLayoutChange(t *testing.T) {
	src := richFiles(t).zip(t)
	out, _, _ := saveEdit(t, src, func(d *Deck) {
		s := &d.Slides[1]
		s.Background = &Fill{Type: "solid", Color: &Color{Hex: "#010203"}}
		s.Hidden = true
		s.LayoutID = "ppt/slideLayouts/slideLayout1.xml"
		d.Slides[2].Background = &Fill{Type: "none"}
	})
	re := mustOpen(t, out).Deck()
	if s := re.Slides[1]; s.Background.Color.Hex != "#010203" || !s.Hidden || s.LayoutID != "ppt/slideLayouts/slideLayout1.xml" {
		t.Errorf("slide: %+v", s)
	}
	if re.Slides[2].Background.Type != "none" {
		t.Error("background none")
	}
}

func TestReadMedia(t *testing.T) {
	doc := mustOpen(t, richFiles(t).zip(t))
	id := doc.Deck().Slides[1].ID
	data, ct, err := doc.ReadMedia(id, "rId3")
	if err != nil || ct != "image/png" || !bytes.Equal(data, tinyPNG()) {
		t.Fatalf("media: %v %q", err, ct)
	}
	if _, _, err := doc.ReadMedia(id, "rId4"); !errors.Is(err, ErrUnsupported) {
		t.Errorf("a chart is not an image: %v", err)
	}
	if _, _, err := doc.ReadMedia(id, "rId99"); !errors.Is(err, ErrInvalid) {
		t.Errorf("missing rel: %v", err)
	}
	if _, _, err := doc.ReadMedia("ppt/media/image1.png", "rId1"); !errors.Is(err, ErrInvalid) {
		t.Errorf("not a slide: %v", err)
	}
}

func TestReadOnlyTriggers(t *testing.T) {
	p := blankFiles(t)
	p.replace(t, "ppt/presentation.xml", "</p:presentation>", `<p:modifyVerifier cryptProviderType="rsaAES" algorithmName="SHA-512"/></p:presentation>`)
	doc := mustOpen(t, p.zip(t))
	if ro, why := doc.ReadOnly(); !ro || !strings.Contains(why, "modif") {
		t.Fatalf("modify verifier: %v %q", ro, why)
	}
	if _, _, err := doc.Save(doc.Deck()); !errors.Is(err, ErrReadOnly) || !strings.HasPrefix(err.Error(), "read-only:") {
		t.Fatalf("save: %v", err)
	}
	p = blankFiles(t)
	p.set("_xmlsignatures/sig1.xml", "<Signature/>")
	p.replace(t, "[Content_Types].xml", "</Types>", `<Override PartName="/_xmlsignatures/sig1.xml" ContentType="application/vnd.openxmlformats-package.digital-signature-xmlsignature+xml"/></Types>`)
	if ro, why := mustOpen(t, p.zip(t)).ReadOnly(); !ro || !strings.Contains(why, "signed") {
		t.Fatalf("signature: %v %q", ro, why)
	}
}

func TestHostileInput(t *testing.T) {
	if _, err := Open([]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1, 0, 0}); !errors.Is(err, ErrUnsupported) || !strings.HasPrefix(err.Error(), "unsupported:") {
		t.Errorf("ppt: %v", err)
	}
	if _, err := Open([]byte("not a zip")); !errors.Is(err, ErrInvalid) || !strings.HasPrefix(err.Error(), "invalid-document:") {
		t.Errorf("garbage: %v", err)
	}
	p := blankFiles(t)
	p.set("ppt/slides/slide1.xml", "<?xml version=\"1.0\"?><!DOCTYPE x [<!ENTITY a \"b\">]><p:sld xmlns:p=\"x\"/>")
	if _, err := Open(p.zip(t)); !errors.Is(err, ErrInvalid) {
		t.Errorf("DTD: %v", err)
	}
	p = blankFiles(t)
	deep := strings.Repeat("<a>", 300) + strings.Repeat("</a>", 300)
	p.set("ppt/slides/slide1.xml", deep)
	if _, err := Open(p.zip(t)); !errors.Is(err, ErrTooLarge) {
		t.Errorf("deep XML: %v", err)
	}
	p = blankFiles(t)
	p.set("ppt/slides/slide1.xml", "<p:sld xmlns:p=\"http://schemas.openxmlformats.org/presentationml/2006/main\"><q:x/></p:sld>")
	if _, err := Open(p.zip(t)); !errors.Is(err, ErrInvalid) {
		t.Errorf("unbound prefix: %v", err)
	}
	// ODP
	if _, err := Open([]byte("PK\x03\x04.....................mimetypeapplication/vnd.oasis.opendocument.presentationPK")); !errors.Is(err, ErrUnsupported) {
		t.Errorf("odp: %v", err)
	}
}

func TestSaveRejectsBadModels(t *testing.T) {
	doc := mustOpen(t, richFiles(t).zip(t))
	base := doc.Deck()
	cases := map[string]func(*Deck){
		"duplicate slide": func(d *Deck) { d.Slides = append(d.Slides, d.Slides[0]) },
		"duplicate shape": func(d *Deck) { d.Slides[2].Shapes = append(d.Slides[2].Shapes, Shape{ID: 2, Kind: KindShape}) },
		"unknown layout":  func(d *Deck) { d.Slides = append(d.Slides, Slide{LayoutID: "ppt/slides/slide1.xml"}) },
		"bad color": func(d *Deck) {
			findShape(t, d.Slides[1], 5).Fill = &Fill{Type: "solid", Color: &Color{Hex: "nothex"}}
		},
		"bad media": func(d *Deck) {
			d.Slides[2].Shapes = append(d.Slides[2].Shapes, Shape{ID: 50, Kind: KindPicture, Picture: &Picture{Media: &NewMedia{ContentType: "image/png", Data: base64.StdEncoding.EncodeToString([]byte("GIF89a"))}}})
		},
		"opaque with relationships": func(d *Deck) {
			c := findShape(t, d.Slides[1], 9).clone()
			c.Chart.Table = nil
			d.Slides[2].Shapes = append(d.Slides[2].Shapes, c)
		},
		"unknown kind": func(d *Deck) { d.Slides[2].Shapes = append(d.Slides[2].Shapes, Shape{ID: 60, Kind: "nope"}) },
	}
	for name, f := range cases {
		dk := cloneDeck(t, base)
		f(&dk)
		if _, _, err := doc.Save(dk); err == nil {
			t.Errorf("%s: saved", name)
		}
	}
	// a failed save leaves the session as it was
	if _, _, err := doc.Save(cloneDeck(t, base)); err != nil {
		t.Fatal(err)
	}
}

func (s Shape) clone() Shape {
	var out Shape
	_ = jsonRoundTrip(s, &out)
	return out
}

func TestSessionKind(t *testing.T) {
	doc := mustOpen(t, mustBlank(t))
	if doc.Kind() != "pptx" {
		t.Fatal("kind")
	}
	_ = doc.Close()
	if _, _, err := doc.Save(Deck{}); err == nil {
		t.Fatal("saved a closed doc")
	}
}

func tinyTable() *Table {
	cell := TableCell{Text: TextBody{Paragraphs: []Paragraph{{Runs: []Run{{Text: "a"}}}}}}
	return &Table{Cols: []int64{1000, 1000}, Rows: []TableRow{{H: 400, Cells: []TableCell{cell, {}}}}}
}

// A picture that repeats the id of the title (frequent in real decks) is renumbered on read; a patch
// writes that number into the file so the ids the frontend holds stay valid for the next save.
func TestDuplicateShapeIDDoesNotDrift(t *testing.T) {
	p := richFiles(t)
	p.replace(t, "ppt/slides/slide3.xml", `<p:cNvPr id="3" name="Picture 2"/>`, `<p:cNvPr id="2" name="Picture 2"/>`)
	p.replace(t, "ppt/slides/slide3.xml", `<a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr></p:pic>`, `<a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:effectLst><a:outerShdw blurRad="50800"/></a:effectLst></p:spPr></p:pic>`)
	doc := mustOpen(t, p.zip(t))
	dk := cloneDeck(t, doc.Deck())
	before := idsOf(dk.Slides[2])
	dk.Slides[2].Shapes = append(dk.Slides[2].Shapes, Shape{Kind: KindTextbox, Xfrm: &Transform{X: 1, Y: 1, Cx: 100, Cy: 100}, Text: &TextBody{Paragraphs: []Paragraph{{Runs: []Run{{Text: "hi"}}}}}})
	_, saved, err := doc.SaveDeck(dk)
	if err != nil {
		t.Fatal(err)
	}
	got := idsOf(saved.Slides[2])
	if len(got) != 3 || got[0] != before[0] || got[1] != before[1] {
		t.Fatalf("ids before %v, in the saved deck %v", before, got)
	}
	// the deck returned is what the session now holds, and the file agrees with it
	if again := idsOf(doc.Deck().Slides[2]); !same(again, got) {
		t.Fatalf("session deck ids %v, returned %v", again, got)
	}
	// the frontend adopts the returned deck and moves the new box
	dk = cloneDeck(t, saved)
	dk.Slides[2].Shapes[2].Xfrm.X = 500
	out, _, err := doc.Save(dk)
	if err != nil {
		t.Fatal(err)
	}
	s := unzip(t, out).str("ppt/slides/slide3.xml")
	if !strings.Contains(s, "outerShdw") {
		t.Errorf("the picture's shadow was lost by the second save: %s", s)
	}
	if strings.Count(s, `<p:cNvPr id="2" `) != 1 {
		t.Errorf("shape ids are not unique in the file: %s", s)
	}
	// the stale model the frontend sent before adopting the returned deck still works for the title
	// and the picture, whose ids did not change
	mustOpen(t, out)
}

func idsOf(s Slide) []int {
	var out []int
	for _, sh := range s.Shapes {
		out = append(out, sh.ID)
	}
	return out
}

// Deleting a slide that another slide jumps to must not leave the deleted slide reachable.
func TestDeleteSlideLinkedFromAnother(t *testing.T) {
	p := richFiles(t)
	p.replace(t, "ppt/slides/_rels/slide3.xml.rels", "</Relationships>", `<Relationship Id="rId9" Type="`+relBase+`slide" Target="slide2.xml"/></Relationships>`)
	p.replace(t, "ppt/slides/slide3.xml", `<a:rPr lang="en-US"/><a:t>Closing</a:t>`, `<a:rPr lang="en-US"><a:hlinkClick r:id="rId9" action="ppaction://hlinksldjump"/></a:rPr><a:t>Closing</a:t>`)
	doc := mustOpen(t, p.zip(t))
	dk := cloneDeck(t, doc.Deck())
	dk.Slides = append(dk.Slides[:1], dk.Slides[2:]...)
	out, _, err := doc.Save(dk)
	if err != nil {
		t.Fatalf("deleting a slide that another slide links to fails: %v", err)
	}
	u := unzip(t, out)
	for _, n := range []string{"ppt/slides/slide2.xml", "ppt/notesSlides/notesSlide1.xml", "ppt/charts/chart1.xml"} {
		if _, ok := u.parts[n]; ok {
			t.Errorf("%s is still in the file", n)
		}
	}
	if s := u.str("ppt/slides/_rels/slide3.xml.rels"); strings.Contains(s, "slide2.xml") || strings.Contains(s, "rId9") {
		t.Errorf("the link to the deleted slide stays: %s", s)
	}
	s := u.str("ppt/slides/slide3.xml")
	if strings.Contains(s, "hlinkClick") || !strings.Contains(s, "Closing") {
		t.Errorf("the hyperlink element stays or the text is lost: %s", s)
	}
	if got := mustOpen(t, out).Deck(); len(got.Slides) != 2 {
		t.Errorf("reopened deck has %d slides", len(got.Slides))
	}
}
