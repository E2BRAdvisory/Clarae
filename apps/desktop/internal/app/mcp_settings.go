package app

import (
	"fmt"
	"path/filepath"
	"slices"
)

// MCP server defaults and limits (ADR-0079).
const (
	// DefaultMCPPort is the port of the MCP server when the user does not choose one.
	DefaultMCPPort = 2309
	mcpMinPort     = 1024
	mcpMaxPort     = 65535
	// maxMCPVaults bounds the list of vaults agents may use.
	maxMCPVaults = 200
)

// MCPSettings are the settings of the MCP server for external agents (AppSettings.MCP, ADR-0079). The
// server is off by default, listens on 127.0.0.1 only and exposes nothing but the vaults in Vaults.
type MCPSettings struct {
	// Enabled starts the server.
	Enabled bool `json:"enabled"`
	// Port is the TCP port of the loopback listener: 1024-65535, 0 meaning DefaultMCPPort (2309).
	Port int `json:"port"`
	// ReadOnly leaves out the tools that change files.
	ReadOnly bool `json:"readOnly"`
	// Vaults are the absolute paths of the vaults agents may use (the id of a vault comes from its path).
	Vaults []string `json:"vaults"`
}

// effectivePort is the port the server listens on.
func (m MCPSettings) effectivePort() int {
	if m.Port == 0 {
		return DefaultMCPPort
	}
	return m.Port
}

// normalizeMCP validates the settings the user saved and returns them in canonical form: the port
// filled in, the paths cleaned, absolute and without duplicates.
func normalizeMCP(m MCPSettings) (MCPSettings, error) {
	port := m.effectivePort()
	if port < mcpMinPort || port > mcpMaxPort {
		return MCPSettings{}, coded(ErrCodeMCPInvalidPort, fmt.Sprintf("the port must be between %d and %d", mcpMinPort, mcpMaxPort), nil)
	}
	if len(m.Vaults) > maxMCPVaults {
		return MCPSettings{}, coded(ErrCodeMCPInvalidVault, fmt.Sprintf("at most %d vaults can be allowed", maxMCPVaults), nil)
	}
	out := MCPSettings{Enabled: m.Enabled, Port: port, ReadOnly: m.ReadOnly, Vaults: make([]string, 0, len(m.Vaults))}
	for _, p := range m.Vaults {
		if !filepath.IsAbs(p) {
			return MCPSettings{}, coded(ErrCodeMCPInvalidVault, "a vault must be given by its absolute path", nil)
		}
		p = filepath.Clean(p)
		if !slices.Contains(out.Vaults, p) {
			out.Vaults = append(out.Vaults, p)
		}
	}
	return out, nil
}

// defaultMCP is what the settings say before the user touched them.
func defaultMCP() *MCPSettings { return &MCPSettings{Port: DefaultMCPPort, Vaults: []string{}} }

// MCPStatus is the state of the MCP server (MCPAPI.Status, event mcp:status).
type MCPStatus struct {
	// Running is true while the server accepts connections.
	Running bool `json:"running"`
	// Port is the port the server listens on, or the one it would use.
	Port int `json:"port"`
	// URL is the address to give to an agent ("" when the server is not running).
	URL string `json:"url"`
	// Error is the code of the reason a server that should run does not: mcp-port-in-use (another
	// program, or another instance of the application, has the port), mcp-listen-failed or
	// mcp-disabled (the administrator's profile turns the function off). "" when there is none.
	Error string `json:"error"`
	// Sessions is the number of agents connected.
	Sessions int `json:"sessions"`
}
