//go:build !js

package app

// The MCP server for external agents (ADR-0079). The desktop core owns a mcpserver.Server and the
// loopback listener that serves it; the settings (AppSettings.MCP) and the profile flag
// features.mcp_server decide whether it runs. The browser build has none (mcp_js.go): a page cannot
// open a local port, and the capability mcpServer is false there.

import (
	"errors"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"clarae/apps/desktop/internal/mcpserver"
	flags "clarae/shared/features"
)

// mcpHost is the address the listener binds to: the loopback only, never 0.0.0.0.
const mcpHost = "127.0.0.1"

// mcpStopTimeout bounds the wait for a stopping server: the quit has a watchdog of 3 s.
const mcpStopTimeout = 1500 * time.Millisecond

// mcpState is the server of the app.
type mcpState struct {
	applyMu sync.Mutex // one applyMCP at a time: two would both open the port
	mu      sync.Mutex
	run     *mcpRun // nil while the server is not listening
	status  MCPStatus
	closed  bool       // Shutdown ran: nothing starts again
	sent    *MCPStatus // the state last sent as mcp:status
	pubMu   sync.Mutex // computing, comparing and sending the status is one step: a slow sender must not overwrite a newer state

	ready   atomic.Bool              // the window can receive events (DomReady): mcp:status waits for it
	allowed atomic.Pointer[[]string] // the vaults the user allowed: absolute paths (read without mu: the tools run while applyMCP does)
}

// mcpRun is a listening server.
type mcpRun struct {
	port     int
	srv      *mcpserver.Server
	http     *http.Server
	serveEnd chan struct{}
}

func (a *App) initMCP() {
	none := []string{}
	a.mcp.allowed.Store(&none)
	a.mcp.status = MCPStatus{Port: DefaultMCPPort}
}

// mcpAllowedPaths returns the vaults agents may use.
func (a *App) mcpAllowedPaths() []string {
	if p := a.mcp.allowed.Load(); p != nil {
		return *p
	}
	return nil
}

// mcpEnabledByProfile reads features.mcp_server, on unless the administrator turns it off.
func mcpEnabledByProfile(cfg map[string]any) bool { return flags.Enabled(cfg, flags.McpServer) }

// applyMCP brings the server in line with the settings and the profile: it starts, stops or restarts
// the listener and updates the vaults and the read-only switch of the one that runs. It runs at
// startup, when the user saves the settings and when the configuration changes. A port that is taken
// is a state (MCPStatus.Error), never a failure of the application.
func (a *App) applyMCP() {
	a.mcp.applyMu.Lock()
	defer a.mcp.applyMu.Unlock()
	var settings MCPSettings
	hasDB := a.appDB != nil
	if hasDB {
		if cur, err := (&SettingsAPI{app: a}).Get(); err == nil && cur.MCP != nil {
			settings = *cur.MCP
		}
	}
	profileOn := mcpEnabledByProfile(a.config.Current().Config)
	port := settings.effectivePort()
	paths := append([]string{}, settings.Vaults...)

	m := &a.mcp
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.allowed.Store(&paths)
	want := hasDB && settings.Enabled && profileOn
	var stale *mcpRun
	var keep *mcpRun
	switch {
	case !want:
		stale, m.run = m.run, nil
	case m.run != nil && m.run.port == port:
		keep = m.run
	default:
		stale, m.run = m.run, nil
	}
	m.mu.Unlock()

	if stale != nil {
		a.stopMCPRun(stale)
	}
	if keep != nil {
		keep.srv.SetReadOnly(settings.ReadOnly)
		keep.srv.Refresh(a.ctxOrBackground())
		a.publishMCPStatus()
		return
	}
	if !want {
		code := ""
		if hasDB && settings.Enabled && !profileOn {
			code = ErrCodeMCPDisabled
		}
		a.setMCPStatus(MCPStatus{Port: port, Error: code})
		return
	}
	run, code := a.startMCPRun(port, settings.ReadOnly)
	m.mu.Lock()
	if m.closed { // Shutdown ran while the listener was opened
		m.mu.Unlock()
		if run != nil {
			a.stopMCPRun(run)
		}
		return
	}
	m.run = run
	m.mu.Unlock()
	if run == nil {
		a.setMCPStatus(MCPStatus{Port: port, Error: code})
		return
	}
	a.publishMCPStatus()
}

// startMCPRun opens the loopback listener and serves the MCP server on it; on failure it returns the
// code of the reason.
func (a *App) startMCPRun(port int, readOnly bool) (*mcpRun, string) {
	log := a.logger.With().Str("module", "mcp").Logger()
	ln, err := net.Listen("tcp", net.JoinHostPort(mcpHost, strconv.Itoa(port)))
	if err != nil {
		if portInUse(err) {
			log.Warn().Int("port", port).Msg("MCP port is in use: the server is not started")
			return nil, ErrCodeMCPPortInUse
		}
		log.Warn().Err(err).Int("port", port).Msg("MCP listener failed")
		return nil, ErrCodeMCPListenFailed
	}
	srv := mcpserver.New(mcpserver.Options{
		Core:       mcpCore{a},
		Logger:     log,
		Version:    a.opts.Version,
		ReadOnly:   readOnly,
		OnSessions: func(int) { a.publishMCPStatus() },
	})
	hs := &http.Server{Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	run := &mcpRun{port: port, srv: srv, http: hs, serveEnd: make(chan struct{})}
	go func() {
		defer close(run.serveEnd)
		if err := hs.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Warn().Err(err).Msg("MCP server stopped")
		}
	}()
	log.Info().Int("port", port).Bool("readOnly", readOnly).Msg("MCP server listening")
	return run, ""
}

// stopMCPRun closes the listener and every connection at once, then the sessions (which release their vaults).
func (a *App) stopMCPRun(run *mcpRun) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = run.http.Close()
		<-run.serveEnd
		run.srv.Close()
	}()
	select {
	case <-done:
	case <-time.After(mcpStopTimeout):
		a.logger.Warn().Str("module", "mcp").Msg("MCP server is slow to stop")
	}
	a.logger.Info().Str("module", "mcp").Int("port", run.port).Msg("MCP server stopped")
}

// shutdownMCP stops the server at exit and keeps it from starting again.
func (a *App) shutdownMCP() {
	m := &a.mcp
	m.mu.Lock()
	m.closed = true
	run := m.run
	m.run = nil
	m.mu.Unlock()
	if run != nil {
		a.stopMCPRun(run)
	}
}

// portInUse tells a taken port from the other reasons a listener fails.
func portInUse(err error) bool {
	if errors.Is(err, syscall.EADDRINUSE) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "address already in use") || strings.Contains(msg, "only one usage of each socket address")
}

// mcpStatus is the current state, with the live number of sessions.
func (a *App) mcpStatus() MCPStatus {
	m := &a.mcp
	m.mu.Lock()
	st, run := m.status, m.run
	m.mu.Unlock()
	if run != nil {
		st.Running, st.Port = true, run.port
		st.URL = "http://" + net.JoinHostPort(mcpHost, strconv.Itoa(run.port)) + "/mcp"
		st.Error = ""
		st.Sessions = run.srv.SessionCount()
	} else {
		st.Running, st.URL, st.Sessions = false, "", 0
	}
	return st
}

// setMCPStatus records the state of a server that is not running and tells the UI.
func (a *App) setMCPStatus(st MCPStatus) {
	a.mcp.mu.Lock()
	a.mcp.status = st
	a.mcp.mu.Unlock()
	a.publishMCPStatus()
}

// publishMCPStatus sends mcp:status when the state differs from the one last sent.
//
// Nothing is sent before the window is ready (DomReady): it asks MCPAPI.Status when it mounts, and the
// shim must not see an event before its ready signal. mcpWindowReady publishes the state then.
func (a *App) publishMCPStatus() {
	if !a.mcp.ready.Load() {
		return
	}
	a.mcp.pubMu.Lock()
	defer a.mcp.pubMu.Unlock()
	st := a.mcpStatus()
	a.mcp.mu.Lock()
	same := a.mcp.sent != nil && *a.mcp.sent == st
	a.mcp.sent = &st
	a.mcp.mu.Unlock()
	if !same {
		EventMCPStatus.Send(a.emit, st)
	}
}

// mcpWindowReady is called by DomReady: from now on the state reaches the window as mcp:status.
func (a *App) mcpWindowReady() {
	a.mcp.ready.Store(true)
	a.publishMCPStatus()
}

// mcpVaultID is the id of a vault the user allowed, from its path.
func mcpVaultID(path string) string { return vaultID(filepath.Clean(path)) }
