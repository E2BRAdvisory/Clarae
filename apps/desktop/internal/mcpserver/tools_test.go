//go:build !js

package mcpserver

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rs/zerolog"
)

var (
	vaultA = VaultInfo{ID: "aaaa", Name: "Alpha", Kind: VaultLocal}
	vaultB = VaultInfo{ID: "bbbb", Name: "Beta", Kind: VaultShared}
)

func newTestServer(t *testing.T, core Core, readOnly bool) *Server {
	t.Helper()
	s := New(Options{Core: core, Logger: zerolog.Nop(), ReadOnly: readOnly})
	t.Cleanup(s.Close)
	return s
}

type client struct {
	cs      *mcp.ClientSession
	t       *testing.T
	changed atomic.Int32 // notifications/tools/list_changed received
}

func connect(t *testing.T, s *Server) *client {
	t.Helper()
	c := &client{t: t}
	ct, st := mcp.NewInMemoryTransports()
	if _, err := s.Connect(context.Background(), st); err != nil {
		t.Fatal(err)
	}
	cl := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, &mcp.ClientOptions{
		ToolListChangedHandler: func(context.Context, *mcp.ToolListChangedRequest) { c.changed.Add(1) },
	})
	cs, err := cl.Connect(context.Background(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	c.cs = cs
	t.Cleanup(func() { _ = cs.Close() })
	return c
}

// call runs a tool; a tool error comes back as its text, a result as the decoded JSON object.
func (c *client) call(name string, args map[string]any) (map[string]any, string) {
	c.t.Helper()
	res, err := c.cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		c.t.Fatalf("%s: protocol error: %v", name, err)
	}
	text := ""
	if len(res.Content) > 0 {
		if tc, ok := res.Content[0].(*mcp.TextContent); ok {
			text = tc.Text
		}
	}
	if res.IsError {
		return nil, text
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		c.t.Fatalf("%s: result is not a JSON object: %q", name, text)
	}
	return out, ""
}

func (c *client) ok(name string, args map[string]any) map[string]any {
	c.t.Helper()
	out, errText := c.call(name, args)
	if errText != "" {
		c.t.Fatalf("%s: %s", name, errText)
	}
	return out
}

func (c *client) fails(name string, args map[string]any, code string) {
	c.t.Helper()
	out, errText := c.call(name, args)
	if errText == "" {
		c.t.Fatalf("%s %v succeeded with %v, want %s", name, args, out, code)
	}
	if !strings.HasPrefix(errText, code+":") {
		c.t.Fatalf("%s %v: error %q, want code %s", name, args, errText, code)
	}
}

func (c *client) toolNames() []string {
	c.t.Helper()
	res, err := c.cs.ListTools(context.Background(), nil)
	if err != nil {
		c.t.Fatal(err)
	}
	var names []string
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
	}
	return names
}

func has(names []string, want ...string) bool {
	for _, w := range want {
		found := false
		for _, n := range names {
			found = found || n == w
		}
		if !found {
			return false
		}
	}
	return true
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for range 200 {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestVaultsAndSelection(t *testing.T) {
	core := newFake(vaultA, vaultB)
	c := connect(t, newTestServer(t, core, false))
	c.fails("list_tree", nil, CodeNoVaultSelected)
	c.fails("read_file", map[string]any{"path": "a.md"}, CodeNoVaultSelected)
	c.fails("current_vault", nil, CodeNoVaultSelected)

	out := c.ok("list_vaults", nil)
	if vs := out["vaults"].([]any); len(vs) != 2 {
		t.Fatalf("list_vaults = %v", out)
	}
	c.fails("open_vault", map[string]any{"vault": "Gamma"}, CodeVaultNotFound)
	c.fails("open_vault", map[string]any{"vault": ""}, CodeInvalid)

	got := c.ok("open_vault", map[string]any{"vault": "alpha"}) // the name, any case
	if got["id"] != "aaaa" || got["selected"] != true {
		t.Fatalf("open_vault = %v", got)
	}
	if cur := c.ok("current_vault", nil); cur["id"] != "aaaa" {
		t.Fatalf("current_vault = %v", cur)
	}
	if o := core.ownersOf("aaaa"); len(o) != 1 || !strings.HasPrefix(o[0], "mcp:") {
		t.Fatalf("owners = %v", o)
	}
	// Switching releases the previous vault.
	c.ok("open_vault", map[string]any{"vault": "bbbb"})
	if o := core.ownersOf("aaaa"); len(o) != 0 {
		t.Fatalf("alpha still owned after the switch: %v", o)
	}
	if o := core.ownersOf("bbbb"); len(o) != 1 {
		t.Fatalf("beta owners = %v", o)
	}
	if sel := c.ok("list_vaults", nil)["selected"]; sel != "bbbb" {
		t.Fatalf("selected = %v", sel)
	}
}

func TestAmbiguousNameNeedsTheID(t *testing.T) {
	core := newFake(VaultInfo{ID: "1111", Name: "Notes"}, VaultInfo{ID: "2222", Name: "notes"})
	c := connect(t, newTestServer(t, core, false))
	c.fails("open_vault", map[string]any{"vault": "NOTES"}, CodeInvalid)
	c.ok("open_vault", map[string]any{"vault": "2222"})
}

func TestEmptyListSaysWhy(t *testing.T) {
	c := connect(t, newTestServer(t, newFake(), false))
	out := c.ok("list_vaults", nil)
	if out["hint"] == nil || len(out["vaults"].([]any)) != 0 {
		t.Fatalf("empty list = %v", out)
	}
}

func TestTwoSessionsTwoVaults(t *testing.T) {
	core := newFake(vaultA, vaultB)
	core.put("aaaa", "only-in-a.md", "a")
	core.put("bbbb", "only-in-b.md", "b")
	s := newTestServer(t, core, false)
	c1, c2 := connect(t, s), connect(t, s)
	c1.ok("open_vault", map[string]any{"vault": "aaaa"})
	c2.ok("open_vault", map[string]any{"vault": "bbbb"})
	files := func(c *client) string {
		out := c.ok("list_files", nil)
		var names []string
		for _, f := range out["files"].([]any) {
			names = append(names, f.(map[string]any)["path"].(string))
		}
		return strings.Join(names, ",")
	}
	if got := files(c1); got != "only-in-a.md" {
		t.Fatalf("session 1 sees %q", got)
	}
	if got := files(c2); got != "only-in-b.md" {
		t.Fatalf("session 2 sees %q", got)
	}
	if c1.ok("current_vault", nil)["id"] != "aaaa" || c2.ok("current_vault", nil)["id"] != "bbbb" {
		t.Fatal("the sessions share a selection")
	}
	// A session that ends lets go of its vault; the other keeps its own.
	_ = c1.cs.Close()
	eventually(t, "the vault of the closed session to be released", func() bool { s.sweep(); return len(core.ownersOf("aaaa")) == 0 })
	if len(core.ownersOf("bbbb")) != 1 {
		t.Fatal("the other session lost its vault")
	}
}

func TestCloseReleasesEverything(t *testing.T) {
	core := newFake(vaultA)
	s := newTestServer(t, core, false)
	c := connect(t, s)
	c.ok("open_vault", map[string]any{"vault": "aaaa"})
	s.Close()
	if o := core.ownersOf("aaaa"); len(o) != 0 {
		t.Fatalf("owners after Close = %v", o)
	}
}

func TestReadOnlySwitchChangesTheTools(t *testing.T) {
	core := newFake(vaultA)
	s := newTestServer(t, core, true)
	c := connect(t, s)
	reads := []string{"list_vaults", "open_vault", "current_vault", "list_tree", "list_files", "stat", "read_file", "search", "get_links"}
	if names := c.toolNames(); !has(names, reads...) || has(names, "create_file") || has(names, "write_file") || has(names, "delete") {
		t.Fatalf("read-only tools = %v", names)
	}
	c.ok("open_vault", map[string]any{"vault": "aaaa"})
	if _, err := c.cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "write_file", Arguments: map[string]any{"path": "a.md", "content": "x", "expected_hash": "h"}}); err == nil {
		t.Fatal("write_file answered while the server is read-only")
	}

	s.SetReadOnly(false)
	eventually(t, "tools/list_changed", func() bool { return c.changed.Load() > 0 })
	if names := c.toolNames(); !has(names, append(reads, writeToolNames...)...) {
		t.Fatalf("tools after turning writing on = %v", names)
	}
	before := c.changed.Load()
	s.SetReadOnly(true)
	eventually(t, "tools/list_changed after turning writing off", func() bool { return c.changed.Load() > before })
	if names := c.toolNames(); has(names, "create_file") {
		t.Fatalf("tools after turning writing off = %v", names)
	}
	if _, err := c.cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "create_folder", Arguments: map[string]any{"path": "x"}}); err == nil {
		t.Fatal("create_folder answered while the server is read-only")
	}
}
