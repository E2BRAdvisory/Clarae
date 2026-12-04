package docx

// Regression tests for the review of the docx engine (vertical merge, numbering).

import (
	"encoding/json"
	"strings"
	"testing"
)

const regNS = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`

func regDocx(t *testing.T, body string) []byte {
	return buildDocx(t, pkgRels,
		tpart{name: "word/document.xml", data: []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:document ` + regNS + `><w:body>` + body + `<w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440" w:header="708" w:footer="708" w:gutter="0"/></w:sectPr></w:body></w:document>`), ct: ctDoc},
	)
}

func regSaveEdited(t *testing.T, data []byte) string {
	s, res, err := Open(data, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if res.ReadOnly {
		t.Fatalf("read-only: %v", res.Reasons)
	}
	res.Doc.Content = append(res.Doc.Content, &Node{Type: NodeParagraph, Content: []*Node{{Type: NodeText, Text: "added"}}})
	js, _ := json.Marshal(res.Doc)
	out, err := s.Save(js)
	if err != nil {
		t.Fatal(err)
	}
	return docXML(t, out)
}

func TestRegressionVMergeContinuationLost(t *testing.T) {
	body := `<w:tbl><w:tblPr><w:tblW w:w="0" w:type="auto"/></w:tblPr><w:tblGrid><w:gridCol w:w="2000"/><w:gridCol w:w="2000"/></w:tblGrid>` +
		`<w:tr><w:tc><w:tcPr><w:tcW w:w="2000" w:type="dxa"/><w:vMerge w:val="restart"/><w:shd w:val="clear" w:color="auto" w:fill="FFFF00"/></w:tcPr><w:p><w:r><w:t>Tall</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>B1</w:t></w:r></w:p></w:tc></w:tr>` +
		`<w:tr><w:tc><w:tcPr><w:tcW w:w="2000" w:type="dxa"/><w:vMerge/><w:tcBorders><w:bottom w:val="double" w:sz="12" w:space="0" w:color="FF0000"/></w:tcBorders><w:shd w:val="clear" w:color="auto" w:fill="FFFF00"/></w:tcPr><w:p><w:bookmarkStart w:id="7" w:name="target"/><w:bookmarkEnd w:id="7"/></w:p></w:tc><w:tc><w:p><w:r><w:t>B2</w:t></w:r></w:p></w:tc></w:tr></w:tbl><w:p><w:hyperlink w:anchor="target"><w:r><w:t>go</w:t></w:r></w:hyperlink></w:p>`
	x := regSaveEdited(t, regDocx(t, body))
	t.Log(x)
	if !strings.Contains(x, `w:val="double"`) {
		t.Errorf("the bottom border of the continuation cell was dropped")
	}
	if strings.Count(x, "FFFF00") < 2 {
		t.Errorf("the shading of the continuation cell was dropped")
	}
	if !strings.Contains(x, "bookmarkStart") {
		t.Errorf("the bookmark in the continuation cell was dropped")
	}
}

func TestRegressionNumberingGrowsPerSave(t *testing.T) {
	data := regDocx(t, `<w:p><w:r><w:t>x</w:t></w:r></w:p>`)
	s, res, err := Open(data, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	list := &Node{Type: NodeOrderedList, Content: []*Node{{Type: NodeListItem, Content: []*Node{para("one")}}}}
	res.Doc.Content = append(res.Doc.Content, list)
	var out []byte
	for i := 0; i < 5; i++ {
		res.Doc.Content = append(res.Doc.Content, para("edit"))
		js, _ := json.Marshal(res.Doc)
		if out, err = s.Save(js); err != nil {
			t.Fatal(err)
		}
	}
	num := string(partsOf(t, out)["word/numbering.xml"])
	n := strings.Count(num, "<w:abstractNum ")
	t.Logf("abstractNum after 5 saves of one list: %d", n)
	if n > 1 {
		t.Fatalf("each save added a list definition: %d", n)
	}
}

func TestRegressionNumIdMacAtCleanupOrder(t *testing.T) {
	numXML := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:numbering ` + regNS + `><w:abstractNum w:abstractNumId="0"><w:lvl w:ilvl="0"><w:start w:val="1"/><w:numFmt w:val="decimal"/><w:lvlText w:val="%1."/></w:lvl></w:abstractNum><w:num w:numId="1"><w:abstractNumId w:val="0"/></w:num><w:numIdMacAtCleanup w:val="1"/></w:numbering>`
	data := buildDocx(t, tpart{name: "_rels/.rels", data: pkgRels.data},
		tpart{name: "word/document.xml", data: []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:document ` + regNS + `><w:body><w:p><w:r><w:t>x</w:t></w:r></w:p></w:body></w:document>`), ct: ctDoc},
		tpart{name: "word/_rels/document.xml.rels", data: []byte(relsHead + rel("rId2", "numbering", "numbering.xml", false) + "</Relationships>")},
		tpart{name: "word/numbering.xml", data: []byte(numXML), ct: ctNum})
	s, res, err := Open(data, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	res.Doc.Content = append(res.Doc.Content, &Node{Type: NodeBulletList, Content: []*Node{{Type: NodeListItem, Content: []*Node{para("b")}}}})
	js, _ := json.Marshal(res.Doc)
	out, err := s.Save(js)
	if err != nil {
		t.Fatal(err)
	}
	num := string(partsOf(t, out)["word/numbering.xml"])
	t.Log(num)
	if strings.Index(num, "numIdMacAtCleanup") < strings.LastIndex(num, "<w:num ") {
		t.Fatalf("w:num written after w:numIdMacAtCleanup (CT_Numbering sequence)")
	}
}

func countMedia(t *testing.T, out []byte) int {
	t.Helper()
	n := 0
	for name := range partsOf(t, out) {
		if strings.HasPrefix(name, "word/media/") {
			n++
		}
	}
	return n
}

// Insert a picture, undo, autosave, redo, save: the second Save used to fail for ever because the
// first one had dropped the relationship the restored node refers to.
func TestRegressionUndoRedoOfAnAddedImage(t *testing.T) {
	s, res := mustOpen(t, basicDocx(t))
	base := countMedia(t, mustSave(t, s, res.Doc))
	added, err := s.AddImage(tinyPNG(t, 40, 20), "image/png")
	if err != nil {
		t.Fatal(err)
	}
	withImg := &Node{Type: NodeParagraph, Content: []*Node{{Type: NodeImage, Attrs: map[string]any{"rId": added.RID, "width": added.Width, "height": added.Height}}}}
	res.Doc.Content = append(res.Doc.Content, withImg)
	out1 := mustSave(t, s, res.Doc)
	if countMedia(t, out1) != base+1 {
		t.Fatalf("the picture is not written")
	}
	res.Doc.Content = res.Doc.Content[:len(res.Doc.Content)-1] // undo
	if got := countMedia(t, mustSave(t, s, res.Doc)); got != base {
		t.Fatalf("%d media parts after undo, want %d", got, base)
	}
	// A new picture and a hyperlink must not reuse the id held back.
	other, err := s.AddImage(tinyPNG(t, 3, 3), "image/png")
	if err != nil || other.RID == added.RID {
		t.Fatalf("second AddImage: %+v %v", other, err)
	}
	res.Doc.Content = append(res.Doc.Content, withImg) // redo
	out := mustSave(t, s, res.Doc)
	if countMedia(t, out) != base+1 {
		t.Fatalf("the picture is not written again")
	}
	checkPackage(t, out)
	s2, res2 := mustOpen(t, out)
	imgs := findAll(res2.Doc, NodeImage)
	if len(imgs) == 0 {
		t.Fatal("no image after reopen")
	}
	if _, _, err := s2.ReadImage(imgs[len(imgs)-1].str("rId")); err != nil {
		t.Fatalf("ReadImage: %v", err)
	}
	// Closing the session releases what it held back.
	_ = s.Close()
}

// An original picture removed, saved and restored by an undo keeps its part and relationship.
func TestRegressionUndoRedoOfAnOriginalImage(t *testing.T) {
	s, res := mustOpen(t, basicDocx(t))
	full := mustSave(t, s, res.Doc)
	n := countMedia(t, full)
	saved := res.Doc.Content
	var kept []*Node
	for _, c := range saved {
		if len(findAll(c, NodeImage)) == 0 {
			kept = append(kept, c)
		}
	}
	if len(kept) == len(saved) {
		t.Skip("no image in the fixture")
	}
	res.Doc.Content = kept
	mustSave(t, s, res.Doc)
	res.Doc.Content = saved
	out := mustSave(t, s, res.Doc)
	if countMedia(t, out) != n {
		t.Errorf("media parts %d, want %d", countMedia(t, out), n)
	}
	_, res2 := mustOpen(t, out)
	if len(findAll(res2.Doc, NodeImage)) != len(findAll(res.Doc, NodeImage)) {
		t.Error("the original picture is gone")
	}
}
