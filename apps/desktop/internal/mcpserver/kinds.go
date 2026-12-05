//go:build !js

package mcpserver

import (
	"slices"
	"strings"
	"unicode/utf8"

	"clarae/shared/pathrules"
)

// The kinds of file list_files filters by and the other tools report. The classification follows
// classify() of packages/workbench/src/embeds/media.ts (TestKindsMatchTheWorkbench compares the two
// tables), and syncproto.KindOf for what the sync merges.
const (
	KindNote         = "note"
	KindDrawing      = "drawing"
	KindCanvas       = "canvas"
	KindBase         = "base"
	KindSheet        = "sheet"
	KindDocument     = "document"
	KindPresentation = "presentation"
	KindCAD          = "cad"
	KindWebapp       = "webapp"
	KindAttachment   = "attachment" // images, audio, video and PDF
	KindOther        = "other"
)

// Kinds lists the kinds, in the order the tool descriptions give them.
var Kinds = []string{KindNote, KindDrawing, KindCanvas, KindBase, KindSheet, KindDocument, KindPresentation, KindCAD, KindWebapp, KindAttachment, KindOther}

// kindByExt maps a lower-case extension (with its dot) to a kind; an extension that is not here is "other".
var kindByExt = map[string]string{
	".md":         KindNote,
	".excalidraw": KindDrawing,
	".canvas":     KindCanvas,
	".base":       KindBase,
	".xlsx":       KindSheet,
	".docx":       KindDocument,
	".pptx":       KindPresentation,
	".marp":       KindPresentation,
	".dxf":        KindCAD,
	".webapp":     KindWebapp,
	".png":        KindAttachment, ".jpg": KindAttachment, ".jpeg": KindAttachment, ".gif": KindAttachment,
	".webp": KindAttachment, ".svg": KindAttachment, ".bmp": KindAttachment, ".avif": KindAttachment,
	".mp3": KindAttachment, ".wav": KindAttachment, ".m4a": KindAttachment, ".ogg": KindAttachment,
	".flac": KindAttachment, ".oga": KindAttachment,
	".mp4": KindAttachment, ".webm": KindAttachment, ".mov": KindAttachment, ".mkv": KindAttachment,
	".ogv": KindAttachment,
	".pdf": KindAttachment,
}

// KindOfPath classifies a file by its extension.
func KindOfPath(path string) string {
	if k, ok := kindByExt[pathrules.Ext(path)]; ok {
		return k
	}
	return KindOther
}

// textByDefault says whether the files of a kind are text without looking at them.
func textByDefault(path string) (isText, known bool) {
	switch KindOfPath(path) {
	case KindNote, KindDrawing, KindCanvas, KindBase, KindCAD, KindWebapp:
		return true, true
	case KindPresentation:
		return pathrules.Ext(path) == ".marp", true // a .pptx is a ZIP
	case KindSheet, KindDocument, KindAttachment:
		return false, true
	}
	return false, false // "other": the bytes decide
}

// looksLikeText reports whether data is UTF-8 text without NUL bytes.
func looksLikeText(data []byte) bool {
	if !utf8.Valid(data) {
		return false
	}
	return !slices.Contains(data[:min(len(data), 8192)], 0)
}

// reserved says whether a normalized path is in the folders of the application itself: the
// configuration folder (and its former names) and the trash of the vault. They are neither listed
// nor written (invalid-path). The comparison ignores case: on macOS and Windows ".CLARAE" is the same folder.
func reserved(normalized string) bool {
	first, _, _ := strings.Cut(normalized, "/")
	names := append([]string{pathrules.ConfigDir, pathrules.TrashDir}, pathrules.LegacyConfigDirs...)
	for _, d := range names {
		if strings.EqualFold(first, d) || isShortAlias(first, d) {
			return true
		}
	}
	return false
}

// isShortAlias reports whether name looks like the Windows 8.3 short name of the folder dir
// (".clarae" is CLARAE~1): the first six characters of dir without its dot, "~" and a number. On NTFS
// the short name opens the same folder, so it is refused whatever the platform (a vault is portable).
func isShortAlias(name, dir string) bool {
	stem := strings.ToLower(strings.TrimLeft(dir, "."))
	if len(stem) > 6 {
		stem = stem[:6]
	}
	head, num, ok := strings.Cut(strings.ToLower(name), "~")
	if !ok || head != stem || num == "" {
		return false
	}
	for _, r := range num {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// isJSONKind says whether the files of a path are JSON documents (drawings and canvases; a base is YAML).
func isJSONKind(path string) bool {
	k := KindOfPath(path)
	return k == KindDrawing || k == KindCanvas
}

// cleanPath validates a path an agent gave: relative to the vault root, no "..", not in a reserved
// folder. A trailing slash is accepted. With allowRoot, "", "." and "/" name the root (returned as "").
func cleanPath(p string, allowRoot bool) (string, error) {
	t := strings.TrimRight(p, "/")
	if allowRoot && (t == "" || p == ".") {
		return "", nil
	}
	n, err := pathrules.Normalize(t)
	if err != nil {
		return "", errorf(CodeInvalidPath, "%v", err)
	}
	if reserved(n) {
		return "", errorf(CodeInvalidPath, "%q is in a folder of the application (.clarae, .trash) that agents cannot use", n)
	}
	return n, nil
}

// portable is cleanPath for a path about to be created: it also refuses the names Windows cannot hold.
func portable(p string) (string, error) {
	n, err := cleanPath(p, false)
	if err != nil {
		return "", err
	}
	if _, err := pathrules.NormalizePortable(n); err != nil {
		return "", errorf(CodeInvalidPath, "%v", err)
	}
	return n, nil
}
