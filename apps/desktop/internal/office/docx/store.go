package docx

import "strconv"

// entry is the raw XML an opaque token stands for: fragments the engine does not model (unknown
// run or paragraph properties, fields, bookmarks, content controls...), and the attributes of the
// element they belong to (revision ids, tgtFrame...). The fragments are kept as they were read and
// are never modified; the writer clones them into the output.
type entry struct {
	nodes []*xnode
	attrs []xattr
	span  int        // for a table cell: its gridSpan when it was read
	fld   *fieldInfo // for a modelled field
	// conts are the vertical-merge continuation cells below a table cell, in row order: what the
	// reader folded into the origin cell (cell properties, attributes, paragraphs that hold
	// bookmarks, fields or comment anchors) and the writer puts back on the continuation cells.
	conts []*contCell
}

// contCell is one continuation cell of a vertical merge as it was read.
type contCell struct {
	attrs   []xattr
	nodes   []*xnode // tcPr children except gridSpan and vMerge
	content []*xnode // the cell's blocks
}

// store is the table of the opaque tokens of a session. Tokens are "o1", "o2"... in the order the
// reader meets them. The frontend only carries them in the "opaque" attribute of nodes and marks.
type store struct {
	m      map[string]*entry
	shared map[string]string // serialized entry -> token, for the entries marks share
	n      int
}

func newStore() *store {
	return &store{m: map[string]*entry{}, shared: map[string]string{}}
}

// add registers an entry under a new token.
func (s *store) add(e *entry) string {
	s.n++
	tok := "o" + strconv.Itoa(s.n)
	s.m[tok] = e
	return tok
}

// addShared registers an entry, or returns the token of an identical one: runs with the same extra
// properties share a token, so that their text nodes stay mergeable.
func (s *store) addShared(e *entry) string {
	key := entryKey(e)
	if tok, ok := s.shared[key]; ok {
		return tok
	}
	tok := s.add(e)
	s.shared[key] = tok
	return tok
}

func (s *store) get(tok string) *entry {
	if tok == "" {
		return nil
	}
	return s.m[tok]
}

func entryKey(e *entry) string {
	var b = make([]byte, 0, 256)
	for _, a := range e.attrs {
		b = append(b, a.Prefix...)
		b = append(b, ':')
		b = append(b, a.Local...)
		b = append(b, '=')
		b = append(b, a.Value...)
		b = append(b, 0)
	}
	for _, n := range e.nodes {
		b = append(b, serialize(n)...)
		b = append(b, 1)
	}
	return string(b)
}
