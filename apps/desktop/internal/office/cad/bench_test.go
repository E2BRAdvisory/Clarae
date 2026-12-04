package cad

import (
	"math/rand"
	"strconv"
	"strings"
	"testing"
)

// bigDXF builds an AC1015 drawing with n entities spread over a 10000 x 10000 area: the mix of a
// plan (lines, polylines, circles, arcs, text).
func bigDXF(n int) string {
	rng := rand.New(rand.NewSource(1)) //nolint:gosec // deterministic test data
	var b strings.Builder
	b.Grow(n * 160)
	w := func(c int, v string) { b.WriteString(dxfPair(c, v)) }
	f := func(v float64) string { return strconv.FormatFloat(v, 'f', 3, 64) }
	w(0, "SECTION")
	w(2, "HEADER")
	w(9, "$ACADVER")
	w(1, "AC1015")
	w(9, "$HANDSEED")
	w(5, "FFFFFF")
	w(0, "ENDSEC")
	w(0, "SECTION")
	w(2, "TABLES")
	w(0, "TABLE")
	w(2, "LAYER")
	w(5, "2")
	w(70, "1")
	w(0, "LAYER")
	w(5, "50")
	w(330, "2")
	w(100, "AcDbSymbolTableRecord")
	w(100, "AcDbLayerTableRecord")
	w(2, "0")
	w(70, "0")
	w(62, "7")
	w(6, "Continuous")
	w(0, "ENDTAB")
	w(0, "ENDSEC")
	w(0, "SECTION")
	w(2, "ENTITIES")
	for i := 0; i < n; i++ {
		x, y := rng.Float64()*10000, rng.Float64()*10000
		h := strconv.FormatInt(int64(0x1000+i), 16)
		head := func(t string) {
			w(0, t)
			w(5, h)
			w(100, "AcDbEntity")
			w(8, "0")
		}
		switch i % 5 {
		case 0, 1:
			head("LINE")
			w(100, "AcDbLine")
			w(10, f(x))
			w(20, f(y))
			w(11, f(x+rng.Float64()*40-20))
			w(21, f(y+rng.Float64()*40-20))
		case 2:
			head("CIRCLE")
			w(100, "AcDbCircle")
			w(10, f(x))
			w(20, f(y))
			w(40, f(rng.Float64()*10+1))
		case 3:
			head("LWPOLYLINE")
			w(100, "AcDbPolyline")
			w(90, "4")
			w(70, "0")
			for k := 0; k < 4; k++ {
				w(10, f(x+float64(k)*8))
				w(20, f(y+rng.Float64()*8))
				if k == 1 {
					w(42, "0.4")
				}
			}
		case 4:
			head("TEXT")
			w(100, "AcDbText")
			w(10, f(x))
			w(20, f(y))
			w(40, "2.5")
			w(1, "Room "+strconv.Itoa(i))
			w(100, "AcDbText")
		}
	}
	w(0, "ENDSEC")
	w(0, "EOF")
	return b.String()
}

func BenchmarkOpen50k(b *testing.B) {
	text := bigDXF(50_000)
	b.SetBytes(int64(len(text)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := OpenText(text); err != nil {
			b.Fatal(err)
		}
	}
}

func benchDrawing(b *testing.B) *Drawing {
	d, err := OpenText(bigDXF(50_000))
	if err != nil {
		b.Fatal(err)
	}
	return d
}

// The whole drawing on a 1600 pixel wide screen: most entities are under 1.5 px.
func BenchmarkQueryViewport50kFit(b *testing.B) {
	d := benchDrawing(b)
	q := ViewportQuery{MinX: -100, MinY: -100, MaxX: 10100, MaxY: 10100, PixelsPerUnit: 1600.0 / 10200}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := d.QueryViewport(q); err != nil {
			b.Fatal(err)
		}
	}
}

// A 10% x 10% region (1% of the area, about 500 entities) at a scale where everything is drawn,
// with the 25% guard band.
func BenchmarkQueryViewport50kZoomed(b *testing.B) {
	d := benchDrawing(b)
	q := ViewportQuery{MinX: 4500, MinY: 4500, MaxX: 5500, MaxY: 5500, PixelsPerUnit: 1.5}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := d.QueryViewport(q); err != nil {
			b.Fatal(err)
		}
	}
}

// The worst case of the target: 50,000 entities all visible and all large enough to be drawn.
func BenchmarkQueryViewport50kAllDrawn(b *testing.B) {
	d := benchDrawing(b)
	q := ViewportQuery{MinX: -100, MinY: -100, MaxX: 10100, MaxY: 10100, PixelsPerUnit: 1}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := d.QueryViewport(q); err != nil {
			b.Fatal(err)
		}
	}
}

// A pan: the client knows what it holds, the core sends only what is new.
func BenchmarkQueryViewport50kPanKnown(b *testing.B) {
	d := benchDrawing(b)
	q := ViewportQuery{MinX: 4000, MinY: 4000, MaxX: 6000, MaxY: 6000, PixelsPerUnit: 1}
	r, _ := d.QueryViewport(q)
	q.Known = map[string]uint32{}
	for _, p := range r.Primitives {
		q.Known[p.ID] = p.Hash
	}
	q.MinX += 100
	q.MaxX += 100
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := d.QueryViewport(q); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSnap50k(b *testing.B) {
	d := benchDrawing(b)
	modes := []string{SnapEndpoint, SnapMidpoint, SnapCenter, SnapIntersection, SnapNearest}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = d.Snap(5000, 5000, modes, 5)
	}
}

func TestBigDrawingBehaves(t *testing.T) {
	d, err := OpenText(bigDXF(5000))
	if err != nil {
		t.Fatal(err)
	}
	in, _ := d.Info()
	if in.Entities != 5000 || in.ReadOnly {
		t.Fatalf("%+v", in)
	}
	res, _ := d.QueryViewport(ViewportQuery{MinX: -100, MinY: -100, MaxX: 10100, MaxY: 10100, PixelsPerUnit: 0.01})
	if len(res.Visible) != 5000 {
		t.Fatalf("visible %d", len(res.Visible))
	}
}
