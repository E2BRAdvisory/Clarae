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

// SortKey is a column (or, sorting left to right, a row) to sort by.
type SortKey struct {
	Col  int  `json:"col"`           // absolute column index; the key of a sort of the rows
	Row  int  `json:"row,omitempty"` // absolute row index; the key of a sort of the columns (orientation "columns")
	Desc bool `json:"desc,omitempty"`
}

// Op is one command of the grid. Op names: setCell, clear, setStyle, insertRows, insertCols,
// deleteRows, deleteCols, resize, hide, unhide, merge, unmerge, freeze, addSheet, renameSheet,
// moveSheet, deleteSheet, hideSheet, unhideSheet, tabColor, sort, removeDuplicates, filter,
// clearFilter, replace, fill, paste. Rows, columns and indexes are 0-based.
//
// The commands of the first wave of ADR-0080 (all JSON, Sheet "" is the first visible sheet):
//
//	{"op":"hide","axis":"row","index":4,"count":2}              hide rows 5-6 (axis "col": columns); "unhide" shows them
//	{"op":"hideSheet","sheet":"Data"} / {"op":"unhideSheet","sheet":"Data"}   at least one sheet stays visible
//	{"op":"tabColor","sheet":"Data","color":"#ff8800"}          "" removes the color
//	{"op":"filter","range":{"r1":0,"c1":0,"r2":99,"c2":3},
//	  "criteria":[{"col":2,"values":["Rome","Milan"],"blank":false},
//	              {"col":1,"conds":[{"op":"greaterOrEqual","val":"5"},{"op":"less","val":"9"}],"and":true}]}
//	    creates or updates the auto filter (a one-cell range takes the block around it) and hides the rows
//	    below the header that fail a criterion; with no range and no criteria it applies the filter again
//	{"op":"clearFilter"}                       clears every criterion, keeps the buttons, shows all rows
//	{"op":"clearFilter","cols":[2]}            clears the criterion of column 2 only
//	{"op":"clearFilter","mode":"remove"}       removes the auto filter and shows its rows
//	{"op":"sort","range":{...},"hasHeader":true,"orientation":"rows",
//	  "keys":[{"col":0},{"col":1,"desc":true}]}   several keys; "orientation":"columns" sorts left to right
//	                                              with keys by row ({"row":0}); hidden lines stay where they are
//	{"op":"removeDuplicates","range":{...},"hasHeader":true,"cols":[0,2]}   Patch.count is the rows removed
//	{"op":"replace","find":{"text":"rome","matchCase":false,"wholeWord":false,"regex":false,
//	  "inFormulas":false,"all":true},"with":"Roma","range":{...}}           Patch.count is the cells replaced,
//	                                                                         Patch.skipped those left alone
//
// The commands of the second wave (ADR-0080; names, data validation, conditional formatting, notes):
//
//	{"op":"defineName","name":"Tax","sheet":"","value":"=Sheet1!$B$1","comment":"VAT"}
//	    creates a defined name; "sheet" is the scope ("" the workbook), "value" a reference, a constant or a
//	    formula (also =LAMBDA(x,x*2), which is then called as Tax(3)); it fails if the name exists unless
//	    "force":true replaces it. A name is 1-255 characters, starts with a letter, "_" or "\", does not read
//	    as a cell reference (A1, R1C1) and is not TRUE/FALSE. Patch.names is the new list (also in Info.names)
//	{"op":"renameName","name":"Tax","sheet":"","newName":"Vat"}   rewrites every formula, name, validation and
//	    conditional formatting rule that uses it (a sheet-scoped name only on its sheet)
//	{"op":"deleteName","name":"Tax","sheet":""}                   formulas that used it show #NAME?
//	{"op":"setValidation","range":{...},"validation":{"type":"list","values":["Yes","No"],"ignoreBlank":true,
//	  "showError":true,"errorStyle":"stop","errorTitle":"","errorMessage":"Pick one"}}
//	    types: none, list (values, or formula1 = range/name/formula), whole, decimal, date, time, textLength
//	    (operator, formula1, formula2), custom (formula1 is the rule); it replaces the rules of the cells it
//	    covers; {"op":"clearValidation","range":{...}} removes them. See ValidationDTO
//	{"op":"addCfRule","range":{...},"cfRule":{"type":"cellIs","operator":"greaterThan","formulas":["100"],
//	  "style":{"fill":"#ffc7ce","fontColor":"#9c0006"}}}
//	    a new rule is the strongest; types cellIs, expression, top10, aboveAverage, duplicateValues,
//	    uniqueValues, containsText, notContainsText, beginsWith, endsWith, containsBlanks, notContainsBlanks,
//	    containsErrors, notContainsErrors, timePeriod, colorScale, dataBar, iconSet (see CfRuleDTO);
//	    {"op":"updateCfRule","ruleId":0,"cfRule":{...}} (with "range" it also moves the rule),
//	    {"op":"deleteCfRule","ruleId":0}, {"op":"moveCfRule","ruleId":0,"index":0} (0 is the strongest).
//	    ruleId is the id that SheetAPI.CfRules gives
//	{"op":"addNote","row":2,"col":1,"value":"text","author":"Ann","visible":false}   editNote (value, author),
//	    deleteNote, showNote ("visible": true keeps the note on view). A cell with a threaded comment refuses
//	    them (the thread is shown, read only). clear with mode "all" removes the note of the cells
//
// The commands of the third wave (ADR-0081 charts, ADR-0082 pivot tables). Each is one undo step; Patch.chartsChanged
// and Patch.pivotsChanged tell the UI to read SheetAPI.Charts and SheetAPI.Pivots again (Undo and Redo set both):
//
//	{"op":"addChart","sheet":"Data","range":{"r1":0,"c1":0,"r2":4,"c2":2},
//	  "chart":{"type":"column","title":"Sales","seriesInRows":false,
//	           "anchor":{"kind":"twoCell","from":{"col":4,"row":1},"to":{"col":12,"row":16}}}}
//	    series come from the range: a first row of text names them, a first column of text gives the categories
//	    (a numeric first column is the x values of a scatter); seriesInRows turns the block around. type is one of
//	    column, columnStacked, columnPercent, bar, barStacked, barPercent, line, lineMarkers, lineStacked, area,
//	    areaStacked, areaPercent, pie, doughnut, scatter, scatterLines, scatterSmooth, scatterLinesNoMarkers.
//	    anchor is optional (default: right of the range); title, legend ("" none, r l t b tr), catTitle, valTitle,
//	    plotVisOnly are optional
//	{"op":"setChart","chartId":"xl/charts/chart1.xml","chart":{"type":"line","title":"Trend","legend":"b",
//	  "catTitle":"Quarter","valTitle":"EUR","plotVisOnly":true,"dispBlanksAs":"gap",
//	  "series":[{"from":0,"color":"#ff0000"},{"nameRef":"Data!$C$1","cat":"Data!$A$2:$A$5","val":"Data!$C$2:$C$5"}]}}
//	    series is the new list in order: "from" keeps the series with that idx (and what the model does not know
//	    about it), an empty field keeps what the series had; refs are ranges of this workbook. A combination, a
//	    chart of an undrawn type or a pivot chart takes only title, legend, moveChart and deleteChart ("unsupported:")
//	{"op":"moveChart","chartId":"...","chart":{"anchor":{"kind":"twoCell","from":{"col":2,"row":3},"to":{"col":8,"row":12}}}}
//	    the anchor keeps its kind (twoCell: from+to; oneCell: from+ext; absolute: pos+ext, EMU)
//	{"op":"deleteChart","chartId":"..."}   removes the chart, its part and, with the last one, an emptied drawing
//	{"op":"addPivot","sheet":"Pivots","row":0,"col":0,"pivot":{"source":"Sheet1!A1:D100","name":"Sales",
//	  "rows":[0],"cols":[1],"data":[{"field":3,"fn":"sum","name":"Total","numFmt":"#,##0.00"}],
//	  "pages":[{"field":2}],"rowGrandTotals":true,"colGrandTotals":true}}
//	    fields are indexes into the header row of the source; fn is sum (default), count, average, min or max;
//	    the destination is the top left of the whole pivot (page filters take the rows above the table); it fails if
//	    it would write over a filled cell or another pivot. The result is written as ordinary cells (compact layout)
//	{"op":"setPivot","pivotId":"xl/pivotTables/pivotTable1.xml","pivot":{"rows":[1],"cols":[],"data":[...],
//	  "pages":[{"field":0,"item":"North"}],"name":"...","fields":[{"field":1,"hidden":["B"],"sort":"desc","subtotals":false}]}}
//	    what is set changes (a list replaces the old one) and the table is recomputed in the same step
//	{"op":"refreshPivot","pivotId":"..."}  recomputes from the source; with "" every pivot that can be recomputed
//	{"op":"deletePivot","pivotId":"..."}   removes the table, its cells and (with the last pivot that reads it) its cache
//	    The cells of a pivot (and its page filter cells) refuse setCell, clear, paste, fill, sort, removeDuplicates,
//	    replace and merge; rows and columns cannot be inserted or deleted on its sheet or on its source sheet; the source
//	    sheet cannot be renamed or deleted, the sheet that holds a pivot cannot be deleted. A pivot with ReadOnlyReason
//	    (see PivotInfo) refuses setPivot, refreshPivot with its id and deletePivot; its file parts are kept as they are.
//
// Rows hidden by "hide", "filter" or "resize" and the sheets hidden by "hideSheet" recalculate SUBTOTAL and
// AGGREGATE. Sort, removeDuplicates, cut and paste, insertRows/Cols and deleteRows/Cols move the notes with
// their cells and shift the ranges of the validations and of the conditional formatting.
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
	HasHeader bool      `json:"hasHeader,omitempty"` // sort, removeDuplicates: the first row (column) is a header and stays
	// Orientation of a sort: "rows" (default: the rows are reordered, Keys name columns) or "columns"
	// (the columns are reordered left to right, Keys name rows with Row).
	Orientation string `json:"orientation,omitempty"`
	// Cols are the key columns of removeDuplicates (absolute indexes; none means every column of the
	// range), and the columns whose criterion clearFilter clears (none means all).
	Cols []int `json:"cols,omitempty"`
	// Criteria of a filter: the criteria of the columns listed (a column listed with nothing set is
	// cleared); the other columns keep theirs.
	Criteria []FilterCriterion `json:"criteria,omitempty"`
	Find     *FindQuery        `json:"find,omitempty"`  // replace: what to look for and where
	With     string            `json:"with,omitempty"`  // replace: the replacement text
	Color    string            `json:"color,omitempty"` // tabColor: "#rrggbb", "" removes it

	Source      *Range `json:"source,omitempty"`      // fill: the cells to repeat; paste: cells to copy
	SourceSheet string `json:"sourceSheet,omitempty"` // paste: the sheet of Source
	Cut         bool   `json:"cut,omitempty"`
	Force       bool   `json:"force,omitempty"` // merge: discard the other cells' content
	TSV         string `json:"tsv,omitempty"`   // paste: tab-separated text

	// Names (defineName, deleteName, renameName): Name is the name (the old one for renameName), Sheet its
	// scope ("" for the workbook), Value what it refers to ("=Sheet1!$A$1:$B$2" or a formula), Comment its
	// comment, NewName the new name of renameName. Force replaces a name that exists.
	Name    string `json:"name,omitempty"`
	Comment string `json:"comment,omitempty"`

	// Validation of setValidation (Range is the target; clearValidation uses Range alone).
	Validation *ValidationDTO `json:"validation,omitempty"`

	// Conditional formatting: addCfRule (Range, CfRule), updateCfRule and deleteCfRule (RuleID),
	// moveCfRule (RuleID, Index: the new position in the priority order, 0 is the strongest).
	CfRule *CfRuleDTO `json:"cfRule,omitempty"`
	RuleID int        `json:"ruleId,omitempty"`

	// Notes: addNote and editNote (Row, Col, Value is the text, Author optional), deleteNote (Row, Col),
	// showNote (Row, Col, Visible).
	Author  string `json:"author,omitempty"`
	Visible *bool  `json:"visible,omitempty"`

	// Charts (ADR-0081): addChart (Range is the data, Chart the options), setChart, moveChart and
	// deleteChart (ChartID is the id SheetAPI.Charts gives).
	ChartID string   `json:"chartId,omitempty"`
	Chart   *ChartOp `json:"chart,omitempty"`

	// Pivot tables (ADR-0082): addPivot (Sheet, Row, Col is the destination, Pivot the definition), setPivot
	// (PivotID, Pivot the changes), refreshPivot (PivotID, "" for every pivot) and deletePivot (PivotID).
	PivotID string   `json:"pivotId,omitempty"`
	Pivot   *PivotOp `json:"pivot,omitempty"`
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
	// Count is what the commands of the batch changed or removed (replace: cells replaced;
	// removeDuplicates: rows removed); Skipped the cells replace had to leave alone (a part of an array
	// or a spill range, a result that is not a valid formula or is too long).
	Count   int `json:"count,omitempty"`
	Skipped int `json:"skipped,omitempty"`
	// Names is the list of defined names, set when a command or an undo step changed them.
	Names []NameInfo `json:"names,omitempty"`
	// ChartsChanged is set when a command or an undo step touched the charts: read them again with
	// SheetAPI.Charts.
	ChartsChanged bool `json:"chartsChanged,omitempty"`
	// PivotsChanged is set when a command or an undo step touched the pivot tables: read them again with
	// SheetAPI.Pivots.
	PivotsChanged bool `json:"pivotsChanged,omitempty"`
}

func (s *Session) patch(rep *report, win *Window, start time.Time, force bool) Patch {
	p := Patch{Sheets: nil, Recalculated: rep.evals, Count: rep.count, Skipped: rep.skipped, Micros: time.Since(start).Microseconds(), CanUndo: len(s.undo) > 0, CanRedo: len(s.redo) > 0, Dirty: s.modified}
	for _, sh := range s.wb.Sheets {
		p.Sheets = append(p.Sheets, s.sheetInfo(sh))
	}
	if rep.names {
		p.Names = s.namesInfo()
	}
	p.ChartsChanged = rep.charts
	p.PivotsChanged = rep.pivots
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
		p.Cells = s.queryLocked(sh, win.Range, win.Formulas)
		return p
	}
	x := s.newRenderCtx(sh, win.Formulas)
	if x.cf != nil && len(rep.changed) > 0 {
		// a changed value moves the data bars, the color scales and the top-n rules of the other cells
		p.Reload = true
		p.Cells = s.queryLocked(sh, win.Range, win.Formulas)
		return p
	}
	for ref := range rep.changed {
		if ref.sheet != sh || ref.row < win.R1 || ref.row > win.R2 || ref.col < win.C1 || ref.col > win.C2 {
			continue
		}
		if c, ok := sh.Cells[xlsx.Key(ref.row, ref.col)]; ok {
			p.Cells = append(p.Cells, s.renderIn(x, ref.row, ref.col, c))
		} else {
			p.Cells = append(p.Cells, s.renderEmpty(x, ref.row, ref.col))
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
func (s *Session) Apply(ops []Op, win *Window) (p Patch, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.recoverStep(&err)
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

// recoverStep is the last defence of a command: a panic in the engine (a bug a hostile file reached)
// becomes an error, the half-applied step is undone and the session stays usable.
func (s *Session) recoverStep(err *error) {
	r := recover()
	if r == nil {
		return
	}
	if s.cur != nil {
		func() {
			defer func() { _ = recover() }()
			s.restore(s.cur)
			s.rebuildGraph()
		}()
		s.cur = nil
	}
	*err = fmt.Errorf("internal: the command failed and was undone: %v", r)
}

// Undo reverts the last step.
func (s *Session) Undo(win *Window) (Patch, error) { return s.step(win, true) }

// Redo repeats the last undone step.
func (s *Session) Redo(win *Window) (Patch, error) { return s.step(win, false) }

func (s *Session) step(win *Window, undo bool) (p Patch, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.recoverStep(&err)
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
	rep.names = true
	rep.charts = true
	rep.pivots = true
	return s.patch(rep, win, start, true), nil
}

func (s *Session) applyOp(op Op, rep *report, pend *pending) error {
	if err := s.guardPivot(op); err != nil {
		return err
	}
	switch op.Op {
	case "hide", "unhide", "filter", "clearFilter", "hideSheet", "unhideSheet":
		err := s.applyViewOp(op, rep)
		if err == nil {
			// SUBTOTAL and AGGREGATE read which rows are hidden
			pend.roots = append(pend.roots, s.subtotalRoots()...)
		}
		return err
	case "resize":
		err := s.opResize(op, rep)
		if err == nil && op.Hidden != nil {
			pend.roots = append(pend.roots, s.subtotalRoots()...)
		}
		return err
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
	case "merge":
		return s.opMerge(op, rep, true)
	case "unmerge":
		return s.opMerge(op, rep, false)
	case "freeze":
		return s.opFreeze(op, rep)
	case "addSheet", "renameSheet", "moveSheet", "deleteSheet":
		return s.opSheet(op, rep, pend)
	case "tabColor":
		return s.opTabColor(op, rep)
	case "sort":
		return s.opSort(op, rep, pend)
	case "removeDuplicates":
		return s.opRemoveDuplicates(op, rep, pend)
	case "replace":
		return s.opReplace(op, rep, pend)
	case "fill":
		return s.opFill(op, rep, pend)
	case "paste":
		return s.opPaste(op, rep, pend)
	case "defineName":
		return s.opDefineName(op, rep, pend)
	case "deleteName":
		return s.opDeleteName(op, rep, pend)
	case "renameName":
		return s.opRenameName(op, rep, pend)
	case "setValidation":
		return s.opSetValidation(op, rep)
	case "clearValidation":
		return s.opClearValidation(op, rep)
	case "addCfRule", "updateCfRule", "deleteCfRule", "moveCfRule":
		return s.opCfRule(op, rep)
	case "addNote", "editNote", "deleteNote", "showNote":
		return s.opNote(op, rep)
	case "addChart", "setChart", "moveChart", "deleteChart":
		return s.opChart(op, rep)
	case "addPivot", "setPivot", "refreshPivot", "deletePivot":
		return s.opPivot(op, rep, pend)
	}
	return fmt.Errorf("invalid-document: unknown command %q", op.Op)
}

// applyViewOp runs the commands that hide rows or sheets and the auto filter.
func (s *Session) applyViewOp(op Op, rep *report) error {
	switch op.Op {
	case "hide":
		return s.opHide(op, rep, true)
	case "unhide":
		return s.opHide(op, rep, false)
	case "hideSheet":
		return s.opSheetVisibility(op, rep, true)
	case "unhideSheet":
		return s.opSheetVisibility(op, rep, false)
	case "filter":
		return s.opFilter(op, rep)
	case "clearFilter":
		return s.opClearFilter(op, rep)
	}
	return fmt.Errorf("invalid-document: unknown command %q", op.Op)
}

// subtotalRoots lists the formula cells that call SUBTOTAL or AGGREGATE.
func (s *Session) subtotalRoots() []calc.CellID {
	var out []calc.CellID
	for _, sh := range s.wb.Sheets {
		for k, c := range sh.Cells {
			if c.F != nil && c.F.Node != nil && calc.IsSubtotalFormula(c.F.Node) {
				out = append(out, s.cellID(sh, k))
			}
		}
	}
	return out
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
	if mode == "all" && sh.HasNotes() && sh.NotesEditable() == nil {
		var kept []xlsx.Note
		for _, n := range sh.Notes() {
			if n.Thread || !r.Contains(n.Row, n.Col) {
				kept = append(kept, n)
			}
		}
		if len(kept) != len(sh.Notes()) {
			s.touchMeta(sh)
			sh.SetNotes(kept)
			rep.reload = true
		}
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
