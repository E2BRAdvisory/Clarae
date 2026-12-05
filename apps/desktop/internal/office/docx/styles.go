package docx

import (
	"encoding/json"
	"strconv"
	"strings"
)

// StyleInfo describes a style of styles.xml for the style gallery.
type StyleInfo struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Kind    string `json:"kind"` // paragraph, character, table, numbering
	BasedOn string `json:"basedOn,omitempty"`
	Default bool   `json:"default,omitempty"`
	// Heading is 1..6 for a style that is a heading (by name, id or outline level), else 0.
	Heading int `json:"heading,omitempty"`
	// Next is the style a new paragraph after one of this style gets (w:next).
	Next    string `json:"next,omitempty"`
	QFormat bool   `json:"qFormat,omitempty"`
	// PPr and RPr are the modelled paragraph and character properties of a paragraph or character
	// style (schema.md: the same attributes as a paragraph node, and the keys of a character style
	// listed there). What the engine does not model stays in the file and is kept on save.
	PPr map[string]any `json:"pPr,omitempty"`
	RPr map[string]any `json:"rPr,omitempty"`
}

type styleDef struct {
	id, name, kind, basedOn string
	def                     bool
	outline                 int // -1: none
	node                    *xnode
}

type styleSet struct {
	root      *xnode // nil when the package has no styles part
	list      []*styleDef
	byID      map[string]*styleDef
	level     map[string]int // memo of headingLevel
	canonical map[int]string // heading level -> style id
	dirty     bool
}

// headingNamePrefixes are the names of the heading styles in the languages Word is localized in
// ("heading 1", "Titolo 1", "Überschrift 1"...).
var headingNamePrefixes = []string{
	"heading", "titolo", "überschrift", "ueberschrift", "titre", "título", "titulo", "encabezado",
	"kop", "nagłówek", "nadpis", "rubrik", "otsikko", "overskrift", "заголовок", "başlık",
	"見出し", "标题", "標題", "제목", "επικεφαλίδα", "címsor", "cabeçalho",
}

func newStyleSet(root *xnode) *styleSet {
	ss := &styleSet{root: root, byID: map[string]*styleDef{}, level: map[string]int{}, canonical: map[int]string{}}
	if root == nil {
		return ss
	}
	for _, st := range root.Kids {
		if !st.is(nsW, "style") {
			continue
		}
		id, _ := st.wattr("styleId")
		if id == "" || ss.byID[id] != nil {
			continue
		}
		d := &styleDef{id: id, outline: -1, node: st}
		d.kind, _ = st.wattr("type")
		if d.kind == "" {
			d.kind = "paragraph"
		}
		if v, ok := st.wattr("default"); ok && isTrue(v) {
			d.def = true
		}
		d.name = st.child(nsW, "name").wval()
		d.basedOn = st.child(nsW, "basedOn").wval()
		if ol := st.child(nsW, "pPr").child(nsW, "outlineLvl"); ol != nil {
			if v, err := strconv.Atoi(ol.wval()); err == nil && v >= 0 && v <= 9 {
				d.outline = v
			}
		}
		ss.list = append(ss.list, d)
		ss.byID[id] = d
	}
	// The canonical style of a heading level: by name, then by id, then by outline level.
	best := map[int]int{}
	for _, d := range ss.list {
		if d.kind != "paragraph" {
			continue
		}
		lvl, prio := d.ownHeading()
		if lvl == 0 {
			continue
		}
		if p, ok := best[lvl]; !ok || prio > p {
			best[lvl] = prio
			ss.canonical[lvl] = d.id
		}
	}
	return ss
}

// ownHeading is the heading level a style declares itself, with how sure that is (3 name, 2 id, 1 outline).
func (d *styleDef) ownHeading() (int, int) {
	if l := headingFromName(d.name); l > 0 {
		return l, 3
	}
	if l := headingFromName(d.id); l > 0 {
		return l, 2
	}
	if d.outline >= 0 && d.outline <= 5 {
		return d.outline + 1, 1
	}
	return 0, 0
}

func headingFromName(name string) int {
	n := strings.ToLower(strings.TrimSpace(name))
	if len(n) < 2 {
		return 0
	}
	digit := n[len(n)-1]
	if digit < '1' || digit > '6' {
		return 0
	}
	prefix := strings.TrimRight(strings.TrimSpace(n[:len(n)-1]), " -_")
	for _, p := range headingNamePrefixes {
		if prefix == p {
			return int(digit - '0')
		}
	}
	return 0
}

// headingLevel is the heading level of a paragraph style, following basedOn.
func (ss *styleSet) headingLevel(id string) int {
	if id == "" {
		return 0
	}
	if l, ok := ss.level[id]; ok {
		return l
	}
	l := 0
	seen := map[string]bool{}
	for cur := id; cur != "" && !seen[cur] && len(seen) < 16; {
		seen[cur] = true
		d := ss.byID[cur]
		if d == nil {
			// An unknown id: Heading1... by its spelling.
			l = headingFromName(cur)
			break
		}
		if d.kind != "paragraph" {
			break
		}
		if own, _ := d.ownHeading(); own > 0 {
			l = own
			break
		}
		if d.outline >= 6 { // body text level: not a heading, whatever it is based on
			break
		}
		cur = d.basedOn
	}
	ss.level[id] = l
	return l
}

func (ss *styleSet) infos() []StyleInfo {
	out := make([]StyleInfo, 0, len(ss.list))
	for _, d := range ss.list {
		out = append(out, ss.info(d))
	}
	return out
}

func (ss *styleSet) info(d *styleDef) StyleInfo {
	si := StyleInfo{ID: d.id, Name: d.name, Kind: d.kind, BasedOn: d.basedOn, Default: d.def, Heading: ss.headingLevel(d.id)}
	si.Next = d.node.child(nsW, "next").wval()
	si.QFormat = d.node.child(nsW, "qFormat") != nil
	if d.kind == "paragraph" {
		if m := parsePPr(d.node.child(nsW, "pPr")).attrMap(); len(m) > 0 {
			si.PPr = m
		}
	}
	if d.kind == "paragraph" || d.kind == "character" {
		if m, _ := parseRPr(d.node.child(nsW, "rPr")); len(m) > 0 {
			si.RPr = m
		}
	}
	return si
}

func (ss *styleSet) defaultParagraph() string {
	for _, d := range ss.list {
		if d.kind == "paragraph" && d.def {
			return d.id
		}
	}
	return ""
}

func isTrue(v string) bool {
	switch strings.ToLower(v) {
	case "", "1", "true", "on":
		return true
	}
	return false
}

// styleForHeading returns the style id to write for a heading of the level, adding a minimal style
// to styles.xml when the document has none. ok is false when there is no styles part to add it to.
func (ss *styleSet) styleForHeading(level int, b builder) (string, bool) {
	if id := ss.canonical[level]; id != "" {
		return id, true
	}
	if ss.root == nil {
		return "Heading" + strconv.Itoa(level), false
	}
	id := "Heading" + strconv.Itoa(level)
	for ss.byID[id] != nil {
		id = "Clarae" + id
	}
	sizes := []string{"40", "32", "28", "26", "24", "22"}
	st := b.el("style", "type", "paragraph", "styleId", id)
	st.Kids = append(st.Kids,
		b.el("name", "val", "heading "+strconv.Itoa(level)),
	)
	if dp := ss.defaultParagraph(); dp != "" {
		st.Kids = append(st.Kids, b.el("basedOn", "val", dp), b.el("next", "val", dp))
	}
	st.Kids = append(st.Kids,
		b.el("uiPriority", "val", "9"),
		b.el("qFormat"),
		b.with(b.el("pPr"), b.el("keepNext"), b.el("keepLines"), b.el("spacing", "before", "240", "after", "80"), b.el("outlineLvl", "val", strconv.Itoa(level-1))),
		b.with(b.el("rPr"), b.el("b"), b.el("sz", "val", sizes[level-1]), b.el("szCs", "val", sizes[level-1])),
	)
	ss.root.Kids = append(ss.root.Kids, st)
	d := &styleDef{id: id, name: "heading " + strconv.Itoa(level), kind: "paragraph", outline: level - 1, node: st}
	ss.list = append(ss.list, d)
	ss.byID[id] = d
	ss.canonical[level] = id
	ss.level[id] = level
	ss.dirty = true
	return id, true
}

// maxStyleEdits bounds the styles one Save may add or change.
const maxStyleEdits = 4096

var styleRank = rankTable("rsid", "name", "aliases", "basedOn", "next", "link", "autoRedefine", "hidden", "uiPriority",
	"semiHidden", "unhideWhenUsed", "qFormat", "locked", "personal", "personalCompose", "personalReply", "rsid",
	"pPr", "rPr", "tblPr", "trPr", "tcPr", "tblStylePr")

func sameJSON(a, b map[string]any) bool {
	if len(a) == 0 && len(b) == 0 {
		return true
	}
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

func validStyleID(id string) bool {
	return id != "" && len(id) <= 128 && !hasControl(id)
}

// upsert adds the styles that are new and changes the ones whose modelled properties differ from the
// file: name, basedOn, next, qFormat, pPr and rPr of a paragraph or character style. Everything else
// of an existing style (and the styles that are not given) is kept. It reports whether the part changed.
func (ss *styleSet) upsert(in []StyleInfo, b builder) (bool, error) {
	if len(in) == 0 {
		return false, nil
	}
	if len(in) > maxStyleEdits {
		return false, tooLarge("%d styles to write (limit %d)", len(in), maxStyleEdits)
	}
	if ss.root == nil {
		return false, unsupported("the document has no styles part to write styles into")
	}
	known := map[string]bool{}
	for id := range ss.byID {
		known[id] = true
	}
	seen := map[string]bool{}
	for _, s := range in {
		if !validStyleID(s.ID) || seen[s.ID] {
			return false, invalid("a style id is empty, too long, has a control character or is repeated")
		}
		seen[s.ID] = true
		known[s.ID] = true
	}
	// An echoed style that is as it is in the file needs no checks (a table style the frontend lists
	// stays a table style); every other one is validated before the first is written.
	same := make([]bool, len(in))
	for i, s := range in {
		if d := ss.byID[s.ID]; d != nil {
			cur := ss.info(d)
			same[i] = cur.Name == s.Name && cur.BasedOn == s.BasedOn && cur.Next == s.Next && cur.QFormat == s.QFormat &&
				sameJSON(cur.PPr, s.PPr) && sameJSON(cur.RPr, s.RPr)
		}
		if same[i] {
			continue
		}
		kind := s.Kind
		if d := ss.byID[s.ID]; d != nil {
			kind = d.kind
		}
		if kind == "" {
			kind = "paragraph"
		}
		if kind != "paragraph" && kind != "character" {
			return false, invalid("the style %q is a %s style, which the editor does not write", s.ID, kind)
		}
		if s.Kind != "" && s.Kind != kind {
			return false, invalid("the style %q is a %s style, not a %s one", s.ID, kind, s.Kind)
		}
		if strings.TrimSpace(s.Name) == "" || len(s.Name) > 255 || hasControl(s.Name) {
			return false, invalid("the style %q has an empty or invalid name", s.ID)
		}
		if s.BasedOn == s.ID {
			return false, invalid("the style %q is based on itself", s.ID)
		}
		for _, ref := range []string{s.BasedOn, s.Next} {
			if ref != "" && !known[ref] {
				return false, invalid("the style %q refers to %q, which does not exist", s.ID, ref)
			}
		}
	}
	changed := false
	for i, s := range in {
		if same[i] {
			continue
		}
		d := ss.byID[s.ID]
		kind := s.Kind
		if d != nil {
			kind = d.kind
		}
		if kind == "" {
			kind = "paragraph"
		}
		node := ss.writeStyle(d, kind, s, b)
		if d == nil {
			ss.root.Kids = append(ss.root.Kids, node)
		}
		changed = true
	}
	if changed {
		// Names and links may have changed what is a heading: rebuild the indexes.
		fresh := newStyleSet(ss.root)
		fresh.dirty = true
		*ss = *fresh
	}
	return changed, nil
}

// writeStyle builds or updates the w:style of a style.
func (ss *styleSet) writeStyle(d *styleDef, kind string, s StyleInfo, b builder) *xnode {
	var node *xnode
	if d == nil {
		node = b.el("style", "type", kind, "styleId", s.ID, "customStyle", "1")
	} else {
		node = d.node
	}
	var kids []ranked
	modelled := map[string]bool{"name": true, "basedOn": true, "next": true, "qFormat": true, "pPr": kind == "paragraph", "rPr": true}
	for _, k := range node.Kids {
		if k.NS == nsW && modelled[k.Local] {
			continue
		}
		kids = append(kids, ranked{styleRank.of(k), k})
	}
	add := func(x *xnode) { kids = append(kids, ranked{styleRank.of(x), x}) }
	add(b.el("name", "val", s.Name))
	if s.BasedOn != "" {
		add(b.el("basedOn", "val", s.BasedOn))
	}
	if s.Next != "" {
		add(b.el("next", "val", s.Next))
	}
	if s.QFormat {
		add(b.el("qFormat"))
	}
	if kind == "paragraph" {
		var rest []*xnode
		if d != nil {
			rest = parsePPr(d.node.child(nsW, "pPr")).styleRest()
		}
		pk, wrote := buildPPr(b, s.PPr)
		for _, x := range rest {
			if x.NS == nsW && wrote[x.Local] {
				continue
			}
			pk = append(pk, ranked{pPrRank.of(x), x})
		}
		if len(pk) > 0 {
			add(b.with(b.el("pPr"), orderedKids(pk)...))
		}
	}
	var rest []*xnode
	if d != nil {
		_, rest = parseRPr(d.node.child(nsW, "rPr"))
	}
	rk, wrote := buildRPr(b, s.RPr)
	for _, x := range rest {
		if x.NS == nsW && wrote[x.Local] {
			continue
		}
		rk = append(rk, ranked{rPrRank.of(x), x})
	}
	if len(rk) > 0 {
		add(b.with(b.el("rPr"), orderedKids(rk)...))
	}
	node.Kids = orderedKids(kids)
	return node
}
