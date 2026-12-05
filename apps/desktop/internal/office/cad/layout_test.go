package cad

import (
	"math"
	"strings"
	"testing"

	"clarae/apps/desktop/internal/office/cad/dxf"
)

func mustApply(t testing.TB, d *Drawing, ops ...Op) Patch {
	t.Helper()
	p, err := d.Apply(ops)
	if err != nil {
		t.Fatalf("apply %v: %v", ops[0].Op, err)
	}
	return p
}

func layoutNamed(t testing.TB, d *Drawing, name string) LayoutInfo {
	t.Helper()
	in, _ := d.Info()
	for _, l := range in.Layouts {
		if l.Name == name {
			return l
		}
	}
	t.Fatalf("no layout %q in %+v", name, in.Layouts)
	return LayoutInfo{}
}

func sq100(t testing.TB) *Drawing {
	d := New()
	mustApply(t, d, Op{Op: "add", Type: "rect", Pts: []float64{0, 0, 100, 100}})
	return d
}

func primBox(ps []RenderPrimitive) (minX, minY, maxX, maxY float64) {
	minX, minY, maxX, maxY = math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, p := range ps {
		if p.Kind != KindLine && p.Kind != KindPolyline {
			continue
		}
		for i := 0; i+1 < len(p.Pts); i += 2 {
			minX, maxX = math.Min(minX, p.Pts[i]), math.Max(maxX, p.Pts[i])
			minY, maxY = math.Min(minY, p.Pts[i+1]), math.Max(maxY, p.Pts[i+1])
		}
	}
	return
}

func TestInfoListsModelAndLayout(t *testing.T) {
	d := New()
	in, _ := d.Info()
	if len(in.Layouts) != 2 || !in.Layouts[0].Model || in.Layouts[1].Name != "Layout1" {
		t.Fatalf("layouts %+v", in.Layouts)
	}
	if len(in.PaperSizes) == 0 {
		t.Fatal("no paper sizes")
	}
	l := in.Layouts[1]
	if l.Paper.W != defaultPaperW || l.PlotArea != "layout" || len(l.Warnings) == 0 || l.Warnings[0] != "paper-default" {
		t.Fatalf("layout1 %+v", l)
	}
}

func TestLayoutScaleOfAViewport(t *testing.T) {
	d := sq100(t)
	mustApply(t, d, Op{Op: "addLayout", Name: "Sheet A", Paper: &PaperSpec{Name: "A3"}},
		Op{Op: "addViewport", Layout: "Sheet A", Rect: []float64{10, 10, 110, 110}, Scale: &Scale{1, 2}})
	li := layoutNamed(t, d, "Sheet A")
	if li.Paper.W != 420 || li.Paper.H != 297 || li.Viewports != 1 {
		t.Fatalf("layout %+v", li)
	}
	r, err := d.QueryLayout(LayoutQuery{Layout: "Sheet A", PixelsPerUnit: 4})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Viewports) != 1 || len(r.Viewports[0].Primitives) == 0 {
		t.Fatalf("viewports %+v", r.Viewports)
	}
	v := r.Viewports[0]
	if math.Abs(v.Scale-0.5) > 1e-9 || !v.On || v.Frame {
		t.Fatalf("viewport %+v", v.ViewportInfo)
	}
	x0, y0, x1, y1 := primBox(v.Primitives)
	if math.Abs(x1-x0-50) > 1e-6 || math.Abs(y1-y0-50) > 1e-6 || math.Abs(x0-35) > 1e-6 || math.Abs(y0-35) > 1e-6 {
		t.Fatalf("a square of 100 units at 1:2 must be 50 mm on paper, centred in the frame: %v %v %v %v", x0, y0, x1, y1)
	}
	if len(r.Primitives) != 1 || r.Primitives[0].ID != v.ID { // the frame of the viewport
		t.Fatalf("paper primitives %+v", r.Primitives)
	}
}

func TestViewportClipsToItsFrame(t *testing.T) {
	d := sq100(t)
	mustApply(t, d, Op{Op: "addViewport", Layout: "Layout1", Rect: []float64{0, 0, 40, 40}, Scale: &Scale{1, 1}, Center: []float64{50, 50}})
	r, err := d.QueryLayout(LayoutQuery{Layout: "Layout1", PixelsPerUnit: 4})
	if err != nil {
		t.Fatal(err)
	}
	x0, y0, x1, y1 := primBox(r.Viewports[0].Primitives)
	// frame 40x40 at the centre (20,20) shows model 30..70: the square's sides are outside it, so nothing is drawn
	if len(r.Viewports[0].Primitives) != 0 {
		t.Fatalf("the sides of the square are outside the view: %v %v %v %v", x0, y0, x1, y1)
	}
	mustApply(t, d, Op{Op: "setViewport", IDs: []string{r.Viewports[0].ID}, Center: []float64{20, 20}})
	r, _ = d.QueryLayout(LayoutQuery{Layout: "Layout1", PixelsPerUnit: 4})
	x0, y0, x1, y1 = primBox(r.Viewports[0].Primitives)
	if x0 < -1e-9 || y0 < -1e-9 || x1 > 40+1e-9 || y1 > 40+1e-9 || x1-x0 < 15 {
		t.Fatalf("what is drawn must stay inside the frame: %v %v %v %v", x0, y0, x1, y1)
	}
}

func TestFrozenLayersPerViewport(t *testing.T) {
	d := sq100(t)
	mustApply(t, d, Op{Op: "layer", Layer: &LayerOp{Action: "new", Name: "HID"}})
	mustApply(t, d, Op{Op: "add", Type: "line", Pts: []float64{0, 0, 100, 100}, Props: &Props{Layer: ptr("HID")}})
	mustApply(t, d, Op{Op: "addViewport", Layout: "Layout1", Rect: []float64{0, 0, 100, 100}, Scale: &Scale{1, 1}, Center: []float64{50, 50}},
		Op{Op: "addViewport", Layout: "Layout1", Rect: []float64{100, 0, 200, 100}, Scale: &Scale{1, 1}, Center: []float64{50, 50}})
	r, _ := d.QueryLayout(LayoutQuery{Layout: "Layout1", PixelsPerUnit: 4})
	ids := []string{r.Viewports[0].ID, r.Viewports[1].ID}
	n0 := len(r.Viewports[0].Primitives)
	mustApply(t, d, Op{Op: "setViewport", IDs: ids[:1], Freeze: []string{"HID"}})
	r, _ = d.QueryLayout(LayoutQuery{Layout: "Layout1", PixelsPerUnit: 4})
	if len(r.Viewports[0].Primitives) != n0-1 || len(r.Viewports[1].Primitives) != n0 {
		t.Fatalf("freeze in one viewport only: %d %d (was %d)", len(r.Viewports[0].Primitives), len(r.Viewports[1].Primitives), n0)
	}
	if got := r.Viewports[0].Frozen; len(got) != 1 || got[0] != "HID" {
		t.Fatalf("frozen %v", got)
	}
	// saved and reopened: the viewport still hides it
	n := reopen(t, d)
	r2, _ := n.QueryLayout(LayoutQuery{Layout: "Layout1", PixelsPerUnit: 4})
	if len(r2.Viewports) != 2 || len(r2.Viewports[0].Primitives) != n0-1 || len(r2.Viewports[1].Primitives) != n0 {
		t.Fatalf("reopened: %d viewports", len(r2.Viewports))
	}
	mustApply(t, d, Op{Op: "setViewport", IDs: ids[:1], Thaw: []string{"HID"}})
	r, _ = d.QueryLayout(LayoutQuery{Layout: "Layout1", PixelsPerUnit: 4})
	if len(r.Viewports[0].Primitives) != n0 {
		t.Fatal("thaw")
	}
}

func TestLayoutOpsUndoAndRoundTrip(t *testing.T) {
	d := sq100(t)
	clean, _ := d.Serialize()
	mustApply(t, d, Op{Op: "addLayout", Name: "Two", Paper: &PaperSpec{W: 297, H: 210}, Rotation: 90})
	mustApply(t, d, Op{Op: "addViewport", Layout: "Two", Rect: []float64{10, 10, 200, 150}})
	mustApply(t, d, Op{Op: "renameLayout", Layout: "Two", NewName: "Plan"})
	mustApply(t, d, Op{Op: "copyLayout", Layout: "Plan", NewName: "Plan copy"})
	for _, dd := range []*Drawing{d, reopen(t, d)} {
		in, _ := dd.Info()
		if len(in.Layouts) != 4 {
			t.Fatalf("layouts %+v", in.Layouts)
		}
		p := layoutNamed(t, dd, "Plan")
		c := layoutNamed(t, dd, "Plan copy")
		if p.Paper.W != 297 || p.Paper.H != 210 || p.Rotation != 90 || p.Viewports != 1 || c.Viewports != 1 || c.Tab <= p.Tab {
			t.Fatalf("plan %+v copy %+v", p, c)
		}
		for _, name := range []string{"Plan", "Plan copy"} {
			r, err := dd.QueryLayout(LayoutQuery{Layout: name, PixelsPerUnit: 2})
			if err != nil || len(r.Viewports) != 1 || len(r.Viewports[0].Primitives) == 0 {
				t.Fatalf("%s: %v %+v", name, err, r.Viewports)
			}
		}
	}
	mustApply(t, d, Op{Op: "setPageSetup", Layout: "Plan", Paper: &PaperSpec{Name: "A4"}, Margins: []float64{5, 5, 5, 5}, Scale: &Scale{1, 50}, PlotCenter: ptr(true), PageRotate: ptr(270.0)})
	again := reopen(t, d)
	for _, dd := range []*Drawing{d, again} {
		p := layoutNamed(t, dd, "Plan")
		if p.Paper.W != 297 || p.Paper.H != 210 || p.Paper.Margins.Left != 5 || p.Scale != (Scale{1, 50}) || !p.Center || p.Rotation != 270 || p.Fit {
			t.Fatalf("page setup %+v", p)
		}
	}
	mustApply(t, d, Op{Op: "deleteLayout", Layout: "Plan copy"})
	if in, _ := d.Info(); len(in.Layouts) != 3 {
		t.Fatalf("after delete %+v", in.Layouts)
	}
	if n := reopen(t, d); len(layoutInfosOf(t, n)) != 3 {
		t.Fatal("deleted layout came back")
	}
	for i := 0; i < 6; i++ { // undo all six steps
		if _, err := d.Undo(); err != nil {
			t.Fatal(err)
		}
	}
	if in, _ := d.Info(); len(in.Layouts) != 2 {
		t.Fatalf("after undo %+v", in.Layouts)
	}
	if s, _ := d.Serialize(); s != clean && strings.Contains(s, "Plan") {
		t.Fatal("undo left the layouts in the file")
	}
	for i := 0; i < 6; i++ {
		if _, err := d.Redo(); err != nil {
			t.Fatal(err)
		}
	}
	if in, _ := d.Info(); len(in.Layouts) != 3 {
		t.Fatalf("after redo %+v", in.Layouts)
	}
}

func layoutInfosOf(t testing.TB, d *Drawing) []LayoutInfo {
	in, err := d.Info()
	if err != nil {
		t.Fatal(err)
	}
	return in.Layouts
}

func TestLayoutOpErrors(t *testing.T) {
	d := sq100(t)
	for _, c := range []struct {
		op   Op
		code string
	}{
		{Op{Op: "addLayout", Name: "Layout1"}, "layout-exists"},
		{Op{Op: "addLayout", Name: "model"}, "invalid"},
		{Op{Op: "addLayout", Name: "A/B"}, "invalid"},
		{Op{Op: "addLayout", Name: "X", Paper: &PaperSpec{W: 0.5, H: 100}}, "invalid"},
		{Op{Op: "addLayout", Name: "X", Paper: &PaperSpec{W: 30000, H: 100}}, "invalid"},
		{Op{Op: "addLayout", Name: "X", Paper: &PaperSpec{Name: "A9"}}, "invalid"},
		{Op{Op: "deleteLayout", Layout: "Layout1"}, "layout-protected"},
		{Op{Op: "deleteLayout", Layout: "Model"}, "layout-protected"},
		{Op{Op: "renameLayout", Layout: "Model", NewName: "x"}, "layout-protected"},
		{Op{Op: "renameLayout", Layout: "nope", NewName: "x"}, "layout-not-found"},
		{Op{Op: "setPageSetup", Layout: "Layout1"}, "invalid"},
		{Op{Op: "setPageSetup", Layout: "Layout1", Scale: &Scale{-1, 2}}, "invalid"},
		{Op{Op: "addViewport", Layout: "Layout1", Rect: []float64{0, 0, 0, 10}}, "invalid"},
		{Op{Op: "addViewport", Layout: "Layout1", Rect: []float64{0, 0, 10, 10}, Scale: &Scale{1, 0}}, "invalid"},
		{Op{Op: "addViewport", Layout: "Layout1", Rect: []float64{0, 0, 10, math.NaN()}}, "invalid"},
		{Op{Op: "addViewport", Layout: "Layout1", Rect: []float64{0, 0, 10, 10}, Scale: &Scale{1, 1}, Height: 5}, "invalid"},
	} {
		before, _ := d.Serialize()
		_, err := d.Apply([]Op{c.op})
		if err == nil || (!strings.HasPrefix(err.Error(), c.code) && !strings.Contains(err.Error(), "): "+c.code)) {
			t.Errorf("%s %s: want %s, got %v", c.op.Op, c.op.Name, c.code, err)
		}
		if after, _ := d.Serialize(); after != before {
			t.Errorf("%s: a failed op changed the drawing", c.op.Op)
		}
	}
}

// A foreign file: a viewport with its own frozen layer (group 331), a twist, a polygon clip and a layout
// whose paper space is in a block of its own.
func foreignDXF(t testing.TB) (*Drawing, string) {
	d := New()
	mustApply(t, d, Op{Op: "add", Type: "rect", Pts: []float64{0, 0, 100, 100}},
		Op{Op: "layer", Layer: &LayerOp{Action: "new", Name: "HID"}},
		Op{Op: "add", Type: "line", Pts: []float64{0, 0, 100, 100}, Props: &Props{Layer: ptr("HID")}})
	s, _ := d.Serialize()
	f, err := dxf.Parse(s, dxf.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	var hid, br string
	for _, o := range f.Section("TABLES").Objects {
		if o.Type() == "LAYER" && o.Str(2, "") == "HID" {
			hid = o.Handle()
		}
		if o.Type() == "BLOCK_RECORD" && o.Str(2, "") == "*Paper_Space" {
			br = o.Handle()
		}
	}
	pr := func(c int, v string) dxf.Pair { return dxf.Pair{Code: c, Value: v} }
	vp := dxf.Object{Pairs: []dxf.Pair{pr(0, "VIEWPORT"), pr(5, "F001"), pr(330, br), pr(100, "AcDbEntity"), pr(67, "1"), pr(8, "0"), pr(100, "AcDbViewport"),
		pr(10, "100"), pr(20, "100"), pr(30, "0"), pr(40, "80"), pr(41, "80"), pr(68, "2"), pr(69, "2"), pr(12, "50"), pr(22, "50"), pr(16, "0"), pr(26, "0"), pr(36, "1"),
		pr(17, "0"), pr(27, "0"), pr(37, "0"), pr(45, "160"), pr(51, "0"), pr(90, "32800"), pr(331, hid), pr(331, "ZZZ")}}
	ents := f.Section("ENTITIES")
	ents.Objects = append(ents.Objects, vp)
	out, err := dxf.Write(f)
	if err != nil {
		t.Fatal(err)
	}
	n, err := OpenText(out)
	if err != nil {
		t.Fatal(err)
	}
	return n, out
}

func TestForeignViewportIsReadAndKept(t *testing.T) {
	d, src := foreignDXF(t)
	li := layoutNamed(t, d, "Layout1")
	if li.Viewports != 1 {
		t.Fatalf("layout %+v", li)
	}
	r, err := d.QueryLayout(LayoutQuery{Layout: "Layout1", PixelsPerUnit: 4})
	if err != nil {
		t.Fatal(err)
	}
	v := r.Viewports[0]
	if v.ID != "F001" || math.Abs(v.Scale-0.5) > 1e-9 || len(v.Frozen) != 1 || v.Frozen[0] != "HID" {
		t.Fatalf("viewport %+v", v.ViewportInfo)
	}
	for _, p := range v.Primitives {
		if p.Kind == KindLine && len(p.Pts) == 4 && p.Pts[0] == p.Pts[1] && p.Pts[2] == p.Pts[3] && p.Pts[0] == 60 && p.Pts[2] == 140 {
			t.Fatal("the line on the layer frozen in the viewport is drawn")
		}
	}
	if s, _ := d.Serialize(); s != src {
		t.Fatal("an unedited file with a viewport must serialize to its source")
	}
	// an edit of the model leaves the layout and the viewport as they were, group for group
	mustApply(t, d, Op{Op: "move", IDs: []string{firstModelID(t, d)}, Dx: 1})
	s, _ := d.Serialize()
	if !strings.Contains(s, "F001") || !strings.Contains(s, "ZZZ") {
		t.Fatal("a viewport group was lost on write")
	}
}

func firstModelID(t testing.TB, d *Drawing) string {
	r, _ := d.QueryViewport(bigView())
	if len(r.Visible) == 0 {
		t.Fatal("no entity")
	}
	return r.Visible[0]
}

func TestHostileViewportValues(t *testing.T) {
	for _, bad := range [][2]string{{"45", "0"}, {"45", "1e300"}, {"40", "-5"}, {"41", "nan"}, {"45", "1e-9"}} {
		_, src := foreignDXF(t)
		f, _ := dxf.Parse(src, dxf.Limits{})
		for i := range f.Section("ENTITIES").Objects {
			o := &f.Section("ENTITIES").Objects[i]
			if o.Type() == "VIEWPORT" {
				o.Set(dxfCode(bad[0]), bad[1])
			}
		}
		out, _ := dxf.Write(f)
		d, err := OpenText(out)
		if err != nil {
			t.Fatal(err)
		}
		r, err := d.QueryLayout(LayoutQuery{Layout: "Layout1", PixelsPerUnit: 4})
		if err != nil {
			t.Fatal(err)
		}
		v := r.Viewports[0]
		if !v.Frame || len(v.Warnings) == 0 || len(v.Primitives) != 0 {
			t.Fatalf("%v: viewport must be a frame with a warning: %+v", bad, v.ViewportInfo)
		}
	}
}

func dxfCode(s string) int {
	n := 0
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return n
}

// The tables of an edited file stay consistent: every BLOCK_RECORD has its BLOCK, the table count is right
// and a deleted layout leaves nothing behind.
func TestLayoutTablesStayConsistent(t *testing.T) {
	d := sq100(t)
	mustApply(t, d, Op{Op: "addLayout", Name: "B"}, Op{Op: "addViewport", Layout: "B", Rect: []float64{0, 0, 50, 50}},
		Op{Op: "addLayout", Name: "C"}, Op{Op: "copyLayout", Layout: "B", NewName: "B2"})
	check := func(label string, d *Drawing, wantLayouts int) {
		f, err := dxf.Parse(mustSerialize(t, d), dxf.Limits{})
		if err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		var recs, count int
		names := map[string]bool{}
		table := ""
		for _, o := range f.Section("TABLES").Objects {
			switch o.Type() {
			case "TABLE":
				table = o.Str(2, "")
				if table == "BLOCK_RECORD" {
					count = o.Int(70, 0)
				}
			case "BLOCK_RECORD":
				recs++
				names[strings.ToUpper(o.Str(2, ""))] = true
			}
		}
		if recs != count {
			t.Errorf("%s: BLOCK_RECORD table says %d, has %d", label, count, recs)
		}
		blocks := 0
		for _, o := range f.Section("BLOCKS").Objects {
			if o.Type() == "BLOCK" {
				blocks++
				if !names[strings.ToUpper(o.Str(2, ""))] {
					t.Errorf("%s: block %s has no record", label, o.Str(2, ""))
				}
			}
		}
		if blocks != recs {
			t.Errorf("%s: %d blocks, %d records", label, blocks, recs)
		}
		layouts, dictEntries := 0, 0
		for _, o := range f.Section("OBJECTS").Objects {
			if o.Type() == "LAYOUT" {
				layouts++
			}
			if o.Type() == "DICTIONARY" {
				dictEntries += len(o.All(350))
			}
		}
		if layouts != wantLayouts {
			t.Errorf("%s: %d LAYOUT objects, want %d", label, layouts, wantLayouts)
		}
		_ = dictEntries
		in, _ := reopen(t, d).Info()
		if len(in.Layouts) != wantLayouts {
			t.Errorf("%s: reopened with %d layouts", label, len(in.Layouts))
		}
	}
	check("four layouts", d, 5)
	mustApply(t, d, Op{Op: "deleteLayout", Layout: "B"}, Op{Op: "deleteLayout", Layout: "Layout1"})
	check("two deleted", d, 3)
	mustApply(t, d, Op{Op: "deleteLayout", Layout: "C"}, Op{Op: "addLayout", Name: "D"})
	check("one more deleted and one added", d, 3)
	for i := 0; i < 2; i++ {
		if _, err := d.Undo(); err != nil {
			t.Fatal(err)
		}
	}
	check("undone", d, 5)
}

func TestDeleteViewportAndLockedViewport(t *testing.T) {
	d := sq100(t)
	mustApply(t, d, Op{Op: "addViewport", Layout: "Layout1", Rect: []float64{0, 0, 50, 50}})
	r, _ := d.QueryLayout(LayoutQuery{Layout: "Layout1"})
	id := r.Viewports[0].ID
	mustApply(t, d, Op{Op: "setViewport", IDs: []string{id}, Locked: ptr(true)})
	p := mustApply(t, d, Op{Op: "setViewport", IDs: []string{id}, Scale: &Scale{1, 10}})
	if len(p.Skipped) != 1 {
		t.Fatalf("a locked viewport keeps its view: %+v", p)
	}
	mustApply(t, d, Op{Op: "setViewport", IDs: []string{id}, Locked: ptr(false), Scale: &Scale{1, 10}})
	r, _ = d.QueryLayout(LayoutQuery{Layout: "Layout1"})
	if math.Abs(r.Viewports[0].Scale-0.1) > 1e-9 {
		t.Fatalf("scale %v", r.Viewports[0].Scale)
	}
	mustApply(t, d, Op{Op: "deleteViewport", IDs: []string{id}})
	if r, _ = d.QueryLayout(LayoutQuery{Layout: "Layout1"}); len(r.Viewports) != 0 {
		t.Fatal("deleted")
	}
	if _, err := d.Undo(); err != nil {
		t.Fatal(err)
	}
	if r, _ = d.QueryLayout(LayoutQuery{Layout: "Layout1"}); len(r.Viewports) != 1 {
		t.Fatal("undo of a delete")
	}
}
