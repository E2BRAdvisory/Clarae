package bases

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// ViewPatch is a set of changes to one view. Nil/false fields leave the
// matching YAML untouched; everything not mentioned (unknown keys, comments,
// other views) is preserved.
type ViewPatch struct {
	Order        *[]string   `json:"order,omitempty"`
	Sort         *[]SortSpec `json:"sort,omitempty"` // empty list removes "sort"
	GroupBy      *SortSpec   `json:"groupBy,omitempty"`
	ClearGroupBy bool        `json:"clearGroupBy,omitempty"`
	Limit        *int        `json:"limit,omitempty"` // 0 removes "limit"
	AddFilter    string      `json:"addFilter,omitempty"`
	RemoveFilter *int        `json:"removeFilter,omitempty"` // index in the view's own "and" list
	// RemoveBaseFilter removes a global filter (index in filters.and); the system pair of a managed
	// kanban (systemPair, usually at 0 and 1) cannot be removed.
	RemoveBaseFilter *int   `json:"removeBaseFilter,omitempty"`
	RenameViewTo     string `json:"renameView,omitempty"`
	SetDisplayFor    string `json:"setDisplayFor,omitempty"` // property id whose displayName changes
	DisplayName      string `json:"displayName,omitempty"`
	// Kanban replaces the "kanban" options of a kanban view (ADR-0072).
	Kanban *KanbanOptions `json:"kanban,omitempty"`
	// SetType changes the type of the view (one of SupportedViewTypes).
	SetType string `json:"setType,omitempty"`
	// SetFilters replaces the filters of the view (not the global ones) with a tree or an expression;
	// an empty expression or an empty group removes them. AddFilter and RemoveFilter apply after it.
	SetFilters *FilterSpec `json:"setFilters,omitempty"`
}

// BasePatch is a set of changes to the base as a whole: its views as a list and its global filters
// ("All views"). At most one of AddView, RemoveView and DuplicateView per patch, as the indexes of
// the views of a later change would otherwise be ambiguous.
type BasePatch struct {
	// AddView appends a view; its index is the number of views before the patch.
	AddView *NewView `json:"addView,omitempty"`
	// RemoveView removes the view at that index; the last view of a base cannot be removed.
	RemoveView *int `json:"removeView,omitempty"`
	// DuplicateView inserts a copy of the view at that index right after it (index + 1).
	DuplicateView *int `json:"duplicateView,omitempty"`
	// SetBaseFilters replaces the user's global filters. In a managed kanban the two system filters
	// stay at the head and are neither removed nor changed: a copy of them in the new filters is dropped.
	SetBaseFilters *FilterSpec `json:"setBaseFilters,omitempty"`
}

// NewView describes a view to add: its type (one of SupportedViewTypes) and name ("" = the type
// with a capital).
type NewView struct {
	Type string `json:"type"`
	Name string `json:"name"`
}

// Limits of a filter tree written by the UI: a hostile payload must not build a huge YAML document.
const (
	maxFilterDepth = 8
	maxFilterNodes = 200
	maxFilterLen   = 2000
)

// FilterSpec is a filter as the UI sends it: a JSON string (one expression) or an object
// {"op": "and"|"or"|"not", "children": [<string or object>...]}.
type FilterSpec struct {
	Op       string
	Expr     string
	Children []*FilterSpec
}

// UnmarshalJSON reads the two shapes of a FilterSpec.
func (f *FilterSpec) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		*f = FilterSpec{Expr: s}
		return nil
	}
	var o struct {
		Op       string            `json:"op"`
		Children []json.RawMessage `json:"children"`
	}
	if err := json.Unmarshal(b, &o); err != nil {
		return errors.New("a filter is an expression (text) or an object {op, children}")
	}
	f.Op, f.Expr, f.Children = o.Op, "", nil
	for _, raw := range o.Children {
		c := &FilterSpec{}
		if err := c.UnmarshalJSON(raw); err != nil {
			return err
		}
		f.Children = append(f.Children, c)
	}
	return nil
}

// MarshalJSON writes the shape UnmarshalJSON reads.
func (f FilterSpec) MarshalJSON() ([]byte, error) {
	if f.Op == "" {
		return json.Marshal(f.Expr)
	}
	kids := make([]*FilterSpec, len(f.Children))
	copy(kids, f.Children)
	return json.Marshal(struct {
		Op       string        `json:"op"`
		Children []*FilterSpec `json:"children"`
	}{f.Op, kids})
}

// node validates the spec and builds its YAML: a plain scalar for an expression, {and|or|not: [..]}
// for a group (the Obsidian form). A nil node with no error means "empty": nothing to write.
func (f *FilterSpec) node(depth int, count *int) (*yaml.Node, error) {
	if f == nil {
		return nil, nil
	}
	if depth > maxFilterDepth {
		return nil, fmt.Errorf("invalid filter: nested more than %d levels", maxFilterDepth)
	}
	if *count++; *count > maxFilterNodes {
		return nil, fmt.Errorf("invalid filter: more than %d conditions", maxFilterNodes)
	}
	if f.Op == "" {
		expr := strings.TrimSpace(f.Expr)
		if expr == "" {
			return nil, nil
		}
		if len(expr) > maxFilterLen {
			return nil, fmt.Errorf("invalid filter: an expression is longer than %d bytes", maxFilterLen)
		}
		if _, err := ParseExpr(expr); err != nil {
			return nil, fmt.Errorf("invalid filter %q: %w", expr, err)
		}
		return encode(expr), nil
	}
	if f.Op != "and" && f.Op != "or" && f.Op != "not" {
		return nil, fmt.Errorf("invalid filter: operator %q is not and, or or not", f.Op)
	}
	seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	for _, c := range f.Children {
		n, err := c.node(depth+1, count)
		if err != nil {
			return nil, err
		}
		if n != nil {
			seq.Content = append(seq.Content, n)
		}
	}
	if len(seq.Content) == 0 {
		return nil, nil
	}
	return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{encode(f.Op), seq}}, nil
}

// setFilters replaces (or removes, when spec is empty) the "filters" of m, a view or the top level.
func setFilters(m *yaml.Node, spec *FilterSpec) error {
	var count int
	n, err := spec.node(0, &count)
	if err != nil {
		return err
	}
	if n == nil {
		mapDel(m, "filters")
		return nil
	}
	mapSet(m, "filters", n)
	return nil
}

// ApplyViewPatch edits src (a .base document) and returns the new content.
func ApplyViewPatch(src []byte, viewIndex int, p ViewPatch) ([]byte, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(src, &root); err != nil {
		return nil, fmt.Errorf("invalid YAML: %w", err)
	}
	if root.Kind != yaml.DocumentNode || len(root.Content) == 0 || root.Content[0].Kind != yaml.MappingNode {
		return nil, errors.New("the base has no views to edit")
	}
	top := root.Content[0]
	managed := markerOK(top)
	if managed && p.RemoveBaseFilter != nil && isSystemIndex(top, *p.RemoveBaseFilter) {
		return nil, ErrSystemFilter
	}
	if p.RemoveBaseFilter != nil {
		if err := removeFilter(top, *p.RemoveBaseFilter); err != nil {
			return nil, err
		}
	}
	views := mapGet(top, "views")
	if views == nil || views.Kind != yaml.SequenceNode || viewIndex < 0 || viewIndex >= len(views.Content) {
		return nil, fmt.Errorf("view %d does not exist", viewIndex)
	}
	view := views.Content[viewIndex]
	if view.Kind != yaml.MappingNode {
		return nil, errors.New("the view is not a mapping")
	}
	if p.Order != nil {
		mapSet(view, "order", encode(*p.Order))
	}
	if p.Sort != nil {
		if len(*p.Sort) == 0 {
			mapDel(view, "sort")
		} else {
			mapSet(view, "sort", encodeOrdered(*p.Sort))
		}
	}
	if p.ClearGroupBy {
		mapDel(view, "groupBy")
	} else if p.GroupBy != nil {
		mapSet(view, "groupBy", encodeOrdered([]SortSpec{*p.GroupBy}).Content[0])
	}
	if p.Limit != nil {
		if *p.Limit <= 0 {
			mapDel(view, "limit")
		} else {
			mapSet(view, "limit", encode(*p.Limit))
		}
	}
	if p.Kanban != nil {
		mapSet(view, "kanban", encode(*p.Kanban))
	}
	if p.RenameViewTo != "" {
		mapSet(view, "name", encode(p.RenameViewTo))
	}
	if p.SetType != "" {
		if !SupportedViewTypes[p.SetType] {
			return nil, fmt.Errorf("invalid: view type %q is not supported", p.SetType)
		}
		mapSet(view, "type", encode(p.SetType))
	}
	if p.SetFilters != nil {
		if err := setFilters(view, p.SetFilters); err != nil {
			return nil, err
		}
	}
	if p.AddFilter != "" {
		if err := addFilter(view, p.AddFilter); err != nil {
			return nil, err
		}
	}
	if p.RemoveFilter != nil {
		if err := removeFilter(view, *p.RemoveFilter); err != nil {
			return nil, err
		}
	}
	if p.SetDisplayFor != "" {
		props := mapGet(top, "properties")
		if props == nil || props.Kind != yaml.MappingNode {
			props = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			mapSet(top, "properties", props)
		}
		entry := mapGet(props, p.SetDisplayFor)
		if entry == nil || entry.Kind != yaml.MappingNode {
			entry = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			mapSet(props, p.SetDisplayFor, entry)
		}
		if p.DisplayName == "" {
			mapDel(entry, "displayName")
		} else {
			mapSet(entry, "displayName", encode(p.DisplayName))
		}
	}
	out, err := render(&root)
	if err != nil {
		return nil, err
	}
	if managed && !systemUnchanged(src, out) {
		return nil, ErrSystemFilter
	}
	return out, nil
}

func addFilter(view *yaml.Node, expr string) error {
	if _, err := ParseExpr(expr); err != nil {
		return fmt.Errorf("invalid filter: %w", err)
	}
	leaf := encode(expr)
	cur := mapGet(view, "filters")
	if cur == nil {
		and := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Content: []*yaml.Node{leaf}}
		mapSet(view, "filters", &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{encode("and"), and}})
		return nil
	}
	if cur.Kind == yaml.MappingNode && len(cur.Content) == 2 && cur.Content[0].Value == "and" && cur.Content[1].Kind == yaml.SequenceNode {
		cur.Content[1].Content = append(cur.Content[1].Content, leaf)
		return nil
	}
	// Any other shape: keep it intact as the first member of a new "and".
	and := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Content: []*yaml.Node{cur, leaf}}
	mapSet(view, "filters", &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{encode("and"), and}})
	return nil
}

func removeFilter(view *yaml.Node, idx int) error {
	cur := mapGet(view, "filters")
	if cur == nil || cur.Kind != yaml.MappingNode || len(cur.Content) != 2 || cur.Content[0].Value != "and" || cur.Content[1].Kind != yaml.SequenceNode {
		return errors.New("only filters of the top-level \"and\" list can be removed here; edit the YAML")
	}
	seq := cur.Content[1]
	if idx < 0 || idx >= len(seq.Content) {
		return fmt.Errorf("filter %d does not exist", idx)
	}
	seq.Content = append(seq.Content[:idx], seq.Content[idx+1:]...)
	if len(seq.Content) == 0 {
		mapDel(view, "filters")
	}
	return nil
}

func mapGet(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

// mapSet replaces the value of key in place (keeping its comments and position) or appends it.
func mapSet(m *yaml.Node, key string, val *yaml.Node) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			old := m.Content[i+1]
			val.HeadComment, val.LineComment, val.FootComment = old.HeadComment, old.LineComment, old.FootComment
			m.Content[i+1] = val
			return
		}
	}
	m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, val)
}

func mapDel(m *yaml.Node, key string) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content = append(m.Content[:i], m.Content[i+2:]...)
			return
		}
	}
}

func encode(v any) *yaml.Node {
	var n yaml.Node
	if err := n.Encode(v); err != nil {
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: fmt.Sprint(v)}
	}
	return &n
}

// encodeOrdered encodes sort specs as mappings with "property" before "direction".
func encodeOrdered(specs []SortSpec) *yaml.Node {
	seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	for _, s := range specs {
		seq.Content = append(seq.Content, &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{
			encode("property"), encode(s.Property), encode("direction"), encode(normDir(s.Direction)),
		}})
	}
	return seq
}

func render(root *yaml.Node) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(root); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// NewBase returns a minimal base with a default table of the notes in folder
// ("" = the whole vault); only Markdown notes are listed.
func NewBase(folder string) []byte {
	var b strings.Builder
	folder = strings.Trim(folder, "/")
	b.WriteString("filters:\n  and:\n    - file.ext == \"md\"\n")
	if folder != "" {
		expr := "file.inFolder(" + jsonString(folder) + ")"
		b.WriteString("    - '" + strings.ReplaceAll(expr, "'", "''") + "'\n")
	}
	b.WriteString("views:\n  - type: table\n    name: Table\n    order:\n      - file.name\n      - file.mtime\n")
	return []byte(b.String())
}

func jsonString(s string) string {
	// Double-quoted YAML scalars are JSON compatible for the characters allowed in folder names.
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	return `"` + r.Replace(s) + `"`
}
