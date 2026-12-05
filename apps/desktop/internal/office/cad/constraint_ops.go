package cad

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"clarae/apps/desktop/internal/office/cad/dxf"
	"clarae/apps/desktop/internal/office/cad/solve"
)

const (
	pinTol             = 1e-12
	maxConstraintOpIDs = 1000
)

// pinned solve constraints have no owner: they hold what an edit set or what a locked layer keeps.
const noOwner = ""

func (p *conProblem) pin(ix int, v float64) {
	p.cons = append(p.cons, solve.Constraint{Kind: solve.Value, P: []int{ix}, V: v})
	p.owner = append(p.owner, noOwner)
}

// entityVals is the geometry of an entity as unknowns, the way alloc reads it.
func entityVals(e *ent) []float64 {
	switch e.kind {
	case kLine:
		g := e.geo()
		return []float64{g[0], g[1], g[2], g[3]}
	case kCircle:
		g := e.geo()
		return []float64{g[0], g[1], g[2]}
	case kArc:
		g := e.geo()
		return []float64{g[0], g[1], g[2], g[3], g[4]}
	case kPoint:
		g := e.geo()
		return []float64{g[0], g[1]}
	case kLWPoly:
		var out []float64
		for _, v := range e.vertices() {
			out = append(out, v.P.X, v.P.Y)
		}
		return out
	}
	return nil
}

// withVals returns the object of an entity with its geometry set from the unknowns.
func withVals(e *ent, v []float64) dxf.Object {
	o := e.obj.Clone()
	switch e.kind {
	case kLine:
		o.SetFloat(10, v[0])
		o.SetFloat(20, v[1])
		o.SetFloat(11, v[2])
		o.SetFloat(21, v[3])
	case kCircle:
		o.SetFloat(10, v[0])
		o.SetFloat(20, v[1])
		o.SetFloat(40, v[2])
	case kArc:
		o.SetFloat(10, v[0])
		o.SetFloat(20, v[1])
		o.SetFloat(40, v[2])
		if g := e.geo(); v[3] != g[3] || v[4] != g[4] {
			o.SetFloat(50, degNorm(v[3]))
			o.SetFloat(51, degNorm(v[4]))
		}
	case kPoint:
		o.SetFloat(10, v[0])
		o.SetFloat(20, v[1])
	case kLWPoly:
		i := -1
		for k := range o.Pairs {
			switch o.Pairs[k].Code {
			case 10:
				i++
				if 2*i+1 < len(v) {
					o.Pairs[k].Value = dxf.FormatFloat(v[2*i])
				}
			case 20:
				if i >= 0 && 2*i+1 < len(v) {
					o.Pairs[k].Value = dxf.FormatFloat(v[2*i+1])
				}
			}
		}
	}
	return o
}

func degNorm(rad float64) float64 {
	d := rad * 180 / math.Pi
	return d
}

// affectedRecs are the constraints in the connected groups (by shared entities) that touch one of the
// handles.
func (d *Drawing) affectedRecs(touched map[string]bool) []*conRec {
	recs := d.cons.recs
	parent := map[string]string{}
	find := func(a string) string {
		for parent[a] != a {
			parent[a] = parent[parent[a]]
			a = parent[a]
		}
		return a
	}
	for _, r := range recs {
		for _, rf := range r.refs {
			if _, ok := parent[rf.ID]; !ok {
				parent[rf.ID] = rf.ID
			}
		}
	}
	for _, r := range recs {
		for i := 1; i < len(r.refs); i++ {
			if a, b := find(r.refs[0].ID), find(r.refs[i].ID); a != b {
				parent[a] = b
			}
		}
	}
	hit := map[string]bool{}
	for h := range touched {
		if _, ok := parent[h]; ok {
			hit[find(h)] = true
		}
	}
	var out []*conRec
	for _, r := range recs {
		if len(r.refs) > 0 && hit[find(r.refs[0].ID)] {
			out = append(out, r)
		}
	}
	return out
}

// dropConstraintsOf removes the constraints that name one of the entities and notes them for the patch.
func (d *Drawing) dropConstraintsOf(gone map[string]bool, acc *applyAcc) {
	var keep []*conRec
	var removed []*conRec
	for _, r := range d.cons.recs {
		drop := false
		for _, rf := range r.refs { // a record of another format is not ours to take away
			if r.bad != "" {
				break
			}
			if gone[rf.ID] {
				drop = true
			}
		}
		if drop {
			removed = append(removed, r)
		} else {
			keep = append(keep, r)
		}
	}
	if len(removed) == 0 {
		return
	}
	ns := d.cons.clone()
	ns.recs = keep
	for _, r := range removed {
		ns.deleted[r.handle] = true
		acc.removedCons = append(acc.removedCons, r.handle)
	}
	d.setCons(ns)
}

// solveCase runs the solver on a problem with the pins and writes the entities that moved back (undoable).
// strict: a result that is over-constrained (redundant) is an error too (adding a constraint).
func (d *Drawing) solveCase(p *conProblem, moved []int, strict bool) error {
	for _, h := range p.order {
		if p.locked[h] {
			b := p.base[h]
			for i := 0; i < p.size(h); i++ {
				p.pin(b+i, p.orig[b+i])
			}
		}
	}
	for _, ix := range moved {
		p.pin(ix, p.x[ix])
	}
	sr := solve.Solve(p.x, p.cons)
	var bad []string
	seen := map[string]bool{}
	note := func(ci int) {
		o := p.owner[ci]
		if o == noOwner {
			o = "the edit"
		}
		if !seen[o] {
			seen[o] = true
			bad = append(bad, o)
		}
	}
	code := ""
	for _, c := range sr.Components {
		switch c.Status {
		case solve.Conflict:
			code = "constraint-conflict"
			for _, ci := range c.Conflicting {
				note(ci)
			}
			if len(bad) == 0 {
				for _, ci := range c.Cons {
					note(ci)
				}
			}
		case solve.Unsolved:
			if code == "" {
				code = "constraint-unsolved"
			}
			for _, ci := range c.Cons {
				note(ci)
			}
		case solve.Over:
			if strict {
				code = "constraint-conflict"
				for _, ci := range c.Redundant {
					note(ci)
				}
			}
		}
	}
	if code != "" {
		sort.Strings(bad)
		return codedf(code, "constraints: %s", strings.Join(bad, ", "))
	}
	for _, h := range p.order {
		b, n := p.base[h], p.size(h)
		changed := false
		for i := 0; i < n; i++ {
			if math.Abs(sr.X[b+i]-p.orig[b+i]) > pinTol*math.Max(1, math.Abs(p.orig[b+i])) {
				changed = true
			}
		}
		if !changed {
			continue
		}
		e := p.ents[h]
		o := withVals(e, sr.X[b:b+n])
		d.setEnt(h, d.modified(e, &o))
	}
	return nil
}

// enforceConstraints keeps the constraints true after the ops of an Apply: what the ops changed is held
// where they put it (a moved point stays at the point), the rest of the connected geometry follows. Taking
// an entity away (erase, trim, break, explode) takes its constraints away. An edit that cannot be
// satisfied fails the whole Apply (constraint-conflict).
func (d *Drawing) enforceConstraints(ops []Op, acc *applyAcc) error {
	if len(d.cons.recs) == 0 || d.rec == nil {
		return nil
	}
	before := map[string]*ent{}
	for _, c := range d.rec.ents {
		if _, ok := before[c.handle]; !ok {
			before[c.handle] = c.before
		}
	}
	gone := map[string]bool{}
	for h := range before {
		if d.ents[h] == nil {
			gone[h] = true
		}
	}
	for i := range ops {
		switch ops[i].Op {
		case "trim", "break", "explode":
			for _, id := range ops[i].IDs {
				gone[id] = true
			}
		}
	}
	d.dropConstraintsOf(gone, acc)
	touched := map[string]bool{}
	for h := range before {
		if !gone[h] && d.ents[h] != nil {
			touched[h] = true
		}
	}
	if len(touched) == 0 {
		return nil
	}
	recs := d.affectedRecs(touched)
	if len(recs) == 0 {
		return nil
	}
	p := d.buildProblem(recs)
	var moved []int
	for h := range touched {
		b, ok := p.base[h]
		old := before[h]
		if !ok || old == nil {
			continue
		}
		ov, nv := entityVals(old), p.x[b:b+p.size(h)]
		if len(ov) != len(nv) {
			continue
		}
		for i := range nv {
			if math.Abs(ov[i]-nv[i]) > pinTol*math.Max(1, math.Abs(nv[i])) {
				moved = append(moved, b+i)
			}
		}
	}
	return d.solveCase(p, moved, false)
}

// ---- the ops ----

func (d *Drawing) applyConstraintOp(op *Op, acc *applyAcc) error {
	switch op.Op {
	case "addConstraint":
		return d.opAddConstraint(op, acc)
	case "setConstraint":
		return d.opSetConstraint(op)
	case "deleteConstraint":
		return d.opDeleteConstraint(op)
	}
	return d.opSolve(op)
}

func (d *Drawing) opAddConstraint(op *Op, acc *applyAcc) error {
	s := d.cons
	if s.rootH == "" {
		return fmt.Errorf("invalid: this drawing has no root dictionary: it cannot hold constraints")
	}
	if len(s.recs) >= solve.MaxConstraints {
		return codedf("too-large", "at most %d constraints", solve.MaxConstraints)
	}
	if !conTypes[op.Type] {
		return fmt.Errorf("invalid: constraint type %q", op.Type)
	}
	if op.Reference && op.Type != CTDistance && op.Type != CTRadius && op.Type != CTAngle {
		return fmt.Errorf("invalid: only a dimension can be a reference")
	}
	if len(op.Refs) == 0 || len(op.Refs) > solve.MaxRefs {
		return fmt.Errorf("invalid: between 1 and %d references", solve.MaxRefs)
	}
	for _, rf := range op.Refs {
		if _, ok := partCodes[rf.Part]; !ok || rf.Index < 0 || rf.Index > maxPolyConstrain {
			return fmt.Errorf("invalid: reference %q part %q", rf.ID, rf.Part)
		}
		if d.ents[rf.ID] == nil {
			return fmt.Errorf("invalid: no entity %q", rf.ID)
		}
	}
	r := &conRec{handle: d.newHandle(), typ: op.Type, refs: append([]ConstraintRef(nil), op.Refs...), reference: op.Reference}
	dim := op.Type == CTDistance || op.Type == CTRadius || op.Type == CTAngle
	if dim {
		r.hasValue, r.value = true, 1
		if op.Value != nil {
			if !finiteAll(*op.Value) || *op.Value <= 0 && op.Type != CTAngle || op.Type == CTAngle && !finiteAll(*op.Value) {
				return fmt.Errorf("invalid: value")
			}
			r.value = *op.Value
		}
	} else if op.Value != nil {
		return fmt.Errorf("invalid: %s takes no value", op.Type)
	}
	probe := *r
	probe.reference, probe.fresh = false, true
	p := d.buildProblem([]*conRec{&probe})
	if why := p.note[probe.handle]; why != "" {
		return fmt.Errorf("invalid: the references do not fit a %s constraint (%s)", op.Type, why)
	}
	if op.Type == CTTangent && len(r.refs) == 2 {
		a, w1 := p.circle(r.refs[0])
		b, w2 := p.circle(r.refs[1])
		if w1 == "" && w2 == "" {
			dist := math.Hypot(p.x[a[0]]-p.x[b[0]], p.x[a[1]]-p.x[b[1]])
			r.internal = dist < math.Max(p.x[a[2]], p.x[b[2]])
		}
	}
	if op.Type == CTFix {
		r.pins = append([]float64(nil), probe.pins...)
	}
	if dim && op.Value == nil {
		v, ok := d.measure(r, p)
		if !ok || !(v > 0 || op.Type == CTAngle) || !finiteAll(v) {
			return fmt.Errorf("invalid: cannot measure the %s", op.Type)
		}
		r.value = v
	}
	r.obj = conObject(r, s.dictH)
	ns := s.clone()
	if ns.dictH == "" {
		ns.dictH, ns.dictNew = d.newHandle(), true
		r.obj = conObject(r, ns.dictH)
	}
	ns.recs = append(ns.recs, r)
	d.setCons(ns)
	acc.added = append(acc.added, r.handle)
	if r.reference {
		return nil
	}
	return d.resolveAround(r, true)
}

// resolveAround solves the connected group the record belongs to; nothing held but the locked layers.
func (d *Drawing) resolveAround(r *conRec, strict bool) error {
	touched := map[string]bool{}
	for _, rf := range r.refs {
		touched[rf.ID] = true
	}
	recs := d.affectedRecs(touched)
	p := d.buildProblem(recs)
	return d.solveCase(p, nil, strict)
}

func (d *Drawing) opSetConstraint(op *Op) error {
	if len(op.IDs) != 1 || op.Value == nil || !finiteAll(*op.Value) {
		return fmt.Errorf("invalid: setConstraint takes one id and a value")
	}
	r := d.cons.byID(op.IDs[0])
	if r == nil {
		return fmt.Errorf("invalid: no constraint %q", op.IDs[0])
	}
	if !r.hasValue {
		return fmt.Errorf("invalid: a %s constraint has no value", r.typ)
	}
	if r.typ != CTAngle && *op.Value <= 0 {
		return fmt.Errorf("invalid: value")
	}
	nr := *r
	nr.value = *op.Value
	nr.obj = conObject(&nr, d.cons.dictH)
	ns := d.cons.clone()
	for i, x := range ns.recs {
		if x == r {
			ns.recs[i] = &nr
		}
	}
	d.setCons(ns)
	if nr.reference {
		return nil
	}
	return d.resolveAround(&nr, false)
}

func (d *Drawing) opDeleteConstraint(op *Op) error {
	if len(op.IDs) == 0 || len(op.IDs) > maxConstraintOpIDs {
		return fmt.Errorf("invalid: between 1 and %d constraints", maxConstraintOpIDs)
	}
	del := map[string]bool{}
	for _, id := range op.IDs {
		if d.cons.byID(id) == nil {
			return fmt.Errorf("invalid: no constraint %q", id)
		}
		del[id] = true
	}
	ns := d.cons.clone()
	ns.recs = ns.recs[:0:0]
	for _, r := range d.cons.recs {
		if del[r.handle] {
			ns.deleted[r.handle] = true
		} else {
			ns.recs = append(ns.recs, r)
		}
	}
	d.setCons(ns)
	return nil
}

// opSolve re-solves every group (no drag) or takes a point to (x, y) and lets the rest follow: the point is
// held there if the constraints allow it, otherwise it is pulled back to the nearest place that satisfies
// them.
func (d *Drawing) opSolve(op *Op) error {
	if len(d.cons.recs) == 0 && op.Drag == nil {
		return nil
	}
	if op.Drag == nil {
		p := d.buildProblem(d.cons.recs)
		return d.solveCase(p, nil, false)
	}
	dr := op.Drag
	if !finiteAll(dr.X, dr.Y) || dr.Index < 0 || dr.Index > maxPolyConstrain {
		return fmt.Errorf("invalid: drag")
	}
	if _, ok := partCodes[dr.Part]; !ok {
		return fmt.Errorf("invalid: drag part %q", dr.Part)
	}
	e := d.ents[dr.ID]
	if e == nil || e.paper || !e.editable() || d.lockedLayer(e.layer) {
		return fmt.Errorf("invalid: no entity %q to drag", dr.ID)
	}
	build := func() (*conProblem, []int, error) {
		touched := map[string]bool{dr.ID: true}
		p := d.buildProblem(d.affectedRecs(touched))
		ix, why := p.point(ConstraintRef{ID: dr.ID, Part: dr.Part, Index: dr.Index})
		if why != "" {
			return nil, nil, fmt.Errorf("invalid: cannot drag %q by %q", dr.ID, dr.Part)
		}
		p.x[ix[0]], p.x[ix[1]] = dr.X, dr.Y
		return p, ix, nil
	}
	p, ix, err := build()
	if err != nil {
		return err
	}
	if len(p.cons) == 0 { // nothing constrains it: the point simply goes there
		o := withVals(p.ents[dr.ID], p.x[p.base[dr.ID]:p.base[dr.ID]+p.size(dr.ID)])
		d.setEnt(dr.ID, d.modified(p.ents[dr.ID], &o))
		return nil
	}
	rec := d.rec
	snap := len(rec.ents)
	if err := d.solveCase(p, ix, false); err == nil {
		return nil
	}
	for len(rec.ents) > snap { // nothing was written by the failed attempt; the second one starts clean
		rec.ents = rec.ents[:snap]
	}
	p, _, _ = build()
	return d.solveCase(p, nil, false)
}
