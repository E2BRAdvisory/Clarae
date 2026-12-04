// Package blank makes the empty documents the "New ..." commands create (ADR-0074 §1): a minimal
// but valid .xlsx, .docx, .pptx and .dxf, as bytes. The OOXML packages are templates embedded from
// templates/ (plain files, easy to diff and to open in another application to verify); the order of
// the parts, their timestamps and their compression are fixed, so the same kind always yields the
// same bytes.
//
// The DXF comes from the drawing engine (cad.New, ADR-0078): an ASCII AC1032 drawing with the tables,
// handles and OBJECTS skeleton a new drawing needs, the same file the editor writes.
package blank

import (
	"archive/zip"
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"time"

	"clarae/apps/desktop/internal/office/cad"
)

//go:embed all:templates
var templates embed.FS

// kinds maps the EmbedKind of the editors to the folder of its template and the file extension.
var kinds = map[string]struct{ dir, ext string }{
	"sheet":   {"sheet", ".xlsx"},
	"textdoc": {"textdoc", ".docx"},
	"deck":    {"deck", ".pptx"},
	"cad":     {"cad", ".dxf"},
}

// Kinds lists the kinds Blank knows, in a fixed order.
func Kinds() []string {
	out := make([]string, 0, len(kinds))
	for k := range kinds {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Blank returns a new empty document of the kind ("sheet", "textdoc", "deck" or "cad") and its file
// extension with the dot.
func Blank(kind string) ([]byte, string, error) {
	k, ok := kinds[kind]
	if !ok {
		return nil, "", fmt.Errorf("invalid: unknown document kind %q", kind)
	}
	if kind == "cad" {
		d := cad.New()
		defer func() { _ = d.Close() }()
		text, err := d.Serialize()
		return []byte(text), k.ext, err
	}
	data, err := pack(k.dir)
	return data, k.ext, err
}

// pack zips a template folder: [Content_Types].xml first (as Office writes it), then _rels, then
// the rest in name order.
func pack(dir string) ([]byte, error) {
	root := "templates/" + dir
	var names []string
	err := fs.WalkDir(templates, root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		names = append(names, strings.TrimPrefix(p, root+"/"))
		return nil
	})
	if err != nil {
		return nil, err
	}
	rank := func(n string) int {
		switch {
		case n == "[Content_Types].xml":
			return 0
		case strings.HasPrefix(n, "_rels/"):
			return 1
		}
		return 2
	}
	sort.SliceStable(names, func(i, j int) bool {
		if ri, rj := rank(names[i]), rank(names[j]); ri != rj {
			return ri < rj
		}
		return names[i] < names[j]
	})
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, n := range names {
		data, err := templates.ReadFile(root + "/" + n)
		if err != nil {
			return nil, err
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: n, Method: zip.Deflate, Modified: time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)})
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(data); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
