//go:build !js

package mcpserver

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// workbenchFile reads a file of the workbench from the repository.
func workbenchFile(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "packages", "workbench", "src", filepath.FromSlash(rel)))
	if err != nil {
		t.Skipf("the workbench is not in this checkout: %v", err)
	}
	return string(b)
}

// The kinds are the ones classify() of embeds/media.ts gives: the same extensions to the same kinds.
func TestKindsMatchTheWorkbench(t *testing.T) {
	src := workbenchFile(t, "embeds/media.ts")
	block := regexp.MustCompile(`(?s)const EXT: Record<string, EmbedKind> = \{(.*?)\n\};`).FindStringSubmatch(src)
	if block == nil {
		t.Fatal("the EXT table of media.ts was not found")
	}
	// The kind of the workbench, as ours.
	toOurs := map[string]string{
		"note": KindNote, "image": KindAttachment, "audio": KindAttachment, "video": KindAttachment, "pdf": KindAttachment,
		"drawing": KindDrawing, "canvas": KindCanvas, "base": KindBase, "presentation": KindPresentation, "webapp": KindWebapp,
		"sheet": KindSheet, "textdoc": KindDocument, "deck": KindPresentation, "cad": KindCAD,
	}
	entry := regexp.MustCompile(`(\w+):\s*'(\w+)'`)
	n := 0
	for _, m := range entry.FindAllStringSubmatch(block[1], -1) {
		ext, kind := m[1], m[2]
		want, ok := toOurs[kind]
		if !ok {
			t.Errorf("the workbench has a kind %q (.%s) that mcpserver does not know", kind, ext)
			continue
		}
		if got := KindOfPath("file." + ext); got != want {
			t.Errorf(".%s: workbench kind %s, mcpserver kind %s, want %s", ext, kind, got, want)
		}
		n++
	}
	if n < 30 {
		t.Fatalf("only %d extensions found in media.ts: the table changed shape", n)
	}
	// And nothing of ours is missing from the workbench.
	for ext := range kindByExt {
		if !regexp.MustCompile(`\b` + ext[1:] + `:\s*'`).MatchString(block[1]) {
			t.Errorf("mcpserver classifies %s but media.ts does not", ext)
		}
	}
	for _, k := range Kinds {
		if k != KindOther && !validKind(k) {
			t.Errorf("kind %s is not valid", k)
		}
	}
	if KindOfPath("LICENSE") != KindOther || KindOfPath("Photo.PNG") != KindAttachment || KindOfPath(".gitignore") != KindOther {
		t.Error("classification of names without extension or in capitals")
	}
}

// The text of an empty drawing and canvas is the one the workbench writes (EMPTY_DRAWING, EMPTY_CANVAS).
func TestEmptyContentsMatchTheWorkbench(t *testing.T) {
	scene := workbenchFile(t, "drawing/scene.ts")
	m := regexp.MustCompile(`(?s)export const EMPTY_DRAWING = JSON\.stringify\(\s*(\{.*?\n  \}),\s*null,\s*2,\s*\);`).FindStringSubmatch(scene)
	if m == nil {
		t.Fatal("EMPTY_DRAWING was not found in scene.ts")
	}
	// The object literal, as JSON: quoted keys, double quotes, no trailing commas.
	lit := regexp.MustCompile(`(\w+):`).ReplaceAllString(m[1], `"$1":`)
	lit = strings.ReplaceAll(lit, "'", `"`)
	lit = regexp.MustCompile(`,(\s*[}\]])`).ReplaceAllString(lit, "$1")
	var obj any
	if err := json.Unmarshal([]byte(lit), &obj); err != nil {
		t.Fatalf("EMPTY_DRAWING is no longer a literal this test reads: %v\n%s", err, lit)
	}
	// Key order matters for the bytes: compare the compact forms as text, then the indented one.
	compactTS := strings.Join(strings.Fields(lit), "")
	compactGo := strings.Join(strings.Fields(emptyDrawing), "")
	if compactTS != compactGo {
		t.Fatalf("empty drawing differs:\nTS %s\nGo %s", compactTS, compactGo)
	}
	// JSON.stringify(…, null, 2) is json.Indent with two spaces.
	var indented bytes.Buffer
	if err := json.Indent(&indented, []byte(compactTS), "", "  "); err != nil {
		t.Fatal(err)
	}
	if indented.String() != emptyDrawing {
		t.Fatalf("the empty drawing is not what JSON.stringify(…, null, 2) gives:\n%s\nwant\n%s", emptyDrawing, indented.String())
	}

	canvas := workbenchFile(t, "canvas/commands.ts")
	cm := regexp.MustCompile(`export const EMPTY_CANVAS = '(.*)';`).FindStringSubmatch(canvas)
	if cm == nil {
		t.Fatal("EMPTY_CANVAS was not found in canvas/commands.ts")
	}
	want := strings.NewReplacer(`\n`, "\n", `\t`, "\t").Replace(cm[1])
	if emptyCanvas != want {
		t.Fatalf("empty canvas = %q, the workbench writes %q", emptyCanvas, want)
	}
}
