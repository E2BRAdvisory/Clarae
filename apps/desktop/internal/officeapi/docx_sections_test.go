package officeapi

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDocxSectionsThroughTheDispatcher(t *testing.T) {
	const w = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
	body := `<w:p><w:pPr><w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1000" w:right="1100" w:bottom="1200" w:left="1300" w:header="500" w:footer="600" w:gutter="0"/></w:sectPr></w:pPr><w:r><w:t>one</w:t></w:r></w:p>` +
		`<w:p><w:r><w:t>two</w:t></w:r></w:p><w:sectPr><w:type w:val="continuous"/><w:headerReference w:type="default" r:id="rId9"/><w:pgSz w:w="12240" w:h="15840"/><w:cols w:num="2" w:space="360"/></w:sectPr>`
	data := zipOf(t, map[string]string{
		"word/document.xml":            "<w:document " + w + "><w:body>" + body + "</w:body></w:document>",
		"word/_rels/document.xml.rels": `<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId9" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/header" Target="header1.xml"/></Relationships>`,
		"word/header1.xml":             "<w:hdr " + w + "><w:p><w:r><w:t>Top</w:t></w:r></w:p></w:hdr>",
		"docProps/app.xml":             `<Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties"><Pages>3</Pages></Properties>`,
	})
	o := NewOffice()
	a := NewDocxAPI(o)
	open, err := a.OpenDocx(b64(data))
	if err != nil {
		t.Fatal(err)
	}
	if open.ReadOnly || open.Pages != 3 || len(open.Sections) != 2 || open.RenderedBreaks == nil {
		t.Fatalf("open: %+v", open)
	}
	s1, s2 := open.Sections[0], open.Sections[1]
	if s1.ID != "s1" || !s1.Anchored || s1.MarginLeft != 1300 || s1.Header != 500 || s1.PageH != 16838 || s2.Type != "continuous" || !s2.Final || s2.Columns != 2 || s2.ColSpace != 360 {
		t.Errorf("sections %+v", open.Sections)
	}
	if r := s2.HeaderRefs.Default; r == nil || r.Rid != "rId9" || r.Inherited {
		t.Errorf("header refs %+v", s2.HeaderRefs)
	}
	if p, ok := open.HFParts["rId9"]; !ok || !strings.Contains(p.Doc, `"text":"Top"`) {
		t.Errorf("parts %+v", open.HFParts)
	}
	// The wire shape the frontend reads: the page setup is flat in the section, the references are apart.
	raw, _ := json.Marshal(s1)
	for _, k := range []string{`"marginLeft":1300`, `"header":500`, `"headerRefs":{}`, `"anchored":true`} {
		if !strings.Contains(string(raw), k) {
			t.Errorf("%s not in %s", k, raw)
		}
	}
	in := DocxSaveInput{Doc: open.Doc, Sections: []DocxSectionEdit{
		{ID: "s1", MarginLeft: ptr(900), Columns: &DocxColumnsEdit{Num: 2, Widths: []DocxColSpec{{W: 3000, Space: 300}, {W: 5000, Space: 0}}}},
		{ID: "s2", Type: "nextPage", PageNum: &DocxPageNumEdit{Start: ptr(4)}},
	}}
	var saved string
	if err := json.Unmarshal([]byte(call(t, dispatcherOf(t, []any{a}), "SaveDocxFull", open.Token, in)), &saved); err != nil {
		t.Fatal(err)
	}
	re, err := a.OpenDocx(saved)
	if err != nil {
		t.Fatal(err)
	}
	r1, r2 := re.Sections[0], re.Sections[1]
	if r1.MarginLeft != 900 || r1.MarginTop != 1000 || r1.EqualWidth || len(r1.Cols) != 2 || r1.Cols[1].W != 5000 || r2.Type != "nextPage" || r2.PageNumStart == nil || *r2.PageNumStart != 4 || r2.Columns != 2 {
		t.Errorf("reopened %+v", re.Sections)
	}
	// A value out of range refuses the whole call.
	bad := DocxSaveInput{Doc: open.Doc, Sections: []DocxSectionEdit{{ID: "s1", PageW: ptr(5)}}}
	rawBad, _ := json.Marshal([]any{open.Token, bad})
	if _, err := dispatcherOf(t, []any{a}).Call("DocxAPI", "SaveDocxFull", string(rawBad)); err == nil || !strings.HasPrefix(err.Error(), "invalid-document:") {
		t.Errorf("bad edit: %v", err)
	}
}

func ptr[T any](v T) *T { return &v }
