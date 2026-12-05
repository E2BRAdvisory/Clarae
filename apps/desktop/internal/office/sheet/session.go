// Package sheet is the spreadsheet engine of the document editors (ADR-0075): a session holds a
// workbook model (xlsx), its dependency graph (calc) and an undo history, and answers the queries and
// commands of the grid. It works on bytes and knows no file, vault or application; it is the same code
// in the desktop process and in clarae-office.wasm.
package sheet

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"sort"
	"strings"
	"sync"
	"time"

	"clarae/apps/desktop/internal/office/blank"
	"clarae/apps/desktop/internal/office/opc"
	"clarae/apps/desktop/internal/office/sheet/calc"
	"clarae/apps/desktop/internal/office/sheet/formula"
	"clarae/apps/desktop/internal/office/sheet/numfmt"
	"clarae/apps/desktop/internal/office/sheet/xlsx"
)

// Kind is the session kind registered in the session manager.
const Kind = "sheet"

// MaxUndo is the number of steps the history keeps.
const MaxUndo = 100

// Range is a rectangle of cells, 0-based and inclusive, in the JSON of the protocol.
type Range struct {
	R1 int `json:"r1"`
	C1 int `json:"c1"`
	R2 int `json:"r2"`
	C2 int `json:"c2"`
}

func (r Range) rect() xlsx.Rect { return xlsx.Rect{R1: r.R1, C1: r.C1, R2: r.R2, C2: r.C2} }

func fromRect(r xlsx.Rect) Range { return Range{r.R1, r.C1, r.R2, r.C2} }

// Window is the part of a sheet the frontend shows. With Formulas set the cells of a patch carry the text
// of their formulas (the "show formulas" view), as Query does with the same flag.
type Window struct {
	Sheet string `json:"sheet"`
	Range
	Formulas bool `json:"formulas,omitempty"`
}

// RenderCell is a cell as the grid draws it.
type RenderCell struct {
	R     int    `json:"r"`
	C     int    `json:"c"`
	Text  string `json:"t"`           // formatted
	Kind  string `json:"k,omitempty"` // "n" number, "s" text, "b" logical, "e" error, "" empty
	Style uint32 `json:"s,omitempty"`
	// Formula is true if the cell has a formula; Error is the error text of an error value; Warn is
	// "unsupported" (a function the engine does not know: the cached value is shown), "external"
	// (never evaluated: external link, WEBSERVICE) or "cycle".
	Formula bool   `json:"f,omitempty"`
	Error   string `json:"e,omitempty"`
	Warn    string `json:"w,omitempty"`
	Color   string `json:"col,omitempty"` // from the number format: [Red]
	Spill   bool   `json:"sp,omitempty"`  // a value produced by an array formula
	// CF is what conditional formatting adds (fill, font, data bar, icon); Note is set when the cell has
	// a note or a threaded comment (the red corner).
	CF   *CellCF `json:"cf,omitempty"`
	Note bool    `json:"note,omitempty"`
	// DropDown is set for the cells that have a list validation with its arrow.
	DropDown bool `json:"dropdown,omitempty"`
}

// SheetInfo describes a sheet.
type SheetInfo struct {
	Name       string  `json:"name"`
	Rows       int     `json:"rows"` // rows and columns that hold something
	Cols       int     `json:"cols"`
	FrozenRows int     `json:"frozenRows"`
	FrozenCols int     `json:"frozenCols"`
	Hidden     bool    `json:"hidden,omitempty"`     // hidden or very hidden
	VeryHidden bool    `json:"veryHidden,omitempty"` // only a file can unhide it: the interface does not offer it
	Merges     []Range `json:"merges,omitempty"`
	TabColor   string  `json:"tabColor,omitempty"` // "RRGGBB"; a theme color is kept in the file and not reported
	// Filter is the auto filter of the sheet: its range and the active criteria, for the buttons.
	Filter *FilterInfo `json:"filter,omitempty"`
}

// Info describes the open workbook.
type Info struct {
	Name     string      `json:"name"`
	Sheets   []SheetInfo `json:"sheets"`
	ReadOnly bool        `json:"readOnly"`
	Reason   string      `json:"reason,omitempty"`
	Date1904 bool        `json:"date1904,omitempty"`
	CanUndo  bool        `json:"canUndo"`
	CanRedo  bool        `json:"canRedo"`
	Dirty    bool        `json:"dirty"`
	// Names are the defined names of the workbook, built-in ones included.
	Names []NameInfo `json:"names"`
}

// Session is an open workbook. It is safe for concurrent use; the calls are serialised.
type Session struct {
	mu   sync.Mutex
	name string
	wb   *xlsx.Workbook
	loc  *numfmt.Locale

	graph *calc.Graph
	byID  map[int]*xlsx.Sheet
	used  map[int][2]int

	obstructed map[calc.CellID]xlsx.Rect

	filterCache map[*xlsx.Sheet]filterCacheEntry // parsed auto filters, see filterInfo

	undo, redo []*entry
	cur        *entry
	modified   bool
	closed     bool

	now func() time.Time
	rng *rand.Rand
}

// Options of a new session.
type Options struct {
	Locale *numfmt.Locale
	Now    func() time.Time
}

func newSession(name string, wb *xlsx.Workbook, o Options) (*Session, error) {
	s := &Session{name: name, wb: wb, loc: o.Locale, now: o.Now, rng: rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), 0x9e3779b97f4a7c15))} //nolint:gosec // bounded by the grid or XLSX limits
	if s.loc == nil {
		s.loc = numfmt.EN
	}
	if s.now == nil {
		s.now = time.Now
	}
	s.reindex()
	s.rebuildGraph()
	for _, sh := range wb.Sheets {
		for k, c := range sh.Cells {
			if c.F == nil {
				continue
			}
			if c.F.Node == nil {
				c.Warn = xlsx.WarnUnsupported
			} else if u, e := calc.ClassifyIn(source{s}, sh.ID, c.F.Node); e {
				c.Warn = xlsx.WarnExternal
			} else if u {
				c.Warn = xlsx.WarnUnsupported
			} else {
				continue
			}
			sh.Cells[k] = c
		}
	}
	// Formulas that came without a cached value are calculated now.
	var roots []calc.CellID
	for _, sh := range wb.Sheets {
		for k, c := range sh.Cells {
			if c.F != nil && c.Flags&xlsx.FlagNeedCalc != 0 {
				r, col := xlsx.Unkey(k)
				roots = append(roots, calc.NewCellID(sh.ID, r, col))
			}
		}
	}
	if len(roots) > 0 {
		s.cur = newEntry()
		s.recalc(roots, nil, false, newReport())
		s.cur = nil
	}
	return s, nil
}

// Open opens an XLSX workbook. A workbook that must not be edited opens read-only (Info says why);
// a file that is not an XLSX gives an error that starts with "unsupported:".
func Open(data []byte, name string, o Options) (*Session, error) {
	wb, err := xlsx.Open(data, opc.Limits{})
	if err != nil {
		return nil, err
	}
	return newSession(name, wb, o)
}

// OpenCSV imports delimited text into a new workbook with one sheet.
func OpenCSV(data []byte, delim rune, name string, o Options) (*Session, error) {
	rows, err := xlsx.ParseCSV(data, delim)
	if err != nil {
		return nil, err
	}
	blankData, _, err := blank.Blank("sheet")
	if err != nil {
		return nil, err
	}
	wb, err := xlsx.Open(blankData, opc.Limits{})
	if err != nil {
		return nil, err
	}
	s, err := newSession(name, wb, o)
	if err != nil {
		return nil, err
	}
	sh := wb.Sheets[0]
	for r, row := range rows {
		for c, text := range row {
			if text == "" {
				continue
			}
			cell := s.typedCell(xlsx.Cell{}, text, false)
			sh.Cells[xlsx.Key(r, c)] = cell
		}
	}
	sh.Dirty = true
	s.invalidateUsed()
	return s, nil
}

// Kind implements session.Session.
func (s *Session) Kind() string { return Kind }

// Close implements session.Session: it drops the model.
func (s *Session) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	s.wb, s.graph, s.undo, s.redo, s.byID = nil, nil, nil, nil, nil
	return nil
}

// SetLocale changes the language of the formatted text and of the typed input.
func (s *Session) SetLocale(tag string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loc = numfmt.ForLang(tag)
}

var errClosed = errors.New("no-session: the document is closed")

func (s *Session) check() error {
	if s.closed || s.wb == nil {
		return errClosed
	}
	return nil
}

func (s *Session) editable() error {
	if err := s.check(); err != nil {
		return err
	}
	if s.wb.ReadOnly {
		return fmt.Errorf("read-only: %s", s.wb.ReadOnlyReason)
	}
	return nil
}

func (s *Session) reindex() {
	s.filterCache = nil
	s.byID = make(map[int]*xlsx.Sheet, len(s.wb.Sheets))
	for _, sh := range s.wb.Sheets {
		s.byID[sh.ID] = sh
	}
	s.invalidateUsed()
}

func (s *Session) invalidateUsed() { s.used = map[int][2]int{} }

func (s *Session) usedRange(sh *xlsx.Sheet) (int, int) {
	if u, ok := s.used[sh.ID]; ok {
		return u[0], u[1]
	}
	r, c := sh.UsedRange()
	s.used[sh.ID] = [2]int{r, c}
	return r, c
}

// cellTotal is the number of cells the workbook holds now (every sheet).
func (s *Session) cellTotal() int {
	n := 0
	for _, sh := range s.wb.Sheets {
		n += len(sh.Cells)
	}
	return n
}

func (s *Session) bumpUsed(sh *xlsx.Sheet, row, col int) {
	if u, ok := s.used[sh.ID]; ok {
		s.used[sh.ID] = [2]int{max(u[0], row), max(u[1], col)}
	}
}

func (s *Session) sheetNamed(name string) (*xlsx.Sheet, error) {
	if name == "" {
		for _, sh := range s.wb.Sheets {
			if sh.State == "" {
				return sh, nil
			}
		}
		return s.wb.Sheets[0], nil
	}
	if sh := s.wb.SheetByName(name); sh != nil {
		return sh, nil
	}
	return nil, fmt.Errorf("invalid-document: there is no sheet named %q", name)
}

// source is the workbook as the evaluator reads it.
type source struct{ s *Session }

func (r source) Cell(sheet, row, col int) calc.Value {
	sh := r.s.byID[sheet]
	if sh == nil {
		return calc.Error(calc.ErrRef)
	}
	return sh.Cells[xlsx.Key(row, col)].V
}

func (r source) SheetID(name string) (int, bool) {
	for _, sh := range r.s.wb.Sheets {
		if formula.SameSheet(sh.Name, name) {
			return sh.ID, true
		}
	}
	return 0, false
}

func (r source) UsedRange(sheet int) (int, int) {
	if sh := r.s.byID[sheet]; sh != nil {
		return r.s.usedRange(sh)
	}
	return -1, -1
}

func (r source) DefinedName(name string, sheet int) (formula.Node, int, bool) {
	var global *xlsx.DefinedName
	for _, n := range r.s.wb.Names {
		if !strings.EqualFold(n.Name, name) || n.Node == nil {
			continue
		}
		if n.LocalSheet == sheet {
			return n.Node, sheet, true
		}
		if n.LocalSheet < 0 {
			global = n
		}
	}
	if global != nil {
		host := sheet
		if len(r.s.wb.Sheets) > 0 {
			host = r.s.wb.Sheets[0].ID
		}
		return global.Node, host, true
	}
	return nil, 0, false
}

// RowHidden, RowFiltered and IsSubtotal make source a calc.Visibility for SUBTOTAL and AGGREGATE.
func (r source) RowHidden(sheet, row int) bool {
	sh := r.s.byID[sheet]
	return sh != nil && sh.Rows[row].Hidden
}

func (r source) RowFiltered(sheet, row int) bool {
	sh := r.s.byID[sheet]
	if sh == nil || !sh.Rows[row].Hidden {
		return false
	}
	fi := r.s.filterInfo(sh)
	return fi != nil && row > fi.Range.R1 && row <= fi.Range.R2
}

func (r source) IsSubtotal(sheet, row, col int) bool {
	sh := r.s.byID[sheet]
	if sh == nil {
		return false
	}
	c, ok := sh.Cells[xlsx.Key(row, col)]
	return ok && c.F != nil && c.F.Node != nil && calc.IsSubtotalFormula(c.F.Node)
}

func (r source) Date1904() bool         { return r.s.wb.Date1904 }
func (r source) Now() time.Time         { return r.s.now() }
func (r source) Locale() *numfmt.Locale { return r.s.loc }

// rebuildGraph registers every formula cell of the workbook.
func (s *Session) rebuildGraph() {
	s.graph = calc.NewGraph()
	src := source{s}
	for _, sh := range s.wb.Sheets {
		for k, c := range sh.Cells {
			if c.F != nil && c.F.Node != nil {
				r, col := xlsx.Unkey(k)
				d, vol := calc.Extract(src, sh.ID, c.F.Node)
				s.graph.Set(calc.NewCellID(sh.ID, r, col), d, vol)
			}
		}
	}
}

func (s *Session) register(sh *xlsx.Sheet, row, col int, c xlsx.Cell) {
	id := calc.NewCellID(sh.ID, row, col)
	if c.F == nil || c.F.Node == nil {
		s.graph.Remove(id)
		return
	}
	d, vol := calc.Extract(source{s}, sh.ID, c.F.Node)
	s.graph.Set(id, d, vol)
}

func (s *Session) sheetInfo(sh *xlsx.Sheet) SheetInfo {
	r, c := s.usedRange(sh)
	si := SheetInfo{Name: sh.Name, Rows: r + 1, Cols: c + 1, FrozenRows: sh.FreezeRows, FrozenCols: sh.FreezeCols, Hidden: sh.State != "", VeryHidden: sh.State == "veryHidden", TabColor: sh.TabColor(), Filter: s.filterInfo(sh)}
	for _, m := range sh.Merges {
		si.Merges = append(si.Merges, fromRect(m))
	}
	return si
}

// Info describes the workbook.
func (s *Session) Info() (Info, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.check(); err != nil {
		return Info{}, err
	}
	return s.infoLocked(), nil
}

func (s *Session) infoLocked() Info {
	in := Info{Name: s.name, ReadOnly: s.wb.ReadOnly, Reason: s.wb.ReadOnlyReason, Date1904: s.wb.Date1904,
		CanUndo: len(s.undo) > 0, CanRedo: len(s.redo) > 0, Dirty: s.modified}
	for _, sh := range s.wb.Sheets {
		in.Sheets = append(in.Sheets, s.sheetInfo(sh))
	}
	in.Names = s.namesInfo()
	return in
}

func (s *Session) kindOf(v calc.Value) string {
	switch v.K {
	case calc.Num:
		return "n"
	case calc.Str:
		return "s"
	case calc.Bool:
		return "b"
	case calc.Err:
		return "e"
	}
	return ""
}

func warnName(w uint8) string {
	switch w {
	case xlsx.WarnUnsupported:
		return "unsupported"
	case xlsx.WarnExternal:
		return "external"
	case xlsx.WarnCycle:
		return "cycle"
	}
	return ""
}

func (s *Session) render(row, col int, c xlsx.Cell) RenderCell {
	rc := RenderCell{R: row, C: col, Style: c.S, Kind: s.kindOf(c.V), Formula: c.F != nil, Warn: warnName(c.Warn), Spill: c.Flags&xlsx.FlagSpilled != 0}
	f := s.wb.Styles.Format(c.S, s.loc)
	switch c.V.K {
	case calc.Num:
		rc.Text, rc.Color = f.Number(c.V.N, s.wb.Date1904, s.loc)
	case calc.Str:
		rc.Text, rc.Color = f.Text(c.V.S, s.loc)
	case calc.Bool:
		rc.Text = c.V.Display(s.loc)
	case calc.Err:
		rc.Text = c.V.ErrCode().String()
		rc.Error = rc.Text
	}
	return rc
}

// Query returns the non-empty cells of a window (cells that hold a value, a formula or a format).
func (s *Session) Query(sheetName string, w Range) ([]RenderCell, error) {
	return s.QueryFormulas(sheetName, w, false)
}

// QueryFormulas is Query with the option of the "show formulas" view: for the cells that have a formula
// the text is the formula with its leading "=" (Kind is "s"), not the value.
func (s *Session) QueryFormulas(sheetName string, w Range, formulas bool) ([]RenderCell, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.check(); err != nil {
		return nil, err
	}
	sh, err := s.sheetNamed(sheetName)
	if err != nil {
		return nil, err
	}
	return s.queryLocked(sh, w, formulas), nil
}

func (s *Session) queryLocked(sh *xlsx.Sheet, w Range, formulas bool) []RenderCell {
	w.R1, w.C1 = max(w.R1, 0), max(w.C1, 0)
	w.R2, w.C2 = min(w.R2, formula.MaxRow), min(w.C2, formula.MaxCol)
	if w.R2 < w.R1 || w.C2 < w.C1 {
		return nil
	}
	x := s.newRenderCtx(sh, formulas)
	out := s.queryCells(sh, w, x)
	n := len(out)
	out = s.blankCF(x, sh, w, out)
	out = s.blankMarks(x, sh, w, out)
	if len(out) != n {
		sort.Slice(out, func(i, j int) bool {
			if out[i].R != out[j].R {
				return out[i].R < out[j].R
			}
			return out[i].C < out[j].C
		})
	}
	return out
}

func (s *Session) queryCells(sh *xlsx.Sheet, w Range, x *renderCtx) []RenderCell {
	var out []RenderCell
	area := (w.R2 - w.R1 + 1) * (w.C2 - w.C1 + 1)
	if area <= len(sh.Cells) {
		for r := w.R1; r <= w.R2; r++ {
			for c := w.C1; c <= w.C2; c++ {
				if cell, ok := sh.Cells[xlsx.Key(r, c)]; ok {
					out = append(out, s.renderIn(x, r, c, cell))
				}
			}
		}
		return out
	}
	for k, cell := range sh.Cells {
		r, c := xlsx.Unkey(k)
		if r >= w.R1 && r <= w.R2 && c >= w.C1 && c <= w.C2 {
			out = append(out, s.renderIn(x, r, c, cell))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].R != out[j].R {
			return out[i].R < out[j].R
		}
		return out[i].C < out[j].C
	})
	return out
}

// CellDetail is what the formula bar shows for a cell.
type CellDetail struct {
	Formula string `json:"formula,omitempty"` // with the leading "="
	Input   string `json:"input"`             // what to put in the editor
	Text    string `json:"text"`
	// Validation is the data validation of the cell, Note its note, Thread its threaded comment (read only).
	Validation *ValidationDTO `json:"validation,omitempty"`
	Note       *NoteDTO       `json:"note,omitempty"`
	Thread     *ThreadDTO     `json:"thread,omitempty"`
}

// Cell returns the content of one cell for editing.
func (s *Session) Cell(sheetName string, row, col int) (CellDetail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.check(); err != nil {
		return CellDetail{}, err
	}
	sh, err := s.sheetNamed(sheetName)
	if err != nil {
		return CellDetail{}, err
	}
	c := sh.Cells[xlsx.Key(row, col)]
	d := CellDetail{Text: s.render(row, col, c).Text}
	if v, ok := validationAt(sh, row, col); ok {
		d.Validation = validationDTO(v)
	}
	if n, ok := sh.NoteAt(row, col); ok && !n.Thread {
		d.Note = noteDTO(n)
	}
	if t, ok := sh.ThreadAt(row, col); ok {
		d.Thread = threadDTO(t)
	}
	switch {
	case c.F != nil:
		txt := c.F.Text
		if c.F.Node != nil {
			txt = formula.Print(c.F.Node, formula.PrintOptions{})
		}
		d.Formula = "=" + txt
		d.Input = d.Formula
	case c.V.K == calc.Str:
		d.Input = c.V.S
		if _, _, ok := numfmt.ParseInput(c.V.S, s.loc, s.wb.Date1904); ok || strings.HasPrefix(c.V.S, "=") || strings.HasPrefix(c.V.S, "'") {
			d.Input = "'" + c.V.S
		}
	case c.V.K == calc.Num:
		d.Input = numfmt.General(c.V.N, s.loc)
		if s.wb.Styles.Format(c.S, s.loc).IsDate() {
			d.Input = d.Text
		}
	default:
		d.Input = c.V.Display(s.loc)
	}
	return d, nil
}

// Serialize writes the workbook as XLSX bytes.
func (s *Session) Serialize() ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.check(); err != nil {
		return nil, err
	}
	return s.wb.Bytes()
}

// ExportCSV writes a sheet as CSV, the way it is displayed.
func (s *Session) ExportCSV(sheetName string, delim rune) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.check(); err != nil {
		return "", err
	}
	sh, err := s.sheetNamed(sheetName)
	if err != nil {
		return "", err
	}
	ur, uc := s.usedRange(sh)
	rows := make([][]string, ur+1)
	for r := range rows {
		rows[r] = make([]string, uc+1)
	}
	for k, c := range sh.Cells {
		if c.V.K == calc.Empty {
			continue
		}
		r, col := xlsx.Unkey(k)
		rows[r][col] = s.render(r, col, c).Text
	}
	// Trailing empty fields are kept: every row has the same width.
	return xlsx.WriteCSV(rows, delim), nil
}

// StyleDTO is a resolved cell format for the grid.
type StyleDTO struct {
	FontName   string  `json:"fontName,omitempty"`
	FontSize   float64 `json:"fontSize,omitempty"`
	Bold       bool    `json:"bold,omitempty"`
	Italic     bool    `json:"italic,omitempty"`
	Underline  bool    `json:"underline,omitempty"`
	Strike     bool    `json:"strike,omitempty"`
	FontColor  string  `json:"fontColor,omitempty"`
	Fill       string  `json:"fill,omitempty"`
	HAlign     string  `json:"hAlign,omitempty"`
	VAlign     string  `json:"vAlign,omitempty"`
	Wrap       bool    `json:"wrap,omitempty"`
	Indent     int     `json:"indent,omitempty"`
	BorderL    string  `json:"borderL,omitempty"`
	BorderR    string  `json:"borderR,omitempty"`
	BorderT    string  `json:"borderT,omitempty"`
	BorderB    string  `json:"borderB,omitempty"`
	BorderLCol string  `json:"borderLCol,omitempty"`
	BorderRCol string  `json:"borderRCol,omitempty"`
	BorderTCol string  `json:"borderTCol,omitempty"`
	BorderBCol string  `json:"borderBCol,omitempty"`
	NumFmt     string  `json:"numFmt,omitempty"`
}

// Styles returns the resolved formats from the index on (the table only grows).
func (s *Session) Styles(from int) ([]StyleDTO, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.check(); err != nil {
		return nil, err
	}
	st := s.wb.Styles
	var out []StyleDTO
	for i := max(from, 0); i < len(st.Xfs); i++ {
		xf := st.Xfs[i]
		f := st.FontAt(xf.FontID)
		b := st.BorderAt(xf.BorderID)
		d := StyleDTO{FontName: f.Name, FontSize: f.Size, Bold: f.Bold, Italic: f.Italic, Underline: f.Underline, Strike: f.Strike,
			FontColor: f.Color.Hex(), Fill: st.FillColor(xf.FillID), NumFmt: st.NumFmtCode(xf.NumFmtID, s.loc),
			BorderL: b.Left.Style, BorderR: b.Right.Style, BorderT: b.Top.Style, BorderB: b.Bottom.Style,
			BorderLCol: b.Left.Color.Hex(), BorderRCol: b.Right.Color.Hex(), BorderTCol: b.Top.Color.Hex(), BorderBCol: b.Bottom.Color.Hex()}
		if xf.Align != nil {
			d.HAlign, d.VAlign, d.Wrap, d.Indent = xf.Align.H, xf.Align.V, xf.Align.Wrap, xf.Align.Indent
		}
		out = append(out, d)
	}
	return out, nil
}

// Size is the width of a column or the height of a row.
type Size struct {
	Index  int     `json:"i"`
	Size   float64 `json:"size"` // characters for a column, points for a row
	Hidden bool    `json:"hidden,omitempty"`
}

// Layout is the geometry of a sheet.
type Layout struct {
	DefaultColWidth  float64 `json:"defaultColWidth"`
	DefaultRowHeight float64 `json:"defaultRowHeight"`
	Cols             []Size  `json:"cols,omitempty"`
	Rows             []Size  `json:"rows,omitempty"`
	Merges           []Range `json:"merges,omitempty"`
	FrozenRows       int     `json:"frozenRows"`
	FrozenCols       int     `json:"frozenCols"`
	// Filter is the auto filter of the sheet; the rows it hides are in Rows with Hidden set.
	Filter *FilterInfo `json:"filter,omitempty"`
}

// Layout returns the sizes, merges and panes of a sheet.
func (s *Session) Layout(sheetName string) (Layout, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.check(); err != nil {
		return Layout{}, err
	}
	sh, err := s.sheetNamed(sheetName)
	if err != nil {
		return Layout{}, err
	}
	l := Layout{DefaultColWidth: sh.DefaultColWidth, DefaultRowHeight: sh.DefaultRowHeight, FrozenRows: sh.FreezeRows, FrozenCols: sh.FreezeCols, Filter: s.filterInfo(sh)}
	if l.DefaultColWidth == 0 {
		l.DefaultColWidth = 8.43
	}
	if l.DefaultRowHeight == 0 {
		l.DefaultRowHeight = 15
	}
	for i, c := range sh.Cols {
		w := c.Width
		if w == 0 {
			w = l.DefaultColWidth
		}
		l.Cols = append(l.Cols, Size{i, w, c.Hidden})
	}
	for i, r := range sh.Rows {
		if r.Height != 0 || r.Hidden {
			h := r.Height
			if h == 0 {
				h = l.DefaultRowHeight
			}
			l.Rows = append(l.Rows, Size{i, h, r.Hidden})
		}
	}
	sort.Slice(l.Cols, func(i, j int) bool { return l.Cols[i].Index < l.Cols[j].Index })
	sort.Slice(l.Rows, func(i, j int) bool { return l.Rows[i].Index < l.Rows[j].Index })
	for _, m := range sh.Merges {
		l.Merges = append(l.Merges, fromRect(m))
	}
	return l, nil
}
