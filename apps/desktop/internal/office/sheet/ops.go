package sheet

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"clarae/apps/desktop/internal/office/sheet/calc"
	"clarae/apps/desktop/internal/office/sheet/formula"
	"clarae/apps/desktop/internal/office/sheet/xlsx"
)

// SortKey is a column to sort by.
type SortKey struct {
	Col  int  `json:"col"` // absolute column index
	Desc bool `json:"desc,omitempty"`
}

// Op is one command of the grid. Op names: setCell, clear, setStyle, insertRows, insertCols,
// deleteRows, deleteCols, resize, merge, unmerge, freeze, addSheet, renameSheet, moveSheet,
// deleteSheet, sort, fill, paste. Rows, columns and indexes are 0-based.
type Op struct {
	Op    string `json:"op"`
	Sheet string `json:"sheet,omitempty"`

	Row   int    `json:"row,omitempty"`   // setCell, paste target, insert/delete rows at; freeze: frozen rows
	Col   int    `json:"col,omitempty"`   // setCell, paste target, insert/delete columns at; freeze: frozen columns
	Count int    `json:"count,omitempty"` // insert/delete count (default 1), resize span
	Value string `json:"value,omitempty"` // setCell: what the user typed
	Text  bool   `json:"text,omitempty"`  // setCell: keep the value as text

	Range *Range      `json:"range,omitempty"`
	Style *StylePatch `json:"style,omitempty"`
	Mode  string      `json:"mode,omitempty"` // clear: contents (default), formats, all; fill: series (default), copy

	Axis   string  `json:"axis,omitempty"`  // resize: "row" or "col"
	Index  int     `json:"index,omitempty"` // resize: first row or column; moveSheet: new position; addSheet: position
	Size   float64 `json:"size,omitempty"`  // resize: width in characters or height in points (0 resets)
	Hidden *bool   `json:"hidden,omitempty"`

	NewName string `json:"newName,omitempty"` // addSheet, renameSheet

	Keys      []SortKey `json:"keys,omitempty"`
	HasHeader bool      `json:"hasHeader,omitempty"`

	Source      *Range `json:"source,omitempty"`      // fill: the cells to repeat; paste: cells to copy
	SourceSheet string `json:"sourceSheet,omitempty"` // paste: the sheet of Source
	Cut         bool   `json:"cut,omitempty"`
	Force       bool   `json:"force,omitempty"` // merge: discard the other cells' content
	TSV         string `json:"tsv,omitempty"`   // paste: tab-separated text
}

// StylePatch is a partial change of a cell format (see xlsx.StylePatch).
type StylePatch = xlsx.StylePatch

// Patch is the answer of Apply, Undo and Redo.
type Patch struct {
	Cells        []RenderCell `json:"cells,omitempty"`  // the changed cells inside the window
	Reload       bool         `json:"reload,omitempty"` // the window must be redrawn: every cell is in Cells
	Sheets       []SheetInfo  `json:"sheets"`
	Recalculated int          `json:"recalculated"`
	Micros       int64        `json:"micros"`
	CanUndo      bool         `json:"canUndo"`
	CanRedo      bool         `json:"canRedo"`
	Dirty        bool         `json:"dirty"`
}

func (s *Session) patch(rep *report, win *Window, start time.Time, force bool) Patch {
	p := Patch{Sheets: nil, Recalculated: rep.evals, Micros: time.Since(start).Microseconds(), CanUndo: len(s.undo) > 0, CanRedo: len(s.redo) > 0, Dirty: s.modified}
	for _, sh := range s.wb.Sheets {
		p.Sheets = append(p.Sheets, s.sheetInfo(sh))
	}
	if win == nil {
		p.Reload = rep.reload || force
		return p
	}
	sh, err := s.sheetNamed(win.Sheet)
	if err != nil {
		p.Reload = true
		return p
	}
	if rep.reload || force {
		p.Reload = true
		p.Cells = s.queryLocked(sh, win.Range)
		return p
	}
	for ref := range rep.changed {
		if ref.sheet != sh || ref.row < win.R1 || ref.row > win.R2 || ref.col < win.C1 || ref.col > win.C2 {
			continue
		}
		if c, ok := sh.Cells[xlsx.Key(ref.row, ref.col)]; ok {
			p.Cells = append(p.Cells, s.render(ref.row, ref.col, c))
		} else {
			p.Cells = append(p.Cells, RenderCell{R: ref.row, C: ref.col})
		}
	}
	sort.Slice(p.Cells, func(i, j int) bool {
		if p.Cells[i].R != p.Cells[j].R {
			return p.Cells[i].R < p.Cells[j].R
		}
		return p.Cells[i].C < p.Cells[j].C
	})
	return p
}

// pending is what the commands of one batch left to recalculate.
type pending struct {
	roots, changed []calc.CellID
}

// Apply runs the commands in order as one undo step. If one fails the whole batch is undone and the
// error says which command failed. The patch holds the changed cells of the window.
func (s *Session) Apply(ops []Op, win *Window) (Patch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.editable(); err != nil {
		return Patch{}, err
	}
	if len(ops) == 0 {
		return Patch{}, fmt.Errorf("invalid-document: no commands")
	}
	start := time.Now()
	s.cur = newEntry()
	rep := newReport()
	var pend pending
	for i, op := range ops {
		pend = pending{}
		if err := s.applyOp(op, rep, &pend); err != nil {
			s.restore(s.cur)
			s.cur = nil
			return Patch{}, fmt.Errorf("command %d (%s): %w", i+1, op.Op, err)
		}
		s.recalc(pend.roots, pend.changed, false, rep)
	}
	s.recalc(nil, nil, true, rep)
	e := s.cur
	s.cur = nil
	if !e.empty() {
		s.undo = append(s.undo, e)
		if len(s.undo) > MaxUndo {
			s.undo = s.undo[len(s.undo)-MaxUndo:]
		}
		s.redo = nil
		s.modified = true
	}
	return s.patch(rep, win, start, false), nil
}

// Undo reverts the last step.
func (s *Session) Undo(win *Window) (Patch, error) { return s.step(win, true) }

// Redo repeats the last undone step.
func (s *Session) Redo(win *Window) (Patch, error) { return s.step(win, false) }

func (s *Session) step(win *Window, undo bool) (Patch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.editable(); err != nil {
		return Patch{}, err
	}
	from, to := &s.undo, &s.redo
	if !undo {
		from, to = &s.redo, &s.undo
	}
	if len(*from) == 0 {
		return Patch{}, fmt.Errorf("invalid-document: nothing to %s", map[bool]string{true: "undo", false: "redo"}[undo])
	}
	start := time.Now()
	e := (*from)[len(*from)-1]
	*from = (*from)[:len(*from)-1]
	inv := s.restore(e)
	*to = append(*to, inv)
	s.modified = true
	rep := newReport()
	rep.reload = true
	return s.patch(rep, win, start, true), nil
}

func (s *Session) applyOp(op Op, rep *report, pend *pending) error {
	switch op.Op {
	case "setCell":
		return s.opSetCell(op, rep, pend)
	case "clear":
		return s.opClear(op, rep, pend)
	case "setStyle":
		return s.opSetStyle(op, rep)
	case "insertRows":
		return s.opInsertDelete(op, rep, pend, false, true)
	case "deleteRows":
		return s.opInsertDelete(op, rep, pend, false, false)
	case "insertCols":
		return s.opInsertDelete(op, rep, pend, true, true)
	case "deleteCols":
		return s.opInsertDelete(op, rep, pend, true, false)
	case "resize":
		return s.opResize(op, rep)
	case "merge":
		return s.opMerge(op, rep, true)
	case "unmerge":
		return s.opMerge(op, rep, false)
	case "freeze":
		return s.opFreeze(op, rep)
	case "addSheet", "renameSheet", "moveSheet", "deleteSheet":
		return s.opSheet(op, rep, pend)
	case "sort":
		return s.opSort(op, rep, pend)
	case "fill":
		return s.opFill(op, rep, pend)
	case "paste":
		return s.opPaste(op, rep, pend)
	}
	return fmt.Errorf("invalid-document: unknown command %q", op.Op)
}

func checkCell(row, col int) error {
	if row < 0 || row > formula.MaxRow || col < 0 || col > formula.MaxCol {
		return fmt.Errorf("invalid-document: cell (%d,%d) is outside the grid", row, col)
	}
	return nil
}

func (s *Session) rangeOf(op Op) (*xlsx.Sheet, xlsx.Rect, error) {
	sh, err := s.sheetNamed(op.Sheet)
	if err != nil {
		return nil, xlsx.Rect{}, err
	}
	if op.Range == nil {
		return nil, xlsx.Rect{}, fmt.Errorf("invalid-document: the command needs a range")
	}
	r := op.Range.rect()
	if r.R1 > r.R2 {
		r.R1, r.R2 = r.R2, r.R1
	}
	if r.C1 > r.C2 {
		r.C1, r.C2 = r.C2, r.C1
	}
	if err := checkCell(r.R1, r.C1); err != nil {
		return nil, r, err
	}
	if err := checkCell(r.R2, r.C2); err != nil {
		return nil, r, err
	}
	return sh, r, nil
}

// cellsIn lists the keys of the existing cells of a rectangle, in row-major order.
func cellsIn(sh *xlsx.Sheet, r xlsx.Rect) []uint64 {
	var keys []uint64
	area := (r.R2 - r.R1 + 1) * (r.C2 - r.C1 + 1)
	if area <= len(sh.Cells) {
		for row := r.R1; row <= r.R2; row++ {
			for col := r.C1; col <= r.C2; col++ {
				if _, ok := sh.Cells[xlsx.Key(row, col)]; ok {
					keys = append(keys, xlsx.Key(row, col))
				}
			}
		}
		return keys
	}
	for k := range sh.Cells {
		row, col := xlsx.Unkey(k)
		if r.Contains(row, col) {
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	return keys
}

func (s *Session) inMergeTail(sh *xlsx.Sheet, row, col int) bool {
	for _, m := range sh.Merges {
		if m.Contains(row, col) && (row != m.R1 || col != m.C1) {
			return true
		}
	}
	return false
}

func (s *Session) opSetCell(op Op, rep *report, pend *pending) error {
	if err := checkCell(op.Row, op.Col); err != nil {
		return err
	}
	sh, err := s.sheetNamed(op.Sheet)
	if err != nil {
		return err
	}
	if len(op.Value) > 4*32767 {
		return fmt.Errorf("too-large: the text is longer than 32,767 characters")
	}
	key := xlsx.Key(op.Row, op.Col)
	old := sh.Cells[key]
	if old.Flags&xlsx.FlagSpilled != 0 {
		return fmt.Errorf("invalid-document: cannot change part of an array formula or of a spill range")
	}
	if s.inMergeTail(sh, op.Row, op.Col) {
		return fmt.Errorf("invalid-document: cannot change a merged cell that is not the top-left one")
	}
	var nc xlsx.Cell
	in := op.Value
	if !op.Text && len(strings.TrimSpace(in)) > 1 && strings.HasPrefix(in, "=") {
		node, err := formula.Parse(in)
		if err != nil {
			return fmt.Errorf("invalid-document: formula: %w", err)
		}
		nc = xlsx.Cell{S: old.S, F: &xlsx.Formula{Node: node, Text: formula.Print(node, formula.PrintOptions{File: true})}, Flags: xlsx.FlagNeedCalc}
	} else {
		nc = s.typedCell(old, in, op.Text)
	}
	id := calc.NewCellID(sh.ID, op.Row, op.Col)
	if old.F != nil && old.F.Array != nil {
		pend.changed = append(pend.changed, s.clearSpill(sh, op.Row, op.Col, *old.F.Array, xlsx.Rect{R1: -1, C1: -1, R2: -1, C2: -1}, rep)...)
	}
	s.touchCell(sh, key)
	if nc.IsEmpty() {
		delete(sh.Cells, key)
	} else {
		sh.Cells[key] = nc
	}
	s.register(sh, op.Row, op.Col, nc)
	s.bumpUsed(sh, op.Row, op.Col)
	sh.Dirty = true
	rep.mark(sh, op.Row, op.Col)
	if nc.F != nil {
		pend.roots = append(pend.roots, id)
	}
	pend.changed = append(pend.changed, id)
	return nil
}

func (s *Session) opClear(op Op, rep *report, pend *pending) error {
	sh, r, err := s.rangeOf(op)
	if err != nil {
		return err
	}
	keys := cellsIn(sh, r)
	// A part of an array cannot be cleared; the whole array can.
	for _, k := range keys {
		c := sh.Cells[k]
		if c.Flags&xlsx.FlagSpilled == 0 {
			continue
		}
		row, col := xlsx.Unkey(k)
		covered := false
		for _, ak := range ownerOf(sh, row, col) {
			ar, ac := xlsx.Unkey(ak)
			covered = covered || r.Contains(ar, ac)
		}
		if !covered {
			return fmt.Errorf("invalid-document: cannot change part of an array formula or of a spill range")
		}
	}
	mode := op.Mode
	if mode == "" {
		mode = "contents"
	}
	for _, k := range keys {
		row, col := xlsx.Unkey(k)
		c := sh.Cells[k]
		if c.Flags&xlsx.FlagSpilled != 0 {
			continue // cleared with its anchor
		}
		if c.F != nil && c.F.Array != nil {
			pend.changed = append(pend.changed, s.clearSpill(sh, row, col, *c.F.Array, xlsx.Rect{R1: -1, C1: -1, R2: -1, C2: -1}, rep)...)
		}
		s.touchCell(sh, k)
		var nc xlsx.Cell
		switch mode {
		case "contents":
			nc = xlsx.Cell{S: c.S}
		case "formats":
			nc = c
			nc.S = 0
		case "all":
		default:
			return fmt.Errorf("invalid-document: unknown clear mode %q", mode)
		}
		if nc.IsEmpty() {
			delete(sh.Cells, k)
		} else {
			sh.Cells[k] = nc
		}
		s.register(sh, row, col, nc)
		rep.mark(sh, row, col)
		pend.changed = append(pend.changed, calc.NewCellID(sh.ID, row, col))
	}
	if len(keys) > 0 {
		sh.Dirty = true
	}
	return nil
}

// ownerOf returns the keys of the array formulas whose extent holds the cell.
func ownerOf(sh *xlsx.Sheet, row, col int) []uint64 {
	var out []uint64
	for k, c := range sh.Cells {
		if c.F != nil && c.F.Array != nil && c.F.Array.Contains(row, col) {
			out = append(out, k)
		}
	}
	return out
}

const maxStyleCells = 1 << 20

func (s *Session) opSetStyle(op Op, rep *report) error {
	if op.Style == nil {
		return fmt.Errorf("invalid-document: the command needs a style")
	}
	sh, r, err := s.rangeOf(op)
	if err != nil {
		return err
	}
	st := s.wb.Styles
	memo := map[uint32]uint32{}
	apply := func(base uint32) (uint32, error) {
		if v, ok := memo[base]; ok {
			return v, nil
		}
		v, err := st.Apply(base, *op.Style)
		if err == nil {
			memo[base] = v
		}
		return v, err
	}
	wholeCols := r.R1 == 0 && r.R2 == formula.MaxRow
	wholeRows := r.C1 == 0 && r.C2 == formula.MaxCol
	switch {
	case wholeCols:
		s.touchMeta(sh)
		for c := r.C1; c <= r.C2; c++ {
			ci := sh.Cols[c]
			ns, err := apply(ci.Style)
			if err != nil {
				return err
			}
			ci.Style, ci.HasStyle = ns, true
			sh.Cols[c] = ci
		}
	case wholeRows:
		s.touchMeta(sh)
		for rr := r.R1; rr <= r.R2; rr++ {
			ri := sh.Rows[rr]
			ns, err := apply(ri.Style)
			if err != nil {
				return err
			}
			ri.Style, ri.HasStyle = ns, true
			sh.Rows[rr] = ri
		}
	}
	if wholeCols || wholeRows {
		for _, k := range cellsIn(sh, r) {
			c := sh.Cells[k]
			ns, err := apply(c.S)
			if err != nil {
				return err
			}
			s.touchCell(sh, k)
			c.S = ns
			sh.Cells[k] = c
			row, col := xlsx.Unkey(k)
			rep.mark(sh, row, col)
		}
		sh.Dirty = true
		rep.reload = true
		return nil
	}
	if (r.R2-r.R1+1)*(r.C2-r.C1+1) > maxStyleCells {
		return fmt.Errorf("too-large: the range has more than %d cells", maxStyleCells)
	}
	for row := r.R1; row <= r.R2; row++ {
		for col := r.C1; col <= r.C2; col++ {
			k := xlsx.Key(row, col)
			c := sh.Cells[k]
			ns, err := apply(c.S)
			if err != nil {
				return err
			}
			if ns == c.S {
				continue
			}
			s.touchCell(sh, k)
			c.S = ns
			sh.Cells[k] = c
			s.bumpUsed(sh, row, col)
			rep.mark(sh, row, col)
		}
	}
	sh.Dirty = true
	return nil
}

func (s *Session) opResize(op Op, rep *report) error {
	sh, err := s.sheetNamed(op.Sheet)
	if err != nil {
		return err
	}
	n := max(op.Count, 1)
	if op.Index < 0 || n > 20000 || op.Size < 0 || op.Size > 1000 {
		return fmt.Errorf("invalid-document: bad size or index")
	}
	s.touchMeta(sh)
	switch op.Axis {
	case "col":
		if op.Index+n-1 > formula.MaxCol {
			return fmt.Errorf("invalid-document: column outside the grid")
		}
		for i := op.Index; i < op.Index+n; i++ {
			ci := sh.Cols[i]
			if op.Size > 0 {
				ci.Width, ci.Custom = op.Size, true
			} else if op.Hidden == nil {
				ci.Width, ci.Custom = 0, false
			}
			if op.Hidden != nil {
				ci.Hidden = *op.Hidden
				if ci.Width == 0 {
					ci.Width = sh.DefaultColWidth
					if ci.Width == 0 {
						ci.Width = 8.43
					}
				}
			}
			if ci.Width == 0 && !ci.Hidden && !ci.HasStyle && len(ci.Extra) == 0 {
				delete(sh.Cols, i)
			} else {
				sh.Cols[i] = ci
			}
		}
	case "row":
		if op.Index+n-1 > formula.MaxRow {
			return fmt.Errorf("invalid-document: row outside the grid")
		}
		for i := op.Index; i < op.Index+n; i++ {
			ri := sh.Rows[i]
			if op.Size > 0 {
				ri.Height, ri.Custom = op.Size, true
			} else if op.Hidden == nil {
				ri.Height, ri.Custom = 0, false
			}
			if op.Hidden != nil {
				ri.Hidden = *op.Hidden
			}
			if ri.Height == 0 && !ri.Hidden && !ri.HasStyle && len(ri.Extra) == 0 {
				delete(sh.Rows, i)
			} else {
				sh.Rows[i] = ri
			}
		}
	default:
		return fmt.Errorf("invalid-document: resize needs axis \"row\" or \"col\"")
	}
	sh.Dirty = true
	rep.reload = true
	return nil
}

func (s *Session) opMerge(op Op, rep *report, merge bool) error {
	sh, r, err := s.rangeOf(op)
	if err != nil {
		return err
	}
	s.touchMeta(sh)
	if !merge {
		kept := sh.Merges[:0:0]
		for _, m := range sh.Merges {
			if !m.Intersects(r) {
				kept = append(kept, m)
			}
		}
		sh.Merges = kept
		sh.Dirty = true
		rep.reload = true
		return nil
	}
	if r.R1 == r.R2 && r.C1 == r.C2 {
		return nil
	}
	for _, m := range sh.Merges {
		if m.Intersects(r) {
			return fmt.Errorf("invalid-document: the range overlaps a merged range")
		}
	}
	var discard []uint64
	for _, k := range cellsIn(sh, r) {
		row, col := xlsx.Unkey(k)
		c := sh.Cells[k]
		if (row != r.R1 || col != r.C1) && (c.V.K != calc.Empty || c.F != nil) {
			discard = append(discard, k)
		}
	}
	if len(discard) > 0 && !op.Force {
		return fmt.Errorf("invalid-document: merging would discard the content of %d cells (repeat with force to confirm)", len(discard))
	}
	for _, k := range discard {
		s.touchCell(sh, k)
		row, col := xlsx.Unkey(k)
		c := sh.Cells[k]
		c.V, c.F, c.SI, c.Flags = calc.Blank, nil, 0, 0
		if c.IsEmpty() {
			delete(sh.Cells, k)
		} else {
			sh.Cells[k] = c
		}
		s.register(sh, row, col, c)
		rep.mark(sh, row, col)
	}
	sh.Merges = append(sh.Merges, r)
	sh.Dirty = true
	rep.reload = true
	return nil
}

func (s *Session) opFreeze(op Op, rep *report) error {
	sh, err := s.sheetNamed(op.Sheet)
	if err != nil {
		return err
	}
	if op.Row < 0 || op.Col < 0 || op.Row > 1000 || op.Col > 200 {
		return fmt.Errorf("invalid-document: bad pane position")
	}
	s.touchMeta(sh)
	sh.FreezeRows, sh.FreezeCols = op.Row, op.Col
	sh.FreezeDirty, sh.Dirty = true, true
	rep.reload = true
	return nil
}
