package docx

import (
	"bytes"
	"strings"
	"testing"
)

const wNS = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`

func hfPartXML(root, text string) []byte {
	return []byte("<w:" + root + " " + wNS + "><w:p><w:r><w:t>" + text + "</w:t></w:r></w:p></w:" + root + ">")
}

// sectionsBody is a document of three sections: A4 portrait with its own header and footer and the page
// numbers restarting at 5 in lower roman; a continuous landscape one in two columns; and the last, with a
// first-page header of its own.
const sectionsBody = `<w:p><w:r><w:t>one</w:t></w:r></w:p>` +
	`<w:p><w:pPr><w:sectPr><w:headerReference w:type="default" r:id="rId20"/><w:footerReference w:type="default" r:id="rId22"/>` +
	`<w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1000" w:right="1100" w:bottom="1200" w:left="1300" w:header="500" w:footer="600" w:gutter="0"/>` +
	`<w:pgNumType w:start="5" w:fmt="lowerRoman"/><w:docGrid w:linePitch="360"/></w:sectPr></w:pPr><w:r><w:t>end of one</w:t></w:r></w:p>` +
	`<w:p><w:r><w:t>two a</w:t></w:r><w:r><w:lastRenderedPageBreak/><w:t>two b</w:t></w:r></w:p>` +
	`<w:p><w:pPr><w:sectPr><w:type w:val="continuous"/><w:pgSz w:w="16838" w:h="11906" w:orient="landscape"/>` +
	`<w:cols w:num="2" w:space="360" w:sep="1"/></w:sectPr></w:pPr><w:r><w:t>end of two</w:t></w:r></w:p>` +
	`<w:p><w:r><w:t>three</w:t></w:r></w:p>` +
	`<w:sectPr><w:headerReference w:type="first" r:id="rId21"/><w:pgSz w:w="12240" w:h="15840"/><w:titlePg/></w:sectPr>`

func sectionsDocx(t testing.TB) []byte {
	t.Helper()
	rels := relsHead + rel("rId20", "header", "header1.xml", false) + rel("rId21", "header", "header2.xml", false) +
		rel("rId22", "footer", "footer1.xml", false) + "</Relationships>"
	app := `<Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties"><Pages>7</Pages></Properties>`
	return simpleDocx(t, sectionsBody,
		tpart{name: "word/_rels/document.xml.rels", data: []byte(rels)},
		tpart{name: "word/header1.xml", data: hfPartXML("hdr", "H1"), ct: ctHeader},
		tpart{name: "word/header2.xml", data: hfPartXML("hdr", "H2 first"), ct: ctHeader},
		tpart{name: "word/footer1.xml", data: hfPartXML("ftr", "F1"), ct: "application/vnd.openxmlformats-officedocument.wordprocessingml.footer+xml"},
		tpart{name: "docProps/app.xml", data: []byte(app), ct: "application/vnd.openxmlformats-officedocument.extended-properties+xml"},
	)
}

func ip(v int) *int   { return &v }
func bp(v bool) *bool { return &v }

func saveOpt(t testing.TB, s *Session, doc *Node, opt SaveOptions) []byte {
	t.Helper()
	out, err := s.SaveWith(mustJSON(t, doc), opt)
	if err != nil {
		t.Fatalf("SaveWith: %v", err)
	}
	checkPackage(t, out)
	return out
}

func sectAttrs(doc *Node) []string {
	var ids []string
	walkDoc(doc, func(n *Node) {
		if id := n.str("sect"); id != "" {
			ids = append(ids, id+":"+plain(n))
		}
	})
	return ids
}

func headerRid(s SectionInfo) string {
	if s.HeaderRefs.Default == nil {
		return ""
	}
	return s.HeaderRefs.Default.Rid
}

func TestSectionsAreListed(t *testing.T) {
	_, res := mustOpen(t, sectionsDocx(t))
	if len(res.Sections) != 3 {
		t.Fatalf("sections %+v", res.Sections)
	}
	s1, s2, s3 := res.Sections[0], res.Sections[1], res.Sections[2]
	if s1.ID != "s1" || s1.Type != "nextPage" || s1.PageW != 11906 || s1.PageH != 16838 || s1.MarginTop != 1000 || s1.MarginRight != 1100 ||
		s1.MarginBottom != 1200 || s1.MarginLeft != 1300 || s1.Header != 500 || s1.Footer != 600 || s1.Landscape || s1.Columns != 1 ||
		s1.PageNumStart == nil || *s1.PageNumStart != 5 || s1.PageNumFmt != "lowerRoman" || !s1.Anchored || s1.Final || s1.TitlePg {
		t.Errorf("s1 %+v", s1)
	}
	if s2.Type != "continuous" || !s2.Landscape || s2.PageW != 16838 || s2.Columns != 2 || s2.ColSpace != 360 || !s2.ColSep || !s2.EqualWidth ||
		s2.PageNumStart != nil || !s2.Anchored {
		t.Errorf("s2 %+v", s2)
	}
	if !s3.Final || s3.Anchored || !s3.TitlePg || s3.PageW != 12240 {
		t.Errorf("s3 %+v", s3)
	}
	if r := s1.HeaderRefs.Default; r == nil || r.Rid != "rId20" || r.Inherited {
		t.Errorf("s1 header %+v", r)
	}
	if r := s2.HeaderRefs.Default; r == nil || r.Rid != "rId20" || !r.Inherited {
		t.Errorf("s2 header %+v", r)
	}
	if r := s3.HeaderRefs.Default; r == nil || r.Rid != "rId20" || !r.Inherited {
		t.Errorf("s3 default header %+v", r)
	}
	if r := s3.HeaderRefs.First; r == nil || r.Rid != "rId21" || r.Inherited {
		t.Errorf("s3 first header %+v", r)
	}
	if r := s3.FooterRefs.Default; r == nil || r.Rid != "rId22" || !r.Inherited {
		t.Errorf("s3 footer %+v", r)
	}
	for rid, want := range map[string]string{"rId20": "H1", "rId21": "H2 first", "rId22": "F1"} {
		p, ok := res.HFParts[rid]
		if !ok || p.Doc == nil || p.Locked || plain(p.Doc) != want {
			t.Errorf("part %s: %+v (want %q)", rid, p, want)
		}
	}
	if got := sectAttrs(res.Doc); strings.Join(got, "|") != "s1:end of one|s2:end of two" {
		t.Errorf("sect attributes %v", got)
	}
	if res.Pages != 7 {
		t.Errorf("pages %d", res.Pages)
	}
	// The break is in the third paragraph (ordinal 2), after the 5 characters of "two a".
	if len(res.RenderedBreaks) != 1 || res.RenderedBreaks[0].Para != 2 || res.RenderedBreaks[0].Offset != 5 {
		t.Errorf("rendered breaks %+v", res.RenderedBreaks)
	}
	if res.Section.PageW != 12240 || res.Section.Landscape {
		t.Errorf("Section is the last one: %+v", res.Section)
	}
}

func TestSectionsRoundTripUntouched(t *testing.T) {
	data := sectionsDocx(t)
	s, res := mustOpen(t, data)
	if out := mustSave(t, s, res.Doc); !bytes.Equal(out, data) {
		t.Errorf("an unchanged document did not come back byte for byte")
	}
	// A frontend whose schema drops the "sect" attribute is not editing either.
	stripSectAttr(res.Doc)
	if out := mustSave(t, s, res.Doc); !bytes.Equal(out, data) {
		t.Errorf("a document without the sect attributes did not come back byte for byte")
	}
	// An edit of the text keeps every section, found by the node the paragraph carried.
	res.Doc.Content[0].Content[0].Text = "one!"
	out := saveOpt(t, s, res.Doc, SaveOptions{})
	_, r2 := mustOpen(t, out)
	if len(r2.Sections) != 3 || !r2.Sections[1].Anchored || r2.Sections[1].Type != "continuous" || r2.Sections[0].MarginLeft != 1300 {
		t.Errorf("after a text edit: %+v", r2.Sections)
	}
	if !strings.Contains(docXML(t, out), "docGrid") {
		t.Errorf("the unmodelled children of w:sectPr were lost")
	}
}

func TestSectionsEditWritesOnlyWhatIsGiven(t *testing.T) {
	s, res := mustOpen(t, sectionsDocx(t))
	edits := []SectionEdit{
		{ID: "s1", MarginLeft: ip(900), Columns: &ColumnsEdit{Num: 3, Space: ip(200), Sep: true}, Type: "oddPage"},
		{ID: "s2", PageNum: &PageNumEdit{Start: ip(1)}, Landscape: bp(false), PageW: ip(11906), PageH: ip(16838)},
		{ID: "s3", MarginTop: ip(700), Columns: &ColumnsEdit{Num: 2, Widths: []ColSpec{{W: 3000, Space: 400}, {W: 6000, Space: 0}}}},
	}
	out := saveOpt(t, s, res.Doc, SaveOptions{Sections: edits})
	s2, r2 := mustOpen(t, out)
	a, b, c := r2.Sections[0], r2.Sections[1], r2.Sections[2]
	if a.MarginLeft != 900 || a.MarginTop != 1000 || a.MarginRight != 1100 || a.Header != 500 || a.Columns != 3 || a.ColSpace != 200 || !a.ColSep || a.Type != "oddPage" ||
		a.PageNumStart == nil || *a.PageNumStart != 5 || a.PageNumFmt != "lowerRoman" || headerRid(a) != "rId20" {
		t.Errorf("s1 %+v", a)
	}
	if b.Landscape || b.PageW != 11906 || b.PageH != 16838 || b.PageNumStart == nil || *b.PageNumStart != 1 || b.Columns != 2 || b.Type != "continuous" {
		t.Errorf("s2 %+v", b)
	}
	if c.MarginTop != 700 || c.EqualWidth || len(c.Cols) != 2 || c.Cols[0].W != 3000 || c.Cols[1].W != 6000 || c.Cols[0].Space != 400 || !c.TitlePg || c.PageW != 12240 {
		t.Errorf("s3 %+v", c)
	}
	if !strings.Contains(docXML(t, out), "docGrid") {
		t.Errorf("docGrid lost")
	}
	orig := partsOf(t, sectionsDocx(t))
	got := partsOf(t, out)
	for _, n := range []string{"word/header1.xml", "word/footer1.xml", "docProps/app.xml"} {
		if !bytes.Equal(orig[n], got[n]) {
			t.Errorf("%s changed", n)
		}
	}
	// A later save without edits keeps what the earlier one wrote (the opaque entries still hold the old nodes).
	res.Doc.Content[0].Content[0].Text = "uno"
	out2 := saveOpt(t, s, res.Doc, SaveOptions{})
	_, r3 := mustOpen(t, out2)
	if r3.Sections[0].MarginLeft != 900 || r3.Sections[0].Columns != 3 || r3.Sections[2].MarginTop != 700 || r3.Sections[1].PageNumStart == nil {
		t.Errorf("a later save lost the edits: %+v", r3.Sections)
	}
	// An edit that changes nothing writes nothing.
	_, r4 := mustOpen(t, out)
	o4, err := s2.SaveWith(mustJSON(t, r4.Doc), SaveOptions{Sections: []SectionEdit{{ID: "s1", MarginLeft: ip(900)}, {ID: "s3", MarginTop: ip(700)}}})
	if err != nil || !bytes.Equal(o4, out) {
		t.Errorf("a no-op edit rewrote the package: %v", err)
	}
}

func TestSectionBreakInsertAndRemove(t *testing.T) {
	s, res := mustOpen(t, sectionsDocx(t))
	doc := res.Doc
	last := doc.Content[len(doc.Content)-1]
	if plain(last) != "three" {
		t.Fatalf("last paragraph %q", plain(last))
	}
	last.set("sect", "n1")
	doc.Content = append(doc.Content, para("after the break"))
	out := saveOpt(t, s, doc, SaveOptions{Sections: []SectionEdit{
		{ID: "n1", PageW: ip(10000)},
		{ID: "s3", Type: "continuous", PageW: ip(8000), PageH: ip(12000)},
	}})
	_, r2 := mustOpen(t, out)
	if len(r2.Sections) != 4 {
		t.Fatalf("sections %+v", r2.Sections)
	}
	n, f := r2.Sections[2], r2.Sections[3]
	if n.PageW != 10000 || n.PageH != 15840 || !n.TitlePg || n.Type != "nextPage" || !n.Anchored || n.HeaderRefs.First == nil || n.HeaderRefs.First.Rid != "rId21" {
		t.Errorf("new section %+v", n)
	}
	if !f.Final || f.PageW != 8000 || f.Type != "continuous" || !f.TitlePg {
		t.Errorf("last section %+v", f)
	}
	if got := sectAttrs(r2.Doc); len(got) != 3 || got[2] != "s3:three" {
		t.Errorf("sect attributes %v", got)
	}
	// The new id is known to the session now and survives a text edit.
	doc.Content[len(doc.Content)-1].Content[0].Text = "tail"
	out2 := saveOpt(t, s, doc, SaveOptions{})
	_, r3 := mustOpen(t, out2)
	if len(r3.Sections) != 4 || r3.Sections[2].PageW != 10000 {
		t.Errorf("after a text edit %+v", r3.Sections)
	}
	// Remove the break of the first section: its text joins the second.
	s4, r4 := mustOpen(t, sectionsDocx(t))
	out3 := saveOpt(t, s4, r4.Doc, SaveOptions{Sections: []SectionEdit{{ID: "s1", Remove: true}}})
	_, r5 := mustOpen(t, out3)
	if len(r5.Sections) != 2 || r5.Sections[0].Type != "continuous" || r5.Pages != 7 {
		t.Errorf("after the removal %+v", r5.Sections)
	}
	// The frontend drops the attribute with the break: a later save keeps it removed.
	brk := r4.Doc.Content[1]
	if brk.str("sect") != "s1" {
		t.Fatalf("paragraph %q does not carry s1", plain(brk))
	}
	delete(brk.Attrs, "sect")
	r4.Doc.Content[0].Content[0].Text = "x"
	out4 := saveOpt(t, s4, r4.Doc, SaveOptions{})
	if _, r6 := mustOpen(t, out4); len(r6.Sections) != 2 {
		t.Errorf("the removed break came back: %+v", r6.Sections)
	}
	// An undo brings the id back on the paragraph: the section is in the file again, with its properties.
	brk.set("sect", "s1")
	out5 := saveOpt(t, s4, r4.Doc, SaveOptions{})
	_, r7 := mustOpen(t, out5)
	if len(r7.Sections) != 3 || !r7.Sections[0].Anchored || r7.Sections[0].MarginLeft != 1300 || r7.Sections[0].PageNumStart == nil ||
		*r7.Sections[0].PageNumStart != 5 || r7.Sections[0].HeaderRefs.Default == nil {
		t.Errorf("the restored section %+v", r7.Sections)
	}
	// ... and it is a normal section again: removable and editable.
	out6 := saveOpt(t, s4, r4.Doc, SaveOptions{Sections: []SectionEdit{{ID: "s1", MarginLeft: ip(800)}}})
	if _, r8 := mustOpen(t, out6); len(r8.Sections) != 3 || r8.Sections[0].MarginLeft != 800 {
		t.Errorf("edit after the restore %+v", r8.Sections)
	}
}

func TestSectionBreakCopyKeepsSharedHeadersSafe(t *testing.T) {
	s, res := mustOpen(t, sectionsDocx(t))
	doc := res.Doc
	doc.Content[len(doc.Content)-1].set("sect", "n1")
	doc.Content = append(doc.Content, para("tail"))
	hf := &HFInput{TitlePg: true, Header: HFDocs{First: []byte(`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"new first"}]}]}`)}}
	out := saveOpt(t, s, doc, SaveOptions{HeaderFooter: hf, Sections: []SectionEdit{{ID: "n1"}}})
	_, r2 := mustOpen(t, out)
	n, f := r2.Sections[2], r2.Sections[3]
	if n.HeaderRefs.First == nil || f.HeaderRefs.First == nil || n.HeaderRefs.First.Rid == f.HeaderRefs.First.Rid {
		t.Fatalf("the part must be copied, not shared: %+v / %+v", n.HeaderRefs.First, f.HeaderRefs.First)
	}
	if plain(r2.HFParts[n.HeaderRefs.First.Rid].Doc) != "H2 first" || plain(r2.HFParts[f.HeaderRefs.First.Rid].Doc) != "new first" {
		t.Errorf("parts %q / %q", plain(r2.HFParts[n.HeaderRefs.First.Rid].Doc), plain(r2.HFParts[f.HeaderRefs.First.Rid].Doc))
	}
}

func TestSectionEditsAreValidated(t *testing.T) {
	s, res := mustOpen(t, sectionsDocx(t))
	bad := [][]SectionEdit{
		{{ID: ""}},
		{{ID: "s1"}, {ID: "s1"}},
		{{ID: "s1", PageW: ip(100)}},
		{{ID: "s1", PageH: ip(200000)}},
		{{ID: "s1", MarginLeft: ip(-1)}},
		{{ID: "s1", MarginLeft: ip(6000)}},
		{{ID: "s1", Columns: &ColumnsEdit{Num: 13}}},
		{{ID: "s1", Columns: &ColumnsEdit{Num: 2, Widths: []ColSpec{{W: 1}}}}},
		{{ID: "s1", Type: "sideways"}},
		{{ID: "s3", Remove: true}},
		{{ID: "s1", PageNum: &PageNumEdit{Fmt: "a b"}}},
	}
	for i, e := range bad {
		if _, err := s.SaveWith(mustJSON(t, res.Doc), SaveOptions{Sections: e}); err == nil {
			t.Errorf("case %d accepted", i)
		}
	}
	many := make([]SectionEdit, MaxSections+1)
	for i := range many {
		many[i].ID = "n" + string(rune('a'+i%26)) + string(rune('a'+i/26%26)) + string(rune('a'+i/676))
	}
	if _, err := s.SaveWith(mustJSON(t, res.Doc), SaveOptions{Sections: many}); err == nil {
		t.Errorf("too many edits accepted")
	}
	if out := mustSave(t, s, res.Doc); !bytes.Equal(out, sectionsDocx(t)) {
		t.Errorf("a refused save left a trace")
	}
}

func TestSectionValuesOutOfRangeFallBack(t *testing.T) {
	body := `<w:p><w:r><w:t>x</w:t></w:r></w:p><w:sectPr><w:pgSz w:w="5" w:h="99999999"/><w:pgMar w:top="900000" w:right="-3" w:bottom="1" w:left="1" w:header="1" w:footer="1" w:gutter="x"/><w:cols w:num="99"/></w:sectPr>`
	_, res := mustOpen(t, simpleDocx(t, body))
	sc := res.Sections[0]
	if sc.PageW != 12240 || sc.PageH != 15840 || sc.MarginTop > 7920 || sc.MarginRight != 1440 || sc.Columns != 1 || sc.Gutter != 0 {
		t.Errorf("not clamped: %+v", sc)
	}
	for _, w := range []string{WarnPageSize, WarnMargin, WarnColumns, WarnValue} {
		found := false
		for _, g := range sc.Warnings {
			found = found || g == w
		}
		if !found {
			t.Errorf("no %q warning in %v", w, sc.Warnings)
		}
	}
}

func TestSectionsOfADocumentWithoutSectPr(t *testing.T) {
	s, res := mustOpen(t, simpleDocx(t, `<w:p><w:r><w:t>x</w:t></w:r></w:p>`))
	if len(res.Sections) != 1 || !res.Sections[0].Final || res.Sections[0].PageW != 12240 {
		t.Fatalf("sections %+v", res.Sections)
	}
	out := saveOpt(t, s, res.Doc, SaveOptions{Sections: []SectionEdit{{ID: "s1", PageW: ip(11906), PageH: ip(16838), MarginTop: ip(1134)}}})
	_, r2 := mustOpen(t, out)
	if r2.Sections[0].PageW != 11906 || r2.Sections[0].MarginTop != 1134 || r2.Sections[0].MarginLeft != 1440 {
		t.Errorf("%+v", r2.Sections[0])
	}
}

func FuzzSections(f *testing.F) {
	f.Add(sectionsDocx(f))
	f.Add([]byte(`<w:sectPr><w:pgSz w:w="1" w:h="x"/><w:cols w:num="3"><w:col w:w="1"/></w:cols></w:sectPr>`))
	f.Fuzz(func(t *testing.T, data []byte) {
		watchdog(t, func() {
			pkg := data
			if !bytes.HasPrefix(data, []byte("PK")) {
				pkg = simpleDocx(t, `<w:p><w:pPr>`+string(data)+`</w:pPr><w:r><w:t>x</w:t></w:r></w:p>`+string(data))
			}
			s, res, err := Open(pkg, DefaultLimits())
			if err != nil {
				return
			}
			if len(res.Sections) == 0 || !res.Sections[len(res.Sections)-1].Final {
				t.Fatalf("no last section")
			}
			for _, sc := range res.Sections {
				if sc.PageW < minPageTwips || sc.PageW > maxPageTwips || sc.PageH < minPageTwips || sc.PageH > maxPageTwips ||
					sc.Columns < 1 || sc.Columns > MaxSectionColumns || sc.MarginLeft > sc.PageW/2 || sc.MarginTop > sc.PageH/2 {
					t.Fatalf("section out of limits: %+v", sc)
				}
			}
			if res.ReadOnly {
				return
			}
			var edits []SectionEdit
			for _, sc := range res.Sections {
				edits = append(edits, SectionEdit{ID: sc.ID, MarginLeft: ip(100), Columns: &ColumnsEdit{Num: 2}, Type: "continuous"})
			}
			if _, err := s.SaveWith(mustJSON(t, res.Doc), SaveOptions{Sections: edits}); err != nil && !strings.Contains(err.Error(), ":") {
				t.Fatalf("error without a code: %v", err)
			}
		})
	})
}
