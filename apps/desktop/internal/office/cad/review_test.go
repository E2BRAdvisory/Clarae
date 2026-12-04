package cad

import (
	"math"
	"strings"
	"testing"
	"time"

	"clarae/apps/desktop/internal/office/cad/dxf"
)

// injectEntities puts the DXF text of some entities at the end of the ENTITIES section.
func injectEntities(t *testing.T, src, ents string) string {
	t.Helper()
	i := strings.Index(src, "ENTITIES\n")
	if i < 0 {
		t.Fatal("no ENTITIES")
	}
	j := strings.Index(src[i:], "  0\nENDSEC")
	if j < 0 {
		j = strings.Index(src[i:], "0\nENDSEC")
	}
	if j < 0 {
		t.Fatal("no ENDSEC")
	}
	return src[:i+j] + ents + src[i+j:]
}

func openWith(t *testing.T, ents string) *Drawing {
	t.Helper()
	base, err := New().Serialize()
	if err != nil {
		t.Fatal(err)
	}
	d, err := OpenText(injectEntities(t, base, ents))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// ---- the budget of a query (nested MINSERT) ----

func nestedMinsertDrawing(t *testing.T) (*Drawing, int) {
	t.Helper()
	d0 := New()
	if _, err := d0.Apply([]Op{{Op: "layer", Layer: &LayerOp{Action: "new", Name: "HID"}}, {Op: "layer", Layer: &LayerOp{Action: "visible", Name: "HID", Visible: ptr(false)}}}); err != nil {
		t.Fatal(err)
	}
	src, err := d0.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	blk := func(name, body string) string {
		return "0\nBLOCK\n8\n0\n2\n" + name + "\n70\n0\n10\n0\n20\n0\n30\n0\n" + body + "0\nENDBLK\n8\n0\n"
	}
	minsert := func(of string) string {
		return "0\nINSERT\n8\n0\n2\n" + of + "\n10\n0\n20\n0\n30\n0\n70\n100\n71\n100\n44\n0\n45\n0\n"
	}
	blocks := blk("B0", "0\nLINE\n8\nHID\n10\n0\n20\n0\n30\n0\n11\n1\n21\n1\n31\n0\n") + blk("B1", minsert("B0")) + blk("B2", minsert("B1"))
	i := strings.Index(src, "BLOCKS\n")
	j := strings.Index(src[i:], "0\nENDSEC")
	src = src[:i+j] + blocks + src[i+j:]
	src = injectEntities(t, src, "0\nINSERT\n5\nAA\n8\n0\n2\nB2\n10\n0\n20\n0\n30\n0\n")
	d, err := OpenText(src)
	if err != nil {
		t.Fatal(err)
	}
	return d, len(src)
}

// timed fails when f does not return within limit (the walk it guards would take minutes).
func timed(t *testing.T, what string, limit time.Duration, f func()) time.Duration {
	t.Helper()
	done := make(chan struct{})
	start := time.Now()
	go func() { f(); close(done) }()
	select {
	case <-done:
		return time.Since(start)
	case <-time.After(limit):
		t.Fatalf("%s did not return in %v", what, limit)
		return 0
	}
}

func TestNestedMinsertIsBudgeted(t *testing.T) {
	d, size := nestedMinsertDrawing(t)
	if size > 8<<10 {
		t.Fatalf("the fixture is %d bytes", size)
	}
	var res ViewportResult
	el := timed(t, "QueryViewport", 10*time.Second, func() {
		res, _ = d.QueryViewport(ViewportQuery{MinX: -1, MinY: -1, MaxX: 2, MaxY: 2, PixelsPerUnit: 300})
	})
	t.Logf("QueryViewport of %d bytes took %v", size, el)
	if !res.Truncated {
		t.Error("the walk of 10^8 hidden instances is not reported as truncated")
	}
	if len(res.Primitives) != 0 {
		t.Errorf("%d primitives from entities that are all hidden", len(res.Primitives))
	}
	timed(t, "Pick", 10*time.Second, func() { _, _ = d.Pick(0.5, 0.5, 0.1) })
	var svg string
	timed(t, "ExportSVG", 10*time.Second, func() { svg, _ = d.ExportSVG() })
	if !strings.Contains(svg, "truncated") {
		t.Error("the SVG of a truncated walk does not say so")
	}
	timed(t, "Close", 2*time.Second, func() { _ = d.Close() })
}

// ---- rehandle: the owners of the sub-objects of a copy ----

func TestCopyPolylineOwners(t *testing.T) {
	br := New().modelBR
	ents := "0\nPOLYLINE\n5\nAA\n330\n" + br + "\n100\nAcDbEntity\n8\n0\n100\nAcDb2dPolyline\n66\n1\n10\n0\n20\n0\n30\n0\n70\n0\n" +
		"0\nVERTEX\n5\nAB\n330\nAA\n100\nAcDbEntity\n8\n0\n100\nAcDbVertex\n100\nAcDb2dVertex\n10\n0\n20\n0\n30\n0\n" +
		"0\nVERTEX\n5\nAC\n330\nAA\n100\nAcDbEntity\n8\n0\n100\nAcDbVertex\n100\nAcDb2dVertex\n10\n10\n20\n0\n30\n0\n" +
		"0\nSEQEND\n5\nAD\n330\nAA\n100\nAcDbEntity\n8\n0\n"
	d := openWith(t, ents)
	if d.ents["AA"] == nil || len(d.ents["AA"].obj.Sub) != 3 {
		t.Fatalf("fixture not parsed: %+v", d.ents["AA"])
	}
	p, err := d.Apply([]Op{{Op: "copy", IDs: []string{"AA"}, Dx: 5, Dy: 5}})
	if err != nil || len(p.Added) != 1 {
		t.Fatalf("copy: %v %+v", err, p)
	}
	nh := p.Added[0]
	for _, s := range d.ents[nh].obj.Sub {
		if o := s.Str(330, ""); o != nh {
			t.Errorf("%s %s of the copy is owned by %s, want %s", s.Type(), s.Handle(), o, nh)
		}
	}
	for _, s := range d.ents["AA"].obj.Sub { // the original is untouched
		if o := s.Str(330, ""); o != "AA" {
			t.Errorf("%s of the original is owned by %s", s.Type(), o)
		}
	}
}

// ---- new layers ----

func TestNewLayerOldVersionGetsOwnHandle(t *testing.T) {
	for _, ver := range []string{"AC1012", "AC1014"} {
		src := strings.Replace(sample(t, "ac1015.dxf"), "AC1015", ver, 1)
		d, err := OpenText(src)
		if err != nil {
			t.Fatal(err)
		}
		if info, _ := d.Info(); info.ReadOnly {
			t.Fatalf("%s read-only: %s", ver, info.Reason)
		}
		if _, err := d.Apply([]Op{{Op: "layer", Layer: &LayerOp{Action: "new", Name: "NEWL"}}}); err != nil {
			t.Fatal(err)
		}
		l0 := d.layers[d.layerIdx["0"]].obj.Handle()
		ln := d.layers[d.layerIdx["NEWL"]].obj.Handle()
		if ln == "" || l0 == ln {
			t.Errorf("%s: the new layer has the handle %q of layer 0 (%q)", ver, ln, l0)
		}
	}
}

func TestNewLayerOwnsNothingOfLayer0(t *testing.T) {
	d := open(t, "ac1015.dxf")
	l0 := d.layers[d.layerIdx["0"]].obj
	extra := []dxf.Pair{{Code: 102, Value: "{ACAD_REACTORS"}, {Code: 330, Value: "FFF1"}, {Code: 102, Value: "}"},
		{Code: 102, Value: "{ACAD_XDICTIONARY"}, {Code: 360, Value: "FFF0"}, {Code: 102, Value: "}"}}
	l0.Pairs = append(l0.Pairs[:2:2], append(extra, l0.Pairs[2:]...)...)
	l0.Pairs = append(l0.Pairs, dxf.Pair{Code: 1001, Value: "AcAecLayerStandard"}, dxf.Pair{Code: 1005, Value: "FFF2"})
	if _, err := d.Apply([]Op{{Op: "layer", Layer: &LayerOp{Action: "new", Name: "NEWL"}}}); err != nil {
		t.Fatal(err)
	}
	nl := d.layers[d.layerIdx["NEWL"]].obj
	for _, c := range []int{360, 1001, 1005} {
		if v, ok := nl.Get(c); ok {
			t.Errorf("the new layer carries %d %q of layer 0", c, v)
		}
	}
	for _, p := range nl.Pairs {
		if p.Code == 102 || p.Value == "FFF1" {
			t.Errorf("the new layer carries the group %d %q of layer 0", p.Code, p.Value)
		}
	}
	if d.layers[d.layerIdx["0"]].obj.Str(360, "") != "FFF0" {
		t.Error("layer 0 lost its extension dictionary")
	}
}

// ---- repeated LAYER records ----

func TestRepeatedLayerRecordSurvivesTableRewrite(t *testing.T) {
	base, err := New().Serialize()
	if err != nil {
		t.Fatal(err)
	}
	// a second record named "0", as some tools write
	i := strings.Index(base, "0\nLAYER\n")
	if i < 0 {
		t.Fatal("no LAYER record")
	}
	j := strings.Index(base[i+2:], "0\nLAYER\n")
	end := strings.Index(base[i+2:], "0\nENDTAB")
	if j < 0 || j > end {
		j = end
	}
	rec := base[i : i+2+j]
	dup := strings.Replace(rec, " 62\n7\n", " 62\n1\n", 1)
	if dup == rec {
		t.Fatalf("could not build the duplicate from %q", rec)
	}
	d, err := OpenText(base[:i+2+j] + dup + base[i+2+j:])
	if err != nil {
		t.Fatal(err)
	}
	if len(d.layerDups) != 1 {
		t.Fatalf("the repeated record is not tracked: %v", d.layerDups)
	}
	if _, err := d.Apply([]Op{{Op: "layer", Layer: &LayerOp{Action: "new", Name: "NEWL"}}}); err != nil {
		t.Fatal(err)
	}
	out, err := d.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	f, err := dxf.Parse(out, dxf.Limits{MaxBytes: MaxBytes})
	if err != nil {
		t.Fatal(err)
	}
	var recs []dxf.Object
	table := ""
	var tableCount int
	for _, o := range f.Section("TABLES").Objects {
		switch o.Type() {
		case "TABLE":
			table = strings.ToUpper(o.Str(2, ""))
			if table == "LAYER" {
				tableCount = o.Int(70, -1)
			}
		case "ENDTAB":
			table = ""
		case "LAYER":
			if table == "LAYER" {
				recs = append(recs, o)
			}
		}
	}
	if len(recs) != 3 || tableCount != 3 {
		t.Fatalf("the table has %d records, declares %d, want 3 (layer 0, the repeated one, the new layer)", len(recs), tableCount)
	}
	n0 := 0
	for _, r := range recs {
		if r.Str(2, "") == "0" {
			n0++
		}
	}
	if n0 != 2 {
		t.Errorf("%d records named 0 after the rewrite, want 2", n0)
	}
}

// ---- OCS ----

func mirroredCircle() string {
	return "0\nCIRCLE\n5\nAA\n8\n0\n100\nAcDbCircle\n10\n5\n20\n0\n30\n0\n40\n1\n210\n0\n220\n0\n230\n-1\n"
}

func TestMirroredCircleIsDrawnInTheWorld(t *testing.T) {
	d := openWith(t, mirroredCircle())
	res, err := d.QueryViewport(bigView())
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, p := range res.Primitives {
		if p.ID == "AA" {
			found = true
			if !near(p.Pts[0], -5) || !near(p.Pts[1], 0) {
				t.Errorf("a circle with extrusion (0,0,-1) and OCS centre (5,0) is at WCS (-5,0); drawn at (%v,%v)", p.Pts[0], p.Pts[1])
			}
		}
	}
	if !found {
		t.Fatal("not drawn")
	}
	if b := d.ents["AA"].bbox; !near(b.MinX, -6) || !near(b.MaxX, -4) {
		t.Errorf("box %+v, want x in [-6,-4]", b)
	}
	hits, _ := d.Pick(-5, 1, 0.1)
	if len(hits) != 1 || hits[0].ID != "AA" {
		t.Errorf("pick at the rim in the world: %+v", hits)
	}
	if hits, _ := d.Pick(5, 1, 0.1); len(hits) != 0 {
		t.Errorf("pick at the OCS position hits %+v", hits)
	}
	sn, _ := d.Snap(-5.05, 0, []string{SnapCenter}, 0.2)
	if !sn.Found || !near(sn.X, -5) {
		t.Errorf("center snap %+v", sn)
	}
	info, _ := d.Describe([]string{"AA"})
	if len(info) != 1 || !near(info[0].Pts[0], -5) || !info[0].Editable || info[0].Reason != "" {
		t.Errorf("describe %+v", info)
	}
}

func TestMirroredCircleEditsWriteOCSCoordinates(t *testing.T) {
	d := openWith(t, mirroredCircle())
	// WCS (-5,0) moved by (+2,+3) is WCS (-3,3), which is OCS (3,3)
	if _, err := d.Apply([]Op{{Op: "move", IDs: []string{"AA"}, Dx: 2, Dy: 3}}); err != nil {
		t.Fatal(err)
	}
	o := d.ents["AA"].obj
	if !near(o.Float(10, 99), 3) || !near(o.Float(20, 99), 3) {
		t.Errorf("stored centre (%v,%v), want (3,3)", o.Float(10, 99), o.Float(20, 99))
	}
	if o.Float(230, 0) != -1 {
		t.Error("the extrusion changed")
	}
	// rotation by 90 degrees about the origin: WCS (-3,3) -> (-3,-3), OCS (3,-3)
	if _, err := d.Apply([]Op{{Op: "rotate", IDs: []string{"AA"}, Angle: 90}}); err != nil {
		t.Fatal(err)
	}
	o = d.ents["AA"].obj
	if !near(o.Float(10, 99), 3) || !near(o.Float(20, 99), -3) {
		t.Errorf("rotated: stored centre (%v,%v), want (3,-3)", o.Float(10, 99), o.Float(20, 99))
	}
	res, _ := d.QueryViewport(bigView())
	for _, p := range res.Primitives {
		if p.ID == "AA" && (!near(p.Pts[0], -3) || !near(p.Pts[1], -3)) {
			t.Errorf("drawn at (%v,%v), want (-3,-3)", p.Pts[0], p.Pts[1])
		}
	}
	// scale by 2 about the origin, then a copy: both stay consistent with the world
	if _, err := d.Apply([]Op{{Op: "scale", IDs: []string{"AA"}, Factor: 2}}); err != nil {
		t.Fatal(err)
	}
	p, err := d.Apply([]Op{{Op: "copy", IDs: []string{"AA"}, Dx: 1, Dy: 0}})
	if err != nil || len(p.Added) != 1 {
		t.Fatalf("copy %v %+v", err, p)
	}
	res, _ = d.QueryViewport(bigView())
	got := map[string][]float64{}
	for _, pr := range res.Primitives {
		got[pr.ID] = pr.Pts
	}
	if v := got["AA"]; !near(v[0], -6) || !near(v[1], -6) || !near(v[2], 2) {
		t.Errorf("scaled: %v", v)
	}
	if v := got[p.Added[0]]; !near(v[0], -5) || !near(v[1], -6) {
		t.Errorf("copy: %v", v)
	}
	// the file round-trips
	out, err := d.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	d2, err := OpenText(out)
	if err != nil {
		t.Fatal(err)
	}
	if b := d2.ents["AA"].bbox; !near(b.MinX, -8) || !near(b.MaxX, -4) {
		t.Errorf("reopened box %+v", b)
	}
}

func TestMirroredCircleOffsetIsInTheWorld(t *testing.T) {
	d := openWith(t, mirroredCircle())
	p, err := d.Apply([]Op{{Op: "offset", IDs: []string{"AA"}, Distance: 1}})
	if err != nil || len(p.Added) != 1 {
		t.Fatalf("offset %v %+v", err, p)
	}
	o := d.ents[p.Added[0]].obj
	if !near(o.Float(10, 99), -5) || !near(o.Float(40, 0), 2) {
		t.Errorf("the offset circle is at (%v,%v) r=%v, want (-5,0) r=2", o.Float(10, 99), o.Float(20, 99), o.Float(40, 0))
	}
}

func TestMirroredArcAndPolylineAreDrawnInTheWorld(t *testing.T) {
	ents := "0\nARC\n5\nA1\n8\n0\n100\nAcDbCircle\n10\n0\n20\n0\n30\n0\n40\n2\n100\nAcDbArc\n50\n0\n51\n90\n210\n0\n220\n0\n230\n-1\n" +
		"0\nLWPOLYLINE\n5\nA2\n8\n0\n100\nAcDbPolyline\n90\n2\n70\n0\n10\n1\n20\n1\n10\n4\n20\n1\n210\n0\n220\n0\n230\n-1\n" +
		"0\nTEXT\n5\nA3\n8\n0\n100\nAcDbText\n10\n3\n20\n3\n30\n0\n40\n1\n1\nhello\n50\n0\n100\nAcDbText\n210\n0\n220\n0\n230\n-1\n"
	d := openWith(t, ents)
	res, _ := d.QueryViewport(bigView())
	by := byID(res.Primitives)
	// the OCS quarter circle from 0 to 90 degrees is, in the world, the one from 90 to 180
	a := by["A1"][0]
	if a.Kind != KindArc || !near(geom2Norm(a.Pts[3]), math.Pi/2) || !near(geom2Norm(a.Pts[4]), math.Pi) {
		t.Errorf("arc %+v", a)
	}
	pl := by["A2"][0]
	if !near(pl.Pts[0], -1) || !near(pl.Pts[2], -4) {
		t.Errorf("polyline %+v", pl.Pts)
	}
	tx := by["A3"][0]
	if !near(tx.Pts[0], -3) || !near(tx.Pts[1], 3) || !near(geom2Norm(tx.Pts[3]), math.Pi) {
		t.Errorf("text %+v", tx.Pts)
	}
	if b := d.ents["A2"].bbox; !near(b.MinX, -4) || !near(b.MaxX, -1) {
		t.Errorf("polyline box %+v", b)
	}
	// the polyline moves by (+1,+1) in the world: stored x decreases
	if _, err := d.Apply([]Op{{Op: "move", IDs: []string{"A2", "A3"}, Dx: 1, Dy: 1}}); err != nil {
		t.Fatal(err)
	}
	if xs := d.ents["A2"].obj.Floats(10); !near(xs[0], 0) || !near(xs[1], 3) {
		t.Errorf("stored xs %v, want [0 3]", xs)
	}
	if !near(d.ents["A3"].obj.Float(10, 99), 2) {
		t.Errorf("stored text x %v, want 2", d.ents["A3"].obj.Float(10, 99))
	}
}

func geom2Norm(a float64) float64 {
	a = math.Mod(a, 2*math.Pi)
	if a < 0 {
		a += 2 * math.Pi
	}
	return a
}

func TestMirroredEllipseKeepsItsArc(t *testing.T) {
	// extrusion (0,0,-1): the parameter runs clockwise seen from above, so from 0 to 90 degrees
	// it covers the quarter that is below the major axis
	ents := "0\nELLIPSE\n5\nE1\n8\n0\n100\nAcDbEllipse\n10\n0\n20\n0\n30\n0\n11\n4\n21\n0\n31\n0\n210\n0\n220\n0\n230\n-1\n40\n0.5\n41\n0\n42\n1.5707963267948966\n"
	d := openWith(t, ents)
	b := d.ents["E1"].bbox
	if !(b.MinY < -1.9) || b.MaxY > 1e-9 || !near(b.MaxX, 4) {
		t.Errorf("box %+v: the quarter must lie below the major axis", b)
	}
	if info, _ := d.Describe([]string{"E1"}); !info[0].Editable {
		t.Error("a mirrored ellipse is editable: its coordinates are in the world")
	}
}

func TestOtherExtrusionIsDrawnButNotEdited(t *testing.T) {
	// extrusion along X: the OCS is rotated; drawn as the plan view allows, kept as it is
	ents := "0\nCIRCLE\n5\nAA\n8\n0\n100\nAcDbCircle\n10\n5\n20\n0\n30\n0\n40\n1\n210\n1\n220\n0\n230\n0\n" +
		"0\nMTEXT\n5\nAB\n8\n0\n100\nAcDbMText\n10\n0\n20\n0\n30\n0\n40\n2\n1\nhi\n210\n0\n220\n0\n230\n-1\n"
	d := openWith(t, ents)
	res, err := d.QueryViewport(bigView())
	if err != nil {
		t.Fatal(err)
	}
	if len(byID(res.Primitives)["AA"]) == 0 {
		t.Error("the entity with an oblique extrusion is not drawn")
	}
	before := d.ents["AA"].obj.Clone()
	p, err := d.Apply([]Op{{Op: "move", IDs: []string{"AA", "AB"}, Dx: 1, Dy: 1}})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Skipped) != 2 {
		t.Errorf("skipped %v, want both", p.Skipped)
	}
	if got := d.ents["AA"].obj; got.Float(10, 99) != before.Float(10, 99) {
		t.Error("the entity was moved")
	}
	info, _ := d.Describe([]string{"AA", "AB"})
	for _, in := range info {
		if in.Editable || in.Reason != ReasonExtrusion {
			t.Errorf("%s: editable=%v reason=%q", in.ID, in.Editable, in.Reason)
		}
	}
}
