package cad

import (
	"math"
	"sort"
	"testing"
)

// FuzzModify throws the modify ops, with whatever numbers the fuzzer makes up, at a drawing of every
// kind of entity: nothing may panic, a failed Apply changes nothing, and undo restores the model.
func FuzzModify(f *testing.F) {
	f.Add(uint8(0), 1.0, 2.0, 3.0, 4.0, 5.0)
	f.Add(uint8(1), 0.0, 0.0, 10.0, 10.0, 0.5)
	f.Add(uint8(2), 50.0, 50.0, 1e9, -1e9, 2.0)
	f.Add(uint8(7), math.NaN(), 0.0, 1.0, 1.0, 1.0)
	f.Add(uint8(9), 5.0, 5.0, 5.0, 5.0, 0.0)
	for w := 10; w < 20; w++ {
		f.Add(uint8(w), 5.0, 5.0, 40.0, 30.0, 2.0)
		f.Add(uint8(w+20*(w%4)), -3.0, 7.0, 12.0, 5.0, 3.0)
	}
	f.Add(uint8(13+20*3), 0.0, 0.0, 10.0, 10.0, 0.0)
	f.Add(uint8(19+20*2), 1e12, -1e12, 1e-12, 1.0, 1e300)
	f.Fuzz(func(t *testing.T, which uint8, a, b, c, dd, e float64) {
		d := open(t, "ac1015.dxf")
		var ids []string
		for h := range d.ents {
			ids = append(ids, h)
		}
		sort.Strings(ids)
		extra := func(op Op) {
			op.Op = "add"
			_, _ = d.Apply([]Op{op})
		}
		extra(Op{Type: "ellipse", Pts: []float64{0, 0, 10, 0, 0.5}})
		extra(Op{Type: "spline", Pts: []float64{0, 0, 1, 2, 3, 1, 5, 5}, Fit: true})
		extra(Op{Type: "xline", Pts: []float64{0, 0, 1, 1}})
		extra(Op{Type: "polygon", Sides: 5, Pts: []float64{0, 0, 3, 0}})
		extra(Op{Type: "hatch", Pts: []float64{40, 40}, Pattern: "CROSS"})
		extra(Op{Type: "dimension", Kind: "aligned", Pts: []float64{0, 0, 30, 0, 15, 5}})
		extra(Op{Type: "dimension", Kind: "angular3p", Pts: []float64{0, 0, 10, 0, 0, 10, 5, 5}})
		extra(Op{Type: "dimension", Kind: "radius", Pts: []float64{0, 0, 3, 4}})
		_, _ = d.Apply([]Op{{Op: "block", Name: "FB", IDs: []string{"100", "101", "102"}, BaseX: 1, BaseY: 1}})
		_, _ = d.Apply([]Op{{Op: "insert", Name: "FB", Pts: []float64{9, 9}}})
		var all []string
		for h := range d.ents {
			all = append(all, h)
		}
		sort.Strings(all)
		pick := func(i uint8, n int) []string {
			var out []string
			for k := 0; k < n && len(all) > 0; k++ {
				out = append(out, all[(int(i)+7*k)%len(all)])
			}
			return out
		}
		before := dump3(d)
		pos0 := d.pos
		var op Op
		kinds := []string{"linear", "aligned", "angular", "angular3p", "radius", "diameter", "ordinate"}
		switch which % 20 {
		case 0:
			op = Op{Op: "trim", IDs: pick(which, 2), Picks: []float64{a, b, c, dd}, ExtendEdges: e > 1}
		case 1:
			op = Op{Op: "extend", IDs: pick(which, 2), Picks: []float64{a, b, c, dd}, ExtendEdges: e > 1, Edges: pick(which+3, 3)}
		case 2:
			op = Op{Op: "fillet", IDs: pick(which, 2), Radius: math.Abs(e), Picks: []float64{a, b, c, dd}}
		case 3:
			op = Op{Op: "chamfer", IDs: pick(which, 2), Distance: math.Abs(a), Distance2: math.Abs(b), Picks: []float64{c, dd, a, b}}
		case 4:
			op = Op{Op: "mirror", IDs: pick(which, 5), Pts: []float64{a, b, c, dd}, DeleteSource: e > 1}
		case 5:
			op = Op{Op: "stretch", IDs: pick(which, 6), Pts: []float64{a, b, c, dd}, Dx: e, Dy: a}
		case 6:
			op = Op{Op: "break", IDs: pick(which, 1), Pts: []float64{a, b, c, dd}}
		case 7:
			op = Op{Op: "join", IDs: pick(which, 4)}
		case 8:
			op = Op{Op: "explode", IDs: pick(which, 6)}
		case 9:
			op = Op{Op: "setGeometry", IDs: pick(which, 1), Index: int(e), Pts: []float64{a, b}}
		case 10:
			op = Op{Op: "add", Type: "hatch", IDs: pick(which, 3), Pattern: []string{"SOLID", "CROSS", "DOTS", "BRICKS"}[which/20%4], PatternScale: &e, PatternAngle: &a}
		case 11:
			op = Op{Op: "add", Type: "hatch", Pts: []float64{a, b}, IDs: pick(which, int(which%3)), Pattern: "LINES45"}
		case 12:
			op = Op{Op: "setHatch", IDs: pick(which, 3), Pattern: []string{"", "BRICKS", "SOLID", "DOTS"}[which/20%4], PatternScale: &c, PatternAngle: &dd}
		case 13:
			op = Op{Op: "add", Type: "dimension", Kind: kinds[int(which/20)%len(kinds)], IDs: pick(which, int(which%3)), Angle: dd, Pts: []float64{a, b, c, dd, e, a, b, c, dd, e}}
		case 14:
			op = Op{Op: "setDimText", IDs: pick(which, 6), Text: []string{"", " ", "x<>y", "%%d"}[which/20%4]}
		case 15:
			op = Op{Op: "block", Name: []string{"FZ", "FB", "*X"}[which/20%3], IDs: pick(which, 5), BaseX: a, BaseY: b, Mode: []string{"keep", "convert", "delete"}[which/20%3]}
		case 16:
			op = Op{Op: "insert", Name: "FB", Pts: []float64{a, b}, Factor: c, FactorY: dd, Angle: e}
		case 17:
			op = Op{Op: "array", Kind: "rect", IDs: pick(which, 4), Rows: int(math.Abs(a)) % 4, Cols: int(math.Abs(b)) % 4, Dx: c, Dy: dd}
		case 18:
			op = Op{Op: "array", Kind: "polar", IDs: pick(which, 4), Count: int(math.Abs(e))%6 + 1, BaseX: a, BaseY: b, Angle: c, RotateItems: dd > 0}
		case 19:
			op = Op{Op: "drawOrder", IDs: pick(which, 5), Mode: []string{"front", "back", "above", "below"}[which/20%4], Ref: pick(which+1, 1)[0]}
		}
		_, err := d.Apply([]Op{op})
		if err != nil && dump3(d) != before {
			t.Fatalf("a failed Apply changed the model: %v", err)
		}
		if err == nil && d.pos > pos0 {
			_, _ = d.QueryViewport(ViewportQuery{MinX: -1e3, MinY: -1e3, MaxX: 1e3, MaxY: 1e3, PixelsPerUnit: 1})
			if _, e2 := d.Serialize(); e2 != nil {
				t.Fatal(e2)
			}
			if _, e2 := d.Undo(); e2 != nil {
				t.Fatal(e2)
			}
			if dump3(d) != before {
				t.Fatalf("undo does not restore the model after %+v", op)
			}
			_, _ = d.Redo()
		}
		_, _ = d.Grips(all)
		_, _ = d.Measure(MeasureRequest{Kind: MeasureList, IDs: all})
		_, _ = d.Measure(MeasureRequest{Kind: MeasureArea, IDs: all})
		_, _ = d.Construct(ConstructRequest{Kind: ConstructCircleTTR, IDs: pick(which, 2), Radius: e})
		_, _ = d.Describe(all)
		x, y := a, b
		_, _ = d.SnapAt(SnapRequest{X: x, Y: y, Aperture: math.Abs(e) + 0.1, FromX: &c, FromY: &dd, RefIDs: all, Modes: []string{SnapEndpoint, SnapMidpoint, SnapCenter, SnapIntersection, SnapNearest, SnapQuadrant,
			SnapPerpendicular, SnapTangent, SnapNode, SnapInsertion, SnapExtension, SnapParallel}})
		_ = ids
	})
}
