package cad

import (
	"fmt"
	"strings"

	"clarae/apps/desktop/internal/office/cad/dxf"
)

// Serialize returns the drawing as DXF text. A drawing that was not edited gives back the text it
// was opened from, byte for byte; an edited one is written in ASCII DXF of the file's version when
// that is AC1015..AC1032 (R13 and R14 as AC1015) and as AC1032 otherwise, with the objects it does
// not model in their original order. Before AutoCAD 2007 the characters outside ASCII are written
// as escapes.
func (d *Drawing) Serialize() (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return "", ErrClosed
	}
	if d.pristine() && d.origUTF {
		return string(d.orig), nil
	}
	if d.readOnly {
		return "", fmt.Errorf("read-only: %s", d.reason)
	}
	return dxf.Write(d.snapshotFile())
}

// Dirty reports whether the drawing differs from what was opened.
func (d *Drawing) Dirty() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return !d.pristine()
}

func (d *Drawing) snapshotFile() *dxf.File {
	nf := &dxf.File{EOL: d.file.EOL, Leading: d.file.Leading}
	if nf.EOL == "" {
		nf.EOL = "\n"
	}
	for _, s := range d.file.Sections {
		ns := &dxf.Section{Name: s.Name, Objects: s.Objects}
		switch s.Name {
		case "HEADER":
			ns.Objects = d.headerObjects(s.Objects)
		case "TABLES":
			if d.layersDirty() || len(d.addedBlocks) > 0 || len(d.lay.delBR) > 0 {
				ns.Objects = d.tableObjects(s.Objects)
			}
		case "BLOCKS":
			ns.Objects = d.blockObjects(s.Objects)
		case "ENTITIES":
			es := d.writeOrder()
			ns.Objects = make([]dxf.Object, len(es))
			for i, e := range es {
				ns.Objects[i] = *e.obj
			}
		case "OBJECTS":
			if d.ordersDirty() {
				ns.Objects = d.objectsOrdered(s.Objects)
			}
			if d.layoutsDirty() {
				ns.Objects = d.objectsLayouts(ns.Objects)
			}
			if d.consDirty() {
				ns.Objects = d.objectsConstraints(ns.Objects)
			}
		}
		nf.Sections = append(nf.Sections, ns)
	}
	return nf
}

func (d *Drawing) layersDirty() bool {
	for _, s := range d.hist[:d.pos] {
		if len(s.layers) > 0 {
			return true
		}
	}
	return false
}

func (d *Drawing) headerObjects(in []dxf.Object) []dxf.Object {
	out := append([]dxf.Object(nil), in...)
	set := func(name string, ps ...dxf.Pair) {
		o := dxf.Object{Pairs: append([]dxf.Pair{{Code: 9, Value: name}}, ps...)}
		for i := range out {
			if out[i].Type() == name {
				out[i] = o
				return
			}
		}
		out = append(out, o)
	}
	set("$ACADVER", dxf.Pair{Code: 1, Value: d.file.Version()})
	if dxf.VersionNumber(d.file.Version()) >= 1012 && dxf.VersionNumber(d.file.Version()) < 1015 {
		set("$ACADVER", dxf.Pair{Code: 1, Value: "AC1015"})
	}
	set("$CLAYER", dxf.Pair{Code: 8, Value: d.clayer})
	if _, ok := d.file.HeaderString("$CTAB"); ok && d.layoutsDirty() {
		name := "Model"
		if r := d.lay.byHandle(d.lay.ctabH); r != nil {
			name = r.name
		}
		set("$CTAB", dxf.Pair{Code: 1, Value: name})
	}
	if d.dimCur != d.dimOrig {
		set("$DIMSTYLE", dxf.Pair{Code: 2, Value: d.dimCur})
	}
	if r, ok := d.tree.Bounds(); ok {
		set("$EXTMIN", dxf.Pair{Code: 10, Value: dxf.FormatFloat(r.MinX)}, dxf.Pair{Code: 20, Value: dxf.FormatFloat(r.MinY)}, dxf.Pair{Code: 30, Value: "0"})
		set("$EXTMAX", dxf.Pair{Code: 10, Value: dxf.FormatFloat(r.MaxX)}, dxf.Pair{Code: 20, Value: dxf.FormatFloat(r.MaxY)}, dxf.Pair{Code: 30, Value: "0"})
	}
	if dxf.VersionNumber(d.file.Version()) >= 1012 {
		set("$HANDSEED", dxf.Pair{Code: 5, Value: strings.ToUpper(fmt.Sprintf("%X", d.seed))})
	}
	return out
}

// tableObjects rewrites the LAYER table with the current layers (when they changed) and the
// BLOCK_RECORD table with the records of the blocks the editor created.
func (d *Drawing) tableObjects(in []dxf.Object) []dxf.Object {
	var out []dxf.Object
	table := ""
	layers := d.layersDirty()
	added := d.keptAdded()
	removed := 0
	for i := range in {
		if in[i].Type() == "BLOCK_RECORD" && d.lay.delBR[in[i].Handle()] {
			removed++
		}
	}
	for i := range in {
		o := in[i]
		switch o.Type() {
		case "TABLE":
			table = strings.ToUpper(o.Str(2, ""))
			if table == "LAYER" && layers {
				c := o.Clone()
				c.Set(70, fmt.Sprint(len(d.layers)+len(d.layerDups)))
				out = append(out, c)
				for _, l := range d.layers {
					out = append(out, *l.obj)
				}
				continue
			}
			if table == "BLOCK_RECORD" && (len(added) > 0 || removed > 0) {
				c := o.Clone()
				c.Set(70, fmt.Sprint(o.Int(70, 0)+len(added)-removed))
				out = append(out, c)
				continue
			}
		case "BLOCK_RECORD":
			if table == "BLOCK_RECORD" && d.lay.delBR[o.Handle()] {
				continue // the block record of a deleted layout
			}
			if h, ok := d.lay.br340[o.Handle()]; ok && table == "BLOCK_RECORD" {
				o = o.Clone()
				o.Set(340, h)
			}
		case "ENDTAB":
			if table == "BLOCK_RECORD" {
				for _, b := range added {
					rec := b.rec
					if h, ok := d.lay.br340[b.br]; ok {
						rec = rec.Clone()
						rec.Set(340, h)
					}
					out = append(out, rec)
				}
			}
			table = ""
		case "LAYER":
			if table == "LAYER" && layers {
				if d.layerDups[i] {
					out = append(out, o) // a repeated layer record, kept as it was read
				}
				continue
			}
		}
		out = append(out, o)
	}
	return out
}

// blockObjects puts the current entities of the blocks (a layer rename, a regenerated dimension block
// change them) in the BLOCKS section, and after it the blocks the editor created.
func (d *Drawing) blockObjects(in []dxf.Object) []dxf.Object {
	out := make([]dxf.Object, 0, len(in))
	var cur *block
	skipping := false
	for i := range in {
		o := in[i]
		switch o.Type() {
		case "BLOCK":
			cur = d.blockAt[i]
			if cur != nil && cur.br != "" && d.lay.delBR[cur.br] { // the block of a deleted layout
				skipping, cur = true, nil
				continue
			}
			out = append(out, o)
			if cur != nil {
				for _, e := range cur.ents {
					out = append(out, *e.obj)
				}
			}
		case "ENDBLK":
			cur = nil
			if skipping {
				skipping = false
				continue
			}
			out = append(out, o)
		default:
			if cur == nil && !skipping {
				out = append(out, o)
			}
		}
	}
	for _, b := range d.keptAdded() {
		out = append(out, b.begin)
		for _, e := range b.ents {
			out = append(out, *e.obj)
		}
		out = append(out, b.end)
	}
	return out
}

// objectsOrdered rewrites the SORTENTSTABLE of model space after the draw order changed.
func (d *Drawing) objectsOrdered(in []dxf.Object) []dxf.Object {
	out := make([]dxf.Object, len(in))
	var es []*ent
	for i := range in {
		o := in[i]
		if o.Type() == "SORTENTSTABLE" {
			if owner, _ := sortEntries(&o); strings.EqualFold(owner, d.modelBR) {
				if es == nil {
					es = d.writeOrder()
				}
				o = sortTableObject(o, es)
			}
		}
		out[i] = o
	}
	return out
}
