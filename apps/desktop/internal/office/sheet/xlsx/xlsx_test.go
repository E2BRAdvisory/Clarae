package xlsx

import (
	"archive/zip"
	"bytes"
	"embed"
	"io/fs"
	"sort"
	"strings"
	"testing"

	"clarae/apps/desktop/internal/office/opc"
	"clarae/apps/desktop/internal/office/sheet/calc"
)

//go:embed all:testdata
var testdata embed.FS

// buildZip packs a folder of testdata as an OPC package, [Content_Types].xml first.
func buildZip(t testing.TB) []byte {
	t.Helper()
	root := "testdata/excel"
	var names []string
	err := fs.WalkDir(testdata, root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			names = append(names, strings.TrimPrefix(p, root+"/"))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.SliceStable(names, func(i, j int) bool {
		a, b := names[i] == "[Content_Types].xml", names[j] == "[Content_Types].xml"
		if a != b {
			return a
		}
		return names[i] < names[j]
	})
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, n := range names {
		data, _ := testdata.ReadFile(root + "/" + n)
		w, _ := zw.Create(n)
		_, _ = w.Write(data)
	}
	_ = zw.Close()
	return buf.Bytes()
}

func open(t testing.TB) (*Workbook, []byte) {
	t.Helper()
	data := buildZip(t)
	wb, err := Open(data, opc.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	return wb, data
}

func TestOpenModel(t *testing.T) {
	wb, _ := open(t)
	if len(wb.Sheets) != 2 || wb.Sheets[0].Name != "Sales" || wb.Sheets[1].State != "hidden" {
		t.Fatalf("sheets %+v", wb.Sheets)
	}
	s := wb.Sheets[0]
	get := func(ref string) Cell {
		r, c, _ := ParseRef(ref)
		return s.Cells[Key(r, c)]
	}
	if v := get("A1").V; v.K != calc.Str || v.S != "Item" {
		t.Fatal(v)
	}
	if v := get("D1").V; v.S != "Rich text" {
		t.Fatalf("rich text %q", v.S)
	}
	if v := get("A2").V; v.S != "Widget" {
		t.Fatalf("phonetic run leaked: %q", v.S)
	}
	if v := get("A3").V; v.S != "café & co" {
		t.Fatal(v.S)
	}
	if v := get("A5").V; v.S != "inline text" {
		t.Fatal(v.S)
	}
	if f := get("C4").F; f == nil || f.Text != "B4*(1+Rate)" {
		t.Fatalf("shared formula %+v", f)
	}
	if v := get("C4").V; v.N != 36 {
		t.Fatal(v)
	}
	if get("D2").V.K != calc.Bool || get("D4").V.K != calc.Err || get("D4").V.ErrCode() != calc.ErrNA {
		t.Fatal("types")
	}
	if f := get("B6").F; f == nil || f.Array == nil || *f.Array != (Rect{5, 1, 6, 1}) {
		t.Fatalf("array %+v", f)
	}
	if get("B7").Flags&FlagSpilled == 0 {
		t.Fatal("array member not flagged")
	}
	if s.FreezeRows != 1 || s.FreezeCols != 0 {
		t.Fatal("freeze", s.FreezeRows)
	}
	if len(s.Merges) != 1 || s.Merges[0] != (Rect{8, 0, 8, 1}) {
		t.Fatal("merge", s.Merges)
	}
	if s.Cols[0].Width != 18.7109375 || s.Cols[2].Width != 12 || s.Rows[1].Height != 30 {
		t.Fatal("sizes")
	}
	if len(wb.Names) != 2 || wb.Names[1].LocalSheet != s.ID {
		t.Fatalf("names %+v", wb.Names)
	}
	if wb.ReadOnly {
		t.Fatal("unexpected read-only", wb.ReadOnlyReason)
	}
	xf := wb.Styles.Xfs[5]
	if xf.Align == nil || xf.Align.H != "center" || !xf.Align.Wrap || xf.Align.Indent != 1 {
		t.Fatalf("xf %+v", xf)
	}
	if wb.Styles.FillColor(2) != "#ffff00" || !wb.Styles.FontAt(1).Bold || wb.Styles.BorderAt(1).Left.Style != "thin" {
		t.Fatal("style resolution")
	}
}

func partsOf(t testing.TB, data []byte) map[string][]byte {
	t.Helper()
	p, err := opc.Open(data, opc.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]byte{}
	for _, n := range p.Names() {
		b, _ := p.Part(n)
		out[n] = b
	}
	return out
}

func TestRoundTripUntouched(t *testing.T) {
	wb, data := open(t)
	out, err := wb.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	a, b := partsOf(t, data), partsOf(t, out)
	if len(a) != len(b) {
		t.Fatalf("%d parts became %d", len(a), len(b))
	}
	for n, x := range a {
		if !bytes.Equal(x, b[n]) {
			t.Errorf("part %s changed", n)
		}
	}
}

func TestEditPreservesUnknown(t *testing.T) {
	wb, _ := open(t)
	s := wb.Sheets[0]
	s.Cells[Key(1, 1)] = Cell{V: calc.Number(99)}
	s.Cells[Key(10, 0)] = Cell{V: calc.Text("new string"), SI: 0}
	s.Cells[Key(11, 0)] = Cell{V: calc.Text("Item")} // reuses the shared string
	s.Dirty = true
	out, err := wb.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	wb2, err := Open(out, opc.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	s2 := wb2.Sheets[0]
	if s2.Cells[Key(1, 1)].V.N != 99 || s2.Cells[Key(10, 0)].V.S != "new string" || s2.Cells[Key(11, 0)].V.S != "Item" {
		t.Fatal("edit lost")
	}
	if s2.Cells[Key(11, 0)].SI != 1 {
		t.Fatalf("shared string not reused: %d", s2.Cells[Key(11, 0)].SI)
	}
	if v := s2.Cells[Key(0, 3)].V; v.S != "Rich text" {
		t.Fatal("rich text value", v)
	}
	parts := partsOf(t, out)
	sheet := string(parts["xl/worksheets/sheet1.xml"])
	for _, want := range []string{"mc:Ignorable=\"x14ac xr xr2 xr3\"", "<conditionalFormatting sqref=\"B2:B4\">", "<dataValidations count=\"1\">", "<hyperlink ref=\"A1\"", "x14:conditionalFormattings", "<pane ySplit=\"1\"", "<pageSetup orientation=\"portrait\"/>", "<sheetPr><pageSetUpPr fitToPage=\"1\"/></sheetPr>", "_xlfn.CUBEVALUE(1)", "WEBSERVICE(&#34;http", "t=\"array\" ref=\"B6:B7\""} {
		if !strings.Contains(sheet, want) && !strings.Contains(sheet, strings.ReplaceAll(want, "&#34;", "&quot;")) && !strings.Contains(sheet, strings.ReplaceAll(want, "&#34;", "\"")) {
			t.Errorf("rewritten sheet lost %q", want)
		}
	}
	if !strings.Contains(string(parts["xl/sharedStrings.xml"]), "<r><rPr><b/>") {
		t.Error("rich text run lost from shared strings")
	}
	if strings.Contains(string(parts["xl/sharedStrings.xml"]), "caf&#233;") == false && !strings.Contains(string(parts["xl/sharedStrings.xml"]), "café") {
		t.Error("shared strings rewritten")
	}
	if _, ok := parts["xl/calcChain.xml"]; ok {
		t.Error("stale calc chain kept")
	}
	if !strings.Contains(string(parts["xl/workbook.xml"]), "fullCalcOnLoad=\"1\"") {
		t.Error("full calc on load not set")
	}
	if !bytes.Equal(parts["xl/worksheets/sheet2.xml"], partsOf(t, buildZip(t))["xl/worksheets/sheet2.xml"]) {
		t.Error("untouched sheet changed")
	}
	if !bytes.Equal(parts["xl/styles.xml"], partsOf(t, buildZip(t))["xl/styles.xml"]) {
		t.Error("untouched styles changed")
	}
}

func TestStyleApply(t *testing.T) {
	wb, _ := open(t)
	bold, red, fill := true, "#ff0000", "#00ff00"
	idx, err := wb.Styles.Apply(0, StylePatch{Bold: &bold, FontColor: &red, Fill: &fill, NumFmt: strPtr("0.000")})
	if err != nil {
		t.Fatal(err)
	}
	again, _ := wb.Styles.Apply(0, StylePatch{Bold: &bold, FontColor: &red, Fill: &fill, NumFmt: strPtr("0.000")})
	if idx != again || idx < 6 {
		t.Fatalf("idx %d again %d", idx, again)
	}
	wb.Sheets[0].Cells[Key(0, 0)] = Cell{V: calc.Number(1), S: idx}
	wb.Sheets[0].Dirty = true
	out, err := wb.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	wb2, err := Open(out, opc.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	x := wb2.Styles.Xfs[idx]
	if !wb2.Styles.FontAt(x.FontID).Bold || wb2.Styles.FillColor(x.FillID) != "#00ff00" || wb2.Styles.NumFmtCode(x.NumFmtID, nil) != "0.000" {
		t.Fatalf("style lost: %+v", x)
	}
	st := string(partsOf(t, out)["xl/styles.xml"])
	for _, want := range []string{"<dxfs count=\"1\">", "x14:slicerStyles", "mc:Ignorable=\"x14ac\"", "quotePrefix=\"1\"", "<protection locked=\"0\"/>", "x14ac:knownFonts"} {
		if !strings.Contains(st, want) {
			t.Errorf("styles lost %q", want)
		}
	}
}

func strPtr(s string) *string { return &s }

func TestAddRemoveSheet(t *testing.T) {
	wb, _ := open(t)
	s, err := wb.AddSheet("New sheet", 1)
	if err != nil {
		t.Fatal(err)
	}
	s.Cells[Key(0, 0)] = Cell{V: calc.Text("hi")}
	wb.Sheets = append(wb.Sheets[:2:2], wb.Sheets[2:]...)
	out, err := wb.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	wb2, err := Open(out, opc.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if len(wb2.Sheets) != 3 || wb2.Sheets[1].Name != "New sheet" || wb2.Sheets[1].Cells[Key(0, 0)].V.S != "hi" {
		t.Fatalf("sheets %d", len(wb2.Sheets))
	}
	if wb2.Names[1].LocalSheet != wb2.Sheets[0].ID {
		t.Fatal("local sheet id")
	}
	// Remove the first sheet's twin (the hidden one).
	wb2.Sheets = wb2.Sheets[:2]
	wb2.wbDirty = true
	out2, err := wb2.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := partsOf(t, out2)["xl/worksheets/sheet2.xml"]; ok {
		t.Fatal("deleted sheet part kept")
	}
	if _, err := Open(out2, opc.Limits{}); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.AddSheet("bad:name", 0); err == nil {
		t.Fatal("bad name accepted")
	}
	if _, err := wb.AddSheet("sales", 0); err == nil {
		t.Fatal("duplicate name accepted")
	}
}

func TestReadOnlyTriggers(t *testing.T) {
	prot := buildZip(t)
	p, _ := opc.Open(prot, opc.Limits{})
	d, _ := p.Part("xl/worksheets/sheet2.xml")
	d = bytes.Replace(d, []byte("<sheetData>"), []byte("<sheetProtection password=\"CC1A\" sheet=\"1\"/><sheetData>"), 1)
	// sheetProtection must precede... only the order differs, we read by name.
	_ = p.SetPart("xl/worksheets/sheet2.xml", "", d)
	data, _ := p.Bytes()
	wb, err := Open(data, opc.Limits{})
	if err != nil || !wb.ReadOnly || !strings.HasPrefix(wb.ReadOnlyReason, ReasonProtected) {
		t.Fatalf("protected: %v %v", err, wb)
	}
	if _, err := wb.Bytes(); err == nil || !strings.HasPrefix(err.Error(), "read-only:") {
		t.Fatalf("serialize read-only: %v", err)
	}
	// signed
	p, _ = opc.Open(buildZip(t), opc.Limits{})
	p.AddDefault("sigx", "application/xml")
	_ = p.SetPart("_xmlsignatures/sig1.sigx", "", []byte("<x/>"))
	data, _ = p.Bytes()
	wb, err = Open(data, opc.Limits{})
	if err != nil || !wb.ReadOnly || !strings.HasPrefix(wb.ReadOnlyReason, ReasonSigned) {
		t.Fatalf("signed: %v", err)
	}
	// legacy formats
	if _, err := Open(append([]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}, make([]byte, 100)...), opc.Limits{}); err == nil || !strings.HasPrefix(err.Error(), "unsupported:") {
		t.Fatalf("xls: %v", err)
	}
	if _, err := Open([]byte("not a zip"), opc.Limits{}); err == nil || !strings.HasPrefix(err.Error(), "invalid-document:") {
		t.Fatalf("garbage: %v", err)
	}
}

func TestCSV(t *testing.T) {
	rows, err := ParseCSV([]byte("\xef\xbb\xbfa,b,c\r\n\"x,1\",\"say \"\"hi\"\"\",\"line\nbreak\"\r\n1;2\n"), ',')
	if err != nil || len(rows) != 3 || rows[0][0] != "a" || rows[1][0] != "x,1" || rows[1][1] != "say \"hi\"" || rows[1][2] != "line\nbreak" || len(rows[2]) != 1 {
		t.Fatalf("%v %v", rows, err)
	}
	out := WriteCSV(rows[:2], ',')
	back, err := ParseCSV([]byte(out), ',')
	if err != nil || len(back) != 2 || back[1][2] != "line\nbreak" {
		t.Fatalf("%q %v", out, err)
	}
	rows, _ = ParseCSV([]byte("a;b\n1;2"), ';')
	if len(rows) != 2 || rows[1][1] != "2" {
		t.Fatal(rows)
	}
}

func TestEscapeRoundTrip(t *testing.T) {
	for _, s := range []string{"plain", "a<b&c>d", "tab\there", "ctl\x01char", "_x0041_ literal", " lead", "emoji \U0001F600"} {
		if got := unescapeX(unescText(escapeXText(s))); got != s {
			t.Errorf("%q came back %q", s, got)
		}
	}
}

func FuzzOpen(f *testing.F) {
	f.Add(buildZip(f))
	f.Add([]byte("PK\x03\x04"))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		wb, err := Open(data, opc.Limits{MaxTotalSize: 8 << 20, MaxPartSize: 4 << 20})
		if err != nil || wb.ReadOnly {
			return
		}
		_, _ = wb.Bytes()
	})
}

func FuzzSplitDoc(f *testing.F) {
	f.Add([]byte("<a><b/><c>x</c></a>"))
	f.Add([]byte("<?xml version=\"1.0\"?><a xmlns:x=\"u\"><x:b/></a>"))
	f.Fuzz(func(t *testing.T, data []byte) {
		d, err := splitDoc(data)
		if err != nil {
			return
		}
		d.bytes()
	})
}

func FuzzParseCSV(f *testing.F) {
	f.Add([]byte("a,b\n\"c\",d"), ',')
	f.Fuzz(func(t *testing.T, data []byte, delim rune) {
		_, _ = ParseCSV(data, delim)
	})
}
