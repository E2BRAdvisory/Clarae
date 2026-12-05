package sheet

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"clarae/apps/desktop/internal/office/sheet/calc"
	"clarae/apps/desktop/internal/office/sheet/formula"
	"clarae/apps/desktop/internal/office/sheet/xlsx"
)

// rewriteAll rewrites the formula of every cell of every sheet; the cells whose tree changed are
// journaled and queued for recalculation.
func (s *Session) rewriteAll(fn func(host *xlsx.Sheet, n formula.Node) formula.Node, pend *pending) {
	for _, sh := range s.wb.Sheets {
		for k, c := range sh.Cells {
			if c.F == nil || c.F.Node == nil {
				continue
			}
			nn := fn(sh, c.F.Node)
			if nn == c.F.Node {
				continue
			}
			s.touchCell(sh, k)
			f := *c.F
			f.Node, f.Text = nn, formula.Print(nn, formula.PrintOptions{File: true})
			c.F = &f
			sh.Cells[k] = c
			sh.Dirty = true
			pend.roots = append(pend.roots, s.cellID(sh, k))
		}
	}
}

func (s *Session) rewriteNames(fn func(host string, n formula.Node) formula.Node) {
	for _, n := range s.wb.Names {
		if n.Node == nil {
			continue
		}
		host := ""
		if n.LocalSheet >= 0 {
			if sh := s.byID[n.LocalSheet]; sh != nil {
				host = sh.Name
			}
		}
		if nn := fn(host, n.Node); nn != n.Node {
			n.Node, n.Text = nn, formula.Print(nn, formula.PrintOptions{File: true})
			s.wb.MarkDirty()
		}
	}
}

// spanEdit applies an insertion (count > 0) or deletion (count < 0) at 'at' to the span [lo, hi].
func spanEdit(lo, hi, at, count int) (int, int, bool) {
	if count > 0 {
		if lo >= at {
			lo += count
		}
		if hi >= at {
			hi += count
		}
		return lo, hi, true
	}
	n := -count
	end := at + n
	if lo >= at && hi < end {
		return 0, 0, false
	}
	switch {
	case lo >= end:
		lo -= n
	case lo >= at:
		lo = at
	}
	switch {
	case hi >= end:
		hi -= n
	case hi >= at:
		hi = at - 1
	}
	return lo, hi, lo <= hi
}

func (s *Session) opInsertDelete(op Op, rep *report, pend *pending, cols, insert bool) error {
	sh, err := s.sheetNamed(op.Sheet)
	if err != nil {
		return err
	}
	at := op.Row
	max := formula.MaxRow
	if cols {
		at, max = op.Col, formula.MaxCol
	}
	count := op.Count
	if count == 0 {
		count = 1
	}
	if at < 0 || at > max || count < 1 || count > max+1 {
		return fmt.Errorf("invalid-document: bad position or count")
	}
	signed := count
	if !insert {
		signed = -count
	}
	ur, uc := s.usedRange(sh)
	used := ur
	if cols {
		used = uc
	}
	if insert && used+count > max {
		return fmt.Errorf("too-large: the rows or columns that hold data would fall off the grid")
	}
	if err := s.wb.CheckStructural(sh, cols, at, signed); err != nil {
		return err
	}
	end := at + count - 1
	axis := func(k uint64) int {
		r, c := xlsx.Unkey(k)
		if cols {
			return c
		}
		return r
	}
	for k, c := range sh.Cells {
		if c.F == nil || c.F.Array == nil || c.F.Dynamic {
			continue
		}
		lo, hi := c.F.Array.R1, c.F.Array.R2
		if cols {
			lo, hi = c.F.Array.C1, c.F.Array.C2
		}
		_ = k
		if insert && at > lo && at <= hi {
			return fmt.Errorf("invalid-document: cannot insert inside an array formula")
		}
		if !insert && at <= hi && end >= lo && (at > lo || end < hi) {
			return fmt.Errorf("invalid-document: cannot delete part of an array formula")
		}
	}
	s.touchSnap(sh)
	s.touchNames()
	s.touchTables()
	// Dynamic arrays are cleared and recalculated after the move.
	for k, c := range sh.Cells {
		if c.F != nil && c.F.Array != nil && c.F.Dynamic {
			r, col := xlsx.Unkey(k)
			s.clearSpill(sh, r, col, *c.F.Array, xlsx.Rect{R1: -1, C1: -1, R2: -1, C2: -1}, rep)
			f := *c.F
			f.Array = nil
			c = sh.Cells[k]
			c.F = &f
			sh.Cells[k] = c
		}
	}
	move := func(i int) (int, bool) {
		lo, _, ok := spanEdit(i, i, at, signed)
		return lo, ok && lo <= max // a row or column pushed past the grid is dropped, never kept off it
	}
	moved := make(map[uint64]xlsx.Cell, len(sh.Cells))
	for k, c := range sh.Cells {
		ni, ok := move(axis(k))
		if !ok {
			continue
		}
		r, col := xlsx.Unkey(k)
		if cols {
			col = ni
		} else {
			r = ni
		}
		if c.F != nil && c.F.Array != nil {
			a := *c.F.Array
			if cols {
				a.C1, a.C2, _ = spanEdit(a.C1, a.C2, at, signed)
			} else {
				a.R1, a.R2, _ = spanEdit(a.R1, a.R2, at, signed)
			}
			f := *c.F
			f.Array = &a
			c.F = &f
		}
		moved[xlsx.Key(r, col)] = c
	}
	sh.Cells = moved
	sh.ShiftNotes(cols, at, signed)
	shiftInfo := func() {
		if cols {
			nc := map[int]xlsx.ColInfo{}
			for i, ci := range sh.Cols {
				if ni, ok := move(i); ok {
					nc[ni] = ci
				}
			}
			sh.Cols = nc
			return
		}
		nr := map[int]xlsx.RowInfo{}
		for i, ri := range sh.Rows {
			if ni, ok := move(i); ok {
				nr[ni] = ri
			}
		}
		sh.Rows = nr
	}
	shiftInfo()
	var merges []xlsx.Rect
	for _, m := range sh.Merges {
		var ok bool
		if cols {
			m.C1, m.C2, ok = spanEdit(m.C1, m.C2, at, signed)
			m.C2 = min(m.C2, max)
			ok = ok && m.C1 <= m.C2
		} else {
			m.R1, m.R2, ok = spanEdit(m.R1, m.R2, at, signed)
			m.R2 = min(m.R2, max)
			ok = ok && m.R1 <= m.R2
		}
		if ok && (m.R1 != m.R2 || m.C1 != m.C2) {
			merges = append(merges, m)
		}
	}
	sh.Merges = merges
	edit := formula.Edit{Sheet: sh.Name, Cols: cols, At: at, Count: signed}
	s.rewriteAll(func(host *xlsx.Sheet, n formula.Node) formula.Node { return formula.ApplyEdit(n, host.Name, edit) }, pend)
	s.rewriteNames(func(host string, n formula.Node) formula.Node { return formula.ApplyEdit(n, host, edit) })
	s.wb.AdjustRaw(sh, edit)
	sh.Dirty = true
	s.invalidateUsed()
	s.rebuildGraph()
	for k, c := range sh.Cells {
		if c.F != nil && c.F.Dynamic && c.F.Array == nil {
			pend.roots = append(pend.roots, s.cellID(sh, k))
		}
	}
	rep.reload = true
	return nil
}

func (s *Session) opSheet(op Op, rep *report, pend *pending) error {
	switch op.Op {
	case "addSheet":
		name := op.NewName
		if name == "" {
			for i := len(s.wb.Sheets) + 1; ; i++ {
				name = "Sheet" + strconv.Itoa(i)
				if s.wb.SheetByName(name) == nil {
					break
				}
			}
		}
		if len(s.wb.Sheets) >= 255 {
			return fmt.Errorf("too-large: a workbook has at most 255 sheets here")
		}
		s.touchSheetList()
		if _, err := s.wb.AddSheet(name, op.Index); err != nil {
			return err
		}
		s.reindex()
		s.rebuildGraph()
		rep.reload = true
		return nil
	case "moveSheet":
		sh, err := s.sheetNamed(op.Sheet)
		if err != nil {
			return err
		}
		if op.Index < 0 || op.Index >= len(s.wb.Sheets) {
			return fmt.Errorf("invalid-document: bad sheet position")
		}
		s.touchSheetList()
		list := make([]*xlsx.Sheet, 0, len(s.wb.Sheets))
		for _, x := range s.wb.Sheets {
			if x != sh {
				list = append(list, x)
			}
		}
		list = append(list[:op.Index:op.Index], append([]*xlsx.Sheet{sh}, list[op.Index:]...)...)
		s.wb.Sheets = list
		s.wb.MarkDirty()
		rep.reload = true
		return nil
	case "renameSheet":
		sh, err := s.sheetNamed(op.Sheet)
		if err != nil {
			return err
		}
		if err := xlsx.ValidSheetName(op.NewName); err != nil {
			return err
		}
		if other := s.wb.SheetByName(op.NewName); other != nil && other != sh {
			return fmt.Errorf("invalid-document: a sheet named %q exists", op.NewName)
		}
		if op.NewName == sh.Name {
			return nil
		}
		if err := s.wb.CheckSheetOp(sh, "renaming"); err != nil {
			return err
		}
		for _, x := range s.wb.Sheets {
			s.touchSnap(x)
		}
		s.touchNames()
		if len(s.wb.PivotsOnSheet(sh.Name)) > 0 {
			s.touchPivots() // the pivots that sit on the sheet follow it (undo restores their sheet)
		}
		old := sh.Name
		sh.Name = op.NewName
		s.wb.RenamePivotHost(old, op.NewName)
		fn := func(n formula.Node) formula.Node { return formula.RenameSheet(n, old, op.NewName) }
		s.rewriteAll(func(_ *xlsx.Sheet, n formula.Node) formula.Node { return fn(n) }, pend)
		s.rewriteNames(func(_ string, n formula.Node) formula.Node { return fn(n) })
		s.wb.RewriteRaw(func(text string) string {
			n, err := formula.Parse(text)
			if err != nil {
				return text
			}
			return formula.Print(fn(n), formula.PrintOptions{File: true})
		}, func(loc string) string {
			oq := formula.QuoteSheet(old) + "!"
			if len(loc) >= len(oq) && strings.EqualFold(loc[:len(oq)], oq) {
				return formula.QuoteSheet(op.NewName) + "!" + loc[len(oq):]
			}
			return loc
		})
		s.wb.MarkDirty()
		sh.Dirty = true
		s.rebuildGraph()
		rep.reload = true
		return nil
	case "deleteSheet":
		sh, err := s.sheetNamed(op.Sheet)
		if err != nil {
			return err
		}
		if len(s.wb.Sheets) <= 1 {
			return fmt.Errorf("invalid-document: a workbook needs at least one sheet")
		}
		if sh.State == "" {
			visible := 0
			for _, x := range s.wb.Sheets {
				if x.State == "" {
					visible++
				}
			}
			if visible <= 1 {
				return fmt.Errorf("invalid-document: a workbook needs at least one visible sheet")
			}
		}
		if err := s.wb.CheckSheetOp(sh, "deleting"); err != nil {
			return err
		}
		for _, x := range s.wb.Sheets {
			s.touchSnap(x)
		}
		s.touchSheetList()
		s.touchNames()
		var rest []*xlsx.Sheet
		for _, x := range s.wb.Sheets {
			if x != sh {
				rest = append(rest, x)
			}
		}
		s.wb.Sheets = rest
		var names []*xlsx.DefinedName
		for _, n := range s.wb.Names {
			if n.LocalSheet != sh.ID {
				names = append(names, n)
			}
		}
		s.wb.Names = names
		s.reindex()
		name := sh.Name
		s.rewriteAll(func(host *xlsx.Sheet, n formula.Node) formula.Node { return formula.DeleteSheet(n, host.Name, name) }, pend)
		s.rewriteNames(func(host string, n formula.Node) formula.Node { return formula.DeleteSheet(n, host, name) })
		s.wb.RewriteRaw(func(text string) string {
			n, err := formula.Parse(text)
			if err != nil {
				return text
			}
			return formula.Print(formula.DeleteSheet(n, "", name), formula.PrintOptions{File: true})
		}, nil)
		s.wb.MarkDirty()
		s.rebuildGraph()
		rep.reload = true
		return nil
	}
	return fmt.Errorf("invalid-document: unknown sheet command %q", op.Op)
}

// translated returns a copy of the cell moved dRow rows and dCol columns: the formula is rebased.
func translated(c xlsx.Cell, dRow, dCol int) xlsx.Cell {
	if c.F != nil && c.F.Node != nil && (dRow != 0 || dCol != 0) {
		n := formula.Translate(c.F.Node, dRow, dCol)
		f := xlsx.Formula{Node: n, Text: formula.Print(n, formula.PrintOptions{File: true})}
		c.F = &f
		c.Flags |= xlsx.FlagNeedCalc
	} else if c.F != nil {
		f := *c.F
		f.Array = nil
		c.F = &f
	}
	c.Flags &^= xlsx.FlagSpilled
	return c
}

// visibleLines lists the rows (or the columns) of [lo, hi] that are not hidden: a hidden line stays
// where it is when the others are sorted or de-duplicated, so that filtered rows keep matching what
// the filter says.
func visibleLines(sh *xlsx.Sheet, lo, hi int, cols bool) []int {
	out := make([]int, 0, hi-lo+1)
	for i := lo; i <= hi; i++ {
		hidden := false
		if cols {
			hidden = sh.Cols[i].Hidden
		} else {
			hidden = sh.Rows[i].Hidden
		}
		if !hidden {
			out = append(out, i)
		}
	}
	return out
}

// checkMovable refuses what sort and removeDuplicates cannot do without breaking the sheet.
func (s *Session) checkMovable(sh *xlsx.Sheet, r xlsx.Rect, what string) error {
	if (r.R2-r.R1+1)*(r.C2-r.C1+1) > maxStyleCells {
		return fmt.Errorf("too-large: the range has more than %d cells", maxStyleCells)
	}
	for _, m := range sh.Merges {
		if m.Intersects(r) {
			return fmt.Errorf("invalid-document: cannot %s a range that has merged cells", what)
		}
	}
	for _, k := range cellsIn(sh, r) {
		c := sh.Cells[k]
		if c.Flags&xlsx.FlagSpilled != 0 || (c.F != nil && c.F.Array != nil) {
			return fmt.Errorf("invalid-document: cannot %s a range that has array formulas", what)
		}
	}
	return nil
}

// moveLines rewrites the lines of a block: pos[i] receives the content of the line src[i] (rows by
// default, columns if cols). The sources are read before anything is written; with rebase the formulas
// are rebased as when copied (sort), without it they keep their references (the caller then rewrites
// the references to the moved cells). Lines that do not move are left alone.
func (s *Session) moveLines(sh *xlsx.Sheet, r xlsx.Rect, cols, rebase bool, pos, src []int, rep *report, pend *pending) {
	w := r.C2 - r.C1 + 1
	if cols {
		w = r.R2 - r.R1 + 1
	}
	at := func(line, c int) uint64 {
		if cols {
			return xlsx.Key(r.R1+c, line)
		}
		return xlsx.Key(line, r.C1+c)
	}
	type line struct {
		cells []xlsx.Cell
		ok    []bool
	}
	lines := make([]line, len(src))
	for i, from := range src {
		if from == pos[i] {
			continue
		}
		lines[i] = line{make([]xlsx.Cell, w), make([]bool, w)}
		for c := 0; c < w; c++ {
			lines[i].cells[c], lines[i].ok[c] = sh.Cells[at(from, c)]
		}
	}
	for i, from := range src {
		dst := pos[i]
		if from == dst {
			continue
		}
		for c := 0; c < w; c++ {
			key := at(dst, c)
			row, col := xlsx.Unkey(key)
			s.touchCell(sh, key)
			if !lines[i].ok[c] {
				delete(sh.Cells, key)
				s.graph.Remove(s.cellID(sh, key))
				pend.changed = append(pend.changed, s.cellID(sh, key))
				rep.mark(sh, row, col)
				continue
			}
			var nc xlsx.Cell
			switch {
			case !rebase:
				nc = translated(lines[i].cells[c], 0, 0) // moved, not copied: the references stay
			case cols:
				nc = translated(lines[i].cells[c], 0, dst-from)
			default:
				nc = translated(lines[i].cells[c], dst-from, 0)
			}
			sh.Cells[key] = nc
			s.register(sh, row, col, nc)
			if nc.F != nil {
				pend.roots = append(pend.roots, s.cellID(sh, key))
			}
			pend.changed = append(pend.changed, s.cellID(sh, key))
			rep.mark(sh, row, col)
		}
	}
	sh.Dirty = true
	s.moveNoteLines(sh, r, cols, pos, src)
}

func (s *Session) opSort(op Op, rep *report, pend *pending) error {
	sh, r, err := s.rangeOf(op)
	if err != nil {
		return err
	}
	byCol := false
	switch op.Orientation {
	case "", "rows":
	case "columns":
		byCol = true
	default:
		return fmt.Errorf("invalid-document: unknown sort orientation %q", op.Orientation)
	}
	// A header stays: the first row, or the first column when the columns are reordered.
	if op.HasHeader {
		if byCol {
			r.C1++
		} else {
			r.R1++
		}
	}
	if (!byCol && r.R1 >= r.R2) || (byCol && r.C1 >= r.C2) {
		return nil
	}
	if err := s.checkMovable(sh, r, "sort"); err != nil {
		return err
	}
	keys := op.Keys
	if len(keys) == 0 {
		if byCol {
			keys = []SortKey{{Row: r.R1}}
		} else {
			keys = []SortKey{{Col: r.C1}}
		}
	}
	for _, k := range keys {
		switch {
		case byCol && (k.Row < r.R1 || k.Row > r.R2):
			return fmt.Errorf("invalid-document: the sort row %d is outside the range", k.Row)
		case !byCol && (k.Col < r.C1 || k.Col > r.C2):
			return fmt.Errorf("invalid-document: the sort column %d is outside the range", k.Col)
		}
	}
	lo, hi := r.R1, r.R2
	if byCol {
		lo, hi = r.C1, r.C2
	}
	pos := visibleLines(sh, lo, hi, byCol)
	if len(pos) < 2 {
		return nil
	}
	val := func(line int, k SortKey) calc.Value {
		if byCol {
			return sh.Cells[xlsx.Key(k.Row, line)].V
		}
		return sh.Cells[xlsx.Key(line, k.Col)].V
	}
	order := slices.Clone(pos) // order[i] is the line that goes to pos[i]
	sort.SliceStable(order, func(a, b int) bool {
		for _, k := range keys {
			va, vb := val(order[a], k), val(order[b], k)
			ea, eb := va.K == calc.Empty, vb.K == calc.Empty
			switch {
			case ea && eb:
				continue
			case ea:
				return false
			case eb:
				return true
			}
			c := calc.Compare(va, vb)
			if c == 0 {
				continue
			}
			if k.Desc {
				return c > 0
			}
			return c < 0
		}
		return false
	})
	s.moveLines(sh, r, byCol, true, pos, order, rep, pend)
	return nil
}

var trailingNum = regexp.MustCompile(`^(.*?)(\d+)(\D*)$`)

func (s *Session) opFill(op Op, rep *report, pend *pending) error {
	sh, t, err := s.rangeOf(op)
	if err != nil {
		return err
	}
	if op.Source == nil {
		return fmt.Errorf("invalid-document: fill needs a source")
	}
	src := op.Source.rect()
	if err := checkCell(src.R1, src.C1); err != nil {
		return err
	}
	if err := checkCell(src.R2, src.C2); err != nil {
		return err
	}
	if (t.R2-t.R1+1)*(t.C2-t.C1+1) > maxStyleCells {
		return fmt.Errorf("too-large: the range has more than %d cells", maxStyleCells)
	}
	vertical := t.C1 == src.C1 && t.C2 == src.C2
	horizontal := t.R1 == src.R1 && t.R2 == src.R2
	var forward bool
	switch {
	case vertical && t.R2 > src.R2 && t.R1 == src.R1:
		forward = true
	case vertical && t.R1 < src.R1 && t.R2 == src.R2:
	case horizontal && t.C2 > src.C2 && t.C1 == src.C1:
		forward, vertical = true, false
	case horizontal && t.C1 < src.C1 && t.C2 == src.C2:
		vertical = false
	default:
		return fmt.Errorf("invalid-document: the fill range must extend the source in one direction")
	}
	mode := op.Mode
	lines := src.C2 - src.C1 + 1
	n := src.R2 - src.R1 + 1
	if !vertical {
		lines, n = src.R2-src.R1+1, src.C2-src.C1+1
	}
	at := func(line, i int) (int, int) { // position of the i-th source cell of a line
		if vertical {
			return src.R1 + i, src.C1 + line
		}
		return src.R1 + line, src.C1 + i
	}
	for line := 0; line < lines; line++ {
		cells := make([]xlsx.Cell, n)
		for i := 0; i < n; i++ {
			r, c := at(line, i)
			cells[i] = sh.Cells[xlsx.Key(r, c)]
		}
		// Series detection.
		numeric := n >= 1
		textNum := n >= 1
		for _, c := range cells {
			if c.F != nil || c.V.K != calc.Num {
				numeric = false
			}
			if c.F != nil || c.V.K != calc.Str || !trailingNum.MatchString(c.V.S) {
				textNum = false
			}
		}
		step := 0.0
		series := false
		switch {
		case mode == "copy":
		case numeric && n >= 2:
			step, series = (cells[n-1].V.N-cells[0].V.N)/float64(n-1), true
		case numeric && (mode == "series" || s.wb.Styles.Format(cells[0].S, s.loc).IsDate()):
			step, series = 1, true
		case textNum && n == 1:
			step, series = 1, true
		case textNum && n >= 2:
			m0, m1 := trailingNum.FindStringSubmatch(cells[0].V.S), trailingNum.FindStringSubmatch(cells[1].V.S)
			a, _ := strconv.Atoi(m0[2])
			b, _ := strconv.Atoi(m1[2])
			step, series = float64(b-a), true
		}
		// Target offsets.
		var offsets []int
		if forward {
			for d := n; d < n+countAlong(t, src, vertical, true); d++ {
				offsets = append(offsets, d)
			}
		} else {
			for d := -1; d >= -countAlong(t, src, vertical, false); d-- {
				offsets = append(offsets, d)
			}
		}
		for _, d := range offsets {
			si := ((d % n) + n) % n
			sr, sc := at(line, si)
			tr, tc := sr, sc
			// The target is d - si cells further along the axis from the cycled source cell.
			if vertical {
				tr = src.R1 + d
			} else {
				tc = src.C1 + d
			}
			nc := translated(cells[si], tr-sr, tc-sc)
			if series && cells[si].F == nil {
				switch cells[si].V.K {
				case calc.Num:
					nc.V = calc.Number(cells[0].V.N + step*float64(d))
				case calc.Str:
					m := trailingNum.FindStringSubmatch(cells[0].V.S)
					base, _ := strconv.Atoi(m[2])
					val := base + int(math.Round(step))*d
					if val >= 0 {
						num := strconv.Itoa(val)
						for len(num) < len(m[2]) {
							num = "0" + num
						}
						nc.V = calc.Text(m[1] + num + m[3])
					}
				}
				nc.SI = 0
			}
			key := xlsx.Key(tr, tc)
			if old := sh.Cells[key]; old.Flags&xlsx.FlagSpilled != 0 {
				return fmt.Errorf("invalid-document: cannot change part of an array formula or of a spill range")
			}
			s.touchCell(sh, key)
			if nc.IsEmpty() {
				delete(sh.Cells, key)
			} else {
				sh.Cells[key] = nc
			}
			s.register(sh, tr, tc, nc)
			s.bumpUsed(sh, tr, tc)
			if nc.F != nil {
				pend.roots = append(pend.roots, s.cellID(sh, key))
			}
			pend.changed = append(pend.changed, s.cellID(sh, key))
			rep.mark(sh, tr, tc)
		}
	}
	sh.Dirty = true
	return nil
}

func countAlong(t, src xlsx.Rect, vertical, forward bool) int {
	switch {
	case vertical && forward:
		return t.R2 - src.R2
	case vertical:
		return src.R1 - t.R1
	case forward:
		return t.C2 - src.C2
	}
	return src.C1 - t.C1
}

func (s *Session) opPaste(op Op, rep *report, pend *pending) error {
	if err := checkCell(op.Row, op.Col); err != nil {
		return err
	}
	sh, err := s.sheetNamed(op.Sheet)
	if err != nil {
		return err
	}
	if op.Source == nil {
		rd := csv.NewReader(bytes.NewReader([]byte(strings.TrimSuffix(strings.ReplaceAll(op.TSV, "\r\n", "\n"), "\n"))))
		rd.Comma = '\t'
		rd.FieldsPerRecord = -1
		rd.LazyQuotes = true
		total := 0
		for r := 0; ; r++ {
			rec, err := rd.Read()
			if err != nil {
				if err.Error() == "EOF" {
					break
				}
				return fmt.Errorf("invalid-document: pasted text: %w", err)
			}
			total += len(rec)
			if total > maxStyleCells {
				return fmt.Errorf("too-large: the pasted text has more than %d cells", maxStyleCells)
			}
			for c, text := range rec {
				if op.Row+r > formula.MaxRow || op.Col+c > formula.MaxCol {
					return fmt.Errorf("invalid-document: the pasted text does not fit in the grid")
				}
				if err := s.opSetCell(Op{Op: "setCell", Sheet: sh.Name, Row: op.Row + r, Col: op.Col + c, Value: text}, rep, pend); err != nil {
					return err
				}
			}
		}
		return nil
	}
	srcSheet := sh
	if op.SourceSheet != "" {
		if srcSheet, err = s.sheetNamed(op.SourceSheet); err != nil {
			return err
		}
	}
	src := op.Source.rect()
	if err := checkCell(src.R1, src.C1); err != nil {
		return err
	}
	if err := checkCell(src.R2, src.C2); err != nil {
		return err
	}
	h, w := src.R2-src.R1+1, src.C2-src.C1+1
	if h*w > maxStyleCells {
		return fmt.Errorf("too-large: the range has more than %d cells", maxStyleCells)
	}
	if op.Row+h-1 > formula.MaxRow || op.Col+w-1 > formula.MaxCol {
		return fmt.Errorf("invalid-document: the copied cells do not fit in the grid")
	}
	dr, dc := op.Row-src.R1, op.Col-src.C1
	dst := xlsx.Rect{R1: op.Row, C1: op.Col, R2: op.Row + h - 1, C2: op.Col + w - 1}
	// Read the source first (the ranges may overlap).
	type item struct {
		c  xlsx.Cell
		ok bool
	}
	items := make([]item, h*w)
	for r := 0; r < h; r++ {
		for c := 0; c < w; c++ {
			cell, ok := srcSheet.Cells[xlsx.Key(src.R1+r, src.C1+c)]
			items[r*w+c] = item{cell, ok}
		}
	}
	for _, k := range cellsIn(sh, dst) {
		if sh.Cells[k].Flags&xlsx.FlagSpilled != 0 {
			return fmt.Errorf("invalid-document: cannot change part of an array formula or of a spill range")
		}
	}
	for _, m := range sh.Merges {
		if m.Intersects(dst) && (srcSheet != sh || !m.Intersects(src)) {
			return fmt.Errorf("invalid-document: the destination overlaps a merged range")
		}
	}
	for r := 0; r < h; r++ {
		for c := 0; c < w; c++ {
			it := items[r*w+c]
			tr, tc := dst.R1+r, dst.C1+c
			key := xlsx.Key(tr, tc)
			s.touchCell(sh, key)
			old := sh.Cells[key]
			if old.F != nil && old.F.Array != nil {
				pend.changed = append(pend.changed, s.clearSpill(sh, tr, tc, *old.F.Array, xlsx.Rect{R1: -1, C1: -1, R2: -1, C2: -1}, rep)...)
			}
			if !it.ok {
				delete(sh.Cells, key)
				s.graph.Remove(s.cellID(sh, key))
			} else {
				nc := it.c
				if op.Cut {
					nc = translated(nc, 0, 0)
				} else {
					nc = translated(nc, dr, dc)
				}
				nc.SI = 0
				sh.Cells[key] = nc
				s.register(sh, tr, tc, nc)
				s.bumpUsed(sh, tr, tc)
				if nc.F != nil {
					pend.roots = append(pend.roots, s.cellID(sh, key))
				}
			}
			pend.changed = append(pend.changed, s.cellID(sh, key))
			rep.mark(sh, tr, tc)
		}
	}
	if op.Cut {
		for r := src.R1; r <= src.R2; r++ {
			for c := src.C1; c <= src.C2; c++ {
				if srcSheet == sh && dst.Contains(r, c) {
					continue
				}
				key := xlsx.Key(r, c)
				if _, ok := srcSheet.Cells[key]; !ok {
					continue
				}
				s.touchCell(srcSheet, key)
				delete(srcSheet.Cells, key)
				s.graph.Remove(s.cellID(srcSheet, key))
				pend.changed = append(pend.changed, s.cellID(srcSheet, key))
				rep.mark(srcSheet, r, c)
				srcSheet.Dirty = true
			}
		}
		srcName, dstName := srcSheet.Name, sh.Name
		s.rewriteAll(func(host *xlsx.Sheet, n formula.Node) formula.Node {
			return moveRefs(n, host.Name, srcName, src, dr, dc, dstName)
		}, pend)
		s.touchNames()
		s.rewriteNames(func(host string, n formula.Node) formula.Node {
			return moveRefs(n, host, srcName, src, dr, dc, dstName)
		})
		for _, id := range pend.roots {
			if x := s.byID[int(id.Sheet)]; x != nil {
				if c, ok := x.Cells[xlsx.Key(int(id.Row), int(id.Col))]; ok {
					s.register(x, int(id.Row), int(id.Col), c)
				}
			}
		}
	}
	s.moveNotes(srcSheet, sh, src, dr, dc, op.Cut)
	// Merges inside the source come along.
	if srcSheet != sh || !op.Cut {
		s.touchMeta(sh)
		for _, m := range srcSheet.Merges {
			if m.R1 >= src.R1 && m.R2 <= src.R2 && m.C1 >= src.C1 && m.C2 <= src.C2 {
				sh.Merges = append(sh.Merges, xlsx.Rect{R1: m.R1 + dr, C1: m.C1 + dc, R2: m.R2 + dr, C2: m.C2 + dc})
			}
		}
		rep.reload = true
	}
	sh.Dirty = true
	return nil
}

// moveRefs rewrites the references into a rectangle that was cut and pasted dRow, dCol away.
func moveRefs(n formula.Node, host, srcSheet string, src xlsx.Rect, dRow, dCol int, dstSheet string) formula.Node {
	return formula.Transform(n, func(x formula.Node) formula.Node {
		r, ok := x.(*formula.Ref)
		if !ok || r.Book != "" || r.Sheet2 != "" || r.Whole != formula.WholeNone {
			return x
		}
		sheet := host
		if r.HasSheet {
			sheet = r.Sheet
		}
		if !formula.SameSheet(sheet, srcSheet) || r.R1 < src.R1 || r.R2 > src.R2 || r.C1 < src.C1 || r.C2 > src.C2 {
			return x
		}
		out := *r
		out.R1, out.R2, out.C1, out.C2 = r.R1+dRow, r.R2+dRow, r.C1+dCol, r.C2+dCol
		if !formula.SameSheet(srcSheet, dstSheet) {
			out.Sheet, out.HasSheet = dstSheet, true
		}
		return &out
	})
}
