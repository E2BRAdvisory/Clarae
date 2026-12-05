package cad

import (
	"math"
	"sort"

	"clarae/apps/desktop/internal/office/cad/geom"
)

// Construction lines (XLINE: infinite in both directions, RAY: from a point to infinity) have no
// bounding box. They are kept out of the R-tree (so the extents of the drawing ignore them, as
// every CAD program does) in the set Drawing.inf, and they are drawn, picked and snapped as the
// part of them inside the box of the query.

// snapReach is how far a construction line is followed by the snaps and by the trim and extend
// edges: long enough to cross any drawing, short enough for a point on it to keep its precision.
const snapReach = 1e7

// clipInfinite clips the line through base with direction dir (the point base+dir; a ray starts at
// base) to the view, after mapping both by xf. ok is false when nothing of it is inside.
func clipInfinite(base, dir geom.Pt, ray bool, xf geom.Affine, view geom.BBox) (geom.Pt, geom.Pt, bool) {
	if !view.Finite() || (view.Width() == 0 && view.Height() == 0) {
		return geom.Pt{}, geom.Pt{}, false
	}
	b := xf.Apply(base)
	v := xf.ApplyVec(dir).Unit()
	if v == (geom.Pt{}) {
		return geom.Pt{}, geom.Pt{}, false
	}
	t0, t1 := math.Inf(-1), math.Inf(1)
	if ray {
		t0 = 0
	}
	clip := func(p, q, lo, hi float64) bool { // p + t*q within [lo, hi]
		if math.Abs(q) < 1e-15 {
			return p >= lo && p <= hi
		}
		a, c := (lo-p)/q, (hi-p)/q
		if a > c {
			a, c = c, a
		}
		t0, t1 = math.Max(t0, a), math.Min(t1, c)
		return t0 <= t1
	}
	if !clip(b.X, v.X, view.MinX, view.MaxX) || !clip(b.Y, v.Y, view.MinY, view.MaxY) {
		return geom.Pt{}, geom.Pt{}, false
	}
	return b.Add(v.Mul(t0)), b.Add(v.Mul(t1)), true
}

// infTouches reports whether the construction line touches the box.
func (d *Drawing) infTouches(e *ent, box geom.BBox) bool {
	_, _, ok := clipInfinite(pt(e.obj, 10, 20), pt(e.obj, 11, 21), e.kind == kRay, geom.Identity, box)
	return ok
}

// touchesView reports whether the entity is in the box (a construction line: if any of it is).
func (d *Drawing) touchesView(e *ent, box geom.BBox) bool {
	if e.infinite() {
		return d.infTouches(e, box)
	}
	return e.bbox.Intersects(box)
}

// withInfinite adds to the rids found in the R-tree those of the construction lines that touch the
// box, keeping the draw order.
func (d *Drawing) withInfinite(rids []int, box geom.BBox) []int {
	if len(d.inf) == 0 {
		return rids
	}
	n := len(rids)
	for rid := range d.inf {
		if rid < len(d.byRid) && d.byRid[rid] != nil && d.infTouches(d.byRid[rid], box) {
			rids = append(rids, rid)
		}
	}
	if len(rids) != n {
		sort.Ints(rids)
	}
	return rids
}

// infiniteCurve is the part of a construction line the snaps and the boundaries use: a segment of
// snapReach on each side (on one for a ray).
func infiniteCurve(e *ent) (geom.Curve, bool) {
	base, dir := pt(e.obj, 10, 20), pt(e.obj, 11, 21).Unit()
	if dir == (geom.Pt{}) {
		return geom.Curve{}, false
	}
	a := base
	if e.kind == kXLine {
		a = base.Sub(dir.Mul(snapReach))
	}
	return geom.SegCurve(a, base.Add(dir.Mul(snapReach))), true
}
