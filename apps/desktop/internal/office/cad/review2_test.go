package cad

import (
	"runtime"
	"strings"
	"testing"
	"time"

	"clarae/apps/desktop/internal/office/cad/dxf"
	"clarae/apps/desktop/internal/office/cad/geom"
)

// indexOfPair is the position of the first pair with the code and value (value "" matches any).
func indexOfPair(o *dxf.Object, code int, value string) int {
	for i, p := range o.Pairs {
		if p.Code == code && (value == "" || p.Value == value) {
			return i
		}
	}
	return -1
}

func TestSettersNeverWriteDataBeforeTheSubclassMarkers(t *testing.T) {
	// an object whose header carries the reactors and the extension dictionary (102 groups)
	o := dxf.Object{Pairs: []dxf.Pair{{Code: 0, Value: "LINE"}, {Code: 5, Value: "A"}, {Code: 102, Value: "{ACAD_XDICTIONARY"}, {Code: 360, Value: "B"}, {Code: 102, Value: "}"},
		{Code: 330, Value: "1F"}, {Code: 100, Value: "AcDbEntity"}, {Code: 8, Value: "0"}, {Code: 100, Value: "AcDbLine"}, {Code: 10, Value: "0"}, {Code: 1000, Value: "xd"}}}
	o.Set(62, "3")
	if i, j := indexOfPair(&o, 62, ""), indexOfPair(&o, 100, "AcDbEntity"); i < j {
		t.Fatalf("62 written before the subclass marker: %v", o.Pairs)
	}
	if i := indexOfPair(&o, 62, ""); i > indexOfPair(&o, 1000, "") {
		t.Fatalf("62 written after the extended data: %v", o.Pairs)
	}
	// a spline edited by a grip
	d := openWith(t, "0\nSPLINE\n5\nS1\n102\n{ACAD_XDICTIONARY\n360\nAB\n102\n}\n8\n0\n100\nAcDbEntity\n100\nAcDbSpline\n210\n0\n220\n0\n230\n1\n70\n8\n71\n2\n72\n6\n73\n3\n74\n0\n"+
		"40\n0\n40\n0\n40\n0\n40\n1\n40\n1\n40\n1\n10\n0\n20\n0\n30\n0\n10\n5\n20\n5\n30\n0\n10\n10\n20\n0\n30\n0\n1000\nxd\n1070\n7\n")
	applyChecked(t, d, Op{Op: "setGeometry", IDs: []string{"S1"}, Index: 1, Pts: pk(5, 9)})
	so := d.ents["S1"].obj
	sub, x102, k40, x1000 := indexOfPair(so, 100, "AcDbSpline"), indexOfPair(so, 102, ""), indexOfPair(so, 40, ""), indexOfPair(so, 1000, "")
	ent := indexOfPair(so, 100, "AcDbEntity")
	if x102 >= ent || ent >= sub || sub >= k40 || k40 >= x1000 {
		t.Fatalf("order: %v", so.Pairs)
	}
	if indexOfPair(so, 73, "") < sub || indexOfPair(so, 10, "") < sub {
		t.Fatalf("the counts and points belong to the subclass: %v", so.Pairs)
	}
	if s, _ := splineOf(so); s == nil || !approx(s.Ctrl[1].Y, 9) {
		t.Fatal("the control point moved")
	}
	// and the file reads back
	if d2 := roundTrip(t, d); d2.ents["S1"] == nil {
		t.Fatal("round trip")
	}
}

const modelRecordDoc = "0\nSECTION\n2\nHEADER\n9\n$ACADVER\n1\nAC1015\n0\nENDSEC\n0\nSECTION\n2\nTABLES\n0\nTABLE\n2\nLAYER\n70\n1\n0\nLAYER\n2\n0\n70\n0\n62\n7\n6\nCONTINUOUS\n0\nENDTAB\n" +
	"0\nTABLE\n2\nBLOCK_RECORD\n70\n2\n0\nBLOCK_RECORD\n5\n1F\n2\n*Model_Space\n0\nBLOCK_RECORD\n5\n7F\n2\nB\n0\nENDTAB\n0\nENDSEC\n"

func TestExplodeOwnsTheEntitiesByModelSpace(t *testing.T) {
	d, err := OpenText(modelRecordDoc + "0\nSECTION\n2\nBLOCKS\n0\nBLOCK\n5\nB1\n330\n7F\n8\n0\n2\nB\n70\n0\n10\n0\n20\n0\n" +
		"0\nLINE\n5\nB2\n330\n7F\n8\n0\n10\n0\n20\n0\n11\n4\n21\n0\n0\nENDBLK\n5\nB5\n330\n7F\n8\n0\n0\nENDSEC\n" +
		"0\nSECTION\n2\nENTITIES\n0\nINSERT\n5\nC1\n330\n1F\n8\n0\n2\nB\n10\n1\n20\n1\n0\nENDSEC\n0\nEOF\n")
	if err != nil {
		t.Fatal(err)
	}
	if d.modelBR != "1F" {
		t.Fatalf("model record %q", d.modelBR)
	}
	p := applyChecked(t, d, Op{Op: "explode", IDs: []string{"C1"}})
	if len(p.Added) != 1 {
		t.Fatalf("%+v", p)
	}
	if v := d.ents[p.Added[0]].obj.Str(330, ""); v != "1F" {
		t.Fatalf("the exploded line is owned by %q, not by model space", v)
	}
}

func TestExplodeRefusedHalfwayLeavesNothing(t *testing.T) {
	d, err := OpenText(miniHead + "0\nSECTION\n2\nBLOCKS\n" +
		"0\nBLOCK\n5\nN1\n8\n0\n2\nN\n70\n0\n10\n0\n20\n0\n0\nLINE\n5\nN2\n8\n0\n10\n0\n20\n0\n11\n1\n21\n0\n0\nENDBLK\n5\nN3\n8\n0\n" +
		"0\nBLOCK\n5\nB1\n8\n0\n2\nB\n70\n0\n10\n0\n20\n0\n0\nLINE\n5\nB2\n8\n0\n10\n0\n20\n0\n11\n4\n21\n0\n" +
		"0\nINSERT\n5\nB3\n8\n0\n2\nN\n10\n0\n20\n0\n70\n2\n71\n1\n44\n5\n0\nENDBLK\n5\nB5\n8\n0\n0\nENDSEC\n" +
		"0\nSECTION\n2\nENTITIES\n0\nINSERT\n5\nC1\n8\n0\n2\nB\n10\n0\n20\n0\n41\n1\n42\n-1\n0\nENDSEC\n0\nEOF\n")
	if err != nil {
		t.Fatal(err)
	}
	before := dump(d)
	p := apply(t, d, Op{Op: "explode", IDs: []string{"C1"}})
	if len(p.Skipped) != 1 || len(p.Added) != 0 || d.ents["C1"] == nil || dump(d) != before {
		t.Fatalf("a refused explode leaves the drawing as it was: %+v", p)
	}
}

func TestExplodeAndJoinKeepElevationAndThickness(t *testing.T) {
	d := openWith(t, "0\nLWPOLYLINE\n5\nP1\n8\n0\n100\nAcDbPolyline\n90\n3\n70\n0\n38\n5\n39\n2\n10\n0\n20\n0\n10\n4\n20\n0\n10\n4\n20\n3\n"+
		"0\nLINE\n5\nL1\n8\n0\n39\n2\n10\n0\n20\n0\n30\n5\n11\n3\n21\n0\n31\n5\n"+
		"0\nLINE\n5\nL2\n8\n0\n39\n2\n10\n3\n20\n0\n30\n5\n11\n3\n21\n3\n31\n5\n"+
		"0\nLINE\n5\nL3\n8\n0\n10\n3\n20\n3\n30\n9\n11\n0\n21\n3\n31\n9\n")
	p := applyChecked(t, d, Op{Op: "explode", IDs: []string{"P1"}})
	if len(p.Added) != 2 {
		t.Fatalf("%+v", p)
	}
	for _, id := range p.Added {
		o := d.ents[id].obj
		if !approx(o.Float(30, -1), 5) || !approx(o.Float(31, -1), 5) || !approx(o.Float(39, -1), 2) {
			t.Fatalf("elevation and thickness are lost: %v", o.Pairs)
		}
	}
	// a line at another height is not joined (it would lose its own)
	p = applyChecked(t, d, Op{Op: "join", IDs: []string{"L1", "L2", "L3"}})
	if len(p.Skipped) != 1 || p.Skipped[0] != "L3" || len(p.Added) != 1 {
		t.Fatalf("%+v", p)
	}
	o := d.ents[p.Added[0]].obj
	if o.Type() != "LWPOLYLINE" || !approx(o.Float(38, -1), 5) || !approx(o.Float(39, -1), 2) {
		t.Fatalf("%v", o.Pairs)
	}
	if indexOfPair(o, 38, "") > indexOfPair(o, 10, "") {
		t.Fatalf("elevation comes before the vertices: %v", o.Pairs)
	}
	d2 := openWith(t, "0\nLINE\n5\nL1\n8\n0\n39\n2\n10\n0\n20\n0\n30\n5\n11\n3\n21\n0\n31\n5\n0\nLINE\n5\nL2\n8\n0\n39\n2\n10\n3\n20\n0\n30\n5\n11\n6\n21\n0\n31\n5\n")
	p = apply(t, d2, Op{Op: "join", IDs: []string{"L1", "L2"}})
	lo := d2.ents[p.Added[0]].obj
	if !approx(lo.Float(30, -1), 5) || !approx(lo.Float(31, -1), 5) || !approx(lo.Float(39, -1), 2) {
		t.Fatalf("%v", lo.Pairs)
	}
}

func TestLayersFrozenInViewportsAndRepeatedRecordsAreNotDeleted(t *testing.T) {
	d := New()
	apply(t, d, Op{Op: "layer", Layer: &LayerOp{Action: "new", Name: "VPF"}})
	apply(t, d, Op{Op: "layer", Layer: &LayerOp{Action: "new", Name: "FREE"}})
	vh := d.layerFor("VPF").obj.Handle()
	o, h := d.newObject("VIEWPORT", "AcDbViewport", nil, fp(10, 0), fp(20, 0), fp(30, 0))
	o.Pairs = append(o.Pairs, dxf.Pair{Code: 67, Value: "1"}, dxf.Pair{Code: 331, Value: vh})
	d.setEnt(h, &ent{handle: h, rid: -1, obj: &o, kind: kindOfObject(&o), layer: "0", bbox: geom.EmptyBox(), paper: true})
	_, err := d.Apply([]Op{{Op: "layer", Layer: &LayerOp{Action: "delete", Name: "VPF"}}})
	if err == nil || !strings.HasPrefix(err.Error(), "layer-in-use:") {
		t.Fatalf("a layer frozen in a viewport is in use: %v", err)
	}
	p := apply(t, d, Op{Op: "layer", Layer: &LayerOp{Action: "purge"}})
	if strings.Join(p.Purged, ",") != "FREE" || d.layerFor("VPF") == nil {
		t.Fatalf("purged %v", p.Purged)
	}
	// a repeated record of a layer: deleting the layer would bring the repeated one back
	base, _ := d.Serialize()
	tab := strings.Index(base, "2\nLAYER\n")
	end := strings.Index(base[tab:], "0\nENDTAB") + tab
	i := strings.LastIndex(base[:end], "0\nLAYER\n")
	rec := base[i:end]
	if !strings.Contains(rec, "VPF") {
		t.Fatalf("record %q", rec)
	}
	dup := strings.Replace(rec, " 62\n7\n", " 62\n1\n", 1)
	d2, err := OpenText(base[:end] + dup + base[end:])
	if err != nil {
		t.Fatal(err)
	}
	if len(d2.layerDups) != 1 {
		t.Fatalf("dups %v", d2.layerDups)
	}
	// d2 has the viewport too: free its layer by erasing it
	apply(t, d2, Op{Op: "layer", Layer: &LayerOp{Action: "current", Name: "0"}})
	for h, e := range d2.ents {
		if e.paper {
			d2.setEnt(h, nil)
		}
	}
	_, err = d2.Apply([]Op{{Op: "layer", Layer: &LayerOp{Action: "delete", Name: "VPF"}}})
	if err == nil || !strings.HasPrefix(err.Error(), "layer-protected:") {
		t.Fatalf("%v", err)
	}
	p = apply(t, d2, Op{Op: "layer", Layer: &LayerOp{Action: "purge"}})
	if d2.layerFor("VPF") == nil || len(p.Purged) != 0 {
		t.Fatalf("purged %v", p.Purged)
	}
}

func TestFitSplineIsLinearInMemoryAndTime(t *testing.T) {
	pts := make([]geom.Pt, 4000)
	for i := range pts {
		pts[i] = geom.Pt{X: float64(i), Y: float64(i * i % 17)}
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	start := time.Now()
	s, ok := geom.FitSpline(pts, 3)
	el := time.Since(start)
	runtime.ReadMemStats(&after)
	if !ok || len(s.Ctrl) != 4000 {
		t.Fatal("fit")
	}
	if alloc := after.TotalAlloc - before.TotalAlloc; alloc > 20<<20 {
		t.Fatalf("%d MB allocated for 4000 points", alloc>>20)
	}
	if el > 2*time.Second {
		t.Fatalf("%v", el)
	}
	for _, i := range []int{0, 1999, 3999} {
		lo, hi := s.Domain()
		best := 1e18
		for _, q := range s.Tessellate(4096) {
			best = min(best, q.Dist(pts[i]))
		}
		_, _ = lo, hi
		if best > 0.5 { // the sampling is coarse: only that the curve goes by the point
			t.Fatalf("point %d is %v away", i, best)
		}
	}
}

func TestSplineWithManyFitPointsIsEditedByItsControlPoints(t *testing.T) {
	d := New()
	id := addE(t, d, Op{Type: "spline", Pts: pk(0, 0, 1, 1, 2, 0, 3, 1), Fit: true})
	pts := make([]geom.Pt, maxFitPoints+200)
	for i := range pts {
		pts[i] = geom.Pt{X: float64(i), Y: float64(i % 5)}
	}
	ns, _ := geom.FitSpline(pts, 3)
	o := d.ents[id].obj.Clone()
	setSplineData(&o, ns, pts)
	d.setEnt(id, d.modified(d.ents[id], &o))
	sets, _ := d.Grips([]string{id})
	if len(sets[0].Grips) != len(ns.Ctrl) {
		t.Fatalf("%d grips, %d control points", len(sets[0].Grips), len(ns.Ctrl))
	}
	start := time.Now()
	applyChecked(t, d, Op{Op: "setGeometry", IDs: []string{id}, Index: 7, Pts: pk(7, 30)})
	if time.Since(start) > 2*time.Second {
		t.Fatal("too slow")
	}
	s, fit := splineOf(d.ents[id].obj)
	if s == nil || !approx(s.Ctrl[7].Y, 30) || len(fit) != 0 {
		t.Fatalf("the control point moved and the stale fit points are gone: %v %d", s != nil, len(fit))
	}
}

// setGeometry on the entity types with grips, from drawings as New writes them and with the 102 groups in
// the header (the e2e of M44 drags the end of a plain line).
func TestSetGeometryOnRealDrawings(t *testing.T) {
	d := roundTrip(t, New())
	l := addLine(t, d, 0, 0, 100, 0)
	d = roundTrip(t, d)
	applyChecked(t, d, Op{Op: "setGeometry", IDs: []string{l}, Index: 1, Pts: pk(80, 30)})
	wantLine(t, d, l, 0, 0, 80, 30)
	r, err := d.Measure(MeasureRequest{Kind: MeasureList, IDs: []string{l}})
	if err != nil || !approx(r.Items[0].Numbers["length"], 85.44003745317531) {
		t.Fatalf("%+v %v", r, err)
	}
	h := openWith(t, "0\nLINE\n5\nX1\n102\n{ACAD_XDICTIONARY\n360\nAB\n102\n}\n330\n1F\n8\n0\n100\nAcDbEntity\n100\nAcDbLine\n10\n0\n20\n0\n30\n0\n11\n100\n21\n0\n31\n0\n1000\nxd\n"+
		"0\nCIRCLE\n5\nX2\n102\n{ACAD_REACTORS\n330\nAB\n102\n}\n8\n0\n100\nAcDbEntity\n100\nAcDbCircle\n10\n0\n20\n0\n30\n0\n40\n5\n"+
		"0\nARC\n5\nX3\n102\n{ACAD_REACTORS\n330\nAB\n102\n}\n8\n0\n100\nAcDbEntity\n100\nAcDbCircle\n10\n0\n20\n0\n30\n0\n40\n5\n100\nAcDbArc\n50\n0\n51\n90\n"+
		"0\nLWPOLYLINE\n5\nX4\n102\n{ACAD_REACTORS\n330\nAB\n102\n}\n8\n0\n100\nAcDbEntity\n100\nAcDbPolyline\n90\n2\n70\n0\n10\n0\n20\n0\n10\n5\n20\n0\n"+
		"0\nPOINT\n5\nX5\n102\n{ACAD_REACTORS\n330\nAB\n102\n}\n8\n0\n100\nAcDbEntity\n100\nAcDbPoint\n10\n1\n20\n1\n30\n0\n")
	applyChecked(t, h, Op{Op: "setGeometry", IDs: []string{"X1"}, Index: 1, Pts: pk(80, 30)})
	wantLine(t, h, "X1", 0, 0, 80, 30)
	if v, _ := h.ents["X1"].obj.Get(1000); v != "xd" {
		t.Fatal("extended data kept")
	}
	applyChecked(t, h, Op{Op: "setGeometry", IDs: []string{"X2"}, Index: 1, Pts: pk(0, 9)})
	if !approx(h.ents["X2"].obj.Float(40, 0), 9) {
		t.Fatal("circle")
	}
	applyChecked(t, h, Op{Op: "setGeometry", IDs: []string{"X3"}, Index: 2, Pts: pk(-5, 0)})
	applyChecked(t, h, Op{Op: "setGeometry", IDs: []string{"X4"}, Index: 1, Pts: pk(7, 3)})
	if vs := vertsOf(h, "X4"); !approx(vs[1][0], 7) || !approx(vs[1][1], 3) {
		t.Fatalf("%v", vs)
	}
	applyChecked(t, h, Op{Op: "setGeometry", IDs: []string{"X5"}, Index: 0, Pts: pk(4, 4)})
	if !approx(h.ents["X5"].obj.Float(10, 0), 4) {
		t.Fatal("point")
	}
}
