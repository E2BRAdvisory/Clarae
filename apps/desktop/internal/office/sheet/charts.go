package sheet

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"clarae/apps/desktop/internal/office/chart"
	"clarae/apps/desktop/internal/office/sheet/calc"
	"clarae/apps/desktop/internal/office/sheet/formula"
	"clarae/apps/desktop/internal/office/sheet/xlsx"
)

// ChartInfo is a chart of the workbook as the interface draws it (ADR-0081): where it sits and its
// model, with the values of its series calculated from the cells (the cache of the file where a
// reference does not resolve). ID is stable for the session (the name of the chart part). Error is set,
// with no Chart, for a part that could not be read: the chart is kept in the file.
type ChartInfo struct {
	ID     string       `json:"id"`
	Sheet  string       `json:"sheet"`
	Anchor xlsx.Anchor  `json:"anchor"`
	Chart  *chart.Chart `json:"chart,omitempty"`
	Error  string       `json:"error,omitempty"`
}

// ChartOp is the payload of the chart commands (Op.Chart). For addChart: Type (default "column"), Title,
// SeriesInRows, Anchor (default: right of the range), Legend, CatTitle, ValTitle; the series come from Op.Range
// unless Series lists them. For setChart: the fields of chart.Patch, and Anchor to move the chart.
type ChartOp struct {
	chart.Patch
	SeriesInRows bool         `json:"seriesInRows,omitempty"`
	Anchor       *xlsx.Anchor `json:"anchor,omitempty"`
}

// Charts lists the charts of every sheet, in workbook and drawing order.
func (s *Session) Charts() ([]ChartInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.check(); err != nil {
		return nil, err
	}
	out := []ChartInfo{}
	left := maxResponsePoints // one budget for the whole answer
	for _, sh := range s.wb.Sheets {
		for _, e := range s.wb.SheetCharts(sh) {
			out = append(out, s.chartInfo(sh, e, &left))
		}
	}
	return out, nil
}

// ChartData reads one chart again, with the values its ranges hold now (after a change of the cells).
func (s *Session) ChartData(id string) (ChartInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.check(); err != nil {
		return ChartInfo{}, err
	}
	sh, ok := s.wb.FindChart(id)
	if !ok {
		return ChartInfo{}, fmt.Errorf("invalid-document: there is no chart %q", id)
	}
	for _, e := range s.wb.SheetCharts(sh) {
		if e.ID == id {
			return s.chartInfo(sh, e, nil), nil
		}
	}
	return ChartInfo{}, fmt.Errorf("invalid-document: there is no chart %q", id)
}

// maxResponsePoints is the budget of points of one SheetAPI.Charts answer (JSON size stays in tens of MB).
var maxResponsePoints = 2_000_000 // a variable for the tests

// chartInfo reads a chart. shared (may be nil) is the budget of the whole answer: a chart that does not
// fit comes back without values and with the reason, never resolved.
func (s *Session) chartInfo(sh *xlsx.Sheet, e xlsx.ChartEntry, shared *int) ChartInfo {
	ci := ChartInfo{ID: e.ID, Sheet: sh.Name, Anchor: e.Anchor}
	data, err := s.wb.ChartBytes(sh, e.ID)
	if err != nil {
		ci.Error = err.Error()
		return ci
	}
	c, err := chart.Parse(data)
	if err != nil {
		ci.Error = err.Error()
		return ci
	}
	if r := sh.ChartsBad(); r != "" {
		c.Editable, c.Reason = false, r
	}
	ci.Chart = c
	if c.Truncated && strings.HasPrefix(c.Reason, "too-large") {
		return ci // over the budget of one chart: no values, no resolution
	}
	if shared != nil {
		n := c.Points()
		if n > *shared {
			c.DropData()
			c.Drawn, c.Editable = false, false
			c.Reason = fmt.Sprintf("too-large: the charts of the workbook have more than %d points", maxResponsePoints)
			return ci
		}
		*shared -= n
	}
	c.Resolve(s.resolver(c.PlotVisOnly, shared))
	return ci
}

// refRects turns the text of a reference (c:f, xm:f: a range, or a union of ranges in parentheses) into
// the rectangles it covers, on one sheet each.
func (s *Session) refRects(ref string) (sheets []*xlsx.Sheet, rects []xlsx.Rect, ok bool) {
	n, err := formula.Parse(strings.TrimSpace(ref))
	if err != nil {
		return nil, nil, false
	}
	var walk func(formula.Node) bool
	walk = func(n formula.Node) bool {
		switch t := n.(type) {
		case *formula.Paren:
			return walk(t.X)
		case *formula.Binary:
			return t.Op == "," && walk(t.L) && walk(t.R)
		case *formula.Ref:
			if t.IsExternal() || !t.HasSheet || t.Sheet2 != "" {
				return false
			}
			sh := s.wb.SheetByName(t.Sheet)
			if sh == nil {
				return false
			}
			r := xlsx.Rect{R1: t.R1, C1: t.C1, R2: t.R2, C2: t.C2}
			ur, uc := s.usedRange(sh)
			switch t.Whole {
			case formula.WholeCols:
				r.R1, r.R2 = 0, ur
			case formula.WholeRows:
				r.C1, r.C2 = 0, uc
			}
			// only the used area of the sheet holds anything: a reference over the whole grid costs nothing more
			r.R2, r.C2 = min(r.R2, ur), min(r.C2, uc)
			if r.R2 < r.R1 || r.C2 < r.C1 {
				r = xlsx.Rect{R1: 0, C1: 0, R2: -1, C2: -1}
			}
			sheets, rects = append(sheets, sh), append(rects, r)
			return true
		}
		return false
	}
	if !walk(n) || len(rects) == 0 || len(rects) > 64 {
		return nil, nil, false
	}
	return sheets, rects, true
}

// resolver gives the chart package the values of the references: numbers (blank and text are null) or
// the text the cells display. With visOnly the hidden rows and columns are left out.
//
// Each resolver is the budget of one chart (chart.MaxChartPoints over all its references); shared, if not
// nil, is the budget of a whole answer. A reference over a budget does not resolve: the cache of the file is
// kept.
func (s *Session) resolver(visOnly bool, shared *int) chart.Resolver {
	own := chart.MaxChartPoints
	return func(ref string, num bool) (chart.Data, bool) {
		sheets, rects, ok := s.refRects(ref)
		if !ok {
			return chart.Data{}, false
		}
		total := 0
		for _, r := range rects {
			total += r.Area()
			if total > chart.MaxPoints || total > own || (shared != nil && total > *shared) {
				return chart.Data{}, false
			}
		}
		own -= total
		if shared != nil {
			*shared -= total
		}
		d := chart.Data{Kind: "str"}
		if num {
			d.Kind = "num"
		}
		for i, r := range rects {
			sh := sheets[i]
			for row := r.R1; row <= r.R2; row++ {
				if visOnly && sh.Rows[row].Hidden {
					continue
				}
				for col := r.C1; col <= r.C2; col++ {
					if visOnly && sh.Cols[col].Hidden {
						continue
					}
					c := sh.Cells[xlsx.Key(row, col)]
					if num {
						if c.V.K == calc.Num {
							v := c.V.N
							d.Num = append(d.Num, &v)
						} else {
							d.Num = append(d.Num, nil)
						}
						continue
					}
					if c.V.K == calc.Empty {
						d.Str = append(d.Str, "")
					} else {
						d.Str = append(d.Str, s.render(row, col, c).Text)
					}
				}
			}
		}
		return d, true
	}
}

func (s *Session) validRef(ref string) error {
	if _, _, ok := s.refRects(ref); !ok {
		return fmt.Errorf("invalid-document: %q is not a reference to ranges of this workbook", ref)
	}
	return nil
}

func absRef(sheet string, r xlsx.Rect) string {
	cell := func(row, col int) string { return "$" + formula.ColName(col) + "$" + strconv.Itoa(row+1) }
	t := formula.QuoteSheet(sheet) + "!" + cell(r.R1, r.C1)
	if r.R1 != r.R2 || r.C1 != r.C2 {
		t += ":" + cell(r.R2, r.C2)
	}
	return t
}

// seriesFromRange cuts a block of cells into series, the way the spreadsheet applications do: a first
// row (column, with seriesInRows) of text gives the names and a first column (row) of text gives the
// categories; the rest are the series.
func (s *Session) seriesFromRange(sh *xlsx.Sheet, r xlsx.Rect, inRows bool, typ string) ([]chart.Series, error) {
	np, nq := r.R2-r.R1+1, r.C2-r.C1+1
	if inRows {
		np, nq = nq, np
	}
	if np <= 0 || nq <= 0 {
		return nil, errors.New("invalid-document: the range is empty")
	}
	if np > chart.MaxPoints {
		return nil, fmt.Errorf("too-large: more than %d points per series", chart.MaxPoints)
	}
	at := func(p, q int) xlsx.Cell {
		if inRows {
			return sh.Cells[xlsx.Key(r.R1+q, r.C1+p)]
		}
		return sh.Cells[xlsx.Key(r.R1+p, r.C1+q)]
	}
	isNum := func(c xlsx.Cell) bool { return c.V.K == calc.Num }
	isText := func(c xlsx.Cell) bool { return c.V.K == calc.Str && c.V.S != "" }
	scatter := strings.HasPrefix(typ, "scatter")
	// the header
	header := false
	if np >= 2 {
		header = true
		text := false
		for q := 0; q < nq; q++ {
			c := at(0, q)
			if isNum(c) {
				header = false
				break
			}
			text = text || isText(c)
		}
		header = header && text
	}
	first := 0
	if header {
		first = 1
	}
	// the categories (or the x values of a scatter)
	catCol := false
	if nq >= 2 {
		allNum, anyText, anyNum := true, false, false
		for p := first; p < np; p++ {
			c := at(p, 0)
			allNum = allNum && (isNum(c) || c.V.K == calc.Empty)
			anyText = anyText || isText(c)
			anyNum = anyNum || isNum(c)
		}
		switch {
		case scatter:
			catCol = allNum && anyNum
		default:
			catCol = anyText || (header && at(0, 0).V.K == calc.Empty && anyNum)
		}
	}
	rectOf := func(q, p0, p1 int) xlsx.Rect {
		if inRows {
			return xlsx.Rect{R1: r.R1 + q, C1: r.C1 + p0, R2: r.R1 + q, C2: r.C1 + p1}
		}
		return xlsx.Rect{R1: r.R1 + p0, C1: r.C1 + q, R2: r.R1 + p1, C2: r.C1 + q}
	}
	var out []chart.Series
	start := 0
	if catCol {
		start = 1
	}
	for q := start; q < nq; q++ {
		hasNum := false
		for p := first; p < np; p++ {
			if isNum(at(p, q)) {
				hasNum = true
				break
			}
		}
		if !hasNum {
			continue
		}
		if len(out) >= chart.MaxSeries {
			return nil, fmt.Errorf("too-large: a chart has at most %d series", chart.MaxSeries)
		}
		sr := chart.Series{Idx: len(out), Order: len(out)}
		if header {
			nr := rectOf(q, 0, 0)
			sr.NameRef = absRef(sh.Name, nr)
			sr.Name = at(0, q).V.S
		} else {
			sr.Name = "Series " + strconv.Itoa(len(out)+1)
		}
		val := &chart.Data{F: absRef(sh.Name, rectOf(q, first, np-1))}
		if scatter {
			sr.YVal = val
			if catCol {
				sr.XVal = &chart.Data{F: absRef(sh.Name, rectOf(0, first, np-1))}
			}
		} else {
			sr.Val = val
			if catCol {
				sr.Cat = &chart.Data{F: absRef(sh.Name, rectOf(0, first, np-1))}
			}
		}
		out = append(out, sr)
	}
	if len(out) == 0 {
		return nil, errors.New("invalid-document: the range has no numbers to chart")
	}
	if typ == chart.TypePie || typ == chart.TypeDoughnut {
		out = out[:1]
	}
	return out, nil
}

func fillSeries(res chart.Resolver, series []chart.Series, scatter bool) {
	fill := func(d *chart.Data, num bool) {
		if d == nil {
			return
		}
		if v, ok := res(d.F, num); ok {
			v.F = d.F
			*d = v
		}
	}
	for i := range series {
		sr := &series[i]
		fill(sr.Cat, false)
		fill(sr.Val, true)
		fill(sr.XVal, scatter)
		fill(sr.YVal, true)
		if sr.NameRef != "" {
			if v, ok := res(sr.NameRef, false); ok && len(v.Str) > 0 {
				sr.Name = v.Str[0]
			}
		}
	}
}

func defaultAnchor(r xlsx.Rect) xlsx.Anchor {
	col := min(r.C2+2, 16383-8)
	row := min(r.R1, formula.MaxRow-15)
	return xlsx.Anchor{Kind: "twoCell", EditAs: "oneCell", From: &xlsx.CellPos{Col: col, Row: row}, To: &xlsx.CellPos{Col: col + 8, Row: row + 15}}
}

func (s *Session) chartOpSheet(op Op) (*xlsx.Sheet, error) {
	sh, err := s.sheetNamed(op.Sheet)
	if err != nil {
		return nil, err
	}
	if r := sh.ChartsBad(); r != "" {
		return nil, fmt.Errorf("unsupported: %s", r)
	}
	return sh, nil
}

// opChart runs addChart, setChart, moveChart and deleteChart. Each takes the whole chart state of the
// sheet as its undo snapshot.
func (s *Session) opChart(op Op, rep *report) error {
	rep.charts = true
	if op.Op == "addChart" {
		return s.opAddChart(op)
	}
	if op.ChartID == "" {
		return errors.New("invalid-document: the command needs a chartId")
	}
	sh, ok := s.wb.FindChart(op.ChartID)
	if !ok {
		return fmt.Errorf("invalid-document: there is no chart %q", op.ChartID)
	}
	if r := sh.ChartsBad(); r != "" {
		return fmt.Errorf("unsupported: %s", r)
	}
	s.touchMeta(sh)
	switch op.Op {
	case "deleteChart":
		return s.wb.DeleteChart(sh, op.ChartID)
	case "moveChart":
		if op.Chart == nil || op.Chart.Anchor == nil {
			return errors.New("invalid-document: moveChart needs chart.anchor")
		}
		return s.wb.MoveChart(sh, op.ChartID, *op.Chart.Anchor)
	case "setChart":
		if op.Chart == nil {
			return errors.New("invalid-document: setChart needs a chart")
		}
		p := op.Chart.Patch
		if p.Series != nil {
			for _, sp := range *p.Series {
				for _, ref := range []string{sp.NameRef, sp.Cat, sp.Val, sp.XVal, sp.YVal} {
					if ref != "" {
						if err := s.validRef(ref); err != nil {
							return err
						}
					}
				}
			}
		}
		if err := s.checkPatchBudget(p); err != nil {
			return err
		}
		changed := op.Chart.Anchor != nil
		if p != (chart.Patch{}) {
			changed = true
			data, err := s.wb.ChartBytes(sh, op.ChartID)
			if err != nil {
				return err
			}
			out, err := chart.Apply(data, p, s.resolver(plotVisOnly(data, p), nil))
			if err != nil {
				return err
			}
			if err := s.wb.SetChartBytes(sh, op.ChartID, out); err != nil {
				return err
			}
		}
		if op.Chart.Anchor != nil {
			if err := s.wb.MoveChart(sh, op.ChartID, *op.Chart.Anchor); err != nil {
				return err
			}
		}
		if !changed {
			return errors.New("invalid-document: setChart changes nothing")
		}
	}
	return nil
}

// plotVisOnly is the setting the caches are resolved with: the patch's, else the chart's.
func plotVisOnly(data []byte, p chart.Patch) bool {
	if p.PlotVisOnly != nil {
		return *p.PlotVisOnly
	}
	if c, err := chart.Parse(data); err == nil {
		return c.PlotVisOnly
	}
	return true
}

func (s *Session) opAddChart(op Op) error {
	sh, err := s.chartOpSheet(op)
	if err != nil {
		return err
	}
	if op.Range == nil {
		return errors.New("invalid-document: addChart needs a range")
	}
	r := op.Range.rect()
	if r.R1 > r.R2 {
		r.R1, r.R2 = r.R2, r.R1
	}
	if r.C1 > r.C2 {
		r.C1, r.C2 = r.C2, r.C1
	}
	if err := checkCell(r.R1, r.C1); err != nil {
		return err
	}
	if err := checkCell(r.R2, r.C2); err != nil {
		return err
	}
	co := op.Chart
	if co == nil {
		co = &ChartOp{}
	}
	typ := chart.TypeColumn
	if co.Type != nil && *co.Type != "" {
		typ = *co.Type
	}
	if r.Area() > 4*chart.MaxPoints {
		return fmt.Errorf("too-large: the range has more than %d cells", 4*chart.MaxPoints)
	}
	var series []chart.Series
	if co.Series != nil {
		return errors.New("invalid-document: addChart takes its series from the range; change them with setChart")
	}
	if series, err = s.seriesFromRange(sh, r, co.SeriesInRows, typ); err != nil {
		return err
	}
	fillSeries(s.resolver(true, nil), series, strings.HasPrefix(typ, "scatter"))
	sp := chart.Spec{Type: typ, Series: series}
	if co.Title != nil {
		sp.Title = *co.Title
	}
	if co.CatTitle != nil {
		sp.CatTitle = *co.CatTitle
	}
	if co.ValTitle != nil {
		sp.ValTitle = *co.ValTitle
	}
	if len(series) > 1 || typ == chart.TypePie || typ == chart.TypeDoughnut {
		sp.Legend = "r"
	}
	if co.Legend != nil {
		sp.Legend = *co.Legend
	}
	if co.PlotVisOnly != nil {
		sp.ShowHidden = !*co.PlotVisOnly
	}
	data, err := chart.New(sp)
	if err != nil {
		return err
	}
	anchor := defaultAnchor(r)
	if co.Anchor != nil {
		anchor = *co.Anchor
	}
	s.touchMeta(sh)
	_, err = s.wb.AddChart(sh, data, anchor)
	return err
}

// SparklineItem is one sparkline with the values of its range (null for a blank or text cell).
type SparklineItem struct {
	F      string     `json:"f"`
	Row    int        `json:"row"`
	Col    int        `json:"col"`
	Points []*float64 `json:"points"`
}

// SparklineGroup is a group of sparklines of a sheet with its style.
type SparklineGroup struct {
	xlsx.SparklineGroup
	Sparklines []SparklineItem `json:"sparklines"`
}

// SparklineSet is the answer of Sparklines. Skipped counts the sparklines left out by the limit.
type SparklineSet struct {
	Groups  []SparklineGroup `json:"groups"`
	Skipped int              `json:"skipped,omitempty"`
}

// Sparklines reads the sparklines of a sheet with the values of their ranges.
func (s *Session) Sparklines(sheetName string) (SparklineSet, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.check(); err != nil {
		return SparklineSet{}, err
	}
	sh, err := s.sheetNamed(sheetName)
	if err != nil {
		return SparklineSet{}, err
	}
	groups, skipped := sh.SparklineGroups()
	out := SparklineSet{Groups: []SparklineGroup{}, Skipped: skipped}
	left := maxResponsePoints
	for _, g := range groups {
		res := s.resolver(!g.DisplayHidden, &left)
		dto := SparklineGroup{SparklineGroup: g, Sparklines: []SparklineItem{}}
		for _, sp := range g.Sparklines {
			it := SparklineItem{F: sp.F, Row: sp.Row, Col: sp.Col, Points: []*float64{}}
			if d, ok := res(sp.F, true); ok {
				it.Points = d.Num
			}
			dto.Sparklines = append(dto.Sparklines, it)
		}
		out.Groups = append(out.Groups, dto)
	}
	return out, nil
}

// checkPatchBudget refuses a patch whose references together cover more cells than a chart may hold, before
// any of them is resolved.
func (s *Session) checkPatchBudget(p chart.Patch) error {
	if p.Series == nil {
		return nil
	}
	total := 0
	for _, sp := range *p.Series {
		for _, ref := range []string{sp.NameRef, sp.Cat, sp.Val, sp.XVal, sp.YVal} {
			if ref == "" {
				continue
			}
			_, rects, ok := s.refRects(ref)
			if !ok {
				continue
			}
			for _, r := range rects {
				total += r.Area()
				if total > chart.MaxChartPoints {
					return fmt.Errorf("too-large: the series cover more than %d points", chart.MaxChartPoints)
				}
			}
		}
	}
	return nil
}
