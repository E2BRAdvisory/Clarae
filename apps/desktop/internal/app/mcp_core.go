//go:build !js

package app

// The Core of the MCP server (internal/mcpserver) over the bindings of the app: the tools do what the
// interface does, with the same checks (writable, portableName, expectedHash, the trash mode, the
// rewriting of links), and the vaults they open are kept open by an owner of their own (vault_owners.go).

import (
	"context"
	"encoding/base64"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"clarae/apps/desktop/internal/mcpserver"
	syncpkg "clarae/apps/desktop/internal/sync"
	"clarae/shared/pathrules"
)

// mcpCore implements mcpserver.Core.
type mcpCore struct{ a *App }

var _ mcpserver.Core = mcpCore{}

func notAllowed() error {
	return &mcpserver.Error{Code: mcpserver.CodeVaultNotAllowed, Text: "this vault is not in the list the user allowed in Settings, Agents (MCP)"}
}

// pathOf returns the path of an allowed vault.
func (c mcpCore) pathOf(id string) (string, bool) {
	for _, p := range c.a.mcpAllowedPaths() {
		if mcpVaultID(p) == id {
			return p, true
		}
	}
	return "", false
}

// open returns the open vault of an allowed vault id.
func (c mcpCore) open(id string) (*openVault, error) {
	if _, ok := c.pathOf(id); !ok {
		return nil, notAllowed()
	}
	ov, err := c.a.vault(id)
	if err != nil {
		return nil, &mcpserver.Error{Code: mcpserver.CodeVaultNotOpen, Text: "the vault is not open: call open_vault"}
	}
	return ov, nil
}

// describe returns the state of an allowed vault, open or not; false when its folder is gone.
func (c mcpCore) describe(ctx context.Context, path string, recent map[string]string) (mcpserver.VaultInfo, bool) {
	a := c.a
	if st, err := os.Stat(path); err != nil || !st.IsDir() {
		return mcpserver.VaultInfo{}, false
	}
	id := mcpVaultID(path)
	info := mcpserver.VaultInfo{ID: id, Name: filepath.Base(path), Kind: mcpserver.VaultLocal}
	a.mu.Lock()
	ov, open := a.vaults[id]
	a.mu.Unlock()
	if open {
		info.Open, info.Name = true, ov.Info.Name
		if li, err := a.sync.Info(ctx, id); err == nil {
			switch {
			case li.Kind == "private":
				info.Kind = mcpserver.VaultPrivate
			case li.Mount || li.Kind == "shared":
				info.Kind = mcpserver.VaultShared
			}
			info.Locked = li.Locked
			info.ReadOnly = li.ReadOnly
		}
		info.ReadOnly = info.ReadOnly || a.sync.ReadOnly(ctx, id)
		return info, true
	}
	if n := recent[path]; n != "" {
		info.Name = n
	}
	if mm, ok, _ := syncpkg.ReadMount(ctx, path); ok {
		info.Kind = mcpserver.VaultShared
		if mm.Name != "" {
			info.Name = mm.Name
		}
		info.ReadOnly = mm.Revoked || mm.Permission == syncpkg.PermViewer
	} else if kind, cloud := syncpkg.ReadLink(ctx, path); cloud != "" {
		switch kind {
		case "private":
			info.Kind = mcpserver.VaultPrivate
			info.Locked = a.crypto.IsLocked(cloud)
		case "shared":
			info.Kind = mcpserver.VaultShared
		}
	}
	return info, true
}

func (c mcpCore) recentNames() map[string]string {
	out := map[string]string{}
	if rs, err := c.a.recentVaults(); err == nil {
		for _, r := range rs {
			out[filepath.Clean(r.Path)] = r.Name
		}
	}
	return out
}

func (c mcpCore) Vaults(ctx context.Context) ([]mcpserver.VaultInfo, error) {
	recent := c.recentNames()
	out := []mcpserver.VaultInfo{}
	for _, p := range c.a.mcpAllowedPaths() {
		if info, ok := c.describe(ctx, p, recent); ok {
			out = append(out, info)
		}
	}
	return out, nil
}

func (c mcpCore) Vault(ctx context.Context, id string) (mcpserver.VaultInfo, error) {
	p, ok := c.pathOf(id)
	if !ok {
		return mcpserver.VaultInfo{}, notAllowed()
	}
	info, ok := c.describe(ctx, p, nil)
	if !ok {
		return mcpserver.VaultInfo{}, &mcpserver.Error{Code: mcpserver.CodeVaultNotFound, Text: "the folder of the vault is gone"}
	}
	return info, nil
}

func (c mcpCore) OpenVault(ctx context.Context, owner, id string) (mcpserver.VaultInfo, error) {
	p, ok := c.pathOf(id)
	if !ok {
		return mcpserver.VaultInfo{}, notAllowed()
	}
	// openVault creates a folder that is missing: an agent must not make vaults appear.
	if st, err := os.Stat(p); err != nil || !st.IsDir() {
		return mcpserver.VaultInfo{}, &mcpserver.Error{Code: mcpserver.CodeVaultNotFound, Text: "the folder of the vault is gone"}
	}
	if _, err := c.a.openVaultFor(p, owner); err != nil {
		return mcpserver.VaultInfo{}, bindingError(err)
	}
	return c.Vault(ctx, id)
}

func (c mcpCore) ReleaseVault(owner, id string) {
	if closed, err := c.a.releaseVault(id, owner); err == nil && closed {
		c.a.logger.Debug().Str("module", "mcp").Str("vault", id).Msg("vault closed with its last owner")
	}
}

// fsError turns the error of a file operation into a binding error; a missing file is not-found.
func fsError(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return coded(ErrCodeNotFound, "no such file or folder", err)
	}
	return bindingError(err)
}

func (c mcpCore) Tree(_ context.Context, id string) ([]mcpserver.Entry, error) {
	ov, err := c.open(id)
	if err != nil {
		return nil, err
	}
	entries, err := ov.FS.ListTree()
	if err != nil {
		return nil, bindingError(err)
	}
	out := make([]mcpserver.Entry, len(entries))
	for i, e := range entries {
		out[i] = mcpserver.Entry{Path: e.Path, Name: e.Name, IsDir: e.IsDir, Size: e.Size, Mtime: e.Mtime}
	}
	return out, nil
}

func (c mcpCore) Stat(_ context.Context, id, path string) (mcpserver.Stat, error) {
	ov, err := c.open(id)
	if err != nil {
		return mcpserver.Stat{}, err
	}
	abs, norm := ov.FS.Root(), "" // "" is the root of the vault
	if path != "" {
		var err error
		if abs, norm, err = ov.FS.Resolve(path); err != nil {
			return mcpserver.Stat{}, bindingError(err)
		}
	}
	st, err := os.Stat(abs)
	if err != nil {
		return mcpserver.Stat{}, fsError(err)
	}
	out := mcpserver.Stat{Path: norm, IsDir: st.IsDir(), Size: st.Size(), Mtime: st.ModTime()}
	if st.IsDir() {
		out.Size = 0
	} else if st.Size() <= MaxBinaryBytes {
		h, _, err := ov.FS.HashFile(norm)
		if err != nil {
			return mcpserver.Stat{}, fsError(err)
		}
		out.Hash = h
	}
	return out, nil
}

func (c mcpCore) Read(_ context.Context, id, path string) (mcpserver.File, error) {
	if _, err := c.open(id); err != nil {
		return mcpserver.File{}, err
	}
	b, err := NewVaultAPI(c.a).ReadBinary(id, path)
	if err != nil {
		return mcpserver.File{}, fsError(err)
	}
	data, err := base64.StdEncoding.DecodeString(b.Data)
	if err != nil {
		return mcpserver.File{}, coded(ErrCodeInternal, "the file could not be decoded", err)
	}
	return mcpserver.File{Path: b.Path, Data: data, Hash: b.Hash, Mime: b.Mime}, nil
}

func (c mcpCore) Search(_ context.Context, id, query, sortBy string, limit int) (mcpserver.SearchResult, error) {
	if _, err := c.open(id); err != nil {
		return mcpserver.SearchResult{}, err
	}
	res, err := NewSearchAPI(c.a).Query(id, query, sortBy, limit)
	if err != nil {
		if strings.HasPrefix(err.Error(), "query:") {
			return mcpserver.SearchResult{}, &mcpserver.Error{Code: mcpserver.CodeInvalid, Text: err.Error()}
		}
		return mcpserver.SearchResult{}, bindingError(err)
	}
	out := mcpserver.SearchResult{Total: res.Total, Hits: make([]mcpserver.Hit, len(res.Hits))}
	for i, h := range res.Hits {
		out.Hits[i] = mcpserver.Hit{Path: h.Path, Title: h.Title, Snippet: h.Snippet, Line: h.Line, Matches: h.Matches, Score: h.Score}
	}
	return out, nil
}

func (c mcpCore) Links(_ context.Context, id, path string) (outgoing, backlinks []mcpserver.Link, err error) {
	if _, err := c.open(id); err != nil {
		return nil, nil, err
	}
	api := NewLinksAPI(c.a)
	o, err := api.Outgoing(id, path)
	if err != nil {
		return nil, nil, bindingError(err)
	}
	b, err := api.Backlinks(id, path)
	if err != nil {
		return nil, nil, bindingError(err)
	}
	for _, l := range o {
		outgoing = append(outgoing, mcpserver.Link{Path: l.Path, Line: l.Line, Raw: l.Raw, Heading: l.Heading, Block: l.Block, Alias: l.Alias, Embed: l.Embed, Resolved: l.Resolved})
	}
	for _, l := range b {
		backlinks = append(backlinks, mcpserver.Link{Path: l.Path, Line: l.Line, Raw: l.Raw, Heading: l.Heading, Block: l.Block, Alias: l.Alias, Embed: l.Embed, Resolved: l.Resolved})
	}
	return outgoing, backlinks, nil
}

func (c mcpCore) Templates(_ context.Context, id string) ([]mcpserver.Template, error) {
	if _, err := c.open(id); err != nil {
		return nil, err
	}
	ts, err := NewTemplatesAPI(c.a).List(id)
	if err != nil {
		return nil, bindingError(err)
	}
	out := make([]mcpserver.Template, 0, len(ts))
	for _, t := range ts {
		out = append(out, mcpserver.Template{Name: t.Name, Ref: t.Ref, Kind: t.Kind, Source: t.Source})
	}
	return out, nil
}

func (c mcpCore) CreateFolder(_ context.Context, id, path string) error {
	if _, err := c.open(id); err != nil {
		return err
	}
	return NewVaultAPI(c.a).CreateFolder(id, path)
}

func (c mcpCore) WriteText(_ context.Context, id, path, content, expectedHash string) (mcpserver.Written, error) {
	if _, err := c.open(id); err != nil {
		return mcpserver.Written{}, err
	}
	w, err := NewVaultAPI(c.a).WriteNote(id, path, content, expectedHash)
	if err != nil {
		return mcpserver.Written{}, fsError(err)
	}
	return mcpserver.Written{Path: w.Path, Hash: w.Hash, Size: w.Size}, nil
}

func (c mcpCore) WriteBinary(_ context.Context, id, path string, data []byte, expectedHash string) (mcpserver.Written, error) {
	if _, err := c.open(id); err != nil {
		return mcpserver.Written{}, err
	}
	w, err := NewVaultAPI(c.a).WriteBinary(id, path, base64.StdEncoding.EncodeToString(data), expectedHash)
	if err != nil {
		return mcpserver.Written{}, fsError(err)
	}
	return mcpserver.Written{Path: w.Path, Hash: w.Hash, Size: w.Size}, nil
}

func (c mcpCore) FromTemplate(_ context.Context, id, dir, name, ref string) (string, error) {
	if _, err := c.open(id); err != nil {
		return "", err
	}
	p, err := NewTemplatesAPI(c.a).CreateFromTemplate(id, dir, name, ref, "")
	return p, fsError(err)
}

func (c mcpCore) Blank(kind string) ([]byte, string, error) {
	if c.a.opts.OfficeBlank == nil {
		return nil, "", &mcpserver.Error{Code: mcpserver.CodeInvalid, Text: "office documents cannot be created here"}
	}
	data, ext, err := c.a.opts.OfficeBlank(kind)
	if err != nil {
		return nil, "", &mcpserver.Error{Code: mcpserver.CodeInvalid, Text: err.Error()}
	}
	return data, ext, nil
}

func (c mcpCore) NewBase(folder string) string   { return NewBasesAPI(c.a).NewBaseContent(folder) }
func (c mcpCore) NewKanban(folder string) string { return NewBasesAPI(c.a).NewKanbanContent(folder) }

func (c mcpCore) Rename(_ context.Context, id, from, to string, updateLinks bool) (mcpserver.Renamed, error) {
	if _, err := c.open(id); err != nil {
		return mcpserver.Renamed{}, err
	}
	var res mcpserver.Renamed
	if updateLinks {
		plan, err := NewLinksAPI(c.a).ApplyRename(id, from, to)
		if err != nil {
			return mcpserver.Renamed{}, fsError(err)
		}
		res = mcpserver.Renamed{From: plan.From, To: plan.To, LinksUpdated: len(plan.Files)}
	} else {
		if err := NewVaultAPI(c.a).Rename(id, from, to); err != nil {
			return mcpserver.Renamed{}, fsError(err)
		}
		nf, _ := pathrules.Normalize(from)
		nt, _ := pathrules.Normalize(to)
		res = mcpserver.Renamed{From: nf, To: nt}
	}
	// The window learns of it: its tabs, bookmarks and icons follow the new path.
	EventVaultPathsRenamed.Send(c.a.emit, PathsRenamedPayload{VaultID: id, From: res.From, To: res.To})
	return res, nil
}

func (c mcpCore) Trash(_ context.Context, id, path string) (string, error) {
	if _, err := c.open(id); err != nil {
		return "", err
	}
	dest, err := NewVaultAPI(c.a).Trash(id, path)
	if err != nil {
		return "", fsError(err)
	}
	norm, _ := pathrules.Normalize(path)
	EventVaultPathRemoved.Send(c.a.emit, PathRemovedPayload{VaultID: id, Path: norm})
	return dest, nil
}
