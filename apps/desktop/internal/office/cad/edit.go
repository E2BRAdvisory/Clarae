package cad

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"clarae/apps/desktop/internal/office/cad/dxf"
	"clarae/apps/desktop/internal/office/cad/geom"
	"clarae/apps/desktop/internal/office/cad/rtree"
)

type entChange struct {
	handle        string
	before, after *ent
}

type layerChange struct {
	idx           int
	before, after *layer
}

type blockChange struct {
	blk           *block
	idx           int
	before, after *ent
}

// blockSetChange replaces the whole entity list of a block (a regenerated dimension block).
type blockSetChange struct {
	blk           *block
	before, after []*ent
}

// blockDefChange is the creation of a block definition (undone by removing it).
type blockDefChange struct{ blk *block }

// orderChange is a change of the draw-order key of an entity (by rid); had/has say whether the key
// was explicit before and after (without one the key is the rid).
type orderChange struct {
	rid           int
	before, after float64
	had, has      bool
}

// step is one undo unit: everything one Apply changed.
type step struct {
	ents      []entChange
	layers    []layerChange
	blocks    []blockChange
	blockSets []blockSetChange
	blockDefs []blockDefChange
	orders    []orderChange
	clayer    [2]string
	clayerSet bool
	dim       [2]string
	dimSet    bool
	lay       [2]*layoutSet // the layouts before and after (ADR-0084)
	laySet    bool
	con       [2]*conSet // the constraints before and after (ADR-0085)
	conChange bool
}

func (s *step) empty() bool {
	return len(s.ents) == 0 && len(s.layers) == 0 && len(s.blocks) == 0 && len(s.blockSets) == 0 && len(s.blockDefs) == 0 &&
		len(s.orders) == 0 && !s.clayerSet && !s.dimSet && !s.laySet && !s.conChange
}

const maxOps = 10_000

var errNoSuchLayer = "invalid: unknown layer"

// ---- primitives of mutation (every change goes through them, so undo is complete) ----

func (d *Drawing) setEnt(handle string, e *ent) {
	old := d.ents[handle]
	if d.rec != nil {
		d.rec.ents = append(d.rec.ents, entChange{handle, old, e})
	}
	if d.dimUse != nil {
		if old != nil && old.kind == kDimension {
			d.dimUse[strings.ToUpper(old.obj.Str(2, ""))]--
		}
		if e != nil && e.kind == kDimension {
			d.dimUse[strings.ToUpper(e.obj.Str(2, ""))]++
		}
	}
	if old != nil {
		if old.infinite() {
			delete(d.inf, old.rid)
		} else if !old.paper && old.bbox.Finite() {
			d.tree.Delete(old.rid, toRect(old.bbox))
		}
	}
	if e == nil {
		delete(d.ents, handle)
		if old != nil {
			d.byRid[old.rid] = nil
		}
		return
	}
	if e.rid < 0 {
		if old != nil {
			e.rid = old.rid
		} else {
			e.rid = len(d.byRid)
			d.byRid = append(d.byRid, nil)
			d.keepOnTop(e.rid)
		}
	}
	d.byRid[e.rid] = e
	d.ents[handle] = e
	if e.bbox.Empty() {
		d.computeBBox(e)
	}
	if e.infinite() {
		if !e.paper {
			d.inf[e.rid] = struct{}{}
		}
	} else if !e.paper && e.bbox.Finite() {
		d.tree.Insert(e.rid, toRect(e.bbox))
	}
}

func (d *Drawing) setLayerAt(idx int, l *layer) {
	var before *layer
	if idx < len(d.layers) {
		before = d.layers[idx]
	}
	if d.rec != nil {
		d.rec.layers = append(d.rec.layers, layerChange{idx, before, l})
	}
	d.moveLayer(idx, before, l)
}

// deleteLayerAt removes the layer at idx from the table (undoable).
func (d *Drawing) deleteLayerAt(idx int) {
	before := d.layers[idx]
	if d.rec != nil {
		d.rec.layers = append(d.rec.layers, layerChange{idx, before, nil})
	}
	d.moveLayer(idx, before, nil)
}

// moveLayer takes slot idx of the table from the state "from" to the state "to": a nil from is an
// insertion (a new layer, or the undo of a delete), a nil to a removal (the undo of a new layer, or a
// delete), anything else a replacement.
func (d *Drawing) moveLayer(idx int, from, to *layer) {
	d.lmemo = nil
	d.epoch++
	switch {
	case to == nil:
		if idx < len(d.layers) {
			d.layers = append(d.layers[:idx], d.layers[idx+1:]...)
		}
	case from == nil:
		if idx >= len(d.layers) {
			d.layers = append(d.layers, to)
		} else {
			d.layers = append(d.layers, nil)
			copy(d.layers[idx+1:], d.layers[idx:])
			d.layers[idx] = to
		}
	default:
		if idx < len(d.layers) {
			d.layers[idx] = to
		}
	}
	d.layerIdx = make(map[string]int, len(d.layers))
	for i, l := range d.layers {
		d.layerIdx[strings.ToUpper(l.name)] = i
	}
}

func (d *Drawing) setBlockEnt(b *block, idx int, e *ent) {
	if d.rec != nil {
		d.rec.blocks = append(d.rec.blocks, blockChange{b, idx, b.ents[idx], e})
	}
	b.ents[idx] = e
	d.invalidateBlocks()
}

func (d *Drawing) invalidateBlocks() {
	d.epoch++
	for _, b := range d.blocks {
		b.state, b.hs = 0, 0
		b.bbox = geom.EmptyBox()
	}
	// Block entities cache their box: it is recomputed by blockBox.
}

func (d *Drawing) setCurrentLayer(name string) {
	if d.rec != nil && !d.rec.clayerSet {
		d.rec.clayer[0], d.rec.clayerSet = d.clayer, true
	}
	d.clayer = name
	if d.rec != nil {
		d.rec.clayer[1] = name
	}
}

// ---- Apply ----

// opError is an error of an op with a stable code (the text starts with it).
type opError struct{ code, msg string }

func (e *opError) Error() string { return e.code + ": " + e.msg }

func codedf(code, format string, a ...any) error {
	return &opError{code, fmt.Sprintf(format, a...)}
}

// maxWork bounds the curve-against-curve tests of one Apply (trim, extend, fillet, join): a drawing of
// half a million entities and an op asking for every pair would run for minutes.
const maxWork = 4_000_000

type applyAcc struct {
	added, skipped []string
	layerNames     map[string]bool
	layersChanged  bool
	purged         []string
	work           int
	removedCons    []string        // constraints taken away with their entities
	used           map[string]bool // usedLayersFor's cache
	usedStamp      int
}

// spend charges n units of work and fails when the budget of the Apply is spent.
func (acc *applyAcc) spend(n int) error {
	acc.work += n
	if acc.work > maxWork {
		return codedf("too-large", "the operation needs too many intersection tests")
	}
	return nil
}

// Apply runs the ops as one undoable step. If any op fails nothing changes.
func (d *Drawing) Apply(ops []Op) (Patch, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return Patch{}, ErrClosed
	}
	if d.readOnly {
		return Patch{}, fmt.Errorf("read-only: %s", d.reason)
	}
	if len(ops) == 0 || len(ops) > maxOps {
		return Patch{}, fmt.Errorf("invalid: between 1 and %d ops", maxOps)
	}
	d.rec = &step{}
	seed0 := d.seed // a failed Apply leaves no trace, not even in the handle counter
	acc := &applyAcc{layerNames: map[string]bool{}}
	for i := range ops {
		if err := d.applyOp(&ops[i], acc); err != nil {
			rec := d.rec
			d.rec = nil
			d.revert(rec)
			d.seed = seed0
			var oe *opError
			if errors.As(err, &oe) { // the code first, as every error of the service has it
				return Patch{}, fmt.Errorf("%s: op %d (%s): %s", oe.code, i, ops[i].Op, oe.msg)
			}
			return Patch{}, fmt.Errorf("op %d (%s): %w", i, ops[i].Op, err)
		}
	}
	if err := d.enforceConstraints(ops, acc); err != nil {
		rec := d.rec
		d.rec = nil
		d.revert(rec)
		d.seed = seed0
		var oe *opError
		if errors.As(err, &oe) {
			return Patch{}, fmt.Errorf("%s: %s", oe.code, oe.msg)
		}
		return Patch{}, err
	}
	rec := d.rec
	d.rec = nil
	if rec.empty() {
		return d.patchFor(&step{}, acc), nil
	}
	d.hist = append(d.hist[:d.pos], rec)
	d.pos++
	if len(d.hist) > maxHistory {
		d.hist = d.hist[1:]
		d.pos--
		d.cleanPos--
		if d.cleanPos < -1 {
			d.cleanPos = -1
		}
	}
	return d.patchFor(rec, acc), nil
}

func (d *Drawing) applyOp(op *Op, acc *applyAcc) error {
	switch op.Op {
	case "add":
		return d.opAdd(op, acc)
	case "move":
		if !finiteAll(op.Dx, op.Dy) {
			return fmt.Errorf("invalid: move distance")
		}
		return d.opTransform(op, geom.Translate(op.Dx, op.Dy), false, acc)
	case "copy":
		if !finiteAll(op.Dx, op.Dy) {
			return fmt.Errorf("invalid: copy distance")
		}
		return d.opTransform(op, geom.Translate(op.Dx, op.Dy), true, acc)
	case "rotate":
		if !finiteAll(op.Angle, op.BaseX, op.BaseY) {
			return fmt.Errorf("invalid: rotation")
		}
		return d.opTransform(op, geom.Rotate(geom.Rad(op.Angle), geom.Pt{X: op.BaseX, Y: op.BaseY}), false, acc)
	case "scale":
		if !finiteAll(op.Factor, op.BaseX, op.BaseY) || op.Factor <= 0 || op.Factor > 1e6 {
			return fmt.Errorf("invalid: scale factor must be in (0, 1e6]")
		}
		return d.opTransform(op, geom.ScaleAbout(op.Factor, op.Factor, geom.Pt{X: op.BaseX, Y: op.BaseY}), false, acc)
	case "erase":
		return d.opErase(op, acc)
	case "offset":
		return d.opOffset(op, acc)
	case "setProps":
		return d.opSetProps(op, acc)
	case "setText":
		return d.opSetText(op, acc)
	case "layer":
		return d.opLayer(op, acc)
	case "trim":
		return d.opTrimExtend(op, acc, false)
	case "extend":
		return d.opTrimExtend(op, acc, true)
	case "fillet":
		return d.opFillet(op, acc, false)
	case "chamfer":
		return d.opFillet(op, acc, true)
	case "mirror":
		return d.opMirror(op, acc)
	case "stretch":
		return d.opStretch(op, acc)
	case "break":
		return d.opBreak(op, acc)
	case "join":
		return d.opJoin(op, acc)
	case "explode":
		return d.opExplode(op, acc)
	case "setGeometry":
		return d.opSetGeometry(op, acc)
	case "setHatch":
		return d.opSetHatch(op, acc)
	case "block":
		return d.opBlock(op, acc)
	case "insert":
		return d.opInsert(op, acc)
	case "setAttribute":
		return d.opSetAttribute(op, acc)
	case "array":
		return d.opArray(op, acc)
	case "drawOrder":
		return d.opDrawOrder(op, acc)
	case "setDimText":
		return d.opSetDimText(op, acc)
	case "setDimStyle":
		return d.opSetDimStyle(op, acc)
	case "addConstraint", "setConstraint", "deleteConstraint", "solve":
		return d.applyConstraintOp(op, acc)
	case "addLayout", "renameLayout", "deleteLayout", "copyLayout", "setPageSetup", "addViewport", "setViewport", "deleteViewport":
		return d.applyLayoutOp(op, acc)
	}
	return fmt.Errorf("invalid: unknown op %q", op.Op)
}

func finiteAll(v ...float64) bool {
	for _, x := range v {
		if math.IsNaN(x) || math.IsInf(x, 0) || math.Abs(x) > 1e12 {
			return false
		}
	}
	return true
}

func (d *Drawing) lockedLayer(name string) bool {
	l := d.layerFor(name)
	return l != nil && l.locked
}

// target returns the entity of an id if the op may change it.
func (d *Drawing) target(id string, acc *applyAcc, needEditable bool) *ent {
	e := d.ents[id]
	if e == nil || e.paper || d.lockedLayer(e.layer) || (needEditable && !e.editable()) {
		acc.skipped = append(acc.skipped, id)
		return nil
	}
	return e
}

func (d *Drawing) modified(old *ent, o *dxf.Object) *ent {
	ne := &ent{handle: old.handle, rid: -1, obj: o, kind: old.kind, layer: o.Str(8, "0"), bbox: geom.EmptyBox(), paper: old.paper}
	return ne
}

// ---- transform / copy ----

func (d *Drawing) opTransform(op *Op, xf geom.Affine, cp bool, acc *applyAcc) error {
	if len(op.IDs) == 0 {
		return fmt.Errorf("invalid: no entity")
	}
	for _, id := range op.IDs {
		e := d.target(id, acc, true)
		if e == nil {
			continue
		}
		if e.kind == kDimension {
			if err := d.transformDim(e, xf, cp, acc); err != nil {
				return err
			}
			continue
		}
		o := e.obj.Clone()
		// The coordinates are stored in the OCS of the entity: in a mirrored one (extrusion
		// (0,0,-1), its own inverse) the edit is the conjugate of the world transform.
		xfo := xf
		if m := e.ocs(); !m.IsIdentity() {
			xfo = m.Then(xf).Then(m)
		}
		if !transformObj(&o, e.kind, xfo) {
			acc.skipped = append(acc.skipped, id)
			continue
		}
		if cp {
			h := d.newHandle()
			d.rehandle(&o, h)
			ne := &ent{handle: h, rid: -1, obj: &o, kind: e.kind, layer: o.Str(8, "0"), bbox: geom.EmptyBox()}
			d.setEnt(h, ne)
			acc.added = append(acc.added, h)
		} else {
			d.setEnt(e.handle, d.modified(e, &o))
		}
	}
	return nil
}

// rehandle gives a copy its own handle (and its sub-objects theirs) and drops what refers to
// objects of the original: extension dictionaries and reactors.
func (d *Drawing) rehandle(o *dxf.Object, h string) {
	old := o.Handle()
	stripGroups(o)
	o.Set(5, h)
	for i := range o.Sub {
		stripGroups(&o.Sub[i])
		o.Sub[i].Set(5, d.newHandle())
		// VERTEX, ATTRIB and SEQEND are owned (330) by their parent: the copy's own.
		if old != "" && o.Sub[i].Str(330, "") == old {
			o.Sub[i].Set(330, h)
		}
	}
}

// stripXData removes the extended data (group codes 1000 and above) of an object.
func stripXData(o *dxf.Object) {
	out := o.Pairs[:0]
	for _, p := range o.Pairs {
		if p.Code >= 1000 {
			continue
		}
		out = append(out, p)
	}
	o.Pairs = out
}

func stripGroups(o *dxf.Object) {
	out := o.Pairs[:0]
	depth := 0
	for _, p := range o.Pairs {
		if p.Code == 102 {
			if strings.HasPrefix(p.Value, "{") {
				depth++
				continue
			}
			if strings.HasPrefix(p.Value, "}") && depth > 0 {
				depth--
				continue
			}
		}
		if depth > 0 {
			continue
		}
		out = append(out, p)
	}
	o.Pairs = out
}

// mapPts applies fn to the points (cx, cy) of the object: the first, or all of them.
func mapPts(o *dxf.Object, cx, cy int, all bool, fn func(geom.Pt) geom.Pt) {
	for i := 0; i+1 < len(o.Pairs); i++ {
		if o.Pairs[i].Code == cx && o.Pairs[i+1].Code == cy {
			p := fn(geom.Pt{X: dxf.ParseFloat(o.Pairs[i].Value, 0), Y: dxf.ParseFloat(o.Pairs[i+1].Value, 0)})
			o.Pairs[i].Value, o.Pairs[i+1].Value = dxf.FormatFloat(p.X), dxf.FormatFloat(p.Y)
			if !all {
				return
			}
		}
	}
}

func scaleCode(o *dxf.Object, code int, s float64) {
	for i := range o.Pairs {
		if o.Pairs[i].Code == code {
			o.Pairs[i].Value = dxf.FormatFloat(dxf.ParseFloat(o.Pairs[i].Value, 0) * s)
		}
	}
}

func addAngle(o *dxf.Object, code int, deg float64) {
	if deg == 0 {
		return
	}
	v := math.Mod(o.Float(code, 0)+deg, 360)
	if v < 0 {
		v += 360
	}
	o.SetFloat(code, v)
}

// transformObj applies a similarity to the pairs of an entity.
func transformObj(o *dxf.Object, k kind, xf geom.Affine) bool {
	if !xf.IsSimilarity() || xf.Det() <= 0 {
		return false
	}
	s := xf.ScaleFactor()
	ang := geom.Deg(xf.Angle())
	p := xf.Apply
	switch k {
	case kLine:
		mapPts(o, 10, 20, false, p)
		mapPts(o, 11, 21, false, p)
	case kCircle:
		mapPts(o, 10, 20, false, p)
		scaleCode(o, 40, s)
	case kArc:
		mapPts(o, 10, 20, false, p)
		scaleCode(o, 40, s)
		addAngle(o, 50, ang)
		addAngle(o, 51, ang)
	case kLWPoly:
		mapPts(o, 10, 20, true, p)
		if s != 1 {
			scaleCode(o, 40, s)
			scaleCode(o, 41, s)
			scaleCode(o, 43, s)
		}
	case kPoly2D:
		for i := range o.Sub {
			if o.Sub[i].Type() == "VERTEX" {
				mapPts(&o.Sub[i], 10, 20, false, p)
				if s != 1 {
					scaleCode(&o.Sub[i], 40, s)
					scaleCode(&o.Sub[i], 41, s)
				}
			}
		}
		if s != 1 {
			scaleCode(o, 40, s)
			scaleCode(o, 41, s)
		}
	case kEllipse:
		mapPts(o, 10, 20, false, p)
		mapPts(o, 11, 21, false, xf.ApplyVec)
	case kPoint:
		mapPts(o, 10, 20, false, p)
	case kSpline:
		mapPts(o, 10, 20, true, p)
		mapPts(o, 11, 21, true, p)
		mapPts(o, 12, 22, false, xf.ApplyVec)
		mapPts(o, 13, 23, false, xf.ApplyVec)
	case kXLine, kRay:
		mapPts(o, 10, 20, false, p)
		mapPts(o, 11, 21, false, xf.ApplyVec)
	case kSolid:
		for _, c := range []int{10, 11, 12, 13} {
			mapPts(o, c, c+10, false, p)
		}
	case kText, kMText:
		transformText(o, xf, s, ang)
	case kHatch:
		return transformHatch(o, xf)
	case kInsert:
		mapPts(o, 10, 20, false, p)
		if s != 1 {
			for _, c := range []int{41, 42, 43} {
				o.SetFloat(c, o.Float(c, 1)*s)
			}
			scaleCode(o, 44, s)
			scaleCode(o, 45, s)
		}
		if ang != 0 {
			addAngle(o, 50, ang)
		}
		for i := range o.Sub {
			if o.Sub[i].Type() == "ATTRIB" {
				transformText(&o.Sub[i], xf, s, ang)
			}
		}
	default:
		return false
	}
	return true
}

func transformText(o *dxf.Object, xf geom.Affine, s, ang float64) {
	mapPts(o, 10, 20, false, xf.Apply)
	if o.Type() == "MTEXT" {
		if _, ok := o.Get(11); ok {
			mapPts(o, 11, 21, false, xf.ApplyVec)
		} else if ang != 0 {
			addAngle(o, 50, ang)
		}
		scaleCode(o, 40, s)
		scaleCode(o, 41, s)
		return
	}
	if _, ok := o.Get(11); ok {
		mapPts(o, 11, 21, false, xf.Apply)
	}
	scaleCode(o, 40, s)
	if ang != 0 || o.Int(50, 0) != 0 {
		addAngle(o, 50, ang)
	}
}

// ---- erase ----

func (d *Drawing) opErase(op *Op, acc *applyAcc) error {
	if len(op.IDs) == 0 {
		return fmt.Errorf("invalid: no entity")
	}
	for _, id := range op.IDs {
		e := d.target(id, acc, false)
		if e == nil {
			continue
		}
		d.setEnt(id, nil)
	}
	return nil
}

// ---- properties ----

func (d *Drawing) checkProps(p *Props) error {
	if p == nil {
		return nil
	}
	if p.Layer != nil {
		if d.layerFor(*p.Layer) == nil {
			return fmt.Errorf("%s %q", errNoSuchLayer, *p.Layer)
		}
	}
	if p.Color != nil && (*p.Color < 0 || *p.Color > 256) {
		return fmt.Errorf("invalid: color index %d", *p.Color)
	}
	if p.TrueColor != nil && (*p.TrueColor < -1 || *p.TrueColor > 0xFFFFFF) {
		return fmt.Errorf("invalid: true color")
	}
	if p.Linetype != nil {
		u := strings.ToUpper(*p.Linetype)
		if u != "BYLAYER" && u != "BYBLOCK" && d.ltypes[u] == nil {
			return fmt.Errorf("invalid: unknown linetype %q", *p.Linetype)
		}
	}
	if p.Lineweight != nil {
		w := *p.Lineweight
		if w != -1 && w != -2 && w != -3 && (w < 0 || w > 211) {
			return fmt.Errorf("invalid: lineweight %d", w)
		}
	}
	return nil
}

// setEntityProp sets a group of the AcDbEntity part of an entity, keeping it before the subclass
// markers of the entity itself.
func setEntityProp(o *dxf.Object, code int, v string) {
	if i := o.Index(code, 0); i >= 0 {
		o.Pairs[i].Value = v
		return
	}
	at := -1
	seenEntity := false
	for i := range o.Pairs {
		if o.Pairs[i].Code == 100 {
			if !seenEntity && o.Pairs[i].Value == "AcDbEntity" {
				seenEntity = true
				continue
			}
			if seenEntity {
				at = i
				break
			}
		}
	}
	if at < 0 {
		o.Set(code, v)
		return
	}
	o.Pairs = append(o.Pairs, dxf.Pair{})
	copy(o.Pairs[at+1:], o.Pairs[at:])
	o.Pairs[at] = dxf.Pair{Code: code, Value: v}
}

func applyProps(o *dxf.Object, p *Props) {
	if p.Layer != nil {
		setEntityProp(o, 8, *p.Layer)
		for i := range o.Sub {
			o.Sub[i].Set(8, *p.Layer)
		}
	}
	if p.Color != nil {
		setEntityProp(o, 62, fmt.Sprint(*p.Color))
	}
	if p.TrueColor != nil {
		if *p.TrueColor < 0 {
			o.Remove(420)
		} else {
			setEntityProp(o, 420, fmt.Sprint(*p.TrueColor))
		}
	}
	if p.Linetype != nil {
		setEntityProp(o, 6, *p.Linetype)
	}
	if p.Lineweight != nil {
		setEntityProp(o, 370, fmt.Sprint(*p.Lineweight))
	}
}

func (d *Drawing) opSetProps(op *Op, acc *applyAcc) error {
	if op.Props == nil || len(op.IDs) == 0 {
		return fmt.Errorf("invalid: no properties or no entity")
	}
	if err := d.checkProps(op.Props); err != nil {
		return err
	}
	for _, id := range op.IDs {
		e := d.target(id, acc, false)
		if e == nil {
			continue
		}
		o := e.obj.Clone()
		applyProps(&o, op.Props)
		d.setEnt(id, d.modified(e, &o))
	}
	return nil
}

// ---- add ----

func (d *Drawing) commonPairs(layerName string, p *Props) []dxf.Pair {
	if layerName == "" {
		layerName = d.clayer
	}
	if p != nil && p.Layer != nil {
		layerName = *p.Layer
	}
	if d.layerFor(layerName) == nil {
		layerName = "0"
	}
	out := []dxf.Pair{{Code: 8, Value: layerName}}
	if p != nil {
		if p.Linetype != nil {
			out = append(out, dxf.Pair{Code: 6, Value: *p.Linetype})
		}
		if p.Color != nil {
			out = append(out, dxf.Pair{Code: 62, Value: fmt.Sprint(*p.Color)})
		}
		if p.Lineweight != nil {
			out = append(out, dxf.Pair{Code: 370, Value: fmt.Sprint(*p.Lineweight)})
		}
		if p.TrueColor != nil && *p.TrueColor >= 0 {
			out = append(out, dxf.Pair{Code: 420, Value: fmt.Sprint(*p.TrueColor)})
		}
	}
	return out
}

// commonOf copies the display properties of an entity (for the result of an offset).
func commonOf(o *dxf.Object) []dxf.Pair {
	var out []dxf.Pair
	for _, c := range []int{8, 6, 62, 370, 420} {
		if v, ok := o.Get(c); ok {
			out = append(out, dxf.Pair{Code: c, Value: v})
		}
	}
	return out
}

func (d *Drawing) newObject(typ, sub string, common []dxf.Pair, body ...dxf.Pair) (dxf.Object, string) {
	h := d.newHandle()
	ps := []dxf.Pair{{Code: 0, Value: typ}, {Code: 5, Value: h}}
	if d.modelBR != "" {
		ps = append(ps, dxf.Pair{Code: 330, Value: d.modelBR})
	}
	ps = append(ps, dxf.Pair{Code: 100, Value: "AcDbEntity"})
	ps = append(ps, common...)
	if sub != "" {
		ps = append(ps, dxf.Pair{Code: 100, Value: sub})
	}
	ps = append(ps, body...)
	return dxf.Object{Pairs: ps}, h
}

func fp(code int, v float64) dxf.Pair { return dxf.Pair{Code: code, Value: dxf.FormatFloat(v)} }

func (d *Drawing) addObject(o dxf.Object, h string, acc *applyAcc) {
	e := &ent{handle: h, rid: -1, obj: &o, kind: kindOfObject(&o), layer: o.Str(8, "0"), bbox: geom.EmptyBox()}
	d.setEnt(h, e)
	acc.added = append(acc.added, h)
}

func (d *Drawing) opAdd(op *Op, acc *applyAcc) error {
	if err := d.checkProps(op.Props); err != nil {
		return err
	}
	if len(op.Pts) > 2_000_000 || !finiteAll(op.Pts...) || !finiteAll(op.Bulges...) {
		return fmt.Errorf("invalid: coordinates")
	}
	common := d.commonPairs("", op.Props)
	pts := op.Pts
	need := func(n int) error {
		if len(pts) < n {
			return fmt.Errorf("invalid: %s needs %d numbers", op.Type, n)
		}
		return nil
	}
	switch op.Type {
	case "line":
		if err := need(4); err != nil {
			return err
		}
		o, h := d.newObject("LINE", "AcDbLine", common, fp(10, pts[0]), fp(20, pts[1]), fp(30, 0), fp(11, pts[2]), fp(21, pts[3]), fp(31, 0))
		d.addObject(o, h, acc)
	case "circle":
		if err := need(3); err != nil {
			return err
		}
		if !(pts[2] > 0) {
			return fmt.Errorf("invalid: radius must be positive")
		}
		o, h := d.newObject("CIRCLE", "AcDbCircle", common, fp(10, pts[0]), fp(20, pts[1]), fp(30, 0), fp(40, pts[2]))
		d.addObject(o, h, acc)
	case "arc":
		if err := need(5); err != nil {
			return err
		}
		if !(pts[2] > 0) {
			return fmt.Errorf("invalid: radius must be positive")
		}
		a0 := geom.NormAngle(geom.Rad(pts[3]))
		a1 := geom.NormAngle(geom.Rad(pts[4]))
		o, h := d.newObject("ARC", "AcDbCircle", common, fp(10, pts[0]), fp(20, pts[1]), fp(30, 0), fp(40, pts[2]),
			dxf.Pair{Code: 100, Value: "AcDbArc"}, fp(50, geom.Deg(a0)), fp(51, geom.Deg(a1)))
		d.addObject(o, h, acc)
	case "rect":
		if err := need(4); err != nil {
			return err
		}
		x0, y0, x1, y1 := pts[0], pts[1], pts[2], pts[3]
		return d.addPoly([]geom.Vertex{{P: geom.Pt{X: x0, Y: y0}}, {P: geom.Pt{X: x1, Y: y0}}, {P: geom.Pt{X: x1, Y: y1}}, {P: geom.Pt{X: x0, Y: y1}}}, true, common, acc)
	case "polyline":
		if len(pts) < 4 || len(pts)%2 != 0 {
			return fmt.Errorf("invalid: polyline needs at least two points")
		}
		n := len(pts) / 2
		vs := make([]geom.Vertex, n)
		for i := range vs {
			vs[i].P = geom.Pt{X: pts[2*i], Y: pts[2*i+1]}
			if i < len(op.Bulges) {
				vs[i].Bulge = op.Bulges[i]
			}
		}
		return d.addPoly(vs, op.Closed, common, acc)
	case "text":
		if err := need(2); err != nil {
			return err
		}
		h := op.Height
		if h == 0 {
			h = 2.5
		}
		if !(h > 0) || !finiteAll(h, op.Rotation) {
			return fmt.Errorf("invalid: text height")
		}
		txt := strings.NewReplacer("\r", "", "\n", " ").Replace(op.Text)
		if txt == "" || len(txt) > 4096 {
			return fmt.Errorf("invalid: text must have 1 to 4096 bytes")
		}
		o, hd := d.newObject("TEXT", "AcDbText", common, fp(10, pts[0]), fp(20, pts[1]), fp(30, 0), fp(40, h),
			dxf.Pair{Code: 1, Value: txt}, fp(50, op.Rotation), dxf.Pair{Code: 100, Value: "AcDbText"})
		d.addObject(o, hd, acc)
	default:
		if ok, err := d.addMore(op, common, acc); ok {
			return err
		}
		return fmt.Errorf("invalid: unknown entity type %q", op.Type)
	}
	return nil
}

func (d *Drawing) addPoly(vs []geom.Vertex, closed bool, common []dxf.Pair, acc *applyAcc, extra ...dxf.Pair) error {
	if len(vs) > 1_000_000 {
		return fmt.Errorf("too-large: polyline")
	}
	fl := "0"
	if closed {
		fl = "1"
	}
	body := []dxf.Pair{{Code: 90, Value: fmt.Sprint(len(vs))}, {Code: 70, Value: fl}}
	body = append(body, extra...)
	for _, v := range vs {
		body = append(body, fp(10, v.P.X), fp(20, v.P.Y))
		if v.Bulge != 0 {
			body = append(body, fp(42, v.Bulge))
		}
	}
	o, h := d.newObject("LWPOLYLINE", "AcDbPolyline", common, body...)
	d.addObject(o, h, acc)
	return nil
}

// ---- offset ----

func (d *Drawing) opOffset(op *Op, acc *applyAcc) error {
	if !(op.Distance > 0) || !finiteAll(op.Distance) {
		return fmt.Errorf("invalid: offset distance must be positive")
	}
	if len(op.IDs) == 0 {
		return fmt.Errorf("invalid: no entity")
	}
	var thru *geom.Pt
	if op.ThruX != nil && op.ThruY != nil && finiteAll(*op.ThruX, *op.ThruY) {
		thru = &geom.Pt{X: *op.ThruX, Y: *op.ThruY}
	}
	for _, id := range op.IDs {
		e := d.target(id, acc, true)
		if e == nil {
			continue
		}
		o := e.obj
		common := commonOf(o)
		switch e.kind {
		case kLine:
			a, b := pt(o, 10, 20), pt(o, 11, 21)
			left := true
			if thru != nil {
				left = geom.SideOfLine(a, b, *thru)
			}
			dd := op.Distance
			if !left {
				dd = -dd
			}
			a2, b2, ok := geom.OffsetSeg(a, b, dd)
			if !ok {
				return fmt.Errorf("invalid: the line has no length")
			}
			no, h := d.newObject("LINE", "AcDbLine", common, fp(10, a2.X), fp(20, a2.Y), fp(30, 0), fp(11, b2.X), fp(21, b2.Y), fp(31, 0))
			d.addObject(no, h, acc)
		case kCircle, kArc:
			// the entity in world coordinates: the new one is written with the default extrusion
			m := e.ocs()
			c, r := m.Apply(pt(o, 10, 20)), o.Float(40, 0)
			a0, a1 := o.Float(50, 0), o.Float(51, 360)
			if t, ok := (geom.Arc{C: pt(o, 10, 20), R: r, A0: geom.Rad(a0), A1: geom.Rad(a1)}).Transform(m); ok && !m.IsIdentity() && e.kind == kArc {
				a0, a1 = geom.Deg(t.A0), geom.Deg(t.A1)
			}
			grow := op.Distance
			if thru != nil && thru.Dist(c) < r {
				grow = -grow
			}
			if r+grow <= geom.Eps {
				return fmt.Errorf("invalid: the offset is larger than the radius")
			}
			if e.kind == kCircle {
				no, h := d.newObject("CIRCLE", "AcDbCircle", common, fp(10, c.X), fp(20, c.Y), fp(30, 0), fp(40, r+grow))
				d.addObject(no, h, acc)
			} else {
				no, h := d.newObject("ARC", "AcDbCircle", common, fp(10, c.X), fp(20, c.Y), fp(30, 0), fp(40, r+grow),
					dxf.Pair{Code: 100, Value: "AcDbArc"}, fp(50, a0), fp(51, a1))
				d.addObject(no, h, acc)
			}
		case kLWPoly, kPoly2D:
			vs := e.wcsVertices()
			closed := isClosed(o)
			left := true
			if thru != nil {
				left = sideOfChain(vs, closed, *thru)
			}
			out, ok := geom.OffsetPolyline(vs, closed, op.Distance, left)
			if !ok {
				return fmt.Errorf("invalid: the offset collapses the polyline")
			}
			if err := d.addPoly(out, closed, common, acc); err != nil {
				return err
			}
		default:
			acc.skipped = append(acc.skipped, id)
		}
	}
	return nil
}

// sideOfChain tells whether p lies to the left of the direction of travel of the nearest segment.
func sideOfChain(vs []geom.Vertex, closed bool, p geom.Pt) bool {
	n := len(vs)
	best, left := math.Inf(1), true
	for i := 0; i < n; i++ {
		if i+1 >= n && !closed {
			break
		}
		a, b := vs[i].P, vs[(i+1)%n].P
		if arc, cw, ok := geom.BulgeArc(a, b, vs[i].Bulge); ok {
			if dd, _ := geom.DistPtArc(p, arc); dd < best {
				best = dd
				inside := p.Dist(arc.C) < arc.R
				left = inside != cw // ccw: left is inside; cw: left is outside
			}
			continue
		}
		if dd, _ := geom.DistPtSeg(p, a, b); dd < best {
			best = dd
			left = geom.SideOfLine(a, b, p)
		}
	}
	return left
}

// ---- text ----

// opSetText replaces the text of TEXT and MTEXT entities (plain text: the formatting commands of an
// MTEXT are kept, see mtextReplace).
func (d *Drawing) opSetText(op *Op, acc *applyAcc) error {
	if len(op.IDs) == 0 || len(op.Text) > 65536 {
		return fmt.Errorf("invalid: no entity or text too long")
	}
	for _, id := range op.IDs {
		e := d.target(id, acc, true)
		if e == nil || (e.kind != kText && e.kind != kMText) {
			if e != nil {
				acc.skipped = append(acc.skipped, id)
			}
			continue
		}
		o := e.obj.Clone()
		if e.kind == kText {
			o.Set(1, strings.NewReplacer("\r", "", "\n", " ").Replace(op.Text))
		} else {
			full := mtextReplace(mtextFull(e.obj), strings.ReplaceAll(op.Text, "\r", ""))
			o.Remove(3)
			chunks := splitChunks(full, 250)
			// The 3 groups come first and the 1 group holds the last piece, before the extended data.
			last := chunks[len(chunks)-1]
			chunks = chunks[:len(chunks)-1]
			at := o.Index(1, 0)
			if at < 0 {
				o.Set(1, last)
				at = o.Index(1, 0)
			}
			o.Pairs[at].Value = last
			ins := make([]dxf.Pair, len(chunks))
			for i, c := range chunks {
				ins[i] = dxf.Pair{Code: 3, Value: c}
			}
			o.Pairs = append(o.Pairs[:at], append(ins, o.Pairs[at:]...)...)
		}
		d.setEnt(id, d.modified(e, &o))
	}
	return nil
}

func splitChunks(s string, n int) []string {
	var out []string
	for len(s) > n {
		cut := n
		for cut > 0 && s[cut]&0xC0 == 0x80 { // do not split a UTF-8 sequence
			cut--
		}
		// nor an escape: a backslash at the end of a chunk belongs with its next byte
		if cut > 1 && s[cut-1] == '\\' {
			cut--
		}
		out = append(out, s[:cut])
		s = s[cut:]
	}
	return append(out, s)
}

// ---- layers ----

var badLayerChars = "<>/\\\":;?*|=`"

func validLayerName(n string) bool {
	return n != "" && len(n) <= 255 && !strings.ContainsAny(n, badLayerChars) && strings.TrimSpace(n) == n && !strings.ContainsAny(n, "\r\n")
}

func (d *Drawing) opLayer(op *Op, acc *applyAcc) error {
	lo := op.Layer
	if lo == nil {
		return fmt.Errorf("invalid: missing layer operation")
	}
	acc.layersChanged = true
	if lo.Action == "purge" {
		return d.purgeLayers(acc)
	}
	idx, ok := d.layerIdx[strings.ToUpper(lo.Name)]
	if lo.Action != "new" && !ok {
		return fmt.Errorf("%s %q", errNoSuchLayer, lo.Name)
	}
	switch lo.Action {
	case "new":
		if !validLayerName(lo.Name) {
			return fmt.Errorf("invalid: layer name")
		}
		if ok {
			return fmt.Errorf("invalid: layer %q exists", lo.Name)
		}
		tmpl := d.layers[0].obj.Clone()
		if i, ok0 := d.layerIdx["0"]; ok0 {
			tmpl = d.layers[i].obj.Clone()
		}
		// The new layer is a copy of layer 0 and owns nothing of it: the reactors and the extension
		// dictionary (102 groups, with the 330 and 360 inside) and the extended data (1000..1071)
		// belong to layer 0's own objects and are dropped. The references to a shared plot style or
		// material (347, 390) are kept: every layer points at the same one.
		stripGroups(&tmpl)
		stripXData(&tmpl)
		tmpl.Set(2, lo.Name)
		tmpl.Set(70, "0")
		c := lo.Color
		if c < 1 || c > 255 {
			c = 7
		}
		tmpl.Set(62, fmt.Sprint(c))
		tmpl.Set(6, "CONTINUOUS")
		tmpl.Remove(420)
		tmpl.Remove(370)
		if _, has := tmpl.Get(5); has || dxf.VersionNumber(d.file.Version()) >= 1012 {
			tmpl.Set(5, d.newHandle()) // never the handle of layer 0, whatever the version says
		}
		d.setLayerAt(len(d.layers), parseLayer(&tmpl))
		acc.layerNames[strings.ToUpper(lo.Name)] = true
		return nil
	case "current":
		d.setCurrentLayer(d.layers[idx].name)
		return nil
	case "delete":
		if err := d.deletableLayer(idx, d.usedLayersFor(acc)); err != nil {
			return err
		}
		acc.layerNames[strings.ToUpper(d.layers[idx].name)] = true
		d.deleteLayerAt(idx)
		return nil
	case "rename":
		if idx == 0 && strings.EqualFold(d.layers[0].name, "0") || strings.EqualFold(d.layers[idx].name, "0") {
			return fmt.Errorf("invalid: layer 0 cannot be renamed")
		}
		if !validLayerName(lo.NewName) {
			return fmt.Errorf("invalid: layer name")
		}
		if j, exists := d.layerIdx[strings.ToUpper(lo.NewName)]; exists && j != idx {
			return fmt.Errorf("invalid: layer %q exists", lo.NewName)
		}
		old := d.layers[idx].name
		no := d.layers[idx].obj.Clone()
		no.Set(2, lo.NewName)
		d.setLayerAt(idx, parseLayer(&no))
		acc.layerNames[strings.ToUpper(old)] = true
		acc.layerNames[strings.ToUpper(lo.NewName)] = true
		for _, e := range d.sortedEnts() {
			if strings.EqualFold(e.layer, old) {
				o := e.obj.Clone()
				o.Set(8, lo.NewName)
				for i := range o.Sub {
					o.Sub[i].Set(8, lo.NewName)
				}
				d.setEnt(e.handle, d.modified(e, &o))
			}
		}
		for _, b := range d.blocks {
			for i, be := range b.ents {
				if strings.EqualFold(be.layer, old) {
					o := be.obj.Clone()
					o.Set(8, lo.NewName)
					ne := &ent{handle: be.handle, obj: &o, kind: be.kind, layer: lo.NewName, bbox: geom.EmptyBox(), paper: be.paper}
					d.setBlockEnt(b, i, ne)
				}
			}
		}
		if strings.EqualFold(d.clayer, old) {
			d.setCurrentLayer(lo.NewName)
		}
		return nil
	}
	l := d.layers[idx]
	no := l.obj.Clone()
	switch lo.Action {
	case "visible":
		if lo.Visible == nil {
			return fmt.Errorf("invalid: visible needs a value")
		}
		c := abs(float64(no.Int(62, 7)))
		if c == 0 {
			c = 7
		}
		if !*lo.Visible {
			c = -c
		}
		no.Set(62, fmt.Sprint(int(c)))
	case "freeze", "thaw":
		fl := no.Int(70, 0)
		if lo.Action == "freeze" {
			if strings.EqualFold(l.name, d.clayer) {
				return codedf("layer-current", "the current layer %q cannot be frozen", l.name)
			}
			fl |= 1
		} else {
			fl &^= 1
		}
		no.Set(70, fmt.Sprint(fl))
	case "lock":
		if lo.Locked == nil {
			return fmt.Errorf("invalid: lock needs a value")
		}
		fl := no.Int(70, 0)
		if *lo.Locked {
			fl |= 4
		} else {
			fl &^= 4
		}
		no.Set(70, fmt.Sprint(fl))
	case "color":
		if lo.Color < 1 || lo.Color > 255 {
			return fmt.Errorf("invalid: color index")
		}
		c := lo.Color
		if no.Int(62, 7) < 0 {
			c = -c
		}
		no.Set(62, fmt.Sprint(c))
		no.Remove(420)
	case "linetype":
		if d.ltypes[strings.ToUpper(lo.Linetype)] == nil {
			return fmt.Errorf("invalid: unknown linetype %q", lo.Linetype)
		}
		no.Set(6, lo.Linetype)
	case "lineweight":
		if lo.Lineweight == nil || (*lo.Lineweight != -3 && (*lo.Lineweight < 0 || *lo.Lineweight > 211)) {
			return fmt.Errorf("invalid: lineweight")
		}
		no.Set(370, fmt.Sprint(*lo.Lineweight))
	default:
		return fmt.Errorf("invalid: unknown layer action %q", lo.Action)
	}
	d.setLayerAt(idx, parseLayer(&no))
	acc.layerNames[strings.ToUpper(l.name)] = true
	return nil
}

// usedLayers is the set (upper case names) of the layers some entity refers to: the entities of model
// and paper space, those of the blocks (and so the dimensions' anonymous blocks), the vertices and
// attributes of the polylines and blocks.
func (d *Drawing) usedLayers() map[string]bool {
	used := map[string]bool{}
	byHandle := map[string]string{}
	for _, l := range d.layers {
		if h := l.obj.Handle(); h != "" {
			byHandle[strings.ToUpper(h)] = strings.ToUpper(l.name)
		}
	}
	mark := func(e *ent) {
		used[strings.ToUpper(e.layer)] = true
		for i := range e.obj.Sub {
			used[strings.ToUpper(e.obj.Sub[i].Str(8, e.layer))] = true
		}
		if e.obj.Type() == "VIEWPORT" {
			// a viewport refers to the layers it freezes by handle (331, and 341 in some versions)
			for _, p := range e.obj.Pairs {
				if p.Code == 331 || p.Code == 341 {
					if n, ok := byHandle[strings.ToUpper(p.Value)]; ok {
						used[n] = true
					}
				}
			}
		}
	}
	for _, e := range d.byRid {
		if e != nil {
			mark(e)
		}
	}
	for _, b := range d.blocks {
		for _, e := range b.ents {
			mark(e)
		}
	}
	return used
}

// usedLayersFor is usedLayers, computed once per Apply unless an op has changed an entity since.
func (d *Drawing) usedLayersFor(acc *applyAcc) map[string]bool {
	stamp := len(d.rec.ents) + len(d.rec.blocks)
	if acc.used == nil || acc.usedStamp != stamp {
		acc.used, acc.usedStamp = d.usedLayers(), stamp
	}
	return acc.used
}

// layerDupNames are the names of the layers whose table has a repeated record (the file keeps it as it
// is): deleting such a layer would bring the repeated one back as the layer.
func (d *Drawing) layerDupNames() map[string]bool {
	out := map[string]bool{}
	if sec := d.file.Section("TABLES"); sec != nil {
		for i := range d.layerDups {
			if i < len(sec.Objects) {
				out[strings.ToUpper(sec.Objects[i].Str(2, ""))] = true
			}
		}
	}
	return out
}

// deletableLayer says why the layer at idx cannot be deleted (nil when it can).
func (d *Drawing) deletableLayer(idx int, used map[string]bool) error {
	name := d.layers[idx].name
	switch {
	case name == "0" || strings.EqualFold(name, "DEFPOINTS"):
		return codedf("layer-protected", "layer %q cannot be deleted", name)
	case strings.EqualFold(name, d.clayer):
		return codedf("layer-current", "the current layer %q cannot be deleted", name)
	case used[strings.ToUpper(name)]:
		return codedf("layer-in-use", "layer %q holds entities or is frozen in a viewport", name)
	case d.layerDupNames()[strings.ToUpper(name)]:
		return codedf("layer-protected", "layer %q has a repeated record in the file", name)
	}
	return nil
}

// purgeLayers deletes every layer that can be deleted.
func (d *Drawing) purgeLayers(acc *applyAcc) error {
	used := d.usedLayers()
	for i := len(d.layers) - 1; i >= 0; i-- {
		if d.deletableLayer(i, used) != nil {
			continue
		}
		name := d.layers[i].name
		acc.layerNames[strings.ToUpper(name)] = true
		acc.purged = append([]string{name}, acc.purged...)
		d.deleteLayerAt(i)
	}
	return nil
}

// ---- undo, redo ----

func (d *Drawing) revert(s *step) {
	for i := len(s.ents) - 1; i >= 0; i-- {
		d.restoreEnt(s.ents[i].handle, s.ents[i].before)
	}
	for i := len(s.layers) - 1; i >= 0; i-- {
		d.moveLayer(s.layers[i].idx, s.layers[i].after, s.layers[i].before)
	}
	for i := len(s.blocks) - 1; i >= 0; i-- {
		c := s.blocks[i]
		c.blk.ents[c.idx] = c.before
	}
	for i := len(s.blockSets) - 1; i >= 0; i-- {
		d.noteBlockEnts(s.blockSets[i].after)
		s.blockSets[i].blk.ents = s.blockSets[i].before
		d.noteBlockEnts(s.blockSets[i].before)
	}
	for i := len(s.blockDefs) - 1; i >= 0; i-- {
		d.dropBlockDef(s.blockDefs[i].blk)
	}
	for i := len(s.orders) - 1; i >= 0; i-- {
		c := s.orders[i]
		d.putOrder(c.rid, c.before, c.had)
	}
	if len(s.blocks) > 0 || len(s.blockSets) > 0 || len(s.blockDefs) > 0 {
		d.invalidateBlocks()
	}
	if s.clayerSet {
		d.clayer = s.clayer[0]
	}
	if s.dimSet {
		d.dimCur = s.dim[0]
	}
	if s.laySet {
		d.lay = s.lay[0]
	}
	if s.conChange {
		d.cons = s.con[0]
	}
}

func (d *Drawing) replay(s *step) {
	for _, c := range s.ents {
		d.restoreEnt(c.handle, c.after)
	}
	for _, c := range s.layers {
		d.moveLayer(c.idx, c.before, c.after)
	}
	for _, c := range s.blocks {
		c.blk.ents[c.idx] = c.after
	}
	for _, c := range s.blockDefs {
		d.putBlockDef(c.blk)
	}
	for _, c := range s.blockSets {
		d.noteBlockEnts(c.before)
		c.blk.ents = c.after
		d.noteBlockEnts(c.after)
	}
	for _, c := range s.orders {
		d.putOrder(c.rid, c.after, c.has)
	}
	if len(s.blocks) > 0 || len(s.blockSets) > 0 || len(s.blockDefs) > 0 {
		d.invalidateBlocks()
	}
	if s.clayerSet {
		d.clayer = s.clayer[1]
	}
	if s.dimSet {
		d.dimCur = s.dim[1]
	}
	if s.laySet {
		d.lay = s.lay[1]
	}
	if s.conChange {
		d.cons = s.con[1]
	}
}

// restoreEnt puts an entity (or its absence) back, keeping the tree in step.
func (d *Drawing) restoreEnt(handle string, e *ent) {
	saved := d.rec
	d.rec = nil
	d.setEnt(handle, e)
	d.rec = saved
}

// Undo reverts the last step.
func (d *Drawing) Undo() (Patch, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return Patch{}, ErrClosed
	}
	if d.pos == 0 {
		return d.patchFor(&step{}, &applyAcc{layerNames: map[string]bool{}}), nil
	}
	s := d.hist[d.pos-1]
	d.revert(s)
	d.pos--
	return d.patchFor(s, &applyAcc{layerNames: map[string]bool{}, layersChanged: len(s.layers) > 0 || s.clayerSet}), nil
}

// Redo applies the step that Undo reverted.
func (d *Drawing) Redo() (Patch, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return Patch{}, ErrClosed
	}
	if d.pos >= len(d.hist) {
		return d.patchFor(&step{}, &applyAcc{layerNames: map[string]bool{}}), nil
	}
	s := d.hist[d.pos]
	d.replay(s)
	d.pos++
	return d.patchFor(s, &applyAcc{layerNames: map[string]bool{}, layersChanged: len(s.layers) > 0 || s.clayerSet}), nil
}

// ---- patches ----

func (d *Drawing) patchFor(s *step, acc *applyAcc) Patch {
	p := Patch{Upserted: []RenderPrimitive{}, Deleted: []string{}, Added: acc.added, Skipped: acc.skipped, Purged: acc.purged, RemovedConstraints: acc.removedCons}
	names := map[string]bool{}
	for k := range acc.layerNames {
		names[k] = true
	}
	for _, c := range s.layers {
		if c.before != nil {
			names[strings.ToUpper(c.before.name)] = true
		}
		if c.after != nil {
			names[strings.ToUpper(c.after.name)] = true
		}
	}
	touched := map[string]bool{}
	var order []string
	for _, c := range s.ents {
		if !touched[c.handle] {
			touched[c.handle] = true
			order = append(order, c.handle)
		}
	}
	if len(names) > 0 && d.view.valid {
		for _, rid := range d.visibleRids(boxOfQuery(d.view.q)) {
			e := d.byRid[rid]
			if names[strings.ToUpper(e.layer)] || e.kind == kInsert || e.kind == kDimension {
				if !touched[e.handle] {
					touched[e.handle] = true
					order = append(order, e.handle)
				}
			}
		}
	}
	if d.view.valid {
		q := d.view.q
		rc := &rctx{d: d, ppu: q.PixelsPerUnit, tol: 0.35 / q.PixelsPerUnit, view: boxOfQuery(q), budget: maxPrimitives, visits: maxVisits, hatch: true}
		for _, h := range order {
			e := d.ents[h]
			if e == nil {
				p.Deleted = append(p.Deleted, h)
				continue
			}
			l := d.layerFor(e.layer)
			if e.paper || (l != nil && !l.visible()) || !e.bbox.Finite() || !d.touchesView(e, rc.view) {
				p.Deleted = append(p.Deleted, h)
				continue
			}
			lod := !e.infinite() && math.Max(e.bbox.Width(), e.bbox.Height())*rc.ppu < lodPixels
			rc.id, rc.hash = h, d.entHash(e, lod, rc.ppu)
			rc.renderEnt(e, geom.Identity, nil, 0)
		}
		p.Upserted = append(p.Upserted, rc.out...)
		p.Truncated = rc.cut
	} else {
		for _, h := range order {
			if d.ents[h] == nil {
				p.Deleted = append(p.Deleted, h)
			}
		}
	}
	if acc.layersChanged || len(names) > 0 {
		p.Layers = d.layerInfos()
	}
	p.Styles = append([]Style{}, d.styles...)
	p.Extents = extentsOf(d.extents())
	p.Dirty = !d.pristine()
	p.CanUndo = d.pos > 0
	p.CanRedo = d.pos < len(d.hist)
	p.Reordered = len(s.orders) > 0
	p.Blocks = len(s.blockDefs) > 0 || s.dimSet
	p.Constraints = s.conChange
	p.Layouts = s.laySet || len(s.blockDefs) > 0 || len(s.blockSets) > 0
	for _, c := range s.ents {
		if (c.before != nil && c.before.paper) || (c.after != nil && c.after.paper) {
			p.Layouts = true
		}
	}
	return p
}

func boxOfQuery(q ViewportQuery) geom.BBox {
	return geom.BBox{MinX: q.MinX, MinY: q.MinY, MaxX: q.MaxX, MaxY: q.MaxY}
}

var _ = rtree.New
