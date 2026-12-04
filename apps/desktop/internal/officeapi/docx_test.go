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
	// A document with a tracked insertion opens read-only.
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
	add("word/document.xml", `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:ins w:id="1" w:author="A"><w:r><w:t>x</w:t></w:r></w:ins></w:p></w:body></w:document>`)
	_ = zw.Close()
	return buf.Bytes()
}
