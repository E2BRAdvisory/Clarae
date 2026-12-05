package sheet

import (
	"bytes"
	"maps"
	"slices"

	"clarae/apps/desktop/internal/office/sheet/calc"
	"clarae/apps/desktop/internal/office/sheet/xlsx"
)

type cellOld struct {
	c  xlsx.Cell
	ok bool
}

type metaSnap struct {
	rows   map[int]xlsx.RowInfo
	cols   map[int]xlsx.ColInfo
	merges []xlsx.Rect
	fr, fc int
	dr, dc float64
	// state, the raw sheetPr (tab color) and the raw autoFilter: changed by hideSheet, tabColor, filter.
	state             string
	sheetPr, autoFilt []byte
	// the data validations, the conditional formatting and the notes
	dv    [][]byte
	cf    [][]byte
	notes []xlsx.Note
	drw   *xlsx.DrawingSnap // the charts
}

// entry is one undo step: what the commands of a batch changed, as it was before. Cells are saved one
// by one; a command that moves many cells saves the whole sheet; sizes, merges and panes are saved as
// a small snapshot. The same type holds the inverse (the redo step).
type entry struct {
	cells map[*xlsx.Sheet]map[uint64]cellOld
	meta  map[*xlsx.Sheet]*metaSnap
	snaps map[*xlsx.Sheet]*xlsx.Sheet

	sheetList []*xlsx.Sheet
	haveList  bool
	names     []xlsx.DefinedName
	haveNames bool
	tables    map[string][]byte
	haveTabs  bool
	pv        *xlsx.PivotSnap
	havePv    bool
}

func newEntry() *entry {
	return &entry{cells: map[*xlsx.Sheet]map[uint64]cellOld{}, meta: map[*xlsx.Sheet]*metaSnap{}, snaps: map[*xlsx.Sheet]*xlsx.Sheet{}}
}

func captureMeta(sh *xlsx.Sheet) *metaSnap {
	return &metaSnap{rows: maps.Clone(sh.Rows), cols: maps.Clone(sh.Cols), merges: slices.Clone(sh.Merges), fr: sh.FreezeRows, fc: sh.FreezeCols, dr: sh.DefaultRowHeight, dc: sh.DefaultColWidth,
		state: sh.State, sheetPr: sh.RawChild("sheetPr"), autoFilt: sh.RawChild("autoFilter"),
		dv: sh.RawChildren("dataValidations"), cf: sh.RawChildren("conditionalFormatting"), notes: sh.Notes(), drw: sh.SnapDrawing()}
}

func (m *metaSnap) apply(sh *xlsx.Sheet) {
	sh.Rows, sh.Cols, sh.Merges = maps.Clone(m.rows), maps.Clone(m.cols), slices.Clone(m.merges)
	if sh.FreezeRows != m.fr || sh.FreezeCols != m.fc {
		sh.FreezeDirty = true
	}
	sh.FreezeRows, sh.FreezeCols, sh.DefaultRowHeight, sh.DefaultColWidth = m.fr, m.fc, m.dr, m.dc
	sh.State = m.state
	if !bytes.Equal(sh.RawChild("sheetPr"), m.sheetPr) {
		sh.SetRawChild("sheetPr", m.sheetPr)
	}
	if !bytes.Equal(sh.RawChild("autoFilter"), m.autoFilt) {
		sh.SetRawChild("autoFilter", m.autoFilt)
	}
	sh.SetRawChildren("dataValidations", m.dv)
	sh.SetRawChildren("conditionalFormatting", m.cf)
	if !m.drw.SameAs(sh.SnapDrawing()) {
		sh.RestoreDrawing(m.drw)
	}
	if !slices.EqualFunc(sh.Notes(), m.notes, func(a, b xlsx.Note) bool { return a.SameAs(b) }) {
		sh.SetNotes(m.notes)
	}
}

func (s *Session) touchCell(sh *xlsx.Sheet, key uint64) {
	e := s.cur
	if _, ok := e.snaps[sh]; ok {
		return
	}
	m := e.cells[sh]
	if m == nil {
		m = map[uint64]cellOld{}
		e.cells[sh] = m
	}
	if _, ok := m[key]; ok {
		return
	}
	c, ok := sh.Cells[key]
	m[key] = cellOld{c, ok}
}

func (s *Session) touchMeta(sh *xlsx.Sheet) {
	e := s.cur
	if _, ok := e.snaps[sh]; ok {
		return
	}
	if _, ok := e.meta[sh]; !ok {
		e.meta[sh] = captureMeta(sh)
	}
}

// touchSnap saves the whole sheet (before a command that moves or rewrites many cells).
func (s *Session) touchSnap(sh *xlsx.Sheet) {
	e := s.cur
	if _, ok := e.snaps[sh]; ok {
		return
	}
	snap := sh.Clone()
	// Undo the changes already journaled in this step so the snapshot is the state before the step.
	for k, old := range e.cells[sh] {
		if old.ok {
			snap.Cells[k] = old.c
		} else {
			delete(snap.Cells, k)
		}
	}
	if m := e.meta[sh]; m != nil {
		m.apply(snap)
	}
	delete(e.cells, sh)
	delete(e.meta, sh)
	e.snaps[sh] = snap
}

func (s *Session) touchSheetList() {
	if !s.cur.haveList {
		s.cur.sheetList, s.cur.haveList = slices.Clone(s.wb.Sheets), true
	}
}

func (s *Session) touchNames() {
	if !s.cur.haveNames {
		s.cur.haveNames = true
		for _, n := range s.wb.Names {
			s.cur.names = append(s.cur.names, *n)
		}
	}
}

func (s *Session) touchTables() {
	if !s.cur.haveTabs {
		s.cur.tables, s.cur.haveTabs = s.wb.TableOverrides(), true
	}
}

func (s *Session) cellID(sh *xlsx.Sheet, key uint64) calc.CellID {
	r, c := xlsx.Unkey(key)
	return calc.NewCellID(sh.ID, r, c)
}

// restore puts the workbook back as the entry says and returns the entry that undoes it.
func (s *Session) restore(e *entry) *entry {
	inv := newEntry()
	if e.haveList {
		inv.sheetList, inv.haveList = slices.Clone(s.wb.Sheets), true
	}
	if e.haveNames {
		inv.haveNames = true
		for _, n := range s.wb.Names {
			inv.names = append(inv.names, *n)
		}
	}
	if e.haveTabs {
		inv.tables, inv.haveTabs = s.wb.TableOverrides(), true
	}
	if e.havePv {
		inv.pv, inv.havePv = s.wb.PivotSnapshot(), true
	}
	for sh := range e.snaps {
		inv.snaps[sh] = sh.Clone()
		for k, c := range sh.Cells {
			if c.F != nil {
				s.graph.Remove(s.cellID(sh, k))
			}
		}
	}
	for sh, m := range e.cells {
		im := map[uint64]cellOld{}
		for k := range m {
			c, ok := sh.Cells[k]
			im[k] = cellOld{c, ok}
			s.graph.Remove(s.cellID(sh, k))
		}
		inv.cells[sh] = im
	}
	for sh := range e.meta {
		inv.meta[sh] = captureMeta(sh)
	}
	if e.haveList {
		s.wb.Sheets = e.sheetList
		s.wb.MarkDirty()
	}
	if e.haveNames {
		s.wb.Names = s.wb.Names[:0:0]
		for i := range e.names {
			n := e.names[i]
			s.wb.Names = append(s.wb.Names, &n)
		}
		s.wb.MarkDirty()
	}
	if e.haveTabs {
		s.wb.SetTableOverrides(e.tables)
	}
	if e.havePv {
		s.wb.RestorePivots(e.pv)
	}
	for sh, snap := range e.snaps {
		sh.Restore(snap)
		sh.Dirty = true
		sh.FreezeDirty = true
	}
	for sh, m := range e.cells {
		for k, old := range m {
			if old.ok {
				sh.Cells[k] = old.c
			} else {
				delete(sh.Cells, k)
			}
		}
		sh.Dirty = true
	}
	for sh, m := range e.meta {
		if m.state != sh.State {
			s.wb.MarkDirty() // workbook.xml holds the visibility of the sheets
		}
		m.apply(sh)
		sh.Dirty = true
	}
	if e.haveList || e.haveNames || len(e.snaps) > 0 {
		s.reindex()
		s.rebuildGraph()
	} else {
		s.invalidateUsed()
		for sh, m := range e.cells {
			for k := range m {
				if c, ok := sh.Cells[k]; ok {
					r, col := xlsx.Unkey(k)
					s.register(sh, r, col, c)
				}
			}
		}
	}
	return inv
}

func (e *entry) empty() bool {
	return len(e.cells) == 0 && len(e.meta) == 0 && len(e.snaps) == 0 && !e.haveList && !e.haveNames && !e.haveTabs && !e.havePv
}
