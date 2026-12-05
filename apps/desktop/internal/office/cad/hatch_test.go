package cad

import (
	"strings"
	"testing"

	"clarae/apps/desktop/internal/office/cad/dxf"
)

func hatchDoc(body string) string {
	var b strings.Builder
	w := func(c int, v string) { b.WriteString(dxfPair(c, v)) }
	w(0, "SECTION")
	w(2, "HEADER")
	w(9, "$ACADVER")
	w(1, "AC1015")
	w(0, "ENDSEC")
	w(0, "SECTION")
	w(2, "TABLES")
	w(0, "TABLE")
	w(2, "LAYER")
	w(70, "1")
	w(0, "LAYER")
	w(5, "50")
	w(2, "0")
	w(70, "0")
	w(62, "7")
	w(6, "Continuous")
	w(0, "ENDTAB")
	w(0, "ENDSEC")
	w(0, "SECTION")
	w(2, "ENTITIES")
	b.WriteString(body)
	w(0, "ENDSEC")
	w(0, "EOF")
	return b.String()
}

func pairs(ps ...any) string {
	var b strings.Builder
	for i := 0; i+1 < len(ps); i += 2 {
		b.WriteString(dxfPair(ps[i].(int), ps[i+1].(string)))
	}
	return b.String()
}

func TestHatchPatternIsClippedToItsBoundary(t *testing.T) {
	// a 10 x 10 square, 45 degree lines every 2 units (perpendicular offset 2)
	src := hatchDoc(pairs(0, "HATCH", 5, "A1", 8, "0", 10, "0", 20, "0", 30, "0", 210, "0", 220, "0", 230, "1", 2, "ANSI31", 70, "0", 71, "0",
		91, "1", 92, "7", 72, "0", 73, "1", 93, "4", 10, "0", 20, "0", 10, "10", 20, "0", 10, "10", 20, "10", 10, "0", 20, "10", 97, "0",
		75, "0", 76, "1", 52, "0", 41, "1", 77, "0", 78, "1", 53, "45", 43, "0", 44, "0", 45, "-1.4142135624", 46, "1.4142135624", 79, "0", 98, "0"))
	d, err := OpenText(src)
	if err != nil {
		t.Fatal(err)
	}
	res, _ := d.QueryViewport(ViewportQuery{MinX: -20, MinY: -20, MaxX: 30, MaxY: 30, PixelsPerUnit: 20})
	if len(res.Primitives) < 5 {
		t.Fatalf("%d primitives", len(res.Primitives))
	}
	for _, p := range res.Primitives {
		if p.Kind != KindLine {
			t.Fatalf("kind %s", p.Kind)
		}
		for i := 0; i < 4; i += 2 {
			if p.Pts[i] < -1e-6 || p.Pts[i] > 10+1e-6 || p.Pts[i+1] < -1e-6 || p.Pts[i+1] > 10+1e-6 {
				t.Fatalf("a segment leaves the boundary: %v", p.Pts)
			}
		}
	}
	// zoomed out so the spacing is under 3 px, the pattern becomes a fill
	res, _ = d.QueryViewport(ViewportQuery{MinX: -20, MinY: -20, MaxX: 30, MaxY: 30, PixelsPerUnit: 0.5})
	if len(res.Primitives) != 1 || res.Primitives[0].Kind != KindFill {
		t.Fatalf("%+v", res.Primitives)
	}
}

func TestHatchEdgePathsAndHoles(t *testing.T) {
	// outer square as 4 line edges, inner circle as an arc edge: even-odd leaves a hole
	src := hatchDoc(pairs(0, "HATCH", 5, "A2", 8, "0", 10, "0", 20, "0", 30, "0", 2, "SOLID", 70, "1", 71, "0", 91, "2",
		92, "1", 93, "4",
		72, "1", 10, "0", 20, "0", 11, "10", 21, "0",
		72, "1", 10, "10", 20, "0", 11, "10", 21, "10",
		72, "1", 10, "10", 20, "10", 11, "0", 21, "10",
		72, "1", 10, "0", 20, "10", 11, "0", 21, "0",
		97, "0",
		92, "1", 93, "1", 72, "2", 10, "5", 20, "5", 40, "2", 50, "0", 51, "360", 73, "1", 97, "0",
		75, "0", 76, "1", 98, "0"))
	d, err := OpenText(src)
	if err != nil {
		t.Fatal(err)
	}
	res, _ := d.QueryViewport(ViewportQuery{MinX: -5, MinY: -5, MaxX: 15, MaxY: 15, PixelsPerUnit: 10})
	if len(res.Primitives) != 1 || res.Primitives[0].Kind != KindFill || len(res.Primitives[0].Rings) != 2 {
		t.Fatalf("%+v", res.Primitives)
	}
	if r := res.Primitives[0].Rings; r[0] != 4 {
		t.Fatalf("rings %v", r)
	}
	hits, _ := d.Pick(5, 5, 0.3) // the hole: not inside the fill
	for _, h := range hits {
		if h.ID == "A2" && h.Distance == 0 {
			t.Fatal("the hole is part of the fill")
		}
	}
	hits, _ = d.Pick(1, 1, 0.3)
	if len(hits) != 1 {
		t.Fatalf("%+v", hits)
	}
}

func TestHatchBoundaryIsHostileSafe(t *testing.T) {
	for _, body := range []string{
		pairs(0, "HATCH", 5, "A3", 91, "99999999"),
		pairs(0, "HATCH", 5, "A4", 91, "1", 92, "7", 72, "1", 73, "1", 93, "99999999", 10, "1", 20, "1"),
		pairs(0, "HATCH", 5, "A5", 91, "1", 92, "1", 93, "99999999", 72, "4", 94, "99", 95, "99999", 96, "99999"),
		pairs(0, "HATCH", 5, "A6", 91, "1", 92, "1", 93, "1", 72, "3", 10, "0", 20, "0", 11, "0", 21, "0", 40, "-1", 50, "0", 51, "360"),
		pairs(0, "HATCH", 5, "A7", 78, "99999999"),
	} {
		d, err := OpenText(hatchDoc(body))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := d.QueryViewport(bigView()); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSplineAndEllipseTransforms(t *testing.T) {
	src := hatchDoc(pairs(0, "SPLINE", 5, "B1", 8, "0", 70, "0", 71, "3", 11, "0", 21, "0", 11, "5", 21, "5", 11, "10", 21, "0", 74, "3") +
		pairs(0, "ELLIPSE", 5, "B2", 8, "0", 10, "0", 20, "0", 11, "4", 21, "0", 40, "0.5", 41, "0", 42, "6.283185307179586") +
		pairs(0, "INSERT", 5, "B3", 8, "0", 2, "NOPE", 10, "0", 20, "0"))
	d, err := OpenText(src)
	if err != nil {
		t.Fatal(err)
	}
	res, _ := d.QueryViewport(bigView())
	m := byID(res.Primitives)
	if len(m["B1"]) != 1 || m["B1"][0].Kind != KindPolyline || len(m["B1"][0].Pts) != 6 {
		t.Fatalf("a spline with fit points only is drawn through them: %+v", m["B1"])
	}
	if len(m["B2"]) != 1 || m["B2"][0].Kind != KindEllipse {
		t.Fatalf("%+v", m["B2"])
	}
	p := apply(t, d, Op{Op: "rotate", IDs: []string{"B2", "B1"}, Angle: 90})
	if len(p.Skipped) != 0 {
		t.Fatalf("a spline is edited since the second wave of the editor: %+v", p.Skipped)
	}
	if xs, ys := d.ents["B1"].obj.Floats(11), d.ents["B1"].obj.Floats(21); len(xs) != 3 || !near(xs[1], -5) || !near(ys[1], 5) || !near(ys[2], 10) {
		t.Fatalf("the fit points of the spline turn with it: %v %v", xs, ys)
	}
	if got := d.ents["B2"].obj.Float(21, 0); !near(got, 4) {
		t.Fatalf("major axis %v", got)
	}
	var _ = dxf.Parse
}
