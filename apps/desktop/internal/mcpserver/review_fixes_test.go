//go:build !js

package mcpserver

import (
	"context"
	"testing"
)

// raceCore withdraws the vault right after the ownership is registered: a Refresh that ran between
// OpenVault and the selection of the session.
type raceCore struct{ *fakeCore }

func (r raceCore) OpenVault(ctx context.Context, owner, id string) (VaultInfo, error) {
	info, err := r.fakeCore.OpenVault(ctx, owner, id)
	r.mu.Lock()
	r.vaults[id].allow = false
	r.mu.Unlock()
	return info, err
}

func TestOpenVaultRacingARefreshDoesNotKeepARemovedVault(t *testing.T) {
	f := newFake(vaultA)
	s := newTestServer(t, raceCore{f}, false)
	c := connect(t, s)
	c.fails("open_vault", map[string]any{"vault": "aaaa"}, CodeVaultNotAllowed)
	if o := f.ownersOf("aaaa"); len(o) != 0 {
		t.Fatalf("owners = %v, want none", o)
	}
	c.fails("current_vault", nil, CodeNoVaultSelected)
}

func TestSessionTakesItsPlaceAmongTheOwnersAgain(t *testing.T) {
	f := newFake(vaultA)
	f.put("aaaa", "n.md", "x")
	s := newTestServer(t, f, false)
	c := connect(t, s)
	c.ok("open_vault", map[string]any{"vault": "aaaa"})
	// A forced close forgets the owners; the user opens the vault again.
	f.mu.Lock()
	f.owners["aaaa"] = nil
	f.mu.Unlock()
	c.ok("list_tree", nil)
	if o := f.ownersOf("aaaa"); len(o) != 1 {
		t.Fatalf("owners = %v, want the session", o)
	}
}

func TestReservedRefusesShortNames(t *testing.T) {
	for _, p := range []string{"CLARAE~1/x.md", "clarae~2", "TRASH~1/a", "trash~10/a"} {
		if _, err := cleanPath(p, false); CodeOf(errOrNil(err)) != CodeInvalidPath || err == nil {
			t.Errorf("%q accepted (%v)", p, err)
		}
	}
	for _, p := range []string{"clara~1/x.md", "trashy~1/a", "CLARAE~x/a", "notes~1/a.md"} {
		if _, err := cleanPath(p, false); err != nil {
			t.Errorf("%q refused: %v", p, err)
		}
	}
}

func errOrNil(err error) error {
	if err == nil {
		return &Error{Code: "none"}
	}
	return err
}

func TestWriteFileValidatesJSONKinds(t *testing.T) {
	f := newFake(vaultA)
	f.put("aaaa", "d.excalidraw", "{}")
	f.put("aaaa", "c.canvas", "{}")
	f.put("aaaa", "b.base", "views: []")
	s := newTestServer(t, f, false)
	c := connect(t, s)
	c.ok("open_vault", map[string]any{"vault": "aaaa"})
	for _, p := range []string{"d.excalidraw", "c.canvas"} {
		c.fails("write_file", map[string]any{"path": p, "content": "not json", "expected_hash": hashOf([]byte("{}"))}, CodeInvalid)
	}
	c.ok("write_file", map[string]any{"path": "b.base", "content": "views: [a]", "expected_hash": hashOf([]byte("views: []"))})
	c.ok("write_file", map[string]any{"path": "d.excalidraw", "content": "{\"a\":1}", "expected_hash": hashOf([]byte("{}"))})
}
