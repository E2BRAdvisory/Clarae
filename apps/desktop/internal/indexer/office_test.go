package indexer

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rs/zerolog"

	"clarae/apps/desktop/internal/store"
	"clarae/apps/desktop/internal/vault"
)

func zipOf(t *testing.T, parts map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for n, s := range parts {
		w, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(s))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// The text of a spreadsheet, a document, a presentation and a CAD drawing is searchable, the file
// stays an attachment (kind other), and a broken file stays listed by name.
func TestOfficeDocumentsAreIndexed(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	fsys, err := vault.NewFS(root)
	if err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(ctx, filepath.Join(root, ".clarae", "index.db"), store.KindIndex)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	write := func(p string, b []byte) {
		t.Helper()
		if _, err := fsys.WriteFile(p, b, "", false); err != nil {
			t.Fatal(err)
		}
	}
	write("Budget.xlsx", zipOf(t, map[string]string{
		"xl/sharedStrings.xml":     `<sst><si><t>cellquaternion</t></si></sst>`,
		"xl/worksheets/sheet1.xml": `<worksheet><sheetData><row><c t="inlineStr"><is><t>inlinezeta</t></is></c></row></sheetData></worksheet>`,
	}))
	write("Report.docx", zipOf(t, map[string]string{
		"word/document.xml": `<w:document xmlns:w="w"><w:p><w:r><w:t>paragraphmarmot</w:t></w:r></w:p></w:document>`,
	}))
	write("Deck.pptx", zipOf(t, map[string]string{
		"ppt/slides/slide1.xml":           `<p:sld xmlns:a="a"><a:p><a:r><a:t>slidewalrus</a:t></a:r></a:p></p:sld>`,
		"ppt/notesSlides/notesSlide1.xml": `<p:notes xmlns:a="a"><a:p><a:r><a:t>notelemur</a:t></a:r></a:p></p:notes>`,
	}))
	write("Part.dxf", []byte("0\nSECTION\n2\nENTITIES\n0\nTEXT\n1\ndxfocelot\n0\nENDSEC\n0\nEOF\n"))
	write("Broken.docx", []byte("not a zip"))

	ix := New(fsys, db, zerolog.Nop(), nil)
	if err := ix.Full(ctx); err != nil {
		t.Fatal(err)
	}
	for q, want := range map[string]string{
		"cellquaternion": "Budget.xlsx", "inlinezeta": "Budget.xlsx", "paragraphmarmot": "Report.docx",
		"slidewalrus": "Deck.pptx", "notelemur": "Deck.pptx", "dxfocelot": "Part.dxf",
	} {
		hits, err := ix.Search(ctx, q, 10)
		if err != nil || len(hits) != 1 || hits[0].Path != want {
			t.Fatalf("search %q: %v %v", q, hits, err)
		}
	}
	var kind string
	if err := db.QueryRowContext(ctx, `SELECT kind FROM files WHERE path='Budget.xlsx'`).Scan(&kind); err != nil || kind != "other" {
		t.Fatalf("kind = %q (%v)", kind, err)
	}
	var n int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM files WHERE path='Broken.docx'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("broken document must stay listed: %d %v", n, err)
	}
	if hits, _ := ix.Search(ctx, "Broken", 10); len(hits) != 1 {
		t.Fatalf("broken document not searchable by name: %v", hits)
	}

	// Editing re-indexes the text.
	cur, _ := fsys.ReadFile("Report.docx")
	if _, err := fsys.WriteFile("Report.docx", zipOf(t, map[string]string{
		"word/document.xml": `<w:document xmlns:w="w"><w:p><w:r><w:t>replacedbadger</w:t></w:r></w:p></w:document>`,
	}), cur.Hash, false); err != nil {
		t.Fatal(err)
	}
	if err := ix.Update(ctx, []string{"Report.docx"}); err != nil {
		t.Fatal(err)
	}
	if hits, _ := ix.Search(ctx, "replacedbadger", 10); len(hits) != 1 {
		t.Fatal("update did not re-index the document")
	}
	if hits, _ := ix.Search(ctx, "paragraphmarmot", 10); len(hits) != 0 {
		t.Fatal("stale text kept")
	}
}

// Migration 0007 marks the rows of office documents stale: a document stored as a plain
// attachment before its text was indexed (unchanged mtime, size and hash) is read again.
func TestStaleOfficeRowsAreExtractedAgain(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	fsys, err := vault.NewFS(root)
	if err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(ctx, filepath.Join(root, ".clarae", "index.db"), store.KindIndex)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	c, err := fsys.WriteFile("Old.docx", zipOf(t, map[string]string{
		"word/document.xml": `<w:document xmlns:w="w"><w:p><w:r><w:t>legacyaardvark</w:t></w:r></w:p></w:document>`,
	}), "", false)
	if err != nil {
		t.Fatal(err)
	}
	ix := New(fsys, db, zerolog.Nop(), nil)
	// The row as the previous version left it: an attachment with its real mtime, size and hash.
	info, err := os.Stat(filepath.Join(root, "Old.docx"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO files (path, kind, mtime_ns, size, hash, title, word_count, indexed_at) VALUES ('Old.docx','other',?,?,?,'Old',0,'')`,
		info.ModTime().UnixNano(), info.Size(), c.Hash); err != nil {
		t.Fatal(err)
	}
	if err := ix.Full(ctx); err != nil {
		t.Fatal(err)
	}
	if hits, _ := ix.Search(ctx, "legacyaardvark", 10); len(hits) != 0 {
		t.Skip("the unchanged row was read again without the migration: nothing to prove")
	}
	raw, err := os.ReadFile(filepath.Join("..", "store", "migrations", "index", "0007_reindex_office.sql"))
	if err != nil {
		t.Fatal(err)
	}
	up := string(raw)
	up = up[strings.Index(up, "-- +goose Up")+len("-- +goose Up") : strings.Index(up, "-- +goose Down")]
	if _, err := db.ExecContext(ctx, up); err != nil {
		t.Fatal(err)
	}
	if err := ix.Full(ctx); err != nil {
		t.Fatal(err)
	}
	if hits, err := ix.Search(ctx, "legacyaardvark", 10); err != nil || len(hits) != 1 {
		t.Fatalf("search after the migration: %v %v", hits, err)
	}
}
