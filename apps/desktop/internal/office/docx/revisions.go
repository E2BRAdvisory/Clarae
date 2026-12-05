package docx

import (
	"regexp"
	"strconv"
)

// Tracked changes (ADR-0076, schema.md): w:ins, w:del, w:moveFrom and w:moveTo are the marks
// "insertion" and "deletion" (id, author, date, move, opaque); a changed run format (w:rPrChange) is the
// mark "formatChange" with the marks the run had before; a changed paragraph format (w:pPrChange) is the
// paragraph attribute "formatChange"; an inserted or deleted table row (w:trPr/w:ins, w:del) is the
// "revision" attribute of its table_row. Everything else a revision can be (section, table, cell and
// grid changes) is not modelled and keeps the document read-only (ReasonRevisions).

const (
	maxMarksBefore = 64
	maxAnnoID      = 1<<31 - 1
)

var dateRe = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]+)?(Z|[+-][0-9]{2}:[0-9]{2})?$`)

// validDate tells whether s is an xsd:dateTime in the form Word writes; anything else is not written.
func validDate(s string) bool { return len(s) <= 40 && dateRe.MatchString(s) }

// extraRevAttrs are the attributes of a revision element other than id, author and date.
func extraRevAttrs(k *xnode) []xattr {
	var out []xattr
	for _, a := range k.Attr {
		if a.Prefix == "xmlns" || (a.Prefix == "" && a.Local == "xmlns") {
			continue
		}
		if (a.NS == nsW || a.NS == "") && (a.Local == "id" || a.Local == "author" || a.Local == "date") {
			continue
		}
		out = append(out, a)
	}
	return out
}

// revisionAttrs reads the common attributes of a revision element into a map.
func (r *reader) revisionAttrs(k *xnode) map[string]any {
	m := map[string]any{}
	for _, n := range []string{"id", "author", "date"} {
		if v, ok := k.wattr(n); ok {
			m[n] = v
		}
	}
	if ex := extraRevAttrs(k); len(ex) > 0 {
		m["opaque"] = r.st.addShared(&entry{attrs: ex})
	}
	return m
}

// revisionMark makes the mark of a w:ins, w:del, w:moveFrom or w:moveTo.
func (r *reader) revisionMark(k *xnode) Mark {
	typ := MarkInsertion
	if k.Local == "del" || k.Local == "moveFrom" {
		typ = MarkDeletion
	}
	m := Mark{Type: typ, Attrs: r.revisionAttrs(k)}
	if k.Local == "moveFrom" || k.Local == "moveTo" {
		m.Attrs["move"] = true
	}
	if len(m.Attrs) == 0 {
		m.Attrs = nil
	}
	return m
}

// marksToAny is the JSON form of marks that a mark attribute can hold ("before" of a formatChange).
func marksToAny(ms []Mark) []any {
	out := make([]any, 0, len(ms))
	for _, m := range ms {
		e := map[string]any{"type": m.Type}
		if len(m.Attrs) > 0 {
			e["attrs"] = copyMap(m.Attrs)
		}
		out = append(out, e)
	}
	return out
}

// anyToMarks reads marksToAny back, ignoring anything that is not a run-format mark.
func anyToMarks(v any) []Mark {
	list, _ := v.([]any)
	var out []Mark
	for _, e := range list {
		em, ok := e.(map[string]any)
		if !ok || len(out) >= maxMarksBefore {
			continue
		}
		typ, _ := em["type"].(string)
		switch typ {
		case "", MarkLink, MarkInsertion, MarkDeletion, MarkComment, MarkFormatChange:
			continue
		}
		m := Mark{Type: typ}
		if a, ok := em["attrs"].(map[string]any); ok {
			m.Attrs = a
		}
		out = append(out, m)
	}
	sortMarks(out)
	return out
}

// formatChangeMark models a w:rPrChange: it has to hold nothing but the previous w:rPr.
func (r *reader) formatChangeMark(c *xnode) (Mark, bool) {
	for _, k := range c.Kids {
		if k.isText() || !k.is(nsW, "rPr") {
			return Mark{}, false
		}
	}
	attrs := r.revisionAttrs(c)
	if before := r.runMarks(c.child(nsW, "rPr"), nil); len(before) > 0 {
		attrs["before"] = marksToAny(before)
	}
	return Mark{Type: MarkFormatChange, Attrs: attrs}, true
}

// takePPrChange removes a modelled w:pPrChange from the leftover children of a w:pPr and returns the
// attribute that stands for it.
func (r *reader) takePPrChange(rest []*xnode) ([]*xnode, map[string]any) {
	for i, c := range rest {
		if !c.is(nsW, "pPrChange") {
			continue
		}
		inner := c.child(nsW, "pPr")
		if inner == nil || len(c.elems()) != 1 {
			return rest, nil
		}
		attrs := r.revisionAttrs(c)
		before := map[string]any{}
		pp := parsePPr(inner)
		if pp.style != "" {
			before["style"] = pp.style
		}
		for k, v := range pp.attrMap() {
			before[k] = v
		}
		left := append([]*xnode(nil), pp.rest...)
		if pp.numNode != nil {
			left = append(left, pp.numNode)
		}
		if len(left) > 0 {
			before["opaque"] = r.st.add(&entry{nodes: left})
		}
		attrs["before"] = before
		out := append(append([]*xnode(nil), rest[:i]...), rest[i+1:]...)
		return out, attrs
	}
	return rest, nil
}

// splitTrPr takes the w:ins and w:del of a row's w:trPr out of it: the row revision and the trPr
// without them.
func (r *reader) splitTrPr(trPr *xnode) (*xnode, map[string]any) {
	var rev map[string]any
	var kept []*xnode
	for _, k := range trPr.Kids {
		if !k.isText() && rev == nil && (k.is(nsW, "ins") || k.is(nsW, "del")) && len(k.Kids) == 0 {
			rev = r.revisionAttrs(k)
			if k.Local == "ins" {
				rev["type"] = MarkInsertion
			} else {
				rev["type"] = MarkDeletion
			}
			continue
		}
		kept = append(kept, k)
	}
	if rev == nil {
		return trPr, nil
	}
	c := *trPr
	c.Kids = kept
	return &c, rev
}

// revID is the w:id to write for a revision mark: the one it has when it is a valid number nobody
// used in this save yet, else a fresh one.
func (w *writer) revID(attrs map[string]any) string {
	if w.revUsed == nil {
		w.revUsed = map[int]bool{}
	}
	if s, _ := attrs["id"].(string); s != "" {
		if v, ok := atoiStrict(s); ok && v >= 0 && v <= maxAnnoID && !w.revUsed[v] && strconv.Itoa(v) == s {
			w.revUsed[v] = true
			return s
		}
	}
	for {
		w.nextRev++
		if !w.revUsed[w.nextRev] && w.nextRev <= maxAnnoID {
			w.revUsed[w.nextRev] = true
			return strconv.Itoa(w.nextRev)
		}
	}
}

func okText(s string, max int) bool { return len(s) <= max && !hasControl(s) }

// revAttrs makes the attributes id, author and date (and the extras the revision was read with).
func (w *writer) revAttrs(e *xnode, attrs map[string]any) {
	author, _ := attrs["author"].(string)
	if author == "" || !okText(author, 255) {
		author = "Unknown"
	}
	e.Attr = append(e.Attr,
		xattr{Prefix: w.b.apfx, Local: "id", NS: nsW, Value: w.revID(attrs)},
		xattr{Prefix: w.b.apfx, Local: "author", NS: nsW, Value: author})
	if d, _ := attrs["date"].(string); validDate(d) {
		e.Attr = append(e.Attr, xattr{Prefix: w.b.apfx, Local: "date", NS: nsW, Value: d})
	}
	if tok, _ := attrs["opaque"].(string); tok != "" {
		if en := w.s.st.get(tok); en != nil {
			for _, a := range en.attrs {
				if a.Local != "id" && a.Local != "author" && a.Local != "date" {
					e.Attr = append(e.Attr, a)
				}
			}
		}
	}
}

// revisionEl wraps body in the w:ins or w:del (w:moveTo, w:moveFrom) of the mark m.
func (w *writer) revisionEl(m Mark, del bool, body []*xnode) *xnode {
	moved, _ := m.Attrs["move"].(bool)
	local := "ins"
	switch {
	case del && moved:
		local = "moveFrom"
	case del:
		local = "del"
	case moved:
		local = "moveTo"
	}
	e := w.b.el(local)
	w.revAttrs(e, m.Attrs)
	e.Kids = body
	if del {
		for _, k := range body {
			delTextify(k)
		}
	}
	return e
}

// delTextify turns the text of a deleted run into w:delText (and w:instrText into w:delInstrText).
func delTextify(x *xnode) {
	x.walk(func(e *xnode) {
		if e.NS == nsW {
			switch e.Local {
			case "t":
				e.Local = "delText"
			case "instrText":
				e.Local = "delInstrText"
			}
		}
	})
}

// rPrChangeEl makes the w:rPrChange of a formatChange mark.
func (w *writer) rPrChangeEl(m Mark) *xnode {
	e := w.b.el("rPrChange")
	w.revAttrs(e, m.Attrs)
	inner := w.rPr(anyToMarks(m.Attrs["before"]))
	if inner == nil {
		inner = w.b.el("rPr")
	}
	e.Kids = []*xnode{inner}
	return e
}

// pPrChangeEl makes the w:pPrChange of the paragraph attribute formatChange (nil when it is not one).
func (w *writer) pPrChangeEl(fc map[string]any) *xnode {
	before, _ := fc["before"].(map[string]any)
	e := w.b.el("pPrChange")
	w.revAttrs(e, fc)
	var kids []ranked
	if st, _ := before["style"].(string); st != "" && w.s.styles.byID[st] != nil {
		kids = append(kids, ranked{pPrRank.of(w.b.el("pStyle")), w.b.el("pStyle", "val", st)})
	}
	pk, wrote := buildPPr(w.b, before)
	kids = append(kids, pk...)
	if tok, _ := before["opaque"].(string); tok != "" {
		if en := w.s.st.get(tok); en != nil {
			for _, x := range en.nodes {
				if x.NS == nsW && (wrote[x.Local] || x.Local == "pStyle") {
					continue
				}
				kids = append(kids, ranked{pPrRank.of(x), x.clone()})
			}
		}
	}
	e.Kids = []*xnode{w.b.with(w.b.el("pPr"), orderedKids(kids)...)}
	return e
}

// rowRevisionEl makes the w:ins or w:del of the "revision" attribute of a table_row.
func (w *writer) rowRevisionEl(rev map[string]any) *xnode {
	local := "ins"
	if t, _ := rev["type"].(string); t == MarkDeletion {
		local = "del"
	} else if t != MarkInsertion {
		return nil
	}
	e := w.b.el(local)
	w.revAttrs(e, rev)
	return e
}
