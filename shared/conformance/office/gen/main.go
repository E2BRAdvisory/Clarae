//go:build ignore

// Command gen writes the synthetic corpus of shared/conformance/office: files laid out the way
// Microsoft Office writes them (part names, relationships, namespaces, cached values), built by hand
// with the standard library only. Run it from anywhere:
//
//	go run shared/conformance/office/gen/main.go shared/conformance/office
//
// The output is deterministic (fixed timestamps, fixed part order, fixed compression), so a rerun
// changes the files only when this program changes.
package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const xmlDecl = "<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?>\r\n"

const (
	nsRels   = "http://schemas.openxmlformats.org/package/2006/relationships"
	nsR      = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	rel      = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"
	nsA      = "http://schemas.openxmlformats.org/drawingml/2006/main"
	nsW      = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"
	nsS      = "http://schemas.openxmlformats.org/spreadsheetml/2006/main"
	nsP      = "http://schemas.openxmlformats.org/presentationml/2006/main"
	ctPrefix = "application/vnd.openxmlformats-officedocument."
)

type part struct {
	name string
	data []byte
}

type pkg struct{ parts []part }

func (p *pkg) add(name, data string)      { p.parts = append(p.parts, part{name, []byte(data)}) }
func (p *pkg) addB(name string, b []byte) { p.parts = append(p.parts, part{name, b}) }

func (p *pkg) write(path string) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	mod := time.Date(2026, 12, 4, 9, 30, 0, 0, time.UTC)
	for _, pt := range p.parts {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: pt.name, Method: zip.Deflate, Modified: mod})
		check(err)
		_, err = w.Write(pt.data)
		check(err)
	}
	check(zw.Close())
	check(os.MkdirAll(filepath.Dir(path), 0o755))
	check(os.WriteFile(path, buf.Bytes(), 0o644))
	fmt.Printf("%s: %d bytes, %d parts\n", path, buf.Len(), len(p.parts))
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func rels(items ...[3]string) string {
	var b strings.Builder
	b.WriteString(xmlDecl + "<Relationships xmlns=\"" + nsRels + "\">")
	for _, r := range items {
		ext := ""
		if strings.HasPrefix(r[2], "http") {
			ext = " TargetMode=\"External\""
		}
		fmt.Fprintf(&b, "<Relationship Id=%q Type=%q Target=%q%s/>", r[0], r[1], r[2], ext)
	}
	b.WriteString("</Relationships>")
	return b.String()
}

// contentTypes builds [Content_Types].xml from defaults and overrides.
func contentTypes(defaults [][2]string, overrides [][2]string) string {
	var b strings.Builder
	b.WriteString(xmlDecl + "<Types xmlns=\"http://schemas.openxmlformats.org/package/2006/content-types\">")
	for _, d := range defaults {
		fmt.Fprintf(&b, "<Default Extension=%q ContentType=%q/>", d[0], d[1])
	}
	for _, o := range overrides {
		fmt.Fprintf(&b, "<Override PartName=%q ContentType=%q/>", o[0], o[1])
	}
	b.WriteString("</Types>")
	return b.String()
}

func gradientPNG(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.RGBA{uint8(x * 255 / w), uint8(y * 255 / h), 160, 255}
			if (x/8+y/8)%2 == 0 {
				c.B = 220
			}
			img.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	check(png.Encode(&b, img))
	return b.Bytes()
}

const theme = xmlDecl + "<a:theme xmlns:a=\"" + nsA + "\" name=\"Office Theme\"><a:themeElements>" +
	"<a:clrScheme name=\"Office\"><a:dk1><a:sysClr val=\"windowText\" lastClr=\"000000\"/></a:dk1><a:lt1><a:sysClr val=\"window\" lastClr=\"FFFFFF\"/></a:lt1>" +
	"<a:dk2><a:srgbClr val=\"44546A\"/></a:dk2><a:lt2><a:srgbClr val=\"E7E6E6\"/></a:lt2><a:accent1><a:srgbClr val=\"4472C4\"/></a:accent1><a:accent2><a:srgbClr val=\"ED7D31\"/></a:accent2>" +
	"<a:accent3><a:srgbClr val=\"A5A5A5\"/></a:accent3><a:accent4><a:srgbClr val=\"FFC000\"/></a:accent4><a:accent5><a:srgbClr val=\"5B9BD5\"/></a:accent5><a:accent6><a:srgbClr val=\"70AD47\"/></a:accent6>" +
	"<a:hlink><a:srgbClr val=\"0563C1\"/></a:hlink><a:folHlink><a:srgbClr val=\"954F72\"/></a:folHlink></a:clrScheme>" +
	"<a:fontScheme name=\"Office\"><a:majorFont><a:latin typeface=\"Calibri Light\"/><a:ea typeface=\"\"/><a:cs typeface=\"\"/></a:majorFont><a:minorFont><a:latin typeface=\"Calibri\"/><a:ea typeface=\"\"/><a:cs typeface=\"\"/></a:minorFont></a:fontScheme>" +
	"<a:fmtScheme name=\"Office\"><a:fillStyleLst><a:solidFill><a:schemeClr val=\"phClr\"/></a:solidFill><a:solidFill><a:schemeClr val=\"phClr\"><a:tint val=\"50000\"/></a:schemeClr></a:solidFill><a:solidFill><a:schemeClr val=\"phClr\"><a:shade val=\"80000\"/></a:schemeClr></a:solidFill></a:fillStyleLst>" +
	"<a:lnStyleLst><a:ln w=\"6350\" cap=\"flat\" cmpd=\"sng\" algn=\"ctr\"><a:solidFill><a:schemeClr val=\"phClr\"/></a:solidFill><a:prstDash val=\"solid\"/><a:miter lim=\"800000\"/></a:ln><a:ln w=\"12700\" cap=\"flat\" cmpd=\"sng\" algn=\"ctr\"><a:solidFill><a:schemeClr val=\"phClr\"/></a:solidFill><a:prstDash val=\"solid\"/><a:miter lim=\"800000\"/></a:ln><a:ln w=\"19050\" cap=\"flat\" cmpd=\"sng\" algn=\"ctr\"><a:solidFill><a:schemeClr val=\"phClr\"/></a:solidFill><a:prstDash val=\"solid\"/><a:miter lim=\"800000\"/></a:ln></a:lnStyleLst>" +
	"<a:effectStyleLst><a:effectStyle><a:effectLst/></a:effectStyle><a:effectStyle><a:effectLst/></a:effectStyle><a:effectStyle><a:effectLst/></a:effectStyle></a:effectStyleLst>" +
	"<a:bgFillStyleLst><a:solidFill><a:schemeClr val=\"phClr\"/></a:solidFill><a:solidFill><a:schemeClr val=\"phClr\"><a:tint val=\"95000\"/></a:schemeClr></a:solidFill><a:solidFill><a:schemeClr val=\"phClr\"><a:shade val=\"90000\"/></a:schemeClr></a:solidFill></a:bgFillStyleLst></a:fmtScheme>" +
	"</a:themeElements><a:objectDefaults/><a:extraClrSchemeLst/></a:theme>"

func docProps(app, application string, extra string) (string, string) {
	core := xmlDecl + "<cp:coreProperties xmlns:cp=\"http://schemas.openxmlformats.org/package/2006/metadata/core-properties\" xmlns:dc=\"http://purl.org/dc/elements/1.1/\" xmlns:dcterms=\"http://purl.org/dc/terms/\" xmlns:dcmitype=\"http://purl.org/dc/dcmitype/\" xmlns:xsi=\"http://www.w3.org/2001/XMLSchema-instance\">" +
		"<dc:title>Campione Clarae</dc:title><dc:creator>Clarae corpus generator</dc:creator><cp:lastModifiedBy>Clarae corpus generator</cp:lastModifiedBy>" +
		"<dcterms:created xsi:type=\"dcterms:W3CDTF\">2026-12-04T09:30:00Z</dcterms:created><dcterms:modified xsi:type=\"dcterms:W3CDTF\">2026-12-04T09:30:00Z</dcterms:modified></cp:coreProperties>"
	a := xmlDecl + "<Properties xmlns=\"http://schemas.openxmlformats.org/officeDocument/2006/extended-properties\" xmlns:vt=\"http://schemas.openxmlformats.org/officeDocument/2006/docPropsVTypes\"><Application>" + application + "</Application><AppVersion>16.0300</AppVersion>" + extra + "</Properties>"
	_ = app
	return core, a
}

func main() {
	out := "shared/conformance/office"
	if len(os.Args) > 1 {
		out = os.Args[1]
	}
	genXLSX(out)
	genDOCX(out)
	genPPTX(out)
	genDXF(out)
}
