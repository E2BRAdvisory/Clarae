package officeapi

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"clarae/apps/desktop/internal/office/blank"
	"clarae/apps/desktop/internal/office/session"
)

func b64(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

func call(t *testing.T, d interface {
	Call(service, method, args string) (string, error)
}, method string, args ...any) string {
	t.Helper()
	raw, _ := json.Marshal(args)
	out, err := d.Call("DocxAPI", method, string(raw))
	if err != nil {
		t.Fatalf("%s: %v", method, err)
	}
	return out
}

func blankDocx(t *testing.T) string {
	t.Helper()
	data, _, err := blank.Blank("textdoc")
	if err != nil {
		t.Fatal(err)
	}
	return b64(data)
}

func TestDocxThroughTheDispatcher(t *testing.T) {
	o := NewOffice()
	d := dispatcherOf(t, []any{NewDocxAPI(o)})
	var open DocxOpenResult
	if err := json.Unmarshal([]byte(call(t, d, "OpenDocx", blankDocx(t))), &open); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(open.Token, "textdoc-") || open.ReadOnly || open.Section.PageW != 11906 || len(open.Styles) == 0 || o.Sessions().Len() != 1 {
		t.Fatalf("open: %+v", open)
	}
	var doc struct {
		Type    string            `json:"type"`
		Content []json.RawMessage `json:"content"`
	}
	if err := json.Unmarshal([]byte(open.Doc), &doc); err != nil || doc.Type != "doc" || len(doc.Content) == 0 {
		t.Fatalf("doc: %s %v", open.Doc, err)
	}
	// Edit: a heading and a paragraph.
	edited := `{"type":"doc","content":[{"type":"heading","attrs":{"level":1},"content":[{"type":"text","text":"Title"}]},{"type":"paragraph","content":[{"type":"text","text":"Body ","marks":[{"type":"bold"}]},{"type":"text","text":"link","marks":[{"type":"link","attrs":{"href":"https://example.com"}}]}]}]}`
	var saved string
	if err := json.Unmarshal([]byte(call(t, d, "SaveDocx", open.Token, edited)), &saved); err != nil {
		t.Fatal(err)
	}
	// Reopen the saved bytes in a second session.
	var open2 DocxOpenResult
	if err := json.Unmarshal([]byte(call(t, d, "OpenDocx", saved)), &open2); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(open2.Doc, `"text":"Title"`) || !strings.Contains(open2.Doc, `"href":"https://example.com"`) || !strings.Contains(open2.Doc, `"level":1`) {
		t.Errorf("reopened: %s", open2.Doc)
	}
	if o.Sessions().Len() != 2 {
		t.Errorf("%d sessions", o.Sessions().Len())
	}
	call(t, d, "CloseDocx", open.Token)
	call(t, d, "CloseDocx", open.Token) // twice is fine
	call(t, d, "CloseDocx", open2.Token)
	if o.Sessions().Len() != 0 {
		t.Errorf("%d sessions left", o.Sessions().Len())
	}
	if _, err := d.Call("DocxAPI", "SaveDocx", mustJSON(open.Token, edited)); err == nil || !strings.HasPrefix(err.Error(), "no-session:") {
		t.Errorf("save after close: %v", err)
	}
}

func mustJSON(a ...any) string {
	b, _ := json.Marshal(a)
	return string(b)
}

func TestDocxErrorsAndWrongTokens(t *testing.T) {
	o := NewOffice()
	a := NewDocxAPI(o)
	for name, data := range map[string]string{"not base64": "%%%", "not a zip": b64([]byte("nope")), "empty": ""} {
		if _, err := a.OpenDocx(data); err == nil || (!strings.HasPrefix(err.Error(), "invalid") && !strings.HasPrefix(err.Error(), "unsupported")) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := a.OpenDocx(strings.Repeat("A", base64.StdEncoding.EncodedLen(maxDocxBytes)+4)); err == nil || !strings.HasPrefix(err.Error(), "too-large:") {
		t.Errorf("too large: %v", err)
	}
	if o.Sessions().Len() != 0 {
		t.Error("a failed open left a session")
	}
	if _, err := a.SaveDocx("textdoc-nope", `{}`); err == nil || !strings.HasPrefix(err.Error(), "no-session:") {
		t.Errorf("unknown token: %v", err)
	}
	// A session of another kind is no document.
	tok, err := o.Sessions().Open("sheet", fakeSession{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.ReadImage(tok, "rId1"); err == nil || !strings.HasPrefix(err.Error(), "invalid:") {
		t.Errorf("wrong kind: %v", err)
	}
	// Too many sessions.
	small := &Office{sessions: session.NewManager(1)}
	a2 := NewDocxAPI(small)
	if _, err := a2.OpenDocx(blankDocx(t)); err != nil {
		t.Fatal(err)
	}
	if _, err := a2.OpenDocx(blankDocx(t)); err == nil || !strings.HasPrefix(err.Error(), "too-many-sessions:") {
		t.Errorf("cap: %v", err)
	}
}

type fakeSession struct{}

func (fakeSession) Kind() string { return "sheet" }
func (fakeSession) Close() error { return nil }

func TestDocxReadOnlyAndImages(t *testing.T) {
	a := NewDocxAPI(NewOffice())
	// A document with a tracked change the engine does not model (a table property) opens read-only.
	ro := roDocx(t)
	open, err := a.OpenDocx(b64(ro))
	if err != nil || !open.ReadOnly || open.Reason != "revisions" || len(open.Reasons) != 1 {
		t.Fatalf("%+v %v", open, err)
	}
	if _, err := a.SaveDocx(open.Token, open.Doc); err == nil || !strings.HasPrefix(err.Error(), "read-only:") {
		t.Errorf("save: %v", err)
	}
	// An editable one: add a picture, use it, read it back.
	open, err = a.OpenDocx(blankDocx(t))
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 8, 4))
	img.Set(1, 1, color.RGBA{G: 255, A: 255})
	var pngb bytes.Buffer
	_ = png.Encode(&pngb, img)
	added, err := a.AddDocxImage(open.Token, b64(pngb.Bytes()), "image/png")
	if err != nil || added.RID == "" || added.Width != 6 || added.Height != 3 {
		t.Fatalf("%+v %v", added, err)
	}
	if _, err := a.AddDocxImage(open.Token, b64([]byte("x")), "image/png"); err == nil {
		t.Error("garbage picture accepted")
	}
	doc := `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"image","attrs":{"rId":"` + added.RID + `","width":6,"height":3,"alt":"dot"}}]}]}`
	saved, err := a.SaveDocx(open.Token, doc)
	if err != nil {
		t.Fatal(err)
	}
	re, err := a.OpenDocx(saved)
	if err != nil || len(re.Images) != 1 || re.Images[0].ContentType != "image/png" {
		t.Fatalf("%+v %v", re, err)
	}
	got, err := a.ReadImage(re.Token, re.Images[0].RID)
	if err != nil || got.ContentType != "image/png" {
		t.Fatalf("%+v %v", got, err)
	}
	if raw, _ := base64.StdEncoding.DecodeString(got.Data); !bytes.Equal(raw, pngb.Bytes()) {
		t.Error("the picture changed")
	}
	if _, err := a.ReadImage(re.Token, "rId1"); err == nil {
		t.Error("a relationship that is no picture was read")
	}
	if err := a.CloseDocx(open.Token); err != nil {
		t.Error(err)
	}
}

func roDocx(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(n, c string) {
		w, _ := zw.Create(n)
		_, _ = w.Write([]byte(c))
	}
	add("[Content_Types].xml", `<?xml version="1.0"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`)
	add("_rels/.rels", `<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`)
	add("word/document.xml", `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:tbl><w:tblPr><w:tblPrChange w:id="1" w:author="A"><w:tblPr/></w:tblPrChange></w:tblPr><w:tblGrid><w:gridCol w:w="2000"/></w:tblGrid><w:tr><w:tc><w:p><w:r><w:t>x</w:t></w:r></w:p></w:tc></w:tr></w:tbl><w:p/></w:body></w:document>`)
	_ = zw.Close()
	return buf.Bytes()
}

func TestDocxSaveFullAndEditableCopy(t *testing.T) {
	o := NewOffice()
	d := dispatcherOf(t, []any{NewDocxAPI(o)})
	var open DocxOpenResult
	if err := json.Unmarshal([]byte(call(t, d, "OpenDocx", blankDocx(t))), &open); err != nil {
		t.Fatal(err)
	}
	if open.HeaderFooter.Header.Default != nil || open.HeaderFooter.TitlePg {
		t.Fatalf("a blank document has no header: %+v", open.HeaderFooter)
	}
	doc := `{"type":"doc","content":[{"type":"paragraph","attrs":{"spacing":{"before":100},"tabs":[{"pos":720,"align":"left"}]},"content":[{"type":"field","attrs":{"instr":"PAGE","result":"1"}}]}]}`
	in := DocxSaveInput{
		Doc: doc,
		Styles: []DocxStyle{{ID: "Callout", Name: "Callout", Kind: "paragraph", BasedOn: open.Styles[0].ID, PPr: map[string]any{"keepNext": true},
			RPr: map[string]any{"italic": true}}},
		HeaderFooter: &DocxHFInput{TitlePg: true, Header: DocxHFDocs{Default: `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Top"}]}]}`}},
	}
	var saved string
	if err := json.Unmarshal([]byte(call(t, d, "SaveDocxFull", open.Token, in)), &saved); err != nil {
		t.Fatal(err)
	}
	var open2 DocxOpenResult
	if err := json.Unmarshal([]byte(call(t, d, "OpenDocx", saved)), &open2); err != nil {
		t.Fatal(err)
	}
	if !open2.HeaderFooter.TitlePg || open2.HeaderFooter.Header.Default == nil || !strings.Contains(open2.HeaderFooter.Header.Default.Doc, `"text":"Top"`) {
		t.Errorf("header/footer %+v", open2.HeaderFooter)
	}
	if !strings.Contains(open2.Doc, `"instr":"PAGE"`) || !strings.Contains(open2.Doc, `"spacing":{"before":100}`) {
		t.Errorf("doc %s", open2.Doc)
	}
	found := false
	for _, st := range open2.Styles {
		if st.ID == "Callout" && st.PPr["keepNext"] == true && st.RPr["italic"] == true {
			found = true
		}
	}
	if !found {
		t.Errorf("the new style is missing: %+v", open2.Styles)
	}
	// A bad style refuses the whole call.
	bad := DocxSaveInput{Doc: doc, Styles: []DocxStyle{{ID: "X", Name: "X", BasedOn: "Nope"}}}
	raw, _ := json.Marshal([]any{open2.Token, bad})
	if _, err := d.Call("DocxAPI", "SaveDocxFull", string(raw)); err == nil || !strings.HasPrefix(err.Error(), "invalid-document:") {
		t.Errorf("bad style: %v", err)
	}
	// An editable copy of a read-only document.
	a := NewDocxAPI(NewOffice())
	ro, err := a.OpenDocx(b64(roDocx(t)))
	if err != nil || !ro.ReadOnly {
		t.Fatalf("%v %+v", err, ro)
	}
	cp, err := a.EditableCopy(ro.Token)
	if err != nil || len(cp.Lost) == 0 || cp.Lost[0] != "revisions" {
		t.Fatalf("copy: %v %+v", err, cp.Lost)
	}
	o3, err := a.OpenDocx(cp.Data)
	if err != nil || o3.ReadOnly {
		t.Fatalf("the copy is read-only: %v %+v", err, o3.Reasons)
	}
	if _, err := a.EditableCopy("textdoc-nope"); err == nil {
		t.Error("an unknown token")
	}
}

// zipOf makes a .docx from parts (name -> content) with the content types the document needs.
func zipOf(t *testing.T, parts map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(n, c string) {
		w, _ := zw.Create(n)
		_, _ = w.Write([]byte(c))
	}
	add("[Content_Types].xml", `<?xml version="1.0"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/><Override PartName="/word/comments.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.comments+xml"/><Override PartName="/word/footnotes.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.footnotes+xml"/></Types>`)
	add("_rels/.rels", `<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`)
	for n, c := range parts {
		add(n, c)
	}
	_ = zw.Close()
	return buf.Bytes()
}

func TestDocxCommentsNotesAndTrackChangesThroughTheDispatcher(t *testing.T) {
	const w = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"`
	data := zipOf(t, map[string]string{
		"word/document.xml":            `<w:document ` + w + `><w:body><w:p><w:r><w:t xml:space="preserve">See </w:t></w:r><w:commentRangeStart w:id="0"/><w:ins w:id="5" w:author="Ann" w:date="2026-01-01T00:00:00Z"><w:r><w:t>this</w:t></w:r></w:ins><w:commentRangeEnd w:id="0"/><w:r><w:commentReference w:id="0"/></w:r><w:r><w:footnoteReference w:id="1"/></w:r></w:p></w:body></w:document>`,
		"word/_rels/document.xml.rels": `<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/comments" Target="comments.xml"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/footnotes" Target="footnotes.xml"/></Relationships>`,
		"word/comments.xml":            `<w:comments ` + w + `><w:comment w:id="0" w:author="Bob" w:initials="B" w:date="2026-01-02T00:00:00Z"><w:p><w:r><w:t>Why?</w:t></w:r></w:p></w:comment></w:comments>`,
		"word/footnotes.xml":           `<w:footnotes ` + w + `><w:footnote w:id="1"><w:p><w:r><w:footnoteRef/></w:r><w:r><w:t xml:space="preserve"> Because.</w:t></w:r></w:p></w:footnote></w:footnotes>`,
	})
	o := NewOffice()
	d := dispatcherOf(t, []any{NewDocxAPI(o)})
	var open DocxOpenResult
	if err := json.Unmarshal([]byte(call(t, d, "OpenDocx", b64(data))), &open); err != nil {
		t.Fatal(err)
	}
	if open.ReadOnly || len(open.Comments) != 1 || open.Comments[0] != (DocxComment{ID: "0", Author: "Bob", Initials: "B", Date: "2026-01-02T00:00:00Z", Text: "Why?"}) {
		t.Fatalf("open: %+v", open)
	}
	if len(open.Notes.Footnotes) != 1 || open.Notes.Footnotes[0].ID != "1" || !strings.Contains(open.Notes.Footnotes[0].Doc, "Because.") || len(open.Notes.Endnotes) != 0 || open.TrackChanges {
		t.Fatalf("notes: %+v", open.Notes)
	}
	for _, want := range []string{`"type":"insertion"`, `"type":"comment","attrs":{"id":"0"}`, `"type":"footnote_ref"`} {
		if !strings.Contains(open.Doc, want) {
			t.Errorf("doc lacks %s: %s", want, open.Doc)
		}
	}
	// Reply, resolve, edit the note and turn tracking on, in one call.
	on := true
	in := DocxSaveInput{
		Doc: open.Doc,
		Comments: []DocxComment{
			{ID: "0", Author: "Bob", Initials: "B", Date: "2026-01-02T00:00:00Z", Text: "Why?", Done: true},
			{ID: "r", Author: "Ann", Date: "2026-01-03T00:00:00.000Z", Text: "Because.", ParentID: "0", Done: true},
		},
		Notes:        &DocxNotesInput{Footnotes: []DocxNoteInput{{ID: "1", Doc: `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":" Changed."}]}]}`}}},
		TrackChanges: &on,
	}
	var saved string
	if err := json.Unmarshal([]byte(call(t, d, "SaveDocxFull", open.Token, in)), &saved); err != nil {
		t.Fatal(err)
	}
	var re DocxOpenResult
	if err := json.Unmarshal([]byte(call(t, d, "OpenDocx", saved)), &re); err != nil {
		t.Fatal(err)
	}
	if re.ReadOnly || !re.TrackChanges || len(re.Comments) != 2 || re.Comments[1].ParentID != "0" || !re.Comments[0].Done || !strings.Contains(re.Notes.Footnotes[0].Doc, "Changed.") {
		t.Fatalf("reopened: %+v", re)
	}
	// An empty list removes the comments; an absent one keeps them.
	raw, _ := json.Marshal([]any{re.Token, DocxSaveInput{Doc: re.Doc, Comments: []DocxComment{}}})
	out, err := d.Call("DocxAPI", "SaveDocxFull", string(raw))
	if err != nil {
		t.Fatal(err)
	}
	var saved2 string
	_ = json.Unmarshal([]byte(out), &saved2)
	var re2 DocxOpenResult
	if err := json.Unmarshal([]byte(call(t, d, "OpenDocx", saved2)), &re2); err != nil || len(re2.Comments) != 0 {
		t.Fatalf("%v %+v", err, re2.Comments)
	}
	// A bad comment list is refused with a code.
	raw, _ = json.Marshal([]any{re2.Token, DocxSaveInput{Doc: re2.Doc, Comments: []DocxComment{{ID: "a", Text: "x", ParentID: "nope"}}}})
	if _, err := d.Call("DocxAPI", "SaveDocxFull", string(raw)); err == nil || !strings.HasPrefix(err.Error(), "invalid-document:") {
		t.Errorf("bad comments: %v", err)
	}
}
