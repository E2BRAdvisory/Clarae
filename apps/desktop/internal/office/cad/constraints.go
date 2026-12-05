package cad

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"

	"clarae/apps/desktop/internal/office/cad/dxf"
	"clarae/apps/desktop/internal/office/cad/geom"
	"clarae/apps/desktop/internal/office/cad/solve"
)

// Parametric constraints (ADR-0085). A constraint is an XRECORD of the dictionary CLARAE_CONSTRAINTS in the
// root dictionary of the file; it refers to entities by handle. AutoCAD keeps and ignores it; the
// constraints of AutoCAD (ASSOC objects) are kept and ignored here.

// Constraint types of addConstraint.
const (
	CTCoincident     = "coincident"
	CTHorizontal     = "horizontal"
	CTVertical       = "vertical"
	CTParallel       = "parallel"
	CTPerpendicular  = "perpendicular"
	CTTangent        = "tangent"
	CTConcentric     = "concentric"
	CTEqual          = "equal"
	CTFix            = "fix"
	CTDistance       = "distance"
	CTRadius         = "radius"
	CTAngle          = "angle"
	conDictName      = "CLARAE_CONSTRAINTS"
	conMagic         = "CLARAE-CONSTRAINT"
	conVersion       = 1
	maxPolyConstrain = 4096 // vertices of a polyline that constraints may name
)

var conTypes = map[string]bool{CTCoincident: true, CTHorizontal: true, CTVertical: true, CTParallel: true, CTPerpendicular: true,
	CTTangent: true, CTConcentric: true, CTEqual: true, CTFix: true, CTDistance: true, CTRadius: true, CTAngle: true}

// Parts of an entity a constraint can name.
const (
	partWhole  = ""
	partStart  = "start"
	partEnd    = "end"
	partCenter = "center"
	partVertex = "vertex"
	partSeg    = "segment"
)

var partCodes = map[string]int{partWhole: 0, partStart: 1, partEnd: 2, partCenter: 3, partVertex: 4, partSeg: 5}
var codeParts = []string{partWhole, partStart, partEnd, partCenter, partVertex, partSeg}

// ConstraintRef names an entity or a part of it: start or end of a line, centre of a circle or arc, a vertex
// or a segment of a polyline (Index), the whole entity.
type ConstraintRef struct {
	ID    string `json:"id"`
	Part  string `json:"part,omitempty"`
	Index int    `json:"index,omitempty"`
}

// Constraint states in ConstraintInfo.State.
const (
	StateOK          = "ok"
	StateRedundant   = "redundant"   // adds nothing to the others (consistent)
	StateConflict    = "conflict"    // disagrees with the others
	StateOrphan      = "orphan"      // an entity it names is gone: kept, ignored
	StateUnsupported = "unsupported" // a type, a part or an entity the solver does not handle: kept, ignored
	StateReference   = "reference"   // a dimension that shows the measure and does not drive
	StateOverLimit   = "over-limit"  // beyond the limits of the drawing: kept, ignored
)

// ConstraintInfo is a constraint as CadAPI.Constraints reports it. Value is the number of a dimension
// (a length, a radius, an angle in degrees); for a reference dimension it is the measure.
type ConstraintInfo struct {
	ID        string          `json:"id"`
	Type      string          `json:"type"`
	Refs      []ConstraintRef `json:"refs"`
	Value     *float64        `json:"value,omitempty"`
	Reference bool            `json:"reference,omitempty"`
	State     string          `json:"state"`
	Reason    string          `json:"reason,omitempty"`
}

// ConstraintComponent is a connected group of constraints: the entities, the degrees of freedom left
// (unknowns minus rank), the state (under, full, over, conflict, unsolved) and the constraints that are
// redundant or conflict.
type ConstraintComponent struct {
	Entities    []string `json:"entities"`
	Constraints []string `json:"constraints"`
	DOF         int      `json:"dof"`
	Status      string   `json:"status"`
	Redundant   []string `json:"redundant,omitempty"`
	Conflicting []string `json:"conflicting,omitempty"`
}

// ConstraintsResult is the answer of CadAPI.Constraints.
type ConstraintsResult struct {
	Constraints []ConstraintInfo      `json:"constraints"`
	Components  []ConstraintComponent `json:"components"`
}

// DragSpec of the solve op: the point of an entity (id, part, index) taken to (x, y).
type DragSpec struct {
	ID    string  `json:"id"`
	Part  string  `json:"part,omitempty"`
	Index int     `json:"index,omitempty"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
}

type conRec struct {
	obj       dxf.Object
	handle    string
	typ       string
	refs      []ConstraintRef
	value     float64 // degrees for an angle
	hasValue  bool
	reference bool
	internal  bool      // tangent circles: one inside the other
	pins      []float64 // fix: the coordinates held (in the order of the params)
	fresh     bool      // being made by addConstraint: a fix takes its coordinates from the geometry
	bad       string    // "" or why the record cannot be used: unsupported
}

type conSet struct {
	recs    []*conRec
	deleted map[string]bool
	dictH   string // the CLARAE_CONSTRAINTS dictionary (made on write when dictNew)
	rootH   string
	dictNew bool
}

func (s *conSet) clone() *conSet {
	n := &conSet{recs: append([]*conRec(nil), s.recs...), deleted: map[string]bool{}, dictH: s.dictH, rootH: s.rootH, dictNew: s.dictNew}
	for k := range s.deleted {
		n.deleted[k] = true
	}
	return n
}

func (s *conSet) byID(id string) *conRec {
	for _, r := range s.recs {
		if r.handle == id {
			return r
		}
	}
	return nil
}

func (d *Drawing) setCons(ns *conSet) {
	if d.rec != nil {
		if !d.rec.conChange {
			d.rec.con[0], d.rec.conChange = d.cons, true
		}
		d.rec.con[1] = ns
	}
	d.cons = ns
}

// ---- the XRECORD ----

func pairsOf(code int, v string) dxf.Pair { return dxf.Pair{Code: code, Value: v} }

func conObject(r *conRec, dictH string) dxf.Object {
	f := dxf.FormatFloat
	flags := 0
	if r.reference {
		flags |= 1
	}
	if r.internal {
		flags |= 2
	}
	ps := []dxf.Pair{pairsOf(0, "XRECORD"), pairsOf(5, r.handle), pairsOf(330, dictH), pairsOf(100, "AcDbXrecord"), pairsOf(280, "1"),
		pairsOf(1, conMagic), pairsOf(90, strconv.Itoa(conVersion)), pairsOf(2, r.typ), pairsOf(70, strconv.Itoa(flags))}
	if r.hasValue {
		ps = append(ps, pairsOf(40, f(r.value)))
	}
	for _, v := range r.pins {
		ps = append(ps, pairsOf(41, f(v)))
	}
	for _, rf := range r.refs {
		ps = append(ps, pairsOf(331, rf.ID), pairsOf(71, strconv.Itoa(partCodes[rf.Part])), pairsOf(91, strconv.Itoa(rf.Index)))
	}
	return dxf.Object{Pairs: ps}
}

func parseConRec(o *dxf.Object) *conRec {
	r := &conRec{obj: o.Clone(), handle: o.Handle()}
	s := sectionOf(o, "AcDbXrecord")
	if !s.valid() || s.str(1) != conMagic || s.int(90, 0) != conVersion {
		r.bad = "unsupported format"
		return r
	}
	r.typ = s.str(2)
	fl := s.int(70, 0)
	r.reference, r.internal = fl&1 != 0, fl&2 != 0
	if v, ok := s.get(40); ok {
		r.value, r.hasValue = dxf.ParseFloat(v, math.NaN()), true
		if math.IsNaN(r.value) || math.Abs(r.value) > solve.MaxValue {
			r.bad = "value out of range"
		}
	}
	for i := s.from; i < s.to; i++ {
		p := o.Pairs[i]
		switch p.Code {
		case 41:
			r.pins = append(r.pins, dxf.ParseFloat(p.Value, 0))
		case 331:
			r.refs = append(r.refs, ConstraintRef{ID: p.Value})
		case 71:
			if n := len(r.refs); n > 0 {
				if c := dxf.ParseInt(p.Value, 0); c >= 0 && c < len(codeParts) {
					r.refs[n-1].Part = codeParts[c]
				} else {
					r.bad = "unknown part"
				}
			}
		case 91:
			if n := len(r.refs); n > 0 {
				r.refs[n-1].Index = dxf.ParseInt(p.Value, 0)
			}
		}
	}
	if !conTypes[r.typ] {
		r.bad = "unknown type " + r.typ
	}
	if len(r.refs) > solve.MaxRefs {
		r.bad = "too many references"
	}
	return r
}

// readConstraints reads the dictionary CLARAE_CONSTRAINTS and notes whether the file holds constraints of
// AutoCAD (ASSOC objects).
func (d *Drawing) readConstraints() {
	s := &conSet{deleted: map[string]bool{}}
	d.cons, d.consOrig = s, s
	sec := d.file.Section("OBJECTS")
	if sec == nil {
		return
	}
	byHandle := map[string]int{}
	for i := range sec.Objects {
		o := &sec.Objects[i]
		if strings.HasPrefix(o.Type(), "ASSOC") {
			d.assoc = true
		}
		if h := o.Handle(); h != "" {
			byHandle[h] = i
		}
		if o.Type() == "DICTIONARY" && s.rootH == "" && (o.Str(330, "") == "0" || o.Str(330, "") == "") {
			s.rootH = o.Handle()
		}
	}
	if s.rootH == "" {
		return
	}
	root := &sec.Objects[byHandle[s.rootH]]
	for i := 0; i+1 < len(root.Pairs); i++ {
		if root.Pairs[i].Code == 3 && root.Pairs[i].Value == conDictName && root.Pairs[i+1].Code == 350 {
			s.dictH = root.Pairs[i+1].Value
		}
	}
	if s.dictH == "" {
		return
	}
	di, ok := byHandle[s.dictH]
	if !ok || sec.Objects[di].Type() != "DICTIONARY" {
		// The name is taken by something that is not our dictionary: leave it alone and hold no constraints.
		s.dictH, s.rootH = "", ""
		return
	}
	dict := &sec.Objects[di]
	for i := 0; i+1 < len(dict.Pairs) && len(s.recs) < solve.MaxConstraints; i++ {
		if dict.Pairs[i].Code != 3 || dict.Pairs[i+1].Code != 350 {
			continue
		}
		xi, ok := byHandle[dict.Pairs[i+1].Value]
		if !ok || sec.Objects[xi].Type() != "XRECORD" {
			continue
		}
		s.recs = append(s.recs, parseConRec(&sec.Objects[xi]))
	}
}

func (d *Drawing) consDirty() bool { return d.cons != d.consOrig }

// objectsConstraints writes the constraints an edit changed: the XRECORDs (changed replaced, deleted
// dropped, new at the end), the entries of the dictionary and the dictionary itself, which a file that had
// none gets, with its entry in the root dictionary.
func (d *Drawing) objectsConstraints(in []dxf.Object) []dxf.Object {
	s := d.cons
	cur := map[string]*conRec{}
	for _, r := range s.recs {
		cur[r.handle] = r
	}
	out := make([]dxf.Object, 0, len(in)+len(s.recs)+2)
	placed := map[string]bool{}
	for i := range in {
		o := in[i]
		switch o.Type() {
		case "XRECORD":
			h := o.Handle()
			if s.deleted[h] {
				continue
			}
			if r := cur[h]; r != nil {
				o = r.obj
				placed[h] = true
			}
		case "DICTIONARY":
			switch {
			case s.dictH != "" && !s.dictNew && o.Handle() == s.dictH:
				o = conDict(o, s)
			case s.dictNew && o.Handle() == s.rootH:
				c := o.Clone()
				at := len(c.Pairs)
				for j, p := range c.Pairs {
					if p.Code >= 1000 || p.Code == 102 {
						at = j
						break
					}
				}
				insertPair(&c, at, pairsOf(350, s.dictH))
				insertPair(&c, at, pairsOf(3, conDictName))
				o = c
			}
		}
		out = append(out, o)
	}
	for _, r := range s.recs {
		if !placed[r.handle] {
			out = append(out, r.obj)
		}
	}
	if s.dictNew {
		ps := []dxf.Pair{pairsOf(0, "DICTIONARY"), pairsOf(5, s.dictH), pairsOf(330, s.rootH), pairsOf(100, "AcDbDictionary"), pairsOf(281, "1")}
		for _, r := range s.recs {
			ps = append(ps, pairsOf(3, r.handle), pairsOf(350, r.handle))
		}
		out = append(out, dxf.Object{Pairs: ps})
	}
	return out
}

func conDict(o dxf.Object, s *conSet) dxf.Object {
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
			seen[h] = true
			ps = append(ps, p, n.Pairs[i])
			continue
		}
		ps = append(ps, p)
	}
	at := len(ps)
	for i, p := range ps {
		if p.Code >= 1000 || p.Code == 102 {
			at = i
			break
		}
	}
	var add []dxf.Pair
	for _, r := range s.recs {
		if !seen[r.handle] {
			add = append(add, pairsOf(3, r.handle), pairsOf(350, r.handle))
		}
	}
	n.Pairs = slices.Insert(ps, at, add...)
	return n
}

// ---- the geometry as unknowns ----

type conProblem struct {
	d      *Drawing
	x      []float64
	base   map[string]int
	ents   map[string]*ent
	order  []string // handles in the order of allocation
	cons   []solve.Constraint
	owner  []string          // the constraint record of each solve constraint
	note   map[string]string // record id -> state it cannot be solved in (orphan, unsupported)
	locked map[string]bool
	orig   []float64 // the geometry as the drawing has it
}

func (p *conProblem) alloc(h string) (*ent, int, string) {
	e := p.ents[h]
	if e == nil {
		e = p.d.ents[h]
		if e == nil {
			return nil, 0, StateOrphan
		}
		if e.paper {
			return nil, 0, StateUnsupported
		}
	}
	if b, ok := p.base[h]; ok {
		return e, b, ""
	}
	var vals []float64
	switch e.kind {
	case kLine:
		g := e.geo()
		vals = []float64{g[0], g[1], g[2], g[3]}
	case kCircle:
		g := e.geo()
		vals = []float64{g[0], g[1], g[2]}
	case kArc:
		g := e.geo()
		vals = []float64{g[0], g[1], g[2], g[3], g[4]}
	case kPoint:
		g := e.geo()
		vals = []float64{g[0], g[1]}
	case kLWPoly:
		vs := e.vertices()
		if len(vs) > maxPolyConstrain || len(vs) == 0 {
			return nil, 0, StateUnsupported
		}
		for _, v := range vs {
			vals = append(vals, v.P.X, v.P.Y)
		}
	default:
		return nil, 0, StateUnsupported
	}
	if e.kind != kLine && e.kind != kPoint && normalClass(e.obj) != ocsWorld {
		return nil, 0, StateUnsupported
	}
	for _, v := range vals {
		if !finiteAll(v) {
			return nil, 0, StateUnsupported
		}
	}
	b := len(p.x)
	p.x = append(p.x, vals...)
	p.orig = append(p.orig, vals...)
	p.base[h] = b
	p.ents[h] = e
	p.order = append(p.order, h)
	if p.d.lockedLayer(e.layer) {
		p.locked[h] = true
	}
	return e, b, ""
}

func (p *conProblem) size(h string) int {
	e := p.ents[h]
	switch e.kind {
	case kLine:
		return 4
	case kCircle:
		return 3
	case kArc:
		return 5
	case kPoint:
		return 2
	}
	return 2 * len(e.vertices())
}

// point resolves a reference to the two unknowns of a point.
func (p *conProblem) point(r ConstraintRef) ([]int, string) {
	e, b, why := p.alloc(r.ID)
	if why != "" {
		return nil, why
	}
	switch e.kind {
	case kLine:
		switch r.Part {
		case partStart:
			return []int{b, b + 1}, ""
		case partEnd:
			return []int{b + 2, b + 3}, ""
		}
	case kCircle, kArc:
		if r.Part == partCenter {
			return []int{b, b + 1}, ""
		}
	case kPoint:
		return []int{b, b + 1}, ""
	case kLWPoly:
		if r.Part == partVertex && r.Index >= 0 && r.Index < len(e.vertices()) {
			return []int{b + 2*r.Index, b + 2*r.Index + 1}, ""
		}
	}
	return nil, StateUnsupported
}

// line resolves a reference to the four unknowns of a straight segment: a line or a segment of a polyline.
func (p *conProblem) line(r ConstraintRef) ([]int, string) {
	e, b, why := p.alloc(r.ID)
	if why != "" {
		return nil, why
	}
	switch e.kind {
	case kLine:
		if r.Part == partWhole {
			return []int{b, b + 1, b + 2, b + 3}, ""
		}
	case kLWPoly:
		vs := e.vertices()
		n := len(vs)
		if r.Part == partSeg && r.Index >= 0 && r.Index < n && (r.Index+1 < n || isClosed(e.obj)) && n > 1 && vs[r.Index].Bulge == 0 {
			j := (r.Index + 1) % n
			return []int{b + 2*r.Index, b + 2*r.Index + 1, b + 2*j, b + 2*j + 1}, ""
		}
	}
	return nil, StateUnsupported
}

// circle resolves a reference to the three unknowns of a circle or an arc (centre x y, radius).
func (p *conProblem) circle(r ConstraintRef) ([]int, string) {
	e, b, why := p.alloc(r.ID)
	if why != "" {
		return nil, why
	}
	if (e.kind == kCircle || e.kind == kArc) && r.Part == partWhole {
		return []int{b, b + 1, b + 2}, ""
	}
	return nil, StateUnsupported
}

func cat(parts ...[]int) []int {
	var out []int
	for _, x := range parts {
		out = append(out, x...)
	}
	return out
}

// translate turns a record into solve constraints (appended to p.cons with the owner) or a reason it cannot
// be: orphan or unsupported. A reference dimension and a record with a bad format are skipped.
func (p *conProblem) translate(r *conRec) string {
	if r.bad != "" {
		return StateUnsupported
	}
	if r.reference {
		return StateReference
	}
	n := len(r.refs)
	add := func(k solve.Kind, ps []int, v float64) {
		p.cons = append(p.cons, solve.Constraint{Kind: k, P: ps, V: v})
		p.owner = append(p.owner, r.handle)
	}
	need := func(want int) bool { return n == want }
	switch r.typ {
	case CTCoincident, CTConcentric:
		if !need(2) {
			return StateUnsupported
		}
		var pts [2][]int
		for i := range pts {
			var w string
			if r.typ == CTConcentric {
				var c []int
				if c, w = p.circle(r.refs[i]); w == "" {
					pts[i] = c[:2]
				}
			} else {
				pts[i], w = p.point(r.refs[i])
			}
			if w != "" {
				return w
			}
		}
		add(solve.Coincident, cat(pts[0], pts[1]), 0)
	case CTHorizontal, CTVertical:
		k := solve.Horizontal
		if r.typ == CTVertical {
			k = solve.Vertical
		}
		switch n {
		case 1:
			l, w := p.line(r.refs[0])
			if w != "" {
				return w
			}
			add(k, l, 0)
		case 2:
			a, w1 := p.point(r.refs[0])
			b, w2 := p.point(r.refs[1])
			if w1 != "" || w2 != "" {
				return orphanFirst(w1, w2)
			}
			add(k, cat(a, b), 0)
		default:
			return StateUnsupported
		}
	case CTParallel, CTPerpendicular:
		if !need(2) {
			return StateUnsupported
		}
		a, w1 := p.line(r.refs[0])
		b, w2 := p.line(r.refs[1])
		if w1 != "" || w2 != "" {
			return orphanFirst(w1, w2)
		}
		k := solve.Parallel
		if r.typ == CTPerpendicular {
			k = solve.Perpendicular
		}
		add(k, cat(a, b), 0)
	case CTTangent:
		if !need(2) {
			return StateUnsupported
		}
		if l, w := p.line(r.refs[0]); w == "" {
			c, w2 := p.circle(r.refs[1])
			if w2 != "" {
				return w2
			}
			add(solve.TangentLineCircle, cat(l, c), 0)
			break
		} else if w == StateOrphan {
			return w
		}
		if l, w := p.line(r.refs[1]); w == "" {
			c, w2 := p.circle(r.refs[0])
			if w2 != "" {
				return w2
			}
			add(solve.TangentLineCircle, cat(l, c), 0)
			break
		}
		a, w1 := p.circle(r.refs[0])
		b, w2 := p.circle(r.refs[1])
		if w1 != "" || w2 != "" {
			return orphanFirst(w1, w2)
		}
		mode := 1.0
		if r.internal {
			mode = -1
		}
		add(solve.TangentCircles, cat(a, b), mode)
	case CTEqual:
		if !need(2) {
			return StateUnsupported
		}
		if a, w := p.line(r.refs[0]); w == "" {
			b, w2 := p.line(r.refs[1])
			if w2 != "" {
				return w2
			}
			add(solve.EqualLength, cat(a, b), 0)
			break
		} else if w == StateOrphan {
			return w
		}
		a, w1 := p.circle(r.refs[0])
		b, w2 := p.circle(r.refs[1])
		if w1 != "" || w2 != "" {
			return orphanFirst(w1, w2)
		}
		add(solve.Diff, []int{a[2], b[2]}, 0)
	case CTFix:
		if !need(1) {
			return StateUnsupported
		}
		var idx []int
		if pt, w := p.point(r.refs[0]); w == "" {
			idx = pt
		} else if w == StateOrphan {
			return w
		} else {
			e, b, w := p.alloc(r.refs[0].ID)
			if w != "" || r.refs[0].Part != partWhole {
				return StateUnsupported
			}
			n := p.size(r.refs[0].ID)
			if e.kind == kArc {
				n = 3
			}
			for i := 0; i < n; i++ {
				idx = append(idx, b+i)
			}
		}
		if len(r.pins) == 0 && r.fresh { // a new constraint holds the entity where it is
			for _, ix := range idx {
				r.pins = append(r.pins, p.x[ix])
			}
		}
		if len(r.pins) != len(idx) {
			return StateUnsupported
		}
		for i, ix := range idx {
			add(solve.Value, []int{ix}, r.pins[i])
		}
	case CTDistance:
		var ps []int
		switch n {
		case 1:
			l, w := p.line(r.refs[0])
			if w != "" {
				return w
			}
			ps = l
		case 2:
			a, w1 := p.point(r.refs[0])
			b, w2 := p.point(r.refs[1])
			if w1 != "" || w2 != "" {
				return orphanFirst(w1, w2)
			}
			ps = cat(a, b)
		default:
			return StateUnsupported
		}
		if !r.hasValue || r.value <= 0 {
			return StateUnsupported
		}
		add(solve.Distance, ps, r.value)
	case CTRadius:
		if !need(1) || !r.hasValue || r.value <= 0 {
			return StateUnsupported
		}
		c, w := p.circle(r.refs[0])
		if w != "" {
			return w
		}
		add(solve.Value, []int{c[2]}, r.value)
	case CTAngle:
		if !need(2) || !r.hasValue {
			return StateUnsupported
		}
		a, w1 := p.line(r.refs[0])
		b, w2 := p.line(r.refs[1])
		if w1 != "" || w2 != "" {
			return orphanFirst(w1, w2)
		}
		add(solve.Angle, cat(a, b), geom.Rad(r.value))
	default:
		return StateUnsupported
	}
	return ""
}

func orphanFirst(a, b string) string {
	if a == StateOrphan || b == StateOrphan {
		return StateOrphan
	}
	if a != "" {
		return a
	}
	return b
}

// buildProblem allocates the unknowns of the entities the records name and translates the records.
// maxSolveCons bounds the equations a problem is built from (a fix of a long polyline is one per number).
var maxSolveCons = 100_000

func (d *Drawing) buildProblem(recs []*conRec) *conProblem {
	p := &conProblem{d: d, base: map[string]int{}, ents: map[string]*ent{}, note: map[string]string{}, locked: map[string]bool{}}
	for _, r := range recs {
		if len(p.cons) > maxSolveCons {
			p.note[r.handle] = StateOverLimit
			continue
		}
		mark := len(p.cons)
		if why := p.translate(r); why != "" {
			p.cons, p.owner = p.cons[:mark], p.owner[:mark]
			p.note[r.handle] = why
		}
	}
	return p
}

// ---- reporting ----

func (d *Drawing) measure(r *conRec, p *conProblem) (float64, bool) {
	switch r.typ {
	case CTDistance:
		switch len(r.refs) {
		case 1:
			ix, w := p.line(r.refs[0])
			if w != "" {
				return 0, false
			}
			return math.Hypot(p.x[ix[2]]-p.x[ix[0]], p.x[ix[3]]-p.x[ix[1]]), true
		case 2:
			ia, w1 := p.point(r.refs[0])
			ib, w2 := p.point(r.refs[1])
			if w1 != "" || w2 != "" {
				return 0, false
			}
			return math.Hypot(p.x[ia[0]]-p.x[ib[0]], p.x[ia[1]]-p.x[ib[1]]), true
		}
	case CTRadius:
		if len(r.refs) == 1 {
			ix, w := p.circle(r.refs[0])
			if w != "" {
				return 0, false
			}
			return p.x[ix[2]], true
		}
	case CTAngle:
		if len(r.refs) == 2 {
			ia, w1 := p.line(r.refs[0])
			ib, w2 := p.line(r.refs[1])
			if w1 != "" || w2 != "" {
				return 0, false
			}
			x := p.x
			ax, ay := x[ia[2]]-x[ia[0]], x[ia[3]]-x[ia[1]]
			bx, by := x[ib[2]]-x[ib[0]], x[ib[3]]-x[ib[1]]
			a := geom.Deg(math.Atan2(ax*by-ay*bx, ax*bx+ay*by))
			if a < 0 {
				a += 360
			}
			return a, true
		}
	}
	return 0, false
}

func statusName(s solve.Status) string {
	return [...]string{"under", "full", "over", "conflict", "unsolved"}[s]
}

// Constraints reports the constraints, their state and the components with their degrees of freedom.
func (d *Drawing) Constraints() (ConstraintsResult, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return ConstraintsResult{}, ErrClosed
	}
	return d.constraintsReport(), nil
}

func (d *Drawing) constraintsReport() ConstraintsResult {
	res := ConstraintsResult{Constraints: []ConstraintInfo{}, Components: []ConstraintComponent{}}
	recs := d.cons.recs
	p := d.buildProblem(recs)
	for _, h := range p.order { // a locked layer holds its entities
		if p.locked[h] {
			b := p.base[h]
			for i := 0; i < p.size(h); i++ {
				p.cons = append(p.cons, solve.Constraint{Kind: solve.Value, P: []int{b + i}, V: p.x[b+i]})
				p.owner = append(p.owner, "")
			}
		}
	}
	sr := solve.Solve(p.x, p.cons)
	state := map[string]string{}
	for _, c := range sr.Components {
		cc := ConstraintComponent{Entities: []string{}, Constraints: []string{}, DOF: c.DOF, Status: statusName(c.Status)}
		seen := map[string]bool{}
		for _, ci := range c.Cons {
			o := p.owner[ci]
			if o != "" && !seen[o] {
				seen[o] = true
				cc.Constraints = append(cc.Constraints, o)
				if state[o] == "" {
					state[o] = StateOK
				}
			}
		}
		for _, ci := range c.Redundant {
			if o := p.owner[ci]; o != "" {
				cc.Redundant = append(cc.Redundant, o)
				if state[o] != StateConflict {
					state[o] = StateRedundant
				}
			}
		}
		for _, ci := range c.Conflicting {
			if o := p.owner[ci]; o != "" {
				cc.Conflicting = append(cc.Conflicting, o)
				state[o] = StateConflict
			}
		}
		cc.Entities = d.componentEntities(p, c)
		sort.Strings(cc.Constraints)
		res.Components = append(res.Components, cc)
	}
	for i, r := range recs {
		ci := ConstraintInfo{ID: r.handle, Type: r.typ, Refs: append([]ConstraintRef{}, r.refs...), Reference: r.reference, State: StateOK}
		if r.bad != "" {
			ci.State, ci.Reason = StateUnsupported, r.bad
		} else if w, ok := p.note[r.handle]; ok {
			ci.State = w
		} else if s := state[r.handle]; s != "" {
			ci.State = s
		}
		if i >= solve.MaxConstraints {
			ci.State = StateOverLimit
		}
		if r.hasValue && !r.reference {
			v := r.value
			ci.Value = &v
		} else if r.reference {
			if v, ok := d.measure(r, p); ok {
				ci.Value = &v
			}
		}
		res.Constraints = append(res.Constraints, ci)
	}
	sort.Slice(res.Components, func(i, j int) bool { return res.Components[i].Constraints[0] < res.Components[j].Constraints[0] })
	return res
}

func (d *Drawing) componentEntities(p *conProblem, c solve.Component) []string {
	in := map[int]bool{}
	for _, ix := range c.Params {
		in[ix] = true
	}
	var out []string
	for _, h := range p.order {
		if b := p.base[h]; in[b] || (p.size(h) > 1 && in[b+1]) || in[b+p.size(h)-1] {
			out = append(out, h)
		}
	}
	if out == nil {
		out = []string{}
	}
	sort.Strings(out)
	return out
}

var _ = fmt.Sprintf
