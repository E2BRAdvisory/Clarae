//go:build js

package app

// The browser build has no MCP server: a page cannot open a local port. MCPAPI keeps its methods
// (bindings_mcp_js.go), each of which refuses, and the capability mcpServer is false.

// mcpState holds nothing in the browser.
type mcpState struct{}

func (a *App) initMCP() {}

func (a *App) applyMCP() {}

func (a *App) shutdownMCP() {}

func (a *App) mcpWindowReady() {}
