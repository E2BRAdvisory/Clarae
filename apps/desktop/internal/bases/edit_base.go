package bases

import (
	"errors"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// ApplyBasePatch edits src (a .base document stored at basePath, vault-relative) as a whole: it adds,
// removes or duplicates a view and replaces the global filters. Everything not touched (unknown keys,
// comments, the other views) is preserved. For a managed kanban (system.go) the marker and the two
// system filters are put in line with basePath first and cannot be changed by the patch
// (ErrSystemFilter); basePath "" skips the alignment and keeps the filters the file holds.
func ApplyBasePatch(src []byte, basePath string, p BasePatch) ([]byte, error) {
	ops := 0
	for _, set := range []bool{p.AddView != nil, p.RemoveView != nil, p.DuplicateView != nil} {
		if set {
			ops++
		}
	}
	if ops > 1 {
		return nil, errors.New("one change of the list of views at a time: add, remove or duplicate")
	}
	if basePath != "" && Managed(src) {
		src, _ = EnforceSystem(src, basePath)
	}
	var root yaml.Node
	if err := yaml.Unmarshal(src, &root); err != nil {
		return nil, fmt.Errorf("invalid YAML: %w", err)
	}
	top := topMapping(&root)
	if top == nil {
		return nil, errors.New("the base has no views to edit")
	}
	managed := markerOK(top)

	if p.SetBaseFilters != nil {
		if err := setBaseFilters(top, p.SetBaseFilters, managed, src); err != nil {
			return nil, err
		}
	}
	switch {
	case p.AddView != nil:
		if err := addView(top, *p.AddView); err != nil {
			return nil, err
		}
	case p.RemoveView != nil:
		if err := removeView(top, *p.RemoveView); err != nil {
			return nil, err
		}
	case p.DuplicateView != nil:
		if err := duplicateView(top, *p.DuplicateView); err != nil {
			return nil, err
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

// setBaseFilters writes the global filters. In a managed kanban they follow the two system filters
// of the file; leaves equal to a system filter in spec are dropped.
func setBaseFilters(top *yaml.Node, spec *FilterSpec, managed bool, src []byte) error {
	if !managed {
		return setFilters(top, spec)
	}
	sys := systemPrefix(src)
	if len(sys) != 2 {
		return ErrSystemFilter
	}
	var count int
	n, err := spec.node(0, &count)
	if err != nil {
		return err
	}
	var user []*yaml.Node
	switch {
	case n == nil:
	case n.Kind == yaml.MappingNode && len(n.Content) == 2 && n.Content[0].Value == "and":
		user = n.Content[1].Content
	default:
		user = []*yaml.Node{n}
	}
	items := []*yaml.Node{encode(sys[0]), encode(sys[1])}
	for _, u := range user {
		if u.Kind == yaml.ScalarNode && (u.Value == sys[0] || u.Value == sys[1]) {
			continue
		}
		items = append(items, u)
	}
	and := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Content: items}
	mapSet(top, "filters", &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{encode("and"), and}})
	return nil
}

func viewsOf(top *yaml.Node) *yaml.Node {
	v := mapGet(top, "views")
	if v == nil || v.Kind != yaml.SequenceNode {
		return nil
	}
	return v
}

// viewNames returns the names of the views, to give a new one a name of its own.
func viewNames(views *yaml.Node) map[string]bool {
	out := map[string]bool{}
	for _, v := range views.Content {
		if v.Kind == yaml.MappingNode {
			if n := mapGet(v, "name"); n != nil {
				out[n.Value] = true
			}
		}
	}
	return out
}

func uniqueName(taken map[string]bool, name string) string {
	if !taken[name] {
		return name
	}
	for i := 2; ; i++ {
		if c := fmt.Sprintf("%s %d", name, i); !taken[c] {
			return c
		}
	}
}

// newViewDoc is the YAML of a view created by addView (keys in the order Obsidian writes them).
type newViewDoc struct {
	Type    string        `yaml:"type"`
	Name    string        `yaml:"name"`
	GroupBy *groupByDoc   `yaml:"groupBy,omitempty"`
	Order   []string      `yaml:"order,omitempty"`
	Kanban  *kanbanSeeded `yaml:"kanban,omitempty"`
}

type groupByDoc struct {
	Property  string `yaml:"property"`
	Direction string `yaml:"direction"`
}

type kanbanSeeded struct {
	Columns     []string `yaml:"columns"`
	DoneColumns []string `yaml:"doneColumns"`
}

func addView(top *yaml.Node, nv NewView) error {
	if !SupportedViewTypes[nv.Type] {
		return fmt.Errorf("invalid: view type %q is not supported", nv.Type)
	}
	views := viewsOf(top)
	if views == nil {
		views = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		mapSet(top, "views", views)
	}
	name := strings.TrimSpace(nv.Name)
	if name == "" {
		name = strings.ToUpper(nv.Type[:1]) + nv.Type[1:]
	}
	doc := newViewDoc{Type: nv.Type, Name: uniqueName(viewNames(views), name)}
	switch nv.Type {
	case "kanban":
		doc.GroupBy = &groupByDoc{Property: KanbanStatus, Direction: "ASC"}
		doc.Kanban = &kanbanSeeded{Columns: []string{"Todo", "Doing", "Done"}, DoneColumns: []string{"Done"}}
	case "table":
		doc.Order = []string{"file.name", "file.mtime"}
	default:
		doc.Order = []string{"file.name"}
	}
	views.Content = append(views.Content, encode(doc))
	return nil
}

func removeView(top *yaml.Node, idx int) error {
	views := viewsOf(top)
	if views == nil || idx < 0 || idx >= len(views.Content) {
		return fmt.Errorf("view %d does not exist", idx)
	}
	if len(views.Content) == 1 {
		return errors.New("invalid: the last view of a base cannot be removed")
	}
	views.Content = append(views.Content[:idx], views.Content[idx+1:]...)
	return nil
}

func duplicateView(top *yaml.Node, idx int) error {
	views := viewsOf(top)
	if views == nil || idx < 0 || idx >= len(views.Content) {
		return fmt.Errorf("view %d does not exist", idx)
	}
	src := views.Content[idx]
	if src.Kind != yaml.MappingNode {
		return errors.New("the view is not a mapping")
	}
	cp := cloneNode(src)
	name := "View " + fmt.Sprint(idx+1)
	if n := mapGet(src, "name"); n != nil && n.Value != "" {
		name = n.Value
	}
	mapSet(cp, "name", encode(uniqueName(viewNames(views), name+" copy")))
	views.Content = append(views.Content[:idx+1], append([]*yaml.Node{cp}, views.Content[idx+1:]...)...)
	return nil
}

// cloneNode deep-copies a YAML node. Anchors are dropped from the copy (a document may not define the
// same anchor twice); an alias keeps pointing at the original anchor.
func cloneNode(n *yaml.Node) *yaml.Node {
	c := *n
	c.Anchor = ""
	c.Content = make([]*yaml.Node, len(n.Content))
	for i, k := range n.Content {
		c.Content[i] = cloneNode(k)
	}
	return &c
}
