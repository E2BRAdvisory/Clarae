package cad

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"testing"

	"clarae/apps/desktop/internal/office/cad/dxf"
	"clarae/apps/desktop/internal/office/cad/geom"
)

// dump3 is dump plus what the third wave adds to the model: the blocks (with the entities of each),
// the draw-order keys and the current dimension style.
func dump3(d *Drawing) string {
	var b strings.Builder
	b.WriteString(dump(d))
	var names []string
	for k := range d.blocks {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		blk := d.blocks[k]
		fmt.Fprintf(&b, "\nB %s %v n=%d added=%v", k, blk.base, len(blk.ents), blk.added)
		for _, e := range blk.ents {
			for _, p := range e.obj.Pairs {
				fmt.Fprintf(&b, ";%d=%s", p.Code, p.Value)
			}
		}
	}
	var rids []int
	for r := range d.ord {
		rids = append(rids, r)
	}
	sort.Ints(rids)
	for _, r := range rids {
		fmt.Fprintf(&b, "\nO %d=%v", r, d.ord[r])
	}
	fmt.Fprintf(&b, "\ndim %s", d.dimCur)
	return b.String()
}

// applyChecked3 is applyChecked with dump3: undo restores the whole model, redo repeats the edit and
// the serialized text reopens to the same drawing.
func applyChecked3(t *testing.T, d *Drawing, ops ...Op) Patch {
	t.Helper()
	before := dump3(d)
	p := apply(t, d, ops...)
	mid := dump3(d)
	if _, err := d.Undo(); err != nil {
		t.Fatal(err)
	}
	if dump3(d) != before {
		t.Fatalf("undo does not restore the model:\n%s\n---\n%s", before, dump3(d))
	}
	if _, err := d.Redo(); err != nil {
		t.Fatal(err)
	}
	if dump3(d) != mid {
		t.Fatal("redo does not repeat the edit")
	}
	return p
}

func newDrawing(t *testing.T) *Drawing {
	t.Helper()
	d := New()
	return d
}

func reopen(t *testing.T, d *Drawing) *Drawing {
	t.Helper()
	txt, err := d.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	d2, err := OpenText(txt)
	if err != nil {
		t.Fatalf("the serialized drawing does not open: %v", err)
	}
	return d2
}

func square(t *testing.T, d *Drawing, x0, y0, x1, y1 float64) []string {
	t.Helper()
	return []string{addLine(t, d, x0, y0, x1, y0), addLine(t, d, x1, y0, x1, y1), addLine(t, d, x1, y1, x0, y1), addLine(t, d, x0, y1, x0, y0)}
}

func viewAll(t *testing.T, d *Drawing) ViewportResult {
	t.Helper()
	r, err := d.QueryViewport(ViewportQuery{MinX: -1000, MinY: -1000, MaxX: 1000, MaxY: 1000, PixelsPerUnit: 4})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func ringsOf(t *testing.T, d *Drawing, id string) [][]float64 {
	t.Helper()
	var out [][]float64
	for _, r := range hatchRings(d.ents[id].obj, 1e-3) {
		var f []float64
		for _, p := range r {
			f = append(f, p.X, p.Y)
		}
		out = append(out, f)
	}
	return out
}

func ringArea(r []float64) float64 {
	a := 0.0
	n := len(r) / 2
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		a += r[2*i]*r[2*j+1] - r[2*j]*r[2*i+1]
	}
	return math.Abs(a / 2)
}

// ---- hatches ----

func TestHatchFromClosedEntities(t *testing.T) {
	d := newDrawing(t)
	circ := addE(t, d, Op{Type: "circle", Pts: []float64{0, 0, 5}})
	rect := addE(t, d, Op{Type: "rect", Pts: []float64{20, 0, 30, 10}})
	ell := addE(t, d, Op{Type: "ellipse", Pts: []float64{50, 0, 8, 0, 0.5}})
	spl := addE(t, d, Op{Type: "spline", Pts: []float64{70, 0, 75, 5, 80, 0, 75, -5}, Closed: true})
	line := addLine(t, d, 0, 0, 1, 1)
	p := applyChecked3(t, d, Op{Op: "add", Type: "hatch", IDs: []string{circ, rect, ell, spl, line}})
	if len(p.Added) != 1 || len(p.Skipped) != 1 || p.Skipped[0] != line {
		t.Fatalf("added %v skipped %v", p.Added, p.Skipped)
	}
	h := p.Added[0]
	e := d.ents[h]
	if e.kind != kHatch || e.obj.Int(91, 0) != 4 || e.obj.Int(70, 0) != 1 || e.obj.Str(2, "") != "SOLID" {
		t.Fatalf("hatch %+v", e.obj.Pairs)
	}
	rings := ringsOf(t, d, h)
	if len(rings) != 4 {
		t.Fatalf("rings %d", len(rings))
	}
	if a := ringArea(rings[0]); math.Abs(a-math.Pi*25) > 0.1 {
		t.Fatalf("circle area %v", a)
	}
	if a := ringArea(rings[1]); math.Abs(a-100) > 1e-6 {
		t.Fatalf("rect area %v", a)
	}
	if a := ringArea(rings[2]); math.Abs(a-math.Pi*8*4) > 0.3 {
		t.Fatalf("ellipse area %v", a)
	}
	// the round trip: reopen and compare the boundary
	d2 := reopen(t, d)
	if len(ringsOf(t, d2, h)) != 4 {
		t.Fatal("the hatch does not survive the round trip")
	}
	in := e.obj.Pairs
	out := d2.ents[h].obj.Pairs
	if len(in) != len(out) {
		t.Fatalf("pairs %d != %d", len(in), len(out))
	}
	// drawn as a fill with four rings
	res := viewAll(t, d)
	var fill *RenderPrimitive
	for i, pr := range res.Primitives {
		if pr.ID == h && pr.Kind == KindFill {
			fill = &res.Primitives[i]
		}
	}
	if fill == nil || len(fill.Rings) != 4 {
		t.Fatalf("fill %+v", fill)
	}
}

func TestHatchAroundPointWithIsland(t *testing.T) {
	d := newDrawing(t)
	square(t, d, 0, 0, 100, 100)
	addE(t, d, Op{Type: "circle", Pts: []float64{50, 50, 10}})
	// a line that does not close anything: dangling
	addLine(t, d, 0, 50, 20, 50)
	p := applyChecked3(t, d, Op{Op: "add", Type: "hatch", Pts: []float64{10, 10}, Pattern: "LINES45", PatternScale: ptr(5.0)})
	h := p.Added[0]
	rings := ringsOf(t, d, h)
	if len(rings) != 2 {
		t.Fatalf("want the square and the island, got %d rings", len(rings))
	}
	if a := ringArea(rings[0]); math.Abs(a-10000) > 1e-6 {
		t.Fatalf("outer %v", a)
	}
	if a := ringArea(rings[1]); math.Abs(a-math.Pi*100) > 0.5 {
		t.Fatalf("island %v", a)
	}
	o := d.ents[h].obj
	if o.Int(70, 0) != 0 || o.Str(2, "") != "LINES45" || o.Int(78, 0) != 1 || o.Float(41, 0) != 5 || math.Abs(math.Hypot(o.Float(45, 0), o.Float(46, 0))-5) > 1e-9 {
		t.Fatalf("pattern pairs %+v", o.Pairs)
	}
	// drawn as lines: none of them inside the island
	res := viewAll(t, d)
	n := 0
	for _, pr := range res.Primitives {
		if pr.ID != h {
			continue
		}
		if pr.Kind != KindLine {
			t.Fatalf("a pattern hatch draws lines, got %s", pr.Kind)
		}
		n++
		for _, m := range [][2]float64{{pr.Pts[0], pr.Pts[1]}, {pr.Pts[2], pr.Pts[3]}} {
			if math.Hypot(m[0]-50, m[1]-50) < 9.9 {
				t.Fatalf("a hatch line enters the island: %v", pr.Pts)
			}
		}
	}
	if n < 30 {
		t.Fatalf("only %d pattern lines", n)
	}
	// a point inside the island hatches the island alone
	p2 := apply(t, d, Op{Op: "add", Type: "hatch", Pts: []float64{50, 50}})
	if r := ringsOf(t, d, p2.Added[0]); len(r) != 1 || math.Abs(ringArea(r[0])-math.Pi*100) > 0.5 {
		t.Fatalf("island hatch %v", r)
	}
	// a point outside everything has no boundary
	_, err := d.Apply([]Op{{Op: "add", Type: "hatch", Pts: []float64{500, 500}}})
	if err == nil || !strings.HasPrefix(err.Error(), "hatch-no-boundary") {
		t.Fatalf("err %v", err)
	}
}

func TestHatchAroundPointWithArcsMakesBulges(t *testing.T) {
	d := newDrawing(t)
	// a half disc: a chord and an arc
	addLine(t, d, -10, 0, 10, 0)
	addE(t, d, Op{Type: "arc", Pts: []float64{0, 0, 10, 0, 180}})
	p := apply(t, d, Op{Op: "add", Type: "hatch", Pts: []float64{0, 3}})
	o := d.ents[p.Added[0]].obj
	if o.Int(72, 0) != 1 { // the polyline path has bulges
		t.Fatalf("pairs %+v", o.Pairs)
	}
	rings := ringsOf(t, d, p.Added[0])
	if len(rings) != 1 || math.Abs(ringArea(rings[0])-math.Pi*50) > 0.1 {
		t.Fatalf("half disc area %v", ringArea(rings[0]))
	}
	n := o.Int(93, 0)
	if n > 4 {
		t.Fatalf("the arc must be one bulged segment, got %d vertices", n)
	}
	// reopened, it still has the same area
	d2 := reopen(t, d)
	if r := ringsOf(t, d2, p.Added[0]); len(r) != 1 || math.Abs(ringArea(r[0])-math.Pi*50) > 0.1 {
		t.Fatal("round trip changes the area")
	}
}

func TestHatchAroundPointOfACircleAndOverlaps(t *testing.T) {
	d := newDrawing(t)
	a := addE(t, d, Op{Type: "circle", Pts: []float64{0, 0, 10}})
	addE(t, d, Op{Type: "circle", Pts: []float64{10, 0, 10}})
	_ = a
	// the lens between two circles
	p := apply(t, d, Op{Op: "add", Type: "hatch", Pts: []float64{5, 0}})
	r := ringsOf(t, d, p.Added[0])
	if len(r) != 1 {
		t.Fatalf("rings %d", len(r))
	}
	lens := 2*100*math.Acos(0.5) - 5*math.Sqrt(300)
	if math.Abs(ringArea(r[0])-lens) > 0.3 {
		t.Fatalf("lens %v want %v", ringArea(r[0]), lens)
	}
}

func TestSetHatch(t *testing.T) {
	d := newDrawing(t)
	c := addE(t, d, Op{Type: "circle", Pts: []float64{0, 0, 20}})
	h := apply(t, d, Op{Op: "add", Type: "hatch", IDs: []string{c}, Pattern: "CROSS", PatternScale: ptr(2.0), PatternAngle: ptr(30.0)}).Added[0]
	o := d.ents[h].obj
	if o.Int(78, 0) != 2 || o.Float(52, 0) != 30 || o.Float(41, 0) != 2 {
		t.Fatalf("pairs %+v", o.Pairs)
	}
	// the lines turn by 30 degrees: 30 and 120
	angles := o.Floats(53)
	if len(angles) != 2 || math.Abs(angles[0]-30) > 1e-9 || math.Abs(angles[1]-120) > 1e-9 {
		t.Fatalf("angles %v", angles)
	}
	applyChecked3(t, d, Op{Op: "setHatch", IDs: []string{h}, PatternScale: ptr(4.0)})
	o = d.ents[h].obj
	if o.Float(41, 0) != 4 || math.Abs(math.Hypot(o.Float(45, 0), o.Float(46, 0))-4) > 1e-9 || o.Float(52, 0) != 30 || o.Str(2, "") != "CROSS" {
		t.Fatalf("scale: %+v", o.Pairs)
	}
	applyChecked3(t, d, Op{Op: "setHatch", IDs: []string{h}, Pattern: "BRICKS", PatternAngle: ptr(0.0), Props: &Props{Color: ptr(1)}})
	o = d.ents[h].obj
	if o.Str(2, "") != "BRICKS" || o.Int(78, 0) != 3 || o.Int(62, 0) != 1 {
		t.Fatalf("bricks: %+v", o.Pairs)
	}
	// solid, then back to a pattern
	applyChecked3(t, d, Op{Op: "setHatch", IDs: []string{h}, Pattern: "SOLID"})
	o = d.ents[h].obj
	if o.Int(70, 0) != 1 || o.Index(78, 0) >= 0 || o.Int(91, 0) != 1 {
		t.Fatalf("solid: %+v", o.Pairs)
	}
	if _, err := d.Apply([]Op{{Op: "setHatch", IDs: []string{h}, PatternScale: ptr(2.0)}}); err != nil {
		t.Fatal(err)
	}
	if o = d.ents[h].obj; o.Int(70, 0) != 1 {
		t.Fatal("a solid fill has no scale: it stays solid")
	}
	if _, err := d.Apply([]Op{{Op: "setHatch", IDs: []string{h}, Pattern: "NOPE"}}); err == nil {
		t.Fatal("unknown pattern")
	}
	info, _ := d.Describe([]string{h})
	if info[0].Hatch == nil || !info[0].Hatch.Solid || info[0].Hatch.Loops != 1 {
		t.Fatalf("describe %+v", info[0].Hatch)
	}
	// a non-hatch is skipped
	p := apply(t, d, Op{Op: "setHatch", IDs: []string{c}, Pattern: "DOTS"})
	if len(p.Skipped) != 1 {
		t.Fatalf("skipped %v", p.Skipped)
	}
}

func TestHatchGradientIsKept(t *testing.T) {
	d := openWith(t, "0\nHATCH\n5\nAA\n8\n0\n100\nAcDbHatch\n10\n0\n20\n0\n30\n0\n210\n0\n220\n0\n230\n1\n2\nSOLID\n70\n1\n71\n0\n91\n1\n"+
		"92\n7\n72\n0\n73\n1\n93\n4\n10\n0\n20\n0\n10\n10\n20\n0\n10\n10\n20\n10\n10\n0\n20\n10\n97\n0\n75\n0\n76\n1\n47\n1\n98\n0\n"+
		"450\n1\n451\n0\n460\n0\n461\n0\n452\n0\n462\n1\n453\n2\n463\n0\n63\n5\n421\n255\n463\n1\n63\n2\n421\n65280\n470\nLINEAR\n")
	// moved? no: recolor only; the gradient stays
	apply(t, d, Op{Op: "setProps", IDs: []string{"AA"}, Props: &Props{Color: ptr(3)}})
	o := d.ents["AA"].obj
	if o.Str(470, "") != "LINEAR" || len(o.All(463)) != 2 {
		t.Fatalf("the gradient was lost: %+v", o.Pairs)
	}
	info, _ := d.Describe([]string{"AA"})
	if info[0].Hatch == nil || !info[0].Hatch.Gradient {
		t.Fatalf("describe %+v", info[0].Hatch)
	}
	// a pattern replaces the gradient
	apply(t, d, Op{Op: "setHatch", IDs: []string{"AA"}, Pattern: "HORIZONTAL"})
	o = d.ents["AA"].obj
	if o.Index(450, 0) >= 0 || o.Index(470, 0) >= 0 || o.Int(70, 1) != 0 || o.Int(78, 0) != 1 {
		t.Fatalf("pairs %+v", o.Pairs)
	}
	// the boundary survives
	if r := ringsOf(t, d, "AA"); len(r) != 1 || math.Abs(ringArea(r[0])-100) > 1e-9 {
		t.Fatalf("rings %v", r)
	}
}

func TestHatchPatternsDrawDashes(t *testing.T) {
	d := newDrawing(t)
	c := addE(t, d, Op{Type: "rect", Pts: []float64{0, 0, 40, 20}})
	h := apply(t, d, Op{Op: "add", Type: "hatch", IDs: []string{c}, Pattern: "DOTS", PatternScale: ptr(4.0)}).Added[0]
	res := viewAll(t, d)
	n, long := 0, 0.0
	for _, pr := range res.Primitives {
		if pr.ID == h && pr.Kind == KindLine {
			n++
			long = math.Max(long, math.Hypot(pr.Pts[2]-pr.Pts[0], pr.Pts[3]-pr.Pts[1]))
		}
	}
	if n < 40 || long > 0.5 {
		t.Fatalf("dots: %d lines, longest %v", n, long)
	}
	h2 := apply(t, d, Op{Op: "add", Type: "hatch", IDs: []string{c}, Pattern: "BRICKS", PatternScale: ptr(5.0)}).Added[0]
	res = viewAll(t, d)
	hor, ver := 0, 0
	for _, pr := range res.Primitives {
		if pr.ID == h2 && pr.Kind == KindLine {
			if math.Abs(pr.Pts[1]-pr.Pts[3]) < 1e-9 {
				hor++
			} else if math.Abs(pr.Pts[0]-pr.Pts[2]) < 1e-9 {
				ver++
			}
		}
	}
	if hor < 3 || ver < 6 {
		t.Fatalf("bricks: %d horizontal, %d vertical", hor, ver)
	}
	// every vertical joint is a stroke of one course (5 high), not a full-height line
	for _, pr := range res.Primitives {
		if pr.ID == h2 && pr.Kind == KindLine && math.Abs(pr.Pts[0]-pr.Pts[2]) < 1e-9 && math.Abs(pr.Pts[3]-pr.Pts[1]) > 5+1e-6 {
			t.Fatalf("a joint is longer than a course: %v", pr.Pts)
		}
	}
}

func TestHatchLimits(t *testing.T) {
	d := newDrawing(t)
	if _, err := d.Apply([]Op{{Op: "add", Type: "hatch"}}); err == nil {
		t.Fatal("a hatch needs a boundary")
	}
	c := addE(t, d, Op{Type: "circle", Pts: []float64{0, 0, 5}})
	for _, bad := range []Op{
		{Op: "add", Type: "hatch", IDs: []string{c}, Pattern: "NOPE"},
		{Op: "add", Type: "hatch", IDs: []string{c}, Pattern: "CROSS", PatternScale: ptr(0.0)},
		{Op: "add", Type: "hatch", IDs: []string{c}, Pattern: "CROSS", PatternScale: ptr(math.NaN())},
		{Op: "add", Type: "hatch", IDs: []string{"nope"}},
		{Op: "add", Type: "hatch", Pts: []float64{math.Inf(1), 0}},
	} {
		if _, err := d.Apply([]Op{bad}); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
}

// ---- blocks ----

func TestBlockInsertAttributes(t *testing.T) {
	d := newDrawing(t)
	ids := square(t, d, 0, 0, 10, 10)
	// the attribute definition goes straight into the file text: the editor has no op for it
	src, _ := d.Serialize()
	_ = src
	p := applyChecked3(t, d, Op{Op: "block", Name: "BOX", IDs: ids, BaseX: 0, BaseY: 0})
	if len(p.Added) != 0 || !p.Blocks {
		t.Fatalf("patch %+v", p)
	}
	in, _ := d.Info()
	if len(in.Blocks) != 1 || in.Blocks[0].Name != "BOX" || in.Blocks[0].Entities != 4 || !in.Blocks[0].Bounds.Valid || in.Blocks[0].Bounds.MaxX != 10 {
		t.Fatalf("blocks %+v", in.Blocks)
	}
	if d.modelEntities() != 4 {
		t.Fatal("keep: the originals stay")
	}
	// convert
	d2 := newDrawing(t)
	ids2 := square(t, d2, 5, 5, 15, 15)
	p2 := applyChecked3(t, d2, Op{Op: "block", Name: "SQ", IDs: ids2, BaseX: 5, BaseY: 5, Mode: "convert"})
	if len(p2.Added) != 1 || d2.modelEntities() != 1 {
		t.Fatalf("convert: %v %d", p2.Added, d2.modelEntities())
	}
	ins := d2.ents[p2.Added[0]]
	if ins.kind != kInsert || ins.obj.Str(2, "") != "SQ" || ins.obj.Float(10, 0) != 5 {
		t.Fatalf("insert %+v", ins.obj.Pairs)
	}
	// the drawing looks the same: the four lines, at the same places
	res := viewAll(t, d2)
	lines := 0
	for _, pr := range res.Primitives {
		if pr.Kind == KindLine {
			lines++
			for i := 0; i < 4; i += 2 {
				if pr.Pts[i] < 5-1e-9 || pr.Pts[i] > 15+1e-9 {
					t.Fatalf("line out of place %v", pr.Pts)
				}
			}
		}
	}
	if lines != 4 {
		t.Fatalf("lines %d", lines)
	}
	// delete
	d3 := newDrawing(t)
	ids3 := square(t, d3, 0, 0, 1, 1)
	apply(t, d3, Op{Op: "block", Name: "GONE", IDs: ids3, Mode: "delete"})
	if d3.modelEntities() != 0 || d3.blocks["GONE"] == nil {
		t.Fatal("delete")
	}
	// errors
	for _, bad := range []Op{
		{Op: "block", Name: "*X", IDs: ids},
		{Op: "block", Name: "A<B", IDs: ids},
		{Op: "block", Name: "", IDs: ids},
		{Op: "block", Name: "OK2", IDs: []string{"nope"}},
		{Op: "block", Name: "OK3", IDs: ids, Mode: "weird"},
	} {
		if _, err := d.Apply([]Op{bad}); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
	if _, err := d.Apply([]Op{{Op: "block", Name: "box", IDs: ids}}); err == nil || !strings.HasPrefix(err.Error(), "block-exists") {
		t.Fatalf("duplicate name: %v", err)
	}
}

const attDefs = "0\nATTDEF\n5\nD1\n330\nB0\n100\nAcDbEntity\n8\n0\n100\nAcDbText\n10\n1\n20\n1\n30\n0\n40\n2\n1\nDEFAULT\n50\n0\n100\nAcDbAttributeDefinition\n280\n0\n3\nName?\n2\nNAME\n70\n0\n" +
	"0\nATTDEF\n5\nD2\n330\nB0\n100\nAcDbEntity\n8\n0\n100\nAcDbText\n10\n1\n20\n4\n30\n0\n40\n2\n1\nconst\n50\n0\n100\nAcDbAttributeDefinition\n280\n0\n3\nk\n2\nCONST\n70\n2\n"

// withAttBlock is a drawing with a block "TAG" (a line and two attribute definitions, one constant)
// read from text.
func withAttBlock(t *testing.T) *Drawing {
	t.Helper()
	d0 := newDrawing(t)
	src, err := d0.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	blk := "0\nBLOCK\n5\nB1\n330\nB0\n100\nAcDbEntity\n8\n0\n100\nAcDbBlockBegin\n2\nTAG\n70\n2\n10\n0\n20\n0\n30\n0\n3\nTAG\n1\n\n" +
		"0\nLINE\n5\nL1\n330\nB0\n8\n0\n10\n0\n20\n0\n30\n0\n11\n5\n21\n0\n31\n0\n" + attDefs + "0\nENDBLK\n5\nB2\n330\nB0\n100\nAcDbEntity\n8\n0\n100\nAcDbBlockEnd\n"
	i := strings.Index(src, "BLOCKS\n")
	j := strings.Index(src[i:], "0\nENDSEC")
	src = src[:i+j] + blk + src[i+j:]
	d, err := OpenText(src)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestInsertWithAttributesAndSetAttribute(t *testing.T) {
	d := withAttBlock(t)
	in, _ := d.Info()
	if len(in.Blocks) != 1 || in.Blocks[0].Name != "TAG" || len(in.Blocks[0].Attributes) != 2 || in.Blocks[0].Attributes[0].Tag != "NAME" ||
		in.Blocks[0].Attributes[0].Prompt != "Name?" || !in.Blocks[0].Attributes[1].Constant {
		t.Fatalf("blocks %+v", in.Blocks)
	}
	p := applyChecked3(t, d, Op{Op: "insert", Name: "tag", Pts: []float64{100, 50}, Factor: 2, Angle: 90, Attributes: map[string]string{"name": "Bob"}})
	if len(p.Added) != 1 {
		t.Fatal(p.Added)
	}
	id := p.Added[0]
	o := d.ents[id].obj
	if o.Int(66, 0) != 1 || len(o.Sub) != 2 || o.Sub[0].Type() != "ATTRIB" || o.Sub[1].Type() != "SEQEND" {
		t.Fatalf("insert %+v sub %d", o.Pairs, len(o.Sub))
	}
	at := o.Sub[0]
	if at.Str(2, "") != "NAME" || at.Str(1, "") != "Bob" || at.Float(40, 0) != 4 {
		t.Fatalf("attrib %+v", at.Pairs)
	}
	// the attribute definition (1,1) in the block goes through scale 2 and 90 degrees: (100-2, 50+2)
	if math.Abs(at.Float(10, 0)-98) > 1e-9 || math.Abs(at.Float(20, 0)-52) > 1e-9 || math.Abs(at.Float(50, 0)-90) > 1e-9 {
		t.Fatalf("attrib position %+v", at.Pairs)
	}
	info, _ := d.Describe([]string{id})
	if len(info[0].Attributes) != 1 || info[0].Attributes[0].Tag != "NAME" || info[0].Attributes[0].Value != "Bob" {
		t.Fatalf("describe %+v", info[0].Attributes)
	}
	// drawn: the line, the constant attribute definition as text of the block, and the attribute text
	res := viewAll(t, d)
	texts := map[string]bool{}
	for _, pr := range res.Primitives {
		if pr.Kind == KindText {
			texts[pr.Text] = true
		}
	}
	if !texts["Bob"] || !texts["const"] || texts["DEFAULT"] {
		t.Fatalf("texts %v", texts)
	}
	applyChecked3(t, d, Op{Op: "setAttribute", IDs: []string{id}, Name: "Name", Text: "Alice"})
	if d.ents[id].obj.Sub[0].Str(1, "") != "Alice" {
		t.Fatal("setAttribute")
	}
	// no such tag: skipped
	if p := apply(t, d, Op{Op: "setAttribute", IDs: []string{id}, Name: "NOPE", Text: "x"}); len(p.Skipped) != 1 {
		t.Fatalf("skipped %v", p.Skipped)
	}
	// the default value is used when the attribute is not given
	p = apply(t, d, Op{Op: "insert", Name: "TAG", Pts: []float64{0, 0}})
	if d.ents[p.Added[0]].obj.Sub[0].Str(1, "") != "DEFAULT" {
		t.Fatal("default value")
	}
	// round trip: the insert keeps its attribute
	d2 := reopen(t, d)
	i2, _ := d2.Describe([]string{id})
	if len(i2[0].Attributes) != 1 || i2[0].Attributes[0].Value != "Alice" {
		t.Fatalf("round trip %+v", i2[0].Attributes)
	}
	for _, bad := range []Op{
		{Op: "insert", Name: "NOPE", Pts: []float64{0, 0}},
		{Op: "insert", Name: "TAG"},
		{Op: "insert", Name: "TAG", Pts: []float64{0, 0}, Factor: math.NaN()},
		{Op: "insert", Name: "*Model_Space", Pts: []float64{0, 0}},
		{Op: "setAttribute", IDs: []string{id}},
	} {
		if _, err := d.Apply([]Op{bad}); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
}

func TestBlockRoundTripWritesRecordAndEnds(t *testing.T) {
	d := newDrawing(t)
	ids := square(t, d, 0, 0, 10, 10)
	apply(t, d, Op{Op: "block", Name: "BOX", IDs: ids, BaseX: 2, BaseY: 3, Mode: "convert"})
	txt, err := d.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	f, err := dxf.Parse(txt, dxf.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	var rec, begin, end *dxf.Object
	for _, o := range f.Section("TABLES").Objects {
		if o.Type() == "BLOCK_RECORD" && o.Str(2, "") == "BOX" {
			rec = &o
		}
	}
	for _, o := range f.Section("BLOCKS").Objects {
		if o.Type() == "BLOCK" && o.Str(2, "") == "BOX" {
			begin = &o
		}
		if o.Type() == "ENDBLK" && begin != nil && end == nil {
			end = &o
		}
	}
	if rec == nil || begin == nil || end == nil {
		t.Fatal("the block has no record or no BLOCK/ENDBLK")
	}
	if begin.Str(330, "") != rec.Handle() || end.Str(330, "") != rec.Handle() || begin.Float(10, 0) != 2 || begin.Float(20, 0) != 3 {
		t.Fatalf("begin %+v rec %+v", begin.Pairs, rec.Pairs)
	}
	// the table count matches the records
	for _, o := range f.Section("TABLES").Objects {
		if o.Type() == "TABLE" && o.Str(2, "") == "BLOCK_RECORD" {
			n := 0
			for _, r := range f.Section("TABLES").Objects {
				if r.Type() == "BLOCK_RECORD" {
					n++
				}
			}
			if o.Int(70, 0) != n {
				t.Fatalf("table count %d, records %d", o.Int(70, 0), n)
			}
		}
	}
	// handles are unique across the file
	seen := map[string]bool{}
	for _, s := range f.Sections {
		if s.Name == "HEADER" {
			continue
		}
		for _, o := range s.Objects {
			if h := o.Str(5, ""); h != "" && o.Type() != "TABLE" {
				if seen[h] {
					t.Fatalf("duplicate handle %s (%s)", h, o.Type())
				}
				seen[h] = true
			}
		}
	}
	// reopened, it draws the same
	d2 := reopen(t, d)
	if len(viewAll(t, d2).Primitives) != len(viewAll(t, d).Primitives) {
		t.Fatal("round trip draws differently")
	}
	in, _ := d2.Info()
	if len(in.Blocks) != 1 || in.Blocks[0].Entities != 4 || in.Blocks[0].BaseX != 2 {
		t.Fatalf("blocks %+v", in.Blocks)
	}
	// undo of the creation leaves the file without the block
	_, _ = d.Undo()
	txt2, _ := d.Serialize()
	if strings.Contains(txt2, "BOX") {
		t.Fatal("the block is still in the file after undo")
	}
}

// ---- arrays ----

func TestRectArray(t *testing.T) {
	d := newDrawing(t)
	l := addLine(t, d, 0, 0, 1, 0)
	c := addE(t, d, Op{Type: "circle", Pts: []float64{5, 5, 1}})
	p := applyChecked3(t, d, Op{Op: "array", Kind: "rect", IDs: []string{l, c}, Rows: 3, Cols: 4, Dx: 10, Dy: -7})
	if len(p.Added) != 22 || d.modelEntities() != 24 {
		t.Fatalf("added %d, total %d", len(p.Added), d.modelEntities())
	}
	// the copy at row 2, column 3 of the line
	found := false
	for _, id := range p.Added {
		if e := d.ents[id]; e.kind == kLine {
			g := lineAt(d, id)
			if approx(g[0], 30) && approx(g[1], -14) && approx(g[2], 31) && approx(g[3], -14) {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("the last copy is not where it belongs")
	}
	// the original is untouched
	wantLine(t, d, l, 0, 0, 1, 0)
	// not associative: plain entities, with their own handles
	if d.ents[p.Added[0]].obj.Type() != "LINE" {
		t.Fatal("copies are plain entities")
	}
	// an unsupported entity goes to Skipped once
	p = apply(t, d, Op{Op: "array", Kind: "rect", IDs: []string{"nope"}, Rows: 2, Cols: 3, Dx: 1, Dy: 1})
	if len(p.Skipped) != 1 {
		t.Fatalf("skipped %v", p.Skipped)
	}
	for _, bad := range []Op{
		{Op: "array", Kind: "rect", IDs: []string{l}, Rows: 1000, Cols: 1000, Dx: 1},
		{Op: "array", Kind: "rect", IDs: []string{l}, Rows: -1, Cols: 2},
		{Op: "array", Kind: "rect", IDs: []string{l}, Rows: 2, Cols: 2, Dx: math.NaN()},
		{Op: "array", Kind: "tri", IDs: []string{l}},
		{Op: "array", Kind: "polar", IDs: []string{l}, Count: 1},
		{Op: "array", Kind: "polar", IDs: []string{l}, Count: 100000},
		{Op: "array", Kind: "rect", Rows: 2, Cols: 2},
	} {
		if _, err := d.Apply([]Op{bad}); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
}

func TestPolarArray(t *testing.T) {
	d := newDrawing(t)
	c := addE(t, d, Op{Type: "circle", Pts: []float64{10, 0, 1}})
	l := addLine(t, d, 10, 0, 12, 0)
	p := applyChecked3(t, d, Op{Op: "array", Kind: "polar", IDs: []string{c, l}, Count: 4, BaseX: 0, BaseY: 0, RotateItems: true})
	if len(p.Added) != 6 {
		t.Fatalf("added %d", len(p.Added))
	}
	// 360 / 4 = 90 degrees apart: the circles are at (0,10), (-10,0), (0,-10)
	var centers [][2]float64
	var lines [][4]float64
	for _, id := range p.Added {
		switch d.ents[id].kind {
		case kCircle:
			centers = append(centers, [2]float64{d.ents[id].obj.Float(10, 0), d.ents[id].obj.Float(20, 0)})
		case kLine:
			lines = append(lines, lineAt(d, id))
		}
	}
	for i, w := range [][2]float64{{0, 10}, {-10, 0}, {0, -10}} {
		if !approx(centers[i][0], w[0]) || !approx(centers[i][1], w[1]) {
			t.Fatalf("centres %v", centers)
		}
	}
	// a rotated line turns with the array: the first copy goes from (0,10) up to (0,12)
	if g := lines[0]; !approx(g[0], 0) || !approx(g[1], 10) || !approx(g[2], 0) || !approx(g[3], 12) {
		t.Fatalf("rotated line %v", lines[0])
	}
	// without rotation the line keeps its direction and only moves with the centre of the selection
	d2 := newDrawing(t)
	l2 := addLine(t, d2, 10, 0, 12, 0)
	p2 := apply(t, d2, Op{Op: "array", Kind: "polar", IDs: []string{l2}, Count: 3, Angle: 180})
	g := lineAt(d2, p2.Added[0]) // 90 degrees: the middle of the line is at (0, 11)
	if !approx(g[0], -1) || !approx(g[1], 11) || !approx(g[2], 1) || !approx(g[3], 11) {
		t.Fatalf("unrotated line %v", g)
	}
	if g := lineAt(d2, p2.Added[1]); !approx(g[0], -12) || !approx(g[2], -10) {
		t.Fatalf("last line %v", g)
	}
}

// ---- draw order ----

func order(t *testing.T, d *Drawing) []string {
	t.Helper()
	return viewAll(t, d).Visible
}

func TestDrawOrder(t *testing.T) {
	d := newDrawing(t)
	a := addLine(t, d, 0, 0, 1, 0)
	b := addLine(t, d, 0, 1, 1, 1)
	c := addLine(t, d, 0, 2, 1, 2)
	e := addLine(t, d, 0, 3, 1, 3)
	eq := func(got []string, want ...string) {
		t.Helper()
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Fatalf("order %v, want %v", got, want)
		}
	}
	eq(order(t, d), a, b, c, e)
	p := applyChecked3(t, d, Op{Op: "drawOrder", IDs: []string{a}, Mode: "front"})
	if !p.Reordered {
		t.Fatal("Reordered")
	}
	eq(order(t, d), b, c, e, a)
	applyChecked3(t, d, Op{Op: "drawOrder", IDs: []string{e, c}, Mode: "back"})
	eq(order(t, d), c, e, b, a) // the two keep their order among themselves: c was below e
	applyChecked3(t, d, Op{Op: "drawOrder", IDs: []string{a}, Mode: "below", Ref: e})
	eq(order(t, d), c, a, e, b)
	applyChecked3(t, d, Op{Op: "drawOrder", IDs: []string{c}, Mode: "above", Ref: e})
	eq(order(t, d), a, e, c, b)
	// two at once go above, in order
	applyChecked3(t, d, Op{Op: "drawOrder", IDs: []string{b, a}, Mode: "above", Ref: e})
	eq(order(t, d), e, a, b, c)
	// a new entity is on top of everything
	n := addLine(t, d, 0, 4, 1, 4)
	eq(order(t, d), e, a, b, c, n)
	// the file is written in draw order and reads back the same
	d2 := reopen(t, d)
	if got := order(t, d2); len(got) != 5 {
		t.Fatalf("reopened %v", got)
	} else {
		// handles are kept: compare by geometry (y of the line)
		var ys []float64
		for _, h := range got {
			ys = append(ys, d2.ents[h].obj.Float(20, 0))
		}
		want := []float64{3, 0, 1, 2, 4}
		for i := range want {
			if ys[i] != want[i] {
				t.Fatalf("reopened order %v want %v", ys, want)
			}
		}
	}
	// the pointers of undo hold across many steps
	for i := 0; i < 6; i++ {
		_, _ = d.Undo()
	}
	eq(order(t, d), a, b, c, e)
	// errors
	for _, bad := range []Op{
		{Op: "drawOrder", IDs: []string{a}, Mode: "up"},
		{Op: "drawOrder", IDs: []string{a}, Mode: "above"},
		{Op: "drawOrder", IDs: []string{a}, Mode: "above", Ref: a},
		{Op: "drawOrder", Mode: "front"},
	} {
		if _, err := d.Apply([]Op{bad}); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
}

func TestDrawOrderManyBelowKeepsPrecision(t *testing.T) {
	d := newDrawing(t)
	a := addLine(t, d, 0, 0, 1, 0)
	addLine(t, d, 0, 1, 1, 1)
	var extra []string
	for i := 0; i < 60; i++ {
		extra = append(extra, addLine(t, d, 0, float64(2+i), 1, float64(2+i)))
	}
	// squeeze the same entity between a and b again and again: the keys halve each time
	for i := 0; i < 60; i++ {
		apply(t, d, Op{Op: "drawOrder", IDs: []string{extra[i]}, Mode: "above", Ref: a})
	}
	got := order(t, d)
	if got[0] != a {
		t.Fatalf("a stays first: %v", got[:3])
	}
	seen := map[float64]bool{}
	for rid := range d.byRid {
		if d.byRid[rid] != nil {
			k := d.drawKey(rid)
			if seen[k] {
				t.Fatalf("two entities share the key %v", k)
			}
			seen[k] = true
		}
	}
	pos := map[string]int{}
	for i, h := range got {
		pos[h] = i
	}
	for i := 0; i+1 < 60; i++ {
		if pos[extra[i]] < pos[extra[i+1]] { // each new one went right above a: below the previous ones
			t.Fatalf("order of the squeezed entities is wrong at %d", i)
		}
	}
}

func TestSortEntsTableIsReadAndRewritten(t *testing.T) {
	d := newDrawing(t)
	a := addLine(t, d, 0, 0, 1, 0)
	b := addLine(t, d, 0, 1, 1, 1)
	c := addLine(t, d, 0, 2, 1, 2)
	src, _ := d.Serialize()
	// a table that puts c under a and b: sort handles 1 (c), 2 (a), 3 (b)
	tbl := "0\nSORTENTSTABLE\n5\nF001\n330\nF000\n100\nAcDbSortentsTable\n330\n" + d.modelBR + "\n331\n" + c + "\n5\n1\n331\n" + a + "\n5\n2\n331\n" + b + "\n5\n3\n"
	i := strings.LastIndex(src, "0\nENDSEC")
	src = src[:i] + tbl + src[i:]
	d2, err := OpenText(src)
	if err != nil {
		t.Fatal(err)
	}
	got := order(t, d2)
	if strings.Join(got, ",") != strings.Join([]string{c, a, b}, ",") {
		t.Fatalf("order %v", got)
	}
	// nothing changed: the table is written as it was (the file is unedited)
	if txt, _ := d2.Serialize(); txt != src {
		t.Fatal("an unedited drawing must keep its bytes")
	}
	// reorder: b to the back; the table lists every entity in the new order
	apply(t, d2, Op{Op: "drawOrder", IDs: []string{b}, Mode: "back"})
	txt, _ := d2.Serialize()
	d3, err := OpenText(txt)
	if err != nil {
		t.Fatal(err)
	}
	if got := order(t, d3); strings.Join(got, ",") != strings.Join([]string{b, c, a}, ",") {
		t.Fatalf("reopened order %v", got)
	}
	// the table is one object, with an entry for each of the three
	f, _ := dxf.Parse(txt, dxf.Limits{})
	n := 0
	for _, o := range f.Section("OBJECTS").Objects {
		if o.Type() == "SORTENTSTABLE" {
			n++
			if len(o.All(331)) != 3 {
				t.Fatalf("entries %v", o.Pairs)
			}
		}
	}
	if n != 1 {
		t.Fatalf("%d tables", n)
	}
}

func TestHatchTransforms(t *testing.T) {
	d := newDrawing(t)
	r := addE(t, d, Op{Type: "rect", Pts: []float64{0, 0, 10, 4}})
	c := addE(t, d, Op{Type: "circle", Pts: []float64{5, 2, 1}})
	h := apply(t, d, Op{Op: "add", Type: "hatch", IDs: []string{r, c}, Pattern: "CROSS", PatternScale: ptr(2.0), PatternAngle: ptr(10.0)}).Added[0]
	rings0 := ringsOf(t, d, h)
	// move
	applyChecked3(t, d, Op{Op: "move", IDs: []string{h, r, c}, Dx: 30, Dy: -5})
	rings1 := ringsOf(t, d, h)
	for i := range rings0 {
		for k := 0; k < len(rings0[i]); k += 2 {
			if math.Abs(rings1[i][k]-rings0[i][k]-30) > 1e-6 || math.Abs(rings1[i][k+1]-rings0[i][k+1]+5) > 1e-6 {
				t.Fatalf("ring %d moved wrongly", i)
			}
		}
	}
	// rotate by 90 about (0,0) and scale by 3 about (0,0): the area grows 9 times, the pattern with it
	applyChecked3(t, d, Op{Op: "rotate", IDs: []string{h}, Angle: 90, BaseX: 0, BaseY: 0})
	o := d.ents[h].obj
	if a := o.Floats(53); math.Abs(a[0]-100) > 1e-9 || math.Abs(a[1]-190) > 1e-9 || math.Abs(o.Float(52, 0)-100) > 1e-9 {
		t.Fatalf("pattern angles %v", a)
	}
	applyChecked3(t, d, Op{Op: "scale", IDs: []string{h}, Factor: 3, BaseX: 0, BaseY: 0})
	o = d.ents[h].obj
	if math.Abs(o.Float(41, 0)-6) > 1e-9 || math.Abs(math.Hypot(o.Float(45, 0), o.Float(46, 0))-6) > 1e-9 {
		t.Fatalf("pattern scale %+v", o.Pairs)
	}
	rings2 := ringsOf(t, d, h)
	if math.Abs(ringArea(rings2[0])-9*ringArea(rings0[0])) > 1e-6 || math.Abs(ringArea(rings2[1])-9*ringArea(rings0[1])) > 0.2 {
		t.Fatalf("areas %v %v", ringArea(rings2[0]), ringArea(rings0[0]))
	}
	// the pattern lines drawn after the transforms are the same as drawing the pattern at the new scale and angle
	d2 := newDrawing(t)
	r2 := addE(t, d2, Op{Type: "rect", Pts: []float64{0, 0, 10, 4}})
	h2 := apply(t, d2, Op{Op: "add", Type: "hatch", IDs: []string{r2}, Pattern: "LINES45", PatternScale: ptr(1.0)}).Added[0]
	apply(t, d2, Op{Op: "rotate", IDs: []string{h2}, Angle: 45, BaseX: 3, BaseY: 1})
	if a := d2.ents[h2].obj.Floats(53); math.Abs(a[0]-90) > 1e-9 {
		t.Fatalf("angle %v", a)
	}
	// the hatch is still in the file after the round trip
	d3 := reopen(t, d)
	if len(ringsOf(t, d3, h)) != 2 {
		t.Fatal("round trip")
	}
	// copy and a mirror (which a hatch does not follow: skipped)
	p := apply(t, d, Op{Op: "copy", IDs: []string{h}, Dx: 1, Dy: 1})
	if len(p.Added) != 1 || d.ents[p.Added[0]].kind != kHatch {
		t.Fatalf("copy %v", p.Added)
	}
	if p := apply(t, d, Op{Op: "mirror", IDs: []string{h}, Pts: []float64{0, 0, 1, 0}}); len(p.Skipped) != 1 {
		t.Fatalf("mirror %v", p.Skipped)
	}
}

func TestWave3OnFilesOfOtherVersions(t *testing.T) {
	for _, name := range []string{"r12.dxf", "ac1015.dxf"} {
		d := open(t, name)
		ids := []string{addLine(t, d, 0, 0, 10, 0), addLine(t, d, 10, 0, 10, 10), addLine(t, d, 10, 10, 0, 0)}
		p := applyChecked3(t, d,
			Op{Op: "add", Type: "hatch", Pts: []float64{7, 3}},
			Op{Op: "block", Name: "WAVE3", IDs: ids[:2], BaseX: 1, BaseY: 2, Mode: "convert"},
			Op{Op: "add", Type: "dimension", Kind: "aligned", Pts: []float64{0, 0, 10, 0, 5, -2}},
			Op{Op: "drawOrder", IDs: ids[2:3], Mode: "front"})
		_ = p
		d2 := reopen(t, d)
		in1, _ := d.Info()
		in2, _ := d2.Info()
		if in1.Entities != in2.Entities || len(in2.Blocks) != len(in1.Blocks) || !strings.HasPrefix(in2.Version, "AC10") {
			t.Fatalf("%s: %+v / %+v", name, in1, in2)
		}
		if len(viewAll(t, d2).Primitives) != len(viewAll(t, d).Primitives) {
			t.Fatalf("%s: round trip draws differently", name)
		}
	}
}

func TestFailedApplyLeavesNoBlockNorDimension(t *testing.T) {
	d := newDrawing(t)
	ids := square(t, d, 0, 0, 10, 10)
	before := dump3(d)
	_, err := d.Apply([]Op{
		{Op: "block", Name: "TMP", IDs: ids, Mode: "convert"},
		{Op: "add", Type: "dimension", Kind: "aligned", Pts: []float64{0, 0, 10, 0, 5, 5}},
		{Op: "drawOrder", IDs: ids[:1], Mode: "back"},
		{Op: "setHatch", IDs: ids, Pattern: "NOPE"},
	})
	if err == nil {
		t.Fatal("the last op is invalid")
	}
	if dump3(d) != before || len(d.addedBlocks) != 0 || d.blocks["TMP"] != nil {
		t.Fatal("a failed Apply left something behind")
	}
	txt, _ := d.Serialize()
	if strings.Contains(txt, "TMP") || strings.Contains(txt, "*D1") {
		t.Fatal("the file has what was reverted")
	}
	// and the next one works as if nothing had happened
	apply(t, d, Op{Op: "block", Name: "TMP", IDs: ids, Mode: "convert"})
	if d.blocks["TMP"] == nil {
		t.Fatal("block")
	}
}

// the offset of a pattern line (45/46) is a vector in the world, as AutoCAD writes it
func TestHatchPatternOffsetIsAWorldVector(t *testing.T) {
	// the ANSI31 sample of AutoCAD: lines at 45 degrees 3.175 apart
	src := hatchDoc(pairs(0, "HATCH", 5, "A1", 8, "0", 10, "0", 20, "0", 30, "0", 210, "0", 220, "0", 230, "1", 2, "ANSI31", 70, "0", 71, "0",
		91, "1", 92, "7", 72, "0", 73, "1", 93, "4", 10, "0", 20, "0", 10, "30", 20, "0", 10, "30", 20, "30", 10, "0", 20, "30", 97, "0",
		75, "0", 76, "1", 52, "0", 41, "1", 77, "0", 78, "1", 53, "45", 43, "0", 44, "0", 45, "-2.2450640303", 46, "2.2450640303", 79, "0", 98, "0"))
	d, err := OpenText(src)
	if err != nil {
		t.Fatal(err)
	}
	lines, solid := hatchPattern(d.ents["A1"].obj)
	if solid || len(lines) != 1 || math.Abs(lines[0].dy-3.175) > 1e-6 || math.Abs(lines[0].dx) > 1e-6 {
		t.Fatalf("pattern %+v", lines)
	}
	// drawn: the perpendicular distance between neighbouring lines is 3.175
	res := viewAll(t, d)
	var offs []float64
	for _, pr := range res.Primitives {
		if pr.ID == "A1" && pr.Kind == KindLine {
			offs = append(offs, (pr.Pts[0]+pr.Pts[1])/math.Sqrt2*0+(pr.Pts[1]-pr.Pts[0])/math.Sqrt2)
		}
	}
	sort.Float64s(offs)
	if len(offs) < 10 {
		t.Fatalf("%d lines", len(offs))
	}
	for i := 1; i < len(offs); i++ {
		if math.Abs(offs[i]-offs[i-1]-3.175) > 1e-6 {
			t.Fatalf("spacing %v", offs[i]-offs[i-1])
		}
	}
}

func TestHatchPatternOffsetIsWrittenRotatedAndRoundTrips(t *testing.T) {
	d := newDrawing(t)
	c := addE(t, d, Op{Type: "rect", Pts: []float64{0, 0, 30, 20}})
	h := apply(t, d, Op{Op: "add", Type: "hatch", IDs: []string{c}, Pattern: "VERTICAL"}).Added[0]
	o := d.ents[h].obj
	if math.Abs(o.Float(45, 9)+1) > 1e-9 || math.Abs(o.Float(46, 9)) > 1e-9 || o.Float(53, 0) != 90 {
		t.Fatalf("vertical: 45=%v 46=%v 53=%v", o.Float(45, 9), o.Float(46, 9), o.Float(53, 0))
	}
	h2 := apply(t, d, Op{Op: "add", Type: "hatch", IDs: []string{c}, Pattern: "LINES45", PatternScale: ptr(3.175)}).Added[0]
	o2 := d.ents[h2].obj
	if math.Abs(o2.Float(45, 0)+2.2450640303) > 1e-6 || math.Abs(o2.Float(46, 0)-2.2450640303) > 1e-6 {
		t.Fatalf("45 degrees: %v %v", o2.Float(45, 0), o2.Float(46, 0))
	}
	// what is read back is what was written: same local offsets, same drawing
	for _, id := range []string{h, h2} {
		a, _ := hatchPattern(d.ents[id].obj)
		d2 := reopen(t, d)
		b, _ := hatchPattern(d2.ents[id].obj)
		if len(a) != 1 || len(b) != 1 || math.Abs(a[0].dy-b[0].dy) > 1e-9 || math.Abs(a[0].dx-b[0].dx) > 1e-9 {
			t.Fatalf("round trip %v %v", a, b)
		}
		if len(viewAll(t, d2).Primitives) != len(viewAll(t, d).Primitives) {
			t.Fatal("round trip draws differently")
		}
	}
	// spacing of the vertical lines is 1 even when the pattern is turned by 30 degrees
	h3 := apply(t, d, Op{Op: "add", Type: "hatch", IDs: []string{c}, Pattern: "VERTICAL", PatternAngle: ptr(30.0)}).Added[0]
	if l, _ := hatchPattern(d.ents[h3].obj); math.Abs(l[0].dy-1) > 1e-9 || math.Abs(l[0].dx) > 1e-9 {
		t.Fatalf("turned pattern %+v", l)
	}
	// a transform turns the offset vector with the lines
	apply(t, d, Op{Op: "rotate", IDs: []string{h}, Angle: 90, BaseX: 0, BaseY: 0})
	o = d.ents[h].obj
	if math.Abs(o.Float(45, 9)) > 1e-9 || math.Abs(o.Float(46, 9)+1) > 1e-9 {
		t.Fatalf("rotated offset %v %v", o.Float(45, 9), o.Float(46, 9))
	}
	apply(t, d, Op{Op: "scale", IDs: []string{h}, Factor: 2, BaseX: 0, BaseY: 0})
	if math.Abs(d.ents[h].obj.Float(46, 9)+2) > 1e-9 {
		t.Fatal("scaled offset")
	}
}

func TestHatchSplineFitDataGroupDependsOnVersion(t *testing.T) {
	for _, ver := range []string{"AC1015", "AC1021", "AC1024", "AC1032"} {
		d := newDrawing(t)
		d.version = ver
		if got := d.writeVersion(); got != ver {
			t.Fatalf("write version %s", got)
		}
		s := addE(t, d, Op{Type: "spline", Pts: []float64{0, 0, 5, 5, 10, 0, 5, -5}, Closed: true})
		h := apply(t, d, Op{Op: "add", Type: "hatch", IDs: []string{s}}).Added[0]
		o := d.ents[h].obj
		// the 97 groups: the source-objects count of the path always, the fit-data count from R2010 on
		want := 1
		if dxf.VersionNumber(ver) >= 1024 {
			want = 2
		}
		if n := len(o.All(97)); n != want {
			t.Fatalf("%s: %d groups 97, want %d", ver, n, want)
		}
	}
}

func TestTransformHatchTurnsSplineTangents(t *testing.T) {
	o := dxf.Object{Pairs: dxfPairsOf(0, "HATCH", 10, "0", 20, "0", 30, "0", 91, "1", 92, "1", 93, "1", 72, "4", 94, "3", 73, "0", 74, "0", 95, "0", 96, "0",
		97, "1", 11, "1", 21, "2", 12, "1", 22, "0", 13, "0", 23, "1", 97, "0", 75, "0", 76, "1", 98, "0")}
	if !transformHatch(&o, geom.Rotate(math.Pi/2, geom.Pt{})) {
		t.Fatal("transform")
	}
	if math.Abs(o.Float(12, 9)) > 1e-9 || math.Abs(o.Float(22, 9)-1) > 1e-9 || math.Abs(o.Float(13, 9)+1) > 1e-9 || math.Abs(o.Float(23, 9)) > 1e-9 {
		t.Fatalf("tangents %+v", o.Pairs)
	}
	// the fit point (11) is a point, turned too
	if math.Abs(o.Float(11, 9)+2) > 1e-9 || math.Abs(o.Float(21, 9)-1) > 1e-9 {
		t.Fatalf("fit point %v %v", o.Float(11, 9), o.Float(21, 9))
	}
}

func dxfPairsOf(kv ...any) []dxf.Pair {
	var out []dxf.Pair
	for i := 0; i+1 < len(kv); i += 2 {
		out = append(out, dxf.Pair{Code: kv[i].(int), Value: kv[i+1].(string)})
	}
	return out
}
