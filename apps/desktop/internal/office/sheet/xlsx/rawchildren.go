package xlsx

import "bytes"

// RawChildren returns the XML of every child of the sheet part with the name (conditionalFormatting
// can repeat), copied, in document order.
func (s *Sheet) RawChildren(name string) [][]byte {
	if s.doc == nil {
		return nil
	}
	var out [][]byte
	for _, c := range s.doc.children {
		if c.name == name {
			out = append(out, append([]byte(nil), c.raw...))
		}
	}
	return out
}

// SetRawChildren replaces all the children of the sheet part with the name by the fragments (none
// removes them) and puts them where the schema wants them.
func (s *Sheet) SetRawChildren(name string, raws [][]byte) {
	if s.doc == nil {
		return
	}
	if rawChildrenEqual(s.RawChildren(name), raws) {
		return
	}
	kept := make([]*rawChild, 0, len(s.doc.children)+len(raws))
	at := -1
	for _, c := range s.doc.children {
		if c.name == name {
			if at < 0 {
				at = len(kept)
			}
			continue
		}
		kept = append(kept, c)
	}
	nc := make([]*rawChild, len(raws))
	for i, r := range raws {
		nc[i] = &rawChild{name: name, raw: append([]byte(nil), r...)}
	}
	if at < 0 {
		rank := sheetRank[name]
		at = len(kept)
		for i, c := range kept {
			if rr, ok := sheetRank[c.name]; ok && rr > rank {
				at = i
				break
			}
		}
	}
	out := append(append(append([]*rawChild(nil), kept[:at]...), nc...), kept[at:]...)
	s.doc.children = out
	s.Dirty = true
}

func rawChildrenEqual(a, b [][]byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !bytes.Equal(a[i], b[i]) {
			return false
		}
	}
	return true
}

// rawFirst returns the first child with the name without copying (nil if none).
func (s *Sheet) rawFirst(name string) []byte {
	if s.doc == nil {
		return nil
	}
	if c := s.doc.child(name); c != nil {
		return c.raw
	}
	return nil
}

// RewriteRawFormulas applies fFn to the formulas kept as raw XML (conditional formatting, data
// validation) of the sheet and reports whether anything changed.
func (s *Sheet) RewriteRawFormulas(fFn func(string) string) bool {
	if s.doc == nil {
		return false
	}
	changed := false
	for _, ch := range s.doc.children {
		switch ch.name {
		case "conditionalFormatting", "dataValidations":
			raw := rewriteRefs(ch.raw, nil, fFn)
			if !bytes.Equal(raw, ch.raw) {
				ch.raw = raw
				changed = true
			}
		}
	}
	if changed {
		s.Dirty = true
	}
	return changed
}
