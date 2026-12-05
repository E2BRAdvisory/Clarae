package cad

import (
	"strings"
	"testing"

	"clarae/apps/desktop/internal/office/cad/dxf"
)

// Deleting the layout that owns *Paper_Space hands the record to the next one, as AutoCAD does: the output
// still has *Paper_Space (and no *Paper_Space0), 340 and 330 follow, the entities of the promoted layout are in
// ENTITIES with 67 = 1, and the file opens again with them.
func TestDeleteLayoutOfPaperSpacePromotesTheNext(t *testing.T) {
	d := sq100(t)
	mustApply(t, d, Op{Op: "addLayout", Name: "L2"},
		Op{Op: "addViewport", Layout: "L2", Rect: []float64{10, 10, 110, 110}, Scale: &Scale{1, 2}},
		Op{Op: "addViewport", Layout: "L2", Rect: []float64{120, 10, 200, 90}, Scale: &Scale{1, 1}},
		Op{Op: "addViewport", Layout: "Layout1", Rect: []float64{0, 0, 10, 10}})
	mustApply(t, d, Op{Op: "deleteLayout", Layout: "Layout1"})
	check := func(label string, dd *Drawing, wantVP int, wantLayouts int) {
		t.Helper()
		f := parseForTest(t, mustSerialize(t, dd))
		var psBR, psLayout string
		recs, blocks := 0, 0
		count := 0
		for _, o := range f.Section("TABLES").Objects {
			if o.Type() == "TABLE" && o.Str(2, "") == "BLOCK_RECORD" {
				count = o.Int(70, 0)
			}
			if o.Type() == "BLOCK_RECORD" {
				recs++
				if strings.EqualFold(o.Str(2, ""), "*Paper_Space") {
					psBR, psLayout = o.Handle(), o.Str(340, "")
				}
				if strings.HasPrefix(strings.ToUpper(o.Str(2, "")), "*PAPER_SPACE0") && wantLayouts == 2 {
					t.Errorf("%s: *Paper_Space0 is still there", label)
				}
			}
		}
		for _, o := range f.Section("BLOCKS").Objects {
			if o.Type() == "BLOCK" {
				blocks++
			}
		}
		if psBR == "" || recs != count || blocks != recs {
			t.Fatalf("%s: *Paper_Space %q, %d records (table says %d), %d blocks", label, psBR, recs, count, blocks)
		}
		vp := 0
		for _, o := range f.Section("ENTITIES").Objects {
			if o.Type() == "VIEWPORT" && o.Int(67, 0) == 1 && o.Str(330, "") == psBR {
				vp++
			}
		}
		if vp != wantVP {
			t.Errorf("%s: %d viewports in ENTITIES owned by *Paper_Space, want %d", label, vp, wantVP)
		}
		layoutOwner := ""
		for _, o := range f.Section("OBJECTS").Objects {
			if o.Type() == "LAYOUT" && o.Handle() == psLayout {
				layoutOwner = sectionOf(&o, markLayout).str(330)
			}
		}
		if layoutOwner != psBR {
			t.Errorf("%s: 340 of the record names a layout whose 330 is %q, not the record %q", label, layoutOwner, psBR)
		}
	}
	check("promoted", d, 2, 2)
	n := reopen(t, d)
	check("reopened", n, 2, 2)
	li := layoutNamed(t, n, "L2")
	if li.Viewports != 2 {
		t.Fatalf("%+v", li)
	}
	r, err := n.QueryLayout(LayoutQuery{Layout: "L2", PixelsPerUnit: 2})
	if err != nil || len(r.Viewports) != 2 || len(r.Viewports[0].Primitives) == 0 {
		t.Fatalf("%v %+v", err, r.Viewports)
	}
	if in, _ := n.Info(); len(in.Layouts) != 2 {
		t.Fatalf("%+v", in.Layouts)
	}
	// an edit of the promoted layout and a second save keep it
	mustApply(t, n, Op{Op: "addViewport", Layout: "L2", Rect: []float64{0, 100, 20, 120}})
	check("edited", reopen(t, n), 3, 2)
	// undo brings Layout1 and the block of L2 back
	if _, err := d.Undo(); err != nil {
		t.Fatal(err)
	}
	if in, _ := d.Info(); len(in.Layouts) != 3 {
		t.Fatalf("%+v", in.Layouts)
	}
	if layoutNamed(t, d, "Layout1").Viewports != 1 || layoutNamed(t, d, "L2").Viewports != 2 {
		t.Fatal("undo of the delete")
	}
	u := reopen(t, d)
	if layoutNamed(t, u, "Layout1").Viewports != 1 || layoutNamed(t, u, "L2").Viewports != 2 {
		t.Fatal("reopened after undo")
	}
	if _, err := d.Redo(); err != nil {
		t.Fatal(err)
	}
	check("redone", d, 2, 2)
	// the same with the layout from a file: delete, promote, then delete the promoted one is refused (the last)
	if _, err := d.Apply([]Op{{Op: "deleteLayout", Layout: "L2"}}); err == nil || !strings.HasPrefix(err.Error(), "layout-protected") {
		t.Fatalf("the last layout: %v", err)
	}
	_ = dxf.Object{}
}
