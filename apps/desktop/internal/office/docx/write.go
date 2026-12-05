package docx

import (
	"math"
	"strconv"
	"strings"

	"clarae/apps/desktop/internal/office/opc"
)

// writer turns ProseMirror nodes back into the DOM of document.xml, putting the opaque fragments in
// place.
type writer struct {
	s    *Session
	root *xnode // the document root being built (a copy: declarations may be added)
	b    builder

	rels      []opc.Relationship
	relsDirty bool
	reserved  []string            // relationship ids kept out of the package (the session stash)
	restored  map[string]struct{} // stashed pictures this save brings back
	usedOnce  map[string]bool
	usedRuns  map[string]bool
	usedImgs  map[string]bool
	nextDocPr int
	rPfx      string
	usable    int  // usable page width in twips
	noImages  bool // a header or footer: an image node cannot be written there

	revUsed map[int]bool // the ids of the revisions written in this save
	nextRev int
	// Comment range markers to write before and after a node (w:id values), and the ids of the notes.
	cStart, cEnd map[*Node][]string
	noteMap      map[string]map[string]string // kind -> id of the frontend -> w:id
	noteSeen     map[string]map[string]bool   // kind -> w:id of the references written
	noteNew      map[string]map[string]bool   // kind -> w:id of the notes the editor made

	sec     *secPlan        // the section edits of this save (the body writer only)
	secUsed map[string]bool // sections whose w:sectPr was written already
	secBack map[string]bool
	secOut  map[string]*xnode // the edited w:sectPr written, by section
}

var pPrRank = rankTable("rPr", "pStyle", "keepNext", "keepLines", "pageBreakBefore", "framePr", "widowControl", "numPr",
	"suppressLineNumbers", "pBdr", "shd", "tabs", "suppressAutoHyphens", "kinsoku", "wordWrap", "overflowPunct",
	"topLinePunct", "autoSpaceDE", "autoSpaceDN", "bidi", "adjustRightInd", "snapToGrid", "spacing", "ind",
	"contextualSpacing", "mirrorIndents", "suppressOverlap", "jc", "textDirection", "textAlignment",
	"textboxTightWrap", "outlineLvl", "divId", "cnfStyle", "rPr", "sectPr", "pPrChange")

var rPrRank = rankTable("lang", "rStyle", "rFonts", "b", "bCs", "i", "iCs", "caps", "smallCaps", "strike", "dstrike", "outline",
	"shadow", "emboss", "imprint", "noProof", "snapToGrid", "vanish", "webHidden", "color", "spacing", "w", "kern",
	"position", "sz", "szCs", "highlight", "u", "effect", "bdr", "shd", "fitText", "vertAlign", "rtl", "cs", "em",
	"lang", "eastAsianLayout", "specVanish", "oMath", "rPrChange")

var tcPrRank = rankTable("vAlign", "cnfStyle", "tcW", "gridSpan", "hMerge", "vMerge", "tcBorders", "shd", "noWrap", "tcMar",
	"textDirection", "tcFitText", "vAlign", "hideMark", "headers", "cellIns", "cellDel", "cellMerge", "tcPrChange")

type ranks struct {
	m       map[string]int
	unknown int
}

func rankTable(unknownAt string, names ...string) ranks {
	r := ranks{m: map[string]int{}}
	for i, n := range names {
		r.m[n] = i
	}
	r.unknown = r.m[unknownAt]
	return r
}

// of is the position of a child in its parent; an unknown one goes late but before the trailing
// revision and extension elements.
func (r ranks) of(n *xnode) int {
	if n.NS == nsW {
		if v, ok := r.m[n.Local]; ok {
			return v
		}
	}
	return r.unknown
}

type ranked struct {
	rank int
	n    *xnode
}

// ordered sorts stably by rank.
func orderedKids(items []ranked) []*xnode {
	for i := 1; i < len(items); i++ {
		for j := i; j > 0 && items[j-1].rank > items[j].rank; j-- {
			items[j-1], items[j] = items[j], items[j-1]
		}
	}
	out := make([]*xnode, len(items))
	for i, it := range items {
		out[i] = it.n
	}
	return out
}

func (w *writer) rp() string {
	if w.rPfx == "" {
		w.rPfx = declarePrefix(w.root, nsR, "r")
	}
	return w.rPfx
}

type numRef struct {
	id  string
	lvl int
}

func (w *writer) blocks(nodes []*Node, depth int) ([]*xnode, error) {
	if depth > maxDocDepth {
		return nil, invalid("the document is nested deeper than %d levels", maxDocDepth)
	}
	var out []*xnode
	for _, n := range nodes {
		if n == nil {
			return nil, invalid("null node")
		}
		switch n.Type {
		case NodeParagraph, NodeHeading:
			p, err := w.paragraph(n, nil, depth+1)
			if err != nil {
				return nil, err
			}
			out = append(out, p)
		case NodeBulletList, NodeOrderedList:
			ls, err := w.list(n, "", -1, depth+1)
			if err != nil {
				return nil, err
			}
			out = append(out, ls...)
		case NodeTable:
			t, err := w.table(n, depth+1)
			if err != nil {
				return nil, err
			}
			out = append(out, t)
		case NodeOpaqueBlock:
			e := w.s.st.get(n.str("opaque"))
			if e == nil || w.usedOnce[n.str("opaque")] {
				continue
			}
			w.usedOnce[n.str("opaque")] = true
			for _, x := range e.nodes {
				out = append(out, x.clone())
			}
		default:
			return nil, invalid("a %q node cannot be a block", n.Type)
		}
	}
	return out, nil
}

func (w *writer) emptyP() *xnode { return w.b.el("p") }

func (w *writer) paragraph(n *Node, num *numRef, depth int) (*xnode, error) {
	if depth > maxDocDepth {
		return nil, invalid("the document is nested deeper than %d levels", maxDocDepth)
	}
	styles := w.s.styles
	style := n.str("style")
	if n.Type == NodeHeading {
		level := min(max(n.intAttr("level", 1), 1), 6)
		if style == "" || styles.headingLevel(style) != level {
			id, _ := styles.styleForHeading(level, builderFor(styles.root, w.b))
			style = id
		}
	} else if style != "" && styles.headingLevel(style) > 0 {
		style = ""
	}
	if style != "" && styles.root != nil && styles.byID[style] == nil {
		style = "" // a style the document does not define: Word would fall back to Normal anyway
	}
	var kids []ranked
	add := func(x *xnode) { kids = append(kids, ranked{pPrRank.of(x), x}) }
	if style != "" {
		add(w.b.el("pStyle", "val", style))
	}
	if num != nil {
		add(w.b.with(w.b.el("numPr"), w.b.el("ilvl", "val", strconv.Itoa(num.lvl)), w.b.el("numId", "val", num.id)))
	}
	pk, wrote := buildPPr(w.b, n.Attrs)
	kids = append(kids, pk...)
	if fc, ok := n.Attrs["formatChange"].(map[string]any); ok {
		if x := w.pPrChangeEl(fc); x != nil {
			add(x)
			wrote["pPrChange"] = true
		}
	}
	var attrs []xattr
	tok := n.str("opaque")
	var ownSect *xnode
	again := false
	if e := w.s.st.get(tok); e != nil {
		again = w.usedRuns["p:"+tok]
		w.usedRuns["p:"+tok] = true
		attrs = append(attrs, e.attrs...)
		if again {
			attrs = dropAttrs(attrs, "paraId", "textId")
		}
		for _, x := range e.nodes {
			if x.NS == nsW {
				switch {
				case x.Local == "pStyle" && style != "", x.Local == "numPr" && num != nil, wrote[x.Local]:
					continue
				case x.Local == "sectPr":
					ownSect = x // written below, once, by the section it ends
					continue
				}
			}
			c := x.clone()
			if again && c.is(nsW, "rPr") {
				// The mark of a paragraph that is written twice is not the same revision.
				c.Kids = dropRevisionKids(c.Kids)
			}
			add(c)
		}
	}
	if w.secUsed != nil {
		if sc := w.sectionFor(n.str("sect"), ownSect, again); sc != nil {
			add(sc)
		}
	} else if ownSect != nil && !again {
		add(ownSect.clone())
	}
	p := w.b.el("p")
	p.Attr = append(p.Attr, attrs...)
	if len(kids) > 0 {
		p.Kids = append(p.Kids, w.b.with(w.b.el("pPr"), orderedKids(kids)...))
	}
	in, err := w.inlines(n.Content)
	if err != nil {
		return nil, err
	}
	p.Kids = append(p.Kids, in...)
	return p, nil
}

func dropAttrs(attrs []xattr, locals ...string) []xattr {
	out := attrs[:0:0]
outer:
	for _, a := range attrs {
		for _, l := range locals {
			if a.Local == l {
				continue outer
			}
		}
		out = append(out, a)
	}
	return out
}

// builderFor is the builder to use for elements added to a part whose root is root.
func builderFor(root *xnode, fallback builder) builder {
	if root == nil {
		return fallback
	}
	return rootPrefixes(root)
}

func dropRevisionKids(kids []*xnode) []*xnode {
	out := kids[:0:0]
	for _, k := range kids {
		if k.NS == nsW && (k.Local == "ins" || k.Local == "del" || k.Local == "moveFrom" || k.Local == "moveTo") {
			continue
		}
		out = append(out, k)
	}
	return out
}

// unit is what one node, or a run of nodes with the same marks, writes: the elements, and the
// comment range markers that open before and close after them.
type unit struct {
	marks         []Mark
	run           bool // a w:r that more text can be added to
	elems         []*xnode
	before, after []*xnode
}

func (w *writer) inlines(nodes []*Node) ([]*xnode, error) {
	var units []*unit
	for _, x := range nodes {
		if x == nil || !isInlineType(x.Type) {
			t := "null"
			if x != nil {
				t = x.Type
			}
			return nil, invalid("a %q node cannot be inline content", t)
		}
		starts, ends := w.commentEdges(x)
		if kids := w.runKids(x); kids != nil {
			if n := len(units); n > 0 && units[n-1].run && marksEqual(units[n-1].marks, x.Marks) && len(starts) == 0 && len(units[n-1].after) == 0 {
				u := units[n-1]
				u.elems[0].Kids = append(u.elems[0].Kids, kids...)
				u.after = append(u.after, ends...)
				continue
			}
			units = append(units, &unit{marks: x.Marks, run: true, elems: []*xnode{w.run(x.Marks, kids...)}, before: starts, after: ends})
			continue
		}
		g, err := w.inline(x)
		if err != nil {
			return nil, err
		}
		units = append(units, &unit{marks: x.Marks, elems: g, before: starts, after: ends})
	}
	body, tail, err := w.group(units, 0)
	if err != nil {
		return nil, err
	}
	return append(body, tail...), nil
}

// wrapperMarks are the marks that become an element around runs, outermost first.
var wrapperMarks = []string{MarkLink, MarkInsertion, MarkDeletion}

// group wraps the units in the elements of their link, insertion and deletion marks. The range markers
// that close after the last unit come back as tail: they go after the wrapper.
func (w *writer) group(units []*unit, level int) (body, tail []*xnode, err error) {
	if level == len(wrapperMarks) {
		for i, u := range units {
			body = append(body, u.before...)
			body = append(body, u.elems...)
			if i < len(units)-1 {
				body = append(body, u.after...)
			} else {
				tail = u.after
			}
		}
		return body, tail, nil
	}
	typ := wrapperMarks[level]
	keyOf := func(u *unit) (Mark, string, bool) {
		m, ok := findMark(u.marks, typ)
		if !ok {
			return m, "", false
		}
		return m, markKey(m), true
	}
	for i := 0; i < len(units); {
		m0, key, has := keyOf(units[i])
		j := i + 1
		for j < len(units) {
			if _, k2, _ := keyOf(units[j]); k2 != key {
				break
			}
			j++
		}
		b, t, err := w.group(units[i:j], level+1)
		if err != nil {
			return nil, nil, err
		}
		if has && len(b) > 0 {
			var wrapped *xnode
			switch typ {
			case MarkLink:
				if wrapped, err = w.hyperlink(m0, b); err != nil {
					return nil, nil, err
				}
			case MarkInsertion:
				wrapped = w.revisionEl(m0, false, b)
			default:
				wrapped = w.revisionEl(m0, true, b)
			}
			body = append(body, wrapped)
		} else {
			body = append(body, b...)
		}
		if j < len(units) {
			body = append(body, t...)
		} else {
			tail = t
		}
		i = j
	}
	return body, tail, nil
}

func (w *writer) hyperlink(m Mark, kids []*xnode) (*xnode, error) {
	href, anchor := m.str("href"), m.str("anchor")
	if href == "" && anchor == "" {
		return nil, invalid("a link without href or anchor")
	}
	h := w.b.el("hyperlink")
	if href != "" {
		if err := checkHref(href); err != nil {
			return nil, err
		}
		h.Attr = append(h.Attr, xattr{Prefix: w.rp(), Local: "id", NS: nsR, Value: w.relFor(href)})
	}
	if anchor != "" {
		if len(anchor) > 255 || hasControl(anchor) {
			return nil, invalid("a link anchor is empty, too long or has a control character")
		}
		h.Attr = append(h.Attr, xattr{Prefix: w.b.apfx, Local: "anchor", NS: nsW, Value: anchor})
	}
	if e := w.s.st.get(m.str("opaque")); e != nil {
		for _, a := range e.attrs {
			if a.Local == "id" || a.Local == "anchor" {
				continue
			}
			h.Attr = append(h.Attr, a)
		}
	}
	h.Kids = kids
	return h, nil
}

func hasControl(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

// checkHref refuses the URLs that run code or carry a document when followed.
func checkHref(href string) error {
	if len(href) > 8192 || hasControl(href) {
		return invalid("a link URL is too long or has a control character")
	}
	i := strings.IndexAny(href, ":/?#")
	if i > 0 && href[i] == ':' {
		switch strings.ToLower(href[:i]) {
		case "javascript", "vbscript", "data":
			return unsupported("the link scheme %q", href[:i])
		}
	}
	return nil
}

func (w *writer) relFor(href string) string {
	for _, r := range w.rels {
		if strings.HasSuffix(r.Type, "/hyperlink") && strings.EqualFold(r.TargetMode, "External") && r.Target == href {
			return r.ID
		}
	}
	id := w.newRelID()
	w.rels = append(w.rels, opc.Relationship{ID: id, Type: relHyperlink, Target: href, TargetMode: "External"})
	w.relsDirty = true
	return id
}

func (w *writer) newRelID() string {
	used := map[string]bool{}
	for _, r := range w.rels {
		used[r.ID] = true
	}
	for _, id := range w.reserved {
		used[id] = true
	}
	for i := 1; ; i++ {
		id := "rId" + strconv.Itoa(i)
		if !used[id] {
			return id
		}
	}
}

// runKids returns the children of the run a text, tab or break node is written in (nil for any
// other node, and for an empty text).
func (w *writer) runKids(n *Node) []*xnode {
	switch n.Type {
	case NodeText:
		return w.textKids(n.Text)
	case NodeHardBreak:
		return []*xnode{w.b.el("br")}
	case NodePageBreak:
		return []*xnode{w.b.el("br", "type", "page")}
	case NodeTab:
		return []*xnode{w.b.el("tab")}
	}
	return nil
}

func (w *writer) inline(n *Node) ([]*xnode, error) {
	switch n.Type {
	case NodeText:
		return nil, nil // an empty text node
	case NodeImage:
		x, err := w.image(n)
		if err != nil {
			return nil, err
		}
		return []*xnode{x}, nil
	case NodeField:
		return w.field(n)
	case NodeCommentAnchor:
		return nil, nil // its range markers are written by the unit
	case NodeFootnoteRef, NodeEndnoteRef:
		return w.noteRefRun(n)
	case NodeOpaqueIn:
		tok := n.str("opaque")
		e := w.s.st.get(tok)
		if e == nil || w.usedOnce[tok] {
			return nil, nil
		}
		w.usedOnce[tok] = true
		out := make([]*xnode, len(e.nodes))
		for i, x := range e.nodes {
			out[i] = x.clone()
		}
		return out, nil
	}
	return nil, invalid("a %q node cannot be inline content", n.Type)
}

func (w *writer) run(marks []Mark, kids ...*xnode) *xnode {
	r := w.b.el("r")
	if rp := w.rPr(marks); rp != nil {
		r.Kids = append(r.Kids, rp)
	}
	r.Kids = append(r.Kids, kids...)
	return r
}

// textKids writes text: "\t" becomes w:tab and "\n" w:br.
func (w *writer) textKids(text string) []*xnode {
	var kids []*xnode
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			kids = append(kids, w.b.text("t", cur.String()))
			cur.Reset()
		}
	}
	for _, r := range text {
		switch {
		case r == '\t':
			flush()
			kids = append(kids, w.b.el("tab"))
		case r == '\n':
			flush()
			kids = append(kids, w.b.el("br"))
		case validXMLRune(r) && r != '\r':
			cur.WriteRune(r)
		}
	}
	flush()
	return kids
}

// rPr builds w:rPr from the marks of a node; nil when there is nothing to write.
func (w *writer) rPr(marks []Mark) *xnode {
	var items []ranked
	modelled := map[string]bool{}
	add := func(x *xnode) {
		items = append(items, ranked{rPrRank.of(x), x})
		modelled[x.Local] = true
	}
	reuse := func(m Mark, ok func(*xnode) bool) *xnode {
		if e := w.s.st.get(m.str("opaque")); e != nil && len(e.nodes) == 1 && ok(e.nodes[0]) {
			return e.nodes[0].clone()
		}
		return nil
	}
	var opaque []*xnode
	for _, m := range marks {
		switch m.Type {
		case MarkBold:
			add(w.b.el("b"))
		case MarkItalic:
			add(w.b.el("i"))
		case MarkStrike:
			add(w.b.el("strike"))
		case MarkSup:
			add(w.b.el("vertAlign", "val", "superscript"))
		case MarkSub:
			add(w.b.el("vertAlign", "val", "subscript"))
		case MarkUnderline:
			st := m.str("style")
			if !validUnderline[st] {
				st = "single"
			}
			if x := reuse(m, func(o *xnode) bool { return o.Local == "u" && o.wval() == st }); x != nil {
				add(x)
			} else {
				add(w.b.el("u", "val", st))
			}
		case MarkColor:
			v := strings.ToUpper(m.str("value"))
			if !isHexColor(v) {
				continue
			}
			if x := reuse(m, func(o *xnode) bool { return o.Local == "color" && strings.EqualFold(o.wval(), v) }); x != nil {
				add(x)
			} else {
				add(w.b.el("color", "val", v))
			}
		case MarkHighlight:
			v := m.str("value")
			if !validHighlight[v] {
				continue
			}
			if x := reuse(m, func(o *xnode) bool { return o.Local == "highlight" && o.wval() == v }); x != nil {
				add(x)
			} else {
				add(w.b.el("highlight", "val", v))
			}
		case MarkFontSize:
			f, ok := m.num("value")
			if !ok {
				continue
			}
			hp := int(math.Round(f * 2))
			hp = min(max(hp, 1), 3276)
			if x := reuse(m, func(o *xnode) bool { return o.Local == "sz" && o.wval() == strconv.Itoa(hp) }); x != nil {
				add(x)
			} else {
				add(w.b.el("sz", "val", strconv.Itoa(hp)))
			}
		case MarkFontFamily:
			v := m.str("value")
			if v == "" || len(v) > 255 || hasControl(v) {
				continue
			}
			if x := reuse(m, func(o *xnode) bool {
				a, _ := o.wattr("ascii")
				return o.Local == "rFonts" && a == v
			}); x != nil {
				add(x)
			} else {
				add(w.b.el("rFonts", "ascii", v, "hAnsi", v, "cs", v))
			}
		case MarkLang:
			v := m.str("value")
			if v == "" || len(v) > 64 || hasControl(v) {
				continue
			}
			if x := reuse(m, func(o *xnode) bool { return o.Local == "lang" && o.wval() == v }); x != nil {
				add(x)
			} else {
				add(w.b.el("lang", "val", v))
			}
		case MarkFormatChange:
			if !modelled["rPrChange"] {
				add(w.rPrChangeEl(m))
			}
		case MarkOpaque:
			if e := w.s.st.get(m.str("opaque")); e != nil {
				opaque = append(opaque, e.nodes...)
			}
		}
	}
	for _, x := range opaque {
		if x.NS == nsW && modelled[x.Local] {
			continue
		}
		items = append(items, ranked{rPrRank.of(x), x.clone()})
	}
	if len(items) == 0 {
		return nil
	}
	return w.b.with(w.b.el("rPr"), orderedKids(items)...)
}

func (w *writer) list(n *Node, parentNum string, parentLevel, depth int) ([]*xnode, error) {
	if depth > maxDocDepth {
		return nil, invalid("the document is nested deeper than %d levels", maxDocDepth)
	}
	level := parentLevel + 1
	if l := n.intAttr("level", -1); l > parentLevel && l <= 8 {
		level = l
	}
	if level > 8 {
		level = 8
	}
	ordered := n.Type == NodeOrderedList
	kindOK := func(id string) bool {
		f, _, ok := w.s.num.level(id, level)
		return ok && isBulletFormat(f) != ordered
	}
	id := n.str("numId")
	if id == "" || !kindOK(id) {
		if parentNum != "" && kindOK(parentNum) {
			id = parentNum
		} else {
			id = w.s.createNum(ordered)
		}
	}
	var out []*xnode
	for _, it := range n.Content {
		if it == nil || it.Type != NodeListItem {
			return nil, invalid("a list holds only list_item nodes")
		}
		wrote := false
		for k, c := range it.Content {
			if c == nil {
				return nil, invalid("null node")
			}
			switch {
			case k == 0 && (c.Type == NodeParagraph || c.Type == NodeHeading):
				p, err := w.paragraph(c, &numRef{id: id, lvl: level}, depth+1)
				if err != nil {
					return nil, err
				}
				out = append(out, p)
				wrote = true
			case c.Type == NodeBulletList || c.Type == NodeOrderedList:
				if !wrote {
					out = append(out, w.numberedEmpty(id, level))
					wrote = true
				}
				ls, err := w.list(c, id, level, depth+1)
				if err != nil {
					return nil, err
				}
				out = append(out, ls...)
			default:
				bs, err := w.blocks([]*Node{c}, depth+1)
				if err != nil {
					return nil, err
				}
				out = append(out, bs...)
				wrote = true
			}
		}
		if !wrote {
			out = append(out, w.numberedEmpty(id, level))
		}
	}
	return out, nil
}

func (w *writer) numberedEmpty(id string, lvl int) *xnode {
	p := w.b.el("p")
	p.Kids = []*xnode{w.b.with(w.b.el("pPr"), w.b.with(w.b.el("numPr"), w.b.el("ilvl", "val", strconv.Itoa(lvl)), w.b.el("numId", "val", id)))}
	return p
}

type slot struct {
	cell    *Node
	col     int
	span    int
	cont    bool  // a continuation cell of a vertical merge
	idx     int   // for a continuation: its position among the continuations of its origin
	origin  *slot // for a continuation
	rowspan int
}

func (w *writer) table(n *Node, depth int) (*xnode, error) {
	if depth > maxDocDepth {
		return nil, invalid("the document is nested deeper than %d levels", maxDocDepth)
	}
	ent := w.s.st.get(n.str("opaque"))
	// Phase 1: place every cell on the grid.
	type rowPlan struct {
		row   *Node
		slots []*slot
	}
	var plan []rowPlan
	carry := map[int]*slot{} // grid column -> origin whose vertical merge continues
	remaining := map[*slot]int{}
	cols := 0
	for _, row := range n.Content {
		if row == nil || row.Type != NodeTableRow {
			return nil, invalid("a table holds only table_row nodes")
		}
		col := 0
		if rent := w.s.st.get(row.str("opaque")); rent != nil {
			for _, x := range rent.nodes {
				if x.is(nsW, "trPr") {
					if gb := x.child(nsW, "gridBefore"); gb != nil {
						if v, ok := atoiStrict(gb.wval()); ok && v > 0 && v < 64 {
							col = v
						}
					}
				}
			}
		}
		rp := rowPlan{row: row}
		emitCont := func() bool {
			if o := carry[col]; o != nil && remaining[o] > 0 {
				idx := o.rowspan - 1 - remaining[o]
				remaining[o]--
				rp.slots = append(rp.slots, &slot{cont: true, idx: idx, origin: o, col: col, span: o.span})
				col += o.span
				return true
			}
			return false
		}
		for _, c := range row.Content {
			if c == nil || c.Type != NodeTableCell {
				return nil, invalid("a table row holds only table_cell nodes")
			}
			for emitCont() {
			}
			span := min(max(c.intAttr("colspan", 1), 1), 63)
			rs := min(max(c.intAttr("rowspan", 1), 1), 1000)
			s := &slot{cell: c, col: col, span: span, rowspan: rs}
			rp.slots = append(rp.slots, s)
			if rs > 1 {
				carry[col] = s
				remaining[s] = rs - 1
			} else {
				delete(carry, col)
			}
			col += span
		}
		for emitCont() {
		}
		cols = max(cols, col)
		plan = append(plan, rp)
	}
	if cols == 0 {
		return nil, invalid("a table has no cells")
	}
	if cols > 63 {
		return nil, tooLarge("a table has %d columns", cols)
	}
	// The grid.
	var tblPr, grid *xnode
	var others []*xnode
	tbl := w.b.el("tbl")
	if ent != nil {
		tbl.Attr = append(tbl.Attr, ent.attrs...)
		for _, x := range ent.nodes {
			switch {
			case x.is(nsW, "tblPr") && tblPr == nil:
				tblPr = x.clone()
			case x.is(nsW, "tblGrid") && grid == nil:
				grid = x
			default:
				others = append(others, x.clone())
			}
		}
	}
	if tblPr == nil {
		b := w.b
		borders := b.el("tblBorders")
		for _, side := range []string{"top", "left", "bottom", "right", "insideH", "insideV"} {
			borders.Kids = append(borders.Kids, b.el(side, "val", "single", "sz", "4", "space", "0", "color", "auto"))
		}
		tblPr = b.with(b.el("tblPr"), b.el("tblW", "w", "0", "type", "auto"), borders, b.el("tblLook", "val", "04A0"))
	}
	widths := make([]int, cols)
	var oldW []int
	if grid != nil {
		for _, gc := range grid.elems() {
			if gc.is(nsW, "gridCol") {
				v, _ := atoiStrict(attrOf(gc, "w"))
				oldW = append(oldW, v)
			}
		}
	}
	even := max(w.usable/cols, 360)
	// The widths the frontend gives (the colwidth of the cells, in twips): the first cell that covers a
	// column and states a width wins.
	hint := make([]int, cols)
	for _, rp := range plan {
		for _, s := range rp.slots {
			if s.cont {
				continue
			}
			cw, _ := s.cell.Attrs["colwidth"].([]any)
			for k := 0; k < s.span && k < len(cw) && s.col+k < cols; k++ {
				if v, ok := intIn(cw[k], 1, maxTabPos); ok && hint[s.col+k] == 0 {
					hint[s.col+k] = v
				}
			}
		}
	}
	for i := range widths {
		switch {
		case i < len(oldW) && oldW[i] > 0:
			widths[i] = oldW[i]
		case len(oldW) > 0 && oldW[len(oldW)-1] > 0:
			widths[i] = oldW[len(oldW)-1]
		default:
			widths[i] = even
		}
	}
	forceW := false
	for i, v := range hint {
		if v > 0 {
			if i >= len(oldW) || oldW[i] != v {
				forceW = true
			}
			widths[i] = v
		}
	}
	var newGrid *xnode
	if grid != nil && len(oldW) == cols {
		newGrid = grid.clone()
		gi := 0
		for _, gc := range newGrid.elems() {
			if gc.is(nsW, "gridCol") {
				if gi < cols && oldW[gi] != widths[gi] {
					setAttr(gc, nsW, w.b.apfx, "w", strconv.Itoa(widths[gi]))
				}
				gi++
			}
		}
	} else {
		newGrid = w.b.el("tblGrid")
		if grid != nil {
			newGrid.Attr = append(newGrid.Attr, grid.Attr...)
		}
		for _, v := range widths {
			newGrid.Kids = append(newGrid.Kids, w.b.el("gridCol", "w", strconv.Itoa(v)))
		}
	}
	if forceW {
		total := 0
		for _, v := range widths {
			total += v
		}
		if tw := tblPr.child(nsW, "tblW"); tw != nil {
			if ty, _ := tw.wattr("type"); ty == "dxa" {
				setAttr(tw, nsW, w.b.apfx, "w", strconv.Itoa(total))
			}
		}
	}
	tbl.Kids = append(tbl.Kids, tblPr, newGrid)
	tbl.Kids = append(tbl.Kids, others...)
	// Phase 2: the rows.
	for _, rp := range plan {
		tr := w.b.el("tr")
		wantHeader, _ := rp.row.Attrs["header"].(bool)
		var trPr *xnode
		if rent := w.s.st.get(rp.row.str("opaque")); rent != nil {
			tr.Attr = append(tr.Attr, rent.attrs...)
			for _, x := range rent.nodes {
				c := x.clone()
				if c.is(nsW, "trPr") && trPr == nil {
					trPr = c
				}
				tr.Kids = append(tr.Kids, c)
			}
		}
		// The header row flag is modelled: a tblHeader that is on is replaced by the node's attribute.
		if trPr != nil {
			kept := trPr.Kids[:0:0]
			for _, k := range trPr.Kids {
				if !k.is(nsW, "tblHeader") || !parseFlag(k) {
					kept = append(kept, k)
				}
			}
			trPr.Kids = kept
		}
		if wantHeader {
			if trPr == nil {
				trPr = w.b.el("trPr")
				tr.Kids = append(tr.Kids, trPr)
			}
			trPr.Kids = append(trPr.Kids, w.b.el("tblHeader"))
		}
		if rev, ok := rp.row.Attrs["revision"].(map[string]any); ok {
			if x := w.rowRevisionEl(rev); x != nil {
				if trPr == nil {
					trPr = w.b.el("trPr")
					tr.Kids = append(tr.Kids, trPr)
				}
				at := len(trPr.Kids)
				for i, k := range trPr.Kids {
					if k.is(nsW, "trPrChange") {
						at = i
						break
					}
				}
				trPr.Kids = append(trPr.Kids, nil)
				copy(trPr.Kids[at+1:], trPr.Kids[at:])
				trPr.Kids[at] = x
			}
		}
		if trPr != nil && len(trPr.Kids) == 0 && len(trPr.Attr) == 0 {
			kept := tr.Kids[:0:0]
			for _, k := range tr.Kids {
				if k != trPr {
					kept = append(kept, k)
				}
			}
			tr.Kids = kept
		}
		for _, s := range rp.slots {
			tc, err := w.cell(s, widths, forceW, depth+1)
			if err != nil {
				return nil, err
			}
			tr.Kids = append(tr.Kids, tc)
		}
		if len(rp.slots) == 0 {
			tr.Kids = append(tr.Kids, w.b.with(w.b.el("tc"), w.emptyP()))
		}
		tbl.Kids = append(tbl.Kids, tr)
	}
	return tbl, nil
}

func (w *writer) cell(s *slot, widths []int, forceW bool, depth int) (*xnode, error) {
	tc := w.b.el("tc")
	var kids []ranked
	add := func(x *xnode) { kids = append(kids, ranked{tcPrRank.of(x), x}) }
	width := 0
	for i := s.col; i < s.col+s.span && i < len(widths); i++ {
		width += widths[i]
	}
	if s.cont {
		o := s.origin
		hasW := false
		var kept []*xnode
		if e := w.s.st.get(o.cell.str("opaque")); e != nil {
			if s.idx >= 0 && s.idx < len(e.conts) && e.span == s.span {
				cc := e.conts[s.idx]
				tc.Attr = append(tc.Attr, cc.attrs...)
				for _, x := range cc.nodes {
					if x.is(nsW, "tcW") {
						if forceW {
							continue
						}
						hasW = true
					}
					add(x.clone())
				}
				for _, x := range cc.content {
					kept = append(kept, x.clone())
				}
			} else {
				for _, x := range e.nodes {
					if x.is(nsW, "tcW") && !forceW {
						add(x.clone())
						hasW = true
					}
				}
			}
		}
		if !hasW {
			add(w.b.el("tcW", "w", strconv.Itoa(width), "type", "dxa"))
		}
		if s.span > 1 {
			add(w.b.el("gridSpan", "val", strconv.Itoa(s.span)))
		}
		add(w.b.el("vMerge"))
		tc.Kids = append(tc.Kids, w.b.with(w.b.el("tcPr"), orderedKids(kids)...))
		tc.Kids = append(tc.Kids, kept...)
		if len(kept) == 0 || !kept[len(kept)-1].is(nsW, "p") {
			tc.Kids = append(tc.Kids, w.emptyP())
		}
		return tc, nil
	}
	c := s.cell
	hasW := false
	if e := w.s.st.get(c.str("opaque")); e != nil {
		tc.Attr = append(tc.Attr, e.attrs...)
		for _, x := range e.nodes {
			if x.is(nsW, "gridSpan") || x.is(nsW, "vMerge") {
				continue
			}
			if x.is(nsW, "tcW") {
				if e.span != s.span || forceW { // merged or split by the user, or resized: the old width is wrong
					continue
				}
				hasW = true
			}
			add(x.clone())
		}
	}
	if !hasW {
		add(w.b.el("tcW", "w", strconv.Itoa(width), "type", "dxa"))
	}
	if s.span > 1 {
		add(w.b.el("gridSpan", "val", strconv.Itoa(s.span)))
	}
	if s.rowspan > 1 {
		add(w.b.el("vMerge", "val", "restart"))
	}
	tc.Kids = append(tc.Kids, w.b.with(w.b.el("tcPr"), orderedKids(kids)...))
	content, err := w.blocks(c.Content, depth)
	if err != nil {
		return nil, err
	}
	if len(content) == 0 || !content[len(content)-1].is(nsW, "p") {
		content = append(content, w.emptyP())
	}
	tc.Kids = append(tc.Kids, content...)
	return tc, nil
}
