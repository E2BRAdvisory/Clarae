package cad

import (
	"math"
	"sort"
	"strings"

	"clarae/apps/desktop/internal/office/cad/dxf"
	"clarae/apps/desktop/internal/office/cad/geom"
)

// Limits of ADR-0084 §6: what is over them is kept in the file and not shown.
const (
	maxLayouts           = 256
	maxLayoutViewports   = 512
	maxActiveViewports   = 64
	maxClipVertices      = 10_000
	maxFrozenPerViewport = 64
	minPaperMM           = 1.0
	maxPaperMM           = 20_000.0
	defaultPaperW        = 420.0 // A3 landscape, the paper of a layout that says nothing sensible
	defaultPaperH        = 297.0
)

// Margins of the printable area of a sheet, in millimetres.
type Margins struct {
	Left   float64 `json:"l"`
	Bottom float64 `json:"b"`
	Right  float64 `json:"r"`
	Top    float64 `json:"t"`
}

// PaperInfo is the sheet of a layout: width and height in millimetres as the layout shows it (the
// rotation says how the plot sits on the physical sheet), the unit the file plots in (group 72: 0
// inches, 1 millimetres, 2 pixels) and the margins.
type PaperInfo struct {
	W       float64 `json:"w"`
	H       float64 `json:"h"`
	Units   int     `json:"units"`
	Margins Margins `json:"margins"`
}

// Scale is a ratio Num : Den. As a plot scale it is Num millimetres of paper for Den drawing
// units (1:50 is {1, 50}); as a viewport scale it is paper units per model unit.
type Scale struct {
	Num float64 `json:"num"`
	Den float64 `json:"den"`
}

// LayoutInfo describes a tab of the drawing: the implicit Model tab and one entry for each LAYOUT
// object. Warnings say what the engine could not use and replaced (a paper size out of range, for
// instance).
type LayoutInfo struct {
	Name       string    `json:"name"`
	Handle     string    `json:"handle"`
	Tab        int       `json:"tab"`
	Model      bool      `json:"model"`
	Implicit   bool      `json:"implicit,omitempty"` // paper space of a file with no LAYOUT object
	Paper      PaperInfo `json:"paper"`
	Rotation   int       `json:"rotation"`         // 0, 90, 180 or 270 degrees counter-clockwise
	PlotArea   string    `json:"plotArea"`         // layout, extents, limits, view, window or display
	Window     []float64 `json:"window,omitempty"` // x1 y1 x2 y2 of the plot window
	Scale      Scale     `json:"scale"`
	Fit        bool      `json:"fit"` // the plot is scaled to fit the paper
	Center     bool      `json:"center"`
	StyleSheet string    `json:"styleSheet,omitempty"`
	Viewports  int       `json:"viewports"` // the viewports of the layout, the system one excluded
	Warnings   []string  `json:"warnings,omitempty"`
}

// PaperSize is a named sheet of the standard list (millimetres, landscape: the larger side is W).
type PaperSize struct {
	Name string  `json:"name"`
	W    float64 `json:"w"`
	H    float64 `json:"h"`
}

// PaperSizes is the list of standard sheets (ISO A0..A4, ANSI A..E, Letter, Legal, Tabloid).
var PaperSizes = []PaperSize{
	{"A0", 1189, 841}, {"A1", 841, 594}, {"A2", 594, 420}, {"A3", 420, 297}, {"A4", 297, 210},
	{"ANSI A", 279.4, 215.9}, {"ANSI B", 431.8, 279.4}, {"ANSI C", 558.8, 431.8}, {"ANSI D", 863.6, 558.8}, {"ANSI E", 1117.6, 863.6},
	{"Letter", 279.4, 215.9}, {"Legal", 355.6, 215.9}, {"Tabloid", 431.8, 279.4},
}

// PaperSpec is a sheet in a request: a Name of PaperSizes or W and H in millimetres.
type PaperSpec struct {
	Name string  `json:"name,omitempty"`
	W    float64 `json:"w,omitempty"`
	H    float64 `json:"h,omitempty"`
}

// dims resolves the spec to millimetres; ok is false for a name that is not in the list and for
// sides outside 1 mm .. 20 m.
func (p PaperSpec) dims() (w, h float64, ok bool) {
	if p.Name != "" && p.W == 0 && p.H == 0 {
		for _, s := range PaperSizes {
			if strings.EqualFold(s.Name, p.Name) {
				return s.W, s.H, true
			}
		}
		return 0, 0, false
	}
	return p.W, p.H, paperOK(p.W) && paperOK(p.H)
}

func paperOK(v float64) bool { return v >= minPaperMM && v <= maxPaperMM }

// layoutRec is a LAYOUT object read from the file (or made by an op). It is immutable once it is in
// a layoutSet: an op builds a new one.
type layoutRec struct {
	obj      dxf.Object
	handle   string
	name     string
	tab      int
	br       string // block record of the paper space (AcDbLayout group 330)
	brName   string // its name: *Paper_Space, *Paper_Space0 ...
	model    bool
	implicit bool
}

// layoutSet is the state of the layouts of a drawing. Like the entities it is replaced as a whole by
// an edit, which is what makes undo a matter of swapping pointers.
type layoutSet struct {
	recs    []*layoutRec
	deleted map[string]bool   // handles of the LAYOUT objects an op deleted (the file's are dropped on write)
	delBR   map[string]bool   // block records of the deleted layouts: their blocks are not written
	br340   map[string]string // block record -> the layout it now belongs to, where that is not what the file says (a promoted layout)
	dictH   string            // the ACAD_LAYOUT dictionary
	ctabH   string            // the layout $CTAB named when the file was opened
}

func (s *layoutSet) clone() *layoutSet {
	n := &layoutSet{recs: append([]*layoutRec(nil), s.recs...), dictH: s.dictH, ctabH: s.ctabH,
		deleted: map[string]bool{}, delBR: map[string]bool{}, br340: map[string]string{}}
	for k, v := range s.br340 {
		n.br340[k] = v
	}
	for k := range s.deleted {
		n.deleted[k] = true
	}
	for k := range s.delBR {
		n.delBR[k] = true
	}
	return n
}

func (s *layoutSet) byName(n string) *layoutRec {
	for _, r := range s.recs {
		if strings.EqualFold(r.name, n) {
			return r
		}
	}
	return nil
}

func (s *layoutSet) byBR(h string) *layoutRec {
	if h == "" {
		return nil
	}
	for _, r := range s.recs {
		if r.br == h {
			return r
		}
	}
	return nil
}

func (s *layoutSet) byHandle(h string) *layoutRec {
	for _, r := range s.recs {
		if r.handle == h && h != "" {
			return r
		}
	}
	return nil
}

// paperRecs are the layouts of the paper space in tab order.
func (s *layoutSet) paperRecs() []*layoutRec {
	var out []*layoutRec
	for _, r := range s.recs {
		if !r.model {
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].tab < out[j].tab })
	return out
}

func (s *layoutSet) modelRec() *layoutRec {
	for _, r := range s.recs {
		if r.model {
			return r
		}
	}
	return nil
}

// defaultPaper is where a paper-space entity with no owner goes: the layout whose block is
// *Paper_Space, else the first tab.
func (s *layoutSet) defaultPaper() *layoutRec {
	ps := s.paperRecs()
	for _, r := range ps {
		if strings.EqualFold(r.brName, "*Paper_Space") {
			return r
		}
	}
	if len(ps) > 0 {
		return ps[0]
	}
	return nil
}

// ---- reading a LAYOUT object ----

// secView is a subclass of an object: the pairs after a 100 marker up to the next one.
type secView struct {
	o        *dxf.Object
	from, to int
}

func sectionOf(o *dxf.Object, marker string) secView {
	from := -1
	for i := range o.Pairs {
		if o.Pairs[i].Code != 100 {
			continue
		}
		if from >= 0 {
			return secView{o, from, i}
		}
		if o.Pairs[i].Value == marker {
			from = i + 1
		}
	}
	if from >= 0 {
		return secView{o, from, len(o.Pairs)}
	}
	return secView{o, 0, 0}
}

func (s secView) get(code int) (string, bool) {
	for i := s.from; i < s.to; i++ {
		if s.o.Pairs[i].Code == code {
			return s.o.Pairs[i].Value, true
		}
	}
	return "", false
}

func (s secView) str(code int) string {
	v, _ := s.get(code)
	return v
}

func (s secView) float(code int, def float64) float64 {
	if v, ok := s.get(code); ok {
		return dxf.ParseFloat(v, def)
	}
	return def
}

func (s secView) int(code, def int) int {
	if v, ok := s.get(code); ok {
		return dxf.ParseInt(v, def)
	}
	return def
}

func (s secView) valid() bool { return s.to > s.from }

// setSub sets a group inside the subclass named marker: the first pair with the code, or a new one at
// the end of the subclass (before the extended data and the 102 groups). It does nothing when the
// object has no such subclass.
func setSub(o *dxf.Object, marker string, code int, v string) {
	s := sectionOf(o, marker)
	if !s.valid() {
		return
	}
	for i := s.from; i < s.to; i++ {
		if o.Pairs[i].Code == code {
			o.Pairs[i].Value = v
			return
		}
	}
	at := s.to
	for i := s.from; i < s.to; i++ {
		if c := o.Pairs[i].Code; c >= 1000 || c == 102 {
			at = i
			break
		}
	}
	insertPair(o, at, dxf.Pair{Code: code, Value: v})
}

func setSubFloat(o *dxf.Object, marker string, code int, v float64) {
	setSub(o, marker, code, dxf.FormatFloat(v))
}

func insertPair(o *dxf.Object, at int, p dxf.Pair) {
	o.Pairs = append(o.Pairs, dxf.Pair{})
	copy(o.Pairs[at+1:], o.Pairs[at:])
	o.Pairs[at] = p
}

const (
	markPlot   = "AcDbPlotSettings"
	markLayout = "AcDbLayout"
)

func parseLayoutRec(o *dxf.Object, brName map[string]string) *layoutRec {
	ls := sectionOf(o, markLayout)
	if !ls.valid() {
		return nil
	}
	r := &layoutRec{obj: o.Clone(), handle: o.Handle(), name: ls.str(1), tab: ls.int(71, 0), br: ls.str(330)}
	r.brName = brName[r.br]
	r.model = strings.EqualFold(r.brName, "*Model_Space") || (r.br == "" && strings.EqualFold(r.name, "Model") && r.tab == 0)
	if r.name == "" {
		return nil
	}
	return r
}

// readLayouts reads the LAYOUT objects (the OBJECTS section is not touched) and the block record
// names; a file with paper space entities and no layout gets an implicit one.
func (d *Drawing) readLayouts() {
	s := &layoutSet{deleted: map[string]bool{}, delBR: map[string]bool{}, br340: map[string]string{}}
	brName := map[string]string{}
	if sec := d.file.Section("TABLES"); sec != nil {
		table := ""
		for i := range sec.Objects {
			o := &sec.Objects[i]
			switch o.Type() {
			case "TABLE":
				table = strings.ToUpper(o.Str(2, ""))
			case "ENDTAB":
				table = ""
			case "BLOCK_RECORD":
				if table == "BLOCK_RECORD" {
					brName[o.Handle()] = o.Str(2, "")
				}
			}
		}
	}
	ctab, _ := d.file.HeaderString("$CTAB")
	if sec := d.file.Section("OBJECTS"); sec != nil {
		seen := map[string]bool{}
		for i := range sec.Objects {
			o := &sec.Objects[i]
			if o.Type() != "LAYOUT" {
				continue
			}
			if s.dictH == "" {
				s.dictH = o.Str(330, "")
			}
			r := parseLayoutRec(o, brName)
			if r == nil || len(s.recs) >= maxLayouts || (r.handle != "" && seen[r.handle]) {
				continue
			}
			seen[r.handle] = true
			s.recs = append(s.recs, r)
			if ctab != "" && strings.EqualFold(ctab, r.name) {
				s.ctabH = r.handle
			}
		}
	}
	if s.dictH != "" {
		found := false
		if sec := d.file.Section("OBJECTS"); sec != nil {
			for i := range sec.Objects {
				if sec.Objects[i].Type() == "DICTIONARY" && sec.Objects[i].Handle() == s.dictH {
					found = true
					break
				}
			}
		}
		if !found {
			s.dictH = "" // new layouts could not be listed: the drawing cannot get any
		}
	}
	d.lay, d.layOrig = s, s
	if s.defaultPaper() == nil && d.hasPaperEnts() {
		s.recs = append(s.recs, &layoutRec{name: "Layout1", tab: 1, implicit: true, obj: dxf.Object{}})
	}
}

func (d *Drawing) hasPaperEnts() bool {
	for _, e := range d.byRid {
		if e != nil && e.paper {
			return true
		}
	}
	for _, b := range d.blocks {
		if strings.HasPrefix(strings.ToUpper(b.name), "*PAPER_SPACE") && len(b.ents) > 0 {
			return true
		}
	}
	return false
}

// layoutsDirty reports whether the layouts differ from the file's.
func (d *Drawing) layoutsDirty() bool { return d.lay != d.layOrig }

// ---- the entities of a layout ----

// paperEnt is an entity of the paper space: in the ENTITIES section (blk is nil) or in the block of
// its layout (blk and idx).
type paperEnt struct {
	e   *ent
	blk *block
	idx int
}

// paperOwner is the layout a paper-space entity of the ENTITIES section belongs to: its owner block
// record (330), else the layout tab it names (410), else the default layout.
func (d *Drawing) paperOwner(e *ent) *layoutRec {
	s := d.lay
	if r := s.byBR(e.obj.Str(330, "")); r != nil && !r.model {
		return r
	}
	if n := e.obj.Str(410, ""); n != "" {
		if r := s.byName(n); r != nil && !r.model {
			return r
		}
	}
	return s.defaultPaper()
}

// entitiesInBlocks reports whether the entities of the layout are written in the ENTITIES section
// (the layout whose block is *Paper_Space, and an implicit one) rather than in a block of its own.
func (d *Drawing) entitiesInSection(r *layoutRec) bool {
	return r.implicit || strings.EqualFold(r.brName, "*Paper_Space") || d.blockOf(r) == nil
}

func (d *Drawing) blockOf(r *layoutRec) *block {
	if r.br == "" {
		return nil
	}
	names := make([]string, 0, 2)
	for k, b := range d.blocks {
		if b.br == r.br {
			names = append(names, k)
		}
	}
	if len(names) == 0 {
		return nil
	}
	sort.Strings(names)
	return d.blocks[names[0]]
}

// layoutEnts lists the entities of a layout in file order.
func (d *Drawing) layoutEnts(r *layoutRec) []paperEnt {
	var out []paperEnt
	for _, e := range d.byRid {
		if e != nil && e.paper && d.paperOwner(e) == r {
			out = append(out, paperEnt{e: e})
		}
	}
	if b := d.blockOf(r); b != nil && !strings.EqualFold(b.name, "*Paper_Space") {
		for i, e := range b.ents {
			out = append(out, paperEnt{e: e, blk: b, idx: i})
		}
	}
	return out
}

// ---- the layouts as Info reports them ----

func rotationOf(v int) int {
	switch v {
	case 1:
		return 90
	case 2:
		return 180
	case 3:
		return 270
	}
	return 0
}

var plotAreas = []string{"display", "extents", "limits", "view", "window", "layout"}

func (d *Drawing) layoutInfos() []LayoutInfo {
	out := []LayoutInfo{}
	m := d.lay.modelRec()
	mi := LayoutInfo{Name: "Model", Model: true, Paper: PaperInfo{Units: 1}, PlotArea: "extents", Scale: Scale{1, 1}, Fit: true}
	if m != nil {
		mi.Name, mi.Handle = m.name, m.handle
	}
	out = append(out, mi)
	groups := d.paperGroups()
	for _, r := range d.lay.paperRecs() {
		out = append(out, d.layoutInfoWith(r, groups[r]))
	}
	return out
}

// paperGroups splits the paper-space entities of the ENTITIES section by layout in one pass (Info asks
// for every layout: one pass instead of one for each).
func (d *Drawing) paperGroups() map[*layoutRec][]paperEnt {
	g := map[*layoutRec][]paperEnt{}
	for _, e := range d.byRid {
		if e != nil && e.paper {
			if r := d.paperOwner(e); r != nil {
				g[r] = append(g[r], paperEnt{e: e})
			}
		}
	}
	for _, r := range d.lay.paperRecs() {
		if b := d.blockOf(r); b != nil && !strings.EqualFold(b.name, "*Paper_Space") {
			for i, e := range b.ents {
				g[r] = append(g[r], paperEnt{e: e, blk: b, idx: i})
			}
		}
	}
	return g
}

func (d *Drawing) layoutInfo(r *layoutRec) LayoutInfo { return d.layoutInfoWith(r, d.layoutEnts(r)) }

func (d *Drawing) layoutInfoWith(r *layoutRec, pes []paperEnt) LayoutInfo {
	li := LayoutInfo{Name: r.name, Handle: r.handle, Tab: r.tab, Model: r.model, Implicit: r.implicit, PlotArea: "layout", Scale: Scale{1, 1}, Fit: true}
	li.Paper = PaperInfo{W: defaultPaperW, H: defaultPaperH, Units: 1}
	warn := func(w string) { li.Warnings = append(li.Warnings, w) }
	if r.implicit {
		warn("no-layout-object")
	} else {
		ps := sectionOf(&r.obj, markPlot)
		w, h := ps.float(44, 0), ps.float(45, 0)
		if paperOK(w) && paperOK(h) {
			li.Paper.W, li.Paper.H = w, h
		} else {
			warn("paper-default")
		}
		if u := ps.int(72, 1); u >= 0 && u <= 2 {
			li.Paper.Units = u
		}
		mg := Margins{ps.float(40, 0), ps.float(41, 0), ps.float(42, 0), ps.float(43, 0)}
		li.Paper.Margins = sanitizeMargins(mg, li.Paper.W, li.Paper.H)
		li.Rotation = rotationOf(ps.int(73, 0))
		if a := ps.int(74, 5); a >= 0 && a < len(plotAreas) {
			li.PlotArea = plotAreas[a]
		}
		if li.PlotArea == "window" {
			li.Window = []float64{ps.float(48, 0), ps.float(49, 0), ps.float(140, 0), ps.float(141, 0)}
		}
		flags := ps.int(70, 0)
		li.Center = flags&4 != 0
		std := flags&16 != 0
		li.Fit = std && ps.int(75, 0) == 0
		num, den := ps.float(142, 1), ps.float(143, 1)
		if !(num > 0 && den > 0) || num-num != 0 || den-den != 0 {
			num, den = 1, 1
		}
		li.Scale = Scale{num, den}
		li.StyleSheet = ps.str(7)
	}
	n := 0
	for _, pe := range pes {
		if pe.e.obj.Type() == "VIEWPORT" && vpSection(pe.e.obj).int(69, 0) != 1 && n < maxLayoutViewports {
			n++
		}
	}
	li.Viewports = n
	return li
}

func sanitizeMargins(m Margins, w, h float64) Margins {
	ok := func(v, side float64) float64 {
		if !(v >= 0) || v-v != 0 || v > side/2 {
			return 0
		}
		return v
	}
	return Margins{ok(m.Left, w), ok(m.Bottom, h), ok(m.Right, w), ok(m.Top, h)}
}

var _ = math.Pi
var _ geom.Pt
