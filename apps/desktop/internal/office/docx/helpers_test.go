package docx

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"clarae/apps/desktop/internal/office/opc"
)

type tpart struct {
	name string
	data []byte
	ct   string // content type override; "" uses the default of the extension
}

const (
	ctDoc      = "application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"
	ctStyles   = "application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"
	ctNum      = "application/vnd.openxmlformats-officedocument.wordprocessingml.numbering+xml"
	ctSettings = "application/vnd.openxmlformats-officedocument.wordprocessingml.settings+xml"
	ctHeader   = "application/vnd.openxmlformats-officedocument.wordprocessingml.header+xml"
	ctFootn    = "application/vnd.openxmlformats-officedocument.wordprocessingml.footnotes+xml"
	ctComments = "application/vnd.openxmlformats-officedocument.wordprocessingml.comments+xml"
)

func td(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// buildDocx zips parts, generating [Content_Types].xml (the first entry) from them.
func buildDocx(t testing.TB, parts ...tpart) []byte {
	t.Helper()
	var ct bytes.Buffer
	ct.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Default Extension="png" ContentType="image/png"/>`)
	for _, p := range parts {
		if p.ct != "" {
			ct.WriteString(`<Override PartName="/` + p.name + `" ContentType="` + p.ct + `"/>`)
		}
	}
	ct.WriteString("</Types>")
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name string, data []byte) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(data)
	}
	add("[Content_Types].xml", ct.Bytes())
	for _, p := range parts {
		add(p.name, p.data)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func tinyPNG(t testing.TB, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := 0; x < w; x++ {
		for y := 0; y < h; y++ {
			img.Set(x, y, color.RGBA{R: 200, A: 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

const relsHead = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`

func rel(id, typ, target string, external bool) string {
	s := `<Relationship Id="` + id + `" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/` + typ + `" Target="` + strings.ReplaceAll(target, "&", "&amp;") + `"`
	if external {
		s += ` TargetMode="External"`
	}
	return s + "/>"
}

var pkgRels = tpart{name: "_rels/.rels", data: []byte(relsHead + rel("rId1", "officeDocument", "word/document.xml", false) + "</Relationships>")}

// basicDocx is a document the way Word writes one: styles, numbering, settings, a header, footnotes,
// a theme, custom XML, a picture and a hyperlink.
func basicDocx(t testing.TB) []byte {
	t.Helper()
	return buildDocx(t,
		pkgRels,
		tpart{name: "word/document.xml", data: td(t, "word_basic.document.xml"), ct: ctDoc},
		tpart{name: "word/_rels/document.xml.rels", data: []byte(relsHead +
			rel("rId1", "styles", "styles.xml", false) + rel("rId2", "numbering", "numbering.xml", false) +
			rel("rId3", "settings", "settings.xml", false) + rel("rId4", "footnotes", "footnotes.xml", false) +
			rel("rId10", "hyperlink", "https://example.com/a?b=1&c=2", true) + rel("rId11", "image", "media/dot.png", false) +
			rel("rId20", "header", "header1.xml", false) + "</Relationships>")},
		tpart{name: "word/styles.xml", data: td(t, "word_basic.styles.xml"), ct: ctStyles},
		tpart{name: "word/numbering.xml", data: td(t, "word_basic.numbering.xml"), ct: ctNum},
		tpart{name: "word/settings.xml", data: td(t, "word_basic.settings.xml"), ct: ctSettings},
		tpart{name: "word/header1.xml", data: td(t, "word_basic.header1.xml"), ct: ctHeader},
		tpart{name: "word/footnotes.xml", data: td(t, "word_basic.footnotes.xml"), ct: ctFootn},
		tpart{name: "word/theme/theme1.xml", data: []byte(`<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" name="Office"><a:themeElements/></a:theme>`), ct: "application/vnd.openxmlformats-officedocument.theme+xml"},
		tpart{name: "customXml/item1.xml", data: []byte(`<root xmlns="urn:custom"><v>1</v></root>`)},
		tpart{name: "word/media/dot.png", data: tinyPNG(t, 4, 2)},
		tpart{name: "docProps/core.xml", data: []byte(`<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties"/>`), ct: "application/vnd.openxmlformats-package.core-properties+xml"},
	)
}

// simpleDocx wraps body XML (inside w:body) in a minimal package, with the given extra parts.
func simpleDocx(t testing.TB, body string, extra ...tpart) []byte {
	t.Helper()
	doc := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:wps="http://schemas.microsoft.com/office/word/2010/wordprocessingShape" xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006" xmlns:m="http://schemas.openxmlformats.org/officeDocument/2006/math" xmlns:v="urn:schemas-microsoft-com:vml"><w:body>` + body + `</w:body></w:document>`
	parts := []tpart{pkgRels, {name: "word/document.xml", data: []byte(doc), ct: ctDoc}}
	hasRels := false
	for _, e := range extra {
		if e.name == "word/_rels/document.xml.rels" {
			hasRels = true
		}
	}
	if !hasRels {
		parts = append(parts, tpart{name: "word/_rels/document.xml.rels", data: []byte(relsHead + "</Relationships>")})
	}
	return buildDocx(t, append(parts, extra...)...)
}

func mustOpen(t testing.TB, data []byte) (*Session, *Result) {
	t.Helper()
	s, res, err := Open(data, DefaultLimits())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return s, res
}

func mustSave(t testing.TB, s *Session, doc *Node) []byte {
	t.Helper()
	j, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	out, err := s.Save(j)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	return out
}

// partsOf lists the uncompressed parts of a package.
func partsOf(t testing.TB, data []byte) map[string][]byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		var b bytes.Buffer
		_, _ = b.ReadFrom(rc)
		_ = rc.Close()
		out[f.Name] = b.Bytes()
	}
	return out
}

func checkPackage(t testing.TB, data []byte) {
	t.Helper()
	p, err := opc.Open(data, DefaultLimits())
	if err != nil {
		t.Fatalf("the output is not a package: %v", err)
	}
	if err := p.Check(); err != nil {
		t.Fatalf("the output package is inconsistent: %v", err)
	}
	checkRelationshipRefs(t, p)
}

// checkRelationshipRefs verifies that every r:* attribute (r:id, r:embed, r:link...) of every XML part
// names a relationship of that part: a copied fragment that lost its relationships is a corrupt file.
func checkRelationshipRefs(t testing.TB, p *opc.Package) {
	t.Helper()
	for _, name := range p.Names() {
		if !strings.HasSuffix(name, ".xml") || strings.HasPrefix(name, "[") {
			continue
		}
		b, err := p.ReadPart(name)
		if err != nil {
			continue
		}
		root, err := parseXML(b, maxDocXMLNode)
		if err != nil {
			continue // not XML the engine reads (a custom part)
		}
		rels, _ := p.Rels(name)
		ids := map[string]bool{}
		for _, r := range rels {
			ids[r.ID] = true
		}
		root.walk(func(e *xnode) {
			for _, a := range e.Attr {
				if a.NS == nsR && a.Prefix != "xmlns" && !ids[a.Value] {
					t.Errorf("part %s: %s:%s=%q has no relationship in %s", name, a.Prefix, a.Local, a.Value, opc.RelsName(name))
				}
			}
		})
	}
}

// walkNodes visits every node of a tree, the root included.
func walkNodes(n *Node, f func(*Node)) {
	if n == nil {
		return
	}
	f(n)
	for _, c := range n.Content {
		walkNodes(c, f)
	}
}

func findNode(root *Node, pred func(*Node) bool) *Node {
	var found *Node
	walkNodes(root, func(n *Node) {
		if found == nil && pred(n) {
			found = n
		}
	})
	return found
}

func findAll(root *Node, typ string) []*Node {
	var out []*Node
	walkNodes(root, func(n *Node) {
		if n.Type == typ {
			out = append(out, n)
		}
	})
	return out
}

func plain(n *Node) string {
	var sb strings.Builder
	walkNodes(n, func(x *Node) {
		if x.Type == NodeText {
			sb.WriteString(x.Text)
		}
	})
	return sb.String()
}

func para(text string) *Node {
	return &Node{Type: NodeParagraph, Content: []*Node{{Type: NodeText, Text: text}}}
}

func textNode(doc *Node, text string) *Node {
	return findNode(doc, func(n *Node) bool { return n.Type == NodeText && n.Text == text })
}

func hasMark(n *Node, typ string) bool {
	_, ok := findMark(n.Marks, typ)
	return ok
}

var tokenRe = regexp.MustCompile(`"opaque":"o[0-9]+"`)

// normalized is the JSON of a document with the opaque tokens blanked: two documents that mean the
// same compare equal whatever order the tokens were issued in.
func normalized(t testing.TB, doc *Node) string {
	t.Helper()
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return tokenRe.ReplaceAllString(string(b), `"opaque":"_"`)
}

func docXML(t testing.TB, pkg []byte) string {
	t.Helper()
	return string(partsOf(t, pkg)["word/document.xml"])
}
