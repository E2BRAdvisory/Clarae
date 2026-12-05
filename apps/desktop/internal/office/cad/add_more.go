package cad

import (
	"fmt"
	"math"
	"strings"

	"clarae/apps/desktop/internal/office/cad/dxf"
	"clarae/apps/desktop/internal/office/cad/geom"
)

// addMore adds the entity types of the second wave of the editor: ellipse, point, spline, polygon,
// mtext, xline and ray. handled is false for a type it does not know.
func (d *Drawing) addMore(op *Op, common []dxf.Pair, acc *applyAcc) (handled bool, err error) {
	pts := op.Pts
	need := func(n int) error {
		if len(pts) < n {
			return fmt.Errorf("invalid: %s needs %d numbers", op.Type, n)
		}
		return nil
	}
	switch op.Type {
	case "point":
		if err := need(2); err != nil {
			return true, err
		}
		o, h := d.newObject("POINT", "AcDbPoint", common, fp(10, pts[0]), fp(20, pts[1]), fp(30, 0))
		d.addObject(o, h, acc)
		return true, nil
	case "ellipse":
		// Pts: cx cy mx my ratio [a0 a1]: the centre, the vector from it to the end of the major
		// axis, the minor:major ratio and the start and end parameter angles in degrees (the whole
		// ellipse when they are missing or equal).
		if err := need(5); err != nil {
			return true, err
		}
		major := geom.Pt{X: pts[2], Y: pts[3]}
		ratio := pts[4]
		if !(major.Len() > geom.Eps) || !(ratio > 1e-6) || ratio > 1 {
			return true, fmt.Errorf("invalid: an ellipse needs a major axis and a ratio in (0, 1]")
		}
		t0, t1 := 0.0, 2*math.Pi
		if len(pts) >= 7 {
			a0, a1 := geom.NormAngle(geom.Rad(pts[5])), geom.NormAngle(geom.Rad(pts[6]))
			if math.Abs(a1-a0) > 1e-9 {
				t0, t1 = a0, a1
			}
		}
		o, h := d.newObject("ELLIPSE", "AcDbEllipse", common, fp(10, pts[0]), fp(20, pts[1]), fp(30, 0),
			fp(11, major.X), fp(21, major.Y), fp(31, 0), fp(210, 0), fp(220, 0), fp(230, 1), fp(40, ratio), fp(41, t0), fp(42, t1))
		d.addObject(o, h, acc)
		return true, nil
	case "xline", "ray":
		// Pts: x1 y1 x2 y2: the base point and a second point that gives the direction.
		if err := need(4); err != nil {
			return true, err
		}
		dir := geom.Pt{X: pts[2] - pts[0], Y: pts[3] - pts[1]}.Unit()
		if dir == (geom.Pt{}) {
			return true, fmt.Errorf("invalid: the two points coincide")
		}
		typ, sub := "XLINE", "AcDbXline"
		if op.Type == "ray" {
			typ, sub = "RAY", "AcDbRay"
		}
		o, h := d.newObject(typ, sub, common, fp(10, pts[0]), fp(20, pts[1]), fp(30, 0), fp(11, dir.X), fp(21, dir.Y), fp(31, 0))
		d.addObject(o, h, acc)
		return true, nil
	case "hatch":
		return true, d.addHatch(op, common, acc)
	case "dimension":
		return true, d.addDimension(op, common, acc)
	case "polygon":
		vs, err := polygonVertices(op)
		if err != nil {
			return true, err
		}
		return true, d.addPoly(vs, true, common, acc)
	case "spline":
		return true, d.addSpline(op, common, acc)
	case "mtext":
		if err := need(2); err != nil {
			return true, err
		}
		h := op.Height
		if h == 0 {
			h = 2.5
		}
		if !(h > 0) || !finiteAll(h, op.Rotation, op.Width) || op.Width < 0 {
			return true, fmt.Errorf("invalid: text height or width")
		}
		txt := strings.ReplaceAll(op.Text, "\r", "")
		if strings.TrimSpace(txt) == "" || len(txt) > 65536 {
			return true, fmt.Errorf("invalid: text must have 1 to 65536 bytes")
		}
		attach := op.Attach
		if attach == 0 {
			attach = 1
		}
		if attach < 1 || attach > 9 {
			return true, fmt.Errorf("invalid: attachment point")
		}
		chunks := splitChunks(mtextEscape(txt), 250)
		body := []dxf.Pair{fp(10, pts[0]), fp(20, pts[1]), fp(30, 0), fp(40, h), fp(41, op.Width), {Code: 71, Value: fmt.Sprint(attach)}, {Code: 72, Value: "5"}}
		for _, c := range chunks[:len(chunks)-1] {
			body = append(body, dxf.Pair{Code: 3, Value: c})
		}
		body = append(body, dxf.Pair{Code: 1, Value: chunks[len(chunks)-1]})
		if op.Rotation != 0 { // the direction vector, which every reader honours
			r := geom.Rad(op.Rotation)
			body = append(body, fp(11, math.Cos(r)), fp(21, math.Sin(r)), fp(31, 0))
		}
		o, hd := d.newObject("MTEXT", "AcDbMText", common, body...)
		d.addObject(o, hd, acc)
		return true, nil
	}
	return false, nil
}

// polygonVertices computes the vertices of a regular polygon (counter-clockwise).
func polygonVertices(op *Op) ([]geom.Vertex, error) {
	n := op.Sides
	if n < 3 || n > 1024 {
		return nil, fmt.Errorf("invalid: a polygon has 3 to 1024 sides")
	}
	if len(op.Pts) < 4 {
		return nil, fmt.Errorf("invalid: polygon needs 4 numbers")
	}
	p := op.Pts
	step := 2 * math.Pi / float64(n)
	var ctr geom.Pt
	var r, a0 float64
	if op.Edge {
		p1, p2 := geom.Pt{X: p[0], Y: p[1]}, geom.Pt{X: p[2], Y: p[3]}
		l := p1.Dist(p2)
		if !(l > geom.Eps) {
			return nil, fmt.Errorf("invalid: the side has no length")
		}
		r = l / (2 * math.Sin(math.Pi/float64(n)))
		left := geom.Pt{X: -(p2.Y - p1.Y), Y: p2.X - p1.X}.Unit()
		ctr = p1.Mid(p2).Add(left.Mul(l / (2 * math.Tan(math.Pi/float64(n)))))
		a0 = p1.Sub(ctr).Angle()
	} else {
		ctr = geom.Pt{X: p[0], Y: p[1]}
		v := geom.Pt{X: p[2] - p[0], Y: p[3] - p[1]}
		r, a0 = v.Len(), v.Angle()
		if !(r > geom.Eps) {
			return nil, fmt.Errorf("invalid: the radius is zero")
		}
		if op.Circumscribed {
			// the point is the middle of a side: the vertices are half a step away from it
			r /= math.Cos(math.Pi / float64(n))
			a0 -= math.Pi / float64(n)
		}
	}
	vs := make([]geom.Vertex, n)
	for i := range vs {
		vs[i].P = geom.Polar(ctr, r, a0+step*float64(i))
	}
	return vs, nil
}

const maxFitPoints = 1000

// addSpline adds a SPLINE through the points (Fit) or controlled by them. A closed curve is made by
// repeating the first point at the end.
func (d *Drawing) addSpline(op *Op, common []dxf.Pair, acc *applyAcc) error {
	if len(op.Pts) < 4 || len(op.Pts)%2 != 0 {
		return fmt.Errorf("invalid: a spline needs at least two points")
	}
	n := len(op.Pts) / 2
	pts := make([]geom.Pt, n)
	for i := range pts {
		pts[i] = geom.Pt{X: op.Pts[2*i], Y: op.Pts[2*i+1]}
	}
	if op.Closed && pts[0] != pts[n-1] {
		pts = append(pts, pts[0])
		n++
	}
	deg := op.Degree
	if deg == 0 {
		deg = 3
	}
	if deg < 1 || deg > 10 {
		return fmt.Errorf("invalid: spline degree")
	}
	var sp geom.Spline
	var fit []geom.Pt
	if op.Fit {
		if n > maxFitPoints {
			return codedf("too-large", "a fit-point spline has at most %d points", maxFitPoints)
		}
		s, ok := geom.FitSpline(pts, deg)
		if !ok {
			return fmt.Errorf("invalid: the fit points do not define a curve")
		}
		sp, fit = s, pts
	} else {
		p := deg
		if p > n-1 {
			p = n - 1
		}
		m := n + p + 1
		kn := make([]float64, m)
		for i := 0; i <= p; i++ {
			kn[m-1-i] = 1
		}
		for j := 1; j <= n-p-1; j++ {
			kn[j+p] = float64(j) / float64(n-p)
		}
		sp = geom.Spline{Degree: p, Knots: kn, Ctrl: pts}
		if !sp.Valid() {
			return fmt.Errorf("invalid: the control points do not define a curve")
		}
	}
	body := []dxf.Pair{fp(210, 0), fp(220, 0), fp(230, 1),
		{Code: 70, Value: "8"}, {Code: 71, Value: fmt.Sprint(sp.Degree)}, {Code: 72, Value: fmt.Sprint(len(sp.Knots))},
		{Code: 73, Value: fmt.Sprint(len(sp.Ctrl))}, {Code: 74, Value: fmt.Sprint(len(fit))}}
	for _, k := range sp.Knots {
		body = append(body, fp(40, k))
	}
	for _, c := range sp.Ctrl {
		body = append(body, fp(10, c.X), fp(20, c.Y), fp(30, 0))
	}
	for _, c := range fit {
		body = append(body, fp(11, c.X), fp(21, c.Y), fp(31, 0))
	}
	o, h := d.newObject("SPLINE", "AcDbSpline", common, body...)
	d.addObject(o, h, acc)
	return nil
}
