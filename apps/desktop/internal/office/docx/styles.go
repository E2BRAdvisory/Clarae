package docx

import (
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
		out = append(out, StyleInfo{ID: d.id, Name: d.name, Kind: d.kind, BasedOn: d.basedOn, Default: d.def, Heading: ss.headingLevel(d.id)})
	}
	return out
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
