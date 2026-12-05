//go:build !js

package app

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rs/zerolog"

	"clarae/apps/desktop/internal/mcpserver"
	"clarae/apps/desktop/internal/store"
	syncpkg "clarae/apps/desktop/internal/sync"
)

func storeOpenSync(ctx context.Context, path string) (*sql.DB, error) {
	return store.Open(ctx, path, store.KindSync)
}

// mcpHarness is an app with one open vault, the events it sends recorded, and the trash of the vault.
type mcpHarness struct {
	a    *App
	info VaultInfo
	root string

	mu     sync.Mutex
	events []mcpRecordedEvent
}

type mcpRecordedEvent struct {
	name    string
	payload any
}

func newMCPHarness(t *testing.T) *mcpHarness {
	t.Helper()
	a, info, root := newTestApp(t)
	a.opts.OfficeBlank = fakeOfficeBlank
	a.mcp.ready.Store(true) // the window is there (DomReady): mcp:status is sent
	h := &mcpHarness{a: a, info: info, root: root}
	a.setEmitter(func(name string, payload any) {
		h.mu.Lock()
		h.events = append(h.events, mcpRecordedEvent{name, payload})
		h.mu.Unlock()
	})
	t.Cleanup(a.shutdownMCP)
	settings, _ := NewSettingsAPI(a).Get()
	settings.TrashMode = "vault" // never the real trash of the machine running the tests
	if err := NewSettingsAPI(a).Set(settings); err != nil {
		t.Fatal(err)
	}
	return h
}

func (h *mcpHarness) eventsNamed(name string) []any {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []any
	for _, e := range h.events {
		if e.name == name {
			out = append(out, e.payload)
		}
	}
	return out
}

// allow puts vault paths in the list of the MCP settings, without starting the server.
func (h *mcpHarness) allow(t *testing.T, enabled bool, port int, paths ...string) {
	t.Helper()
	settings, _ := NewSettingsAPI(h.a).Get()
	settings.MCP = &MCPSettings{Enabled: enabled, Port: port, Vaults: paths}
	if err := NewSettingsAPI(h.a).Set(settings); err != nil {
		t.Fatal(err)
	}
}

func mcpFreePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	return ln.Addr().(*net.TCPAddr).Port
}

// agent is an MCP client connected in memory to a server over the real core.
type agent struct {
	t   *testing.T
	cs  *mcp.ClientSession
	srv *mcpserver.Server
}

func (h *mcpHarness) connect(t *testing.T, readOnly bool) *agent {
	t.Helper()
	srv := mcpserver.New(mcpserver.Options{Core: mcpCore{h.a}, Logger: zerolog.Nop(), ReadOnly: readOnly})
	t.Cleanup(srv.Close)
	return connectAgent(t, srv)
}

func connectAgent(t *testing.T, srv *mcpserver.Server) *agent {
	t.Helper()
	ct, st := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(context.Background(), st); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "agent", Version: "1"}, nil).Connect(context.Background(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return &agent{t: t, cs: cs, srv: srv}
}

func (g *agent) call(name string, args map[string]any) (map[string]any, string) {
	g.t.Helper()
	res, err := g.cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		g.t.Fatalf("%s: %v", name, err)
	}
	text := res.Content[0].(*mcp.TextContent).Text
	if res.IsError {
		return nil, text
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		g.t.Fatalf("%s: %q", name, text)
	}
	return out, ""
}

func (g *agent) ok(name string, args map[string]any) map[string]any {
	g.t.Helper()
	out, e := g.call(name, args)
	if e != "" {
		g.t.Fatalf("%s %v: %s", name, args, e)
	}
	return out
}

func (g *agent) fails(name string, args map[string]any, code string) {
	g.t.Helper()
	out, e := g.call(name, args)
	if e == "" || !strings.HasPrefix(e, code+":") {
		g.t.Fatalf("%s %v = %v, %q; want error %s", name, args, out, e, code)
	}
}

func mcpRead(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func mcpExists(root, rel string) bool {
	_, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
	return err == nil
}

// --- settings -----------------------------------------------------------------

func TestMCPSettingsAreValidatedAndKept(t *testing.T) {
	a, _, _ := newTestApp(t)
	t.Cleanup(a.shutdownMCP)
	api := NewSettingsAPI(a)
	if got, _ := api.Get(); got.MCP == nil || got.MCP.Enabled || got.MCP.Port != 2309 || got.MCP.Vaults == nil || len(got.MCP.Vaults) != 0 {
		t.Fatalf("defaults = %+v", got.MCP)
	}
	abs := filepath.Join(t.TempDir(), "v")
	for name, m := range map[string]MCPSettings{
		"port 80":        {Port: 80},
		"port 1023":      {Port: 1023},
		"port 65536":     {Port: 65536},
		"negative port":  {Port: -5},
		"relative path":  {Port: 3000, Vaults: []string{"vault"}},
		"empty path":     {Port: 3000, Vaults: []string{""}},
		"dotted relpath": {Port: 3000, Vaults: []string{"../v"}},
	} {
		s, _ := api.Get()
		s.MCP = &m
		err := api.Set(s)
		if c := codeOf(err); c != ErrCodeMCPInvalidPort && c != ErrCodeMCPInvalidVault {
			t.Errorf("%s: Set = %v", name, err)
		}
	}
	// Port 0 is the default; paths are cleaned and not repeated.
	s, _ := api.Get()
	s.MCP = &MCPSettings{Port: 0, Vaults: []string{abs + "/", abs, filepath.Join(abs, "x", "..")}}
	if err := api.Set(s); err != nil {
		t.Fatal(err)
	}
	got, _ := api.Get()
	if got.MCP.Port != 2309 || len(got.MCP.Vaults) != 1 || got.MCP.Vaults[0] != abs {
		t.Fatalf("saved = %+v", got.MCP)
	}
	// A caller that does not know the MCP settings does not wipe them.
	got.MCP = nil
	got.Theme = "dark"
	if err := api.Set(got); err != nil {
		t.Fatal(err)
	}
	if after, _ := api.Get(); after.Theme != "dark" || after.MCP == nil || len(after.MCP.Vaults) != 1 {
		t.Fatalf("after a Set without MCP: %+v", after)
	}
	// And a refused Set changes nothing, nor starts anything.
	if st, _ := NewMCPAPI(a).Status(); st.Running {
		t.Fatalf("status = %+v", st)
	}
}

// --- listener ------------------------------------------------------------------

func mcpDial(port int) bool {
	c, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 500*time.Millisecond)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

func mcpPost(t *testing.T, port int, mutate func(*http.Request)) int {
	t.Helper()
	body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`
	req, _ := http.NewRequest(http.MethodPost, "http://127.0.0.1:"+strconv.Itoa(port)+"/mcp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if mutate != nil {
		mutate(req)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	_, _ = io.Copy(io.Discard, res.Body)
	return res.StatusCode
}

func TestMCPListenerFollowsTheSettings(t *testing.T) {
	h := newMCPHarness(t)
	api := NewMCPAPI(h.a)
	status := func() MCPStatus { st, err := api.Status(); mcpMust(t, err); return st }
	port := mcpFreePort(t)

	// Off by default: no listener, no error.
	if st := status(); st.Running || st.Error != "" || st.URL != "" {
		t.Fatalf("initial status = %+v", st)
	}
	h.allow(t, true, port, h.root)
	st := status()
	want := "http://127.0.0.1:" + strconv.Itoa(port) + "/mcp"
	if !st.Running || st.Port != port || st.URL != want || st.Error != "" {
		t.Fatalf("status = %+v, want running on %s", st, want)
	}
	if !mcpDial(port) {
		t.Fatal("nothing listens")
	}
	// Bound to the loopback and nothing else.
	if ln := listenersOnOtherAddresses(port); len(ln) != 0 {
		t.Fatalf("the server answers on %v", ln)
	}
	// What a web page can send is refused, what an agent sends is not.
	if c := mcpPost(t, port, nil); c != http.StatusOK {
		t.Fatalf("plain request: %d", c)
	}
	if c := mcpPost(t, port, func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") }); c != http.StatusForbidden {
		t.Fatalf("request with an Origin: %d", c)
	}
	if c := mcpPost(t, port, func(r *http.Request) { r.Host = "evil.example:" + strconv.Itoa(port) }); c != http.StatusForbidden {
		t.Fatalf("request with a foreign Host: %d", c)
	}
	// The change reached the UI.
	var last MCPStatus
	for _, p := range h.eventsNamed("mcp:status") {
		last = p.(MCPStatus)
	}
	if !last.Running || last.Port != port {
		t.Fatalf("last mcp:status = %+v", last)
	}

	// A change of port restarts the listener.
	port2 := mcpFreePort(t)
	h.allow(t, true, port2, h.root)
	if st := status(); !st.Running || st.Port != port2 {
		t.Fatalf("after the change: %+v", st)
	}
	if mcpDial(port) || !mcpDial(port2) {
		t.Fatalf("old port open: %v, new port open: %v", mcpDial(port), mcpDial(port2))
	}

	// A taken port is a state, not a failure.
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	mcpMust(t, err)
	defer func() { _ = taken.Close() }()
	busy := taken.Addr().(*net.TCPAddr).Port
	h.allow(t, true, busy, h.root)
	if st := status(); st.Running || st.Error != ErrCodeMCPPortInUse || st.Port != busy || st.URL != "" {
		t.Fatalf("busy port: %+v", st)
	}
	if mcpDial(port2) {
		t.Fatal("the previous listener stayed open")
	}
	// Saved again once the port is free, it starts.
	_ = taken.Close()
	h.allow(t, true, busy, h.root)
	if st := status(); !st.Running || st.Error != "" {
		t.Fatalf("after the port was freed: %+v", st)
	}

	// The profile turns the function off: the server stops, with its reason; on again, it comes back.
	refreshWith(t, h.a, map[string]any{"features": map[string]any{"mcp_server": false}})
	if st := status(); st.Running || st.Error != ErrCodeMCPDisabled || mcpDial(busy) {
		t.Fatalf("profile off: %+v, open: %v", st, mcpDial(busy))
	}
	refreshWith(t, h.a, map[string]any{"features": map[string]any{"mcp_server": true}})
	if st := status(); !st.Running || !mcpDial(busy) {
		t.Fatalf("profile on again: %+v", st)
	}

	// Turned off by the user: no listener.
	h.allow(t, false, busy, h.root)
	if st := status(); st.Running || st.Error != "" || mcpDial(busy) {
		t.Fatalf("disabled: %+v", st)
	}

	// Shutdown stops it for good, even if the settings still say on.
	h.allow(t, true, busy, h.root)
	if !mcpDial(busy) {
		t.Fatal("did not start again")
	}
	h.a.shutdownMCP()
	if mcpDial(busy) {
		t.Fatal("still listening after Shutdown")
	}
	h.a.applyMCP()
	if mcpDial(busy) {
		t.Fatal("restarted after Shutdown")
	}
}

func mcpMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// listenersOnOtherAddresses dials the port on the non-loopback addresses of this machine.
func listenersOnOtherAddresses(port int) []string {
	var open []string
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		ip, _, err := net.ParseCIDR(a.String())
		if err != nil || ip.IsLoopback() || ip.To4() == nil {
			continue
		}
		c, err := net.DialTimeout("tcp", net.JoinHostPort(ip.String(), strconv.Itoa(port)), 300*time.Millisecond)
		if err == nil {
			_ = c.Close()
			open = append(open, ip.String())
		}
	}
	return open
}

// The sessions of a stopped server let go of their vaults, and the server stops within the watchdog of the quit.
func TestMCPStopReleasesTheVaultsOfItsSessions(t *testing.T) {
	h := newMCPHarness(t)
	port := mcpFreePort(t)
	h.allow(t, true, port, h.root)

	cl := mcp.NewClient(&mcp.Implementation{Name: "agent", Version: "1"}, nil)
	cs, err := cl.Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: "http://127.0.0.1:" + strconv.Itoa(port) + "/mcp"}, nil)
	mcpMust(t, err)
	defer func() { _ = cs.Close() }()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "open_vault", Arguments: map[string]any{"vault": h.info.ID}})
	if err != nil || res.IsError {
		t.Fatalf("open_vault over HTTP: %v %v", err, res)
	}
	if st, _ := NewMCPAPI(h.a).Status(); st.Sessions != 1 {
		t.Fatalf("sessions = %d", st.Sessions)
	}
	if o := h.a.ownersOf(h.info.ID); len(o) != 1 || !strings.HasPrefix(o[0], "mcp:") {
		t.Fatalf("owners = %v", o)
	}
	start := time.Now()
	h.allow(t, false, port, h.root)
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("stopping took %v", d)
	}
	if o := h.a.ownersOf(h.info.ID); len(o) != 0 {
		t.Fatalf("owners after the stop = %v", o)
	}
}

func TestMCPOpenDoesNotReorderTheRecentVaults(t *testing.T) {
	h := newMCPHarness(t)
	other := t.TempDir()
	if _, err := h.a.openVault(other); err != nil { // the user's vault, remembered now
		t.Fatal(err)
	}
	third := t.TempDir()
	if _, err := h.a.openVaultFor(third, "mcp:test"); err != nil {
		t.Fatal(err)
	}
	rs, err := h.a.recentVaults()
	mcpMust(t, err)
	for _, r := range rs {
		if filepath.Clean(r.Path) == filepath.Clean(third) {
			t.Fatalf("a vault opened by an agent is among the recent vaults: %v", rs)
		}
	}
	if _, err := h.a.releaseVault(vaultID(third), "mcp:test"); err != nil {
		t.Fatal(err)
	}
}

// --- tools over the real core ---------------------------------------------------------

func TestMCPToolsOnARealVault(t *testing.T) {
	h := newMCPHarness(t)
	h.allow(t, false, 0, h.root)
	g := h.connect(t, false)

	vs := g.ok("list_vaults", nil)["vaults"].([]any)
	if len(vs) != 1 || vs[0].(map[string]any)["id"] != h.info.ID || vs[0].(map[string]any)["kind"] != "local" || vs[0].(map[string]any)["open"] != true {
		t.Fatalf("list_vaults = %v", vs)
	}
	g.ok("open_vault", map[string]any{"vault": h.info.Name})

	// Create: folders, notes, and one empty file of every type.
	g.ok("create_folder", map[string]any{"path": "Projects/Sub"})
	g.ok("create_file", map[string]any{"path": "Projects/Plan", "content": "# Plan\nsee [[Target]] and [[Other]]\nneedle\n"})
	g.ok("create_file", map[string]any{"path": "Target.md", "content": "target\n"})
	g.ok("create_file", map[string]any{"path": "Other.md", "content": "other\n"})
	for path, typ := range map[string]string{"Sketch": "drawing", "Board": "canvas", "Table": "base", "Kan": "kanban", "Book": "sheet", "Letter": "document", "Deck": "presentation", "Plan2d": "cad"} {
		out := g.ok("create_file", map[string]any{"path": path, "type": typ})
		if out["hash"] == "" || out["size"] == nil {
			t.Fatalf("create_file %s = %v", typ, out)
		}
	}
	for rel, magic := range map[string]string{"Book.xlsx": "PK", "Letter.docx": "PK", "Deck.pptx": "PK"} {
		if !strings.HasPrefix(mcpRead(t, h.root, rel), magic) {
			t.Errorf("%s is not a ZIP package", rel)
		}
	}
	var scene map[string]any
	if json.Unmarshal([]byte(mcpRead(t, h.root, "Sketch.excalidraw")), &scene) != nil || scene["type"] != "excalidraw" {
		t.Fatal("the empty drawing is not an Excalidraw file")
	}
	if mcpRead(t, h.root, "Board.canvas") != "{\n\t\"nodes\": [],\n\t\"edges\": []\n}" {
		t.Fatalf("canvas = %q", mcpRead(t, h.root, "Board.canvas"))
	}
	for _, rel := range []string{"Table.base", "Kan.base", "Plan2d.dxf"} {
		if strings.TrimSpace(mcpRead(t, h.root, rel)) == "" {
			t.Errorf("%s is empty", rel)
		}
	}
	if !strings.Contains(mcpRead(t, h.root, "Kan.base"), "kanban") && !strings.Contains(mcpRead(t, h.root, "Kan.base"), "board") {
		t.Logf("kanban base: %s", mcpRead(t, h.root, "Kan.base"))
	}
	g.fails("create_file", map[string]any{"path": "Target.md"}, "exists")
	if mcpRead(t, h.root, "Target.md") != "target\n" {
		t.Fatal("create_file overwrote")
	}

	// Read the xlsx back as bytes, and a note with its hash.
	x := g.ok("read_file", map[string]any{"path": "Book.xlsx"})
	if b, _ := base64.StdEncoding.DecodeString(x["contentBase64"].(string)); !strings.HasPrefix(string(b), "PK") || x["kind"] != "sheet" {
		t.Fatalf("xlsx = %v", x["kind"])
	}
	note := g.ok("read_file", map[string]any{"path": "Projects/Plan.md"})
	if note["encoding"] != "text" || !strings.Contains(note["content"].(string), "[[Target]]") {
		t.Fatalf("note = %v", note)
	}

	// Listings.
	files := g.ok("list_files", map[string]any{"kind": "note", "recursive": true})["files"].([]any)
	if len(files) != 3 {
		t.Fatalf("notes = %v", files)
	}
	if s := g.ok("list_files", map[string]any{"kind": "sheet"})["files"].([]any); len(s) != 1 {
		t.Fatalf("sheets = %v", s)
	}
	tree := g.ok("list_tree", nil)["folders"].([]any)
	if len(tree) != 2 || tree[0].(map[string]any)["path"] != "Projects" {
		t.Fatalf("tree = %v", tree)
	}
	if hits := g.ok("search", map[string]any{"query": "needle"})["hits"].([]any); len(hits) != 1 || hits[0].(map[string]any)["path"] != "Projects/Plan.md" {
		t.Fatalf("search = %v", hits)
	}
	links := g.ok("get_links", map[string]any{"path": "Projects/Plan.md"})
	if len(links["outgoing"].([]any)) != 2 {
		t.Fatalf("links = %v", links)
	}
	if bl := g.ok("get_links", map[string]any{"path": "Target.md"})["backlinks"].([]any); len(bl) != 1 {
		t.Fatalf("backlinks = %v", bl)
	}

	// write_file: a stale hash is a conflict and nothing is written; a change made meanwhile is kept.
	w := g.ok("write_file", map[string]any{"path": "Projects/Plan.md", "content": "# Plan\nsee [[Target]] and [[Other]]\nneedle v2\n", "expected_hash": note["hash"]})
	if !strings.Contains(mcpRead(t, h.root, "Projects/Plan.md"), "needle v2") {
		t.Fatal("write_file did not write")
	}
	g.fails("write_file", map[string]any{"path": "Projects/Plan.md", "content": "stale", "expected_hash": note["hash"]}, "conflict")
	if err := os.WriteFile(filepath.Join(h.root, "Projects", "Plan.md"), []byte("edited by the user\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	g.fails("write_file", map[string]any{"path": "Projects/Plan.md", "content": "agent", "expected_hash": w["hash"]}, "conflict")
	if mcpRead(t, h.root, "Projects/Plan.md") != "edited by the user\n" {
		t.Fatal("an edit of the user was overwritten")
	}
	// Put the links back for the rename below.
	cur := g.ok("read_file", map[string]any{"path": "Projects/Plan.md"})
	g.ok("write_file", map[string]any{"path": "Projects/Plan.md", "content": "# Plan\nsee [[Target]] and [[Other]]\n", "expected_hash": cur["hash"]})

	// rename: links in other notes follow, and the window is told.
	r := g.ok("rename", map[string]any{"path": "Target.md", "new_name": "Renamed"})
	if r["to"] != "Renamed.md" || r["linksUpdated"] != float64(1) || mcpExists(h.root, "Target.md") || !mcpExists(h.root, "Renamed.md") {
		t.Fatalf("rename = %v", r)
	}
	if got := mcpRead(t, h.root, "Projects/Plan.md"); !strings.Contains(got, "[[Renamed]]") || strings.Contains(got, "[[Target]]") || !strings.Contains(got, "[[Other]]") {
		t.Fatalf("links after the rename: %q", got)
	}
	renamed := h.eventsNamed("vault:paths-renamed")
	if len(renamed) != 1 || renamed[0].(PathsRenamedPayload) != (PathsRenamedPayload{VaultID: h.info.ID, From: "Target.md", To: "Renamed.md"}) {
		t.Fatalf("vault:paths-renamed = %v", renamed)
	}
	// ... unless the agent asks for no rewriting.
	g.ok("rename", map[string]any{"path": "Other.md", "new_name": "Other2.md", "update_links": false})
	if got := mcpRead(t, h.root, "Projects/Plan.md"); !strings.Contains(got, "[[Other]]") {
		t.Fatalf("update_links=false rewrote links: %q", got)
	}
	g.fails("rename", map[string]any{"path": "Renamed.md", "new_name": "Other2.md"}, "exists")
	g.fails("rename", map[string]any{"path": "Missing.md", "new_name": "x"}, "not-found")

	// move a folder: its files go with it, links follow.
	g.ok("create_file", map[string]any{"path": "Projects/Sub/Deep", "content": "[[Renamed]]\n"})
	m := g.ok("move", map[string]any{"path": "Projects", "to_folder": "Archive/2026"})
	if m["to"] != "Archive/2026/Projects" || mcpExists(h.root, "Projects") || !mcpExists(h.root, "Archive/2026/Projects/Sub/Deep.md") {
		t.Fatalf("move = %v", m)
	}
	if got := h.eventsNamed("vault:paths-renamed"); len(got) != 3 || got[2].(PathsRenamedPayload).To != "Archive/2026/Projects" {
		t.Fatalf("events after move = %v", got)
	}
	if bl := g.ok("get_links", map[string]any{"path": "Renamed.md"})["backlinks"].([]any); len(bl) != 2 {
		t.Fatalf("backlinks after the move = %v", bl)
	}

	// delete: the trash of the vault, never for good.
	d := g.ok("delete", map[string]any{"path": "Renamed.md"})
	if mcpExists(h.root, "Renamed.md") || d["trashedTo"] == nil || !mcpExists(h.root, d["trashedTo"].(string)) {
		t.Fatalf("delete = %v", d)
	}
	removed := h.eventsNamed("vault:path-removed")
	if len(removed) != 1 || removed[0].(PathRemovedPayload) != (PathRemovedPayload{VaultID: h.info.ID, Path: "Renamed.md"}) {
		t.Fatalf("vault:path-removed = %v", removed)
	}
	g.ok("delete", map[string]any{"path": "Archive"})
	if mcpExists(h.root, "Archive") || !mcpExists(h.root, ".trash/Archive/2026/Projects/Sub/Deep.md") {
		t.Fatal("a folder was not trashed whole")
	}
	g.fails("delete", map[string]any{"path": "Renamed.md"}, "not-found")

	// The folders of the application are neither listed nor writable, though they are on the disk.
	if !mcpExists(h.root, ".trash") || !mcpExists(h.root, ".clarae") {
		t.Fatal("the test needs .trash and .clarae on the disk")
	}
	for _, tool := range []string{"list_files", "list_tree"} {
		args := map[string]any{}
		if tool == "list_files" {
			args["recursive"] = true
		}
		out := g.ok(tool, args)
		for _, key := range []string{"files", "folders"} {
			list, _ := out[key].([]any)
			for _, e := range list {
				if strings.HasPrefix(e.(map[string]any)["path"].(string), ".") {
					t.Fatalf("%s shows %v", tool, e)
				}
			}
		}
	}
	g.fails("create_file", map[string]any{"path": ".clarae/editor.json", "content": "{}"}, "invalid-path")
	g.fails("create_file", map[string]any{"path": ".trash/x.md"}, "invalid-path")
	g.fails("read_file", map[string]any{"path": "../outside.md"}, "invalid-path")
	g.fails("delete", map[string]any{"path": ".trash/Archive"}, "invalid-path")
}

func TestMCPRefusesASymlinkOutOfTheVault(t *testing.T) {
	h := newMCPHarness(t)
	h.allow(t, false, 0, h.root)
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.md"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(h.root, "link")); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
	g := h.connect(t, false)
	g.ok("open_vault", map[string]any{"vault": h.info.ID})
	g.fails("read_file", map[string]any{"path": "link/secret.md"}, "invalid-path")
	g.fails("create_file", map[string]any{"path": "link/new.md"}, "invalid-path")
	g.fails("stat", map[string]any{"path": "link/secret.md"}, "invalid-path")
	g.fails("rename", map[string]any{"path": "link/secret.md", "new_name": "x"}, "invalid-path")
	if mcpExists(outside, "new.md") {
		t.Fatal("a file was created outside the vault")
	}
}

func TestMCPReadOnlySetting(t *testing.T) {
	h := newMCPHarness(t)
	h.allow(t, false, 0, h.root)
	g := h.connect(t, true)
	names := []string{}
	res, err := g.cs.ListTools(context.Background(), nil)
	mcpMust(t, err)
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
	}
	for _, n := range names {
		switch n {
		case "create_folder", "create_file", "write_file", "rename", "move", "delete":
			t.Fatalf("read-only server offers %s", n)
		}
	}
	g.ok("open_vault", map[string]any{"vault": h.info.ID})
	g.ok("list_files", nil)
}

func TestMCPVaultsOfAnotherKind(t *testing.T) {
	h := newMCPHarness(t)
	ctx := context.Background()

	// A mount shared as a viewer.
	mount := filepath.Join(h.a.mountsDir(), "share-1")
	mcpMust(t, os.MkdirAll(mount, 0o755))
	mcpMust(t, os.WriteFile(filepath.Join(mount, "doc.md"), []byte("shared text"), 0o644))
	mm := syncpkg.MountMeta{ShareID: "share-1", CloudVaultID: "cloud-1", Scope: "share:share-1", Permission: syncpkg.PermViewer, Name: "Team docs", OwnerName: "ada", ResourceType: "folder"}
	mcpMust(t, syncpkg.PrepareMount(ctx, mount, mm, syncpkg.SessionInfo{ServerURL: "http://cloud.test"}))

	// A private vault, locked: its link says so even before it is opened.
	secret := filepath.Join(t.TempDir(), "secret")
	mcpMust(t, os.MkdirAll(filepath.Join(secret, ".clarae"), 0o755))
	const cloud = "00000000-0000-7000-8000-0000000000bb"
	mcpLinkAs(t, secret, cloud, "private")

	// A vault the user did not allow, though the window has it open.
	h.allow(t, false, 0, h.root, mount, secret)
	g := h.connect(t, false)

	byName := map[string]map[string]any{}
	for _, v := range g.ok("list_vaults", nil)["vaults"].([]any) {
		byName[v.(map[string]any)["name"].(string)] = v.(map[string]any)
	}
	if len(byName) != 3 {
		t.Fatalf("vaults = %v", byName)
	}
	if v := byName["Team docs"]; v["kind"] != "shared" || v["readOnly"] != true || v["open"] != false {
		t.Fatalf("mount = %v", v)
	}
	if v := byName["secret"]; v["kind"] != "private" || v["locked"] != true || v["open"] != false {
		t.Fatalf("private = %v", v)
	}

	// The viewer reads and may not write.
	g.ok("open_vault", map[string]any{"vault": "Team docs"})
	if g.ok("read_file", map[string]any{"path": "doc.md"})["content"] != "shared text" {
		t.Fatal("a viewer cannot read")
	}
	g.fails("create_file", map[string]any{"path": "n.md"}, "read-only")
	g.fails("write_file", map[string]any{"path": "doc.md", "content": "x", "expected_hash": "h"}, "read-only")
	g.fails("create_folder", map[string]any{"path": "f"}, "read-only")
	g.fails("delete", map[string]any{"path": "doc.md"}, "read-only")
	g.fails("rename", map[string]any{"path": "doc.md", "new_name": "d2"}, "read-only")
	if mcpRead(t, mount, "doc.md") != "shared text" || mcpExists(mount, "n.md") {
		t.Fatal("a viewer's vault was written")
	}
	if v := g.ok("current_vault", nil); v["readOnly"] != true || v["kind"] != "shared" || v["open"] != true {
		t.Fatalf("current_vault = %v", v)
	}

	// The locked vault does not open, and is not left open.
	g.fails("open_vault", map[string]any{"vault": "secret"}, "vault-locked")
	if _, err := h.a.vault(vaultID(secret)); err == nil {
		t.Fatal("a locked private vault was opened")
	}
	// Unlocked, it opens; locked again, its calls are refused.
	mat, err := h.a.crypto.NewMaterial("correct horse battery staple")
	mcpMust(t, err)
	mcpMust(t, h.a.crypto.Adopt(cloud, mat))
	g.ok("open_vault", map[string]any{"vault": "secret"})
	g.ok("list_files", nil)
	mcpMust(t, h.a.crypto.Lock(cloud))
	g.fails("list_files", nil, "vault-locked")
	g.fails("create_file", map[string]any{"path": "x.md"}, "vault-locked")

	// A vault that is not in the list is not there, whatever the window has open.
	g.fails("open_vault", map[string]any{"vault": h.info.ID + "x"}, "vault-not-found")
	h.allow(t, false, 0, mount) // h.root and secret leave the list
	g.fails("list_files", nil, "vault-not-allowed")
	g.srv.Refresh(ctx)
	g.fails("list_files", nil, "no-vault-selected")
	// Switching to another vault let go of the mount, which nobody else used: it closed with its owner.
	if _, err := h.a.vault(vaultID(mount)); err == nil {
		t.Fatal("a vault nobody uses any more stayed open")
	}
	g.fails("open_vault", map[string]any{"vault": "Alpha"}, "vault-not-found")
}

// Moving a folder into itself fails and loses nothing.
func TestMCPMoveIntoItselfLosesNothing(t *testing.T) {
	h := newMCPHarness(t)
	h.allow(t, false, 0, h.root)
	g := h.connect(t, false)
	g.ok("open_vault", map[string]any{"vault": h.info.ID})
	g.ok("create_file", map[string]any{"path": "A/B/n.md", "content": "x"})
	if _, e := g.call("move", map[string]any{"path": "A", "to_folder": "A/B"}); e == "" {
		t.Fatal("a folder moved into itself")
	}
	if mcpRead(t, h.root, "A/B/n.md") != "x" {
		t.Fatal("the file is gone")
	}
}

// An allowed folder that is gone is not recreated by open_vault.
func TestMCPDoesNotMakeVaultsAppear(t *testing.T) {
	h := newMCPHarness(t)
	gone := filepath.Join(t.TempDir(), "gone")
	h.allow(t, false, 0, h.root, gone)
	g := h.connect(t, false)
	if vs := g.ok("list_vaults", nil)["vaults"].([]any); len(vs) != 1 {
		t.Fatalf("vaults = %v", vs)
	}
	g.fails("open_vault", map[string]any{"vault": vaultID(gone)}, "vault-not-found")
	if _, err := os.Stat(gone); err == nil {
		t.Fatal("open_vault created the folder")
	}
}

func mcpLinkAs(t *testing.T, root, cloud, kind string) {
	t.Helper()
	ctx := context.Background()
	sdb, err := storeOpenSync(ctx, filepath.Join(root, ".clarae", "sync.db"))
	mcpMust(t, err)
	defer func() { _ = sdb.Close() }()
	db := syncpkg.NewDB(sdb)
	for k, v := range map[string]string{syncpkg.MetaCloudVault: cloud, syncpkg.MetaKind: kind} {
		mcpMust(t, db.SetMeta(ctx, k, v))
	}
}

// fakeOfficeBlank stands in for office/blank.Blank, which this package may not import (ADR-0074 §6;
// the desktop passes the real one in Options.OfficeBlank): a ZIP package for the three OOXML kinds,
// a minimal DXF for the drawing.
func fakeOfficeBlank(kind string) ([]byte, string, error) {
	ext := map[string]string{"sheet": ".xlsx", "textdoc": ".docx", "deck": ".pptx", "cad": ".dxf"}[kind]
	switch ext {
	case "":
		return nil, "", fmt.Errorf("unknown kind %q", kind)
	case ".dxf":
		return []byte("0\nSECTION\n2\nENTITIES\n0\nENDSEC\n0\nEOF\n"), ext, nil
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("[Content_Types].xml")
	if err != nil {
		return nil, "", err
	}
	if _, err := w.Write([]byte("<Types/>")); err != nil {
		return nil, "", err
	}
	if err := zw.Close(); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), ext, nil
}
