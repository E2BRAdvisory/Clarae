package cad

import (
	"fmt"
	"math"
	"strings"

	"clarae/apps/desktop/internal/office/cad/geom"
)

// Limits of an array (hostile or mistaken input: a 1000 x 1000 array of a big selection).
const (
	maxArrayItems    = 20_000
	maxArrayEntities = 200_000
)

// opArray makes the copies of an array: normal entities, not an associative array. rect: Rows and
// Cols with the spacing Dx between columns and Dy between rows (the original stays where it is, in the
// first row and column). polar: Count items (the original included) around the centre (BaseX, BaseY)
// over Angle degrees (default 360), the items turned when RotateItems.
func (d *Drawing) opArray(op *Op, acc *applyAcc) error {
	if len(op.IDs) == 0 {
		return fmt.Errorf("invalid: no entity")
	}
	kind := strings.ToLower(op.Kind)
	var items int
	switch kind {
	case "rect":
		rows, cols := op.Rows, op.Cols
		if rows == 0 {
			rows = 1
		}
		if cols == 0 {
			cols = 1
		}
		if rows < 1 || cols < 1 || rows > maxArrayItems || cols > maxArrayItems || rows*cols > maxArrayItems {
			return codedf("too-large", "an array has at most %d items", maxArrayItems)
		}
		if !finiteAll(op.Dx, op.Dy) {
			return fmt.Errorf("invalid: array spacing")
		}
		items = rows * cols
		if err := d.arrayBudget(len(op.IDs), items); err != nil {
			return err
		}
		mark := -1
		for r := 0; r < rows; r++ {
			for c := 0; c < cols; c++ {
				if r == 0 && c == 0 {
					continue
				}
				if err := d.opTransform(&Op{IDs: op.IDs}, geom.Translate(float64(c)*op.Dx, float64(r)*op.Dy), true, acc); err != nil {
					return err
				}
				if mark < 0 {
					mark = len(acc.skipped)
				}
				acc.skipped = acc.skipped[:mark] // the ids the first copy skipped are listed once
			}
		}
	case "polar":
		n := op.Count
		if n < 2 || n > maxArrayItems {
			return fmt.Errorf("invalid: a polar array has 2 to %d items", maxArrayItems)
		}
		total := op.Angle
		if total == 0 {
			total = 360
		}
		if !finiteAll(total, op.BaseX, op.BaseY) || math.Abs(total) > 3600 {
			return fmt.Errorf("invalid: array angle or centre")
		}
		if err := d.arrayBudget(len(op.IDs), n); err != nil {
			return err
		}
		step := total / float64(n-1)
		if math.Abs(total) >= 360 {
			step = total / float64(n) // a whole circle: the last item is not on the first
		}
		ctr := geom.Pt{X: op.BaseX, Y: op.BaseY}
		// the items that are not turned move with the centre of the selection
		box := geom.EmptyBox()
		for _, id := range op.IDs {
			if e := d.ents[id]; e != nil && !e.paper && e.bbox.Finite() {
				box = box.Union(e.bbox)
			}
		}
		sel := ctr
		if box.Finite() {
			sel = box.Center()
		}
		mark := -1
		for i := 1; i < n; i++ {
			a := geom.Rad(step * float64(i))
			var xf geom.Affine
			if op.RotateItems {
				xf = geom.Rotate(a, ctr)
			} else {
				moved := geom.Rotate(a, ctr).Apply(sel)
				xf = geom.Translate(moved.X-sel.X, moved.Y-sel.Y)
			}
			if err := d.opTransform(&Op{IDs: op.IDs}, xf, true, acc); err != nil {
				return err
			}
			if mark < 0 {
				mark = len(acc.skipped)
			}
			acc.skipped = acc.skipped[:mark]
		}
		items = n
	default:
		return fmt.Errorf("invalid: array kind %q (rect or polar)", op.Kind)
	}
	_ = items
	return nil
}

// arrayBudget refuses an array that would make the drawing too big.
func (d *Drawing) arrayBudget(selected, items int) error {
	if selected*items > maxArrayEntities || len(d.ents)+selected*items > maxEntities {
		return codedf("too-large", "the array would make too many entities")
	}
	return nil
}
