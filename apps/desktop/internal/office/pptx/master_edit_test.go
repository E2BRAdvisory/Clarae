package pptx

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

const (
	mst1 = "ppt/slideMasters/slideMaster1.xml"
	lay1 = "ppt/slideLayouts/slideLayout1.xml"
	lay2 = "ppt/slideLayouts/slideLayout2.xml"
)

func masterOf(t testing.TB, d Deck) *Master {
	t.Helper()
	for i := range d.Masters {
		if d.Masters[i].ID == mst1 {
			return &d.Masters[i]
		}
	}
	t.Fatal("no master")
	return nil
}

func layoutOf(t testing.TB, d Deck, id string) *Layout {
	t.Helper()
	for i := range d.Masters {
		for j := range d.Masters[i].Layouts {
			if d.Masters[i].Layouts[j].ID == id {
				return &d.Masters[i].Layouts[j]
			}
		}
	}
	t.Fatalf("no layout %s", id)
	return nil
}

func treeShape(t testing.TB, tree []Shape, name string) *Shape {
	t.Helper()
	for i := range tree {
		if tree[i].Name == name {
			return &tree[i]
		}
	}
	t.Fatalf("no shape %q", name)
	return nil
}

// richMasterFiles is richFiles with extension elements the model does not carry on the master and on
// layout 2: a transition and a timing on the layout, an hf and an extLst on the master.
func richMasterFiles(t testing.TB) *pkgFiles {
	p := richFiles(t)
	p.replace(t, lay2, "</p:sldLayout>", `<p:transition spd="med"><p:fade/></p:transition><p:timing><p:tnLst><p:par><p:cTn id="1" dur="indefinite" nodeType="tmRoot"/></p:par></p:tnLst></p:timing><p:extLst><p:ext uri="{AAAA}"/></p:extLst></p:sldLayout>`)
	p.replace(t, mst1, "<p:txStyles>", `<p:hf hdr="0"/><p:txStyles>`)
	p.replace(t, mst1, "</p:sldMaster>", `<p:extLst><p:ext uri="{BBBB}"/></p:extLst></p:sldMaster>`)
	return p
}

func TestReadMasterAndLayoutTrees(t *testing.T) {
	d := mustOpen(t, richMasterFiles(t).zip(t)).Deck()
	m := masterOf(t, d)
	if m.ReadOnly != "" || m.TextStyles == nil || len(m.Tree) != 2 {
		t.Fatalf("master: ro=%q styles=%v tree=%d", m.ReadOnly, m.TextStyles != nil, len(m.Tree))
	}
	if m.TextStyles.Body[0].Size != 2800 || m.TextStyles.Title[0].Size != 4400 {
		t.Fatalf("styles: %+v", m.TextStyles.Body[0])
	}
	l := layoutOf(t, d, lay1)
	if len(l.Tree) != 2 || l.Tree[0].Kind != KindPlaceholder || l.Tree[0].Ph == nil || l.Tree[0].Xfrm == nil || l.ReadOnly != "" {
		t.Fatalf("layout tree: %+v", l.Tree)
	}
	if len(m.Layouts) != 2 {
		t.Fatalf("layouts: %d", len(m.Layouts))
	}
}

func TestMastersUntouchedBySaveWithoutEdits(t *testing.T) {
	src := richMasterFiles(t).zip(t)
	doc := mustOpen(t, src)
	out, _, err := doc.SaveDeck(doc.Deck())
	if err != nil {
		t.Fatal(err)
	}
	a, b := unzip(t, src), unzip(t, out)
	for _, n := range []string{mst1, lay1, lay2, "ppt/slideMasters/_rels/slideMaster1.xml.rels"} {
		if a.str(n) != b.str(n) {
			t.Fatalf("%s changed by a save without edits", n)
		}
	}
	// an older frontend that sends no tree, no styles and no layout list changes nothing either
	dk := cloneDeck(t, doc.Deck())
	for i := range dk.Masters {
		dk.Masters[i].Tree, dk.Masters[i].TextStyles, dk.Masters[i].Layouts = nil, nil, nil
	}
	out, _, err = doc.SaveDeck(dk)
	if err != nil {
		t.Fatal(err)
	}
	if unzip(t, out).str(mst1) != a.str(mst1) {
		t.Fatal("a deck without master details rewrote the master")
	}
	dk = cloneDeck(t, doc.Deck())
	for i := range dk.Masters {
		for j := range dk.Masters[i].Layouts {
			dk.Masters[i].Layouts[j].Tree = nil
		}
	}
	out, _, err = doc.SaveDeck(dk)
	if err != nil {
		t.Fatal(err)
	}
	if unzip(t, out).str(lay2) != a.str(lay2) {
		t.Fatal("a layout without a tree was rewritten")
	}
}

func TestEditLayoutKeepsWhatTheModelDoesNotCarry(t *testing.T) {
	doc := mustOpen(t, richMasterFiles(t).zip(t))
	files, saved := saveEdited(t, doc, func(d *Deck) {
		l := layoutOf(t, *d, lay2)
		l.Name = "Renamed"
		l.ShowMasterShapes = false
		l.Background = &Fill{Type: "solid", Color: &Color{Hex: "#112233"}}
		title := treeShape(t, l.Tree, l.Tree[0].Name)
		title.Xfrm = &Transform{X: 1, Y: 2, Cx: 3000, Cy: 4000}
	})
	x := files.str(lay2)
	for _, want := range []string{"<p:transition", "<p:timing>", "{AAAA}", `name="Renamed"`, `showMasterSp="0"`, "112233"} {
		if !strings.Contains(x, want) {
			t.Fatalf("%s missing:\n%s", want, x)
		}
	}
	l := layoutOf(t, saved, lay2)
	if l.Name != "Renamed" || l.ShowMasterShapes || l.Background == nil || l.Tree[0].Xfrm.Cx != 3000 {
		t.Fatalf("reopened: %+v", l)
	}
	// the other layout and the master are the file's bytes
	src := unzip(t, richMasterFiles(t).zip(t))
	if files.str(lay1) != src.str(lay1) || files.str(mst1) != src.str(mst1) {
		t.Fatal("parts that did not change were rewritten")
	}
}

func TestLayoutPlaceholderChangeReachesTheSlides(t *testing.T) {
	doc := mustOpen(t, blankFiles(t).zip(t))
	_, saved := saveEdited(t, doc, func(d *Deck) {
		l := layoutOf(t, *d, lay1)
		var title *Shape
		for i := range l.Tree {
			if l.Tree[i].Ph != nil && l.Tree[i].Ph.Type == "ctrTitle" {
				title = &l.Tree[i]
			}
		}
		title.Xfrm = &Transform{X: 111, Y: 222, Cx: 3333, Cy: 4444}
	})
	got := findShape(t, saved.Slides[0], 2).Derived
	if got == nil || got.Xfrm == nil || got.Xfrm.X != 111 || got.Xfrm.Cx != 3333 {
		t.Fatalf("the slide did not inherit the new geometry: %+v", got)
	}
}

func TestAddAndRemovePlaceholdersOfALayout(t *testing.T) {
	doc := mustOpen(t, blankFiles(t).zip(t))
	_, saved := saveEdited(t, doc, func(d *Deck) {
		l := layoutOf(t, *d, lay1)
		l.Tree = append(l.Tree,
			Shape{ID: 20, Kind: KindPlaceholder, Name: "Picture 3", Ph: &PhRef{Type: "pic"}, Xfrm: &Transform{X: 10, Y: 20, Cx: 300, Cy: 400},
				Text: &TextBody{Paragraphs: []Paragraph{{Runs: []Run{{Text: "Drop a picture"}}}}}},
			Shape{ID: 21, Kind: KindPlaceholder, Name: "Footer", Ph: &PhRef{Type: "ftr"}},
			Shape{ID: 22, Kind: KindPlaceholder, Name: "Body", Ph: &PhRef{Type: "body"}})
	})
	l := layoutOf(t, saved, lay1)
	if len(l.Placeholders) != 5 || len(l.Tree) != 5 {
		t.Fatalf("placeholders: %d tree: %d", len(l.Placeholders), len(l.Tree))
	}
	idx := map[int]bool{}
	for _, sh := range l.Tree {
		if sh.Ph != nil && sh.Ph.Idx != nil {
			if idx[*sh.Ph.Idx] {
				t.Fatalf("index %d twice", *sh.Ph.Idx)
			}
			idx[*sh.Ph.Idx] = true
		}
	}
	pic := treeShape(t, l.Tree, "Picture 3")
	if pic.Ph.Idx == nil || pic.Xfrm == nil || pic.Text == nil || pic.Text.Paragraphs[0].Runs[0].Text != "Drop a picture" {
		t.Fatalf("picture placeholder: %+v", pic)
	}
	// the slide that uses the layout did not get them
	if n := len(saved.Slides[0].Shapes); n != 2 {
		t.Fatalf("the slide has %d shapes", n)
	}
	// and one is removed again
	_, saved = saveEdited(t, doc, func(d *Deck) {
		l := layoutOf(t, *d, lay1)
		l.Tree = l.Tree[:len(l.Tree)-1]
	})
	if n := len(layoutOf(t, saved, lay1).Tree); n != 4 {
		t.Fatalf("tree: %d", n)
	}
}

func TestPlaceholderChecks(t *testing.T) {
	bad := map[string]func(l *Layout){
		"chart type": func(l *Layout) {
			l.Tree = append(l.Tree, Shape{ID: 20, Kind: KindPlaceholder, Ph: &PhRef{Type: "chart"}})
		},
		"index too big": func(l *Layout) {
			i := 1 << 21
			l.Tree = append(l.Tree, Shape{ID: 20, Kind: KindPlaceholder, Ph: &PhRef{Type: "body", Idx: &i}})
		},
		"index in use": func(l *Layout) {
			i := 1
			l.Tree = append(l.Tree, Shape{ID: 20, Kind: KindPlaceholder, Ph: &PhRef{Type: "body", Idx: &i}})
		},
		"too many": func(l *Layout) {
			for i := 0; i < maxPlaceholders+1; i++ {
				l.Tree = append(l.Tree, Shape{ID: 100 + i, Kind: KindPlaceholder, Ph: &PhRef{Type: "body"}})
			}
		},
		"duplicate shape": func(l *Layout) { l.Tree = append(l.Tree, l.Tree[0]) },
	}
	for name, mut := range bad {
		t.Run(name, func(t *testing.T) {
			doc := mustOpen(t, blankFiles(t).zip(t))
			dk := cloneDeck(t, doc.Deck())
			mut(layoutOf(t, dk, lay1))
			if _, _, err := doc.SaveDeck(dk); err == nil {
				t.Fatal("expected an error")
			}
			if _, _, err := doc.SaveDeck(doc.Deck()); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestMasterTextStylesAndPlaceholders(t *testing.T) {
	doc := mustOpen(t, richMasterFiles(t).zip(t))
	files, saved := saveEdited(t, doc, func(d *Deck) {
		m := masterOf(t, *d)
		body := &m.TextStyles.Body[0]
		body.Size = 3200
		body.Bold = boolPtr(true)
		body.Color = &Color{Hex: "#AA0000"}
		body.Align = "ctr"
		body.Bullet = &Bullet{Type: "char", Char: "-"}
		body.SpaceBefore = &Spacing{Pts: intPtr(600)}
		m.TextStyles.Title[0].Font = "Courier New"
		// a level the style did not have
		m.TextStyles.Other[3] = TextLevel{Size: 1400, MarL: i64(1371600)}
		m.Tree[0].Xfrm = &Transform{X: 1000, Y: 2000, Cx: 3000, Cy: 4000}
		m.Background = &Fill{Type: "solid", Color: &Color{Hex: "#EEEEEE"}}
	})
	m := masterOf(t, saved)
	b := m.TextStyles.Body[0]
	if b.Size != 3200 || b.Bold == nil || !*b.Bold || b.Color == nil || b.Color.Hex != "#AA0000" || b.Align != "ctr" || b.Bullet == nil || b.Bullet.Char != "-" || b.SpaceBefore == nil || *b.SpaceBefore.Pts != 600 {
		t.Fatalf("body level 1: %+v", b)
	}
	if m.TextStyles.Title[0].Font != "Courier New" || m.TextStyles.Other[3].Size != 1400 || *m.TextStyles.Other[3].MarL != 1371600 {
		t.Fatalf("title/other: %+v %+v", m.TextStyles.Title[0], m.TextStyles.Other[3])
	}
	if m.Tree[0].Xfrm.X != 1000 || m.Background == nil || m.Background.Color.Hex != "#EEEEEE" {
		t.Fatalf("tree/background: %+v", m.Tree[0].Xfrm)
	}
	x := files.str(mst1)
	for _, want := range []string{`defTabSz="914400"`, "<p:hf", "{BBBB}", `<a:buFont typeface="Arial"/>`, "<a:ea ", "<a:cs "} {
		if !strings.Contains(x, want) {
			t.Fatalf("%s lost:\n%s", want, x)
		}
	}
	// the levels that did not change are as the file has them
	if a, b := m.TextStyles.Body[1], mustOpen(t, richMasterFiles(t).zip(t)).Deck().Masters[0].TextStyles.Body[1]; !same(a, b) {
		t.Fatalf("level 2 changed: %+v", a)
	}
}

func boolPtr(b bool) *bool { return &b }
func i64(v int64) *int64   { return &v }

func TestTextStyleChecks(t *testing.T) {
	for name, mut := range map[string]func(l *TextLevel){
		"align":  func(l *TextLevel) { l.Align = "diagonal" },
		"size":   func(l *TextLevel) { l.Size = 500000 },
		"marL":   func(l *TextLevel) { v := int64(-1); l.MarL = &v },
		"bullet": func(l *TextLevel) { l.Bullet = &Bullet{Type: "star"} },
		"color":  func(l *TextLevel) { l.Color = &Color{Hex: "red"} },
	} {
		t.Run(name, func(t *testing.T) {
			doc := mustOpen(t, blankFiles(t).zip(t))
			dk := cloneDeck(t, doc.Deck())
			mut(&masterOf(t, dk).TextStyles.Body[2])
			if _, _, err := doc.SaveDeck(dk); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func layoutIDsOfMaster(t testing.TB, p *pkgFiles) []int64 {
	t.Helper()
	root, err := parseXML(p.parts[mst1])
	if err != nil {
		t.Fatal(err)
	}
	var out []int64
	for _, e := range root.child(nsP, "sldLayoutIdLst").childrenNamed(nsP, "sldLayoutId") {
		v, _ := intAttr(e, "id")
		out = append(out, v)
	}
	return out
}

func TestDuplicateRenameMoveAndDeleteLayouts(t *testing.T) {
	doc := mustOpen(t, richMasterFiles(t).zip(t))
	// duplicate layout 2 under a temporary id and put a new slide on it in the same save
	files, saved := saveEdited(t, doc, func(d *Deck) {
		m := masterOf(t, *d)
		m.Layouts = append(m.Layouts, Layout{ID: "new-layout", DuplicateOf: lay2, Name: "My layout", ShowMasterShapes: true})
		d.Slides = append(d.Slides, Slide{LayoutID: "new-layout"})
	})
	m := masterOf(t, saved)
	if len(m.Layouts) != 3 {
		t.Fatalf("layouts: %d", len(m.Layouts))
	}
	nl := m.Layouts[2]
	if nl.Name != "My layout" || nl.ID == "new-layout" || nl.ID == lay2 || len(nl.Tree) != len(layoutOf(t, saved, lay2).Tree) {
		t.Fatalf("new layout: %+v", nl)
	}
	if last := saved.Slides[len(saved.Slides)-1]; last.LayoutID != nl.ID {
		t.Fatalf("the new slide is on %q, want %q", last.LayoutID, nl.ID)
	}
	ids := layoutIDsOfMaster(t, files)
	if len(ids) != 3 || ids[2] < minSldID || ids[2] > maxSldID || ids[2] == ids[0] || ids[2] == ids[1] {
		t.Fatalf("ids: %v", ids)
	}
	if !strings.Contains(files.str("[Content_Types].xml"), "/"+nl.ID) {
		t.Fatal("no content type for the new layout")
	}
	if !strings.Contains(files.str(nl.ID), "{AAAA}") || !strings.Contains(files.str(nl.ID), "<p:transition") {
		t.Fatal("the copy lost the extensions of its source")
	}
	rels := files.str("ppt/slideLayouts/_rels/" + strings.TrimPrefix(nl.ID, "ppt/slideLayouts/") + ".rels")
	if !strings.Contains(rels, "slideMaster1.xml") {
		t.Fatalf("rels of the copy: %s", rels)
	}
	// move it first and rename the first one
	_, saved = saveEdited(t, doc, func(d *Deck) {
		m := masterOf(t, *d)
		ls := m.Layouts
		ls[0].Name = "Was first"
		m.Layouts = []Layout{ls[2], ls[0], ls[1]}
	})
	m = masterOf(t, saved)
	if m.Layouts[0].Name != "My layout" || m.Layouts[1].Name != "Was first" || m.Layouts[2].ID != lay2 {
		t.Fatalf("order: %v %v %v", m.Layouts[0].Name, m.Layouts[1].Name, m.Layouts[2].ID)
	}
	// delete the one slide 2 uses: refused with the count
	dk := cloneDeck(t, saved)
	mm := masterOf(t, dk)
	mm.Layouts = []Layout{mm.Layouts[0], mm.Layouts[1]}
	if _, _, err := doc.SaveDeck(dk); err == nil || !strings.Contains(err.Error(), "used by 2 slide") {
		t.Fatalf("deleting a used layout: %v", err)
	}
	// delete the copy: the slide on it goes first
	copyID := m.Layouts[0].ID
	files, saved = saveEdited(t, doc, func(d *Deck) {
		d.Slides = d.Slides[:len(d.Slides)-1]
		mm := masterOf(t, *d)
		mm.Layouts = mm.Layouts[1:]
	})
	if files.parts[copyID] != nil {
		t.Fatal("the part of the deleted layout stays")
	}
	if strings.Contains(files.str("[Content_Types].xml"), copyID) || strings.Contains(files.str("ppt/slideMasters/_rels/slideMaster1.xml.rels"), strings.TrimPrefix(copyID, "ppt/slideLayouts/")) {
		t.Fatal("content type or relationship of the deleted layout stays")
	}
	// undo: it comes back from the grave with the slide
	files, saved = saveEdited(t, doc, func(d *Deck) {
		mm := masterOf(t, *d)
		mm.Layouts = append([]Layout{{ID: copyID, Name: "My layout", ShowMasterShapes: true}}, mm.Layouts...)
	})
	if len(masterOf(t, saved).Layouts) != 3 || files.parts[masterOf(t, saved).Layouts[0].ID] == nil {
		t.Fatal("the layout did not come back")
	}
	if got := masterOf(t, saved).Layouts[0]; got.Name != "My layout" || len(got.Tree) == 0 {
		t.Fatalf("restored layout: %+v", got)
	}
}

func TestLayoutListRefusals(t *testing.T) {
	cases := map[string]func(m *Master){
		"new without source": func(m *Master) { m.Layouts = append(m.Layouts, Layout{ID: "x", Name: "x"}) },
		"source not found": func(m *Master) {
			m.Layouts = append(m.Layouts, Layout{ID: "x", DuplicateOf: "ppt/slideLayouts/slideLayout9.xml"})
		},
		"listed twice":        func(m *Master) { m.Layouts = append(m.Layouts, m.Layouts[0]) },
		"empty list":          func(m *Master) { m.Layouts = []Layout{} },
		"long name":           func(m *Master) { m.Layouts[0].Name = strings.Repeat("n", maxLayoutName+1) },
		"control in name":     func(m *Master) { m.Layouts = append(m.Layouts, Layout{ID: "x", DuplicateOf: lay1, Name: "a\x01b"}) },
		"restore of a layout": func(m *Master) { m.Layouts = append(m.Layouts, Layout{ID: lay2 + "x"}) },
		"too many layouts": func(m *Master) {
			for i := 0; i <= maxLayoutsPerMaster; i++ {
				m.Layouts = append(m.Layouts, Layout{ID: fmt.Sprint("n", i), DuplicateOf: lay1})
			}
		},
	}
	for name, mut := range cases {
		t.Run(name, func(t *testing.T) {
			doc := mustOpen(t, blankFiles(t).zip(t))
			dk := cloneDeck(t, doc.Deck())
			mut(masterOf(t, dk))
			if _, _, err := doc.SaveDeck(dk); err == nil {
				t.Fatal("expected an error")
			}
			// nothing was half written
			out, _, err := doc.SaveDeck(doc.Deck())
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Open(out); err != nil {
				t.Fatal(err)
			}
		})
	}
	t.Run("unknown master", func(t *testing.T) {
		doc := mustOpen(t, blankFiles(t).zip(t))
		dk := cloneDeck(t, doc.Deck())
		dk.Masters = append(dk.Masters, Master{ID: "ppt/slideMasters/slideMaster7.xml"})
		if _, _, err := doc.SaveDeck(dk); err == nil {
			t.Fatal("expected an error")
		}
	})
}

func TestReadOnlyMasterRefusesEdits(t *testing.T) {
	p := richFiles(t)
	// two layouts with the same id
	p.replace(t, mst1, `<p:sldLayoutId id="2147483650" r:id="rId3"/>`, `<p:sldLayoutId id="2147483649" r:id="rId3"/>`)
	doc := mustOpen(t, p.zip(t))
	m := masterOf(t, doc.Deck())
	if m.ReadOnly == "" || layoutOf(t, doc.Deck(), lay1).ReadOnly == "" {
		t.Fatalf("a master with a repeated id must be read-only: %q", m.ReadOnly)
	}
	dk := cloneDeck(t, doc.Deck())
	masterOf(t, dk).Layouts[0].Name = "x"
	if _, _, err := doc.SaveDeck(dk); err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Fatalf("edit of a read-only master: %v", err)
	}
	// the slides can still be edited
	dk = cloneDeck(t, doc.Deck())
	dk.Slides[0].Notes = []string{"hello"}
	if _, _, err := doc.SaveDeck(dk); err != nil {
		t.Fatal(err)
	}
	// out of range id
	p = richFiles(t)
	p.replace(t, mst1, `id="2147483650"`, `id="5"`)
	if masterOf(t, mustOpen(t, p.zip(t)).Deck()).ReadOnly == "" {
		t.Fatal("an id below 2^31 must make the master read-only")
	}
}

func TestNewLayoutIDFindsAGap(t *testing.T) {
	p := blankFiles(t)
	p.replace(t, mst1, `id="2147483649"`, `id="4294967295"`)
	doc := mustOpen(t, p.zip(t))
	files, _ := saveEdited(t, doc, func(d *Deck) {
		m := masterOf(t, *d)
		m.Layouts = append(m.Layouts, Layout{ID: "n", DuplicateOf: lay1, ShowMasterShapes: true})
	})
	ids := layoutIDsOfMaster(t, files)
	if len(ids) != 2 || ids[1] == ids[0] || ids[1] < minSldID || ids[1] > maxSldID {
		t.Fatalf("ids: %v", ids)
	}
}

func TestLayoutListProperty(t *testing.T) {
	rng := rand.New(rand.NewSource(7)) //nolint:gosec // a fixed seed makes the property test repeatable
	doc := mustOpen(t, richMasterFiles(t).zip(t))
	for step := 0; step < 40; step++ {
		dk := cloneDeck(t, doc.Deck())
		m := masterOf(t, dk)
		switch rng.Intn(4) {
		case 0:
			src := m.Layouts[rng.Intn(len(m.Layouts))]
			m.Layouts = append(m.Layouts, Layout{ID: fmt.Sprint("tmp", step), DuplicateOf: src.ID, Name: fmt.Sprint("L", step), ShowMasterShapes: true})
		case 1:
			rng.Shuffle(len(m.Layouts), func(i, j int) { m.Layouts[i], m.Layouts[j] = m.Layouts[j], m.Layouts[i] })
		case 2:
			if len(m.Layouts) > 2 {
				i := rng.Intn(len(m.Layouts))
				m.Layouts = append(m.Layouts[:i:i], m.Layouts[i+1:]...)
			}
		case 3:
			m.Layouts[rng.Intn(len(m.Layouts))].Name = fmt.Sprint("N", step)
		}
		out, saved, err := doc.SaveDeck(dk)
		if err != nil {
			if strings.Contains(err.Error(), "used by") {
				continue // a layout a slide uses
			}
			t.Fatalf("step %d: %v", step, err)
		}
		files := unzip(t, out)
		ids := layoutIDsOfMaster(t, files)
		seen := map[int64]bool{}
		for _, id := range ids {
			if seen[id] || id < minSldID || id > maxSldID {
				t.Fatalf("step %d: ids %v", step, ids)
			}
			seen[id] = true
		}
		if len(ids) != len(masterOf(t, saved).Layouts) {
			t.Fatalf("step %d: %d ids, %d layouts", step, len(ids), len(masterOf(t, saved).Layouts))
		}
		for _, l := range masterOf(t, saved).Layouts {
			if files.parts[l.ID] == nil {
				t.Fatalf("step %d: layout %s has no part", step, l.ID)
			}
		}
		if _, err := Open(out); err != nil {
			t.Fatalf("step %d: %v", step, err)
		}
	}
}

func TestUndoOfADeletedSlideAndItsLayout(t *testing.T) {
	doc := mustOpen(t, richMasterFiles(t).zip(t))
	_, saved := saveEdited(t, doc, func(d *Deck) {
		m := masterOf(t, *d)
		m.Layouts = append(m.Layouts, Layout{ID: "tmp", DuplicateOf: lay2, Name: "Mine", ShowMasterShapes: true})
		d.Slides = append(d.Slides, Slide{LayoutID: "tmp"})
	})
	withBoth := cloneDeck(t, saved)
	// delete the slide and its layout together
	_, saved = saveEdited(t, doc, func(d *Deck) {
		d.Slides = d.Slides[:len(d.Slides)-1]
		m := masterOf(t, *d)
		m.Layouts = m.Layouts[:len(m.Layouts)-1]
	})
	if len(masterOf(t, saved).Layouts) != 2 || len(saved.Slides) != 3 {
		t.Fatal("deletion failed")
	}
	// undo restores both in one save
	_, back := saveEdited(t, doc, func(d *Deck) { *d = withBoth })
	last := back.Slides[len(back.Slides)-1]
	m := masterOf(t, back)
	if len(m.Layouts) != 3 || last.LayoutID != m.Layouts[2].ID || m.Layouts[2].Name != "Mine" {
		t.Fatalf("after undo: layouts %d, slide on %q", len(m.Layouts), last.LayoutID)
	}
}

func TestNewLayoutRefusals(t *testing.T) {
	doc := mustOpen(t, richMasterFiles(t).zip(t))
	for name, l := range map[string]Layout{
		"id of a slide": {ID: "ppt/slides/slide2.xml", DuplicateOf: lay2},
	} {
		t.Run(name, func(t *testing.T) {
			dk := cloneDeck(t, doc.Deck())
			m := masterOf(t, dk)
			m.Layouts = append(m.Layouts, l)
			if _, _, err := doc.SaveDeck(dk); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
	// a copy without a name keeps its source's, and the layout list of the master stays sound
	files, saved := saveEdited(t, doc, func(d *Deck) {
		m := masterOf(t, *d)
		m.Layouts = append(m.Layouts, Layout{ID: "tmp", DuplicateOf: lay2, ShowMasterShapes: true})
	})
	if got, want := masterOf(t, saved).Layouts[2].Name, layoutOf(t, saved, lay2).Name; got != want || want == "" {
		t.Fatalf("name %q, want %q", got, want)
	}
	_ = files
}

func TestReadLimits(t *testing.T) {
	p := blankFiles(t)
	var sb strings.Builder
	for i := 0; i <= maxLayoutsDeck; i++ {
		sb.WriteString(`<p:sldLayoutId id="2147483649" r:id="rId1"/>`)
	}
	p.replace(t, mst1, `<p:sldLayoutId id="2147483649" r:id="rId1"/>`, sb.String())
	if _, err := Open(p.zip(t)); err == nil || !strings.Contains(err.Error(), "too-large") {
		t.Fatalf("too many layouts: %v", err)
	}
	p = blankFiles(t)
	sb.Reset()
	for i := 0; i <= maxMasters; i++ {
		sb.WriteString(`<p:sldMasterId id="2147483648" r:id="rId1"/>`)
	}
	p.replace(t, "ppt/presentation.xml", `<p:sldMasterId id="2147483648" r:id="rId1"/>`, sb.String())
	if _, err := Open(p.zip(t)); err == nil || !strings.Contains(err.Error(), "too-large") {
		t.Fatalf("too many masters: %v", err)
	}
}
