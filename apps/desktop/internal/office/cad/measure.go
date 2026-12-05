package cad

import (
	"fmt"
	"math"
	"sort"

	"clarae/apps/desktop/internal/office/cad/dxf"
	"clarae/apps/desktop/internal/office/cad/geom"
)

const maxMeasureIDs = 1000

// Measure answers the inquiry commands: distance between two points, area and perimeter of a polygon
// or of closed entities, the properties of entities, the coordinates of a point.
func (d *Drawing) Measure(req MeasureRequest) (MeasureResult, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return MeasureResult{}, ErrClosed
	}
	if !finiteAll(req.Pts...) || len(req.Pts) > 2_000_000 {
		return MeasureResult{}, fmt.Errorf("invalid: coordinates")
	}
	if len(req.IDs) > maxMeasureIDs {
		req.IDs = req.IDs[:maxMeasureIDs]
	}
	res := MeasureResult{Kind: req.Kind}
	switch req.Kind {
	case MeasureID:
		if len(req.Pts) < 2 {
			return res, fmt.Errorf("invalid: id needs a point")
		}
		res.X, res.Y = req.Pts[0], req.Pts[1]
	case MeasureDist:
		if len(req.Pts) < 4 {
			return res, fmt.Errorf("invalid: dist needs two points")
		}
		dx, dy := req.Pts[2]-req.Pts[0], req.Pts[3]-req.Pts[1]
		res.DX, res.DY = dx, dy
		res.Distance = math.Hypot(dx, dy)
		res.Angle = mod360(geom.Deg(math.Atan2(dy, dx)))
	case MeasureArea:
		if len(req.Pts) >= 6 {
			vs := make([]geom.Vertex, len(req.Pts)/2)
			for i := range vs {
				vs[i].P = geom.Pt{X: req.Pts[2*i], Y: req.Pts[2*i+1]}
			}
			res.Area, res.Perimeter = geom.AreaPerimeter(vs, true)
			return res, nil
		}
		if len(req.IDs) == 0 {
			return res, fmt.Errorf("invalid: area needs three points or entities")
		}
		for _, id := range req.IDs {
			e := d.ents[id]
			if e == nil {
				res.Skipped = append(res.Skipped, id)
				continue
			}
			a, p, ok := entArea(e)
			if !ok {
				res.Skipped = append(res.Skipped, id)
				continue
			}
			res.Area += a
			res.Perimeter += p
		}
	case MeasureList:
		for _, id := range req.IDs {
			e := d.ents[id]
			if e == nil {
				res.Skipped = append(res.Skipped, id)
				continue
			}
			res.Items = append(res.Items, d.listEntity(e))
		}
		if res.Items == nil {
			res.Items = []MeasureItem{}
		}
	default:
		return res, fmt.Errorf("invalid: unknown measurement %q", req.Kind)
	}
	return res, nil
}

// entArea is the area and the perimeter of a closed entity.
func entArea(e *ent) (area, per float64, ok bool) {
	o := e.obj
	switch e.kind {
	case kCircle:
		r := o.Float(40, 0)
		return math.Pi * r * r, 2 * math.Pi * r, r > 0
	case kLWPoly, kPoly2D:
		if !isClosed(o) {
			return 0, 0, false
		}
		a, p := geom.AreaPerimeter(e.wcsVertices(), true)
		return a, p, true
	case kEllipse:
		el, good := worldEllipse(e)
		if !good || el.Sweep() < 2*math.Pi-1e-9 {
			return 0, 0, false
		}
		a, b := el.Major.Len(), el.Major.Len()*el.Ratio
		return math.Pi * a * b, ellipsePerimeter(a, b), true
	}
	return 0, 0, false
}

// ellipsePerimeter is Ramanujan's second approximation.
func ellipsePerimeter(a, b float64) float64 {
	h := (a - b) * (a - b) / ((a + b) * (a + b))
	return math.Pi * (a + b) * (1 + 3*h/(10+math.Sqrt(4-3*h)))
}

func polylineLength(pts []geom.Pt) float64 {
	var l float64
	for i := 0; i+1 < len(pts); i++ {
		l += pts[i].Dist(pts[i+1])
	}
	return l
}

func (d *Drawing) listEntity(e *ent) MeasureItem {
	o := e.obj
	it := MeasureItem{ID: e.handle, Type: o.Type(), Layer: e.layer, Numbers: map[string]float64{}, Strings: map[string]string{}}
	n, s := it.Numbers, it.Strings
	s["linetype"] = o.Str(6, "BYLAYER")
	n["color"] = float64(o.Int(62, 256))
	n["lineweight"] = float64(o.Int(370, -1))
	n["linetypeScale"] = o.Float(48, 1)
	m := e.ocs()
	switch e.kind {
	case kLine:
		a, b := pt(o, 10, 20), pt(o, 11, 21)
		n["x1"], n["y1"], n["x2"], n["y2"] = a.X, a.Y, b.X, b.Y
		n["dx"], n["dy"] = b.X-a.X, b.Y-a.Y
		n["length"] = a.Dist(b)
		n["angle"] = mod360(geom.Deg(b.Sub(a).Angle()))
	case kCircle:
		a := wcsArc(geom.Circle(pt(o, 10, 20), o.Float(40, 0)), m)
		n["cx"], n["cy"], n["radius"] = a.C.X, a.C.Y, a.R
		n["diameter"], n["circumference"], n["area"] = 2*a.R, 2*math.Pi*a.R, math.Pi*a.R*a.R
	case kArc:
		a := worldArc(e)
		n["cx"], n["cy"], n["radius"] = a.C.X, a.C.Y, a.R
		n["startAngle"], n["endAngle"] = geom.Deg(geom.NormAngle(a.A0)), geom.Deg(geom.NormAngle(a.A0+a.Sweep()))
		n["sweep"], n["length"] = geom.Deg(a.Sweep()), a.R*a.Sweep()
		st, en := a.Start(), a.End()
		n["x1"], n["y1"], n["x2"], n["y2"] = st.X, st.Y, en.X, en.Y
	case kLWPoly, kPoly2D:
		vs := e.wcsVertices()
		closed := isClosed(o)
		ar, per := geom.AreaPerimeter(vs, closed)
		n["vertices"], n["length"] = float64(len(vs)), per
		if closed {
			n["area"], n["closed"] = ar, 1
		} else {
			n["closed"] = 0
		}
	case kEllipse:
		if el, ok := worldEllipse(e); ok {
			a, b := el.Major.Len(), el.Major.Len()*el.Ratio
			n["cx"], n["cy"], n["majorRadius"], n["minorRadius"], n["ratio"] = el.C.X, el.C.Y, a, b, el.Ratio
			n["majorAngle"] = mod360(geom.Deg(el.Major.Angle()))
			if el.Sweep() >= 2*math.Pi-1e-9 {
				n["area"], n["length"] = math.Pi*a*b, ellipsePerimeter(a, b)
			} else {
				n["length"] = polylineLength(el.Tessellate(a / 2000))
			}
		}
	case kSpline:
		sp, fit := splineOf(o)
		if sp != nil {
			n["controlPoints"], n["degree"] = float64(len(sp.Ctrl)), float64(sp.Degree)
			n["length"] = polylineLength(sp.Tessellate(512))
		} else {
			n["length"] = polylineLength(fit)
		}
		n["fitPoints"] = float64(len(fit))
	case kPoint:
		n["x"], n["y"] = o.Float(10, 0), o.Float(20, 0)
	case kText, kMText:
		a := anchorOf(e)
		n["x"], n["y"], n["height"] = a.X, a.Y, textHeight(o)
		n["rotation"] = mod360(geom.Deg(textRotation(o)))
		s["text"] = entityText(o)
		if e.kind == kMText {
			n["width"] = o.Float(41, 0)
		}
	case kInsert:
		a := anchorOf(e)
		n["x"], n["y"], n["scaleX"], n["scaleY"], n["rotation"] = a.X, a.Y, o.Float(41, 1), o.Float(42, 1), o.Float(50, 0)
		s["block"] = o.Str(2, "")
	case kXLine, kRay:
		n["x"], n["y"] = o.Float(10, 0), o.Float(20, 0)
		n["angle"] = mod360(geom.Deg(pt(o, 11, 21).Angle()))
	default:
		it.Numbers["editable"] = 0
	}
	if e.bbox.Finite() {
		n["minX"], n["minY"], n["maxX"], n["maxY"] = e.bbox.MinX, e.bbox.MinY, e.bbox.MaxX, e.bbox.MaxY
	}
	if len(s) == 0 {
		it.Strings = nil
	}
	return it
}

// ---- construct ----

// Construct computes a circle or an arc the user defines by points or by tangents.
func (d *Drawing) Construct(req ConstructRequest) (ConstructResult, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return ConstructResult{}, ErrClosed
	}
	if !finiteAll(req.Pts...) || !finiteAll(req.Picks...) || !finiteAll(req.Radius) || len(req.Pts) > 64 {
		return ConstructResult{}, fmt.Errorf("invalid: coordinates")
	}
	pt3 := func(n int) ([]geom.Pt, error) {
		if len(req.Pts) < 2*n {
			return nil, fmt.Errorf("invalid: %s needs %d points", req.Kind, n)
		}
		out := make([]geom.Pt, n)
		for i := range out {
			out[i] = geom.Pt{X: req.Pts[2*i], Y: req.Pts[2*i+1]}
		}
		return out, nil
	}
	circle := func(c geom.Pt, r float64) Shape { return Shape{Type: "circle", Pts: []float64{c.X, c.Y, r}} }
	switch req.Kind {
	case ConstructCircle2P:
		p, err := pt3(2)
		if err != nil {
			return ConstructResult{}, err
		}
		if p[0].Dist(p[1]) < geom.Eps {
			return ConstructResult{}, fmt.Errorf("invalid: the two points coincide")
		}
		return ConstructResult{Shapes: []Shape{circle(p[0].Mid(p[1]), p[0].Dist(p[1])/2)}}, nil
	case ConstructCircle3P:
		p, err := pt3(3)
		if err != nil {
			return ConstructResult{}, err
		}
		c, r, ok := geom.CircleThrough3(p[0], p[1], p[2])
		if !ok {
			return ConstructResult{}, fmt.Errorf("invalid: the three points are collinear")
		}
		return ConstructResult{Shapes: []Shape{circle(c, r)}}, nil
	case ConstructArc3P:
		p, err := pt3(3)
		if err != nil {
			return ConstructResult{}, err
		}
		a, ok := geom.ArcThrough3(p[0], p[1], p[2])
		if !ok {
			return ConstructResult{}, fmt.Errorf("invalid: the three points are collinear")
		}
		return ConstructResult{Shapes: []Shape{{Type: "arc", Pts: []float64{a.C.X, a.C.Y, a.R, geom.Deg(geom.NormAngle(a.A0)), geom.Deg(geom.NormAngle(a.A0 + a.Sweep()))}}}}, nil
	case ConstructCircleTTR:
		if len(req.IDs) != 2 || !(req.Radius > 0) {
			return ConstructResult{}, fmt.Errorf("invalid: circle-ttr needs two entities and a radius")
		}
		var cs [2]geom.Curve
		var pk [2]geom.Pt
		for i, id := range req.IDs {
			e := d.ents[id]
			if e == nil || e.paper {
				return ConstructResult{}, fmt.Errorf("invalid: unknown entity %q", id)
			}
			c, ok := entCurve(e)
			if !ok {
				return ConstructResult{}, fmt.Errorf("invalid: a tangent circle needs lines, arcs or circles")
			}
			cs[i] = c
			pk[i] = c.BBox().Center()
			if len(req.Picks) >= 2*i+2 {
				pk[i] = geom.Pt{X: req.Picks[2*i], Y: req.Picks[2*i+1]}
			}
		}
		sols := geom.TangentCircles(cs[0], cs[1], req.Radius)
		sort.SliceStable(sols, func(i, j int) bool {
			return sols[i].T1.Dist(pk[0])+sols[i].T2.Dist(pk[1]) < sols[j].T1.Dist(pk[0])+sols[j].T2.Dist(pk[1])
		})
		res := ConstructResult{Shapes: []Shape{}}
		for _, s := range sols {
			res.Shapes = append(res.Shapes, circle(s.C, req.Radius))
		}
		return res, nil
	}
	return ConstructResult{}, fmt.Errorf("invalid: unknown construction %q", req.Kind)
}

var _ = dxf.FormatFloat
