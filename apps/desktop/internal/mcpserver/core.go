//go:build !js

// Package mcpserver is the Model Context Protocol server of the desktop client (ADR-0079): external
// agents (Claude Code, Codex, opencode, ...) list the vaults the user allows, pick one and read and
// change its files through the same rules as the interface.
//
// The package knows nothing of the app: everything it needs from the core is the Core interface,
// which internal/app implements over the existing bindings, so the tools are tested with a fake.
// It is native only (the browser build has no port to open) and has nothing to do with the Wails
// build tag of the same name: a build tag called "mcp" is the debug server of Wails (:9099) and is
// forbidden in release builds (internal/shell/buildtags.go, scripts/release/check-build-tags.sh).
// Nothing here is selected by a tag.
//
// The server has no authentication: the listener is bound to 127.0.0.1 by the caller, the handler
// refuses every request with an Origin header (a web page) or a Host that is not the loopback, and
// a vault is visible only when the user allowed it.
package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"
)

// Limits of what a tool reads and accepts.
const (
	// MaxTextBytes is the largest text file read_file returns and write_file/create_file accept.
	MaxTextBytes = 4 << 20
	// MaxBinaryBytes is the largest binary file read_file returns (the limit of VaultAPI.ReadBinary).
	MaxBinaryBytes = 32 << 20
	// MaxRequestBytes bounds the body of an HTTP request: a 32 MiB file in base64 plus the envelope.
	MaxRequestBytes = 48 << 20
	// ToolTimeout bounds one tool call.
	ToolTimeout = 2 * time.Minute
)

// The error codes of the tools: the first word of the text of an error result, "<code>: <text>".
// The codes of the bindings (conflict, exists, not-found, invalid-path, read-only, too-large, invalid,
// permission, io, ...) pass through unchanged.
const (
	CodeNoVaultSelected = "no-vault-selected" // no open_vault in this session
	CodeVaultNotAllowed = "vault-not-allowed" // the vault is not in the list the user allowed
	CodeVaultNotFound   = "vault-not-found"   // no allowed vault has this id or name
	CodeVaultNotOpen    = "vault-not-open"    // the vault was closed since open_vault: call it again
	CodeVaultLocked     = "vault-locked"      // a private vault that is locked
	CodeReadOnly        = "read-only"         // a viewer's vault, or the read-only switch of the server
	CodeInvalidPath     = "invalid-path"      // outside the vault, or in .clarae/ or .trash/
	CodeInvalid         = "invalid"           // a bad argument
	CodeConflict        = "conflict"          // the file changed since it was read
	CodeExists          = "exists"            // the file or folder is already there
	CodeNotFound        = "not-found"         // no such file or folder
	CodeTooLarge        = "too-large"         // over MaxTextBytes or MaxBinaryBytes
	CodeInternal        = "internal"          // anything the core did not name
)

// Error is a tool error: a stable code and a text without absolute paths.
type Error struct{ Code, Text string }

func (e *Error) Error() string { return e.Code + ": " + e.Text }

func errorf(code, format string, args ...any) error {
	return &Error{Code: code, Text: fmt.Sprintf(format, args...)}
}

var codePrefix = regexp.MustCompile(`^([a-z][a-z0-9-]*): `)

// CodeOf returns the code of an error: the one of an *Error, the "<code>: " prefix the bindings put on
// their messages, or "internal".
func CodeOf(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	if m := codePrefix.FindStringSubmatch(err.Error()); m != nil {
		return m[1]
	}
	return CodeInternal
}

// asToolError gives an error the shape of a tool error: a message with no code gets "internal".
func asToolError(err error) error {
	if err == nil {
		return nil
	}
	var e *Error
	if errors.As(err, &e) || codePrefix.MatchString(err.Error()) {
		return err
	}
	return &Error{Code: CodeInternal, Text: err.Error()}
}

// Vault kinds of VaultInfo.Kind.
const (
	VaultLocal   = "local"
	VaultPrivate = "private"
	VaultShared  = "shared"
)

// VaultInfo describes a vault the user allowed.
type VaultInfo struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"` // local, private or shared
	ReadOnly bool   `json:"readOnly"`
	Locked   bool   `json:"locked"`
	Open     bool   `json:"open"`
	Selected bool   `json:"selected"`
}

// Entry is a file or folder of a vault tree.
type Entry struct {
	Path  string
	Name  string
	IsDir bool
	Size  int64
	Mtime time.Time
}

// Stat describes one file or folder. Hash is the content hash write_file wants as expected_hash ("" for
// a folder, or a file over MaxBinaryBytes).
type Stat struct {
	Path  string
	IsDir bool
	Size  int64
	Mtime time.Time
	Hash  string
}

// File is the content of a file with its hash and MIME type.
type File struct {
	Path string
	Data []byte
	Hash string
	Mime string
}

// Written reports a completed write.
type Written struct {
	Path string
	Hash string
	Size int64
}

// Renamed reports a rename or move.
type Renamed struct {
	From, To     string
	LinksUpdated int // notes whose links were rewritten
}

// Hit is a result of a search.
type Hit struct {
	Path    string  `json:"path"`
	Title   string  `json:"title"`
	Snippet string  `json:"snippet"`
	Line    int     `json:"line"`
	Matches int     `json:"matches"`
	Score   float64 `json:"score"`
}

// SearchResult is the answer to a search.
type SearchResult struct {
	Hits  []Hit `json:"hits"`
	Total int   `json:"total"`
}

// Link is a link of a note, or a backlink to it.
type Link struct {
	Path     string `json:"path"` // the target (outgoing) or the note that contains the link (backlinks)
	Line     int    `json:"line"`
	Raw      string `json:"raw"`
	Heading  string `json:"heading,omitempty"`
	Block    string `json:"block,omitempty"`
	Alias    string `json:"alias,omitempty"`
	Embed    bool   `json:"embed,omitempty"`
	Resolved bool   `json:"resolved"`
}

// Template is a template a new note can be created from.
type Template struct {
	Name   string `json:"name"`
	Ref    string `json:"ref"`
	Kind   string `json:"kind"`
	Source string `json:"source"`
}

// Core is what the tools need from the application. Every method takes a vault id (a vault the
// server already checked against the allowed list) except the ones that name vaults. Errors are
// the ones of the bindings ("<code>: <text>") or an *Error.
type Core interface {
	// Vaults lists the vaults the user allowed that exist on this device, open or not.
	Vaults(ctx context.Context) ([]VaultInfo, error)
	// Vault returns the state of one vault; an *Error with CodeVaultNotAllowed when it is not allowed.
	Vault(ctx context.Context, id string) (VaultInfo, error)
	// OpenVault opens an allowed vault if needed and makes owner one of its owners.
	OpenVault(ctx context.Context, owner, id string) (VaultInfo, error)
	// ReleaseVault drops owner from the owners of the vault; the vault closes with its last owner.
	ReleaseVault(owner, id string)

	Tree(ctx context.Context, id string) ([]Entry, error)
	Stat(ctx context.Context, id, path string) (Stat, error)
	Read(ctx context.Context, id, path string) (File, error)
	Search(ctx context.Context, id, query, sortBy string, limit int) (SearchResult, error)
	Links(ctx context.Context, id, path string) (outgoing, backlinks []Link, err error)
	Templates(ctx context.Context, id string) ([]Template, error)

	CreateFolder(ctx context.Context, id, path string) error
	// WriteText creates (expectedHash "") or overwrites (the hash the file had when it was read) a text file.
	WriteText(ctx context.Context, id, path, content, expectedHash string) (Written, error)
	// WriteBinary is WriteText for bytes.
	WriteBinary(ctx context.Context, id, path string, data []byte, expectedHash string) (Written, error)
	// FromTemplate creates the note name in dir from a template (ref as Templates lists it).
	FromTemplate(ctx context.Context, id, dir, name, ref string) (string, error)
	// Blank returns an empty document of a kind of the office suite ("sheet", "textdoc", "deck", "cad").
	Blank(kind string) (data []byte, ext string, err error)
	// NewBase and NewKanban return the text of a new base listing the notes of folder.
	NewBase(folder string) string
	NewKanban(folder string) string
	// Rename renames or moves a file or folder; with updateLinks the links of the notes are rewritten.
	Rename(ctx context.Context, id, from, to string, updateLinks bool) (Renamed, error)
	// Trash sends a file or folder to the trash (the system's or the vault's, as the user chose).
	Trash(ctx context.Context, id, path string) (trashedTo string, err error)
}
