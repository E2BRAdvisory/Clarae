package officetext

import (
	"archive/zip"
	"bytes"
	"fmt"
	"math/rand"
	"runtime"
	"strings"
	"testing"
	"time"
)

func makeZip(t testing.TB, parts map[string]string, order ...string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	names := order
	if names == nil {
		for n := range parts {
			names = append(names, n)
		}
	}
	for _, n := range names {
		w, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(parts[n])); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func extract(t *testing.T, ext string, data []byte) Result {
	t.Helper()
	r, err := Extract(ext, data)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestXLSX(t *testing.T) {
	data := makeZip(t, map[string]string{
		"xl/workbook.xml":      `<workbook xmlns="x"><sheets><sheet name="Budget &amp; Plan" sheetId="1"/><sheet name="Forecast" sheetId="2"/></sheets></workbook>`,
		"xl/sharedStrings.xml": `<sst><si><t>quaternion</t></si><si><r><t>rich </t></r><r><t>text</t></r></si></sst>`,
		"xl/worksheets/sheet1.xml": `<worksheet><sheetData><row r="1">
			<c r="A1" t="s"><v>0</v></c><c r="B1"><v>42</v></c>
			<c r="C1" t="inlineStr"><is><t>inline cell</t></is></c>
			<c r="D1" t="str"><f>A1</f><v>formula text</v></c></row></sheetData></worksheet>`,
	})
	r := extract(t, ".xlsx", data)
	for _, w := range []string{"Budget & Plan", "Forecast", "quaternion", "rich text", "inline cell", "formula text"} {
		if !strings.Contains(r.Text, w) {
			t.Errorf("missing %q in %q", w, r.Text)
		}
	}
	if strings.Contains(r.Text, "42") {
		t.Errorf("numeric values are not text: %q", r.Text)
	}
}

func TestDOCX(t *testing.T) {
	data := makeZip(t, map[string]string{
		"word/document.xml": `<w:document xmlns:w="w"><w:body><w:p><w:r><w:t>First</w:t></w:r><w:r><w:tab/><w:t>second &lt;x&gt; &#65;</w:t></w:r></w:p>
			<w:tbl><w:tr><w:tc><w:p><w:r><w:t>cellword</w:t></w:r></w:p></w:tc></w:tr></w:tbl></w:body></w:document>`,
		"word/footnotes.xml": `<w:footnotes xmlns:w="w"><w:footnote><w:p><w:r><w:t>footnoteword</w:t></w:r></w:p></w:footnote></w:footnotes>`,
		"word/header1.xml":   `<w:hdr xmlns:w="w"><w:p><w:r><w:t>headerword</w:t></w:r></w:p></w:hdr>`,
		"word/footer1.xml":   `<w:ftr xmlns:w="w"><w:p><w:r><w:t>footerword</w:t></w:r></w:p></w:ftr>`,
	})
	r := extract(t, ".DOCX", data)
	for _, w := range []string{"First", "second <x> A", "cellword", "footnoteword", "headerword", "footerword"} {
		if !strings.Contains(r.Text, w) {
			t.Errorf("missing %q in %q", w, r.Text)
		}
	}
	if strings.Contains(r.Text, "First second") == false {
		t.Errorf("the tab must separate words: %q", r.Text)
	}
}

func TestPPTXOrderAndNotes(t *testing.T) {
	slide := func(s string) string {
		return `<p:sld xmlns:p="p" xmlns:a="a"><a:p><a:r><a:t>` + s + `</a:t></a:r></a:p></p:sld>`
	}
	data := makeZip(t, map[string]string{
		"ppt/slides/slide10.xml":           slide("tenth"),
		"ppt/slides/slide2.xml":            slide("second"),
		"ppt/slides/slide1.xml":            slide("first"),
		"ppt/notesSlides/notesSlide1.xml":  slide("speakernote"),
		"ppt/slides/_rels/slide1.xml.rels": "<x/>",
	})
	r := extract(t, ".pptx", data)
	if got := strings.Fields(r.Text); strings.Join(got, " ") != "first second tenth speakernote" {
		t.Fatalf("text = %q", r.Text)
	}
}

func TestDXF(t *testing.T) {
	dxf := strings.Join([]string{
		"0", "SECTION", "2", "ENTITIES",
		"0", "TEXT", "8", "0", "1", "plain label %%d",
		"0", "LINE", "1", "notext",
		"0", "MTEXT", "3", "long chunk one ", "1", "{\\fArial|b0;bold}\\Pline two \\U+00E9",
		"0", "ATTRIB", "1", "attribword",
		"0", "ENDSEC", "0", "EOF",
	}, "\r\n")
	r := extract(t, ".dxf", []byte(dxf))
	for _, w := range []string{"plain label", "long chunk one bold\nline two", "attribword"} {
		if !strings.Contains(r.Text, w) {
			t.Errorf("missing %q in %q", w, r.Text)
		}
	}
	if strings.Contains(r.Text, "notext") || strings.Contains(r.Text, "Arial") {
		t.Errorf("unexpected text: %q", r.Text)
	}
	if r, _ := Extract(".dxf", []byte("AutoCAD Binary DXF\r\n")); len(r.Warnings) != 1 {
		t.Errorf("binary DXF should warn: %+v", r)
	}
}

func TestUnsafePackages(t *testing.T) {
	for _, name := range []string{"../evil.xml", "/abs.xml", "a/../../b.xml", "a\\b.xml", "C:evil.xml", "./x.xml"} {
		if _, err := Extract(".docx", makeZip(t, map[string]string{name: "<x/>"})); err == nil {
			t.Errorf("%q accepted", name)
		}
	}
	dup := makeZip(t, map[string]string{"a.xml": "x"}, "a.xml", "A.xml", "a.xml")
	if _, err := Extract(".docx", dup); err == nil {
		t.Error("duplicate part accepted")
	}
	if _, err := Extract(".docx", []byte("not a zip")); err == nil {
		t.Error("garbage accepted")
	}
	if _, err := Extract(".txt", nil); err == nil {
		t.Error("unsupported extension accepted")
	}
}

func TestZipBomb(t *testing.T) {
	// 8 MiB of zeros deflate to a few kB: above the floor and far over 200:1.
	bomb := makeZip(t, map[string]string{"word/document.xml": strings.Repeat("\x00", 8<<20)})
	if _, err := Extract(".docx", bomb); err == nil {
		t.Fatal("zip bomb accepted")
	}
	var many []string
	parts := map[string]string{}
	for i := 0; i <= maxEntries; i++ {
		n := fmt.Sprintf("p%d.xml", i)
		many = append(many, n)
		parts[n] = ""
	}
	if _, err := Extract(".docx", makeZip(t, parts, many...)); err == nil {
		t.Fatal("too many entries accepted")
	}
}

func TestBrokenPartIsAWarning(t *testing.T) {
	data := makeZip(t, map[string]string{
		"ppt/slides/slide1.xml": `<a:t xmlns:a="a">good</a:t>`,
		"ppt/slides/slide2.xml": `<a:p xmlns:a="a"><a:t>half</a:t><a:p>&custom;`,
	})
	r := extract(t, ".pptx", data)
	if !strings.Contains(r.Text, "good") || len(r.Warnings) == 0 {
		t.Fatalf("%+v", r)
	}
}

func TestTextIsCapped(t *testing.T) {
	// Multi-byte text: the cut must land on a rune boundary.
	rng := rand.New(rand.NewSource(1)) //nolint:gosec // deterministic test data
	var sb strings.Builder
	for sb.Len() < 2*MaxText { // twice the cap in bytes, varied enough not to look like a bomb
		sb.WriteRune(rune(0xC0 + rng.Intn(0xC0))) //nolint:gosec // small
	}
	body := sb.String()
	data := makeZip(t, map[string]string{"word/document.xml": `<w:p xmlns:w="w"><w:t>` + body + `</w:t></w:p>`})
	r := extract(t, ".docx", data)
	if len(r.Text) > MaxText || len(r.Text) < MaxText-4 {
		t.Fatalf("len = %d", len(r.Text))
	}
	if strings.ToValidUTF8(r.Text, "") != r.Text || len(r.Warnings) == 0 {
		t.Fatal("cut inside a rune or no warning")
	}
	dxf := strings.Repeat("0\nTEXT\n1\n"+strings.Repeat("x", 1000)+"\n", 3000)
	if r := extract(t, ".dxf", []byte(dxf)); len(r.Text) > MaxText {
		t.Fatalf("dxf len = %d", len(r.Text))
	}
}

func FuzzExtract(f *testing.F) {
	f.Add(".dxf", []byte("0\nMTEXT\n1\n{\\f;a}\\P\\U+12\n"))
	f.Add(".docx", makeZip(f, map[string]string{"word/document.xml": `<w:p xmlns:w="w"><w:t>x</w:t></w:p>`}))
	f.Add(".xlsx", makeZip(f, map[string]string{"xl/sharedStrings.xml": `<sst><si><t>x</t></si></sst>`}))
	f.Add(".pptx", makeZip(f, map[string]string{"ppt/slides/slide1.xml": `<a:t xmlns:a="a">x</a:t>`}))
	f.Fuzz(func(t *testing.T, ext string, data []byte) {
		r, err := Extract(ext, data)
		if err == nil && len(r.Text) > MaxText {
			t.Fatalf("text over the cap: %d", len(r.Text))
		}
	})
}
func allocated(f func()) uint64 {
	var a, b runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&a)
	f()
	runtime.ReadMemStats(&b)
	return b.TotalAlloc - a.TotalAlloc
}

// Numeric worksheets hold no text: they are not decoded, and the bytes read are budgeted.
func TestXLSXNumericSheetsAreCheap(t *testing.T) {
	old := maxXMLBytes
	maxXMLBytes = 20 << 20
	t.Cleanup(func() { maxXMLBytes = old })
	rng := rand.New(rand.NewSource(1)) //nolint:gosec // deterministic test data
	var sb strings.Builder
	sb.WriteString("<worksheet><sheetData>")
	for sb.Len() < 8<<20 {
		fmt.Fprintf(&sb, `<row><c r="A1"><v>%d.%d</v></c></row>`, rng.Int63(), rng.Int63())
	}
	sb.WriteString("</sheetData></worksheet>")
	sheet := sb.String()
	parts := map[string]string{"xl/sharedStrings.xml": "<sst><si><t>needle</t></si></sst>"}
	for i := 1; i <= 8; i++ {
		parts[fmt.Sprintf("xl/worksheets/sheet%d.xml", i)] = sheet
	}
	data := makeZip(t, parts)
	var r Result
	start := time.Now()
	alloc := allocated(func() { r = extract(t, ".xlsx", data) })
	if !strings.Contains(r.Text, "needle") {
		t.Fatalf("text lost: %q", r.Text)
	}
	if len(r.Warnings) == 0 {
		t.Error("budget exceeded without a warning")
	}
	if alloc > 200<<20 || time.Since(start) > 20*time.Second {
		t.Fatalf("hostile workbook cost %d MiB in %v", alloc>>20, time.Since(start))
	}
}

// A worksheet with text cells is still read, whichever quote the attribute uses.
func TestXLSXTextCellVariants(t *testing.T) {
	data := makeZip(t, map[string]string{
		"xl/worksheets/sheet1.xml": `<worksheet><sheetData><row><c t='str'><v>single quoted</v></c></row></sheetData></worksheet>`,
		"xl/worksheets/sheet2.xml": `<worksheet><sheetData><row><c t='inlineStr'><is><t>inline single</t></is></c></row></sheetData></worksheet>`,
	})
	r := extract(t, ".xlsx", data)
	for _, w := range []string{"single quoted", "inline single"} {
		if !strings.Contains(r.Text, w) {
			t.Errorf("missing %q in %q", w, r.Text)
		}
	}
}

// Once the text buffer is full the next parts are not even decompressed.
func TestFullBufferStopsBeforeNextPart(t *testing.T) {
	noise := func(n int) string { // poorly compressible, so the ratio limit does not reject it
		b := make([]byte, n)
		rng := rand.New(rand.NewSource(2)) //nolint:gosec // deterministic test data
		for i := range b {
			b[i] = 'a' + byte(rng.Intn(26)) //nolint:gosec // below 26
		}
		return string(b)
	}
	big := "<w:document><w:p><w:t>" + noise(MaxText+10) + "</w:t></w:p></w:document>"
	data := makeZip(t, map[string]string{
		"word/document.xml": big,
		"word/header1.xml":  "<w:hdr>" + noise(30<<20) + "</w:hdr>",
		"word/footer1.xml":  "<w:ftr>" + noise(30<<20) + "</w:ftr>",
	})
	alloc := allocated(func() { extract(t, ".docx", data) })
	if alloc > 30<<20 {
		t.Fatalf("parts after a full buffer were read: %d MiB allocated", alloc>>20)
	}
}

func TestDXFPairsAndCRLF(t *testing.T) {
	r := extract(t, ".dxf", []byte("0\r\nSECTION\r\n0\r\nTEXT\r\n1\r\nhello crlf\r\n0\r\nMTEXT\r\n3\r\nab\r\n1\r\ncd\r\n0\r\nEOF"))
	if r.Text != "hello crlf\nabcd" {
		t.Fatalf("text %q", r.Text)
	}
	// a value line missing at the end is ignored, a malformed code stops with a warning
	r = extract(t, ".dxf", []byte("0\nTEXT\n1\nok\n0\nENDSEC\nx\ny\n"))
	if r.Text != "ok" || len(r.Warnings) != 1 {
		t.Fatalf("text %q warnings %v", r.Text, r.Warnings)
	}
}
