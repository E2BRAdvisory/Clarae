// Package corpus runs the engines of the office suite (ADR-0074…0078) over the files of
// shared/conformance/office: open, save without changes, reopen (same model, same bytes), then one
// minimal edit per format (the edit is there, everything else is intact), and the text extraction
// that feeds the index. The files are described in that directory's README.md.
package corpus

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"clarae/apps/desktop/internal/office/cad"
	"clarae/apps/desktop/internal/office/docx"
	"clarae/apps/desktop/internal/office/opc"
	"clarae/apps/desktop/internal/office/pptx"
	"clarae/apps/desktop/internal/office/sheet"
	"clarae/apps/desktop/internal/officetext"
)

const corpusDir = "../../../../../shared/conformance/office"

func load(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(corpusDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func parts(t testing.TB, data []byte) map[string][]byte {
	t.Helper()
	p, err := opc.Open(data, opc.DefaultLimits())
	if err != nil {
		t.Fatalf("opc.Open: %v", err)
	}
	out := map[string][]byte{}
	for _, n := range p.Names() {
		b, err := p.ReadPart(n)
		if err != nil {
			t.Fatalf("ReadPart %s: %v", n, err)
		}
		out[n] = b
	}
	return out
}

// changed lists the parts that differ between two packages (decompressed bytes), added or removed
// ones included.
func changed(t testing.TB, a, b []byte) []string {
	t.Helper()
	pa, pb := parts(t, a), parts(t, b)
	set := map[string]bool{}
	for n, x := range pa {
		if y, ok := pb[n]; !ok || !bytes.Equal(x, y) {
			set[n] = true
		}
	}
	for n := range pb {
		if _, ok := pa[n]; !ok {
			set[n] = true
		}
	}
	out := make([]string, 0, len(set))
	for n := range set {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// requireOnly fails unless every changed part is in allowed.
func requireOnly(t testing.TB, got []string, allowed ...string) {
	t.Helper()
	ok := map[string]bool{}
	for _, a := range allowed {
		ok[a] = true
	}
	for _, n := range got {
		if !ok[n] {
			t.Errorf("part %s changed but was not touched by the edit (changed: %v)", n, got)
		}
	}
}

// requireIdentical fails if any of the named parts differs between the two packages.
func requireIdentical(t testing.TB, a, b []byte, names ...string) {
	t.Helper()
	pa, pb := parts(t, a), parts(t, b)
	for _, n := range names {
		x, okA := pa[n]
		y, okB := pb[n]
		if !okA || !okB {
			t.Errorf("part %s missing (before %v, after %v)", n, okA, okB)
			continue
		}
		if !bytes.Equal(x, y) {
			t.Errorf("part %s is not byte-identical after the edit", n)
		}
	}
}

func mustJSON(t testing.TB, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// ---- XLSX ----

func openSheet(t testing.TB, data []byte) *sheet.Session {
	t.Helper()
	s, err := sheet.Open(data, "sample.xlsx", sheet.Options{})
	if err != nil {
		t.Fatalf("sheet.Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// sheetModel is everything the grid can see of the workbook: structure, rendered cells, layout and
// styles, as JSON.
func sheetModel(t testing.TB, s *sheet.Session) string {
	t.Helper()
	info, err := s.Info()
	if err != nil {
		t.Fatal(err)
	}
	info.Dirty, info.CanUndo, info.CanRedo = false, false, false
	var b strings.Builder
	b.WriteString(mustJSON(t, info))
	for _, sh := range info.Sheets {
		cells, err := s.Query(sh.Name, sheet.Range{R1: 0, C1: 0, R2: sh.Rows, C2: sh.Cols})
		if err != nil {
			t.Fatal(err)
		}
		lay, err := s.Layout(sh.Name)
		if err != nil {
			t.Fatal(err)
		}
		b.WriteString(mustJSON(t, cells))
		b.WriteString(mustJSON(t, lay))
	}
	styles, err := s.Styles(0)
	if err != nil {
		t.Fatal(err)
	}
	b.WriteString(mustJSON(t, styles))
	return b.String()
}

func cellText(t testing.TB, s *sheet.Session, name string, row, col int) string {
	t.Helper()
	cells, err := s.Query(name, sheet.Range{R1: row, C1: col, R2: row, C2: col})
	if err != nil || len(cells) != 1 {
		t.Fatalf("Query %s %d,%d: %v (%d cells)", name, row, col, err, len(cells))
	}
	return cells[0].Text
}

func TestXLSXRoundTripUnchanged(t *testing.T) {
	data := load(t, "sample.xlsx")
	s := openSheet(t, data)
	before := sheetModel(t, s)
	out, err := s.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	if got := changed(t, data, out); len(got) != 0 {
		t.Errorf("an unmodified workbook changed parts: %v", got)
	}
	if !bytes.Equal(data, out) {
		t.Error("an unmodified workbook is not written back byte for byte")
	}
	if after := sheetModel(t, openSheet(t, out)); after != before {
		t.Error("the model changed through open, save, reopen")
	}
}

func TestXLSXMinimalEdit(t *testing.T) {
	data := load(t, "sample.xlsx")
	s := openSheet(t, data)
	untouchedBefore := map[string]string{}
	infoBefore, _ := s.Info()
	for _, sh := range infoBefore.Sheets {
		if sh.Name == "Dati" {
			cells, _ := s.Query(sh.Name, sheet.Range{R1: 0, C1: 0, R2: sh.Rows, C2: sh.Cols})
			untouchedBefore[sh.Name] = mustJSON(t, cells)
		}
	}
	if got := cellText(t, s, "Vendite", 1, 3); !strings.Contains(got, "15,00") && !strings.Contains(got, "15.00") {
		t.Fatalf("D2 before the edit is %q, want 15.00", got)
	}
	// B2 (quantity) 6 -> 100: D2 becomes 250, D8 and the summary sheet follow.
	if _, err := s.Apply([]sheet.Op{{Op: "setCell", Sheet: "Vendite", Row: 1, Col: 1, Value: "100"}}, nil); err != nil {
		t.Fatal(err)
	}
	out, err := s.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	// What an edit may rewrite: the sheets with a changed value or formula result, the shared strings
	// and the chain of calculation (rebuilt or dropped, with the content type, the relationship and
	// the workbook entry that point to it).
	requireOnly(t, changed(t, data, out),
		"xl/worksheets/sheet1.xml", "xl/worksheets/sheet2.xml", "xl/sharedStrings.xml", "xl/calcChain.xml",
		"[Content_Types].xml", "xl/_rels/workbook.xml.rels", "xl/workbook.xml")
	requireIdentical(t, data, out,
		"_rels/.rels", "docProps/app.xml", "docProps/core.xml", "xl/styles.xml", "xl/theme/theme1.xml",
		"xl/worksheets/sheet3.xml", "xl/worksheets/_rels/sheet2.xml.rels", "xl/worksheets/_rels/sheet3.xml.rels",
		"xl/drawings/drawing1.xml", "xl/drawings/_rels/drawing1.xml.rels", "xl/charts/chart1.xml", "xl/tables/table1.xml")
	r := openSheet(t, out)
	if got := cellText(t, r, "Vendite", 1, 1); got != "100" {
		t.Errorf("B2 = %q, want 100", got)
	}
	if got := cellText(t, r, "Vendite", 1, 3); !strings.Contains(got, "250") {
		t.Errorf("D2 = %q, want 250", got)
	}
	if got := cellText(t, r, "Riepilogo", 0, 1); !strings.Contains(got, "756") {
		t.Errorf("Riepilogo!B1 = %q, want 756.25 (the sum follows the edit)", got)
	}
	infoAfter, _ := r.Info()
	for _, sh := range infoAfter.Sheets {
		if sh.Name == "Dati" {
			cells, _ := r.Query(sh.Name, sheet.Range{R1: 0, C1: 0, R2: sh.Rows, C2: sh.Cols})
			if mustJSON(t, cells) != untouchedBefore[sh.Name] {
				t.Error("the sheet Dati changed")
			}
		}
	}
	if mustJSON(t, infoAfter.Sheets[0].Merges) != mustJSON(t, infoBefore.Sheets[0].Merges) ||
		infoAfter.Sheets[0].FrozenRows != 1 || infoAfter.Sheets[0].FrozenCols != 1 {
		t.Error("merged cells or frozen panes lost")
	}
	// The model after the reopen is the model of the live session, and a second save is stable.
	if sheetModel(t, r) != sheetModel(t, s) {
		t.Error("the reopened workbook differs from the session that wrote it")
	}
	again, err := r.Serialize()
	if err != nil || !bytes.Equal(again, out) {
		t.Errorf("saving the reopened workbook without changes is not stable (err %v)", err)
	}
}

// ---- DOCX ----

func openDocx(t testing.TB, data []byte) (*docx.Session, *docx.Result) {
	t.Helper()
	s, res, err := docx.Open(data, docx.DefaultLimits())
	if err != nil {
		t.Fatalf("docx.Open: %v", err)
	}
	if res.ReadOnly {
		t.Fatalf("the sample opens read-only: %v", res.Reasons)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, res
}

func countNodes(n *docx.Node, typ string) int {
	if n == nil {
		return 0
	}
	c := 0
	if n.Type == typ {
		c++
	}
	for _, k := range n.Content {
		c += countNodes(k, typ)
	}
	return c
}

func setText(n *docx.Node, from, to string) bool {
	if n == nil {
		return false
	}
	if n.Type == "text" && n.Text == from {
		n.Text = to
		return true
	}
	for _, k := range n.Content {
		if setText(k, from, to) {
			return true
		}
	}
	return false
}

func TestDOCXRoundTripUnchanged(t *testing.T) {
	data := load(t, "sample.docx")
	s, res := openDocx(t, data)
	before := mustJSON(t, res.Doc)
	out, err := s.Save([]byte(before))
	if err != nil {
		t.Fatal(err)
	}
	if got := changed(t, data, out); len(got) != 0 {
		t.Errorf("an unmodified document changed parts: %v", got)
	}
	if !bytes.Equal(data, out) {
		t.Error("an unmodified document is not written back byte for byte")
	}
	_, res2 := openDocx(t, out)
	if mustJSON(t, res2.Doc) != before {
		t.Error("the model changed through open, save, reopen")
	}
	for typ, min := range map[string]int{"heading": 3, "table": 1, "image": 1, "bullet_list": 0} {
		if n := countNodes(res.Doc, typ); n < min {
			t.Errorf("the sample has %d %q nodes, want at least %d (is the schema name right?)", n, typ, min)
		}
	}
}

func TestDOCXMinimalEdit(t *testing.T) {
	data := load(t, "sample.docx")
	s, res := openDocx(t, data)
	doc := res.Doc
	tables, images := countNodes(doc, "table"), countNodes(doc, "image")
	if !setText(doc, "Introduzione", "Introduzione riveduta") {
		t.Fatal("the heading text is not in the model")
	}
	out, err := s.Save([]byte(mustJSON(t, doc)))
	if err != nil {
		t.Fatal(err)
	}
	requireOnly(t, changed(t, data, out), "word/document.xml")
	requireIdentical(t, data, out,
		"_rels/.rels", "docProps/app.xml", "docProps/core.xml", "word/_rels/document.xml.rels", "word/styles.xml",
		"word/numbering.xml", "word/settings.xml", "word/fontTable.xml", "word/footnotes.xml", "word/header1.xml",
		"word/footer1.xml", "word/theme/theme1.xml", "word/media/image1.png", "[Content_Types].xml")
	r, res2 := openDocx(t, out)
	if mustJSON(t, res2.Doc) != mustJSON(t, doc) {
		t.Error("the reopened document differs from the edited one")
	}
	if !bytes.Contains(parts(t, out)["word/document.xml"], []byte("Introduzione riveduta")) {
		t.Error("the edit is not in word/document.xml")
	}
	if countNodes(res2.Doc, "table") != tables || countNodes(res2.Doc, "image") != images {
		t.Error("a table or an image was lost")
	}
	again, err := r.Save([]byte(mustJSON(t, res2.Doc)))
	if err != nil || !bytes.Equal(again, out) {
		t.Errorf("saving the reopened document without changes is not stable (err %v)", err)
	}
}

// ---- PPTX ----

func openPptx(t testing.TB, data []byte) *pptx.Doc {
	t.Helper()
	d, err := pptx.Open(data)
	if err != nil {
		t.Fatalf("pptx.Open: %v", err)
	}
	if ro, why := d.ReadOnly(); ro {
		t.Fatalf("the sample opens read-only: %s", why)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}

func cloneDeck(t testing.TB, d pptx.Deck) pptx.Deck {
	t.Helper()
	var out pptx.Deck
	if err := json.Unmarshal([]byte(mustJSON(t, d)), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestPPTXRoundTripUnchanged(t *testing.T) {
	data := load(t, "sample.pptx")
	d := openPptx(t, data)
	before := mustJSON(t, d.Deck())
	out, _, err := d.Save(cloneDeck(t, d.Deck()))
	if err != nil {
		t.Fatal(err)
	}
	if got := changed(t, data, out); len(got) != 0 {
		t.Errorf("an unmodified deck changed parts: %v", got)
	}
	if !bytes.Equal(data, out) {
		t.Error("an unmodified deck is not written back byte for byte")
	}
	if mustJSON(t, openPptx(t, out).Deck()) != before {
		t.Error("the model changed through open, save, reopen")
	}
	if n := len(d.Deck().Slides); n != 3 {
		t.Errorf("%d slides, want 3", n)
	}
}

func TestPPTXMinimalEdit(t *testing.T) {
	data := load(t, "sample.pptx")
	d := openPptx(t, data)
	orig := d.Deck()
	dk := cloneDeck(t, orig)
	var edited bool
	for i := range dk.Slides[1].Shapes {
		sh := &dk.Slides[1].Shapes[i]
		if sh.Ph != nil && sh.Ph.Type == "title" && sh.Text != nil {
			sh.Text.Paragraphs[0].Runs[0].Text = "Funzioni principali"
			edited = true
		}
	}
	if !edited {
		t.Fatal("the title of slide 2 is not in the model")
	}
	out, _, err := d.Save(dk)
	if err != nil {
		t.Fatal(err)
	}
	// Only the slide that changed is rewritten: the other slides, the notes, the master, the layouts
	// and the picture are copied byte for byte.
	requireOnly(t, changed(t, data, out), "ppt/slides/slide2.xml")
	requireIdentical(t, data, out,
		"ppt/slides/slide1.xml", "ppt/slides/slide3.xml", "ppt/notesSlides/notesSlide1.xml", "ppt/notesSlides/notesSlide2.xml",
		"ppt/slideMasters/slideMaster1.xml", "ppt/slideLayouts/slideLayout1.xml", "ppt/slideLayouts/slideLayout2.xml",
		"ppt/notesMasters/notesMaster1.xml", "ppt/media/image1.png", "ppt/presentation.xml", "ppt/theme/theme1.xml",
		"[Content_Types].xml", "docProps/app.xml")
	r := openPptx(t, out)
	got := r.Deck()
	if !bytes.Contains(parts(t, out)["ppt/slides/slide2.xml"], []byte("Funzioni principali")) {
		t.Error("the edit is not in slide2.xml")
	}
	for _, i := range []int{0, 2} {
		if mustJSON(t, got.Slides[i]) != mustJSON(t, orig.Slides[i]) {
			t.Errorf("slide %d changed", i+1)
		}
	}
	if len(got.Slides[1].Shapes) != len(orig.Slides[1].Shapes) || strings.Join(got.Slides[1].Notes, "|") != strings.Join(orig.Slides[1].Notes, "|") {
		t.Error("slide 2 lost shapes or notes")
	}
	again, _, err := r.Save(cloneDeck(t, got))
	if err != nil || !bytes.Equal(again, out) {
		t.Errorf("saving the reopened deck without changes is not stable (err %v)", err)
	}
}

// ---- DXF ----

func openDXF(t testing.TB, data []byte) *cad.Drawing {
	t.Helper()
	d, err := cad.OpenBytes(data)
	if err != nil {
		t.Fatalf("cad.OpenBytes: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}

// primitives is every primitive of the drawing by id (the whole extents, at a scale where nothing
// is culled).
func primitives(t testing.TB, d *cad.Drawing) map[string]string {
	t.Helper()
	info, err := d.Info()
	if err != nil {
		t.Fatal(err)
	}
	e := info.Extents
	res, err := d.QueryViewport(cad.ViewportQuery{MinX: e.MinX - 10, MinY: e.MinY - 10, MaxX: e.MaxX + 10, MaxY: e.MaxY + 10, PixelsPerUnit: 2})
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, p := range res.Primitives {
		out[p.ID] = mustJSON(t, p)
	}
	return out
}

func TestDXFRoundTripUnchanged(t *testing.T) {
	for _, name := range []string{"sample-r2018.dxf", "sample-r12.dxf", "sample-r12-plain.dxf"} {
		t.Run(name, func(t *testing.T) {
			data := load(t, name)
			d := openDXF(t, data)
			infoBefore, _ := d.Info()
			before := primitives(t, d)
			if len(before) == 0 {
				t.Fatal("nothing to draw")
			}
			text, err := d.Serialize()
			if err != nil {
				t.Fatal(err)
			}
			if text != string(data) {
				t.Error("an unmodified drawing is not written back byte for byte")
			}
			r := openDXF(t, []byte(text))
			infoAfter, _ := r.Info()
			if mustJSON(t, infoAfter) != mustJSON(t, infoBefore) {
				t.Error("the info changed through open, save, reopen")
			}
			after := primitives(t, r)
			if len(after) != len(before) {
				t.Fatalf("%d primitives after, %d before", len(after), len(before))
			}
			for id, p := range before {
				if after[id] != p {
					t.Errorf("primitive %s changed", id)
				}
			}
		})
	}
}

func TestDXFMinimalEdit(t *testing.T) {
	for _, tc := range []struct{ name, version, writes string }{
		{"sample-r2018.dxf", "AC1032", "AC1032"},
		{"sample-r12-plain.dxf", "AC1009", "AC1032"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := load(t, tc.name)
			d := openDXF(t, data)
			info, _ := d.Info()
			if info.ReadOnly || info.Version != tc.version {
				t.Fatalf("version %s read-only %v (%s)", info.Version, info.ReadOnly, info.Reason)
			}
			before := primitives(t, d)
			p, err := d.Apply([]cad.Op{{Op: "add", Type: "line", Pts: []float64{1, 2, 301, 302}}})
			if err != nil || len(p.Added) != 1 {
				t.Fatalf("Apply: %v, added %v", err, p.Added)
			}
			text, err := d.Serialize()
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(text, "AcDbLine") && tc.version == "AC1032" {
				t.Error("the new line is not in the file")
			}
			r := openDXF(t, []byte(text))
			ri, _ := r.Info()
			if ri.Version != tc.writes || ri.Entities != info.Entities+1 {
				t.Errorf("reopened as %s with %d entities, want %s with %d", ri.Version, ri.Entities, tc.writes, info.Entities+1)
			}
			after := primitives(t, r)
			for id, pr := range before {
				if after[id] != pr {
					t.Errorf("primitive %s changed or lost by an edit that did not touch it", id)
				}
			}
			if len(after) != len(before)+1 {
				t.Errorf("%d primitives after, want %d", len(after), len(before)+1)
			}
			again, err := r.Serialize()
			if err != nil || again != text {
				t.Errorf("saving the reopened drawing without changes is not stable (err %v)", err)
			}
			if tc.name == "sample-r2018.dxf" {
				// What the engine does not edit survives the rewrite: blocks, tables, dimension and hatch.
				for _, want := range []string{"*D1", "DOOR", "ATTDEF", "HATCH", "ANSI31", "DIMENSION", "MTEXT", "SPLINE", "ELLIPSE", "CENTER", "LAYOUT"} {
					if !strings.Contains(text, want) {
						t.Errorf("%q lost by the rewrite", want)
					}
				}
			}
		})
	}
}

func TestDXFR12WithAttributesIsProtected(t *testing.T) {
	data := load(t, "sample-r12.dxf")
	d := openDXF(t, data)
	info, _ := d.Info()
	if !info.ReadOnly || info.ReasonCode != "legacy" {
		t.Fatalf("read-only %v reason %q: an old DXF with an INSERT with attributes must not be rewritten", info.ReadOnly, info.ReasonCode)
	}
	if _, err := d.Apply([]cad.Op{{Op: "add", Type: "line", Pts: []float64{0, 0, 1, 1}}}); err == nil {
		t.Error("an edit of a protected drawing was accepted")
	}
	if text, err := d.Serialize(); err != nil || text != string(data) {
		t.Errorf("the protected drawing is not returned as it was (err %v)", err)
	}
}

// ---- text extraction (the FTS index, M36-S9) ----

func TestExtractTextOfTheCorpus(t *testing.T) {
	for _, tc := range []struct {
		file string
		want []string
	}{
		{"sample.xlsx", []string{"Vendite", "Riepilogo", "Dati", "Prodotto", "Quantità", "Articolo 3", "Unito", "Somma", "Note, “virgolette” e àèìòù €"}},
		{"sample.docx", []string{"Relazione trimestrale", "Introduzione", "grassetto", "日本語", "il sito del progetto", "Primo punto", "Sotto-punto annidato", "Passo tre", "Voce", "Cella unita su due colonne", "Testo della nota a piè di pagina", "Clarae notanda – Relazione trimestrale", "Pagina"}},
		{"sample.pptx", []string{"Clarae notanda", "Panoramica del prodotto", "Funzioni", "Local-first", "con file ordinari", "Vault privati cifrati end-to-end", "Offline", "E2EE", "Gruppo: b ruotato", "Piano", "Team", "il sito", "Benvenuti: presentare il prodotto in due minuti.", "Ricordare la sincronizzazione e la cifratura."}},
		{"sample-r2018.dxf", []string{"Soggiorno", "Camera", "superficie: 14 m2", "luminosa", "P1", "P00", "5000"}},
		{"sample-r12.dxf", []string{"Flangia R12", "M8", "M5"}},
		{"sample-r12-plain.dxf", []string{"Flangia R12"}},
	} {
		t.Run(tc.file, func(t *testing.T) {
			res, err := officetext.Extract(filepath.Ext(tc.file), load(t, tc.file))
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range tc.want {
				if !strings.Contains(res.Text, w) {
					t.Errorf("%q is not in the extracted text", w)
				}
			}
			if len(res.Warnings) != 0 {
				t.Errorf("warnings: %v", res.Warnings)
			}
			if strings.Contains(res.Text, "\\P") || strings.Contains(res.Text, "\\fArial") {
				t.Error("MTEXT format codes leaked into the text")
			}
		})
	}
	// A formula whose result is text is indexed through its cached value.
	if res, _ := officetext.Extract(".xlsx", load(t, "sample.xlsx")); !strings.Contains(res.Text, "alto") || !strings.Contains(res.Text, "TOTALE") {
		t.Error("the text result of a formula is not indexed")
	}
}
