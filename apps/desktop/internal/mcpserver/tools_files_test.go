//go:build !js

package mcpserver

import (
	"encoding/base64"
	"fmt"
	"strings"
	"testing"

	"clarae/shared/pathrules"
)

func open(t *testing.T, core *fakeCore, vaults ...VaultInfo) *client {
	t.Helper()
	c := connect(t, newTestServer(t, core, false))
	c.ok("open_vault", map[string]any{"vault": vaults[0].ID})
	return c
}

func TestStateErrors(t *testing.T) {
	t.Run("not allowed any more", func(t *testing.T) {
		core := newFake(vaultA)
		s := newTestServer(t, core, false)
		c := connect(t, s)
		c.ok("open_vault", map[string]any{"vault": "aaaa"})
		core.vaults["aaaa"].allow = false
		c.fails("list_tree", nil, CodeVaultNotAllowed)
		c.fails("current_vault", nil, CodeVaultNotAllowed)
		s.Refresh(t.Context()) // the settings changed: the selection goes and the vault is released
		if len(core.ownersOf("aaaa")) != 0 {
			t.Fatal("the vault of a session is still held after it was removed from the list")
		}
		c.fails("list_tree", nil, CodeNoVaultSelected)
	})
	t.Run("locked", func(t *testing.T) {
		locked := VaultInfo{ID: "cccc", Name: "Secret", Kind: VaultPrivate, Locked: true}
		core := newFake(locked, vaultA)
		c := connect(t, newTestServer(t, core, false))
		c.fails("open_vault", map[string]any{"vault": "cccc"}, CodeVaultLocked)
		if len(core.ownersOf("cccc")) != 0 {
			t.Fatal("a locked vault was opened")
		}
		// A vault that locks after it was selected.
		c.ok("open_vault", map[string]any{"vault": "aaaa"})
		core.vaults["aaaa"].info.Locked = true
		c.fails("read_file", map[string]any{"path": "a.md"}, CodeVaultLocked)
		c.fails("create_file", map[string]any{"path": "a.md"}, CodeVaultLocked)
	})
	t.Run("closed by the window", func(t *testing.T) {
		core := newFake(vaultA)
		c := open(t, core, vaultA)
		core.vaults["aaaa"].info.Open = false
		c.fails("list_files", nil, CodeVaultNotOpen)
	})
	t.Run("viewer", func(t *testing.T) {
		viewer := VaultInfo{ID: "dddd", Name: "Shared with me", Kind: VaultShared, ReadOnly: true}
		core := newFake(viewer)
		core.put("dddd", "n.md", "hi")
		c := open(t, core, viewer)
		if c.ok("read_file", map[string]any{"path": "n.md"})["content"] != "hi" {
			t.Fatal("a viewer cannot read")
		}
		for name, args := range map[string]map[string]any{
			"create_folder": {"path": "f"},
			"create_file":   {"path": "x.md"},
			"write_file":    {"path": "n.md", "content": "x", "expected_hash": "h"},
			"rename":        {"path": "n.md", "new_name": "m"},
			"move":          {"path": "n.md", "to_folder": "f"},
			"delete":        {"path": "n.md"},
		} {
			c.fails(name, args, CodeReadOnly)
		}
		if len(core.calls) != 0 {
			t.Fatalf("the core was asked to write: %v", core.calls)
		}
	})
}

func TestHostilePaths(t *testing.T) {
	core := newFake(vaultA)
	core.put("aaaa", "ok.md", "x")
	c := open(t, core, vaultA)
	bad := []string{"../x.md", "a/../../x.md", "/etc/passwd", "a/./b.md", ".clarae/editor.json", ".CLARAE/editor.json", pathrules.LegacyConfigDir + "/x.json", ".trash/old.md", ".Trash/old.md", "C:\\x.md", "a\\b.md", ""}
	for _, p := range bad {
		for _, tool := range []string{"read_file", "stat", "get_links", "delete"} {
			if p == "" && tool == "stat" {
				continue // the root
			}
			c.fails(tool, map[string]any{"path": p}, CodeInvalidPath)
		}
		c.fails("create_folder", map[string]any{"path": p}, CodeInvalidPath)
		c.fails("create_file", map[string]any{"path": p}, CodeInvalidPath)
		c.fails("write_file", map[string]any{"path": p, "content": "x", "expected_hash": "h"}, CodeInvalidPath)
		c.fails("rename", map[string]any{"path": p, "new_name": "n"}, CodeInvalidPath)
		c.fails("move", map[string]any{"path": "ok.md", "to_folder": p + "/sub"}, CodeInvalidPath)
	}
	c.fails("rename", map[string]any{"path": "ok.md", "new_name": "../escape.md"}, CodeInvalid)
	c.fails("rename", map[string]any{"path": "ok.md", "new_name": "a/b.md"}, CodeInvalid)
	c.fails("move", map[string]any{"path": "ok.md", "to_folder": ".trash"}, CodeInvalidPath)
	c.fails("list_files", map[string]any{"path": ".clarae"}, CodeInvalidPath)
	c.fails("list_tree", map[string]any{"path": "../.."}, CodeInvalidPath)
	c.fails("create_file", map[string]any{"path": "CON.md"}, CodeInvalidPath) // a Windows device name
	if len(core.calls) != 0 {
		t.Fatalf("a hostile path reached the core: %v", core.calls)
	}
}

func TestListingsHideTheApplicationFolders(t *testing.T) {
	core := newFake(vaultA)
	core.put("aaaa", "Notes/a.md", "a")
	core.put("aaaa", ".clarae/editor.json", "{}")
	core.put("aaaa", ".trash/gone.md", "g")
	core.put("aaaa", "root.md", "r")
	c := open(t, core, vaultA)
	out := c.ok("list_files", map[string]any{"recursive": true})
	for _, f := range out["files"].([]any) {
		p := f.(map[string]any)["path"].(string)
		if strings.HasPrefix(p, ".") {
			t.Fatalf("list_files shows %s", p)
		}
	}
	tree := c.ok("list_tree", nil)
	for _, f := range tree["folders"].([]any) {
		if strings.HasPrefix(f.(map[string]any)["path"].(string), ".") {
			t.Fatalf("list_tree shows %v", f)
		}
	}
}

func TestListFilesFiltersAndPages(t *testing.T) {
	core := newFake(vaultA)
	for i := range 5 {
		core.put("aaaa", fmt.Sprintf("n%d.md", i), "n")
	}
	core.put("aaaa", "d/draw.excalidraw", "{}")
	core.put("aaaa", "d/book.xlsx", "x")
	core.put("aaaa", "d/sub/deep.md", "x")
	c := open(t, core, vaultA)

	notes := c.ok("list_files", map[string]any{"kind": "note", "recursive": true})["files"].([]any)
	if len(notes) != 6 {
		t.Fatalf("notes = %d, want 6", len(notes))
	}
	if d := c.ok("list_files", map[string]any{"kind": "drawing", "recursive": true})["files"].([]any); len(d) != 1 {
		t.Fatalf("drawings = %v", d)
	}
	if s := c.ok("list_files", map[string]any{"kind": "sheet", "path": "d"})["files"].([]any); len(s) != 1 || s[0].(map[string]any)["kind"] != "sheet" {
		t.Fatalf("sheets = %v", s)
	}
	c.fails("list_files", map[string]any{"kind": "spreadsheet"}, CodeInvalid)
	// Not recursive: the direct children, folders included.
	root := c.ok("list_files", nil)["files"].([]any)
	if len(root) != 6 { // 5 notes and the folder d
		t.Fatalf("root = %d entries: %v", len(root), root)
	}
	// Pages.
	var got []string
	cursor := ""
	for pages := 0; ; pages++ {
		args := map[string]any{"kind": "note", "recursive": true, "limit": 4}
		if cursor != "" {
			args["cursor"] = cursor
		}
		out := c.ok("list_files", args)
		for _, f := range out["files"].([]any) {
			got = append(got, f.(map[string]any)["path"].(string))
		}
		next, _ := out["nextCursor"].(string)
		if next == "" {
			break
		}
		if pages > 5 {
			t.Fatal("pagination does not end")
		}
		cursor = next
	}
	if len(got) != 6 {
		t.Fatalf("paged notes = %v", got)
	}
	c.fails("list_files", map[string]any{"cursor": "nope"}, CodeInvalid)
	c.fails("list_files", map[string]any{"path": "n0.md"}, CodeInvalid) // a file, not a folder
	c.fails("list_files", map[string]any{"path": "missing"}, CodeNotFound)
}

func TestListTreeDepth(t *testing.T) {
	core := newFake(vaultA)
	core.put("aaaa", "a/b/c/d.md", "x")
	core.put("aaaa", "a/top.md", "x")
	c := open(t, core, vaultA)
	paths := func(args map[string]any) string {
		var ps []string
		for _, f := range c.ok("list_tree", args)["folders"].([]any) {
			ps = append(ps, f.(map[string]any)["path"].(string))
		}
		return strings.Join(ps, ",")
	}
	if got := paths(map[string]any{"depth": 1}); got != "a" {
		t.Fatalf("depth 1: %s", got)
	}
	if got := paths(nil); got != "a,a/b,a/b/c" {
		t.Fatalf("default depth: %s", got)
	}
	if got := paths(map[string]any{"path": "a", "depth": 1}); got != "a/b" {
		t.Fatalf("from a: %s", got)
	}
	a := c.ok("list_tree", map[string]any{"depth": 1})["folders"].([]any)[0].(map[string]any)
	if a["files"] != float64(1) || a["folders"] != float64(1) {
		t.Fatalf("counts of a = %v", a)
	}
}

func TestReadFile(t *testing.T) {
	core := newFake(vaultA)
	core.put("aaaa", "Note.md", "# Hello\nworld")
	core.put("aaaa", "book.xlsx", "PK\x03\x04binary")
	core.put("aaaa", "photo.png", "\x89PNG")
	core.put("aaaa", "data.txt", "plain text")
	core.put("aaaa", "blob.bin", "a\x00b")
	core.put("aaaa", "badutf8.md", "caf\xe9")
	core.put("aaaa", "huge.md", "x")
	core.vaults["aaaa"].big["huge.md"] = MaxTextBytes + 1
	core.put("aaaa", "huge.png", "x")
	core.vaults["aaaa"].big["huge.png"] = MaxBinaryBytes + 1
	core.put("aaaa", "bigish.png", "x")
	core.vaults["aaaa"].big["bigish.png"] = MaxTextBytes + 1
	c := open(t, core, vaultA)

	n := c.ok("read_file", map[string]any{"path": "Note.md"})
	if n["encoding"] != "text" || n["content"] != "# Hello\nworld" || n["hash"] != hashOf([]byte("# Hello\nworld")) || n["kind"] != "note" {
		t.Fatalf("note = %v", n)
	}
	x := c.ok("read_file", map[string]any{"path": "book.xlsx"})
	if x["encoding"] != "base64" || x["kind"] != "sheet" {
		t.Fatalf("xlsx = %v", x)
	}
	if b, _ := base64.StdEncoding.DecodeString(x["contentBase64"].(string)); string(b) != "PK\x03\x04binary" {
		t.Fatalf("xlsx bytes = %q", b)
	}
	if got := c.ok("read_file", map[string]any{"path": "photo.png"}); got["encoding"] != "base64" {
		t.Fatalf("png = %v", got)
	}
	if got := c.ok("read_file", map[string]any{"path": "data.txt"}); got["encoding"] != "text" {
		t.Fatalf("unknown text extension = %v", got)
	}
	if got := c.ok("read_file", map[string]any{"path": "blob.bin"}); got["encoding"] != "base64" {
		t.Fatalf("binary with NUL = %v", got)
	}
	if got := c.ok("read_file", map[string]any{"path": "badutf8.md"}); got["encoding"] != "base64" {
		t.Fatalf("a note that is not UTF-8 must not lose bytes: %v", got)
	}
	c.fails("read_file", map[string]any{"path": "huge.md"}, CodeTooLarge)
	c.fails("read_file", map[string]any{"path": "huge.png"}, CodeTooLarge)
	c.ok("read_file", map[string]any{"path": "bigish.png"}) // a binary may exceed the text limit
	c.fails("read_file", map[string]any{"path": "missing.md"}, CodeNotFound)
	c.fails("read_file", map[string]any{"path": "Notes"}, CodeNotFound)
	core.put("aaaa", "dir/x.md", "x")
	c.fails("read_file", map[string]any{"path": "dir"}, CodeInvalid) // a folder

	st := c.ok("stat", map[string]any{"path": "Note.md"})
	if st["type"] != "file" || st["kind"] != "note" || st["hash"] != n["hash"] {
		t.Fatalf("stat = %v", st)
	}
	if st := c.ok("stat", map[string]any{"path": "dir"}); st["type"] != "folder" {
		t.Fatalf("stat folder = %v", st)
	}
	if st := c.ok("stat", map[string]any{"path": ""}); st["type"] != "folder" {
		t.Fatalf("stat root = %v", st)
	}
}

func TestSearchAndLinks(t *testing.T) {
	core := newFake(vaultA)
	core.put("aaaa", "a.md", "needle in a haystack")
	c := open(t, core, vaultA)
	out := c.ok("search", map[string]any{"query": "needle"})
	if hits := out["hits"].([]any); len(hits) != 1 {
		t.Fatalf("search = %v", out)
	}
	c.fails("search", map[string]any{"query": "  "}, CodeInvalid)
	c.fails("search", map[string]any{"query": "x", "sort": "random"}, CodeInvalid)
	if l := c.ok("get_links", map[string]any{"path": "a.md"}); l["outgoing"] == nil || l["backlinks"] == nil {
		t.Fatalf("links = %v", l)
	}
	if ts := c.ok("list_templates", nil)["templates"].([]any); len(ts) != 1 {
		t.Fatalf("templates = %v", ts)
	}
}

func TestWriteTools(t *testing.T) {
	core := newFake(vaultA)
	core.put("aaaa", "Note.md", "v1")
	c := open(t, core, vaultA)

	// write_file: the hash is required, a stale one conflicts.
	c.fails("write_file", map[string]any{"path": "Note.md", "content": "v2"}, CodeInvalid)
	c.fails("write_file", map[string]any{"path": "Note.md", "expected_hash": hashOf([]byte("v1"))}, CodeInvalid)
	c.fails("write_file", map[string]any{"path": "Note.md", "content": "a", "content_base64": "YQ==", "expected_hash": "h"}, CodeInvalid)
	c.fails("write_file", map[string]any{"path": "Note.md", "content": "v2", "expected_hash": "stale"}, CodeConflict)
	if string(core.vaults["aaaa"].files["Note.md"]) != "v1" {
		t.Fatal("a stale write changed the file")
	}
	w := c.ok("write_file", map[string]any{"path": "Note.md", "content": "v2", "expected_hash": hashOf([]byte("v1"))})
	if w["hash"] != hashOf([]byte("v2")) || string(core.vaults["aaaa"].files["Note.md"]) != "v2" {
		t.Fatalf("write_file = %v", w)
	}
	// The binary kinds go through content_base64.
	core.put("aaaa", "b.xlsx", "old")
	c.fails("write_file", map[string]any{"path": "b.xlsx", "content": "text", "expected_hash": hashOf([]byte("old"))}, CodeInvalid)
	c.fails("write_file", map[string]any{"path": "b.xlsx", "content_base64": "!!", "expected_hash": hashOf([]byte("old"))}, CodeInvalid)
	c.ok("write_file", map[string]any{"path": "b.xlsx", "content_base64": base64.StdEncoding.EncodeToString([]byte("new")), "expected_hash": hashOf([]byte("old"))})
	if string(core.vaults["aaaa"].files["b.xlsx"]) != "new" {
		t.Fatal("content_base64 was not written")
	}
	c.fails("write_file", map[string]any{"path": "Note.md", "content": strings.Repeat("x", MaxTextBytes+1), "expected_hash": hashOf([]byte("v2"))}, CodeTooLarge)

	// create_folder
	if got := c.ok("create_folder", map[string]any{"path": "a/b/"}); got["path"] != "a/b" || !core.vaults["aaaa"].dirs["a/b"] {
		t.Fatalf("create_folder = %v", got)
	}

	// rename keeps the extension and links are updated by default.
	r := c.ok("rename", map[string]any{"path": "Note.md", "new_name": "Renamed"})
	if r["to"] != "Renamed.md" {
		t.Fatalf("rename = %v", r)
	}
	c.fails("rename", map[string]any{"path": "Note.md", "new_name": "x"}, CodeNotFound)
	core.put("aaaa", "Taken.md", "t")
	c.fails("rename", map[string]any{"path": "Renamed.md", "new_name": "Taken.md"}, CodeExists)
	c.ok("move", map[string]any{"path": "Renamed.md", "to_folder": "a/b", "update_links": false})
	if got := core.calls[len(core.calls)-1]; got != "rename(links=false) aaaa Renamed.md -> a/b/Renamed.md" {
		t.Fatalf("last call = %q", got)
	}
	if got := core.calls[len(core.calls)-2]; !strings.HasPrefix(got, "rename(links=true)") {
		t.Fatalf("update_links is not on by default: %q", got)
	}
	c.ok("move", map[string]any{"path": "a/b/Renamed.md", "to_folder": ""}) // to the root
	if _, ok := core.vaults["aaaa"].files["Renamed.md"]; !ok {
		t.Fatal("move to the root failed")
	}

	// delete goes to the trash.
	d := c.ok("delete", map[string]any{"path": "Renamed.md"})
	if d["trashedTo"] != ".trash/Renamed.md" || len(core.trashed) != 1 {
		t.Fatalf("delete = %v", d)
	}
	c.fails("delete", map[string]any{"path": "Renamed.md"}, CodeNotFound)
}

func TestCreateFile(t *testing.T) {
	core := newFake(vaultA)
	core.put("aaaa", "Taken.md", "t")
	c := open(t, core, vaultA)
	file := func(p string) string { return string(core.vaults["aaaa"].files[p]) }

	for _, tc := range []struct {
		args map[string]any
		path string
		want string
	}{
		{map[string]any{"path": "n1"}, "n1.md", ""},
		{map[string]any{"path": "dir/n2.md", "content": "# hi"}, "dir/n2.md", "# hi"},
		{map[string]any{"path": "d1", "type": "drawing"}, "d1.excalidraw", emptyDrawing},
		{map[string]any{"path": "c1.canvas"}, "c1.canvas", emptyCanvas},
		{map[string]any{"path": "sub/b1", "type": "base"}, "sub/b1.base", "base:sub"},
		{map[string]any{"path": "k1", "type": "kanban"}, "k1.base", "kanban:"},
		{map[string]any{"path": "s1", "type": "sheet"}, "s1.xlsx", "blank-sheet"},
		{map[string]any{"path": "t1.docx"}, "t1.docx", "blank-textdoc"},
		{map[string]any{"path": "p1", "type": "presentation"}, "p1.pptx", "blank-deck"},
		{map[string]any{"path": "x1.dxf"}, "x1.dxf", "blank-cad"},
		{map[string]any{"path": "plain.txt", "content": "hello"}, "plain.txt", "hello"},
		{map[string]any{"path": "empty.txt"}, "empty.txt", ""},
		{map[string]any{"path": "bin.dat", "content_base64": "AAEC"}, "bin.dat", "\x00\x01\x02"},
		{map[string]any{"path": "m", "type": "md"}, "m.md", ""},
	} {
		got := c.ok("create_file", tc.args)
		if got["path"] != tc.path {
			t.Errorf("%v: path = %v, want %s", tc.args, got["path"], tc.path)
			continue
		}
		if file(tc.path) != tc.want {
			t.Errorf("%v: content = %q, want %q", tc.args, file(tc.path), tc.want)
		}
	}
	// It never overwrites.
	c.fails("create_file", map[string]any{"path": "Taken.md"}, CodeExists)
	c.fails("create_file", map[string]any{"path": "n1"}, CodeExists)
	if file("Taken.md") != "t" {
		t.Fatal("create_file overwrote a file")
	}
	// Bad arguments.
	c.fails("create_file", map[string]any{"path": "a.canvas", "type": "drawing"}, CodeInvalid)
	c.fails("create_file", map[string]any{"path": "a", "type": "spreadsheet"}, CodeInvalid)
	c.fails("create_file", map[string]any{"path": "a.xlsx", "content": "text"}, CodeInvalid)
	c.fails("create_file", map[string]any{"path": "a.excalidraw", "content": "not json"}, CodeInvalid)
	c.fails("create_file", map[string]any{"path": "a.md", "content": "x", "content_base64": "eA=="}, CodeInvalid)
	c.fails("create_file", map[string]any{"path": "a.md", "content": strings.Repeat("x", MaxTextBytes+1)}, CodeTooLarge)
	if _, ok := core.vaults["aaaa"].files["a.md"]; ok {
		t.Fatal("a refused create left a file")
	}

	// Templates make notes only, and not over a file.
	got := c.ok("create_file", map[string]any{"path": "T/from-template", "template": "vault:Daily.md"})
	if got["path"] != "T/from-template.md" || file("T/from-template.md") != "from vault:Daily.md" {
		t.Fatalf("template = %v", got)
	}
	c.fails("create_file", map[string]any{"path": "Taken.md", "template": "vault:Daily.md"}, CodeExists)
	c.fails("create_file", map[string]any{"path": "x.canvas", "template": "vault:Daily.md"}, CodeInvalid)
	c.fails("create_file", map[string]any{"path": "y.md", "content": "c", "template": "vault:Daily.md"}, CodeInvalid)
}

func TestToolErrorsKeepTheirCode(t *testing.T) {
	for in, want := range map[string]string{
		"conflict: file changed on disk": CodeConflict,
		"read-only: shared as a viewer":  CodeReadOnly,
		"some failure with no code":      CodeInternal,
		"too-large: 5 bytes":             CodeTooLarge,
	} {
		if got := CodeOf(asToolError(fmt.Errorf("%s", in))); got != want {
			t.Errorf("CodeOf(%q) = %s, want %s", in, got, want)
		}
	}
}
