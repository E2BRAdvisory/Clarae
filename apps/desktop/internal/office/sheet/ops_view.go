package sheet

import (
	"fmt"
	"strings"

	"clarae/apps/desktop/internal/office/sheet/formula"
	"clarae/apps/desktop/internal/office/sheet/xlsx"
)

// opHide hides or shows rows or columns (Axis, Index, Count), keeping their sizes.
func (s *Session) opHide(op Op, rep *report, hide bool) error {
	sh, err := s.sheetNamed(op.Sheet)
	if err != nil {
		return err
	}
	n := max(op.Count, 1)
	if op.Index < 0 || n > 20000 {
		return fmt.Errorf("invalid-document: bad index or count")
	}
	switch op.Axis {
	case "col":
		if op.Index+n-1 > formula.MaxCol {
			return fmt.Errorf("invalid-document: column outside the grid")
		}
	case "row":
		if op.Index+n-1 > formula.MaxRow {
			return fmt.Errorf("invalid-document: row outside the grid")
		}
	default:
		return fmt.Errorf("invalid-document: hide needs axis \"row\" or \"col\"")
	}
	s.touchMeta(sh)
	for i := op.Index; i < op.Index+n; i++ {
		if op.Axis == "col" {
			ci := sh.Cols[i]
			if ci.Hidden == hide {
				continue
			}
			ci.Hidden = hide
			if ci.Width == 0 && !hide && !ci.HasStyle && len(ci.Extra) == 0 {
				delete(sh.Cols, i)
			} else {
				sh.Cols[i] = ci
			}
			continue
		}
		setRowHidden(sh, i, hide)
	}
	sh.Dirty = true
	rep.reload = true
	return nil
}

// opSheetVisibility hides or shows a sheet. A workbook keeps at least one visible sheet; a very hidden
// sheet (hidden by a macro, which the user cannot unhide) is left as it is.
func (s *Session) opSheetVisibility(op Op, rep *report, hide bool) error {
	if op.Sheet == "" {
		return fmt.Errorf("invalid-document: the command needs a sheet name")
	}
	sh, err := s.sheetNamed(op.Sheet)
	if err != nil {
		return err
	}
	if hide {
		if sh.State != "" {
			return nil
		}
		visible := 0
		for _, x := range s.wb.Sheets {
			if x.State == "" {
				visible++
			}
		}
		if visible <= 1 {
			return fmt.Errorf("invalid-document: a workbook needs at least one visible sheet")
		}
	} else {
		switch sh.State {
		case "":
			return nil
		case "veryHidden":
			return fmt.Errorf("unsupported: the sheet %q is very hidden; it cannot be shown from here", sh.Name)
		}
	}
	s.touchMeta(sh)
	if hide {
		sh.State = "hidden"
	} else {
		sh.State = ""
	}
	s.wb.MarkDirty()
	sh.Dirty = true
	rep.reload = true
	return nil
}

func (s *Session) opTabColor(op Op, rep *report) error {
	sh, err := s.sheetNamed(op.Sheet)
	if err != nil {
		return err
	}
	s.touchMeta(sh)
	if err := sh.SetTabColor(strings.TrimSpace(op.Color)); err != nil {
		return err
	}
	rep.reload = true
	return nil
}

// opRemoveDuplicates removes the rows of a range whose key columns repeat those of an earlier row (the
// text they display, ignoring case, as the spreadsheet applications compare). The rows below move up
// inside the range and the last rows of the range are emptied; the cells beside the range stay. Hidden
// rows do not take part. The number of rows removed is in the patch (Count).
func (s *Session) opRemoveDuplicates(op Op, rep *report, pend *pending) error {
	sh, r, err := s.rangeOf(op)
	if err != nil {
		return err
	}
	if op.HasHeader {
		r.R1++
	}
	if ur, _ := s.usedRange(sh); r.R2 > ur {
		r.R2 = ur // below the last row that holds something there is nothing to compare
	}
	if r.R1 > r.R2 {
		return nil
	}
	var cols []int
	chosen := map[int]bool{}
	for _, c := range op.Cols {
		if c < r.C1 || c > r.C2 {
			return fmt.Errorf("invalid-document: the column %d is outside the range", c)
		}
		if !chosen[c] {
			chosen[c] = true
			cols = append(cols, c)
		}
	}
	if len(cols) == 0 {
		for c := r.C1; c <= r.C2; c++ {
			cols = append(cols, c)
		}
	}
	if err := s.checkMovable(sh, r, "remove duplicates from"); err != nil {
		return err
	}
	if err := s.wb.CheckCellMove(sh); err != nil {
		return err
	}
	pos := visibleLines(sh, r.R1, r.R2, false)
	seen := make(map[string]struct{}, len(pos))
	keep := make([]int, 0, len(pos))
	var key strings.Builder
	for _, row := range pos {
		key.Reset()
		for _, c := range cols {
			key.WriteString(strings.ToLower(s.render(row, c, sh.Cells[xlsx.Key(row, c)]).Text))
			key.WriteByte(0x1f)
		}
		if _, dup := seen[key.String()]; dup {
			continue
		}
		seen[key.String()] = struct{}{}
		keep = append(keep, row)
	}
	removed := len(pos) - len(keep)
	if removed == 0 {
		return nil
	}
	s.moveLines(sh, r, false, false, pos[:len(keep)], keep, rep, pend)
	// The rows that are left over at the end of the range are emptied.
	for _, row := range pos[len(keep):] {
		for c := r.C1; c <= r.C2; c++ {
			k := xlsx.Key(row, c)
			if _, ok := sh.Cells[k]; !ok {
				continue
			}
			s.touchCell(sh, k)
			delete(sh.Cells, k)
			s.graph.Remove(s.cellID(sh, k))
			pend.changed = append(pend.changed, s.cellID(sh, k))
			rep.mark(sh, row, c)
		}
	}
	// The cells moved up as when they are cut: formulas keep pointing at the cells they pointed at, and
	// the references to a moved row follow it. A reference to a row that was removed is #REF!, as when
	// the cells are deleted. (A range of several rows keeps its addresses, as it does when sorting.)
	rowTo := make(map[int]int, len(keep))
	gone := make(map[int]bool, removed)
	for i, row := range keep {
		rowTo[row] = pos[i]
	}
	for _, row := range pos {
		if _, kept := rowTo[row]; !kept {
			gone[row] = true
		}
	}
	rewrite := func(host string, n formula.Node) formula.Node {
		return dedupeRefs(n, host, sh.Name, r, rowTo, gone)
	}
	s.rewriteAll(func(h *xlsx.Sheet, n formula.Node) formula.Node { return rewrite(h.Name, n) }, pend)
	s.touchNames()
	s.rewriteNames(rewrite)
	for _, id := range pend.roots {
		if x := s.byID[int(id.Sheet)]; x != nil {
			if c, ok := x.Cells[xlsx.Key(int(id.Row), int(id.Col))]; ok {
				s.register(x, int(id.Row), int(id.Col), c)
			}
		}
	}
	sh.Dirty = true
	rep.count += removed
	return nil
}

// dedupeRefs rewrites the references to the rows of a range after removeDuplicates moved them up.
func dedupeRefs(n formula.Node, host, sheet string, r xlsx.Rect, rowTo map[int]int, gone map[int]bool) formula.Node {
	return formula.Transform(n, func(x formula.Node) formula.Node {
		ref, ok := x.(*formula.Ref)
		if !ok || ref.Book != "" || ref.Sheet2 != "" || ref.Whole != formula.WholeNone || ref.C1 < r.C1 || ref.C2 > r.C2 {
			return x
		}
		on := host
		if ref.HasSheet {
			on = ref.Sheet
		}
		if !formula.SameSheet(on, sheet) {
			return x
		}
		if ref.R1 == ref.R2 {
			if to, ok := rowTo[ref.R1]; ok {
				if to == ref.R1 {
					return x
				}
				out := *ref
				out.R1, out.R2 = to, to
				return &out
			}
			if gone[ref.R1] {
				return &formula.ErrorLit{Code: "#REF!"}
			}
			return x
		}
		for row := ref.R1; row <= ref.R2; row++ {
			if !gone[row] {
				return x
			}
		}
		return &formula.ErrorLit{Code: "#REF!"}
	})
}
