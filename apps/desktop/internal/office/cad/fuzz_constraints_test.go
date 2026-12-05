package cad

import "testing"

// FuzzConstraints feeds hostile constraint records to the reader, the report, the solver and the edits:
// no panic, no loop, no value that is not finite in the file written, and a written file that opens again.
func FuzzConstraints(f *testing.F) {
	d := New()
	a := mustApply(f, d, Op{Op: "add", Type: "line", Pts: []float64{0, 0, 10, 3}}).Added[0]
	c := mustApply(f, d, Op{Op: "add", Type: "circle", Pts: []float64{5, 5, 2}}).Added[0]
	mustApply(f, d, Op{Op: "addConstraint", Type: CTHorizontal, Refs: []ConstraintRef{{ID: a}}},
		Op{Op: "addConstraint", Type: CTDistance, Refs: []ConstraintRef{{ID: a}}, Value: ptr(20.0)},
		Op{Op: "addConstraint", Type: CTTangent, Refs: []ConstraintRef{{ID: a}, {ID: c}}},
		Op{Op: "addConstraint", Type: CTFix, Refs: []ConstraintRef{{ID: c}}})
	f.Add(mustSerialize(f, d))
	f.Add(sampleFor("ac1015.dxf"))
	f.Fuzz(func(t *testing.T, s string) {
		if len(s) > 1<<18 {
			return
		}
		d, err := OpenText(s)
		if err != nil {
			return
		}
		r, err := d.Constraints()
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for h := range d.ents {
			ids = append(ids, h)
			if len(ids) >= 6 {
				break
			}
		}
		if len(ids) > 0 {
			_, _ = d.Apply([]Op{{Op: "move", IDs: ids[:1], Dx: 3, Dy: -2}})
			_, _ = d.Apply([]Op{{Op: "rotate", IDs: ids, Angle: 33}})
			_, _ = d.Apply([]Op{{Op: "solve", Drag: &DragSpec{ID: ids[0], Part: "end", X: 7, Y: 9}}})
			_, _ = d.Apply([]Op{{Op: "addConstraint", Type: CTHorizontal, Refs: []ConstraintRef{{ID: ids[0]}}}})
			_, _ = d.Apply([]Op{{Op: "addConstraint", Type: CTParallel, Refs: []ConstraintRef{{ID: ids[0]}, {ID: ids[len(ids)-1]}}}})
			_, _ = d.Apply([]Op{{Op: "erase", IDs: ids[:1]}})
		}
		_, _ = d.Apply([]Op{{Op: "solve"}})
		for _, c := range r.Constraints {
			_, _ = d.Apply([]Op{{Op: "setConstraint", IDs: []string{c.ID}, Value: ptr(5.0)}})
			_, _ = d.Apply([]Op{{Op: "deleteConstraint", IDs: []string{c.ID}}})
			break
		}
		_, _ = d.Undo()
		if out, err := d.Serialize(); err == nil && !d.readOnly {
			if _, err := OpenText(out); err != nil {
				t.Fatalf("the written file does not open: %v", err)
			}
		}
	})
}
