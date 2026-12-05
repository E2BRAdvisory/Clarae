//go:build !js

package app

// MCPAPI reports the MCP server for external agents (ADR-0079). The server itself is configured with
// the settings (SettingsAPI.Get and Set, AppSettings.MCP) and follows them; this binding only tells
// the UI what it is doing, and the same state arrives as the mcp:status event whenever it changes.
// Capability: mcpServer.
type MCPAPI struct{ app *App }

// NewMCPAPI binds the API.
func NewMCPAPI(a *App) *MCPAPI { return &MCPAPI{app: a} }

// Status returns the state of the server: whether it listens, on which port and at which address, the
// number of agents connected and, when it should run and does not, the code of the reason
// (mcp-port-in-use, mcp-listen-failed, mcp-disabled).
func (m *MCPAPI) Status() (MCPStatus, error) { return m.app.mcpStatus(), nil }
