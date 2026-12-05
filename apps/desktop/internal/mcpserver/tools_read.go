//go:build !js

package mcpserver

import (
	"context"
	"encoding/base64"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"clarae/shared/pathrules"
)

type listTreeIn struct {
	Path  string `json:"path,omitempty" jsonschema:"folder to start from, relative to the vault root; empty for the root"`
	Depth int    `json:"depth,omitempty" jsonschema:"how many levels of folders to list (default 3, at most 10)"`
}

type folderOut struct {
	Path    string `json:"path"`
	Name    string `json:"name"`
	Files   int    `json:"files"`
	Folders int    `json:"folders"`
}

type treeOut struct {
	Path      string      `json:"path"`
	Folders   []folderOut `json:"folders"`
	Truncated bool        `json:"truncated,omitempty"`
}

type listFilesIn struct {
	Kind      string `json:"kind,omitempty" jsonschema:"only files of this kind: note, drawing, canvas, base, sheet, document, presentation, cad, webapp, attachment or other"`
	Path      string `json:"path,omitempty" jsonschema:"folder to list, relative to the vault root; empty for the root"`
	Recursive bool   `json:"recursive,omitempty" jsonschema:"include the subfolders (default false)"`
	Limit     int    `json:"limit,omitempty" jsonschema:"page size (default 200, at most 1000)"`
	Cursor    string `json:"cursor,omitempty" jsonschema:"nextCursor of the previous page"`
}

type fileOut struct {
	Path  string `json:"path"`
	Name  string `json:"name"`
	Type  string `json:"type"` // file or folder
	Kind  string `json:"kind,omitempty"`
	Size  int64  `json:"size,omitempty"`
	Mtime string `json:"mtime,omitempty"`
}

type filesOut struct {
	Files      []fileOut `json:"files"`
	NextCursor string    `json:"nextCursor,omitempty"`
}

type pathIn struct {
	Path string `json:"path" jsonschema:"path relative to the vault root"`
}

type statOut struct {
	Path  string `json:"path"`
	Type  string `json:"type"`
	Kind  string `json:"kind,omitempty"`
	Size  int64  `json:"size"`
	Mtime string `json:"mtime"`
	Hash  string `json:"hash,omitempty"`
}

type readOut struct {
	Path          string `json:"path"`
	Kind          string `json:"kind"`
	Encoding      string `json:"encoding"` // text or base64
	Content       string `json:"content,omitempty"`
	ContentBase64 string `json:"contentBase64,omitempty"`
	Mime          string `json:"mime,omitempty"`
	Hash          string `json:"hash"`
	Size          int    `json:"size"`
}

type searchIn struct {
	Query string `json:"query" jsonschema:"search query with the syntax of the application: words, \"phrases\", OR, -exclusion, file:, path:, content:, tag:, [property:value]"`
	Sort  string `json:"sort,omitempty" jsonschema:"relevance (default), name or modified"`
	Limit int    `json:"limit,omitempty" jsonschema:"at most this many results (default 20, at most 100)"`
}

type linksOut struct {
	Path      string `json:"path"`
	Outgoing  []Link `json:"outgoing"`
	Backlinks []Link `json:"backlinks"`
}

type listTemplatesIn struct{}

type templatesOut struct {
	Templates []Template `json:"templates"`
}

func fmtTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func clamp(n, def, hi int) int {
	switch {
	case n <= 0:
		return def
	case n > hi:
		return hi
	}
	return n
}

// childOf reports whether p lies directly inside folder ("" is the root).
func childOf(p, folder string) bool {
	dir, _ := pathrules.Split(p)
	return dir == folder
}

func (s *Server) registerReadTools() {
	register(s, "list_tree", "List the folders",
		"Lists the folders of the selected vault below path, to the given depth, with the number of files and subfolders each one holds. Use list_files to see the files.",
		true, func(ctx context.Context, c *call, in listTreeIn) (any, error) {
			id, err := c.vaultFor(ctx, false)
			if err != nil {
				return nil, err
			}
			base, err := cleanPath(in.Path, true)
			if err != nil {
				return nil, err
			}
			if err := s.requireFolder(ctx, id, base); err != nil {
				return nil, err
			}
			depth := clamp(in.Depth, 3, 10)
			entries, err := s.opts.Core.Tree(ctx, id)
			if err != nil {
				return nil, err
			}
			const maxFolders = 1000
			out := treeOut{Path: base, Folders: []folderOut{}}
			files, folders := map[string]int{}, map[string]int{}
			for _, e := range entries {
				if reserved(e.Path) {
					continue
				}
				dir, _ := pathrules.Split(e.Path)
				if e.IsDir {
					folders[dir]++
				} else {
					files[dir]++
				}
			}
			for _, e := range entries {
				if !e.IsDir || reserved(e.Path) || !pathrules.HasPrefix(e.Path, base) || e.Path == base {
					continue
				}
				rel := strings.TrimPrefix(strings.TrimPrefix(e.Path, base), "/")
				if strings.Count(rel, "/")+1 > depth {
					continue
				}
				if len(out.Folders) >= maxFolders {
					out.Truncated = true
					break
				}
				out.Folders = append(out.Folders, folderOut{Path: e.Path, Name: e.Name, Files: files[e.Path], Folders: folders[e.Path]})
			}
			return out, nil
		})

	register(s, "list_files", "List files",
		"Lists the files of the selected vault, optionally only one kind (note, drawing, canvas, base, sheet, document, presentation, cad, webapp, attachment, other), in a folder, with or without its subfolders. Pages of at most limit entries: pass nextCursor back as cursor.",
		true, func(ctx context.Context, c *call, in listFilesIn) (any, error) {
			id, err := c.vaultFor(ctx, false)
			if err != nil {
				return nil, err
			}
			base, err := cleanPath(in.Path, true)
			if err != nil {
				return nil, err
			}
			if in.Kind != "" && !validKind(in.Kind) {
				return nil, errorf(CodeInvalid, "kind %q is not one of %s", in.Kind, strings.Join(Kinds, ", "))
			}
			offset := 0
			if in.Cursor != "" {
				if offset, err = strconv.Atoi(in.Cursor); err != nil || offset < 0 {
					return nil, errorf(CodeInvalid, "cursor is not one that list_files returned")
				}
			}
			if err := s.requireFolder(ctx, id, base); err != nil {
				return nil, err
			}
			entries, err := s.opts.Core.Tree(ctx, id)
			if err != nil {
				return nil, err
			}
			limit := clamp(in.Limit, 200, 1000)
			out := filesOut{Files: []fileOut{}}
			seen := 0
			for _, e := range entries {
				if reserved(e.Path) || e.Path == base || !pathrules.HasPrefix(e.Path, base) {
					continue
				}
				if !in.Recursive && !childOf(e.Path, base) {
					continue
				}
				kind := ""
				if !e.IsDir {
					kind = KindOfPath(e.Path)
				}
				if in.Kind != "" && kind != in.Kind {
					continue
				}
				if e.IsDir && in.Recursive {
					continue // a recursive listing is of files: the folders are in list_tree
				}
				seen++
				if seen <= offset {
					continue
				}
				if len(out.Files) >= limit {
					out.NextCursor = strconv.Itoa(offset + limit)
					break
				}
				f := fileOut{Path: e.Path, Name: e.Name, Type: "file", Kind: kind, Size: e.Size, Mtime: fmtTime(e.Mtime)}
				if e.IsDir {
					f.Type = "folder"
				}
				out.Files = append(out.Files, f)
			}
			return out, nil
		})

	register(s, "stat", "File information",
		"Returns the type, kind, size, modification time and content hash of a file or folder.",
		true, func(ctx context.Context, c *call, in pathIn) (any, error) {
			id, err := c.vaultFor(ctx, false)
			if err != nil {
				return nil, err
			}
			p, err := cleanPath(in.Path, true)
			if err != nil {
				return nil, err
			}
			st, err := s.opts.Core.Stat(ctx, id, p)
			if err != nil {
				return nil, err
			}
			out := statOut{Path: st.Path, Type: "file", Size: st.Size, Mtime: fmtTime(st.Mtime), Hash: st.Hash}
			if st.IsDir {
				out.Type = "folder"
			} else {
				out.Kind = KindOfPath(st.Path)
			}
			return out, nil
		})

	register(s, "read_file", "Read a file",
		"Reads a file. Text files (notes, drawings, canvases, bases, DXF, Marp presentations, plain text) come as text up to 4 MiB; the others (images, PDF, office documents) as base64 up to 32 MiB. The hash is what write_file needs as expected_hash.",
		true, func(ctx context.Context, c *call, in pathIn) (any, error) {
			id, err := c.vaultFor(ctx, false)
			if err != nil {
				return nil, err
			}
			p, err := cleanPath(in.Path, false)
			if err != nil {
				return nil, err
			}
			st, err := s.opts.Core.Stat(ctx, id, p)
			if err != nil {
				return nil, err
			}
			if st.IsDir {
				return nil, errorf(CodeInvalid, "%s is a folder: use list_files", p)
			}
			isText, known := textByDefault(p)
			limit := int64(MaxBinaryBytes)
			if known && isText {
				limit = MaxTextBytes
			}
			if st.Size > limit {
				return nil, errorf(CodeTooLarge, "%s is %d bytes (limit %d)", p, st.Size, limit)
			}
			f, err := s.opts.Core.Read(ctx, id, p)
			if err != nil {
				return nil, err
			}
			out := readOut{Path: f.Path, Kind: KindOfPath(f.Path), Hash: f.Hash, Size: len(f.Data), Mime: f.Mime}
			asText := (known && isText) || (!known && len(f.Data) <= MaxTextBytes && looksLikeText(f.Data))
			if asText && !looksLikeUTF8(f.Data) {
				asText = false // a "text" file that is not UTF-8: base64 keeps every byte
			}
			if asText {
				out.Encoding, out.Content = "text", string(f.Data)
			} else {
				out.Encoding, out.ContentBase64 = "base64", base64.StdEncoding.EncodeToString(f.Data)
			}
			return out, nil
		})

	register(s, "search", "Search the vault",
		"Full-text search of the selected vault with the syntax of the application (words, \"phrases\", OR, -exclusion, file:, path:, content:, tag:, line:, section:, task:, [property:value], /regex/). Returns the files with a snippet.",
		true, func(ctx context.Context, c *call, in searchIn) (any, error) {
			id, err := c.vaultFor(ctx, false)
			if err != nil {
				return nil, err
			}
			if strings.TrimSpace(in.Query) == "" {
				return nil, errorf(CodeInvalid, "query is required")
			}
			switch in.Sort {
			case "", "relevance", "name", "modified":
			default:
				return nil, errorf(CodeInvalid, "sort must be relevance, name or modified")
			}
			res, err := s.opts.Core.Search(ctx, id, in.Query, in.Sort, clamp(in.Limit, 20, 100))
			if err != nil {
				return nil, err
			}
			if res.Hits == nil {
				res.Hits = []Hit{}
			}
			return res, nil
		})

	register(s, "get_links", "Links of a note",
		"Returns the links written in a note (outgoing, with unresolved ones marked) and the links in other notes that point to it (backlinks).",
		true, func(ctx context.Context, c *call, in pathIn) (any, error) {
			id, err := c.vaultFor(ctx, false)
			if err != nil {
				return nil, err
			}
			p, err := cleanPath(in.Path, false)
			if err != nil {
				return nil, err
			}
			out, back, err := s.opts.Core.Links(ctx, id, p)
			if err != nil {
				return nil, err
			}
			if out == nil {
				out = []Link{}
			}
			if back == nil {
				back = []Link{}
			}
			return linksOut{Path: p, Outgoing: out, Backlinks: back}, nil
		})

	register(s, "list_templates", "List templates",
		"Lists the templates of the selected vault; the ref of one goes in the template argument of create_file.",
		true, func(ctx context.Context, c *call, _ listTemplatesIn) (any, error) {
			id, err := c.vaultFor(ctx, false)
			if err != nil {
				return nil, err
			}
			ts, err := s.opts.Core.Templates(ctx, id)
			if err != nil {
				return nil, err
			}
			if ts == nil {
				ts = []Template{}
			}
			return templatesOut{Templates: ts}, nil
		})
}

func validKind(k string) bool {
	for _, v := range Kinds {
		if v == k {
			return true
		}
	}
	return false
}

func looksLikeUTF8(b []byte) bool { return utf8.Valid(b) }

// requireFolder checks that base ("" = the root) is a folder of the vault.
func (s *Server) requireFolder(ctx context.Context, id, base string) error {
	if base == "" {
		return nil
	}
	st, err := s.opts.Core.Stat(ctx, id, base)
	if err != nil {
		return err
	}
	if !st.IsDir {
		return errorf(CodeInvalid, "%s is a file, not a folder", base)
	}
	return nil
}
