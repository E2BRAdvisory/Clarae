package sheet

import (
	"strings"
	"time"

	"clarae/apps/desktop/internal/office/sheet/calc"
	"clarae/apps/desktop/internal/office/sheet/formula"
	"clarae/apps/desktop/internal/office/sheet/numfmt"
	"clarae/apps/desktop/internal/office/sheet/xlsx"
)

type cellRef struct {
	sheet    *xlsx.Sheet
	row, col int
}

// report collects what a batch of commands changed, for the patch.
type report struct {
	changed map[cellRef]struct{}
	evals   int
	reload  bool
	// count and skipped are what replace and removeDuplicates tell the patch.
	count, skipped int
	// names is set when a command touched the defined names.
	names bool
	// notesChanged is set when a command touched the notes.
	notesChanged bool
	// charts is set when a command touched the charts.
	charts bool
	// pivots is set when a command touched the pivot tables.
	pivots bool
}

// isBuiltin tells whether the engine implements a function.
func isBuiltin(name string) bool { return calc.Known(name) }

func newReport() *report { return &report{changed: map[cellRef]struct{}{}} }

func (r *report) mark(sh *xlsx.Sheet, row, col int) { r.changed[cellRef{sh, row, col}] = struct{}{} }

var spillRoots = map[string]bool{"FILTER": true, "SORT": true, "UNIQUE": true, "SEQUENCE": true}

func isSpillRoot(n formula.Node) bool {
	for {
		p, ok := n.(*formula.Paren)
		if !ok {
			break
		}
		n = p.X
	}
	c, ok := n.(*formula.Call)
	return ok && spillRoots[c.Name]
}

// recalc evaluates the roots and everything that depends on them or on the changed cells, in
// dependency order. Volatile formulas are included when volatile is true.
func (s *Session) recalc(roots, changed []calc.CellID, volatile bool, rep *report) {
	start := time.Now()
	_ = start
	for pass := 0; pass < 4; pass++ {
		roots = append(roots, s.wake(changed)...)
		order, cyclic := s.graph.Plan(roots, changed, volatile)
		var next []calc.CellID
		for _, id := range order {
			next = append(next, s.evalCell(id, rep)...)
		}
		for _, id := range cyclic {
			s.setCycle(id, rep)
		}
		roots, changed = nil, next
		if len(next) == 0 {
			return
		}
	}
}

func (s *Session) setCycle(id calc.CellID, rep *report) {
	sh := s.byID[int(id.Sheet)]
	if sh == nil {
		return
	}
	key := xlsx.Key(int(id.Row), int(id.Col))
	c, ok := sh.Cells[key]
	if !ok || c.F == nil {
		return
	}
	if c.V.K == calc.Err && c.V.ErrCode() == calc.ErrCycle && c.Warn == xlsx.WarnCycle {
		return
	}
	s.touchCell(sh, key)
	c.V, c.Warn = calc.Error(calc.ErrCycle), xlsx.WarnCycle
	c.Flags &^= xlsx.FlagNeedCalc
	sh.Cells[key] = c
	sh.Dirty = true
	rep.mark(sh, int(id.Row), int(id.Col))
}

// evalCell evaluates one formula cell and stores the result. It returns the cells that an array
// result wrote or cleared, whose dependents must be recalculated.
func (s *Session) evalCell(id calc.CellID, rep *report) []calc.CellID {
	sh := s.byID[int(id.Sheet)]
	if sh == nil {
		return nil
	}
	row, col := int(id.Row), int(id.Col)
	key := xlsx.Key(row, col)
	c, ok := sh.Cells[key]
	if !ok || c.F == nil {
		s.graph.Remove(id)
		return nil
	}
	rep.evals++
	old := c
	ctx := &calc.Ctx{Src: source{s}, Sheet: sh.ID, Row: row, Col: col, Rand: s.rng.Float64}
	var spilled []calc.CellID
	if c.F.Node == nil {
		c.Warn = xlsx.WarnUnsupported
	} else {
		v := safeEval(ctx, c.F.Node, c.F.Array != nil || isSpillRoot(c.F.Node))
		switch {
		case ctx.External:
			c.Warn = xlsx.WarnExternal
			if c.V.K == calc.Empty {
				c.V = calc.Error(calc.ErrNA)
			}
		case ctx.Unsupported:
			c.Warn = xlsx.WarnUnsupported
			if c.V.K == calc.Empty {
				c.V = calc.Error(calc.ErrName)
			}
		default:
			c.Warn = xlsx.WarnNone
			if v.K == calc.Arr {
				c, spilled = s.writeArray(sh, row, col, c, v.Array(), rep)
			} else {
				if v.K == calc.Empty {
					v = calc.Number(0)
				}
				c.V = v
				if c.F.Array != nil && v.K != calc.Arr {
					c, spilled = s.writeArray(sh, row, col, c, &calc.Array{Rows: 1, Cols: 1, V: []calc.Value{v}}, rep)
				}
			}
		}
	}
	c.Flags &^= xlsx.FlagNeedCalc
	if c.SI != 0 {
		c.SI = 0
	}
	if !old.V.Equal(c.V) || old.Warn != c.Warn || old.Flags != c.Flags || old.F != c.F {
		s.touchCell(sh, key)
		sh.Cells[key] = c
		sh.Dirty = true
		rep.mark(sh, row, col)
	}
	return spilled
}

// writeArray stores an array result: a fixed legacy array keeps its extent, a spill takes the size of
// the result and is refused (#SPILL!) if it would overwrite a cell with content.
func (s *Session) writeArray(sh *xlsx.Sheet, row, col int, c xlsx.Cell, arr *calc.Array, rep *report) (xlsx.Cell, []calc.CellID) {
	if len(arr.V) > xlsx.MaxArrayCells {
		c.V = calc.Error(calc.ErrNum)
		return c, nil
	}
	prev := xlsx.Rect{R1: row, C1: col, R2: row, C2: col}
	if c.F.Array != nil {
		prev = *c.F.Array
	}
	// A fixed array keeps the extent the file declared: capped, and counted against the cell budget.
	if c.F.Array != nil && !c.F.Dynamic {
		if area := prev.Area(); area > xlsx.MaxArrayCells || s.cellTotal()+area > xlsx.MaxCells {
			c.V = calc.Error(calc.ErrNum)
			return c, nil
		}
	}
	dynamic := c.F.Array == nil || c.F.Dynamic
	rect := prev
	if dynamic {
		rect = xlsx.Rect{R1: row, C1: col, R2: row + arr.Rows - 1, C2: col + arr.Cols - 1}
		if rect.R2 > formula.MaxRow || rect.C2 > formula.MaxCol {
			c.V = calc.Error(calc.ErrSpill)
			return s.setArrayFormula(c, nil), s.clearSpill(sh, row, col, prev, xlsx.Rect{R1: row, C1: col, R2: row, C2: col}, rep)
		}
		if s.cellTotal()+rect.Area() > xlsx.MaxCells {
			c.V = calc.Error(calc.ErrSpill)
			return s.setArrayFormula(c, nil), s.clearSpill(sh, row, col, prev, xlsx.Rect{R1: row, C1: col, R2: row, C2: col}, rep)
		}
		// Obstruction check.
		for r := rect.R1; r <= rect.R2; r++ {
			for cc := rect.C1; cc <= rect.C2; cc++ {
				if r == row && cc == col {
					continue
				}
				e, ok := sh.Cells[xlsx.Key(r, cc)]
				if !ok || (e.V.K == calc.Empty && e.F == nil) {
					continue
				}
				if e.Flags&xlsx.FlagSpilled != 0 && prev.Contains(r, cc) {
					continue
				}
				c.V = calc.Error(calc.ErrSpill)
				cleared := s.clearSpill(sh, row, col, prev, xlsx.Rect{R1: row, C1: col, R2: row, C2: col}, rep)
				s.watchObstruction(sh, row, col, rect)
				return s.setArrayFormula(c, nil), cleared
			}
		}
	}
	delete(s.obstructed, s.cellID(sh, xlsx.Key(row, col)))
	var touched []calc.CellID
	// Cells of the previous extent that the new one does not cover.
	touched = append(touched, s.clearSpill(sh, row, col, prev, rect, rep)...)
	for r := 0; r < rect.R2-rect.R1+1; r++ {
		for cc := 0; cc < rect.C2-rect.C1+1; cc++ {
			var v calc.Value
			if r < arr.Rows && cc < arr.Cols {
				v = arr.V[r*arr.Cols+cc]
			} else {
				v = calc.Error(calc.ErrNA)
			}
			if v.K == calc.Empty {
				v = calc.Number(0)
			}
			if v.K == calc.Arr || v.K == calc.Ref {
				v = calc.Error(calc.ErrValue)
			}
			if r == 0 && cc == 0 {
				c.V = v
				continue
			}
			key := xlsx.Key(rect.R1+r, rect.C1+cc)
			e := sh.Cells[key]
			if e.V.Equal(v) && e.Flags&xlsx.FlagSpilled != 0 {
				continue
			}
			s.touchCell(sh, key)
			e.V, e.F, e.SI, e.Warn = v, nil, 0, 0
			e.Flags |= xlsx.FlagSpilled
			sh.Cells[key] = e
			s.bumpUsed(sh, rect.R1+r, rect.C1+cc)
			rep.mark(sh, rect.R1+r, rect.C1+cc)
			touched = append(touched, calc.NewCellID(sh.ID, rect.R1+r, rect.C1+cc))
		}
	}
	return s.setArrayFormula(c, &rect), touched
}

// setArrayFormula returns the cell with a copy of its formula that has the new extent.
func (s *Session) setArrayFormula(c xlsx.Cell, rect *xlsx.Rect) xlsx.Cell {
	f := *c.F
	if rect != nil {
		r := *rect
		f.Array = &r
		f.Dynamic = f.Dynamic || (rect.R1 != rect.R2 || rect.C1 != rect.C2) && c.F.Array == nil
		if c.F.Array == nil {
			f.Dynamic = true
		}
	} else {
		f.Array = nil
		if f.Dynamic {
			f.Dynamic = true
		}
	}
	c.F = &f
	return c
}

// clearSpill empties the cells of the old extent that are not in keep (the anchor stays).
func (s *Session) clearSpill(sh *xlsx.Sheet, row, col int, old, keep xlsx.Rect, rep *report) []calc.CellID {
	var out []calc.CellID
	if (old.R2-old.R1+1)*(old.C2-old.C1+1) > 1_000_000 {
		return nil
	}
	for r := old.R1; r <= old.R2; r++ {
		for c := old.C1; c <= old.C2; c++ {
			if (r == row && c == col) || keep.Contains(r, c) {
				continue
			}
			key := xlsx.Key(r, c)
			e, ok := sh.Cells[key]
			if !ok || e.Flags&xlsx.FlagSpilled == 0 {
				continue
			}
			s.touchCell(sh, key)
			e.V, e.Flags = calc.Blank, e.Flags&^xlsx.FlagSpilled
			if e.IsEmpty() {
				delete(sh.Cells, key)
			} else {
				sh.Cells[key] = e
			}
			rep.mark(sh, r, c)
			out = append(out, calc.NewCellID(sh.ID, r, c))
		}
	}
	return out
}

// typedCell builds the cell for text typed by the user: a formula, a number, a date, a logical, an
// error or text. The style may change: a typed date or percentage on a General cell takes that format.
func (s *Session) typedCell(base xlsx.Cell, input string, forceText bool) xlsx.Cell {
	c := xlsx.Cell{S: base.S}
	if input == "" {
		return c
	}
	if strings.HasPrefix(input, "'") {
		c.V = calc.Text(input[1:])
		return c
	}
	if forceText || s.wb.Styles.Format(c.S, s.loc).IsText() {
		c.V = calc.Text(input)
		return c
	}
	if v, code, ok := numfmt.ParseInput(input, s.loc, s.wb.Date1904); ok {
		c.V = calc.Number(v)
		if code != "" && int(c.S) < len(s.wb.Styles.Xfs) && s.wb.Styles.Xfs[c.S].NumFmtID == 0 {
			if idx, err := s.wb.Styles.Apply(c.S, xlsx.StylePatch{NumFmt: &code}); err == nil {
				c.S = idx
			}
		}
		return c
	}
	switch strings.ToUpper(strings.TrimSpace(input)) {
	case "TRUE", strings.ToUpper(s.loc.True):
		c.V = calc.Boolean(true)
		return c
	case "FALSE", strings.ToUpper(s.loc.False):
		c.V = calc.Boolean(false)
		return c
	}
	if e, ok := calc.ParseErr(strings.TrimSpace(input)); ok && e != calc.ErrCycle {
		c.V = calc.Error(e)
		return c
	}
	c.V = calc.Text(input)
	return c
}

// watchObstruction remembers the extent a refused spill wanted: when a cell inside it changes the
// anchor is evaluated again (it is not a dependency, so that it cannot make a cycle).
func (s *Session) watchObstruction(sh *xlsx.Sheet, row, col int, want xlsx.Rect) {
	if s.obstructed == nil {
		s.obstructed = map[calc.CellID]xlsx.Rect{}
	}
	s.obstructed[s.cellID(sh, xlsx.Key(row, col))] = want
}

// wake returns the refused spills that a change of the cells may have unblocked.
func (s *Session) wake(changed []calc.CellID) []calc.CellID {
	if len(s.obstructed) == 0 {
		return nil
	}
	var out []calc.CellID
	for id, want := range s.obstructed {
		for _, ch := range changed {
			if ch.Sheet == id.Sheet && want.Contains(int(ch.Row), int(ch.Col)) && (ch.Row != id.Row || ch.Col != id.Col) {
				out = append(out, id)
				break
			}
		}
	}
	return out
}

// safeEval evaluates a formula; a panic in a function (a bug) is the error #CALC! of that cell, not a
// crash of the session.
func safeEval(ctx *calc.Ctx, n formula.Node, array bool) (v calc.Value) {
	defer func() {
		if recover() != nil {
			v = calc.Error(calc.ErrCalc)
		}
	}()
	if array {
		return calc.EvalArray(ctx, n)
	}
	return calc.EvalFormula(ctx, n)
}
