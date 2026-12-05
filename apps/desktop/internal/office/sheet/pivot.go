package sheet

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"clarae/apps/desktop/internal/office/sheet/calc"
	"clarae/apps/desktop/internal/office/sheet/formula"
	"clarae/apps/desktop/internal/office/sheet/xlsx"
)

// Pivot tables (ADR-0082). A pivot is recomputed on request (refreshPivot) and after every edit
// (setPivot): the engine reads the values of the source range, rebuilds the cache (shared items keep
// their indexes: new values are appended), aggregates and writes the result as ordinary cells in the
// compact layout of Excel. What it does not recompute (data model, grouped or calculated fields,
// "show values as", label and value filters, tabular layout, nested column fields, external sources,
// slicers) opens read-only with the reason: the file is kept, the cells are shown.

// PivotFieldInfo is a field of a pivot table.
type PivotFieldInfo struct {
	Name      string   `json:"name"`
	Axis      string   `json:"axis,omitempty"` // row, col, page, or "" (unused, or only a value field)
	Items     []string `json:"items,omitempty"`
	Hidden    []string `json:"hidden,omitempty"`
	Sort      string   `json:"sort,omitempty"` // asc, desc, or "" (the order of the source)
	Subtotals bool     `json:"subtotals"`
}

// PivotPageInfo is a page (report) filter: Item nil means all.
type PivotPageInfo struct {
	Field int     `json:"field"`
	Item  *string `json:"item,omitempty"`
}

// PivotDataInfo is a value field: Fn is sum, count, average, min or max.
type PivotDataInfo struct {
	Field  int    `json:"field"`
	Fn     string `json:"fn"`
	Name   string `json:"name"`
	NumFmt string `json:"numFmt,omitempty"`
}

// PivotSourceInfo is where the data come from.
type PivotSourceInfo struct {
	Sheet string `json:"sheet"`
	Ref   string `json:"ref"`
}

// PivotInfo is a pivot table. Location is the table; Area adds the page filter cells above it.
// RowGrandTotals is a grand total column, ColGrandTotals a grand total row (the names of the file).
// Stale tells that the source changed after the last refresh.
type PivotInfo struct {
	ID             string           `json:"id"`
	Name           string           `json:"name"`
	Sheet          string           `json:"sheet"`
	Location       Range            `json:"location"`
	Area           Range            `json:"area"`
	Source         PivotSourceInfo  `json:"source"`
	Fields         []PivotFieldInfo `json:"fields"`
	Rows           []int            `json:"rows"`
	Cols           []int            `json:"cols"`
	Pages          []PivotPageInfo  `json:"pages"`
	Data           []PivotDataInfo  `json:"data"`
	RowGrandTotals bool             `json:"rowGrandTotals"`
	ColGrandTotals bool             `json:"colGrandTotals"`
	Layout         string           `json:"layout"`
	Stale          bool             `json:"stale,omitempty"`
	ReadOnlyReason string           `json:"readOnlyReason,omitempty"`
}

// PivotDataSpec is a value field of addPivot and setPivot.
type PivotDataSpec struct {
	Field  int    `json:"field"`
	Fn     string `json:"fn,omitempty"` // sum (default), count, average, min, max
	Name   string `json:"name,omitempty"`
	NumFmt string `json:"numFmt,omitempty"`
}

// PivotFieldPatch changes the items of a field: the hidden ones, the sort order, the subtotals.
type PivotFieldPatch struct {
	Field     int       `json:"field"`
	Hidden    *[]string `json:"hidden,omitempty"`
	Sort      *string   `json:"sort,omitempty"`
	Subtotals *bool     `json:"subtotals,omitempty"`
}

// PivotOp is the payload of addPivot and setPivot (Op.Pivot). addPivot: Source ("Sheet1!A1:D100", the first
// row holds the field names) and the destination in Op.Sheet, Op.Row, Op.Col (the top left of the whole
// pivot, page filters included). setPivot changes what is set; the result is recomputed.
type PivotOp struct {
	Source         string             `json:"source,omitempty"`
	Name           *string            `json:"name,omitempty"`
	Rows           *[]int             `json:"rows,omitempty"`
	Cols           *[]int             `json:"cols,omitempty"`
	Data           *[]PivotDataSpec   `json:"data,omitempty"`
	Pages          *[]PivotPageInfo   `json:"pages,omitempty"`
	Fields         *[]PivotFieldPatch `json:"fields,omitempty"`
	RowGrandTotals *bool              `json:"rowGrandTotals,omitempty"`
	ColGrandTotals *bool              `json:"colGrandTotals,omitempty"`
}

// ---- reading ----

// Pivots lists the pivot tables of a sheet ("" lists those of the whole workbook).
func (s *Session) Pivots(sheetName string) ([]PivotInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.check(); err != nil {
		return nil, err
	}
	var sh *xlsx.Sheet
	if sheetName != "" {
		var err error
		if sh, err = s.sheetNamed(sheetName); err != nil {
			return nil, err
		}
	}
	out := []PivotInfo{}
	for _, p := range s.wb.Pivots() {
		if sh != nil && !formula.SameSheet(p.Sheet, sh.Name) {
			continue
		}
		out = append(out, s.pivotInfo(p))
	}
	return out, nil
}

func (s *Session) pivotInfo(p *xlsx.Pivot) PivotInfo {
	pi := PivotInfo{ID: p.Part, Name: p.Name, Sheet: p.Sheet, Location: fromRect(p.Location), Area: fromRect(p.Area()), RowGrandTotals: p.RowGrand, ColGrandTotals: p.ColGrand,
		Layout: p.Layout, ReadOnlyReason: p.Reason, Fields: []PivotFieldInfo{}, Rows: orInts(p.Rows), Cols: orInts(p.Cols), Pages: []PivotPageInfo{}, Data: []PivotDataInfo{}}
	for _, f := range p.Fields {
		pi.Fields = append(pi.Fields, PivotFieldInfo{Name: f.Name, Axis: f.Axis, Items: f.Items, Hidden: f.Hidden, Sort: f.Sort, Subtotals: f.Subtotals})
	}
	for _, pg := range p.Pages {
		pi.Pages = append(pi.Pages, PivotPageInfo{Field: pg.Field, Item: pg.Item})
	}
	for _, d := range p.Data {
		pi.Data = append(pi.Data, PivotDataInfo{Field: d.Field, Fn: d.Fn, Name: d.Name, NumFmt: d.NumFmt})
	}
	if c := s.wb.CacheOf(p); c != nil {
		pi.Source = PivotSourceInfo{Sheet: c.SourceSheet, Ref: c.SourceRef}
		if c.Reason == "" && len(c.Records) > 0 && len(c.Records) <= 100_000 {
			if _, vals, err := s.sourceValues(c); err == nil {
				pi.Stale = !sameRecords(vals, c.Records)
			}
		}
	}
	return pi
}

func orInts(l []int) []int {
	if l == nil {
		return []int{}
	}
	return l
}

func sameRecords(a, b [][]xlsx.CacheVal) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !slices.Equal(a[i], b[i]) {
			return false
		}
	}
	return true
}

// sourceValues reads the header names and the records of a cache's source from the cells.
func (s *Session) sourceValues(c *xlsx.Cache) (names []string, vals [][]xlsx.CacheVal, err error) {
	sh := s.wb.SheetByName(c.SourceSheet)
	if sh == nil {
		return nil, nil, fmt.Errorf("invalid-document: there is no sheet named %q", c.SourceSheet)
	}
	r, ok := xlsx.ParseRange(c.SourceRef)
	if !ok {
		return nil, nil, fmt.Errorf("invalid-document: %q is not a range", c.SourceRef)
	}
	ncols := r.C2 - r.C1 + 1
	if ncols > xlsx.MaxPivotFields {
		return nil, nil, fmt.Errorf("too-large: the source has more than %d columns", xlsx.MaxPivotFields)
	}
	if ur, _ := s.usedRange(sh); r.R2 > ur {
		r.R2 = ur
	}
	if r.R2 <= r.R1 {
		return nil, nil, errors.New("invalid-document: the source has no data below its header row")
	}
	if r.R2-r.R1 > xlsx.MaxPivotRecords {
		return nil, nil, fmt.Errorf("too-large: the source has more than %d rows", xlsx.MaxPivotRecords)
	}
	seen := map[string]int{}
	for col := r.C1; col <= r.C2; col++ {
		cell := sh.Cells[xlsx.Key(r.R1, col)]
		name := s.render(r.R1, col, cell).Text
		if strings.TrimSpace(name) == "" {
			name = "Column" + strconv.Itoa(col-r.C1+1)
		}
		base := name
		for seen[strings.ToLower(name)] > 0 {
			seen[strings.ToLower(base)]++
			name = base + strconv.Itoa(seen[strings.ToLower(base)])
		}
		seen[strings.ToLower(name)]++
		names = append(names, name)
	}
	vals = make([][]xlsx.CacheVal, 0, r.R2-r.R1)
	for row := r.R1 + 1; row <= r.R2; row++ {
		rec := make([]xlsx.CacheVal, ncols)
		for col := r.C1; col <= r.C2; col++ {
			rec[col-r.C1] = cacheValOfCell(sh.Cells[xlsx.Key(row, col)])
		}
		vals = append(vals, rec)
	}
	return names, vals, nil
}

func cacheValOfCell(c xlsx.Cell) xlsx.CacheVal {
	switch c.V.K {
	case calc.Num:
		return xlsx.CacheVal{K: 'n', N: c.V.N}
	case calc.Str:
		return xlsx.CacheVal{K: 's', S: c.V.S}
	case calc.Bool:
		return xlsx.CacheVal{K: 'b', N: c.V.N}
	case calc.Err:
		return xlsx.CacheVal{K: 'e', S: c.V.ErrCode().String()}
	}
	return xlsx.CacheVal{K: 'm'}
}

// ---- guards ----

// guardPivot refuses the commands that write into the cells of a pivot table (the page filter cells
// included): they are the result of the pivot, change it with setPivot or refresh it.
func (s *Session) guardPivot(op Op) error {
	if len(s.wb.Pivots()) == 0 {
		return nil
	}
	check := func(sheet string, r xlsx.Rect) error {
		sh, err := s.sheetNamed(sheet)
		if err != nil {
			return nil
		}
		for _, p := range s.wb.PivotsOnSheet(sh.Name) {
			if p.Area().Intersects(r) {
				return fmt.Errorf("invalid-document: the cells belong to the pivot table %q: change it with setPivot or refresh it", p.Name)
			}
		}
		return nil
	}
	cell := func() xlsx.Rect { return xlsx.Rect{R1: op.Row, C1: op.Col, R2: op.Row, C2: op.Col} }
	switch op.Op {
	case "setCell":
		return check(op.Sheet, cell())
	case "clear", "replace", "sort", "removeDuplicates", "fill", "merge":
		if op.Range != nil {
			return check(op.Sheet, op.Range.rect())
		}
	case "paste":
		r := cell()
		if op.Source != nil {
			src := op.Source.rect()
			r.R2, r.C2 = r.R1+src.R2-src.R1, r.C1+src.C2-src.C1
			if op.Cut {
				if err := check(orSheet(op.SourceSheet, op.Sheet), src); err != nil {
					return err
				}
			}
		} else {
			lines := strings.Split(op.TSV, "\n")
			r.R2 = r.R1 + len(lines) - 1
			for _, l := range lines {
				r.C2 = max(r.C2, r.C1+strings.Count(l, "\t"))
			}
		}
		return check(op.Sheet, r)
	}
	return nil
}

func orSheet(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// ---- commands ----

func (s *Session) touchPivots() {
	if !s.cur.havePv {
		s.cur.pv, s.cur.havePv = s.wb.PivotSnapshot(), true
	}
}

func (s *Session) opPivot(op Op, rep *report, pend *pending) error {
	rep.pivots = true
	switch op.Op {
	case "addPivot":
		return s.opAddPivot(op, rep, pend)
	case "refreshPivot":
		var list []*xlsx.Pivot
		if op.PivotID == "" {
			list = s.wb.Pivots()
		} else if p := s.wb.PivotByID(op.PivotID); p != nil {
			list = []*xlsx.Pivot{p}
		} else {
			return fmt.Errorf("invalid-document: there is no pivot table %q", op.PivotID)
		}
		for _, p := range list {
			if p.Reason != "" {
				if op.PivotID != "" {
					return fmt.Errorf("unsupported: %s", p.Reason)
				}
				continue // refreshing everything leaves the read-only pivots as they are
			}
			if err := s.refreshPivot(p, nil, rep, pend); err != nil {
				return fmt.Errorf("%s: %w", p.Name, err)
			}
		}
		return nil
	case "setPivot", "deletePivot":
		p := s.wb.PivotByID(op.PivotID)
		if p == nil {
			return fmt.Errorf("invalid-document: there is no pivot table %q", op.PivotID)
		}
		if p.Reason != "" {
			return fmt.Errorf("unsupported: %s", p.Reason)
		}
		if op.Op == "deletePivot" {
			return s.opDeletePivot(p, rep, pend)
		}
		if op.Pivot == nil {
			return errors.New("invalid-document: setPivot needs a pivot")
		}
		return s.refreshPivot(p, op.Pivot, rep, pend)
	}
	return nil
}

func (s *Session) opDeletePivot(p *xlsx.Pivot, rep *report, pend *pending) error {
	sh := s.wb.SheetByName(p.Sheet)
	s.touchPivots()
	if err := s.wb.DeletePivot(p.Part); err != nil {
		return err
	}
	if sh != nil {
		s.clearArea(sh, p.Area(), rep, pend)
	}
	return nil
}

func defaultFnName(fn string, loc string) string {
	if loc == "it" {
		return map[string]string{"sum": "Somma di ", "count": "Conteggio di ", "average": "Media di ", "min": "Min di ", "max": "Max di "}[fn]
	}
	return map[string]string{"sum": "Sum of ", "count": "Count of ", "average": "Average of ", "min": "Min of ", "max": "Max of "}[fn]
}

func (s *Session) opAddPivot(op Op, rep *report, pend *pending) error {
	if op.Pivot == nil || op.Pivot.Source == "" {
		return errors.New("invalid-document: addPivot needs a source")
	}
	if err := checkCell(op.Row, op.Col); err != nil {
		return err
	}
	host, err := s.sheetNamed(op.Sheet)
	if err != nil {
		return err
	}
	if s.wb.Strict {
		return errors.New("unsupported: adding a pivot table to a Strict Open XML workbook")
	}
	n, err := formula.Parse(strings.TrimSpace(op.Pivot.Source))
	ref, ok := n.(*formula.Ref)
	if err != nil || !ok || !ref.HasSheet || ref.IsExternal() || ref.Sheet2 != "" || ref.Whole != formula.WholeNone {
		return fmt.Errorf("invalid-document: %q is not a range of this workbook (use Sheet1!A1:D100)", op.Pivot.Source)
	}
	src := s.wb.SheetByName(ref.Sheet)
	if src == nil {
		return fmt.Errorf("invalid-document: there is no sheet named %q", ref.Sheet)
	}
	name := "PivotTable" + strconv.Itoa(len(s.wb.Pivots())+1)
	for taken := true; taken; {
		taken = false
		for _, p := range s.wb.Pivots() {
			if strings.EqualFold(p.Name, name) {
				name += "_"
				taken = true
			}
		}
	}
	if op.Pivot.Name != nil && strings.TrimSpace(*op.Pivot.Name) != "" {
		name = strings.TrimSpace(*op.Pivot.Name)
	}
	p, c := xlsx.NewPivot(host.Name, name)
	c.SourceSheet, c.SourceRef = src.Name, xlsx.RangeString(xlsx.Rect{R1: ref.R1, C1: ref.C1, R2: ref.R2, C2: ref.C2})
	names, _, err := s.sourceValues(c)
	if err != nil {
		return err
	}
	c.Fields = xlsx.NewCacheFields(names)
	p.Fields = make([]xlsx.PivotField, len(names))
	for i, nm := range names {
		p.Fields[i] = xlsx.PivotField{Name: nm, Subtotals: true, Sort: "asc"}
	}
	p.Location = xlsx.Rect{R1: op.Row, C1: op.Col}
	if err := s.applyPivotSpec(p, op.Pivot); err != nil {
		return err
	}
	if len(p.Pages) > 0 {
		p.Location.R1 = op.Row + len(p.Pages) + 1
	}
	s.touchPivots()
	return s.rebuildPivot(p, c, nil, rep, pend)
}

// applyPivotSpec copies what the payload sets into the (copy of the) pivot and checks it.
func (s *Session) applyPivotSpec(p *xlsx.Pivot, o *PivotOp) error {
	nf := len(p.Fields)
	okField := func(i int) bool { return i >= 0 && i < nf }
	if o.Name != nil {
		nm := strings.TrimSpace(*o.Name)
		if nm == "" || len(nm) > 255 {
			return errors.New("invalid-document: the name of a pivot table has 1 to 255 characters")
		}
		for _, x := range s.wb.Pivots() {
			if x.Part != p.Part && strings.EqualFold(x.Name, nm) {
				return fmt.Errorf("invalid-document: a pivot table named %q exists", nm)
			}
		}
		p.Name = nm
	}
	if o.Rows != nil {
		p.Rows = slices.Clone(*o.Rows)
	}
	if o.Cols != nil {
		p.Cols = slices.Clone(*o.Cols)
	}
	if o.Pages != nil {
		p.Pages = nil
		for _, pg := range *o.Pages {
			p.Pages = append(p.Pages, xlsx.PivotPage{Field: pg.Field, Item: pg.Item})
		}
	}
	if o.Data != nil {
		p.Data = nil
		for _, d := range *o.Data {
			fn := d.Fn
			if fn == "" {
				fn = "sum"
			}
			if !slices.Contains([]string{"sum", "count", "average", "min", "max"}, fn) {
				return fmt.Errorf("invalid-document: the value function %q is not sum, count, average, min or max", d.Fn)
			}
			if !okField(d.Field) {
				return fmt.Errorf("invalid-document: the field %d does not exist", d.Field)
			}
			nm := d.Name
			if strings.TrimSpace(nm) == "" {
				nm = defaultFnName(fn, s.loc.Tag) + p.Fields[d.Field].Name
			}
			id, err := s.wb.NumFmtID(d.NumFmt)
			if err != nil {
				return fmt.Errorf("invalid-document: number format: %w", err)
			}
			pd := xlsx.PivotData{Field: d.Field, Fn: fn, Name: nm, NumFmt: d.NumFmt}
			pd.SetFmtID(id)
			p.Data = append(p.Data, pd)
		}
		// two value fields cannot share a name (the file refuses them)
		for i := range p.Data {
			for j := 0; j < i; j++ {
				if strings.EqualFold(p.Data[i].Name, p.Data[j].Name) || strings.EqualFold(p.Data[i].Name, p.Fields[p.Data[i].Field].Name) && p.Data[i].Name == p.Fields[p.Data[i].Field].Name {
					p.Data[i].Name += " " + strconv.Itoa(i+1)
				}
			}
			if strings.EqualFold(p.Data[i].Name, p.Fields[p.Data[i].Field].Name) {
				p.Data[i].Name += " "
			}
		}
	}
	if o.RowGrandTotals != nil {
		p.RowGrand = *o.RowGrandTotals
	}
	if o.ColGrandTotals != nil {
		p.ColGrand = *o.ColGrandTotals
	}
	if o.Fields != nil {
		p.Fields = slices.Clone(p.Fields)
		for _, fp := range *o.Fields {
			if !okField(fp.Field) {
				return fmt.Errorf("invalid-document: the field %d does not exist", fp.Field)
			}
			f := p.Fields[fp.Field]
			if fp.Hidden != nil {
				f.Hidden = slices.Clone(*fp.Hidden)
			}
			if fp.Sort != nil {
				switch *fp.Sort {
				case "asc", "desc", "":
					f.Sort = *fp.Sort
				default:
					return fmt.Errorf("invalid-document: the sort order %q is not asc, desc or empty", *fp.Sort)
				}
			}
			if fp.Subtotals != nil {
				f.Subtotals = *fp.Subtotals
			}
			p.Fields[fp.Field] = f
		}
	}
	// checks on the layout
	if len(p.Rows) > xlsx.MaxPivotAxisFields || len(p.Data) > xlsx.MaxPivotAxisFields || len(p.Pages) > xlsx.MaxPivotAxisFields {
		return fmt.Errorf("too-large: at most %d fields on an axis", xlsx.MaxPivotAxisFields)
	}
	if len(p.Cols) > 1 {
		return errors.New("unsupported: the engine recomputes one column field")
	}
	if len(p.Data) == 0 {
		return errors.New("invalid-document: a pivot table needs a value field")
	}
	used := map[int]string{}
	mark := func(list []int, axis string) error {
		for _, i := range list {
			if !okField(i) {
				return fmt.Errorf("invalid-document: the field %d does not exist", i)
			}
			if used[i] != "" {
				return fmt.Errorf("invalid-document: the field %q is on two axes", p.Fields[i].Name)
			}
			used[i] = axis
		}
		return nil
	}
	if err := mark(p.Rows, "row"); err != nil {
		return err
	}
	if err := mark(p.Cols, "col"); err != nil {
		return err
	}
	var pageFields []int
	for _, pg := range p.Pages {
		pageFields = append(pageFields, pg.Field)
	}
	if err := mark(pageFields, "page"); err != nil {
		return err
	}
	p.Fields = slices.Clone(p.Fields)
	for i := range p.Fields {
		p.Fields[i].Axis = used[i]
	}
	return nil
}

// refreshPivot recomputes an existing pivot, after applying the edit (nil for a plain refresh).
func (s *Session) refreshPivot(old *xlsx.Pivot, edit *PivotOp, rep *report, pend *pending) error {
	oc := s.wb.CacheOf(old)
	if oc == nil {
		return errors.New("unsupported: the pivot cache is missing")
	}
	p, c := *old, *oc
	p.Fields, p.Rows, p.Cols = slices.Clone(old.Fields), slices.Clone(old.Rows), slices.Clone(old.Cols)
	p.Pages, p.Data = slices.Clone(old.Pages), slices.Clone(old.Data)
	if edit != nil {
		if err := s.applyPivotSpec(&p, edit); err != nil {
			return err
		}
	}
	s.touchPivots()
	return s.rebuildPivot(&p, &c, old, rep, pend)
}

// ---- computing ----

type agg struct {
	sum, min, max float64
	n, cnt, recs  int
	err           string
}

func (a *agg) add(v xlsx.CacheVal) {
	a.recs++
	if v.K != 'm' {
		a.cnt++
	}
	switch v.K {
	case 'e':
		if a.err == "" {
			a.err = v.S
		}
	case 'n':
		if a.n == 0 || v.N < a.min {
			a.min = v.N
		}
		if a.n == 0 || v.N > a.max {
			a.max = v.N
		}
		a.sum += v.N
		a.n++
	}
}

func (a *agg) value(fn string) calc.Value {
	if a.err != "" && fn != "count" {
		e, ok := calc.ParseErr(a.err)
		if !ok {
			e = calc.ErrValue
		}
		return calc.Error(e)
	}
	switch fn {
	case "count":
		return calc.Number(float64(a.cnt))
	case "average":
		if a.n == 0 {
			return calc.Error(calc.ErrDiv0)
		}
		return calc.Number(a.sum / float64(a.n))
	case "min":
		return calc.Number(a.min)
	case "max":
		return calc.Number(a.max)
	}
	return calc.Number(a.sum)
}

func kindRank(k byte) int {
	switch k {
	case 'n':
		return 0
	case 's', 'd':
		return 1
	case 'b':
		return 2
	case 'e':
		return 3
	}
	return 4
}

func lessVal(a, b xlsx.CacheVal) bool {
	if ra, rb := kindRank(a.K), kindRank(b.K); ra != rb {
		return ra < rb
	}
	switch a.K {
	case 'n', 'b':
		return a.N < b.N
	case 's', 'd', 'e':
		la, lb := strings.ToLower(a.S), strings.ToLower(b.S)
		if la != lb {
			return la < lb
		}
		return a.S < b.S
	}
	return false
}

// pivotGrid is the result: the cells in table coordinates and the item lists of the definition.
type cellSpec struct {
	v      calc.Value
	indent int
	data   int // value field whose number format applies, -1 none
}

type rowLine struct {
	node  int
	depth int
	label string
}

func (s *Session) lbl(en, it string) string {
	if s.loc.Tag == "it" {
		return it
	}
	return en
}

// rebuildPivot reads the source, rebuilds the cache and the table, writes the cells and stores the pivot.
// old is the pivot before an edit (its area is cleared), nil for a new one.
func (s *Session) rebuildPivot(p *xlsx.Pivot, c *xlsx.Cache, old *xlsx.Pivot, rep *report, pend *pending) error {
	names, vals, err := s.sourceValues(c)
	if err != nil {
		return err
	}
	if len(c.Fields) != len(names) {
		return errors.New("invalid-document: the number of source columns changed since the pivot was created: create the pivot again")
	}
	nf := len(names)
	// the cache: fields renamed by header, shared items kept stable and extended
	c.Fields = slices.Clone(c.Fields)
	for i := range c.Fields {
		f := c.Fields[i]
		f.Name = names[i]
		p.Fields[i].Name = names[i]
		if p.Fields[i].Axis != "" {
			f.HasShared = true
		}
		if f.HasShared {
			// The shared items keep their indexes and only grow. The other pivots that read this cache keep
			// their own item lists: the cache definition is written with refreshOnLoad, so Excel and
			// LibreOffice recompute every pivot on open, and the next refresh of such a pivot here merges
			// the new items at the end of its list (see TestPivotsSharingACache).
			shared := slices.Clone(f.Shared)
			have := make(map[xlsx.CacheVal]bool, len(shared))
			for _, v := range shared {
				have[v] = true
			}
			for _, rec := range vals {
				if v := rec[i]; !have[v] {
					have[v] = true
					shared = append(shared, v)
					if len(shared) > xlsx.MaxPivotItems {
						return fmt.Errorf("too-large: the field %q has more than %d distinct values", f.Name, xlsx.MaxPivotItems)
					}
				}
			}
			f.Shared = shared
		}
		c.Fields[i] = f
	}
	// the items of the axis fields, in display order
	pos := make([]map[xlsx.CacheVal]int, nf)
	for i := range p.Fields {
		f := &p.Fields[i]
		if f.Axis == "" {
			f.Items, f.ItemIdx = nil, nil
			continue
		}
		if f.Axis == "page" {
			f.Hidden = nil // a page filter selects one item (or all); hidden items are for rows and columns
		}
		shared := c.Fields[i].Shared
		order := make([]int, 0, len(shared))
		seen := make(map[int]bool, len(shared))
		for _, ix := range f.ItemIdx {
			if ix >= 0 && ix < len(shared) && !seen[ix] {
				seen[ix] = true
				order = append(order, ix)
			}
		}
		for ix := range shared {
			if !seen[ix] {
				order = append(order, ix)
			}
		}
		if f.Sort != "" {
			sort.SliceStable(order, func(a, b int) bool {
				va, vb := shared[order[a]], shared[order[b]]
				if (va.K == 'm') != (vb.K == 'm') {
					return vb.K == 'm' // blanks last either way
				}
				if f.Sort == "desc" {
					return lessVal(vb, va)
				}
				return lessVal(va, vb)
			})
		}
		f.ItemIdx = order
		f.Items = make([]string, len(order))
		pos[i] = make(map[xlsx.CacheVal]int, len(order))
		for k, ix := range order {
			f.Items[k] = xlsx.CacheLabel(shared[ix])
			pos[i][shared[ix]] = k
		}
		var keep []string
		for _, h := range f.Hidden {
			if slices.Contains(f.Items, h) {
				keep = append(keep, h)
			}
		}
		f.Hidden = keep
	}
	for i, pg := range p.Pages {
		if pg.Item != nil && !slices.Contains(p.Fields[pg.Field].Items, *pg.Item) {
			p.Pages[i].Item = nil // the item is gone: all
		}
	}
	// aggregate
	k := len(p.Cols)
	D := len(p.Data)
	nc := 1
	if k == 1 {
		nc = len(p.Fields[p.Cols[0]].Items)
	}
	hidden := make([]map[int]bool, nf)
	for i, f := range p.Fields {
		for _, h := range f.Hidden {
			if hidden[i] == nil {
				hidden[i] = map[int]bool{}
			}
			hidden[i][slices.Index(f.Items, h)] = true
		}
	}
	type trieNode struct {
		parent, rank, depth int
		kids                []int
	}
	nodes := []trieNode{{parent: -1}}
	childOf := map[uint64]int{}
	width := (nc + 1) * D // the last group is the grand total column
	accs := [][]agg{make([]agg, width)}
	path := make([]int, len(p.Rows))
	for _, rec := range vals {
		skip := false
		for _, pg := range p.Pages {
			if pg.Item != nil && xlsx.CacheLabel(rec[pg.Field]) != *pg.Item {
				skip = true
			}
		}
		for i, f := range p.Fields {
			if f.Axis == "page" || f.Axis == "" {
				continue
			}
			if hidden[i][pos[i][rec[i]]] {
				skip = true
			}
		}
		if skip {
			continue
		}
		for d, fi := range p.Rows {
			path[d] = pos[fi][rec[fi]]
		}
		col := 0
		if k == 1 {
			col = pos[p.Cols[0]][rec[p.Cols[0]]]
		}
		node := 0
		for depth := 0; depth <= len(path); depth++ {
			if depth > 0 {
				key := uint64(node)<<32 | uint64(path[depth-1]) //nolint:gosec // node and rank are below 2^31
				child, ok := childOf[key]
				if !ok {
					child = len(nodes)
					childOf[key] = child
					nodes = append(nodes, trieNode{parent: node, rank: path[depth-1], depth: depth})
					nodes[node].kids = append(nodes[node].kids, child)
					accs = append(accs, make([]agg, width))
				}
				node = child
			}
			for d, df := range p.Data {
				accs[node][col*D+d].add(rec[df.Field])
				accs[node][nc*D+d].add(rec[df.Field])
			}
		}
	}
	// the rows, in order
	var lines []rowLine
	var walk func(n int)
	walk = func(n int) {
		kids := slices.Clone(nodes[n].kids)
		sort.Slice(kids, func(a, b int) bool { return nodes[kids[a]].rank < nodes[kids[b]].rank })
		for _, ch := range kids {
			fi := p.Rows[nodes[ch].depth-1]
			lines = append(lines, rowLine{node: ch, depth: nodes[ch].depth, label: p.Fields[fi].Items[nodes[ch].rank]})
			walk(ch)
		}
	}
	walk(0)
	// the grid
	showGrandCol := k == 1 && p.RowGrand
	groups := nc
	if k == 0 {
		groups = 1
	}
	totalGroups := groups
	if showGrandCol {
		totalGroups++
	}
	dataCols := totalGroups * D
	hdr := 1
	if k == 1 {
		hdr = 2
		if D > 1 {
			hdr = 3
		}
	}
	nrows := len(lines)
	totalRow := p.ColGrand || len(p.Rows) == 0
	if totalRow {
		nrows++
	}
	W, H := 1+dataCols, hdr+nrows
	if W*H > xlsx.MaxArrayCells || H > formula.MaxRow+1 || W > formula.MaxCol+1 {
		return fmt.Errorf("too-large: the pivot table would have %d cells", W*H)
	}
	grid := make([][]cellSpec, H)
	for i := range grid {
		grid[i] = make([]cellSpec, W)
		for j := range grid[i] {
			grid[i][j].data = -1
		}
	}
	txt := func(r, cc int, t string) {
		if t != "" {
			grid[r][cc].v = calc.Text(t)
		}
	}
	rowLabels, colLabels := s.lbl("Row Labels", "Etichette di riga"), s.lbl("Column Labels", "Etichette di colonna")
	grand := s.lbl("Grand Total", "Totale complessivo")
	totalOf := func(n string) string { return s.lbl("Total ", "Totale ") + n }
	switch k {
	case 0:
		txt(0, 0, rowLabels)
		for d := range p.Data {
			txt(0, 1+d, p.Data[d].Name)
		}
	default:
		colField := p.Fields[p.Cols[0]]
		if D == 1 {
			txt(0, 0, p.Data[0].Name)
			txt(0, 1, colLabels)
			txt(1, 0, rowLabels)
			for g := 0; g < groups; g++ {
				txt(1, 1+g, colField.Items[g])
			}
			if showGrandCol {
				txt(1, 1+groups, grand)
			}
		} else {
			txt(0, 1, colLabels)
			txt(2, 0, rowLabels)
			for g := 0; g < totalGroups; g++ {
				if g < groups {
					txt(1, 1+g*D, colField.Items[g])
				} else {
					txt(1, 1+g*D, grand)
				}
				for d := range p.Data {
					if g < groups {
						txt(2, 1+g*D+d, p.Data[d].Name)
					} else {
						txt(2, 1+g*D+d, totalOf(p.Data[d].Name))
					}
				}
			}
		}
	}
	fill := func(r, node int, depth int, label string, values bool) {
		txt(r, 0, label)
		grid[r][0].indent = max(depth-1, 0)
		if !values {
			return
		}
		for g := 0; g < totalGroups; g++ {
			src := g
			if k == 0 {
				src = 0
			} else if g >= groups {
				src = nc
			}
			for d := range p.Data {
				cs := &grid[r][1+g*D+d]
				if accs[node][src*D+d].recs == 0 {
					continue // no record there: the cell stays empty, as in Excel
				}
				cs.v, cs.data = accs[node][src*D+d].value(p.Data[d].Fn), d
			}
		}
	}
	for i, ln := range lines {
		fi := p.Rows[ln.depth-1]
		fill(hdr+i, ln.node, ln.depth, ln.label, ln.depth == len(p.Rows) || p.Fields[fi].Subtotals)
	}
	if totalRow {
		fill(hdr+len(lines), 0, 1, grand, true)
	}
	// the definition's item lists
	lay := xlsx.PivotLayout{HeaderRows: hdr}
	for _, ln := range lines {
		lay.RowItems = append(lay.RowItems, xlsx.PivotItem{Repeat: ln.depth - 1, Idx: []int{nodes[ln.node].rank}})
	}
	if totalRow {
		lay.RowItems = append(lay.RowItems, xlsx.PivotItem{Type: "grand", Idx: []int{0}})
	}
	switch {
	case k == 0 && D == 1:
		lay.ColItems = []xlsx.PivotItem{{}}
	case k == 0:
		lay.ColFields = []int{-2}
		for d := 0; d < D; d++ {
			it := xlsx.PivotItem{DataIx: d, Idx: []int{d}}
			lay.ColItems = append(lay.ColItems, it)
		}
	default:
		lay.ColFields = []int{p.Cols[0]}
		if D > 1 {
			lay.ColFields = append(lay.ColFields, -2)
		}
		for g := 0; g < totalGroups; g++ {
			for d := 0; d < D; d++ {
				it := xlsx.PivotItem{}
				if g >= groups {
					it.Type = "grand"
				}
				if D == 1 {
					if g < groups {
						it.Idx = []int{g}
					} else {
						it.Idx = []int{0}
					}
				} else {
					it.DataIx = d
					if d == 0 {
						if g < groups {
							it.Idx = []int{g, 0}
						} else {
							it.Idx = []int{0}
						}
					} else {
						it.Repeat, it.Idx = 1, []int{d}
					}
				}
				lay.ColItems = append(lay.ColItems, it)
			}
		}
	}
	// place it
	loc := p.Location
	if loc.R1 < 0 || loc.C1 < 0 {
		loc = xlsx.Rect{}
	}
	loc.R2, loc.C2 = loc.R1+H-1, loc.C1+W-1
	if loc.R2 > formula.MaxRow || loc.C2 > formula.MaxCol {
		return errors.New("invalid-document: the pivot table does not fit in the sheet there")
	}
	lay.Location = loc
	if len(p.Pages) > 0 {
		lay.PageRows = len(p.Pages)
	}
	host := s.wb.SheetByName(p.Sheet)
	if host == nil {
		return fmt.Errorf("invalid-document: there is no sheet named %q", p.Sheet)
	}
	newArea := loc
	if n := len(p.Pages); n > 0 {
		if loc.R1-n-1 < 0 {
			return errors.New("invalid-document: there is no room above the table for the page filters")
		}
		newArea.R1 = loc.R1 - n - 1
	}
	var oldArea xlsx.Rect
	if old != nil {
		oldArea = old.Area()
	}
	if err := s.checkFree(host, newArea, old != nil, oldArea, p.Part); err != nil {
		return err
	}
	// the style of the cells
	styles := map[[2]int]uint32{}
	styleOf := func(indent, data int) (uint32, error) {
		key := [2]int{indent, data}
		if v, ok := styles[key]; ok {
			return v, nil
		}
		var patch xlsx.StylePatch
		if indent > 0 {
			patch.Indent = &indent
		}
		if data >= 0 && p.Data[data].NumFmt != "" {
			nf := p.Data[data].NumFmt
			patch.NumFmt = &nf
		}
		v, err := s.wb.Styles.Apply(0, patch)
		if err == nil {
			styles[key] = v
		}
		return v, err
	}
	if old != nil {
		s.clearArea(host, oldArea, rep, pend)
	}
	put := func(r, cc int, v calc.Value, st uint32) {
		key := xlsx.Key(r, cc)
		s.touchCell(host, key)
		cell := xlsx.Cell{V: v, S: st}
		host.Cells[key] = cell
		s.register(host, r, cc, cell)
		s.bumpUsed(host, r, cc)
		rep.mark(host, r, cc)
		pend.changed = append(pend.changed, calc.NewCellID(host.ID, r, cc))
	}
	for r := range grid {
		for cc, cs := range grid[r] {
			if cs.v.K == calc.Empty {
				continue
			}
			st, err := styleOf(cs.indent, cs.data)
			if err != nil {
				return err
			}
			put(loc.R1+r, loc.C1+cc, cs.v, st)
		}
	}
	for i, pg := range p.Pages {
		r := loc.R1 - len(p.Pages) - 1 + i
		put(r, loc.C1, calc.Text(p.Fields[pg.Field].Name), 0)
		item := s.lbl("(All)", "(Tutto)")
		if pg.Item != nil {
			item = *pg.Item
		}
		put(r, loc.C1+1, calc.Text(item), 0)
	}
	host.Dirty = true
	rep.reload = true
	return s.wb.PutPivot(xlsx.PivotUpdate{Pivot: p, Cache: c, Values: vals, Layout: lay})
}

// checkFree refuses to write over cells the pivot does not own: the new area must be empty outside the
// area the pivot already holds, and must not touch another pivot.
func (s *Session) checkFree(sh *xlsx.Sheet, area xlsx.Rect, hadOld bool, oldArea xlsx.Rect, self string) error {
	for _, o := range s.wb.PivotsOnSheet(sh.Name) {
		if o.Part != self && o.Area().Intersects(area) {
			return fmt.Errorf("invalid-document: the pivot table would overlap the pivot table %q", o.Name)
		}
	}
	// cells of the area: scan the smaller of the area and the sheet's cells
	conflict := func(row, col int) bool {
		if hadOld && oldArea.Contains(row, col) {
			return false
		}
		c, ok := sh.Cells[xlsx.Key(row, col)]
		return ok && (c.V.K != calc.Empty || c.F != nil)
	}
	if area.Area() <= len(sh.Cells) {
		for r := area.R1; r <= area.R2; r++ {
			for c := area.C1; c <= area.C2; c++ {
				if conflict(r, c) {
					return fmt.Errorf("invalid-document: the pivot table would overwrite the cell %s", formula.CellName(r, c))
				}
			}
		}
		return nil
	}
	for k := range sh.Cells {
		r, c := xlsx.Unkey(k)
		if area.Contains(r, c) && conflict(r, c) {
			return fmt.Errorf("invalid-document: the pivot table would overwrite the cell %s", formula.CellName(r, c))
		}
	}
	return nil
}

// clearArea empties the cells of a pivot area (values and formats of the cells it wrote).
func (s *Session) clearArea(sh *xlsx.Sheet, area xlsx.Rect, rep *report, pend *pending) {
	var keys []uint64
	if area.Area() <= len(sh.Cells) {
		for r := area.R1; r <= area.R2; r++ {
			for c := area.C1; c <= area.C2; c++ {
				if _, ok := sh.Cells[xlsx.Key(r, c)]; ok {
					keys = append(keys, xlsx.Key(r, c))
				}
			}
		}
	} else {
		for k := range sh.Cells {
			if r, c := xlsx.Unkey(k); area.Contains(r, c) {
				keys = append(keys, k)
			}
		}
	}
	for _, k := range keys {
		row, col := xlsx.Unkey(k)
		s.touchCell(sh, k)
		delete(sh.Cells, k)
		s.register(sh, row, col, xlsx.Cell{})
		rep.mark(sh, row, col)
		pend.changed = append(pend.changed, calc.NewCellID(sh.ID, row, col))
	}
	if len(keys) > 0 {
		sh.Dirty = true
		rep.reload = true
	}
}
