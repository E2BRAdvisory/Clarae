package blank

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"clarae/apps/desktop/internal/office/cad"
	"clarae/apps/desktop/internal/office/opc"
)

var ooxml = map[string]string{"sheet": ".xlsx", "textdoc": ".docx", "deck": ".pptx"}

func TestKinds(t *testing.T) {
	if got := strings.Join(Kinds(), ","); got != "cad,deck,sheet,textdoc" {
		t.Fatalf("Kinds = %s", got)
	}
	if _, _, err := Blank("nope"); err == nil || !strings.HasPrefix(err.Error(), "invalid:") {
		t.Fatalf("unknown kind: %v", err)
	}
}

func TestOOXMLBlanksOpenAndAreConsistent(t *testing.T) {
	for kind, ext := range ooxml {
		t.Run(kind, func(t *testing.T) {
			data, gotExt, err := Blank(kind)
			if err != nil || gotExt != ext {
				t.Fatalf("Blank = %d bytes, %q, %v", len(data), gotExt, err)
			}
			p, err := opc.Open(data, opc.Limits{})
			if err != nil {
				t.Fatal(err)
			}
			// Every relationship target exists, every part has a content type.
			if err := p.Check(); err != nil {
				t.Fatal(err)
			}
			// The package has a main document that the root relationship points to.
			rels, err := p.Rels("")
			if err != nil || len(rels) == 0 {
				t.Fatalf("root rels %v %v", rels, err)
			}
			var main string
			for _, r := range rels {
				if strings.HasSuffix(r.Type, "/officeDocument") {
					main, _ = opc.ResolveTarget("", r)
				}
			}
			if main == "" || !p.Has(main) {
				t.Fatalf("no main document (%q)", main)
			}
			// Every XML part is well-formed, the first one in the archive is the content types.
			for _, n := range p.Names() {
				raw, _ := p.Part(n)
				dec := xml.NewDecoder(bytes.NewReader(raw))
				for {
					if _, err := dec.Token(); errors.Is(err, io.EOF) {
						break
					} else if err != nil {
						t.Errorf("%s: %v", n, err)
						break
					}
				}
			}
			if p.Names()[0] != opc.ContentTypesName {
				t.Errorf("first part is %s", p.Names()[0])
			}
			// The same kind gives the same bytes, and a round trip through opc passes everything through.
			again, _, _ := Blank(kind)
			if !bytes.Equal(data, again) {
				t.Error("two blanks differ")
			}
			if out, err := p.Bytes(); err != nil {
				t.Error(err)
			} else if _, err := opc.Open(out, opc.Limits{}); err != nil {
				t.Error(err)
			}
		})
	}
}

func part(t *testing.T, kind, name string) string {
	t.Helper()
	data, _, _ := Blank(kind)
	p, err := opc.Open(data, opc.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	raw, ok := p.Part(name)
	if !ok {
		t.Fatalf("%s has no %s", kind, name)
	}
	return string(raw)
}

func TestSheetHasOneEmptySheet(t *testing.T) {
	wb := part(t, "sheet", "xl/workbook.xml")
	if strings.Count(wb, "<sheet ") != 1 || !strings.Contains(wb, `name="Sheet1"`) {
		t.Errorf("workbook: %s", wb)
	}
	if !strings.Contains(part(t, "sheet", "xl/worksheets/sheet1.xml"), "<sheetData/>") {
		t.Error("the sheet is not empty")
	}
}

func TestTextdocHasOneParagraphAndHeadingStyles(t *testing.T) {
	doc := part(t, "textdoc", "word/document.xml")
	if strings.Count(doc, "<w:p>") != 1 || strings.Contains(doc, "<w:t") {
		t.Errorf("document: %s", doc)
	}
	styles := part(t, "textdoc", "word/styles.xml")
	for _, id := range []string{"Normal", "Heading1", "Heading2", "Heading3"} {
		if !strings.Contains(styles, `w:styleId="`+id+`"`) {
			t.Errorf("no style %s", id)
		}
	}
}

func TestDeckIsWidescreenWithMasterLayoutAndSlide(t *testing.T) {
	pres := part(t, "deck", "ppt/presentation.xml")
	if !strings.Contains(pres, `<p:sldSz cx="12192000" cy="6858000"/>`) || strings.Count(pres, "<p:sldId ") != 1 || strings.Count(pres, "<p:sldMasterId ") != 1 {
		t.Errorf("presentation: %s", pres)
	}
	for _, n := range []string{"ppt/presProps.xml", "ppt/viewProps.xml", "ppt/tableStyles.xml", "ppt/theme/theme1.xml", "ppt/slideMasters/slideMaster1.xml", "ppt/slideMasters/_rels/slideMaster1.xml.rels", "ppt/slideLayouts/slideLayout1.xml", "ppt/slideLayouts/_rels/slideLayout1.xml.rels", "ppt/slides/slide1.xml", "ppt/slides/_rels/slide1.xml.rels", "docProps/core.xml", "docProps/app.xml"} {
		part(t, "deck", n)
	}
	if !strings.Contains(part(t, "deck", "ppt/slideLayouts/slideLayout1.xml"), `name="Title Slide"`) {
		t.Error("no Title layout")
	}
	if !strings.Contains(part(t, "deck", "ppt/slides/slide1.xml"), `type="ctrTitle"`) {
		t.Error("the slide has no title placeholder")
	}
}

func TestDXFIsTheEngineAC1032Drawing(t *testing.T) {
	data, ext, err := Blank("cad")
	if err != nil || ext != ".dxf" {
		t.Fatal(ext, err)
	}
	lines := strings.Split(strings.TrimRight(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n"), "\n")
	if len(lines)%2 != 0 {
		t.Fatalf("%d lines: not group code/value pairs", len(lines))
	}
	var sections []string
	for i := 0; i+1 < len(lines); i += 2 {
		code := strings.TrimSpace(lines[i])
		if code == "" || strings.Trim(code, "0123456789") != "" {
			t.Fatalf("line %d: %q is not a group code", i+1, lines[i])
		}
		if code == "2" && i >= 2 && strings.TrimSpace(lines[i-2]) == "0" && strings.TrimSpace(lines[i-1]) == "SECTION" {
			sections = append(sections, strings.TrimSpace(lines[i+1]))
		}
	}
	for _, want := range []string{"HEADER", "TABLES", "BLOCKS", "ENTITIES", "OBJECTS"} {
		if !strings.Contains(","+strings.Join(sections, ",")+",", ","+want+",") {
			t.Errorf("section %s missing from %v", want, sections)
		}
	}
	if !strings.Contains(string(data), "AC1032") || !strings.HasSuffix(strings.TrimSpace(string(data)), "EOF") {
		t.Error("missing version AC1032 or EOF")
	}
	// The engine opens its own blank as an editable drawing.
	d, err := cad.OpenText(string(data))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()
	info, err := d.Info()
	if err != nil || info.ReadOnly || info.Version != "AC1032" {
		t.Fatalf("the blank drawing: %+v, %v", info, err)
	}
}

// With LibreOffice installed, the blanks must convert to PDF headless: a check of validity that does
// not depend on our own parser. Skipped otherwise.
func TestLibreOfficeConvertsTheBlanks(t *testing.T) {
	soffice, err := exec.LookPath("soffice")
	if err != nil {
		t.Skip("soffice is not installed")
	}
	if testing.Short() {
		t.Skip("slow")
	}
	for _, kind := range Kinds() {
		data, ext, _ := Blank(kind)
		dir := t.TempDir()
		in := filepath.Join(dir, "blank"+ext)
		if err := os.WriteFile(in, data, 0o600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(soffice, //nolint:gosec // soffice is the one found on PATH by the test itself
			"--headless", "-env:UserInstallation=file://"+filepath.Join(dir, "profile"), "--convert-to", "pdf", "--outdir", dir, in)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("%s: soffice: %v\n%s", kind, err, out)
			continue
		}
		if st, err := os.Stat(filepath.Join(dir, "blank.pdf")); err != nil || st.Size() == 0 {
			t.Errorf("%s: no PDF produced (%v)", kind, err)
		}
	}
}

// relNS is the namespace of the r:id, r:embed and r:link attributes (ECMA-376 Part 1, transitional).
const relNS = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"

// Every attribute in the relationships namespace of every XML part names a relationship of that part,
// and the part declares the namespace correctly (a wrong URI would leave r:id in an unknown namespace,
// which Office treats as a missing required attribute).
func TestOOXMLBlanksResolveEveryRelationshipID(t *testing.T) {
	for kind := range ooxml {
		t.Run(kind, func(t *testing.T) {
			data, _, err := Blank(kind)
			if err != nil {
				t.Fatal(err)
			}
			p, err := opc.Open(data, opc.Limits{})
			if err != nil {
				t.Fatal(err)
			}
			resolved := 0
			for _, n := range p.Names() {
				if !strings.HasSuffix(n, ".xml") || strings.Contains(n, "_rels/") || n == "[Content_Types].xml" {
					continue
				}
				raw, _ := p.Part(n)
				if bytes.Contains(raw, []byte("relationships/relationships\"")) {
					t.Errorf("%s declares the relationships namespace with a wrong URI", n)
				}
				ids := map[string]bool{}
				if p.Has(opc.RelsName(n)) {
					rels, err := p.Rels(n)
					if err != nil {
						t.Fatalf("%s: rels: %v", n, err)
					}
					for _, r := range rels {
						ids[r.ID] = true
					}
				}
				dec := xml.NewDecoder(bytes.NewReader(raw))
				for {
					tok, err := dec.Token()
					if err != nil {
						break
					}
					se, ok := tok.(xml.StartElement)
					if !ok {
						continue
					}
					for _, a := range se.Attr {
						if a.Name.Space != relNS {
							continue
						}
						if !ids[a.Value] {
							t.Errorf("%s: <%s %s=%q> names no relationship of the part", n, se.Name.Local, a.Name.Local, a.Value)
						}
						resolved++
					}
				}
			}
			// The empty document has no r:id; the workbook names its sheet and the deck its master and slide.
			if resolved == 0 && kind != "textdoc" {
				t.Fatal("no r:id found: the namespace is not the relationships one")
			}
		})
	}
}
