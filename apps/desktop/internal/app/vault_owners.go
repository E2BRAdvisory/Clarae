package app

import (
	"path/filepath"
	"runtime"
	"strings"
)

// Who keeps a vault open. The window and the MCP server (ADR-0079) both open vaults, and one must not
// close what the other still uses: an open vault has a set of owners, "ui" for the window and
// "mcp:<session>" for each session of an agent that selected it. It closes for real when its last
// owner lets go. Closes that are not an owner's choice (the share was removed, the vault is
// unlinked, the application quits) close it whatever the owners say (closeVaultLocked forgets them).

// ownerUI is the owner of a vault the window opened.
const ownerUI = "ui"

// retainVault adds owner to the owners of an open vault; false when the vault is not open (it was closed meanwhile).
func (a *App) retainVault(id, owner string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, ok := a.retainLocked(id, owner)
	return ok
}

// retainLocked is retainVault with a.mu held; it returns the vault.
func (a *App) retainLocked(id, owner string) (*openVault, bool) {
	ov, ok := a.vaults[id]
	if !ok {
		return nil, false
	}
	if a.owners == nil {
		a.owners = map[string]map[string]struct{}{}
	}
	if a.owners[id] == nil {
		a.owners[id] = map[string]struct{}{}
	}
	a.owners[id][owner] = struct{}{}
	return ov, true
}

// releaseVault removes owner from the owners of a vault and closes the vault, with its native views,
// when nobody is left. It returns ErrVaultNotOpen for a vault that is not open; closed reports whether
// this call closed it.
func (a *App) releaseVault(id, owner string) (closed bool, err error) {
	if testHookBeforeVaultRemoval != nil {
		testHookBeforeVaultRemoval()
	}
	a.mu.Lock()
	ov, ok := a.vaults[id]
	if !ok {
		a.mu.Unlock()
		return false, ErrVaultNotOpen
	}
	delete(a.owners[id], owner)
	if len(a.owners[id]) > 0 {
		a.mu.Unlock()
		return false, nil
	}
	a.closeVaultLocked(id, ov)
	a.mu.Unlock()
	a.closeVaultWebViews(id) // after the vault left a.vaults and outside a.mu, as closeVaultsAndViews does
	return true, nil
}

// ownersOf returns the owners of an open vault (for the tests).
func (a *App) ownersOf(id string) []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]string, 0, len(a.owners[id]))
	for o := range a.owners[id] {
		out = append(out, o)
	}
	return out
}

// openVaultFor opens a vault (or finds it open) and makes owner one of its owners. A vault that is
// already open is retained under the same lock that finds it, so nobody can close it in between; one that
// has to be built can be closed by another owner letting go before the retain, and then it is opened
// again. That repeats only while others keep closing it, which is progress for them.
func (a *App) openVaultFor(path, owner string) (VaultInfo, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return VaultInfo{}, err
	}
	id := vaultID(abs)
	for range 1000 {
		runtime.Gosched()
		a.mu.Lock()
		if ov, ok := a.retainLocked(id, owner); ok {
			a.mu.Unlock()
			return ov.Info, nil
		}
		a.mu.Unlock()
		info, err := a.openVaultRemember(abs, !strings.HasPrefix(owner, "mcp:"))
		if err != nil {
			return VaultInfo{}, err
		}
		if a.retainVault(info.ID, owner) {
			return info, nil
		}
	}
	return VaultInfo{}, ErrVaultNotOpen
}
