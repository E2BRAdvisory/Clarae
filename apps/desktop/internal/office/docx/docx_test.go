package docx

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"

	"clarae/apps/desktop/internal/office/blank"
	"clarae/apps/desktop/internal/office/opc"
)

func TestOpenBasic(t *testing.T) {
	_, res := mustOpen(t, basicDocx(t))
	if res.ReadOnly {
		t.Fatalf("read-only: %v", res.Reasons)
	}
	doc := res.Doc
	if doc.Type != NodeDoc {
		t.Fatalf("root is %q", doc.Type)
	}
	// Headings: by name, by localized name, by outline level; a style that is none stays a paragraph.
	hs := findAll(doc, NodeHeading)
	if len(hs) != 3 {
		t.Fatalf("%d headings, want 3: %s", len(hs), normalized(t, doc))
	}
	for i, want := range []struct {
		level int
		text  string
	}{{1, "Introduction"}, {2, "Localized heading"}, {3, "Outline-level heading"}} {
		if hs[i].intAttr("level", 0) != want.level || plain(hs[i]) != want.text {
			t.Errorf("heading %d = level %d %q, want %d %q", i, hs[i].intAttr("level", 0), plain(hs[i]), want.level, want.text)
		}
	}
	if hs[1].str("align") != "center" || hs[1].str("style") != "Titolo2" {
		t.Errorf("localized heading attrs: %v", hs[1].Attrs)
	}
	levels := map[string]int{}
	for _, st := range res.Styles {
		levels[st.ID] = st.Heading
	}
	if levels["Heading1"] != 1 || levels["Titolo2"] != 2 || levels["MyHead"] != 3 || levels["Title"] != 0 || levels["ListParagraph"] != 0 {
		t.Errorf("style heading levels: %v", levels)
	}

	// Run properties.
	bi := textNode(doc, "Bold italic red ")
	if bi == nil {
		t.Fatalf("no text node: %s", normalized(t, doc))
	}
	for _, m := range []string{MarkBold, MarkItalic, MarkColor, MarkFontSize, MarkFontFamily, MarkOpaque} {
		if !hasMark(bi, m) {
			t.Errorf("missing mark %s in %v", m, bi.Marks)
		}
	}
	if c, _ := findMark(bi.Marks, MarkColor); c.str("value") != "C00000" || c.str("opaque") == "" {
		t.Errorf("color mark %v (the theme color must stay reachable)", c)
	}
	if f, _ := findMark(bi.Marks, MarkFontSize); f.Attrs["value"] != 14.0 {
		t.Errorf("font size %v", f)
	}
	if f, _ := findMark(bi.Marks, MarkFontFamily); f.str("value") != "Georgia" {
		t.Errorf("font family %v", f)
	}
	sup := textNode(doc, "sup")
	for _, m := range []string{MarkUnderline, MarkStrike, MarkSup, MarkHighlight} {
		if sup == nil || !hasMark(sup, m) {
			t.Errorf("sup run misses %s: %v", m, sup)
		}
	}
	if u, _ := findMark(sup.Marks, MarkUnderline); u.str("style") != "double" {
		t.Errorf("underline %v", u)
	}
	p4 := findNode(doc, func(n *Node) bool {
		return n.Type == NodeParagraph && plain(n) == "Bold italic red supafter tabafter break"
	})
	if p4 == nil {
		t.Fatalf("no paragraph 4: %s", normalized(t, doc))
	}
	if ind, _ := p4.Attrs["indent"].(map[string]any); ind["left"] != 720 || ind["firstLine"] != 360 {
		t.Errorf("indent %v", p4.Attrs["indent"])
	}
	kinds := ""
	for _, c := range p4.Content {
		kinds += c.Type + ","
	}
	if !strings.Contains(kinds, "tab,text,hard_break,text,page_break") {
		t.Errorf("inline sequence %s", kinds)
	}
	// proofErr markers are kept opaque (merged into one atom each), spacing stays in the paragraph opaque.
	if p4.str("opaque") == "" {
		t.Error("the paragraph lost its opaque reference (spacing, rsid)")
	}

	// Links, fields, note.
	site := textNode(doc, "the site")
	lm, ok := findMark(site.Marks, MarkLink)
	if !ok || lm.str("href") != "https://example.com/a?b=1&c=2" || lm.str("opaque") == "" {
		t.Errorf("link mark %v", lm)
	}
	if lm, ok := findMark(textNode(doc, "the intro").Marks, MarkLink); !ok || lm.str("anchor") != "_Toc100000" || lm.str("href") != "" {
		t.Errorf("anchor link %v", lm)
	}
	var fields, notes int
	for _, n := range findAll(doc, NodeOpaqueIn) {
		switch n.str("kind") {
		case "field":
			fields++
			if l := n.str("label"); l != "1" && l != "3 December 2026" {
				t.Errorf("field label %q", l)
			}
		case "note":
			notes++
		}
	}
	if fields != 2 || notes != 1 {
		t.Errorf("fields %d notes %d", fields, notes)
	}

	// Lists.
	ol, bl := findAll(doc, NodeOrderedList), findAll(doc, NodeBulletList)
	if len(ol) != 2 || len(bl) != 1 {
		t.Fatalf("%d ordered (incl. nested), %d bullet lists: %s", len(ol), len(bl), normalized(t, doc))
	}
	if ol[0].str("numId") != "1" || len(ol[0].Content) != 2 || ol[1].str("format") != "lowerLetter" || ol[1].intAttr("level", 0) != 1 {
		t.Errorf("ordered lists: %v / %v", ol[0].Attrs, ol[1].Attrs)
	}
	if got := findAll(ol[0].Content[0], NodeOrderedList); len(got) != 1 || plain(got[0]) != "Nested" {
		t.Errorf("the nested list must sit in the first item")
	}
	if len(bl[0].Content) != 2 || bl[0].str("numId") != "2" {
		t.Errorf("bullet list %v", bl[0].Attrs)
	}
	if got := findAll(doc, NodeListItem); len(got) != 5 || got[0].Content[0].str("style") != "ListParagraph" {
		t.Errorf("%d list items", len(got))
	}

	// Table with a horizontal and a vertical merge.
	tbl := findAll(doc, NodeTable)
	if len(tbl) != 1 || len(tbl[0].Content) != 2 {
		t.Fatalf("tables: %s", normalized(t, doc))
	}
	r1, r2 := tbl[0].Content[0], tbl[0].Content[1]
	if len(r1.Content) != 2 || r1.Content[0].intAttr("colspan", 1) != 2 || r1.Content[1].intAttr("rowspan", 1) != 2 {
		t.Errorf("row 1: %s", normalized(t, r1))
	}
	if len(r2.Content) != 2 || plain(r2) != "AB" {
		t.Errorf("row 2 (the continuation cell is not a node): %s", normalized(t, r2))
	}

	// Content control and picture.
	if n := findNode(doc, func(n *Node) bool { return n.Type == NodeOpaqueBlock && n.str("kind") == "sdt" }); n == nil || n.str("label") != "Content control" {
		t.Errorf("sdt block: %v", n)
	}
	img := findNode(doc, func(n *Node) bool { return n.Type == NodeImage })
	if img == nil || img.str("rId") != "rId11" || img.Attrs["width"] != 100.0 || img.Attrs["height"] != 50.0 || img.str("alt") != "A red dot" {
		t.Fatalf("image: %v", img)
	}
	if len(res.Images) != 1 || res.Images[0] != (ImageInfo{RID: "rId11", ContentType: "image/png"}) {
		t.Errorf("images: %v", res.Images)
	}
	sec := res.Section
	if sec.PageW != 11906 || sec.PageH != 16838 || sec.MarginTop != 1417 || sec.MarginLeft != 1134 || sec.Columns != 1 || sec.Landscape {
		t.Errorf("section %+v", sec)
	}
}

func TestNoEditSaveKeepsEveryPart(t *testing.T) {
	data := basicDocx(t)
	s, res := mustOpen(t, data)
	out := mustSave(t, s, res.Doc)
	before, after := partsOf(t, data), partsOf(t, out)
	if len(before) != len(after) {
		t.Fatalf("%d parts before, %d after", len(before), len(after))
	}
	for name, b := range before {
		if !bytes.Equal(b, after[name]) {
			t.Errorf("part %s changed", name)
		}
	}
}

// forceRewrite makes the next Save go through the writer even for an unedited document.
func forceRewrite(s *Session) { s.baseline = nil }

func TestRewriteIsEquivalentAndKeepsUnknownContent(t *testing.T) {
	data := basicDocx(t)
	s, res := mustOpen(t, data)
	want := normalized(t, res.Doc)
	forceRewrite(s)
	out := mustSave(t, s, res.Doc)
	checkPackage(t, out)

	before, after := partsOf(t, data), partsOf(t, out)
	for name, b := range before {
		if name == "word/document.xml" {
			continue
		}
		if !bytes.Equal(b, after[name]) {
			t.Errorf("untouched part %s changed", name)
		}
	}
	_, res2 := mustOpen(t, out)
	if got := normalized(t, res2.Doc); got != want {
		t.Errorf("the model changed through a rewrite:\nwant %s\n got %s", want, got)
	}
	x := docXML(t, out)
	for _, frag := range []string{
		`mc:Ignorable="w14 wp14"`, `w14:paraId="1A2B3C4D"`, `w:rsidR="00A1B2C3"`, "<w:bookmarkStart", "<w:bookmarkEnd", "<w:proofErr",
		"<w:fldSimple", "DATE", "w:fldCharType=\"separate\"", "<w:footnoteReference", "<w:sdt>", "w:themeColor=\"accent2\"",
		"w:tooltip=\"Example\"", "<w:tblHeader/>", "<w:cantSplit/>", `w:vMerge w:val="restart"`, "<w:vMerge/>", `wp:docPr id="1"`,
		"<w:headerReference", "<w:spacing w:before=\"120\"", `<w:lang w:val="it-IT"/>`, `<w:noProof/>`, `<w:szCs w:val="28"/>`,
		`w:eastAsia="MS Mincho"`, `<w:shd w:val="clear"`, `<w:tblLook`,
	} {
		if !strings.Contains(x, frag) {
			t.Errorf("the rewritten document.xml lost %s", frag)
		}
	}
}

func reopen(t *testing.T, s *Session, doc *Node) (*Result, string) {
	t.Helper()
	out := mustSave(t, s, doc)
	checkPackage(t, out)
	_, res := mustOpen(t, out)
	return res, docXML(t, out)
}

func TestEditInsertParagraph(t *testing.T) {
	s, res := mustOpen(t, basicDocx(t))
	h := findNode(res.Doc, func(n *Node) bool { return n.Type == NodeHeading })
	for i, c := range res.Doc.Content {
		if c == h {
			res.Doc.Content = append(res.Doc.Content[:i+1], append([]*Node{para("Inserted & <escaped> text")}, res.Doc.Content[i+1:]...)...)
			break
		}
	}
	res2, x := reopen(t, s, res.Doc)
	if res2.Doc.Content[1].Type != NodeParagraph || plain(res2.Doc.Content[1]) != "Inserted & <escaped> text" {
		t.Errorf("the inserted paragraph: %s", normalized(t, res2.Doc.Content[1]))
	}
	if !strings.Contains(x, "w14:paraId=\"2B3C4D5E\"") || !strings.Contains(x, "<w:bookmarkStart") || !strings.Contains(x, "<w:sdt>") {
		t.Error("unknown content lost")
	}
}

func TestEditToggleBold(t *testing.T) {
	s, res := mustOpen(t, basicDocx(t))
	n := textNode(res.Doc, "Last paragraph")
	n.Marks = append(n.Marks, Mark{Type: MarkBold})
	res2, x := reopen(t, s, res.Doc)
	n2 := textNode(res2.Doc, "Last paragraph")
	if n2 == nil || !hasMark(n2, MarkBold) {
		t.Fatalf("bold lost: %v", n2)
	}
	if !strings.Contains(x, "<w:rPr><w:b/></w:rPr><w:t>Last paragraph</w:t>") {
		t.Errorf("run: %s", x[strings.Index(x, "Last paragraph")-60:strings.Index(x, "Last paragraph")+20])
	}
	// Turning bold off on a run whose properties are partly unknown keeps the unknown ones.
	s, res = mustOpen(t, basicDocx(t))
	n = textNode(res.Doc, "Bold italic red ")
	var ms []Mark
	for _, m := range n.Marks {
		if m.Type != MarkBold {
			ms = append(ms, m)
		}
	}
	n.Marks = ms
	_, x = reopen(t, s, res.Doc)
	if !strings.Contains(x, "<w:noProof/>") || !strings.Contains(x, `<w:lang w:val="en-GB"/>`) || !strings.Contains(x, `w:themeColor="accent2"`) {
		t.Error("unknown run properties lost when bold was turned off")
	}
	if i := strings.Index(x, "Bold italic red"); strings.Contains(x[i-400:i], "<w:b/>") {
		t.Error("bold is still written")
	}
}

func TestEditRunPropertyOrder(t *testing.T) {
	s, res := mustOpen(t, basicDocx(t))
	n := textNode(res.Doc, "Last paragraph")
	n.Marks = []Mark{
		newMark(MarkFontFamily, "value", "Arial"), newMark(MarkFontSize, "value", 10.5), newMark(MarkColor, "value", "00ff00"),
		newMark(MarkUnderline, "style", "single"), newMark(MarkItalic), newMark(MarkSub), newMark(MarkBold), newMark(MarkHighlight, "value", "cyan"),
	}
	sortMarks(n.Marks)
	_, x := reopen(t, s, res.Doc)
	want := `<w:rPr><w:rFonts w:ascii="Arial" w:hAnsi="Arial" w:cs="Arial"/><w:b/><w:i/><w:color w:val="00FF00"/><w:sz w:val="21"/><w:highlight w:val="cyan"/><w:u w:val="single"/><w:vertAlign w:val="subscript"/></w:rPr>`
	if !strings.Contains(x, want) {
		t.Errorf("rPr order (schema sequence) not respected:\n%s", x[strings.Index(x, "Last paragraph")-300:strings.Index(x, "Last paragraph")])
	}
}

func TestEditAddListItem(t *testing.T) {
	s, res := mustOpen(t, basicDocx(t))
	ol := findAll(res.Doc, NodeOrderedList)[0]
	ol.Content = append(ol.Content, &Node{Type: NodeListItem, Content: []*Node{para("Third")}})
	res2, x := reopen(t, s, res.Doc)
	ol2 := findAll(res2.Doc, NodeOrderedList)[0]
	if len(ol2.Content) != 3 || plain(ol2.Content[2]) != "Third" || ol2.str("numId") != "1" {
		t.Fatalf("list after the edit: %s", normalized(t, ol2))
	}
	if !strings.Contains(x, `<w:numPr><w:ilvl w:val="0"/><w:numId w:val="1"/></w:numPr>`) {
		t.Error("numPr missing")
	}
}

func TestEditNewListsCreateNumberingDefinitions(t *testing.T) {
	data := basicDocx(t)
	s, res := mustOpen(t, data)
	res.Doc.Content = append(res.Doc.Content,
		&Node{Type: NodeBulletList, Content: []*Node{{Type: NodeListItem, Content: []*Node{para("b1"), {Type: NodeBulletList, Content: []*Node{{Type: NodeListItem, Content: []*Node{para("b1.1")}}}}}}}},
		&Node{Type: NodeOrderedList, Content: []*Node{{Type: NodeListItem, Content: []*Node{para("o1")}}}},
		&Node{Type: NodeOrderedList, Content: []*Node{{Type: NodeListItem, Content: []*Node{para("o2")}}}},
	)
	out := mustSave(t, s, res.Doc)
	checkPackage(t, out)
	num := string(partsOf(t, out)["word/numbering.xml"])
	if !strings.Contains(num, `<w:abstractNum w:abstractNumId="0">`) || !strings.Contains(num, `<w:num w:numId="2">`) {
		t.Error("the original numbering definitions were not kept")
	}
	if !strings.Contains(num, `w:numId="3"`) || !strings.Contains(num, `w:numId="4"`) || !strings.Contains(num, `w:numId="5"`) {
		t.Errorf("new definitions: %s", num)
	}
	_, res2 := mustOpen(t, out)
	lists := res2.Doc.Content[len(res2.Doc.Content)-3:]
	if lists[0].Type != NodeBulletList || lists[1].Type != NodeOrderedList || lists[2].Type != NodeOrderedList {
		t.Fatalf("lists after reopen: %s", normalized(t, res2.Doc))
	}
	if lists[1].str("numId") == lists[2].str("numId") {
		t.Error("two new ordered lists must not share a numbering instance (they would continue each other)")
	}
	if len(findAll(lists[0], NodeBulletList)) != 2 || plain(lists[0]) != "b1b1.1" {
		t.Errorf("nested bullet list: %s", normalized(t, lists[0]))
	}
	if lists[0].str("numId") != findAll(lists[0], NodeBulletList)[1].str("numId") {
		t.Error("a nested list takes the numId of its parent")
	}
}

func TestNumberingPartIsCreatedWhenMissing(t *testing.T) {
	data, _, err := blank.Blank("textdoc")
	if err != nil {
		t.Fatal(err)
	}
	s, res := mustOpen(t, data)
	res.Doc.Content = []*Node{{Type: NodeOrderedList, Content: []*Node{{Type: NodeListItem, Content: []*Node{para("one")}}, {Type: NodeListItem, Content: []*Node{para("two")}}}}}
	out := mustSave(t, s, res.Doc)
	checkPackage(t, out)
	parts := partsOf(t, out)
	if _, ok := parts["word/numbering.xml"]; !ok {
		t.Fatal("no numbering part")
	}
	p, _ := opc.Open(out, DefaultLimits())
	if ct := p.ContentType("word/numbering.xml"); ct != ctNum {
		t.Errorf("content type %q", ct)
	}
	_, res2 := mustOpen(t, out)
	if l := res2.Doc.Content[0]; l.Type != NodeOrderedList || len(l.Content) != 2 {
		t.Errorf("reopened: %s", normalized(t, res2.Doc))
	}
}

func TestEditAddTableRow(t *testing.T) {
	data := basicDocx(t)
	s, res := mustOpen(t, data)
	tbl := findAll(res.Doc, NodeTable)[0]
	cell := func(s string) *Node { return &Node{Type: NodeTableCell, Content: []*Node{para(s)}} }
	tbl.Content = append(tbl.Content, &Node{Type: NodeTableRow, Content: []*Node{cell("C"), cell("D"), cell("E")}})
	res2, x := reopen(t, s, res.Doc)
	t2 := findAll(res2.Doc, NodeTable)[0]
	if len(t2.Content) != 3 || plain(t2.Content[2]) != "CDE" || len(t2.Content[2].Content) != 3 {
		t.Fatalf("table after the edit: %s", normalized(t, t2))
	}
	// The merged cells, the row properties and the grid survive.
	if t2.Content[0].Content[0].intAttr("colspan", 1) != 2 || t2.Content[0].Content[1].intAttr("rowspan", 1) != 2 {
		t.Errorf("merges lost: %s", normalized(t, t2.Content[0]))
	}
	if !strings.Contains(x, "<w:tblHeader/>") || strings.Count(x, "<w:gridCol") != 3 || !strings.Contains(x, `w:fill="D9D9D9"`) {
		t.Error("table properties lost")
	}
	// The vertical merge is written as it was: restart + continue.
	if strings.Count(x, "<w:vMerge/>") != 1 || strings.Count(x, `w:vMerge w:val="restart"`) != 1 {
		t.Errorf("vMerge: %d continue, %d restart", strings.Count(x, "<w:vMerge/>"), strings.Count(x, `w:vMerge w:val="restart"`))
	}
}

func TestEditTableColumnAddedGrowsTheGrid(t *testing.T) {
	s, res := mustOpen(t, basicDocx(t))
	tbl := findAll(res.Doc, NodeTable)[0]
	for _, r := range tbl.Content {
		r.Content = append(r.Content, &Node{Type: NodeTableCell, Content: []*Node{para("x")}})
	}
	res2, x := reopen(t, s, res.Doc)
	if strings.Count(x, "<w:gridCol") != 4 {
		t.Errorf("grid: %d columns", strings.Count(x, "<w:gridCol"))
	}
	if len(findAll(res2.Doc, NodeTable)[0].Content[1].Content) != 3 {
		t.Errorf("row 2: %s", normalized(t, res2.Doc))
	}
}

func TestEditNewTable(t *testing.T) {
	s, res := mustOpen(t, basicDocx(t))
	c := func(s string) *Node { return &Node{Type: NodeTableCell, Content: []*Node{para(s)}} }
	res.Doc.Content = append(res.Doc.Content, &Node{Type: NodeTable, Content: []*Node{
		{Type: NodeTableRow, Content: []*Node{c("1"), c("2")}}, {Type: NodeTableRow, Content: []*Node{c("3"), c("4")}},
	}})
	res2, x := reopen(t, s, res.Doc)
	last := res2.Doc.Content[len(res2.Doc.Content)-2] // a paragraph follows the table
	if last.Type != NodeTable || plain(last) != "1234" {
		t.Fatalf("new table: %s", normalized(t, res2.Doc))
	}
	if res2.Doc.Content[len(res2.Doc.Content)-1].Type != NodeParagraph {
		t.Error("a table at the end of the body needs a paragraph after it")
	}
	if !strings.Contains(x, "<w:tblBorders>") {
		t.Error("a new table has visible borders")
	}
}

func TestEditHeadingLevelCreatesStyle(t *testing.T) {
	s, res := mustOpen(t, basicDocx(t))
	h := findNode(res.Doc, func(n *Node) bool { return n.Type == NodeHeading })
	h.Attrs["level"] = 4.0
	res2, _ := reopen(t, s, res.Doc)
	h2 := findAll(res2.Doc, NodeHeading)[0]
	if h2.intAttr("level", 0) != 4 || h2.str("style") != "Heading4" {
		t.Errorf("heading: %v", h2.Attrs)
	}
	// The original styles are all still there.
	out := mustSave(t, s, res.Doc)
	st := string(partsOf(t, out)["word/styles.xml"])
	for _, id := range []string{"Heading1", "Titolo2", "MyHead", "Hyperlink", "Heading4"} {
		if !strings.Contains(st, `w:styleId="`+id+`"`) {
			t.Errorf("style %s missing", id)
		}
	}
	// A paragraph made from a heading drops the heading style.
	h.Type = NodeParagraph
	delete(h.Attrs, "level")
	res3, _ := reopen(t, s, res.Doc)
	if got := findNode(res3.Doc, func(n *Node) bool { return plain(n) == "Introduction" }); got == nil || got.Type != NodeParagraph || got.str("style") != "" {
		t.Errorf("demoted heading: %v", got)
	}
}

func TestEditHyperlinks(t *testing.T) {
	s, res := mustOpen(t, basicDocx(t))
	n := textNode(res.Doc, "Last paragraph")
	// Same URL as an existing relationship: reused. A new one: created. Adjacent runs share one hyperlink.
	n.Marks = []Mark{newMark(MarkLink, "href", "https://example.com/a?b=1&c=2")}
	extra := &Node{Type: NodeText, Text: " and more", Marks: []Mark{newMark(MarkLink, "href", "https://example.com/a?b=1&c=2"), {Type: MarkBold}}}
	sortMarks(extra.Marks)
	other := &Node{Type: NodeText, Text: "new target", Marks: []Mark{newMark(MarkLink, "href", "mailto:me@example.com")}}
	p := findNode(res.Doc, func(x *Node) bool { return x.Type == NodeParagraph && plain(x) == "Last paragraph" })
	p.Content = []*Node{n, extra, other}
	res2, x := reopen(t, s, res.Doc)
	if strings.Count(x, `r:id="rId10"`) != 2 { // the original link and the new one, one hyperlink for the two runs
		t.Errorf("rId10 used %d times:\n%s", strings.Count(x, `r:id="rId10"`), x)
	}
	got := textNode(res2.Doc, "new target")
	if lm, ok := findMark(got.Marks, MarkLink); !ok || lm.str("href") != "mailto:me@example.com" {
		t.Errorf("new link: %v", got.Marks)
	}
	pkg := mustSave(t, s, res.Doc)
	p2, _ := opc.Open(pkg, DefaultLimits())
	rels, _ := p2.Rels("word/document.xml")
	var ext int
	for _, r := range rels {
		if strings.HasSuffix(r.Type, "/hyperlink") {
			if r.TargetMode != "External" {
				t.Errorf("hyperlink rel %v is not external", r)
			}
			ext++
		}
	}
	if ext != 2 {
		t.Errorf("%d hyperlink relationships, want 2 (rId10 kept, mailto added)", ext)
	}
	// The original hyperlink attributes (history, tooltip) are kept.
	if !strings.Contains(x, `w:tooltip="Example"`) {
		t.Error("tooltip lost")
	}
}

func TestEditRefusesUnsafeLinksAndBadNodes(t *testing.T) {
	s, res := mustOpen(t, basicDocx(t))
	n := textNode(res.Doc, "Last paragraph")
	n.Marks = []Mark{newMark(MarkLink, "href", "JavaScript:alert(1)")}
	j, _ := json.Marshal(res.Doc)
	if _, err := s.Save(j); !errors.Is(err, ErrUnsupported) || !strings.HasPrefix(err.Error(), "unsupported:") {
		t.Errorf("javascript link: %v", err)
	}
	for name, doc := range map[string]string{
		"unknown block":   `{"type":"doc","content":[{"type":"banana"}]}`,
		"text as block":   `{"type":"doc","content":[{"type":"text","text":"x"}]}`,
		"block as inline": `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"paragraph"}]}]}`,
		"not a doc":       `{"type":"paragraph"}`,
		"not json":        `{"type":`,
		"foreign image":   `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"image","attrs":{"rId":"rId10"}}]}]}`,
		"missing image":   `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"image","attrs":{"rId":"rId999"}}]}]}`,
		"row in a doc":    `{"type":"doc","content":[{"type":"table","content":[{"type":"paragraph"}]}]}`,
		"empty table":     `{"type":"doc","content":[{"type":"table"}]}`,
		"link no target":  `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"x","marks":[{"type":"link"}]}]}]}`,
	} {
		if _, err := s.Save([]byte(doc)); err == nil || !strings.HasPrefix(err.Error(), "invalid-document:") && !strings.HasPrefix(err.Error(), "too-large:") {
			t.Errorf("%s: got %v", name, err)
		}
	}
	// A failed Save leaves the session usable and the package untouched.
	textNode(res.Doc, "Introduction").Text = "Changed"
	out := mustSave(t, s, func() *Node { n.Marks = nil; return res.Doc }())
	_, r2 := mustOpen(t, out)
	if plain(r2.Doc.Content[0]) != "Changed" {
		t.Error("the session did not survive failed saves")
	}
}

func TestHugeNestingIsRefused(t *testing.T) {
	s, _ := mustOpen(t, basicDocx(t))
	inner := &Node{Type: NodeParagraph}
	for i := 0; i < 300; i++ {
		inner = &Node{Type: NodeTable, Content: []*Node{{Type: NodeTableRow, Content: []*Node{{Type: NodeTableCell, Content: []*Node{inner}}}}}}
	}
	j, _ := json.Marshal(&Node{Type: NodeDoc, Content: []*Node{inner}})
	if _, err := s.Save(j); err == nil || !strings.HasPrefix(err.Error(), "invalid-document:") {
		t.Errorf("deep tables: %v", err)
	}
}

func TestReadOnlyTriggers(t *testing.T) {
	settings := func(inner string) tpart {
		return tpart{name: "word/settings.xml", ct: ctSettings, data: []byte(`<w:settings xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` + inner + `</w:settings>`)}
	}
	settingsRels := tpart{name: "word/_rels/document.xml.rels", data: []byte(relsHead + rel("rId3", "settings", "settings.xml", false) + "</Relationships>")}
	cases := []struct {
		name  string
		data  []byte
		want  string
		check func(t *testing.T, res *Result)
	}{
		{"insertion", simpleDocx(t, `<w:p><w:r><w:t>kept </w:t></w:r><w:ins w:id="1" w:author="Ann" w:date="2026-01-01T00:00:00Z"><w:r><w:t>added</w:t></w:r></w:ins><w:del w:id="2" w:author="Bob"><w:r><w:delText>removed</w:delText></w:r></w:del></w:p>`), ReasonRevisions,
			func(t *testing.T, res *Result) {
				a, d := textNode(res.Doc, "added"), textNode(res.Doc, "removed")
				if a == nil || !hasMark(a, MarkInsertion) || d == nil || !hasMark(d, MarkDeletion) {
					t.Fatalf("revisions are not flagged for display: %s", normalized(t, res.Doc))
				}
				if m, _ := findMark(a.Marks, MarkInsertion); m.str("author") != "Ann" {
					t.Errorf("insertion mark %v", m)
				}
			}},
		{"move", simpleDocx(t, `<w:p><w:moveFrom w:id="1" w:author="A"><w:r><w:t>m</w:t></w:r></w:moveFrom><w:moveTo w:id="2" w:author="A"><w:r><w:t>n</w:t></w:r></w:moveTo></w:p>`), ReasonRevisions, nil},
		{"formatting change", simpleDocx(t, `<w:p><w:r><w:rPr><w:b/><w:rPrChange w:id="1" w:author="A"><w:rPr/></w:rPrChange></w:rPr><w:t>x</w:t></w:r></w:p>`), ReasonRevisions, nil},
		{"trackRevisions", simpleDocx(t, `<w:p/>`, settings(`<w:trackRevisions/>`), settingsRels), ReasonRevisions, nil},
		{"protection", simpleDocx(t, `<w:p/>`, settings(`<w:documentProtection w:edit="readOnly" w:enforcement="1"/>`), settingsRels), ReasonProtected, nil},
		{"comments", simpleDocx(t, `<w:p><w:commentRangeStart w:id="0"/><w:r><w:t>x</w:t></w:r><w:commentRangeEnd w:id="0"/><w:r><w:commentReference w:id="0"/></w:r></w:p>`), ReasonComments, nil},
		{"comments part", simpleDocx(t, `<w:p/>`,
			tpart{name: "word/comments.xml", ct: ctComments, data: []byte(`<w:comments xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:comment w:id="0" w:author="A"><w:p/></w:comment></w:comments>`)},
			tpart{name: "word/_rels/document.xml.rels", data: []byte(relsHead + rel("rId5", "comments", "comments.xml", false) + "</Relationships>")}), ReasonComments, nil},
		{"signature", simpleDocx(t, `<w:p/>`, tpart{name: "_xmlsignatures/sig1.xml", data: []byte(`<Signature xmlns="http://www.w3.org/2000/09/xmldsig#"/>`)}), ReasonSigned, nil},
		{"text box", simpleDocx(t, `<w:p><w:r><mc:AlternateContent><mc:Choice Requires="wps"><w:drawing><wps:wsp><wps:txbx><w:txbxContent><w:p><w:r><w:t>boxed</w:t></w:r></w:p></w:txbxContent></wps:txbx></wps:wsp></w:drawing></mc:Choice><mc:Fallback><w:pict><v:shape><v:textbox><w:txbxContent><w:p/></w:txbxContent></v:textbox></v:shape></w:pict></mc:Fallback></mc:AlternateContent></w:r></w:p>`), ReasonTextBox, nil},
		{"equation", simpleDocx(t, `<w:p><m:oMath><m:r><m:t>x</m:t></m:r></m:oMath></w:p>`), ReasonEquation, nil},
		{"columns", simpleDocx(t, `<w:p/><w:sectPr><w:cols w:num="2" w:space="708"/></w:sectPr>`), ReasonColumns, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, res := mustOpen(t, c.data)
			if !res.ReadOnly || res.Reason != c.want || len(res.Reasons) == 0 || res.Reasons[0] != c.want {
				t.Fatalf("readOnly=%v reasons=%v, want %s", res.ReadOnly, res.Reasons, c.want)
			}
			if res.Doc == nil || len(res.Doc.Content) == 0 {
				t.Error("a read-only document must still be shown")
			}
			if c.check != nil {
				c.check(t, res)
			}
			j, _ := json.Marshal(res.Doc)
			if _, err := s.Save(j); !errors.Is(err, ErrReadOnly) || !strings.HasPrefix(err.Error(), "read-only:") {
				t.Errorf("Save: %v", err)
			}
			if _, err := s.AddImage(tinyPNG(t, 1, 1), "image/png"); !errors.Is(err, ErrReadOnly) {
				t.Errorf("AddImage: %v", err)
			}
		})
	}
	// A document with none of them is editable: revisions off, columns 1, protection not enforced.
	_, res := mustOpen(t, simpleDocx(t, `<w:p/><w:sectPr><w:cols w:num="1"/></w:sectPr>`, settings(`<w:trackRevisions w:val="0"/><w:documentProtection w:enforcement="0"/>`), settingsRels))
	if res.ReadOnly {
		t.Errorf("read-only for %v", res.Reasons)
	}
}

func TestFieldSpanningParagraphsIsKeptWhole(t *testing.T) {
	body := `<w:p><w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText> TOC \o "1-3" </w:instrText></w:r><w:r><w:fldChar w:fldCharType="separate"/></w:r><w:r><w:t>Chapter 1</w:t></w:r></w:p><w:p><w:r><w:t>Chapter 2</w:t></w:r></w:p><w:p><w:r><w:fldChar w:fldCharType="end"/></w:r></w:p><w:p><w:r><w:t>after</w:t></w:r></w:p>`
	s, res := mustOpen(t, simpleDocx(t, body))
	if len(res.Doc.Content) != 2 || res.Doc.Content[0].Type != NodeOpaqueBlock || res.Doc.Content[0].str("kind") != "field" || plain(res.Doc.Content[1]) != "after" {
		t.Fatalf("TOC: %s", normalized(t, res.Doc))
	}
	forceRewrite(s)
	_, x := reopen(t, s, res.Doc)
	if strings.Count(x, "<w:p>") != 4 || !strings.Contains(x, "TOC") {
		t.Errorf("TOC paragraphs: %s", x)
	}
}

func TestOpaqueNodesAreNotDuplicated(t *testing.T) {
	// Splitting a paragraph in ProseMirror copies its attrs: the bookmark atom must not be written twice,
	// the paragraph properties may be, without the section break.
	body := `<w:p w14:paraId="AAAA" xmlns:w14="http://schemas.microsoft.com/office/word/2010/wordml"><w:pPr><w:keepNext/><w:sectPr><w:pgSz w:w="1" w:h="2"/></w:sectPr></w:pPr><w:bookmarkStart w:id="7" w:name="bm"/><w:r><w:t>ab</w:t></w:r></w:p>`
	s, res := mustOpen(t, simpleDocx(t, body))
	p := res.Doc.Content[0]
	p2 := &Node{Type: NodeParagraph, Attrs: map[string]any{"opaque": p.str("opaque")}, Content: []*Node{{Type: NodeText, Text: "b"}}}
	p.Content[1].Text = "a"
	res.Doc.Content = append(res.Doc.Content, p2)
	_, x := reopen(t, s, res.Doc)
	if strings.Count(x, "<w:bookmarkStart") != 1 || strings.Count(x, "<w:keepNext/>") != 2 || strings.Count(x, "<w:sectPr>")+strings.Count(x, "<w:sectPr ") != 1 || strings.Count(x, "AAAA") != 1 {
		t.Errorf("duplicate handling:\n%s", x)
	}
}

func TestPrefixAndDefaultNamespace(t *testing.T) {
	data := buildDocx(t, pkgRels,
		tpart{name: "word/document.xml", data: td(t, "libre_prefix.document.xml"), ct: ctDoc},
		tpart{name: "word/_rels/document.xml.rels", data: []byte(relsHead + rel("rId10", "hyperlink", "https://example.org/", true) + "</Relationships>")})
	s, res := mustOpen(t, data)
	if h := res.Doc.Content[0]; h.Type != NodeHeading || h.intAttr("level", 0) != 1 {
		t.Errorf("heading: %s", normalized(t, res.Doc))
	}
	if !hasMark(textNode(res.Doc, "bold"), MarkBold) {
		t.Error("bold")
	}
	if lm, _ := findMark(textNode(res.Doc, "link").Marks, MarkLink); lm.str("href") != "https://example.org/" {
		t.Errorf("link %v", lm)
	}
	res.Doc.Content = append(res.Doc.Content, para("new <p>"))
	n := textNode(res.Doc, "new <p>")
	n.Marks = []Mark{{Type: MarkItalic}}
	res2, x := reopen(t, s, res.Doc)
	if !strings.Contains(x, "<x:document") || !strings.Contains(x, "<x:i/>") || strings.Contains(x, "<w:") {
		t.Errorf("the part's own prefix must be used:\n%s", x)
	}
	if !hasMark(textNode(res2.Doc, "new <p>"), MarkItalic) {
		t.Error("italic lost")
	}
	if res2.Section.PageW != 12240 || res2.Section.MarginTop != 1134 {
		t.Errorf("section %+v", res2.Section)
	}
}

func TestImages(t *testing.T) {
	data := basicDocx(t)
	s, res := mustOpen(t, data)
	b, ct, err := s.ReadImage("rId11")
	if err != nil || ct != "image/png" || !bytes.HasPrefix(b, []byte("\x89PNG")) {
		t.Fatalf("ReadImage: %v %q", err, ct)
	}
	for _, id := range []string{"rId10", "rId1", "nope", ""} {
		if _, _, err := s.ReadImage(id); err == nil {
			t.Errorf("ReadImage(%q) must fail", id)
		}
	}
	// Resize and re-describe the original picture: its drawing is patched, not rebuilt.
	img := findNode(res.Doc, func(n *Node) bool { return n.Type == NodeImage })
	img.Attrs["width"], img.Attrs["height"], img.Attrs["alt"] = 200.0, 100.0, "Resized"
	// A new picture.
	added, err := s.AddImage(tinyPNG(t, 40, 20), "image/png")
	if err != nil || added.RID == "" || added.Width != 30 || added.Height != 15 {
		t.Fatalf("AddImage: %+v %v", added, err)
	}
	res.Doc.Content = append(res.Doc.Content, &Node{Type: NodeParagraph, Content: []*Node{
		{Type: NodeImage, Attrs: map[string]any{"rId": added.RID, "width": added.Width, "height": added.Height, "alt": "new one"}},
	}})
	// One that is never used: Save drops it.
	unused, err := s.AddImage(tinyPNG(t, 2, 2), "image/png")
	if err != nil {
		t.Fatal(err)
	}
	res2, x := reopen(t, s, res.Doc)
	imgs := findAll(res2.Doc, NodeImage)
	if len(imgs) != 2 || imgs[0].Attrs["width"] != 200.0 || imgs[0].str("alt") != "Resized" || imgs[1].str("alt") != "new one" {
		t.Fatalf("images after reopen: %v", imgs)
	}
	if !strings.Contains(x, `cx="2540000" cy="1270000"`) || !strings.Contains(x, `name="Picture 1"`) || !strings.Contains(x, "<a:stretch>") {
		t.Errorf("patched drawing: %s", x)
	}
	if strings.Count(x, "<wp:docPr id=") != 2 || strings.Count(x, `wp:docPr id="1"`) != 1 {
		t.Error("docPr ids must be unique")
	}
	out := mustSave(t, s, res.Doc)
	parts := partsOf(t, out)
	media := 0
	for n := range parts {
		if strings.HasPrefix(n, "word/media/") {
			media++
		}
	}
	if media != 2 {
		t.Errorf("%d media parts, want 2 (the original and the used one)", media)
	}
	if _, _, err := s.ReadImage(unused.RID); err == nil {
		t.Error("the unused picture is still there")
	}
	// Hostile pictures.
	if _, err := s.AddImage([]byte("not a png"), "image/png"); err == nil {
		t.Error("garbage accepted as PNG")
	}
	if _, err := s.AddImage(tinyPNG(t, 1, 1), "image/svg+xml"); !errors.Is(err, ErrUnsupported) {
		t.Errorf("svg: %v", err)
	}
	if _, err := s.AddImage(nil, "image/png"); err == nil {
		t.Error("empty picture accepted")
	}
}

func TestLinkedAndShapeDrawingsStayOpaque(t *testing.T) {
	body := `<w:p><w:r><w:drawing><wp:inline xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture"><wp:extent cx="10" cy="10"/><a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture"><pic:pic><pic:blipFill><a:blip r:link="rId9"/></pic:blipFill></pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing></w:r><w:r><w:drawing><wp:anchor xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/chart"/></a:graphic></wp:anchor></w:drawing></w:r></w:p>`
	s, res := mustOpen(t, simpleDocx(t, body, tpart{name: "word/_rels/document.xml.rels", data: []byte(relsHead + rel("rId9", "image", "file:///etc/passwd", true) + "</Relationships>")}))
	if len(findAll(res.Doc, NodeImage)) != 0 || len(findAll(res.Doc, NodeOpaqueIn)) != 2 {
		t.Fatalf("drawings: %s", normalized(t, res.Doc))
	}
	if len(res.Images) != 0 {
		t.Errorf("a linked picture must never be listed for loading: %v", res.Images)
	}
	forceRewrite(s)
	_, x := reopen(t, s, res.Doc)
	if !strings.Contains(x, `r:link="rId9"`) || !strings.Contains(x, "drawingml/2006/chart") {
		t.Error("drawings lost")
	}
}

func TestHostileInput(t *testing.T) {
	good := basicDocx(t)
	cases := map[string][]byte{
		"not a zip":      []byte("PK nothing"),
		"empty":          nil,
		"no body":        buildDocx(t, pkgRels, tpart{name: "word/document.xml", ct: ctDoc, data: []byte(`<w:document xmlns:w="` + nsW + `"/>`)}),
		"wrong root":     buildDocx(t, pkgRels, tpart{name: "word/document.xml", ct: ctDoc, data: []byte(`<foo/>`)}),
		"not xml":        buildDocx(t, pkgRels, tpart{name: "word/document.xml", ct: ctDoc, data: []byte(`\x00\x01 binary`)}),
		"mismatch":       buildDocx(t, pkgRels, tpart{name: "word/document.xml", ct: ctDoc, data: []byte(`<w:document xmlns:w="` + nsW + `"><w:body></w:document>`)}),
		"entity":         buildDocx(t, pkgRels, tpart{name: "word/document.xml", ct: ctDoc, data: []byte(`<w:document xmlns:w="` + nsW + `"><w:body><w:p><w:r><w:t>&xxe;</w:t></w:r></w:p></w:body></w:document>`)}),
		"doctype":        buildDocx(t, pkgRels, tpart{name: "word/document.xml", ct: ctDoc, data: []byte(`<!DOCTYPE d [<!ENTITY x SYSTEM "file:///etc/passwd">]><w:document xmlns:w="` + nsW + `"><w:body><w:p><w:r><w:t>&x;</w:t></w:r></w:p></w:body></w:document>`)}),
		"not a word doc": buildDocx(t, pkgRels, tpart{name: "word/document.xml", ct: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml", data: []byte(`<w:document xmlns:w="` + nsW + `"><w:body/></w:document>`)}),
		"deep": buildDocx(t, pkgRels, tpart{name: "word/document.xml", ct: ctDoc, data: []byte(`<w:document xmlns:w="` + nsW + `"><w:body>` +
			strings.Repeat("<w:tbl>", 1000) + strings.Repeat("</w:tbl>", 1000) + `</w:body></w:document>`)}),
		"no main rel": buildDocx(t, tpart{name: "_rels/.rels", data: []byte(relsHead + "</Relationships>")}, tpart{name: "word/document.xml", ct: ctDoc, data: []byte("<x/>")}),
		"strict": buildDocx(t, tpart{name: "_rels/.rels", data: []byte(relsHead + `<Relationship Id="rId1" Type="http://purl.oclc.org/ooxml/officeDocument/relationships/officeDocument" Target="word/document.xml"/></Relationships>`)},
			tpart{name: "word/document.xml", ct: ctDoc, data: []byte(`<w:document xmlns:w="http://purl.oclc.org/ooxml/wordprocessingml/main"><w:body/></w:document>`)}),
	}
	for name, data := range cases {
		_, _, err := Open(data, DefaultLimits())
		if err == nil {
			t.Errorf("%s: no error", name)
			continue
		}
		if err != nil && !hasCode(err) {
			t.Errorf("%s: error without a stable prefix: %v", name, err)
		}
	}
	if _, _, err := Open(cases["strict"], DefaultLimits()); !errors.Is(err, ErrUnsupported) {
		t.Errorf("strict: %v", err)
	}
	// The part cap of the archive.
	if _, _, err := Open(good, opc.Limits{MaxPartSize: 100}); !errors.Is(err, ErrTooLarge) {
		t.Errorf("part cap: %v", err)
	}
	// Too many nodes.
	if _, err := parseXML([]byte("<a>"+strings.Repeat("<b/>", 50)+"</a>"), 10); !errors.Is(err, ErrTooLarge) {
		t.Errorf("node cap: %v", err)
	}
}

func TestSessionLifecycle(t *testing.T) {
	s, res := mustOpen(t, basicDocx(t))
	if s.Kind() != KindTextDoc {
		t.Errorf("kind %q", s.Kind())
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	j, _ := json.Marshal(res.Doc)
	if _, err := s.Save(j); err == nil {
		t.Error("Save after Close")
	}
	if _, _, err := s.ReadImage("rId11"); err == nil {
		t.Error("ReadImage after Close")
	}
	if _, err := s.AddImage(tinyPNG(t, 1, 1), "image/png"); err == nil {
		t.Error("AddImage after Close")
	}
}

func TestSaveTwiceKeepsEditing(t *testing.T) {
	s, res := mustOpen(t, basicDocx(t))
	res.Doc.Content = append(res.Doc.Content, para("one"))
	out1 := mustSave(t, s, res.Doc)
	res.Doc.Content = append(res.Doc.Content, para("two"))
	out2 := mustSave(t, s, res.Doc)
	checkPackage(t, out2)
	_, r1 := mustOpen(t, out1)
	_, r2 := mustOpen(t, out2)
	if len(r2.Doc.Content) != len(r1.Doc.Content)+1 || plain(r2.Doc.Content[len(r2.Doc.Content)-1]) != "two" {
		t.Error("the second save lost the first edit or the second")
	}
	// An unchanged document after a save returns the saved package.
	out3 := mustSave(t, s, res.Doc)
	if !bytes.Equal(partsOf(t, out2)["word/document.xml"], partsOf(t, out3)["word/document.xml"]) {
		t.Error("an unchanged Save rewrote the document")
	}
}

func TestHeadingNames(t *testing.T) {
	for name, want := range map[string]int{
		"heading 1": 1, "Heading 6": 6, "Titolo 2": 2, "Überschrift 3": 3, "titre 4": 4, "Encabezado 5": 5,
		"Heading7": 0, "Heading 0": 0, "Title": 0, "Normal": 0, "": 0, "heading": 0, "my heading 2": 0, "заголовок 1": 1,
	} {
		if got := headingFromName(name); got != want {
			t.Errorf("headingFromName(%q) = %d, want %d", name, got, want)
		}
	}
}

func TestParseXMLRoundTrip(t *testing.T) {
	in := `<a:r xmlns:a="urn:a" xmlns="urn:d" x="1"><b:c xmlns:b="urn:b" b:k="v &amp; &quot;w&quot; &lt;"><d>t &amp; &lt;&gt; ü</d></b:c><e/></a:r>`
	n, err := parseXML([]byte(in), 100)
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	n.writeTo(&b)
	n2, err := parseXML(b.Bytes(), 100)
	if err != nil {
		t.Fatalf("%v: %s", err, b.String())
	}
	var b2 bytes.Buffer
	n2.writeTo(&b2)
	if b.String() != b2.String() {
		t.Errorf("not stable:\n%s\n%s", b.String(), b2.String())
	}
	if c := n.child("urn:b", "c"); c == nil || c.NS != "urn:b" || c.Kids[0].NS != "urn:d" {
		t.Errorf("namespaces resolved wrong: %+v", n)
	}
	if v, _ := n.child("urn:b", "c").attr("urn:b", "k"); v != "v & \"w\" <" {
		t.Errorf("attribute value %q", v)
	}
}

// ProseMirror's toJSON writes every attribute, nulls and defaults included, and orders marks by its
// own schema: a document the user did not touch must still be recognised as unchanged.
func TestUntouchedDocumentWithProseMirrorStyleJSONKeepsDocumentXML(t *testing.T) {
	data := basicDocx(t)
	s, res := mustOpen(t, data)
	walkNodes(res.Doc, func(n *Node) {
		if n.Type == NodeTableCell {
			n.set("colspan", n.intAttr("colspan", 1))
			n.set("rowspan", n.intAttr("rowspan", 1))
			n.set("colwidth", nil)
		}
		if n.Type == NodeParagraph || n.Type == NodeHeading {
			if n.str("align") == "" {
				n.set("align", nil)
			}
		}
		for i, j := 0, len(n.Marks)-1; i < j; i, j = i+1, j-1 {
			n.Marks[i], n.Marks[j] = n.Marks[j], n.Marks[i]
		}
	})
	out := mustSave(t, s, res.Doc)
	if !bytes.Equal(partsOf(t, data)["word/document.xml"], partsOf(t, out)["word/document.xml"]) {
		t.Error("an untouched document was rewritten")
	}
}

func TestVerticalMergeContinuationWithTextIsNotDropped(t *testing.T) {
	cell := func(inner, pr string) string {
		return `<w:tc><w:tcPr><w:tcW w:w="2000" w:type="dxa"/>` + pr + `</w:tcPr>` + inner + `</w:tc>`
	}
	body := `<w:tbl><w:tblPr/><w:tblGrid><w:gridCol w:w="2000"/></w:tblGrid><w:tr>` + cell(`<w:p><w:r><w:t>top</w:t></w:r></w:p>`, `<w:vMerge w:val="restart"/>`) +
		`</w:tr><w:tr>` + cell(`<w:p><w:r><w:t>hidden but real</w:t></w:r></w:p>`, `<w:vMerge/>`) + `</w:tr></w:tbl><w:p/>`
	_, res := mustOpen(t, simpleDocx(t, body))
	if got := plain(res.Doc); got != "tophidden but real" {
		t.Errorf("text %q: the content of a continuation cell was lost", got)
	}
}

func TestUnknownStyleIsNotWritten(t *testing.T) {
	s, res := mustOpen(t, basicDocx(t))
	p := findNode(res.Doc, func(n *Node) bool { return n.Type == NodeParagraph && plain(n) == "Last paragraph" })
	p.set("style", "NoSuchStyle")
	_, x := reopen(t, s, res.Doc)
	if strings.Contains(x, "NoSuchStyle") {
		t.Error("a reference to an undefined style was written")
	}
}

// The example of schema.md is what the engine accepts.
func TestSchemaExampleIsAccepted(t *testing.T) {
	md, err := os.ReadFile("schema.md")
	if err != nil {
		t.Fatal(err)
	}
	s := string(md)
	i := strings.Index(s, "```json\n")
	j := strings.Index(s[i+8:], "```")
	if i < 0 || j < 0 {
		t.Fatal("no JSON example in schema.md")
	}
	example := s[i+8 : i+8+j]
	sess, _ := mustOpen(t, basicDocx(t))
	out, err := sess.Save([]byte(example))
	if err != nil {
		t.Fatalf("the example of schema.md is refused: %v", err)
	}
	checkPackage(t, out)
	_, res := mustOpen(t, out)
	if len(res.Doc.Content) != 5 || res.Doc.Content[0].Type != NodeHeading || len(findAll(res.Doc, NodeImage)) != 1 || len(findAll(res.Doc, NodeTableCell)) != 4 {
		t.Errorf("the example reopens as %s", normalized(t, res.Doc))
	}
}

func hasCode(err error) bool {
	for _, c := range []string{"invalid-document:", "unsupported:", "too-large:", "read-only:"} {
		if strings.HasPrefix(err.Error(), c) {
			return true
		}
	}
	return false
}

func TestConcurrentUse(t *testing.T) {
	data := basicDocx(t)
	s, res := mustOpen(t, data)
	j, _ := json.Marshal(res.Doc)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			switch i % 4 {
			case 0:
				_, _ = s.Save(j)
			case 1:
				_, _, _ = s.ReadImage("rId11")
			case 2:
				_, _ = s.AddImage(tinyPNG(t, 2, 2), "image/png")
			case 3:
				if i == 3 {
					_ = s.Close()
				}
			}
		}(i)
	}
	wg.Wait()
}

func TestAddedImageKeepsTheDefaultContentTypeOfOtherParts(t *testing.T) {
	// A package whose Default for "png" says image/x-special: adding a PNG must not retype the others.
	ct := `<?xml version="1.0"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="png" ContentType="image/x-special"/><Override PartName="/word/document.xml" ContentType="` + ctDoc + `"/></Types>`
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for n, c := range map[string]string{
		"[Content_Types].xml": ct, "_rels/.rels": relsHead + rel("rId1", "officeDocument", "word/document.xml", false) + "</Relationships>",
		"word/document.xml":            `<w:document xmlns:w="` + nsW + `"><w:body><w:p/></w:body></w:document>`,
		"word/_rels/document.xml.rels": relsHead + "</Relationships>", "word/media/old.png": "old",
	} {
		w, _ := zw.Create(n)
		_, _ = w.Write([]byte(c))
	}
	_ = zw.Close()
	s, _ := mustOpen(t, buf.Bytes())
	if _, err := s.AddImage(tinyPNG(t, 2, 2), "image/png"); err != nil {
		t.Fatal(err)
	}
	p, err := opc.Open(mustSaveDoc(t, s), DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if got := p.ContentType("word/media/old.png"); got != "image/x-special" {
		t.Errorf("an existing part was retyped to %q", got)
	}
}

func mustSaveDoc(t *testing.T, s *Session) []byte {
	t.Helper()
	// An unchanged document returns the package as it is now, with the added picture in it.
	j := s.baseline
	out, err := s.Save(j)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestEvilArchiveNames(t *testing.T) {
	for _, name := range []string{"../evil.xml", "/abs.xml", "word/../../x", "a\\b.xml"} {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		w, _ := zw.Create("[Content_Types].xml")
		_, _ = w.Write([]byte(`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`))
		w, _ = zw.Create(name)
		_, _ = w.Write([]byte("x"))
		_ = zw.Close()
		if _, _, err := Open(buf.Bytes(), DefaultLimits()); err == nil || !strings.HasPrefix(err.Error(), "invalid-document:") {
			t.Errorf("%q: %v", name, err)
		}
	}
}
