package cad

import (
	"math"
	"testing"

	"clarae/apps/desktop/internal/office/cad/dxf"
	"clarae/apps/desktop/internal/office/cad/geom"
)

func parseForTest(t testing.TB, s string) *dxf.File {
	f, err := dxf.Parse(s, dxf.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func writeForTest(t testing.TB, f *dxf.File) string {
	s, err := dxf.Write(f)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func rectClip(x0, y0, x1, y1 float64) convex {
	c, _ := newConvex([]geom.Pt{{X: x0, Y: y0}, {X: x1, Y: y0}, {X: x1, Y: y1}, {X: x0, Y: y1}})
	return c
}

func TestClipPrimitives(t *testing.T) {
	c := rectClip(0, 0, 10, 10)
	ps := []RenderPrimitive{
		{ID: "l", Kind: KindLine, Pts: []float64{-5, 5, 5, 5}},
		{ID: "out", Kind: KindLine, Pts: []float64{20, 20, 30, 30}},
		{ID: "pl", Kind: KindPolyline, Pts: []float64{-5, 5, 5, 5, 5, 15, 15, 15, 15, 5, 8, 5}},
		{ID: "ci", Kind: KindCircle, Pts: []float64{5, 5, 1}},
		{ID: "cb", Kind: KindCircle, Pts: []float64{10, 5, 3}},
		{ID: "ar", Kind: KindArc, Pts: []float64{5, 5, 20, 0, math.Pi / 2}},
		{ID: "tx", Kind: KindText, Pts: []float64{50, 50, 2, 0, 1, 0, 0}, Text: "x"},
		{ID: "pt", Kind: KindPoint, Pts: []float64{2, 2}},
		{ID: "fi", Kind: KindFill, Pts: []float64{-5, -5, 5, -5, 5, 5, -5, 5}, Rings: []int{4}},
	}
	out := clipPrims(ps, c, 0.01)
	by := map[string][]RenderPrimitive{}
	for _, p := range out {
		by[p.ID] = append(by[p.ID], p)
	}
	if len(by["out"]) != 0 || len(by["tx"]) != 0 || len(by["ar"]) != 0 {
		t.Fatalf("outside must go: %v", by)
	}
	if l := by["l"]; len(l) != 1 || l[0].Pts[0] != 0 || l[0].Pts[2] != 5 {
		t.Fatalf("line %+v", l)
	}
	if len(by["pl"]) != 2 { // the part from (5,5) up to the top edge, and the stub of the last segment
		t.Fatalf("polyline pieces: %+v", by["pl"])
	}
	if p := by["ci"]; len(p) != 1 || p[0].Kind != KindCircle {
		t.Fatalf("a circle inside stays a circle: %+v", p)
	}
	if p := by["cb"]; len(p) == 0 || p[0].Kind == KindCircle {
		t.Fatalf("a circle across the edge is cut: %+v", p)
	}
	for _, p := range out {
		for i := 0; i+1 < len(p.Pts); i += 2 {
			if p.Kind == KindCircle || p.Kind == KindText || p.Kind == KindPoint || p.Kind == KindLODPoint {
				continue
			}
			if p.Pts[i] < -1e-9 || p.Pts[i] > 10+1e-9 || p.Pts[i+1] < -1e-9 || p.Pts[i+1] > 10+1e-9 {
				t.Fatalf("%s: point out of the frame %v", p.ID, p.Pts[i:i+2])
			}
		}
	}
	if f := by["fi"]; len(f) != 1 || len(f[0].Rings) != 1 || f[0].Rings[0] != 4 {
		t.Fatalf("fill %+v", f)
	}
}

func TestConvexRejectsConcaveAndDegenerate(t *testing.T) {
	concave := []geom.Pt{{X: 0, Y: 0}, {X: 10, Y: 0}, {X: 10, Y: 10}, {X: 5, Y: 2}, {X: 0, Y: 10}}
	if _, ok := newConvex(concave); ok {
		t.Fatal("concave")
	}
	if _, ok := newConvex([]geom.Pt{{X: 0, Y: 0}, {X: 1, Y: 1}, {X: 2, Y: 2}}); ok {
		t.Fatal("flat")
	}
	if _, ok := newConvex([]geom.Pt{{X: 0, Y: 0}, {X: math.NaN(), Y: 1}, {X: 2, Y: 2}}); ok {
		t.Fatal("nan")
	}
	tri, ok := newConvex([]geom.Pt{{X: 0, Y: 0}, {X: 0, Y: 10}, {X: 10, Y: 0}}) // clockwise
	if !ok || !tri.contains(geom.Pt{X: 2, Y: 2}) || tri.contains(geom.Pt{X: 8, Y: 8}) {
		t.Fatal("clockwise triangle")
	}
}

func TestPolygonClipOfAViewportFromFile(t *testing.T) {
	_, src := foreignDXF(t)
	f := parseForTest(t, src)
	pr := func(c int, v string) dxf.Pair { return dxf.Pair{Code: c, Value: v} }
	clip := dxf.Object{Pairs: []dxf.Pair{pr(0, "LWPOLYLINE"), pr(5, "F002"), pr(330, "0"), pr(100, "AcDbEntity"), pr(67, "1"), pr(8, "0"), pr(100, "AcDbPolyline"),
		pr(90, "3"), pr(70, "1"), pr(10, "60"), pr(20, "60"), pr(10, "140"), pr(20, "60"), pr(10, "100"), pr(20, "140")}}
	for _, o := range f.Section("ENTITIES").Objects {
		if o.Str(5, "") == "F001" {
			clip.Set(330, o.Str(330, ""))
		}
	}
	ents := f.Section("ENTITIES")
	ents.Objects = append(ents.Objects, clip)
	for i := range ents.Objects {
		if ents.Objects[i].Str(5, "") == "F001" {
			ents.Objects[i].Set(340, "F002")
			ents.Objects[i].Set(90, "98336")
		}
	}
	out := writeForTest(t, f)
	d, err := OpenText(out)
	if err != nil {
		t.Fatal(err)
	}
	r, _ := d.QueryLayout(LayoutQuery{Layout: "Layout1", PixelsPerUnit: 4})
	v := r.Viewports[0]
	if len(v.Clip) != 6 || len(v.Warnings) != 0 {
		t.Fatalf("clip %+v", v.ViewportInfo)
	}
	for _, p := range r.Primitives {
		if p.ID == "F002" {
			t.Fatal("the clip boundary is the edge of the viewport, not an entity of the sheet")
		}
	}
	c, _ := newConvex([]geom.Pt{{X: 60, Y: 60}, {X: 140, Y: 60}, {X: 100, Y: 140}})
	for _, p := range v.Primitives {
		for i := 0; i+1 < len(p.Pts); i += 2 {
			if p.Kind == KindLine || p.Kind == KindPolyline {
				if !c.contains(geom.Pt{X: p.Pts[i], Y: p.Pts[i+1]}) {
					t.Fatalf("%v outside the triangle", p.Pts[i:i+2])
				}
			}
		}
	}
	if len(v.Primitives) == 0 {
		t.Fatal("nothing drawn")
	}
	_ = d
	_ = src
}
