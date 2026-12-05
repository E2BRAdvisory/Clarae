package docx

import (
	"bytes"
	"encoding/json"
	"math"
	"sort"
)

// Node types of the ProseMirror schema (schema.md is the contract with the frontend).
const (
	NodeDoc         = "doc"
	NodeParagraph   = "paragraph"
	NodeHeading     = "heading"
	NodeBulletList  = "bullet_list"
	NodeOrderedList = "ordered_list"
	NodeListItem    = "list_item"
	NodeTable       = "table"
	NodeTableRow    = "table_row"
	NodeTableCell   = "table_cell"
	NodeImage       = "image"
	NodeHardBreak   = "hard_break"
	NodePageBreak   = "page_break"
	NodeTab         = "tab"
	NodeText        = "text"
	NodeOpaqueIn    = "opaque_inline"
	NodeOpaqueBlock = "opaque_block"
	NodeField       = "field"
	// NodeCommentAnchor is a comment anchored at a point (a collapsed range, or only a reference).
	NodeCommentAnchor = "comment_anchor"
	NodeFootnoteRef   = "footnote_ref"
	NodeEndnoteRef    = "endnote_ref"
)

// Mark types.
const (
	MarkLink         = "link"
	MarkInsertion    = "insertion"
	MarkDeletion     = "deletion"
	MarkComment      = "comment"
	MarkBold         = "bold"
	MarkItalic       = "italic"
	MarkUnderline    = "underline"
	MarkStrike       = "strike"
	MarkSup          = "sup"
	MarkSub          = "sub"
	MarkColor        = "color"
	MarkHighlight    = "highlight"
	MarkFontSize     = "fontSize"
	MarkFontFamily   = "fontFamily"
	MarkLang         = "lang"
	MarkFormatChange = "formatChange"
	MarkOpaque       = "opaque"
)

var markRank = map[string]int{
	MarkLink: 0, MarkInsertion: 1, MarkDeletion: 2, MarkComment: 3, MarkBold: 4, MarkItalic: 5, MarkUnderline: 6,
	MarkStrike: 7, MarkSup: 8, MarkSub: 9, MarkColor: 10, MarkHighlight: 11, MarkFontSize: 12,
	MarkFontFamily: 13, MarkLang: 14, MarkFormatChange: 15, MarkOpaque: 16,
}

// Node is a ProseMirror node in its JSON form (Node.toJSON).
type Node struct {
	Type    string         `json:"type"`
	Attrs   map[string]any `json:"attrs,omitempty"`
	Content []*Node        `json:"content,omitempty"`
	Marks   []Mark         `json:"marks,omitempty"`
	Text    string         `json:"text,omitempty"`
}

// Mark is a ProseMirror mark in its JSON form.
type Mark struct {
	Type  string         `json:"type"`
	Attrs map[string]any `json:"attrs,omitempty"`
}

func (n *Node) str(key string) string {
	if n == nil || n.Attrs == nil {
		return ""
	}
	s, _ := n.Attrs[key].(string)
	return s
}

func (n *Node) num(key string) (float64, bool) {
	if n == nil || n.Attrs == nil {
		return 0, false
	}
	switch v := n.Attrs[key].(type) {
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, false
		}
		return v, true
	case int:
		return float64(v), true
	}
	return 0, false
}

func (n *Node) intAttr(key string, def int) int {
	v, ok := n.num(key)
	if !ok || v < math.MinInt32 || v > math.MaxInt32 {
		return def
	}
	return int(v)
}

func (n *Node) set(key string, v any) {
	if n.Attrs == nil {
		n.Attrs = map[string]any{}
	}
	n.Attrs[key] = v
}

func (m Mark) str(key string) string {
	s, _ := m.Attrs[key].(string)
	return s
}

func (m Mark) num(key string) (float64, bool) {
	v, ok := m.Attrs[key].(float64)
	if !ok || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

func newMark(typ string, kv ...any) Mark {
	m := Mark{Type: typ}
	for i := 0; i+1 < len(kv); i += 2 {
		if m.Attrs == nil {
			m.Attrs = map[string]any{}
		}
		m.Attrs[kv[i].(string)] = kv[i+1]
	}
	return m
}

// sortMarks puts the marks in the canonical order of schema.md.
func sortMarks(ms []Mark) {
	sort.SliceStable(ms, func(i, j int) bool { return markRank[ms[i].Type] < markRank[ms[j].Type] })
}

func markKey(m Mark) string {
	b, _ := json.Marshal(m)
	return string(b)
}

func marksEqual(a, b []Mark) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Type != b[i].Type || markKey(a[i]) != markKey(b[i]) {
			return false
		}
	}
	return true
}

func findMark(ms []Mark, typ string) (Mark, bool) {
	for _, m := range ms {
		if m.Type == typ {
			return m, true
		}
	}
	return Mark{}, false
}

// coalesce merges adjacent text nodes that carry the same marks.
func coalesce(in []*Node) []*Node {
	out := make([]*Node, 0, len(in))
	for _, n := range in {
		if n.Type == NodeText && len(out) > 0 {
			last := out[len(out)-1]
			if last.Type == NodeText && marksEqual(last.Marks, n.Marks) {
				last.Text += n.Text
				continue
			}
		}
		out = append(out, n)
	}
	return out
}

// maxDocDepth bounds the nesting the writer accepts.
const maxDocDepth = 128

// maxJSONDepth bounds the nesting of the document JSON Save reads.
const maxJSONDepth = 200

// canonicalize puts a document in the form two equal documents share: null attributes and attributes
// at their default (colspan and rowspan 1) removed, marks in schema order. ProseMirror's toJSON writes
// every attribute, defaults and nulls included, so a document the user did not touch only compares
// equal to what Open produced after this. It fails for a document nested deeper than maxJSONDepth.
func canonicalize(n *Node, depth int) error {
	if n == nil {
		return invalid("null node")
	}
	if depth > maxJSONDepth {
		return invalid("the document is nested deeper than %d levels", maxJSONDepth)
	}
	n.Attrs = cleanAttrs(n.Attrs)
	for i := range n.Marks {
		n.Marks[i].Attrs = cleanAttrs(n.Marks[i].Attrs)
	}
	if len(n.Marks) > 1 {
		sortMarks(n.Marks)
	}
	for _, c := range n.Content {
		if err := canonicalize(c, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func cleanAttrs(a map[string]any) map[string]any {
	for k, v := range a {
		switch x := v.(type) {
		case nil:
			delete(a, k)
		case float64:
			if x == 1 && (k == "colspan" || k == "rowspan") {
				delete(a, k)
			}
		case int:
			if x == 1 && (k == "colspan" || k == "rowspan") {
				delete(a, k)
			}
		case bool:
			// A false flag is the default: the attribute is absent in what Open returns.
			if !x && defaultFalse[k] {
				delete(a, k)
			}
		case map[string]any:
			if len(cleanAttrs(x)) == 0 {
				delete(a, k)
			}
		case []any:
			if len(x) == 0 {
				delete(a, k)
				continue
			}
			for _, e := range x {
				if m, ok := e.(map[string]any); ok {
					cleanAttrs(m)
				}
			}
		}
	}
	if len(a) == 0 {
		return nil
	}
	return a
}

// defaultFalse are the boolean attributes whose false is the same as being absent.
var defaultFalse = map[string]bool{
	"keepNext": true, "keepLines": true, "pageBreakBefore": true, "anchored": true, "header": true,
	"move": true,
}

// hasColwidth tells whether any table cell of the tree states a colwidth.
func hasColwidth(n *Node) bool {
	if n == nil {
		return false
	}
	if n.Type == NodeTableCell {
		if _, ok := n.Attrs["colwidth"]; ok {
			return true
		}
	}
	for _, c := range n.Content {
		if hasColwidth(c) {
			return true
		}
	}
	return false
}

func stripColwidth(n *Node) {
	if n.Type == NodeTableCell && n.Attrs != nil {
		delete(n.Attrs, "colwidth")
		n.Attrs = cleanAttrs(n.Attrs)
	}
	for _, c := range n.Content {
		stripColwidth(c)
	}
}

// sameWithoutColwidth tells whether the saved document is the baseline but for the column widths: a
// frontend whose table cells do not carry colwidth cannot return them, and that is not an edit.
func sameWithoutColwidth(doc *Node, canon []byte, baseline []byte) bool {
	cw := !hasColwidth(doc) && bytes.Contains(baseline, []byte(`"colwidth"`))
	// A frontend whose schema does not declare the "sect" attribute drops it: not an edit either.
	sc := !hasSectAttr(doc) && bytes.Contains(baseline, []byte(`"sect":`))
	if !cw && !sc {
		return false
	}
	var base Node
	if err := json.Unmarshal(baseline, &base); err != nil {
		return false
	}
	if cw {
		stripColwidth(&base)
	}
	if sc {
		stripSectAttr(&base)
	}
	b, err := json.Marshal(&base)
	return err == nil && bytes.Equal(b, canon)
}

func hasSectAttr(n *Node) bool {
	if n == nil {
		return false
	}
	if n.str("sect") != "" {
		return true
	}
	for _, c := range n.Content {
		if hasSectAttr(c) {
			return true
		}
	}
	return false
}

func stripSectAttr(n *Node) {
	if n.Attrs != nil {
		if _, ok := n.Attrs["sect"]; ok {
			delete(n.Attrs, "sect")
			n.Attrs = cleanAttrs(n.Attrs)
		}
	}
	for _, c := range n.Content {
		stripSectAttr(c)
	}
}

func isInlineType(t string) bool {
	switch t {
	case NodeText, NodeImage, NodeHardBreak, NodePageBreak, NodeTab, NodeOpaqueIn, NodeField,
		NodeCommentAnchor, NodeFootnoteRef, NodeEndnoteRef:
		return true
	}
	return false
}
