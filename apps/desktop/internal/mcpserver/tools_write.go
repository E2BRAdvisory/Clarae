//go:build !js

package mcpserver

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"

	"clarae/shared/pathrules"
)

// writeToolNames are the tools that change files: they are not registered while the server is read-only.
var writeToolNames = []string{"create_folder", "create_file", "write_file", "rename", "move", "delete"}

type createFolderIn struct {
	Path string `json:"path" jsonschema:"folder to create, relative to the vault root; the parents are created too"`
}

type createFileIn struct {
	Path          string `json:"path" jsonschema:"file to create, relative to the vault root; the extension of the type is added when missing"`
	Type          string `json:"type,omitempty" jsonschema:"note (default), drawing, canvas, base, kanban, sheet, document, presentation or cad; inferred from the extension when omitted"`
	Content       string `json:"content,omitempty" jsonschema:"text of the new file; omitted: an empty file of the type"`
	ContentBase64 string `json:"content_base64,omitempty" jsonschema:"bytes of the new file in base64, for binary files"`
	Template      string `json:"template,omitempty" jsonschema:"ref of a template from list_templates (notes only)"`
}

type writeFileIn struct {
	Path          string  `json:"path" jsonschema:"file to overwrite, relative to the vault root"`
	Content       *string `json:"content,omitempty" jsonschema:"new text of the file"`
	ContentBase64 *string `json:"content_base64,omitempty" jsonschema:"new bytes of the file in base64 (office documents and other binary files)"`
	ExpectedHash  string  `json:"expected_hash,omitempty" jsonschema:"the hash that read_file (or the last write) returned: the write fails with conflict if the file changed since"`
}

type renameIn struct {
	Path        string `json:"path" jsonschema:"file or folder to rename"`
	NewName     string `json:"new_name" jsonschema:"the new name only, without folders; a file keeps its extension when the new name has none"`
	UpdateLinks *bool  `json:"update_links,omitempty" jsonschema:"rewrite the links of the other notes (default true)"`
}

type moveIn struct {
	Path        string `json:"path" jsonschema:"file or folder to move"`
	ToFolder    string `json:"to_folder,omitempty" jsonschema:"destination folder, created if missing; empty for the vault root"`
	UpdateLinks *bool  `json:"update_links,omitempty" jsonschema:"rewrite the links of the other notes (default true)"`
}

type folderMade struct {
	Path string `json:"path"`
}

type writtenOut struct {
	Path string `json:"path"`
	Kind string `json:"kind"`
	Hash string `json:"hash"`
	Size int64  `json:"size"`
}

type renamedOut struct {
	From         string `json:"from"`
	To           string `json:"to"`
	LinksUpdated int    `json:"linksUpdated"`
}

type deletedOut struct {
	Path      string `json:"path"`
	TrashedTo string `json:"trashedTo,omitempty"` // the path in the vault's .trash/; empty for the system trash
}

// fileType is a type create_file knows how to make empty.
type fileType struct {
	ext    string
	office string // the kind of the office suite that makes the blank document ("" = not an office file)
}

var fileTypes = map[string]fileType{
	"note":         {ext: ".md"},
	"drawing":      {ext: ".excalidraw"},
	"canvas":       {ext: ".canvas"},
	"base":         {ext: ".base"},
	"kanban":       {ext: ".base"},
	"sheet":        {ext: ".xlsx", office: "sheet"},
	"document":     {ext: ".docx", office: "textdoc"},
	"presentation": {ext: ".pptx", office: "deck"},
	"cad":          {ext: ".dxf", office: "cad"},
}

// typeOfExt is the type a path's extension implies ("" = a file with no special content).
func typeOfExt(ext string) string {
	switch ext {
	case ".md":
		return "note"
	case ".excalidraw":
		return "drawing"
	case ".canvas":
		return "canvas"
	case ".base":
		return "base"
	case ".xlsx":
		return "sheet"
	case ".docx":
		return "document"
	case ".pptx":
		return "presentation"
	case ".dxf":
		return "cad"
	}
	return ""
}

func (s *Server) registerWriteTools() {
	register(s, "create_folder", "Create a folder",
		"Creates a folder in the selected vault, with the missing parents. Not an error if it exists.",
		false, func(ctx context.Context, c *call, in createFolderIn) (any, error) {
			id, err := c.vaultFor(ctx, true)
			if err != nil {
				return nil, err
			}
			p, err := portable(in.Path)
			if err != nil {
				return nil, err
			}
			if err := s.opts.Core.CreateFolder(ctx, id, p); err != nil {
				return nil, err
			}
			return folderMade{Path: p}, nil
		})

	register(s, "create_file", "Create a file",
		"Creates a new file in the selected vault and fails with exists if the path is taken (use write_file to change a file). Without content it creates an empty file of the type: note (.md), drawing (.excalidraw), canvas, base, kanban (a base with a board view), sheet (.xlsx), document (.docx), presentation (.pptx) or cad (.dxf). With content it writes that text; content_base64 writes bytes; template creates a note from a template of list_templates.",
		false, func(ctx context.Context, c *call, in createFileIn) (any, error) {
			id, err := c.vaultFor(ctx, true)
			if err != nil {
				return nil, err
			}
			return s.createFile(ctx, id, in)
		})

	register(s, "write_file", "Overwrite a file",
		"Replaces the content of an existing file. expected_hash is required: pass the hash that read_file returned. If the file changed since (the user is editing it, or it was synchronized) the call fails with conflict and nothing is written: read the file again and merge. Use content for text files and content_base64 for binary ones (xlsx, docx, pptx, images).",
		false, func(ctx context.Context, c *call, in writeFileIn) (any, error) {
			id, err := c.vaultFor(ctx, true)
			if err != nil {
				return nil, err
			}
			p, err := cleanPath(in.Path, false)
			if err != nil {
				return nil, err
			}
			if in.ExpectedHash == "" {
				return nil, errorf(CodeInvalid, "expected_hash is required: read the file first (read_file); create_file makes new files")
			}
			if (in.Content == nil) == (in.ContentBase64 == nil) {
				return nil, errorf(CodeInvalid, "give exactly one of content and content_base64")
			}
			var w Written
			if in.Content != nil {
				if isText, known := textByDefault(p); known && !isText {
					return nil, errorf(CodeInvalid, "%s is a binary file: use content_base64", p)
				}
				if len(*in.Content) > MaxTextBytes {
					return nil, errorf(CodeTooLarge, "the content is %d bytes (limit %d)", len(*in.Content), MaxTextBytes)
				}
				if isJSONKind(p) && !json.Valid([]byte(*in.Content)) {
					return nil, errorf(CodeInvalid, "the content of a %s must be JSON", KindOfPath(p))
				}
				w, err = s.opts.Core.WriteText(ctx, id, p, *in.Content, in.ExpectedHash)
			} else {
				data, derr := decodeBase64(*in.ContentBase64)
				if derr != nil {
					return nil, derr
				}
				if isJSONKind(p) && !json.Valid(data) {
					return nil, errorf(CodeInvalid, "the content of a %s must be JSON", KindOfPath(p))
				}
				w, err = s.opts.Core.WriteBinary(ctx, id, p, data, in.ExpectedHash)
			}
			if err != nil {
				return nil, err
			}
			return writtenOut{Path: w.Path, Kind: KindOfPath(w.Path), Hash: w.Hash, Size: w.Size}, nil
		})

	register(s, "rename", "Rename a file or folder",
		"Renames a file or folder in place. The links of the other notes that point to it are rewritten unless update_links is false. Fails with exists if the new name is taken.",
		false, func(ctx context.Context, c *call, in renameIn) (any, error) {
			id, err := c.vaultFor(ctx, true)
			if err != nil {
				return nil, err
			}
			from, err := cleanPath(in.Path, false)
			if err != nil {
				return nil, err
			}
			name := strings.TrimSpace(in.NewName)
			if name == "" || strings.ContainsAny(name, "/\\") {
				return nil, errorf(CodeInvalid, "new_name is a name without folders: use move to change the folder")
			}
			if st, serr := s.opts.Core.Stat(ctx, id, from); serr != nil {
				return nil, serr
			} else if !st.IsDir && pathrules.Ext(name) == "" {
				name += extOf(from) // like the application: the extension stays
			}
			dir, _ := pathrules.Split(from)
			to := name
			if dir != "" {
				to = dir + "/" + name
			}
			to, err = portable(to)
			if err != nil {
				return nil, err
			}
			return s.rename(ctx, id, from, to, in.UpdateLinks)
		})

	register(s, "move", "Move a file or folder",
		"Moves a file or folder into another folder of the vault (created if missing), keeping its name. The links of the other notes that point to it are rewritten unless update_links is false. Fails with exists if the destination is taken.",
		false, func(ctx context.Context, c *call, in moveIn) (any, error) {
			id, err := c.vaultFor(ctx, true)
			if err != nil {
				return nil, err
			}
			from, err := cleanPath(in.Path, false)
			if err != nil {
				return nil, err
			}
			folder, err := cleanPath(in.ToFolder, true)
			if err != nil {
				return nil, err
			}
			_, base := pathrules.Split(from)
			to := base
			if folder != "" {
				to = folder + "/" + base
			}
			to, err = portable(to)
			if err != nil {
				return nil, err
			}
			return s.rename(ctx, id, from, to, in.UpdateLinks)
		})

	register(s, "delete", "Move to the trash",
		"Moves a file or folder to the trash (the system trash or the .trash/ folder of the vault, as the user chose in the settings). It never deletes for good: the user can restore it.",
		false, func(ctx context.Context, c *call, in pathIn) (any, error) {
			id, err := c.vaultFor(ctx, true)
			if err != nil {
				return nil, err
			}
			p, err := cleanPath(in.Path, false)
			if err != nil {
				return nil, err
			}
			dest, err := s.opts.Core.Trash(ctx, id, p)
			if err != nil {
				return nil, err
			}
			return deletedOut{Path: p, TrashedTo: dest}, nil
		})
}

// hasBlank says whether create_file makes an empty file of the type itself; a note and a plain file are just empty text.
func hasBlank(typ string) bool {
	switch typ {
	case "", "note":
		return false
	}
	return true
}

func extOf(p string) string {
	_, base := pathrules.Split(p)
	if i := strings.LastIndexByte(base, '.'); i > 0 {
		return base[i:]
	}
	return ""
}

func (s *Server) rename(ctx context.Context, id, from, to string, updateLinks *bool) (any, error) {
	r, err := s.opts.Core.Rename(ctx, id, from, to, updateLinks == nil || *updateLinks)
	if err != nil {
		return nil, err
	}
	return renamedOut(r), nil
}

func decodeBase64(s string) ([]byte, error) {
	if base64Size(s) > MaxBinaryBytes {
		return nil, errorf(CodeTooLarge, "the content is larger than %d bytes", MaxBinaryBytes)
	}
	data, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, errorf(CodeInvalid, "content_base64 is not valid base64")
	}
	return data, nil
}

func base64Size(s string) int {
	n := base64.StdEncoding.DecodedLen(len(s))
	for i := len(s) - 1; i >= 0 && s[i] == '=' && len(s)-1-i < 2; i-- {
		n--
	}
	return n
}

// createFile makes the file of create_file: the type from the argument or the extension, the content
// from the arguments or the empty one of the type, and never over an existing file.
func (s *Server) createFile(ctx context.Context, id string, in createFileIn) (any, error) {
	raw := in.Path
	if raw == "" || strings.HasSuffix(raw, "/") {
		return nil, errorf(CodeInvalidPath, "path must name a file, not a folder: use create_folder for folders")
	}
	typ := strings.ToLower(strings.TrimSpace(in.Type))
	if typ == "md" {
		typ = "note"
	}
	if typ != "" {
		if _, ok := fileTypes[typ]; !ok {
			return nil, errorf(CodeInvalid, "type %q is not one of note, drawing, canvas, base, kanban, sheet, document, presentation, cad", in.Type)
		}
	}
	ext := pathrules.Ext(raw)
	switch {
	case typ == "" && ext == "":
		typ = "note"
	case typ == "":
		typ = typeOfExt(ext) // "" for a file with no special content: plain text or bytes
	}
	if typ != "" {
		want := fileTypes[typ].ext
		switch {
		case ext == "":
			raw += want
		case ext != want:
			return nil, errorf(CodeInvalid, "a %s has the extension %s, not %s", typ, want, ext)
		}
	}
	p, err := portable(raw)
	if err != nil {
		return nil, err
	}
	if in.Content != "" && in.ContentBase64 != "" {
		return nil, errorf(CodeInvalid, "give content or content_base64, not both")
	}
	if in.Template != "" {
		if typ != "note" || in.Content != "" || in.ContentBase64 != "" {
			return nil, errorf(CodeInvalid, "a template makes a note: no other type and no content")
		}
		if _, serr := s.opts.Core.Stat(ctx, id, p); serr == nil {
			return nil, errorf(CodeExists, "%s already exists", p)
		} else if CodeOf(serr) != CodeNotFound {
			return nil, serr
		}
		dir, base := pathrules.Split(p)
		made, err := s.opts.Core.FromTemplate(ctx, id, dir, strings.TrimSuffix(base, ".md"), in.Template)
		if err != nil {
			return nil, err
		}
		st, err := s.opts.Core.Stat(ctx, id, made)
		if err != nil {
			return nil, err
		}
		return writtenOut{Path: made, Kind: KindNote, Hash: st.Hash, Size: st.Size}, nil
	}

	ft := fileTypes[typ]
	var w Written
	switch {
	case in.ContentBase64 != "":
		data, err := decodeBase64(in.ContentBase64)
		if err != nil {
			return nil, err
		}
		w, err = s.opts.Core.WriteBinary(ctx, id, p, data, "")
		if err != nil {
			return nil, err
		}
	case in.Content != "" || !hasBlank(typ):
		// Given text, or an empty note or plain file.
		if len(in.Content) > MaxTextBytes {
			return nil, errorf(CodeTooLarge, "the content is %d bytes (limit %d)", len(in.Content), MaxTextBytes)
		}
		if ft.office == "sheet" || ft.office == "textdoc" || ft.office == "deck" {
			return nil, errorf(CodeInvalid, "a %s is a binary file: leave content empty for a blank one, or use content_base64", typ)
		}
		if (typ == "drawing" || typ == "canvas") && !json.Valid([]byte(in.Content)) {
			return nil, errorf(CodeInvalid, "the content of a %s must be JSON", typ)
		}
		w, err = s.opts.Core.WriteText(ctx, id, p, in.Content, "")
		if err != nil {
			return nil, err
		}
	default:
		// An empty file of the type.
		dir, _ := pathrules.Split(p)
		switch typ {
		case "drawing":
			w, err = s.opts.Core.WriteText(ctx, id, p, emptyDrawing, "")
		case "canvas":
			w, err = s.opts.Core.WriteText(ctx, id, p, emptyCanvas, "")
		case "base":
			w, err = s.opts.Core.WriteText(ctx, id, p, s.opts.Core.NewBase(dir), "")
		case "kanban":
			w, err = s.opts.Core.WriteText(ctx, id, p, s.opts.Core.NewKanban(dir), "")
		default: // the office suite
			data, _, berr := s.opts.Core.Blank(ft.office)
			if berr != nil {
				return nil, berr
			}
			if ft.office == "cad" {
				w, err = s.opts.Core.WriteText(ctx, id, p, string(data), "")
			} else {
				w, err = s.opts.Core.WriteBinary(ctx, id, p, data, "")
			}
		}
		if err != nil {
			return nil, err
		}
	}
	return writtenOut{Path: w.Path, Kind: KindOfPath(w.Path), Hash: w.Hash, Size: w.Size}, nil
}
