// Package cad is the technical-drawing engine behind the DXF editor (ADR-0078): a Drawing holds the
// model of a DXF file in memory, answers the viewport queries of the canvas, applies edits with undo
// and redo, snaps, picks, exports to SVG and serializes back to DXF.
//
// The engine is pure: it takes bytes or text and returns bytes or text, imports no vault or app
// package and runs in clarae-office.wasm as well as natively. The layers below it are in
// sub-packages: dxf (the file format), geom (geometry), rtree (spatial index).
//
// What is modelled and what is kept. The drawing keeps the DXF objects as lists of group-code
// pairs. The entities the editor changes (LINE, CIRCLE, ARC, LWPOLYLINE, POLYLINE 2D, ELLIPSE,
// POINT, TEXT, MTEXT, INSERT) are read from their pairs and written back by editing those pairs,
// so a group code the engine does not know stays where it was. Everything else (SPLINE, HATCH,
// DIMENSION, LEADER, SOLID, 3DFACE are drawn; unknown entities, OBJECTS, CLASSES, the layouts, the
// paper space, extended data) is kept verbatim and written back in order. A drawing that has not
// been edited serializes to the bytes it was opened from.
package cad

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"clarae/apps/desktop/internal/office/cad/dxf"
	"clarae/apps/desktop/internal/office/cad/geom"
	"clarae/apps/desktop/internal/office/cad/rtree"
)

// Limits of ADR-0078 §6.
const (
	MaxEntities = 500_000
	MaxBytes    = 32 << 20
	maxHistory  = 200
)

// Reason codes of a read-only drawing (ADR-0078 §5).
const (
	ReasonBinary   = "binary"
	ReasonSolid3D  = "solid3d"
	ReasonProxy    = "proxy"
	ReasonTooMany  = "too-many-entities"
	ReasonEncoding = "encoding"
	ReasonLegacy   = "legacy"
)

// maxEntities is MaxEntities; a variable so a test can lower it.
var maxEntities = MaxEntities

type layer struct {
	name   string
	obj    *dxf.Object
	aci    int // 1..255
	tc     int // true color or -1
	on     bool
	frozen bool
	locked bool
	ltype  string
	ltU    string // upper case
	lw     int
	sig    uint32
}

func parseLayer(o *dxf.Object) *layer {
	l := &layer{obj: o, name: o.Str(2, "0"), tc: -1, lw: -3, ltype: "CONTINUOUS", on: true}
	fl := o.Int(70, 0)
	l.frozen = fl&1 != 0
	l.locked = fl&4 != 0
	c := o.Int(62, 7)
	if c < 0 {
		l.on = false
		c = -c
	}
	if c < 1 || c > 255 {
		c = 7
	}
	l.aci = c
	if v, ok := o.Get(420); ok {
		l.tc = dxf.ParseInt(v, -1) & 0xFFFFFF
	}
	l.ltype = o.Str(6, "CONTINUOUS")
	l.ltU = strings.ToUpper(l.ltype)
	l.lw = o.Int(370, -3)
	l.sig = mix(contentHash(o), 0x9e3779b9)
	return l
}

func (l *layer) visible() bool { return l.on && !l.frozen }

func (l *layer) rgb() uint32 {
	if l.tc >= 0 {
		return uint32(l.tc) //nolint:gosec // tc is masked to 24 bits when read
	}
	return ACIColor(l.aci)
}

type ltype struct {
	name string
	dash []float64 // alternating on/off lengths; nil for continuous
}

type block struct {
	name  string
	base  geom.Pt
	ents  []*ent
	bbox  geom.BBox
	state uint8 // 0 not computed, 1 computing, 2 done
	hash  uint32
	hs    uint8
}

// Drawing is an open DXF document. It is safe for concurrent use: every method takes its lock.
type Drawing struct {
	mu sync.Mutex

	file    *dxf.File
	version string
	orig    []byte
	origUTF bool // orig is valid text that can be returned as it is

	readOnly   bool
	reasonCode string
	reason     string
	closed     bool

	ents    map[string]*ent
	byRid   []*ent
	tree    *rtree.Tree
	seed    uint64
	modelBR string // handle of the *Model_Space block record

	layers    []*layer
	layerDups map[int]bool      // index in the TABLES section of the LAYER records that repeat a name
	layerIdx  map[string]int    // upper-case name -> index
	lmemo     map[string]*layer // layerFor's cache by the name as written; reset when a layer changes
	ltypes    map[string]*ltype
	ltNames   []string
	blocks    map[string]*block
	clayer    string
	units     int
	ltscale   float64
	hdrExt    geom.BBox

	styles   []Style
	styleIdx map[styleKey]int
	epoch    uint32

	hist     []*step
	pos      int
	cleanPos int // the history position the document was opened at; -1 once that step is dropped
	rec      *step

	view struct {
		q     ViewportQuery
		valid bool
	}
}

// Kind is the kind of the session in the registry of the office module.
func (d *Drawing) Kind() string { return "cad" }

// Close releases the model.
func (d *Drawing) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.closed = true
	d.file, d.ents, d.byRid, d.tree, d.blocks, d.hist, d.orig = nil, nil, nil, nil, nil, nil, nil
	return nil
}

// ErrClosed is returned by a method called after Close.
var ErrClosed = errors.New("no-session: the drawing is closed")

// OpenText opens a DXF given as text (already decoded: ReadNote's result).
func OpenText(text string) (*Drawing, error) {
	f, err := dxf.Parse(text, dxf.Limits{MaxBytes: MaxBytes})
	if err != nil {
		return nil, wrapOpen(err)
	}
	d := &Drawing{orig: []byte(text), origUTF: true}
	if dxf.VersionNumber(f.Version()) < 1021 && !utf8.ValidString(text) {
		d.origUTF = false
	}
	note := ""
	if dxf.VersionNumber(f.Version()) < 1021 && strings.ContainsRune(text, utf8.RuneError) {
		note = "the text holds characters that could not be decoded"
	}
	return d.load(f, note)
}

// OpenBytes opens a DXF from its bytes: ASCII with a code page, UTF-8 or binary.
func OpenBytes(data []byte) (*Drawing, error) {
	f, lossy, err := dxf.ParseBytes(data, dxf.Limits{MaxBytes: MaxBytes})
	if err != nil {
		return nil, wrapOpen(err)
	}
	d := &Drawing{orig: data}
	d.origUTF = utf8.Valid(data) && !f.Binary
	return d.load(f, lossy)
}

func wrapOpen(err error) error {
	if errors.Is(err, dxf.ErrTooLarge) {
		return err
	}
	var de *dxf.Error
	if errors.As(err, &de) {
		return err
	}
	return fmt.Errorf("invalid-document: %w", err)
}

// New returns a new empty drawing (AC1032, layer 0, millimetres).
func New() *Drawing {
	text, _ := dxf.Write(newSkeleton(skeletonOptions{Units: 4}))
	d, err := OpenText(text)
	if err != nil {
		panic("cad: the blank drawing does not load: " + err.Error()) // cannot happen: a test covers it
	}
	d.orig = nil // a new drawing has no source: it is always written
	return d
}

func (d *Drawing) setReadOnly(code, reason string) {
	if !d.readOnly {
		d.readOnly, d.reasonCode, d.reason = true, code, reason
	}
}

func (d *Drawing) load(f *dxf.File, lossy string) (*Drawing, error) {
	d.version = f.Version()
	d.ents = map[string]*ent{}
	d.layerIdx = map[string]int{}
	d.ltypes = map[string]*ltype{}
	d.blocks = map[string]*block{}
	d.styleIdx = map[styleKey]int{}
	d.ltscale = 1
	d.hdrExt = geom.EmptyBox()
	d.units = 0
	d.clayer = "0"
	if f.Binary {
		d.setReadOnly(ReasonBinary, "a binary DXF is read-only")
	}
	if lossy != "" {
		d.setReadOnly(ReasonEncoding, "the text could not be decoded faithfully: "+lossy)
	}
	vn := dxf.VersionNumber(d.version)
	if vn > 1032 {
		d.setReadOnly(ReasonLegacy, "unsupported DXF version "+d.version)
	}
	if !f.Binary && lossy == "" && vn > 0 && vn < 1012 {
		if nf, err := modernize(f); err == nil {
			f = nf
		} else {
			d.setReadOnly(ReasonLegacy, "this old DXF version holds entities the editor cannot convert: "+err.Error())
		}
	}
	d.file = f
	d.readHeader()
	d.readTables()
	d.readBlocks()
	d.readEntities()
	if _, ok := d.layerIdx["0"]; !ok {
		// Every layer lookup and every new entity relies on layer 0: without its table the drawing
		// can be shown but not edited (a write could not add layers to a table that is not there).
		d.setReadOnly(ReasonLegacy, "the drawing has no layer 0")
	}
	d.styles = []Style{}
	return d, nil
}

func (d *Drawing) readHeader() {
	f := d.file
	if v, ok := f.HeaderString("$CLAYER"); ok && v != "" {
		d.clayer = v
	}
	if v, ok := f.HeaderString("$INSUNITS"); ok {
		d.units = dxf.ParseInt(v, 0)
	}
	if v, ok := f.HeaderString("$LTSCALE"); ok {
		if x := dxf.ParseFloat(v, 1); x > 0 {
			d.ltscale = x
		}
	}
	if v, ok := f.HeaderString("$HANDSEED"); ok {
		if n, err := strconv.ParseUint(strings.TrimSpace(v), 16, 64); err == nil {
			d.seed = n
		}
	}
	mn, ok1 := f.HeaderVar("$EXTMIN")
	mx, ok2 := f.HeaderVar("$EXTMAX")
	if ok1 && ok2 && len(mn) >= 2 && len(mx) >= 2 {
		lo := geom.Pt{X: dxf.ParseFloat(mn[0].Value, 0), Y: dxf.ParseFloat(mn[1].Value, 0)}
		hi := geom.Pt{X: dxf.ParseFloat(mx[0].Value, 0), Y: dxf.ParseFloat(mx[1].Value, 0)}
		// AutoCAD writes 1e20 / -1e20 for an empty drawing.
		if lo.X <= hi.X && lo.Y <= hi.Y && abs(lo.X) < 1e15 && abs(hi.X) < 1e15 && abs(lo.Y) < 1e15 && abs(hi.Y) < 1e15 {
			d.hdrExt = geom.BoxOf(lo, hi)
		}
	}
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

func (d *Drawing) readTables() {
	sec := d.file.Section("TABLES")
	if sec == nil {
		return
	}
	table := ""
	for i := range sec.Objects {
		o := &sec.Objects[i]
		switch o.Type() {
		case "TABLE":
			table = strings.ToUpper(o.Str(2, ""))
		case "ENDTAB":
			table = ""
		case "LAYER":
			if table == "LAYER" {
				l := parseLayer(o)
				key := strings.ToUpper(l.name)
				if _, dup := d.layerIdx[key]; dup {
					// A repeated layer: the first one wins and the record stays in the file, where
					// the table rewrite of an edit keeps it as it is.
					if d.layerDups == nil {
						d.layerDups = map[int]bool{}
					}
					d.layerDups[i] = true
					continue
				}
				d.layerIdx[key] = len(d.layers)
				d.layers = append(d.layers, l)
			}
		case "LTYPE":
			if table == "LTYPE" {
				name := o.Str(2, "")
				lt := &ltype{name: name}
				// Elements: 49 is the length; a complex element (74 with text or shape) carries a
				// 49 as well, which is kept as a gap of that size (the text is not drawn).
				lt.dash = o.Floats(49)
				d.ltypes[strings.ToUpper(name)] = lt
				d.ltNames = append(d.ltNames, name)
			}
		case "BLOCK_RECORD":
			if table == "BLOCK_RECORD" && strings.EqualFold(o.Str(2, ""), "*Model_Space") {
				d.modelBR = o.Handle()
			}
		}
	}
}

func (d *Drawing) readBlocks() {
	sec := d.file.Section("BLOCKS")
	if sec == nil {
		return
	}
	var cur *block
	for i := range sec.Objects {
		o := &sec.Objects[i]
		switch o.Type() {
		case "BLOCK":
			cur = &block{name: o.Str(2, ""), base: pt(o, 10, 20), bbox: geom.EmptyBox()}
			d.blocks[strings.ToUpper(cur.name)] = cur
		case "ENDBLK":
			cur = nil
		default:
			if cur != nil {
				cur.ents = append(cur.ents, d.newEnt(o))
				d.checkReadOnlyType(o.Type())
			}
		}
	}
}

func (d *Drawing) newEnt(o *dxf.Object) *ent {
	e := &ent{obj: o, kind: kindOfObject(o), layer: o.Str(8, "0"), bbox: geom.EmptyBox()}
	e.handle = o.Handle()
	e.paper = o.Int(67, 0) == 1
	return e
}

func (d *Drawing) checkReadOnlyType(t string) {
	switch t {
	case "3DSOLID", "BODY", "REGION", "MESH", "SURFACE", "EXTRUDEDSURFACE", "LOFTEDSURFACE", "REVOLVEDSURFACE", "SWEPTSURFACE", "PLANESURFACE", "NURBSURFACE":
		d.setReadOnly(ReasonSolid3D, "the drawing holds 3D solids or meshes ("+t+")")
	case "ACAD_PROXY_ENTITY":
		d.setReadOnly(ReasonProxy, "the drawing holds proxy entities of a third-party application")
	}
}

func (d *Drawing) readEntities() {
	sec := d.file.Section("ENTITIES")
	if sec == nil {
		sec = &dxf.Section{Name: "ENTITIES"}
		d.file.Sections = append(d.file.Sections, sec)
	}
	// Seed the handle allocator above every handle in the file.
	maxH := d.maxHandle()
	if d.seed <= maxH {
		d.seed = maxH + 1
	}
	if len(sec.Objects) > maxEntities {
		d.setReadOnly(ReasonTooMany, fmt.Sprintf("the drawing has more than %d entities", maxEntities))
	}
	items := make([]rtree.Item, 0, len(sec.Objects))
	d.byRid = make([]*ent, 0, len(sec.Objects))
	for i := range sec.Objects {
		o := &sec.Objects[i]
		d.checkReadOnlyType(o.Type())
		e := d.newEnt(o)
		if e.handle == "" || d.ents[e.handle] != nil {
			e.handle = d.newHandle()
			setHandle(o, e.handle)
		}
		e.rid = len(d.byRid)
		d.byRid = append(d.byRid, e)
		d.ents[e.handle] = e
		d.computeBBox(e)
		if !e.paper && e.bbox.Finite() {
			items = append(items, rtree.Item{ID: e.rid, Rect: toRect(e.bbox)})
		}
	}
	d.tree = rtree.BulkLoad(items)
}

func setHandle(o *dxf.Object, h string) {
	if i := o.Index(5, 0); i >= 0 {
		o.Pairs[i].Value = h
		return
	}
	o.Pairs = append(o.Pairs, dxf.Pair{})
	copy(o.Pairs[2:], o.Pairs[1:])
	o.Pairs[1] = dxf.Pair{Code: 5, Value: h}
}

func toRect(b geom.BBox) rtree.Rect {
	return rtree.Rect{MinX: b.MinX, MinY: b.MinY, MaxX: b.MaxX, MaxY: b.MaxY}
}

// maxHandle scans the file for the largest handle (codes 5 and 105 of every object).
func (d *Drawing) maxHandle() uint64 {
	var m uint64
	scan := func(o *dxf.Object) {
		for i := range o.Pairs {
			if c := o.Pairs[i].Code; c == 5 || c == 105 {
				if n, err := strconv.ParseUint(strings.TrimSpace(o.Pairs[i].Value), 16, 64); err == nil && n > m && n < 1<<62 {
					m = n
				}
			}
		}
	}
	for _, s := range d.file.Sections {
		if s.Name == "HEADER" {
			continue
		}
		for i := range s.Objects {
			scan(&s.Objects[i])
			for j := range s.Objects[i].Sub {
				scan(&s.Objects[i].Sub[j])
			}
		}
	}
	return m
}

func (d *Drawing) newHandle() string {
	if d.seed == 0 {
		d.seed = 1
	}
	h := strings.ToUpper(strconv.FormatUint(d.seed, 16))
	d.seed++
	return h
}

// ---- queries on the model ----

func (d *Drawing) layerFor(name string) *layer {
	if l, ok := d.lmemo[name]; ok {
		return l
	}
	var l *layer
	if i, ok := d.layerIdx[strings.ToUpper(name)]; ok {
		l = d.layers[i]
	}
	if d.lmemo == nil {
		d.lmemo = map[string]*layer{}
	}
	d.lmemo[name] = l
	return l
}

// modelEntities is the number of entities in model space.
func (d *Drawing) modelEntities() int {
	n := 0
	for _, e := range d.byRid {
		if e != nil && !e.paper {
			n++
		}
	}
	return n
}

// extents is the box of the model: the entities, and the header's extents for what has none (a
// solid the engine does not draw).
func (d *Drawing) extents() geom.BBox {
	b := geom.EmptyBox()
	if r, ok := d.tree.Bounds(); ok {
		b = geom.BBox{MinX: r.MinX, MinY: r.MinY, MaxX: r.MaxX, MaxY: r.MaxY}
	}
	if d.readOnly && d.reasonCode == ReasonSolid3D {
		b = b.Union(d.hdrExt)
	}
	if b.Empty() {
		b = d.hdrExt
	}
	return b
}

func (d *Drawing) layerInfos() []LayerInfo {
	out := make([]LayerInfo, len(d.layers))
	for i, l := range d.layers {
		out[i] = LayerInfo{Name: l.name, Color: l.aci, TrueColor: l.tc, RGB: l.rgb(), Linetype: l.ltype, Lineweight: l.lw,
			Visible: l.on && !l.frozen, Frozen: l.frozen, Locked: l.locked, Current: strings.EqualFold(l.name, d.clayer)}
	}
	return out
}

// Info summarizes the drawing.
func (d *Drawing) Info() (Info, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return Info{}, ErrClosed
	}
	return d.info(), nil
}

func (d *Drawing) info() Info {
	return Info{
		Version: d.version, WriteVersion: d.writeVersion(), ReadOnly: d.readOnly, ReasonCode: d.reasonCode, Reason: d.reason,
		Layers: d.layerInfos(), Linetypes: append([]string(nil), d.ltNames...), Extents: extentsOf(d.extents()),
		Entities: d.modelEntities(), Units: d.units, CurrentLayer: d.clayer, Dirty: !d.pristine(),
	}
}

// pristine reports whether the drawing is what it was opened as.
func (d *Drawing) pristine() bool { return d.orig != nil && d.pos == d.cleanPos }

func (d *Drawing) writeVersion() string {
	vn := dxf.VersionNumber(d.version)
	switch {
	case vn >= 1015 && vn <= 1032:
		return d.version
	case vn >= 1012 && vn < 1015:
		return "AC1015"
	}
	return "AC1032"
}

func (d *Drawing) sortedEnts() []*ent {
	out := make([]*ent, 0, len(d.ents))
	for _, e := range d.byRid {
		if e != nil {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].rid < out[j].rid })
	return out
}
