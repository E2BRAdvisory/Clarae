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
			if d.layersDirty() {
				ns.Objects = d.tableObjects(s.Objects)
			}
		case "BLOCKS":
			ns.Objects = d.blockObjects(s.Objects)
		case "ENTITIES":
			es := d.sortedEnts()
			ns.Objects = make([]dxf.Object, len(es))
			for i, e := range es {
				ns.Objects[i] = *e.obj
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
	if r, ok := d.tree.Bounds(); ok {
		set("$EXTMIN", dxf.Pair{Code: 10, Value: dxf.FormatFloat(r.MinX)}, dxf.Pair{Code: 20, Value: dxf.FormatFloat(r.MinY)}, dxf.Pair{Code: 30, Value: "0"})
		set("$EXTMAX", dxf.Pair{Code: 10, Value: dxf.FormatFloat(r.MaxX)}, dxf.Pair{Code: 20, Value: dxf.FormatFloat(r.MaxY)}, dxf.Pair{Code: 30, Value: "0"})
	}
	if dxf.VersionNumber(d.file.Version()) >= 1012 {
		set("$HANDSEED", dxf.Pair{Code: 5, Value: strings.ToUpper(fmt.Sprintf("%X", d.seed))})
	}
	return out
}

// tableObjects rewrites the LAYER table with the current layers.
func (d *Drawing) tableObjects(in []dxf.Object) []dxf.Object {
	var out []dxf.Object
	table := ""
	for i := range in {
		o := in[i]
		switch o.Type() {
		case "TABLE":
			table = strings.ToUpper(o.Str(2, ""))
			if table == "LAYER" {
				c := o.Clone()
				c.Set(70, fmt.Sprint(len(d.layers)+len(d.layerDups)))
				out = append(out, c)
				for _, l := range d.layers {
					out = append(out, *l.obj)
				}
				continue
			}
		case "ENDTAB":
			table = ""
		case "LAYER":
			if table == "LAYER" {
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

// blockObjects puts the current block entities (a layer rename changes them) in the BLOCKS section.
func (d *Drawing) blockObjects(in []dxf.Object) []dxf.Object {
	out := make([]dxf.Object, len(in))
	var cur *block
	idx := 0
	for i := range in {
		o := in[i]
		switch o.Type() {
		case "BLOCK":
			cur = d.blocks[strings.ToUpper(o.Str(2, ""))]
			idx = 0
		case "ENDBLK":
			cur = nil
		default:
			if cur != nil && idx < len(cur.ents) {
				o = *cur.ents[idx].obj
				idx++
			}
		}
		out[i] = o
	}
	return out
}
