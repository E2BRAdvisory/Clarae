package app

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func setOpenVaultHook(t *testing.T, fn func()) {
	t.Helper()
	testHookOpenVault = fn
	t.Cleanup(func() { testHookOpenVault = nil })
}

// Concurrent opens of the same vault build it once and all get the same
// result: no duplicate indexer, watcher or history left unclosed.
func TestOpenVaultConcurrentSharesOneOpen(t *testing.T) {
	a, _, _ := newTestApp(t)
	var opens atomic.Int32
	setOpenVaultHook(t, func() {
		opens.Add(1)
		time.Sleep(50 * time.Millisecond) // keep the first open in flight while the others arrive
	})
	root := filepath.Join(t.TempDir(), "shared")
	const n = 8
	infos := make([]VaultInfo, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			infos[i], errs[i] = a.openVault(root)
		}()
	}
	wg.Wait()
	for i := range n {
		if errs[i] != nil {
			t.Fatalf("open %d: %v", i, errs[i])
		}
		if infos[i] != infos[0] {
			t.Errorf("open %d got %+v, want %+v", i, infos[i], infos[0])
		}
	}
	if got := opens.Load(); got != 1 {
		t.Errorf("vault built %d times, want 1", got)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.opening) != 0 {
		t.Errorf("%d opens still marked in progress", len(a.opening))
	}
	if _, ok := a.vaults[infos[0].ID]; !ok {
		t.Error("vault not registered")
	}
}

// A failed open is shared by the callers waiting on it and leaves no
// placeholder: the next call tries again (and succeeds once the cause is gone).
func TestOpenVaultConcurrentFailureLeavesNothing(t *testing.T) {
	a, _, _ := newTestApp(t)
	var opens atomic.Int32
	setOpenVaultHook(t, func() {
		opens.Add(1)
		time.Sleep(20 * time.Millisecond)
	})
	root := filepath.Join(t.TempDir(), "file-not-dir")
	if err := os.WriteFile(root, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var failed atomic.Int32
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := a.openVault(root); err != nil {
				failed.Add(1)
			}
		}()
	}
	wg.Wait()
	if failed.Load() != 4 {
		t.Fatalf("%d of 4 opens failed, want all", failed.Load())
	}
	a.mu.Lock()
	left, open := len(a.opening), len(a.vaults)
	a.mu.Unlock()
	if left != 0 || open != 1 { // only newTestApp's vault
		t.Fatalf("after failure: %d in progress, %d open", left, open)
	}
	before := opens.Load()
	if err := os.Remove(root); err != nil {
		t.Fatal(err)
	}
	if _, err := a.openVault(root); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if opens.Load() != before+1 {
		t.Error("retry did not open again")
	}
}

// --- who keeps a vault open (ADR-0079) -------------------------------------------------

func isOpen(a *App, id string) bool { _, err := a.vault(id); return err == nil }

func sortedOwners(a *App, id string) string {
	o := a.ownersOf(id)
	sort.Strings(o)
	return strings.Join(o, ",")
}

// The window and an agent keep a vault open together: the one that lets go first does not close it
// under the other, and the vault closes with its last owner, in whichever order they leave.
func TestVaultClosesWithItsLastOwner(t *testing.T) {
	a, _, _ := newTestApp(t)
	ui := NewVaultAPI(a)

	// The window opens it, an agent selects it, the window moves on.
	root := filepath.Join(t.TempDir(), "one")
	v, err := ui.OpenVault(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := sortedOwners(a, v.ID); got != "ui" {
		t.Fatalf("owners after the window opened it: %q", got)
	}
	if _, err := a.openVaultFor(root, "mcp:s1"); err != nil {
		t.Fatal(err)
	}
	if got := sortedOwners(a, v.ID); got != "mcp:s1,ui" {
		t.Fatalf("owners = %q", got)
	}
	if err := ui.CloseVault(v.ID); err != nil {
		t.Fatal(err)
	}
	if !isOpen(a, v.ID) || sortedOwners(a, v.ID) != "mcp:s1" {
		t.Fatal("the window closed a vault an agent still uses")
	}
	if len(ui.ListOpen()) < 2 {
		t.Fatal("ListOpen forgot the vault an agent holds")
	}
	if closed, err := a.releaseVault(v.ID, "mcp:s1"); err != nil || !closed {
		t.Fatalf("the last owner let go: closed=%v err=%v", closed, err)
	}
	if isOpen(a, v.ID) {
		t.Fatal("the vault stayed open without owners")
	}

	// The agent first, the window second.
	root2 := filepath.Join(t.TempDir(), "two")
	v2, err := a.openVaultFor(root2, "mcp:s2")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ui.OpenVault(root2); err != nil {
		t.Fatal(err)
	}
	if closed, _ := a.releaseVault(v2.ID, "mcp:s2"); closed {
		t.Fatal("the agent closed a vault the window uses")
	}
	if err := ui.CloseVault(v2.ID); err != nil || isOpen(a, v2.ID) {
		t.Fatalf("the window did not close the vault it alone held: %v", err)
	}
	if err := ui.CloseVault(v2.ID); !errors.Is(err, ErrVaultNotOpen) {
		t.Fatalf("closing a closed vault = %v", err)
	}

	// Two agents.
	root3 := filepath.Join(t.TempDir(), "three")
	v3, _ := a.openVaultFor(root3, "mcp:a")
	_, _ = a.openVaultFor(root3, "mcp:b")
	_, _ = a.openVaultFor(root3, "mcp:b") // twice by the same owner is once
	if got := sortedOwners(a, v3.ID); got != "mcp:a,mcp:b" {
		t.Fatalf("owners = %q", got)
	}
	_, _ = a.releaseVault(v3.ID, "mcp:a")
	if !isOpen(a, v3.ID) {
		t.Fatal("one of two agents closed the vault")
	}
	_, _ = a.releaseVault(v3.ID, "mcp:b")
	if isOpen(a, v3.ID) {
		t.Fatal("the vault stayed open")
	}
}

// A vault opened with no owner (by code that does not name one) still closes when the window closes it,
// as it always did.
func TestCloseVaultWithoutOwners(t *testing.T) {
	a, info, _ := newTestApp(t)
	if err := NewVaultAPI(a).CloseVault(info.ID); err != nil || isOpen(a, info.ID) {
		t.Fatalf("CloseVault of a vault with no owners: %v", err)
	}
}

// A close that is not the choice of an owner (a share removed, the quit) closes the vault whatever the
// owners say, and forgets them: a later release or retain does nothing, and a new open starts afresh.
func TestForcedCloseForgetsTheOwners(t *testing.T) {
	a, _, _ := newTestApp(t)
	root := filepath.Join(t.TempDir(), "forced")
	v, _ := a.openVaultFor(root, "mcp:s")
	if _, err := NewVaultAPI(a).OpenVault(root); err != nil {
		t.Fatal(err)
	}
	if a.closeVaultsAndViews(v.ID) != 1 || isOpen(a, v.ID) {
		t.Fatal("the forced close did not close")
	}
	if len(a.ownersOf(v.ID)) != 0 {
		t.Fatalf("owners survived the close: %v", a.ownersOf(v.ID))
	}
	if a.retainVault(v.ID, "mcp:s") {
		t.Fatal("retained a vault that is not open")
	}
	if _, err := a.releaseVault(v.ID, "mcp:s"); !errors.Is(err, ErrVaultNotOpen) {
		t.Fatalf("release of a closed vault = %v", err)
	}
	if _, err := a.openVaultFor(root, "mcp:t"); err != nil || sortedOwners(a, v.ID) != "mcp:t" {
		t.Fatalf("reopened with owners %q (%v)", sortedOwners(a, v.ID), err)
	}
}

// Owners come and go from many goroutines (sessions ending, the window switching): under -race, and
// the vault is open exactly while somebody holds it.
func TestVaultOwnersConcurrently(t *testing.T) {
	a, _, _ := newTestApp(t)
	root := filepath.Join(t.TempDir(), "busy")
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			owner := "mcp:" + strconv.Itoa(i)
			for range 20 {
				if _, err := a.openVaultFor(root, owner); err != nil {
					t.Error(err)
					return
				}
				_, _ = a.releaseVault(vaultID(root), owner)
			}
		}()
	}
	wg.Wait()
	if isOpen(a, vaultID(root)) || len(a.ownersOf(vaultID(root))) != 0 {
		t.Fatal("the vault is open with nobody holding it")
	}
}
