package cad

import (
	"math"
	"sort"

	"clarae/apps/desktop/internal/office/cad/dxf"
	"clarae/apps/desktop/internal/office/cad/geom"
)

// patLine is one family of parallel lines of a hatch pattern, as DXF stores it (angle, scale and
// the offsets already applied).
type patLine struct {
	angle  float64 // radians
	base   geom.Pt
	dx, dy float64   // offset between successive lines: along the line, and across it
	dashes []float64 // strokes (positive), gaps (negative) and dots (0) along the line; nil: continuous
}

type pairReader struct {
	p []dxf.Pair
	i int
}

// next finds the next pair with the code, consuming up to it.
func (r *pairReader) next(code int) (string, bool) {
	for j := r.i; j < len(r.p); j++ {
		if r.p[j].Code == code {
			r.i = j + 1
			return r.p[j].Value, true
		}
	}
	return "", false
}

func (r *pairReader) f(code int) float64 {
	v, _ := r.next(code)
	return dxf.ParseFloat(v, 0)
}

func (r *pairReader) n(code int) int {
	v, _ := r.next(code)
	return dxf.ParseInt(v, 0)
}

// hatchRings reads the boundary paths of a HATCH as polygons. tol is the sagitta of the arcs.
func hatchRings(o *dxf.Object, tol float64) [][]geom.Pt {
	r := &pairReader{p: o.Pairs}
	if _, ok := r.next(91); !ok {
		return nil
	}
	r.i-- // re-read the 91
	npaths := r.n(91)
	if npaths < 0 || npaths > 10000 {
		return nil
	}
	var rings [][]geom.Pt
	for k := 0; k < npaths && r.i < len(r.p); k++ {
		flags := r.n(92)
		var ring []geom.Pt
		if flags&2 != 0 {
			hasBulge := r.n(72) != 0
			closed := r.n(73) != 0
			nv := r.n(93)
			if nv < 0 || nv > len(o.Pairs) {
				return rings
			}
			vs := make([]geom.Vertex, 0, nv)
			for j := 0; j < nv; j++ {
				x := r.f(10)
				y := r.f(20)
				b := 0.0
				if hasBulge {
					b = r.peekBulge()
				}
				vs = append(vs, geom.Vertex{P: geom.Pt{X: x, Y: y}, Bulge: b})
			}
			ring = tessChain(vs, closed, tol)
		} else {
			ne := r.n(93)
			if ne < 0 || ne > len(o.Pairs) {
				return rings
			}
			for j := 0; j < ne; j++ {
				for _, p := range edgePoints(r, tol) {
					if n := len(ring); n > 0 && ring[n-1] == p {
						continue // consecutive edges share their end point
					}
					ring = append(ring, p)
				}
			}
		}
		if n := len(ring); n > 2 && ring[0] == ring[n-1] {
			ring = ring[:n-1] // a closed loop: the first point is not repeated
		}
		if len(ring) >= 2 {
			rings = append(rings, ring)
		}
		if c, ok := r.peekCode(97); ok && c >= 0 {
			// source boundary objects: skip the count and its handles
			r.n(97)
		}
	}
	return rings
}

// peekBulge reads a 42 that directly follows the pair just read, if there is one.
func (r *pairReader) peekBulge() float64 {
	if r.i < len(r.p) && r.p[r.i].Code == 42 {
		v := dxf.ParseFloat(r.p[r.i].Value, 0)
		r.i++
		return v
	}
	return 0
}

func (r *pairReader) peekCode(code int) (int, bool) {
	if r.i < len(r.p) && r.p[r.i].Code == code {
		return dxf.ParseInt(r.p[r.i].Value, 0), true
	}
	return 0, false
}

func edgePoints(r *pairReader, tol float64) []geom.Pt {
	switch r.n(72) {
	case 1:
		a := geom.Pt{X: r.f(10), Y: r.f(20)}
		b := geom.Pt{X: r.f(11), Y: r.f(21)}
		return []geom.Pt{a, b}
	case 2:
		c := geom.Pt{X: r.f(10), Y: r.f(20)}
		rad := r.f(40)
		a0, a1 := geom.Rad(r.f(50)), geom.Rad(r.f(51))
		ccw := r.n(73) != 0
		arc := geom.Arc{C: c, R: rad, A0: a0, A1: a1}
		if !ccw {
			arc = geom.Arc{C: c, R: rad, A0: a1, A1: a0}
		}
		if !(rad > 0) {
			return nil
		}
		pts := arc.Tessellate(tol)
		if !ccw {
			reverse(pts)
		}
		return pts
	case 3:
		e := geom.Ellipse{C: geom.Pt{X: r.f(10), Y: r.f(20)}, Major: geom.Pt{X: r.f(11), Y: r.f(21)}}
		e.Ratio = r.f(40)
		t0, t1 := geom.Rad(r.f(50)), geom.Rad(r.f(51))
		ccw := r.n(73) != 0
		e.T0, e.T1 = t0, t1
		if !ccw {
			e.T0, e.T1 = t1, t0
		}
		if !(e.Ratio > 0) {
			return nil
		}
		pts := e.Tessellate(tol)
		if !ccw {
			reverse(pts)
		}
		return pts
	case 4:
		deg := r.n(94)
		rational := r.n(73) != 0
		r.n(74)
		nk := r.n(95)
		nc := r.n(96)
		if nk < 0 || nc < 0 || nk > len(r.p) || nc > len(r.p) {
			return nil
		}
		s := &geom.Spline{Degree: deg}
		for i := 0; i < nk; i++ {
			s.Knots = append(s.Knots, r.f(40))
		}
		for i := 0; i < nc; i++ {
			x, y := r.f(10), r.f(20)
			s.Ctrl = append(s.Ctrl, geom.Pt{X: x, Y: y})
			if rational {
				w := 1.0
				if r.i < len(r.p) && r.p[r.i].Code == 42 {
					w = dxf.ParseFloat(r.p[r.i].Value, 1)
					r.i++
				}
				s.Weights = append(s.Weights, w)
			}
		}
		if !s.Valid() {
			return s.Ctrl
		}
		return s.Tessellate(32)
	}
	return nil
}

func reverse(p []geom.Pt) {
	for i, j := 0, len(p)-1; i < j; i, j = i+1, j-1 {
		p[i], p[j] = p[j], p[i]
	}
}

// tessChain turns vertices with bulges into points.
func tessChain(vs []geom.Vertex, closed bool, tol float64) []geom.Pt {
	n := len(vs)
	out := make([]geom.Pt, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, vs[i].P)
		if i+1 < n || closed {
			if arc, cw, ok := geom.BulgeArc(vs[i].P, vs[(i+1)%n].P, vs[i].Bulge); ok {
				pts := arc.Tessellate(tol)
				if cw {
					reverse(pts)
				}
				if len(pts) > 2 {
					out = append(out, pts[1:len(pts)-1]...)
				}
			}
		}
	}
	return out
}

// hatchPattern reads the pattern lines of a HATCH and whether it is a solid fill.
func hatchPattern(o *dxf.Object) (lines []patLine, solid bool) {
	if o.Int(70, 0) == 1 {
		return nil, true
	}
	r := &pairReader{p: o.Pairs}
	if _, ok := r.next(78); !ok {
		return nil, false
	}
	r.i--
	n := r.n(78)
	if n < 0 || n > 1000 {
		return nil, false
	}
	for i := 0; i < n; i++ {
		var pl patLine
		pl.angle = geom.Rad(r.f(53))
		pl.base = geom.Pt{X: r.f(43), Y: r.f(44)}
		// 45/46 are the offset vector in the world: bring it into the frame of the line (along it, across it)
		ox, oy := r.f(45), r.f(46)
		c, s := math.Cos(-pl.angle), math.Sin(-pl.angle)
		pl.dx, pl.dy = c*ox-s*oy, s*ox+c*oy
		nd := r.n(79)
		for j := 0; j < nd && j < 100; j++ {
			pl.dashes = append(pl.dashes, r.f(49))
		}
		lines = append(lines, pl)
	}
	return lines, false
}

// patternSegments generates the segments of the pattern lines inside the rings (even-odd). ok is
// false when the work would be too large; the caller then fills solid.
func patternSegments(rings [][]geom.Pt, lines []patLine, minSpacing float64) (segs []geom.Pt, ok bool) {
	box := geom.EmptyBox()
	edges := 0
	for _, r := range rings {
		for _, p := range r {
			box.Add(p)
		}
		edges += len(r)
	}
	if !box.Finite() {
		return nil, true
	}
	work := 0
	dashBudget := maxDashSegments
	for _, pl := range lines {
		if math.Abs(pl.dy) < minSpacing {
			return nil, false
		}
		u := geom.Pt{X: math.Cos(pl.angle), Y: math.Sin(pl.angle)}
		nv := geom.Pt{X: -u.Y, Y: u.X}
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, c := range box.Corners() {
			v := c.Dot(nv)
			lo, hi = math.Min(lo, v), math.Max(hi, v)
		}
		p0 := pl.base.Dot(nv)
		k0, k1 := (lo-p0)/pl.dy, (hi-p0)/pl.dy
		if k0 > k1 {
			k0, k1 = k1, k0
		}
		kmin, kmax := int(math.Ceil(k0)), int(math.Floor(k1))
		cnt := kmax - kmin + 1
		if cnt > 2000 {
			return nil, false
		}
		// a dashed line whose dashes are too small to see is drawn continuous
		period := 0.0
		for _, v := range pl.dashes {
			period += math.Abs(v)
		}
		if period < minSpacing || len(pl.dashes) == 0 {
			period = 0
		}
		work += cnt * edges
		if work > 4_000_000 {
			return nil, false
		}
		for k := kmin; k <= kmax; k++ {
			o := pl.base.Add(u.Mul(pl.dx * float64(k))).Add(nv.Mul(pl.dy * float64(k)))
			var ts []float64
			for _, ring := range rings {
				for i, j := 0, len(ring)-1; i < len(ring); j, i = i, i+1 {
					a, b := ring[j], ring[i]
					e := b.Sub(a)
					den := u.Cross(e)
					if math.Abs(den) < 1e-12 {
						continue
					}
					w := a.Sub(o)
					t := w.Cross(e) / den
					s := w.Cross(u) / den
					if s >= 0 && s < 1 {
						ts = append(ts, t)
					}
				}
			}
			sort.Float64s(ts)
			for i := 0; i+1 < len(ts); i += 2 {
				if period > 0 {
					var more bool
					if segs, more = dashSegment(segs, o, u, ts[i], ts[i+1], pl.dashes, period, &dashBudget); !more {
						return nil, false
					}
					continue
				}
				segs = append(segs, o.Add(u.Mul(ts[i])), o.Add(u.Mul(ts[i+1])))
			}
		}
	}
	return segs, true
}

// maxDashSegments caps the strokes of the dashed lines of one hatch.
const maxDashSegments = 400_000

// dashSegment adds to segs the strokes of the dash pattern that fall on the part [ta, tb] of the line
// that goes through o along u; the pattern starts at o. It returns false when the budget is spent.
func dashSegment(segs []geom.Pt, o, u geom.Pt, ta, tb float64, dashes []float64, period float64, budget *int) ([]geom.Pt, bool) {
	if tb <= ta {
		return segs, true
	}
	if (tb-ta)/period > float64(*budget) {
		return segs, false
	}
	pos := math.Floor(ta/period) * period
	dot := period * 0.01
	for pos < tb {
		for _, e := range dashes {
			l := math.Abs(e)
			if e >= 0 {
				a, b := pos, pos+e
				if e == 0 {
					b = pos + dot
				}
				if b > ta && a < tb {
					a, b = math.Max(a, ta), math.Min(b, tb)
					if b > a {
						if *budget--; *budget < 0 {
							return segs, false
						}
						segs = append(segs, o.Add(u.Mul(a)), o.Add(u.Mul(b)))
					}
				}
			}
			pos += l
			if pos >= tb {
				break
			}
		}
	}
	return segs, true
}
