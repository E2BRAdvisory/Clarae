package pptx

import (
	"math/rand"
	"strings"
	"testing"

	"clarae/apps/desktop/internal/office/opc"
)

func hasPart(f *pkgFiles, name string) bool { _, ok := f.parts[name]; return ok }

func TestDeletedMediaPostersAndChartsLeaveThePackage(t *testing.T) {
	// media: the video goes, the poster stays while the audio uses it, then it goes too
	doc := mustOpen(t, mediaFiles(t).zip(t))
	files, saved := saveEdited(t, doc, func(d *Deck) {
		d.Slides[0].Shapes = d.Slides[0].Shapes[:2] // the video (4) and the audio (5) go
	})
	_ = saved
	if hasPart(files, "ppt/media/media1.mp4") || hasPart(files, "ppt/media/media2.wav") || hasPart(files, "ppt/media/image1.png") {
		t.Fatalf("deleted media and poster stay in the package: %v", files.names)
	}
	rels := files.str("ppt/slides/_rels/slide1.xml.rels")
	if strings.Contains(rels, "media") || strings.Contains(rels, "image") {
		t.Fatalf("relationships of deleted media stay:\n%s", rels)
	}
	if strings.Contains(files.str("[Content_Types].xml"), "/ppt/media/") {
		t.Fatal("an override of a deleted part stays")
	}
	// only the video: the audio and the shared poster stay
	doc = mustOpen(t, mediaFiles(t).zip(t))
	files, _ = saveEdited(t, doc, func(d *Deck) {
		sh := d.Slides[0].Shapes
		d.Slides[0].Shapes = dropAt(sh, 2)
	})
	if hasPart(files, "ppt/media/media1.mp4") || !hasPart(files, "ppt/media/media2.wav") || !hasPart(files, "ppt/media/image1.png") {
		t.Fatalf("parts: %v", files.names)
	}

	// charts with their workbook
	doc = mustOpen(t, blankFiles(t).zip(t))
	_, saved = saveEdited(t, doc, func(d *Deck) {
		d.Slides[0].Shapes = append(d.Slides[0].Shapes, newChartShape(10, "column", colTable()))
	})
	with := cloneDeck(t, saved)
	files, _ = saveEdited(t, doc, func(d *Deck) { d.Slides[0].Shapes = d.Slides[0].Shapes[:2] })
	if hasPart(files, "ppt/charts/chart1.xml") || hasPart(files, wbPart1) || hasPart(files, "ppt/charts/_rels/chart1.xml.rels") {
		t.Fatalf("a deleted chart stays: %v", files.names)
	}
	// and comes back with its workbook through the session grave
	files, saved = saveEdited(t, doc, func(d *Deck) { *d = with })
	if c := findShape(t, saved.Slides[0], 10).Chart; c == nil || !c.Workbook || !same(c.Table, colTable()) {
		t.Fatalf("chart after undo: %+v", c)
	}
	if !hasPart(files, wbPart1) {
		t.Fatalf("the workbook did not come back: %v", files.names)
	}

	// a picture
	doc = mustOpen(t, richFiles(t).zip(t))
	files, _ = saveEdited(t, doc, func(d *Deck) {
		var keep []Shape
		for _, s := range d.Slides[2].Shapes {
			if s.Kind != KindPicture {
				keep = append(keep, s)
			}
		}
		d.Slides[2].Shapes = keep
	})
	if !hasPart(files, "ppt/media/image1.png") { // slide 2 still uses it
		t.Fatal("a shared image was dropped")
	}
	if strings.Contains(files.str("ppt/slides/_rels/slide3.xml.rels"), "image") {
		t.Fatal("the relationship of the deleted picture stays")
	}
}

func TestOpaqueMediaAndChartUndoStillWork(t *testing.T) {
	p := mediaFiles(t)
	p.replace(t, "ppt/slides/slide1.xml", `<a:blip r:embed="rId4"/><a:stretch>`, `<a:blip/><a:stretch>`) // the video stays opaque
	doc := mustOpen(t, p.zip(t))
	orig := cloneDeck(t, doc.Deck())
	if findShape(t, orig.Slides[0], 4).Kind != KindOpaque {
		t.Fatal("fixture")
	}
	files, _ := saveEdited(t, doc, func(d *Deck) {
		sh := d.Slides[0].Shapes
		d.Slides[0].Shapes = dropAt(sh, 2)
	})
	if hasPart(files, "ppt/media/media1.mp4") {
		t.Fatal("the deleted opaque media stays")
	}
	files, saved := saveEdited(t, doc, func(d *Deck) { *d = orig })
	if !hasPart(files, "ppt/media/media1.mp4") || findShape(t, saved.Slides[0], 4).Kind != KindOpaque {
		t.Fatalf("the opaque media did not come back: %v", files.names)
	}
}

func TestUnusedRelationshipsTheFileHadAreLeftAlone(t *testing.T) {
	p := mediaFiles(t)
	p.replace(t, "ppt/slides/_rels/slide1.xml.rels", "</Relationships>", `<Relationship Id="rId9" Type="`+relBase+`image" Target="../media/image1.png"/></Relationships>`)
	doc := mustOpen(t, p.zip(t))
	files, _ := saveEdited(t, doc, func(d *Deck) { d.Slides[0].Shapes[0].Name = "renamed" })
	if !strings.Contains(files.str("ppt/slides/_rels/slide1.xml.rels"), "rId9") {
		t.Fatal("an unused relationship the file had was removed")
	}
}

func TestWorkbookCellsWithoutPositions(t *testing.T) {
	doc := mustOpen(t, blankFiles(t).zip(t))
	files, _ := saveEdited(t, doc, func(d *Deck) {
		d.Slides[0].Shapes = append(d.Slides[0].Shapes, newChartShape(10, "column", colTable()))
	})
	wb := []byte(files.str(wbPart1))
	set := func(sheet string) []byte {
		out, err := replaceSheetData(wb, sheet)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	// rows and cells without r: A1 B1 / A2 B2
	out, err := setWorkbookCells(set(`<row><c t="inlineStr"><is><t>x</t></is></c><c><v>1</v></c></row><row><c><v>2</v></c></row>`), "Sheet1", map[cellKey]cellVal{{row: 2, col: 1}: {num: fp(7)}})
	if err != nil {
		t.Fatal(err)
	}
	x := sheetXML(t, out)
	for _, w := range []string{`<row r="1">`, `<c t="inlineStr" r="A1">`, `<c r="B1">`, `<row r="2">`, `<c r="A2">`, `<c r="B2"><v>7</v>`} {
		if !strings.Contains(x, w) {
			t.Fatalf("%s missing:\n%s", w, x)
		}
	}
	// out of order is refused
	for _, rows := range []string{
		`<row r="3"><c r="A3"/></row><row r="2"><c r="A2"/></row>`,
		`<row r="1"><c r="B1"/><c r="A1"/></row>`,
		`<row r="1"><c r="A2"/></row>`,
		`<row r="0"/>`,
	} {
		if _, err := setWorkbookCells(set(rows), "Sheet1", map[cellKey]cellVal{{row: 5, col: 0}: {num: fp(1)}}); err == nil || !strings.HasPrefix(err.Error(), "unsupported:") {
			t.Fatalf("%s: %v", rows, err)
		}
	}
}

func TestChartEditCountsTheGrowthOfTheWorkbook(t *testing.T) {
	doc := mustOpen(t, blankFiles(t).zip(t))
	files, _ := saveEdited(t, doc, func(d *Deck) {
		d.Slides[0].Shapes = append(d.Slides[0].Shapes, newChartShape(10, "column", colTable()))
	})
	rng := rand.New(rand.NewSource(1)) //nolint:gosec // deterministic padding of a test file
	pad := func(n int) []byte { b := make([]byte, n); _, _ = rng.Read(b); return b }
	build := func(n int) []byte {
		f := &pkgFiles{names: append([]string(nil), files.names...), parts: map[string][]byte{}}
		for k, v := range files.parts {
			f.parts[k] = v
		}
		f.replace(t, "[Content_Types].xml", "<Default Extension=\"xml\"", `<Default Extension="bin" ContentType="application/octet-stream"/><Default Extension="xml"`)
		f.parts["ppt/pad.bin"] = pad(n)
		f.names = append(f.names, "ppt/pad.bin")
		return f.zip(t)
	}
	n := maxDeckBytes - 100_000
	z := build(n)
	n -= len(z) - (maxDeckBytes - 3000) // leave about 3 kB below the limit
	z = build(n)
	if len(z) > maxDeckBytes-1000 || len(z) < maxDeckBytes-6000 {
		t.Fatalf("fixture size %d", len(z))
	}
	d2 := mustOpen(t, z)
	dk := cloneDeck(t, d2.Deck())
	c := findShape(t, dk.Slides[0], 10).Chart
	for i := 0; i < 40; i++ { // a table that grows the workbook and the chart by far more than 3 kB
		c.Table.Series = append(c.Table.Series, TableSeries{Name: strings.Repeat("n", 200), Values: []*float64{fp(1), fp(2), fp(3)}})
	}
	if _, _, err := d2.SaveDeck(dk); err == nil || !strings.Contains(err.Error(), "too-large") {
		t.Fatalf("growth past the limit: %v", err)
	}
	// a small edit still fits
	dk = cloneDeck(t, d2.Deck())
	findShape(t, dk.Slides[0], 10).Chart.Title = "Hi"
	if _, _, err := d2.SaveDeck(dk); err != nil {
		t.Fatal(err)
	}
}

// replaceSheetData returns the workbook with the content of sheetData of its first sheet replaced.
func replaceSheetData(wb []byte, rows string) ([]byte, error) {
	pkg, err := opc.Open(wb, opc.DefaultLimits())
	if err != nil {
		return nil, err
	}
	b, err := pkg.ReadPart("xl/worksheets/sheet1.xml")
	if err != nil {
		return nil, err
	}
	s := string(b)
	i, j := strings.Index(s, "<sheetData>"), strings.Index(s, "</sheetData>")
	if i < 0 || j < 0 {
		s = strings.Replace(s, "<sheetData/>", "<sheetData></sheetData>", 1)
		i, j = strings.Index(s, "<sheetData>"), strings.Index(s, "</sheetData>")
	}
	s = s[:i+len("<sheetData>")] + rows + s[j:]
	if err := pkg.SetPart("xl/worksheets/sheet1.xml", "", []byte(s)); err != nil {
		return nil, err
	}
	return pkg.Bytes()
}

func sheetXML(t testing.TB, wb []byte) string {
	t.Helper()
	pkg, err := opc.Open(wb, opc.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	b, err := pkg.ReadPart("xl/worksheets/sheet1.xml")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// dropAt returns the shapes without the one at index i (in a new slice).
func dropAt(sh []Shape, i int) []Shape {
	out := append([]Shape(nil), sh[:i]...)
	return append(out, sh[i+1:]...)
}
