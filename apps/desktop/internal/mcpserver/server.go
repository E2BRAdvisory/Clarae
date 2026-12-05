//go:build !js

package mcpserver

import (
	"context"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rs/zerolog"
)

// instructions is what the server tells an agent when it connects.
const instructions = `Clarae notanda: tools to read and change the files of the user's vaults (notes, drawings, canvases, bases and office documents).

Start with list_vaults, then open_vault with the id or the name of one of them: every other tool works on the vault that this session selected. A session selects one vault at a time; open_vault again to switch. Only the vaults the user allowed in the settings of the application are listed.

Paths are relative to the root of the vault and use "/" as the separator. The folders .clarae/ and .trash/ belong to the application and are not available.
Use list_tree and list_files to explore, read_file to read (it returns the hash of the file), and search for text queries.
To change a file call write_file with the hash that read_file returned: a "conflict" error means the file changed meanwhile, read it again. create_file never overwrites. rename and move rewrite the links of the other notes unless update_links is false. delete only moves a file or folder to the trash.
Errors start with a code (for example "conflict", "exists", "not-found", "read-only", "vault-locked"). When the server is read-only the tools that change files are not offered.`

// Options configure a Server.
type Options struct {
	Core    Core
	Logger  zerolog.Logger
	Version string
	// ReadOnly leaves out the tools that change files.
	ReadOnly bool
	// OnSessions is called, from a goroutine of the server, when the number of sessions may have changed.
	OnSessions func(count int)
}

// Server is the MCP server: the tools, and the state of each session (the vault it selected).
// One Server serves every connection of the listener.
type Server struct {
	opts Options
	srv  *mcp.Server

	mu         sync.Mutex
	sessions   map[*mcp.ServerSession]*session
	readOnly   bool
	nextMemory int
	lastCount  int
	closed     bool

	stop chan struct{}
	done chan struct{}
}

// session is what the server remembers of one MCP session.
type session struct {
	id string // for the owner name and the log

	mu      sync.Mutex
	vaultID string // the selected vault ("" = none)
	dead    bool   // the session ended: it takes no vault any more
}

func (s *session) owner() string { return "mcp:" + s.id }

func (s *session) selected() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.vaultID
}

// New builds the server and starts the goroutine that notices the sessions that ended.
func New(opts Options) *Server {
	s := &Server{opts: opts, sessions: map[*mcp.ServerSession]*session{}, readOnly: opts.ReadOnly,
		stop: make(chan struct{}), done: make(chan struct{})}
	version := opts.Version
	if version == "" {
		version = "dev"
	}
	s.srv = mcp.NewServer(&mcp.Implementation{Name: "clarae", Title: "Clarae notanda", Version: version}, &mcp.ServerOptions{
		Instructions: instructions,
		// The selected vault lives in the session: the sessionless protocol (2026-07-28 and later) would
		// give every request a new one, so the server speaks the versions that have sessions.
		SupportedProtocolVersions: []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"},
		InitializedHandler: func(_ context.Context, req *mcp.InitializedRequest) {
			s.session(req.Session)
			s.notifySessions()
		},
	})
	s.registerVaultTools()
	s.registerReadTools()
	if !opts.ReadOnly {
		s.registerWriteTools()
	}
	go s.janitor()
	return s
}

// session returns the state of an MCP session, creating it on first sight.
func (s *Server) session(ss *mcp.ServerSession) *session {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st, ok := s.sessions[ss]; ok {
		return st
	}
	id := ss.ID()
	if id == "" { // a transport with no session id (a pipe)
		s.nextMemory++
		id = "local-" + strconv.Itoa(s.nextMemory)
	}
	st := &session{id: id}
	s.sessions[ss] = st
	return st
}

// ReadOnly reports whether the tools that change files are left out.
func (s *Server) ReadOnly() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readOnly
}

// SetReadOnly turns the tools that change files off or on; the sessions that are open are told
// that the list of tools changed (notifications/tools/list_changed).
func (s *Server) SetReadOnly(ro bool) {
	s.mu.Lock()
	if s.readOnly == ro || s.closed {
		s.mu.Unlock()
		return
	}
	s.readOnly = ro
	s.mu.Unlock()
	if ro {
		s.srv.RemoveTools(writeToolNames...)
	} else {
		s.registerWriteTools()
	}
}

// SessionCount is the number of MCP sessions that are open.
func (s *Server) SessionCount() int {
	n := 0
	for range s.srv.Sessions() {
		n++
	}
	return n
}

// Refresh drops the selection of the sessions whose vault is no longer allowed (the user changed the
// list), releasing the vault.
func (s *Server) Refresh(ctx context.Context) {
	s.mu.Lock()
	sessions := make([]*session, 0, len(s.sessions))
	for _, st := range s.sessions {
		sessions = append(sessions, st)
	}
	s.mu.Unlock()
	for _, st := range sessions {
		id := st.selected()
		if id == "" {
			continue
		}
		if _, err := s.opts.Core.Vault(ctx, id); err != nil && CodeOf(err) == CodeVaultNotAllowed {
			st.mu.Lock()
			if st.vaultID == id {
				st.vaultID = ""
			}
			st.mu.Unlock()
			s.opts.Core.ReleaseVault(st.owner(), id)
		}
	}
}

// janitor releases the vaults of the sessions that ended (the client closed it, it timed out, the
// connection broke): the SDK has no hook for it, so the live sessions are compared with the known ones.
func (s *Server) janitor() {
	defer close(s.done)
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-s.stop:
			return
		case <-t.C:
			s.sweep()
			s.notifySessions()
		}
	}
}

func (s *Server) sweep() {
	live := map[*mcp.ServerSession]bool{}
	for ss := range s.srv.Sessions() {
		live[ss] = true
	}
	var gone []*session
	s.mu.Lock()
	for ss, st := range s.sessions {
		if !live[ss] {
			delete(s.sessions, ss)
			gone = append(gone, st)
		}
	}
	s.mu.Unlock()
	for _, st := range gone {
		s.release(st)
	}
}

func (s *Server) release(st *session) {
	st.mu.Lock()
	id := st.vaultID
	st.vaultID = ""
	st.dead = true // an open_vault still running gives its vault back (see open_vault)
	st.mu.Unlock()
	if id != "" {
		s.opts.Core.ReleaseVault(st.owner(), id)
	}
	s.opts.Logger.Debug().Str("session", st.id).Msg("mcp session ended")
}

func (s *Server) notifySessions() {
	if s.opts.OnSessions == nil {
		return
	}
	n := s.SessionCount()
	s.mu.Lock()
	changed := n != s.lastCount
	s.lastCount = n
	s.mu.Unlock()
	if changed {
		s.opts.OnSessions(n)
	}
}

// Close ends every session and releases the vaults they hold.
func (s *Server) Close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	s.mu.Unlock()
	close(s.stop)
	<-s.done
	s.mu.Lock()
	all := make([]*session, 0, len(s.sessions))
	for _, st := range s.sessions {
		all = append(all, st)
	}
	s.sessions = map[*mcp.ServerSession]*session{}
	s.mu.Unlock()
	// The vaults go first: ServerSession.Close waits for the calls in flight, which can take as long
	// as a tool call, and the quit must not wait for them to give the vaults back.
	for _, st := range all {
		s.release(st)
	}
	var wg sync.WaitGroup
	for ss := range s.srv.Sessions() {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = ss.Close()
		}()
	}
	wg.Wait()
}

// Connect connects an in-process transport (the tests, or a client in the same process).
func (s *Server) Connect(ctx context.Context, t mcp.Transport) (*mcp.ServerSession, error) {
	ss, err := s.srv.Connect(ctx, t, nil)
	if err == nil {
		s.session(ss)
	}
	return ss, err
}

// Handler is the HTTP handler of the server, to serve at /mcp on a listener bound to the loopback:
// Streamable HTTP with a session per client. Before the protocol sees a request, the guard refuses
// the ones a web page can make (an Origin header, or a Host that is not the loopback, as a DNS
// rebinding attack sends); the SDK refuses the Host too, and cross-origin requests as a second line.
func (s *Server) Handler() http.Handler {
	h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s.srv }, &mcp.StreamableHTTPOptions{
		MaxRequestBodyBytes: MaxRequestBytes,
		SessionTimeout:      2 * time.Hour,
	})
	protected := http.NewCrossOriginProtection().Handler(h)
	mux := http.NewServeMux()
	mux.Handle("/mcp", guard(protected))
	return mux
}

func guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "" {
			http.Error(w, "forbidden: requests from a web page are not accepted", http.StatusForbidden)
			return
		}
		if !loopbackHost(r.Host) {
			http.Error(w, "forbidden: the Host must be the loopback address", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// loopbackHost reports whether a Host header (with or without a port) names the loopback: localhost, 127.x.x.x or ::1.
func loopbackHost(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = trimBrackets(host)
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func trimBrackets(h string) string {
	if len(h) >= 2 && h[0] == '[' && h[len(h)-1] == ']' {
		return h[1 : len(h)-1]
	}
	return h
}

// call is the context of one tool call.
type call struct {
	s     *Server
	sess  *session
	vault string // the vault the call worked on, for the log
}

// vaultFor returns the selected vault of the session after checking that it may still be used: allowed,
// open, not locked and, for a call that writes, not read-only.
func (c *call) vaultFor(ctx context.Context, write bool) (string, error) {
	id := c.sess.selected()
	if id == "" {
		return "", errorf(CodeNoVaultSelected, "no vault is selected: call list_vaults, then open_vault")
	}
	c.vault = id
	info, err := c.s.opts.Core.Vault(ctx, id)
	if err != nil {
		return "", err
	}
	switch {
	case info.Locked:
		return "", errorf(CodeVaultLocked, "the vault is locked: the user has to unlock it in the application")
	case !info.Open:
		return "", errorf(CodeVaultNotOpen, "the vault was closed: call open_vault again")
	}
	// A forced close (the user unlinked the vault, a share ended) forgets the owners, and the user may
	// have opened the vault again: take a place among its owners again, or the user closing it later
	// would not know that this session still works on it. Cheap when the session already is one.
	if _, err := c.s.opts.Core.OpenVault(ctx, c.sess.owner(), id); err != nil {
		return "", err
	}
	if write {
		if c.s.ReadOnly() {
			return "", errorf(CodeReadOnly, "the server is read-only: the user turned the writing tools off")
		}
		if info.ReadOnly {
			return "", errorf(CodeReadOnly, "this vault is read-only for the user (shared as a viewer)")
		}
	}
	return id, nil
}

// register adds a tool whose arguments are the fields of In. fn returns what the agent receives (any
// value that marshals to a JSON object) or an error; the call is timed and logged without its contents.
func register[In any](s *Server, name, title, description string, readOnly bool, fn func(ctx context.Context, c *call, in In) (any, error)) {
	closedWorld := false
	ann := &mcp.ToolAnnotations{Title: title, ReadOnlyHint: readOnly, OpenWorldHint: &closedWorld}
	if !readOnly && name != "delete" {
		notDestructive := false
		ann.DestructiveHint = &notDestructive
	}
	mcp.AddTool(s.srv, &mcp.Tool{Name: name, Description: description, Annotations: ann},
		func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
			start := time.Now()
			ctx, cancel := context.WithTimeout(ctx, ToolTimeout)
			defer cancel()
			c := &call{s: s, sess: s.session(req.Session)}
			out, err := fn(ctx, c, in)
			s.logCall(name, c, err, time.Since(start))
			if err != nil {
				return nil, nil, asToolError(err)
			}
			return nil, out, nil
		})
}

// logCall writes one line per call: the tool, the vault, the outcome and the time. Never a path or a content.
func (s *Server) logCall(tool string, c *call, err error, d time.Duration) {
	outcome := "ok"
	if err != nil {
		outcome = CodeOf(err)
	}
	ev := s.opts.Logger.Info()
	if err != nil {
		ev = s.opts.Logger.Warn()
	}
	ev.Str("tool", tool).Str("vault", c.vault).Str("session", c.sess.id).Str("outcome", outcome).Dur("took", d).Msg("mcp tool call")
}
