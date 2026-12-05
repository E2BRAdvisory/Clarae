package cad

import (
	"fmt"
	"math"
	"testing"
	"time"
)

// the ops of the third wave are bounded: hostile or mistaken input must not run for minutes
func TestWave3Budgets(t *testing.T) {
	d := newDrawing(t)
	var ops []Op
	for i := 0; i < 3000; i++ {
		x, y := float64(i%60)*10, float64(i/60)*10
		ops = append(ops, Op{Op: "add", Type: "line", Pts: []float64{x, y, x + 10, y}}, Op{Op: "add", Type: "line", Pts: []float64{x, y, x, y + 10}})
	}
	ops = append(ops, Op{Op: "add", Type: "circle", Pts: []float64{300, 250, 200}})
	if _, err := d.Apply(ops); err != nil {
		t.Fatal(err)
	}
	var p Patch
	var err error
	el := timed(t, "hatch around a point in a grid", 20*time.Second, func() {
		p, err = d.Apply([]Op{{Op: "add", Type: "hatch", Pts: []float64{15, 15}, Pattern: "CROSS"}})
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("hatch in a grid of 6000 lines: %v, %d loops", el, d.ents[p.Added[0]].obj.Int(91, 0))
	if d.ents[p.Added[0]].obj.Int(91, 0) != 1 {
		t.Fatal("the cell is one loop")
	}
	// a big array
	d2 := newDrawing(t)
	id := addLine(t, d2, 0, 0, 1, 1)
	el = timed(t, "array of 10000", 20*time.Second, func() {
		_, err = d2.Apply([]Op{{Op: "array", Kind: "rect", IDs: []string{id}, Rows: 100, Cols: 100, Dx: 2, Dy: 2}})
	})
	if err != nil || d2.modelEntities() != 10000 {
		t.Fatal(err, d2.modelEntities())
	}
	t.Logf("array of 10000: %v", el)
	if _, err := d2.Apply([]Op{{Op: "array", Kind: "polar", IDs: []string{id}, Count: 20000}}); err != nil {
		t.Logf("polar 20000: %v", err)
	}
	el = timed(t, "drawOrder of every entity", 20*time.Second, func() {
		var ids []string
		for h := range d2.ents {
			ids = append(ids, h)
		}
		_, err = d2.Apply([]Op{{Op: "drawOrder", IDs: ids[:5000], Mode: "above", Ref: ids[5001]}})
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("drawOrder: %v", el)
	// a block of a lot of entities and an insert of it
	var ids []string
	for h := range d2.ents {
		ids = append(ids, h)
	}
	el = timed(t, "block and insert", 20*time.Second, func() {
		_, err = d2.Apply([]Op{{Op: "block", Name: "ALL", IDs: ids, Mode: "convert"}})
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("block of 10000: %v", el)
	_ = fmt.Sprint(math.Pi)
}
