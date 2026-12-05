package docx

import (
	"strconv"
	"strings"

	"clarae/apps/desktop/internal/office/opc"
)

// ImageInfo names an image part the document refers to.
type ImageInfo struct {
	RID         string `json:"rId"`
	ContentType string `json:"contentType"`
}

// reader turns the DOM of document.xml into ProseMirror nodes.
type reader struct {
	st     *store
	styles *styleSet
	num    *numberingSet
	pkg    *opc.Package
	rels   map[string]opc.Relationship
	source string // the document part, for resolving relationship targets

	noImages bool // headers and footers: a picture stays an opaque atom (its rId would be the part's, not the document's)
	counters map[string]map[int]int
	images   []ImageInfo
	seenImg  map[string]bool

	// modelComments: comment ranges and references become the "comment" mark and the comment_anchor
	// node (the body); elsewhere (notes) they stay opaque.
	modelComments bool
	cOpen         []string        // comment ranges open at this point, in the order they opened
	cStarted      map[string]bool // ids whose range start was met
	cAnchored     map[string]bool // ids that got a mark or a point anchor
	// noteKnown (kind "footnote" or "endnote" -> ids of the notes the part has): a reference to one of
	// them becomes a footnote_ref or endnote_ref node, and the ones met are recorded in noteRefs. A
	// reference to anything else stays opaque.
	noteKnown map[string]map[string]bool
	noteRefs  map[string]map[string]bool

	// Sections (the body only): the ids by w:sectPr node, to put on the paragraph that ends a section,
	// and the ids met. hints: record w:lastRenderedPageBreak (RenderedBreak), counting the paragraphs
	// (paraSeq) and the text of the current one (paraText).
	secIDs   map[*xnode]string
	secSeen  map[string]bool
	hints    bool
	rendered []RenderedBreak
	paraSeq  int
	paraText int
}

func (r *reader) setNode(n *Node, kv ...any) {
	for i := 0; i+1 < len(kv); i += 2 {
		n.set(kv[i].(string), kv[i+1])
	}
}

func label(n []*xnode) string {
	var sb strings.Builder
	for _, x := range n {
		sb.WriteString(textOf(x, false))
		if sb.Len() > 1024 {
			break
		}
	}
	s := sb.String()
	rs := []rune(s)
	if len(rs) > 120 {
		s = string(rs[:120])
	}
	return s
}

// fieldBalance counts the begin minus the end markers of complex fields in a subtree.
func fieldBalance(n *xnode) int {
	d := 0
	n.walk(func(e *xnode) {
		if e.Local == "fldChar" && e.NS == nsW {
			switch v, _ := e.wattr("fldCharType"); v {
			case "begin":
				d++
			case "end":
				d--
			}
		}
	})
	return d
}

// blocks reads a sequence of block-level elements (the body, a table cell).
func (r *reader) blocks(kids []*xnode) []*Node {
	var out []*Node
	lb := &listBuilder{}
	flush := func() { out = append(out, lb.finish()...) }
	for i := 0; i < len(kids); {
		k := kids[i]
		if k.isText() {
			i++
			continue
		}
		if bal := fieldBalance(k); bal > 0 {
			// A field that spans paragraphs (a table of contents): kept whole.
			group := []*xnode{k}
			j := i + 1
			for ; bal > 0 && j < len(kids); j++ {
				group = append(group, kids[j])
				bal += fieldBalance(kids[j])
			}
			flush()
			out = append(out, r.opaqueBlock(group, "field"))
			i = j
			continue
		}
		i++
		switch {
		case k.is(nsW, "p"):
			node, li := r.paragraph(k)
			if li != nil {
				lb.add(r, *li, node)
			} else {
				flush()
				out = append(out, node)
			}
		case k.is(nsW, "tbl"):
			flush()
			out = append(out, r.table(k))
		default:
			if r.modelComments && k.NS == nsW && (k.Local == "commentRangeStart" || k.Local == "commentRangeEnd") {
				r.commentBoundary(k.Local == "commentRangeStart", attrOf(k, "id"))
				continue
			}
			flush()
			kind := "other"
			switch k.Local {
			case "sdt":
				kind = "sdt"
			case "bookmarkStart", "bookmarkEnd", "commentRangeStart", "commentRangeEnd", "permStart", "permEnd", "proofErr":
				kind = "bookmark"
			}
			out = append(out, r.opaqueBlock([]*xnode{k}, kind))
		}
	}
	flush()
	return out
}

func (r *reader) opaqueBlock(nodes []*xnode, kind string) *Node {
	n := &Node{Type: NodeOpaqueBlock}
	r.setNode(n, "opaque", r.st.add(&entry{nodes: nodes}), "kind", kind)
	if l := label(nodes); l != "" {
		n.set("label", l)
	}
	return n
}

type listItem struct {
	numID  string
	ilvl   int
	format string
	start  int
}

type pprops struct {
	style, align string
	indent       map[string]any
	numID        string
	ilvl         int
	hasNum       bool
	numNode      *xnode
	styleNode    *xnode
	rest         []*xnode
	// extra holds the other modelled attributes: spacing, keepNext, keepLines, pageBreakBefore,
	// tabs, borders, shading.
	extra map[string]any
}

func atoiStrict(s string) (int, bool) {
	v, err := strconv.Atoi(s)
	return v, err == nil
}

func parsePPr(ppr *xnode) pprops {
	var pp pprops
	if ppr == nil {
		return pp
	}
	for _, c := range ppr.elems() {
		if c.NS != nsW {
			pp.rest = append(pp.rest, c)
			continue
		}
		switch c.Local {
		case "pStyle":
			if pp.style == "" && c.wval() != "" {
				pp.style, pp.styleNode = c.wval(), c
				continue
			}
		case "jc":
			if pp.align == "" {
				switch c.wval() {
				case "left", "start":
					pp.align = "left"
				case "center":
					pp.align = "center"
				case "right", "end":
					pp.align = "right"
				case "both":
					pp.align = "justify"
				}
				if pp.align != "" {
					continue
				}
			}
		case "ind":
			if pp.indent == nil {
				if ind, ok := parseInd(c); ok {
					pp.indent = ind
					continue
				}
			}
		case "numPr":
			if !pp.hasNum {
				if id, lvl, ok := parseNumPr(c); ok {
					pp.hasNum, pp.numID, pp.ilvl, pp.numNode = true, id, lvl, c
					continue
				}
			}
		case "spacing":
			if pp.extra["spacing"] == nil {
				if v, ok := parseSpacing(c); ok {
					pp.setExtra("spacing", v)
					continue
				}
			}
		case "keepNext", "keepLines", "pageBreakBefore":
			if pp.extra[c.Local] == nil && parseFlag(c) {
				pp.setExtra(c.Local, true)
				continue
			}
		case "tabs":
			if pp.extra["tabs"] == nil {
				if v, ok := parseTabs(c); ok {
					pp.setExtra("tabs", v)
					continue
				}
			}
		case "pBdr":
			if pp.extra["borders"] == nil {
				if v, ok := parseBorders(c); ok {
					pp.setExtra("borders", v)
					continue
				}
			}
		case "shd":
			if pp.extra["shading"] == nil {
				if v, ok := parseShading(c); ok {
					pp.setExtra("shading", v)
					continue
				}
			}
		}
		pp.rest = append(pp.rest, c)
	}
	return pp
}

func (pp *pprops) setExtra(k string, v any) {
	if pp.extra == nil {
		pp.extra = map[string]any{}
	}
	pp.extra[k] = v
}

func parseInd(c *xnode) (map[string]any, bool) {
	out := map[string]any{}
	for _, a := range c.Attr {
		if a.Prefix == "xmlns" {
			continue
		}
		if a.NS != nsW && a.NS != "" {
			return nil, false
		}
		switch a.Local {
		case "left", "right", "firstLine", "hanging":
			v, ok := atoiStrict(a.Value)
			if !ok || v < 0 {
				return nil, false
			}
			out[a.Local] = v
		default:
			return nil, false
		}
	}
	if _, f := out["firstLine"]; f {
		if _, h := out["hanging"]; h {
			return nil, false
		}
	}
	if len(out) == 0 {
		return nil, false
	}
	return out, true
}

func parseNumPr(c *xnode) (string, int, bool) {
	var id string
	lvl := 0
	seenID := false
	for _, k := range c.elems() {
		switch {
		case k.is(nsW, "numId") && !seenID:
			id, seenID = k.wval(), true
		case k.is(nsW, "ilvl"):
			v, ok := atoiStrict(k.wval())
			if !ok || v < 0 || v > 8 {
				return "", 0, false
			}
			lvl = v
		default:
			return "", 0, false
		}
	}
	if !seenID || id == "" || id == "0" {
		return "", 0, false
	}
	return id, lvl, true
}

func (r *reader) paragraph(p *xnode) (*Node, *listItem) {
	pp := parsePPr(p.child(nsW, "pPr"))
	if r.hints {
		r.paraSeq++
		r.paraText = 0
	}
	level := r.styles.headingLevel(pp.style)
	var li *listItem
	if pp.hasNum {
		if level == 0 {
			if f, start, ok := r.num.level(pp.numID, pp.ilvl); ok {
				li = &listItem{numID: pp.numID, ilvl: pp.ilvl, format: f, start: start}
			}
		}
		if li == nil {
			pp.rest = append(pp.rest, pp.numNode)
		}
	}
	n := &Node{Type: NodeParagraph}
	if level > 0 {
		n.Type = NodeHeading
		n.set("level", level)
	}
	if pp.style != "" {
		n.set("style", pp.style)
	}
	if pp.align != "" {
		n.set("align", pp.align)
	}
	if pp.indent != nil {
		n.set("indent", pp.indent)
	}
	for k, v := range pp.extra {
		n.set(k, v)
	}
	var change map[string]any
	pp.rest, change = r.takePPrChange(pp.rest)
	if change != nil {
		n.set("formatChange", change)
	}
	if len(pp.rest) > 0 || len(p.Attr) > 0 {
		n.set("opaque", r.st.add(&entry{nodes: pp.rest, attrs: p.Attr}))
	}
	if r.secIDs != nil {
		if id, ok := r.secIDs[p.child(nsW, "pPr").child(nsW, "sectPr")]; ok {
			n.set("sect", id)
			r.secSeen[id] = true
		}
	}
	n.Content = coalesce(r.resolveComments(r.inlines(p, nil)))
	return n, li
}

var invisibleInline = map[string]bool{
	"bookmarkStart": true, "bookmarkEnd": true, "proofErr": true, "commentRangeStart": true,
	"commentRangeEnd": true, "permStart": true, "permEnd": true,
	"moveFromRangeStart": true, "moveFromRangeEnd": true, "moveToRangeStart": true, "moveToRangeEnd": true,
}

func copyMarks(m []Mark) []Mark {
	if len(m) == 0 {
		return nil
	}
	return append([]Mark(nil), m...)
}

// inlines reads the inline content of a paragraph, hyperlink or revision wrapper. base are the marks
// the wrapper adds to everything inside.
func (r *reader) inlines(parent *xnode, base []Mark) []*Node {
	var out []*Node
	var pend *entry
	flushPend := func() {
		if pend != nil {
			out = append(out, r.atom(pend.nodes, "bookmark", base))
			pend = nil
		}
	}
	depth := 0
	var field []*xnode
	for _, k := range parent.Kids {
		if k.isText() || k.is(nsW, "pPr") {
			continue
		}
		if d := fieldBalance(k); depth > 0 || d > 0 {
			if depth == 0 {
				flushPend()
				field = nil
			}
			field = append(field, k)
			depth += d
			if depth <= 0 {
				out = append(out, r.field(field, base))
				field, depth = nil, 0
			}
			continue
		}
		if r.modelComments && k.NS == nsW && (k.Local == "commentRangeStart" || k.Local == "commentRangeEnd") {
			flushPend()
			typ := sentCommentEnd
			if k.Local == "commentRangeStart" {
				typ = sentCommentStart
			}
			out = append(out, &Node{Type: typ, Attrs: map[string]any{"id": attrOf(k, "id")}})
			continue
		}
		if k.NS == nsW && invisibleInline[k.Local] {
			if pend == nil {
				pend = &entry{}
			}
			pend.nodes = append(pend.nodes, k)
			continue
		}
		flushPend()
		switch {
		case k.is(nsW, "r"):
			r.run(k, base, &out)
		case k.is(nsW, "fldSimple"):
			out = append(out, r.fieldSimple(k, base))
		case k.is(nsW, "hyperlink"):
			r.hyperlink(k, base, &out)
		case k.NS == nsW && (k.Local == "ins" || k.Local == "del" || k.Local == "moveFrom" || k.Local == "moveTo"):
			marks := append(copyMarks(base), r.revisionMark(k))
			sortMarks(marks)
			out = append(out, r.inlines(k, marks)...)
		default:
			kind := "other"
			switch {
			case k.is(nsW, "fldSimple"):
				kind = "field"
			case k.is(nsW, "sdt"):
				kind = "sdt"
			case k.NS == nsM:
				kind = "equation"
			}
			out = append(out, r.atom([]*xnode{k}, kind, base))
		}
	}
	if depth > 0 {
		out = append(out, r.atom(field, "field", base))
	}
	flushPend()
	return out
}

// atom makes an opaque_inline node for raw inline XML.
func (r *reader) atom(nodes []*xnode, kind string, base []Mark) *Node {
	n := &Node{Type: NodeOpaqueIn, Marks: copyMarks(base)}
	r.setNode(n, "opaque", r.st.add(&entry{nodes: nodes}), "kind", kind)
	if l := label(nodes); l != "" {
		n.set("label", l)
	}
	return n
}

func (r *reader) hyperlink(k *xnode, base []Mark, out *[]*Node) {
	rid, hasR := k.attr(nsR, "id")
	anchor, _ := k.wattr("anchor")
	var href string
	ok := fieldBalance(k) == 0
	if ok && hasR {
		rel, found := r.rels[rid]
		if !found || !strings.EqualFold(rel.TargetMode, "External") || !strings.HasSuffix(rel.Type, "/hyperlink") || rel.Target == "" {
			ok = false
		}
		href = rel.Target
	}
	if ok && href != "" && checkHref(href) != nil {
		ok = false // a script or data URL: shown, never made a link
	}
	if !ok || (href == "" && anchor == "") {
		*out = append(*out, r.atom([]*xnode{k}, "hyperlink", base))
		return
	}
	var extra []xattr
	for _, a := range k.Attr {
		if a.Prefix == "xmlns" || (a.Prefix == "" && a.Local == "xmlns") {
			continue
		}
		if (a.NS == nsR && a.Local == "id") || ((a.NS == nsW || a.NS == "") && a.Local == "anchor") {
			continue
		}
		extra = append(extra, a)
	}
	m := newMark(MarkLink)
	m.Attrs = map[string]any{}
	if href != "" {
		m.Attrs["href"] = href
	}
	if anchor != "" {
		m.Attrs["anchor"] = anchor
	}
	if len(extra) > 0 {
		m.Attrs["opaque"] = r.st.addShared(&entry{attrs: extra})
	}
	marks := append(copyMarks(base), m)
	sortMarks(marks)
	*out = append(*out, r.inlines(k, marks)...)
}

func textKids(n *xnode) string {
	var sb strings.Builder
	for _, k := range n.Kids {
		if k.isText() {
			sb.WriteString(k.Text)
		}
	}
	return sb.String()
}

func (r *reader) run(run *xnode, base []Mark, out *[]*Node) {
	rpr := run.child(nsW, "rPr")
	marks := r.runMarks(rpr, base)
	var text strings.Builder
	flushText := func() {
		if text.Len() > 0 {
			*out = append(*out, &Node{Type: NodeText, Text: text.String(), Marks: copyMarks(marks)})
			text.Reset()
		}
	}
	opaque := func(c *xnode) {
		flushText()
		syn := &xnode{Prefix: run.Prefix, Local: "r", NS: nsW, Attr: run.Attr}
		if rpr != nil {
			syn.Kids = append(syn.Kids, rpr)
		}
		syn.Kids = append(syn.Kids, c)
		*out = append(*out, r.atom([]*xnode{syn}, runKind(c), base))
	}
	for _, c := range run.Kids {
		if c.isText() || c == rpr {
			continue
		}
		switch {
		case c.is(nsW, "t") || c.is(nsW, "delText"):
			tk := textKids(c)
			text.WriteString(tk)
			if r.hints {
				r.paraText += utf16Len(tk)
			}
		case c.is(nsW, "tab"):
			flushText()
			*out = append(*out, &Node{Type: NodeTab, Marks: copyMarks(marks)})
		case c.is(nsW, "cr"):
			flushText()
			*out = append(*out, &Node{Type: NodeHardBreak, Marks: copyMarks(marks)})
		case c.is(nsW, "br"):
			typ, _ := c.wattr("type")
			_, clear := c.wattr("clear")
			switch {
			case typ == "page" && !clear:
				flushText()
				*out = append(*out, &Node{Type: NodePageBreak, Marks: copyMarks(marks)})
			case (typ == "" || typ == "textWrapping") && !clear:
				flushText()
				*out = append(*out, &Node{Type: NodeHardBreak, Marks: copyMarks(marks)})
			default:
				opaque(c)
			}
		case c.is(nsW, "lastRenderedPageBreak"):
			// A cache of where Word last broke the page: Word recomputes it. It is kept as a calibration hint.
			if r.hints && len(r.rendered) < maxRenderedHints {
				r.rendered = append(r.rendered, RenderedBreak{Para: r.paraSeq - 1, Offset: r.paraText})
			}
		case c.is(nsW, "commentReference") && r.modelComments && attrOf(c, "id") != "" && len(c.Attr) == 1:
			flushText()
			*out = append(*out, &Node{Type: sentCommentRef, Attrs: map[string]any{"id": attrOf(c, "id")}})
		case (c.is(nsW, "footnoteReference") || c.is(nsW, "endnoteReference")) && len(c.Attr) == 1 && len(run.elems()) == 1+boolInt(rpr != nil) &&
			r.noteKnown[strings.TrimSuffix(c.Local, "Reference")][attrOf(c, "id")]:
			flushText()
			typ, kind := NodeFootnoteRef, "footnote"
			if c.Local == "endnoteReference" {
				typ, kind = NodeEndnoteRef, "endnote"
			}
			id := attrOf(c, "id")
			if r.noteRefs == nil {
				r.noteRefs = map[string]map[string]bool{}
			}
			if r.noteRefs[kind] == nil {
				r.noteRefs[kind] = map[string]bool{}
			}
			r.noteRefs[kind][id] = true
			*out = append(*out, &Node{Type: typ, Attrs: map[string]any{"id": id}, Marks: copyMarks(marks)})
		case c.is(nsW, "drawing"):
			if img := r.image(run, rpr, c, base); img != nil {
				flushText()
				*out = append(*out, img)
			} else {
				opaque(c)
			}
		default:
			opaque(c)
		}
	}
	flushText()
}

func runKind(c *xnode) string {
	switch c.Local {
	case "footnoteReference", "endnoteReference":
		return "note"
	case "footnoteRef", "endnoteRef":
		return "noteref"
	case "commentReference":
		return "comment"
	case "drawing":
		return "drawing"
	case "pict", "object":
		return "picture"
	case "sym":
		return "symbol"
	}
	return "other"
}

// runMarks reads w:rPr. What it models becomes marks; the rest goes to an "opaque" mark.
func (r *reader) runMarks(rpr *xnode, base []Mark) []Mark {
	marks := copyMarks(base)
	if rpr == nil {
		return marks
	}
	var rest []*xnode
	seen := map[string]bool{}
	for _, c := range rpr.elems() {
		if c.NS != nsW || seen[c.Local] {
			rest = append(rest, c)
			continue
		}
		if c.Local == "rPrChange" {
			if m, ok := r.formatChangeMark(c); ok {
				seen[c.Local] = true
				marks = append(marks, m)
				continue
			}
		}
		m, ok := r.modelMark(c)
		if !ok {
			rest = append(rest, c)
			continue
		}
		seen[c.Local] = true
		marks = append(marks, m)
	}
	if len(rest) > 0 {
		marks = append(marks, newMark(MarkOpaque, "opaque", r.st.addShared(&entry{nodes: rest})))
	}
	sortMarks(marks)
	return marks
}

// extraAttrs reports whether the element has attributes other than the ones in known.
func extraAttrs(c *xnode, known ...string) bool {
	for _, a := range c.Attr {
		if a.Prefix == "xmlns" {
			continue
		}
		ok := false
		for _, k := range known {
			if a.Local == k && (a.NS == nsW || a.NS == "") {
				ok = true
			}
		}
		if !ok {
			return true
		}
	}
	return false
}

func (r *reader) modelMark(c *xnode) (Mark, bool) {
	holder := func(m Mark, known ...string) Mark {
		if len(c.Kids) > 0 || extraAttrs(c, known...) {
			if m.Attrs == nil {
				m.Attrs = map[string]any{}
			}
			m.Attrs["opaque"] = r.st.addShared(&entry{nodes: []*xnode{c}})
		}
		return m
	}
	toggle := func(typ string) (Mark, bool) {
		v, has := c.wattr("val")
		if has && !isTrue(v) {
			return Mark{}, false
		}
		return newMark(typ), !extraAttrs(c, "val")
	}
	switch c.Local {
	case "b":
		return toggle(MarkBold)
	case "i":
		return toggle(MarkItalic)
	case "strike":
		return toggle(MarkStrike)
	case "u":
		v := c.wval()
		if v == "" || v == "none" {
			return Mark{}, false
		}
		return holder(newMark(MarkUnderline, "style", v), "val"), true
	case "vertAlign":
		switch c.wval() {
		case "superscript":
			return newMark(MarkSup), !extraAttrs(c, "val")
		case "subscript":
			return newMark(MarkSub), !extraAttrs(c, "val")
		}
	case "color":
		v := c.wval()
		if !isHexColor(v) {
			return Mark{}, false
		}
		return holder(newMark(MarkColor, "value", strings.ToUpper(v)), "val"), true
	case "highlight":
		v := c.wval()
		if !validHighlight[v] {
			return Mark{}, false
		}
		return holder(newMark(MarkHighlight, "value", v), "val"), true
	case "sz":
		v, ok := atoiStrict(c.wval())
		if !ok || v < 1 || v > 3276 {
			return Mark{}, false
		}
		return holder(newMark(MarkFontSize, "value", float64(v)/2), "val"), true
	case "rFonts":
		v, _ := c.wattr("ascii")
		if v == "" {
			v, _ = c.wattr("hAnsi")
		}
		if v == "" {
			return Mark{}, false
		}
		return holder(newMark(MarkFontFamily, "value", v), "ascii"), true
	case "lang":
		v := c.wval()
		if v == "" || len(v) > 64 {
			return Mark{}, false
		}
		return holder(newMark(MarkLang, "value", v), "val"), true
	}
	return Mark{}, false
}

func isHexColor(s string) bool {
	if len(s) != 6 {
		return false
	}
	for _, c := range s {
		isHex := c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
		if !isHex {
			return false
		}
	}
	return true
}

var validHighlight = map[string]bool{
	"black": true, "blue": true, "cyan": true, "green": true, "magenta": true, "red": true, "yellow": true,
	"white": true, "darkBlue": true, "darkCyan": true, "darkGreen": true, "darkMagenta": true,
	"darkRed": true, "darkYellow": true, "darkGray": true, "lightGray": true,
}

var validUnderline = map[string]bool{
	"single": true, "words": true, "double": true, "thick": true, "dotted": true, "dottedHeavy": true,
	"dash": true, "dashedHeavy": true, "dashLong": true, "dashLongHeavy": true, "dotDash": true,
	"dashDotHeavy": true, "dotDotDash": true, "dashDotDotHeavy": true, "wave": true, "wavyHeavy": true,
	"wavyDouble": true,
}

// image reads a w:drawing that holds an embedded picture. It returns nil for anything else (a chart,
// a shape, a text box, a linked picture), which then stays opaque.
func (r *reader) image(run, rpr, drawing *xnode, base []Mark) *Node {
	if r.noImages {
		return nil
	}
	els := drawing.elems()
	if len(els) != 1 || (!els[0].is(nsWP, "inline") && !els[0].is(nsWP, "anchor")) {
		return nil
	}
	holder := els[0]
	bad := false
	holder.walk(func(e *xnode) {
		if e.Local == "txbx" || e.Local == "txbxContent" || e.Local == "textbox" {
			bad = true
		}
	})
	if bad {
		return nil
	}
	gd := holder.child(nsA, "graphic").child(nsA, "graphicData")
	if gd == nil || !strings.HasSuffix(attrOf(gd, "uri"), "/picture") {
		return nil
	}
	blip := gd.child(nsPic, "pic").child(nsPic, "blipFill").child(nsA, "blip")
	if blip == nil {
		return nil
	}
	if l, _ := blip.attr(nsR, "link"); l != "" {
		return nil
	}
	embed, _ := blip.attr(nsR, "embed")
	rel, ok := r.rels[embed]
	if embed == "" || !ok || strings.EqualFold(rel.TargetMode, "External") {
		return nil
	}
	target, ok := opc.ResolveTarget(r.source, rel)
	if !ok || !r.pkg.Has(target) {
		return nil
	}
	ct := r.pkg.ContentType(target)
	if !strings.HasPrefix(ct, "image/") {
		return nil
	}
	n := &Node{Type: NodeImage}
	n.set("rId", embed)
	if ext := holder.child(nsWP, "extent"); ext != nil {
		cx, ok1 := atoiStrict(attrOf(ext, "cx"))
		cy, ok2 := atoiStrict(attrOf(ext, "cy"))
		if ok1 && ok2 && cx >= 0 && cy >= 0 {
			n.set("width", float64(cx)/emuPerPt)
			n.set("height", float64(cy)/emuPerPt)
		}
	}
	if dp := holder.child(nsWP, "docPr"); dp != nil {
		if d := attrOf(dp, "descr"); d != "" {
			n.set("alt", d)
		}
	}
	if holder.Local == "anchor" {
		n.set("anchored", true)
	}
	syn := &xnode{Prefix: run.Prefix, Local: "r", NS: nsW, Attr: run.Attr}
	if rpr != nil {
		syn.Kids = append(syn.Kids, rpr)
	}
	syn.Kids = append(syn.Kids, drawing)
	n.set("opaque", r.st.add(&entry{nodes: []*xnode{syn}}))
	n.Marks = copyMarks(base)
	if !r.seenImg[embed] {
		r.seenImg[embed] = true
		r.images = append(r.images, ImageInfo{RID: embed, ContentType: ct})
	}
	return n
}

const emuPerPt = 12700

func attrOf(n *xnode, local string) string {
	for _, a := range n.Attr {
		if a.Local == local && a.Prefix != "xmlns" {
			return a.Value
		}
	}
	return ""
}

// hasContent tells whether the content of a cell is more than empty paragraphs: text, a picture, a
// table. A vertically merged continuation cell that has some stays a cell of its own.
func hasContent(kids []*xnode) bool {
	found := false
	for _, k := range kids {
		k.walk(func(e *xnode) {
			if e.NS == nsW && (e.Local == "tbl" || e.Local == "drawing" || e.Local == "pict" || e.Local == "object" || e.Local == "sdt") {
				found = true
			}
			if e.NS == nsW && (e.Local == "t" || e.Local == "delText") && strings.TrimSpace(textKids(e)) != "" {
				found = true
			}
		})
	}
	return found
}

type cellRef struct {
	ent  *entry
	node *Node
	span int
	rows int
}

func (r *reader) table(tbl *xnode) *Node {
	ent := &entry{attrs: tbl.Attr}
	var rows []*xnode
	for _, k := range tbl.Kids {
		switch {
		case k.is(nsW, "tr"):
			rows = append(rows, k)
		case !k.isText():
			ent.nodes = append(ent.nodes, k)
		}
	}
	t := &Node{Type: NodeTable}
	t.set("opaque", r.st.add(ent))
	var grid []int
	for _, gc := range tbl.child(nsW, "tblGrid").elems() {
		if gc.is(nsW, "gridCol") {
			v, _ := atoiStrict(attrOf(gc, "w"))
			grid = append(grid, v)
		}
	}
	open := map[int]*cellRef{}
	var refs []*cellRef
	for _, row := range rows {
		rent := &entry{attrs: row.Attr}
		col := 0
		isHeader := false
		var rowRev map[string]any
		var tcs []*xnode
		for _, k := range row.Kids {
			switch {
			case k.is(nsW, "tc"):
				tcs = append(tcs, k)
			case !k.isText():
				if k.is(nsW, "trPr") {
					var rev map[string]any
					if k, rev = r.splitTrPr(k); rev != nil {
						rowRev = rev
					}
				}
				rent.nodes = append(rent.nodes, k)
				if k.is(nsW, "trPr") {
					if th := k.child(nsW, "tblHeader"); th != nil && parseFlag(th) {
						isHeader = true
					}
					if gb := k.child(nsW, "gridBefore"); gb != nil {
						if v, ok := atoiStrict(gb.wval()); ok && v > 0 && v < 64 {
							col = v
						}
					}
				}
			}
		}
		rn := &Node{Type: NodeTableRow}
		if isHeader {
			rn.set("header", true)
		}
		if rowRev != nil {
			rn.set("revision", rowRev)
		}
		if len(rent.nodes) > 0 || len(rent.attrs) > 0 {
			rn.set("opaque", r.st.add(rent))
		}
		for _, tc := range tcs {
			span, vm, hasVM := 1, "", false
			cent := &entry{attrs: tc.Attr}
			var content []*xnode
			for _, c := range tc.Kids {
				if !c.is(nsW, "tcPr") {
					content = append(content, c)
					continue
				}
				for _, p := range c.elems() {
					switch {
					case p.is(nsW, "gridSpan"):
						if v, ok := atoiStrict(p.wval()); ok && v >= 1 && v < 64 {
							span = v
							continue
						}
					case p.is(nsW, "vMerge"):
						vm, hasVM = p.wval(), true
						continue
					}
					cent.nodes = append(cent.nodes, p)
				}
			}
			if hasVM && vm != "restart" && !hasContent(content) {
				if o := open[col]; o != nil && o.span == span {
					o.rows++
					o.ent.conts = append(o.ent.conts, &contCell{attrs: tc.Attr, nodes: cent.nodes, content: content})
					col += span
					continue
				}
			}
			cent.span = span
			cell := &Node{Type: NodeTableCell}
			cell.Content = r.blocks(content)
			if len(cell.Content) == 0 {
				cell.Content = []*Node{{Type: NodeParagraph}}
			}
			if span > 1 {
				cell.set("colspan", span)
			}
			if cw := gridWidths(grid, col, span); cw != nil {
				cell.set("colwidth", cw)
			}
			if len(cent.nodes) > 0 || len(cent.attrs) > 0 {
				cell.set("opaque", r.st.add(cent))
			}
			if hasVM && vm == "restart" {
				ref := &cellRef{node: cell, span: span, rows: 1, ent: cent}
				open[col] = ref
				refs = append(refs, ref)
			} else {
				delete(open, col)
			}
			rn.Content = append(rn.Content, cell)
			col += span
		}
		t.Content = append(t.Content, rn)
	}
	for _, ref := range refs {
		if ref.rows > 1 {
			ref.node.set("rowspan", ref.rows)
			if ref.node.str("opaque") == "" {
				ref.node.set("opaque", r.st.add(ref.ent))
			}
		}
	}
	return t
}

// gridWidths is the widths (twips) of the grid columns a cell covers, nil when the grid does not say.
func gridWidths(grid []int, col, span int) []any {
	if col < 0 || col+span > len(grid) {
		return nil
	}
	out := make([]any, span)
	for i := range out {
		if grid[col+i] <= 0 {
			return nil
		}
		out[i] = grid[col+i]
	}
	return out
}

// listBuilder turns consecutive numbered paragraphs into nested lists.
type listBuilder struct {
	out   []*Node
	stack []*lframe
}

type lframe struct {
	list  *Node
	level int
	num   string
}

func (lb *listBuilder) add(r *reader, li listItem, para *Node) {
	for len(lb.stack) > 0 && lb.stack[len(lb.stack)-1].level > li.ilvl {
		lb.stack = lb.stack[:len(lb.stack)-1]
	}
	if n := len(lb.stack); n > 0 && lb.stack[n-1].level == li.ilvl && lb.stack[n-1].num != li.numID {
		lb.stack = lb.stack[:n-1]
	}
	// The running number of this item among the ones of its list and level.
	cs := r.counters[li.numID]
	if cs == nil {
		if r.counters == nil {
			r.counters = map[string]map[int]int{}
		}
		cs = map[int]int{}
		r.counters[li.numID] = cs
	}
	cs[li.ilvl]++
	for l := li.ilvl + 1; l <= 8; l++ {
		cs[l] = 0
	}
	if n := len(lb.stack); n == 0 || lb.stack[n-1].level < li.ilvl {
		typ := NodeOrderedList
		if isBulletFormat(li.format) {
			typ = NodeBulletList
		}
		list := &Node{Type: typ}
		list.set("numId", li.numID)
		list.set("level", li.ilvl)
		if typ == NodeOrderedList {
			list.set("format", li.format)
			list.set("start", li.start+cs[li.ilvl]-1)
		}
		if n == 0 {
			lb.out = append(lb.out, list)
		} else {
			parent := lb.stack[n-1].list
			last := parent.Content[len(parent.Content)-1]
			last.Content = append(last.Content, list)
		}
		lb.stack = append(lb.stack, &lframe{list: list, level: li.ilvl, num: li.numID})
	}
	top := lb.stack[len(lb.stack)-1].list
	top.Content = append(top.Content, &Node{Type: NodeListItem, Content: []*Node{para}})
}

func (lb *listBuilder) finish() []*Node {
	out := lb.out
	lb.out, lb.stack = nil, nil
	return out
}
