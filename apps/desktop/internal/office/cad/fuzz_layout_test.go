package cad

import "testing"

// FuzzLayouts feeds hostile layouts and viewports to the reader, the sheet query, the plot and the layout
// ops: nothing may panic, loop or write a file that does not open again.
func FuzzLayouts(f *testing.F) {
	_, src := foreignDXF(f)
	f.Add(src)
	f.Add(sampleFor("ac1015.dxf"))
	f.Add(sampleFor("r12.dxf"))
	f.Fuzz(func(t *testing.T, s string) {
		if len(s) > 1<<18 {
			return
		}
		d, err := OpenText(s)
		if err != nil {
			return
		}
		in, err := d.Info()
		if err != nil {
			t.Fatal(err)
		}
		var vp string
		for _, l := range in.Layouts {
			if l.Model {
				continue
			}
			r, err := d.QueryLayout(LayoutQuery{Layout: l.Name, PixelsPerUnit: 3})
			if err != nil {
				t.Fatal(err)
			}
			for _, v := range r.Viewports {
				vp = v.ID
			}
			_, _ = d.QueryLayout(LayoutQuery{Layout: l.Name, MinX: -1, MinY: -1, MaxX: 5, MaxY: 5, PixelsPerUnit: 1e-3})
			_, _ = d.Plot(PlotRequest{Source: "layout", Layout: l.Name})
		}
		_, _ = d.Plot(PlotRequest{Source: "model"})
		_, _ = d.Plot(PlotRequest{Source: "model", Area: "limits", Scale: &Scale{1, 7}, Margins: []float64{1, 1, 1, 1}})
		if len(in.Layouts) > 1 {
			name := in.Layouts[len(in.Layouts)-1].Name
			ops := []Op{{Op: "setPageSetup", Layout: name, Paper: &PaperSpec{Name: "A4"}, Scale: &Scale{1, 3}},
				{Op: "addViewport", Layout: name, Rect: []float64{1, 1, 50, 50}}, {Op: "copyLayout", Layout: name, NewName: "ZZ copy"}}
			if vp != "" {
				ops = append(ops, Op{Op: "setViewport", IDs: []string{vp}, Scale: &Scale{1, 5}, Freeze: []string{"0"}, Twist: ptr(30.0)})
			}
			_, _ = d.Apply(ops)
			_, _ = d.Apply([]Op{{Op: "renameLayout", Layout: name, NewName: "ZZ renamed"}, {Op: "deleteViewport", IDs: []string{vp}}})
			_, _ = d.Apply([]Op{{Op: "deleteLayout", Layout: "ZZ copy"}})
			_, _ = d.Undo()
		}
		if out, err := d.Serialize(); err == nil && !d.readOnly {
			if _, err := OpenText(out); err != nil {
				t.Fatalf("the written file does not open: %v", err)
			}
		}
	})
}
