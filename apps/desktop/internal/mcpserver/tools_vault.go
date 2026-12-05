//go:build !js

package mcpserver

import (
	"context"
	"strings"
)

type listVaultsIn struct{}

type vaultsOut struct {
	Vaults   []VaultInfo `json:"vaults"`
	Selected string      `json:"selected,omitempty"`
	Hint     string      `json:"hint,omitempty"`
}

type openVaultIn struct {
	Vault string `json:"vault" jsonschema:"the id or the name of a vault that list_vaults returned"`
}

type currentVaultIn struct{}

func (s *Server) registerVaultTools() {
	register(s, "list_vaults", "List vaults",
		"Lists the vaults the user allowed agents to use: id, name, kind (local, private or shared), readOnly, locked (a private vault that is locked cannot be used), open and selected (the vault of this session).",
		true, func(ctx context.Context, c *call, _ listVaultsIn) (any, error) {
			vs, err := s.opts.Core.Vaults(ctx)
			if err != nil {
				return nil, err
			}
			sel := c.sess.selected()
			out := vaultsOut{Vaults: make([]VaultInfo, 0, len(vs)), Selected: sel}
			for _, v := range vs {
				v.Selected = v.ID == sel
				out.Vaults = append(out.Vaults, v)
			}
			if len(out.Vaults) == 0 {
				out.Hint = "no vault is available: the user has to allow vaults in Settings, Agents (MCP)"
			}
			return out, nil
		})

	register(s, "open_vault", "Open a vault",
		"Selects the vault this session works on (opening it if needed). Takes the id or the name from list_vaults. The other tools use the selected vault; call open_vault again to switch.",
		false, func(ctx context.Context, c *call, in openVaultIn) (any, error) {
			want := strings.TrimSpace(in.Vault)
			if want == "" {
				return nil, errorf(CodeInvalid, "vault is required: an id or a name from list_vaults")
			}
			vs, err := s.opts.Core.Vaults(ctx)
			if err != nil {
				return nil, err
			}
			var match []VaultInfo
			for _, v := range vs {
				if v.ID == want {
					match = []VaultInfo{v}
					break
				}
				if strings.EqualFold(v.Name, want) {
					match = append(match, v)
				}
			}
			switch len(match) {
			case 0:
				return nil, errorf(CodeVaultNotFound, "no allowed vault has this id or name: call list_vaults")
			case 1:
			default:
				return nil, errorf(CodeInvalid, "several vaults are called %q: use the id", want)
			}
			c.vault = match[0].ID
			if match[0].Locked {
				return nil, errorf(CodeVaultLocked, "the vault is locked: the user has to unlock it in the application")
			}
			info, err := s.opts.Core.OpenVault(ctx, c.sess.owner(), match[0].ID)
			if err != nil {
				return nil, err
			}
			if info.Locked { // it became known only now that it is open
				s.opts.Core.ReleaseVault(c.sess.owner(), info.ID)
				return nil, errorf(CodeVaultLocked, "the vault is locked: the user has to unlock it in the application")
			}
			c.sess.mu.Lock()
			if c.sess.dead { // the session ended while the vault was opening
				c.sess.mu.Unlock()
				s.opts.Core.ReleaseVault(c.sess.owner(), info.ID)
				return nil, errorf(CodeInternal, "the session ended")
			}
			prev := c.sess.vaultID
			c.sess.vaultID = info.ID
			c.sess.mu.Unlock()
			if prev != "" && prev != info.ID {
				s.opts.Core.ReleaseVault(c.sess.owner(), prev)
			}
			// Refresh may have run between the check of the list and the selection: look again, now that
			// the selection is visible to it, so the session cannot keep a vault that was just removed.
			if _, err := s.opts.Core.Vault(ctx, info.ID); err != nil && CodeOf(err) == CodeVaultNotAllowed {
				c.sess.mu.Lock()
				if c.sess.vaultID == info.ID {
					c.sess.vaultID = ""
				}
				c.sess.mu.Unlock()
				s.opts.Core.ReleaseVault(c.sess.owner(), info.ID)
				return nil, err
			}
			info.Selected = true
			return info, nil
		})

	register(s, "current_vault", "Current vault",
		"Returns the vault this session selected and its state, or the error no-vault-selected.",
		true, func(ctx context.Context, c *call, _ currentVaultIn) (any, error) {
			id := c.sess.selected()
			if id == "" {
				return nil, errorf(CodeNoVaultSelected, "no vault is selected: call list_vaults, then open_vault")
			}
			c.vault = id
			info, err := s.opts.Core.Vault(ctx, id)
			if err != nil {
				return nil, err
			}
			info.Selected = true
			return info, nil
		})
}
