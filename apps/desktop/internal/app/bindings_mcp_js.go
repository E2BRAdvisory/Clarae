//go:build js

package app

// The browser build has no MCP server: a page cannot open a local port (capability "mcpServer"). The
// workbench hides the function, and MCPAPI keeps its methods with the signatures of the desktop
// (bindings_mcp.go, the contract of the UI) so that the bindings are the same on both hosts; each one
// refuses with mcp-unavailable.

import "errors"

// errNoMCP answers every MCPAPI call in the browser.
var errNoMCP = coded(ErrCodeMCPUnavailable, "the MCP server is not available in the browser", errors.ErrUnsupported)

// MCPAPI is the MCP server for external agents: not available in the browser.
type MCPAPI struct{ app *App }

// NewMCPAPI binds the API.
func NewMCPAPI(a *App) *MCPAPI { return &MCPAPI{app: a} }

// Status is not available in the browser.
func (m *MCPAPI) Status() (MCPStatus, error) { return MCPStatus{}, errNoMCP }
