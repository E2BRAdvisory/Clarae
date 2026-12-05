//go:build !js

package mcpserver

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// fakeCore is an in-memory Core: vaults of plain files, owners recorded, the errors of the bindings.
type fakeCore struct {
	mu      sync.Mutex
	vaults  map[string]*fakeVault
	owners  map[string]map[string]bool // vault id -> owners
	trashed []string
	calls   []string // "<method> <vault> <path>" of the writes
}

type fakeVault struct {
	info  VaultInfo
	files map[string][]byte
	dirs  map[string]bool
	big   map[string]int64 // the size a file claims to have
	allow bool
}

func newFake(vs ...VaultInfo) *fakeCore {
	f := &fakeCore{vaults: map[string]*fakeVault{}, owners: map[string]map[string]bool{}}
	for _, v := range vs {
		v.Open = true
		f.vaults[v.ID] = &fakeVault{info: v, files: map[string][]byte{}, dirs: map[string]bool{}, big: map[string]int64{}, allow: true}
	}
	return f
}

func (f *fakeCore) put(vault, p, content string) {
	f.vaults[vault].files[p] = []byte(content)
	for d, _ := path.Split(p); d != ""; d, _ = path.Split(strings.TrimSuffix(d, "/")) {
		f.vaults[vault].dirs[strings.TrimSuffix(d, "/")] = true
	}
}

func hashOf(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func (f *fakeCore) v(id string) (*fakeVault, error) {
	fv, ok := f.vaults[id]
	if !ok || !fv.allow {
		return nil, &Error{Code: CodeVaultNotAllowed, Text: "no"}
	}
	return fv, nil
}

func (f *fakeCore) ownersOf(id string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for o := range f.owners[id] {
		out = append(out, o)
	}
	sort.Strings(out)
	return out
}

func (f *fakeCore) Vaults(context.Context) ([]VaultInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []VaultInfo
	for _, v := range f.vaults {
		if v.allow {
			out = append(out, v.info)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (f *fakeCore) Vault(_ context.Context, id string) (VaultInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, err := f.v(id)
	if err != nil {
		return VaultInfo{}, err
	}
	return v.info, nil
}

func (f *fakeCore) OpenVault(_ context.Context, owner, id string) (VaultInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, err := f.v(id)
	if err != nil {
		return VaultInfo{}, err
	}
	if f.owners[id] == nil {
		f.owners[id] = map[string]bool{}
	}
	f.owners[id][owner] = true
	v.info.Open = true
	return v.info, nil
}

func (f *fakeCore) ReleaseVault(owner, id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.owners[id], owner)
}

func (f *fakeCore) Tree(_ context.Context, id string) ([]Entry, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, err := f.v(id)
	if err != nil {
		return nil, err
	}
	var out []Entry
	for d := range v.dirs {
		out = append(out, Entry{Path: d, Name: path.Base(d), IsDir: true})
	}
	for p, b := range v.files {
		out = append(out, Entry{Path: p, Name: path.Base(p), Size: int64(len(b)), Mtime: time.Unix(1700000000, 0)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

func (f *fakeCore) Stat(_ context.Context, id, p string) (Stat, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, err := f.v(id)
	if err != nil {
		return Stat{}, err
	}
	if p == "" || v.dirs[p] {
		return Stat{Path: p, IsDir: true}, nil
	}
	b, ok := v.files[p]
	if !ok {
		return Stat{}, fmt.Errorf("not-found: no such file")
	}
	size := int64(len(b))
	if big, ok := v.big[p]; ok { // a file that claims to be large
		size = big
	}
	return Stat{Path: p, Size: size, Hash: hashOf(b), Mtime: time.Unix(1700000000, 0)}, nil
}

func (f *fakeCore) Read(_ context.Context, id, p string) (File, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, err := f.v(id)
	if err != nil {
		return File{}, err
	}
	b, ok := v.files[p]
	if !ok {
		return File{}, fmt.Errorf("not-found: no such file")
	}
	return File{Path: p, Data: slices.Clone(b), Hash: hashOf(b), Mime: "text/plain"}, nil
}

func (f *fakeCore) Search(_ context.Context, id, q, _ string, limit int) (SearchResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, err := f.v(id)
	if err != nil {
		return SearchResult{}, err
	}
	var hits []Hit
	for p, b := range v.files {
		if strings.Contains(string(b), q) && len(hits) < limit {
			hits = append(hits, Hit{Path: p, Matches: 1})
		}
	}
	return SearchResult{Hits: hits, Total: len(hits)}, nil
}

func (f *fakeCore) Links(context.Context, string, string) ([]Link, []Link, error) {
	return nil, nil, nil
}

func (f *fakeCore) Templates(context.Context, string) ([]Template, error) {
	return []Template{{Name: "Daily", Ref: "vault:Daily.md", Kind: "note", Source: "vault"}}, nil
}

func (f *fakeCore) record(what, id, p string) { f.calls = append(f.calls, what+" "+id+" "+p) }

func (f *fakeCore) CreateFolder(_ context.Context, id, p string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, err := f.v(id)
	if err != nil {
		return err
	}
	f.record("mkdir", id, p)
	v.dirs[p] = true
	return nil
}

func (f *fakeCore) write(id, p string, data []byte, expected string) (Written, error) {
	v, err := f.v(id)
	if err != nil {
		return Written{}, err
	}
	cur, exists := v.files[p]
	switch {
	case expected == "" && exists:
		return Written{}, fmt.Errorf("exists: destination already exists")
	case expected != "" && (!exists || hashOf(cur) != expected):
		return Written{}, fmt.Errorf("conflict: file changed on disk")
	}
	f.record("write", id, p)
	f.put(id, p, string(data))
	return Written{Path: p, Hash: hashOf(data), Size: int64(len(data))}, nil
}

func (f *fakeCore) WriteText(_ context.Context, id, p, content, expected string) (Written, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.write(id, p, []byte(content), expected)
}

func (f *fakeCore) WriteBinary(_ context.Context, id, p string, data []byte, expected string) (Written, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.write(id, p, data, expected)
}

func (f *fakeCore) FromTemplate(_ context.Context, id, dir, name, ref string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := path.Join(dir, name+".md")
	_, err := f.write(id, p, []byte("from "+ref), "")
	return p, err
}

func (f *fakeCore) Blank(kind string) ([]byte, string, error) {
	return []byte("blank-" + kind), "." + kind, nil
}

func (f *fakeCore) NewBase(folder string) string   { return "base:" + folder }
func (f *fakeCore) NewKanban(folder string) string { return "kanban:" + folder }

func (f *fakeCore) Rename(_ context.Context, id, from, to string, links bool) (Renamed, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, err := f.v(id)
	if err != nil {
		return Renamed{}, err
	}
	b, ok := v.files[from]
	if !ok {
		return Renamed{}, fmt.Errorf("not-found: no such file")
	}
	if _, taken := v.files[to]; taken {
		return Renamed{}, fmt.Errorf("exists: destination already exists")
	}
	f.record(fmt.Sprintf("rename(links=%v)", links), id, from+" -> "+to)
	delete(v.files, from)
	v.files[to] = b
	return Renamed{From: from, To: to}, nil
}

func (f *fakeCore) Trash(_ context.Context, id, p string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, err := f.v(id)
	if err != nil {
		return "", err
	}
	if _, ok := v.files[p]; !ok && !v.dirs[p] {
		return "", fmt.Errorf("not-found: no such file")
	}
	f.record("trash", id, p)
	delete(v.files, p)
	delete(v.dirs, p)
	f.trashed = append(f.trashed, p)
	return ".trash/" + p, nil
}
