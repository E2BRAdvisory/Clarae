package cad

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"clarae/apps/desktop/internal/office/cad/dxf"
	"clarae/apps/desktop/internal/office/cad/geom"
)

// ---- block definitions ----

// maxBlockEntities bounds the entities one block op takes.
const maxBlockEntities = 100_000

var badBlockChars = "<>/\\\":;?*|=`"

func validBlockName(n string) bool {
	return n != "" && len(n) <= 255 && !strings.HasPrefix(n, "*") && !strings.ContainsAny(n, badBlockChars) &&
		strings.TrimSpace(n) == n && !strings.ContainsAny(n, "\r\n")
}

// newBlockDef makes the definition of a new block (nothing is registered yet): the block record, the
// BLOCK and ENDBLK objects the file will get.
func (d *Drawing) newBlockDef(name string, base geom.Pt, flags int) (*block, error) {
	if d.brTable == "" {
		return nil, fmt.Errorf("invalid: this drawing has no block table: it cannot hold new blocks")
	}
	br := d.newHandle()
	b := &block{name: name, base: base, bbox: geom.EmptyBox(), br: br, added: true}
	b.rec = dxf.Object{Pairs: []dxf.Pair{{Code: 0, Value: "BLOCK_RECORD"}, {Code: 5, Value: br}, {Code: 330, Value: d.brTable},
		{Code: 100, Value: "AcDbSymbolTableRecord"}, {Code: 100, Value: "AcDbBlockTableRecord"}, {Code: 2, Value: name},
		{Code: 340, Value: "0"}, {Code: 70, Value: "0"}, {Code: 280, Value: "1"}, {Code: 281, Value: "0"}}}
	b.begin = dxf.Object{Pairs: []dxf.Pair{{Code: 0, Value: "BLOCK"}, {Code: 5, Value: d.newHandle()}, {Code: 330, Value: br},
		{Code: 100, Value: "AcDbEntity"}, {Code: 8, Value: "0"}, {Code: 100, Value: "AcDbBlockBegin"}, {Code: 2, Value: name},
		{Code: 70, Value: strconv.Itoa(flags)}, fp(10, base.X), fp(20, base.Y), fp(30, 0), {Code: 3, Value: name}, {Code: 1, Value: ""}}}
	b.end = dxf.Object{Pairs: []dxf.Pair{{Code: 0, Value: "ENDBLK"}, {Code: 5, Value: d.newHandle()}, {Code: 330, Value: br},
		{Code: 100, Value: "AcDbEntity"}, {Code: 8, Value: "0"}, {Code: 100, Value: "AcDbBlockEnd"}}}
	return b, nil
}

// addBlockDef registers a new block (undoable).
func (d *Drawing) addBlockDef(b *block) {
	if d.rec != nil {
		d.rec.blockDefs = append(d.rec.blockDefs, blockDefChange{b})
	}
	d.putBlockDef(b)
}

// putBlockDef registers a block without touching the others: a block that is new changes nothing that
// was drawn (revert and replay invalidate the caches once, at their end).
func (d *Drawing) putBlockDef(b *block) {
	d.blocks[strings.ToUpper(b.name)] = b
	for _, x := range d.addedBlocks {
		if x == b {
			return
		}
	}
	d.addedBlocks = append(d.addedBlocks, b)
	d.noteBlockEnts(b.ents)
}

func (d *Drawing) dropBlockDef(b *block) {
	if d.blocks[strings.ToUpper(b.name)] == b {
		delete(d.blocks, strings.ToUpper(b.name))
	}
	for i, x := range d.addedBlocks {
		if x == b {
			d.addedBlocks = append(d.addedBlocks[:i], d.addedBlocks[i+1:]...)
			break
		}
	}
	d.noteBlockEnts(b.ents)
}

// setBlockEnts replaces the entities of a block (undoable).
func (d *Drawing) setBlockEnts(b *block, ents []*ent) {
	if d.rec != nil {
		d.rec.blockSets = append(d.rec.blockSets, blockSetChange{b, b.ents, ents})
	}
	d.noteBlockEnts(b.ents)
	b.ents = ents
	d.noteBlockEnts(ents)
	d.invalidateBlock(b)
}

// invalidateBlock forgets what was computed of a block whose entities changed. The blocks that
// contain it (a user block with a dimension in it) would be stale too: when there are any, every
// block is invalidated.
func (d *Drawing) invalidateBlock(b *block) {
	if d.dimUseIdx(); d.dimInBlocks > 0 {
		d.invalidateBlocks()
		return
	}
	d.epoch++
	b.state, b.hs = 0, 0
	b.bbox = geom.EmptyBox()
}

// ---- the use of the anonymous blocks of the dimensions ----

// dimUseIdx counts, by upper-case name, the dimensions that draw each block: those of model space and
// those held by blocks. It is built when first needed and kept up to date by setEnt.
func (d *Drawing) dimUseIdx() map[string]int {
	if d.dimUse != nil {
		return d.dimUse
	}
	d.dimUse = map[string]int{}
	d.dimInBlocks = 0
	for _, e := range d.byRid {
		if e != nil && e.kind == kDimension {
			d.dimUse[strings.ToUpper(e.obj.Str(2, ""))]++
		}
	}
	seen := map[*block]bool{}
	for _, b := range d.blockAt {
		seen[b] = true
	}
	for _, b := range d.blocks {
		seen[b] = true
	}
	for b := range seen {
		for _, e := range b.ents {
			if e.kind == kDimension {
				d.dimUse[strings.ToUpper(e.obj.Str(2, ""))]++
				d.dimInBlocks++
			}
		}
	}
	return d.dimUse
}

// noteBlockEnts drops the index when the entities of a block hold a dimension.
func (d *Drawing) noteBlockEnts(es []*ent) {
	if d.dimUse == nil {
		return
	}
	for _, e := range es {
		if e.kind == kDimension {
			d.dimUse = nil
			return
		}
	}
}

// blockEntity makes an entity of a block from an object, owned by the block record.
func (d *Drawing) blockEntity(o dxf.Object, br string) *ent {
	h := d.newHandle()
	d.rehandle(&o, h)
	if i := o.Index(330, 0); i >= 0 {
		if br != "" {
			o.Pairs[i].Value = br
		} else {
			o.Remove(330)
		}
	}
	e := d.newEnt(&o)
	e.handle = h
	return e
}

// ---- the block op ----

func (d *Drawing) opBlock(op *Op, acc *applyAcc) error {
	if len(op.IDs) == 0 || len(op.IDs) > maxBlockEntities {
		return fmt.Errorf("invalid: no entity")
	}
	if !validBlockName(op.Name) {
		return fmt.Errorf("invalid: block name")
	}
	if d.blocks[strings.ToUpper(op.Name)] != nil {
		return codedf("block-exists", "block %q already exists", op.Name)
	}
	if !finiteAll(op.BaseX, op.BaseY) {
		return fmt.Errorf("invalid: base point")
	}
	mode := strings.ToLower(op.Mode)
	switch mode {
	case "", "keep", "convert", "delete":
	default:
		return fmt.Errorf("invalid: block mode %q (keep, convert or delete)", op.Mode)
	}
	var sel []*ent
	seen := map[string]bool{}
	for _, id := range op.IDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		e := d.target(id, acc, false)
		if e == nil {
			continue
		}
		if e.infinite() || e.kind == kUnknown {
			acc.skipped = append(acc.skipped, id)
			continue
		}
		sel = append(sel, e)
	}
	if len(sel) == 0 {
		return fmt.Errorf("invalid: nothing to put in the block")
	}
	sort.Slice(sel, func(i, j int) bool {
		return d.drawKey(sel[i].rid) < d.drawKey(sel[j].rid) || (d.drawKey(sel[i].rid) == d.drawKey(sel[j].rid) && sel[i].rid < sel[j].rid)
	})
	blk, err := d.newBlockDef(op.Name, geom.Pt{X: op.BaseX, Y: op.BaseY}, 0)
	if err != nil {
		return err
	}
	for _, e := range sel {
		blk.ents = append(blk.ents, d.blockEntity(e.obj.Clone(), blk.br))
	}
	d.addBlockDef(blk)
	switch mode {
	case "convert", "delete":
		for _, e := range sel {
			d.setEnt(e.handle, nil)
		}
	}
	if mode == "convert" {
		return d.insertBlock(blk, geom.Pt{X: op.BaseX, Y: op.BaseY}, 1, 1, 0, nil, acc, nil)
	}
	return nil
}

// ---- the insert op ----

func (d *Drawing) opInsert(op *Op, acc *applyAcc) error {
	if err := d.checkProps(op.Props); err != nil {
		return err
	}
	blk := d.blocks[strings.ToUpper(op.Name)]
	if blk == nil || strings.HasPrefix(blk.name, "*") {
		return fmt.Errorf("invalid: unknown block %q", op.Name)
	}
	if len(op.Pts) < 2 || !finiteAll(op.Pts[:2]...) {
		return fmt.Errorf("invalid: insert needs a point")
	}
	sx := op.Factor
	if sx == 0 {
		sx = 1
	}
	sy := op.FactorY
	if sy == 0 {
		sy = sx
	}
	if !finiteAll(sx, sy, op.Angle) || math.Abs(sx) > 1e6 || math.Abs(sy) > 1e6 {
		return fmt.Errorf("invalid: insert scale or angle")
	}
	attrs := map[string]string{}
	for k, v := range op.Attributes {
		if len(v) > 4096 {
			return fmt.Errorf("invalid: attribute value too long")
		}
		attrs[strings.ToUpper(k)] = strings.NewReplacer("\r", "", "\n", " ").Replace(v)
	}
	return d.insertBlock(blk, geom.Pt{X: op.Pts[0], Y: op.Pts[1]}, sx, sy, op.Angle, op.Props, acc, attrs)
}

// insertBlock adds an INSERT of the block with an ATTRIB for each attribute definition.
func (d *Drawing) insertBlock(blk *block, at geom.Pt, sx, sy, angle float64, props *Props, acc *applyAcc, attrs map[string]string) error {
	common := d.commonPairs("", props)
	body := []dxf.Pair{{Code: 2, Value: blk.name}, fp(10, at.X), fp(20, at.Y), fp(30, 0), fp(41, sx), fp(42, sy), fp(43, math.Max(math.Abs(sx), math.Abs(sy))), fp(50, angle)}
	var attdefs []*ent
	for _, be := range blk.ents {
		if be.obj.Type() == "ATTDEF" && be.obj.Int(70, 0)&2 == 0 {
			attdefs = append(attdefs, be)
		}
	}
	if len(attdefs) > 0 {
		body = append([]dxf.Pair{{Code: 66, Value: "1"}}, body...)
	}
	o, h := d.newObject("INSERT", "AcDbBlockReference", common, body...)
	if len(attdefs) > 0 {
		// the attributes follow the INSERT as sub-objects, closed by a SEQEND (the 66 group says so)
		xf := insertXf(&o, blk.base, 0, 0)
		layer := o.Str(8, "0")
		for _, ad := range attdefs {
			o.Sub = append(o.Sub, d.makeAttrib(ad.obj, xf, sx, sy, angle, layer, h, attrs))
		}
		o.Sub = append(o.Sub, dxf.Object{Pairs: []dxf.Pair{{Code: 0, Value: "SEQEND"}, {Code: 5, Value: d.newHandle()}, {Code: 330, Value: h},
			{Code: 100, Value: "AcDbEntity"}, {Code: 8, Value: layer}}})
	}
	d.addObject(o, h, acc)
	return nil
}

// makeAttrib makes the ATTRIB of an insert from the ATTDEF of its block.
func (d *Drawing) makeAttrib(ad *dxf.Object, xf geom.Affine, sx, sy, angle float64, insLayer, insHandle string, attrs map[string]string) dxf.Object {
	tag := ad.Str(2, "")
	val := ad.Str(1, "")
	if v, ok := attrs[strings.ToUpper(tag)]; ok {
		val = v
	}
	layer := ad.Str(8, "0")
	if layer == "0" {
		layer = insLayer
	}
	pos := xf.Apply(pt(ad, 10, 20))
	hj, vj := ad.Int(72, 0), ad.Int(74, 0)
	ps := []dxf.Pair{{Code: 0, Value: "ATTRIB"}, {Code: 5, Value: d.newHandle()}, {Code: 330, Value: insHandle}, {Code: 100, Value: "AcDbEntity"}, {Code: 8, Value: layer}}
	for _, c := range []int{62, 6, 370, 420} {
		if v, ok := ad.Get(c); ok {
			ps = append(ps, dxf.Pair{Code: c, Value: v})
		}
	}
	rot := ad.Float(50, 0) + angle
	if sx < 0 {
		rot += 180
	}
	ps = append(ps, dxf.Pair{Code: 100, Value: "AcDbText"}, fp(10, pos.X), fp(20, pos.Y), fp(30, 0), fp(40, textHeight(ad)*math.Abs(sy)),
		dxf.Pair{Code: 1, Value: val}, fp(50, math.Mod(rot, 360)))
	if v, ok := ad.Get(41); ok {
		ps = append(ps, dxf.Pair{Code: 41, Value: v})
	}
	if v, ok := ad.Get(7); ok {
		ps = append(ps, dxf.Pair{Code: 7, Value: v})
	}
	if hj != 0 || vj != 0 {
		ps = append(ps, dxf.Pair{Code: 72, Value: fmt.Sprint(hj)})
		if _, ok := ad.Get(11); ok {
			al := xf.Apply(pt(ad, 11, 21))
			ps = append(ps, fp(11, al.X), fp(21, al.Y), fp(31, 0))
		}
	}
	ps = append(ps, dxf.Pair{Code: 100, Value: "AcDbAttribute"}, dxf.Pair{Code: 280, Value: "0"}, dxf.Pair{Code: 2, Value: tag},
		dxf.Pair{Code: 70, Value: fmt.Sprint(ad.Int(70, 0))})
	if vj != 0 {
		ps = append(ps, dxf.Pair{Code: 74, Value: fmt.Sprint(vj)})
	}
	return dxf.Object{Pairs: ps}
}

// ---- attributes ----

func (d *Drawing) opSetAttribute(op *Op, acc *applyAcc) error {
	if len(op.IDs) == 0 || op.Name == "" {
		return fmt.Errorf("invalid: setAttribute needs an insert and a tag")
	}
	if len(op.Text) > 4096 {
		return fmt.Errorf("invalid: attribute value too long")
	}
	val := strings.NewReplacer("\r", "", "\n", " ").Replace(op.Text)
	for _, id := range op.IDs {
		e := d.target(id, acc, true)
		if e == nil {
			continue
		}
		if e.kind != kInsert {
			acc.skipped = append(acc.skipped, id)
			continue
		}
		o := e.obj.Clone()
		n := 0
		for i := range o.Sub {
			if o.Sub[i].Type() == "ATTRIB" && strings.EqualFold(o.Sub[i].Str(2, ""), op.Name) {
				o.Sub[i].Set(1, val)
				n++
			}
		}
		if n == 0 {
			acc.skipped = append(acc.skipped, id)
			continue
		}
		d.setEnt(id, d.modified(e, &o))
	}
	return nil
}

// attributeInfos lists the attributes of an INSERT.
func attributeInfos(o *dxf.Object) []AttributeInfo {
	var out []AttributeInfo
	for i := range o.Sub {
		s := &o.Sub[i]
		if s.Type() != "ATTRIB" {
			continue
		}
		fl := s.Int(70, 0)
		out = append(out, AttributeInfo{Tag: s.Str(2, ""), Value: dxf.DecodeText(s.Str(1, "")), Invisible: fl&1 != 0, Constant: fl&2 != 0})
	}
	return out
}

// blockInfos lists the named blocks of the drawing.
func (d *Drawing) blockInfos() []BlockInfo {
	out := []BlockInfo{}
	names := make([]string, 0, len(d.blocks))
	for k, b := range d.blocks {
		if !strings.HasPrefix(b.name, "*") {
			names = append(names, k)
		}
	}
	sort.Strings(names)
	for _, k := range names {
		b := d.blocks[k]
		bi := BlockInfo{Name: b.name, BaseX: b.base.X, BaseY: b.base.Y, Bounds: extentsOf(d.blockBox(b, 0))}
		for _, e := range b.ents {
			if e.paper {
				continue
			}
			bi.Entities++
			if e.obj.Type() == "ATTDEF" {
				fl := e.obj.Int(70, 0)
				bi.Attributes = append(bi.Attributes, AttributeInfo{Tag: e.obj.Str(2, ""), Prompt: dxf.DecodeText(e.obj.Str(3, "")),
					Value: dxf.DecodeText(e.obj.Str(1, "")), Invisible: fl&1 != 0, Constant: fl&2 != 0})
			}
		}
		out = append(out, bi)
	}
	return out
}
