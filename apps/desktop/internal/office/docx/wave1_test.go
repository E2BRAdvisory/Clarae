package docx

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// Wave 1 of the document editor: paragraph properties, language, fields, styles, headers and
// footers, table widths and header rows, picture size and description, editable copy.

// beforeProps is the text before the first "props".
func beforeProps(x string) string {
	b, _, _ := strings.Cut(x, "props")
	return b
}

func save(t *testing.T, s *Session, doc *Node) (*Result, string) {
	t.Helper()
	out := mustSave(t, s, doc)
	checkPackage(t, out)
	_, res := mustOpen(t, out)
	return res, docXML(t, out)
}

func paraOf(doc *Node, text string) *Node {
	return findNode(doc, func(n *Node) bool {
		return (n.Type == NodeParagraph || n.Type == NodeHeading) && plain(n) == text
	})
}

const propsBody = `<w:p><w:pPr><w:keepNext/><w:keepLines/><w:pageBreakBefore/><w:pBdr><w:top w:val="single" w:sz="4" w:space="1" w:color="ff0000"/><w:bottom w:val="double" w:sz="6" w:space="2" w:color="auto"/></w:pBdr><w:shd w:val="clear" w:color="auto" w:fill="ffff00"/><w:tabs><w:tab w:val="center" w:pos="4680"/><w:tab w:val="right" w:leader="dot" w:pos="9360"/></w:tabs><w:spacing w:before="120" w:after="240" w:line="360" w:lineRule="auto"/><w:ind w:left="720"/><w:jc w:val="center"/></w:pPr><w:r><w:t>props</w:t></w:r></w:p>` +
	`<w:p><w:pPr><w:spacing w:before="100" w:beforeAutospacing="1"/><w:tabs><w:tab w:val="num" w:pos="100"/></w:tabs><w:keepNext w:val="0"/></w:pPr><w:r><w:t>unmodelled</w:t></w:r></w:p>`

func TestParagraphPropertiesAreModelled(t *testing.T) {
	data := simpleDocx(t, propsBody)
	s, res := mustOpen(t, data)
	p := paraOf(res.Doc, "props")
	if p == nil {
		t.Fatal(normalized(t, res.Doc))
	}
	b, _ := json.Marshal(p.Attrs)
	for _, want := range []string{
		`"keepNext":true`, `"keepLines":true`, `"pageBreakBefore":true`,
		`"spacing":{"after":240,"before":120,"line":360,"lineRule":"auto"}`,
		`"tabs":[{"align":"center","pos":4680},{"align":"right","leader":"dot","pos":9360}]`,
		`"borders":{"bottom":{"color":"auto","size":6,"space":2,"style":"double"},"top":{"color":"FF0000","size":4,"space":1,"style":"single"}}`,
		`"shading":{"color":"auto","fill":"FFFF00","pattern":"clear"}`,
	} {
		if !strings.Contains(string(b), want) {
			t.Errorf("attrs %s lack %s", b, want)
		}
	}
	if p.str("opaque") != "" {
		t.Errorf("everything of this paragraph is modelled, yet it has an opaque reference: %s", b)
	}
	// What the model cannot hold stays opaque, with no modelled attribute for it.
	u := paraOf(res.Doc, "unmodelled")
	for _, k := range []string{"spacing", "tabs", "keepNext"} {
		if _, has := u.Attrs[k]; has {
			t.Errorf("%s of the unmodelled paragraph must stay opaque: %v", k, u.Attrs)
		}
	}
	if u.str("opaque") == "" {
		t.Error("the unmodelled properties were dropped")
	}
	// An untouched document keeps its XML; a rewrite keeps every property.
	if out := mustSave(t, s, res.Doc); !bytes.Equal(out, data) {
		t.Error("an untouched document changed")
	}
	forceRewrite(s)
	_, x := save(t, s, res.Doc)
	for _, want := range []string{
		`<w:keepNext/><w:keepLines/><w:pageBreakBefore/><w:pBdr><w:top w:val="single" w:sz="4" w:space="1" w:color="FF0000"/><w:bottom w:val="double" w:sz="6" w:space="2" w:color="auto"/></w:pBdr><w:shd w:val="clear" w:color="auto" w:fill="FFFF00"/><w:tabs><w:tab w:val="center" w:pos="4680"/><w:tab w:val="right" w:leader="dot" w:pos="9360"/></w:tabs><w:spacing w:before="120" w:after="240" w:line="360" w:lineRule="auto"/><w:ind w:left="720"/><w:jc w:val="center"/>`,
		`<w:keepNext w:val="0"/><w:tabs><w:tab w:val="num" w:pos="100"/></w:tabs><w:spacing w:before="100" w:beforeAutospacing="1"/>`,
	} {
		if !strings.Contains(x, want) {
			t.Errorf("rewrite lost or reordered %s in:\n%s", want, x)
		}
	}
}

func TestParagraphPropertiesAreWritten(t *testing.T) {
	s, res := mustOpen(t, simpleDocx(t, propsBody))
	p := paraOf(res.Doc, "props")
	p.Attrs["spacing"] = map[string]any{"before": 0.0, "after": 60.0, "line": 480.0, "lineRule": "atLeast"}
	p.Attrs["keepNext"] = false
	p.Attrs["tabs"] = []any{map[string]any{"pos": 1000.0, "align": "decimal", "leader": "underscore"}}
	delete(p.Attrs, "borders")
	p.Attrs["shading"] = map[string]any{"pattern": "solid", "fill": "00ff00"}
	res2, x := save(t, s, res.Doc)
	for _, want := range []string{
		`<w:keepLines/><w:pageBreakBefore/><w:shd w:val="solid" w:fill="00FF00"/><w:tabs><w:tab w:val="decimal" w:leader="underscore" w:pos="1000"/></w:tabs><w:spacing w:before="0" w:after="60" w:line="480" w:lineRule="atLeast"/>`,
	} {
		if !strings.Contains(x, want) {
			t.Errorf("missing %s in:\n%s", want, x)
		}
	}
	if strings.Contains(x, "w:pBdr") || strings.Contains(beforeProps(x), "keepNext/") {
		t.Errorf("a removed property is still written:\n%s", x)
	}
	q := paraOf(res2.Doc, "props")
	if q.Attrs["spacing"].(map[string]any)["lineRule"] != "atLeast" {
		t.Errorf("reopened attrs %v", q.Attrs)
	}
	// Nulls and false flags of a ProseMirror toJSON mean "absent".
	s3, r3 := mustOpen(t, simpleDocx(t, propsBody))
	walkNodes(r3.Doc, func(n *Node) {
		if n.Type == NodeParagraph && n.str("opaque") == "" && plain(n) != "unmodelled" {
			n.set("opaque", nil)
		}
		if n.Type == NodeParagraph && plain(n) == "unmodelled" {
			n.set("keepLines", false)
			n.set("pageBreakBefore", false)
			n.set("tabs", []any{})
			n.set("borders", nil)
			n.set("indent", map[string]any{})
		}
	})
	data := simpleDocx(t, propsBody)
	if out := mustSave(t, s3, r3.Doc); !bytes.Equal(out, data) {
		t.Error("default values of ProseMirror made an untouched document change")
	}
}

func TestLangAndFontFamilyMarks(t *testing.T) {
	body := `<w:p><w:r><w:rPr><w:rFonts w:ascii="Arial" w:hAnsi="Arial"/><w:lang w:val="it-IT"/></w:rPr><w:t>plain</w:t></w:r><w:r><w:rPr><w:lang w:val="en-GB" w:eastAsia="ja-JP"/></w:rPr><w:t>extra</w:t></w:r></w:p>`
	data := simpleDocx(t, body)
	s, res := mustOpen(t, data)
	a, b := textNode(res.Doc, "plain"), textNode(res.Doc, "extra")
	if m, ok := findMark(a.Marks, MarkLang); !ok || m.str("value") != "it-IT" || m.str("opaque") != "" {
		t.Errorf("lang mark %v", a.Marks)
	}
	if m, ok := findMark(b.Marks, MarkLang); !ok || m.str("value") != "en-GB" || m.str("opaque") == "" {
		t.Errorf("the eastAsia attribute must stay reachable: %v", b.Marks)
	}
	if out := mustSave(t, s, res.Doc); !bytes.Equal(out, data) {
		t.Error("untouched document changed")
	}
	forceRewrite(s)
	_, x := save(t, s, res.Doc)
	if !strings.Contains(x, `<w:lang w:val="it-IT"/>`) || !strings.Contains(x, `w:eastAsia="ja-JP"`) {
		t.Errorf("lang not kept:\n%s", x)
	}
	// New marks: a language and a font, with the right order inside rPr.
	b.Marks = []Mark{newMark(MarkFontFamily, "value", "Georgia"), newMark(MarkLang, "value", "fr-FR")}
	_, x = save(t, s, res.Doc)
	if !strings.Contains(x, `<w:rPr><w:rFonts w:ascii="Georgia" w:hAnsi="Georgia" w:cs="Georgia"/><w:lang w:val="fr-FR"/></w:rPr><w:t>extra</w:t>`) {
		t.Errorf("new font and language:\n%s", x)
	}
}

func fieldDoc(t testing.TB) []byte {
	body := `<w:p><w:r><w:t xml:space="preserve">Page </w:t></w:r><w:r><w:rPr><w:b/></w:rPr><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:rPr><w:b/></w:rPr><w:instrText xml:space="preserve"> PAGE \* MERGEFORMAT </w:instrText></w:r><w:r><w:fldChar w:fldCharType="separate"/></w:r><w:r><w:rPr><w:b/></w:rPr><w:t>2</w:t></w:r><w:r><w:fldChar w:fldCharType="end"/></w:r>` +
		`<w:r><w:t xml:space="preserve"> of </w:t></w:r><w:fldSimple w:instr=" NUMPAGES "><w:r><w:t>9</w:t></w:r></w:fldSimple>` +
		`<w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText> INCLUDETEXT "c:\\x.docx" </w:instrText></w:r><w:r><w:fldChar w:fldCharType="separate"/></w:r><w:r><w:t>inc</w:t></w:r><w:r><w:fldChar w:fldCharType="end"/></w:r></w:p>`
	return simpleDocx(t, body)
}

func TestPageFieldsAreModelled(t *testing.T) {
	data := fieldDoc(t)
	s, res := mustOpen(t, data)
	fs := findAll(res.Doc, NodeField)
	if len(fs) != 2 {
		t.Fatalf("fields: %s", normalized(t, res.Doc))
	}
	if fs[0].str("instr") != "PAGE \\* MERGEFORMAT" || fs[0].str("result") != "2" || !hasMark(fs[0], MarkBold) {
		t.Errorf("PAGE field %v %v", fs[0].Attrs, fs[0].Marks)
	}
	if fs[1].str("instr") != "NUMPAGES" || fs[1].str("result") != "9" {
		t.Errorf("NUMPAGES field %v", fs[1].Attrs)
	}
	// INCLUDETEXT is never modelled.
	var op *Node
	for _, n := range findAll(res.Doc, NodeOpaqueIn) {
		if n.str("kind") == "field" {
			op = n
		}
	}
	if op == nil || op.str("label") != "inc" {
		t.Fatalf("the INCLUDETEXT field must be an opaque atom: %s", normalized(t, res.Doc))
	}
	if out := mustSave(t, s, res.Doc); !bytes.Equal(out, data) {
		t.Error("untouched document changed")
	}
	forceRewrite(s)
	_, x := save(t, s, res.Doc)
	orig := docXML(t, data)
	if strings.Count(x, "<w:fldChar") != strings.Count(orig, "<w:fldChar") || !strings.Contains(x, `<w:fldSimple w:instr=" NUMPAGES ">`) || !strings.Contains(x, "INCLUDETEXT") {
		t.Errorf("an unchanged rewrite must keep the original runs:\n%s", x)
	}
	// A changed result rebuilds the field; a new field is written as a complex field.
	fs[0].Attrs["result"] = "7"
	fs[1].Attrs["result"] = "12"
	fs[1].Marks = []Mark{{Type: MarkItalic}}
	p := res.Doc.Content[0]
	p.Content = append(p.Content, &Node{Type: NodeField, Attrs: map[string]any{"instr": "SECTIONPAGES", "result": ""}})
	res2, x := save(t, s, res.Doc)
	if !strings.Contains(x, `<w:t>7</w:t>`) || !strings.Contains(x, `<w:fldSimple w:instr=" NUMPAGES "><w:r><w:rPr><w:i/></w:rPr><w:t>12</w:t></w:r></w:fldSimple>`) ||
		!strings.Contains(x, ` SECTIONPAGES </w:instrText>`) {
		t.Errorf("rebuilt fields:\n%s", x)
	}
	if got := findAll(res2.Doc, NodeField); len(got) != 3 || got[0].str("result") != "7" || got[2].str("instr") != "SECTIONPAGES" {
		t.Errorf("reopened fields %v", got)
	}
}

func TestFieldInstructionIsRestricted(t *testing.T) {
	s, res := mustOpen(t, fieldDoc(t))
	for _, instr := range []string{`INCLUDETEXT "c:\x"`, "DDEAUTO cmd", "", "PAGEREF x", "LINK Excel.Sheet"} {
		doc := &Node{Type: NodeDoc, Content: []*Node{{Type: NodeParagraph, Content: []*Node{{Type: NodeField, Attrs: map[string]any{"instr": instr}}}}}}
		j, _ := json.Marshal(doc)
		if _, err := s.Save(j); err == nil || !strings.HasPrefix(err.Error(), "invalid-document:") {
			t.Errorf("instruction %q: %v", instr, err)
		}
	}
	_ = res
}

func TestStylesAreExposedAndWritten(t *testing.T) {
	data := basicDocx(t)
	s, res := mustOpen(t, data)
	by := map[string]StyleInfo{}
	for _, st := range res.Styles {
		by[st.ID] = st
	}
	h := by["Heading1"]
	if h.Next != "Normal" || !h.QFormat || h.PPr["keepNext"] != true || h.RPr["bold"] != true || h.RPr["fontSize"] != 16.0 {
		t.Errorf("Heading1 %+v", h)
	}
	if by["ListParagraph"].PPr["indent"].(map[string]any)["left"] != 720 {
		t.Errorf("ListParagraph %+v", by["ListParagraph"])
	}
	if by["Hyperlink"].RPr["color"] != "0563C1" || by["Hyperlink"].RPr["underline"] != "single" {
		t.Errorf("Hyperlink %+v", by["Hyperlink"])
	}
	// Echoing every style as it is writes nothing.
	same := res.Styles
	out, err := s.SaveWith(mustJSON(t, res.Doc), SaveOptions{Styles: same})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out, data) {
		t.Error("unchanged styles rewrote the package")
	}
	// Change one, add two.
	h.PPr = map[string]any{"keepNext": true, "spacing": map[string]any{"before": 480.0, "after": 120.0}, "align": "center"}
	h.RPr = map[string]any{"bold": true, "fontSize": 20.0, "color": "1F3864", "fontFamily": "Cambria", "lang": "it-IT"}
	h.Name = "heading 1"
	quote := StyleInfo{ID: "Quote2", Name: "Quote 2", Kind: "paragraph", BasedOn: "Normal", Next: "Quote2", QFormat: true,
		PPr: map[string]any{"indent": map[string]any{"left": 720.0, "right": 720.0}}, RPr: map[string]any{"italic": true}}
	emph := StyleInfo{ID: "Strong2", Name: "Strong 2", Kind: "character", BasedOn: "DefaultParagraphFont", RPr: map[string]any{"bold": true, "highlight": "yellow"}}
	out, err = s.SaveWith(mustJSON(t, res.Doc), SaveOptions{Styles: []StyleInfo{h, quote, emph}})
	if err != nil {
		t.Fatal(err)
	}
	checkPackage(t, out)
	sx := string(partsOf(t, out)["word/styles.xml"])
	for _, want := range []string{
		`<w:style w:type="paragraph" w:styleId="Heading1"><w:name w:val="heading 1"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:uiPriority w:val="9"/><w:qFormat/><w:pPr><w:keepNext/><w:spacing w:before="480" w:after="120"/><w:jc w:val="center"/><w:outlineLvl w:val="0"/></w:pPr><w:rPr><w:rFonts w:ascii="Cambria" w:hAnsi="Cambria" w:cs="Cambria"/><w:b/><w:color w:val="1F3864"/><w:sz w:val="40"/><w:lang w:val="it-IT"/></w:rPr></w:style>`,
		`w:styleId="Quote2" w:customStyle="1"><w:name w:val="Quote 2"/><w:basedOn w:val="Normal"/><w:next w:val="Quote2"/><w:qFormat/><w:pPr><w:ind w:left="720" w:right="720"/></w:pPr><w:rPr><w:i/></w:rPr></w:style>`,
		`w:styleId="Strong2" w:customStyle="1"><w:name w:val="Strong 2"/><w:basedOn w:val="DefaultParagraphFont"/><w:rPr><w:b/><w:highlight w:val="yellow"/></w:rPr></w:style>`,
		`<w:docDefaults>`, `w:styleId="TableGrid"`,
	} {
		if !strings.Contains(sx, want) {
			t.Errorf("styles.xml lacks %s:\n%s", want, sx)
		}
	}
	for name, b := range partsOf(t, data) {
		if name != "word/styles.xml" && !bytes.Equal(b, partsOf(t, out)[name]) {
			t.Errorf("part %s changed", name)
		}
	}
	_, res2 := mustOpen(t, out)
	by2 := map[string]StyleInfo{}
	for _, st := range res2.Styles {
		by2[st.ID] = st
	}
	if by2["Quote2"].Next != "Quote2" || by2["Strong2"].RPr["highlight"] != "yellow" || by2["Heading1"].PPr["align"] != "center" || by2["Heading1"].Heading != 1 {
		t.Errorf("reopened styles %+v %+v %+v", by2["Quote2"], by2["Strong2"], by2["Heading1"])
	}
	// The session's view of the styles follows the save: the same styles again change nothing.
	if out2, err := s.SaveWith(mustJSON(t, res.Doc), SaveOptions{Styles: []StyleInfo{h, quote, emph}}); err != nil || !bytes.Equal(out2, out) {
		t.Errorf("a second save with the same styles: %v", err)
	}
}

func mustJSON(t testing.TB, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestStyleErrorsLeaveNothingBehind(t *testing.T) {
	data := basicDocx(t)
	s, res := mustOpen(t, data)
	doc := mustJSON(t, res.Doc)
	for name, st := range map[string]StyleInfo{
		"table style":     {ID: "TableGrid", Name: "Table Grid", Kind: "table"},
		"unknown basedOn": {ID: "X", Name: "X", Kind: "paragraph", BasedOn: "Nope"},
		"based on itself": {ID: "X", Name: "X", Kind: "paragraph", BasedOn: "X"},
		"empty id":        {Name: "X", Kind: "paragraph"},
		"empty name":      {ID: "X", Kind: "paragraph"},
		"kind change":     {ID: "Normal", Name: "Normal", Kind: "character"},
	} {
		if _, err := s.SaveWith(doc, SaveOptions{Styles: []StyleInfo{st}}); err == nil || !strings.HasPrefix(err.Error(), "invalid-document:") {
			t.Errorf("%s: %v", name, err)
		}
	}
	good := StyleInfo{ID: "Fine", Name: "Fine", Kind: "paragraph"}
	bad := StyleInfo{ID: "Bad", Name: "Bad", Kind: "paragraph", BasedOn: "Nope"}
	if _, err := s.SaveWith(doc, SaveOptions{Styles: []StyleInfo{good, bad}}); err == nil {
		t.Fatal("a batch with a bad style must be refused whole")
	}
	out, err := s.SaveWith(doc, SaveOptions{})
	if err != nil || !bytes.Equal(out, data) {
		t.Errorf("a refused save left a trace: %v", err)
	}
	// A style that makes a heading changes the headings of the document.
	custom := StyleInfo{ID: "MyHead", Name: "heading 4", Kind: "paragraph", BasedOn: "Normal", QFormat: true}
	if _, err := s.SaveWith(doc, SaveOptions{Styles: []StyleInfo{custom}}); err != nil {
		t.Fatal(err)
	}
}

func hfDoc(t testing.TB, header, footer, sect string) []byte {
	t.Helper()
	rels := relsHead + rel("rId20", "header", "header1.xml", false) + rel("rId21", "header", "header2.xml", false) +
		rel("rId22", "footer", "footer1.xml", false) + rel("rId23", "settings", "settings.xml", false) + rel("rId24", "hyperlink", "https://example.com/h", true) +
		rel("rId25", "image", "media/dot.png", false) + "</Relationships>"
	hrels := relsHead + rel("rId1", "hyperlink", "https://example.com/h", true) + "</Relationships>"
	w := `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
	parts := []tpart{
		{name: "word/_rels/document.xml.rels", data: []byte(rels)},
		{name: "word/header1.xml", data: []byte(`<w:hdr ` + w + `>` + header + `</w:hdr>`), ct: ctHeader},
		{name: "word/header2.xml", data: []byte(`<w:hdr ` + w + `><w:p><w:r><w:t>First page</w:t></w:r></w:p></w:hdr>`), ct: ctHeader},
		{name: "word/_rels/header1.xml.rels", data: []byte(hrels)},
		{name: "word/footer1.xml", data: []byte(`<w:ftr ` + w + `>` + footer + `</w:ftr>`), ct: "application/vnd.openxmlformats-officedocument.wordprocessingml.footer+xml"},
		{name: "word/settings.xml", data: td(t, "word_basic.settings.xml"), ct: ctSettings},
		{name: "word/media/dot.png", data: tinyPNG(t, 4, 2)},
	}
	return simpleDocx(t, `<w:p><w:r><w:t>body</w:t></w:r></w:p>`+sect, parts...)
}

const hfSect = `<w:sectPr><w:headerReference w:type="default" r:id="rId20"/><w:headerReference w:type="first" r:id="rId21"/><w:footerReference w:type="default" r:id="rId22"/><w:pgSz w:w="11906" w:h="16838"/><w:titlePg/></w:sectPr>`

const pageFooter = `<w:p><w:pPr><w:jc w:val="center"/></w:pPr><w:r><w:t xml:space="preserve">Page </w:t></w:r><w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText> PAGE </w:instrText></w:r><w:r><w:fldChar w:fldCharType="separate"/></w:r><w:r><w:t>1</w:t></w:r><w:r><w:fldChar w:fldCharType="end"/></w:r></w:p>`

func TestHeadersAndFootersAreExposedAndWritten(t *testing.T) {
	hdr := `<w:p><w:hyperlink r:id="rId1"><w:r><w:t>site</w:t></w:r></w:hyperlink><w:r><w:t xml:space="preserve"> header</w:t></w:r></w:p>`
	data := hfDoc(t, hdr, pageFooter, hfSect)
	s, res := mustOpen(t, data)
	hf := res.HeaderFooter
	if !hf.TitlePg || hf.EvenAndOdd || hf.Header.Default == nil || hf.Header.First == nil || hf.Header.Even != nil || hf.Footer.Default == nil || hf.Footer.First != nil {
		t.Fatalf("header/footer %+v", hf)
	}
	if plain(hf.Header.Default.Doc) != "site header" || plain(hf.Header.First.Doc) != "First page" {
		t.Errorf("header text %q %q", plain(hf.Header.Default.Doc), plain(hf.Header.First.Doc))
	}
	if lm, ok := findMark(textNode(hf.Header.Default.Doc, "site").Marks, MarkLink); !ok || lm.str("href") != "https://example.com/h" {
		t.Errorf("a link of the header: %v", lm)
	}
	if f := findAll(hf.Footer.Default.Doc, NodeField); len(f) != 1 || f[0].str("instr") != "PAGE" || f[0].str("result") != "1" {
		t.Errorf("the PAGE field of the footer: %s", normalized(t, hf.Footer.Default.Doc))
	}
	// Untouched: the same bytes, also when the frontend echoes the parts back.
	in := &HFInput{TitlePg: true,
		Header: HFDocs{Default: mustJSON(t, hf.Header.Default.Doc), First: mustJSON(t, hf.Header.First.Doc)},
		Footer: HFDocs{Default: mustJSON(t, hf.Footer.Default.Doc)}}
	out, err := s.SaveWith(mustJSON(t, res.Doc), SaveOptions{HeaderFooter: in})
	if err != nil || !bytes.Equal(out, data) {
		t.Fatalf("echoing the headers must write nothing: %v", err)
	}
	// Edit the default header and the footer.
	hf.Header.Default.Doc.Content[0].Content = append(hf.Header.Default.Doc.Content[0].Content, &Node{Type: NodeText, Text: " edited", Marks: []Mark{{Type: MarkBold}}})
	hf.Footer.Default.Doc.Content = append(hf.Footer.Default.Doc.Content, para("note"))
	in.Header.Default, in.Footer.Default = mustJSON(t, hf.Header.Default.Doc), mustJSON(t, hf.Footer.Default.Doc)
	out, err = s.SaveWith(mustJSON(t, res.Doc), SaveOptions{HeaderFooter: in})
	if err != nil {
		t.Fatal(err)
	}
	checkPackage(t, out)
	parts := partsOf(t, out)
	h1 := string(parts["word/header1.xml"])
	if !strings.Contains(h1, `r:id="rId1"`) || !strings.Contains(h1, `<w:b/></w:rPr><w:t xml:space="preserve"> edited</w:t>`) || !strings.HasPrefix(h1, "<?xml") {
		t.Errorf("header1.xml:\n%s", h1)
	}
	if !strings.Contains(string(parts["word/footer1.xml"]), "<w:t>note</w:t>") || !strings.Contains(string(parts["word/footer1.xml"]), "<w:instrText") {
		t.Errorf("footer1.xml:\n%s", parts["word/footer1.xml"])
	}
	if !bytes.Equal(parts["word/header2.xml"], partsOf(t, data)["word/header2.xml"]) || !bytes.Equal(parts["word/document.xml"], partsOf(t, data)["word/document.xml"]) ||
		!bytes.Equal(parts["word/_rels/header1.xml.rels"], partsOf(t, data)["word/_rels/header1.xml.rels"]) {
		t.Error("parts that were not edited changed")
	}
	_, r2 := mustOpen(t, out)
	if plain(r2.HeaderFooter.Header.Default.Doc) != "site header edited" || plain(r2.HeaderFooter.Footer.Default.Doc) != "Page note" {
		t.Errorf("reopened: %q %q", plain(r2.HeaderFooter.Header.Default.Doc), plain(r2.HeaderFooter.Footer.Default.Doc))
	}
}

func TestNewHeaderFlagsAndSettings(t *testing.T) {
	// No header at all, no settings part: they are created.
	data := simpleDocx(t, `<w:p><w:r><w:t>body</w:t></w:r></w:p><w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:cols w:space="708"/><w:docGrid w:linePitch="1"/></w:sectPr>`)
	s, res := mustOpen(t, data)
	if res.HeaderFooter.Header.Default != nil || res.HeaderFooter.TitlePg {
		t.Fatalf("%+v", res.HeaderFooter)
	}
	in := &HFInput{TitlePg: true, EvenAndOdd: true,
		Header: HFDocs{Default: mustJSON(t, para("Top")), First: []byte(emptyDocJSON)},
		Footer: HFDocs{Even: mustJSON(t, &Node{Type: NodeDoc, Content: []*Node{para("Even footer")}})}}
	// A paragraph is not a document.
	if _, err := s.SaveWith(mustJSON(t, res.Doc), SaveOptions{HeaderFooter: in}); err == nil || !strings.HasPrefix(err.Error(), "invalid-document:") {
		t.Fatalf("a header that is not a doc: %v", err)
	}
	in.Header.Default = mustJSON(t, &Node{Type: NodeDoc, Content: []*Node{para("Top")}})
	out, err := s.SaveWith(mustJSON(t, res.Doc), SaveOptions{HeaderFooter: in})
	if err != nil {
		t.Fatal(err)
	}
	checkPackage(t, out)
	parts := partsOf(t, out)
	dx := string(parts["word/document.xml"])
	_, rest, _ := strings.Cut(dx, "<w:sectPr")
	sect := "<w:sectPr" + rest
	if !strings.Contains(sect, `<w:headerReference w:type="default" r:id="rId`) || !strings.Contains(sect, `<w:footerReference w:type="even"`) ||
		!strings.Contains(sect, `<w:cols w:space="708"/><w:titlePg/><w:docGrid`) || strings.Contains(sect, `w:type="first"`) {
		t.Errorf("sectPr:\n%s", sect)
	}
	if !strings.Contains(string(parts["word/settings.xml"]), "<w:evenAndOddHeaders/>") {
		t.Errorf("settings: %s", parts["word/settings.xml"])
	}
	_, r2 := mustOpen(t, out)
	if !r2.HeaderFooter.TitlePg || !r2.HeaderFooter.EvenAndOdd || plain(r2.HeaderFooter.Header.Default.Doc) != "Top" || plain(r2.HeaderFooter.Footer.Even.Doc) != "Even footer" || r2.HeaderFooter.Header.First != nil {
		t.Errorf("reopened %+v", r2.HeaderFooter)
	}
	// And switched off again.
	off := &HFInput{TitlePg: false, EvenAndOdd: false}
	out2, err := s.SaveWith(mustJSON(t, res.Doc), SaveOptions{HeaderFooter: off})
	if err != nil {
		t.Fatal(err)
	}
	_, r3 := mustOpen(t, out2)
	if r3.HeaderFooter.TitlePg || r3.HeaderFooter.EvenAndOdd {
		t.Errorf("flags still on: %+v", r3.HeaderFooter)
	}
	if strings.Contains(string(partsOf(t, out2)["word/settings.xml"]), "evenAndOddHeaders") || strings.Contains(docXML(t, out2), "titlePg") {
		t.Error("the flags are still written")
	}
	// A header with a picture cannot be written: its relationship ids are the part's own.
	img := &Node{Type: NodeDoc, Content: []*Node{{Type: NodeParagraph, Content: []*Node{{Type: NodeImage, Attrs: map[string]any{"rId": "rId1", "width": 10.0, "height": 10.0}}}}}}
	if _, err := s.SaveWith(mustJSON(t, res.Doc), SaveOptions{HeaderFooter: &HFInput{Header: HFDocs{Default: mustJSON(t, img)}}}); err == nil || !strings.HasPrefix(err.Error(), "unsupported:") {
		t.Errorf("picture in a header: %v", err)
	}
}

func TestInheritedAndLockedHeaders(t *testing.T) {
	// Two sections: the first has a header, the last none of its own (it inherits), and a locked header
	// (a text box) in the footer of the first.
	box := `<w:p><w:r><w:pict><v:shape xmlns:v="urn:schemas-microsoft-com:vml"><v:textbox><w:txbxContent><w:p><w:r><w:t>boxed</w:t></w:r></w:p></w:txbxContent></v:textbox></v:shape></w:pict></w:r></w:p>`
	sect1 := `<w:p><w:pPr><w:sectPr><w:headerReference w:type="default" r:id="rId20"/><w:footerReference w:type="default" r:id="rId22"/></w:sectPr></w:pPr></w:p>`
	data := hfDoc(t, `<w:p><w:r><w:t>Shared header</w:t></w:r></w:p>`, box, sect1+`<w:sectPr><w:pgSz w:w="11906" w:h="16838"/></w:sectPr>`)
	s, res := mustOpen(t, data)
	hd, ft := res.HeaderFooter.Header.Default, res.HeaderFooter.Footer.Default
	if hd == nil || !hd.Inherited || plain(hd.Doc) != "Shared header" {
		t.Fatalf("header %+v", hd)
	}
	if ft == nil || !ft.Locked || ft.Doc != nil || !ft.Inherited {
		t.Fatalf("footer %+v", ft)
	}
	if res.ReadOnly {
		t.Errorf("a text box in a footer must not make the document read-only")
	}
	// A locked part cannot be written.
	if _, err := s.SaveWith(mustJSON(t, res.Doc), SaveOptions{HeaderFooter: &HFInput{Footer: HFDocs{Default: []byte(emptyDocJSON)}}}); err == nil {
		t.Error("a locked footer was written")
	}
	// Inherited and unchanged: nothing. Changed: a part of its own for the last section; the shared one stays.
	hd.Doc.Content[0].Content[0].Text = "Last section header"
	out, err := s.SaveWith(mustJSON(t, res.Doc), SaveOptions{HeaderFooter: &HFInput{Header: HFDocs{Default: mustJSON(t, hd.Doc)}}})
	if err != nil {
		t.Fatal(err)
	}
	checkPackage(t, out)
	parts := partsOf(t, out)
	if !bytes.Equal(parts["word/header1.xml"], partsOf(t, data)["word/header1.xml"]) {
		t.Error("the header of the first section changed")
	}
	if !strings.Contains(string(parts["word/header3.xml"]), "Last section header") {
		t.Errorf("parts %v", partNames(parts))
	}
	_, r2 := mustOpen(t, out)
	if h := r2.HeaderFooter.Header.Default; h == nil || h.Inherited || plain(h.Doc) != "Last section header" {
		t.Errorf("reopened %+v", h)
	}
}

func partNames(m map[string][]byte) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func tableDoc(t testing.TB) []byte {
	cell := func(w, txt, pr string) string {
		return `<w:tc><w:tcPr><w:tcW w:w="` + w + `" w:type="dxa"/>` + pr + `</w:tcPr><w:p><w:r><w:t>` + txt + `</w:t></w:r></w:p></w:tc>`
	}
	return simpleDocx(t, `<w:tbl><w:tblPr><w:tblW w:w="6000" w:type="dxa"/></w:tblPr><w:tblGrid><w:gridCol w:w="1000"/><w:gridCol w:w="2000"/><w:gridCol w:w="3000"/></w:tblGrid>`+
		`<w:tr><w:trPr><w:cantSplit/><w:tblHeader/></w:trPr>`+cell("1000", "A", "")+cell("2000", "B", "")+cell("3000", "C", "")+`</w:tr>`+
		`<w:tr>`+cell("3000", "D", `<w:gridSpan w:val="2"/>`)+cell("3000", "E", "")+`</w:tr></w:tbl><w:p/>`)
}

func TestTableWidthsAndHeaderRow(t *testing.T) {
	data := tableDoc(t)
	s, res := mustOpen(t, data)
	rows := findAll(res.Doc, NodeTableRow)
	if rows[0].Attrs["header"] != true || rows[1].Attrs["header"] != nil {
		t.Errorf("header rows: %v %v", rows[0].Attrs, rows[1].Attrs)
	}
	cells := findAll(res.Doc, NodeTableCell)
	b, _ := json.Marshal(cells[3].Attrs["colwidth"])
	if string(b) != "[1000,2000]" {
		t.Errorf("colwidth of the merged cell %s", b)
	}
	if out := mustSave(t, s, res.Doc); !bytes.Equal(out, data) {
		t.Error("untouched table changed")
	}
	forceRewrite(s)
	_, x := save(t, s, res.Doc)
	if !strings.Contains(x, `<w:trPr><w:cantSplit/><w:tblHeader/></w:trPr>`) && !strings.Contains(x, `<w:trPr><w:cantSplit/></w:trPr>`) {
		t.Errorf("trPr:\n%s", x)
	}
	if strings.Count(x, "<w:tblHeader/>") != 1 {
		t.Errorf("header row flag written %d times", strings.Count(x, "<w:tblHeader/>"))
	}
	// Resize the second column, make the second row a header row and the first not.
	cells[1].Attrs["colwidth"] = []any{2500.0}
	cells[3].Attrs["colwidth"] = []any{1000.0, 2500.0}
	rows[0].set("header", false)
	rows[1].set("header", true)
	_, x = save(t, s, res.Doc)
	for _, want := range []string{
		`<w:tblW w:w="6500" w:type="dxa"/>`, `<w:gridCol w:w="1000"/><w:gridCol w:w="2500"/><w:gridCol w:w="3000"/>`,
		`<w:tcW w:w="2500" w:type="dxa"/>`, `<w:tcW w:w="3500" w:type="dxa"/><w:gridSpan w:val="2"/>`, `<w:tcW w:w="3000" w:type="dxa"/>`,
		`<w:tr><w:trPr><w:cantSplit/></w:trPr>`, `<w:tr><w:trPr><w:tblHeader/></w:trPr>`,
	} {
		if !strings.Contains(x, want) {
			t.Errorf("missing %s in:\n%s", want, x)
		}
	}
}

func TestNewTableWithMergedCells(t *testing.T) {
	s, res := mustOpen(t, simpleDocx(t, `<w:p><w:r><w:t>x</w:t></w:r></w:p>`))
	cell := func(txt string, attrs map[string]any) *Node {
		return &Node{Type: NodeTableCell, Attrs: attrs, Content: []*Node{para(txt)}}
	}
	tbl := &Node{Type: NodeTable, Content: []*Node{
		{Type: NodeTableRow, Attrs: map[string]any{"header": true}, Content: []*Node{
			cell("H1", map[string]any{"colspan": 2.0, "colwidth": []any{1500.0, 2500.0}}), cell("H2", map[string]any{"rowspan": 2.0, "colwidth": []any{3000.0}}),
		}},
		{Type: NodeTableRow, Content: []*Node{cell("a", nil), cell("b", nil)}},
	}}
	res.Doc.Content = append(res.Doc.Content, tbl)
	res2, x := save(t, s, res.Doc)
	for _, want := range []string{
		`<w:tblGrid><w:gridCol w:w="1500"/><w:gridCol w:w="2500"/><w:gridCol w:w="3000"/></w:tblGrid>`,
		`<w:tcW w:w="4000" w:type="dxa"/><w:gridSpan w:val="2"/>`, `<w:vMerge w:val="restart"/>`, `<w:vMerge/>`, `<w:tblHeader/>`,
	} {
		if !strings.Contains(x, want) {
			t.Errorf("missing %s in:\n%s", want, x)
		}
	}
	cells := findAll(res2.Doc, NodeTableCell)
	if len(cells) != 4 || cells[0].intAttr("colspan", 1) != 2 || cells[1].intAttr("rowspan", 1) != 2 {
		t.Errorf("reopened table: %s", normalized(t, res2.Doc))
	}
	if r := findAll(res2.Doc, NodeTableRow); r[0].Attrs["header"] != true || r[1].Attrs["header"] != nil {
		t.Errorf("reopened rows %v %v", r[0].Attrs, r[1].Attrs)
	}
}

func TestImageSizeAndDescriptionAreWritten(t *testing.T) {
	data := basicDocx(t)
	s, res := mustOpen(t, data)
	img := findAll(res.Doc, NodeImage)[0]
	img.Attrs["width"], img.Attrs["height"], img.Attrs["alt"] = 200.0, 50.0, "A new description"
	res2, x := save(t, s, res.Doc)
	for _, want := range []string{`<wp:extent cx="2540000" cy="635000"/>`, `<a:ext cx="2540000" cy="635000"/>`, `descr="A new description"`} {
		if !strings.Contains(x, want) {
			t.Errorf("missing %s in:\n%s", want, x)
		}
	}
	got := findAll(res2.Doc, NodeImage)[0]
	if got.Attrs["width"] != 200.0 || got.Attrs["height"] != 50.0 || got.str("alt") != "A new description" {
		t.Errorf("reopened image %v", got.Attrs)
	}
	img.Attrs["alt"] = ""
	_, x = save(t, s, res.Doc)
	if !strings.Contains(x, `descr=""`) {
		t.Errorf("a cleared description must be written:\n%s", x)
	}
}

func readOnlyDoc(t testing.TB) []byte {
	body := `<w:p><w:r><w:t xml:space="preserve">kept </w:t></w:r><w:ins w:id="1" w:author="a"><w:r><w:t>inserted</w:t></w:r></w:ins><w:del w:id="2" w:author="a"><w:r><w:delText>gone</w:delText></w:r></w:del>` +
		`<w:commentRangeStart w:id="0"/><w:r><w:t> commented</w:t></w:r><w:commentRangeEnd w:id="0"/><w:r><w:rPr><w:rStyle w:val="CommentReference"/></w:rPr><w:commentReference w:id="0"/></w:r></w:p>` +
		`<w:p><w:r><mc:AlternateContent><mc:Choice Requires="wps"><w:drawing><wp:anchor xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing"><wps:wsp><wps:txbx><w:txbxContent><w:p><w:r><w:t>box one</w:t></w:r></w:p><w:p><w:r><w:t>box two</w:t></w:r></w:p></w:txbxContent></wps:txbx></wps:wsp></wp:anchor></w:drawing></mc:Choice><mc:Fallback><w:pict><v:shape><v:textbox><w:txbxContent><w:p><w:r><w:t>box one</w:t></w:r></w:p></w:txbxContent></v:textbox></v:shape></w:pict></mc:Fallback></mc:AlternateContent></w:r></w:p>` +
		`<w:p><m:oMath><m:r><m:t>x=1</m:t></m:r></m:oMath></w:p>` +
		`<w:p><w:pPr><w:sectPr><w:cols w:num="2" w:space="720"/></w:sectPr></w:pPr></w:p>`
	cm := `<w:comments xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:comment w:id="0" w:author="a"><w:p><w:r><w:t>note</w:t></w:r></w:p></w:comment></w:comments>`
	set := `<w:settings xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:trackRevisions/><w:documentProtection w:edit="readOnly" w:enforcement="1"/><w:defaultTabStop w:val="708"/></w:settings>`
	return simpleDocx(t, body+`<w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:cols w:num="3"/></w:sectPr>`,
		tpart{name: "word/_rels/document.xml.rels", data: []byte(relsHead + rel("rId1", "comments", "comments.xml", false) + rel("rId2", "settings", "settings.xml", false) + "</Relationships>")},
		tpart{name: "word/comments.xml", data: []byte(cm), ct: ctComments},
		tpart{name: "word/settings.xml", data: []byte(set), ct: ctSettings},
		tpart{name: "_xmlsignatures/sig1.xml", data: []byte("<Signature/>"), ct: "application/vnd.openxmlformats-package.digital-signature-xmlsignature+xml"},
	)
}

func TestEditableCopy(t *testing.T) {
	data := readOnlyDoc(t)
	s, res := mustOpen(t, data)
	before, _ := s.pkg.Bytes()
	if !res.ReadOnly {
		t.Fatal("the document must be read-only")
	}
	// Revisions and comments are modelled now: they do not make the document read-only, and the copy keeps them.
	want := []string{ReasonProtected, ReasonSigned, ReasonTextBox, ReasonEquation}
	if strings.Join(res.Reasons, ",") != strings.Join(want, ",") {
		t.Fatalf("reasons %v", res.Reasons)
	}
	cp, lost, err := s.EditableCopy()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(lost, ",") != strings.Join(want, ",") {
		t.Errorf("lost %v, want %v", lost, want)
	}
	checkPackage(t, cp)
	s2, r2 := mustOpen(t, cp)
	if r2.ReadOnly {
		t.Fatalf("the copy is read-only: %v", r2.Reasons)
	}
	got := plain(r2.Doc)
	for _, w := range []string{"kept ", "inserted", "gone", " commented", "box one", "box two", "x=1"} {
		if !strings.Contains(got, w) {
			t.Errorf("the copy lost %q: %q", w, got)
		}
	}
	if len(r2.Comments) != 1 || r2.Comments[0].Text != "note" || !r2.TrackChanges {
		t.Errorf("the copy keeps the comment and the tracked changes: %+v %v", r2.Comments, r2.TrackChanges)
	}
	if strings.Count(got, "box one") != 1 {
		t.Errorf("the fallback copy of the box was kept too: %q", got)
	}
	parts := partsOf(t, cp)
	for name := range parts {
		if strings.HasPrefix(name, "_xmlsignatures/") {
			t.Errorf("part %s is still there", name)
		}
	}
	if _, ok := parts["word/comments.xml"]; !ok {
		t.Error("the comments part must stay")
	}
	if st := string(parts["word/settings.xml"]); !strings.Contains(st, "trackRevisions") || strings.Contains(st, "documentProtection") || !strings.Contains(st, "defaultTabStop") {
		t.Errorf("settings: %s", st)
	}
	// The copy is editable: it saves.
	if _, err := s2.Save(mustJSON(t, r2.Doc)); err != nil {
		t.Errorf("the copy cannot be saved: %v", err)
	}
	// The original is untouched, and still read-only.
	if orig, err := s.pkg.Bytes(); err != nil || !bytes.Equal(orig, before) {
		t.Errorf("the session package changed: %v", err)
	}
	if _, err := s.Save(mustJSON(t, res.Doc)); err == nil || !strings.HasPrefix(err.Error(), "read-only:") {
		t.Errorf("the original must stay read-only: %v", err)
	}
	// A document that is not read-only comes back as it is.
	s3, _ := mustOpen(t, basicDocx(t))
	same, lost, err := s3.EditableCopy()
	if err != nil || len(lost) != 0 || lost == nil {
		t.Errorf("editable document: %v %v", lost, err)
	}
	if b, _ := s3.pkg.Bytes(); !bytes.Equal(same, b) {
		t.Error("an editable document must come back unchanged")
	}
}

func TestEditableCopyUnreadableSettings(t *testing.T) {
	data := simpleDocx(t, `<w:p><w:r><w:t>x</w:t></w:r></w:p>`,
		tpart{name: "word/_rels/document.xml.rels", data: []byte(relsHead + rel("rId2", "settings", "settings.xml", false) + "</Relationships>")},
		tpart{name: "word/settings.xml", data: []byte("<w:settings"), ct: ctSettings})
	s, res := mustOpen(t, data)
	if !res.ReadOnly || res.Reason != ReasonUnreadable {
		t.Fatalf("%v", res.Reasons)
	}
	cp, lost, err := s.EditableCopy()
	if err != nil || len(lost) != 1 || lost[0] != LostUnreadable {
		t.Fatalf("%v %v", lost, err)
	}
	if _, r := mustOpen(t, cp); r.ReadOnly {
		t.Error("still read-only")
	}
}

func TestSharedHeaderPartIsCopied(t *testing.T) {
	// The default and even headers of the section point at one part: editing one must not change the other.
	sect := `<w:sectPr><w:headerReference w:type="default" r:id="rId20"/><w:headerReference w:type="even" r:id="rId20"/><w:pgSz w:w="11906" w:h="16838"/></w:sectPr>`
	data := hfDoc(t, `<w:p><w:r><w:t>Same</w:t></w:r></w:p>`, pageFooter, sect)
	s, res := mustOpen(t, data)
	d := res.HeaderFooter.Header.Default.Doc
	d.Content[0].Content[0].Text = "Changed"
	out, err := s.SaveWith(mustJSON(t, res.Doc), SaveOptions{HeaderFooter: &HFInput{Header: HFDocs{Default: mustJSON(t, d)}}})
	if err != nil {
		t.Fatal(err)
	}
	checkPackage(t, out)
	_, r2 := mustOpen(t, out)
	if plain(r2.HeaderFooter.Header.Default.Doc) != "Changed" || plain(r2.HeaderFooter.Header.Even.Doc) != "Same" {
		t.Errorf("default %q even %q", plain(r2.HeaderFooter.Header.Default.Doc), plain(r2.HeaderFooter.Header.Even.Doc))
	}
	x := docXML(t, out)
	if strings.Count(x, "<w:headerReference") != 2 {
		t.Errorf("references:\n%s", x)
	}
	if !bytes.Equal(partsOf(t, out)["word/header1.xml"], partsOf(t, data)["word/header1.xml"]) {
		t.Error("the shared part was edited in place")
	}
}

func TestSaveWithRefusedLeavesSession(t *testing.T) {
	data := basicDocx(t)
	s, res := mustOpen(t, data)
	doc := mustJSON(t, res.Doc)
	good := mustJSON(t, &Node{Type: NodeDoc, Content: []*Node{para("new")}})
	_, err := s.SaveWith(doc, SaveOptions{
		Styles:       []StyleInfo{{ID: "Fresh", Name: "Fresh", Kind: "paragraph"}},
		HeaderFooter: &HFInput{TitlePg: false, Header: HFDocs{Default: good}, Footer: HFDocs{Default: []byte("{")}},
	})
	if err == nil {
		t.Fatal("a bad footer must refuse the save")
	}
	out, err := s.SaveWith(doc, SaveOptions{})
	if err != nil || !bytes.Equal(out, data) {
		t.Errorf("the refused save changed the session: %v", err)
	}
	// And the same inputs, valid, work afterwards.
	out, err = s.SaveWith(doc, SaveOptions{
		Styles:       []StyleInfo{{ID: "Fresh", Name: "Fresh", Kind: "paragraph"}},
		HeaderFooter: &HFInput{TitlePg: false, Header: HFDocs{Default: good}},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, r2 := mustOpen(t, out)
	if r2.HeaderFooter.TitlePg || plain(r2.HeaderFooter.Header.Default.Doc) != "new" {
		t.Errorf("%+v", r2.HeaderFooter)
	}
}

func TestSharedHeaderWithPictureKeepsRelationships(t *testing.T) {
	pic := `<w:p><w:r><w:drawing><wp:inline xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing"><wp:extent cx="9525" cy="9525"/><wp:docPr id="1" name="p"/><a:graphic xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture"><pic:pic xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture"><pic:blipFill><a:blip r:embed="rId7"/></pic:blipFill></pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing></w:r><w:r><w:t>Logo</w:t></w:r></w:p>`
	sect := `<w:sectPr><w:headerReference w:type="default" r:id="rId20"/><w:headerReference w:type="even" r:id="rId20"/><w:pgSz w:w="11906" w:h="16838"/></w:sectPr>`
	hrels := relsHead + rel("rId1", "hyperlink", "https://example.com/h", true) + rel("rId7", "image", "media/dot.png", false) + "</Relationships>"
	rels := relsHead + rel("rId20", "header", "header1.xml", false) + "</Relationships>"
	wns := `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
	data := simpleDocx(t, `<w:p><w:r><w:t>body</w:t></w:r></w:p>`+sect,
		tpart{name: "word/_rels/document.xml.rels", data: []byte(rels)},
		tpart{name: "word/header1.xml", data: []byte(`<w:hdr ` + wns + `>` + pic + `</w:hdr>`), ct: ctHeader},
		tpart{name: "word/_rels/header1.xml.rels", data: []byte(hrels)},
		tpart{name: "word/media/dot.png", data: tinyPNG(t, 4, 2)})
	s, res := mustOpen(t, data)
	d := res.HeaderFooter.Header.Default
	if d == nil || d.Locked {
		t.Fatalf("header %+v", d)
	}
	for _, n := range d.Doc.Content[0].Content {
		if n.Type == NodeText {
			n.Text = "Logo changed"
		}
	}
	out, err := s.SaveWith(mustJSON(t, res.Doc), SaveOptions{HeaderFooter: &HFInput{Header: HFDocs{Default: mustJSON(t, d.Doc)}}})
	if err != nil {
		t.Fatal(err)
	}
	checkPackage(t, out) // every r:embed resolves, in the new part too
	parts := partsOf(t, out)
	if !bytes.Equal(parts["word/header1.xml"], partsOf(t, data)["word/header1.xml"]) {
		t.Error("the shared part was edited in place")
	}
	newRels := string(parts["word/_rels/header2.xml.rels"])
	if !strings.Contains(newRels, "media/dot.png") || !strings.Contains(newRels, "https://example.com/h") {
		t.Errorf("header2.xml.rels: %s", newRels)
	}
	h2 := string(parts["word/header2.xml"])
	if !strings.Contains(h2, `r:embed="rId7"`) || !strings.Contains(h2, "Logo changed") {
		t.Errorf("header2.xml: %s", h2)
	}
	if strings.Contains(h2, `docPr id="1"`) {
		t.Errorf("the copied drawing keeps a duplicate docPr id: %s", h2)
	}
	// The copy still reads: the picture is an opaque drawing there.
	_, r2 := mustOpen(t, out)
	if h := r2.HeaderFooter.Header.Default; h == nil || h.Locked || plain(h.Doc) != "Logo changed" {
		t.Errorf("reopened %+v", h)
	}
}

func TestEditableCopyDeletedRowCellAndParagraphMark(t *testing.T) {
	body := `<w:tbl><w:tblPr><w:tblPrChange w:id="50" w:author="a"><w:tblPr/></w:tblPrChange></w:tblPr><w:tblGrid><w:gridCol w:w="2000"/><w:gridCol w:w="2000"/></w:tblGrid><w:tr><w:tc><w:p><w:r><w:t>keep</w:t></w:r></w:p></w:tc><w:tc><w:tcPr><w:cellDel w:id="9" w:author="a"/></w:tcPr><w:p><w:r><w:delText>deletedcell</w:delText></w:r></w:p></w:tc></w:tr>` +
		`<w:tr><w:trPr><w:del w:id="1" w:author="a"/></w:trPr><w:tc><w:p><w:r><w:delText>deletedrow</w:delText></w:r></w:p></w:tc></w:tr></w:tbl>` +
		`<w:p><w:pPr><w:rPr><w:del w:id="2" w:author="a"/></w:rPr></w:pPr><w:r><w:t>joined </w:t></w:r></w:p><w:p><w:pPr><w:jc w:val="center"/></w:pPr><w:r><w:t>after</w:t></w:r></w:p>`
	s, res := mustOpen(t, simpleDocx(t, body))
	if !res.ReadOnly {
		t.Fatal("not read-only")
	}
	cp, lost, err := s.EditableCopy()
	if err != nil || len(lost) != 1 || lost[0] != LostRevisions {
		t.Fatalf("%v %v", lost, err)
	}
	checkPackage(t, cp)
	_, r2 := mustOpen(t, cp)
	if r2.ReadOnly {
		t.Fatal(r2.Reasons)
	}
	if got := plain(r2.Doc); got != "keepjoined after" {
		t.Errorf("text %q", got)
	}
	if rows := findAll(r2.Doc, NodeTableRow); len(rows) != 1 || len(findAll(rows[0], NodeTableCell)) != 1 {
		t.Errorf("the deleted row and cell must be gone: %s", normalized(t, r2.Doc))
	}
	paras := findAll(r2.Doc, NodeParagraph)
	last := paras[len(paras)-1]
	if plain(last) != "joined after" || last.str("align") != "center" {
		t.Errorf("the paragraph with a deleted mark joins the next one: %s", normalized(t, r2.Doc))
	}
}

func TestEditableCopyCleansHeadersFootersAndNotes(t *testing.T) {
	w := `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
	rels := relsHead + rel("rId20", "header", "header1.xml", false) + rel("rId4", "footnotes", "footnotes.xml", false) + "</Relationships>"
	data := simpleDocx(t, `<w:p><w:ins w:id="1" w:author="a"><w:r><w:t>x</w:t></w:r></w:ins></w:p><w:sectPr><w:headerReference w:type="default" r:id="rId20"/><w:sectPrChange w:id="9" w:author="a"><w:sectPr/></w:sectPrChange></w:sectPr>`,
		tpart{name: "word/_rels/document.xml.rels", data: []byte(rels)},
		tpart{name: "word/header1.xml", data: []byte(`<w:hdr ` + w + `><w:p><w:ins w:id="5" w:author="a"><w:r><w:t>new head</w:t></w:r></w:ins><w:del w:id="6" w:author="a"><w:r><w:delText>old head</w:delText></w:r></w:del><w:commentRangeStart w:id="0"/><w:r><w:commentReference w:id="0"/></w:r></w:p></w:hdr>`), ct: ctHeader},
		tpart{name: "word/footnotes.xml", data: []byte(`<w:footnotes ` + w + `><w:footnote w:id="2"><w:p><w:r><w:rPr><w:rPrChange w:id="7" w:author="a"><w:rPr/></w:rPrChange></w:rPr><w:t>note</w:t></w:r></w:p></w:footnote></w:footnotes>`), ct: ctFootn})
	s, res := mustOpen(t, data)
	if !res.ReadOnly {
		t.Fatal("not read-only")
	}
	cp, _, err := s.EditableCopy()
	if err != nil {
		t.Fatal(err)
	}
	parts := partsOf(t, cp)
	h, f := string(parts["word/header1.xml"]), string(parts["word/footnotes.xml"])
	// The comment anchors of a header are not what makes the document read-only: they stay.
	if strings.Contains(h, "w:ins") || strings.Contains(h, "old head") || !strings.Contains(h, "commentRangeStart") || !strings.Contains(h, "new head") {
		t.Errorf("header1.xml: %s", h)
	}
	if strings.Contains(f, "Change") || !strings.Contains(f, "note") {
		t.Errorf("footnotes.xml: %s", f)
	}
}
