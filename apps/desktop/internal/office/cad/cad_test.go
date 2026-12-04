package cad

import (
	"embed"
	"math"
	"strings"
	"testing"

	"clarae/apps/desktop/internal/office/cad/dxf"
)

//go:embed testdata/*.dxf
var testdata embed.FS

func sample(t testing.TB, name string) string {
	t.Helper()
	b, err := testdata.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func open(t testing.TB, name string) *Drawing {
	t.Helper()
	d, err := OpenText(sample(t, name))
	if err != nil {
		t.Fatalf("open %s: %v", name, err)
	}
	return d
}

func bigView() ViewportQuery {
	return ViewportQuery{MinX: -1000, MinY: -1000, MaxX: 1000, MaxY: 1000, PixelsPerUnit: 4}
}

func byID(ps []RenderPrimitive) map[string][]RenderPrimitive {
	m := map[string][]RenderPrimitive{}
	for _, p := range ps {
		m[p.ID] = append(m[p.ID], p)
	}
	return m
}

func TestPristineSerializeIsByteIdentical(t *testing.T) {
	for _, n := range []string{"ac1015.dxf", "r12.dxf"} {
		d := open(t, n)
		got, err := d.Serialize()
		if err != nil {
			t.Fatal(err)
		}
		if got != sample(t, n) {
			t.Errorf("%s: a drawing that was not edited must serialize to its source", n)
		}
	}
}

func TestParseWriteKeepsEveryPair(t *testing.T) {
	src := sample(t, "ac1015.dxf")
	f, err := dxf.Parse(src, dxf.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	out, err := dxf.Write(f)
	if err != nil {
		t.Fatal(err)
	}
	if out != src {
		t.Fatal("the writer changes a canonical file")
	}
}

func TestInfo(t *testing.T) {
	d := open(t, "ac1015.dxf")
	in, err := d.Info()
	if err != nil {
		t.Fatal(err)
	}
	if in.ReadOnly || in.Version != "AC1015" || in.WriteVersion != "AC1015" {
		t.Fatalf("info %+v", in)
	}
	if len(in.Layers) != 4 || in.Layers[1].Name != "WALLS" || in.Layers[1].Color != 1 || in.Layers[2].Visible {
		t.Fatalf("layers %+v", in.Layers)
	}
	if in.Layers[3].RGB != 16711680 {
		t.Fatalf("true color layer %+v", in.Layers[3])
	}
	if in.Entities != 14 || !in.Extents.Valid || in.Units != 4 {
		t.Fatalf("info %+v", in)
	}
	if in.Dirty {
		t.Fatal("a fresh drawing is not dirty")
	}
}

func TestQueryViewportKinds(t *testing.T) {
	d := open(t, "ac1015.dxf")
	res, err := d.QueryViewport(bigView())
	if err != nil {
		t.Fatal(err)
	}
	m := byID(res.Primitives)
	want := map[string]string{"100": KindLine, "101": KindCircle, "102": KindArc, "103": KindPolyline, "104": KindText, "105": KindText,
		"107": KindPolyline, "108": KindFill, "10B": KindPoint, "10C": KindEllipse}
	for id, k := range want {
		if len(m[id]) == 0 || m[id][0].Kind != k {
			t.Errorf("entity %s: %+v, want kind %s", id, m[id], k)
		}
	}
	if len(m["106"]) != 2 {
		t.Errorf("the INSERT of BOX expands to its 2 lines: %+v", m["106"])
	}
	if len(m["109"]) < 2 {
		t.Errorf("the DIMENSION is drawn from its block: %+v", m["109"])
	}
	if len(m["10A"]) != 0 {
		t.Errorf("an unknown entity with no known box is skipped")
	}
	if len(m["10D"]) != 0 {
		t.Errorf("the entity on the HIDDEN layer must not be drawn")
	}
	if m["104"][0].Text != "Hello \xc2\xb0 \xc3\xa8" {
		t.Errorf("text %q", m["104"][0].Text)
	}
	if m["105"][0].Text != "Bold\nplain text" {
		t.Errorf("mtext %q", m["105"][0].Text)
	}
	st := res.Styles[m["102"][0].Style]
	if st.Color != 0x0000FF || st.ACI != 5 {
		t.Errorf("style %+v", st)
	}
	st = res.Styles[m["101"][0].Style]
	if len(st.Dash) != 2 || st.Dash[0] != 12.7 || st.Dash[1] != 6.35 || st.Color != 0xFF0000 {
		t.Errorf("circle style %+v", st)
	}
	if len(res.Visible) != 12 {
		t.Errorf("visible: %d", len(res.Visible))
	}
}

func TestKnownHashesAreNotSentAgain(t *testing.T) {
	d := open(t, "ac1015.dxf")
	q := bigView()
	r1, _ := d.QueryViewport(q)
	q.Known = map[string]uint32{}
	for _, p := range r1.Primitives {
		q.Known[p.ID] = p.Hash
	}
	r2, _ := d.QueryViewport(q)
	if len(r2.Primitives) != 0 {
		t.Fatalf("%d primitives sent again", len(r2.Primitives))
	}
	if len(r2.Visible) == 0 {
		t.Fatal("visible ids must still be listed")
	}
	q.PixelsPerUnit = 400
	r3, _ := d.QueryViewport(q)
	if len(r3.Primitives) == 0 {
		t.Fatal("a tessellated entity must be re-sent at another scale")
	}
}

func TestLODPoint(t *testing.T) {
	d := open(t, "ac1015.dxf")
	q := bigView()
	q.PixelsPerUnit = 0.001
	res, _ := d.QueryViewport(q)
	if len(res.Primitives) == 0 {
		t.Fatal("nothing")
	}
	for _, p := range res.Primitives {
		if p.Kind != KindLODPoint && p.Kind != KindPoint {
			t.Fatalf("at a tiny scale everything is a point, got %s", p.Kind)
		}
	}
}

func TestViewportCulls(t *testing.T) {
	d := open(t, "ac1015.dxf")
	res, _ := d.QueryViewport(ViewportQuery{MinX: 69, MinY: 69, MaxX: 91, MaxY: 91, PixelsPerUnit: 4})
	m := byID(res.Primitives)
	if len(m["108"]) != 1 {
		t.Fatalf("the hatch is in view: %v", res.Visible)
	}
	if len(m["100"]) != 0 || len(m["10B"]) != 0 {
		t.Fatalf("far entities were sent: %v", res.Visible)
	}
}

func TestInsertNestingIsBounded(t *testing.T) {
	var b strings.Builder
	w := func(c int, v string) { b.WriteString(dxfPair(c, v)) }
	w(0, "SECTION")
	w(2, "BLOCKS")
	for i := 0; i < 30; i++ {
		w(0, "BLOCK")
		w(8, "0")
		w(2, "B"+itoa(i))
		w(70, "0")
		w(10, "0")
		w(20, "0")
		w(0, "LINE")
		w(8, "0")
		w(10, "0")
		w(20, "0")
		w(11, "1")
		w(21, "1")
		w(0, "INSERT")
		w(8, "0")
		w(2, "B"+itoa((i+1)%30)) // a cycle too
		w(10, "1")
		w(20, "1")
		w(0, "ENDBLK")
		w(8, "0")
	}
	w(0, "ENDSEC")
	w(0, "SECTION")
	w(2, "ENTITIES")
	w(0, "INSERT")
	w(8, "0")
	w(2, "B0")
	w(10, "0")
	w(20, "0")
	w(70, "100")
	w(71, "100")
	w(44, "1")
	w(45, "1")
	w(0, "ENDSEC")
	w(0, "EOF")
	d, err := OpenText(b.String())
	if err != nil {
		t.Fatal(err)
	}
	res, err := d.QueryViewport(ViewportQuery{MinX: -1e6, MinY: -1e6, MaxX: 1e6, MaxY: 1e6, PixelsPerUnit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Primitives) > maxPrimitives {
		t.Fatal("budget exceeded")
	}
}

func dxfPair(c int, v string) string {
	s := itoa(c)
	return strings.Repeat(" ", 3-len(s)) + s + "\n" + v + "\n"
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	neg := i < 0
	if neg {
		i = -i
	}
	var b []byte
	for i > 0 {
		b = append([]byte{byte('0' + i%10)}, b...)
		i /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }
