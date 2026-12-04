package pptx

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"strings"
	"testing"
	"time"

	"clarae/apps/desktop/internal/office/blank"
)

type pkgFiles struct {
	names []string
	parts map[string][]byte
}

func (p *pkgFiles) set(name string, data string) {
	if _, ok := p.parts[name]; !ok {
		p.names = append(p.names, name)
	}
	p.parts[name] = []byte(data)
}

func (p *pkgFiles) str(name string) string { return string(p.parts[name]) }

func (p *pkgFiles) replace(t testing.TB, name, old, nw string) {
	t.Helper()
	s := p.str(name)
	if !strings.Contains(s, old) {
		t.Fatalf("%s: %q not found", name, old)
	}
	p.parts[name] = []byte(strings.Replace(s, old, nw, 1))
}

func (p *pkgFiles) zip(t testing.TB) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, n := range p.names {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: n, Method: zip.Deflate, Modified: time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)})
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(p.parts[n])
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func unzip(t testing.TB, data []byte) *pkgFiles {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	p := &pkgFiles{parts: map[string][]byte{}}
	for _, f := range zr.File {
		rc, _ := f.Open()
		var b bytes.Buffer
		_, _ = b.ReadFrom(rc)
		_ = rc.Close()
		p.names = append(p.names, f.Name)
		p.parts[f.Name] = b.Bytes()
	}
	return p
}

func blankFiles(t testing.TB) *pkgFiles {
	data, _, err := blank.Blank("deck")
	if err != nil {
		t.Fatal(err)
	}
	return unzip(t, data)
}

func testdata(t testing.TB, name string) string {
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func tinyPNG() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

const relBase = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"

func relsXML(rels ...[3]string) string {
	var sb strings.Builder
	sb.WriteString(xmlDecl + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	for _, r := range rels {
		sb.WriteString(`<Relationship Id="` + r[0] + `" Type="` + r[1] + `" Target="` + r[2] + `"`)
		if strings.HasPrefix(r[2], "http") {
			sb.WriteString(` TargetMode="External"`)
		}
		sb.WriteString("/>")
	}
	sb.WriteString("</Relationships>")
	return sb.String()
}

// richFiles builds a deck like the ones Office writes: three slides on two layouts, sections, a
// custom show, notes with a notes master, a chart with its workbook, SmartArt, a shared picture.
func richFiles(t testing.TB) *pkgFiles {
	p := blankFiles(t)
	ov := func(part, ct string) {
		p.replace(t, "[Content_Types].xml", "</Types>", `<Override PartName="/`+part+`" ContentType="`+ct+`"/></Types>`)
	}
	const pml = "application/vnd.openxmlformats-officedocument.presentationml."
	const dml = "application/vnd.openxmlformats-officedocument.drawingml."
	p.replace(t, "[Content_Types].xml", "<Default Extension=\"xml\"", `<Default Extension="png" ContentType="image/png"/><Default Extension="xlsx" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"/><Default Extension="xml"`)
	// layout 2
	p.set("ppt/slideLayouts/slideLayout2.xml", testdata(t, "layout_title_content.xml"))
	p.set("ppt/slideLayouts/_rels/slideLayout2.xml.rels", relsXML([3]string{"rId1", relBase + "slideMaster", "../slideMasters/slideMaster1.xml"}))
	p.replace(t, "ppt/slideMasters/_rels/slideMaster1.xml.rels", "</Relationships>", `<Relationship Id="rId3" Type="`+relBase+`slideLayout" Target="../slideLayouts/slideLayout2.xml"/></Relationships>`)
	p.replace(t, "ppt/slideMasters/slideMaster1.xml", `<p:sldLayoutId id="2147483649" r:id="rId1"/>`, `<p:sldLayoutId id="2147483649" r:id="rId1"/><p:sldLayoutId id="2147483650" r:id="rId3"/>`)
	ov("ppt/slideLayouts/slideLayout2.xml", pml+"slideLayout+xml")
	// slides
	p.set("ppt/slides/slide2.xml", testdata(t, "slide_rich.xml"))
	p.set("ppt/slides/_rels/slide2.xml.rels", relsXML(
		[3]string{"rId1", relBase + "slideLayout", "../slideLayouts/slideLayout2.xml"},
		[3]string{"rId2", relBase + "notesSlide", "../notesSlides/notesSlide1.xml"},
		[3]string{"rId3", relBase + "image", "../media/image1.png"},
		[3]string{"rId4", relBase + "chart", "../charts/chart1.xml"},
		[3]string{"rId5", relBase + "diagramData", "../diagrams/data1.xml"},
		[3]string{"rId6", relBase + "diagramLayout", "../diagrams/layout1.xml"},
		[3]string{"rId7", relBase + "diagramQuickStyle", "../diagrams/quickStyle1.xml"},
		[3]string{"rId8", relBase + "diagramColors", "../diagrams/colors1.xml"},
		[3]string{"rId9", relBase + "hyperlink", "https://example.com/"},
	))
	p.set("ppt/slides/slide3.xml", xmlDecl+`<p:sld xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"><p:cSld><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/><p:sp><p:nvSpPr><p:cNvPr id="2" name="Title 1"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph type="title"/></p:nvPr></p:nvSpPr><p:spPr/><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr lang="en-US"/><a:t>Closing</a:t></a:r></a:p></p:txBody></p:sp><p:pic><p:nvPicPr><p:cNvPr id="3" name="Picture 2"/><p:cNvPicPr/><p:nvPr/></p:nvPicPr><p:blipFill><a:blip r:embed="rId2"/><a:stretch><a:fillRect/></a:stretch></p:blipFill><p:spPr><a:xfrm><a:off x="100" y="100"/><a:ext cx="500" cy="500"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr></p:pic></p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr><p:transition spd="fast"><p:wipe/></p:transition></p:sld>`)
	p.set("ppt/slides/_rels/slide3.xml.rels", relsXML(
		[3]string{"rId1", relBase + "slideLayout", "../slideLayouts/slideLayout2.xml"},
		[3]string{"rId2", relBase + "image", "../media/image1.png"},
	))
	ov("ppt/slides/slide2.xml", pml+"slide+xml")
	ov("ppt/slides/slide3.xml", pml+"slide+xml")
	p.parts["ppt/media/image1.png"] = tinyPNG()
	p.names = append(p.names, "ppt/media/image1.png")
	// chart, workbook, diagram
	p.set("ppt/charts/chart1.xml", testdata(t, "chart1.xml"))
	p.set("ppt/charts/_rels/chart1.xml.rels", relsXML([3]string{"rId1", relBase + "package", "../embeddings/Microsoft_Excel_Sheet1.xlsx"}))
	p.set("ppt/embeddings/Microsoft_Excel_Sheet1.xlsx", "PK-not-really-a-workbook")
	ov("ppt/charts/chart1.xml", dml+"chart+xml")
	p.set("ppt/diagrams/data1.xml", testdata(t, "diagram_data.xml"))
	for _, n := range []struct{ file, root, ct string }{{"layout1", "layoutDef", "diagramLayout"}, {"quickStyle1", "styleDef", "diagramStyle"}, {"colors1", "colorsDef", "diagramColors"}} {
		p.set("ppt/diagrams/"+n.file+".xml", xmlDecl+`<dgm:`+n.root+` xmlns:dgm="http://schemas.openxmlformats.org/drawingml/2006/diagram" uniqueId="urn:test/`+n.file+`"/>`)
		ov("ppt/diagrams/"+n.file+".xml", dml+n.ct+"+xml")
	}
	ov("ppt/diagrams/data1.xml", dml+"diagramData+xml")
	// notes
	p.set("ppt/notesSlides/notesSlide1.xml", testdata(t, "notes1.xml"))
	p.set("ppt/notesSlides/_rels/notesSlide1.xml.rels", relsXML(
		[3]string{"rId1", relBase + "notesMaster", "../notesMasters/notesMaster1.xml"},
		[3]string{"rId2", relBase + "slide", "../slides/slide2.xml"}))
	p.set("ppt/notesMasters/notesMaster1.xml", notesMasterXML)
	p.set("ppt/notesMasters/_rels/notesMaster1.xml.rels", relsXML([3]string{"rId1", relBase + "theme", "../theme/theme2.xml"}))
	p.parts["ppt/theme/theme2.xml"] = p.parts["ppt/theme/theme1.xml"]
	p.names = append(p.names, "ppt/theme/theme2.xml")
	ov("ppt/notesSlides/notesSlide1.xml", pml+"notesSlide+xml")
	ov("ppt/notesMasters/notesMaster1.xml", pml+"notesMaster+xml")
	ov("ppt/theme/theme2.xml", "application/vnd.openxmlformats-officedocument.theme+xml")
	// presentation
	pr := "ppt/presentation.xml"
	p.replace(t, pr, `</p:sldMasterIdLst>`, `</p:sldMasterIdLst><p:notesMasterIdLst><p:notesMasterId r:id="rId20"/></p:notesMasterIdLst>`)
	p.replace(t, pr, `<p:sldId id="256" r:id="rId2"/>`, `<p:sldId id="256" r:id="rId2"/><p:sldId id="257" r:id="rId7"/><p:sldId id="258" r:id="rId8"/>`)
	p.replace(t, pr, `<p:defaultTextStyle>`, `<p:custShowLst><p:custShow name="Short" id="0"><p:sldLst><p:sld r:id="rId7"/><p:sld r:id="rId8"/></p:sldLst></p:custShow></p:custShowLst><p:defaultTextStyle>`)
	p.replace(t, pr, `</p:presentation>`, `<p:extLst><p:ext uri="{521415D9-36F7-43E2-AB2F-B90AF26B5E84}"><p14:sectionLst xmlns:p14="http://schemas.microsoft.com/office/powerpoint/2010/main"><p14:section name="Intro" id="{11111111-1111-1111-1111-111111111111}"><p14:sldIdLst><p14:sldId id="256"/></p14:sldIdLst></p14:section><p14:section name="Body" id="{22222222-2222-2222-2222-222222222222}"><p14:sldIdLst><p14:sldId id="257"/><p14:sldId id="258"/></p14:sldIdLst></p14:section></p14:sectionLst></p:ext></p:extLst></p:presentation>`)
	p.replace(t, "ppt/_rels/presentation.xml.rels", "</Relationships>", `<Relationship Id="rId7" Type="`+relBase+`slide" Target="slides/slide2.xml"/><Relationship Id="rId8" Type="`+relBase+`slide" Target="slides/slide3.xml"/><Relationship Id="rId20" Type="`+relBase+`notesMaster" Target="notesMasters/notesMaster1.xml"/></Relationships>`)
	return p
}

func mustOpen(t testing.TB, data []byte) *Doc {
	t.Helper()
	d, err := Open(data)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return d
}

func findShape(t testing.TB, s Slide, id int) *Shape {
	t.Helper()
	for i := range s.Shapes {
		if s.Shapes[i].ID == id {
			return &s.Shapes[i]
		}
	}
	t.Fatalf("no shape %d", id)
	return nil
}

// clone returns a deep copy of the deck through its JSON, as the frontend would hand it back.
func cloneDeck(t testing.TB, d Deck) Deck {
	t.Helper()
	var out Deck
	if err := jsonRoundTrip(d, &out); err != nil {
		t.Fatal(err)
	}
	return out
}
