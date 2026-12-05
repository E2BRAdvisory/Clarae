package sheet

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"clarae/apps/desktop/internal/office/sheet/calc"
	"clarae/apps/desktop/internal/office/sheet/formula"
	"clarae/apps/desktop/internal/office/sheet/xlsx"
)

// Filter condition operators (CondDTO.Op). blank and notBlank stand alone; the others take Val.
const (
	CondEqual          = xlsx.CondEqual
	CondNotEqual       = xlsx.CondNotEqual
	CondGreater        = xlsx.CondGreater
	CondGreaterOrEqual = xlsx.CondGreaterOrEqual
	CondLess           = xlsx.CondLess
	CondLessOrEqual    = xlsx.CondLessOrEqual
	CondContains       = xlsx.CondContains
	CondNotContains    = xlsx.CondNotContains
	CondBeginsWith     = xlsx.CondBeginsWith
	CondEndsWith       = xlsx.CondEndsWith
	CondBlank          = xlsx.CondBlank
	CondNotBlank       = xlsx.CondNotBlank
)

// CondDTO is one condition of a custom filter.
type CondDTO struct {
	Op  string `json:"op"`
	Val string `json:"val,omitempty"`
}

// FilterCriterion is the criterion of one column of an auto filter, in an op and in the Info of a
// sheet. A column shows either the cells whose text is in Values (with Blank: the empty ones too; with
// no Values, only the empty ones) or the cells that satisfy Conds (one or two, joined by And or by
// "or"). In an op Values is the list; what Info and Layout answer has no Values (a list can have
// thousands of entries and every patch carries it): ValueCount says how many there are, and
// FilterValues lists them with their Checked flags. The text of a cell is compared as it is displayed, ignoring case. Active and Unsupported are
// only answered: an unsupported criterion (top 10, color, dates, a wildcard in the middle of the text)
// is kept as it is in the file, cannot be evaluated and blocks the changes of the other columns.
type FilterCriterion struct {
	Col          int       `json:"col"`
	Values       []string  `json:"values,omitempty"`
	Blank        bool      `json:"blank,omitempty"`
	Conds        []CondDTO `json:"conds,omitempty"`
	And          bool      `json:"and,omitempty"`
	HiddenButton bool      `json:"hiddenButton,omitempty"`
	ValueCount   int       `json:"valueCount,omitempty"`
	Active       bool      `json:"active,omitempty"`
	Unsupported  bool      `json:"unsupported,omitempty"`
}

// FilterInfo is the auto filter of a sheet: the range (the first row holds the buttons) and the
// columns that have a criterion or a hidden button.
type FilterInfo struct {
	Range   Range             `json:"range"`
	Columns []FilterCriterion `json:"columns,omitempty"`
}

// FilterValue is one entry of the drop-down list of a column.
type FilterValue struct {
	Text    string `json:"text"` // as displayed
	Count   int    `json:"count"`
	Blank   bool   `json:"blank,omitempty"`  // the entry of the empty cells
	Checked bool   `json:"checked"`          // the current criterion of the column shows it
	Number  bool   `json:"number,omitempty"` // the cells hold numbers
}

// FilterValueList is the answer of FilterValues.
type FilterValueList struct {
	Values []FilterValue `json:"values"`
	// Truncated is set when the column has more than MaxFilterListValues distinct values.
	Truncated bool `json:"truncated,omitempty"`
}

// FuncInfo describes a function of the engine (name, category, signature, arity) for the insert-function
// dialog.
type FuncInfo = calc.FuncInfo

// Functions lists the functions the engine evaluates, sorted by name.
func Functions() []FuncInfo { return calc.Catalog() }

// MaxFilterListValues caps the distinct values FilterValues lists.
const MaxFilterListValues = 10_000

func criterionOf(c xlsx.FilterColumn) FilterCriterion {
	fc := FilterCriterion{Col: c.Col, ValueCount: len(c.Values), Blank: c.Blank, And: c.And, HiddenButton: c.HiddenButton, Active: c.Active(), Unsupported: c.Unsupported()}
	for _, cd := range c.Conds {
		fc.Conds = append(fc.Conds, CondDTO{Op: cd.Op, Val: cd.Val})
	}
	return fc
}

func columnOf(c FilterCriterion) (xlsx.FilterColumn, error) {
	fc := xlsx.FilterColumn{Col: c.Col, Values: slices.Clone(c.Values), Blank: c.Blank, And: c.And, HiddenButton: c.HiddenButton}
	for _, cd := range c.Conds {
		fc.Conds = append(fc.Conds, xlsx.FilterCond{Op: cd.Op, Val: cd.Val})
	}
	// A lone "blank" condition is the list of the empty cells.
	if len(fc.Conds) == 1 && fc.Conds[0].Op == CondBlank && len(fc.Values) == 0 && !fc.Blank {
		fc.Conds, fc.Blank = nil, true
	}
	if err := xlsx.ValidateFilterColumn(fc); err != nil {
		return fc, err
	}
	return fc, nil
}

// filterInfo describes the auto filter of a sheet (nil if there is none or it cannot be read).
func (s *Session) filterInfo(sh *xlsx.Sheet) *FilterInfo {
	raw := sh.AutoFilterRaw()
	if len(raw) == 0 {
		delete(s.filterCache, sh)
		return nil
	}
	// The raw XML is replaced, never changed in place, so the address of its first byte tells whether
	// it is the one that was parsed (the cache keeps it alive).
	if e, ok := s.filterCache[sh]; ok && &e.raw[0] == &raw[0] && len(e.raw) == len(raw) {
		return e.info
	}
	af, err := sh.AutoFilter()
	if err != nil || af == nil {
		return nil
	}
	fi := &FilterInfo{Range: fromRect(af.Range)}
	for _, c := range af.Columns {
		fi.Columns = append(fi.Columns, criterionOf(c))
	}
	if s.filterCache == nil {
		s.filterCache = map[*xlsx.Sheet]filterCacheEntry{}
	}
	s.filterCache[sh] = filterCacheEntry{raw: raw, info: fi}
	return fi
}

type filterCacheEntry struct {
	raw  []byte
	info *FilterInfo
}

// view is a cell as a filter sees it.
type view struct {
	text, lower string
	num         float64
	isNum       bool
	blank       bool
}

func (s *Session) viewOf(row, col int, c xlsx.Cell) view {
	text := s.render(row, col, c).Text
	return view{text: text, lower: strings.ToLower(text), num: c.V.N, isNum: c.V.K == calc.Num, blank: text == ""}
}

func parseNum(v string) (float64, bool) {
	f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	return f, err == nil && f == f
}

func compileCond(cd xlsx.FilterCond) func(view) bool {
	lv := strings.ToLower(cd.Val)
	n, isN := parseNum(cd.Val)
	eq := func(v view) bool {
		if isN && v.isNum {
			return v.num == n
		}
		return v.lower == lv
	}
	rel := func(test func(cmp int) bool) func(view) bool {
		return func(v view) bool {
			switch {
			case isN && v.isNum:
				c := 0
				if v.num < n {
					c = -1
				} else if v.num > n {
					c = 1
				}
				return test(c)
			case !isN && !v.isNum && !v.blank:
				return test(strings.Compare(v.lower, lv))
			}
			return false
		}
	}
	switch cd.Op {
	case CondBlank:
		return func(v view) bool { return v.blank }
	case CondNotBlank:
		return func(v view) bool { return !v.blank }
	case CondEqual:
		return eq
	case CondNotEqual:
		return func(v view) bool { return !eq(v) }
	case CondGreater:
		return rel(func(c int) bool { return c > 0 })
	case CondGreaterOrEqual:
		return rel(func(c int) bool { return c >= 0 })
	case CondLess:
		return rel(func(c int) bool { return c < 0 })
	case CondLessOrEqual:
		return rel(func(c int) bool { return c <= 0 })
	case CondContains:
		return func(v view) bool { return strings.Contains(v.lower, lv) }
	case CondNotContains:
		return func(v view) bool { return !strings.Contains(v.lower, lv) }
	case CondBeginsWith:
		return func(v view) bool { return strings.HasPrefix(v.lower, lv) }
	case CondEndsWith:
		return func(v view) bool { return strings.HasSuffix(v.lower, lv) }
	}
	return func(view) bool { return true }
}

// predicate compiles the criterion of a column; nil for one that filters nothing or cannot be
// evaluated.
func predicate(c xlsx.FilterColumn) func(view) bool {
	switch {
	case c.Unsupported() || !c.Active():
		return nil
	case len(c.Values) > 0 || c.Blank:
		set := make(map[string]struct{}, len(c.Values))
		for _, v := range c.Values {
			set[strings.ToLower(v)] = struct{}{}
		}
		blank := c.Blank
		return func(v view) bool {
			if v.blank {
				return blank
			}
			_, ok := set[v.lower]
			return ok
		}
	}
	first := compileCond(c.Conds[0])
	if len(c.Conds) == 1 {
		return first
	}
	second, and := compileCond(c.Conds[1]), c.And
	return func(v view) bool {
		if and {
			return first(v) && second(v)
		}
		return first(v) || second(v)
	}
}

type colPred struct {
	col  int
	pred func(view) bool
}

func predicates(af *xlsx.AutoFilter, except int) []colPred {
	var out []colPred
	for _, c := range af.Columns {
		if c.Col == except {
			continue
		}
		if p := predicate(c); p != nil {
			out = append(out, colPred{c.Col, p})
		}
	}
	return out
}

func (s *Session) rowPasses(sh *xlsx.Sheet, row int, preds []colPred) bool {
	for _, p := range preds {
		if !p.pred(s.viewOf(row, p.col, sh.Cells[xlsx.Key(row, p.col)])) {
			return false
		}
	}
	return true
}

func setRowHidden(sh *xlsx.Sheet, row int, hidden bool) {
	ri := sh.Rows[row]
	if ri.Hidden == hidden {
		return
	}
	ri.Hidden = hidden
	if ri.Height == 0 && !ri.Hidden && !ri.HasStyle && len(ri.Extra) == 0 && !ri.Custom {
		delete(sh.Rows, row)
		return
	}
	sh.Rows[row] = ri
}

// applyFilter hides the rows below the header that do not pass every criterion and shows the others.
// The caller has journaled the metadata of the sheet.
func (s *Session) applyFilter(sh *xlsx.Sheet, af *xlsx.AutoFilter) {
	r1, r2 := af.Range.R1+1, af.Range.R2
	preds := predicates(af, -1)
	if len(preds) == 0 {
		for row := range sh.Rows {
			if row >= r1 && row <= r2 {
				setRowHidden(sh, row, false)
			}
		}
		return
	}
	for row := r1; row <= r2; row++ {
		setRowHidden(sh, row, !s.rowPasses(sh, row, preds))
	}
}

// refuseUnsupported fails if a column with a criterion that cannot be evaluated is in the way: the
// rows it hides could not be told apart from the others.
func refuseUnsupported(af *xlsx.AutoFilter) error {
	for _, col := range af.Columns {
		if col.Unsupported() {
			return fmt.Errorf("unsupported: the filter of column %s has a condition this editor cannot evaluate (top 10, color, date groups...): clear it first or change the filter in the system application", formula.ColName(col.Col))
		}
	}
	return nil
}

// currentRegion is the block of data around a cell, bounded by empty rows and columns and by the used
// range. Each side grows as far as it can before the others are looked at again, so the cost is
// linear in the size of the block.
func (s *Session) currentRegion(sh *xlsx.Sheet, row, col int) (xlsx.Rect, bool) {
	ur, uc := s.usedRange(sh)
	has := func(r, c int) bool {
		if r < 0 || c < 0 || r > ur || c > uc {
			return false
		}
		cell, ok := sh.Cells[xlsx.Key(r, c)]
		return ok && (cell.V.K != calc.Empty || cell.F != nil)
	}
	r := xlsx.Rect{R1: row, C1: col, R2: row, C2: col}
	if !has(row, col) {
		found := false
		for dr := -1; dr <= 1 && !found; dr++ {
			for dc := -1; dc <= 1; dc++ {
				found = found || has(row+dr, col+dc)
			}
		}
		if !found {
			return r, false
		}
	}
	any := func(r1, c1, r2, c2 int) bool {
		for rr := r1; rr <= r2; rr++ {
			for cc := c1; cc <= c2; cc++ {
				if has(rr, cc) {
					return true
				}
			}
		}
		return false
	}
	for changed := true; changed; {
		changed = false
		for r.R1 > 0 && any(r.R1-1, r.C1-1, r.R1-1, r.C2+1) {
			r.R1--
			changed = true
		}
		for r.R2 < ur && any(r.R2+1, r.C1-1, r.R2+1, r.C2+1) {
			r.R2++
			changed = true
		}
		for r.C1 > 0 && any(r.R1-1, r.C1-1, r.R2+1, r.C1-1) {
			r.C1--
			changed = true
		}
		for r.C2 < uc && any(r.R1-1, r.C2+1, r.R2+1, r.C2+1) {
			r.C2++
			changed = true
		}
	}
	return r, true
}

const filterDBName = "_xlnm._FilterDatabase"

// syncFilterName keeps the hidden name that spreadsheet applications write for an auto filter in step
// with it (af nil removes it). The caller has journaled the names.
func (s *Session) syncFilterName(sh *xlsx.Sheet, af *xlsx.AutoFilter) {
	var kept []*xlsx.DefinedName
	var found *xlsx.DefinedName
	for _, n := range s.wb.Names {
		if strings.EqualFold(n.Name, filterDBName) && n.LocalSheet == sh.ID {
			if af == nil || found != nil {
				continue
			}
			found = n
		}
		kept = append(kept, n)
	}
	if af != nil {
		text := xlsx.FilterNameFor(sh.Name, af.Range)
		if found == nil {
			found = &xlsx.DefinedName{Name: filterDBName, LocalSheet: sh.ID, Hidden: true}
			kept = append(kept, found)
		}
		found.Text, found.Node = text, nil
		if n, err := formula.Parse(text); err == nil {
			found.Node = n
		}
	}
	s.wb.Names = kept
	s.wb.MarkDirty()
}

func (s *Session) opFilter(op Op, rep *report) error {
	sh, err := s.sheetNamed(op.Sheet)
	if err != nil {
		return err
	}
	af, err := sh.AutoFilter()
	if err != nil {
		return err
	}
	var rect xlsx.Rect
	switch {
	case op.Range != nil:
		_, rect, err = s.rangeOf(op)
		if err != nil {
			return err
		}
		if rect.R1 == rect.R2 && rect.C1 == rect.C2 {
			var ok bool
			if rect, ok = s.currentRegion(sh, rect.R1, rect.C1); !ok {
				return fmt.Errorf("invalid-document: there is no data to filter here")
			}
		}
	case af != nil:
		rect = af.Range // no range: the filter is applied again
	default:
		return fmt.Errorf("invalid-document: the filter needs a range")
	}
	if ur, _ := s.usedRange(sh); rect.R2 > ur {
		rect.R2 = max(ur, rect.R1) // a whole-column selection stops at the last row that holds something
	}
	for _, t := range s.wb.TableRanges(sh) {
		if t.Intersects(rect) {
			return fmt.Errorf("unsupported: the range overlaps a table, which has its own filter buttons")
		}
	}
	var naf *xlsx.AutoFilter
	if af == nil {
		naf = &xlsx.AutoFilter{}
	} else {
		naf = af.Clone()
	}
	naf.Retarget(rect)
	if len(op.Criteria) > formula.MaxCol+1 {
		return fmt.Errorf("too-large: too many filter criteria")
	}
	for _, c := range op.Criteria {
		if c.Col < rect.C1 || c.Col > rect.C2 {
			return fmt.Errorf("invalid-document: the filter column %d is outside the range", c.Col)
		}
		col, err := columnOf(c)
		if err != nil {
			return err
		}
		naf.SetColumn(col)
	}
	if err := refuseUnsupported(naf); err != nil {
		return err
	}
	s.touchMeta(sh)
	s.touchNames()
	if err := sh.SetAutoFilter(naf); err != nil {
		return err
	}
	s.syncFilterName(sh, naf)
	if af != nil {
		// Rows the old filter hid and the new range no longer covers must not stay hidden with no
		// filter left to show them.
		if len(predicates(af, -1)) > 0 {
			for row := range sh.Rows {
				if row > af.Range.R1 && row <= af.Range.R2 && (row <= rect.R1 || row > rect.R2) {
					setRowHidden(sh, row, false)
				}
			}
		}
	}
	// A filter that is only created does not touch the rows (some may be hidden by hand).
	if af != nil || len(predicates(naf, -1)) > 0 {
		s.applyFilter(sh, naf)
	}
	sh.Dirty = true
	rep.reload = true
	return nil
}

func (s *Session) opClearFilter(op Op, rep *report) error {
	sh, err := s.sheetNamed(op.Sheet)
	if err != nil {
		return err
	}
	af, err := sh.AutoFilter()
	if err != nil {
		return err
	}
	if af == nil {
		return nil
	}
	remove := op.Mode == "remove"
	if op.Mode != "" && op.Mode != "criteria" && !remove {
		return fmt.Errorf("invalid-document: unknown clearFilter mode %q", op.Mode)
	}
	s.touchMeta(sh)
	s.touchNames()
	if remove {
		if err := sh.SetAutoFilter(nil); err != nil {
			return err
		}
		s.syncFilterName(sh, nil)
		for row := range sh.Rows {
			if row > af.Range.R1 && row <= af.Range.R2 {
				setRowHidden(sh, row, false)
			}
		}
		sh.Dirty = true
		rep.reload = true
		return nil
	}
	naf := af.Clone()
	clear := map[int]bool{}
	for _, c := range op.Cols {
		clear[c] = true
	}
	for _, c := range af.Columns {
		if len(clear) == 0 || clear[c.Col] {
			naf.SetColumn(xlsx.FilterColumn{Col: c.Col, HiddenButton: c.HiddenButton})
		}
	}
	if err := refuseUnsupported(naf); err != nil {
		return err
	}
	if err := sh.SetAutoFilter(naf); err != nil {
		return err
	}
	s.applyFilter(sh, naf)
	sh.Dirty = true
	rep.reload = true
	return nil
}

// FilterValues lists the distinct values of a column of the auto filter of a sheet with how many rows
// hold each, for its drop-down list. Only the rows that the other columns let through are counted (as
// in the spreadsheet applications); Checked says whether the column's own criterion shows the value.
// The list is sorted: numbers, then text, then the empty cells.
func (s *Session) FilterValues(sheetName string, col int) (FilterValueList, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.check(); err != nil {
		return FilterValueList{}, err
	}
	sh, err := s.sheetNamed(sheetName)
	if err != nil {
		return FilterValueList{}, err
	}
	af, err := sh.AutoFilter()
	if err != nil {
		return FilterValueList{}, err
	}
	if af == nil {
		return FilterValueList{}, fmt.Errorf("invalid-document: the sheet has no auto filter")
	}
	if col < af.Range.C1 || col > af.Range.C2 {
		return FilterValueList{}, fmt.Errorf("invalid-document: column %d is outside the filter", col)
	}
	own := predicate(mustColumn(af, col))
	preds := predicates(af, col)
	type entry struct {
		FilterValue
		n     float64
		lower string
	}
	byKey := map[string]*entry{}
	var list []*entry
	truncated := false
	for row := af.Range.R1 + 1; row <= af.Range.R2; row++ {
		if !s.rowPasses(sh, row, preds) {
			continue
		}
		v := s.viewOf(row, col, sh.Cells[xlsx.Key(row, col)])
		e := byKey[v.lower]
		if e == nil {
			if len(list) >= MaxFilterListValues {
				truncated = true
				continue
			}
			e = &entry{FilterValue: FilterValue{Text: v.text, Blank: v.blank, Number: v.isNum, Checked: own == nil || own(v)}, n: v.num, lower: v.lower}
			byKey[v.lower] = e
			list = append(list, e)
		}
		e.Count++
	}
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		rank := func(e *entry) int {
			switch {
			case e.Blank:
				return 2
			case e.Number:
				return 0
			}
			return 1
		}
		if ra, rb := rank(a), rank(b); ra != rb {
			return ra < rb
		}
		if a.Number && a.n != b.n {
			return a.n < b.n
		}
		return a.lower < b.lower
	})
	out := FilterValueList{Values: make([]FilterValue, 0, len(list)), Truncated: truncated}
	for _, e := range list {
		out.Values = append(out.Values, e.FilterValue)
	}
	return out, nil
}

func mustColumn(af *xlsx.AutoFilter, col int) xlsx.FilterColumn {
	c, _ := af.Column(col)
	return c
}
