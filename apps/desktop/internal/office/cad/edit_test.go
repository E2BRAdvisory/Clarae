package cad

import (
	"errors"
	"strings"
	"testing"

	"clarae/apps/desktop/internal/office/cad/dxf"
)

func apply(t *testing.T, d *Drawing, ops ...Op) Patch {
	t.Helper()
	p, err := d.Apply(ops)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func ptr[T any](v T) *T { return &v }

func TestAddMoveUndoRedoSerializeReopen(t *testing.T) {
	d := open(t, "ac1015.dxf")
	_, _ = d.QueryViewport(bigView())
	p := apply(t, d, Op{Op: "add", Type: "line", Pts: []float64{1, 1, 11, 1}})
	if len(p.Added) != 1 || len(p.Upserted) != 1 || p.Upserted[0].Kind != KindLine || !p.Dirty || !p.CanUndo {
		t.Fatalf("patch %+v", p)
	}
	id := p.Added[0]
	if id == "" || d.ents[id] == nil {
		t.Fatal("no handle")
	}
	if d.seed <= 0x200 {
		t.Fatal("handles must come from HANDSEED")
	}
	p = apply(t, d, Op{Op: "move", IDs: []string{id, "101"}, Dx: 5, Dy: 7})
	if len(p.Upserted) != 2 {
		t.Fatalf("patch %+v", p)
	}
	pr := byID(p.Upserted)[id][0]
	if pr.Pts[0] != 6 || pr.Pts[1] != 8 {
		t.Fatalf("moved line %v", pr.Pts)
	}
	// undo the move, then redo
	p, _ = d.Undo()
	if byID(p.Upserted)[id][0].Pts[0] != 1 {
		t.Fatalf("undo %+v", p.Upserted)
	}
	p, _ = d.Redo()
	if byID(p.Upserted)[id][0].Pts[0] != 6 {
		t.Fatal("redo")
	}
	text, err := d.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	// the unknown entity, its extended data, the CLASSES and the OBJECTS survive
	for _, want := range []string{"WIPEOUT", "keep me", "AcDbWipeout", "ACAD_GROUP", "1070\n7\n"} {
		if !strings.Contains(text, want) {
			t.Errorf("lost %q", want)
		}
	}
	d2, err := OpenText(text)
	if err != nil {
		t.Fatal(err)
	}
	e := d2.ents[id]
	if e == nil || e.obj.Float(10, 0) != 6 || e.obj.Float(11, 0) != 16 {
		t.Fatalf("reopened line %v", e)
	}
	if got := d2.ents["101"].obj.Float(10, 0); got != 55 {
		t.Fatalf("circle center %v", got)
	}
	// every untouched entity serializes with the very same pairs
	for _, h := range []string{"100", "102", "103", "104", "105", "106", "107", "108", "109", "10A", "10B", "10C", "10D"} {
		a, b := d.ents[h], d2.ents[h]
		if a == nil || b == nil || len(a.obj.Pairs) != len(b.obj.Pairs) {
			t.Fatalf("entity %s", h)
		}
		for i := range a.obj.Pairs {
			if a.obj.Pairs[i] != b.obj.Pairs[i] {
				t.Fatalf("entity %s pair %d differs", h, i)
			}
		}
	}
	// the version stays
	if !strings.Contains(text, "AC1015") {
		t.Fatal("version")
	}
}

func TestTransforms(t *testing.T) {
	d := open(t, "ac1015.dxf")
	apply(t, d, Op{Op: "rotate", IDs: []string{"100", "102", "104", "106"}, BaseX: 0, BaseY: 0, Angle: 90})
	l := d.ents["100"].obj
	if !near(l.Float(11, 0), 0) || !near(l.Float(21, 0), 100) {
		t.Fatalf("line %v", l.Pairs)
	}
	arc := d.ents["102"].obj
	if !near(arc.Float(50, 0), 90) || !near(arc.Float(51, 0), 180) || !near(arc.Float(10, 0), -50) {
		t.Fatalf("arc %v", arc.Pairs)
	}
	if !near(d.ents["104"].obj.Float(50, 0), 90) || !near(d.ents["106"].obj.Float(50, 0), 90) {
		t.Fatal("text and insert rotate")
	}
	apply(t, d, Op{Op: "scale", IDs: []string{"101", "103", "106"}, BaseX: 0, BaseY: 0, Factor: 2})
	if !near(d.ents["101"].obj.Float(40, 0), 50) || !near(d.ents["101"].obj.Float(10, 0), 100) {
		t.Fatal("circle scale")
	}
	if xs := d.ents["103"].obj.Floats(10); !near(xs[2], 60) {
		t.Fatalf("polyline %v", xs)
	}
	if !near(d.ents["106"].obj.Float(41, 0), 2) {
		t.Fatal("insert scale")
	}
	// the bulge does not change
	if !near(d.ents["103"].obj.Float(42, 0), 0.5) {
		t.Fatal("bulge")
	}
}

func TestCopyEraseAndLockedLayer(t *testing.T) {
	d := open(t, "ac1015.dxf")
	p := apply(t, d, Op{Op: "copy", IDs: []string{"100"}, Dx: 0, Dy: 10})
	if len(p.Added) != 1 || p.Added[0] == "100" {
		t.Fatal("copy needs a new handle")
	}
	if d.ents["100"].obj.Float(21, 0) != 0 {
		t.Fatal("the original moved")
	}
	apply(t, d, Op{Op: "erase", IDs: []string{p.Added[0]}})
	if d.ents[p.Added[0]] != nil {
		t.Fatal("erased entity still there")
	}
	apply(t, d, Op{Op: "layer", Layer: &LayerOp{Action: "lock", Name: "WALLS", Locked: ptr(true)}})
	p = apply(t, d, Op{Op: "move", IDs: []string{"101", "100"}, Dx: 1})
	if len(p.Skipped) != 1 || p.Skipped[0] != "101" {
		t.Fatalf("a locked layer must refuse the edit: %+v", p)
	}
}

func TestApplyIsAtomic(t *testing.T) {
	d := open(t, "ac1015.dxf")
	_, err := d.Apply([]Op{{Op: "move", IDs: []string{"100"}, Dx: 1}, {Op: "add", Type: "circle", Pts: []float64{0, 0, -1}}})
	if err == nil {
		t.Fatal("a negative radius must fail")
	}
	if d.ents["100"].obj.Float(10, 0) != 0 {
		t.Fatal("the first op was not rolled back")
	}
	if in, _ := d.Info(); in.Dirty {
		t.Fatal("a failed Apply must leave the drawing clean")
	}
	for _, op := range []Op{
		{Op: "add", Type: "line", Pts: []float64{0, 0, 1e300, 1}},
		{Op: "move", IDs: []string{"100"}, Dx: 1e300},
		{Op: "scale", IDs: []string{"100"}, Factor: -1},
		{Op: "setProps", IDs: []string{"100"}, Props: &Props{Layer: ptr("NOPE")}},
		{Op: "bogus"},
	} {
		if _, err := d.Apply([]Op{op}); err == nil {
			t.Errorf("op %+v must be rejected", op)
		}
	}
}

func TestOffset(t *testing.T) {
	d := open(t, "ac1015.dxf")
	p := apply(t, d, Op{Op: "offset", IDs: []string{"100"}, Distance: 5, ThruX: ptr(50.0), ThruY: ptr(-3.0)})
	n := d.ents[p.Added[0]].obj
	if !near(n.Float(20, 0), -5) || !near(n.Float(21, 0), -5) {
		t.Fatalf("line offset %v", n.Pairs)
	}
	p = apply(t, d, Op{Op: "offset", IDs: []string{"101"}, Distance: 5, ThruX: ptr(50.0), ThruY: ptr(50.0)})
	if got := d.ents[p.Added[0]].obj.Float(40, 0); !near(got, 20) {
		t.Fatalf("inner circle offset %v", got)
	}
	if _, err := d.Apply([]Op{{Op: "offset", IDs: []string{"101"}, Distance: 30, ThruX: ptr(50.0), ThruY: ptr(50.0)}}); err == nil {
		t.Fatal("an offset larger than the radius must fail")
	}
	// a closed rectangle offset outwards grows by the distance on each side
	p = apply(t, d, Op{Op: "add", Type: "rect", Pts: []float64{0, 0, 10, 10}})
	rid := p.Added[0]
	p = apply(t, d, Op{Op: "offset", IDs: []string{rid}, Distance: 2, ThruX: ptr(-5.0), ThruY: ptr(5.0)})
	o := d.ents[p.Added[0]].obj
	xs, ys := o.Floats(10), o.Floats(20)
	if len(xs) != 4 || !near(minOf(xs), -2) || !near(maxOf(xs), 12) || !near(minOf(ys), -2) || !near(maxOf(ys), 12) {
		t.Fatalf("rect offset %v %v", xs, ys)
	}
	// and inwards shrinks it
	p = apply(t, d, Op{Op: "offset", IDs: []string{rid}, Distance: 2, ThruX: ptr(5.0), ThruY: ptr(5.0)})
	o = d.ents[p.Added[0]].obj
	xs = o.Floats(10)
	if !near(minOf(xs), 2) || !near(maxOf(xs), 8) {
		t.Fatalf("inward rect offset %v", xs)
	}
	// the bulge polyline (an arc segment) offsets to an arc segment of another radius
	p = apply(t, d, Op{Op: "offset", IDs: []string{"103"}, Distance: 1})
	if len(d.ents[p.Added[0]].obj.Floats(42)) == 0 {
		t.Fatal("the arc segment must stay an arc")
	}
}

func minOf(v []float64) float64 {
	m := v[0]
	for _, x := range v {
		if x < m {
			m = x
		}
	}
	return m
}

func maxOf(v []float64) float64 {
	m := v[0]
	for _, x := range v {
		if x > m {
			m = x
		}
	}
	return m
}

func TestSetProps(t *testing.T) {
	d := open(t, "ac1015.dxf")
	apply(t, d, Op{Op: "setProps", IDs: []string{"100"}, Props: &Props{Layer: ptr("WALLS"), Color: ptr(2), Linetype: ptr("DASHED"), Lineweight: ptr(50)}})
	o := d.ents["100"].obj
	if o.Str(8, "") != "WALLS" || o.Int(62, 0) != 2 || o.Str(6, "") != "DASHED" || o.Int(370, 0) != 50 {
		t.Fatalf("props %v", o.Pairs)
	}
	// the new groups sit in the AcDbEntity part, before the AcDbLine marker
	var seenLine bool
	for _, p := range o.Pairs {
		if p.Code == 100 && p.Value == "AcDbLine" {
			seenLine = true
		}
		if seenLine && (p.Code == 62 || p.Code == 6 || p.Code == 370) {
			t.Fatalf("group %d after the subclass marker", p.Code)
		}
	}
	res, _ := d.QueryViewport(bigView())
	st := res.Styles[byID(res.Primitives)["100"][0].Style]
	if st.Color != 0xFFFF00 || len(st.Dash) != 2 || st.Weight != 0.5 {
		t.Fatalf("style %+v", st)
	}
	apply(t, d, Op{Op: "setProps", IDs: []string{"100"}, Props: &Props{TrueColor: ptr(0x123456)}})
	res, _ = d.QueryViewport(bigView())
	if st := res.Styles[byID(res.Primitives)["100"][0].Style]; st.Color != 0x123456 || st.ACI != 0 {
		t.Fatalf("true color %+v", st)
	}
}

func TestLayerOps(t *testing.T) {
	d := open(t, "ac1015.dxf")
	_, _ = d.QueryViewport(bigView())
	p := apply(t, d, Op{Op: "layer", Layer: &LayerOp{Action: "new", Name: "NEW", Color: 4}})
	if len(p.Layers) != 5 || p.Layers[4].Name != "NEW" || p.Layers[4].Color != 4 {
		t.Fatalf("layers %+v", p.Layers)
	}
	apply(t, d, Op{Op: "layer", Layer: &LayerOp{Action: "current", Name: "NEW"}})
	p = apply(t, d, Op{Op: "add", Type: "line", Pts: []float64{0, 0, 1, 1}})
	if d.ents[p.Added[0]].layer != "NEW" {
		t.Fatal("a new entity goes on the current layer")
	}
	// hide WALLS: its circle is deleted from the view
	p = apply(t, d, Op{Op: "layer", Layer: &LayerOp{Action: "visible", Name: "WALLS", Visible: ptr(false)}})
	found := false
	for _, id := range p.Deleted {
		if id == "101" {
			found = true
		}
	}
	if !found {
		t.Fatalf("patch %+v", p.Deleted)
	}
	apply(t, d, Op{Op: "layer", Layer: &LayerOp{Action: "visible", Name: "WALLS", Visible: ptr(true)}})
	// rename: entities and block entities follow; undo restores
	apply(t, d, Op{Op: "layer", Layer: &LayerOp{Action: "rename", Name: "WALLS", NewName: "MURI"}})
	if d.ents["101"].layer != "MURI" || d.layerFor("MURI") == nil || d.layerFor("WALLS") != nil {
		t.Fatal("rename")
	}
	if _, err := d.Apply([]Op{{Op: "layer", Layer: &LayerOp{Action: "rename", Name: "0", NewName: "X"}}}); err == nil {
		t.Fatal("layer 0 cannot be renamed")
	}
	if _, err := d.Apply([]Op{{Op: "layer", Layer: &LayerOp{Action: "new", Name: "bad:name"}}}); err == nil {
		t.Fatal("invalid layer name")
	}
	text, err := d.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	d2, err := OpenText(text)
	if err != nil {
		t.Fatal(err)
	}
	if d2.layerFor("MURI") == nil || d2.layerFor("NEW") == nil || d2.ents["101"].layer != "MURI" || d2.clayer != "NEW" {
		t.Fatal("layers did not survive the round trip")
	}
	for i := 0; i < 5; i++ {
		_, _ = d.Undo()
	}
	_, _ = d.Undo()
	_, _ = d.Undo()
	_, _ = d.Undo()
	if d.layerFor("WALLS") == nil || d.layerFor("NEW") != nil || d.ents["101"].layer != "WALLS" || d.clayer != "0" {
		t.Fatalf("undo of the layer ops: %v", d.clayer)
	}
}

func TestSetTextKeepsMTextFormatting(t *testing.T) {
	d := open(t, "ac1015.dxf")
	apply(t, d, Op{Op: "setText", IDs: []string{"105"}, Text: "Bolder\nplain text!"})
	raw := mtextFull(d.ents["105"].obj)
	if raw != "{\\fArial|b1;Bolder}\\Pplain text!" {
		t.Fatalf("raw %q", raw)
	}
	apply(t, d, Op{Op: "setText", IDs: []string{"104"}, Text: "new\ntext"})
	if got := d.ents["104"].obj.Str(1, ""); got != "new text" {
		t.Fatalf("TEXT %q", got)
	}
	long := strings.Repeat("abc ", 200)
	apply(t, d, Op{Op: "setText", IDs: []string{"105"}, Text: long})
	o := d.ents["105"].obj
	if len(o.All(3)) != 3 || mtextPlainText(mtextFull(o)) != long {
		t.Fatalf("long text: %d chunks", len(o.All(3)))
	}
	for _, c := range o.All(3) {
		if len(c) > 250 {
			t.Fatal("chunk too long")
		}
	}
}

func TestMTextReplace(t *testing.T) {
	cases := []struct{ old, plain, want string }{
		{"{\\fArial;Hello} world", "Hello there", "{\\fArial;Hello} there"},
		{"{\\fArial;Hello} world", "Hi world", "{\\fArial;Hi} world"},
		{"{\\C1;red}", "reds", "{\\C1;reds}"},
		{"abc", "", ""},
		{"", "xyz", "xyz"},
		{"a\\Pb", "a\nbb", "a\\Pbb"},
		{"x{y}", "xy", "x{y}"},
		{"ab{\\C1;cd}ef", "abXef", "ab{\\C1;X}ef"},
	}
	for _, c := range cases {
		if got := mtextReplace(c.old, c.plain); got != c.want {
			t.Errorf("mtextReplace(%q, %q) = %q, want %q", c.old, c.plain, got, c.want)
		}
	}
	if got := mtextPlainText("{\\fArial|b1;Bold}\\Pnext \\~ x \\\\"); got != "Bold\nnext   x \\" {
		t.Errorf("plain %q", got)
	}
}

func TestUndoLimitAndPristine(t *testing.T) {
	d := open(t, "ac1015.dxf")
	apply(t, d, Op{Op: "move", IDs: []string{"100"}, Dx: 1})
	if in, _ := d.Info(); !in.Dirty {
		t.Fatal("dirty after an edit")
	}
	_, _ = d.Undo()
	if in, _ := d.Info(); in.Dirty {
		t.Fatal("clean again after undo")
	}
	got, _ := d.Serialize()
	if got != sample(t, "ac1015.dxf") {
		t.Fatal("an undone drawing serializes to its source")
	}
	for i := 0; i < maxHistory+10; i++ {
		apply(t, d, Op{Op: "move", IDs: []string{"100"}, Dx: 1})
	}
	if len(d.hist) != maxHistory {
		t.Fatalf("history %d", len(d.hist))
	}
	for i := 0; i < maxHistory+5; i++ {
		_, _ = d.Undo()
	}
	if in, _ := d.Info(); !in.Dirty {
		t.Fatal("the original state is gone, the drawing must stay dirty")
	}
}

func TestDescribeAndPick(t *testing.T) {
	d := open(t, "ac1015.dxf")
	infos, _ := d.Describe([]string{"101", "104", "106"})
	if len(infos) != 3 || infos[0].Type != "CIRCLE" || infos[0].Pts[2] != 25 || infos[1].Text != "Hello \xc2\xb0 \xc3\xa8" || infos[2].Block != "BOX" || !infos[0].Editable {
		t.Fatalf("%+v", infos)
	}
	hits, _ := d.Pick(75.2, 50, 1)
	if len(hits) == 0 || hits[0].ID != "101" {
		t.Fatalf("hits %+v", hits)
	}
	hits, _ = d.Pick(80, 80, 0.5) // inside the hatch
	if len(hits) == 0 || hits[0].ID != "108" {
		t.Fatalf("hatch hits %+v", hits)
	}
	ids, _ := d.SelectBox(-1, -1, 101, 1, false)
	if len(ids) != 1 || ids[0] != "100" {
		t.Fatalf("window select %v", ids)
	}
	ids, _ = d.SelectBox(-1, -1, 101, 1, true)
	if len(ids) < 2 {
		t.Fatalf("crossing select %v", ids)
	}
}

func TestSnap(t *testing.T) {
	d := open(t, "ac1015.dxf")
	all := []string{SnapEndpoint, SnapMidpoint, SnapCenter, SnapIntersection, SnapNearest}
	r, _ := d.Snap(99.5, 0.3, all, 1)
	if !r.Found || r.Kind != SnapEndpoint || r.X != 100 || r.Y != 0 {
		t.Fatalf("endpoint %+v", r)
	}
	r, _ = d.Snap(50.2, 0.2, all, 1)
	if !r.Found || r.Kind != SnapMidpoint || r.X != 50 {
		t.Fatalf("midpoint %+v", r)
	}
	r, _ = d.Snap(50.3, 50.1, []string{SnapCenter}, 1)
	if !r.Found || r.Kind != SnapCenter || r.X != 50 || r.Y != 50 {
		t.Fatalf("center %+v", r)
	}
	// the circle (center 50,50 r 25) and the x axis line do not meet; the arc (r 40, 0..90) meets the circle? no.
	// the rectangle-free case: the line y=0 meets the circle? no. Use the polyline segment and the box lines.
	r, _ = d.Snap(70.2, 69.9, all, 1)
	if r.Found && r.Kind == SnapNearest {
		t.Fatalf("an endpoint must beat nearest: %+v", r)
	}
	r, _ = d.Snap(30, 0.4, []string{SnapNearest}, 1)
	if !r.Found || r.Kind != SnapNearest || !near(r.Y, 0) || !near(r.X, 30) {
		t.Fatalf("nearest %+v", r)
	}
	r, _ = d.Snap(500, 500, all, 1)
	if r.Found {
		t.Fatal("nothing there")
	}
	// intersection: add a vertical line across the first one
	apply(t, d, Op{Op: "add", Type: "line", Pts: []float64{20, -10, 20, 10}})
	r, _ = d.Snap(20.2, 0.2, []string{SnapIntersection}, 1)
	if !r.Found || r.Kind != SnapIntersection || !near(r.X, 20) || !near(r.Y, 0) {
		t.Fatalf("intersection %+v", r)
	}
	if _, err := d.Snap(0, 0, all, 0); err == nil {
		t.Fatal("aperture must be positive")
	}
}

func TestSVG(t *testing.T) {
	d := open(t, "ac1015.dxf")
	s, err := d.ExportSVG()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<svg", "<circle", "<line", "<text", "evenodd", "stroke-dasharray", "&#xA;"[:0] + "Hello"} {
		if !strings.Contains(s, want) {
			t.Errorf("svg lacks %q", want)
		}
	}
	dec := xmlDecoder(s)
	if err := dec(); err != nil {
		t.Fatalf("the SVG is not well-formed: %v", err)
	}
}

func TestReadOnlyCases(t *testing.T) {
	solid := strings.Replace(sample(t, "ac1015.dxf"), "  0\nPOINT", "  0\n3DSOLID", 1)
	d, err := OpenText(solid)
	if err != nil {
		t.Fatal(err)
	}
	if in, _ := d.Info(); !in.ReadOnly || in.ReasonCode != ReasonSolid3D {
		t.Fatalf("%+v", in)
	}
	if _, err := d.Apply([]Op{{Op: "erase", IDs: []string{"100"}}}); err == nil || !strings.HasPrefix(err.Error(), "read-only:") {
		t.Fatalf("err %v", err)
	}
	if got, err := d.Serialize(); err != nil || got != solid {
		t.Fatal("a pristine read-only drawing still serializes to its source")
	}
	proxy := strings.Replace(sample(t, "ac1015.dxf"), "  0\nPOINT", "  0\nACAD_PROXY_ENTITY", 1)
	d, _ = OpenText(proxy)
	if in, _ := d.Info(); in.ReasonCode != ReasonProxy {
		t.Fatal("proxy")
	}
	// too many entities
	old := maxEntities
	maxEntities = 5
	d, _ = OpenText(sample(t, "ac1015.dxf"))
	maxEntities = old
	if in, _ := d.Info(); in.ReasonCode != ReasonTooMany {
		t.Fatal("too many entities")
	}
	// text that lost characters
	enc := strings.Replace(sample(t, "r12.dxf"), "R12 text", "R12 t\xef\xbf\xbdxt", 1)
	d, _ = OpenText(enc)
	if in, _ := d.Info(); in.ReasonCode != ReasonEncoding {
		t.Fatalf("encoding %+v", in)
	}
}

func TestTooLarge(t *testing.T) {
	big := strings.Repeat("a", MaxBytes+1)
	if _, err := OpenText(big); err == nil || !strings.HasPrefix(err.Error(), "too-large:") {
		t.Fatalf("err %v", err)
	}
	if _, err := OpenBytes([]byte(big)); err == nil || !strings.HasPrefix(err.Error(), "too-large:") {
		t.Fatalf("err %v", err)
	}
	if _, err := OpenText("not a dxf"); err == nil || !strings.HasPrefix(err.Error(), "invalid-document:") {
		t.Fatalf("err %v", err)
	}
}

func TestClosedDrawing(t *testing.T) {
	d := open(t, "ac1015.dxf")
	_ = d.Close()
	if _, err := d.QueryViewport(bigView()); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
	if _, err := d.Apply([]Op{{Op: "erase", IDs: []string{"100"}}}); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
}

var _ = dxf.Parse
