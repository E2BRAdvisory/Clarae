package opc

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"errors"
	"hash/crc32"
	"io"
	"strings"
	"testing"
)

type entry struct {
	name   string
	data   string
	method uint16
	extra  []byte
}

const (
	ctXML    = "application/xml"
	ctSheet  = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"
	ctCustom = "application/vnd.test.custom+xml"
)

const baseContentTypes = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Default Extension="bin" ContentType="application/octet-stream"/><Override PartName="/xl/workbook.xml" ContentType="` + ctSheet + `"/></Types>`

const baseRels = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml" x:note="keep" xmlns:x="urn:test"/></Relationships>`

func buildZip(t testing.TB, entries []entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		h := &zip.FileHeader{Name: e.name, Method: e.method, Extra: e.extra}
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, e.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func basePackage(t testing.TB) []byte {
	chart := strings.Repeat("<c:chart>untouched</c:chart>", 200)
	return buildZip(t, []entry{
		{name: "[Content_Types].xml", data: baseContentTypes, method: zip.Deflate},
		{name: "_rels/.rels", data: baseRels, method: zip.Deflate},
		{name: "xl/workbook.xml", data: "<workbook/>", method: zip.Deflate},
		{name: "xl/charts/chart1.xml", data: chart, method: zip.Deflate, extra: []byte{0xAA, 0xBB, 0x03, 0x00, 1, 2, 3}},
		{name: "docProps/thumbnail.bin", data: "\x00\x01\x02 stored thumbnail", method: zip.Store},
		{name: "customXml/item1.xml", data: "<x/>", method: zip.Deflate},
	})
}

type rawEntry struct {
	method     uint16
	crc        uint32
	comp, size uint64
	extra      string
	date, time uint16
	raw        []byte
}

func rawOf(t *testing.T, data []byte) map[string]rawEntry {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]rawEntry{}
	for _, f := range zr.File {
		r, err := f.OpenRaw()
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(r)
		out[f.Name] = rawEntry{f.Method, f.CRC32, f.CompressedSize64, f.UncompressedSize64, string(f.Extra), f.ModifiedDate, f.ModifiedTime, raw}
	}
	return out
}

func TestRoundTripKeepsUntouchedPartsByteForByte(t *testing.T) {
	in := basePackage(t)
	p, err := Open(in, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.SetPart("xl/workbook.xml", "", []byte("<workbook changed/>")); err != nil {
		t.Fatal(err)
	}
	out, err := p.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	before, after := rawOf(t, in), rawOf(t, out)
	if len(after) != len(before) {
		t.Fatalf("%d parts after, %d before", len(after), len(before))
	}
	for name, b := range before {
		a := after[name]
		if name == "xl/workbook.xml" {
			if a.crc == b.crc {
				t.Errorf("the changed part did not change")
			}
			continue
		}
		if a.method != b.method || a.crc != b.crc || a.comp != b.comp || a.size != b.size || a.extra != b.extra || a.date != b.date || a.time != b.time || !bytes.Equal(a.raw, b.raw) {
			t.Errorf("%s was not passed through unchanged:\nbefore %+v\nafter  %+v", name, b, a)
		}
	}
	// The order of the archive is kept.
	q, err := Open(out, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	p0, _ := Open(in, Limits{})
	if strings.Join(q.Names(), ",") != strings.Join(p0.Names(), ",") {
		t.Errorf("order %v, was %v", q.Names(), p0.Names())
	}
	got, _ := q.Part("xl/workbook.xml")
	if string(got) != "<workbook changed/>" {
		t.Errorf("workbook = %q", got)
	}
	if err := q.Check(); err != nil {
		t.Error(err)
	}
}

func TestUntouchedPackageWritesTheSameParts(t *testing.T) {
	in := basePackage(t)
	p, _ := Open(in, Limits{})
	out, err := p.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	before, after := rawOf(t, in), rawOf(t, out)
	for name, b := range before {
		a := after[name]
		if a.crc != b.crc || !bytes.Equal(a.raw, b.raw) || a.method != b.method {
			t.Errorf("%s differs", name)
		}
	}
	ct, _ := Open(out, Limits{})
	orig, _ := p.Part(ContentTypesName)
	again, _ := ct.Part(ContentTypesName)
	if !bytes.Equal(orig, again) {
		t.Error("[Content_Types].xml was rewritten without a change")
	}
}

func TestContentTypesStayConsistent(t *testing.T) {
	p, _ := Open(basePackage(t), Limits{})
	// A new .xml part with the type of the Default needs no Override.
	if err := p.SetPart("xl/styles.xml", ctXML, []byte("<s/>")); err != nil {
		t.Fatal(err)
	}
	if len(p.ContentTypes().Overrides) != 1 {
		t.Errorf("overrides %v", p.ContentTypes().Overrides)
	}
	// Another type needs one, and replacing it replaces the Override.
	if err := p.SetPart("xl/custom.xml", ctCustom, []byte("<c/>")); err != nil {
		t.Fatal(err)
	}
	if err := p.SetPart("XL/Custom.xml", ctSheet, []byte("<c2/>")); err != nil {
		t.Fatal(err)
	}
	if p.ContentType("xl/custom.xml") != ctSheet || len(p.parts) != 8 {
		t.Errorf("type %q, %d parts", p.ContentType("xl/custom.xml"), len(p.parts))
	}
	n := 0
	for _, o := range p.ContentTypes().Overrides {
		if strings.EqualFold(o.PartName, "/xl/custom.xml") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d overrides of the part", n)
	}
	// A part with an unknown extension and no type is refused.
	if err := p.SetPart("x/y.unknown", "", []byte("1")); err == nil {
		t.Error("a part without a content type must be refused")
	}
	if err := p.SetPart(ContentTypesName, ctXML, nil); err == nil {
		t.Error("the content types are managed")
	}
	out, err := p.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	q, err := Open(out, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if q.ContentType("xl/custom.xml") != ctSheet || q.ContentType("xl/styles.xml") != ctXML {
		t.Error("content types lost in the round trip")
	}
	if err := q.Check(); err != nil {
		t.Error(err)
	}
	// Deleting drops the Override and the relationships part of the part.
	if err := q.SetRels("xl/custom.xml", []Relationship{{ID: "r1", Type: "t", Target: "styles.xml"}}); err != nil {
		t.Fatal(err)
	}
	if !q.DeletePart("xl/custom.xml") || q.Has("xl/_rels/custom.xml.rels") || q.Has("xl/custom.xml") {
		t.Error("delete left parts behind")
	}
	for _, o := range q.ContentTypes().Overrides {
		if strings.EqualFold(o.PartName, "/xl/custom.xml") {
			t.Error("override left behind")
		}
	}
	if err := q.Check(); err != nil {
		t.Error(err)
	}
}

func TestRelationshipsKeepUnknownAttributes(t *testing.T) {
	p, _ := Open(basePackage(t), Limits{})
	rels, err := p.Rels("")
	if err != nil || len(rels) != 1 || len(rels[0].Extra) != 1 || rels[0].Extra[0].Value != "keep" {
		t.Fatalf("rels %+v %v", rels, err)
	}
	rels = append(rels, Relationship{ID: "rId2", Type: "ext", Target: "https://example.com/?a=1&b=2", TargetMode: "External"})
	if err := p.SetRels("", rels); err != nil {
		t.Fatal(err)
	}
	out, _ := p.Bytes()
	q, _ := Open(out, Limits{})
	back, err := q.Rels("")
	if err != nil || len(back) != 2 || back[0].Extra[0].Name.Space != "urn:test" || back[0].Extra[0].Value != "keep" || back[1].Target != rels[1].Target || back[1].TargetMode != "External" {
		t.Fatalf("back %+v %v", back, err)
	}
	if err := q.Check(); err != nil {
		t.Error(err) // the external target needs no part
	}
	if err := q.SetRels("", []Relationship{{ID: "a"}, {ID: "a"}}); err == nil {
		t.Error("repeated ids must be refused")
	}
	if rs, err := q.Rels("xl/workbook.xml"); err != nil || rs != nil {
		t.Errorf("no rels part: %v %v", rs, err)
	}
}

func TestRelsNamesAndTargets(t *testing.T) {
	cases := map[string]string{"": "_rels/.rels", "xl/workbook.xml": "xl/_rels/workbook.xml.rels", "a.xml": "_rels/a.xml.rels"}
	for src, want := range cases {
		if got := RelsName(src); got != want {
			t.Errorf("RelsName(%q) = %q", src, got)
		}
		if back, ok := SourceOfRels(want); !ok || back != src {
			t.Errorf("SourceOfRels(%q) = %q %v", want, back, ok)
		}
	}
	if _, ok := SourceOfRels("xl/workbook.xml"); ok {
		t.Error("not a rels part")
	}
	tg := map[string][2]string{
		"xl/workbook.xml|worksheets/sheet1.xml": {"xl/worksheets/sheet1.xml", "ok"},
		"xl/workbook.xml|../docProps/app.xml":   {"docProps/app.xml", "ok"},
		"xl/workbook.xml|/docProps/app.xml":     {"docProps/app.xml", "ok"},
		"xl/workbook.xml|../../etc/passwd":      {"", ""},
		"|xl/workbook.xml":                      {"xl/workbook.xml", "ok"},
		"|../x":                                 {"", ""},
		"|":                                     {"", ""},
	}
	for k, want := range tg {
		parts := strings.SplitN(k, "|", 2)
		got, ok := ResolveTarget(parts[0], Relationship{Target: parts[1]})
		if got != want[0] || ok != (want[1] == "ok") {
			t.Errorf("ResolveTarget(%q) = %q %v", k, got, ok)
		}
	}
	if _, ok := ResolveTarget("", Relationship{Target: "http://x", TargetMode: "External"}); ok {
		t.Error("external")
	}
}

func TestHostileArchives(t *testing.T) {
	ok := entry{name: "[Content_Types].xml", data: baseContentTypes, method: zip.Deflate}
	with := func(extra ...entry) []byte { return buildZip(t, append([]entry{ok}, extra...)) }
	bomb := strings.Repeat("\x00", 4<<20)

	cases := []struct {
		name string
		data []byte
		lim  Limits
		kind error
	}{
		{"not a zip", []byte("PK nothing"), Limits{}, ErrInvalid},
		{"empty", nil, Limits{}, ErrInvalid},
		{"no content types", buildZip(t, []entry{{name: "a.xml", data: "<a/>", method: zip.Deflate}}), Limits{}, ErrInvalid},
		{"bad content types", buildZip(t, []entry{{name: ContentTypesName, data: "<Types", method: zip.Deflate}}), Limits{}, ErrInvalid},
		{"wrong root", buildZip(t, []entry{{name: ContentTypesName, data: "<a/>", method: zip.Deflate}}), Limits{}, ErrInvalid},
		{"dotdot", with(entry{name: "../evil.xml", data: "x", method: zip.Deflate}), Limits{}, ErrInvalid},
		{"nested dotdot", with(entry{name: "a/../../evil.xml", data: "x", method: zip.Deflate}), Limits{}, ErrInvalid},
		{"dot segment", with(entry{name: "a/./b.xml", data: "x", method: zip.Deflate}), Limits{}, ErrInvalid},
		{"absolute", with(entry{name: "/etc/passwd", data: "x", method: zip.Deflate}), Limits{}, ErrInvalid},
		{"backslash", with(entry{name: "a\\b.xml", data: "x", method: zip.Deflate}), Limits{}, ErrInvalid},
		{"volume", with(entry{name: "C:/x.xml", data: "x", method: zip.Deflate}), Limits{}, ErrInvalid},
		{"empty segment", with(entry{name: "a//b.xml", data: "x", method: zip.Deflate}), Limits{}, ErrInvalid},
		{"control char", with(entry{name: "a\x00b.xml", data: "x", method: zip.Deflate}), Limits{}, ErrInvalid},
		{"duplicate", with(entry{name: "a.xml", data: "1", method: zip.Deflate}, entry{name: "a.xml", data: "2", method: zip.Deflate}), Limits{}, ErrInvalid},
		{"duplicate ignoring case", with(entry{name: "xl/A.xml", data: "1", method: zip.Deflate}, entry{name: "XL/a.XML", data: "2", method: zip.Deflate}), Limits{}, ErrInvalid},
		{"duplicate of the content types", with(entry{name: "[content_types].xml", data: "1", method: zip.Deflate}), Limits{}, ErrInvalid},
		{"too many entries", with(entry{name: "a", data: "1"}, entry{name: "b", data: "1"}, entry{name: "c", data: "1"}), Limits{MaxEntries: 3}, ErrLimit},
		{"zip bomb", with(entry{name: "bomb.xml", data: bomb, method: zip.Deflate}), Limits{}, ErrLimit},
		{"huge part", with(entry{name: "big.xml", data: strings.Repeat("<a>text</a>", 1000), method: zip.Deflate}), Limits{MaxPartSize: 1000}, ErrLimit},
		{"total size", with(entry{name: "a.xml", data: strings.Repeat("0123456789", 100), method: zip.Store}, entry{name: "b.xml", data: strings.Repeat("0123456789", 100), method: zip.Store}), Limits{MaxTotalSize: 1500}, ErrLimit},
		{"unsupported method", rawMethod(t, 14), Limits{}, ErrInvalid},
		{"encrypted", rawFlags(t, 0x1), Limits{}, ErrInvalid},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p, err := Open(c.data, c.lim)
			if err == nil {
				t.Fatalf("accepted (%d parts)", len(p.parts))
			}
			if !errors.Is(err, c.kind) {
				t.Errorf("error %v is not %v", err, c.kind)
			}
			if !strings.HasPrefix(err.Error(), "invalid-document: ") {
				t.Errorf("message %q", err)
			}
		})
	}
	// The same archive is fine with a ratio that allows it.
	if _, err := Open(with(entry{name: "bomb.xml", data: bomb, method: zip.Deflate}), Limits{MaxRatio: 100000}); err != nil {
		t.Errorf("a high ratio limit must accept it: %v", err)
	}
	// A directory entry is no part; one that climbs is still refused.
	if _, err := Open(with(entry{name: "xl/", method: zip.Store}), Limits{}); err != nil {
		t.Errorf("directory entry: %v", err)
	}
	if _, err := Open(with(entry{name: "../", method: zip.Store}), Limits{}); err == nil {
		t.Error("a directory entry with .. must be refused")
	}
}

func rawEntryZip(t *testing.T, h zip.FileHeader, payload []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.CreateHeader(&zip.FileHeader{Name: ContentTypesName, Method: zip.Store})
	_, _ = io.WriteString(w, baseContentTypes)
	rw, err := zw.CreateRaw(&h)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = rw.Write(payload)
	_ = zw.Close()
	return buf.Bytes()
}

func rawMethod(t *testing.T, m uint16) []byte {
	return rawEntryZip(t, zip.FileHeader{Name: "a.xml", Method: m, CRC32: crc32.ChecksumIEEE([]byte("x")), CompressedSize64: 1, UncompressedSize64: 1}, []byte("x"))
}

func rawFlags(t *testing.T, f uint16) []byte {
	return rawEntryZip(t, zip.FileHeader{Name: "a.xml", Method: zip.Store, Flags: f, CRC32: crc32.ChecksumIEEE([]byte("x")), CompressedSize64: 1, UncompressedSize64: 1}, []byte("x"))
}

// A header that lies about the size cannot make a read allocate more than it declared.
func TestLyingSizeIsCaught(t *testing.T) {
	var deflated bytes.Buffer
	fw, _ := flate.NewWriter(&deflated, flate.BestCompression)
	big := bytes.Repeat([]byte("a"), 100_000)
	_, _ = fw.Write(big)
	_ = fw.Close()
	compressed := uint64(deflated.Len()) //nolint:gosec // a length
	data := rawEntryZip(t, zip.FileHeader{Name: "lie.xml", Method: zip.Deflate, CRC32: crc32.ChecksumIEEE(big), CompressedSize64: compressed, UncompressedSize64: 10}, deflated.Bytes())
	p, err := Open(data, Limits{})
	if err != nil {
		return // refused up front is fine too
	}
	if got, err := p.ReadPart("lie.xml"); err == nil {
		t.Fatalf("read %d bytes of a part that declares 10", len(got))
	}
	if _, ok := p.Part("lie.xml"); ok {
		t.Fatal("Part returned the data")
	}
}

func TestSetPartLimitsAndNames(t *testing.T) {
	p, _ := Open(basePackage(t), Limits{MaxPartSize: 6000, MaxEntries: 8})
	if err := p.SetPart("a.xml", ctXML, make([]byte, 6001)); !errors.Is(err, ErrLimit) {
		t.Errorf("part size: %v", err)
	}
	for _, bad := range []string{"../a.xml", "a\\b.xml", "", "a/../b.xml"} {
		if err := p.SetPart(bad, ctXML, []byte("x")); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if err := p.SetPart("/ok.xml", ctXML, []byte("x")); err != nil || !p.Has("ok.xml") || !p.Has("OK.XML") {
		t.Errorf("leading slash: %v", err)
	}
	if err := p.SetPart("ok2.xml", ctXML, []byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := p.SetPart("ok3.xml", ctXML, []byte("x")); !errors.Is(err, ErrLimit) {
		t.Errorf("entry count: %v", err)
	}
	if p.DeletePart(ContentTypesName) || p.DeletePart("missing.xml") {
		t.Error("delete of the content types or of nothing")
	}
}

func TestCheckReportsInconsistencies(t *testing.T) {
	p, _ := Open(basePackage(t), Limits{})
	if err := p.Check(); err != nil {
		t.Fatal(err)
	}
	p.DeletePart("xl/workbook.xml") // the package relationship now dangles, the Override is gone
	err := p.Check()
	if err == nil || !strings.Contains(err.Error(), "xl/workbook.xml") {
		t.Fatalf("Check = %v", err)
	}
	p, _ = Open(basePackage(t), Limits{})
	p.ct.Overrides = append(p.ct.Overrides, Override{PartName: "/nothing.xml", ContentType: ctXML})
	if err := p.Check(); err == nil || !strings.Contains(err.Error(), "nothing.xml") {
		t.Fatalf("Check = %v", err)
	}
}

func TestOutputIsDeterministic(t *testing.T) {
	mk := func() []byte {
		p, _ := Open(basePackage(t), Limits{})
		_ = p.SetPart("xl/new.xml", ctCustom, []byte("<n/>"))
		b, err := p.Bytes()
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	if !bytes.Equal(mk(), mk()) {
		t.Fatal("two saves of the same edit differ")
	}
}

func FuzzOpen(f *testing.F) {
	f.Add(basePackage(f))
	f.Add([]byte("PK\x05\x06" + strings.Repeat("\x00", 18)))
	f.Add(buildZip(f, []entry{{name: ContentTypesName, data: baseContentTypes, method: zip.Store}, {name: "../a", data: "x"}}))
	f.Add(buildZip(f, []entry{{name: ContentTypesName, data: "<Types><Default Extension=\"a\" ContentType=\"b\"/></Types>", method: zip.Deflate}, {name: "_rels/.rels", data: "<Relationships><Relationship Id=\"1\" Target=\"a.a\"/></Relationships>", method: zip.Deflate}, {name: "a.a", data: "z"}}))
	lim := Limits{MaxEntries: 64, MaxTotalSize: 1 << 20, MaxPartSize: 1 << 20, MaxRatio: 100, RatioFloor: 4096}
	f.Fuzz(func(t *testing.T, data []byte) {
		p, err := Open(data, lim)
		if err != nil {
			if !errors.Is(err, ErrInvalid) && !errors.Is(err, ErrLimit) {
				t.Fatalf("an error that is neither invalid nor limit: %v", err)
			}
			return
		}
		for _, n := range p.Names() {
			p.Part(n)
			p.ContentType(n)
			if src, ok := SourceOfRels(n); ok {
				_, _ = p.Rels(src)
			}
		}
		_ = p.Check()
		out, err := p.Bytes()
		if err != nil {
			return // a damaged part cannot be copied
		}
		if _, err := Open(out, lim); err != nil {
			t.Fatalf("the output of Bytes does not open: %v", err)
		}
	})
}
