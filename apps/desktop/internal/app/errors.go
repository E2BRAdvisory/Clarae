package app

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"strings"
	"sync/atomic"

	"github.com/rs/zerolog"

	"clarae/apps/desktop/internal/bases"
	"clarae/apps/desktop/internal/crypto"
	"clarae/apps/desktop/internal/links"
	syncpkg "clarae/apps/desktop/internal/sync"
	"clarae/apps/desktop/internal/vault"
	"clarae/shared/pathrules"
)

// Binding errors are messages "<code>: <text>" (Wails has no typed
// errors: v3 puts err.Error() in the message of the rejected promise): the frontend branches on the code (errorCode in the workbench's
// api.ts) and shows the text. These are the codes the file bindings return;
// the Wails mock of the workbench answers with the same messages.
const (
	ErrCodeConflict    = "conflict"     // the file changed on disk since it was read (or a plan went stale)
	ErrCodeExists      = "exists"       // the destination already exists
	ErrCodeNotFound    = "not-found"    // no such file or folder
	ErrCodeInvalidPath = "invalid-path" // the path leaves the vault or cannot be represented
	ErrCodePermission  = "permission"   // the operating system refused access
	ErrCodePartial     = "partial"      // a multi-file operation failed and could not be fully undone
	ErrCodeCancelled   = "cancelled"    // the operation was cancelled
	ErrCodeIO          = "io"           // another file system failure
	ErrCodeInternal    = "internal"     // a failure of the local index or another internal component
	// ErrCodeBaseSystemFilter: an edit would change the marker or the system filters of a managed kanban.
	ErrCodeBaseSystemFilter = "base-system-filter"
	// A new passphrase the policy refuses (crypto.ValidatePassphrase); the
	// text starts with the reason, crypto.WeakTooShort or crypto.WeakGuessable:
	// "weak-passphrase: too-short: the passphrase must have at least 12 characters".
	ErrCodeWeakPassphrase = "weak-passphrase"
	// The passphrase or recovery key does not open the vault key
	// (crypto.ErrWrongSecret): unlock, change of passphrase, new recovery key.
	ErrCodeWrongSecret = "wrong-secret"
	// The file would run as a program if the operating system opened it (VaultAPI.OpenWithSystemApp,
	// ADR-0047): the frontend offers to show it in the file manager instead.
	ErrCodeExecutable = "executable"
	// The vault the call names is not open in this process, or is a private vault that is locked.
	// Returned by the bindings of the applications (WebViewAPI); the text names which.
	ErrCodeVaultNotOpen = "vault-not-open"
	ErrCodeVaultLocked  = "vault-locked"
)

// Codes of WebViewAPI, the browser inside the tab of an application (internal/webview). A refused
// address or accelerator carries its reason as the first word of the text, like weak-passphrase:
// "webview-invalid-url: scheme: only http and https addresses can be opened".
const (
	// ErrCodeWebViewUnavailable: no embedded browser on this device (capability embeddedBrowser).
	ErrCodeWebViewUnavailable = "webview-unavailable"
	// ErrCodeWebViewDisabled: the configuration profile has features.web_viewer off.
	ErrCodeWebViewDisabled = "webview-disabled"
	// ErrCodeWebViewInvalidURL: not an address an application may open (webview.ValidateURL); the
	// reason is one of webview.BlockReason: empty, too-long, characters, malformed, scheme,
	// credentials, host, port.
	ErrCodeWebViewInvalidURL = "webview-invalid-url"
	// ErrCodeWebViewInvalidBounds: the rectangle is not a part of the window (values outside 0..1).
	ErrCodeWebViewInvalidBounds = "webview-invalid-bounds"
	// ErrCodeWebViewNotFound: no such view in this vault (closed, or never opened).
	ErrCodeWebViewNotFound = "webview-not-found"
	// ErrCodeWebViewLimit: too many views are open.
	ErrCodeWebViewLimit = "webview-limit"
	// ErrCodeWebViewFailed: the system could not do it; the details are in the log.
	ErrCodeWebViewFailed = "webview-failed"
	// ErrCodeWebViewInvalidKey: not an accelerator that can be reserved (webview.ParseAccelerator).
	ErrCodeWebViewInvalidKey = "webview-invalid-accelerator"
)

// Codes of TerminalAPI, the integrated terminal (internal/terminal).
const (
	// ErrCodeTerminalUnavailable: no terminal here (the browser: capability terminal).
	ErrCodeTerminalUnavailable = "terminal-unavailable"
	// ErrCodeTerminalReadOnly: the vault is read-only for this user (a share as viewer, or revoked):
	// the terminal would let a shell change what the application refuses to.
	ErrCodeTerminalReadOnly = "terminal-read-only"
	// ErrCodeTerminalNotFound: no such session (closed, or it ended).
	ErrCodeTerminalNotFound = "terminal-not-found"
	// ErrCodeTerminalLimit: too many sessions are open.
	ErrCodeTerminalLimit = "terminal-limit"
	// ErrCodeTerminalBusy: the shell is not reading its input.
	ErrCodeTerminalBusy = "terminal-busy"
	// ErrCodeTerminalTooLarge: the input is larger than the core accepts in one call.
	ErrCodeTerminalTooLarge = "terminal-too-large"
	// ErrCodeTerminalFailed: the shell could not be started, or the window could not be opened; see the log.
	ErrCodeTerminalFailed = "terminal-failed"
)

// Codes of the MCP server for external agents (MCPAPI, MCPSettings; ADR-0079). The tools of the server
// have codes of their own, the first word of the text of an error result (internal/mcpserver).
const (
	// ErrCodeMCPUnavailable: no MCP server here (the browser: capability mcpServer).
	ErrCodeMCPUnavailable = "mcp-unavailable"
	// ErrCodeMCPInvalidPort: the port is outside 1024-65535.
	ErrCodeMCPInvalidPort = "mcp-invalid-port"
	// ErrCodeMCPInvalidVault: the list of vaults has a path that is not absolute, or is too long.
	ErrCodeMCPInvalidVault = "mcp-invalid-vault"
	// ErrCodeMCPPortInUse: MCPStatus.Error, another program has the port.
	ErrCodeMCPPortInUse = "mcp-port-in-use"
	// ErrCodeMCPListenFailed: MCPStatus.Error, the listener could not be opened for another reason.
	ErrCodeMCPListenFailed = "mcp-listen-failed"
	// ErrCodeMCPDisabled: MCPStatus.Error, the profile of the organization turns the function off.
	ErrCodeMCPDisabled = "mcp-disabled"
)

// codedError is a binding error with a stable code; Unwrap keeps the cause
// for errors.Is in Go callers.
type codedError struct {
	code, text string
	cause      error
}

func (e *codedError) Error() string { return e.code + ": " + e.text }
func (e *codedError) Unwrap() error { return e.cause }

func coded(code, text string, cause error) error {
	return &codedError{code: code, text: text, cause: cause}
}

// bindingLog receives the details bindingError leaves out of the messages.
var bindingLog atomic.Pointer[zerolog.Logger]

func setBindingLogger(l zerolog.Logger) { bindingLog.Store(&l) }

// bindingError maps an error to the message a binding returns: a stable code
// and a text without absolute paths (which name the user) or database
// internals; those details go to the log. Errors that already carry a code
// pass through unchanged.
func bindingError(err error) error {
	var ce *codedError
	var pe *fs.PathError
	var le *os.LinkError
	var wp *crypto.WeakPassphraseError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &ce):
		return err
	case errors.As(err, &wp):
		return coded(ErrCodeWeakPassphrase, wp.Reason+": "+wp.Error(), err)
	case errors.Is(err, crypto.ErrWrongSecret):
		return coded(ErrCodeWrongSecret, crypto.ErrWrongSecret.Error(), err)
	case errors.Is(err, syncpkg.ErrConflictChanged):
		return coded(ErrCodeConflict, err.Error(), err)
	case errors.Is(err, bases.ErrSystemFilter):
		return coded(ErrCodeBaseSystemFilter, err.Error(), err)
	case errors.Is(err, vault.ErrHashMismatch):
		return coded(ErrCodeConflict, "file changed on disk", err)
	case errors.Is(err, links.ErrStalePlan):
		return coded(ErrCodeConflict, err.Error(), err) // names vault-relative paths only
	case errors.Is(err, links.ErrPartialRollback):
		logBindingError(err)
		return coded(ErrCodePartial, "the operation failed and some notes could not be restored; see the log", err)
	case errors.Is(err, vault.ErrExists), errors.Is(err, fs.ErrExist):
		return coded(ErrCodeExists, "destination already exists", err)
	case errors.Is(err, vault.ErrNotFound):
		return coded(ErrCodeNotFound, "no such file", err)
	case errors.Is(err, vault.ErrOutsideVault):
		return coded(ErrCodeInvalidPath, "outside the vault", err)
	case errors.Is(err, pathrules.ErrInvalid):
		return coded(ErrCodeInvalidPath, err.Error(), err) // quotes the vault-relative path only
	case errors.Is(err, fs.ErrPermission):
		logBindingError(err)
		return coded(ErrCodePermission, "access denied by the operating system", err)
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return coded(ErrCodeCancelled, "the operation was cancelled", err)
	case errors.As(err, &pe):
		logBindingError(err)
		return coded(ErrCodeIO, pe.Op+": "+pe.Err.Error(), err)
	case errors.As(err, &le):
		logBindingError(err)
		return coded(ErrCodeIO, le.Op+": "+le.Err.Error(), err)
	case isDatabaseError(err):
		logBindingError(err)
		return coded(ErrCodeInternal, "local index error; see the log", err)
	default:
		return err
	}
}

// isDatabaseError recognises errors of database/sql and the SQLite drivers
// (native and browser), whose text quotes SQL and schema details.
func isDatabaseError(err error) bool {
	msg := err.Error()
	return strings.HasPrefix(msg, "sql: ") || strings.Contains(strings.ToLower(msg), "sqlite") || strings.Contains(msg, "SQL logic error")
}

func logBindingError(err error) {
	if l := bindingLog.Load(); l != nil {
		l.Warn().Err(err).Msg("binding error")
	}
}

// portableName checks a path a binding is about to create (a new note or
// folder, a rename or move destination) with the rule for new vault paths:
// a Windows device name ("CON.md", "nul") would work here but break every
// Windows device that syncs the vault.
func portableName(p string) error {
	if _, err := pathrules.NormalizePortable(p); err != nil {
		return bindingError(err)
	}
	return nil
}
