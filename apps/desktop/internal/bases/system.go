package bases

import (
	"errors"
	"path"
	"strings"

	"gopkg.in/yaml.v3"
)

// A managed kanban (ADR-0072, M34) is a .base created by "New kanban": a top-level marker
// ("clarae: {kind: kanban}", ignored by Obsidian) and two system filters at the head of the global
// "filters.and" list: the notes ("file.ext == 'md'") of the folder the base lives in
// ("file.path.contains(...)"). The folder is always derived from the current path of the file, so a
// base moved from outside the app still lists the notes of its new folder.

const (
	markerKey  = "clarae"
	markerKind = "kanban"
	// systemExt is the first system filter.
	systemExt = "file.ext == 'md'"
	// pathContainsPrefix opens the second system filter.
	pathContainsPrefix = "file.path.contains("
)

// ErrSystemFilter means an edit would change the marker or the system filters of a managed kanban.
var ErrSystemFilter = errors.New("the system filters of a kanban cannot be changed")

// LineRange is a range of lines, 1-based and inclusive.
type LineRange struct {
	From int `json:"from"`
	To   int `json:"to"`
}

// Managed reports whether src carries the marker of a managed kanban.
func Managed(src []byte) bool {
	var root yaml.Node
	if yaml.Unmarshal(src, &root) != nil {
		return false
	}
	top := topMapping(&root)
	return top != nil && markerOK(top)
}

func topMapping(root *yaml.Node) *yaml.Node {
	if root.Kind != yaml.DocumentNode || len(root.Content) == 0 || root.Content[0].Kind != yaml.MappingNode {
		return nil
	}
	return root.Content[0]
}

func markerOK(top *yaml.Node) bool {
	m := mapGet(top, markerKey)
	if m == nil || m.Kind != yaml.MappingNode {
		return false
	}
	k := mapGet(m, "kind")
	return k != nil && k.Kind == yaml.ScalarNode && k.Value == markerKind
}

// SystemFilters returns the two system filters of a base stored at basePath (vault-relative):
// the second names the folder of the base ("" at the root).
func SystemFilters(basePath string) []string {
	dir := path.Dir(strings.Trim(basePath, "/"))
	if dir == "." || dir == "/" {
		dir = ""
	}
	return []string{systemExt, pathContainsPrefix + jsonString(dir) + ")"}
}

// isExtFilter reports whether a leaf is the extension system filter, in either quoting.
func isExtFilter(src string) bool {
	s := strings.TrimSpace(src)
	return s == systemExt || s == `file.ext == "md"`
}

// isPathFilter reports whether a leaf looks like the folder system filter of any folder.
func isPathFilter(src string) bool {
	s := strings.TrimSpace(src)
	return strings.HasPrefix(s, pathContainsPrefix) && strings.HasSuffix(s, ")")
}

// systemPair returns the index of the first contiguous pair "extension filter, file.path.contains(...)"
// among leaves (non-leaf filters are "" and never match), or -1. At the head it is the system pair;
// one position lower it is the system pair of a user who typed a filter above it.
func systemPair(leaves []string) int {
	for i := 0; i+1 < len(leaves); i++ {
		if isExtFilter(leaves[i]) && isPathFilter(leaves[i+1]) {
			return i
		}
	}
	return -1
}

// userFilters returns the indices of leaves that belong to the user: what is left after dropping the
// (possibly stale) system pair found by systemPair and the exact copies of the current system
// filters sys anywhere. Any other file.path.contains(...) is the user's own.
func userFilters(leaves []string, sys []string) []int {
	pair := systemPair(leaves)
	var keep []int
	for i, s := range leaves {
		if (pair >= 0 && (i == pair || i == pair+1)) || (s != "" && (s == sys[0] || s == sys[1])) {
			continue
		}
		keep = append(keep, i)
	}
	return keep
}

// isSystemIndex reports whether index i of the global filters.and of top is one of the system pair.
func isSystemIndex(top *yaml.Node, i int) bool {
	f := mapGet(top, "filters")
	if f == nil || f.Kind != yaml.MappingNode || len(f.Content) != 2 || f.Content[0].Value != "and" ||
		f.Content[1].Kind != yaml.SequenceNode {
		return false
	}
	pair := systemPair(nodeLeaves(f.Content[1].Content))
	return pair >= 0 && (i == pair || i == pair+1)
}

func nodeLeaves(items []*yaml.Node) []string {
	out := make([]string, len(items))
	for i, n := range items {
		if n.Kind == yaml.ScalarNode {
			out[i] = n.Value
		}
	}
	return out
}

// EnforceSystem puts the marker and the two system filters of a base stored at basePath back in
// place: the marker first, the system filters at the head of filters.and, the user's global
// filters after them. A "filters" that is not an "and" is wrapped in one; copies of the system
// filters (also those of another folder, at the head) are dropped. src is returned untouched
// (changed false) when it is already right or is not a YAML mapping.
func EnforceSystem(src []byte, basePath string) (out []byte, changed bool) {
	var root yaml.Node
	if yaml.Unmarshal(src, &root) != nil {
		return src, false
	}
	top := topMapping(&root)
	if top == nil {
		return src, false
	}
	sys := SystemFilters(basePath)
	changed = enforceMarker(top)
	if enforceFilters(top, sys) {
		changed = true
	}
	if !changed {
		return src, false
	}
	res, err := render(&root)
	if err != nil {
		return src, false
	}
	return res, true
}

func enforceMarker(top *yaml.Node) bool {
	if markerOK(top) {
		return false
	}
	kind := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: markerKind}
	if m := mapGet(top, markerKey); m != nil && m.Kind == yaml.MappingNode {
		mapSet(m, "kind", kind)
		return true
	}
	val := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{
		{Kind: yaml.ScalarNode, Tag: "!!str", Value: "kind"}, kind,
	}}
	mapDel(top, markerKey)
	top.Content = append([]*yaml.Node{{Kind: yaml.ScalarNode, Tag: "!!str", Value: markerKey}, val}, top.Content...)
	return true
}

// enforceFilters rewrites top's "filters" so that its "and" starts with sys; it reports a change.
func enforceFilters(top *yaml.Node, sys []string) bool {
	cur := mapGet(top, "filters")
	var items []*yaml.Node
	switch {
	case cur == nil || (cur.Kind == yaml.ScalarNode && cur.Tag == "!!null"):
	case cur.Kind == yaml.MappingNode && len(cur.Content) == 2 && cur.Content[0].Value == "and":
		if cur.Content[1].Kind == yaml.SequenceNode {
			items = cur.Content[1].Content
		} else if cur.Content[1].Tag != "!!null" {
			items = []*yaml.Node{cur.Content[1]}
		}
	default:
		items = []*yaml.Node{cur} // any other shape stays intact as a user filter
	}
	want := []*yaml.Node{encode(sys[0]), encode(sys[1])}
	for _, i := range userFilters(nodeLeaves(items), sys) {
		want = append(want, items[i])
	}
	if cur != nil && cur.Kind == yaml.MappingNode && len(cur.Content) == 2 && cur.Content[0].Value == "and" &&
		cur.Content[1].Kind == yaml.SequenceNode && sameNodes(cur.Content[1].Content, want) {
		return false
	}
	and := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Content: want}
	val := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{encode("and"), and}}
	if cur != nil && cur.Kind == yaml.MappingNode && len(cur.Content) == 2 && cur.Content[0].Value == "and" {
		cur.Content[1] = and // keep the comments of the mapping
		return true
	}
	if cur == nil && len(top.Content) >= 2 && top.Content[0].Value == markerKey {
		// A new "filters" goes right after the marker, before the views.
		top.Content = append(top.Content[:2], append([]*yaml.Node{encode("filters"), val}, top.Content[2:]...)...)
		return true
	}
	mapSet(top, "filters", val)
	return true
}

// sameNodes compares two lists of nodes: scalars by value, anything else by identity.
func sameNodes(a, b []*yaml.Node) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] == b[i] {
			continue
		}
		if a[i].Kind != yaml.ScalarNode || b[i].Kind != yaml.ScalarNode || a[i].Value != b[i].Value {
			return false
		}
	}
	return true
}

// RewriteSystemPath returns src with the system filters of a managed kanban rewritten for its new
// location newBasePath; src is returned as it is when it is not a managed kanban or already right.
// It is a pure function (no I/O), used by the rename planner.
func RewriteSystemPath(src []byte, newBasePath string) ([]byte, bool) {
	if !Managed(src) {
		return src, false
	}
	return EnforceSystem(src, newBasePath)
}

// ProtectedLines returns the lines of src the editor must lock: the marker and the two system
// filters. It is nil for a base that is not managed.
func ProtectedLines(src []byte) []LineRange {
	var root yaml.Node
	if yaml.Unmarshal(src, &root) != nil {
		return nil
	}
	top := topMapping(&root)
	if top == nil || !markerOK(top) {
		return nil
	}
	out := []LineRange{}
	for i := 0; i+1 < len(top.Content); i += 2 {
		if top.Content[i].Value == markerKey {
			out = append(out, LineRange{From: top.Content[i].Line, To: lastLine(top.Content[i+1])})
		}
	}
	if f := mapGet(top, "filters"); f != nil && f.Kind == yaml.MappingNode && len(f.Content) == 2 &&
		f.Content[0].Value == "and" && f.Content[1].Kind == yaml.SequenceNode {
		items := f.Content[1].Content
		if p := systemPair(nodeLeaves(items)); p >= 0 {
			for _, n := range items[p : p+2] {
				out = append(out, LineRange{From: n.Line, To: lastLine(n)})
			}
		}
	}
	return out
}

func lastLine(n *yaml.Node) int {
	last := n.Line
	for _, c := range n.Content {
		if l := lastLine(c); l > last {
			last = l
		}
	}
	if n.Kind == yaml.ScalarNode {
		last += strings.Count(n.Value, "\n")
	}
	return last
}

// systemPrefix returns the system pair of a managed document's filters.and (the extension filter and
// the folder filter, first contiguous occurrence), when present.
func systemPrefix(src []byte) []string {
	var root yaml.Node
	if yaml.Unmarshal(src, &root) != nil {
		return nil
	}
	top := topMapping(&root)
	if top == nil {
		return nil
	}
	var out []string
	if f := mapGet(top, "filters"); f != nil && f.Kind == yaml.MappingNode && len(f.Content) == 2 &&
		f.Content[0].Value == "and" && f.Content[1].Kind == yaml.SequenceNode {
		items := f.Content[1].Content
		if p := systemPair(nodeLeaves(items)); p >= 0 {
			out = append(out, items[p].Value, items[p+1].Value)
		}
	}
	return out
}

// systemUnchanged reports whether the marker and the system prefix of before and after agree.
func systemUnchanged(before, after []byte) bool {
	if Managed(before) != Managed(after) {
		return false
	}
	a, b := systemPrefix(before), systemPrefix(after)
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// effectiveFilters returns the global filters of a managed base stored at basePath: the system
// filters computed from the current path, then the user's, whatever copies the file holds.
func (b *Base) effectiveFilters(basePath string) *FilterNode {
	if !b.Managed || basePath == "" {
		return b.Filters
	}
	var children []*FilterNode
	switch {
	case b.Filters == nil:
	case b.Filters.Op == "and":
		children = b.Filters.Children
	default:
		children = []*FilterNode{b.Filters}
	}
	sys := SystemFilters(basePath)
	out := &FilterNode{Op: "and"}
	for _, s := range sys {
		e, err := ParseExpr(s)
		if err != nil {
			return b.Filters
		}
		out.Children = append(out.Children, &FilterNode{Op: "expr", Src: s, Expr: e})
	}
	leaves := make([]string, len(children))
	for i, c := range children {
		if c.Op == "expr" {
			leaves[i] = c.Src
		}
	}
	for _, i := range userFilters(leaves, sys) {
		out.Children = append(out.Children, children[i])
	}
	return out
}

// GlobalFilters returns the global filters of the base as they apply when it is stored at
// basePath: for a managed kanban the system filters are derived from that path.
func (b *Base) GlobalFilters(basePath string) *FilterNode { return b.effectiveFilters(basePath) }
