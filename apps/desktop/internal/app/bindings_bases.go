package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"clarae/apps/desktop/internal/bases"
	"clarae/apps/desktop/internal/search"
	"clarae/apps/desktop/internal/vault"
)

// BasesAPI exposes ".base" files (§2.2.1 "Bases"): load, run a view over the
// indexed properties, edit properties of rows and save view changes.
type BasesAPI struct{ app *App }

// NewBasesAPI binds the API.
func NewBasesAPI(a *App) *BasesAPI { return &BasesAPI{app: a} }

// ViewInfo describes a view for the UI.
type ViewInfo struct {
	Name        string           `json:"name"`
	Type        string           `json:"type"`
	Supported   bool             `json:"supported"`
	Notice      string           `json:"notice"`
	Order       []string         `json:"order"`
	Sort        []bases.SortSpec `json:"sort"`
	GroupBy     *bases.SortSpec  `json:"groupBy"`
	Limit       int              `json:"limit"`
	Filters     []bases.Chip     `json:"filters"`
	BaseFilters []bases.Chip     `json:"baseFilters"`
	// Kanban holds the options of a kanban view (ADR-0072), nil for the other types.
	Kanban *bases.KanbanOptions `json:"kanban"`
}

// FormulaInfo is a named formula of a base.
type FormulaInfo struct {
	Name  string `json:"name"`
	Expr  string `json:"expr"`
	Error string `json:"error"`
}

// BaseInfo is a parsed .base file.
type BaseInfo struct {
	Path       string        `json:"path"`
	Hash       string        `json:"hash"`
	ParseError string        `json:"parseError"` // the file is not usable: the UI offers the raw YAML
	Views      []ViewInfo    `json:"views"`
	Formulas   []FormulaInfo `json:"formulas"`
	Notices    []string      `json:"notices"`
	// Managed is true for a kanban created by the app (marker "clarae: {kind: kanban}").
	Managed bool `json:"managed"`
	// SystemFilters are its two system filters, computed from the current path of the file.
	SystemFilters []string `json:"systemFilters"`
	// ProtectedLines are the lines of Text-as-read (the marker and the system filters) the YAML
	// editor must lock; the core enforces them on WriteSource anyway.
	ProtectedLines []bases.LineRange `json:"protectedLines"`
}

// SourceWriteResult is the outcome of BasesAPI.WriteSource.
type SourceWriteResult struct {
	Path string `json:"path"`
	Hash string `json:"hash"`
	Size int64  `json:"size"`
	// Restored is true when the core had to put back the marker or the system filters of a managed
	// kanban: what was written differs from the text sent.
	Restored bool `json:"restored"`
}

func (b *BasesAPI) readBase(vaultID, basePath string) (*openVault, vault.Content, error) {
	if !strings.HasSuffix(strings.ToLower(basePath), ".base") {
		return nil, vault.Content{}, fmt.Errorf("invalid: %q is not a .base file", basePath)
	}
	ov, err := b.app.vault(vaultID)
	if err != nil {
		return nil, vault.Content{}, err
	}
	c, err := ov.FS.ReadFile(basePath)
	if err != nil {
		return nil, vault.Content{}, bindingError(err)
	}
	if len(c.Data) > maxBaseSize {
		return nil, vault.Content{}, fmt.Errorf("invalid: %q is too large for a base (more than %d bytes)", c.Path, maxBaseSize)
	}
	return ov, c, nil
}

// A .base file may come from a shared vault: its size is bounded before the
// YAML is parsed, and a run gets a deadline besides the engine's own budget.
const (
	maxBaseSize    = 1 << 20
	baseRunTimeout = 10 * time.Second
)

// Load parses a base. Unsupported constructs never fail the call: they are
// reported in Notices and per view.
func (b *BasesAPI) Load(vaultID, basePath string) (BaseInfo, error) {
	ov, c, err := b.readBase(vaultID, basePath)
	if err != nil {
		return BaseInfo{}, err
	}
	info := BaseInfo{Path: c.Path, Hash: c.Hash, Views: []ViewInfo{}, Formulas: []FormulaInfo{}, Notices: []string{},
		SystemFilters: []string{}, ProtectedLines: []bases.LineRange{}}
	if bases.Managed(c.Data) {
		// A managed kanban moved, edited or synced from outside no longer matches its folder: repair it
		// (guarded by the hash, so a file changed meanwhile is left alone; a failure is not fatal).
		if out, changed := bases.EnforceSystem(c.Data, c.Path); changed && b.app.writable(vaultID) == nil {
			if nc, err := ov.FS.WriteFile(c.Path, out, c.Hash, false); err == nil {
				c.Data, c.Hash = out, nc.Hash
				info.Hash = nc.Hash
				_ = ov.Indexer.Update(context.Background(), []string{c.Path})
			}
		}
		info.Managed = true
		info.SystemFilters = bases.SystemFilters(c.Path)
		if pl := bases.ProtectedLines(c.Data); pl != nil {
			info.ProtectedLines = pl
		}
	}
	base, err := bases.Parse(c.Data)
	if err != nil {
		info.ParseError = err.Error()
		return info, nil
	}
	info.Notices = append(info.Notices, base.Notices...)
	for _, name := range base.FormulaOrder {
		f := base.Formulas[name]
		info.Formulas = append(info.Formulas, FormulaInfo{Name: name, Expr: f.Src, Error: f.Err})
	}
	baseChips := base.GlobalFilters(c.Path).Chips()
	for i := range baseChips {
		baseChips[i].Simple, baseChips[i].Index = false, -1
	}
	for _, v := range base.Views {
		vi := ViewInfo{
			Name: v.Name, Type: v.Type, Supported: v.Supported, Notice: v.Notice,
			Order: v.Order, Sort: v.Sort, GroupBy: v.GroupBy, Limit: v.Limit,
			Filters: v.Filters.Chips(), BaseFilters: baseChips, Kanban: v.Kanban,
		}
		if vi.Order == nil {
			vi.Order = []string{}
		}
		if vi.Sort == nil {
			vi.Sort = []bases.SortSpec{}
		}
		if vi.Filters == nil {
			vi.Filters = []bases.Chip{}
		}
		if vi.BaseFilters == nil {
			vi.BaseFilters = []bases.Chip{}
		}
		info.Views = append(info.Views, vi)
	}
	return info, nil
}

// Run evaluates a view of a base over the indexed notes. thisPath is the note
// that contains the base (the base itself when it is opened directly).
func (b *BasesAPI) Run(vaultID, basePath string, viewIndex int, thisPath string) (bases.Result, error) {
	_, res, err := b.evaluate(vaultID, basePath, viewIndex, thisPath, "", false)
	return res, err
}

// RunOptionsDTO are the options of RunWithOptions (JSON-encoded in its last argument).
type RunOptionsDTO struct {
	// Query is a full-text search restricting the notes before the view runs: the search syntax of the
	// vault, over the text of each note (the frontmatter included) and its first H1. Empty = no search.
	Query string `json:"query"`
}

// maxBaseQuery bounds the search text of a base (bytes).
const maxBaseQuery = 512

// RunWithOptions is Run with the options of optsJSON (a JSON-encoded RunOptionsDTO; "" means none). A
// search restricts the notes to those matching it, then the filters, the grouping and the sorting of
// the view apply as usual. An empty query is exactly Run.
func (b *BasesAPI) RunWithOptions(vaultID, basePath string, viewIndex int, thisPath, optsJSON string) (bases.Result, error) {
	var o RunOptionsDTO
	if strings.TrimSpace(optsJSON) != "" {
		if err := json.Unmarshal([]byte(optsJSON), &o); err != nil {
			return bases.Result{}, fmt.Errorf("invalid: options are not JSON: %w", err)
		}
	}
	if len(o.Query) > maxBaseQuery {
		return bases.Result{}, fmt.Errorf("invalid: a search cannot exceed %d bytes", maxBaseQuery)
	}
	_, res, err := b.evaluate(vaultID, basePath, viewIndex, thisPath, strings.TrimSpace(o.Query), false)
	return res, err
}

// restrictToQuery keeps the notes matching the search q: the files the vault search finds (a query the
// search syntax rejects, such as an open quote while typing, is searched as a phrase) and the notes
// whose first H1 contains the text.
func restrictToQuery(ctx context.Context, db *sql.DB, notes []*bases.Note, q string) ([]*bases.Note, error) {
	eng := search.New(db)
	paths, err := eng.MatchPaths(ctx, q)
	var pe *search.ParseError
	if errors.As(err, &pe) {
		paths, err = eng.MatchPaths(ctx, "\""+strings.ReplaceAll(q, "\"", " ")+"\"")
	}
	if err != nil {
		return nil, err
	}
	if paths == nil { // the query has no terms: nothing to restrict
		return notes, nil
	}
	needle := strings.ToLower(q)
	out := make([]*bases.Note, 0, len(paths))
	for _, n := range notes {
		if _, ok := paths[n.Path]; ok || (n.Heading != "" && strings.Contains(strings.ToLower(n.Heading), needle)) {
			out = append(out, n)
		}
	}
	return out, nil
}

// evaluate loads and runs a view. query "" runs on every note; noLimit ignores the "limit" of the view.
func (b *BasesAPI) evaluate(vaultID, basePath string, viewIndex int, thisPath, query string, noLimit bool) (*bases.Base, bases.Result, error) {
	ov, c, err := b.readBase(vaultID, basePath)
	if err != nil {
		return nil, bases.Result{}, err
	}
	base, err := bases.Parse(c.Data)
	if err != nil {
		return nil, bases.Result{}, fmt.Errorf("invalid: %w", err)
	}
	if noLimit && viewIndex >= 0 && viewIndex < len(base.Views) {
		base.Views[viewIndex].Limit = 0
	}
	notes, err := bases.LoadNotes(context.Background(), ov.Indexer.DB())
	if err != nil {
		return nil, bases.Result{}, err
	}
	opts := bases.RunOptions{Now: time.Now(), Schema: map[string]string{}, BasePath: c.Path}
	for k, v := range NewPropertiesAPI(b.app).schema(ov) {
		opts.Schema[k] = string(v)
	}
	if thisPath == "" {
		thisPath = c.Path
	}
	for _, n := range notes {
		if n.Path == thisPath {
			opts.This = n
			break
		}
	}
	opts.OnPanic = logBasePanic
	ctx, cancel := context.WithTimeout(context.Background(), baseRunTimeout)
	defer cancel()
	if query != "" {
		if notes, err = restrictToQuery(ctx, ov.Indexer.DB(), notes, query); err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				return nil, bases.Result{}, coded(ErrCodeCancelled, "the search took too long", err)
			}
			return nil, bases.Result{}, fmt.Errorf("invalid: %w", err)
		}
	}
	res, err := base.RunContext(ctx, notes, viewIndex, opts)
	var pe *bases.PanicError
	switch {
	case err == nil:
		return base, *res, nil
	case errors.As(err, &pe):
		return nil, bases.Result{}, coded(ErrCodeInternal, "the base could not be evaluated; see the log", err)
	case errors.Is(err, context.DeadlineExceeded):
		return nil, bases.Result{}, coded(ErrCodeCancelled, "the base took too long to evaluate", err)
	case errors.Is(err, context.Canceled):
		return nil, bases.Result{}, bindingError(err)
	}
	return nil, bases.Result{}, fmt.Errorf("invalid: %w", err)
}

// logBasePanic logs an unexpected failure of the Bases engine with its stack:
// the binding only answers with a generic message.
func logBasePanic(err error) {
	l := bindingLog.Load()
	if l == nil {
		return
	}
	ev := l.Error().Err(err)
	var pe *bases.PanicError
	if errors.As(err, &pe) {
		ev = ev.Bytes("stack", pe.Stack)
	}
	ev.Msg("bases: evaluation failed unexpectedly")
}

// UpdateView applies a JSON-encoded bases.ViewPatch to the .base file,
// preserving everything the patch does not touch (unknown keys, comments).
func (b *BasesAPI) UpdateView(vaultID, basePath string, viewIndex int, patchJSON, expectedHash string) (WriteResult, error) {
	if err := b.app.writable(vaultID); err != nil {
		return WriteResult{}, err
	}
	ov, cur, err := b.readBase(vaultID, basePath)
	if err != nil {
		return WriteResult{}, err
	}
	if expectedHash != "" && cur.Hash != expectedHash {
		return WriteResult{}, bindingError(vault.ErrHashMismatch)
	}
	var patch bases.ViewPatch
	if err := json.Unmarshal([]byte(patchJSON), &patch); err != nil {
		return WriteResult{}, fmt.Errorf("invalid: patch is not JSON: %w", err)
	}
	out, err := bases.ApplyViewPatch(cur.Data, viewIndex, patch)
	if errors.Is(err, bases.ErrSystemFilter) {
		return WriteResult{}, bindingError(err)
	}
	if err != nil {
		return WriteResult{}, fmt.Errorf("invalid: %w", err)
	}
	c, err := ov.FS.WriteFile(cur.Path, out, cur.Hash, false)
	if err != nil {
		return WriteResult{}, bindingError(err)
	}
	_ = ov.Indexer.Update(context.Background(), []string{c.Path})
	return WriteResult{Path: c.Path, Hash: c.Hash, Size: c.Size}, nil
}

// UpdateBase applies a JSON-encoded bases.BasePatch to the .base file: add, remove or duplicate a view
// (a new view is last, a duplicate is at index + 1) or replace the global filters ("All views"). The
// system filters of a managed kanban are kept; same hash guard and write as UpdateView.
func (b *BasesAPI) UpdateBase(vaultID, basePath, patchJSON, expectedHash string) (WriteResult, error) {
	if err := b.app.writable(vaultID); err != nil {
		return WriteResult{}, err
	}
	ov, cur, err := b.readBase(vaultID, basePath)
	if err != nil {
		return WriteResult{}, err
	}
	if expectedHash != "" && cur.Hash != expectedHash {
		return WriteResult{}, bindingError(vault.ErrHashMismatch)
	}
	var patch bases.BasePatch
	if err := json.Unmarshal([]byte(patchJSON), &patch); err != nil {
		return WriteResult{}, fmt.Errorf("invalid: patch is not JSON: %w", err)
	}
	out, err := bases.ApplyBasePatch(cur.Data, cur.Path, patch)
	if errors.Is(err, bases.ErrSystemFilter) {
		return WriteResult{}, bindingError(err)
	}
	if err != nil {
		return WriteResult{}, fmt.Errorf("invalid: %w", err)
	}
	c, err := ov.FS.WriteFile(cur.Path, out, cur.Hash, false)
	if err != nil {
		return WriteResult{}, bindingError(err)
	}
	_ = ov.Indexer.Update(context.Background(), []string{c.Path})
	return WriteResult{Path: c.Path, Hash: c.Hash, Size: c.Size}, nil
}

// NewTaskContent returns the text of a new task note for the kanban view viewIndex of a base: the
// frontmatter (status = its first column, priority medium, progress 0, an empty due date, the next
// position in the column, today as status_changed) and "# title". title comes from the UI, which
// localizes it ("" = "New task"). Nothing is written: the UI creates the note in the folder of the base.
func (b *BasesAPI) NewTaskContent(vaultID, basePath string, viewIndex int, title string) (string, error) {
	base, res, err := b.evaluate(vaultID, basePath, viewIndex, "", "", true)
	if err != nil {
		return "", err
	}
	v := base.Views[viewIndex]
	var maxOrder float64
	var has bool
	if v.Kanban != nil {
		maxOrder, has = bases.MaxOrder(&res, v.Kanban.Order)
	}
	text, err := bases.NewTaskContent(v, maxOrder, has, time.Now(), title)
	if err != nil {
		return "", err
	}
	return text, nil
}

// WriteSource replaces the text of a .base file (the YAML editor), guarded by expectedHash. For a
// managed kanban the marker and the two system filters are put back before writing (Restored tells
// it): the editor locks them, the core is the authority.
func (b *BasesAPI) WriteSource(vaultID, basePath, text, expectedHash string) (SourceWriteResult, error) {
	if err := b.app.writable(vaultID); err != nil {
		return SourceWriteResult{}, err
	}
	if len(text) > maxBaseSize {
		return SourceWriteResult{}, fmt.Errorf("invalid: a base cannot exceed %d bytes", maxBaseSize)
	}
	ov, cur, err := b.readBase(vaultID, basePath)
	if err != nil {
		return SourceWriteResult{}, err
	}
	if expectedHash != "" && cur.Hash != expectedHash {
		return SourceWriteResult{}, bindingError(vault.ErrHashMismatch)
	}
	data, restored := []byte(text), false
	if bases.Managed(cur.Data) || bases.Managed(data) {
		data, restored = bases.EnforceSystem(data, cur.Path)
	}
	c, err := ov.FS.WriteFile(cur.Path, data, cur.Hash, false)
	if err != nil {
		return SourceWriteResult{}, bindingError(err)
	}
	_ = ov.Indexer.Update(context.Background(), []string{c.Path})
	return SourceWriteResult{Path: c.Path, Hash: c.Hash, Size: c.Size, Restored: restored}, nil
}

// UpdateProperty edits a frontmatter property of a row through the same
// hash-guarded path as the Properties panel.
func (b *BasesAPI) UpdateProperty(vaultID, notePath, key, valueJSON, expectedHash string) (WriteResult, error) {
	if key == "" || strings.HasPrefix(key, "file.") || strings.HasPrefix(key, "formula.") {
		return WriteResult{}, errors.New("invalid: only note properties can be edited")
	}
	if !strings.HasSuffix(strings.ToLower(notePath), ".md") {
		return WriteResult{}, errors.New("invalid: only Markdown notes have properties")
	}
	return NewPropertiesAPI(b.app).Update(vaultID, notePath, strings.TrimPrefix(key, "note."), valueJSON, expectedHash)
}

// UpdateProperties sets several frontmatter properties of a note in one write (a kanban card moved to
// another column changes its status and the date of the change together, ADR-0072). propsJSON is a
// JSON object key -> value; a null value removes the property. Same guard as UpdateProperty.
func (b *BasesAPI) UpdateProperties(vaultID, notePath, propsJSON, expectedHash string) (WriteResult, error) {
	if !strings.HasSuffix(strings.ToLower(notePath), ".md") {
		return WriteResult{}, errors.New("invalid: only Markdown notes have properties")
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(propsJSON), &raw); err != nil {
		return WriteResult{}, fmt.Errorf("invalid: properties are not a JSON object: %w", err)
	}
	if len(raw) == 0 {
		return WriteResult{}, errors.New("invalid: no property to set")
	}
	props := make(map[string]any, len(raw))
	for key, val := range raw {
		if key == "" || strings.HasPrefix(key, "file.") || strings.HasPrefix(key, "formula.") {
			return WriteResult{}, errors.New("invalid: only note properties can be edited")
		}
		var v any
		if err := json.Unmarshal(val, &v); err != nil {
			return WriteResult{}, fmt.Errorf("invalid: value of %q is not JSON: %w", key, err)
		}
		props[strings.TrimPrefix(key, "note.")] = v
	}
	return NewPropertiesAPI(b.app).updateMany(vaultID, notePath, props, expectedHash)
}

// NewKanbanContent returns the text of a new base with a kanban view of the notes of folder.
func (b *BasesAPI) NewKanbanContent(folder string) string {
	return string(bases.NewKanban(folder))
}

// NewBaseContent returns the text of a new minimal base listing the notes of folder.
func (b *BasesAPI) NewBaseContent(folder string) string {
	return string(bases.NewBase(folder))
}
