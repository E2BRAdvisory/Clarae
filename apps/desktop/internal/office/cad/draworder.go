package cad

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"clarae/apps/desktop/internal/office/cad/dxf"
)

// The draw order. The entities of model space are drawn in the order of their draw key: the rid
// (creation order) unless the drawing has an explicit key for it. A key is explicit when the file
// has a SORTENTSTABLE (its sort handles), or after a drawOrder op. A new entity is drawn on top of
// everything (keepOnTop). The file is written in draw order, and its SORTENTSTABLE, if it has one,
// is rewritten to list every entity with its rank, so every reader agrees with the editor.

// drawKey is the key an entity is drawn by.
func (d *Drawing) drawKey(rid int) float64 {
	if len(d.ord) > 0 {
		if k, ok := d.ord[rid]; ok {
			return k
		}
	}
	return float64(rid)
}

// putOrder sets (has) or clears the explicit key of a rid, without recording it.
func (d *Drawing) putOrder(rid int, key float64, has bool) {
	if !has {
		delete(d.ord, rid)
		return
	}
	if d.ord == nil {
		d.ord = map[int]float64{}
	}
	d.ord[rid] = key
}

// setOrder sets the explicit key of a rid (undoable).
func (d *Drawing) setOrder(rid int, key float64) {
	before, had := d.ord[rid]
	if d.rec != nil {
		d.rec.orders = append(d.rec.orders, orderChange{rid: rid, before: before, after: key, had: had, has: true})
	}
	d.putOrder(rid, key, true)
}

// topKey is the largest key in use, which a new entity must pass.
func (d *Drawing) topKey() float64 {
	top := float64(len(d.byRid))
	for _, k := range d.ord {
		if k > top {
			top = k
		}
	}
	return top
}

// keepOnTop gives a new entity the key that draws it last when the drawing has explicit keys that
// would otherwise put it under some entity.
func (d *Drawing) keepOnTop(rid int) {
	if len(d.ord) == 0 {
		return
	}
	var top float64
	for _, k := range d.ord {
		if k > top {
			top = k
		}
	}
	if top >= float64(rid) {
		d.setOrder(rid, math.Floor(top)+1)
	}
}

// byDrawOrder sorts rids into draw order (a no-op without explicit keys: the rids are sorted).
func (d *Drawing) byDrawOrder(rids []int) {
	if len(d.ord) == 0 {
		return
	}
	sort.SliceStable(rids, func(i, j int) bool {
		ki, kj := d.drawKey(rids[i]), d.drawKey(rids[j])
		if ki != kj {
			return ki < kj
		}
		return rids[i] < rids[j]
	})
}

// ordersDirty reports whether the history that is applied changed the order.
func (d *Drawing) ordersDirty() bool {
	for _, s := range d.hist[:d.pos] {
		if len(s.orders) > 0 {
			return true
		}
	}
	return false
}

// writeOrder is the entities in the order they are written: the creation order, or the draw order
// once the editor changed it.
func (d *Drawing) writeOrder() []*ent {
	es := d.sortedEnts()
	if !d.ordersDirty() {
		sort.Slice(es, func(i, j int) bool { return es[i].rid < es[j].rid })
	}
	return es
}

// renormalize replaces the keys of every model-space entity by their rank: 1, 2, 3...
func (d *Drawing) renormalize() {
	var es []*ent
	for _, e := range d.byRid {
		if e != nil && !e.paper {
			es = append(es, e)
		}
	}
	sort.SliceStable(es, func(i, j int) bool {
		ki, kj := d.drawKey(es[i].rid), d.drawKey(es[j].rid)
		if ki != kj {
			return ki < kj
		}
		return es[i].rid < es[j].rid
	})
	for i, e := range es {
		d.setOrder(e.rid, float64(i+1))
	}
}

const maxDrawOrderIDs = 100_000

// opDrawOrder is the drawOrder op: Mode front, back, above or below (Ref is the entity the last two
// refer to). The selected entities keep their order among themselves.
func (d *Drawing) opDrawOrder(op *Op, acc *applyAcc) error {
	if len(op.IDs) == 0 || len(op.IDs) > maxDrawOrderIDs {
		return fmt.Errorf("invalid: no entity")
	}
	mode := strings.ToLower(op.Mode)
	switch mode {
	case "front", "back", "above", "below":
	default:
		return fmt.Errorf("invalid: draw order mode %q (front, back, above or below)", op.Mode)
	}
	var ref *ent
	if mode == "above" || mode == "below" {
		ref = d.ents[op.Ref]
		if ref == nil || ref.paper {
			return fmt.Errorf("invalid: unknown reference entity %q", op.Ref)
		}
		for _, id := range op.IDs {
			if id == op.Ref {
				return fmt.Errorf("invalid: the reference entity cannot be moved")
			}
		}
	}
	var sel []*ent
	seen := map[string]bool{}
	for _, id := range op.IDs {
		e := d.ents[id]
		if e == nil || e.paper || seen[id] {
			if e == nil || e.paper {
				acc.skipped = append(acc.skipped, id)
			}
			continue
		}
		seen[id] = true
		if d.lockedLayer(e.layer) {
			acc.skipped = append(acc.skipped, id)
			continue
		}
		sel = append(sel, e)
	}
	if len(sel) == 0 {
		return nil
	}
	sort.SliceStable(sel, func(i, j int) bool {
		ki, kj := d.drawKey(sel[i].rid), d.drawKey(sel[j].rid)
		if ki != kj {
			return ki < kj
		}
		return sel[i].rid < sel[j].rid
	})
	m := float64(len(sel))
	switch mode {
	case "front":
		top := math.Floor(d.topKey()) + 1
		for i, e := range sel {
			d.setOrder(e.rid, top+float64(i))
		}
	case "back":
		low := 0.0
		for rid, e := range d.byRid {
			if e != nil {
				if k := d.drawKey(rid); k < low {
					low = k
				}
			}
		}
		low = math.Floor(low)
		for i, e := range sel {
			d.setOrder(e.rid, low-m+float64(i))
		}
	default:
		for attempt := 0; attempt < 2; attempt++ {
			kr := d.drawKey(ref.rid)
			// the neighbour: the nearest key above (above) or below (below) the reference that is not selected
			nb, found := 0.0, false
			for rid, e := range d.byRid {
				if e == nil || e.paper || seen[e.handle] || rid == ref.rid {
					continue
				}
				k := d.drawKey(rid)
				if mode == "above" && k >= kr && (!found || k < nb) && !(k == kr && rid < ref.rid) {
					nb, found = k, true
				}
				if mode == "below" && k <= kr && (!found || k > nb) && !(k == kr && rid > ref.rid) {
					nb, found = k, true
				}
			}
			gap := 1.0
			if found {
				gap = math.Abs(nb - kr)
			}
			if gap/(m+1) < 1e-6 && attempt == 0 {
				d.renormalize() // the keys are too close to split again
				continue
			}
			sign := 1.0
			if mode == "below" {
				sign = -1
			}
			for i, e := range sel {
				d.setOrder(e.rid, kr+sign*gap*float64(i+1)/(m+1))
			}
			break
		}
	}
	return nil
}

// ---- SORTENTSTABLE ----

// readSortTable takes the keys of the SORTENTSTABLE of model space, if the file has one: an entity
// is sorted by its sort handle, and by its own handle when the table does not list it.
func (d *Drawing) readSortTable() {
	sec := d.file.Section("OBJECTS")
	if sec == nil || d.modelBR == "" {
		return
	}
	for i := range sec.Objects {
		o := &sec.Objects[i]
		if o.Type() != "SORTENTSTABLE" {
			continue
		}
		owner, entries := sortEntries(o)
		if !strings.EqualFold(owner, d.modelBR) || len(entries) == 0 {
			continue
		}
		hexKey := func(s string) (float64, bool) {
			n, err := strconv.ParseUint(strings.TrimSpace(s), 16, 64)
			return float64(n), err == nil
		}
		for rid, e := range d.byRid {
			if e == nil || e.paper {
				continue
			}
			sh, ok := entries[strings.ToUpper(e.handle)]
			if !ok {
				sh = e.handle
			}
			if k, ok := hexKey(sh); ok {
				d.putOrder(rid, k, true)
			}
		}
		return
	}
}

// sortEntries reads a SORTENTSTABLE: the owner block record and entity handle -> sort handle.
func sortEntries(o *dxf.Object) (string, map[string]string) {
	out := map[string]string{}
	owner := ""
	inTable := false
	for i := 0; i < len(o.Pairs); i++ {
		p := o.Pairs[i]
		switch {
		case p.Code == 100 && p.Value == "AcDbSortentsTable":
			inTable = true
		case inTable && p.Code == 330 && owner == "":
			owner = p.Value
		case inTable && p.Code == 331 && i+1 < len(o.Pairs) && o.Pairs[i+1].Code == 5:
			out[strings.ToUpper(p.Value)] = o.Pairs[i+1].Value
			i++
		}
	}
	return owner, out
}

// sortTableObject rewrites a SORTENTSTABLE so it lists every entity of es with its rank in es.
func sortTableObject(o dxf.Object, es []*ent) dxf.Object {
	var head []dxf.Pair
	for i := 0; i < len(o.Pairs); i++ {
		p := o.Pairs[i]
		if p.Code == 331 && i+1 < len(o.Pairs) && o.Pairs[i+1].Code == 5 {
			i++ // an entry: dropped, the new ones are written below
			continue
		}
		head = append(head, p)
	}
	at := len(head)
	for i, p := range head {
		if p.Code == 100 && p.Value == "AcDbSortentsTable" {
			for j := i + 1; j < len(head); j++ {
				if head[j].Code == 330 {
					at = j + 1
					break
				}
			}
			break
		}
	}
	var entries []dxf.Pair
	rank := int64(0)
	for _, e := range es {
		if e.paper {
			continue
		}
		rank++
		entries = append(entries, dxf.Pair{Code: 331, Value: e.handle}, dxf.Pair{Code: 5, Value: strings.ToUpper(strconv.FormatInt(rank, 16))})
	}
	ps := append([]dxf.Pair(nil), head[:at]...)
	ps = append(ps, entries...)
	ps = append(ps, head[at:]...)
	return dxf.Object{Pairs: ps}
}
