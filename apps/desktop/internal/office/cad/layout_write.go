package cad

import (
	"slices"

	"clarae/apps/desktop/internal/office/cad/dxf"
)

// keptAdded are the blocks the editor created that are still written: not those of a layout it deleted.
func (d *Drawing) keptAdded() []*block {
	if len(d.lay.delBR) == 0 {
		return d.addedBlocks
	}
	var out []*block
	for _, b := range d.addedBlocks {
		if !d.lay.delBR[b.br] {
			out = append(out, b)
		}
	}
	return out
}

// objectsLayouts writes the layouts an edit changed: the LAYOUT objects (changed ones replaced, deleted
// ones dropped, new ones at the end) and the entries of the ACAD_LAYOUT dictionary. What the model
// does not know stays as it was.
func (d *Drawing) objectsLayouts(in []dxf.Object) []dxf.Object {
	s := d.lay
	cur := map[string]*layoutRec{}
	for _, r := range s.recs {
		if !r.implicit && r.handle != "" {
			cur[r.handle] = r
		}
	}
	out := make([]dxf.Object, 0, len(in)+2)
	placed := map[string]bool{}
	for i := range in {
		o := in[i]
		switch o.Type() {
		case "LAYOUT":
			h := o.Handle()
			if s.deleted[h] {
				continue
			}
			if r := cur[h]; r != nil {
				o = r.obj
				placed[h] = true
			}
		case "DICTIONARY":
			if s.dictH != "" && o.Handle() == s.dictH {
				o = d.layoutDict(o, cur)
			}
		}
		out = append(out, o)
	}
	for _, r := range s.recs {
		if !r.implicit && r.handle != "" && !placed[r.handle] {
			out = append(out, r.obj)
		}
	}
	return out
}

func (d *Drawing) layoutDict(o dxf.Object, cur map[string]*layoutRec) dxf.Object {
	s := d.lay
	n := o.Clone()
	var ps []dxf.Pair
	seen := map[string]bool{}
	for i := 0; i < len(n.Pairs); i++ {
		p := n.Pairs[i]
		if p.Code == 3 && i+1 < len(n.Pairs) && n.Pairs[i+1].Code == 350 {
			h := n.Pairs[i+1].Value
			i++
			if s.deleted[h] {
				continue
			}
			if r := cur[h]; r != nil {
				p.Value = r.name
				seen[h] = true
			}
			ps = append(ps, p, n.Pairs[i])
			continue
		}
		ps = append(ps, p)
	}
	at := len(ps)
	for i, p := range ps { // before the extended data and the groups that follow the entries
		if p.Code >= 1000 || p.Code == 102 {
			at = i
			break
		}
	}
	var add []dxf.Pair
	for _, r := range s.recs {
		if cur[r.handle] == r && !seen[r.handle] && !r.implicit {
			add = append(add, dxf.Pair{Code: 3, Value: r.name}, dxf.Pair{Code: 350, Value: r.handle})
		}
	}
	n.Pairs = slices.Insert(ps, at, add...)
	return n
}
