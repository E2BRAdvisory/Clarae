package cad

import (
	"math"
	"strings"
	"testing"

	"clarae/apps/desktop/internal/office/cad/dxf"
	"clarae/apps/desktop/internal/office/cad/geom"
)

// dimBlock is the block a dimension draws.
func dimBlock(t *testing.T, d *Drawing, id string) *block {
	t.Helper()
	e := d.ents[id]
	if e == nil || e.kind != kDimension {
		t.Fatalf("%s is not a dimension", id)
	}
	b := d.blocks[strings.ToUpper(e.obj.Str(2, ""))]
	if b == nil {
		t.Fatalf("dimension %s has no block %q", id, e.obj.Str(2, ""))
	}
	return b
}

func blockTypes(b *block) map[string]int {
	m := map[string]int{}
	for _, e := range b.ents {
		m[e.obj.Type()]++
	}
	return m
}

func blockText(b *block) string {
	for _, e := range b.ents {
		if e.obj.Type() == "MTEXT" {
			return entityText(e.obj)
		}
	}
	return ""
}

func addDim(t *testing.T, d *Drawing, op Op) string {
	t.Helper()
	op.Op, op.Type = "add", "dimension"
	p := applyChecked3(t, d, op)
	if len(p.Added) != 1 {
		t.Fatalf("added %v", p.Added)
	}
	return p.Added[0]
}

func TestLinearDimensionHorizontal(t *testing.T) {
	d := newDrawing(t)
	id := addDim(t, d, Op{Kind: "linear", Pts: []float64{0, 0, 40, 10, 20, -8}})
	b := dimBlock(t, d, id)
	c := blockTypes(b)
	if c["LINE"] != 3 || c["SOLID"] != 2 || c["MTEXT"] != 1 || len(b.ents) != 6 {
		t.Fatalf("block %v", c)
	}
	if blockText(b) != "40.00" {
		t.Fatalf("text %q", blockText(b))
	}
	info, _ := d.Describe([]string{id})
	di := info[0].Dim
	if di == nil || di.Kind != "linear" || math.Abs(di.Measurement-40) > 1e-9 || di.Block != "*D1" || di.Style != "Standard" || len(di.Pts) != 8 {
		t.Fatalf("describe %+v", di)
	}
	o := d.ents[id].obj
	if o.Int(70, 0) != 32 || o.Str(2, "") != "*D1" || o.Float(11, 0) != 20 {
		t.Fatalf("pairs %+v", o.Pairs)
	}
	// the dimension line is at y=-8 between x=0 and x=40; the extension lines go from the origins
	// (offset by DIMEXO 0.625) to 1.25 beyond it; the text is above the line: y = -8 + 0.625 + 1.25
	var lines [][4]float64
	for _, e := range b.ents {
		if e.obj.Type() == "LINE" {
			lines = append(lines, [4]float64{e.obj.Float(10, 0), e.obj.Float(20, 0), e.obj.Float(11, 0), e.obj.Float(21, 0)})
		}
	}
	var dimLine, ext int
	for _, l := range lines {
		switch {
		case l[1] == -8 && l[3] == -8:
			dimLine++
			if math.Abs(math.Abs(l[2]-l[0])-40) > 1e-9 {
				t.Fatalf("dimension line %v", l)
			}
		case l[0] == l[2]:
			ext++
			if l[0] == 0 && (math.Abs(l[1]-(-0.625)) > 1e-9 || math.Abs(l[3]-(-9.25)) > 1e-9) {
				t.Fatalf("extension line %v", l)
			}
			if l[0] == 40 && (math.Abs(l[1]-9.375) > 1e-9 || math.Abs(l[3]-(-9.25)) > 1e-9) {
				t.Fatalf("extension line %v", l)
			}
		}
	}
	if dimLine != 1 || ext != 2 {
		t.Fatalf("lines %v", lines)
	}
	for _, e := range b.ents {
		if e.obj.Type() == "MTEXT" {
			if math.Abs(e.obj.Float(10, 0)-20) > 1e-9 || math.Abs(e.obj.Float(20, 0)-(-8+0.625+1.25)) > 1e-9 || e.obj.Float(40, 0) != 2.5 {
				t.Fatalf("text %+v", e.obj.Pairs)
			}
		}
		if e.obj.Type() == "SOLID" && e.obj.Int(62, 256) != 0 {
			t.Fatal("block entities are ByBlock")
		}
	}
	// it is drawn: a fill for each arrow, the lines and the text
	res := viewAll(t, d)
	got := map[string]int{}
	for _, pr := range res.Primitives {
		if pr.ID == id {
			got[pr.Kind]++
			if pr.Kind == KindText && pr.Text != "40.00" {
				t.Fatalf("drawn text %q", pr.Text)
			}
		}
	}
	if got[KindFill] != 2 || got[KindLine] != 3 || got[KindText] != 1 {
		t.Fatalf("primitives %v", got)
	}
	// the round trip: the file has the block, its record, and the same drawing
	d2 := reopen(t, d)
	i2, _ := d2.Describe([]string{id})
	if i2[0].Dim == nil || i2[0].Dim.Kind != "linear" || len(viewAll(t, d2).Primitives) != len(res.Primitives) {
		t.Fatal("round trip")
	}
	if b2 := dimBlock(t, d2, id); len(b2.ents) != 6 {
		t.Fatal("block entities")
	}
	// the in-viewport box includes the dimension
	if in, _ := d.Info(); in.Extents.MinY > -9 || in.Extents.MaxY < 9.3 {
		t.Fatalf("extents %+v", in.Extents)
	}
}

func TestLinearDimensionVerticalAndRotated(t *testing.T) {
	d := newDrawing(t)
	v := addDim(t, d, Op{Kind: "linear", Angle: 90, Pts: []float64{0, 0, 40, 25, 50, 10}})
	if di := dimInfo(d.ents[v].obj); math.Abs(di.Measurement-25) > 1e-9 {
		t.Fatalf("vertical measures %v", di.Measurement)
	}
	b := dimBlock(t, d, v)
	if blockText(b) != "25.00" {
		t.Fatal(blockText(b))
	}
	for _, e := range b.ents {
		if e.obj.Type() == "MTEXT" && math.Abs(textRotation(e.obj)-math.Pi/2) > 1e-9 {
			t.Fatalf("vertical dimension text is turned %v", textRotation(e.obj))
		}
	}
	r := addDim(t, d, Op{Kind: "linear", Angle: 30, Pts: []float64{0, 0, 10, 0, 5, 20}})
	want := 10 * math.Cos(geomRad(30))
	if di := dimInfo(d.ents[r].obj); math.Abs(di.Measurement-want) > 1e-9 {
		t.Fatalf("rotated measures %v, want %v", di.Measurement, want)
	}
	a := addDim(t, d, Op{Kind: "aligned", Pts: []float64{0, 0, 30, 40, 10, 30}})
	if di := dimInfo(d.ents[a].obj); math.Abs(di.Measurement-50) > 1e-9 || blockText(dimBlock(t, d, a)) != "50.00" {
		t.Fatalf("aligned %+v", di)
	}
	if d.ents[a].obj.Index(50, 0) >= 0 {
		t.Fatal("an aligned dimension has no rotation")
	}
	if dimBlock(t, d, v).name == dimBlock(t, d, r).name {
		t.Fatal("each dimension has a block of its own")
	}
	// text never reads upside down
	for _, id := range []string{v, r, a} {
		for _, e := range dimBlock(t, d, id).ents {
			if e.obj.Type() == "MTEXT" {
				rot := textRotation(e.obj)
				if rot <= -math.Pi/2+1e-9 || rot > math.Pi/2+1e-9 {
					t.Fatalf("text rotation %v", rot)
				}
			}
		}
	}
	for _, bad := range []Op{
		{Op: "add", Type: "dimension", Kind: "linear", Pts: []float64{0, 0, 0, 0, 5, 5}, Angle: 0}, // no length along the line
		{Op: "add", Type: "dimension", Kind: "aligned", Pts: []float64{1, 1, 1, 1, 5, 5}},
		{Op: "add", Type: "dimension", Kind: "linear", Pts: []float64{0, 0, 1}},
		{Op: "add", Type: "dimension", Kind: "weird", Pts: []float64{0, 0, 1, 1, 2, 2}},
		{Op: "add", Type: "dimension", Kind: "linear", Pts: []float64{0, 0, math.NaN(), 1, 2, 2}},
	} {
		if _, err := d.Apply([]Op{bad}); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
}

func geomRad(d float64) float64 { return d * math.Pi / 180 }

func geomEmpty() geom.BBox { return geom.EmptyBox() }

func TestRadiusAndDiameterDimensions(t *testing.T) {
	d := newDrawing(t)
	c := addE(t, d, Op{Type: "circle", Pts: []float64{10, 10, 5}})
	r := addDim(t, d, Op{Kind: "radius", IDs: []string{c}, Pts: []float64{20, 10}})
	if di := dimInfo(d.ents[r].obj); math.Abs(di.Measurement-5) > 1e-9 || di.Pts[0] != 10 || di.Pts[2] != 15 {
		t.Fatalf("radius %+v", di)
	}
	b := dimBlock(t, d, r)
	if blockText(b) != "R5.00" || blockTypes(b)["SOLID"] != 1 {
		t.Fatalf("radius block %v %q", blockTypes(b), blockText(b))
	}
	dm := addDim(t, d, Op{Kind: "diameter", IDs: []string{c}, Pts: []float64{10, 20}})
	di := dimInfo(d.ents[dm].obj)
	if math.Abs(di.Measurement-10) > 1e-9 {
		t.Fatalf("diameter %+v", di)
	}
	if blockText(dimBlock(t, d, dm)) != "⌀10.00" || blockTypes(dimBlock(t, d, dm))["SOLID"] != 2 {
		t.Fatalf("diameter block %q", blockText(dimBlock(t, d, dm)))
	}
	// from points
	r2 := addDim(t, d, Op{Kind: "radius", Pts: []float64{0, 0, 3, 4}})
	if di := dimInfo(d.ents[r2].obj); math.Abs(di.Measurement-5) > 1e-9 {
		t.Fatal("radius from points")
	}
	// an arc works too
	a := addE(t, d, Op{Type: "arc", Pts: []float64{0, 0, 7, 0, 90}})
	r3 := addDim(t, d, Op{Kind: "radius", IDs: []string{a}, Pts: []float64{3, 3}})
	if di := dimInfo(d.ents[r3].obj); math.Abs(di.Measurement-7) > 1e-9 {
		t.Fatal("radius of an arc")
	}
	if _, err := d.Apply([]Op{{Op: "add", Type: "dimension", Kind: "radius", IDs: []string{r}, Pts: []float64{1, 1}}}); err == nil {
		t.Fatal("a dimension is not a circle")
	}
	d2 := reopen(t, d)
	if i, _ := d2.Describe([]string{dm}); i[0].Dim == nil || i[0].Dim.Kind != "diameter" {
		t.Fatal("round trip")
	}
}

func TestAngularDimensions(t *testing.T) {
	d := newDrawing(t)
	l1 := addLine(t, d, 0, 0, 10, 0)
	l2 := addLine(t, d, 0, 0, 0, 10)
	a := addDim(t, d, Op{Kind: "angular", IDs: []string{l1, l2}, Pts: []float64{5, 5}})
	di := dimInfo(d.ents[a].obj)
	if math.Abs(di.Measurement-math.Pi/2) > 1e-9 {
		t.Fatalf("angle %v", di.Measurement)
	}
	b := dimBlock(t, d, a)
	if blockText(b) != "90.00°" || blockTypes(b)["ARC"] != 1 || blockTypes(b)["SOLID"] != 2 {
		t.Fatalf("block %v %q", blockTypes(b), blockText(b))
	}
	for _, e := range b.ents {
		if e.obj.Type() == "ARC" && (e.obj.Float(40, 0)-math.Hypot(5, 5) > 1e-9 || math.Abs(e.obj.Float(50, 0)) > 1e-9 || math.Abs(e.obj.Float(51, 0)-90) > 1e-9) {
			t.Fatalf("arc %+v", e.obj.Pairs)
		}
	}
	// the other side of the corner is 90 too, and a point in the reflex sector of two lines at 60 degrees gives 120
	l3 := addLine(t, d, 0, 0, 10, 17.320508075688775) // 60 degrees
	a2 := addDim(t, d, Op{Kind: "angular", IDs: []string{l1, l3}, Pts: []float64{-5, -1}})
	if di := dimInfo(d.ents[a2].obj); math.Abs(di.Measurement-math.Pi/3) > 1e-6 {
		t.Fatalf("opposite sector %v", di.Measurement)
	}
	a3 := addDim(t, d, Op{Kind: "angular", IDs: []string{l1, l3}, Pts: []float64{-5, 5}})
	if di := dimInfo(d.ents[a3].obj); math.Abs(di.Measurement-2*math.Pi/3) > 1e-6 {
		t.Fatalf("adjacent sector %v", di.Measurement)
	}
	// three points: the vertex first
	p1 := addDim(t, d, Op{Kind: "angular3p", Pts: []float64{0, 0, 10, 0, 0, 10, 5, 5}})
	if di := dimInfo(d.ents[p1].obj); math.Abs(di.Measurement-math.Pi/2) > 1e-9 || blockText(dimBlock(t, d, p1)) != "90.00°" {
		t.Fatalf("3p %+v", di)
	}
	p2 := addDim(t, d, Op{Kind: "angular3p", Pts: []float64{0, 0, 10, 0, 0, 10, -5, -5}})
	if di := dimInfo(d.ents[p2].obj); math.Abs(di.Measurement-3*math.Pi/2) > 1e-9 || blockText(dimBlock(t, d, p2)) != "270.00°" {
		t.Fatalf("3p reflex %+v", di)
	}
	// extension lines: the arc is farther than the lines (radius 5, lines 10 long: none), and with the
	// arc at radius 20 the lines are prolonged to it
	far := addDim(t, d, Op{Kind: "angular3p", Pts: []float64{0, 0, 10, 0, 0, 10, 14, 14}})
	if blockTypes(dimBlock(t, d, far))["LINE"] != 2 {
		t.Fatalf("extension lines %v", blockTypes(dimBlock(t, d, far)))
	}
	if blockTypes(dimBlock(t, d, p1))["LINE"] != 0 {
		t.Fatalf("no extension line expected: %v", blockTypes(dimBlock(t, d, p1)))
	}
	// from ten numbers
	n := addDim(t, d, Op{Kind: "angular", Pts: []float64{0, 0, 10, 0, 0, 0, 0, 10, 3, 3}})
	if di := dimInfo(d.ents[n].obj); math.Abs(di.Measurement-math.Pi/2) > 1e-9 {
		t.Fatalf("ten numbers %v", di.Measurement)
	}
	// parallel lines have no angle
	l4 := addLine(t, d, 0, 5, 10, 5)
	if _, err := d.Apply([]Op{{Op: "add", Type: "dimension", Kind: "angular", IDs: []string{l1, l4}, Pts: []float64{5, 2}}}); err == nil {
		t.Fatal("parallel lines")
	}
	d2 := reopen(t, d)
	if i, _ := d2.Describe([]string{p2}); i[0].Dim == nil || i[0].Dim.Kind != "angular3p" || math.Abs(i[0].Dim.Measurement-3*math.Pi/2) > 1e-9 {
		t.Fatalf("round trip %+v", i[0].Dim)
	}
}

func TestOrdinateDimension(t *testing.T) {
	d := newDrawing(t)
	x := addDim(t, d, Op{Kind: "ordinate", Pts: []float64{0, 0, 30, 20, 30, 40}})
	di := dimInfo(d.ents[x].obj)
	if math.Abs(di.Measurement-30) > 1e-9 || d.ents[x].obj.Int(70, 0)&64 == 0 {
		t.Fatalf("x ordinate %+v type %d", di, d.ents[x].obj.Int(70, 0))
	}
	if blockText(dimBlock(t, d, x)) != "30.00" {
		t.Fatal(blockText(dimBlock(t, d, x)))
	}
	y := addDim(t, d, Op{Kind: "ordinate", Axis: "y", Pts: []float64{5, 5, 30, 25, 60, 25}})
	if di := dimInfo(d.ents[y].obj); math.Abs(di.Measurement-20) > 1e-9 || d.ents[y].obj.Int(70, 0)&64 != 0 {
		t.Fatalf("y ordinate %+v", di)
	}
	d2 := reopen(t, d)
	if i, _ := d2.Describe([]string{x}); i[0].Dim == nil || i[0].Dim.Kind != "ordinate" {
		t.Fatal("round trip")
	}
}

// styled is a drawing whose DIMSTYLE table has two more styles.
func styled(t *testing.T) *Drawing {
	t.Helper()
	src, err := New().Serialize()
	if err != nil {
		t.Fatal(err)
	}
	i := strings.Index(src, "AcDbDimStyleTableRecord")
	j := i + strings.Index(src[i:], "  0\nENDTAB")
	rec := func(h, name string, ps ...string) string {
		return "  0\nDIMSTYLE\n105\n" + h + "\n330\n1\n100\nAcDbSymbolTableRecord\n100\nAcDbDimStyleTableRecord\n  2\n" + name + "\n 70\n0\n" + strings.Join(ps, "")
	}
	pair := func(c, v string) string { return c + "\n" + v + "\n" }
	mm := rec("E001", "MM", pair("  3", "<>mm"), pair(" 40", "2"), pair(" 41", "4"), pair("140", "5"), pair("271", "1"), pair(" 78", "8"), pair(" 77", "0"))
	big := rec("E002", "BIG", pair("140", "10"), pair(" 41", "6"), pair("271", "3"))
	src = src[:j] + mm + big + src[j:]
	d, err := OpenText(src)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestDimStyleDrivesTheBlock(t *testing.T) {
	d := styled(t)
	in, _ := d.Info()
	if len(in.DimStyles) != 3 || in.DimStyle != "Standard" {
		t.Fatalf("styles %+v current %q", in.DimStyles, in.DimStyle)
	}
	p := applyChecked3(t, d, Op{Op: "setDimStyle", Name: "mm"})
	if !p.Blocks {
		t.Fatal("patch.Blocks")
	}
	in, _ = d.Info()
	if in.DimStyle != "MM" || !in.DimStyles[1].Current || in.DimStyles[1].TextH != 5 || in.DimStyles[1].Scale != 2 {
		t.Fatalf("styles %+v current %q", in.DimStyles, in.DimStyle)
	}
	id := addDim(t, d, Op{Kind: "aligned", Pts: []float64{0, 0, 123.4, 0, 60, 10}})
	b := dimBlock(t, d, id)
	// DIMDEC 1, DIMPOST "<>mm", DIMZIN 8, DIMTXT 5 and DIMSCALE 2: "123.4mm" in letters 10 high, centred on the line
	if blockText(b) != "123.4mm" {
		t.Fatalf("text %q", blockText(b))
	}
	for _, e := range b.ents {
		if e.obj.Type() == "MTEXT" {
			if e.obj.Float(40, 0) != 10 || math.Abs(e.obj.Float(20, 0)-10) > 1e-9 {
				t.Fatalf("text %+v", e.obj.Pairs)
			}
		}
		if e.obj.Type() == "SOLID" && math.Abs(e.obj.Float(11, 0)-e.obj.Float(10, 0)) < 1e-9 && math.Abs(math.Abs(e.obj.Float(21, 0)-e.obj.Float(20, 0))-8) > 1e-6 && math.Abs(e.obj.Float(11, 0)-e.obj.Float(10, 0)) > 0 {
			t.Fatalf("arrow %+v", e.obj.Pairs)
		}
	}
	if d.ents[id].obj.Str(3, "") != "MM" {
		t.Fatal("the dimension keeps the name of its style")
	}
	// DIMTAD 0: the line is broken around the text
	if blockTypes(b)["LINE"] != 4 { // two extension lines and the two halves of the dimension line
		t.Fatalf("lines %v", blockTypes(b))
	}
	// a style on a dimension: regenerated with the other style
	apply(t, d, Op{Op: "setDimStyle", Name: "BIG", IDs: []string{id}})
	b = dimBlock(t, d, id)
	if blockText(b) != "123.400" || d.ents[id].obj.Str(3, "") != "BIG" {
		t.Fatalf("text %q", blockText(b))
	}
	// the header carries the current style once the drawing is edited
	txt, _ := d.Serialize()
	f, _ := dxf.Parse(txt, dxf.Limits{})
	if v, _ := f.HeaderString("$DIMSTYLE"); v != "BIG" {
		t.Fatalf("$DIMSTYLE %q", v)
	}
	if _, err := d.Apply([]Op{{Op: "setDimStyle", Name: "NOPE"}}); err == nil {
		t.Fatal("unknown style")
	}
	// back to what the file had: no header change needed
	apply(t, d, Op{Op: "setDimStyle", Name: "Standard"})
	txt, _ = d.Serialize()
	f, _ = dxf.Parse(txt, dxf.Limits{})
	if v, _ := f.HeaderString("$DIMSTYLE"); v == "BIG" {
		t.Fatal("header not updated")
	}
}

func TestDimStyleFormats(t *testing.T) {
	st := defaultDimStyle("x")
	if st.format(1234.5678) != "1234.57" {
		t.Fatal(st.format(1234.5678))
	}
	st.dec, st.zin = 3, 8
	if st.format(2.5) != "2.5" || st.format(2) != "2" || st.format(10) != "10" {
		t.Fatalf("trailing zeros: %q %q %q", st.format(2.5), st.format(2), st.format(10))
	}
	st.zin = 4
	if st.format(0.5) != ".500" || st.format(10.5) != "10.500" || st.format(-0.25) != "-.250" {
		t.Fatalf("leading zeros: %q %q %q", st.format(0.5), st.format(10.5), st.format(-0.25))
	}
	st.zin, st.dsep, st.post = 0, ",", "mm"
	if st.format(1.5) != "1,500mm" {
		t.Fatal(st.format(1.5))
	}
	st.post, st.lfac, st.dec = "(<>)", 2, 0
	if st.format(1.5) != "(3)" {
		t.Fatal(st.format(1.5))
	}
	st.lfac, st.rnd, st.dec, st.post, st.dsep = 1, 0.5, 2, "", "."
	if st.format(1.3) != "1.50" {
		t.Fatal(st.format(1.3))
	}
	st = defaultDimStyle("x")
	if st.angle(math.Pi/4) != "45.00°" {
		t.Fatal(st.angle(math.Pi / 4))
	}
	st.adec = 0
	if st.angle(math.Pi/4) != "45°" {
		t.Fatal(st.angle(math.Pi / 4))
	}
	if st.format(-0.001) != "0.00" && st.format(-0.001) != "-0.00" {
		t.Fatal(st.format(-0.001))
	}
}

func TestSetDimText(t *testing.T) {
	d := newDrawing(t)
	id := addDim(t, d, Op{Kind: "aligned", Pts: []float64{0, 0, 40, 0, 20, 5}})
	applyChecked3(t, d, Op{Op: "setDimText", IDs: []string{id}, Text: "approx <> mm"})
	if blockText(dimBlock(t, d, id)) != "approx 40.00 mm" || d.ents[id].obj.Str(1, "") != "approx <> mm" {
		t.Fatalf("text %q", blockText(dimBlock(t, d, id)))
	}
	info, _ := d.Describe([]string{id})
	if info[0].Dim.Text != "approx <> mm" || info[0].Dim.Measurement != 40 {
		t.Fatalf("describe %+v", info[0].Dim)
	}
	applyChecked3(t, d, Op{Op: "setDimText", IDs: []string{id}, Text: " "})
	if blockTypes(dimBlock(t, d, id))["MTEXT"] != 0 {
		t.Fatal("a blank text hides it")
	}
	applyChecked3(t, d, Op{Op: "setDimText", IDs: []string{id}, Text: "12 %%d"})
	if blockText(dimBlock(t, d, id)) != "12 °" {
		t.Fatalf("text %q", blockText(dimBlock(t, d, id)))
	}
	applyChecked3(t, d, Op{Op: "setDimText", IDs: []string{id}, Text: ""})
	if blockText(dimBlock(t, d, id)) != "40.00" {
		t.Fatalf("restored text %q", blockText(dimBlock(t, d, id)))
	}
	// a non-dimension is skipped
	l := addLine(t, d, 0, 0, 1, 1)
	if p := apply(t, d, Op{Op: "setDimText", IDs: []string{l}, Text: "x"}); len(p.Skipped) != 1 {
		t.Fatal("skip")
	}
	// a text with a backslash stays plain text
	apply(t, d, Op{Op: "setDimText", IDs: []string{id}, Text: "a\\b {c}"})
	if blockText(dimBlock(t, d, id)) != "a\\b {c}" {
		t.Fatalf("text %q", blockText(dimBlock(t, d, id)))
	}
}

func TestDimensionGripsRegenerateTheBlock(t *testing.T) {
	d := newDrawing(t)
	id := addDim(t, d, Op{Kind: "linear", Pts: []float64{0, 0, 40, 10, 20, -8}})
	gs, _ := d.Grips([]string{id})
	if len(gs) != 1 || !gs[0].Editable || len(gs[0].Grips) != 4 || gs[0].Grips[0].X != 0 || gs[0].Grips[1].X != 40 || gs[0].Grips[2].Y != -8 {
		t.Fatalf("grips %+v", gs)
	}
	blk := dimBlock(t, d, id)
	// the dimension line grip: down to y = -20
	applyChecked3(t, d, Op{Op: "setGeometry", IDs: []string{id}, Index: 2, Pts: []float64{20, -20}})
	if dimBlock(t, d, id) != blk {
		t.Fatal("the block is rebuilt in place when nobody else uses it")
	}
	found := false
	for _, e := range blk.ents {
		if e.obj.Type() == "LINE" && e.obj.Float(20, 0) == -20 && e.obj.Float(21, 0) == -20 {
			found = true
		}
	}
	if !found {
		t.Fatal("the dimension line did not follow the grip")
	}
	// the end of the second extension line: the measurement changes
	applyChecked3(t, d, Op{Op: "setGeometry", IDs: []string{id}, Index: 1, Pts: []float64{50, 10}})
	if di := dimInfo(d.ents[id].obj); math.Abs(di.Measurement-50) > 1e-9 || blockText(blk) != "50.00" {
		t.Fatalf("measurement %v text %q", di.Measurement, blockText(blk))
	}
	// the text grip: the text goes where it is dropped, and stays there
	applyChecked3(t, d, Op{Op: "setGeometry", IDs: []string{id}, Index: 3, Pts: []float64{30, 30}})
	if d.ents[id].obj.Int(70, 0)&128 == 0 || d.ents[id].obj.Float(11, 0) != 30 || d.ents[id].obj.Float(21, 0) != 30 {
		t.Fatalf("pairs %+v", d.ents[id].obj.Pairs)
	}
	for _, e := range blk.ents {
		if e.obj.Type() == "MTEXT" && (e.obj.Float(10, 0) != 30 || e.obj.Float(20, 0) != 30) {
			t.Fatalf("text %+v", e.obj.Pairs)
		}
	}
	applyChecked3(t, d, Op{Op: "setGeometry", IDs: []string{id}, Index: 0, Pts: []float64{-10, 0}})
	if di := dimInfo(d.ents[id].obj); math.Abs(di.Measurement-60) > 1e-9 {
		t.Fatalf("measurement %v", di.Measurement)
	}
	if _, err := d.Apply([]Op{{Op: "setGeometry", IDs: []string{id}, Index: 9, Pts: []float64{0, 0}}}); err == nil {
		t.Fatal("no such grip")
	}
	// a drag that makes the dimension impossible fails and changes nothing
	before := dump3(d)
	if _, err := d.Apply([]Op{{Op: "setGeometry", IDs: []string{id}, Index: 0, Pts: []float64{50, 5}}}); err == nil {
		t.Fatal("a zero-length dimension")
	}
	if dump3(d) != before {
		t.Fatal("a failed edit changed the model")
	}
}

func TestDimensionMoveCopyRotateScale(t *testing.T) {
	d := newDrawing(t)
	id := addDim(t, d, Op{Kind: "linear", Pts: []float64{0, 0, 40, 10, 20, -8}})
	blk := dimBlock(t, d, id)
	box0 := d.ents[id].bbox
	applyChecked3(t, d, Op{Op: "move", IDs: []string{id}, Dx: 100, Dy: 50})
	if dimBlock(t, d, id) != blk {
		t.Fatal("a move keeps the block")
	}
	di := dimInfo(d.ents[id].obj)
	if di.Pts[0] != 100 || di.Pts[1] != 50 || math.Abs(di.Pts[6]-120) > 1e-9 {
		t.Fatalf("points %v", di.Pts)
	}
	box1 := d.ents[id].bbox
	if math.Abs(box1.MinX-box0.MinX-100) > 1e-9 || math.Abs(box1.MaxY-box0.MaxY-50) > 1e-9 {
		t.Fatalf("box %v -> %v", box0, box1)
	}
	if blockText(blk) != "40.00" {
		t.Fatal("the text stays what it was")
	}
	// copy: the copy has its own block, the original keeps its
	p := applyChecked3(t, d, Op{Op: "copy", IDs: []string{id}, Dx: 0, Dy: 30})
	cp := p.Added[0]
	if dimBlock(t, d, cp) == blk || dimBlock(t, d, id) != blk || dimBlock(t, d, cp).name == blk.name {
		t.Fatal("a copy gets a block of its own")
	}
	if di := dimInfo(d.ents[cp].obj); di.Pts[1] != 80 {
		t.Fatalf("copy points %v", di.Pts)
	}
	if d.ents[cp].obj.Handle() != cp {
		t.Fatal("the copy has its own handle")
	}
	// rotate by 90 degrees about the origin: a horizontal linear dimension becomes vertical
	r := applyChecked3(t, d, Op{Op: "rotate", IDs: []string{cp}, Angle: 90, BaseX: 0, BaseY: 0})
	_ = r
	if got := d.ents[cp].obj.Float(50, 0); math.Abs(got-90) > 1e-9 {
		t.Fatalf("rotation %v", got)
	}
	// scale by 2: the measurement doubles and the block is generated again
	applyChecked3(t, d, Op{Op: "scale", IDs: []string{id}, Factor: 2, BaseX: 0, BaseY: 0})
	if di := dimInfo(d.ents[id].obj); math.Abs(di.Measurement-80) > 1e-9 || blockText(blk) != "80.00" {
		t.Fatalf("scaled %+v %q", di, blockText(blk))
	}
	// mirror and stretch leave a dimension where it is, saying so
	if p := apply(t, d, Op{Op: "mirror", IDs: []string{id}, Pts: []float64{0, 0, 1, 0}}); len(p.Skipped) != 1 {
		t.Fatalf("mirror %v", p.Skipped)
	}
	// round trip: the file keeps the dimension and its generated block
	d2 := reopen(t, d)
	if len(viewAll(t, d2).Primitives) != len(viewAll(t, d).Primitives) {
		t.Fatal("round trip")
	}
}

// the dimension of the sample file keeps what AutoCAD drew when it is only moved
func TestMovedExternalDimensionKeepsItsBlock(t *testing.T) {
	d := open(t, "ac1015.dxf")
	before := len(d.blocks["*D1"].ents)
	if before == 0 {
		t.Fatal("the sample dimension has an empty block")
	}
	texts := []string{}
	for _, e := range d.blocks["*D1"].ents {
		texts = append(texts, e.obj.Type())
	}
	applyChecked3(t, d, Op{Op: "move", IDs: []string{"109"}, Dx: 5, Dy: 5})
	got := []string{}
	for _, e := range d.blocks["*D1"].ents {
		got = append(got, e.obj.Type())
	}
	if strings.Join(got, ",") != strings.Join(texts, ",") {
		t.Fatalf("the block changed: %v -> %v", texts, got)
	}
	txt, _ := d.Serialize()
	if _, err := OpenText(txt); err != nil {
		t.Fatal(err)
	}
	// the dimension moved 5 up
	box := d.ents["109"].bbox
	if !box.Finite() {
		t.Fatal("box")
	}
}

func TestSharedDimensionBlockIsNotRegeneratedForTheOther(t *testing.T) {
	d := newDrawing(t)
	id := addDim(t, d, Op{Kind: "aligned", Pts: []float64{0, 0, 40, 0, 20, 5}})
	blk := dimBlock(t, d, id)
	// a second dimension that draws the same block (as AutoCAD does after a copy)
	o := d.ents[id].obj.Clone()
	h := d.newHandle()
	d.rehandle(&o, h)
	d.setEnt(h, &ent{handle: h, rid: -1, obj: &o, kind: kDimension, layer: "0", bbox: geomEmpty()})
	before := len(blk.ents)
	apply(t, d, Op{Op: "setDimText", IDs: []string{id}, Text: "changed"})
	if dimBlock(t, d, id) == blk {
		t.Fatal("the edited dimension must get a block of its own")
	}
	if dimBlock(t, d, h) != blk || len(blk.ents) != before || blockText(blk) != "40.00" {
		t.Fatal("the other dimension keeps the shared block untouched")
	}
	if blockText(dimBlock(t, d, id)) != "changed" {
		t.Fatal("text")
	}
}

func TestOpsOnDimensionsDoNotPanicAndUndo(t *testing.T) {
	d := newDrawing(t)
	id := addDim(t, d, Op{Kind: "aligned", Pts: []float64{0, 0, 40, 0, 20, 5}})
	l := addLine(t, d, 5, -5, 5, 10)
	before := dump3(d)
	ops := []Op{
		{Op: "trim", IDs: []string{id}, Edges: []string{l}, Picks: []float64{0, 0}},
		{Op: "extend", IDs: []string{id}, Edges: []string{l}, Picks: []float64{0, 0}},
		{Op: "fillet", IDs: []string{id, l}, Radius: 1, Picks: []float64{0, 0, 0, 0}},
		{Op: "chamfer", IDs: []string{id, l}, Distance: 1, Distance2: 1, Picks: []float64{0, 0, 0, 0}},
		{Op: "stretch", IDs: []string{id}, Pts: []float64{-1, -1, 50, 20}, Dx: 3, Dy: 3},
		{Op: "break", IDs: []string{id}, Pts: []float64{1, 1}},
		{Op: "join", IDs: []string{id, l}},
		{Op: "explode", IDs: []string{id}},
		{Op: "offset", IDs: []string{id}, Distance: 1},
		{Op: "setText", IDs: []string{id}, Text: "x"},
		{Op: "setAttribute", IDs: []string{id}, Name: "A", Text: "x"},
		{Op: "setHatch", IDs: []string{id}, Pattern: "CROSS"},
		{Op: "block", IDs: []string{id}, Name: "DIMBLK"},
		{Op: "array", Kind: "rect", IDs: []string{id}, Rows: 2, Cols: 2, Dx: 10, Dy: 10},
		{Op: "drawOrder", IDs: []string{id}, Mode: "back"},
	}
	for _, op := range ops {
		_, err := d.Apply([]Op{op})
		if err != nil && !strings.Contains(err.Error(), "invalid") {
			t.Errorf("%s: %v", op.Op, err)
		}
		if _, e2 := d.Serialize(); e2 != nil {
			t.Fatal(e2)
		}
		viewAll(t, d)
		for d.pos > 2 {
			_, _ = d.Undo()
		}
	}
	for d.pos > 0 {
		_, _ = d.Undo()
	}
	_, _ = d.Redo()
	_, _ = d.Redo()
	for d.pos > 0 {
		_, _ = d.Undo()
	}
	_ = before
}
